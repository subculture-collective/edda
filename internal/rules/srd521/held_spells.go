package srd521

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

// Held spells put creatures under the caster's influence for longer than a
// fight takes: the charms, the Dominate spells, the suggestions and Modify
// Memory (SRD 5.2.1 PDF pp. 112, 125-126, 149-150 and 166; adapted, see
// Attribution). Edda keeps whom each casting holds, in a fight and outside it,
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
)

var heldContracts = []CohortSpell{
	{ID: ModifyMemorySpell, Label: "Modify Memory", Level: 5, Casting: CastingAction, Concentration: 60, RangeFeet: 30, Somatic: true},
}

const (
	charmEffect      = "Who is held is Charmed by the caster and regards them as a friendly acquaintance. It can't attack the caster or choose them for a harmful ability or magical effect, and the caster has Advantage on ability checks to deal with it socially. Damage from the caster or their allies ends the spell on it. When the spell ends, it knows that the caster charmed it."
	dominateEffect   = "Who is held is Charmed by the caster, who can give it commands over a telepathic bond, without an action, while both are on the same plane. It obeys as well as it can, and looks after itself once it has done what it was told. Each time it takes damage it repeats the saving throw, and a success ends the spell on it."
	suggestionEffect = "Who is held is Charmed by the caster and pursues what was suggested to the best of its ability. The spell ends on a creature that has completed it, and when the caster or their allies deal damage to it."
)

// heldEffects are what the held spells do, as the storyteller reads it.
var heldEffects = map[string]string{
	CharmPersonSpell:     charmEffect,
	CharmMonsterSpell:    charmEffect,
	DominateBeastSpell:   dominateEffect,
	DominatePersonSpell:  dominateEffect,
	DominateMonsterSpell: dominateEffect,
	SuggestionSpell:      suggestionEffect,
	MassSuggestionSpell:  suggestionEffect,
	ModifyMemorySpell:    "Who is held is Charmed and Incapacitated and unaware of its surroundings, though it hears the caster, who tells it what it remembers. The memory takes hold when the spell ends. Damage to it, or another spell cast on it, ends the spell and changes nothing.",
}

func init() {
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
		held.Seconds = afflictions[id].Seconds
	}
	return held, true
}

// LastingSpellByID returns a story spell or a held one: the spells a character
// keeps a record of while they last.
func LastingSpellByID(id string) (StorySpell, bool) {
	if s, ok := StorySpellByID(id); ok {
		return s, true
	}
	return HeldSpellByID(id)
}

// IsCharmSpell reports Charm Person and Charm Monster, whose target knows
// afterwards who charmed it.
func IsCharmSpell(id string) bool { return id == CharmPersonSpell || id == CharmMonsterSpell }

// IsSuggestionSpell reports Suggestion and Mass Suggestion.
func IsSuggestionSpell(id string) bool { return id == SuggestionSpell || id == MassSuggestionSpell }

// heldChoices are the ways to cast Modify Memory.
func heldChoices(id string) []SpellChoice {
	if id != ModifyMemorySpell {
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
// storyteller's answer: a suggestion in the player's own words, and a memory.
func HeldAsks(spell, choice string) bool {
	return choice == SuggestWords && IsSuggestionSpell(spell) || slices.ContainsFunc(heldChoices(spell), func(c SpellChoice) bool { return c.ID == choice })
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

// heldLine words what a failed save against a held spell did, for the two whose
// words the player chose.
func heldLine(spell, choice string) string {
	switch {
	case spell == ModifyMemorySpell:
		return "is Charmed and Incapacitated while you concentrate, up to 1 minute, and hears nothing but you. From your next turn on, end your concentration and the memory takes hold. Damage to it, or another spell cast on it, ends the spell and changes nothing"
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
