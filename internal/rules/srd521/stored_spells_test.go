package srd521

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// notStored are the spells of level 1 to 9 on the lists of the classes that cast Glyph of
// Warding, and of the Druid, that a glyph can't hold, by the reason in docs/spell-cohort.md.
var notStored = map[string][]string{
	"it works on its caster only": {
		"alter-self", "arcane-eye", "astral-projection", "augury", "blink", "blur", "clairvoyance", "commune", "commune-with-nature", "comprehend-languages", "contact-other-plane", "contingency", "detect-evil-and-good", "detect-magic",
		"detect-poison-and-disease", "detect-thoughts", "dimension-door", "disguise-self", "dispel-evil-and-good", "divination", "expeditious-retreat", "etherealness", "eyebite", "false-life", "find-the-path", "find-traps", "fire-shield", "flame-blade",
		"glibness", "identify", "legend-lore", "locate-animals-or-plants", "locate-creature", "locate-object", "magic-jar", "meld-into-stone", "mirror-image", "mislead", "misty-step", "project-image", "scrying", "see-invisibility", "shapechange",
		"speak-with-animals", "time-stop", "tree-stride", "vampiric-touch", "conjure-minor-elementals", "dream", "wish",
	},
	"it is for several creatures that the caster chooses": {
		"aid", "animal-shapes", "bane", "beacon-of-hope", "bless", "chain-lightning", "compulsion", "divine-word", "enthrall", "mass-heal", "mass-healing-word", "mass-suggestion", "plane-shift", "prayer-of-healing", "seeming", "telepathic-bond", "water-breathing",
		"water-walk", "wind-walk", "word-of-recall", "heroes-feast", "teleport",
	},
	"it is for an object, a corpse or a place": {
		"alarm", "animate-dead", "animate-objects", "arcane-lock", "arcanists-magic-aura", "clone", "continual-flame", "create-undead", "fabricate", "gentle-repose", "goodberry", "heat-metal", "illusory-script", "instant-summons", "knock", "magic-mouth", "magic-weapon",
		"passwall", "raise-dead", "reincarnate", "resurrection", "revivify", "rope-trick", "secret-chest", "simulacrum", "speak-with-dead", "stone-shape", "teleportation-circle", "transport-via-plants", "true-resurrection",
	},
	"it makes a thing, a servant or an image, and nothing hostile": {
		"create-food-and-water", "creation", "demiplane", "find-familiar", "floating-disk", "gate", "giant-insect", "magnificent-mansion", "major-image", "phantom-steed", "planar-ally", "programmed-illusion", "silent-image",
		"summon-dragon", "unseen-servant",
	},
	"its caster has to stay with it or direct it": {
		"awaken", "control-water", "control-weather", "imprisonment", "move-earth", "planar-binding", "prismatic-wall", "telekinesis", "true-polymorph", "warding-bond",
	},
	"it is a Reaction": {"counterspell", "feather-fall", "shield"},
	"it is a ward":     {"antipathy-sympathy", "forbiddance", "glyph-of-warding", "guards-and-wards", "hallow", "private-sanctum", "symbol"},
}

// Every spell that a caster of Glyph of Warding can have is either stored or left out for a
// reason, and never both.
func TestGlyphStoresEverySpellItCan(t *testing.T) {
	reasons := map[string]string{}
	for why, ids := range notStored {
		for _, id := range ids {
			if reasons[id] != "" {
				t.Errorf("%s is left out twice", id)
			}
			reasons[id] = why
		}
	}
	seen := 0
	for id, r := range spellRecords(t, func(string) bool { return true }) {
		on := slices.ContainsFunc(r.Lists, func(list string) bool { return slices.Contains([]string{"bard", "cleric", "druid", "wizard"}, list) })
		if r.Level == 0 || !on {
			delete(reasons, id)
			continue
		}
		seen++
		if why := reasons[id]; GlyphStores(id) == (why != "") {
			t.Errorf("%s: stored %v, left out %q", id, GlyphStores(id), why)
		}
		delete(reasons, id)
	}
	if len(reasons) > 0 || seen < 300 {
		t.Errorf("%d spells seen; no such spells: %v", seen, reasons)
	}
}

