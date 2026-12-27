package srd521

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// A spell glyph (SRD 5.2.1 PDF pp. 136-137; adapted, see Attribution) holds one prepared
// spell that targets a single creature or an area. The spell takes effect on the creature
// that sets off the glyph, or in an area centered on it, and lasts its full duration with
// nobody concentrating on it. What a spell does here is written as a WardStrike.

// CalmStands stores the Calm Emotions that leaves creatures Indifferent.
const CalmStands = "indifferent"

// storedLasting are the stored spells that go on catching creatures for their whole
// Concentration once something has set off the glyph.
var storedLasting = []string{
	FogCloudSpell, SilenceSpell, DarknessSpell, SpikeGrowthSpell, WebSpell, StinkingCloudSpell, SleetStormSpell, InsectPlagueSpell, BlackTentaclesSpell, CloudkillSpell, IncendiaryCloudSpell,
	SpiritGuardiansSpell, MoonbeamSpell, FlamingSphereSpell, WallOfFireSpell, WallOfThornsSpell, BladeBarrierSpell, GustOfWindSpell, ReverseGravitySpell, EarthquakeSpell,
	ConjureAnimalsSpell, ConjureElementalSpell, ConjureWoodlandBeingsSpell, ConjureCelestialSpell, ConjureFeySpell, SpiritualWeaponSpell, ArcaneHandSpell, ArcaneSwordSpell,
}

// storedSpans are how long the others work on, and how long a gift without Concentration
// lasts.
var storedSpans = map[string]int{
	DaylightSpell: storyHour, GreaseSpell: 60, ZoneOfTruthSpell: 600, GuardianOfFaithSpell: 8 * storyHour, FaithfulHoundSpell: 8 * storyHour,
	MagicCircleSpell: storyHour, TinyHutSpell: 8 * storyHour, HallucinatoryTerrainSpell: storyDay, MirageArcaneSpell: 10 * storyDay, SpeakWithPlantsSpell: 600,
	MageArmorSpell: 8 * storyHour, LongstriderSpell: storyHour, JumpSpell: 60, SanctuarySpell: 60, BarkskinSpell: storyHour, DarkvisionSpell: 8 * storyHour, ProtectionFromPoisonSpell: storyHour, NondetectionSpell: 8 * storyHour,
	TonguesSpell: storyHour, DeathWardSpell: 8 * storyHour, FreedomOfMovementSpell: storyHour, TrueSeeingSpell: storyHour, RegenerateSpell: storyHour, MindBlankSpell: storyDay, ForesightSpell: 8 * storyHour,
}

// storedGifts say what a beneficial spell gives a creature, for the story. On the glyph's
// own caster Edda applies it (GiftOnCaster).
var storedGifts = map[string]string{
	CureWoundsSpell: "", HealingWordSpell: "", MassCureWoundsSpell: "", HealSpell: "", PowerWordHealSpell: "If it is Prone, it can use its Reaction to stand up.", RegenerateSpell: "It regains 1 Hit Point at the start of each of its turns, and lost body parts regrow in 2 minutes.",
	LesserRestoration: "", GreaterRestoration: "", RemoveCurseSpell: "All curses on it end, and its attunement to a cursed item with them.",
	HeroismSpell:                   "It is immune to the Frightened condition and gains Temporary Hit Points at the start of each of its turns.",
	JumpSpell:                      "Once on each of its turns it can jump up to 30 feet by spending 10 feet of movement.",
	LongstriderSpell:               "Its Speed is 10 feet higher.",
	MageArmorSpell:                 "Its base Armor Class is 13 plus its Dexterity modifier while it wears no armor.",
	ProtectionFromEvilAndGoodSpell: "Aberrations, Celestials, Elementals, Fey, Fiends and Undead have Disadvantage on attack rolls against it, and can't possess, charm or frighten it.",
	SanctuarySpell:                 "Whoever aims an attack or a harmful spell at it first makes a Wisdom saving throw, or picks another target. That ends when it attacks, casts a spell or deals damage.",
	ShieldOfFaithSpell:             "It has a +2 bonus to Armor Class.",
	BarkskinSpell:                  "Its Armor Class is at least 17.",
	DarkvisionSpell:                "It has Darkvision out to 150 feet.",
	DragonsBreathSpell:             "With a Magic action it exhales a 15-foot Cone: each creature there makes a Dexterity saving throw, and takes 3d6 damage, or half as much on a success.",
	EnhanceAbilitySpell:            "It has Advantage on ability checks with that ability.",
	EnlargeReduceSpell:             "",
	InvisibilitySpell:              "It has the Invisible condition until it makes an attack roll, deals damage or casts a spell.",
	SpiderClimbSpell:               "It walks on walls and ceilings with its hands free.",
	ProtectionFromPoisonSpell:      "It isn't Poisoned any more, has Advantage on saving throws against that and has Resistance to Poison damage.",
	FlySpell:                       "It has a Fly Speed of 60 feet and can hover.",
	GaseousFormSpell:               "It is a cloud of mist, with everything it wears and carries.",
	HasteSpell:                     "Its Speed is doubled, it has a +2 bonus to Armor Class and Advantage on Dexterity saving throws, and it gets one more action on each of its turns. Afterwards it is lethargic for a turn.",
	NondetectionSpell:              "Divination spells can't target it, and magical scrying sensors don't perceive it.",
	ProtectionFromEnergySpell:      "It has Resistance to that damage.",
	TonguesSpell:                   "It understands every language it hears or sees signed, and is understood.",
	DeathWardSpell:                 "The first time it would drop to 0 Hit Points, it drops to 1 instead, and the ward ends.",
	FreedomOfMovementSpell:         "Difficult Terrain doesn't slow it, and magic can't reduce its Speed or leave it Paralyzed or Restrained.",
	GreaterInvisibilitySpell:       "It has the Invisible condition.",
	StoneskinSpell:                 "It has Resistance to Bludgeoning, Piercing and Slashing damage.",
	TrueSeeingSpell:                "It has Truesight out to 120 feet.",
	SequesterSpell:                 "It is Invisible and in suspended animation: it is Unconscious, it doesn't age and it needs no food, water or air. Divination spells can't find it.",
	MindBlankSpell:                 "It is immune to Psychic damage and to the Charmed condition, and nothing reads its thoughts, its feelings or its alignment.",
	ForesightSpell:                 "It has Advantage on every D20 Test, and others have Disadvantage on attack rolls against it.",
}

