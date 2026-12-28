package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmCoverage4 resolves a fourth-wave spell that lives on the caster in the
// encounter. Flame Blade's blade is a turn effect that ends with the caster's
// Concentration; a strike is a melee spell attack with no slot, and letting go
// of the blade or calling it back leaves the spell and its Concentration alone.
func confirmCoverage4(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, sheet *srd521.CharacterSheet, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	plan := prepared.Cohort
	if plan.Spell.ID == srd521.FeatherFallSpell {
		return confirmFeatherFall(ctx, tx, campaignID, pc, targets, request, r)
	}
	if !activeEncounter(encounter) || len(targets) != 1 || encounterActor(encounter, pc.ID) == nil || plan.Spell.ID != srd521.FlameBladeSpell {
		return ErrActionRefresh
	}
	t := targets[0]
	result := func(outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	switch plan.Choice {
	case "":
		if t.ID != pc.ID {
			return ErrActionRefresh
		}
		endConcentrationEffects(encounter)
		encounter.AddSelfSpell(combat.TurnEffect{ID: request.ActionID.String(), Kind: combat.TurnEffectFlameBlade, Spell: srd521.FlameBladeSpell, CasterID: pc.ID, TargetID: pc.ID, Concentration: true, Amount: r.SlotLevel}, 10*srd521.EncounterRoundsPerMinute)
		result(fmt.Sprintf("a fiery blade fills your free hand for up to 10 minutes while you concentrate, shedding Bright Light in a %d-foot radius and Dim Light %d feet further; strike with it as a Magic action", srd521.FlameBladeLightFeet, srd521.FlameBladeLightFeet))
	case srd521.CohortRelease:
		if !encounter.SetFlameBladeReleased(pc.ID, true) {
			return ErrActionRefresh
		}
		result("lets go of the blade, which disappears; the spell and your Concentration go on, and you can call it back with a Bonus Action")
	case srd521.CohortReinvoke:
		if !encounter.SetFlameBladeReleased(pc.ID, false) {
			return ErrActionRefresh
		}
		result("calls the blade back to its hand; no slot is spent")
	case srd521.CohortRepeat:
		if t.Kind != "creature" || encounterActor(encounter, t.ID) == nil || encounter.FlameBlade(pc.ID) == nil {
			return ErrActionRefresh
		}
		_, err := confirmSpellAttack(ctx, tx, campaignID, pc, sheet, plan, t, encounter, request, r, dice)
		return err
	default:
		return ErrActionRefresh
	}
	return nil
}

// applyWeird leaves Weird's terror on a creature that failed its Wisdom save and
// survived the damage: the Frightened condition from the spell, which the
// caster's Concentration owns, and a Wisdom save at the end of each of its
// turns. A creature the encounter doesn't track has no turn to repeat it on.
func applyWeird(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, dc int, dice srd521.Dice) string {
	if !activeEncounter(encounter) || encounterActor(encounter, t.ID) == nil {
		return "; it is Frightened while you concentrate, up to 1 minute (no turn order is tracked for it here)"
	}
	instance := srd521.ConditionInstance{ID: srd521.WeirdSpell + ":" + request.ActionID.String(), Condition: srd521.ConditionFrightened, Source: srd521.WeirdSource, Creator: pc.ID.String()}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
	switch {
	case err != nil:
		return "; the Frightened condition could not be applied"
	case !applied.Applied:
		return "; it is immune to the Frightened condition"
	}
	encounter.AddTurnEffect(combat.TurnEffect{ID: request.ActionID.String(), Kind: combat.TurnEffectWeird, Spell: srd521.WeirdSpell, CasterID: pc.ID, TargetID: t.ID, At: combat.TurnEnd, Ability: "wisdom", DC: dc, Dice: srd521.WeirdRepeatDice, Sides: srd521.WeirdRepeatSides, DamageType: "psychic", Choice: instance.ID, Concentration: true}, srd521.EncounterRoundsPerMinute)
	return fmt.Sprintf("; it has the Frightened condition while you concentrate, up to 1 minute, and at the end of each of its turns it saves again, taking %dd%d Psychic damage on a failure and ending the spell on itself on a success", srd521.WeirdRepeatDice, srd521.WeirdRepeatSides)
}

// weirdTurn is Weird at the end of its target's turn: a Wisdom save that ends
// the spell on the creature on a success and takes 5d10 Psychic damage on a
// failure.
func (r *emanationRun) weirdTurn(ctx context.Context, encounter *combat.Encounter, t combat.TurnEffect) error {
	a := encounterActor(encounter, t.TargetID)
	if a == nil || !slicesContainsInstance(a, t.Choice, srd521.WeirdSource) {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		return nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	saver, err := saverFor(ctx, r.tx, r.campaignID, t.CasterID, caster.Location, t.TargetID, t.Ability, "none", t.DC, encounter)
	if err != nil {
		return err
	}
	name := a.Name
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: t.ID, Spell: t.Spell, CreatureID: t.TargetID.String(), Creature: name, Trigger: srd521.ZoneTurnEnd, SourceIDs: []string{srd521.SourceID(t.Spell)}}
	if receipt.Success, err = saver.Save.Resolve(r.dice); err != nil {
		return err
	}
	if receipt.Success {
		encounter.EndTurnEffect(t.ID, t.TargetID)
		receipt.Reason = fmt.Sprintf("%s succeeds on the repeated Wisdom save: Weird ends on it.", name)
		r.areaSaves = append(r.areaSaves, receipt)
		return nil
	}
	rolls, total, err := srd521.RollCohortDice(t.Dice, t.Sides, r.dice)
	if err != nil {
		return err
	}
	hp, taken, resisted, err := damageCreature(ctx, r.tx, r.campaignID, t.TargetID, srd521.DamagePart{Type: t.DamageType, Amount: total}, encounter)
	if err != nil {
		return err
	}
	encounter.SetHP(t.TargetID, hp)
	receipt.Dice, receipt.Damage = rolls, taken
	receipt.Reason = fmt.Sprintf("%s fails the repeated Wisdom save and takes %d psychic damage (%s)%s.", name, taken, joinFaces(rolls), srd521.ResistanceNote(resisted))
	if hp <= 0 {
		encounter.EndTurnEffect(t.ID, t.TargetID)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return nil
}

func slicesContainsInstance(a *combat.EncounterActor, id, source string) bool {
	for _, i := range a.Instances {
		if i.ID == id && i.Source == source {
			return true
		}
	}
	return false
}

// applyGrease makes each standing creature in the ruled square save (Dexterity)
// when the grease appears. A creature that fails falls Prone; one the
// encounter doesn't track has no condition to keep, so the receipt says so.
func applyGrease(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, item *game.ItemCast, area srd521.AreaSpell, ruled *game.CohortArea, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	duration := "1 minute"
	if r.Metamagic.ExtendsSpell(srd521.GreaseSpell) {
		duration = "2 minutes"
	}
	if item != nil && item.Casting.Seconds > 0 {
		duration = srd521.TimeLeft(item.Casting.Seconds)
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Grease", Outcome: "nonflammable grease covers the ruled 10-foot square of ground, Difficult Terrain, for " + duration + "; a creature that enters first on a turn or ends its turn there saves or falls Prone; ruled in it: " + ruled.Names()})
	for _, t := range ruled.Creatures {
		a := encounterActor(encounter, t.ID)
		if a != nil && a.IsProne() {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: "is already Prone: no save"})
			continue
		}
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, area.Ability, t.Cover, dc, encounter)
		if err != nil {
			return err
		}
		saved, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		outcome := saveWord(saved, area.Ability)
		switch {
		case saved:
			outcome += ": it keeps its footing"
		case a == nil:
			outcome += ": it falls Prone (no turn order is tracked for it here)"
		case !a.FallProne():
			outcome += ": it is immune to Prone"
		default:
			outcome += ": it falls Prone"
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}

// applyTruth makes each creature in the ruled Sphere save (Charisma) when the
// zone appears: a creature that fails can't speak a deliberate lie while in it.
// The receipt is the caster's own account, which says who failed. It returns
// the creatures that failed.
func applyTruth(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, area srd521.AreaSpell, ruled *game.CohortArea, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) ([]uuid.UUID, error) {
	r.Results = append(r.Results, srd521.CohortResult{Target: "Zone of Truth", Outcome: "a shimmering 15-foot-radius Sphere of truth fills the ruled area for 10 minutes; a creature that enters first on a turn or starts its turn there saves; ruled in it: " + ruled.Names()})
	var bound []uuid.UUID
	for _, t := range ruled.Creatures {
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, area.Ability, t.Cover, dc, encounter)
		if err != nil {
			return nil, err
		}
		saved, err := saver.Save.Resolve(dice)
		if err != nil {
			return nil, err
		}
		outcome := saveWord(saved, area.Ability)
		switch {
		case saved:
			outcome += ": it is unaffected, and you know it"
		case encounterActor(encounter, t.ID) == nil:
			outcome += ": it can't speak a deliberate lie while in the Sphere, and you know it (no turn order is tracked for it here)"
		default:
			bound = append(bound, t.ID)
			outcome += ": it can't speak a deliberate lie while in the Sphere, and you know it; it is aware of the effect and may evade or refuse a question"
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return bound, nil
}

// groundLabel is the name of a Ground zone's spell.
func groundLabel(z *combat.SpellZone) string {
	if spell, ok := srd521.CohortSpellByID(z.Spell); ok {
		return spell.Label
	}
	return z.Spell
}

// confirmFeatherFall leaves the spell on each faller for 1 minute: when its
// declared fall resolves it lands without damage, and the effect ends. A
// target whose fall has already resolved makes the cast stale.
func confirmFeatherFall(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, targets []game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt) error {
	if len(targets) < 1 || len(targets) > srd521.FeatherFallTargets {
		return ErrActionRefresh
	}
	duration := srd521.FeatherFallSeconds
	extended := r.Metamagic.ExtendsSpell(srd521.FeatherFallSpell)
	if extended {
		duration = srd521.ExtendedOwnedSpellDuration(srd521.FeatherFallSpell)
	}
	effect, err := json.Marshal(srd521.FeatherFallEffect{Extended: extended, CastID: request.ActionID.String(), CasterID: pc.ID.String(), StartedAt: r.TimeAfter, ExpiresAt: r.TimeAfter + duration})
	if err != nil {
		return err
	}
	for _, t := range targets {
		if t.Kind == "creature" {
			return ErrActionRefresh
		}
		tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.FeatherFallKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND stats ? 'srd521_fall'`, effect, t.ID, campaignID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("descends %d feet each round for up to %d seconds: if it lands before the spell ends it takes no falling damage and doesn't fall Prone, and the spell ends for it", srd521.FeatherFallDescentFeet, duration)})
	}
	return nil
}
