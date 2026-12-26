package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Forbiddance and Hallow ward the ground itself against types of creatures (SRD 5.2.1
// PDF pp. 133 and 138; adapted, see Attribution). They are wards on places
// (place_wards.go) that nothing sets off: they work on whoever is there. In a fight the
// storyteller says who is, and then Edda follows every step.
const (
	ForbiddanceSpell = "forbiddance"
	HallowSpell      = "hallow"

	ForbiddanceDustMinGP = 1000
	HallowIncenseMinGP   = 1000

	// ForbiddanceDays is how many days in a row a caster renews Forbiddance on one
	// area before it lasts until dispelled.
	ForbiddanceDays = 30
	// GroundStep is the smallest area of either, in feet from its middle.
	GroundStep = 5
	// hallowFeet is how far Hallow can reach from its middle. Forbiddance covers 40,000
	// square feet, which is 200 feet on a side.
	hallowFeet      = 60
	forbiddanceFeet = 100

	forbiddanceDice, forbiddanceSides = 5, 10

	// CastingDay is Hallow's casting time.
	CastingDay = "twenty-four-hours"

	// StoryGround says who is on the ground of a Forbiddance or a Hallow in a fight.
	StoryGround = "who-is-there"
	// StoryTerrain says whom the terrain of a Mirage Arcane slows or stops in a fight.
	StoryTerrain = "how-they-walk"
)

// The extra effects of Hallow.
const (
	HallowCourage       = "courage"
	HallowDarkness      = "darkness"
	HallowDaylight      = "daylight"
	HallowRest          = "peaceful-rest"
	HallowInterference  = "extradimensional-interference"
	HallowFear          = "fear"
	HallowResistance    = "resistance"
	HallowSilence       = "silence"
	HallowTongues       = "tongues"
	HallowVulnerability = "vulnerability"
)

var holyGroundSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: ForbiddanceSpell, Label: "Forbiddance", Level: 6, Casting: CastingTenMinutes, Ritual: true, RangeFeet: 5, Somatic: true, MaterialText: "ruby dust worth 1,000+ GP", Costly: true}, Seconds: storyDay, Ward: true, Renews: true, Ground: true,
		Asks: "The area you ward, and a password if you set one", Check: "Do you touch that area, does it have at most 40,000 square feet of floor, and does it touch the area of no other Forbiddance?"},
	{CohortSpell: CohortSpell{ID: HallowSpell, Label: "Hallow", Level: 5, Casting: CastingDay, RangeFeet: 5, Somatic: true, MaterialText: "incense worth 1,000+ GP, consumed", Costly: true}, Dispelled: true, Ward: true, Ground: true,
		Asks: "The point you touch, and what is around it", Check: "Is that point within your reach, and does the area include no ground that is under a Hallow already?"},
}

// hallowEffects are Hallow's extra effects. Does says what one does, with the slot level
// in the ones about light.
var hallowEffects = []struct {
	id, label, does string
	// who says the caster chooses the types of creatures it works on, and typed that they
	// choose a damage type.
	who, typed bool
}{
	{HallowCourage, "Courage: nobody becomes Frightened", "Creatures of the types that the caster chose for it can't become Frightened there.", true, false},
	{HallowDarkness, "Darkness fills the area", "Darkness fills it. Normal light can't light it, and neither can the magical light of a spell below level %d.", false, false},
	{HallowDaylight, "Daylight: Bright Light fills the area", "Bright Light fills it. Magical Darkness from a spell below level %d can't put that light out.", false, false},
	{HallowRest, "Peaceful Rest: the dead don't rise", "Dead bodies buried there can't become Undead.", false, false},
	{HallowInterference, "Extradimensional Interference: no teleportation in or out", "Creatures of the types that the caster chose for it can't go in or out by teleportation or by travel between planes.", true, false},
	{HallowFear, "Fear: creatures are Frightened", "Creatures of the types that the caster chose for it are Frightened while they are there.", true, false},
	{HallowResistance, "Resistance to one damage type", "Creatures of the types that the caster chose for it have Resistance to one damage type there.", true, true},
	{HallowSilence, "Silence: no sound goes in or out", "No sound leaves it, and none comes in from outside.", false, false},
	{HallowTongues, "Tongues: everybody understands", "Creatures of the types that the caster chose for it can talk with anybody else there, without a language in common.", true, false},
	{HallowVulnerability, "Vulnerability to one damage type", "Creatures of the types that the caster chose for it have Vulnerability to one damage type there.", true, true},
}

// HolyGround is what the caster of a Forbiddance or a Hallow decides about it.
type HolyGround struct {
	// Kinds are the creature types that Forbiddance hurts, or that Hallow keeps out.
	Kinds []string `json:"kinds"`
	// Feet is how far it reaches from its middle.
	Feet int `json:"feet"`
	// Who are the creature types that Hallow's extra effect works on, and Type the damage
	// type of its Resistance or Vulnerability.
	Who  []string `json:"who,omitempty"`
	Type string   `json:"type,omitempty"`
}

// GroundTypes are the creature types that Forbiddance hurts and that Hallow keeps out.
func GroundTypes() []string {
	return []string{"aberration", "celestial", "elemental", "fey", "fiend", "undead"}
}

// GroundDamageTypes are the damage types of Hallow's Resistance and Vulnerability.
func GroundDamageTypes() []string { return slices.Clone(monsterDamageTypes) }

// IsGroundSpell reports a spell that wards the ground.
func IsGroundSpell(id string) bool { return id == ForbiddanceSpell || id == HallowSpell }

