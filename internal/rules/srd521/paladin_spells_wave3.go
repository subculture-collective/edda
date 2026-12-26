package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// The third wave of Paladin-tracker spells (SRD 5.2.1 PDF pp. 112-175; adapted,
// see Attribution): Thaumaturgy and Commune (this file's first half) and the
// spells that follow. They are cohort spells: an entitled caster whose printed
// list names one casts it through the spell cohort path. Nothing here grants
// production casting.
const (
	ThaumaturgySpell = "thaumaturgy"
	CommuneSpell     = "commune"

	// Thaumaturgy's options.
	ThaumaturgyEyes    = "eyes"
	ThaumaturgyVoice   = "voice"
	ThaumaturgyFire    = "fire"
	ThaumaturgyHand    = "hand"
	ThaumaturgySound   = "sound"
	ThaumaturgyTremors = "tremors"

	// ThaumaturgyMaxEffects is how many one-minute effects a caster keeps, and
	// ThaumaturgyMinute how long each lasts.
	ThaumaturgyMaxEffects = 3
	ThaumaturgyMinute     = 60
	// CommuneMaxQuestions is how many yes-or-no questions one casting answers.
	CommuneMaxQuestions = 3
	CommuneAnswerMax    = 80
)

// paladinWave3Spells are the wave's casting contracts. Their level, casting
// time and components follow the printed entries.
var paladinWave3Spells = []CohortSpell{
	{ID: ThaumaturgySpell, Label: "Thaumaturgy", Casting: CastingAction, RangeFeet: 30},
	{ID: CommuneSpell, Label: "Commune", Level: 5, Casting: CastingMinute, Ritual: true, Somatic: true, MaterialText: "incense"},
}

type thaumaturgyOption struct {
	id, label, outcome string
	lasting            bool
}

var thaumaturgyOptions = []thaumaturgyOption{
	{ThaumaturgyEyes, "Altered Eyes: change the appearance of your eyes for 1 minute", "the appearance of your eyes changes for 1 minute", true},
	{ThaumaturgyVoice, "Booming Voice: your voice is three times as loud for 1 minute", "your voice is three times as loud for 1 minute, and you have Advantage on Charisma (Intimidation) checks for that time", true},
	{ThaumaturgyFire, "Fire Play: flames flicker, brighten, dim or change color for 1 minute", "flames within range flicker, brighten, dim or change color for 1 minute; they are not lit or put out", true},
	{ThaumaturgyHand, "Invisible Hand: an unlocked door or window flies open or slams shut (instant)", "an unlocked door or window within range flies open or slams shut; a locked one does not budge", false},
	{ThaumaturgySound, "Phantom Sound: a sound comes from a point you choose (instant)", "a sound, such as a rumble of thunder, a raven's cry or ominous whispers, comes from a point within range; it is not a spoken message", false},
	{ThaumaturgyTremors, "Harmless Tremors: the ground shakes lightly for 1 minute", "harmless tremors shake the ground, doors and loose objects within range for 1 minute; they hurt nothing", true},
}

// ThaumaturgyOutcome is what one option does, and whether it lasts.
func ThaumaturgyOutcome(choice string) (outcome string, lasting bool, ok bool) {
	for _, o := range thaumaturgyOptions {
		if o.id == choice {
			return o.outcome, o.lasting, true
		}
	}
	return "", false, false
}

// IsThaumaturgyKind reports a saved effect kind that Thaumaturgy owns.
func IsThaumaturgyKind(kind string) bool {
	_, lasting, ok := ThaumaturgyOutcome(kind)
	return ok && lasting
}

// ThaumaturgyRoom names why a lasting option can't be cast now, or "". The cap
// is three one-minute effects across casts, never swapped for an older one.
func ThaumaturgyRoom(effects []PrestidigitationEffect, choice string, now int) string {
	_, lasting, ok := ThaumaturgyOutcome(choice)
	if !ok {
		return "Thaumaturgy has no such option."
	}
	if !lasting {
		return ""
	}
	n := 0
	for _, e := range LivePrestidigitation(effects, now) {
		if IsThaumaturgyKind(e.Kind) {
			n++
		}
	}
	if n >= ThaumaturgyMaxEffects {
		return "Thaumaturgy already has three one-minute effects active; one must end first."
	}
	return ""
}

