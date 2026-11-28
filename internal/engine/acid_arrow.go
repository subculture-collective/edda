package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func isAcidArrow(intent game.ActionIntent) bool {
	return intent.Kind == srd521.SpellCast && intent.EntryID == srd521.AcidArrowSpell
}

// preparedTarget returns only a target revalidated in this preparation.
func preparedTarget(prepared *game.StoredAction, id uuid.UUID) *game.MartialTarget {
	for i := range prepared.Targets {
		if prepared.Targets[i].ID == id {
			return &prepared.Targets[i]
		}
	}
	return nil
}

// targetArmorClass is a fixture target's Armor Class against the player: its
// pinned or ordinary value, Shield of Faith and the declared cover.
func targetArmorClass(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, target *game.MartialTarget, now int) (int, error) {
	ac := 10
	if target.Bandit != nil {
		m, _, err := target.Bandit.Record()
		if err != nil {
			return 0, ErrActionRefresh
		}
		ac = m.AC
	}
	if target.Beast != nil {
		m, err := target.Beast.Pinned()
		if err != nil {
			return 0, ErrActionRefresh
		}
		ac = m.AC
	}
	faith, err := game.ReadFaithEffect(ctx, tx, campaignID, target.ID, now)
	if err != nil {
		return 0, err
	}
	if faith != nil {
		ac += 2
	}
	return ac + target.Space.CoverBonus(), nil
}

func damageCreature(ctx context.Context, tx pgx.Tx, campaignID, creatureID uuid.UUID, damage int) (int, error) {
	var hp int
	err := tx.QueryRow(ctx, `UPDATE npcs SET hp=GREATEST(0,hp-$1),alive=(hp-$1>0),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 RETURNING hp`, damage, creatureID, campaignID).Scan(&hp)
	return hp, err
}

// confirmAcidArrow rolls the attack, applies the immediate damage, spends the
// slot and, after a hit, saves exactly one event for the end of the target's
// next turn, all inside the confirmation transaction.
func confirmAcidArrow(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (*srd521.AcidArrowReceipt, error) {
	target := preparedTarget(prepared, request.TargetID)
	if target == nil || encounter == nil || encounter.Status != "active" {
		return nil, ErrActionRefresh
	}
	ac, err := targetArmorClass(ctx, tx, campaignID, target, prepared.Clock)
	if err != nil {
		return nil, err
	}
	bless, err := game.BlessCastID(ctx, tx, campaignID, pc.ID, prepared.Clock)
	if err != nil {
		return nil, err
	}
	cast, err := srd521.ResolveAcidArrow(sheet, request.Intent.SlotLevel, ac, srd521.IncomingAttack{Disadvantage: game.AcidArrowDisadvantage(encounter), AttackerBless: bless}, dice)
	if err != nil {
		return nil, ErrActionRefresh
	}
	cast.Attack.TargetID, cast.Attack.Target = target.ID.String(), target.Name
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,wizard,level_2_slots}',to_jsonb($1::int)),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, cast.SlotsAfter, pc.ID, campaignID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, ErrActionRefresh
	}
	if cast.Hit() {
		// Scheduled before the damage: a target it defeats ends the encounter,
		// which then closes the event instead of applying it.
		event, err := encounter.ScheduleTargetTurnEnd(srd521.DelayedDamage{CastID: request.ActionID.String(), Spell: srd521.AcidArrowSpell, CasterID: pc.ID.String(), TargetID: target.ID.String(), Target: target.Name, DamageType: cast.Attack.DamageType})
		if err != nil {
			return nil, ErrActionRefresh
		}
		cast.Delayed = &event
	}
	hp, err := damageCreature(ctx, tx, campaignID, target.ID, cast.Attack.Damage)
	if err != nil {
		return nil, err
	}
	encounter.SetHP(target.ID, hp)
	return cast, nil
}

func acidArrowNarrative(caster string, cast *srd521.AcidArrowReceipt) string {
	a := cast.Attack
	narrative := fmt.Sprintf("%s casts Acid Arrow at %s: %s (total %d), %d acid damage. One level 2 slot spent; %d remain.", caster, a.Target, a.Outcome, a.Total, a.Damage, cast.SlotsAfter)
	if note := a.RollNote(); note != "" {
		narrative += " " + note
	}
	if cast.Delayed != nil {
		narrative += fmt.Sprintf(" 2d4 more acid damage waits for the end of %s's next turn.", a.Target)
	}
	return narrative
}

// settleDelayed resolves each delayed event whose turn has ended and, once
// the encounter is over, closes those still waiting.
func settleDelayed(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) ([]srd521.DelayedDamage, error) {
	return encounter.SettleDelayed(func(event srd521.DelayedDamage) (srd521.DelayedDamage, error) {
		resolved, err := srd521.ResolveDelayedAcid(event, dice)
		if err != nil {
			return event, err
		}
		target, err := uuid.Parse(resolved.TargetID)
		if err != nil {
			return event, err
		}
		hp, err := damageCreature(ctx, tx, campaignID, target, resolved.Damage)
		if err != nil {
			return event, err
		}
		encounter.SetHP(target, hp)
		return resolved, nil
	})
}

// PreviewAcidArrow prepares the campaign owner's one isolated Wizard fixture
// for the TUI. With none or several it refuses rather than choosing one.
func (e *Engine) PreviewAcidArrow(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	var casters []uuid.UUID
	if err := e.baseDB.QueryRow(ctx, `SELECT ARRAY(SELECT p.id FROM player_characters p JOIN campaigns c ON c.id=p.campaign_id WHERE c.id=$1 AND p.user_id=c.created_by AND p.status='active' AND p.stats#>>'{srd521,class}'='wizard' ORDER BY p.id)`, campaignID).Scan(&casters); err != nil {
		return nil, err
	}
	if len(casters) != 1 {
		return &game.ActionPreview{Reason: "Acid Arrow is not available: this campaign needs exactly one isolated Wizard fixture."}, nil
	}
	c, pc, err := game.ReadActionSnapshot(ctx, e.baseDB, campaignID, casters[0], uuid.Nil, false)
	if err != nil {
		return nil, err
	}
	prepared, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, game.ActionIntent{ActorID: pc.ID, Kind: srd521.SpellCast, EntryID: srd521.AcidArrowSpell, SlotLevel: srd521.AcidArrowSlotLevel}, false)
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}
