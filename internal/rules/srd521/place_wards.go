package srd521

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
)

// Place wards are story spells that wait where they were cast: Glyph of Warding,
// Symbol, Guards and Wards, Antipathy/Sympathy and Private Sanctum (SRD 5.2.1
// PDF pp. 109, 136, 137, 156 and 166-167; adapted, see Attribution), and Forbiddance and
// Hallow (holy_ground.go). The
// storyteller says when a creature sets one off. Edda rolls what it does.
const (
	GlyphSpell             = "glyph-of-warding"
	SymbolSpell            = "symbol"
	GuardsWardsSpell       = "guards-and-wards"
	AntipathySympathySpell = "antipathy-sympathy"
	PrivateSanctumSpell    = "private-sanctum"

	GlyphDustMinGP  = 200
	SymbolDustMinGP = 1000
	SilverRodMinGP  = 10
	SilverRodID     = "silver-rod"

	// StoredGlyph is the glyph that holds another spell.
	StoredGlyph = "spell-glyph"

	SymbolDeath    = "death"
	SymbolDiscord  = "discord"
	SymbolFear     = "fear"
	SymbolPain     = "pain"
	SymbolSleep    = "sleep"
	SymbolStunning = "stunning"
	// SymbolGlows is how long a Symbol works on once something has set it off.
	SymbolGlows = 600

	Antipathy = "antipathy"
	Sympathy  = "sympathy"
	// WardImmune is how long a creature that saved against Antipathy/Sympathy
	// can't be affected again.
	WardImmune = 60

	// The effects of Guards and Wards. Each can be dispelled by itself.
	WardCorridors = "corridors"
	WardDoors     = "doors"
	WardStairs    = "stairs"
	WardOther     = "other"

	guardsLights  = "dancing-lights"
	guardsMouths  = "magic-mouth"
	guardsCloud   = "stinking-cloud"
	guardsGust    = "gust-of-wind"
	guardsSuggest = "suggestion"

	// StorySpring sets off a glyph or another ward of the caster in a fight.
	// Outside one the storyteller does.
	StorySpring = "set-off"

	// WardPermanentDays is how many days in a row a caster renews Guards and Wards
	// or Private Sanctum on one area before it lasts until dispelled. Forbiddance needs
	// ForbiddanceDays.
	WardPermanentDays = 365

	// The ways Private Sanctum can secure its area.
	SanctumSound      = "sound"
	SanctumVision     = "vision"
	SanctumSensors    = "sensors"
	SanctumDivination = "divination"
	SanctumTeleport   = "teleport"
	SanctumPlanar     = "planar-travel"

	// DiscordDisadvantage names what Symbol's Discord does to a creature's rolls.
	DiscordDisadvantage = "Discord (Symbol)"
)

// GuardsParts are the effects of Guards and Wards in the order of its rules.
var GuardsParts = []string{WardCorridors, WardDoors, WardStairs, WardOther}

const glyphWorks = " It breaks, and the spell ends without going off, if its surface or object is moved more than 10 feet. A creature notices the glyph only with a Wisdom (Perception) check against the caster's spell save DC."

const glyphCheck = "Is that a surface within your reach, or an object there that can be closed, and does the glyph cover no more than 10 feet across? Can a creature set it off that way, for example by touching it, stepping on it, coming near it or opening the object?"

var placeWardSpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: GlyphSpell, Label: "Glyph of Warding", Level: 3, Casting: CastingHour, RangeFeet: 5, Somatic: true, MaterialText: "powdered diamond worth 200+ GP, consumed", Costly: true}, Dispelled: true, Ward: true,
		Asks: "Where you inscribe the glyph, what sets it off, and who or what doesn't, such as a password", Check: glyphCheck},
	{CohortSpell: CohortSpell{ID: SymbolSpell, Label: "Symbol", Level: 7, Casting: CastingMinute, RangeFeet: 5, Somatic: true, MaterialText: "powdered diamond worth 1,000+ GP, consumed", Costly: true}, Dispelled: true, Ward: true,
		Asks: "Where you inscribe the symbol, what sets it off, and who or what doesn't, such as a password", Check: glyphCheck},
	{CohortSpell: CohortSpell{ID: GuardsWardsSpell, Label: "Guards and Wards", Level: 6, Casting: CastingHour, RangeFeet: 5, Somatic: true, MaterialText: "a silver rod worth 10+ GP", Costly: true}, Seconds: storyDay, Ward: true, Renews: true,
		Asks: "The area with its corridors, doors and stairs, where the last effect is, who is not affected, and a password if you set one", Check: "Are you in or at that area, is it one connected area of at most 2,500 square feet of floor, and no more than 20 feet tall?"},
	{CohortSpell: CohortSpell{ID: AntipathySympathySpell, Label: "Antipathy/Sympathy", Level: 8, Casting: CastingHour, RangeFeet: 60, Somatic: true, MaterialText: "a mix of vinegar and honey"}, Seconds: 10 * storyDay, Ward: true,
		Asks: "The creature or object you enchant, and the kind of creature that it repels or attracts, such as goblins", Check: "Is it within 60 feet and Huge or smaller, and is that one kind of creature?"},
	{CohortSpell: CohortSpell{ID: PrivateSanctumSpell, Label: "Private Sanctum", Level: 4, Casting: CastingTenMinutes, RangeFeet: 120, Somatic: true, MaterialText: "a thin sheet of lead"}, Seconds: storyDay, Ward: true, Renews: true,
		Asks: "The area you secure", Check: "Is it a Cube within 120 feet, from 5 to %d feet on each side?"},
}

var glyphDamage = []struct{ id, label string }{{"acid", "Acid"}, {"cold", "Cold"}, {"fire", "Fire"}, {"lightning", "Lightning"}, {"thunder", "Thunder"}}

// placeWardChoices are the ways to cast a place ward.
func placeWardChoices(id string) []SpellChoice {
	switch id {
	case GlyphSpell:
		out := []SpellChoice{}
		for _, d := range glyphDamage {
			out = append(out, SpellChoice{ID: d.id, Label: "Explosive rune: " + d.label + " damage"})
		}
		return append(out, SpellChoice{ID: StoredGlyph, Label: "Spell glyph: it holds one of your prepared spells"})
	case SymbolSpell:
		return []SpellChoice{
			{ID: SymbolDeath, Label: "Death: 10d10 Necrotic damage"}, {ID: SymbolDiscord, Label: "Discord: they argue, with Disadvantage on attack rolls and ability checks"},
			{ID: SymbolFear, Label: "Fear: Frightened for 1 minute"}, {ID: SymbolPain, Label: "Pain: Incapacitated for 1 minute"},
			{ID: SymbolSleep, Label: "Sleep: Unconscious for 10 minutes"}, {ID: SymbolStunning, Label: "Stunning: Stunned for 1 minute"}}
	case GuardsWardsSpell:
		return []SpellChoice{
			{ID: guardsLights, Label: "With Dancing Lights in four corridors"}, {ID: guardsMouths, Label: "With a Magic Mouth in two places"},
			{ID: guardsCloud, Label: "With a Stinking Cloud in two places"}, {ID: guardsGust, Label: "With a Gust of Wind in one corridor or room"},
			{ID: guardsSuggest, Label: "With a Suggestion in one 5-foot square"}}
	case AntipathySympathySpell:
		return []SpellChoice{{ID: Antipathy, Label: "Antipathy: creatures of one kind are Frightened of it"}, {ID: Sympathy, Label: "Sympathy: creatures of one kind are Charmed by it"}}
	}
	return groundChoices(id)
}

// SanctumProperties are the ways Private Sanctum can secure its area.
func SanctumProperties() []SpellChoice {
	return []SpellChoice{
		{ID: SanctumSound, Label: "Sound can't pass the edge of the area"}, {ID: SanctumVision, Label: "The edge looks dark and foggy, and nobody sees through it, even with Darkvision"},
		{ID: SanctumSensors, Label: "Sensors made by Divination spells can't appear inside or pass the edge"}, {ID: SanctumDivination, Label: "Divination spells can't target creatures inside"},
		{ID: SanctumTeleport, Label: "Nothing can teleport into or out of the area"}, {ID: SanctumPlanar, Label: "Nobody can travel to or from another plane inside it"}}
}