// BoomingVoiceLive reports a live Booming Voice in the saved effects.
func BoomingVoiceLive(effects []PrestidigitationEffect, now int) bool {
	for _, e := range LivePrestidigitation(effects, now) {
		if e.Kind == ThaumaturgyVoice {
			return true
		}
	}
	return false
}

// BoomingVoiceApplies reports Advantage on a Charisma (Intimidation) check, and
// on no other check.
func BoomingVoiceApplies(live bool, check Check) bool {
	return live && check.Kind == AbilityCheck && check.Ability == "charisma" && check.Skill == "intimidation"
}

// BoomingVoiceAdvantage labels the Advantage the voice gives.
const BoomingVoiceAdvantage = "Booming Voice"

// CommuneAnswers checks the GM's ruled answers to a casting's questions: one to
// three plain short answers.
func CommuneAnswers(answers []string) bool {
	if len(answers) < 1 || len(answers) > CommuneMaxQuestions {
		return false
	}
	for _, a := range answers {
		if !DivinationAnswerValid(a) || len(a) > CommuneAnswerMax {
			return false
		}
	}
	return true
}

// IsPaladinWave3Utility reports a spell of this wave the utility path owns.
func IsPaladinWave3Utility(id string) bool {
	return id == ThaumaturgySpell || id == CommuneSpell || id == CreateFoodAndWaterSpell || id == PurifyFoodAndDrinkSpell
}

func paladinWave3Choices(id string) []SpellChoice {
	if id != ThaumaturgySpell {
		return nil
	}
	out := make([]SpellChoice, 0, len(thaumaturgyOptions))
	for _, o := range thaumaturgyOptions {
		out = append(out, SpellChoice{ID: o.id, Label: o.label})
	}
	return out
}

func paladinWave3ChoiceRequired(id string) bool { return id == ThaumaturgySpell }

// paladinWave3Spell is the wave's contract for id.
func paladinWave3Spell(id string) (CohortSpell, bool) {
	i := slices.IndexFunc(paladinWave3Spells, func(s CohortSpell) bool { return strings.EqualFold(s.ID, id) })
	if i < 0 {
		return CohortSpell{}, false
	}
	return paladinWave3Spells[i], true
}

// Protection from Poison (SRD 5.2.1 PDF p. 157; adapted): a Magic action, V S,
// touch, 1 hour, no Concentration. It ends the Poisoned condition on the
// creature and for the hour gives it Advantage on saving throws to avoid or end
// that condition and Resistance to Poison damage.
const (
	ProtectionFromPoisonSpell   = "protection-from-poison"
	ProtectionFromPoisonSeconds = 3600
	// ProtectionFromPoisonAdvantage labels the Advantage the ward gives.
	ProtectionFromPoisonAdvantage = "Protection from Poison"
)

func init() {
	rangerEffectRules[ProtectionFromPoisonSpell] = struct{ Potency, Seconds int }{1, ProtectionFromPoisonSeconds}
	paladinWave3Spells = append(paladinWave3Spells, CohortSpell{ID: ProtectionFromPoisonSpell, Label: "Protection from Poison", Level: 2, Casting: CastingAction, RangeFeet: 5, Somatic: true})
	buffSpellIDs = append(buffSpellIDs, ProtectionFromPoisonSpell)
	endingEffects[SourceID(ProtectionFromPoisonSpell)] = []string{ConditionPoisoned}
}

// buffSpellIDs lists the buff-path spells that live in this wave's list, so
// IsBuffSpell owns them.
var buffSpellIDs []string

// ProtectionFromPoisonSaveAdvantage reports Advantage on a saving throw made to
// avoid or end the Poisoned condition for a creature under a live ward. A save
// against anything else gets none.
func ProtectionFromPoisonSaveAdvantage(warded bool, againstCondition string) bool {
	return warded && againstCondition == ConditionPoisoned
}

