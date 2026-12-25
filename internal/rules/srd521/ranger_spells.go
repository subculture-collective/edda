package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// The Ranger spells of the isolated spell cohort (SRD 5.2.1 PDF pp. 107-175;
// adapted, see Attribution). They are cast by the entitled Ranger fixture with
// its Wisdom and its half-caster slots. Membership is checked against the
// printed Ranger list (RangerSpellAccess); nothing here grants production
// casting.
const (
	AlarmSpell            = "alarm"
	AnimalFriendshipSpell = "animal-friendship"
	BarkskinSpell         = "barkskin"
	DarkvisionSpell       = "darkvision"
	EnhanceAbilitySpell   = "enhance-ability"
	EntangleSpell         = "entangle"
	FindTrapsSpell        = "find-traps"
	GoodberrySpell        = "goodberry"
	HuntersMarkSpell      = "hunters-mark"
	LongstriderSpell      = "longstrider"
	PassWithoutTrace      = "pass-without-trace"
	PoisonSpraySpell      = "poison-spray"
	SilenceSpell          = "silence"
	SpikeGrowthSpell      = "spike-growth"
	StoneskinSpell        = "stoneskin"

	// RangerEffectsKey holds a character's live non-concentration spell
	// effects: Longstrider, Barkskin, Darkvision, the water spells and Mage
	// Armor. The name stays for saved characters.
	RangerEffectsKey = "srd521_ranger_effects"

	// Alarm's explicit modes.
	AlarmAudible = "audible"
	AlarmMental  = "mental"

	// GoodberryCount is how many berries one cast creates, and
	// GoodberrySeconds how long an uneaten one lasts.
	GoodberryCount   = 10
	GoodberrySeconds = 24 * 3600
	// GoodberryKey marks an item as one of the spell's berries.
	GoodberryKey = "srd521_goodberry"
	// StoneskinDustMinGP is the diamond dust Stoneskin consumes.
	StoneskinDustMinGP = 100

	// EnhanceSource is the source of Enhance Ability's Advantage.
	EnhanceSource = prefix + "spells/enhance-ability"
	// EnhanceAdvantage labels the Advantage Enhance Ability gives a check.
	EnhanceAdvantage = "Enhance Ability"
)

// rangerCohortSpells are the Ranger spells outside the area/attack path.
const MessageSpell = "message"
const MessageReadReply = "read-reply"
const MessageDismiss = "dismiss-message"
const MessageSeconds = 6

var rangerCohortSpells = []CohortSpell{
	{ID: ConjureAnimalsSpell, Label: "Conjure Animals", Level: 3, Casting: CastingAction, RangeFeet: ConjureAnimalsRange, Concentration: ConjureAnimalsSeconds, Somatic: true},
	{ID: ConjureWoodlandBeingsSpell, Label: "Conjure Woodland Beings", Level: 4, Casting: CastingAction, Concentration: ConjureWoodlandBeingsSeconds, Somatic: true},
	{ID: MessageSpell, Label: "Message", Casting: CastingAction, RangeFeet: 120, NoVerbal: true, Somatic: true, MaterialText: "a copper wire"},
	{ID: CommuneNatureSpell, Label: "Commune with Nature", Level: 5, Casting: CastingMinute, Ritual: true, Somatic: true},
	{ID: LongstriderSpell, Label: "Longstrider", Level: 1, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "a pinch of dirt"},
	{ID: GoodberrySpell, Label: "Goodberry", Level: 1, Casting: CastingAction, Somatic: true, MaterialText: "a sprig of mistletoe"},
	{ID: HuntersMarkSpell, Label: "Hunter's Mark", Level: 1, Casting: CastingBonusAction, Concentration: 3600, RangeFeet: 90},
	{ID: BarkskinSpell, Label: "Barkskin", Level: 2, Casting: CastingBonusAction, RangeFeet: 5, Somatic: true, MaterialText: "a handful of bark"},
	{ID: DarkvisionSpell, Label: "Darkvision", Level: 2, Casting: CastingAction, RangeFeet: 5, Somatic: true, MaterialText: "a dried carrot"},
	{ID: EnhanceAbilitySpell, Label: "Enhance Ability", Level: 2, Casting: CastingAction, Concentration: 3600, RangeFeet: 5, Somatic: true, MaterialText: "fur or a feather"},
	{ID: FindTrapsSpell, Label: "Find Traps", Level: 2, Casting: CastingAction, RangeFeet: 120, Somatic: true},
	{ID: PassWithoutTrace, Label: "Pass without Trace", Level: 2, Casting: CastingAction, Concentration: 3600, Somatic: true, MaterialText: "ashes from burned mistletoe", MaxTargets: PassWithoutTraceMaxTargets},
	{ID: StoneskinSpell, Label: "Stoneskin", Level: 4, Casting: CastingAction, Concentration: 3600, RangeFeet: 5, Somatic: true, MaterialText: "diamond dust worth 100+ GP, consumed", Costly: true},
}