func sanctumSide(slot int) int { return 100 + 100*max(0, slot-4) }

// placeWardEffect is what a casting of a place ward with choice at slot does.
func placeWardEffect(id, choice string, slot int) string {
	switch id {
	case GlyphSpell:
		if choice == StoredGlyph {
			return "The caster hides a glyph, no more than 10 feet across, on a surface or in an object that can be closed, and stores a spell in it. When the glyph goes off, the stored spell takes effect on the creature that set it off, or in an area centered on it, for its full duration. That ends the glyph." + glyphWorks
		}
		kind := "Acid, Cold, Fire, Lightning or Thunder"
		if i := slices.IndexFunc(glyphDamage, func(d struct{ id, label string }) bool { return d.id == choice }); i >= 0 {
			kind = glyphDamage[i].label
		}
		return fmt.Sprintf("The caster hides a glyph, no more than 10 feet across, on a surface or in an object that can be closed. When it goes off, each creature within 20 feet of it makes a Dexterity saving throw and takes %dd8 %s damage, or half as much on a success. That ends the glyph.", 5+max(0, slot-3), kind) + glyphWorks
	case SymbolSpell:
		does := map[string]string{
			SymbolDeath:    "makes a Constitution saving throw and takes 10d10 Necrotic damage, or half as much on a success",
			SymbolDiscord:  "makes a Wisdom saving throw. One that fails argues with other creatures for 1 minute, can't make itself understood, and has Disadvantage on attack rolls and ability checks",
			SymbolFear:     "makes a Wisdom saving throw. One that fails is Frightened for 1 minute and moves at least 30 feet away from the symbol on each of its turns",
			SymbolPain:     "makes a Constitution saving throw. One that fails is Incapacitated for 1 minute",
			SymbolSleep:    "makes a Wisdom saving throw. One that fails is Unconscious for 10 minutes, or until it takes damage or somebody shakes it awake",
			SymbolStunning: "makes a Wisdom saving throw. One that fails is Stunned for 1 minute",
		}[choice]
		if does == "" {
			does = "makes a saving throw against the effect the caster chose"
		}
		return "The caster hides a glyph, no more than 10 feet across, on a surface or in an object that can be closed. When it goes off, it glows for 10 minutes and fills a 60-foot-radius Sphere with Dim Light, and then the spell ends. Each creature there when it goes off, and each that enters the Sphere or ends its turn there while it glows, " + does + "." + glyphWorks
	case GuardsWardsSpell:
		other := map[string]string{
			guardsLights:  "Dancing Lights shine in four corridors and repeat a simple pattern.",
			guardsMouths:  "In two places a Magic Mouth says its message.",
			guardsCloud:   "In two places there is a Stinking Cloud. A creature in it makes a Constitution saving throw, or is Poisoned for that turn and can't take an action. The vapors return within 10 minutes if something disperses them.",
			guardsGust:    "A Gust of Wind blows in one corridor or room. A creature in it makes a Strength saving throw or is pushed 15 feet, and moving against the wind costs double.",
			guardsSuggest: "One 5-foot square holds a Suggestion. A creature that enters it makes a Wisdom saving throw, or is Charmed for up to 8 hours and does what was suggested, unless damage ends that.",
		}[choice]
		if other == "" {
			other = "The caster adds one more effect of their choice."
		}
		return "An area of up to 2,500 square feet is warded in four ways. Corridors: thick fog hides everything in them, and a creature other than the caster that chooses a way there has a 50 percent chance of believing it goes the opposite way. Doors: all are locked as if by Arcane Lock, and up to ten look like plain wall. Stairs: webs fill them. A creature there makes a Dexterity saving throw or is Restrained until it breaks free with a Strength (Athletics) check. The webs grow back in 10 minutes. Last: " + other + " The creatures the caster named, and whoever says the password within 5 feet, aren't affected. Dispel Magic can end each of the four ways, and the spell ends when all four are gone."
	case AntipathySympathySpell:
		out := "The caster enchants one creature or object of Huge size or smaller against one kind of creature. A creature of that kind that comes within 120 feet of it makes a Wisdom saving throw."
		switch choice {
		case Antipathy:
			out += " One that fails is Frightened, and on its turns it must move as far away as possible, by the safest route."
		case Sympathy:
			out += " One that fails is Charmed, and on its turns it must move as close as possible, by the safest route. Within 5 feet it can't willingly move away. If the target damages it, it saves again."
		default:
			out += " One that fails is Frightened with antipathy, or Charmed with sympathy."
		}
		return out + " It saves again when it ends its turn more than 120 feet away. A success frees it, and it can't be affected again for 1 minute."
	case ControlWaterSpell, FaithfulHoundSpell, ProjectImageSpell:
		return directedEffect(id, choice)
	case ContingencySpell:
		return contingencyEffect
	case ForbiddanceSpell, HallowSpell:
		return groundEffect(id, choice, slot)
	case PrivateSanctumSpell:
		return fmt.Sprintf("A Cube of 5 to %d feet on each side is magically secure, in the ways the caster chose when casting.", sanctumSide(slot))
	}
	return ""
}

