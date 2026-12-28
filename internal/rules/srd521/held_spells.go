package srd521

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// Held spells give creatures a condition or put them under the caster's influence:
// the charms, the Dominate spells, the suggestions, Modify Memory, Imprisonment,
// Phantasmal Force, Hold Person, Hold Monster, Blindness/Deafness, Power Word Stun,
// Sleep and Irresistible Dance (SRD 5.2.1 PDF pp. 112, 125-126, 141-142, 149-150 and 166;
// adapted, see Attribution). Edda keeps whom each casting holds, in a fight and outside it,
// ends it as its rules say, and tells the storyteller how the creature behaves.
const (
	ModifyMemorySpell = "modify-memory"

	// SuggestWords is a suggestion in the player's own words, of no more than
	// SuggestionWords.
	SuggestWords    = "suggest-words"
	SuggestionWords = 25

	// What Modify Memory does with an event.
	MemoryErase  = "erase-memory"
	MemoryRecall = "recall-memory"
	MemoryChange = "change-memory"
	MemoryCreate = "create-memory"

	// MemoryDescribed is how long after the casting the caster has described the
	// memory, at the earliest: their next turn.
	MemoryDescribed = 6

	ImprisonmentSpell = "imprisonment"
	// The prisons of Imprisonment.
	PrisonBurial    = "burial"
	PrisonChains    = "chaining"
	PrisonDemiplane = "hedged-prison"
	PrisonGem       = "minimus"
	PrisonSlumber   = "slumber"
	// PrisonJar stands for the container of a Magic Jar: a soul in it is as far from its
	// body as a creature in a prison.
	PrisonJar = "magic-jar"
	// StatuetteID is Imprisonment's component.
	StatuetteID    = "statuette"
	StatuetteMinGP = 5000
	// PrisonImmuneKey holds, in a creature's properties, the campaign second
	// until which Imprisonment can't affect it.
	PrisonImmuneKey = "srd521_imprisonment_immune"
	// PrisonImmuneSeconds is how long a successful save keeps the spell away.
	PrisonImmuneSeconds = storyDay

	// StunSpan stands for the duration Power Word Stun doesn't have: a creature
	// that can never succeed on the save stays Stunned.
	StunSpan = 3650 * storyDay
	// SaveSeconds is how often a creature repeats a save it makes at the end of
	// each of its turns.
	SaveSeconds = 6
)

var heldContracts = []CohortSpell{
	{ID: ModifyMemorySpell, Label: "Modify Memory", Level: 5, Casting: CastingAction, Concentration: 60, RangeFeet: 30, Somatic: true},
	{ID: PhantasmalForceSpell, Label: "Phantasmal Force", Level: 2, Casting: CastingAction, Concentration: 60, RangeFeet: 60, Somatic: true, MaterialText: "a bit of fleece"},
	{ID: ImprisonmentSpell, Label: "Imprisonment", Level: 9, Casting: CastingMinute, RangeFeet: 30, Somatic: true, MaterialText: "a statuette of the target worth 5,000+ GP", Costly: true},
}

const (
	charmEffect      = "Who is held is Charmed by the caster and regards them as a friendly acquaintance. It can't attack the caster or choose them for a harmful ability or magical effect, and the caster has Advantage on ability checks to deal with it socially. Damage from the caster or their allies ends the spell on it. When the spell ends, it knows that the caster charmed it."
	dominateEffect   = "Who is held is Charmed by the caster, who can give it commands over a telepathic bond, without an action, while both are on the same plane. It obeys as well as it can, and looks after itself once it has done what it was told. Each time it takes damage it repeats the saving throw, and a success ends the spell on it."
	suggestionEffect = "Who is held is Charmed by the caster and pursues what was suggested to the best of its ability. The spell ends on a creature that has completed it, and when the caster or their allies deal damage to it."

	repeatsWisdom       = " It repeats the Wisdom saving throw about every 6 seconds of game time. The rules roll it and say when it gets free."
	repeatsConstitution = " It repeats the Constitution saving throw about every 6 seconds of game time. The rules roll it and say when the spell ends on it."
	paralyzedEffect     = "Who is held is Paralyzed: it can't move, speak or act, and it fails Strength and Dexterity saving throws. Attack rolls against it have Advantage, and a hit from within 5 feet is a Critical Hit." + repeatsWisdom
)