// rangerChoices are the Ranger spells' explicit options.
func rangerChoices(id string) []SpellChoice {
	switch id {
	case ConjureAnimalsSpell, ConjureWoodlandBeingsSpell:
		return conjuredChoices(id)
	case CommuneNatureSpell:
		return NatureChoices()
	case EnhanceAbilitySpell:
		var out []SpellChoice
		for _, ability := range EnhanceAbilities {
			out = append(out, SpellChoice{ID: ability, Label: damageLabel(ability)})
		}
		return out
	case AlarmSpell:
		return []SpellChoice{
			{ID: AlarmAudible, Label: "Audible: a handbell for 10 seconds within 60 feet"},
			{ID: AlarmMental, Label: "Mental: a ping that wakes you within 1 mile"},
			{ID: CohortRitualPrefix + AlarmAudible, Label: "Audible, cast as a Ritual (10 minutes longer; no slot)", Slotless: true},
			{ID: CohortRitualPrefix + AlarmMental, Label: "Mental, cast as a Ritual (10 minutes longer; no slot)", Slotless: true},
		}
	}
	return wave2Choices(id)
}

// EnhanceAbilities are the abilities Enhance Ability can name: not Constitution.
var EnhanceAbilities = []string{"strength", "dexterity", "intelligence", "wisdom", "charisma"}

// EnhanceAbilityTargets is how many creatures Enhance Ability can touch with
// slot: one, and one more for each slot level above 2.
func EnhanceAbilityTargets(slot int) int { return max(1, slot-1) }

// LongstriderTargets is how many creatures Longstrider can touch with slot: one
// for each slot level.
func LongstriderTargets(slot int) int { return max(1, slot) }

// rangerEffectRules is each stored effect's exact potency and duration.
var rangerEffectRules = map[string]struct{ Potency, Seconds int }{
	// Longstrider: +10 feet of Speed.
	LongstriderSpell: {10, 3600},
	// Barkskin: an Armor Class of 17 when lower.
	BarkskinSpell: {17, 3600},
	// Darkvision: 150 feet.
	DarkvisionSpell: {150, 8 * 3600},
	// Mage Armor: a base Armor Class of 13 for 8 hours (buff_state.go).
	MageArmorSpell: {MageArmorBaseAC, 8 * 3600},
}

// RangerEffectSeconds is a stored Ranger effect's duration.
func RangerEffectSeconds(spell string) int { return rangerEffectRules[spell].Seconds }

// RangerEffectPotency is a stored Ranger effect's strength.
func RangerEffectPotency(spell string) int { return rangerEffectRules[spell].Potency }

