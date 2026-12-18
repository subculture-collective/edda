package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

// The fourth spell-coverage wave (SRD 5.2.1 PDF pp. 112, 113, 126-127, 130, 132,
// 141, 145, 165, 171 and 175; adapted, see Attribution): spells printed on
// several class lists that the foe roster, the spell riders and the turn effects
// made reachable. They are cohort spells: a caster whose printed list names one
// casts it through the spell cohort path. Nothing here grants production
// casting.
const (
	StarryWispSpell  = "starry-wisp"
	IceKnifeSpell    = "ice-knife"
	FlameBladeSpell  = "flame-blade"
	MeteorSwarmSpell = "meteor-swarm"
	FireStormSpell   = "fire-storm"
	WeirdSpell       = "weird"
	GreaseSpell      = "grease"
	ZoneOfTruthSpell = "zone-of-truth"
	FeatherFallSpell = "feather-fall"

	// FeatherFallKey is the faller's stored effect; the spell lasts 1 minute,
	// descends 60 feet each round, and covers up to five creatures.
	FeatherFallKey         = "srd521_feather_fall"
	FeatherFallSeconds     = 60
	FeatherFallDescentFeet = 60
	FeatherFallTargets     = 5

	// GreaseSeconds and ZoneOfTruthSeconds are the spells' durations, which no
	// Concentration owns: 1 minute and 10 minutes.
	GreaseSeconds      = 60
	ZoneOfTruthSeconds = 600
	GreaseProne        = "Grease: the creature falls Prone"

	// WeirdSource is the source of the Frightened instance a failed Weird save
	// leaves; WeirdRepeatDice and WeirdRepeatSides are the Psychic damage each
	// failed end-of-turn save takes (5d10).
	WeirdSource      = prefix + "spells/weird"
	WeirdRepeatDice  = 5
	WeirdRepeatSides = 10

	// FireStormCubeFeet is the edge of one of Fire Storm's cubes, and
	// FireStormMaxCubes how many the area is made of; a ruling states the cubes'
	// edges laid end to end, 10 to 100 feet.
	FireStormCubeFeet = 10
	FireStormMaxCubes = 10

	// CohortRelease lets go of a Flame Blade (no action; the spell goes on) and
	// CohortReinvoke calls it back (a Bonus Action; no slot).
	CohortRelease  = "release"
	CohortReinvoke = "reinvoke"
	// FlameBladeLightFeet is the Bright Light radius a held blade sheds, and the
	// Dim Light it sheds beyond.
	FlameBladeLightFeet = 10

	// StarryWispLightFeet is the Dim Light a creature a Starry Wisp hit sheds.
	StarryWispLightFeet = 10
	// StarryWispOutline labels the effect on an attack receipt: the creature
	// can't benefit from the Invisible condition.
	StarryWispOutline = "Starry Wisp: the target sheds Dim Light and can't benefit from the Invisible condition"
)

// coverage4AttackSpells are the fourth wave's spell attacks.
var coverage4AttackSpells = []CohortSpell{
	// Starry Wisp: a ranged spell attack against a creature or object within
	// 60 feet for 1d8 Radiant damage (2, 3 and 4 dice at total levels 5, 11 and 17).
	{ID: StarryWispSpell, Label: "Starry Wisp", Casting: CastingAction, RangeFeet: 60, Somatic: true},
	// Ice Knife: a ranged spell attack for 1d10 Piercing, then a burst of Cold
	// (no Verbal component).
	{ID: IceKnifeSpell, Label: "Ice Knife", Level: 1, Casting: CastingAction, RangeFeet: 60, NoVerbal: true, Somatic: true, MaterialText: "a drop of water or a piece of ice"},
}

