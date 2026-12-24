package game

import (
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

type lanceGrip struct {
	weapon srd521.Weapon
	sheet  *srd521.CharacterSheet
	others int
	shield bool
}

// weaponOption describes an attack with w for its preview.
func weaponOption(sheet *srd521.CharacterSheet, w srd521.Weapon) string {
	ability := map[string]string{"strength": "Strength", "dexterity": "Dexterity", "charisma": "Charisma"}[srd521.WeaponAbility(sheet, w)]
	reach := fmt.Sprintf("melee, reach %d feet", w.ReachFeet())
	if w.Ranged() {
		reach = fmt.Sprintf("ranged, %d/%d feet", w.Range.NormalFeet, w.Range.LongFeet)
	}
	if w.Thrown {
		reach = fmt.Sprintf("thrown, %d/%d feet", w.Range.NormalFeet, w.Range.LongFeet)
	}
	hands := "one hand"
	if w.TwoHanded() {
		hands = "two hands"
	}
	damage, critical := fmt.Sprintf("%dd%d + %s", w.Damage.Dice, w.Damage.Sides, ability), fmt.Sprintf("%dd%d + %s", 2*w.Damage.Dice, w.Damage.Sides, ability)
	if w.Damage.Dice == 0 {
		damage, critical = fmt.Sprintf("%d + %s", w.Damage.Flat, ability), fmt.Sprintf("%d + %s", w.Damage.Flat, ability)
	}
	text := fmt.Sprintf("%s, %s, %s: %s %s; critical hit: %s.", w.Name, hands, reach, damage, w.Damage.Type, critical)
	if w.Has("finesse") && ability != "Charisma" {
		text += " Finesse uses the higher of Strength and Dexterity."
	}
	return text
}

// weaponOptionsReason names why the chosen options can't go with this attack,
// or "".
func weaponOptionsReason(sheet *srd521.CharacterSheet, w srd521.Weapon, mastery string, o srd521.WeaponOptions, kit, shillelagh, pact bool) string {
	switch {
	case o.KnockOut && (w.Ranged() || w.Thrown):
		return srd521.KnockOutMeleeReason
	case o.NoMastery && mastery == "":
		return "This weapon has no mastery property of yours to decline."
	case o.Cleave != "" && (mastery != srd521.MasteryCleave || o.NoMastery):
		return "Cleave needs a weapon with the Cleave property that you chose for Weapon Mastery."
	case o.SuperiorPrey != "" && !srd521.HasHunterFeature(sheet, srd521.FeatureSuperiorHuntersPrey):
		return "Superior Hunter's Prey needs a level 11 Hunter."
	case o.Horde != "" && srd521.HordeBreakerReason(sheet, true, false, false) != "":
		return srd521.HordeBreakerReason(sheet, true, false, false)
	case o.Horde != "" && (o.Throw || w.Has("loading") || o.OutsideAttack() || o.Cleave != ""):
		return "Horde Breaker's second attack needs the same weapon held, not thrown, not Loading, and no Light, Nick, Bonus Action or Cleave attack with it."
	case srd521.LightAttackReason(w, mastery, o) != "":
		return srd521.LightAttackReason(w, mastery, o)
	case o.Divine != "" && !srd521.HasFeature(sheet, srd521.FeatureDivineStrike):
		return "Divine Strike needs a Cleric of level 7 or higher that chose it for Blessed Strikes."
	case o.Primal != "" && !srd521.HasFeature(sheet, srd521.FeaturePrimalStrike):
		return "Primal Strike needs a Druid of level 7 or higher that chose it for Elemental Fury."
	case o.Divine != "" && o.Primal != "":
		return "Choose one extra damage option for this attack."
	case o.Force && !shillelagh:
		return "Force damage needs a live Shillelagh on this Club or Quarterstaff."
	case o.Peerless && srd521.PeerlessAimReason(sheet, false) != "":
		return srd521.PeerlessAimReason(sheet, false)
	case o.Overwhelming && srd521.OverwhelmingAbility(sheet) == "":
		return "Overwhelming Strike needs the Boon of Irresistible Offense."
	case o.Lifedrinker && srd521.LifedrinkerType(sheet) == "":
		return "Lifedrinker needs a Warlock of level 9 or higher that chose it."
	case o.Lifedrinker && !pact:
		return "Lifedrinker works only with your bonded pact weapon."
	case o.EldritchSmite && !srd521.HasFeature(sheet, srd521.FeatureEldritchSmite):
		return "Eldritch Smite needs a Warlock of level 5 or higher that chose it."
	case o.EldritchSmite && !pact:
		return "Eldritch Smite works only with your bonded pact weapon."
	case o.Hurl && !srd521.HasFeature(sheet, srd521.FeatureHurlThroughHell):
		return "Hurl Through Hell needs a Fiend Patron Warlock of level 14 or higher."
	case o.HurlSlot && srd521.HurlRestoreReason(sheet) != "":
		return srd521.HurlRestoreReason(sheet)
	case o.Pact != "" && !pact:
		return "Necrotic, Psychic or Radiant damage needs your bonded pact weapon."
	case o.Pact != "" && o.Force:
		return "Choose one damage type for this attack."
	case len(o.Cunning) > 0:
		if reason := srd521.CunningStrikeReason(sheet, o.Cunning, kit); reason != "" {
			return reason
		}
		if !w.Has("finesse") && !w.Ranged() {
			return "Cunning Strike rides on Sneak Attack, which needs a Finesse or Ranged weapon."
		}
	}
	return ""
}

// cunningPreview says what the chosen Cunning Strike effects do.
func cunningPreview(sheet *srd521.CharacterSheet, effects []string) string {
	dice := srd521.SneakAttackDice(srd521.RogueLevel(sheet)) - srd521.CunningStrikeDice(effects)
	dc := srd521.CunningStrikeDC(sheet)
	parts := make([]string, 0, len(effects))
	for _, effect := range effects {
		switch effect {
		case srd521.CunningTrip:
			parts = append(parts, fmt.Sprintf("Trip (1d6): a Large or smaller target makes a Dexterity saving throw against DC %d or has the Prone condition", dc))
		case srd521.CunningWithdraw:
			parts = append(parts, "Withdraw (1d6): you move up to half your Speed straight away from the target without provoking Opportunity Attacks")
		case srd521.CunningPoison:
			parts = append(parts, fmt.Sprintf("Poison (1d6, Poisoner's Kit): the target makes a Constitution saving throw against DC %d or has the Poisoned condition for 1 minute, saving again at the end of each of its turns", dc))
		case srd521.CunningDaze:
			parts = append(parts, fmt.Sprintf("Daze (2d6): the target makes a Constitution saving throw against DC %d or, on its next turn, can do only one of moving, taking an action or taking a Bonus Action", dc))
		case srd521.CunningKnockOut:
			parts = append(parts, fmt.Sprintf("Knock Out (6d6): the target makes a Constitution saving throw against DC %d or has the Unconscious condition for 1 minute or until it takes damage, saving again at the end of each of its turns", dc))
		case srd521.CunningStealth:
			parts = append(parts, "Stealth Attack (1d6, Supreme Sneak): if you are hidden, the attack roll does not end Hide's Invisible condition, which lasts only if you end this turn behind Three-Quarters or Total Cover")
		case srd521.CunningObscure:
			parts = append(parts, fmt.Sprintf("Obscure (3d6): the target makes a Dexterity saving throw against DC %d or has the Blinded condition until the end of its next turn", dc))
		}
	}
	return fmt.Sprintf("Cunning Strike: if Sneak Attack applies, it rolls %dd6 and then: %s.", dice, strings.Join(parts, "; and "))
}

// WeaponSpace checks an attack with w against a target at space: the declared
// distance, line of sight and cover, then w's reach or range. foeThreatens
// says the target sees the attacker and is not Incapacitated, for a ranged
// attack within 5 feet.
func WeaponSpace(space combat.Space, w srd521.Weapon, foeThreatens bool) (srd521.WeaponRange, error) {
	if err := space.Validate(); err != nil {
		return srd521.WeaponRange{}, err
	}
	if !*space.LineOfSight {
		return srd521.WeaponRange{}, fmt.Errorf("No clear line of sight; unseen attacks need a GM ruling.")
	}
	if space.Behind != nil && (!space.Behind.Bars || !w.Ranged() && !w.Thrown) {
		return srd521.WeaponRange{}, fmt.Errorf("The %s stands in the way.", space.Behind.Label)
	}
	if space.Cover == "total" {
		return srd521.WeaponRange{}, fmt.Errorf("Total cover blocks this attack.")
	}
	r := srd521.WeaponRangeAt(w, *space.DistanceFeet, foeThreatens)
	if r.Reason != "" {
		return r, fmt.Errorf("%s", r.Reason)
	}
	return r, nil
}

// preyTargets lists the living foes the Hunter can see, for Superior Hunter's
// Prey. Whether one is within 30 feet of the marked creature is ruled at
// confirmation, so the list says nothing about their places.
func preyTargets(encounter *combat.Encounter) []ActionTarget {
	targets := []ActionTarget{}
	for _, a := range encounter.Actors {
		if encounter.Living(a.ID) && encounter.PlayerSees(a.ID) {
			targets = append(targets, ActionTarget{ID: a.ID, Label: a.Name})
		}
	}
	return targets
}
