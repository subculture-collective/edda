package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

func EmpoweredDecisionPlan(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, spell srd521.CohortSpell) (*srd521.MetamagicPlan, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	if !srd521.SeekingDecisionSpell(spell.ID) || !srd521.CohortEntitledAt(&envelope.Build, pc.Level, spell.ID) {
		return nil, fmt.Errorf("Empowered Spell has no qualified damage source")
	}
	return srd521.PlanMetamagic(&envelope.Build, sheet, []string{srd521.EmpoweredDecision}, srd521.MetamagicCast{Spell: spell})
}
func prepareEmpoweredDecision(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, w *combat.RollWindow, enc *combat.Encounter, intent ActionIntent, lock bool) error {
	p := result.Preview
	refuse := func(reason string) { p.Available = false; p.Reason = reason }
	if w == nil || w.Empowered == nil || enc.Active().ID != pc.ID || intent.SlotLevel != 0 || intent.Skill != "" || intent.Ability != "" {
		refuse("Choose original Empowered Spell damage dice or accept damage.")
		return nil
	}
	source := w.Empowered
	indices, ok := srd521.EmpoweredChoiceIndices(intent.EntryID, len(w.Attack.DamageDice), source.Limit)
	if !ok {
		refuse("Choose distinct original damage dice, within the Charisma limit.")
		return nil
	}
	spell, known := srd521.CohortSpellByID(source.SpellID)
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if !known || err != nil || source.Level != pc.Level {
		refuse("The original spell source changed.")
		return nil
	}
	if len(indices) > 0 {
		if len(indices) > srd521.MetamagicCharismaLimit(sheet) {
			refuse("The Charisma limit changed.")
			return nil
		}
		if _, err = EmpoweredDecisionPlan(pc, sheet, spell); err != nil {
			refuse(err.Error())
			return nil
		}
	}
	if enc.Multi() || !enc.IsFoe(w.TargetID) || enc.Unseen(w.TargetID) {
		refuse("The original known target is no longer available.")
		return nil
	}
	space := enc.SpaceOf(w.TargetID)
	if space == nil || space.Validate() != nil || !*space.LineOfSight || space.Cover == "total" || *space.DistanceFeet > source.RangeFeet {
		refuse("The original known target is no longer available.")
		return nil
	}
	targets, err := readCohortCreatures(ctx, db, campaign, pc, cohortNeeds{rangeFeet: source.RangeFeet, visible: true}, lock)
	if err != nil {
		return err
	}
	for _, t := range targets {
		if t.ID != w.TargetID {
			continue
		}
		valid, err := attachDefense(ctx, db, campaign.ID, &t, lock)
		if err != nil {
			return err
		}
		if !valid {
			break
		}
		result.SeekingTarget = &t
		data, err := json.Marshal([]any{p.ExpectedRevision, source, w.Attack, t})
		if err != nil {
			return err
		}
		p.ExpectedRevision = fmt.Sprintf("empowered-decision-v1:%x", sha256.Sum256(data))
		break
	}
	if result.SeekingTarget == nil {
		refuse("The original known target is no longer available.")
		return nil
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.SourceIDs = []string{"srd-5.2.1:mechanic/sorcerer/metamagic/empowered-spell/reroll-up-to-charisma-modifier-damage-dice", "srd-5.2.1:mechanic/sorcerer/metamagic/empowered-spell/must-use-new-rolls"}
	p.Options = []string{fmt.Sprintf("Original %s damage dice %v. Accept the original damage without spending any further resource.", w.Attack.DamageType, w.Attack.DamageDice)}
	if len(indices) > 0 {
		p.Costs = []ActionCost{{ResourceID: srd521.ResourceSorceryPoints, Amount: 1}}
		p.Options = []string{fmt.Sprintf("Original %s damage dice %v. Replace the selected dice %s, keep every new face even if lower, spend one Sorcery Point. The original spell and action are already paid.", w.Attack.DamageType, w.Attack.DamageDice, intent.EntryID)}
	}
	return nil
}
