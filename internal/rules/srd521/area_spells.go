package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The spell cohort's Circle of the Land spells (SRD 5.2.1 PDF pp. 107-175;
// adapted, see Attribution). An area's members always come from a trusted
// ruling; nothing here derives geometry.
const (
	AcidSplashSpell    = "acid-splash"
	BlightSpell        = "blight"
	BlurSpell          = "blur"
	BurningHandsSpell  = "burning-hands"
	ConeOfColdSpell    = "cone-of-cold"
	FireBoltSpell      = "fire-bolt"
	FireballSpell      = "fireball"
	FogCloudSpell      = "fog-cloud"
	IceStormSpell      = "ice-storm"
	InsectPlagueSpell  = "insect-plague"
	FlameStrikeSpell   = "flame-strike"
	LightningBoltSpell = "lightning-bolt"
	MistyStepSpell     = "misty-step"
	RayOfFrostSpell    = "ray-of-frost"
	ShockingGraspSpell = "shocking-grasp"
	SleepSpell         = "sleep"
	SleetStormSpell    = "sleet-storm"
	LesserRestoration  = "lesser-restoration"

	HoldPersonSpell        = "hold-person"
	FreedomOfMovementSpell = "freedom-of-movement"
	RayOfSicknessSpell     = "ray-of-sickness"
	WebSpell               = "web"
	StinkingCloudSpell     = "stinking-cloud"

	// CohortPlant targets Blight at a nonmagical plant that isn't a creature.
	CohortPlant = "plant"
	// CohortShake spends an action to shake the sleeper out of Sleep.
	CohortShake = "shake"
	// CohortDisperse ends a Fog Cloud or Stinking Cloud a ruled strong wind reaches.
	CohortDisperse = "disperse"

	// RayOfFrostSlowFeet is the Speed a Ray of Frost hit takes away.
	RayOfFrostSlowFeet = 10
	// BlurDisadvantage labels the Disadvantage Blur gives an attack.
	BlurDisadvantage = "target is Blurred"
	// BlurSource is Blur's source ID.
	BlurSource = prefix + "spells/blur"
	// SleepSource is the trusted source of Sleep's condition instances.
	SleepSource = prefix + "spells/sleep"
	// HoldPersonSource, RayOfSicknessSource, WebSource and StinkingCloudSource
	// are the trusted sources of those spells' condition instances.
	HoldPersonSource    = prefix + "spells/hold-person"
	RayOfSicknessSource = prefix + "spells/ray-of-sickness"
	WebSource           = prefix + "spells/web"
	StinkingCloudSource = prefix + "spells/stinking-cloud"
	// EntangleSource is the trusted source of Entangle's Restrained instances.
	EntangleSource = prefix + "spells/entangle"
	// SilenceSource is the trusted source of Silence's Deafened instances.
	SilenceSource = prefix + "spells/silence"
	// AnimalFriendshipSource is the trusted source of Animal Friendship's
	// Charmed instances.
	AnimalFriendshipSource = prefix + "spells/animal-friendship"

	// Webs: the anchoring a trusted ruling states.
	WebAnchored   = "anchored"
	WebSurface    = "surface"
	WebUnanchored = "unanchored"
	// WebSurfaceDepthFeet is the depth of webs layered over a flat surface.
	WebSurfaceDepthFeet = 5

	// FreeEscapeSkill is the Escape action's choice for Freedom of Movement:
	// 5 feet of movement instead of a check.
	FreeEscapeSkill = "free-movement"
	// FreedomOfMovementSeconds is the spell's duration: 1 hour.
	FreedomOfMovementSeconds = 3600
)

