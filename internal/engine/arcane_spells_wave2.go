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

// powerWordStunSlowFeet takes a creature's whole Speed: Power Word Stun sets a
// stronger creature's Speed to 0 until the start of the caster's next turn.
const powerWordStunSlowFeet = 1000

// creatureDown reports a creature at 0 Hit Points or dead.
func creatureDown(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID) bool {
	var down bool
	err := tx.QueryRow(ctx, `SELECT NOT alive OR COALESCE(hp,0)<=0 FROM npcs WHERE id=$1 AND campaign_id=$2`, id, campaignID).Scan(&down)
	return err == nil && down
}

// confirmRays resolves Scorching Ray and Eldritch Blast: one spell attack for
// each ray or beam, in order, each at its own creature. One at a creature an
// earlier one already downed is spent with no effect; none is aimed again.
func confirmRays(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	count, word := srd521.StrikeCount(srd521.ScorchingRaySpell, r.SlotLevel), "ray"
	if plan.Spell.ID == srd521.EldritchBlastSpell {
		count, word = srd521.EldritchBlastBeams(plan.Level), "beam"
	}
	if len(targets) != count {
		return ErrActionRefresh
	}
	down := map[uuid.UUID]bool{}
	for i, t := range targets {
		if t.Kind != "creature" {
			return ErrActionRefresh
		}
		if down[t.ID] {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("%s %d: it is already down, so the %s is spent with no effect", word, i+1, word)})
			continue
		}
		if _, err := confirmSpellAttack(ctx, tx, campaignID, pc, sheet, plan, t, encounter, request, r, dice); err != nil {
			return err
		}
		last := &r.Results[len(r.Results)-1]
		last.Outcome = fmt.Sprintf("%s %d: %s", word, i+1, last.Outcome)
		down[t.ID] = creatureDown(ctx, tx, campaignID, t.ID)
	}
	return nil
}

// confirmMissiles resolves Magic Missile: every dart strikes at once, never
// misses and deals 1d4 + 1 Force. The darts at one creature are one damage
// instance.
func confirmMissiles(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if len(targets) != srd521.StrikeCount(srd521.MagicMissileSpell, r.SlotLevel) {
		return ErrActionRefresh
	}
	faces, err := srd521.RollMissiles(len(targets), dice)
	if err != nil {
		return err
	}
	type pile struct {
		target game.CohortTarget
		darts  int
		damage int
	}
	var piles []*pile
	for i, t := range targets {
		if t.Kind != "creature" {
			return ErrActionRefresh
		}
		var p *pile
		for _, existing := range piles {
			if existing.target.ID == t.ID {
				p = existing
			}
		}
		if p == nil {
			p = &pile{target: t}
			piles = append(piles, p)
		}
		p.darts++
		// Empowered Evocation or Elemental Affinity adds to one dart's roll.
		damage := srd521.MissileDamage(faces[i]) + srd521.TakeDamageBonus(dice, "force")
		p.damage += damage
		r.Total += damage
	}
	r.Dice = faces
	for _, p := range piles {
		h, err := damageAreaTarget(ctx, tx, campaignID, p.target.ID, false, []srd521.DamagePart{{Type: "force", Amount: p.damage}}, "missile-"+request.ActionID.String(), encounter, dice)
		if err != nil {
			return err
		}
		word := "darts"
		if p.darts == 1 {
			word = "dart"
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: p.target.ID.String(), Target: p.target.Name, Outcome: fmt.Sprintf("%d %s hit: takes %d force damage", p.darts, word, h.Taken) + h.Note, HPBefore: h.HPBefore, HPAfter: h.HPAfter})
	}
	return nil
}

// scheduleAreaLater schedules the damage a creature that failed an area spell's
// save takes at the end of its next turn (Vitriolic Sphere). It returns the
// receipt text. Only a creature the encounter tracks has a known turn.
func scheduleAreaLater(encounter *combat.Encounter, area srd521.AreaSpell, spellID string, pc domain.PlayerCharacter, t game.CohortTarget, request PreparedAction, slot int) (string, error) {
	later := area.Later
	if encounterActor(encounter, t.ID) == nil {
		return fmt.Sprintf("; its later %dd%d %s damage needs the creature's turns, which no encounter tracks here, so it does not apply", later.Count, later.Sides, later.Type), nil
	}
	event := srd521.DelayedDamage{CastID: request.ActionID.String(), Spell: spellID, CasterID: pc.ID.String(), TargetID: t.ID.String(), Target: t.Name, DamageType: later.Type, Slot: slot}
	if _, err := encounter.ScheduleTargetTurnEnd(event); err != nil {
		return fmt.Sprintf("; its next turn can't be found, so the later %dd%d %s damage does not apply", later.Count, later.Sides, later.Type), nil
	}
	return fmt.Sprintf("; %dd%d more %s damage waits for the end of its next turn", later.Count, later.Sides, later.Type), nil
}

// applyLastingAreaCondition gives a creature that failed an area spell's save
// the spell's condition for its span, with the same save repeated at the end of
// each of its turns (Sunburst's Blinded). A creature the encounter doesn't track
// has no turns to end it, so the receipt says so and nothing is saved.
func applyLastingAreaCondition(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, area srd521.AreaSpell, spellID string, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, dc int, dice srd521.Dice) (string, error) {
	if encounterActor(encounter, t.ID) == nil {
		return fmt.Sprintf("; it has the %s condition for up to 1 minute (no turn order is tracked for it here)", area.Condition), nil
	}
	instance := srd521.ConditionInstance{ID: spellID + ":" + request.ActionID.String(), Condition: area.Condition, Source: area.Source}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
	if err != nil {
		return "", err
	}
	if !applied.Applied {
		return fmt.Sprintf("; it is immune to the %s condition", area.Condition), nil
	}
	encounter.StartAffliction(combat.Affliction{CastID: request.ActionID.String(), Spell: spellID, CasterID: pc.ID, TargetID: t.ID, InstanceID: instance.ID, Source: instance.Source, Ability: area.Ability, DC: dc}, area.ConditionSeconds/6)
	return fmt.Sprintf("; it has the %s condition for up to 1 minute and saves again at the end of each of its turns", area.Condition), nil
}

// tentacleInstance is the Restrained instance a failed Black Tentacles save
// gives: its ID carries the cast, which the escape check reads from the zone.
func tentacleInstance(castID string) srd521.ConditionInstance {
	return srd521.ConditionInstance{ID: srd521.BlackTentaclesSpell + ":" + castID, Condition: srd521.ConditionRestrained, Source: srd521.BlackTentaclesSource}
}

// applyTentacles Restrains a creature that failed Black Tentacles' save, until
// the spell ends or it frees itself with a Strength (Athletics) check. The spell
// needs an active encounter, which prepares every creature as an actor.
func applyTentacles(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, t game.CohortTarget, encounter *combat.Encounter, castID string, dice srd521.Dice) (string, error) {
	if encounterActor(encounter, t.ID) == nil {
		return "", ErrActionRefresh
	}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, tentacleInstance(castID), dice)
	if err != nil {
		return "", err
	}
	if !applied.Applied {
		return "; it is immune to the restrained condition", nil
	}
	if encounter.Active().ID == t.ID {
		encounter.StopIfPinned()
	}
	return "; it has the restrained condition until the spell ends or it frees itself with a Strength (Athletics) check", nil
}
