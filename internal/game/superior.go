package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareSuperior previews the Monk's Superior Defense at the start of its own
// encounter turn. It spends no action, Bonus Action or movement, and rolls
// nothing.
func prepareSuperior(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || intent.EntryID != "" || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Superior Defense needs a Monk of level 18.")
		return
	}
	switch reason := srd521.SuperiorDefenseReason(sheet); {
	case reason != "":
		unavailable(reason)
		return
	case encounter.Budget.Acted:
		unavailable("Superior Defense is chosen at the start of your turn, before you use an action, Bonus Action or movement.")
		return
	case encounter.SuperiorOf(pc.ID) != nil:
		unavailable("Superior Defense is already active.")
		return
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{{ResourceID: srd521.FeatureMonksFocus, Amount: srd521.SuperiorFocus}}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/monk/superior-defense", "srd-5.2.1:content/rules-glossary/resistance"}
	p.Options = []string{fmt.Sprintf("Superior Defense: at the start of your turn, spend %d Focus Points (you have %d). For 1 minute (%d rounds) or until you have the Incapacitated condition, you have Resistance to every damage type except Force. It takes none of your turn.", srd521.SuperiorFocus, srd521.FocusLeft(sheet), srd521.SuperiorDefenseRounds)}
}

// prepareEndPalm previews ending the Open Hand Monk's Quivering Palm
// vibrations. With no entry it is harmless: no action, no damage. With
// "detonate" it takes the action and with "detonate-attack" it forgoes one
// attack of the Attack action; either way the creature makes a Constitution
// saving throw and takes 10d12 Force damage, halved on a success. Only the
// creature under the vibrations, and in this encounter, can be chosen: Edda
// has no planes of existence, so every creature in it shares the Monk's plane.
func prepareEndPalm(pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	now := result.Clock
	detonate := intent.EntryID == srd521.PalmDetonateEntry || intent.EntryID == srd521.PalmDetonateAttackEntry
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || (intent.EntryID != "" && !detonate) || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || !srd521.HasFeature(sheet, srd521.FeatureQuiveringPalm) {
		unavailable("Quivering Palm needs a Warrior of the Open Hand of Monk level 17.")
		return
	}
	if !sheet.QuiveringPalm.Live(now) {
		unavailable("No creature is under your Quivering Palm.")
		return
	}
	p.Modifier = nil
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{"srd-5.2.1:character/feature/monk/warrior-of-the-open-hand/quivering-palm"}
	if !detonate {
		p.Targets = []ActionTarget{}
		p.Costs = []ActionCost{}
		p.Options = []string{fmt.Sprintf("End the vibrations in %s harmlessly. It takes no action and does no damage; no Focus Point is returned.", sheet.QuiveringPalm.Target)}
		return
	}
	if reason := srd521.PalmDetonateReason(sheet, now); reason != "" {
		unavailable(reason)
		return
	}
	// Only the creature under the vibrations can be chosen.
	var kept []MartialTarget
	for _, target := range result.Targets {
		if target.ID.String() == sheet.QuiveringPalm.TargetID {
			kept = append(kept, target)
		}
	}
	if len(kept) != 1 {
		unavailable(sheet.QuiveringPalm.Target + " is not in this encounter, so you can't end its vibrations here.")
		return
	}
	if _, err := kept[0].ConstitutionSave(); err != nil {
		unavailable("Clarify this creature's saving throws: " + err.Error() + ".")
		return
	}
	result.Targets = kept
	p.Targets = []ActionTarget{{ID: kept[0].ID, Label: kept[0].Name, DistanceFeet: encounter.Space.DistanceFeet}}
	how := "your action"
	p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}}
	if intent.EntryID == srd521.PalmDetonateAttackEntry {
		how, p.Costs = "one attack of your Attack action, which you forgo", []ActionCost{{ResourceID: "attack-action", Amount: 1}}
		if encounter.Budget.Attacks > 0 {
			p.Costs = []ActionCost{{ResourceID: "extra-attack", Amount: 1}}
		}
	}
	p.Options = []string{fmt.Sprintf("Detonate the vibrations in %s with %s. It makes a Constitution saving throw against DC %d: on a failure it takes %dd%d Force damage, on a success half as much, rounded down. No Focus Point is spent; the vibrations end either way.", sheet.QuiveringPalm.Target, how, sheet.FocusSaveDC.Value, srd521.PalmDice, srd521.PalmSides)}
}