// giftCasts are the gifts that Edda gives the glyph's caster as a casting on themselves.
var giftCasts = []string{
	CureWoundsSpell, HealingWordSpell, HealSpell, PowerWordHealSpell, RegenerateSpell, LesserRestoration, GreaterRestoration, RemoveCurseSpell, JumpSpell, LongstriderSpell, MageArmorSpell, SanctuarySpell,
	BarkskinSpell, DarkvisionSpell, ProtectionFromPoisonSpell, NondetectionSpell, TonguesSpell, DeathWardSpell, FreedomOfMovementSpell, TrueSeeingSpell, MindBlankSpell, ForesightSpell,
}

// giftSpells are the ones that would need Concentration. The caster has their effect as
// they would from a potion.
var giftSpells = []string{
	ProtectionFromEvilAndGoodSpell, EnhanceAbilitySpell, EnlargeReduceSpell, InvisibilitySpell, SpiderClimbSpell, FlySpell, GaseousFormSpell, ProtectionFromEnergySpell, GreaterInvisibilitySpell, StoneskinSpell,
	ShieldOfFaithSpell,
}

// The ways a gift reaches the glyph's own caster.
const (
	GiftCast  = "cast"
	GiftLasts = "lasts"
)

// GiftOnCaster is how Edda gives a stored spell to the glyph's caster: GiftCast, GiftLasts,
// or "" for a spell that works on them as on anyone.
func GiftOnCaster(id string) string {
	switch {
	case slices.Contains(giftCasts, id):
		return GiftCast
	case slices.Contains(giftSpells, id):
		return GiftLasts
	}
	return ""
}

// AttackRoll makes the spell attack of a stored spell against a creature. dc is the spell
// save DC of the caster, whose spell attack bonus is 8 less.
func (s WardStrike) AttackRoll(dc, armorClass int, facts IncomingAttack, dice Dice) (*AttackReceipt, error) {
	if !s.Attack || len(s.Damage) == 0 || armorClass < 1 || dice == nil {
		return nil, fmt.Errorf("%s makes no spell attack", s.Name)
	}
	d := s.Damage[0]
	return resolveAttackRollN("srd-5.2.1", s.Name, derived(term("Spell attack", dc-8, "spells/"+s.Source)), s.Flat, d.Count, d.Sides, d.Type, armorClass, facts, dice)
}

// StoredEffect is what a glyph gives its caster of a spell that would need Concentration,
// from campaign second now. It is kept like the effect of a potion.
func (s WardStrike) StoredEffect(id, choice string, slot, now int) PotionEffect {
	return PotionEffect{ID: id, Potion: GlyphSpell, Spell: s.Source, Choice: choice, Slot: slot, StartedAt: now, ExpiresAt: now + s.Seconds}
}

// storedSeconds is how long a stored spell lasts.
func storedSeconds(id string) int {
	spell, _ := CohortSpellByID(id)
	return cmp.Or(spell.Concentration, storedSpans[id])
}

// storedWorksOn is how long a spell goes on working in its area after the glyph went off,
// or 0 for one that acts once.
func storedWorksOn(id string) int {
	_, gift := storedGifts[id]
	switch {
	case gift:
		return 0
	case glyphScene(id) != "" || slices.Contains(storedLasting, id):
		return storedSeconds(id)
	}
	return storedSpans[id]
}

