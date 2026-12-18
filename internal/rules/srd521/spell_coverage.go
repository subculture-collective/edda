package srd521

import "slices"

// The first spell-coverage wave (SRD 5.2.1 PDF pp. 111, 117, 139, 143, 160, 164
// and 169-171; adapted, see Attribution): spells printed on several class lists
// that the isolated spell cohort could list but not cast. Inflict Wounds is a
// Constitution save table entry; Heal heals one character and ends three
// conditions; the rest give a character a timed effect the sheet lists as a
// capability (Comprehend Languages, Speak with Animals, See Invisibility,
// Tongues, True Seeing and Jump), like Water Breathing: nothing about language,
// sight or distance is simulated. They are cohort spells: a caster whose printed
// list names one casts it through the spell cohort path. Nothing here grants
// production casting.
const (
	InflictWoundsSpell       = "inflict-wounds"
	HealSpell                = "heal"
	ComprehendLanguagesSpell = "comprehend-languages"
	SpeakWithAnimalsSpell    = "speak-with-animals"
	SeeInvisibilitySpell     = "see-invisibility"
	TonguesSpell             = "tongues"
	TrueSeeingSpell          = "true-seeing"
	JumpSpell                = "jump"
	MoonbeamSpell            = "moonbeam"
	TelepathicBondSpell      = "telepathic-bond"

	// MushroomPowderID is the 25+ GP powder True Seeing consumes.
	MushroomPowderID    = "mushroom-powder"
	MushroomPowderMinGP = 25

	// Heal restores 70 Hit Points, and 10 more for each slot level above 6.
	HealBaseHitPoints    = 70
	HealPerSlotHitPoints = 10
	HealMinSlot          = 6

	TrueSeeingTruesightFeet = 120
	JumpMaxFeet             = 30

	// TelepathicBondTargets is how many willing creatures one Telepathic Bond
	// links.
	TelepathicBondTargets = 8

	// HealSource is the source of the conditions Heal ends.
	HealSource = prefix + "spells/heal"
)

// coverageAreaSpells are the first wave's Constitution save spells, cast
// through the area path.
var coverageAreaSpells = []CohortSpell{
	{ID: InflictWoundsSpell, Label: "Inflict Wounds", Level: 1, Casting: CastingAction, RangeFeet: 5, Somatic: true},
	// Moonbeam is a 5-foot-radius, 40-foot-high Cylinder that saves like Insect
	// Plague does; moving the beam is not played.
	{ID: MoonbeamSpell, Label: "Moonbeam", Level: 2, Casting: CastingAction, Concentration: 60, RangeFeet: 120, Somatic: true, MaterialText: "a moonseed leaf"},
}

// coverageHealSpells are the first wave's healing spells.
var coverageHealSpells = []CohortSpell{
	{ID: HealSpell, Label: "Heal", Level: HealMinSlot, Casting: CastingAction, RangeFeet: 60, Somatic: true},
}

// coverageEffectSpells are the first wave's timed capability spells. They store
// a Ranger-style effect on each recipient and are cast through the Ranger path.
var coverageEffectSpells = []CohortSpell{
	{ID: ComprehendLanguagesSpell, Label: "Comprehend Languages", Level: 1, Casting: CastingAction, Ritual: true, Somatic: true, MaterialText: "a pinch of soot and salt"},
	{ID: SpeakWithAnimalsSpell, Label: "Speak with Animals", Level: 1, Casting: CastingAction, Ritual: true, Somatic: true},
	{ID: JumpSpell, Label: "Jump", Level: 1, Casting: CastingBonusAction, RangeFeet: 5, Somatic: true, MaterialText: "a grasshopper's hind leg"},
	{ID: SeeInvisibilitySpell, Label: "See Invisibility", Level: 2, Casting: CastingAction, Somatic: true, MaterialText: "a pinch of talc"},
	{ID: TonguesSpell, Label: "Tongues", Level: 3, Casting: CastingAction, RangeFeet: 5, MaterialText: "a miniature ziggurat"},
	{ID: TelepathicBondSpell, Label: "Telepathic Bond", Level: 5, Casting: CastingAction, Ritual: true, RangeFeet: 30, Somatic: true, MaterialText: "two eggs", MaxTargets: TelepathicBondTargets},
	{ID: TrueSeeingSpell, Label: "True Seeing", Level: 6, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "mushroom powder worth 25+ GP, consumed", Costly: true},
}

func init() {
	areaSpells[InflictWoundsSpell] = AreaSpell{Shape: "creature", Ability: "constitution", Damage: []DamageDice{{"necrotic", 2, 10}}, HalfOnSave: true}
	// Moonbeam: 2d10 Radiant, half on a success, +1d10 for each slot level above
	// 2. The creatures in it save when it appears, when they enter first on a
	// turn and when they end their turn there; its dim light is Lightly Obscured.
	areaSpells[MoonbeamSpell] = AreaSpell{Shape: "cylinder", SizeFeet: 5, Ability: "constitution", Damage: []DamageDice{{"radiant", 2, 10}}, HalfOnSave: true}
	zoneRules[MoonbeamSpell] = ZoneRule{Obscurement: ObscurementLight, Triggers: []string{ZoneEnters, ZoneTurnEnd}}
	for spell, seconds := range coverageEffectSeconds {
		rangerEffectRules[spell] = struct{ Potency, Seconds int }{coverageEffectPotency(spell), seconds}
	}
}