// WardStrike is what a ward does to a creature it takes hold of.
type WardStrike struct {
	// Name says what of the ward does it.
	Name string
	// Ability is the saving throw, or "" when nobody saves.
	Ability string
	// Damage is rolled once for every creature, and Half what a success takes.
	Damage []DamageDice
	Flat   int
	Half   bool
	// Condition is what a failed save gives, for Seconds, or for as long as the
	// ward works when that is 0.
	Condition string
	Seconds   int
	// DamageEnds ends the hold when the creature takes damage. Repeat has it save
	// again at the end of each of its turns in a fight.
	DamageEnds, Repeat bool
	// Only names the one creature type it affects, or is "".
	Only string
	// Does is what a failed save means besides, for the story.
	Does string
	// Slain is what becomes of a creature that the damage kills, when that isn't
	// just dying.
	Slain string
	// Source is the spell whose rules the hold follows: a stored spell's own, or
	// the one Guards and Wards copies.
	Source string
	// Escape marks a hold that a creature breaks with a Strength (Athletics) check.
	// In a fight it makes a Strength saving throw at the end of its turns instead.
	Escape bool
	// Away has the creature run from the ward on its turns in a fight.
	Away bool
	// Misleads marks the corridors of Guards and Wards, which roll a chance
	// instead of a save.
	Misleads bool
	// Check is the skill that a creature rolls with Ability instead of a save, or "".
	// Does is then what a success gives it.
	Check string
	// Vehicles marks the wave of Control Water, which strikes vehicles, not creatures.
	Vehicles bool
	// Told marks what only the storyteller sets off: in a fight Edda does it by itself,
	// or it can't come up.
	Told bool
	// One says it affects only the creature that set it off, or that is in the
	// place it guards.
	One bool
}

// Holds reports a strike that can leave a creature in the ward's grip.
func (s WardStrike) Holds() bool { return s.Condition != "" }

// EndTurnSave is the saving throw that a creature held in a fight makes at the end
// of each of its turns, or "".
func (s WardStrike) EndTurnSave() string {
	switch {
	case s.Escape:
		return "strength"
	case s.Repeat:
		return s.Ability
	}
	return ""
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
	HypnoticPatternSpell:   {Ability: "wisdom", Condition: ConditionIncapacitated, Seconds: 60, DamageEnds: true, Does: "It is Charmed too, and doesn't move. Somebody can shake it awake."},
	StinkingCloudSpell:     {Ability: "constitution", Condition: ConditionPoisoned, Seconds: 6, Does: "It can't take an action or a Bonus Action that turn."},
}

// storedBlasts are the damaging spells that a glyph can store.
var storedBlasts = []string{
	BurningHandsSpell, ThunderwaveSpell, ShatterSpell, FireballSpell, LightningBoltSpell, BlightSpell, IceStormSpell, VitriolicSphereSpell, BlackTentaclesSpell,
	ConeOfColdSpell, FlameStrikeSpell, InsectPlagueSpell, DisintegrateSpell, FreezingSphereSpell, FingerOfDeathSpell, SunburstSpell,
}