// ProtectionFromPoisonResistance is the Poison Resistance of one live ward.
func ProtectionFromPoisonResistance(castID string) ResistanceSource {
	return ResistanceSource{ID: ProtectionFromPoisonSpell + "-" + castID, DamageType: "poison", Name: "Protection from Poison", Origin: "Protection from Poison", Ends: "after 1 hour"}
}

// StoredPoisonResistance is the Resistance of the Protection from Poison live
// on a character at campaign second now, if there is one.
func StoredPoisonResistance(stats []byte, recipient string, now int) ([]ResistanceSource, error) {
	effects, err := DecodeRangerEffects(stats)
	if err != nil {
		return nil, err
	}
	if e, ok := governingRangerEffect(effects, ProtectionFromPoisonSpell, recipient, now); ok {
		return []ResistanceSource{ProtectionFromPoisonResistance(e.CastID)}, nil
	}
	return nil, nil
}

// Raise Dead (SRD 5.2.1 PDF p. 157; adapted): a 1 hour cast, V S, M (a diamond
// worth 500+ GP, consumed), touch. A creature dead no longer than 10 days
// returns with 1 Hit Point if it was not Undead when it died, its spirit is
// willing and at liberty, and its body keeps every part it needs to live. The
// spell neutralizes the poisons it died with and closes mortal wounds, restores
// no missing part, and leaves a -4 penalty on every D20 Test that each
// completed Long Rest reduces by 1.
const (
	RaiseDeadSpell          = "raise-dead"
	RaiseDeadMaxSeconds     = 10 * 86400
	RaiseDeadDiamondMinGP   = 500
	RaiseDeadPenaltyInitial = 4

	// ResurrectionKey holds the GM's ruling on a dead creature's state: whether
	// it was Undead when it died, whether its spirit is willing and at liberty,
	// and whether its body keeps its vital parts. The model can write none of
	// it, and a creature with no such ruling can't be raised.
	ResurrectionKey     = "srd521_resurrection"
	resurrectionProfile = "resurrection-v1"
	// RaiseDeadPenaltyKey holds a revived character's remaining penalty.
	RaiseDeadPenaltyKey = "srd521_raise_dead_penalty"
	raiseDeadSource     = prefix + "spells/raise-dead"
)

// Resurrection is the ruling on one dead creature. Each field is required.
type Resurrection struct {
	Profile       string `json:"profile"`
	UndeadAtDeath *bool  `json:"undead_at_death"`
	SpiritWilling *bool  `json:"spirit_willing"`
	VitalParts    *bool  `json:"vital_parts_intact"`
}

// NewResurrection is a full ruling on one dead creature.
func NewResurrection(undead, willing, whole bool) Resurrection {
	return Resurrection{Profile: resurrectionProfile, UndeadAtDeath: &undead, SpiritWilling: &willing, VitalParts: &whole}
}

// Raisable reports whether the creature whose stats or properties these are can
// be raised at campaign second now: its death is recorded (not old age), at most
// 10 days of it count (Gentle Repose days do not), and a full ruling says it
// was not Undead, its spirit is willing and its body keeps its vital parts. Any
// missing or unreadable fact is unknown, which fails closed.
func Raisable(data []byte, now int) bool {
	var death DeathRecord
	if found, err := strictKey(data, DeathRecordKey, &death); !found || err != nil {
		return false
	}
	var reposes []ReposeInterval
	if _, err := strictKey(data, "srd521_gentle_repose", &reposes); err != nil {
		return false
	}
	var facts Resurrection
	if found, err := strictKey(data, ResurrectionKey, &facts); !found || err != nil || facts.Profile != resurrectionProfile || facts.UndeadAtDeath == nil || facts.SpiritWilling == nil || facts.VitalParts == nil {
		return false
	}
	return !*facts.UndeadAtDeath && *facts.SpiritWilling && *facts.VitalParts && death.Profile == deathRecordProfile && slices.Contains(revivableCauses, death.Cause) && death.DiedAt >= 0 && death.DiedAt <= now && RevivalElapsed(death.DiedAt, now, reposes) <= RaiseDeadMaxSeconds
}

