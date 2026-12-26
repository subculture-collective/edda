package srd521

import (
	"fmt"
	"slices"
)

// Giant Insect (SRD 5.2.1 PDF pp. 135-136; adapted, see Attribution): a level 4 spell of
// Concentration that summons a giant centipede, spider or wasp. It is a summon (summons.go)
// with the Giant Insect stat block printed with the spell, at the caster's spell attack
// modifier and spell save DC and the slot of the cast.
const (
	GiantInsectSpell = "giant-insect"
	// GiantInsectRevision pins the stat block in insectRecord.
	GiantInsectRevision = "giant-insect-1"
	GiantInsectSource   = prefix + "spells/" + GiantInsectSpell

	GiantInsectRangeFeet = 60
	GiantInsectSeconds   = 600
	// InsectCommandFeet is how far Edda lets the caster's words carry in a fight. The
	// rules name no distance.
	InsectCommandFeet = 60

	InsectCentipede = "centipede"
	InsectSpider    = "spider"
	InsectWasp      = "wasp"

	// The insect's attacks. A Web Bolt that hits leaves its target with a Speed of 0
	// (InsectWebbed) until the insect's next turn starts.
	InsectJab      = "poison-jab"
	InsectWeb      = "web-bolt"
	InsectJabFeet  = 10
	InsectWebFeet  = 60
	InsectSpewFeet = 10
	InsectWebbed   = "webbed"
)

var giantInsectSpells = []CohortSpell{{ID: GiantInsectSpell, Label: "Giant Insect", Level: 4, Casting: CastingAction, Concentration: GiantInsectSeconds, RangeFeet: GiantInsectRangeFeet, Somatic: true}}

// insectChoices are the forms the caster chooses from.
var insectChoices = []SpellChoice{
	{ID: InsectCentipede, Label: "A giant centipede, which can poison a foe with a Bonus Action"},
	{ID: InsectSpider, Label: "A giant spider, which can fire webs at a foe out of its reach"},
	{ID: InsectWasp, Label: "A giant wasp, which flies"},
}

// NewGiantInsect is the insect of this form that caster summons at campaign second now.
func NewGiantInsect(form, caster, cast string, slot, attackBonus, saveDC, now int) (Summon, Monster, error) {
	s := Summon{Profile: SummonProfile, Kind: form, Version: GiantInsectRevision, Source: GiantInsectSpell, CasterID: caster, CastID: cast,
		ControlledUntil: now + GiantInsectSeconds, Slot: slot, AttackBonus: attackBonus, SaveDC: saveDC}
	if now < 0 {
		return Summon{}, Monster{}, fmt.Errorf("unsupported summon")
	}
	if err := s.Validate(); err != nil {
		return Summon{}, Monster{}, err
	}
	m, err := s.Record()
	return s, m, err
}

// Insect reports a creature of Giant Insect.
func (s Summon) Insect() bool { return s.Source == GiantInsectSpell }

// Fleeting reports a creature that is gone as soon as its spell ends: an animated object is
// an ordinary one again, and a giant insect or a Draconic Spirit disappears.
func (s Summon) Fleeting() bool { return s.Animated() || s.Insect() || s.Draconic() }

// insectRecord is the Giant Insect in the form and at the spell level of the bond.
func insectRecord(s Summon) (Monster, error) {
	if !slices.ContainsFunc(insectChoices, func(c SpellChoice) bool { return c.ID == s.Kind }) || s.Version != GiantInsectRevision || s.Slot < 4 || s.Slot > 9 || s.SaveDC < 1 {
		return Monster{}, fmt.Errorf("unsupported summon")
	}
	score := func(score, modifier int) MonsterAbility {
		return MonsterAbility{Score: score, Modifier: modifier, Save: modifier}
	}
	speeds := map[string]int{"walk": 40, "climb": 40}
	if s.Kind == InsectWasp {
		speeds["fly"] = 40
	}
	return Monster{ID: GiantInsectSpell, Name: "Giant Insect", SourcePages: []int{136}, Sizes: []string{"large"}, Type: "beast", Alignment: "unaligned",
		AC: 11 + s.Slot, HP: MonsterHP{Average: 30 + 10*(s.Slot-4)}, Speeds: speeds,
		Abilities: map[string]MonsterAbility{
			"str": score(17, 3), "dex": score(13, 1), "con": score(15, 2),
			"int": score(4, -3), "wis": score(14, 2), "cha": score(3, -4),
		},
		Senses: MonsterSenses{PassivePerception: 12, Special: map[string]int{"darkvision": 60}}}, nil
}

// InsectAttacks is the insect's Multiattack with one of its attacks: as many as half the
// spell's level, rounded down.
func (s Summon) InsectAttacks(id string) []string {
	return slices.Repeat([]string{id}, s.Slot/2)
}

// ResolveInsectAttack makes the insect's Poison Jab, or a spider's Web Bolt, with the
// caster's spell attack.
func ResolveInsectAttack(s Summon, id string, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	m, err := s.Record()
	if err != nil {
		return nil, err
	}
	if armorClass < 1 || dice == nil || id == InsectWeb && s.Kind != InsectSpider {
		return nil, fmt.Errorf("a giant insect's attack needs an actual target")
	}
	label, sides, kind := "Poison Jab", 6, "piercing"
	if id == InsectWeb {
		label, sides, kind = "Web Bolt", 10, "bludgeoning"
	}
	r, err := resolveAttackRollN("srd-5.2.1", label, derived(term(label+" (your spell attack)", s.AttackBonus, "spells/"+GiantInsectSpell)), 3+s.Slot, 1, sides, kind, armorClass, target, dice)
	if err != nil {
		return nil, err
	}
	r.SourceIDs = targetSources(r, m.ID)
	switch {
	case r.Outcome == "miss":
	case id == InsectWeb:
		r.Condition = InsectWebbed
	default:
		count := 1
		if r.Outcome == "critical-hit" {
			count = 2
		}
		rolls, total, err := RollCohortDice(count, 4, dice)
		if err != nil {
			return nil, err
		}
		r.FoeExtra = append(r.FoeExtra, FoeDamage{Dice: rolls, Damage: total, DamageType: "poison"})
	}
	return r, nil
}
