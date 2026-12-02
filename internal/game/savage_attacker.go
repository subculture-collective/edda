package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareDamageChoice previews the player's choice between the two damage
// rolls of a Savage Attacker hit. Preview rolls and writes nothing: the dice
// were rolled when the attack was confirmed, and the window holds them.
func prepareDamageChoice(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	window := encounter.SavageWindowOpen()
	choice := srd521.SavageChoiceNumber(intent.EntryID)
	switch {
	case window == nil:
		unavailable("No Savage Attacker choice is open.")
		return
	case choice == 0 || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0:
		unavailable("Choose the first or the second roll.")
		return
	}
	turn := *encounter
	turn.Actors = append([]combat.EncounterActor(nil), encounter.Actors...)
	if err := turn.Spend(pc.ID, combat.EncounterDamageChoice); err != nil {
		unavailable(err.Error())
		return
	}
	rolls := window.Attack.SavageAttacker.Rolls
	chosen := rolls[choice-1]
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.Costs = []ActionCost{}
	p.CostStatus = "encounter"
	p.SourceIDs = []string{"srd-5.2.1:content/feats/savage-attacker"}
	p.Options = []string{
		fmt.Sprintf("Savage Attacker: the weapon's damage dice rolled %s the first time and %s the second time.", joinFaces(rolls[0].Dice), joinFaces(rolls[1].Dice)),
		fmt.Sprintf("Use the %s roll: its dice total %d, plus the attack's damage modifier %+d. Any separately sourced extra damage is rolled and added after your choice. The hit's damage applies when you confirm.", map[int]string{1: "first", 2: "second"}[choice], chosen.Sum(), window.Attack.DamageModifier),
	}
	if window.Attack.GreatWeaponFighting != nil || rolls[0].Raw != nil || rolls[1].Raw != nil {
		p.Options = append(p.Options, "Great Weapon Fighting already counts each 1 or 2 on the weapon's dice as a 3.")
	}
}

func joinFaces(faces []int) string {
	out := ""
	for i, f := range faces {
		if i > 0 {
			out += " + "
		}
		out += fmt.Sprint(f)
	}
	return out
}
