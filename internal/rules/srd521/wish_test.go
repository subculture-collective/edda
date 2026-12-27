package srd521

import (
	"slices"
	"strings"
	"testing"
)

// A Wish duplicates every other spell of level 8 or lower that Edda plays, except those
// that answer something at once or change the caster's own attack.
func TestWishDuplicatesEverySpellOfLevelEightOrLower(t *testing.T) {
	var left []string
	for _, spell := range append(cohortSpellContracts(), CohortSpell{ID: BlessSpell, Level: 1}) {
		if spell.Level <= 8 && !IsItemPower(spell.ID) && !WishDuplicates(spell.ID) && !slices.Contains(left, spell.ID) {
			left = append(left, spell.ID)
		}
	}
	slices.Sort(left)
	want := []string{CounterspellSpell, DivineSmiteSpell, EnsnaringStrikeSpell, FeatherFallSpell, HellishRebukeSpell, SearingSmiteSpell, ShieldSpell, ShiningSmiteSpell, TrueStrikeSpell}
	slices.Sort(want)
	if !slices.Equal(left, want) {
		t.Errorf("not duplicated: %v, want %v", left, want)
	}
	for _, id := range []string{WishSpell, "meteor-swarm", "power-word-kill", "no-such-spell"} {
		if WishDuplicates(id) {
			t.Errorf("a Wish duplicates %s", id)
		}
	}
	listed := WishedSpells()
	if len(listed) < 250 || !slices.IsSortedFunc(listed, func(a, b Spell) int { return strings.Compare(a.Label, b.Label) }) {
		t.Errorf("%d spells listed", len(listed))
	}
	for _, id := range []string{LightSpell, BlessSpell, "fireball", "clone"} {
		if !slices.ContainsFunc(listed, func(s Spell) bool { return s.ID == id }) {
			t.Errorf("%s isn't listed", id)
		}
	}
}

// Each duplicate takes an action, spends one level 9 slot, needs no component besides the
// Wish's word and is cast at the spell's own level, whatever option is chosen.
func TestWishPaysForEveryDuplicate(t *testing.T) {
	f := arcaneWizard(t, 20, wizardBook(20))
	sheet := f.sheet()
	before := CastSlotsLeft(sheet, WishLevel)
	if before != 1 {
		t.Fatalf("%d level 9 slots", before)
	}
	for _, listed := range WishedSpells() {
		if listed.ID == BlessSpell || listed.ID == LightSpell {
			continue // They have castings of their own.
		}
		spell, _ := CohortSpellByID(listed.ID)
		options := listed.Choices
		if !listed.ChoiceRequired {
			options = append([]SpellChoice{{}}, options...)
		}
		for _, o := range options {
			entry := listed.ID
			if o.ID != "" {
				entry += ":" + o.ID
			}
			b := f.fresh()
			own := f.sheetFor(t, &b)
			BindClassCasting(&b, own, WishSpell)
			wish := WishCasting(own, spell, WishLevel)
			supplied := wish.Supplied(spell)
			if supplied.CastingFor(o.ID) != CastingAction || supplied.Somatic || supplied.NoVerbal || supplied.MaterialText != "" || supplied.Costly {
				t.Errorf("%s needs %+v", entry, supplied)
			}
			BindItemCasting(&b, own, entry, wish)
			r, err := BeginCohortCast(&b, own, entry, spell.Level, "cast", 1000)
			if err != nil {
				t.Errorf("%s: %v", entry, err)
				continue
			}
			if !r.Wished() || r.SlotLevel != spell.Level || r.TimeAfter != 1000 && spell.ID != HeroesFeastSpell {
				t.Errorf("%s: wish %v level %d time %d", entry, r.Wish, r.SlotLevel, r.TimeAfter)
			}
			b.Casting.Concentration = nil // Its targets are written later.
			if after := f.sheetFor(t, &b); CastSlotsLeft(after, WishLevel) != 0 || CastSlotsLeft(after, 1) != CastSlotsLeft(sheet, 1) || spell.Level > 0 && spell.Level < 9 && CastSlotsLeft(after, spell.Level) != CastSlotsLeft(sheet, spell.Level) {
				t.Errorf("%s: slots after the Wish", entry)
			}
			// Without the slot there is no Wish.
			if _, err := BeginCohortCast(&b, f.sheetFor(t, &b), entry, spell.Level, "again", 1000); err == nil {
				t.Errorf("%s: a second Wish without a slot", entry)
			}
		}
	}
}

// The other uses of Wish name what they ask for and grant.
func TestWishUses(t *testing.T) {
	spell, ok := CohortSpellByID(WishSpell)
	if !ok || spell.Level != 9 || !spell.ChoiceRequired() {
		t.Fatalf("%+v %v", spell, ok)
	}
	var resist int
	for _, o := range spell.Choices() {
		if FollowUp(o.ID) {
			t.Errorf("%s is a later use", o.ID)
		}
		if damageType, ok := WishedResistance(o.ID); ok {
			resist++
			if !ValidDamageType(damageType) {
				t.Errorf("%s: %s", o.ID, damageType)
			}
		}
		asked, asks := AskedSpellByID(WishSpell, o.ID)
		if want := o.ID == WishObject || o.ID == WishReality || o.ID == WishRedoOther; asks != want || asks && (asked.Asks == "" || asked.Check == "" || asked.Tells == "" || asked.Effect == "") {
			t.Errorf("%s asks %v: %+v", o.ID, asks, asked)
		}
	}
	if resist != 13 {
		t.Errorf("Resistance to %d damage types", resist)
	}
	if _, ok := WishedResistance("resistance-magic"); ok {
		t.Error("Resistance to no damage type")
	}
	if _, choice, ok := ParseCohortEntry("wish:" + WishRestDay); !ok || !FollowUp(choice) {
		t.Error("the day of rest isn't a later use")
	}
}