// heldEffects are what the held spells do, as the storyteller reads it.
var heldEffects = map[string]string{
	CharmPersonSpell:       charmEffect,
	CharmMonsterSpell:      charmEffect,
	DominateBeastSpell:     dominateEffect,
	DominatePersonSpell:    dominateEffect,
	DominateMonsterSpell:   dominateEffect,
	SuggestionSpell:        suggestionEffect,
	MassSuggestionSpell:    suggestionEffect,
	ModifyMemorySpell:      "Who is held is Charmed and Incapacitated and unaware of its surroundings, though it hears the caster, who tells it what it remembers. The memory takes hold when the spell ends. Damage to it, or another spell cast on it, ends the spell and changes nothing.",
	HoldPersonSpell:        paralyzedEffect,
	HoldMonsterSpell:       paralyzedEffect,
	BlindnessDeafnessSpell: "Who is held is Blinded or Deafened, as the caster chose." + repeatsConstitution,
	PowerWordStunSpell:     "Who is held is Stunned: it can't act, and it fails Strength and Dexterity saving throws. Attack rolls against it have Advantage." + repeatsConstitution + " Neither the caster nor Dispel Magic can end it.",
	SleepSpell:             "Who is held is asleep: Unconscious and Prone. Damage wakes it. So does somebody within 5 feet of it who takes an action to shake it awake: then end the spell on it.",
	IrresistibleDanceSpell: "Who is held is Charmed and dances comically in place. It must use all its movement for that. It has Disadvantage on Dexterity saving throws and attack rolls, and others have Advantage on attack rolls against it. It can take an action to collect itself, about every 6 seconds of game time, and repeat the Wisdom saving throw. The rules roll it and say when it gets free.",
}

// senseEffect is what Blindness/Deafness does to whom it holds.
func senseEffect(choice string) string {
	out := "Who is held is Blinded: it can't see and fails whatever needs sight. Attack rolls against it have Advantage, and its own have Disadvantage."
	if choice == ConditionDeafened {
		out = "Who is held is Deafened: it can't hear and fails whatever needs hearing."
	}
	return out + repeatsConstitution
}

// RepeatedSaves rolls the saves that a creature repeats every SaveSeconds, up to
// rounds of them. It returns how many seconds pass until one succeeds, or 0 when
// none does.
func RepeatedSaves(save AreaSave, rounds int, dice Dice) (int, error) {
	for n := 1; n <= rounds; n++ {
		if ok, err := save.Resolve(dice); err != nil || ok {
			return n * SaveSeconds, err
		}
	}
	return 0, nil
}

func init() {
	heldEffects[ImprisonmentSpell] = prisonEffect("")
	afflictions[ImprisonmentSpell] = Affliction{Source: SourceID(ImprisonmentSpell), Ability: "wisdom"}
	afflictions[ModifyMemorySpell] = Affliction{Source: SourceID(ModifyMemorySpell), Ability: "wisdom", Seconds: 60, DamageEnds: true, Creator: true, Concentration: true}
}

// IsHeldSpell reports a spell whose creatures Edda keeps outside a fight too.
func IsHeldSpell(id string) bool { return heldEffects[id] != "" }

// HeldSpellByID returns a held spell in the form of a story spell.
func HeldSpellByID(id string) (StorySpell, bool) {
	spell, ok := CohortSpellByID(id)
	if !ok || !IsHeldSpell(id) {
		return StorySpell{}, false
	}
	held := StorySpell{CohortSpell: spell, Effect: heldEffects[id]}
	if spell.Concentration == 0 {
		a, _ := HeldAffliction(id)
		held.Seconds = a.Seconds
	}
	if id == PowerWordStunSpell {
		held.Seconds = StunSpan
	}
	held.Dispelled = id == ImprisonmentSpell
	return held, true
}