// RaiseDeadPenalty is a revived character's remaining penalty on every D20
// Test, 4 at first and 1 less after each of its own completed Long Rests.
type RaiseDeadPenalty struct {
	Penalty int    `json:"penalty"`
	CastID  string `json:"cast_id"`
}

// DecodeRaiseDeadPenalty strictly reads a stored penalty; missing is none.
func DecodeRaiseDeadPenalty(stats []byte) (*RaiseDeadPenalty, error) {
	var p RaiseDeadPenalty
	found, err := strictKey(stats, RaiseDeadPenaltyKey, &p)
	if !found {
		return nil, nil
	}
	if err != nil || p.CastID == "" || p.Penalty < 1 || p.Penalty > RaiseDeadPenaltyInitial {
		return nil, fmt.Errorf("invalid saved Raise Dead penalty")
	}
	return &p, nil
}

// RaiseDeadPenaltyTerm is the D20 Test term for a penalty of n.
func RaiseDeadPenaltyTerm(n int) (Term, bool) {
	if n <= 0 {
		return Term{}, false
	}
	return Term{Label: fmt.Sprintf("Raise Dead penalty %d", n), Value: -n, SourceID: raiseDeadSource}, true
}

// AfterLongRest is the penalty after one more completed Long Rest: one less,
// and none at 0.
func (p *RaiseDeadPenalty) AfterLongRest() *RaiseDeadPenalty {
	if p == nil || p.Penalty <= 1 {
		return nil
	}
	return &RaiseDeadPenalty{Penalty: p.Penalty - 1, CastID: p.CastID}
}

func init() {
	paladinWave3Spells = append(paladinWave3Spells, CohortSpell{ID: RaiseDeadSpell, Label: "Raise Dead", Level: 5, Casting: CastingHour, RangeFeet: 5, Somatic: true, MaterialText: "a diamond worth 500+ GP, consumed", Costly: true})
	endingEffects[raiseDeadSource] = []string{ConditionPoisoned}
}

// RaiseDeadChange is one Long Rest's change to a Raise Dead penalty.
type RaiseDeadChange struct {
	Before int `json:"before"`
	After  int `json:"after"`
}

// Prayer of Healing (SRD 5.2.1 PDF p. 154; adapted): a 10 minute cast, V only,
// 30 feet, up to five creatures that stay in range for the whole casting. Each
// regains 2d8 plus the casting modifier Hit Points, 1d8 more for each slot level
// above 2, and may not benefit again until its own Long Rest completes. The
// spell's Short Rest benefit (#926) is a separate shared transaction and is not
// applied here.
const (
	PrayerOfHealingSpell = "prayer-of-healing"
	PrayerOfHealingMax   = 5
	// CastingTenMinutes is a casting time of 10 minutes.
	CastingTenMinutes = "ten-minutes"
	// PrayerLockKey holds, on a creature that benefited, the cast that locks it
	// out until its own Long Rest completes.
	PrayerLockKey = "srd521_prayer_lock"
)

// PrayerLock is one creature's lockout.
type PrayerLock struct {
	CastID string `json:"cast_id"`
}

// PrayerLocked reports a creature that benefited since its last Long Rest. An
// unreadable record is locked: an unknown lockout is not an open one.
func PrayerLocked(stats []byte) bool {
	var l PrayerLock
	found, _ := strictKey(stats, PrayerLockKey, &l)
	return found
}

// PrayerOfHealingRoll rolls the one healing result every recipient regains.
func PrayerOfHealingRoll(slot, modifier int, dice Dice) ([]int, int, error) {
	if slot < 2 || slot > 9 {
		return nil, 0, fmt.Errorf("Prayer of Healing takes a level 2 or higher slot")
	}
	rolls, total, err := RollCohortDice(2+slot-2, 8, dice)
	return rolls, max(0, total+modifier), err
}

func init() {
	paladinWave3Spells = append(paladinWave3Spells, CohortSpell{ID: PrayerOfHealingSpell, Label: "Prayer of Healing", Level: 2, Casting: CastingTenMinutes, RangeFeet: 30, MaxTargets: PrayerOfHealingMax})
}

