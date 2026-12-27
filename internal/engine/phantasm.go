package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// phantasmHarm is what one strike of a dangerous phantasm did.
type phantasmHarm struct {
	*hurt
	rolls []int
	total int
}

// phantasmStrikes deals a phantasm's damage to the creature that perceives it.
func phantasmStrikes(ctx context.Context, tx pgx.Tx, campaignID, target uuid.UUID, encounter *combat.Encounter, cast string, dice srd521.Dice) (*phantasmHarm, error) {
	rolls, total, err := srd521.RollPhantasm(dice)
	if err != nil {
		return nil, err
	}
	h, err := damageAreaTarget(ctx, tx, campaignID, target, false, []srd521.DamagePart{{Type: "psychic", Amount: total}}, "phantasm-"+cast, encounter, dice)
	if err != nil {
		return nil, err
	}
	return &phantasmHarm{hurt: h, rolls: rolls, total: total}, nil
}

// phantasmTurn has a dangerous phantasm hurt its creature as the caster's turn
// starts. On the turn of the casting the casting itself does.
func (r *emanationRun) phantasmTurn(ctx context.Context, encounter *combat.Encounter) error {
	if !activeEncounter(encounter) || encounter.AlertSwap {
		return nil
	}
	caster := encounter.Active().ID
	for _, a := range slices.Clone(encounter.Afflictions) {
		actor := encounterActor(encounter, a.TargetID)
		if a.Spell != srd521.PhantasmalForceSpell || a.CasterID != caster || !srd521.PhantasmHurts(a.Choice) || actor == nil || actor.HP <= 0 || encounter.Away(a.TargetID) {
			continue
		}
		name := actor.Name
		harm, err := phantasmStrikes(ctx, r.tx, r.campaignID, a.TargetID, encounter, a.CastID, r.dice)
		if err != nil {
			return err
		}
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("The phantasm hurts %s for %d psychic damage as your turn starts%s.", name, harm.Taken, harm.Note))
		if !activeEncounter(encounter) {
			return nil
		}
	}
	return nil
}

// leavesPhantasm has the active creature get away from a phantasm that stands in
// its place, with the movement its turn has left.
func (r *emanationRun) leavesPhantasm(ctx context.Context, encounter *combat.Encounter) error {
	if !activeEncounter(encounter) || encounter.Active().Player || encounter.Active().Ally || encounter.Active().HP <= 0 {
		return nil
	}
	foe := encounter.Active().ID
	stands := func() bool {
		a := encounter.Phantasm(foe)
		return a != nil && a.Choice == srd521.PhantasmStands
	}
	if !stands() {
		return nil
	}
	name := encounter.Active().Name
	out := encounter.LeavesPhantasm(foe, encounter.Budget.Moved)
	for !out && encounter.Budget.Commanded == "" && !encounter.Active().IsIncapacitated() && encounter.Spend(foe, combat.EncounterMove) == nil {
		out = encounter.LeavesPhantasm(foe, 5)
		if err := r.stepped(ctx, encounter, srd521.TriggerCreatureEnters); err != nil || !activeEncounter(encounter) || encounter.Active().ID != foe {
			return err
		}
	}
	if out {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s gets away from the phantasm, which hurts it no longer.", name))
	}
	return nil
}

// phantasmStudied is the turn of a creature that examines the phantasm it
// perceives. It reports whether that took its action.
func (r *emanationRun) phantasmStudied(ctx context.Context, encounter *combat.Encounter) (bool, error) {
	a := encounter.Phantasm(encounter.Active().ID)
	if a == nil || a.Order != srd521.PhantasmStudied {
		return false, nil
	}
	return r.studies(ctx, encounter, *a, a.DC, "examine the phantasm", "still takes it for real", "knows it for an illusion. Phantasmal Force ends.")
}

// studies is a Study action with which the active foe tries to end a spell that it
// is under: an Intelligence (Investigation) check against dc. A success ends the
// spell and its caster's concentration. A creature that can take no action, or
// follows another spell's command, doesn't try.
func (r *emanationRun) studies(ctx context.Context, encounter *combat.Encounter, spell combat.Affliction, dc int, to, fails, succeeds string) (bool, error) {
	foe := encounter.Active()
	if !encounter.Budget.Action || encounter.Budget.Turned || encounter.Budget.Commanded != "" || foe.IsIncapacitated() || foe.CantTakeActions() {
		return false, nil
	}
	check, ok := game.FoeCheck(encounter, foe.ID, "investigation", "int")
	if !ok {
		return false, nil
	}
	name := foe.Name
	rolled, err := foeChecks(ctx, r.tx, r.campaignID, encounter, "intelligence", check, dc, r.dice)
	if err != nil {
		return false, err
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: spell.CastID, Spell: spell.Spell, CreatureID: spell.TargetID.String(), Creature: name, Trigger: "action", Success: rolled.Success, SourceIDs: []string{spell.Source}}
	receipt.Reason = fmt.Sprintf("%s takes a Study action to %s, an Intelligence (Investigation) check, and %s.", name, to, fails)
	if rolled.Success {
		caster, err := r.readAreaCaster(ctx, encounter)
		if err != nil {
			return false, err
		}
		if c := caster.Build.Casting; c != nil && c.Concentration != nil && c.Concentration.ID == spell.CastID {
			c.Concentration = nil
			if err := saveCaster(ctx, r.tx, r.campaignID, caster.ID, &caster.Build, caster.HP); err != nil {
				return false, err
			}
		}
		encounter.EndAffliction(spell.TargetID, spell.CastID)
		receipt.Reason = fmt.Sprintf("%s takes a Study action to %s, an Intelligence (Investigation) check, and %s", name, to, succeeds)
	}
	r.areaSaves = append(r.areaSaves, receipt)
	return true, nil
}