// RangerEffect is one cast's effect on one character.
type RangerEffect struct {
	Spell     string `json:"spell"`
	CastID    string `json:"cast_id"`
	CasterID  string `json:"caster_id"`
	Potency   int    `json:"potency"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
	Extended  bool   `json:"extended,omitempty"`
	// DC is the caster's spell save DC, which only Sanctuary keeps.
	DC int `json:"dc,omitempty"`
}

// ExtendedRangerEffectSeconds is nonzero only for existing spell writers
// that bind their expiry to the confirmed Extended Spell cast.
func ExtendedRangerEffectSeconds(spell string) int {
	switch spell {
	case MageArmorSpell, DarkvisionSpell, WaterBreathingSpell, WaterWalkSpell,
		ComprehendLanguagesSpell, SeeInvisibilitySpell, TonguesSpell, TrueSeeingSpell:
		return min(metamagicDayCap, 2*RangerEffectSeconds(spell))
	default:
		return 0
	}
}

// NewRangerSpellEffect binds the existing timed effect to the exact cast's
// approved option; generic effects and item activations keep their duration.
func NewRangerSpellEffect(spell, cast, caster string, now int, meta *MetamagicPlan) RangerEffect {
	e := RangerEffect{Spell: spell, CastID: cast, CasterID: caster, Potency: RangerEffectPotency(spell), StartedAt: now, ExpiresAt: now + RangerEffectSeconds(spell)}
	if duration := ExtendedRangerEffectSeconds(spell); duration > 0 && meta.ExtendsSpell(spell) {
		e.Extended, e.ExpiresAt = true, now+duration
	}
	return e
}

func (e RangerEffect) valid() bool {
	r, ok := rangerEffectRules[e.Spell]
	duration := r.Seconds
	if e.Extended {
		duration = ExtendedRangerEffectSeconds(e.Spell)
	}
	return ok && duration > 0 && e.CastID != "" && e.CasterID != "" && e.Potency == r.Potency && e.StartedAt >= 0 && e.ExpiresAt-e.StartedAt == duration && (e.DC > 0) == (e.Spell == SanctuarySpell)
}

// DecodeRangerEffects strictly reads a character's stored effects; missing is
// none.
func DecodeRangerEffects(stats []byte) ([]RangerEffect, error) {
	var envelope map[string]json.RawMessage
	if len(stats) == 0 || json.Unmarshal(stats, &envelope) != nil || len(envelope[RangerEffectsKey]) == 0 {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(envelope[RangerEffectsKey]))
	d.DisallowUnknownFields()
	var effects []RangerEffect
	if d.Decode(&effects) != nil || len(effects) > 64 || slices.ContainsFunc(effects, func(e RangerEffect) bool { return !e.valid() }) {
		return nil, fmt.Errorf("invalid saved Ranger spell effects")
	}
	return effects, nil
}

// AddRangerEffect appends one cast's effect and drops every effect that has
// ended. Same-spell effects never combine; ApplyRangerEffects reads the one
// that governs, so an older live one applies again, on its own clock, when a
// newer one ends.
func AddRangerEffect(effects []RangerEffect, add RangerEffect, now int) []RangerEffect {
	out := slices.DeleteFunc(slices.Clone(effects), func(e RangerEffect) bool { return e.ExpiresAt <= now })
	return append(out, add)
}

// governingRangerEffect is the live effect of spell that applies to recipient.
func governingRangerEffect(effects []RangerEffect, spell, recipient string, now int) (RangerEffect, bool) {
	var spans []EffectSpan
	for i, e := range effects {
		spans = append(spans, EffectSpan{CastID: e.CastID, CasterID: e.CasterID, Spell: e.Spell, RecipientID: recipient, Potency: e.Potency, StartedAt: e.StartedAt, ExpiresAt: e.ExpiresAt, Order: i})
	}
	span, ok := GoverningSpan(spans, spell, recipient, now)
	if !ok {
		return RangerEffect{}, false
	}
	i := slices.IndexFunc(effects, func(e RangerEffect) bool { return e.CastID == span.CastID && e.Spell == spell })
	return effects[i], true
}

// JumpActive uses the same governing spell instance as the recipient's sheet.
func JumpActive(effects []RangerEffect, recipient string, now int) bool {
	_, ok := governingRangerEffect(effects, JumpSpell, recipient, now)
	return ok
}

// SheetSense is one sense a character has and where it comes from.
type SheetSense struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Feet   int    `json:"feet"`
	Source string `json:"source"`
}

// ApplyRangerEffects lists the live Ranger spell effects on a sheet at campaign
// second now: Longstrider's 10 feet, Barkskin's Armor Class of 17 and
// Darkvision's 150 feet. Barkskin applies last, over every other bonus, and
// changes nothing when the Armor Class is already 17 or more. Darkvision
// replaces a shorter range instead of adding to it.
func ApplyRangerEffects(sheet *CharacterSheet, effects []RangerEffect, recipient string, now int) {
	if sheet == nil || len(effects) == 0 {
		return
	}
	applyWave2Effects(sheet, effects, recipient, now)
	if e, ok := governingRangerEffect(effects, LongstriderSpell, recipient, now); ok {
		speed := derived(term("Walking Speed", walkingSpeedDefault, "character/speed"))
		if sheet.Speed != nil {
			speed = *sheet.Speed
		}
		speed.Derivation = append(slices.Clone(speed.Derivation), term("Longstrider", e.Potency, "spells/longstrider"))
		before := speed.Value
		speed.Value += e.Potency
		sheet.changeSpeed(before, speed)
	}
	if e, ok := governingRangerEffect(effects, DarkvisionSpell, recipient, now); ok {
		sheet.Senses = slices.DeleteFunc(sheet.Senses, func(s SheetSense) bool { return s.ID == "darkvision" })
		sheet.Senses = append(sheet.Senses, SheetSense{ID: "darkvision", Label: "Darkvision", Feet: e.Potency, Source: prefix + "spells/darkvision"})
	}
	if _, ok := governingRangerEffect(effects, MageArmorSpell, recipient, now); ok {
		applyMageArmor(sheet)
	}
	if e, ok := governingRangerEffect(effects, BarkskinSpell, recipient, now); ok {
		if ac := sheet.Defenses["armor-class"]; ac.Value < e.Potency {
			ac.Derivation = append(slices.Clone(ac.Derivation), term("Barkskin (Armor Class of 17 when lower)", e.Potency-ac.Value, "spells/barkskin"))
			ac.Value = e.Potency
			sheet.Defenses["armor-class"] = ac
		}
	}
}

// walkingSpeedDefault is the Speed an encounter gives a sheet that derives none.
const walkingSpeedDefault = 30

// StoneskinTypes are the damage types Stoneskin resists.
var StoneskinTypes = []string{"bludgeoning", "piercing", "slashing"}

// StoneskinResistances is Resistance to Bludgeoning, Piercing and Slashing
// damage, including damage from magical sources, from one cast.
func StoneskinResistances(castID string) []ResistanceSource {
	var out []ResistanceSource
	for _, damageType := range StoneskinTypes {
		out = append(out, ResistanceSource{ID: StoneskinSpell + "-" + castID + "-" + damageType, DamageType: damageType, Name: "Stoneskin", Origin: "Stoneskin", Ends: "when the spell ends"})
	}
	return out
}

// GoodberryLive reports an item that is one of a cast's berries, uneaten and
// not yet expired at campaign second now. A berry that changed hands keeps its
// creation time: handing it over does not restart its 24 hours.
func GoodberryLive(properties []byte, now int) bool {
	var stored map[string]json.RawMessage
	var berry struct {
		CastID    string `json:"cast_id"`
		CasterID  string `json:"caster_id"`
		CreatedAt int    `json:"created_at"`
		ExpiresAt int    `json:"expires_at"`
	}
	if json.Unmarshal(properties, &stored) != nil || !exactFields(stored[GoodberryKey], "cast_id", "caster_id", "created_at", "expires_at") || json.Unmarshal(stored[GoodberryKey], &berry) != nil {
		return false
	}
	return berry.CastID != "" && berry.CasterID != "" && berry.CreatedAt >= 0 && berry.ExpiresAt-berry.CreatedAt == GoodberrySeconds && berry.CreatedAt <= now && now < berry.ExpiresAt
}

// exactFields reports a JSON object with exactly the named fields.
func exactFields(raw []byte, names ...string) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != len(names) {
		return false
	}
	for _, name := range names {
		if _, ok := fields[name]; !ok {
			return false
		}
	}
	return true
}

// EscapableSpellSource reports what holds a creature Restrained until it escapes
// with a Strength (Athletics) check: the webs of Web, the grasping plants of
// Entangle and the tentacles of Black Tentacles, against the caster's spell save
// DC, and the rubble of an Earthquake or the ice of a Freezing Sphere, against
// TrappedDC.
func EscapableSpellSource(source string) bool {
	return source == WebSource || source == EntangleSource || source == BlackTentaclesSource || source == RubbleSource || source == IceSource
}

// EscapableInstancePrefix is the ID prefix of a spell's escapable Restrained
// instance; the cast ID follows.
func EscapableInstancePrefix(source string) string {
	switch source {
	case EntangleSource:
		return "entangle:"
	case BlackTentaclesSource:
		return "black-tentacles:"
	case RubbleSource:
		return "rubble:"
	case IceSource:
		return "ice:"
	}
	return "web:"
}

// IsRitualChoice reports a Ritual casting: the plain Ritual choice, or a mode
// chosen with the Ritual prefix.
func IsRitualChoice(choice string) bool {
	return choice == CohortRitual || strings.HasPrefix(choice, CohortRitualPrefix)
}

// AlarmSeconds is an Alarm's duration: 8 hours.
const AlarmSeconds = 8 * 3600

// AlarmAudibleFeet is how far the handbell carries from the warded area, and
// AlarmMentalFeet how far from it the caster still feels the ping: 1 mile.
const (
	AlarmAudibleFeet = 60
	AlarmMentalFeet  = 5280
)

// AlarmWard is one live Alarm: the area it guards, which creatures the caster
// designated not to set it off, and how it alerts. It is saved in the caster's
// own entitlement.
type AlarmWard struct {
	CastID    string   `json:"cast_id"`
	Mode      string   `json:"mode"`
	SizeFeet  int      `json:"size_feet"`
	Excluded  []string `json:"excluded"`
	StartedAt int      `json:"started_at"`
	ExpiresAt int      `json:"expires_at"`
}

func (w AlarmWard) valid() bool {
	return w.CastID != "" && (w.Mode == AlarmAudible || w.Mode == AlarmMental) && w.SizeFeet >= 1 && w.SizeFeet <= 20 && w.Excluded != nil && w.StartedAt >= 0 && w.ExpiresAt-w.StartedAt == AlarmSeconds
}

// AlarmMode is the mode an Alarm choice names, with or without the Ritual
// prefix.
func AlarmMode(choice string) string { return strings.TrimPrefix(choice, CohortRitualPrefix) }

// Live reports a ward at campaign second now.
func (w AlarmWard) Live(now int) bool { return w.StartedAt <= now && now < w.ExpiresAt }

// AlarmAlert is what a ward does when a creature touches or enters its area.
type AlarmAlert struct {
	// Sounds is an audible alarm: a handbell for 10 seconds within 60 feet.
	Sounds bool
	// Pings is a mental alarm that reaches the caster, waking it.
	Pings bool
}

// Trigger says what a creature touching or entering the warded area sets off at
// campaign second now. A creature the caster designated sets off nothing, and
// neither does an ended ward. casterDistanceFeet is the trusted distance from
// the caster to the warded area, or nil when unknown: a mental alarm is never
// inferred to reach the caster, and does not reach one beyond 1 mile.
func (w AlarmWard) Trigger(creature string, casterDistanceFeet *int, now int) AlarmAlert {
	if !w.valid() || !w.Live(now) || slices.Contains(w.Excluded, creature) {
		return AlarmAlert{}
	}
	if w.Mode == AlarmAudible {
		return AlarmAlert{Sounds: true}
	}
	return AlarmAlert{Pings: casterDistanceFeet != nil && *casterDistanceFeet >= 0 && *casterDistanceFeet <= AlarmMentalFeet}
}

// AddAlarm saves one ward and drops every ward that has ended.
func AddAlarm(wards []AlarmWard, add AlarmWard, now int) []AlarmWard {
	out := slices.DeleteFunc(slices.Clone(wards), func(w AlarmWard) bool { return w.ExpiresAt <= now })
	return append(out, add)
}

// HuntersMarkSeconds is how long Hunter's Mark lasts with slot: 1 hour, 8 hours
// with a level 3 or 4 slot and 24 hours with a level 5 or higher slot.
func HuntersMarkSeconds(slot int) int {
	switch {
	case slot >= 5:
		return 24 * 3600
	case slot >= 3:
		return 8 * 3600
	}
	return 3600
}

// Concentrates reports a casting with slot that needs Concentration: a spell
// with a Concentration duration, except Bestow Curse cast with a level 5 or
// higher slot.
func (s CohortSpell) Concentrates(slot int) bool { return s.ConcentrationFor(slot) > 0 }

// ConcentrationFor is the spell's concentration duration when cast with slot.
func (s CohortSpell) ConcentrationFor(slot int) int {
	if s.ID == MajorImageSpell && slot >= 4 && slot <= 9 {
		return 0
	}
	if s.ID == HuntersMarkSpell {
		return HuntersMarkSeconds(slot)
	}
	if s.ID == HexSpell {
		return HexSeconds(slot)
	}
	if s.ID == BestowCurseSpell {
		return BestowCurseSeconds(slot)
	}
	if IsDominateSpell(s.ID) {
		return DominateSeconds(s.ID, slot)
	}
	return s.Concentration
}

// HuntersMarkDie is the extra damage die of a hit on the marked creature.
const HuntersMarkDie = 6

// HuntersMarkSource is the source of Hunter's Mark's extra damage.
const HuntersMarkSource = prefix + "spells/hunters-mark"

// HuntersMarkMarks reports a live Hunter's Mark (the caster's saved
// Concentration) on the creature at campaign second now.
func HuntersMarkMarks(c *Concentration, target string, now int) bool {
	return HuntersMarkLive(c, now) && c.RecipientIDs[0] == target
}

// HuntersMarkLive reports a live Hunter's Mark on any creature.
func HuntersMarkLive(c *Concentration, now int) bool {
	return c != nil && c.Spell == HuntersMarkSpell && c.StartedAt <= now && now < c.ExpiresAt && len(c.RecipientIDs) == 1
}

// RollHuntersMark rolls the extra 1d6 Force damage of one attack roll that hit
// the marked creature: two dice on a Critical Hit. Every hit adds it, a spell
// attack as well as a weapon attack, and it is not limited to once per turn.
// A miss adds nothing.
func RollHuntersMark(outcome string, dice Dice) (*ExtraDamage, error) {
	return RollHuntersMarkDie(outcome, HuntersMarkDie, dice)
}

// RollHuntersMarkDie is RollHuntersMark with the die of the caster's own mark:
// a d10 for a Ranger with Foe Slayer (HuntersMarkDieOf), never an extra die.
func RollHuntersMarkDie(outcome string, die int, dice Dice) (*ExtraDamage, error) {
	count := 0
	switch outcome {
	case "hit":
		count = 1
	case "critical-hit":
		count = 2
	default:
		return nil, nil
	}
	rolls, total, err := RollCohortDice(count, die, dice)
	if err != nil {
		return nil, err
	}
	return &ExtraDamage{Dice: rolls, Damage: total}, nil
}

// RollHuntersMarkOn rolls Hunter's Mark's extra damage when the caster's live
// Concentration marks target; it returns nil when it does not, or on a miss.
func RollHuntersMarkOn(c *Concentration, target string, now int, outcome string, die int, dice Dice) (*ExtraDamage, error) {
	if !HuntersMarkMarks(c, target, now) {
		return nil, nil
	}
	return RollHuntersMarkDie(outcome, die, dice)
}

// AnimalFriendshipTargets is how many Beasts Animal Friendship can target with
// slot: one for each slot level.
func AnimalFriendshipTargets(slot int) int { return max(1, slot) }

// PassWithoutTraceBonus is the bonus to Dexterity (Stealth) checks inside the
// aura, and PassWithoutTraceRadiusFeet the Emanation's size. The aura is the
// caster plus the creatures it chose, up to PassWithoutTraceMaxTargets.
const (
	PassWithoutTraceBonus      = 10
	PassWithoutTraceRadiusFeet = 30
	// PassWithoutTraceMaxTargets bounds the chosen creatures, the caster
	// included.
	PassWithoutTraceMaxTargets = 8
	passWithoutTraceSource     = "spells/pass-without-trace"
)

// ApplyPassWithoutTrace adds the aura's +10 to the sheet's Dexterity (Stealth)
// check. It changes no other skill, no other ability and grants no Hide or
// Invisible condition.
func ApplyPassWithoutTrace(sheet *CharacterSheet) {
	skill, ok := sheet.Skills["stealth"]
	if !ok {
		return
	}
	skill.Derivation = append(slices.Clone(skill.Derivation), term("Pass without Trace", PassWithoutTraceBonus, passWithoutTraceSource))
	skill.Value += PassWithoutTraceBonus
	sheet.Skills["stealth"] = skill
}