// coverage4AreaSpells are the fourth wave's damaging area spells.
var coverage4AreaSpells = []CohortSpell{
	// Meteor Swarm: four 40-foot-radius Spheres within 1 mile; the ruling names
	// everyone in any of them, once.
	{ID: MeteorSwarmSpell, Label: "Meteor Swarm", Level: 9, Casting: CastingAction, RangeFeet: 5280, Somatic: true},
	// Fire Storm: up to ten contiguous 10-foot cubes within 150 feet.
	{ID: FireStormSpell, Label: "Fire Storm", Level: 7, Casting: CastingAction, RangeFeet: 150, Somatic: true},
	// Grease: a 10-foot square of ground within 60 feet for 1 minute, no
	// Concentration. Zone of Truth: a 15-foot-radius Sphere within 60 feet for
	// 10 minutes, no Concentration.
	{ID: GreaseSpell, Label: "Grease", Level: 1, Casting: CastingAction, RangeFeet: 60, Somatic: true, MaterialText: "a bit of pork rind or butter"},
	{ID: ZoneOfTruthSpell, Label: "Zone of Truth", Level: 2, Casting: CastingAction, RangeFeet: 60, Somatic: true},
	// Weird: a 30-foot-radius Sphere within 120 feet, Concentration up to 1 minute.
	{ID: WeirdSpell, Label: "Weird", Level: 9, Casting: CastingAction, Concentration: 60, RangeFeet: 120, Somatic: true},
}

// coverage4SelfSpells are the fourth wave's spells that live in the encounter
// on the caster: Flame Blade's blade and its attacks.
var coverage4SelfSpells = []CohortSpell{
	// Flame Blade: a Bonus Action, Concentration up to 10 minutes. The blade is
	// struck with a Magic action (CohortRepeat, a melee spell attack for 3d6
	// Fire plus the spellcasting modifier, 1d6 more for each slot level above 2).
	// Feather Fall: a Reaction when the caster or a creature it sees within 60
	// feet falls. Falls are declared outside encounters, so it is cast there.
	{ID: FeatherFallSpell, Label: "Feather Fall", Level: 1, Casting: CastingReaction, RangeFeet: 60, MaterialText: "a small feather or piece of down", MaxTargets: FeatherFallTargets},
	{ID: FlameBladeSpell, Label: "Flame Blade", Level: 2, Casting: CastingBonusAction, Concentration: 600, Somatic: true, MaterialText: "a sumac leaf"},
}

// IsCoverage4Spell reports a fourth-wave spell that lives on the caster in the
// encounter.
func IsCoverage4Spell(id string) bool {
	return slices.ContainsFunc(coverage4SelfSpells, func(s CohortSpell) bool { return s.ID == id })
}

func coverage4Choices(id string) []SpellChoice {
	if id == FlameBladeSpell {
		return []SpellChoice{
			{ID: CohortRepeat, Label: "Strike with your blade: a melee spell attack (Magic action; no slot)", Slotless: true},
			{ID: CohortRelease, Label: "Let go of your blade (no action; the spell continues)", Slotless: true},
			{ID: CohortReinvoke, Label: "Call your blade back to your hand (Bonus Action; no slot)", Slotless: true},
		}
	}
	return nil
}