var circleSpells = []CohortSpell{
	{ID: AcidSplashSpell, Label: "Acid Splash", Casting: CastingAction, RangeFeet: 60, Somatic: true},
	{ID: PoisonSpraySpell, Label: "Poison Spray", Casting: CastingAction, RangeFeet: 30, Somatic: true},
	{ID: AnimalFriendshipSpell, Label: "Animal Friendship", Level: 1, Casting: CastingAction, RangeFeet: 30, Somatic: true, MaterialText: "a morsel of food"},
	{ID: AlarmSpell, Label: "Alarm", Level: 1, Casting: CastingMinute, Ritual: true, RangeFeet: 30, Somatic: true, MaterialText: "a bell and silver wire"},
	{ID: EntangleSpell, Label: "Entangle", Level: 1, Casting: CastingAction, Concentration: 60, RangeFeet: 90, Somatic: true},
	{ID: SpikeGrowthSpell, Label: "Spike Growth", Level: 2, Casting: CastingAction, Concentration: 600, RangeFeet: 150, Somatic: true, MaterialText: "seven thorns"},
	{ID: SilenceSpell, Label: "Silence", Level: 2, Casting: CastingAction, Ritual: true, Concentration: 600, RangeFeet: 120, Somatic: true},
	{ID: FireBoltSpell, Label: "Fire Bolt", Casting: CastingAction, RangeFeet: 120, Somatic: true},
	{ID: RayOfFrostSpell, Label: "Ray of Frost", Casting: CastingAction, RangeFeet: 60, Somatic: true},
	{ID: ShockingGraspSpell, Label: "Shocking Grasp", Casting: CastingAction, RangeFeet: 5, Somatic: true},
	{ID: BurningHandsSpell, Label: "Burning Hands", Level: 1, Casting: CastingAction, Somatic: true},
	{ID: FogCloudSpell, Label: "Fog Cloud", Level: 1, Casting: CastingAction, Concentration: 3600, RangeFeet: 120, Somatic: true},
	{ID: SleepSpell, Label: "Sleep", Level: 1, Casting: CastingAction, Concentration: 60, RangeFeet: 60, Somatic: true, MaterialText: "a pinch of sand or rose petals"},
	{ID: BlurSpell, Label: "Blur", Level: 2, Casting: CastingAction, Concentration: 60},
	{ID: HoldPersonSpell, Label: "Hold Person", Level: 2, Casting: CastingAction, Concentration: 60, RangeFeet: 60, Somatic: true, MaterialText: "a straight piece of iron"},
	{ID: WebSpell, Label: "Web", Level: 2, Casting: CastingAction, Concentration: 3600, RangeFeet: 60, Somatic: true, MaterialText: "a bit of spiderweb"},
	{ID: RayOfSicknessSpell, Label: "Ray of Sickness", Level: 1, Casting: CastingAction, RangeFeet: 60, Somatic: true},
	{ID: StinkingCloudSpell, Label: "Stinking Cloud", Level: 3, Casting: CastingAction, Concentration: 60, RangeFeet: 90, Somatic: true, MaterialText: "a rotten egg"},
	{ID: FreedomOfMovementSpell, Label: "Freedom of Movement", Level: 4, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "a leather strap"},
	{ID: LesserRestoration, Label: "Lesser Restoration", Level: 2, Casting: CastingBonusAction, RangeFeet: 5, Somatic: true},
	{ID: MistyStepSpell, Label: "Misty Step", Level: 2, Casting: CastingBonusAction},
	{ID: FireballSpell, Label: "Fireball", Level: 3, Casting: CastingAction, RangeFeet: 150, Somatic: true, MaterialText: "a ball of bat guano and sulfur"},
	{ID: LightningBoltSpell, Label: "Lightning Bolt", Level: 3, Casting: CastingAction, Somatic: true, MaterialText: "a bit of fur and a crystal rod"},
	{ID: SleetStormSpell, Label: "Sleet Storm", Level: 3, Casting: CastingAction, Concentration: 60, RangeFeet: 150, Somatic: true, MaterialText: "a miniature umbrella"},
	{ID: BlightSpell, Label: "Blight", Level: 4, Casting: CastingAction, RangeFeet: 30, Somatic: true},
	{ID: IceStormSpell, Label: "Ice Storm", Level: 4, Casting: CastingAction, RangeFeet: 300, Somatic: true, MaterialText: "a mitten"},
	{ID: WindWallSpell, Label: "Wind Wall", Level: 3, Casting: CastingAction, Concentration: 60, RangeFeet: 120, Somatic: true, MaterialText: "a fan and a feather"},
	{ID: ConeOfColdSpell, Label: "Cone of Cold", Level: 5, Casting: CastingAction, Somatic: true, MaterialText: "a small crystal or glass cone"},
	{ID: FlameStrikeSpell, Label: "Flame Strike", Level: 5, Casting: CastingAction, RangeFeet: 60, Somatic: true, MaterialText: "a pinch of sulfur"},
	{ID: InsectPlagueSpell, Label: "Insect Plague", Level: 5, Casting: CastingAction, Concentration: 600, RangeFeet: 300, Somatic: true, MaterialText: "a locust"},
	// Command, a Cleric and Paladin spell, is cast like Hold Person
	// (paladin_spells.go).
	{ID: CommandSpell, Label: "Command", Level: 1, Casting: CastingAction, RangeFeet: CommandRangeFeet},
	// Phantasmal Killer, a Wizard spell, is cast like Hold Monster and saves
	// again at the end of each of its target's turns (phantasmal_killer.go).
	{ID: PhantasmalKillerSpell, Label: "Phantasmal Killer", Level: 4, Casting: CastingAction, Concentration: 60, RangeFeet: 120, Somatic: true},

	// The first wave of Sorcerer and Wizard spells (arcane_spells.go).
	{ID: AcidArrowSpell, Label: "Acid Arrow", Level: 2, Casting: CastingAction, RangeFeet: 90, Somatic: true, MaterialText: "powdered rhubarb leaf"},
	{ID: ChillTouchSpell, Label: "Chill Touch", Casting: CastingAction, RangeFeet: 5, Somatic: true},
	{ID: CharmPersonSpell, Label: "Charm Person", Level: 1, Casting: CastingAction, RangeFeet: 30, Somatic: true},
	{ID: ChromaticOrbSpell, Label: "Chromatic Orb", Level: 1, Casting: CastingAction, RangeFeet: 90, Somatic: true, MaterialText: "a diamond worth 50+ GP", Costly: true},
	{ID: ColorSpraySpell, Label: "Color Spray", Level: 1, Casting: CastingAction, Somatic: true, MaterialText: "a pinch of colorful sand"},
	{ID: BlindnessDeafnessSpell, Label: "Blindness/Deafness", Level: 2, Casting: CastingAction, RangeFeet: 120},
	{ID: CharmMonsterSpell, Label: "Charm Monster", Level: 4, Casting: CastingAction, RangeFeet: 30, Somatic: true},
	{ID: ChainLightningSpell, Label: "Chain Lightning", Level: 6, Casting: CastingAction, RangeFeet: ChainFirstRangeFeet, Somatic: true, MaterialText: "three silver pins", MaxTargets: 4},
	{ID: CircleOfDeathSpell, Label: "Circle of Death", Level: 6, Casting: CastingAction, RangeFeet: 150, Somatic: true, MaterialText: "powder of crushed black pearl worth 500+ GP", Costly: true},
}

// lesserRestorationConditions are the conditions Lesser Restoration ends.
var lesserRestorationConditions = []string{ConditionBlinded, ConditionDeafened, ConditionParalyzed, ConditionPoisoned}

// DamageDice is one damage type's dice.
type DamageDice struct {
	Type         string
	Count, Sides int
}