// storedScenes are the spells a glyph can store whose area the storyteller plays,
// because nobody saves against it.
var storedScenes = map[string]string{
	FogCloudSpell:    "Thick fog fills a 20-foot-radius Sphere, larger with a higher slot. Nobody sees through it.",
	SilenceSpell:     "No sound is made in or passes through a 20-foot-radius Sphere, and creatures inside are Deafened.",
	DarknessSpell:    "Magical Darkness fills a 15-foot-radius Sphere, and Darkvision can't see through it.",
	DaylightSpell:    "Sunlight fills a 60-foot-radius Sphere, with Dim Light for 60 feet more.",
	SpikeGrowthSpell: "The ground in a 20-foot radius is full of hard thorns. Each 5 feet that a creature moves there deals it 2d4 Piercing damage.",
}

// standingScenes say what other areas that stay do to a scene.
var standingScenes = map[string]string{
	WebSpell:            "Sticky webs fill a 20-foot Cube. They are Difficult Terrain, nobody sees well through them, and they hold creatures that get stuck.",
	EntangleSpell:       "Grasping plants cover a 20-foot Square of ground, which is Difficult Terrain.",
	SleetStormSpell:     "Freezing sleet fills a 40-foot-tall, 20-foot-radius Cylinder. Nobody sees through it, open flames in it go out, and the ground is slick.",
	StinkingCloudSpell:  "Nauseating yellow gas fills a 20-foot-radius Sphere. Nobody sees through it.",
	InsectPlagueSpell:   "Swarming, biting locusts fill a 20-foot-radius Sphere. Nobody sees well through them, and the area is Difficult Terrain.",
	BlackTentaclesSpell: "Squirming black tentacles fill a 20-foot Square of ground, which is Difficult Terrain.",
	WindWallSpell:       "A wall of strong wind stands up to 50 feet long, 15 feet high and 1 foot thick. It keeps fog, smoke and other gases out, no flying creature or object that is Small or smaller and nothing in gaseous form can pass through it, loose light things brought into it fly upward, and arrows and other ordinary projectiles that cross it miss.",
}

// StandingScene is what the area of a spell that stays does to the scene, for the
// storyteller, or "" for a spell without one.
func StandingScene(id string) string { return cmp.Or(storedScenes[id], standingScenes[id]) }

// GlyphStores reports a spell that a glyph can store.
func GlyphStores(id string) bool {
	_, grips := storedGrips[id]
	return grips || slices.Contains(storedBlasts, id) || storedScenes[id] != ""
}

// Sets reports what a ward can do when something sets it off: which of its effects
// Guards and Wards names, whether a creature swims away from a whirlpool, or "" for
// the others.
func (s StorySpell) Sets(choice string) []string {
	switch s.ID {
	case GlyphSpell, SymbolSpell, AntipathySympathySpell, ContingencySpell, ForbiddanceSpell:
		return []string{""}
	case GuardsWardsSpell:
		if choice == guardsLights || choice == guardsMouths {
			return []string{WardCorridors, WardStairs}
		}
		return []string{WardCorridors, WardStairs, WardOther}
	}
	return directedSets(s.ID, choice)
}

