package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// project casts Astral Projection: everybody's body stays behind, and the astral forms go
// to the Astral Plane.
func (t *traveller) project(story *game.StoryPlan, slot int) error {
	if story.Astral == nil || t.pc.CurrentLocationID == nil || activeEncounter(t.encounter) {
		return ErrActionRefresh
	}
	for _, share := range story.Astral.Uses {
		if err := guarded(t.ctx, t.tx, `UPDATE items SET quantity=quantity-$5,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity=$4 AND quantity>=$5`,
			share.ID, t.campaign, t.pc.ID, share.Quantity, share.Take); err != nil {
			return err
		}
	}
	if stays, err := t.caged(); err != nil || stays {
		return err
	}
	to, err := t.destination()
	if err != nil {
		return err
	}
	now := t.receipt.TimeAfter
	cast := game.StoryMagic{Cast: t.action, Spell: t.spell.ID, Slot: slot, Location: *t.pc.CurrentLocationID, Place: story.Place, At: now, Astral: game.AstralCompany(t.pc, t.plan.Who)}
	for _, one := range cast.Astral {
		if err := game.ProjectAstral(t.ctx, t.tx, t.campaign, t.pc.ID, cast, one); err != nil {
			return err
		}
	}
	if err := t.arrive(to, "your body stays behind in "+story.Place+", in suspended animation. Your astral form is "+srd521.InPlane(to.Plane)+" now, in or near "); err != nil {
		return err
	}
	return game.AddStoryMagic(t.ctx, t.tx, t.campaign, t.pc.ID, now, cast)
}

// settleAstral puts everybody back into their body whose astral form is over, and says so.
// In a fight those are out of it: their bodies are elsewhere.
func settleAstral(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) ([]game.AstralReturn, string, error) {
	back, said, err := game.SettleAstral(ctx, tx, campaign)
	if err != nil || len(back) == 0 {
		return nil, "", err
	}
	for _, one := range back {
		if one.Party && one.Down {
			if _, err := ApplyConditionChange(ctx, tx, campaign, one.ID, nil, srd521.ConditionChange{Condition: srd521.ConditionUnconscious, Apply: true}, dice); err != nil {
				return nil, "", err
			}
		}
		if encounter == nil {
			continue
		}
		if !one.Party {
			encounter.DepartPlane(one.ID)
			continue
		}
		if err := otherBody(ctx, tx, campaign, one.ID, encounter); err != nil {
			return nil, "", err
		}
	}
	return back, " " + said, nil
}

// otherBody takes the player out of a fight whose body isn't the one that fought any more.
// What the encounter knew about the player was about that one.
func otherBody(ctx context.Context, tx pgx.Tx, campaign, player uuid.UUID, encounter *combat.Encounter) error {
	i := slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.Player && a.ID == player })
	if i < 0 {
		return nil
	}
	var stats []byte
	var hp, maxHP int
	if err := tx.QueryRow(ctx, `SELECT stats,hp,max_hp FROM player_characters WHERE id=$1 AND campaign_id=$2`, player, campaign).Scan(&stats, &hp, &maxHP); err != nil {
		return fmt.Errorf("read the character's other body: %w", err)
	}
	conditions, err := srd521.DecodeConditions(stats)
	if err != nil {
		return err
	}
	a := &encounter.Actors[i]
	a.HP, a.MaxHP, a.Conditions = hp, maxHP, conditions
	encounter.Depart()
	return nil
}

// wokeAt is, in a story tool's result, where the character woke whose astral form is over.
const wokeAt = "woke_at_location_id"

// settleAstralTool is settleAstral after a story tool of the character. The note goes to the
// storyteller with the tool's result. It reports whether there is one.
func (e *Engine) settleAstralTool(ctx context.Context, tx pgx.Tx, campaign, character uuid.UUID, result *tools.ToolResult) (bool, error) {
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil || activeEncounter(encounter) {
		return false, err
	}
	var dice srd521.Dice = actionDice{}
	if e.actionDice != nil {
		dice = e.actionDice
	}
	back, told, err := settleAstral(ctx, tx, campaign, nil, dice)
	if err != nil || told == "" {
		return false, err
	}
	if result.Data == nil {
		result.Data = map[string]any{}
	}
	result.Data["astral_projection"] = strings.TrimSpace(told)
	if slices.ContainsFunc(back, func(r game.AstralReturn) bool { return r.ID == character }) {
		var at *uuid.UUID
		if err := tx.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`, character, campaign).Scan(&at); err != nil {
			return false, fmt.Errorf("read where the character woke: %w", err)
		}
		if at != nil {
			result.Data[wokeAt] = at.String()
		}
	}
	return true, nil
}