// Protection from Evil and Good and Dispel Evil and Good (SRD 5.2.1 PDF pp.
// 124 and 157; adapted). Protection from Evil and Good is a Magic action, V S M
// (a flask of Holy Water worth 25+ GP, consumed), touch, Concentration up to 10
// minutes, on a willing creature. Aberrations, Celestials, Elementals, Fey,
// Fiends and Undead have Disadvantage on attack rolls against it, and can't
// possess it or give it the Charmed or Frightened condition. Dispel Evil and
// Good is a level 5 Magic action on the caster, V S M (powdered silver and
// iron, which it does not price), Concentration up to 1 minute: Celestials,
// Elementals, Fey, Fiends and Undead have Disadvantage on attack rolls against
// the caster. Its Break Enchantment and Dismissal functions are not modelled.
const (
	ProtectionFromEvilAndGoodSpell = "protection-from-evil-and-good"
	DispelEvilAndGoodSpell         = "dispel-evil-and-good"
	HolyWaterID                    = "holy-water"
	HolyWaterMinGP                 = 25

	// EvilWardDisadvantage labels the Disadvantage either ward gives an attack.
	EvilWardDisadvantage = "attacker is warded against by Protection from Evil and Good or Dispel Evil and Good"
)

// EvilWardTypes are the creature types a ward turns away.
func EvilWardTypes(spell string) []string {
	switch spell {
	case ProtectionFromEvilAndGoodSpell:
		return []string{"aberration", "celestial", "elemental", "fey", "fiend", "undead"}
	case DispelEvilAndGoodSpell:
		return []string{"celestial", "elemental", "fey", "fiend", "undead"}
	}
	return nil
}

// EvilWardApplies reports a live ward of spell that gives an attacker of the
// stated creature type Disadvantage. An unknown type ("") gets none: an
// attacker is never warded by guesswork.
func EvilWardApplies(spell, attackerType string) bool {
	return attackerType != "" && slices.Contains(EvilWardTypes(spell), attackerType)
}

// ProtectionBlocksCondition reports a condition a creature of a warded type
// can't give a creature under Protection from Evil and Good: Charmed and
// Frightened. Nobody can possess a player's character (magic_jar.go).
func ProtectionBlocksCondition(attackerType, condition string) bool {
	return EvilWardApplies(ProtectionFromEvilAndGoodSpell, attackerType) && (condition == ConditionCharmed || condition == ConditionFrightened)
}

func init() {
	paladinWave3Spells = append(paladinWave3Spells,
		CohortSpell{ID: ProtectionFromEvilAndGoodSpell, Label: "Protection from Evil and Good", Level: 1, Casting: CastingAction, Concentration: 600, RangeFeet: 5, Somatic: true, MaterialText: "a flask of Holy Water worth 25+ GP, consumed", Costly: true},
		CohortSpell{ID: DispelEvilAndGoodSpell, Label: "Dispel Evil and Good", Level: 5, Casting: CastingAction, Concentration: 60, Somatic: true, MaterialText: "powdered silver and iron"})
}

// Create Food and Water and Purify Food and Drink (SRD 5.2.1 PDF pp. 120 and
// 157; adapted). Create Food and Water is a level 3 Magic action, 30 feet,
// instantaneous: 45 pounds of food of the caster's choice and 30 gallons of
// clean water appear on the ground or in containers within range, and uneaten
// food spoils after 24 hours. Purify Food and Drink is a level 1 Magic action or
// Ritual, 10 feet: poison and rot leave nonmagical food and drink in a 5-foot
// radius Sphere. Edda tracks neither food nor containers, so the GM's rulings
// state where the food can appear and what the Sphere holds.
const (
	CreateFoodAndWaterSpell = "create-food-and-water"
	PurifyFoodAndDrinkSpell = "purify-food-and-drink"

	CreateFoodRangeFeet   = 30
	CreatedFoodPounds     = 45
	CreatedWaterGallons   = 30
	CreatedFoodSpoilHours = 24
	PurifyRangeFeet       = 10
	PurifySphereFeet      = 5
	PurifyMaxEntries      = 20

	// PlacementKey rules where created things can appear; ProvisionsKey rules
	// what the Sphere of Purify Food and Drink holds. The model can write neither.
	PlacementKey      = "srd521_placement"
	PlacementProfile  = "placement-v1"
	ProvisionsKey     = "srd521_provisions"
	ProvisionsProfile = "provisions-v1"
)