// AreaSpell is one area spell's source contract. SizeFeet is a Cone's or
// Line's length and a Sphere's or Cylinder's radius.
type AreaSpell struct {
	Shape    string
	SizeFeet int
	// SizePerSlot is added to SizeFeet for each slot level above the spell's.
	SizePerSlot int
	// FromCaster marks a Cone or Line that starts at the caster.
	FromCaster bool
	// Ability is the saving throw, or empty without one.
	Ability string
	// Damage rolls once for every creature. A cantrip multiplies its dice by
	// its tier; a leveled spell adds one die to the first for each slot level
	// above its own.
	Damage     []DamageDice
	HalfOnSave bool
	// Ignites marks flammable objects in the area catching fire.
	Ignites bool
	// UpTo marks an area no larger than SizeFeet: the ruling states its size.
	UpTo bool
	// SlotDice is how many dice of the first damage each slot level above the
	// spell's adds; 0 means one.
	SlotDice int
	// Condition is the condition a failed save gives until the end of the
	// caster's next turn, and Source its trusted source.
	Condition, Source string
	// ConditionSeconds, when set, lasts the condition that long instead, with
	// the same save repeated at the end of each of the creature's turns. The
	// condition then follows the damage save: only a creature that fails it
	// has it.
	ConditionSeconds int
	// Flat is fixed damage added to the first roll; half on a save halves it too.
	Flat int
	// Fixed marks a spell whose higher slot adds no damage dice.
	Fixed bool
	// SlotAll adds the slot dice to every damage type, not only the first
	// (Flame Strike).
	SlotAll bool
	// Later is damage a creature that failed its save takes at the end of its
	// next turn, rolled then (Vitriolic Sphere).
	Later *DamageDice
	// Lasting marks a condition a failed save gives until the spell ends, which
	// the creature may break with a Strength (Athletics) check (Black Tentacles).
	Lasting bool
	// UntilStart marks a condition a failed damage save gives until the start of
	// the caster's next turn (Sunbeam).
	UntilStart bool
	// PushFeet is how far a failed save pushes a creature away from the caster
	// (Thunderwave); Edda has no coordinates, so the receipt says it.
	PushFeet int
	// ConstructDisadvantage marks a save a Construct makes with Disadvantage
	// (Shatter). The creature's ruling must state whether it is one.
	ConstructDisadvantage bool
	// Objects marks damage that nonmagical objects in the area also take with no
	// save (Shatter). The object's ruling must state whether it is magical.
	Objects bool
	// Effect names what a failed save leaves on a creature besides damage and a
	// condition for a short span, for the spells of the second coverage wave:
	// EffectExposed (Faerie Fire), EffectHypnotic (Hypnotic Pattern) and
	// EffectFear (Fear).
	Effect string
	// Waits marks an area that forces no save as it appears: its damage comes
	// later, or when the spell ends.
	Waits bool
	// Steady marks a condition for ConditionSeconds that no later save ends.
	Steady bool
	// User marks an area that always catches whoever makes it.
	User bool
	// Topples marks a failed save that also knocks a creature Prone.
	Topples bool
	// Obliterates marks damage that leaves nothing of a creature it drops to 0 Hit Points.
	Obliterates bool
	// Swallows marks a failed save that destroys the creature and leaves nothing of it. The
	// damage is for one that saves.
	Swallows bool
	// Kinds are the creature types that it harms, or none for all of them.
	Kinds []string
	// Hinders are the creature types that have Disadvantage on the save.
	Hinders []string
	// Spares are the creature types that succeed on the save without a roll.
	Spares []string
}

// Area effects (see AreaSpell.Effect).
const (
	EffectExposed  = "exposed"
	EffectHypnotic = "hypnotic"
	EffectFear     = "fear"
	EffectSlow     = "slow"
	// EffectConfusion is Confusion's turn table (spell_coverage3.go).
	EffectConfusion = "confusion"
	// EffectWeird is Weird's Frightened condition and repeated Psychic damage
	// (spell_coverage4.go).
	EffectWeird = "weird"
	// EffectGrease and EffectTruth are Grease's fall and Zone of Truth's
	// binding (spell_coverage4.go).
	EffectGrease = "grease"
	EffectTruth  = "truth"
	// EffectVanish is the Invisible condition of a Dust of Disappearance.
	EffectVanish = "vanish"
)

