package srd521

// AfterEffect is what a spell without a duration leaves on a creature for a round or
// more: Ray of Frost's lost Speed, Shocking Grasp's lost Opportunity Attacks, Chill
// Touch's block on healing, Ray of Sickness's Poisoned and Sunburst's Blinded condition.
// The caster doesn't concentrate on it, and nothing dispels or dismisses it.
type AfterEffect struct {
	// Condition is the condition the creature has, or "", and Source its trusted source.
	Condition string
	Source    string
	// Seconds is how long it lasts outside a fight. "Until the end of your next turn" is
	// a round.
	Seconds int
	// Ability is the save that the creature repeats at the end of each of its turns to
	// end it, or "".
	Ability string
	// Words tell the player outside a fight what became of the creature.
	Words string
}

var afterEffects = map[string]AfterEffect{
	RayOfFrostSpell:    {Seconds: SaveSeconds, Words: "its Speed is 10 feet lower for the next 6 seconds"},
	ShockingGraspSpell: {Seconds: SaveSeconds, Words: "it can't make Opportunity Attacks for the next 6 seconds"},
	ChillTouchSpell:    {Source: ChillTouchSource, Seconds: SaveSeconds, Words: "it can't regain Hit Points for the next 6 seconds"},
	RayOfSicknessSpell: {Condition: ConditionPoisoned, Source: RayOfSicknessSource, Seconds: SaveSeconds, Words: "it has the Poisoned condition for the next 6 seconds"},
	SunburstSpell:      {Condition: ConditionBlinded, Source: SunburstSource, Seconds: 60, Ability: "constitution", Words: "it has the Blinded condition for up to 1 minute and saves again about every 6 seconds of game time"},
}

func init() {
	heldEffects[RayOfFrostSpell] = "The Speed of whoever it affects is 10 feet lower."
	heldEffects[ShockingGraspSpell] = "Whoever it affects can't make Opportunity Attacks."
	heldEffects[ChillTouchSpell] = "Whoever it affects can't regain Hit Points."
	heldEffects[RayOfSicknessSpell] = "Whoever it affects is Poisoned: it has Disadvantage on attack rolls and ability checks."
	heldEffects[SunburstSpell] = "Whoever it affects is Blinded: it can't see and fails whatever needs sight. Attack rolls against it have Advantage, and its own have Disadvantage." + repeatsConstitution
}

// AfterEffectOf returns what a spell without a duration leaves on a creature.
func AfterEffectOf(spell string) (AfterEffect, bool) {
	a, ok := afterEffects[spell]
	return a, ok
}

// IsAfterEffect reports a spell that has AfterEffectOf.
func IsAfterEffect(spell string) bool { return afterEffects[spell].Seconds > 0 }

// HeldAffliction is how a held spell, an after-effect or a zone that holds works on a
// creature.
func HeldAffliction(spell string) (Affliction, bool) {
	if source, ok := zoneHolds[spell]; ok {
		return Affliction{Source: source, Concentration: true}, true
	}
	if a, ok := afterEffects[spell]; ok {
		return Affliction{Source: a.Source, Ability: a.Ability, Seconds: a.Seconds, Repeat: a.Ability != ""}, true
	}
	return AfflictionByID(spell)
}

// HeldInstance is the condition instance that a held spell, an after-effect or a zone
// that holds gives a creature. ok is false for one that gives none.
func HeldInstance(spell, choice, cast, caster string) (i ConditionInstance, ok bool) {
	if HoldsInZone(spell) {
		return ZoneHold(spell, cast), cast != ""
	}
	if a, after := afterEffects[spell]; after {
		return ConditionInstance{ID: spell + ":" + cast, Condition: a.Condition, Source: a.Source}, a.Condition != "" && cast != ""
	}
	return AfflictionInstance(spell, choice, cast, caster)
}

// hailstones are what Ice Storm leaves on the ground "until the end of your next turn"
// (SRD 5.2.1 PDF p. 141), which outside a fight is a round. Nothing dispels or dismisses
// them.
func hailstones() (StorySpell, bool) {
	spell, ok := CohortSpellByID(IceStormSpell)
	return StorySpell{CohortSpell: spell, Seconds: SaveSeconds, Effect: "Hailstones make the ground of an area 20 feet in radius Difficult Terrain."}, ok
}