// prisonEffect is what Imprisonment does to whom it holds in this prison.
func prisonEffect(prison string) string {
	out := "Who is held needs no air, food or drink and doesn't age. No Divination spell locates or perceives it, and it can't teleport. "
	switch prison {
	case PrisonBurial:
		out += "It is entombed beneath the earth in a hollow globe of magical force that is just large enough for it. Nothing passes into or out of the globe. "
	case PrisonChains:
		out += "Chains rooted in the ground hold it in place: it is Restrained, and nothing can move it. "
	case PrisonDemiplane:
		out += "It is trapped in a demiplane that is warded against teleportation and planar travel. "
	case PrisonGem:
		out += "It is 1 inch tall and trapped inside an indestructible gemstone or a similar object. Light passes through, so it sees out and others see in, but nothing else does. "
	case PrisonSlumber:
		out += "It is Unconscious and can't be awoken. "
	}
	return out + "The spell ends when what the caster named at the casting happens. Dispel Magic ends it only with a level 9 slot, cast on the prison or on the statuette."
}

// PrisonHides reports a prison that takes the creature out of the scene.
func PrisonHides(prison string) bool {
	return prison == PrisonBurial || prison == PrisonDemiplane || prison == PrisonGem || prison == PrisonJar
}

// PrisonImmune is how many seconds longer Imprisonment can't affect a creature
// with these properties, or 0.
func PrisonImmune(properties []byte, now int) int {
	var stored struct {
		Until int `json:"srd521_imprisonment_immune"`
	}
	if json.Unmarshal(properties, &stored) != nil {
		return 0
	}
	return max(0, stored.Until-now)
}

// PerceivesCreature reports a Divination spell that locates one creature or
// perceives it, which it can't do to one under Imprisonment.
func PerceivesCreature(spell string) bool {
	return spell == ScryingSpell || spell == LocateCreatureSpell || spell == DetectThoughtsSpell
}

// LastingSpellByID returns a story spell, a held one, Resilient Sphere, Arcane Hand, an
// open Teleportation Circle, Enlarge/Reduce on an object or a told spell: the spells a
// character keeps a record of while they last.
func LastingSpellByID(id string) (StorySpell, bool) {
	if id == ResilientSphereSpell {
		return sphereWall()
	}
	if id == beadBursts {
		return forceSphere()
	}
	if id == ArcaneHandSpell {
		return arcaneHand()
	}
	if id == IceStormSpell {
		return hailstones()
	}
	if id == TeleportCircleSpell {
		return openCircle()
	}
	if id == EnlargeReduceSpell {
		return resizeStory()
	}
	if s, ok := StorySpellByID(id); ok {
		return s, true
	}
	if s, ok := told(id); ok {
		return s, true
	}
	return HeldSpellByID(id)
}

// IsCharmSpell reports Charm Person and Charm Monster, whose target knows
// afterwards who charmed it.
func IsCharmSpell(id string) bool { return id == CharmPersonSpell || id == CharmMonsterSpell }

// IsSuggestionSpell reports Suggestion and Mass Suggestion.
func IsSuggestionSpell(id string) bool { return id == SuggestionSpell || id == MassSuggestionSpell }

// heldChoices are the ways to cast Modify Memory and the prisons of
// Imprisonment.
func heldChoices(id string) []SpellChoice {
	switch id {
	case ImprisonmentSpell:
		return []SpellChoice{
			{ID: PrisonBurial, Label: "Burial: entomb it beneath the earth"},
			{ID: PrisonChains, Label: "Chaining: hold it Restrained in chains"},
			{ID: PrisonDemiplane, Label: "Hedged Prison: trap it in a demiplane"},
			{ID: PrisonGem, Label: "Minimus Containment: trap it in a gemstone"},
			{ID: PrisonSlumber, Label: "Slumber: it is Unconscious and can't be awoken"},
		}
	case ModifyMemorySpell:
	default:
		return nil
	}
	return []SpellChoice{
		{ID: MemoryErase, Label: "Make it forget an event"},
		{ID: MemoryRecall, Label: "Let it recall an event with perfect clarity"},
		{ID: MemoryChange, Label: "Change how it remembers an event"},
		{ID: MemoryCreate, Label: "Give it a memory of an event that never happened"},
	}
}

