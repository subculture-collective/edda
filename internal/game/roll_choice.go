package game

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// RollFacts reads what the failed roll window's choices need from the
// character's stats: the Bardic Inspiration die it holds and Heroic
// Inspiration, at campaign second now. Peerless Aim is counted in turns, so
// only an active fight has it.
func RollFacts(stats []byte, now int, fight *combat.Encounter) (srd521.RollFacts, error) {
	held, err := srd521.DecodeHeldInspiration(stats)
	if err != nil {
		return srd521.RollFacts{}, err
	}
	heroic, err := srd521.DecodeHeroicInspiration(stats)
	if err != nil {
		return srd521.RollFacts{}, err
	}
	return srd521.RollFacts{Held: held, Now: now, Heroic: heroic, Aims: fight != nil && fight.Status == "active" && !fight.PeerlessSpent}, nil
}

// RollChoiceOptions are the choices still open on the window: those the
// character had when the roll failed and still has now. Accepting is always
// open.
func RollChoiceOptions(sheet *srd521.CharacterSheet, w *combat.RollWindow, f srd521.RollFacts) []string {
	now := srd521.RollOptions(sheet, w.Roll(sheet), f)
	var out []string
	for _, o := range w.Options {
		if o == srd521.RollAccept || slices.Contains(now, o) {
			out = append(out, o)
		}
	}
	return out
}

// prepareRollChoice previews one choice on the player's failed roll. It rolls
// and writes nothing; the hidden DC or Armor Class is never shown.
func prepareRollChoice(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, now int, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	window := encounter.RollWindowOpen()
	if window == nil {
		unavailable("No failed roll waits for your choice.")
		return
	}
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Choose one of the offered features or accept the failure.")
		return
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		unavailable(err.Error())
		return
	}
	facts, err := RollFacts(pc.Stats, now, encounter)
	if err != nil {
		unavailable(err.Error())
		return
	}
	if !slices.Contains(RollChoiceOptions(sheet, window, facts), intent.EntryID) {
		unavailable("That choice is not available for this roll.")
		return
	}
	turn := *encounter
	turn.Actors = append([]combat.EncounterActor(nil), encounter.Actors...)
	if err := turn.Spend(pc.ID, combat.EncounterRollChoice); err != nil {
		unavailable(err.Error())
		return
	}
	roll := window.Roll(sheet)
	failed := fmt.Sprintf("Your %s failed: total %d.", map[string]string{combat.RollWeaponAttack: "attack roll", combat.RollHide: "Hide check", combat.RollEscape: "escape check", combat.RollLanding: "landing check", combat.RollSleight: "Sleight of Hand check"}[window.Action], roll.Total)
	if window.Action == combat.RollWeaponAttack {
		failed = fmt.Sprintf("Your %s attack missed: total %d.", window.Attack.Weapon, roll.Total)
	}
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "once"
	p.SourceIDs = []string{"srd-5.2.1:content/d20-tests"}
	succeed := "the roll succeeds if the new total is enough"
	if window.Action == combat.RollWeaponAttack {
		succeed = "the attack hits if the new total meets the target's Armor Class"
	}
	switch intent.EntryID {
	case srd521.RollInspiration:
		p.Costs = []ActionCost{{ResourceID: "bardic-inspiration-die", Amount: 1}}
		p.Options = []string{failed + fmt.Sprintf(" Roll your Bardic Inspiration d%d and add it; %s. The die is expended when rolled.", facts.Held.Die, succeed)}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/bard/bardic-inspiration")
	case srd521.RollPeerless:
		current, _ := srd521.BardicInspirationUsesLeft(sheet)
		p.Costs = []ActionCost{{ResourceID: srd521.FeatureBardicInspiration, Amount: 1}}
		p.CostStatus = "conditional-on-success"
		p.Options = []string{failed + fmt.Sprintf(" Peerless Skill rolls your Bardic Inspiration die and adds it; %s. A use is spent only if it then succeeds (%d left).", succeed, current)}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/bard/college-of-lore/peerless-skill")
	case srd521.RollTactical:
		current, _ := srd521.SecondWindUsesLeft(sheet)
		p.Costs = []ActionCost{{ResourceID: srd521.FeatureSecondWind, Amount: 1}}
		p.CostStatus = "conditional-on-success"
		p.Options = []string{failed + fmt.Sprintf(" Tactical Mind adds 1d10 without rerolling; %s. Second Wind is spent only if it then succeeds (%d left).", succeed, current)}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/fighter/tactical-mind")
	case srd521.RollOwnLuck:
		current, _ := srd521.DarkOnesOwnLuckUses(sheet)
		p.Costs = []ActionCost{{ResourceID: srd521.FeatureDarkOnesOwnLuck, Amount: 1}}
		p.Options = []string{failed + fmt.Sprintf(" Dark One's Own Luck adds 1d10; %s. It spends one use (%d left).", succeed, current)}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/warlock/fiend-patron/dark-ones-own-luck")
	case srd521.RollFate:
		p.Costs = []ActionCost{{ResourceID: srd521.FateResource, Amount: 1}}
		p.Options = []string{failed + fmt.Sprintf(" Improve Fate rolls 2d4 and adds the total; %s. It spends your one use until you roll Initiative or finish a Short or Long Rest.", succeed)}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/feats/boon-of-fate")
	case srd521.RollProwess:
		p.Costs = []ActionCost{{ResourceID: srd521.FeatBoonOfCombatProwess, Amount: 1}}
		p.Options = []string{failed + " Peerless Aim: the attack hits instead. You can't use it again until the start of your next turn."}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/feats/boon-of-combat-prowess")
	case srd521.RollLuck:
		p.Costs = []ActionCost{{ResourceID: srd521.FeatureStrokeOfLuck, Amount: 1}}
		note := " Stroke of Luck turns the d20 into a 20; your modifiers stay. It spends the use until you finish a Short or Long Rest."
		if window.Action == combat.RollWeaponAttack {
			note = " Stroke of Luck turns the d20 into a 20: the attack is a Critical Hit. It spends the use until you finish a Short or Long Rest."
		}
		p.Options = []string{failed + note}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rogue/stroke-of-luck")
	case srd521.RollHeroic:
		p.Costs = []ActionCost{{ResourceID: "heroic-inspiration", Amount: 1}}
		p.Options = []string{failed + fmt.Sprintf(" Heroic Inspiration rerolls the d20 (%d) and the new roll counts, even if it is lower. It is spent.", roll.Die)}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/rules-glossary/heroic-inspiration")
	default:
		p.Options = []string{failed + " Accept the failure: it takes effect now. Nothing is rolled or spent."}
	}
}