// storedGrips are the spells with a lasting hold that a glyph can store.
var storedGrips = map[string]WardStrike{
	CharmPersonSpell:       {Ability: "wisdom", Condition: ConditionCharmed, Seconds: storyHour, DamageEnds: true, Only: "humanoid", One: true, Does: "It is Friendly to the caster."},
	CharmMonsterSpell:      {Ability: "wisdom", Condition: ConditionCharmed, Seconds: storyHour, DamageEnds: true, One: true, Does: "It is Friendly to the caster."},
	HoldPersonSpell:        {Ability: "wisdom", Condition: ConditionParalyzed, Seconds: 60, Repeat: true, Only: "humanoid", One: true},
	HoldMonsterSpell:       {Ability: "wisdom", Condition: ConditionParalyzed, Seconds: 60, Repeat: true, One: true},
	HideousLaughterSpell:   {Ability: "wisdom", Condition: ConditionIncapacitated, Seconds: 60, Repeat: true, One: true, Does: "It falls Prone and laughs."},
	BlindnessDeafnessSpell: {Ability: "constitution", Condition: ConditionBlinded, Seconds: 60, Repeat: true, One: true},
	EntangleSpell:          {Ability: "strength", Condition: ConditionRestrained, Seconds: 60, Escape: true, Does: "It breaks free with a Strength (Athletics) check."},
	WebSpell:               {Ability: "dexterity", Condition: ConditionRestrained, Seconds: storyHour, Escape: true, Does: "It breaks free with a Strength (Athletics) check."},
	FearSpell:              {Ability: "wisdom", Condition: ConditionFrightened, Seconds: 60, Away: true, Does: "It drops what it holds and runs away."},
	HypnoticPatternSpell:   {Ability: "wisdom", Condition: ConditionIncapacitated, Seconds: 60, DamageEnds: true, Charms: true, Does: "It is Charmed too, and doesn't move. Somebody can shake it awake."},
	StinkingCloudSpell:     {Ability: "constitution", Condition: ConditionPoisoned, Seconds: 6, Does: "It can't take an action or a Bonus Action that turn."},

	AnimalFriendshipSpell:  {Ability: "wisdom", Condition: ConditionCharmed, Seconds: storyDay, DamageEnds: true, Only: "beast", One: true},
	ColorSpraySpell:        {Ability: "constitution", Condition: ConditionBlinded, Seconds: SaveSeconds},
	FaerieFireSpell:        {Ability: "dexterity", State: "outlined in light", Seconds: 60, Does: "It sheds Dim Light in a 10-foot radius and can't benefit from the Invisible condition, and attack rolls against it have Advantage for whoever can see it."},
	GreaseSpell:            {Ability: "dexterity", Prone: true, Does: "It falls Prone. The grease covers a 10-foot Square, which is Difficult Terrain."},
	SleetStormSpell:        {Ability: "dexterity", Prone: true, Does: "It falls Prone and loses its Concentration. The sleet fills a 40-foot-tall, 20-foot-radius Cylinder, which nobody sees through."},
	EarthquakeSpell:        {Ability: "dexterity", Prone: true, Does: "It falls Prone and loses its Concentration. The ground shakes in a 100-foot-radius circle, which is Difficult Terrain, fissures can open, and buildings take 50 Bludgeoning damage a round."},
	GustOfWindSpell:        {Ability: "strength", Does: "It is pushed 15 feet. The wind blows in a Line 60 feet long and 10 feet wide, and moving against it costs double."},
	ReverseGravitySpell:    {Ability: "dexterity", Does: "It falls upward to the top of a Cylinder 100 feet high and 50 feet in radius, and hovers there until the spell ends. Then it falls down again."},
	ZoneOfTruthSpell:       {Ability: "charisma", State: "unable to lie", Seconds: 600, Does: "While it is in the 15-foot-radius Sphere it can't tell a deliberate lie, and it knows that."},
	BanishmentSpell:        {Ability: "charisma", Condition: ConditionIncapacitated, Seconds: 60, One: true, Does: "It is gone to a harmless demiplane. It comes back when the spell ends, but an Aberration, a Celestial, an Elemental, a Fey or a Fiend goes home to its own plane instead if the spell lasts the whole minute."},
	ResilientSphereSpell:   {Ability: "dexterity", State: "enclosed in a sphere", Seconds: 60, One: true, Does: "Nothing passes through the shimmering sphere either way. It can breathe there, and roll the sphere along at half its Speed. A creature larger than Large doesn't fit in."},
	MazeSpell:              {State: "lost in a maze", Seconds: 600, One: true, Does: "It is in a labyrinth on a demiplane. It gets out with a Study action and a DC 20 Intelligence (Investigation) check."},
	LevitateSpell:          {Ability: "constitution", State: "held in the air", Seconds: 600, One: true, Does: "It hangs up to 20 feet above the ground and moves only by pulling itself along something in reach. It comes down gently when the spell ends."},
	SlowSpell:              {Ability: "wisdom", State: "slowed", Seconds: 60, Repeat: true, Does: "Its Speed is halved, it has a -2 penalty to Armor Class and Dexterity saving throws, it takes no Reactions, and on its turn it takes either an action or a Bonus Action, with one attack at most."},
	ConfusionSpell:         {Ability: "wisdom", State: "confused", Seconds: 60, Repeat: true, Does: "It takes no Bonus Actions or Reactions, and a d10 says at the start of each of its turns whether it wanders, does nothing, attacks whoever is next to it or acts as it likes."},
	IrresistibleDanceSpell: {Ability: "wisdom", Condition: ConditionCharmed, Seconds: 60, One: true, Does: "It dances in place with all its movement, has Disadvantage on attack rolls and Dexterity saving throws, and others have Advantage on attack rolls against it. On its turns it can take an action to collect itself and save again.", Saved: "It dances comically until the end of its next turn, with all its movement"},
	ModifyMemorySpell:      {Ability: "wisdom", Condition: ConditionIncapacitated, Seconds: 60, DamageEnds: true, Charms: true, Wary: true, One: true, Does: "It is Charmed too and unaware of its surroundings, though it can hear. Its memories stay as they are, because nobody speaks to change them."},
	RayOfEnfeeblementSpell: {Ability: "constitution", State: "weakened", Seconds: 60, Repeat: true, One: true, Does: "It has Disadvantage on D20 Tests that use Strength and subtracts 1d8 from all its damage rolls.", Saved: "It has Disadvantage on its next attack roll until the start of the caster's next turn"},
}