// HeldAsks reports a casting that needs the player's words and the
// storyteller's answer: a suggestion in the player's own words, a memory, what
// ends an Imprisonment and a phantasm.
func HeldAsks(spell, choice string) bool {
	return spell == PhantasmalForceSpell || choice == SuggestWords && IsSuggestionSpell(spell) || slices.ContainsFunc(heldChoices(spell), func(c SpellChoice) bool { return c.ID == choice })
}

// SuggestionValid reports a suggestion of no more than 25 words.
func SuggestionValid(words string) bool {
	n := len(strings.Fields(words))
	return n > 0 && n <= SuggestionWords
}

// MemorySpan says how long ago the event a slot of Modify Memory reaches can
// have been.
func MemorySpan(slot int) string {
	switch {
	case slot >= 9:
		return "at any time in its past"
	case slot == 8:
		return "within the last 365 days"
	case slot == 7:
		return "within the last 30 days"
	case slot == 6:
		return "within the last 7 days"
	}
	return "within the last 24 hours"
}

// MemoryKey holds, in a creature's properties, the memories Modify Memory
// changed.
const MemoryKey = "srd521_memory"

// AlteredMemory is one memory that Modify Memory changed.
type AlteredMemory struct {
	CastID   string `json:"cast_id"`
	CasterID string `json:"caster_id"`
	Choice   string `json:"choice"`
	What     string `json:"what"`
	At       int    `json:"at"`
}

// AlteredMemories are the memories of a creature that a spell changed.
func AlteredMemories(properties []byte) []AlteredMemory {
	var stored struct {
		Memory []AlteredMemory `json:"srd521_memory"`
	}
	if json.Unmarshal(properties, &stored) != nil {
		return nil
	}
	return slices.DeleteFunc(stored.Memory, func(m AlteredMemory) bool { return m.What == "" })
}

// Line says what the creature remembers now.
func (m AlteredMemory) Line() string {
	said := ": “" + m.What + "”"
	switch m.Choice {
	case MemoryErase:
		return "no longer remembers this" + said
	case MemoryRecall:
		return "recalls this with perfect clarity" + said
	case MemoryChange:
		return "remembers this event as it was told" + said
	}
	return "remembers this event, which never happened" + said
}

// DecodeCharmAwareness is what a creature knows about who charmed it. From a
// charm that still lasts it knows nothing before now reaches its end.
func DecodeCharmAwareness(properties []byte, now int) (CharmAwareness, bool) {
	var stored struct {
		Aware CharmAwareness `json:"srd521_charm_aware"`
	}
	if json.Unmarshal(properties, &stored) != nil {
		return CharmAwareness{}, false
	}
	return stored.Aware, stored.Aware.CasterID != "" && stored.Aware.From <= now
}

// heldLine words what a failed save against a held spell did, for those whose
// words the player chose.
func heldLine(spell, choice string) string {
	switch {
	case spell == PhantasmalForceSpell:
		return phantasmLine(choice)
	case spell == ModifyMemorySpell:
		return "is Charmed and Incapacitated while you concentrate, up to 1 minute, and hears nothing but you. From your next turn on, end your concentration and the memory takes hold. Damage to it, or another spell cast on it, ends the spell and changes nothing"
	case spell == ImprisonmentSpell:
		return map[string]string{
			PrisonBurial:    "is entombed beneath the earth in a globe of magical force",
			PrisonChains:    "is Restrained by chains rooted in the ground",
			PrisonDemiplane: "is trapped in a demiplane",
			PrisonGem:       "is 1 inch tall and trapped in a gemstone",
			PrisonSlumber:   "is Unconscious and can't be awoken",
		}[choice] + ", until what you named happens"
	case choice == SuggestWords:
		return "is Charmed and pursues your suggestion; your or your allies' damage ends it"
	}
	return ""
}

// GeasLeft says how long a Geas still lasts, or "" for one that ends only when
// something ends it.
func GeasLeft(g GeasEffect, now int) string {
	if g.ExpiresAt == 0 {
		return ""
	}
	if days := (g.ExpiresAt - now) / storyDay; days >= 2 {
		return strconv.Itoa(days) + " days"
	}
	return TimeLeft(g.ExpiresAt - now)
}
