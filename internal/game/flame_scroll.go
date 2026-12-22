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

// prepareFlameScroll previews reading a Sacred Flame scroll at one creature the
// reader can see within 60 feet. The scroll grants exactly this cast: it adds
// no spell to a build, and its save DC and caster level are the scroll's own.
func prepareFlameScroll(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, a *StoredAction, lock bool) (*StoredAction, error) {
	p, item := a.Preview, a.Item
	p.CostStatus = "fixture-only"
	if reason := prepareScroll(pc, sheet, item, a); reason != "" {
		p.Reason = reason
		return a, nil
	}
	spell, ok := srd521.CohortSpellByID(srd521.SacredFlameSpell)
	if !ok {
		p.Reason = "Sacred Flame is unavailable."
		return a, nil
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status != "active" {
		encounter = nil
	}
	conditions, err := casterConditions(ctx, database, campaign, pc)
	if err != nil {
		return nil, err
	}
	switch {
	case conditions.UnavailableReason(false) != "":
		p.Reason = conditions.UnavailableReason(false)
		return a, nil
	case encounter != nil && encounter.Slowed(pc.ID):
		p.Reason = "Reading a scroll with slowed Somatic gestures is unavailable."
		return a, nil
	case sheet.UntrainedArmor != "":
		p.Reason = "You can't cast spells while wearing armor you lack training with."
		return a, nil
	}
	plan := &CohortPlan{Spell: spell, Level: item.Scroll.CantripLevel(pc.Level)}
	if !conditions.Has(srd521.ConditionBlinded) {
		if plan.Targets, err = flameTargets(ctx, database, campaign, pc, encounter, srd521.CohortRange(spell, 0), lock); err != nil {
			return nil, err
		}
	}
	if len(plan.Targets) == 0 {
		p.Reason = fmt.Sprintf("Sacred Flame needs a known creature you can see within %d feet, not behind Total Cover.", srd521.CohortRange(spell, 0))
		return a, nil
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, item.Scroll, plan})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("flame-scroll-v1:%x", sha256.Sum256(encoded))
	p.Available, p.Reason, p.Targets = true, "", nil
	for _, t := range plan.Targets {
		p.Targets = append(p.Targets, ActionTarget{ID: t.ID, Label: t.Name})
	}
	damage := fmt.Sprintf("%dd8", srd521.CantripTier(plan.Level))
	if potent := srd521.ClericPotentBonus(sheet, spell); potent != 0 {
		damage += fmt.Sprintf(" %+d (Potent Spellcasting)", potent)
		p.SourceIDs = append(p.SourceIDs, srd521.ClericPotentSource)
	}
	p.Options = append(p.Options, fmt.Sprintf("Sacred Flame at caster level %d: one creature you can see within %d feet makes a Dexterity saving throw against DC %d, with no bonus from Half or Three-Quarters Cover; a failure deals %s Radiant damage.", plan.Level, spell.RangeFeet, item.Scroll.SaveDC(), damage))
	item.Encounter = true
	a.Cohort = plan
	return a, nil
}

// flameTargets are the creatures the reader can see within range. In an active
// encounter they are its foes, at their current distance and cover, with the
// Dexterity save of their stat block or ruling. Outside one a GM ruling places
// each creature.
func flameTargets(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, encounter *combat.Encounter, rangeFeet int, lock bool) ([]CohortTarget, error) {
	needs := cohortNeeds{rangeFeet: rangeFeet, visible: true}
	if encounter == nil {
		return readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	}
	needs.anywhere = true
	ruled, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	members, err := readMartialTargets(ctx, database, campaign, pc, lock)
	if err != nil {
		return nil, err
	}
	var out []CohortTarget
	for _, foe := range encounter.Foes() {
		space := encounter.SpaceOf(foe.ID)
		if !encounter.Living(foe.ID) || encounter.Unseen(foe.ID) || space == nil || space.Validate() != nil || !*space.LineOfSight || space.Cover == "total" || *space.DistanceFeet > rangeFeet {
			continue
		}
		t := CohortTarget{ID: foe.ID, Kind: "creature", Name: foe.Name, HP: foe.HP, Distance: *space.DistanceFeet, Cover: space.Cover}
		if i := slices.IndexFunc(ruled, func(c CohortTarget) bool { return c.ID == foe.ID }); i >= 0 {
			t.DexSave = ruled[i].DexSave
		} else if i := slices.IndexFunc(members, func(m MartialTarget) bool { return m.ID == foe.ID }); i < 0 {
			continue
		} else if saves, err := members[i].PhysicalSaves(); err != nil {
			continue
		} else {
			t.DexSave = saves["dexterity"]
		}
		out = append(out, t)
	}
	return out, nil
}