var areaSpells = map[string]AreaSpell{
	// Blight has no area: it saves one visible creature.
	BlightSpell:        {Shape: "creature", Ability: "constitution", Damage: []DamageDice{{"necrotic", 8, 8}}, HalfOnSave: true},
	AcidSplashSpell:    {Shape: "sphere", SizeFeet: 5, Ability: "dexterity", Damage: []DamageDice{{"acid", 1, 6}}},
	BurningHandsSpell:  {Shape: "cone", SizeFeet: 15, FromCaster: true, Ability: "dexterity", Damage: []DamageDice{{"fire", 3, 6}}, HalfOnSave: true, Ignites: true},
	FireballSpell:      {Shape: "sphere", SizeFeet: 20, Ability: "dexterity", Damage: []DamageDice{{"fire", 8, 6}}, HalfOnSave: true, Ignites: true},
	CircleOfDeathSpell: {Shape: "sphere", SizeFeet: 60, Ability: "constitution", Damage: []DamageDice{{"necrotic", 8, 8}}, HalfOnSave: true, SlotDice: 2},
	ColorSpraySpell:    {Shape: "cone", SizeFeet: 15, FromCaster: true, Ability: "constitution", Condition: ConditionBlinded, Source: ColorSpraySource},
	ConeOfColdSpell:    {Shape: "cone", SizeFeet: 60, FromCaster: true, Ability: "constitution", Damage: []DamageDice{{"cold", 8, 8}}, HalfOnSave: true},
	LightningBoltSpell: {Shape: "line", SizeFeet: 100, FromCaster: true, Ability: "dexterity", Damage: []DamageDice{{"lightning", 8, 6}}, HalfOnSave: true},
	IceStormSpell:      {Shape: "cylinder", SizeFeet: 20, Ability: "dexterity", Damage: []DamageDice{{"bludgeoning", 2, 10}, {"cold", 4, 6}}, HalfOnSave: true},
	InsectPlagueSpell:  {Shape: "sphere", SizeFeet: 20, Ability: "constitution", Damage: []DamageDice{{"piercing", 4, 10}}, HalfOnSave: true},
	// Flame Strike: a 10-foot-radius, 40-foot-high Cylinder; each of its two
	// damage types gains a die for each slot level above 5.
	FlameStrikeSpell:   {Shape: "cylinder", SizeFeet: 10, Ability: "dexterity", Damage: []DamageDice{{"fire", 5, 6}, {"radiant", 5, 6}}, HalfOnSave: true, SlotAll: true},
	FogCloudSpell:      {Shape: "sphere", SizeFeet: 20, SizePerSlot: 20},
	SleetStormSpell:    {Shape: "cylinder", SizeFeet: 20, Ability: "dexterity"},
	SleepSpell:         {Shape: "sphere", SizeFeet: 5, Ability: "wisdom"},
	StinkingCloudSpell: {Shape: "sphere", SizeFeet: 20, Ability: "constitution"},
	WebSpell:           {Shape: "cube", SizeFeet: 20, Ability: "dexterity"},
	EntangleSpell:      {Shape: "square", SizeFeet: 20, Ability: "strength"},
	SpikeGrowthSpell:   {Shape: "sphere", SizeFeet: 20},
	SilenceSpell:       {Shape: "sphere", SizeFeet: 20},
	AlarmSpell:         {Shape: "cube", SizeFeet: 20, UpTo: true},
	// The conjured areas force their saves later, from their zone.
	ConjureWoodlandBeingsSpell: {Shape: "emanation", SizeFeet: 10, FromCaster: true, Ability: "wisdom", Damage: []DamageDice{{"force", 5, 8}}, HalfOnSave: true},
	// Wind Wall's length is up to 50 feet; its damage is rolled once, when it
	// appears. The ruling must state a continuous path along the ground.
	WindWallSpell: {Shape: "wall", SizeFeet: WindWallLengthFeet, UpTo: true, Ability: "strength", Damage: []DamageDice{{"bludgeoning", 4, 8}}, HalfOnSave: true},

	// The second wave of Sorcerer and Wizard spells (arcane_spells_wave2.go).
	// Disintegrate and Finger of Death save one visible creature, as Blight does.
	// Black Tentacles: a 20-foot square; a failed Strength save takes 3d6
	// Bludgeoning and is Restrained until the spell ends.
	BlackTentaclesSpell:  {Shape: "square", SizeFeet: 20, Ability: "strength", Damage: []DamageDice{{"bludgeoning", 3, 6}}, Fixed: true, Condition: ConditionRestrained, Source: BlackTentaclesSource, Lasting: true},
	DisintegrateSpell:    {Shape: "creature", Ability: "dexterity", Damage: []DamageDice{{"force", 10, 6}}, Flat: DisintegrateFlat, SlotDice: 3},
	FingerOfDeathSpell:   {Shape: "creature", Ability: "constitution", Damage: []DamageDice{{"necrotic", 7, 8}}, Flat: FingerOfDeathFlat, HalfOnSave: true, Fixed: true},
	FreezingSphereSpell:  {Shape: "sphere", SizeFeet: 60, Ability: "constitution", Damage: []DamageDice{{"cold", 10, 6}}, HalfOnSave: true},
	ShatterSpell:         {Shape: "sphere", SizeFeet: 10, Ability: "constitution", Damage: []DamageDice{{"thunder", 3, 8}}, HalfOnSave: true, ConstructDisadvantage: true, Objects: true},
	SunburstSpell:        {Shape: "sphere", SizeFeet: 60, Ability: "constitution", Damage: []DamageDice{{"radiant", 12, 6}}, HalfOnSave: true, Fixed: true, Condition: ConditionBlinded, Source: SunburstSource, ConditionSeconds: 60},
	VitriolicSphereSpell: {Shape: "sphere", SizeFeet: 20, Ability: "dexterity", Damage: []DamageDice{{"acid", 10, 4}}, HalfOnSave: true, SlotDice: 2, Later: &DamageDice{"acid", VitriolicDelayedDice, 4}},

	// The third wave (arcane_spells_wave3.go). Thunderwave is a 15-foot Cube from
	// the caster; Sunbeam a 5-foot-wide, 60-foot Line from the caster whose
	// higher slot adds no damage.
	ThunderwaveSpell: {Shape: "cube", SizeFeet: 15, FromCaster: true, Ability: "constitution", Damage: []DamageDice{{"thunder", 2, 8}}, HalfOnSave: true, PushFeet: ThunderwavePushFeet},
	SunbeamSpell:     {Shape: "line", SizeFeet: 60, FromCaster: true, Ability: "constitution", Damage: []DamageDice{{"radiant", 6, 8}}, HalfOnSave: true, Fixed: true, Condition: ConditionBlinded, Source: SunbeamSource, UntilStart: true},
}

// AreaSpellByID returns an area spell's contract.
func AreaSpellByID(id string) (AreaSpell, bool) {
	a, ok := areaSpells[id]
	return a, ok
}

// SizeAt is the area's size for a spell of spellLevel cast with slot.
func (a AreaSpell) SizeAt(spellLevel, slot int) int {
	return a.SizeFeet + a.SizePerSlot*max(0, slot-spellLevel)
}

// IsCircleSpell reports a spell this file owns, or an item power, which works
// like one.
func IsCircleSpell(id string) bool {
	return IsItemPower(id) || !IsArcaneUtility(id) && slices.ContainsFunc(slices.Concat(circleSpells, arcaneWave2Spells, arcaneWave3Spells, warlockAreaSpells, bardAreaSpells, coverageAreaSpells, coverage2AttackSpells, coverage2AreaSpells, coverage3AreaSpells, coverage4AttackSpells, coverage4AreaSpells, coverage6AreaSpells, coverage7AreaSpells, waitingSpells, gravitySpells, windSpells, movingSpells, conjuredSpirits, quakeSpells, stormSpells, listCircleSpells, saveSpells, heldContracts), func(s CohortSpell) bool { return s.ID == id })
}

// SourceID is a spell's source ID, or that of the item whose power it is.
func SourceID(spell string) string {
	if IsItemPower(spell) {
		return itemSource(powerItem(spell))
	}
	return prefix + "spells/" + itemCasts(spell)
}

// ZoneSpell reports a concentration area the encounter holds as a zone: it
// records who is inside, which sight and movement read, and for most of them
// forces saves on later turns.
func ZoneSpell(id string) bool { _, ok := zoneRules[id]; return ok }

// Zone triggers: when a creature ruled inside a zone makes the zone's save.
const (
	ZoneEnters    = "enters"
	ZoneTurnStart = "turn-start"
	ZoneTurnEnd   = "turn-end"
)

// ZoneRule is what a zone does beyond holding membership.
type ZoneRule struct {
	// Obscurement is the obscurement of the area: Lightly or Heavily Obscured.
	Obscurement string
	// Difficult marks Difficult Terrain.
	Difficult bool
	// Triggers lists the moments a creature inside saves; none for a zone
	// that only obscures.
	Triggers []string
	// MagicalDarkness marks Darkness: Darkvision can't see through it, and
	// Devil's Sight can.
	MagicalDarkness bool
	// Damage marks a zone whose later saves deal the spell's damage again.
	Damage bool
	// LaterType is that damage's type when it differs from the cast's (Wall of
	// Thorns).
	LaterType string
	// Sure marks later damage that allows no saving throw (Wall of Fire).
	Sure bool
	// Halves marks a zone that halves the Speed of a creature inside.
	Halves bool
	// Thick marks ground where each foot of movement costs 4 feet.
	Thick bool
	// Headwind marks wind from the caster: moving closer to them costs 1 extra foot of
	// movement for each foot.
	Headwind bool
	// Drifts marks a cloud that rolls DriftFeet away from the caster at the
	// start of each of its turns.
	Drifts bool
}