// Each way to store each spell does something, at its own level and at level 9.
func TestGlyphStoresSpells(t *testing.T) {
	for _, spell := range playedSpells(t) {
		if !GlyphStores(spell.ID) {
			if (HeldSpell{ID: spell.ID, Slot: 9}).GlyphHolds(9) {
				t.Errorf("a glyph holds %s", spell.ID)
			}
			continue
		}
		choices := StoredChoices(spell.ID)
		if len(choices) == 0 {
			choices = []SpellChoice{{}}
		}
		for _, c := range choices {
			h := HeldSpell{ID: spell.ID, Choice: c.ID, Slot: spell.Level, Modifier: 4}
			if StoredAsks(spell.ID) {
				h.Words = "Leave this place"
			}
			if !h.GlyphHolds(9) || h.GlyphHolds(spell.Level-1) {
				t.Errorf("%s: a glyph of level 9 holds it %v, one of level %d %v", h.Key(), h.GlyphHolds(9), spell.Level-1, h.GlyphHolds(spell.Level-1))
			}
			low, ok := storedStrike(h)
			h.Slot = 9
			high, _ := storedStrike(h)
			if !ok || low.Name != spell.Label || low.Source != spell.ID || SourceID(low.Source) == "" {
				t.Fatalf("%s: %v, %+v", h.Key(), ok, low)
			}
			acts := low.Does != "" || low.Holds() || len(low.Damage) > 0 || low.Heals.Count > 0 || low.Flat > 0 || len(low.Cures) > 0 || low.Kills
			if !acts || dicePool(high) < dicePool(low) {
				t.Errorf("%s does %+v, and at level 9 %+v", h.Key(), low, high)
			}
			if h.Words != "" && !strings.Contains(low.Does, h.Words) {
				t.Errorf("%s doesn't say what the caster said: %s", h.Key(), low.Does)
			}
			for _, text := range []string{low.Does, low.Saved, low.Grip()} {
				if strings.Contains(text, " you") || strings.Contains(text, "%!") || strings.Contains(text, "  ") {
					t.Errorf("%s: %q", h.Key(), text)
				}
			}
			for _, s := range []*WardStrike{&low, low.Then, low.Beyond} {
				if s == nil || s.Condition == "" {
					continue
				}
				if _, err := (Conditions{Prone: s.Condition == ConditionUnconscious}).WithInstance(s.Instance(uuid.New(), "", 60)); err != nil {
					t.Errorf("%s: %v", h.Key(), err)
				}
			}
			h.Slot = spell.Level - 1
			if _, ok := storedStrike(h); ok {
				t.Errorf("%s can't be cast below level %d", spell.ID, spell.Level)
			}
		}
		if (HeldSpell{ID: spell.ID, Choice: "no-such-way", Slot: 9}).GlyphHolds(9) {
			t.Errorf("%s is stored in a way it doesn't have", spell.ID)
		}
	}
}

func dicePool(s WardStrike) int {
	n := s.Heals.Count + s.Flat
	for _, d := range append(slices.Clone(s.Damage), s.Later...) {
		n += d.Count * max(1, s.Rays)
	}
	return n
}