// storedBlasts are the damaging spells that a glyph can store.
var storedBlasts = []string{
	BurningHandsSpell, ThunderwaveSpell, ShatterSpell, FireballSpell, LightningBoltSpell, BlightSpell, IceStormSpell, VitriolicSphereSpell, BlackTentaclesSpell,
	ConeOfColdSpell, FlameStrikeSpell, InsectPlagueSpell, DisintegrateSpell, FreezingSphereSpell, FingerOfDeathSpell, SunburstSpell,
	BladeBarrierSpell, CallLightningSpell, CircleOfDeathSpell, CloudkillSpell, ConjureAnimalsSpell, ConjureCelestialSpell, ConjureWoodlandBeingsSpell, DelayedBlastSpell, DissonantWhispersSpell, FireStormSpell, FlamingSphereSpell, HarmSpell,
	IncendiaryCloudSpell, InflictWoundsSpell, MeteorSwarmSpell, MindSpikeSpell, MoonbeamSpell, SpiritGuardiansSpell, StormOfVengeanceSpell, SunbeamSpell, TsunamiSpell, WallOfFireSpell, WallOfThornsSpell, WindWallSpell,
}

// glyphScenes are the other stored spells whose area the storyteller plays.
var glyphScenes = map[string]string{
	AntilifeShellSpell:        "A 10-foot Emanation around the glyph keeps living creatures from passing or reaching through it. Constructs and Undead can.",
	AntimagicFieldSpell:       "In a 10-foot radius nobody can cast spells or use a magic item's magic, and spells and magical effects are suppressed.",
	AuraOfLifeSpell:           "In a 30-foot radius creatures have Resistance to Necrotic damage, their Hit Point maximum can't be reduced, and one with 0 Hit Points regains 1 at the start of its turn.",
	CreateDestroyWater:        "Over a 30-foot Cube, up to 10 gallons of water fall as rain and put out open flames, or the fog there is gone, as the caster chose.",
	ForcecageSpell:            "An invisible, immobile prison of force stands around the creature. Nothing passes a solid box, and only small things pass the bars of a cage. Whoever tries to leave by teleportation or planar travel first makes a Charisma saving throw against the spell's DC.",
	GlobeSpell:                "In a 10-foot radius, no spell of level 5 or lower cast from outside affects anything. A higher slot stops one level more each.",
	HallucinatoryTerrainSpell: "The natural terrain in a 150-foot Cube looks, sounds and smells like another kind that the caster chose. Touching it, or an Intelligence (Investigation) check against the spell's DC, gives it away.",
	HolyAuraSpell:             "In a 30-foot radius creatures have Advantage on all saving throws, and others have Disadvantage on attack rolls against them. A Fiend or an Undead that hits one with a melee attack makes a Constitution saving throw or is Blinded until the end of its next turn.",
	MagicCircleSpell:          "Glowing runes ring a Cylinder 20 feet tall and 10 feet in radius. A creature of the chosen kinds can't willingly pass its edge, has Disadvantage on attack rolls across it, and can't charm, frighten or possess anyone across it.",
	MirageArcaneSpell:         "The terrain up to a mile around looks, sounds, smells and feels like another kind that the caster chose, and it can hinder or help movement.",
	PassWithoutTrace:          "Creatures within 30 feet of the glyph have a +10 bonus to Dexterity (Stealth) checks and leave no tracks.",
	PlantGrowthSpell:          "Normal plants in a 100-foot radius grow thick and overgrown. Each foot of movement there costs 4 feet.",
	PurifyFoodAndDrinkSpell:   "All food and drink that isn't magical within 5 feet is free of poison and rot.",
	SpeakWithPlantsSpell:      "Plants within 30 feet can speak, answer simple questions and move out of the way or entangle the ground.",
	TinyHutSpell:              "A 10-foot dome stands around the creature that set it off, still, dim or lit as the caster chose. Others and their spells can't pass through it, and the air inside is comfortable and dry.",
	WallOfForceSpell:          "An invisible wall of force stands there, as a dome or a flat wall. Nothing passes through it, and only Disintegrate destroys it.",
	WallOfStoneSpell:          "A wall of stone, ten panels of 10 by 10 feet and 6 inches thick, stands there. A creature that it would close in can move out of the way with a Dexterity saving throw against the spell's DC. After 10 minutes it stays for good.",
}