// PlacementRuling is the GM's ruling of an open space or container the caster
// can see where created things can appear.
type PlacementRuling struct {
	Profile  string `json:"profile"`
	Location string `json:"location_id"`
	Hidden   *bool  `json:"hidden"`
	Distance *int   `json:"distance_feet"`
	Sight    *bool  `json:"line_of_sight"`
	Clear    *bool  `json:"unoccupied"`
}

// ValidPlacement reports a full ruling at scene location within maxFeet.
func (p PlacementRuling) ValidPlacement(location string, maxFeet int) bool {
	return p.Profile == PlacementProfile && location != "" && p.Location == location && p.Hidden != nil && !*p.Hidden && p.Sight != nil && *p.Sight && p.Clear != nil && *p.Clear && p.Distance != nil && *p.Distance >= 0 && *p.Distance <= maxFeet
}

// CreatedProvisionsOutcome is what Create Food and Water makes.
func CreatedProvisionsOutcome(spoilsAt int) string {
	return fmt.Sprintf("%d pounds of bland but nourishing food of your choice and %d gallons of clean water appear in the ruled space; uneaten food spoils after %d hours (at second %d), and nothing created is worth money", CreatedFoodPounds, CreatedWaterGallons, CreatedFoodSpoilHours, spoilsAt)
}

// SphereProvisions are the entries of the Sphere a Purify Food and Drink casting
// covers, ruled by the GM.
type SphereProvisions struct {
	Profile  string           `json:"profile"`
	Location string           `json:"location_id"`
	Hidden   *bool            `json:"hidden"`
	Distance *int             `json:"distance_feet"`
	Sphere   *int             `json:"sphere_feet"`
	Entries  []ProvisionEntry `json:"entries"`
}

// ProvisionEntry is one food or drink in the Sphere.
type ProvisionEntry struct {
	Kind    string `json:"kind"`
	Taint   string `json:"taint"`
	Magical *bool  `json:"magical"`
}

// ValidProvisions reports a full ruling at scene location: the point within 10
// feet, a Sphere of exactly 5 feet, and one to twenty well-formed entries.
func (p SphereProvisions) ValidProvisions(location string) bool {
	if p.Profile != ProvisionsProfile || location == "" || p.Location != location || p.Hidden == nil || *p.Hidden || p.Distance == nil || *p.Distance < 0 || *p.Distance > PurifyRangeFeet || p.Sphere == nil || *p.Sphere != PurifySphereFeet || len(p.Entries) < 1 || len(p.Entries) > PurifyMaxEntries {
		return false
	}
	for _, e := range p.Entries {
		if !slices.Contains([]string{"food", "drink"}, e.Kind) || !slices.Contains([]string{"poison", "rot", "none"}, e.Taint) || e.Magical == nil {
			return false
		}
	}
	return true
}

// Purify removes poison and rot from every nonmagical entry. It returns the
// entries after the spell and what changed. Magical entries are untouched, and
// a clean entry changes nothing.
func (p SphereProvisions) Purify() (after []ProvisionEntry, poison, rot, magical int) {
	after = slices.Clone(p.Entries)
	for i, e := range after {
		switch {
		case *e.Magical && e.Taint != "none":
			magical++
		case e.Taint == "poison":
			poison++
			after[i].Taint = "none"
		case e.Taint == "rot":
			rot++
			after[i].Taint = "none"
		}
	}
	return after, poison, rot, magical
}

func init() {
	paladinWave3Spells = append(paladinWave3Spells,
		CohortSpell{ID: CreateFoodAndWaterSpell, Label: "Create Food and Water", Level: 3, Casting: CastingAction, RangeFeet: CreateFoodRangeFeet, Somatic: true},
		CohortSpell{ID: PurifyFoodAndDrinkSpell, Label: "Purify Food and Drink", Level: 1, Casting: CastingAction, Ritual: true, RangeFeet: PurifyRangeFeet, Somatic: true})
}