// Strike is what the ward does when a creature sets it off. stored is the spell in
// a spell glyph with the slot it was cast at, and part one of those that Sets names.
func (s StorySpell) Strike(choice string, slot int, stored string, storedSlot int, part string) (WardStrike, bool) {
	switch s.ID {
	case GlyphSpell:
		if choice == StoredGlyph {
			return storedStrike(stored, storedSlot)
		}
		return WardStrike{Name: s.Label, Source: s.ID, Ability: "dexterity", Damage: []DamageDice{{choice, 5 + max(0, slot-3), 8}}, Half: true}, slices.ContainsFunc(glyphDamage, func(d struct{ id, label string }) bool { return d.id == choice })
	case ContingencySpell:
		spell, ok := CohortSpellByID(stored)
		return WardStrike{Name: spell.Label, Source: s.ID, One: true}, ok && ContingencyHolds(stored)
	case ForbiddanceSpell:
		return groundStrike(choice), true
	case SymbolSpell:
		strike, ok := map[string]WardStrike{
			SymbolDeath:    {Ability: "constitution", Damage: []DamageDice{{"necrotic", 10, 10}}, Half: true},
			SymbolDiscord:  {Ability: "wisdom", Condition: ConditionDiscord, Seconds: 60, Does: "It argues with everyone, can't make itself understood, and has Disadvantage on attack rolls and ability checks."},
			SymbolFear:     {Ability: "wisdom", Condition: ConditionFrightened, Seconds: 60, Away: true, Does: "It moves at least 30 feet away from the symbol on each of its turns."},
			SymbolPain:     {Ability: "constitution", Condition: ConditionIncapacitated, Seconds: 60},
			SymbolSleep:    {Ability: "wisdom", Condition: ConditionUnconscious, Seconds: 600, DamageEnds: true, Does: "Somebody can shake it awake."},
			SymbolStunning: {Ability: "wisdom", Condition: ConditionStunned, Seconds: 60},
		}[choice]
		strike.Name, strike.Source = s.Label, s.ID
		return strike, ok
	case AntipathySympathySpell:
		strike := WardStrike{Name: s.Label, Source: s.ID, Ability: "wisdom", Condition: ConditionFrightened, Away: true, Does: "It must move as far away as possible on its turns."}
		if choice == Sympathy {
			strike.Away = false
			strike.Condition, strike.Does = ConditionCharmed, "It must move as close as possible on its turns, and stays within 5 feet once it is there."
		}
		return strike, choice == Antipathy || choice == Sympathy
	case GuardsWardsSpell:
		switch part {
		case WardCorridors:
			return WardStrike{Name: "the corridors", Source: s.ID, Misleads: true, One: true}, true
		case WardStairs:
			return WardStrike{Name: "the webs on the stairs", Source: WebSpell, Ability: "dexterity", Condition: ConditionRestrained, One: true, Escape: true, Does: "It breaks free with a Strength (Athletics) check."}, true
		case WardOther:
			switch choice {
			case guardsCloud:
				strike := storedGrips[StinkingCloudSpell]
				strike.Name, strike.Source, strike.One = "the Stinking Cloud", StinkingCloudSpell, true
				return strike, true
			case guardsGust:
				return WardStrike{Name: "the Gust of Wind", Source: s.ID, Ability: "strength", One: true, Does: "It is pushed 15 feet."}, true
			case guardsSuggest:
				return WardStrike{Name: "the Suggestion", Source: SuggestionSpell, Ability: "wisdom", Condition: ConditionCharmed, Seconds: 8 * storyHour, DamageEnds: true, One: true, Does: "It does what was suggested."}, true
			}
		}
	}
	return directedStrike(s.ID, choice, part)
}

func storedStrike(id string, slot int) (WardStrike, bool) {
	spell, ok := CohortSpellByID(id)
	if !ok || !GlyphStores(id) || slot < spell.Level {
		return WardStrike{}, false
	}
	if strike, ok := storedGrips[id]; ok {
		strike.Name, strike.Source = spell.Label, id
		return strike, true
	}
	if scene := storedScenes[id]; scene != "" {
		return WardStrike{Name: spell.Label, Source: id, Does: scene}, true
	}
	area, _ := AreaSpellByID(id)
	strike := WardStrike{Name: spell.Label, Source: id, Ability: area.Ability, Damage: slices.Clone(area.Damage), Flat: area.Flat, Half: area.HalfOnSave, One: area.Shape == "creature"}
	for i := range strike.Damage {
		if (i == 0 || area.SlotAll) && !area.Fixed {
			strike.Damage[i].Count += (slot - spell.Level) * max(1, area.SlotDice)
		}
	}
	switch id {
	case BlackTentaclesSpell:
		strike.Condition, strike.Seconds, strike.Escape, strike.Does = ConditionRestrained, 60, true, "It breaks free with a Strength (Athletics) check."
	case DisintegrateSpell:
		strike.Slain = "It turns to dust, with everything nonmagical that it wears and carries."
	case FingerOfDeathSpell:
		strike.Slain = "It rises as a Zombie that follows the caster."
	case SunburstSpell:
		strike.Condition, strike.Seconds, strike.Repeat = ConditionBlinded, 60, true
	case ThunderwaveSpell:
		strike.Does = "It is pushed 10 feet away."
	case VitriolicSphereSpell:
		strike.Does = "The acid burns on: it takes 5d4 Acid damage more at the end of its next turn."
	}
	return strike, true
}