// GlyphStores reports a spell that a glyph can store.
func GlyphStores(id string) bool {
	_, ok := CohortSpellByID(id)
	_, grips := storedGrips[id]
	_, gift := storedGifts[id]
	return ok && (grips || gift || slices.Contains(storedBlasts, id) || slices.Contains(storedRolls, id) || glyphScene(id) != "")
}

func glyphScene(id string) string { return cmp.Or(glyphScenes[id], storedScenes[id]) }

// StoredChoices are the ways to store a spell, or none when there is one.
func StoredChoices(id string) []SpellChoice {
	switch id {
	case BlightSpell, DisintegrateSpell, FreezingSphereSpell, SuggestionSpell, ArcaneHandSpell, SpiritGuardiansSpell, PlantGrowthSpell, WallOfForceSpell, WallOfStoneSpell, WallOfIceSpell, PowerWordHealSpell, LevitateSpell, ModifyMemorySpell:
		return nil
	case CalmEmotionsSpell:
		return []SpellChoice{{ID: CalmStands, Label: "they become Indifferent"}, {ID: CalmWard, Label: "nothing charms or frightens them"}}
	case CreateDestroyWater:
		return slices.DeleteFunc(ItemCastChoices(id), func(c SpellChoice) bool { return c.ID != WaterRain && c.ID != WaterFog })
	}
	return contingentChoices(id)
}

// GlyphHolds reports a spell that a glyph cast at slot can hold, stored in a way it has.
func (h HeldSpell) GlyphHolds(slot int) bool {
	spell, ok := CohortSpellByID(h.ID)
	if !ok || !GlyphStores(h.ID) || h.Slot < spell.Level || h.Slot > slot || (h.Words != "") && !StoredAsks(h.ID) {
		return false
	}
	choices := StoredChoices(h.ID)
	return len(choices) == 0 && h.Choice == "" || slices.ContainsFunc(choices, func(c SpellChoice) bool { return c.ID == h.Choice })
}

// StoredAsks reports a stored spell that needs the caster's words, such as a command.
func StoredAsks(id string) bool {
	return slices.Contains([]string{AnimalMessengerSpell, GeasSpell, MagicCircleSpell, PhantasmalForceSpell, SendingSpell, SuggestionSpell}, id)
}

// storedRolls are the stored spells whose numbers are here and not in an area's contract.
var storedRolls = []string{
	AcidArrowSpell, AnimalMessengerSpell, ArcaneHandSpell, ArcaneSwordSpell, BefuddlementSpell, BestowCurseSpell, CalmEmotionsSpell, ChromaticOrbSpell, CommandSpell, ConjureElementalSpell, ConjureFeySpell, ContagionSpell, DispelMagicLow,
	DominateBeastSpell, DominateMonsterSpell, DominatePersonSpell, FaithfulHoundSpell, FleshToStoneSpell, GeasSpell, GuardianOfFaithSpell, GuidingBoltSpell, IceKnifeSpell, MagicMissileSpell, PhantasmalForceSpell, PhantasmalKillerSpell, PolymorphSpell,
	PowerWordKillSpell, PowerWordStunSpell, PrismaticSpraySpell, RayOfSicknessSpell, ScorchingRaySpell, SendingSpell, SleepSpell, SpiritualWeaponSpell, SuggestionSpell, WallOfIceSpell, WeirdSpell,
}