// coverageEffectSeconds is each capability effect's duration.
var coverageEffectSeconds = map[string]int{
	ComprehendLanguagesSpell: 3600,
	SpeakWithAnimalsSpell:    600,
	SeeInvisibilitySpell:     3600,
	TonguesSpell:             3600,
	TrueSeeingSpell:          3600,
	JumpSpell:                60,
	TelepathicBondSpell:      3600,
}

// coverageEffectPotency is the number a stored effect carries: Jump's farthest
// jump, True Seeing's Truesight range, and 1 for the others.
func coverageEffectPotency(spell string) int {
	switch spell {
	case JumpSpell:
		return JumpMaxFeet
	case TrueSeeingSpell:
		return TrueSeeingTruesightFeet
	}
	return 1
}

// coverageCapabilities label each stored effect on the sheet, in a fixed order.
var coverageCapabilities = []struct{ spell, label string }{
	{ComprehendLanguagesSpell, "Comprehend Languages: understands the literal meaning of any language it hears or sees signed, and of written language it touches (about a page a minute); it decodes no symbols and no secret messages"},
	{SpeakWithAnimalsSpell, "Speak with Animals: understands and talks with Beasts; they tell what nearby places and monsters they perceived within the past day"},
	{JumpSpell, "Jump: once on each of its turns, can jump up to 30 feet for 10 feet of movement"},
	{SeeInvisibilitySpell, "See Invisibility: sees Invisible creatures and objects as if they were visible, and sees into the Ethereal Plane, whose creatures and objects look ghostly"},
	{TonguesSpell, "Tongues: understands any spoken or signed language it hears or sees, and anyone who knows a language understands it when it speaks or signs"},
	{TelepathicBondSpell, "Telepathic Bond: communicates telepathically, at any distance on the same plane, with the others the spell links, whether or not they share a language"},
	{TrueSeeingSpell, "True Seeing: Truesight out to 120 feet"},
}

// CoverageEffectSpell reports a first-wave capability spell.
func CoverageEffectSpell(id string) bool {
	_, ok := coverageEffectSeconds[id]
	return ok
}

// JumpTargets is how many creatures Jump touches with slot: one, and one more
// for each slot level above 1.
func JumpTargets(slot int) int { return max(1, slot) }

// HealAmount is the Hit Points Heal restores with slot: 70, and 10 more for
// each slot level above 6.
func HealAmount(slot int) int {
	return HealBaseHitPoints + HealPerSlotHitPoints*max(0, slot-HealMinSlot)
}

// healEnds are the conditions Heal ends.
var healEnds = []string{ConditionBlinded, ConditionDeafened, ConditionPoisoned}

// HealEndedConditions lists the conditions Heal ends on its target.
func HealEndedConditions() []string { return append([]string(nil), healEnds...) }

// SeeInvisibilitySense and TruesightSense are the sheet sense IDs the two sight
// spells give. See Invisibility's sight has no range of its own (its Feet is 0).
const (
	SeeInvisibilitySense = "see-invisibility"
	TruesightSense       = "truesight"
)

// applyCoverageSenses lists the senses a live See Invisibility and True Seeing
// give the recipient: the encounter reads them as sight that sees Invisible
// creatures, and Truesight also sees in Darkness (see combat/scene_light.go).
func applyCoverageSenses(sheet *CharacterSheet, effects []RangerEffect, recipient string, now int) {
	if _, ok := governingRangerEffect(effects, SeeInvisibilitySpell, recipient, now); ok {
		sheet.Senses = append(sheet.Senses, SheetSense{ID: SeeInvisibilitySense, Label: "See Invisibility", Source: SourceID(SeeInvisibilitySpell)})
	}
	if e, ok := governingRangerEffect(effects, TrueSeeingSpell, recipient, now); ok {
		sheet.Senses = slices.DeleteFunc(sheet.Senses, func(s SheetSense) bool { return s.ID == TruesightSense })
		sheet.Senses = append(sheet.Senses, SheetSense{ID: TruesightSense, Label: "Truesight", Feet: e.Potency, Source: SourceID(TrueSeeingSpell)})
	}
}

// SpeakWithAnimalsEffect identifies the authoritative spell instance and its
// original duration for a receiver's next confirmed Beast interaction.
func SpeakWithAnimalsEffect(effects []RangerEffect, actor string, now int) (RangerEffect, bool) {
	e, ok := governingRangerEffect(effects, SpeakWithAnimalsSpell, actor, now)
	return e, ok && e.CasterID == actor && e.ExpiresAt-e.StartedAt == RangerEffectSeconds(SpeakWithAnimalsSpell)
}
