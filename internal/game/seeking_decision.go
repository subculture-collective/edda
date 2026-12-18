package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// SeekingDecisionPlan prices the optional current choice on the actual
// isolated caster. It grants no casting entitlement and spends no slot.
func SeekingDecisionPlan(pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, spell srd521.CohortSpell) (*srd521.MetamagicPlan, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	if !srd521.SeekingDecisionSpell(spell.ID) || !srd521.CohortEntitledAt(&envelope.Build, pc.Level, spell.ID) {
		return nil, fmt.Errorf("Seeking Spell has no qualified source for this attack")
	}
	return srd521.PlanMetamagic(&envelope.Build, sheet, []string{"seeking-spell"}, srd521.MetamagicCast{Spell: spell})
}

func prepareSeekingDecision(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, w *combat.RollWindow, enc *combat.Encounter, intent ActionIntent, lock bool) error {
	p := result.Preview
	refuse := func(reason string) { p.Available = false; p.Reason = reason }
	if w == nil || w.Seeking == nil || enc.Active().ID != pc.ID || intent.SlotLevel != 0 || intent.Skill != "" || intent.Ability != "" || !slices.Contains(w.Options, intent.EntryID) {
		refuse("Choose one of the offered Seeking Spell decisions.")
		return nil
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.SourceIDs = []string{srd521.SeekingRerollSource, srd521.SeekingNewFaceSource}
	if intent.EntryID == srd521.RollAccept {
		p.Options = []string{"Accept the original miss. No additional action, slot, dice or Sorcery Point is spent."}
		return nil
	}
	spell, known := srd521.CohortSpellByID(w.Seeking.SpellID)
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if !known || err != nil || w.Seeking.Level != pc.Level {
		refuse("The original spell source changed; accept the miss.")
		return nil
	}
	if _, err = SeekingDecisionPlan(pc, sheet, spell); err != nil {
		refuse(err.Error())
		return nil
	}
	if enc.Multi() || !enc.IsFoe(w.TargetID) || enc.Unseen(w.TargetID) {
		refuse("The original known target is no longer available; accept the miss.")
		return nil
	}
	space := enc.SpaceOf(w.TargetID)
	if space == nil || space.Validate() != nil || !*space.LineOfSight || space.Cover == "total" || *space.DistanceFeet > w.Seeking.RangeFeet {
		refuse("The original known target is no longer available; accept the miss.")
		return nil
	}
	targets, err := readCohortCreatures(ctx, db, campaign, pc, cohortNeeds{rangeFeet: w.Seeking.RangeFeet, visible: true}, lock)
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
		data, err := json.Marshal([]any{p.ExpectedRevision, w.Seeking, t})
		if err != nil {
			return err
		}
		p.ExpectedRevision = fmt.Sprintf("seeking-decision-v1:%x", sha256.Sum256(data))
		break
	}
	if result.SeekingTarget == nil {
		refuse("The original known target is no longer available; accept the miss.")
		return nil
	}
	p.Costs = []ActionCost{{ResourceID: srd521.ResourceSorceryPoints, Amount: 1}}
	p.Options = []string{"Replace the selected original attack d20, keep the new face and all other original dice/modifiers. The original spell and action were already paid. One Sorcery Point is spent."}
	return nil
}
