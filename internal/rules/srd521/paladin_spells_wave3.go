package srd521

import (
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
	return id == ThaumaturgySpell || id == CommuneSpell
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
