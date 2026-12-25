package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// growClone consumes the diamond's companion, the vessel, which stays where the clone
// grows, and starts the record of the clone.
func growClone(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, story *game.StoryPlan, now int) (*game.CloneRecord, error) {
	if story.Clone == nil || story.Replica == nil {
		return nil, ErrActionRefresh
	}
	if err := consumeMaterial(ctx, tx, campaign, caster, story.Replica); err != nil {
		return nil, err
	}
	clone := *story.Clone
	clone.Grown = now + srd521.CloneGrows
	if !story.Replica.Waived {
		clone.Vessel = story.Replica.ID
	}
	return &clone, nil
}

// useClone lets the soul of a dead creature go to the clone at i among the caster's
// live spells, or gives a character back what its old body carried.
func useClone(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, choice string, live []game.StoryMagic, i int, encounter *combat.Encounter, r *srd521.CohortCastReceipt) error {
	m := live[i]
	if m.Clone == nil || encounter != nil && encounter.Status == "active" {
		return ErrActionRefresh
	}
	var outcome string
	var left *game.LeftBehind
	switch {
	case choice == srd521.StoryGather:
		if m.Clone.Left == nil {
			return ErrActionRefresh
		}
		names, err := game.GatherBelongings(ctx, tx, campaign, m.Clone.Of, *m.Clone.Left)
		if err != nil {
			return err
		}
		outcome = m.Clone.Name + " takes back what the old body carried: " + strings.Join(names, ", ")
		if len(names) == 0 {
			outcome = "nothing is left of what the old body carried"
		}
	case m.Clone.Left != nil:
		return ErrActionRefresh
	case m.Clone.Character:
		var err error
		if left, outcome, err = wakeCharacter(ctx, tx, campaign, m); err != nil {
			return err
		}
	default:
		if err := guarded(ctx, tx, `UPDATE npcs SET alive=true,hp=NULLIF($3::int,0),location_id=$4,properties=(properties-'srd521_death'-'srd521_gentle_repose'-'srd521_conditions'-'`+srd521.SpeakDeadTargetKey+`'-'`+srd521.ResurrectionKey+`')`+game.ClearedRemains+`,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND NOT alive`, m.Clone.Of, campaign, m.Clone.HP, m.Location); err != nil {
			return err
		}
		outcome = m.Clone.Name + " wakes in the clone, in " + m.Place + ", with none of their equipment. Nothing brings the old body back to life"
	}
	if choice == srd521.StoryWake {
		vessel, err := openVessel(ctx, tx, campaign, pc.ID, m)
		if err != nil {
			return err
		}
		outcome += vessel
	}
	live = slices.Delete(live, i, i+1)
	if left != nil {
		clone := *m.Clone
		clone.Left, clone.Vessel = left, uuid.Nil
		m.Clone, m.What, m.Tells = &clone, "the old body of "+clone.Name+" lies in "+left.Place+" with what it carried", ""
		live = append(live, m)
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: srd521.CloneLabel, Outcome: outcome})
	return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, live)
}

// wakeCharacter brings one of the owner's characters back in its clone: a new, whole
// body where the vessel stands. What it carried stays with the old one, and whatever
// that body suffered from is over. A curse is on the soul as well, and stays.
func wakeCharacter(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, m game.StoryMagic) (*game.LeftBehind, string, error) {
	who := m.Clone.Of
	left, names, err := game.LeaveBelongings(ctx, tx, campaign, who)
	if err != nil {
		return nil, "", err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET hp=max_hp,stats=jsonb_set(jsonb_set(stats-'srd521_gentle_repose'-'`+srd521.SpeakDeadTargetKey+`'-'`+srd521.ResurrectionKey+`'-'`+game.SuffocationKey+`'`+game.ClearedBody+`,'{srd521,armor}','"none"'::jsonb),'{srd521,shield}','false'::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND stats#>'{srd521_death_saves,dead}'='true'::jsonb`, who, campaign); err != nil {
		return nil, "", err
	}
	if err := errors.Join(
		saveDeathSaves(ctx, tx, campaign, who, srd521.DeathSaves{}),
		saveConditions(ctx, tx, campaign, who, game.Conditions{}),
		saveExhaustion(ctx, tx, campaign, who, nil, srd521.Exhaustion{}),
	); err != nil {
		return nil, "", err
	}
	if err := restoreBody(ctx, tx, campaign, who); err != nil {
		return nil, "", err
	}
	var hp int
	if err := tx.QueryRow(ctx, `UPDATE player_characters SET hp=max_hp,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 RETURNING hp`, who, campaign).Scan(&hp); err != nil {
		return nil, "", err
	}
	if err := game.MakeTrip(ctx, tx, campaign, who, m.Location, nil); err != nil {
		return nil, "", err
	}
	outcome := fmt.Sprintf("%s wakes in the clone, in %s, with %d Hit Points and none of their equipment. Nothing brings the old body back to life", m.Clone.Name, m.Place, hp)
	if left != nil {
		outcome += ". It lies in " + left.Place + " with what it carried: " + strings.Join(names, ", ")
	}
	return left, outcome, nil
}

// restoreBody ends everything that lowered a living character's Hit Point maximum and
// ability scores.
func restoreBody(ctx context.Context, tx pgx.Tx, campaign, who uuid.UUID) error {
	_, _, stats, _, err := lockedCharacter(ctx, tx, campaign, who)
	if err != nil {
		return err
	}
	maxima, err := srd521.DecodeHPMaxReductions(stats)
	if err != nil {
		return err
	}
	for _, one := range maxima {
		if _, _, err := restoreHPMaximum(ctx, tx, campaign, who, one.ID); err != nil {
			return err
		}
	}
	scores, err := srd521.DecodeAbilityReductions(stats)
	if err != nil {
		return err
	}
	restored := map[string]bool{}
	for _, one := range scores {
		if restored[one.Ability] {
			continue
		}
		restored[one.Ability] = true
		if _, err := restoreAbilityScore(ctx, tx, campaign, who, nil, one.Ability); err != nil {
			return err
		}
	}
	return nil
}

// openVessel gives the caster the empty vessel back when they are where it stands, and
// says where it is otherwise.
func openVessel(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, m game.StoryMagic) (string, error) {
	if m.Clone.Vessel == uuid.Nil {
		return "", nil
	}
	tag, err := tx.Exec(ctx, `UPDATE items i SET quantity=i.quantity+1,updated_at=clock_timestamp() FROM player_characters p WHERE i.id=$1 AND i.campaign_id=$2 AND i.player_character_id=$3 AND p.id=$3 AND p.campaign_id=$2 AND p.current_location_id=$4`, m.Clone.Vessel, campaign, caster, m.Location)
	if err != nil {
		return "", fmt.Errorf("take the vessel back: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ". The empty vessel stands in " + m.Place, nil
	}
	return ". The empty vessel is yours again", nil
}
