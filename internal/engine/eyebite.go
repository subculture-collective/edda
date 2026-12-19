package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmEyebite commits exactly one visible creature's Wisdom save. Successes
// remain in the casting's ledger, while failed creatures stay eligible for a
// later Magic-action target choice.
func confirmEyebite(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, sheet *srd521.CharacterSheet, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if !activeEncounter(encounter) || len(targets) != 1 || build == nil || build.Casting == nil || build.Casting.SpellCohort == nil || r.After == nil {
		return ErrActionRefresh
	}
	mode := plan.Choice
	retargetMode, retarget := srd521.EyebiteRetargetChoice(mode)
	if retarget {
		mode = retargetMode
	}
	if !srd521.EyebiteChoice(mode) {
		return ErrActionRefresh
	}
	fixture := build.Casting.SpellCohort
	ledger := fixture.Eyebite
	castID := request.ActionID.String()
	if retarget {
		if encounter.Active() == nil || encounter.Active().ID != pc.ID || !ledger.Live(build.Casting.Concentration, r.TimeAfter) {
			return ErrActionRefresh
		}
		castID = ledger.CastID
	} else {
		ledger = &srd521.EyebiteLedger{CastID: castID, StartedAt: r.After.StartedAt, ExpiresAt: r.After.ExpiresAt}
		fixture.Eyebite = ledger
	}
	t := targets[0]
	if t.Kind != "creature" || encounterActor(encounter, t.ID) == nil || t.Defense == nil || (retarget && slices.Contains(ledger.Succeeded, t.ID.String())) {
		return ErrActionRefresh
	}
	if sheet == nil {
		return ErrActionRefresh
	}
	saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "wisdom", t.Cover, srd521.SpellSaveDC(sheet), encounter)
	if err != nil {
		return err
	}
	saved, err := saver.Save.Resolve(dice)
	if err != nil {
		return err
	}
	if saved {
		if !slices.Contains(ledger.Succeeded, t.ID.String()) {
			ledger.Succeeded = append(ledger.Succeeded, t.ID.String())
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: saveWord(true, "wisdom") + ": Eyebite has no effect on it, and this casting cannot target it again"})
		return saveCaster(ctx, tx, campaignID, pc.ID, build, pc.HP)
	}
	instance, ok := srd521.EyebiteCondition(castID, t.ID.String(), mode)
	if !ok {
		return ErrActionRefresh
	}
	actor := encounterActor(encounter, t.ID)
	if actor == nil {
		return ErrActionRefresh
	}
	if slices.ContainsFunc(actor.Instances, func(existing srd521.ConditionInstance) bool { return existing.ID == instance.ID }) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: saveWord(false, "wisdom") + ": it remains " + instance.Condition + " from this Eyebite casting"})
		return saveCaster(ctx, tx, campaignID, pc.ID, build, pc.HP)
	}
	wasProne := actor.Prone
	switch mode {
	case srd521.EyebitePanicked:
		instance.Creator = pc.ID.String()
	case srd521.EyebiteAsleep:
		// Unconscious requires Prone. Waking up does not stand the creature.
		actor.Prone = true
	}
	applied, err := ApplyConditionInstance(ctx, tx, campaignID, t.ID, encounter, instance, dice)
	if err != nil {
		return err
	}
	if !applied.Applied {
		actor.Prone = wasProne
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: saveWord(false, "wisdom") + ": it is immune to the " + instance.Condition + " condition"})
		return saveCaster(ctx, tx, campaignID, pc.ID, build, pc.HP)
	}
	if mode == srd521.EyebitePanicked {
		encounter.AddTurnEffect(combat.TurnEffect{ID: castID, Kind: combat.TurnEffectEyebitePanicked, Spell: srd521.EyebiteSpell, CasterID: pc.ID, TargetID: t.ID, Choice: instance.ID, Concentration: true}, srd521.EncounterRoundsPerMinute)
	} else {
		endsOnDamage := mode == srd521.EyebiteAsleep
		encounter.StartAffliction(combat.Affliction{CastID: castID + ":" + mode, Spell: srd521.EyebiteSpell, CasterID: pc.ID, TargetID: t.ID, InstanceID: instance.ID, Source: instance.Source, DamageEnds: endsOnDamage, Concentration: true}, srd521.EncounterRoundsPerMinute)
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("%s: it is %s while you concentrate, up to 1 minute", saveWord(false, "wisdom"), instance.Condition)})
	return saveCaster(ctx, tx, campaignID, pc.ID, build, pc.HP)
}
