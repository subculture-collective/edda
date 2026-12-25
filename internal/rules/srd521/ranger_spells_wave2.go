package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The second wave of Ranger spells of the isolated spell cohort (SRD 5.2.1 PDF
// pp. 126-175; adapted, see Attribution): Druidcraft, Elementalism, Produce
// Flame, Protection from Energy, Water Breathing, Water Walk, Nondetection,
// Locate Animals or Plants and Wind Wall, and moving Hunter's Mark. The Druid
// cantrips are on the Ranger's list only with Druidic Warrior
// (RangerSpellAccess). Nothing here grants production casting.
const (
	DruidcraftSpell           = "druidcraft"
	ElementalismSpell         = "elementalism"
	ProduceFlameSpell         = "produce-flame"
	ProtectionFromEnergySpell = "protection-from-energy"
	WaterBreathingSpell       = "water-breathing"
	WaterWalkSpell            = "water-walk"
	NondetectionSpell         = "nondetection"
	LocateAnimalsOrPlants     = "locate-animals-or-plants"
	WindWallSpell             = "wind-wall"
	SpeakWithPlantsSpell      = "speak-with-plants"

	// Druidcraft's options.
	DruidcraftWeather = "weather"
	DruidcraftBloom   = "bloom"
	DruidcraftSensory = "sensory"
	DruidcraftFire    = "fire"

	// Elementalism's options. A sculpt names its material: "sculpt-dirt".
	ElementalismAir    = "air"
	ElementalismEarth  = "earth"
	ElementalismFire   = "fire"
	ElementalismWater  = "water"
	ElementalismSculpt = "sculpt-"

	// FlameAttack hurls the flame Produce Flame holds; CohortExtinguish
	// dismisses it; CohortMove moves Hunter's Mark.
	FlameAttack       = "attack"
	CohortExtinguish  = "extinguish"
	CohortMove        = "move"
	ProduceFlameRange = 60
	// ProduceFlameSeconds is how long the flame lasts: 10 minutes.
	ProduceFlameSeconds = 600
	// NondetectionDustMinGP is the diamond dust Nondetection consumes.
	NondetectionDustMinGP = 25
	// WaterBreathingSeconds, WaterWalkSeconds and NondetectionSeconds are the
	// spells' durations: 24 hours, 1 hour and 8 hours.
	WaterBreathingSeconds = 24 * 3600
	WaterWalkSeconds      = 3600
	NondetectionSeconds   = 8 * 3600
	// WaterTargets is how many willing creatures Water Breathing and Water Walk
	// cover.
	WaterTargets = 10
	// LocateNatureFeet is how far Locate Animals or Plants reaches: 5 miles.
	LocateNatureFeet = 5 * 5280
	// WindWallLengthFeet, WindWallHeightFeet and WindWallThicknessFeet size the
	// wall; its length is up to the first.
	WindWallLengthFeet    = 50
	WindWallHeightFeet    = 15
	WindWallThicknessFeet = 1
)

// rangerWave2Spells are the second wave's spells outside the area path. Wind
// Wall is an area spell and is listed with the others (circleSpells).
var rangerWave2Spells = []CohortSpell{
	{ID: DruidcraftSpell, Label: "Druidcraft", Casting: CastingAction, RangeFeet: 30, Somatic: true},
	{ID: ElementalismSpell, Label: "Elementalism", Casting: CastingAction, RangeFeet: 30, Somatic: true},
	{ID: ProduceFlameSpell, Label: "Produce Flame", Casting: CastingBonusAction, Somatic: true},
	{ID: LocateAnimalsOrPlants, Label: "Locate Animals or Plants", Level: 2, Casting: CastingAction, Ritual: true, Somatic: true, MaterialText: "a bit of fur from a bloodhound"},
	{ID: ProtectionFromEnergySpell, Label: "Protection from Energy", Level: 3, Casting: CastingAction, Concentration: 3600, RangeFeet: 5, Somatic: true},
	{ID: WaterBreathingSpell, Label: "Water Breathing", Level: 3, Casting: CastingAction, Ritual: true, RangeFeet: 30, Somatic: true, MaterialText: "a short reed and a piece of straw", MaxTargets: WaterTargets},
	{ID: WaterWalkSpell, Label: "Water Walk", Level: 3, Casting: CastingAction, Ritual: true, RangeFeet: 30, Somatic: true, MaterialText: "a piece of cork", MaxTargets: WaterTargets},
	{ID: SpeakWithPlantsSpell, Label: "Speak with Plants", Level: 3, Casting: CastingAction, Somatic: true},
	{ID: AnimalMessengerSpell, Label: "Animal Messenger", Level: 2, Casting: CastingAction, Ritual: true, RangeFeet: MessengerRangeFeet, Somatic: true, MaterialText: "a morsel of food"},
	{ID: MeldStoneSpell, Label: "Meld into Stone", Level: 3, Casting: CastingAction, Ritual: true, Somatic: true},
	{ID: PlantGrowthSpell, Label: "Plant Growth", Level: 3, Casting: CastingAction, RangeFeet: PlantGrowthRangeFeet, Somatic: true},
	{ID: NondetectionSpell, Label: "Nondetection", Level: 3, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "a pinch of diamond dust worth 25+ GP, consumed", Costly: true},
}

// ProtectionTypes are the damage types Protection from Energy can name.
var ProtectionTypes = []string{"acid", "cold", "fire", "lightning", "thunder"}

// LocateNatureKinds are the Beast and Plant kinds a Locate Animals or Plants
// search can name. The search is by kind: never one individual.
var LocateNatureKinds = []string{"bear", "boar", "deer", "snake", "spider", "wolf", "fern", "mushroom", "oak", "pine"}

var sculptMaterials = []string{"dirt", "sand", "fire", "smoke", "mist", "water"}

// wave2Choices are the second wave's explicit options.
func wave2Choices(id string) []SpellChoice {
	var out []SpellChoice
	switch id {
	case SpeakWithPlantsSpell:
		return []SpellChoice{
			{ID: PlantsPart, Label: "Ask plants to part: their Difficult Terrain becomes ordinary", Slotless: true},
			{ID: PlantsTangle, Label: "Ask plants to tangle: ordinary ground they cover becomes Difficult Terrain", Slotless: true},
		}
	case AnimalMessengerSpell:
		return []SpellChoice{{ID: MessengerJourney, Label: "Settle the messengers whose journeys have ended", Slotless: true}}
	case MeldStoneSpell:
		return []SpellChoice{
			{ID: MeldLeave, Label: "Leave the stone where you entered it (5 feet of movement; ends the spell)", Slotless: true},
			{ID: MeldExpelled, Label: "Resolve your expulsion from a ruined stone", Slotless: true},
		}
	case PlantGrowthSpell:
		return []SpellChoice{{ID: PlantEnrichment, Label: "Enrichment: 8 hours of casting double the harvest within half a mile for a year"}}
	case DruidcraftSpell:
		return []SpellChoice{
			{ID: DruidcraftWeather, Label: "Weather Sensor: a Tiny effect forecasting your location's next 24 hours"},
			{ID: DruidcraftBloom, Label: "Bloom: a flower blossoms, a seed pod opens or a leaf bud blooms"},
			{ID: DruidcraftSensory, Label: "Sensory Effect: a harmless effect in a 5-foot Cube"},
			{ID: DruidcraftFire, Label: "Fire Play: light or snuff out a candle, a torch or a campfire"},
		}
	case ElementalismSpell:
		out = []SpellChoice{
			{ID: ElementalismAir, Label: "Beckon Air: a breeze in a 5-foot Cube"},
			{ID: ElementalismEarth, Label: "Beckon Earth: thin dust or sand on a 5-foot square, or one word in dirt"},
			{ID: ElementalismFire, Label: "Beckon Fire: harmless embers and scented smoke in a 5-foot Cube"},
			{ID: ElementalismWater, Label: "Beckon Water: a cool mist in a 5-foot Cube, or 1 cup of clean water"},
		}
		for _, material := range sculptMaterials {
			out = append(out, SpellChoice{ID: ElementalismSculpt + material, Label: "Sculpt Element: crudely shape up to 1 cubic foot of " + material + " for 1 hour"})
		}
	case ProduceFlameSpell:
		return []SpellChoice{
			{ID: FlameAttack, Label: "Hurl the flame: a ranged spell attack within 60 feet (Magic action; the flame stays)", Slotless: true},
			{ID: CohortExtinguish, Label: "Dismiss your flame (no action)", Slotless: true},
		}
	case HuntersMarkSpell:
		return []SpellChoice{{ID: CohortMove, Label: "Move the mark to a new creature (Bonus Action; no slot)", Slotless: true}}
	case ProtectionFromEnergySpell:
		for _, damageType := range ProtectionTypes {
			out = append(out, SpellChoice{ID: damageType, Label: damageLabel(damageType)})
		}
	case LocateAnimalsOrPlants:
		for _, kind := range LocateNatureKinds {
			out = append(out, SpellChoice{ID: kind, Label: damageLabel(kind)}, SpellChoice{ID: CohortRitualPrefix + kind, Label: damageLabel(kind) + ", cast as a Ritual (10 minutes longer; no slot)", Slotless: true})
		}
	}
	return out
}

// wave2ChoiceRequired reports a spell that cannot be cast without a choice.
func wave2ChoiceRequired(id string) bool {
	return slices.Contains([]string{DruidcraftSpell, ElementalismSpell, ProtectionFromEnergySpell, LocateAnimalsOrPlants}, id)
}

// IsRangerSpell reports a spell the Ranger path of the cohort owns.
func IsRangerSpell(id string) bool {
	return slices.ContainsFunc(slices.Concat(rangerCohortSpells, rangerWave2Spells, rangerWave3Spells, warlockCohortSpells, coverageEffectSpells), func(s CohortSpell) bool { return s.ID == id })
}

// CastingFor is the spell's casting time for choice: hurling Produce Flame's
// flame takes a Magic action, though casting it takes a Bonus Action.
func (s CohortSpell) CastingFor(choice string) string {
	if (s.ID == SpiritualWeaponSpell || s.ID == HeatMetalSpell) && choice == CohortRepeat || Compels(choice) {
		return CastingBonusAction
	}
	if choice == StoryRecall || choice == StoryHide {
		return CastingAction
	}
	if (s.ID == ProduceFlameSpell && choice == FlameAttack) || choice == CohortRepeat || choice == CohortFamiliarDismiss || choice == CohortFamiliarDismissForever || choice == CohortFamiliarReappear {
		return CastingAction
	}
	if choice == CohortFamiliarSenses || choice == ArcaneSwordRepeat || choice == DancingLightsMove || choice == ClairvoyanceSwitch || choice == ArcaneEyeMove || choice == StoryCommand || HandLater(choice) || MovesArea(choice) && areaMoves[s.ID].Casting == CastingBonusAction {
		return CastingBonusAction
	}
	return s.Casting
}

// NeedsComponents reports a choice that casts the spell. Hurling the flame
// Produce Flame holds, and moving Hunter's Mark, cast nothing again. Neither
// does an item's own power.
func (s CohortSpell) NeedsComponents(choice string) bool {
	return !IsItemPower(s.ID) && !(s.ID == ProduceFlameSpell && choice == FlameAttack) && choice != CohortRepeat && !FollowUp(choice)
}

// DruidcraftForecasts are the weather a trusted ruling can forecast, with the
// harmless sign the Weather Sensor shows.
var DruidcraftForecasts = map[string]string{
	"clear":  "a golden orb",
	"cloudy": "a grey wisp",
	"rain":   "a small cloud",
	"snow":   "falling snowflakes",
	"fog":    "a curl of mist",
	"wind":   "a spinning leaf",
	"storm":  "a flicker of harmless lightning",
}

// ElementalismOutcome is what one Elementalism option does.
func ElementalismOutcome(choice string) (string, bool) {
	if material, ok := strings.CutPrefix(choice, ElementalismSculpt); ok {
		if !slices.Contains(sculptMaterials, material) {
			return "", false
		}
		return fmt.Sprintf("a crude shape, such as a creature, forms from up to 1 cubic foot of %s and lasts 1 hour; it is no larger, no stone or metal, and no fine tool", material), true
	}
	switch choice {
	case ElementalismAir:
		return "a breeze in a 5-foot Cube ripples cloth, stirs dust, rustles leaves and closes open doors and shutters; a door or shutter someone or something holds open is unaffected, and it moves nothing with force", true
	case ElementalismEarth:
		return "a thin, harmless shroud of dust or sand covers a 5-foot square, or one word in your handwriting appears in a patch of dirt or sand", true
	case ElementalismFire:
		return "a thin cloud of harmless embers and colored, scented smoke fills a 5-foot Cube; the embers can light candles, torches or lamps there, and the scent lingers 1 minute", true
	case ElementalismWater:
		return "a cool mist lightly dampens creatures and objects in a 5-foot Cube, or 1 cup of clean water fills an open container or surface and evaporates after 1 minute", true
	}
	return "", false
}

// DruidcraftOutcome is what one Druidcraft option does. A weather forecast
// needs the trusted forecast it shows.
func DruidcraftOutcome(choice, forecast string) (string, bool) {
	switch choice {
	case DruidcraftWeather:
		sign, ok := DruidcraftForecasts[forecast]
		if !ok {
			return "", false
		}
		return fmt.Sprintf("%s, a Tiny harmless sensory effect, forecasts %s at your location for the next 24 hours; it lasts 1 round", sign, forecast), true
	case DruidcraftBloom:
		return "a flower blossoms, a seed pod opens or a leaf bud blooms at once", true
	case DruidcraftSensory:
		return "a harmless sensory effect, such as falling leaves, spectral dancing fairies, a gentle breeze, an animal's sound or a faint odor of skunk, fills a 5-foot Cube", true
	case DruidcraftFire:
		return "a candle, a torch or a campfire you choose is lit or snuffed out", true
	}
	return "", false
}

// FlameEffect is the flame Produce Flame holds in the caster's hand.
type FlameEffect struct {
	CastID    string `json:"cast_id"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
}

func (f FlameEffect) valid() bool {
	return f.CastID != "" && f.StartedAt >= 0 && f.ExpiresAt-f.StartedAt == ProduceFlameSeconds
}

// Live reports a flame at campaign second now.
func (f *FlameEffect) Live(now int) bool {
	return f != nil && f.valid() && f.StartedAt <= now && now < f.ExpiresAt
}

// FlameDismissal checks a dismissal of the caster's own flame through the
// shared dismissal adapter; it costs no action. It returns "" when it can be
// dismissed. Casting the spell again, expiry and the caster's incapacity keep
// their own effects.
func FlameDismissal(flame *FlameEffect, casterID string, incapacitated bool, now int) string {
	if !flame.Live(now) {
		return "No flame to dismiss."
	}
	span := EffectSpan{CastID: flame.CastID, CasterID: casterID, Spell: ProduceFlameSpell, StartedAt: flame.StartedAt, ExpiresAt: flame.ExpiresAt}
	if _, err := DismissSpan([]EffectSpan{span}, flame.CastID, casterID, incapacitated, now); err != nil {
		return strings.ToUpper(err.Error()[:1]) + err.Error()[1:] + "."
	}
	return ""
}

// FlameLight is Produce Flame's light: Bright for 20 feet, then Dim for 20 more.
const FlameLight = "Bright Light in a 20-foot radius and Dim Light 20 feet beyond it, with no heat and no ignition"

// ProtectionResistances is Resistance to one damage type from one cast.
func ProtectionResistances(castID, damageType string) []ResistanceSource {
	if !slices.Contains(ProtectionTypes, damageType) {
		return nil
	}
	return []ResistanceSource{{ID: ProtectionFromEnergySpell + "-" + castID + "-" + damageType, DamageType: damageType, Name: "Protection from Energy", Origin: "Protection from Energy", Ends: "when the spell ends"}}
}

// NatureFind is one trusted fact about a Beast or Plant: its kind, where it is
// and how far.
type NatureFind struct {
	Kind         string `json:"kind"`
	Direction    string `json:"direction"`
	DistanceFeet int    `json:"distance_feet"`
}

// NatureDirections are the directions a ruling can state.
var NatureDirections = []string{"north", "northeast", "east", "southeast", "south", "southwest", "west", "northwest", "up", "down"}

// LocateKind is the kind a Locate Animals or Plants choice names, with or
// without the Ritual prefix.
func LocateKind(choice string) string { return strings.TrimPrefix(choice, CohortRitualPrefix) }

// PlantEvent is one trusted fact the plants of a scene know: what happened in
// the past day.
type PlantEvent struct {
	HoursAgo int    `json:"hours_ago"`
	Event    string `json:"event"`
}

// PlantMemory is the events plants can tell: only those of the past day, and
// only what the trusted ruling states. Plants know nothing else.
func PlantMemory(events []PlantEvent) []PlantEvent {
	var out []PlantEvent
	for _, e := range events {
		if e.HoursAgo >= 0 && e.HoursAgo <= 24 && e.Event != "" {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, func(a, b PlantEvent) int { return a.HoursAgo - b.HoursAgo })
	return out
}

// ClosestNature is the closest find of kind within 5 miles, or false when none
// is. A kind not named, or beyond 5 miles, finds nothing; it never answers for
// an individual.
func ClosestNature(finds []NatureFind, kind string) (NatureFind, bool) {
	var closest NatureFind
	found := false
	for _, f := range finds {
		if f.Kind == kind && f.DistanceFeet >= 0 && f.DistanceFeet <= LocateNatureFeet && slices.Contains(NatureDirections, f.Direction) && (!found || f.DistanceFeet < closest.DistanceFeet) {
			closest, found = f, true
		}
	}
	return closest, found
}

// waterCapabilityLabel labels the stored effects the sheet lists as capabilities.
var waterCapabilityLabel = map[string]string{
	WaterBreathingSpell: "Water Breathing: breathes underwater and keeps its normal respiration",
	WaterWalkSpell:      "Water Walk: crosses liquid surfaces as harmless solid ground",
	NondetectionSpell:   "Nondetection: can't be targeted by Divination or perceived through magical scrying sensors",
}

func init() {
	for spell, rule := range map[string]struct{ Potency, Seconds int }{
		WaterBreathingSpell: {1, WaterBreathingSeconds},
		WaterWalkSpell:      {1, WaterWalkSeconds},
		NondetectionSpell:   {1, NondetectionSeconds},
	} {
		rangerEffectRules[spell] = rule
	}
}

// applyWave2Effects lists the live stored effects of the second wave on a
// sheet at campaign second now, as capabilities that play nothing by
// themselves.
func applyWave2Effects(sheet *CharacterSheet, effects []RangerEffect, recipient string, now int) {
	for _, spell := range []string{WaterBreathingSpell, WaterWalkSpell, NondetectionSpell} {
		if _, ok := governingRangerEffect(effects, spell, recipient, now); ok {
			sheet.Capabilities = append(sheet.Capabilities, Capability{ID: spell, Label: waterCapabilityLabel[spell], SourceID: SourceID(spell)})
		}
	}
	for _, c := range coverageCapabilities {
		if _, ok := governingRangerEffect(effects, c.spell, recipient, now); ok {
			sheet.Capabilities = append(sheet.Capabilities, Capability{ID: c.spell, Label: c.label, SourceID: SourceID(c.spell), Playable: c.spell == JumpSpell})
		}
	}
	applyCoverageSenses(sheet, effects, recipient, now)
	if e, ok := governingRangerEffect(effects, ProtectionFromPoisonSpell, recipient, now); ok {
		sheet.Resistances = append(sheet.Resistances, ProtectionFromPoisonResistance(e.CastID))
		sheet.Capabilities = append(sheet.Capabilities, Capability{ID: ProtectionFromPoisonSpell, Label: "Protection from Poison: Advantage on saving throws to avoid or end the Poisoned condition", SourceID: SourceID(ProtectionFromPoisonSpell)})
	}
}