var zoneRules = map[string]ZoneRule{
	GuardianOfFaithSpell:       {Triggers: []string{ZoneEnters, ZoneTurnStart}},
	ConjureWoodlandBeingsSpell: {Triggers: []string{ZoneEnters, ZoneTurnEnd}, Damage: true},
	InsectPlagueSpell:          {Obscurement: ObscurementLight, Difficult: true, Triggers: []string{ZoneEnters, ZoneTurnEnd}, Damage: true},
	SleetStormSpell:            {Obscurement: ObscurementHeavy, Difficult: true, Triggers: []string{ZoneEnters, ZoneTurnStart}},
	FogCloudSpell:              {Obscurement: ObscurementHeavy},
	StinkingCloudSpell:         {Obscurement: ObscurementHeavy, Triggers: []string{ZoneTurnStart}},
	WebSpell:                   {Obscurement: ObscurementLight, Difficult: true, Triggers: []string{ZoneEnters, ZoneTurnStart}},
	// Entangle restrains only the creatures in the area when it is cast, and
	// Spike Growth only changes the ground: neither saves again.
	EntangleSpell:    {Difficult: true},
	SpikeGrowthSpell: {Difficult: true},
	// Silence only keeps membership: who is Deafened inside it.
	SilenceSpell: {},
	// Black Tentacles saves on entering and at the end of a creature's turn.
	BlackTentaclesSpell: {Difficult: true, Triggers: []string{ZoneEnters, ZoneTurnEnd}},
}

// ZoneRuleFor returns a zone spell's rule.
func ZoneRuleFor(id string) (ZoneRule, bool) {
	r, ok := zoneRules[id]
	return r, ok
}

// Forces reports whether the zone makes a creature save at trigger.
func (r ZoneRule) Forces(trigger string) bool { return slices.Contains(r.Triggers, trigger) }

// HoldPersonTargets is how many Humanoids Hold Person can hold with slot: one,
// and one more for each slot level above 2.
func HoldPersonTargets(slot int) int { return max(1, slot-1) }

// FreedomOfMovementTargets is how many creatures Freedom of Movement covers
// with slot: one, and one more for each slot level above 4.
func FreedomOfMovementTargets(slot int) int { return max(1, slot-3) }

// DamageRoll is one damage type's roll.
type DamageRoll struct {
	Type  string
	Dice  []int
	Total int
}

// RollAreaDamage rolls an area spell's damage once, for a caster of total
// level casting with slot (0 for a cantrip).
func RollAreaDamage(spell CohortSpell, level, slot int, dice Dice) ([]DamageRoll, error) {
	return RollAreaDamageWith(spell, level, slot, 0, dice)
}

// RollAreaDamageWith is RollAreaDamage with extra dice of the first damage type.
func RollAreaDamageWith(spell CohortSpell, level, slot, extra int, dice Dice) ([]DamageRoll, error) {
	area, ok := AreaSpellByID(spell.ID)
	if !ok || len(area.Damage) == 0 || (spell.Level == 0) != (slot == 0) || (slot != 0 && (slot < spell.Level || slot > 9)) {
		return nil, fmt.Errorf("unsupported area damage")
	}
	out := make([]DamageRoll, 0, len(area.Damage))
	for i, d := range area.Damage {
		count := d.Count
		if IsItemPower(spell.ID) && spell.Level == 0 {
			count = d.Count // It is no cantrip.
		} else if spell.Level == 0 {
			count *= CantripTier(level)
		} else if (i == 0 || area.SlotAll) && !area.Fixed {
			count += (slot - spell.Level) * max(1, area.SlotDice)
		}
		if i == 0 {
			count += extra
		}
		rolls, total, _, err := RollSpellDamage(count, d.Sides, d.Type, dice)
		if err != nil {
			return nil, err
		}
		if i == 0 {
			total += area.Flat
		}
		out = append(out, DamageRoll{d.Type, rolls, total})
	}
	return out, nil
}

// SaveDamage is what one creature takes of a roll after its saving throw.
func (a AreaSpell) SaveDamage(total int, success bool) int {
	switch {
	case success && a.Swallows, !success && !a.Swallows:
		return total
	case a.HalfOnSave:
		return total / 2
	}
	return 0
}

// CoverSaveBonus is the bonus cover from an area's origin adds to a Dexterity
// saving throw.
func CoverSaveBonus(ability, cover string) int {
	if ability != "dexterity" {
		return 0
	}
	switch cover {
	case "half":
		return 2
	case "three-quarters":
		return 5
	}
	return 0
}

// AreaSave is one creature's saving throw facts. AutoFail and AutoSucceed come
// from its conditions or its trusted traits and roll nothing.
type AreaSave struct {
	DC, Modifier int
	Bless        string
	// Bane names a live Bane on the saving creature: its d4 is subtracted.
	Bane                  string
	AutoFail, AutoSucceed bool
	// Advantage rolls the d20 twice and keeps the higher; Disadvantage keeps
	// the lower. Both cancel.
	Advantage, Disadvantage bool
	// Lucky names the Halfling character that rolls this save, "" for any
	// other creature: Luck rerolls a 1.
	Lucky string
	// Held is the saving creature's Bardic Inspiration die, or nil.
	Held *HeldDie `json:"-"`
	// Saver is the ID of the character that rolls this save, "" for any other
	// creature: a feature may answer its failure (save_window.go). Ability and
	// Against are the save's ability and what the player reads that it is for.
	Saver   string `json:"-"`
	Ability string `json:"-"`
	Against string `json:"-"`
	// Deathly says it is against a Necromancy spell or a harmful effect of an Undead.
	Deathly bool `json:"-"`
	// Creature is another creature that rolls this save or check in a fight,
	// which Improve Fate may reach (held_rolls.go), and Test names the roll when
	// it isn't a saving throw with Ability.
	Creature Roller `json:"-"`
	Test     string `json:"-"`
}

// Resolve rolls the save.
func (s AreaSave) Resolve(dice Dice) (bool, error) {
	r, err := s.Roll(dice)
	return r.Success, err
}