// The numbers of the spells that no area contract gives.
func TestStoredRolls(t *testing.T) {
	for _, tc := range []struct {
		held HeldSpell
		want WardStrike
	}{
		{HeldSpell{ID: MagicMissileSpell, Slot: 3}, WardStrike{Damage: []DamageDice{{"force", 5, 4}}, Flat: 5, One: true}},
		{HeldSpell{ID: ChromaticOrbSpell, Choice: "cold", Slot: 3}, WardStrike{Attack: true, Damage: []DamageDice{{"cold", 5, 8}}, One: true}},
		{HeldSpell{ID: ScorchingRaySpell, Slot: 3}, WardStrike{Attack: true, Rays: 4, Damage: []DamageDice{{"fire", 2, 6}}, One: true}},
		{HeldSpell{ID: AcidArrowSpell, Slot: 3}, WardStrike{Attack: true, Grazes: true, Damage: []DamageDice{{"acid", 5, 4}}, Later: []DamageDice{{"acid", 3, 4}}, One: true}},
		{HeldSpell{ID: SpiritualWeaponSpell, Slot: 3, Modifier: 4}, WardStrike{Attack: true, Damage: []DamageDice{{"force", 2, 8}}, Flat: 4, One: true}},
		{HeldSpell{ID: InflictWoundsSpell, Slot: 3}, WardStrike{Ability: "constitution", Damage: []DamageDice{{"necrotic", 4, 10}}, Half: true, One: true}},
		{HeldSpell{ID: WallOfIceSpell, Slot: 7}, WardStrike{Ability: "dexterity", Damage: []DamageDice{{"cold", 12, 6}}, Half: true}},
		{HeldSpell{ID: CircleOfDeathSpell, Slot: 7}, WardStrike{Ability: "constitution", Damage: []DamageDice{{"necrotic", 10, 8}}, Half: true}},
		{HeldSpell{ID: DominatePersonSpell, Slot: 6}, WardStrike{Ability: "wisdom", Condition: ConditionCharmed, Seconds: 600, DamageSave: true, Wary: true, Only: "humanoid", One: true}},
		{HeldSpell{ID: BestowCurseSpell, Choice: "strength", Slot: 5}, WardStrike{Ability: "wisdom", State: "cursed", Seconds: 8 * storyHour, One: true}},
		{HeldSpell{ID: GeasSpell, Slot: 9}, WardStrike{Ability: "wisdom", Condition: ConditionCharmed, One: true}},
		{HeldSpell{ID: DisintegrateSpell, Slot: 7}, WardStrike{Ability: "dexterity", Damage: []DamageDice{{"force", 13, 6}}, Flat: 40, Slain: "It turns to dust, with everything nonmagical that it wears and carries.", One: true}},
		{HeldSpell{ID: BlindnessDeafnessSpell, Choice: "deafened", Slot: 3}, WardStrike{Ability: "constitution", Condition: ConditionDeafened, Seconds: 60, Repeat: true, One: true}},
		{HeldSpell{ID: ConjureElementalSpell, Choice: "elemental-water", Slot: 6}, WardStrike{Ability: "dexterity", Damage: []DamageDice{{"cold", 9, 8}}, Each: []DamageDice{{"cold", 5, 8}}, Condition: ConditionRestrained, Seconds: 600, Repeat: true, One: true}},
		{HeldSpell{ID: HypnoticPatternSpell, Slot: 3}, WardStrike{Ability: "wisdom", Condition: ConditionIncapacitated, Seconds: 60, DamageEnds: true, Charms: true}},
		{HeldSpell{ID: HasteSpell, Slot: 3}, WardStrike{State: "under Haste", Seconds: 60, Gift: true, Willing: true, One: true}},
		{HeldSpell{ID: CureWoundsSpell, Slot: 3, Modifier: 4}, WardStrike{Heals: DamageDice{"", 6, 8}, Flat: 4, Gift: true, One: true}},
		{HeldSpell{ID: MassCureWoundsSpell, Slot: 5, Modifier: 4}, WardStrike{Heals: DamageDice{"", 5, 8}, Flat: 4, Gift: true}},
		{HeldSpell{ID: HealSpell, Slot: 7}, WardStrike{Flat: 80, Cures: HealEndedConditions(), Gift: true, One: true}},
	} {
		got, ok := storedStrike(tc.held)
		got.Name, got.Source, got.Does = "", "", ""
		if !ok || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s = %+v, want %+v", tc.held.Key(), got, tc.want)
		}
	}
}

// A stored hold deepens after its failed saves: Sleep after one, stone and contagion after
// three.
func TestStoredHoldsDeepen(t *testing.T) {
	for id, want := range map[string]struct {
		tries     int
		condition string
	}{SleepSpell: {1, ConditionUnconscious}, FleshToStoneSpell: {3, ConditionPetrified}, ContagionSpell: {3, ConditionPoisoned}} {
		choice := map[string]string{ContagionSpell: "wisdom"}[id]
		s, ok := storedStrike(HeldSpell{ID: id, Choice: choice, Slot: 9})
		if !ok || s.Tries != want.tries || s.Then == nil || s.Then.Condition != want.condition || s.Then.Source != id || s.EndTurnSave() != s.Ability || s.Then.EndTurnSave() != "" {
			t.Errorf("%s: %+v", id, s)
		}
	}
	stun, _ := storedStrike(HeldSpell{ID: PowerWordStunSpell, Slot: 8})
	if stun.EndTurnSave() != "constitution" || stun.Beyond == nil || stun.Most != 150 {
		t.Errorf("Power Word Stun: %+v", stun)
	}
}

// Every gift has a way to reach the glyph's caster, or works on them as on anyone.
func TestGiftsOnCaster(t *testing.T) {
	for id := range storedGifts {
		spell, _ := CohortSpellByID(id)
		way := GiftOnCaster(id)
		if way == GiftLasts && spell.Concentration == 0 || way == GiftCast && spell.Concentration > 0 {
			t.Errorf("%s reaches its caster by %q, and lasts %d seconds of Concentration", id, way, spell.Concentration)
		}
	}
	for _, id := range append(slices.Clone(giftCasts), giftSpells...) {
		if _, ok := storedGifts[id]; !ok {
			t.Errorf("%s is no gift", id)
		}
	}
}

// playedSpells are the spells of the source that Edda plays.
func playedSpells(t *testing.T) []CohortSpell {
	out := []CohortSpell{}
	for id := range spellRecords(t, func(string) bool { return true }) {
		if spell, ok := CohortSpellByID(id); ok {
			out = append(out, spell)
		}
	}
	return out
}