// GroundReach is how far from its middle a Forbiddance or a Hallow can reach.
func GroundReach(id string) int {
	if id == HallowSpell {
		return hallowFeet
	}
	return forbiddanceFeet
}

// GroundWants says what a casting with choice decides besides its area: the types that an
// extra effect works on, and a damage type.
func GroundWants(id, choice string) (who, damageType bool) {
	for _, e := range hallowEffects {
		if id == HallowSpell && e.id == choice {
			return e.who, e.typed
		}
	}
	return false, false
}

// Problem says what is missing or wrong in what the caster of id with choice decided, or
// is "".
func (g HolyGround) Problem(id, choice string) string {
	who, typed := GroundWants(id, choice)
	unknown := func(chosen, known []string) bool {
		return slices.ContainsFunc(chosen, func(one string) bool { return !slices.Contains(known, one) })
	}
	switch {
	case unknown(g.Kinds, GroundTypes()) || unknown(g.Who, LocateCreatureKinds):
		return "That is no type of creature it works on."
	case id == ForbiddanceSpell && len(g.Kinds) == 0:
		return "Choose at least one type of creature that it hurts."
	case g.Feet < GroundStep || g.Feet > GroundReach(id) || g.Feet%GroundStep != 0:
		return fmt.Sprintf("It reaches from %d to %d feet from its middle, in steps of %d feet.", GroundStep, GroundReach(id), GroundStep)
	case who && len(g.Who) == 0:
		return "Choose at least one type of creature that the extra effect works on."
	case !who && len(g.Who) > 0, !typed && g.Type != "":
		return "The extra effect you chose doesn't need that."
	case typed && !slices.Contains(monsterDamageTypes, g.Type):
		return "Choose a damage type for the extra effect."
	}
	return ""
}

// groundChoices are the ways to cast a Forbiddance or a Hallow.
func groundChoices(id string) []SpellChoice {
	switch id {
	case ForbiddanceSpell:
		return []SpellChoice{{ID: "radiant", Label: "It deals Radiant damage"}, {ID: "necrotic", Label: "It deals Necrotic damage"}}
	case HallowSpell:
		out := make([]SpellChoice, len(hallowEffects))
		for i, e := range hallowEffects {
			out[i] = SpellChoice{ID: e.id, Label: e.label}
		}
		return out
	}
	return nil
}

// groundEffect is what a casting of Forbiddance or Hallow with choice at slot does.
func groundEffect(id, choice string, slot int) string {
	if id == ForbiddanceSpell {
		damage := map[string]string{"radiant": "Radiant", "necrotic": "Necrotic"}[choice]
		if damage == "" {
			damage = "Radiant or Necrotic"
		}
		return fmt.Sprintf("An area of up to 40,000 square feet, 30 feet high, is warded against magical travel. Nobody can teleport into it, come in through a portal, or reach it from another plane. A creature of the types that the caster chose takes %dd%d %s damage when it enters the area for the first time on a turn, and when it ends its turn there. One that says the password as it enters takes none.", forbiddanceDice, forbiddanceSides, damage)
	}
	out := fmt.Sprintf("The ground up to %d feet around a point is holy or unholy. Creatures of the types that the caster chose can't willingly enter it, and nobody there is possessed, Charmed or Frightened by them.", hallowFeet)
	for _, e := range hallowEffects {
		if e.id != choice {
			continue
		}
		if e.id == HallowDarkness || e.id == HallowDaylight {
			return out + " " + fmt.Sprintf(e.does, slot)
		}
		return out + " " + e.does
	}
	return out + " The caster adds one more effect of their choice."
}

// groundStrike is what a Forbiddance does to a creature that enters it or ends its turn
// there.
func groundStrike(choice string) WardStrike {
	return WardStrike{Name: "the Forbiddance", Source: ForbiddanceSpell, Damage: []DamageDice{{choice, forbiddanceDice, forbiddanceSides}}}
}

// ForbiddanceDamage is the damage of a Forbiddance that deals damageType.
func ForbiddanceDamage(damageType string) DamageDice { return groundStrike(damageType).Damage[0] }

// wardDaysFor is on how many days in a row a ward has to be cast before it lasts until
// dispelled.
func wardDaysFor(id string) int {
	switch id {
	case ForbiddanceSpell:
		return ForbiddanceDays
	case MagicAuraSpell:
		return MagicAuraDays
	}
	return WardPermanentDays
}

// Needs is on how many days in a row the ward has to be cast before it lasts until
// dispelled.
func (d WardDays) Needs() int { return wardDaysFor(d.Spell) }

// GroundInstance is the Frightened condition that a Hallow with Fear gives the creatures
// on its ground.
func GroundInstance(cast string) ConditionInstance {
	return ConditionInstance{ID: groundInstance + cast, Condition: ConditionFrightened, Source: SourceID(HallowSpell), Creator: wardCreator + cast}
}

const groundInstance = "ground:"

// IsGroundInstance reports the ID of a condition that a Hallow gives.
func IsGroundInstance(id string) bool { return strings.HasPrefix(id, groundInstance) }

// GroundResistance is the Resistance of a creature on the ground of a Hallow.
func GroundResistance(cast, damageType string) ResistanceSource {
	return ResistanceSource{ID: "hallow-" + cast, DamageType: damageType, Name: "Hallow", Origin: SourceID(HallowSpell), Ends: "when it leaves the hallowed ground"}
}