// SaveRoll is the account of one rolled save: the d20s (the higher or lower of
// two with Advantage or Disadvantage), the total and the outcome. Auto says
// the save was decided by a condition or trait without a roll.
type SaveRoll struct {
	Dice    []int `json:"dice,omitempty"`
	Die     int   `json:"die,omitempty"`
	Total   int   `json:"total,omitempty"`
	DC      int   `json:"dc"`
	Success bool  `json:"success"`
	Auto    bool  `json:"auto,omitempty"`
	// Luck records the 1 a Halfling's Luck rerolled; the dice hold the new face.
	Luck *LuckReroll `json:"luck,omitempty"`
	// Inspiration is the Bardic Inspiration die the creature added to its failed save.
	Inspiration *InspirationRoll `json:"inspiration,omitempty"`
	// Answered records what a feature did to the character's failed save.
	Answered *AnsweredSave `json:"answered,omitempty"`
}

// Roll rolls the save and keeps its dice.
func (s AreaSave) Roll(dice Dice) (SaveRoll, error) {
	r := SaveRoll{DC: s.DC}
	if s.AutoSucceed || s.AutoFail {
		r.Success, r.Auto = s.AutoSucceed, true
		return r, nil
	}
	count := 1
	if s.Advantage != s.Disadvantage {
		count = 2
	}
	rolls, luck, err := rollD20s(count, roller{lucky: s.Lucky != "", creature: s.Lucky}, dice)
	if err != nil {
		return r, err
	}
	bless, err := rollBless(s.Bless, dice)
	if err != nil {
		return r, err
	}
	bane, err := rollBane(s.Bane, dice)
	if err != nil {
		return r, err
	}
	pick := slices.Max(rolls)
	if s.Disadvantage && !s.Advantage {
		pick = slices.Min(rolls)
	}
	r.Dice, r.Die, r.Luck = rolls, pick, luck
	r.Total = pick + s.Modifier + bless.Bonus() - bane.Bonus()
	if r.Inspiration, err = s.Held.turn(r.Total, s.DC, dice); err != nil {
		return r, err
	}
	r.Total += r.Inspiration.Bonus()
	r.Success = r.Total >= s.DC
	if s.Creature.ID != "" {
		change, _, err := answerNearby(NearbyTest{Roller: s.Creature, Test: s.test(), Success: r.Success, Save: s.Test == ""}, r.Total, s.DC, false, dice)
		if err != nil {
			return r, err
		}
		r.Total += change
		r.Success = r.Total >= s.DC
	}
	if r.Success || s.Saver == "" {
		return r, nil
	}
	answered, err := answerFailedSave(FailedSaveFacts{Saver: s.Saver, Ability: s.Ability, Die: r.Die, Total: r.Total, Single: len(r.Dice) == 1, Against: s.Against, Deathly: s.Deathly}, dice, func(c saveChange) (int, bool, error) {
		switch {
		case c.Succeeds:
			r.Success = true
		case c.Natural == 0:
			again := s
			again.Saver, again.Modifier = "", s.Modifier+c.Bonus
			if r.Luck != nil {
				again.Lucky = ""
			}
			next, err := again.Roll(dice)
			if err != nil {
				return 0, false, err
			}
			r = next
		default:
			r.Total += c.Natural - r.Die + c.Bonus
			r.Success = r.Total >= s.DC
		}
		return r.Total, r.Success, nil
	})
	r.Answered = answered
	return r, err
}

// test names the save or check.
func (s AreaSave) test() string {
	switch {
	case s.Test != "":
		return s.Test
	case s.Ability != "":
		return savedAbility(s.Ability)
	}
	return "saving throw"
}

// AttackSpell is one spell attack's damage: a cantrip rolls one die for each
// of its tiers; a leveled spell rolls Dice dice, and one more for each slot
// level above its own, or Step dice when that is more.
type AttackSpell struct {
	Sides  int
	Type   string
	Ranged bool
	Dice   int
	Step   int
	// Fixed marks a spell whose higher slot or cantrip tier adds rays or
	// beams, not damage dice.
	Fixed bool
	// AddModifier marks a spell whose damage adds the spellcasting ability
	// modifier (Flame Blade).
	AddModifier bool
	// Plus is what an item adds to the damage.
	Plus int
}

var attackSpells = map[string]AttackSpell{
	FireBoltSpell:      {Sides: 10, Type: "fire", Ranged: true},
	RayOfFrostSpell:    {Sides: 8, Type: "cold", Ranged: true},
	ShockingGraspSpell: {Sides: 8, Type: "lightning", Ranged: false},
	RayOfSicknessSpell: {Sides: 8, Type: "poison", Ranged: true, Dice: 2},
	PoisonSpraySpell:   {Sides: 12, Type: "poison", Ranged: true},
	ProduceFlameSpell:  {Sides: 8, Type: "fire", Ranged: true},
	ChillTouchSpell:    {Sides: 10, Type: "necrotic", Ranged: false},
	AcidArrowSpell:     {Sides: 4, Type: "acid", Ranged: true, Dice: 4},
	// Chromatic Orb's damage type is the caster's choice (ChromaticOrbTypes).
	ChromaticOrbSpell: {Sides: 8, Ranged: true, Dice: 3},
	// Scorching Ray's higher slot adds a ray; each ray is its own attack.
	ScorchingRaySpell: {Sides: 6, Type: "fire", Ranged: true, Dice: 2, Fixed: true},
	// Eldritch Blast's cantrip tiers add beams; each beam rolls one d10.
	EldritchBlastSpell: {Sides: 10, Type: "force", Ranged: true, Dice: 1, Fixed: true},
	// Sorcerous Burst's damage type is the caster's choice (SorcerousBurstTypes)
	// and its 8s explode.
	SorcerousBurstSpell: {Sides: 8, Ranged: true},
	// Vampiric Touch is a melee spell attack; it heals the caster by half the
	// Necrotic damage dealt.
	VampiricTouchSpell: {Sides: 6, Type: "necrotic", Ranged: false, Dice: 3},
	ArcaneSwordSpell:   {Sides: 12, Type: "force", Dice: 4, Fixed: true, AddModifier: true},
	// Only the Clenched Fist attacks (AttacksWith).
	ArcaneHandSpell: {Sides: 8, Type: "force", Dice: 5, Step: arcaneHandStep},
}

// AttackSpellByID returns an attack cantrip's contract.
func AttackSpellByID(id string) (AttackSpell, bool) {
	a, ok := attackSpells[id]
	return a, ok
}

