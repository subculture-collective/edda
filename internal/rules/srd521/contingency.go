package srd521

import (
	"slices"
	"strconv"
	"strings"
)

// Contingency holds a second spell that takes effect on its caster when something
// they named happens (SRD 5.2.1 PDF p. 119; adapted, see Attribution). It uses the
// record of a place ward, but it is on the caster and goes where they go.
const (
	ContingencySpell = "contingency"

	// ContingencyStatuette is the least value of its component in GP.
	ContingencyStatuette = 1500
	// ContingencyMaxLevel is the highest level at which it holds a spell.
	ContingencyMaxLevel = 5
)

var contingencySpells = []StorySpell{
	{CohortSpell: CohortSpell{ID: ContingencySpell, Label: "Contingency", Level: 6, Casting: CastingTenMinutes, Somatic: true, MaterialText: "a gem-encrusted statuette of yourself worth 1,500+ GP", Costly: true}, Seconds: 10 * storyDay, Once: true, Ward: true,
		Asks: "What sets it off, such as falling into deep water or dropping to half your Hit Points", Check: "Is that one clear event, so that you will know the moment it happens?"},
}

// contingentSpells are the spells Contingency can hold: those cast with an action
// that Edda plays on the caster alone without another question about the scene. The
// value says whether a higher slot makes the spell stronger on one creature.
var contingentSpells = map[string]bool{
	ComprehendLanguagesSpell: false, CureWoundsSpell: true, FalseLifeSpell: true, HeroismSpell: true, LongstriderSpell: false, MageArmorSpell: false, ProtectionFromEvilAndGoodSpell: false,
	AidSpell: true, AlterSelfSpell: false, BlurSpell: false, DarkvisionSpell: false, EnhanceAbilitySpell: false, EnlargeReduceSpell: false, InvisibilitySpell: false, MirrorImageSpell: false,
	PassWithoutTrace: false, ProtectionFromPoisonSpell: false, SeeInvisibilitySpell: false, SpiderClimbSpell: false,
	BeaconOfHopeSpell: false, BlinkSpell: false, FlySpell: false, GaseousFormSpell: false, HasteSpell: false, NondetectionSpell: false, ProtectionFromEnergySpell: false, TonguesSpell: false, WaterBreathingSpell: false, WaterWalkSpell: false,
	DeathWardSpell: false, FireShieldSpell: false, FreedomOfMovementSpell: false, GreaterInvisibilitySpell: false, StoneskinSpell: false,
}

// contingentChoices are the options of a spell that Contingency can hold. A new
// appearance would need its description when the spell takes effect, and an object isn't
// the caster.
func contingentChoices(id string) []SpellChoice {
	return slices.DeleteFunc(ItemCastChoices(id), func(c SpellChoice) bool { return id == AlterSelfSpell && c.ID == "appearance" || ResizesObject(c.ID) })
}

// ContingencyHolds reports a spell that Contingency can hold.
func ContingencyHolds(id string) bool {
	_, ok := contingentSpells[id]
	return ok
}

// HeldSpell is the spell that a Contingency or a spell glyph holds: how it was cast, and
// the slot.
type HeldSpell struct {
	ID, Choice string
	Slot       int
	// Words are what the caster of a glyph said for the spell, such as a command, and
	// Modifier their spellcasting ability modifier.
	Words    string
	Modifier int
}

// Name is the spell with its option, as in "Protection from Energy (Fire)".
func (h HeldSpell) Name() string {
	spell, _ := CohortSpellByID(h.ID)
	if label := choiceLabel(h); label != "" {
		return spell.Label + " (" + label + ")"
	}
	return spell.Label
}

// Entry names the spell and its option as a casting does.
func (h HeldSpell) Entry() string { return strings.TrimSuffix(h.ID+":"+h.Choice, ":") }

// Key names the spell, its option and its slot in the player's answer.
func (h HeldSpell) Key() string { return h.ID + ":" + h.Choice + ":" + strconv.Itoa(h.Slot) }

// HeldSpellNamed reads what Key wrote.
func HeldSpellNamed(key string) (HeldSpell, bool) {
	parts := strings.Split(key, ":")
	if len(parts) != 3 {
		return HeldSpell{}, false
	}
	slot, err := strconv.Atoi(parts[2])
	return HeldSpell{ID: parts[0], Choice: parts[1], Slot: slot}, err == nil
}

// Valid reports a spell that Contingency can hold, cast in a way it has.
func (h HeldSpell) Valid() bool {
	spell, ok := CohortSpellByID(h.ID)
	if !ok || !ContingencyHolds(h.ID) || h.Slot < spell.Level || h.Slot > ContingencyMaxLevel {
		return false
	}
	choices := contingentChoices(h.ID)
	return len(choices) == 0 && h.Choice == "" || slices.ContainsFunc(choices, func(c SpellChoice) bool { return c.ID == h.Choice })
}

// OnlyInFights reports a spell whose effect Edda plays only in a fight.
func (h HeldSpell) OnlyInFights() bool {
	return slices.Contains([]string{HeroismSpell, MirrorImageSpell, HasteSpell, FireShieldSpell}, h.ID)
}

// Casting is the spell as it takes effect: on the caster alone, paid for when they
// cast Contingency or the glyph.
func (h HeldSpell) Casting(from string) *ItemCasting {
	holder, _ := CohortSpellByID(from)
	c := &ItemCasting{Label: holder.Label, Source: SourceID(from), Spell: h.ID, Level: h.Slot, Self: true, Contingent: true}
	if h.Choice != "" {
		c.Choices = []string{h.Choice}
	}
	return c
}

// Holdable are the spells on the sheet that a Contingency can hold: each prepared one
// with every option it has, at its own level, or at the lowest higher one that the
// caster has a slot for. A spell that a higher slot makes stronger is offered at each
// level.
func Holdable(sheet *CharacterSheet) []HeldSpell {
	out := []HeldSpell{}
	if sheet == nil || sheet.Spellcasting == nil {
		return out
	}
	for _, s := range sheet.Spellcasting.Spells {
		spell, ok := CohortSpellByID(s.ID)
		if !ok || !s.Prepared || !ContingencyHolds(s.ID) {
			continue
		}
		choices := contingentChoices(s.ID)
		if len(choices) == 0 {
			choices = []SpellChoice{{}}
		}
		for level := spell.Level; level <= ContingencyMaxLevel; level++ {
			if CastSlotsLeft(sheet, level) == 0 {
				continue
			}
			for _, c := range choices {
				out = append(out, HeldSpell{ID: s.ID, Choice: c.ID, Slot: level})
			}
			if !contingentSpells[s.ID] {
				break
			}
		}
	}
	return out
}

// contingencyEffect is what a casting of Contingency does.
const contingencyEffect = "The caster casts a second spell of level 5 or lower as part of this one, and it doesn't take effect yet. The moment what the caster named happens for the first time, that spell takes effect on them, whether or not they want it to, and Contingency ends. Contingency also ends when the statuette is no longer on the caster, and when they cast it again."

// contingent reports what happens by itself, whatever has become of the caster:
// something sets off a Contingency, the spell it held takes effect, or a soul goes to
// its clone.
func contingent(b *Build, spell, choice string) bool {
	item := itemCastingOf(b, spell)
	return spell == ContingencySpell && choice == StorySpring || spell == CloneSpell && choice == StoryWake || item != nil && item.Contingent
}