// storedRoll is what one of storedRolls does, cast with up slot levels above its own.
func storedRoll(h HeldSpell, up int) WardStrike {
	said := ""
	if h.Words != "" {
		said = " “" + strings.TrimSpace(h.Words) + "”"
	}
	dice := func(kind string, count, sides int) []DamageDice { return []DamageDice{{kind, count, sides}} }
	switch h.ID {
	case MagicMissileSpell:
		return WardStrike{Damage: dice("force", 3+up, 4), Flat: 3 + up, One: true, Does: "All the darts hit it."}
	case AcidArrowSpell:
		return WardStrike{Attack: true, Grazes: true, Damage: dice("acid", 4+up, 4), Later: dice("acid", 2+up, 4), One: true}
	case ChromaticOrbSpell:
		return WardStrike{Attack: true, Damage: dice(h.Choice, 3+up, 8), One: true}
	case GuidingBoltSpell:
		return WardStrike{Attack: true, Damage: dice("radiant", 4+up, 6), State: "lit up", Seconds: SaveSeconds, One: true, Does: "The next attack roll against it has Advantage."}
	case RayOfSicknessSpell:
		return WardStrike{Attack: true, Damage: dice("poison", 2+up, 8), Condition: ConditionPoisoned, Seconds: SaveSeconds, One: true}
	case ScorchingRaySpell:
		return WardStrike{Attack: true, Rays: 3 + up, Damage: dice("fire", 2, 6), One: true}
	case IceKnifeSpell:
		return WardStrike{Attack: true, Damage: dice("piercing", 1, 10), Burst: &WardStrike{Ability: "dexterity", Damage: dice("cold", 2+up, 6)}}
	case SpiritualWeaponSpell:
		return WardStrike{Attack: true, Damage: dice("force", 1+up, 8), Flat: h.Modifier, One: true, Does: "The weapon stays by it, and attacks again on each later turn."}
	case ArcaneSwordSpell:
		return WardStrike{Attack: true, Damage: dice("force", 4, 12), Flat: h.Modifier, One: true, Does: "The sword stays by it, and attacks again on each later turn."}
	case ArcaneHandSpell:
		return WardStrike{Attack: true, Damage: dice("force", 5+2*up, 8), One: true, Does: "The hand stays by it, and strikes again on each later turn."}
	case ConjureFeySpell:
		return WardStrike{Attack: true, Damage: dice("psychic", 3+up, 12), Flat: h.Modifier, Condition: ConditionFrightened, Seconds: SaveSeconds, One: true, Does: "The Fey spirit stays by it, and attacks again on each later turn."}
	case ConjureElementalSpell:
		return WardStrike{Ability: "dexterity", Damage: dice(ElementalDamage(h.Choice), 8+up, 8), Condition: ConditionRestrained, Seconds: 600, Repeat: true, One: true, Each: dice(ElementalDamage(h.Choice), 4+up, 8),
			Does: "The spirit holds it, and deals damage again each time it fails the save again."}
	case GuardianOfFaithSpell:
		return WardStrike{Ability: "dexterity", Damage: dice("radiant", 0, 0), Flat: 20, Half: true, One: true, Does: "The guardian vanishes when it has dealt 60 damage in all."}
	case FaithfulHoundSpell:
		return WardStrike{Ability: "dexterity", Damage: dice("force", 4, 8), One: true, Does: "The unseen hound barks, and bites whatever comes within 5 feet of it."}
	case WallOfIceSpell:
		return WardStrike{Ability: "dexterity", Damage: dice("cold", 10+2*up, 6), Half: true, Does: "It is pushed to one side. The wall of ice stands for 10 minutes: each 10-foot section has Armor Class 12 and 30 Hit Points, and the frigid air left by a broken one deals 5d6 Cold damage to whoever crosses it, or half with a Constitution saving throw."}
	case SleepSpell:
		return WardStrike{Ability: "wisdom", Condition: ConditionIncapacitated, Seconds: 60, DamageEnds: true, Tries: 1, Sleepers: true, Does: "At the end of its next turn it saves again.",
			Then: &WardStrike{Condition: ConditionUnconscious, Seconds: 60, DamageEnds: true, Does: "Somebody can shake it awake."}}
	case FleshToStoneSpell:
		return WardStrike{Ability: "constitution", Condition: ConditionRestrained, Seconds: 60, Tries: FleshToStoneSaves, Spares: "construct", One: true, Does: "It saves again at the end of each of its turns: three failures turn it to stone, three successes free it.", Saved: "Its Speed is 0 until the start of the caster's next turn",
			Then: &WardStrike{Condition: ConditionPetrified, Does: "It stays stone until an effect such as Greater Restoration ends that."}}
	case ContagionSpell:
		disease := fmt.Sprintf("It has Disadvantage on %s saving throws while it is Poisoned.", abilityLabels[h.Choice])
		return WardStrike{Ability: "constitution", Damage: dice("necrotic", 11, 8), Condition: ConditionPoisoned, Seconds: 7 * storyDay, Tries: 3, One: true, Does: disease + " It saves again at the end of each of its turns: three successes end the spell, three failures make it last.",
			Then: &WardStrike{Condition: ConditionPoisoned, Seconds: 7 * storyDay, Does: disease}}
	case PowerWordStunSpell:
		return WardStrike{Most: PowerWordStunHPLimit, Condition: ConditionStunned, Again: "constitution", One: true, Does: "It makes a Constitution saving throw at the end of each of its turns, and a success frees it.",
			Beyond: &WardStrike{Does: "It has too many Hit Points to be Stunned. Its Speed is 0 until the start of the caster's next turn"}}
	case PowerWordKillSpell:
		return WardStrike{Most: PowerWordKillThreshold, Kills: true, One: true, Beyond: &WardStrike{Damage: dice("psychic", PowerWordKillDice, 12)}}
	case BefuddlementSpell:
		return WardStrike{Ability: "intelligence", Damage: dice("psychic", 10, 12), Half: true, State: "befuddled", One: true, Does: "It can't cast spells or take the Magic action. Every 30 days it repeats the save, and Greater Restoration, Heal or Wish ends that too."}
	case WeirdSpell:
		return WardStrike{Ability: "wisdom", Damage: dice("psychic", 10, 10), Half: true, Condition: ConditionFrightened, Seconds: 60, Repeat: true, Does: fmt.Sprintf("Each time it fails the save again it takes %dd%d Psychic damage more.", WeirdRepeatDice, WeirdRepeatSides)}
	case PhantasmalKillerSpell:
		return WardStrike{Ability: "wisdom", Damage: dice("psychic", 4+up, PhantasmalSides), Half: true, State: "haunted by its worst fears", Seconds: 60, Repeat: true, One: true, Does: "It has Disadvantage on ability checks and attack rolls, and takes the damage again each time it fails the save again."}
	case PhantasmalForceSpell:
		return WardStrike{Ability: "intelligence", State: "caught by a phantasm", Seconds: 60, One: true, Does: "Only it perceives this:" + said + ". It takes that for real, and a dangerous phantasm deals it 2d8 Psychic damage on each of the caster's turns. A Study action and an Intelligence (Investigation) check against the spell's DC end it."}
	case CalmEmotionsSpell:
		strike := WardStrike{Ability: "charisma", State: "Indifferent", Seconds: 60, DamageEnds: true, Only: "humanoid", Order: CalmIndifferent, Does: "It stands down, until it or an ally takes damage."}
		if h.Choice == CalmWard {
			strike.State, strike.DamageEnds, strike.Order, strike.Does = "calm", false, "", "It can't be Charmed or Frightened, and what has already done that to it is suppressed."
		}
		return strike
	case CommandSpell:
		return WardStrike{Ability: "wisdom", State: "commanded", Seconds: SaveSeconds, One: true, Does: "The word is " + strings.ReplaceAll(choiceLabel(h), " you", " the caster") + "."}
	case SuggestionSpell:
		return WardStrike{Ability: "wisdom", Condition: ConditionCharmed, Seconds: 8 * storyHour, DamageEnds: true, One: true, Does: "It does what was suggested:" + said + "."}
	case GeasSpell:
		seconds, _ := GeasDuration(h.Slot)
		return WardStrike{Ability: "wisdom", Condition: ConditionCharmed, Seconds: seconds, One: true, Does: "It is under this command:" + said + ". It takes 5d10 Psychic damage when it acts against that, at most once a day."}
	case DominateBeastSpell, DominatePersonSpell, DominateMonsterSpell:
		only := map[string]string{DominateBeastSpell: "beast", DominatePersonSpell: "humanoid"}[h.ID]
		return WardStrike{Ability: "wisdom", Condition: ConditionCharmed, Seconds: DominateSeconds(h.ID, h.Slot), DamageSave: true, Wary: true, Only: only, One: true, Does: "It does what the caster commands, and without a command it only protects itself. Each time it takes damage it saves again."}
	case BestowCurseSpell:
		seconds, _ := BestowCurseDuration(h.Slot)
		strike := WardStrike{Ability: "wisdom", State: "cursed", Seconds: seconds, One: true, Does: "When the caster damages it with an attack, it takes 1d8 Necrotic damage more."}
		switch kind, ability, _ := BestowCurseChoice(h.Choice); kind {
		case "ability":
			strike.Does = "It has Disadvantage on " + abilityLabels[ability] + " checks and saving throws."
		case BestowCurseDodge:
			strike.Does = "At the start of each of its turns in a fight it makes a Wisdom saving throw, or takes the Dodge action."
		}
		return strike
	case PolymorphSpell:
		return WardStrike{Ability: "wisdom", State: "in the shape of a " + strings.Split(choiceLabel(h), " (")[0], Seconds: storyHour, One: true, Becomes: h.Choice, Does: "It keeps its alignment, its personality and its own Hit Points, and has the Beast's Hit Points as Temporary Hit Points. It turns back when they are gone."}
	case PrismaticSpraySpell:
		return WardStrike{Ability: "dexterity", Does: "Rays of light flash from the glyph, and a d8 says which one strikes each creature."}
	case AnimalMessengerSpell:
		return WardStrike{Ability: "charisma", State: "carrying the message", Seconds: storyDay, Only: "beast", One: true, Does: "It sets out with this message:" + said + ". A Beast of a Challenge Rating above 0 isn't affected."}
	case SendingSpell:
		return WardStrike{One: true, Does: "It hears this in its mind, knows who sends it if it knows the caster, and can answer at once:" + said + "."}
	case DispelMagicLow:
		return WardStrike{One: true, Dispels: h.Slot, Does: "Every spell of the slot's level or lower on it ends, and a higher one ends when the caster's ability check says so."}
	}
	return WardStrike{}
}