// ResolveSpellAttack rolls one spell attack cantrip against armorClass and,
// on a hit, one die per cantrip tier. A Critical Hit rolls them twice.
func ResolveSpellAttack(sheet *CharacterSheet, spell CohortSpell, level, armorClass int, facts IncomingAttack, dice Dice) (*AttackReceipt, error) {
	return ResolveSlotSpellAttack(sheet, spell, level, 0, armorClass, facts, dice)
}

// ResolveSlotSpellAttack rolls one spell attack cast with slot (0 for a
// cantrip). A leveled spell rolls its dice plus one for each slot level above
// its own.
func ResolveSlotSpellAttack(sheet *CharacterSheet, spell CohortSpell, level, slot, armorClass int, facts IncomingAttack, dice Dice) (*AttackReceipt, error) {
	return ResolveChoiceSpellAttack(sheet, spell, level, slot, "", armorClass, facts, dice)
}

// ResolveChoiceSpellAttack is ResolveSlotSpellAttack for a spell whose damage
// type is the caster's choice (Chromatic Orb); other spells pass "".
func ResolveChoiceSpellAttack(sheet *CharacterSheet, spell CohortSpell, level, slot int, damageType string, armorClass int, facts IncomingAttack, dice Dice) (*AttackReceipt, error) {
	cantrip, ok := AttackSpellByID(spell.ID)
	switch spell.ID {
	case ChromaticOrbSpell, SorcerousBurstSpell:
		types := ChromaticOrbTypes
		if spell.ID == SorcerousBurstSpell {
			types = SorcerousBurstTypes
		}
		if !slices.Contains(types, damageType) {
			return nil, fmt.Errorf("unsupported spell attack")
		}
		cantrip.Type = damageType
	default:
		if damageType != "" {
			return nil, fmt.Errorf("unsupported spell attack")
		}
	}
	if !ok || !IsSpellCohortFixture(sheet) || sheet.Spellcasting == nil || armorClass < 1 || dice == nil || (spell.Level == 0) != (slot == 0) || (slot != 0 && (slot < spell.Level || slot > 9)) {
		return nil, fmt.Errorf("unsupported spell attack")
	}
	facts = withInnateAdvantage(sheet, facts)
	modifier := SpellAttackModifier(sheet)
	if len(sheet.spellAttack) > 0 {
		modifier = derived(append(slices.Clone(modifier.Derivation), sheet.spellAttack...)...)
	}
	facts.lucky = HasLuck(sheet)
	attack, err := resolveAttackRoll(sheet.RulesVersion, spell.Label, withExhaustion(sheet, modifier), 0, 0, cantrip.Type, armorClass, facts, dice)
	if err != nil {
		return nil, err
	}
	attack.Kind = SpellCast
	attack.SourceIDs = targetSources(attack, prefix+"spells/"+spell.ID)
	return finishSpellAttackDamage(sheet, spell, cantrip, level, slot, attack, dice)
}

// finishSpellAttackDamage takes an already resolved attack; only a hit rolls
// damage, except the Acid Arrow splash specified by its own source.
func finishSpellAttackDamage(sheet *CharacterSheet, spell CohortSpell, cantrip AttackSpell, level, slot int, attack *AttackReceipt, dice Dice) (*AttackReceipt, error) {
	var err error
	if attack.Outcome == "miss" {
		if spell.ID != AcidArrowSpell {
			return attack, nil
		}
		// The arrow splashes: half of the initial damage, never doubled.
		attack.DamageDice, attack.Damage, attack.SpellBonus, err = RollSpellDamage(cantrip.Dice+slot-spell.Level, cantrip.Sides, cantrip.Type, dice)
		attack.Damage /= 2
		return attack, err
	}
	if StrikeBinds(spell.ID) {
		return attack, nil
	}
	count := CantripTier(level)
	if cantrip.Fixed {
		count = cantrip.Dice
	} else if spell.Level > 0 {
		count = cantrip.Dice + max(1, cantrip.Step)*(slot-spell.Level)
	}
	if attack.Outcome == "critical-hit" {
		count *= 2
	}
	// A Chromatic Orb leaps on the dice it rolls, which Overchannel leaves
	// alone, so they are rolled apart from the maximum they deal.
	if spell.ID == ChromaticOrbSpell && Overchannels(dice) {
		if attack.LeapDice, _, err = RollCohortDice(count, cantrip.Sides, dice); err != nil {
			return nil, err
		}
	}
	attack.DamageDice, attack.Damage, err = RollCohortDice(count, cantrip.Sides, damageDice(dice))
	attack.Damage += cantrip.Plus
	if err == nil && spell.ID == SorcerousBurstSpell {
		attack.DamageDice, attack.Damage, err = ExplodingBurst(attack.DamageDice, sheet.Spellcasting.Modifier.Value, dice)
	}
	// Empowered Evocation or Elemental Affinity adds a modifier to one damage
	// roll of the cast, which a Critical Hit doesn't double.
	if err == nil {
		attack.SpellBonus = TakeDamageBonus(dice, cantrip.Type)
		attack.Damage += attack.SpellBonus
	}
	// Potent Spellcasting adds the Wisdom modifier once to a Druid cantrip's
	// damage, and a Critical Hit doesn't double it.
	if bonus := PotentCantripBonus(sheet, spell); err == nil && bonus != 0 {
		attack.PotentSpellcasting = bonus
		attack.Damage = max(0, attack.Damage+bonus)
		attack.SourceIDs = append(attack.SourceIDs, elementalFurySource)
	}
	if cantrip.AddModifier && err == nil {
		attack.SpellModifier = sheet.Spellcasting.Modifier.Value
		attack.Damage = max(0, attack.Damage+attack.SpellModifier)
	}
	// Agonizing Blast adds the Charisma modifier to the chosen cantrip's
	// damage roll, once per roll; a Critical Hit doesn't double it.
	if bonus := AgonizingBlastBonus(sheet, spell); err == nil && bonus != 0 {
		attack.AgonizingBlast = bonus
		attack.Damage = max(0, attack.Damage+bonus)
		attack.SourceIDs = append(attack.SourceIDs, agonizingBlastSource)
	}
	return attack, err
}

