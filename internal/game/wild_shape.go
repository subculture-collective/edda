package game

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// isWildShapeAttack reports an intent that attacks with a Wild Shape form.
func isWildShapeAttack(intent ActionIntent) bool {
	return intent.Kind == combat.EncounterWildShape && strings.HasPrefix(intent.EntryID, srd521.WildShapeAttackPrefix)
}

// prepareWildShape previews a Druid's Wild Shape on the player's
// encounter turn: take or replace a known form, leave it (each a Bonus
// Action), or attack with the form's action. It rolls nothing.
func prepareWildShape(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, result *StoredAction, p *ActionPreview) {
	if isFormAttack(intent) {
		prepareFormAttack(pc, intent, encounter, p)
		return
	}
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || !srd521.HasFeature(sheet, srd521.FeatureWildShape) {
		unavailable("Wild Shape needs a Druid of level 2 or more with a known form.")
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Wild Shape requires your active encounter turn.")
		return
	}
	now := result.Clock
	source := "srd-5.2.1:character/feature/druid/wild-shape"
	p.Modifier = nil
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{source}
	if isWildShapeAttack(intent) {
		actionID, primal, ok := srd521.ParseWildShapeAttackEntry(intent.EntryID)
		if !ok {
			unavailable("Choose one of your form's actions.")
			return
		}
		action, attacks, err := srd521.WildShapeAttacks(srd521.ActiveWildShape(envelope.Build, now), actionID)
		if err != nil {
			unavailable(err.Error())
			return
		}
		form := srd521.ActiveWildShape(envelope.Build, now).Form
		m, _, _ := srd521.WildShapeRecord(form)
		p.Options = []string{fmt.Sprintf("Wild Shape: your %s makes its %s action with the stat block's own attack bonus and damage.", m.Name, action.Name)}
		for _, a := range attacks {
			w := a.Attack
			p.Options = append(p.Options, fmt.Sprintf("%s: %+d to hit, reach %d feet; a hit deals %dd%d %+d %s damage.", a.Name, w.Bonus, w.Reach, w.Damage.Dice, w.Damage.Sides, w.Damage.Modifier, w.DamageType))
		}
		if form != srd521.RidingHorseForm {
			p.Options = append(p.Options, "A hit on a creature within the stat block's size limit gives it the Prone condition. Pack Tactics is not applied: no ally of yours is declared next to the target.")
		}
		p.SourceIDs = append(p.SourceIDs, m.ID)
		if primal != "" {
			if !srd521.HasFeature(sheet, srd521.FeaturePrimalStrike) {
				unavailable("Primal Strike needs a Druid of level 7 or higher that chose it for Elemental Fury.")
				return
			}
			p.Options = append(p.Options, fmt.Sprintf("Primal Strike: once on your turn, the first hit of this action deals an extra %dd8 %s damage, doubled on a Critical Hit.", srd521.PrimalStrikeDice(pc.Level), primal))
			p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/druid/elemental-fury")
		}
		if srd521.KnockOutEntry(intent.EntryID) {
			p.Options = append(p.Options, srd521.KnockOutPreview())
			p.SourceIDs = append(p.SourceIDs, srd521.KnockOutSources()...)
		}
		if p.Options, p.SourceIDs, err = withAttackConditions(encounter, p.Options, p.SourceIDs); err != nil {
			unavailable(err.Error())
			return
		}
		p.Costs = []ActionCost{{ResourceID: "attack-action", Amount: 1}}
		return
	}
	p.Targets = []ActionTarget{}
	if !encounter.Budget.BonusAction {
		unavailable("Your Bonus Action is already spent this turn.")
		return
	}
	if intent.EntryID == srd521.WildShapeEndEntry {
		s := srd521.ActiveWildShape(envelope.Build, now)
		if s == nil {
			unavailable("You are not in a Wild Shape form.")
			return
		}
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
		p.Options = []string{"Leave your Wild Shape form with a Bonus Action. Your Hit Points stay as they are, no use comes back, and your own Armor Class and Speed return."}
		return
	}
	if encounter.HeldTrue(pc.ID) {
		unavailable(srd521.MoonbeamHolds)
		return
	}
	if reason := srd521.WildShapeReason(envelope.Build, sheet, intent.EntryID, now); reason != "" {
		unavailable(reason)
		return
	}
	form, equipment, _ := srd521.ParseWildShapeEntry(intent.EntryID)
	m, _, _ := srd521.WildShapeRecord(form)
	hours, level := srd521.WildShapeTerms(sheet)
	p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.FeatureWildShape, Amount: 1}}
	p.SourceIDs = append(p.SourceIDs, m.ID, srd521.TempHPSource)
	p.Options = []string{
		fmt.Sprintf("Wild Shape: with a Bonus Action, spend one use and become a %s for %d hours, until campaign second %d, or until you leave the form, use Wild Shape again, have the Incapacitated condition or die.", m.Name, hours, now+hours*3600),
		fmt.Sprintf("You gain %d Temporary Hit Points (your Druid level); pools never add together. Your Armor Class becomes %d and your Speed %d feet; your Hit Points, mental scores and class features stay. %s", level, m.AC, m.Speeds["walk"], srd521.WildShapeCastingNote(level)),
	}
	if equipment == srd521.EquipmentFall {
		p.Options = append(p.Options, "Your equipped items fall in your space: they are unequipped and stay yours.")
	} else {
		p.Options = append(p.Options, "Your equipment merges into the form and has no effect while you are in it.")
	}
	if s := srd521.ActiveWildShape(envelope.Build, now); s != nil {
		p.Options = append(p.Options, "Your current form ends and the new one replaces it.")
	}
}

// wildShapeGate names why a Druid in a Wild Shape form can't take intent, or
// "": it casts no spells and fights with the form's actions, not with weapons
// or its own Unarmed Strike.
func wildShapeGate(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter, intent ActionIntent) (string, error) {
	if intent.Kind != srd521.SpellCast && intent.Kind != srd521.MartialAttack && intent.Kind != combat.EncounterUnarmed {
		return "", nil
	}
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build == nil || envelope.Build.Features == nil || envelope.Build.Features.WildShape == nil {
		return "", nil
	}
	now, err := ReadSpellClock(ctx, database, campaignID)
	if err != nil || srd521.ActiveWildShape(envelope.Build, now) == nil {
		return "", err
	}
	if intent.Kind == srd521.SpellCast {
		return srd521.BeastSpellsReason(pc.Level, intent.EntryID), nil
	}
	return "In a Wild Shape form you attack with the form's actions, not with weapons or your own Unarmed Strike.", nil
}