// storedGift is what a beneficial spell gives.
func storedGift(h HeldSpell, up int) WardStrike {
	spell, _ := CohortSpellByID(h.ID)
	strike := WardStrike{Gift: true, Willing: slices.Contains(willingGifts, h.ID), One: h.ID != MassCureWoundsSpell, Seconds: storedSeconds(h.ID), Does: storedGifts[h.ID]}
	if strike.Seconds > 0 || h.ID == SequesterSpell {
		strike.State = "under " + spell.Label
	}
	switch h.ID {
	case CureWoundsSpell:
		strike.Heals = DamageDice{"", 2 + 2*up, 8}
	case HealingWordSpell:
		strike.Heals = DamageDice{"", 2 + 2*up, 4}
	case MassCureWoundsSpell:
		strike.Heals = DamageDice{"", 5 + up, 8}
	case RegenerateSpell:
		strike.Heals, strike.Flat = DamageDice{"", 4, 8}, 15
	case HealSpell:
		strike.Flat, strike.Cures = HealAmount(h.Slot), HealEndedConditions()
	case PowerWordHealSpell:
		strike.Flat, strike.Cures = allHitPoints, []string{ConditionCharmed, ConditionFrightened, ConditionParalyzed, ConditionPoisoned, ConditionStunned}
	case LesserRestoration:
		strike.Cures = []string{h.Choice}
	case ProtectionFromPoisonSpell:
		strike.Cures = []string{ConditionPoisoned}
	case GreaterRestoration:
		if h.Choice == ConditionCharmed || h.Choice == ConditionPetrified {
			strike.Cures = []string{h.Choice}
		} else {
			strike.Does = "This is over on it: " + strings.ToLower(choiceLabel(h)) + "."
		}
	case EnlargeReduceSpell:
		strike.Does = "It is one size larger, has Advantage on Strength checks and saving throws, and its weapon and Unarmed Strike hits deal 1d4 damage more."
		if h.Choice == ReduceChoice {
			strike.Ability, strike.Does = "constitution", "It is one size smaller, has Disadvantage on Strength checks and saving throws, and its weapon and Unarmed Strike hits deal 1d4 damage less."
		}
	}
	if h.ID == CureWoundsSpell || h.ID == HealingWordSpell || h.ID == MassCureWoundsSpell {
		strike.Flat = h.Modifier
	}
	if label, _, _ := strings.Cut(choiceLabel(h), ":"); label != "" && strike.State != "" {
		strike.State += " (" + label + ")"
	}
	return strike
}