// SeesThroughBlur reports whether an attacker's trusted senses perceive the
// caster with Blindsight, which Total Cover blocks, or with Truesight, which
// also needs line of sight.
func SeesThroughBlur(blindsight, truesight, distance int, lineOfSight bool, cover string) bool {
	if cover == "total" {
		return false
	}
	return blindsight >= distance && blindsight > 0 || truesight >= distance && truesight > 0 && lineOfSight
}

// AreaCast is the slot of the caster's live concentration area.
type AreaCast struct {
	CastID    string `json:"cast_id"`
	SlotLevel int    `json:"slot_level"`
	// Spared are the foes the caster designated as unaffected (Spirit Guardians), and
	// the creatures that hold on to something fixed (Reverse Gravity).
	Spared []string `json:"spared,omitempty"`
	// Sculpted are the creatures Sculpt Spells protects from the spell (Sunbeam).
	Sculpted []string `json:"sculpted,omitempty"`
	// Careful and Type are what Careful Spell and Transmuted Spell do to a bead
	// that explodes later: whom it spares, and its damage type.
	Careful []string `json:"careful,omitempty"`
	Type    string   `json:"type,omitempty"`
	// Storm marks a Call Lightning that took control of a storm that was already there:
	// each bolt deals StormBonusDice more dice.
	Storm bool `json:"storm,omitempty"`
	// Heat is the object a Heat Metal keeps red-hot. It is nil when the metal belongs to
	// a creature of the fight, which keeps it then.
	Heat *HeatedObject `json:"heat,omitempty"`
}

// AreaSaveReceipt is the public account of one later save a zone or Sleep
// forced. It holds no creature statistic.
type AreaSaveReceipt struct {
	RulesVersion string `json:"rules_version"`
	CastID       string `json:"cast_id"`
	Spell        string `json:"spell"`
	CreatureID   string `json:"creature_id"`
	Creature     string `json:"creature"`
	// Trigger is "enters", "turn-start", "turn-end" or "repeat", or "moves"
	// for damage taken by traveling, which has no save. A bead of Delayed Blast
	// Fireball adds BeadExplodes and BeadIgnites.
	Trigger   string   `json:"trigger"`
	Success   bool     `json:"success"`
	Feet      int      `json:"feet,omitempty"`
	Dice      []int    `json:"dice,omitempty"`
	Damage    int      `json:"damage,omitempty"`
	Reason    string   `json:"reason"`
	SourceIDs []string `json:"source_ids"`
}

// circleChoices are the Circle spells' explicit options.
func circleChoices(id string) []SpellChoice {
	switch id {
	case BlightSpell:
		return []SpellChoice{{ID: CohortPlant, Label: "A nonmagical plant that isn't a creature"}}
	case FogCloudSpell:
		return []SpellChoice{{CohortDisperse, "A strong wind disperses your fog (no cost)", true}}
	case StinkingCloudSpell:
		return []SpellChoice{{CohortDisperse, "A strong wind disperses your cloud (no cost)", true}}
	case SleepSpell:
		return []SpellChoice{{CohortShake, "Shake the sleeper awake (action)", true}}
	case HypnoticPatternSpell:
		return []SpellChoice{{CohortShake, "Shake a creature out of its stupor (action)", true}}
	case LesserRestoration:
		var out []SpellChoice
		for _, condition := range lesserRestorationConditions {
			out = append(out, SpellChoice{ID: condition, Label: damageLabel(condition)})
		}
		return out
	case ChromaticOrbSpell:
		var out []SpellChoice
		for _, damageType := range ChromaticOrbTypes {
			out = append(out, SpellChoice{ID: damageType, Label: damageLabel(damageType)})
		}
		return out
	case CommandSpell:
		return commandChoices
	case BlindnessDeafnessSpell:
		return []SpellChoice{{ID: ConditionBlinded, Label: "The Blinded condition"}, {ID: ConditionDeafened, Label: "The Deafened condition"}}
	}
	return arcaneWave2Choices(id)
}

// FreedomOfMovementKey holds a live Freedom of Movement in a character's stats.
const FreedomOfMovementKey = "srd521_freedom_of_movement"

// FreedomOfMovementEffect is one Freedom of Movement on one character.
type FreedomOfMovementEffect struct {
	CastID    string `json:"cast_id"`
	CasterID  string `json:"caster_id"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
}

// DecodeFreedomOfMovement strictly reads a stored Freedom of Movement; missing
// is none.
func DecodeFreedomOfMovement(stats []byte) (*FreedomOfMovementEffect, error) {
	var effect FreedomOfMovementEffect
	found, err := strictKey(stats, FreedomOfMovementKey, &effect)
	if !found {
		return nil, nil
	}
	if err != nil || effect.CastID == "" || effect.CasterID == "" || effect.StartedAt < 0 || effect.ExpiresAt-effect.StartedAt != FreedomOfMovementSeconds && effect.ExpiresAt-effect.StartedAt != potions[OilOfSlipperinessID].Seconds {
		return nil, fmt.Errorf("invalid saved Freedom of Movement effect")
	}
	return &effect, nil
}

// Live reports a spell that protects at campaign second now.
func (f *FreedomOfMovementEffect) Live(now int) bool {
	return f != nil && f.StartedAt <= now && f.ExpiresAt > now
}

// MagicalSource reports an effect that is a spell. Freedom of Movement reads
// only these: a nonmagical effect that restrains or slows is not blanketed.
func MagicalSource(source string) bool {
	return strings.HasPrefix(source, prefix+"spells/") || strings.HasPrefix(source, prefix+"magic-items/")
}

// FreedomBlocks reports a condition a magical effect can't give a creature
// under Freedom of Movement.
func FreedomBlocks(condition string) bool {
	return condition == ConditionParalyzed || condition == ConditionRestrained
}

// Area is the spell's area, at the size the item it is cast from gives it.
func (s CohortSpell) Area() (AreaSpell, bool) {
	area, ok := AreaSpellByID(s.ID)
	if ok && s.AreaFeet > 0 {
		area.SizeFeet = s.AreaFeet
	}
	return area, ok
}

// AllowsSize reports a ruled size the spell takes: exactly the size its slot
// gives, or for an UpTo area any size from 1 foot to it.
func (a AreaSpell) AllowsSize(size, spellLevel, slot int) bool {
	if a.UpTo {
		return size >= 1 && size <= a.SizeAt(spellLevel, slot)
	}
	return size == a.SizeAt(spellLevel, slot)
}