func init() {
	attackSpells[StarryWispSpell] = AttackSpell{Sides: 8, Type: "radiant", Ranged: true}
	// Ice Knife: the attack is 1d10 Piercing whatever the slot. The burst is a
	// 5-foot-radius Sphere on the target: a Dexterity save, 2d6 Cold on a
	// failure and nothing on a success, +1d6 for each slot level above 1.
	attackSpells[IceKnifeSpell] = AttackSpell{Sides: 10, Type: "piercing", Ranged: true, Dice: 1, Fixed: true}
	// Flame Blade: 3d6 Fire plus the spellcasting modifier, 1d6 more for each
	// slot level above 2.
	attackSpells[FlameBladeSpell] = AttackSpell{Sides: 6, Type: "fire", Dice: 3, AddModifier: true}
	// Meteor Swarm: each creature in the ruled burst makes a Dexterity save for
	// 20d6 Fire and 20d6 Bludgeoning, half on a success; a nonmagical object
	// nobody wears or carries takes the damage and burns if it is flammable.
	areaSpells[MeteorSwarmSpell] = AreaSpell{Shape: "sphere", SizeFeet: 40, Ability: "dexterity", Damage: []DamageDice{{"fire", 20, 6}, {"bludgeoning", 20, 6}}, HalfOnSave: true, Fixed: true, Ignites: true, Objects: true}
	// Fire Storm: 7d10 Fire, half on a success, and the same for objects.
	areaSpells[FireStormSpell] = AreaSpell{Shape: "cube", SizeFeet: FireStormCubeFeet * FireStormMaxCubes, UpTo: true, Ability: "dexterity", Damage: []DamageDice{{"fire", 7, 10}}, HalfOnSave: true, Fixed: true, Ignites: true, Objects: true}
	// Weird: a Wisdom save for 10d10 Psychic, half on a success; a failure also
	// leaves the Frightened condition (EffectWeird), whose end-of-turn saves
	// take 5d10 Psychic.
	areaSpells[WeirdSpell] = AreaSpell{Shape: "sphere", SizeFeet: 30, Ability: "wisdom", Damage: []DamageDice{{"psychic", 10, 10}}, HalfOnSave: true, Fixed: true, Effect: EffectWeird}
	// Grease: each standing creature in the square saves (Dexterity) or falls
	// Prone, when the spell appears, when it enters first on a turn and when it
	// ends its turn there. The ground is Difficult Terrain.
	areaSpells[GreaseSpell] = AreaSpell{Shape: "square", SizeFeet: 10, Ability: "dexterity", Effect: EffectGrease}
	zoneRules[GreaseSpell] = ZoneRule{Difficult: true, Triggers: []string{ZoneEnters, ZoneTurnEnd}}
	// Zone of Truth: a creature saves (Charisma) when it enters first on a turn
	// or starts its turn in the Sphere; a failure can't deliberately lie there.
	areaSpells[ZoneOfTruthSpell] = AreaSpell{Shape: "sphere", SizeFeet: 15, Ability: "charisma", Effect: EffectTruth}
	zoneRules[ZoneOfTruthSpell] = ZoneRule{Triggers: []string{ZoneEnters, ZoneTurnStart}}
	areaSpells[IceKnifeSpell] = AreaSpell{Shape: "sphere", SizeFeet: 5, Ability: "dexterity", Damage: []DamageDice{{"cold", 2, 6}}}
}

// coverage4Spells lists every spell of this wave.
func coverage4Spells() []CohortSpell {
	return slices.Concat(coverage4AttackSpells, coverage4AreaSpells, coverage4SelfSpells)
}

// FeatherFallMaxFeet is the farthest a fall can be and end within the spell's
// minute: the creature descends 60 feet each round, ten rounds.
const FeatherFallMaxFeet = FeatherFallDescentFeet * (FeatherFallSeconds / 6)

// FeatherFallCovers reports a fall that lands before the spell ends.
func FeatherFallCovers(heightFeet int) bool { return heightFeet <= FeatherFallMaxFeet }

// FeatherFallEffect is the Feather Fall on one faller, saved in its stats until
// its fall resolves or the minute ends.
type FeatherFallEffect struct {
	CastID    string `json:"cast_id"`
	CasterID  string `json:"caster_id"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
	Extended  bool   `json:"extended,omitempty"`
}

// Live reports an effect whose minute has begun and not ended.
func (e *FeatherFallEffect) Live(now int) bool {
	if e == nil {
		return false
	}
	duration := FeatherFallSeconds
	if e.Extended {
		duration = ExtendedOwnedSpellDuration(FeatherFallSpell)
	}
	return e.CastID != "" && e.CasterID != "" && e.StartedAt >= 0 && e.ExpiresAt-e.StartedAt == duration && e.StartedAt <= now && now < e.ExpiresAt
}

// Covers reports whether this live saved effect covers the declared fall's
// height at the pinned per-round descent rate.
func (e *FeatherFallEffect) Covers(heightFeet, now int) bool {
	return e.Live(now) && heightFeet <= FeatherFallDescentFeet*((e.ExpiresAt-e.StartedAt)/6)
}

// DecodeFeatherFall strictly reads a character's stored Feather Fall; a missing
// effect is nil. Unknown fields make it unreadable, and so not live.
func DecodeFeatherFall(stats []byte) (*FeatherFallEffect, error) {
	var envelope map[string]json.RawMessage
	if len(stats) == 0 || json.Unmarshal(stats, &envelope) != nil || len(envelope[FeatherFallKey]) == 0 {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(envelope[FeatherFallKey]))
	d.DisallowUnknownFields()
	var effect FeatherFallEffect
	if d.Decode(&effect) != nil {
		return nil, fmt.Errorf("unreadable Feather Fall")
	}
	return &effect, nil
}