// willingGifts are the beneficial spells that only a willing creature takes.
var willingGifts = []string{
	BarkskinSpell, DarkvisionSpell, DragonsBreathSpell, FlySpell, ForesightSpell, FreedomOfMovementSpell, GaseousFormSpell, HasteSpell, HeroismSpell, JumpSpell, MageArmorSpell, MindBlankSpell, NondetectionSpell,
	ProtectionFromEnergySpell, ProtectionFromEvilAndGoodSpell, SequesterSpell, SpiderClimbSpell, StoneskinSpell, TrueSeeingSpell,
}

// allHitPoints is more than any creature has.
const allHitPoints = 10000

// choiceLabel is what the option of a stored spell is called, or "".
func choiceLabel(h HeldSpell) string {
	for _, c := range StoredChoices(h.ID) {
		if c.ID == h.Choice {
			return c.Label
		}
	}
	return ""
}

// storedStrike is what a stored spell does to a creature.
func storedStrike(h HeldSpell) (WardStrike, bool) {
	spell, ok := CohortSpellByID(h.ID)
	if !ok || !GlyphStores(h.ID) || h.Slot < spell.Level {
		return WardStrike{}, false
	}
	_, gift := storedGifts[h.ID]
	strike, grips := storedGrips[h.ID]
	switch up := h.Slot - spell.Level; {
	case h.ID == BlindnessDeafnessSpell:
		strike.Condition = h.Choice
	case grips:
	case gift:
		strike = storedGift(h, up)
	case slices.Contains(storedRolls, h.ID):
		strike = storedRoll(h, up)
	case glyphScene(h.ID) != "":
		strike = WardStrike{Does: glyphScene(h.ID)}
		if label := choiceLabel(h); label != "" {
			strike.Does += " The caster chose: " + strings.ToLower(label[:1]) + label[1:] + "."
		}
		if h.Words != "" {
			strike.Does += " The kinds: “" + strings.TrimSpace(h.Words) + "”."
		}
	default:
		strike = storedBlast(h.ID, up)
	}
	strike.Name, strike.Source = spell.Label, h.ID
	for _, next := range []**WardStrike{&strike.Burst, &strike.Then, &strike.Beyond} {
		if *next != nil {
			copied := **next
			copied.Name, copied.Source = spell.Label, h.ID
			*next = &copied
		}
	}
	return strike, true
}

// storedBlast is what one of storedBlasts does: its area's contract, and what it does
// besides the damage.
func storedBlast(id string, up int) WardStrike {
	area, _ := AreaSpellByID(id)
	strike := WardStrike{Ability: area.Ability, Damage: slices.Clone(area.Damage), Flat: area.Flat, Half: area.HalfOnSave, One: area.Shape == "creature"}
	for i := range strike.Damage {
		if (i == 0 || area.SlotAll) && !area.Fixed {
			strike.Damage[i].Count += up * max(1, area.SlotDice)
		}
	}
	switch id {
	case BlackTentaclesSpell:
		strike.Condition, strike.Seconds, strike.Escape, strike.Each, strike.Does = ConditionRestrained, 60, true, slices.Clone(strike.Damage), "It breaks free with a Strength (Athletics) check."
	case DisintegrateSpell:
		strike.Slain = "It turns to dust, with everything nonmagical that it wears and carries."
	case FingerOfDeathSpell:
		strike.Slain = "It rises as a Zombie that follows the caster."
	case SunburstSpell:
		strike.Condition, strike.Seconds, strike.Repeat = ConditionBlinded, 60, true
	case SunbeamSpell:
		strike.Condition, strike.Seconds = ConditionBlinded, SaveSeconds
	case StormOfVengeanceSpell:
		strike.Condition, strike.Seconds, strike.Does = ConditionDeafened, 300, "The storm goes on for 1 minute, and the storyteller tells what it does."
	case ThunderwaveSpell:
		strike.Does = "It is pushed 10 feet away."
	case VitriolicSphereSpell:
		strike.Later = []DamageDice{*area.Later}
	case WindWallSpell:
		strike.Does = standingScenes[id]
	case TsunamiSpell:
		strike.Does = "The wall of water, 300 feet high, carries it along and moves on, 50 feet a round."
	case DissonantWhispersSpell:
		strike.Does = "It must use its Reaction, if it can, to move as far away as it can."
	}
	return strike
}
