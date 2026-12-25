package game

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// The first spell-coverage wave's casting rules, as the preview words them.
func init() {
	for id, text := range map[string]string{
		srd521.InflictWoundsSpell:       "A Cleric spell. A creature you touch makes a Constitution saving throw, taking 2d10 Necrotic damage on a failure or half as much on a success, and 1d10 more for each slot level above 1.",
		srd521.HealSpell:                "A visible creature within 60 feet regains 70 Hit Points, and 10 more for each slot level above 6, and the Blinded, Deafened and Poisoned conditions on it end, from every source. Edda’s limit: yourself and your own characters, which are the creatures that have saved conditions.",
		srd521.ComprehendLanguagesSpell: "For 1 hour you understand the literal meaning of any language you hear or see signed, and of written language you touch (about a page a minute). It decodes no symbols and no secret messages. It can be cast as a Ritual. The sheet lists the effect; no language is simulated.",
		srd521.SpeakWithAnimalsSpell:    "For 10 minutes you comprehend and can talk with Beasts. They can tell you what they perceived in the past day within their reach, such as nearby places and monsters. It can be cast as a Ritual. The sheet lists the effect; only GM-ruled known Beast conversations offer information or Influence.",
		srd521.SeeInvisibilitySpell:     "For 1 hour you see Invisible creatures and objects as if they were visible, and you see into the Ethereal Plane, where creatures and objects look ghostly. The sheet lists the effect. In an encounter the shared sight rule reads it: an Invisible creature no longer gives its attackers Advantage or you Disadvantage when you attack it, as if it were visible. Other creatures still can't see it, and it ends no Invisible condition. Ethereal creatures are not simulated.",
		srd521.TonguesSpell:             "A creature you touch understands any spoken or signed language it hears or sees for 1 hour, and any creature that knows at least one language understands it when it speaks or signs. Edda’s limit: yourself and your own characters. The sheet lists the effect; no language is simulated.",
		srd521.TelepathicBondSpell:      "Up to eight willing creatures you can see within 30 feet are linked for 1 hour: each can communicate telepathically with all the others, at any distance on the same plane, whether or not they share a language. It can be cast as a Ritual. Edda’s limit: yourself and your own characters. The sheet lists the effect; only GM-ruled known Beast conversations offer information or Influence.",
		srd521.MoonbeamSpell:            "A silvery beam of pale light fills a 5-foot-radius, 40-foot-high Cylinder at a ruled point within 120 feet, Dim Light and Lightly Obscured; concentration up to 1 minute. Each creature in it makes a Constitution saving throw, taking 2d10 Radiant damage, or half on a success; +1d10 for each slot level above 2. On a failed save a creature that has shape-shifted reverts to its true form and can't shape-shift until it leaves the beam. A creature also saves when the beam moves onto it, when it enters the beam or when it ends its turn there, once per turn. On a later turn a Magic action moves the beam up to 60 feet: say who stands in it then, and cast it again without a slot (`moonbeam:move-beam`).",
		srd521.TrueSeeingSpell:          "A willing creature you touch has Truesight out to 120 feet for 1 hour. Consumes mushroom powder worth 25+ GP. Edda’s limit: yourself and your own characters. The sheet lists the effect. In an encounter the shared sight rule reads the Truesight: within 120 feet of the creature it sees Invisible creatures as if they were visible, and sees in Darkness and magical Darkness; Fog and other obscuring zones still hide a creature. Visual illusions, true forms and the Ethereal Plane are not simulated.",
		srd521.JumpSpell:                "A Bonus Action: a willing creature you touch can, once on each of its turns for 1 minute, jump up to 30 feet by spending 10 feet of movement; one more creature for each slot level above 1. Edda’s limit: yourself and your own characters. Choose a distance in an encounter. Jump leaves the range to your foe unchanged.",
	} {
		cohortRules[id] = text
	}
}

// prepareCoverageEffect offers the targets of a first-wave capability spell:
// the caster alone for a self spell, and the caster and the owner's other
// characters within touch for the others. True Seeing also needs its powder.
func prepareCoverageEffect(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, slot int, lock bool) (string, error) {
	spell := plan.Spell
	self := CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}
	plan.Targets = []CohortTarget{self}
	if spell.RangeFeet == 0 || (spell.ID == srd521.JumpSpell && plan.Choice == srd521.CohortOtherworldlyLeap) {
		return "", nil
	}
	if spell.ID == srd521.JumpSpell {
		plan.MaxTargets = srd521.JumpTargets(slot)
	}
	found, err := readCohortCharacters(ctx, database, campaign, pc, cohortNeeds{rangeFeet: spell.RangeFeet, willing: true, visible: spell.RangeFeet > 5, jump: spell.ID == srd521.JumpSpell}, lock)
	if err != nil {
		return "", err
	}
	for _, t := range found {
		if t.HP > 0 {
			plan.Targets = append(plan.Targets, t)
		}
	}
	if spell.ID == srd521.TrueSeeingSpell {
		if plan.Material, err = plan.costly(ctx, database, campaign.ID, pc.ID, srd521.MushroomPowderID, srd521.MushroomPowderMinGP, lock); err == nil && plan.Material == nil {
			return "True Seeing consumes mushroom powder you own recorded at 25 GP or more.", nil
		}
	}
	return "", err
}