// WardWorksOn is how long a ward goes on working after something set it off, or 0
// for one that is over then: a Symbol glows, and a stored spell that needs
// Concentration lasts for its full duration.
func (s StorySpell) WardWorksOn(stored string) int {
	switch s.ID {
	case SymbolSpell:
		return SymbolGlows
	case GlyphSpell:
		strike, ok := storedStrike(stored, 9)
		if !ok || strike.One {
			return 0
		}
		if stored == DaylightSpell {
			return storyHour
		}
		spell, _ := CohortSpellByID(stored)
		return spell.Concentration
	}
	return 0
}

// Instance is the condition a ward gives a creature it holds, until campaign
// second until.
func (s WardStrike) Instance(cast uuid.UUID, part string, until int) ConditionInstance {
	i := ConditionInstance{ID: WardInstanceID(cast, part), Condition: s.Condition, Source: SourceID(s.Source), Until: until}
	if sourceBound[i.Condition] {
		i.Creator = wardCreator + cast.String()
	}
	return i
}

// wardCreator starts the creator of a condition that a ward gives: the creature is
// Frightened of or Charmed by a thing or a place, not by anyone in the fight.
const wardCreator = "ward:"

// WardInstanceID is the ID of the condition that a ward, or part of it, gives.
func WardInstanceID(cast uuid.UUID, part string) string {
	return strings.TrimSuffix(wardCreator+cast.String()+":"+part, ":")
}

// WardWakes reports a condition of a ward that damage to its holder ends.
func WardWakes(i ConditionInstance) bool {
	if !IsWardInstance(i.ID) {
		return false
	}
	return i.Condition == ConditionUnconscious || slices.ContainsFunc([]string{HypnoticPatternSpell, CharmPersonSpell, CharmMonsterSpell, SuggestionSpell}, func(id string) bool { return i.Source == SourceID(id) })
}

// IsWardInstance reports the ID of a condition that a ward gave.
func IsWardInstance(id string) bool { return strings.HasPrefix(id, wardCreator) }

// WardAway is the order of a creature in a fight that runs from a ward.
const WardAway = "ward-away"

// WardDays counts the days in a row on which a caster has renewed a ward on one
// area.
type WardDays struct {
	Area     uuid.UUID `json:"area_id"`
	Spell    string    `json:"spell"`
	Location uuid.UUID `json:"location_id"`
	// What is what the player said of the area at the last casting.
	What string `json:"what"`
	// Day is the campaign day of that casting, and Days how many there were in a row.
	Day  int `json:"day"`
	Days int `json:"days"`
}

// Renews reports a count that a casting at campaign second now adds to.
func (d WardDays) Renews(now int) bool { return d.Days > 0 && now/storyDay-d.Day <= 1 }

// Renewed is the count with a casting at campaign second now. A second casting on
// the same day doesn't add to it.
func (d WardDays) Renewed(now int) WardDays {
	today := now / storyDay
	switch {
	case !d.Renews(now):
		d.Days = 1
	case today > d.Day:
		d.Days = min(d.Needs(), d.Days+1)
	}
	d.Day = today
	return d
}

// Permanent reports an area warded on enough days in a row.
func (d WardDays) Permanent() bool { return d.Days >= d.Needs() }

// SpendStoredSlot expends the slot of the spell that a glyph or a Contingency stores,
// besides its own, and says so on the receipt.
func SpendStoredSlot(b *Build, slot int, r *CohortCastReceipt) error {
	switch {
	case slot < 1 || slot > 9:
		return fmt.Errorf("a stored spell takes a slot of level 1 to 9")
	case isWarlockCaster(b):
		b.Features.PactSlotsSpent++
	case isClassCaster(b):
		spendFeatureSlot(b.Features, slot)
	case b.Casting.SpellCohort.Slots[slot-1] < 1:
		return fmt.Errorf("no level %d spell slot is left for the stored spell", slot)
	default:
		b.Casting.SpellCohort.Slots[slot-1]--
	}
	if slot == r.SlotLevel && r.SlotsAfter > 0 {
		r.SlotsAfter--
	}
	r.Reason += fmt.Sprintf(" The stored spell expended a level %d slot.", slot)
	return nil
}
