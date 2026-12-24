package srd521

import (
	"maps"
	"slices"
	"testing"

	"github.com/google/uuid"
)

func wardSpell(t *testing.T, id string) StorySpell {
	t.Helper()
	spell, ok := StorySpellByID(id)
	if !ok || !spell.Ward {
		t.Fatalf("%s is no ward", id)
	}
	return spell
}

// Each ward does what its rules say, at the level it was cast.
func TestWardStrikes(t *testing.T) {
	for _, tc := range []struct {
		spell, choice string
		slot          int
		stored        string
		storedSlot    int
		part          string
		want          WardStrike
	}{
		{GlyphSpell, "fire", 3, "", 0, "", WardStrike{Name: "Glyph of Warding", Ability: "dexterity", Damage: []DamageDice{{"fire", 5, 8}}, Half: true}},
		{GlyphSpell, "cold", 5, "", 0, "", WardStrike{Name: "Glyph of Warding", Ability: "dexterity", Damage: []DamageDice{{"cold", 7, 8}}, Half: true}},
		{GlyphSpell, StoredGlyph, 4, FireballSpell, 4, "", WardStrike{Name: "Fireball", Ability: "dexterity", Damage: []DamageDice{{"fire", 9, 6}}, Half: true}},
		{GlyphSpell, StoredGlyph, 3, HoldPersonSpell, 2, "", WardStrike{Name: "Hold Person", Ability: "wisdom", Condition: ConditionParalyzed, Seconds: 60, Repeat: true, Only: "humanoid", One: true}},
		{SymbolSpell, SymbolDeath, 7, "", 0, "", WardStrike{Name: "Symbol", Ability: "constitution", Damage: []DamageDice{{"necrotic", 10, 10}}, Half: true}},
		{SymbolSpell, SymbolSleep, 7, "", 0, "", WardStrike{Name: "Symbol", Ability: "wisdom", Condition: ConditionUnconscious, Seconds: 600, DamageEnds: true}},
		{SymbolSpell, SymbolPain, 7, "", 0, "", WardStrike{Name: "Symbol", Ability: "constitution", Condition: ConditionIncapacitated, Seconds: 60}},
		{SymbolSpell, SymbolStunning, 7, "", 0, "", WardStrike{Name: "Symbol", Ability: "wisdom", Condition: ConditionStunned, Seconds: 60}},
		{SymbolSpell, SymbolFear, 7, "", 0, "", WardStrike{Name: "Symbol", Ability: "wisdom", Condition: ConditionFrightened, Seconds: 60, Away: true}},
		{SymbolSpell, SymbolDiscord, 7, "", 0, "", WardStrike{Name: "Symbol", Ability: "wisdom", Condition: ConditionDiscord, Seconds: 60}},
		{AntipathySympathySpell, Antipathy, 8, "", 0, "", WardStrike{Name: "Antipathy/Sympathy", Ability: "wisdom", Condition: ConditionFrightened, Away: true}},
		{AntipathySympathySpell, Sympathy, 8, "", 0, "", WardStrike{Name: "Antipathy/Sympathy", Ability: "wisdom", Condition: ConditionCharmed}},
		{GuardsWardsSpell, guardsLights, 6, "", 0, WardCorridors, WardStrike{Name: "the corridors", Misleads: true, One: true}},
		{GuardsWardsSpell, guardsLights, 6, "", 0, WardStairs, WardStrike{Name: "the webs on the stairs", Ability: "dexterity", Condition: ConditionRestrained, One: true, Escape: true}},
		{GuardsWardsSpell, guardsCloud, 6, "", 0, WardOther, WardStrike{Name: "the Stinking Cloud", Ability: "constitution", Condition: ConditionPoisoned, Seconds: 6, One: true}},
		{GuardsWardsSpell, guardsGust, 6, "", 0, WardOther, WardStrike{Name: "the Gust of Wind", Ability: "strength", One: true}},
		{GuardsWardsSpell, guardsSuggest, 6, "", 0, WardOther, WardStrike{Name: "the Suggestion", Ability: "wisdom", Condition: ConditionCharmed, Seconds: 8 * storyHour, DamageEnds: true, One: true}},
	} {
		got, ok := wardSpell(t, tc.spell).Strike(tc.choice, tc.slot, tc.stored, tc.storedSlot, tc.part)
		if !ok {
			t.Errorf("%s %s has no strike", tc.spell, tc.choice)
			continue
		}
		if SourceID(got.Source) == "" || got.Source == "" {
			t.Errorf("%s %s has no source", tc.spell, tc.choice)
		}
		if got.Holds() != (tc.want.Condition != "") {
			t.Errorf("%s %s holds: %v", tc.spell, tc.choice, got.Holds())
		}
		got.Does, got.Source = "", ""
		if got.Name != tc.want.Name || got.Ability != tc.want.Ability || !slices.Equal(got.Damage, tc.want.Damage) || got.Half != tc.want.Half || got.Condition != tc.want.Condition || got.Seconds != tc.want.Seconds ||
			got.DamageEnds != tc.want.DamageEnds || got.Repeat != tc.want.Repeat || got.Only != tc.want.Only || got.Escape != tc.want.Escape || got.Away != tc.want.Away || got.Misleads != tc.want.Misleads || got.One != tc.want.One {
			t.Errorf("%s %s at level %d = %+v, want %+v", tc.spell, tc.choice, tc.slot, got, tc.want)
		}
	}
}

// Every spell a glyph can store does something at its own level and at level 9,
// and no others can be stored.
func TestGlyphStoresSpells(t *testing.T) {
	ids := append(slices.Collect(maps.Keys(storedGrips)), storedBlasts...)
	for _, id := range append(ids, slices.Collect(maps.Keys(storedScenes))...) {
		spell, known := CohortSpellByID(id)
		low, ok := storedStrike(id, spell.Level)
		if !known || !ok || !GlyphStores(id) {
			t.Fatalf("%s: known %v, stored %v, strike %v", id, known, GlyphStores(id), ok)
		}
		high, _ := storedStrike(spell.ID, 9)
		dice := func(s WardStrike) (n int) {
			for _, d := range s.Damage {
				n += d.Count
			}
			return n
		}
		if spell.Level == 0 || spell.Costly {
			t.Errorf("a glyph can't hold %s", spell.ID)
		}
		if low.Does == "" && !low.Holds() && len(low.Damage) == 0 || dice(high) < dice(low) || low.Ability == "" && low.Does == "" {
			t.Errorf("%s does %+v, and at level 9 %+v", spell.ID, low, high)
		}
		if _, ok := storedStrike(spell.ID, spell.Level-1); ok {
			t.Errorf("%s can't be cast below level %d", spell.ID, spell.Level)
		}
	}
	if GlyphStores(CureWoundsSpell) || GlyphStores(GlyphSpell) {
		t.Error("a glyph holds a spell it can't")
	}
}

// A Symbol glows for 10 minutes. A stored spell with Concentration lasts for its
// full duration, unless it is on one creature. The other wards end or stay.
func TestWardWorksOn(t *testing.T) {
	for _, tc := range []struct {
		spell, stored string
		want          int
	}{
		{SymbolSpell, "", 600}, {GlyphSpell, "", 0}, {GlyphSpell, FireballSpell, 0}, {GlyphSpell, StinkingCloudSpell, 60}, {GlyphSpell, HoldPersonSpell, 0}, {GlyphSpell, DaylightSpell, storyHour},
	} {
		if got := wardSpell(t, tc.spell).WardWorksOn(tc.stored); got != tc.want {
			t.Errorf("%s with %q works on for %d seconds, want %d", tc.spell, tc.stored, got, tc.want)
		}
	}
}

func TestWardEndTurnSave(t *testing.T) {
	hold, _ := storedStrike(HoldPersonSpell, 2)
	web, _ := storedStrike(WebSpell, 2)
	charm, _ := storedStrike(CharmPersonSpell, 1)
	if hold.EndTurnSave() != "wisdom" || web.EndTurnSave() != "strength" || charm.EndTurnSave() != "" {
		t.Errorf("end-of-turn saves %q, %q, %q", hold.EndTurnSave(), web.EndTurnSave(), charm.EndTurnSave())
	}
}

// The condition of a ward names no creature as its source, so it holds without the
// caster in the fight, and only the ones that damage ends are woken by it.
func TestWardInstance(t *testing.T) {
	cast := uuid.New()
	for choice, wakes := range map[string]bool{SymbolSleep: true, SymbolFear: false, SymbolStunning: false, SymbolDiscord: false} {
		strike, _ := wardSpell(t, SymbolSpell).Strike(choice, 7, "", 0, "")
		i := strike.Instance(cast, "", 700)
		if i.ID != WardInstanceID(cast, "") || !IsWardInstance(i.ID) || i.Until != 700 || WardWakes(i) != wakes {
			t.Errorf("%s: %+v wakes %v", choice, i, WardWakes(i))
		}
		if (i.Creator != "") != (choice == SymbolFear) {
			t.Errorf("%s has the creator %q", choice, i.Creator)
		}
		if _, err := (Conditions{Prone: choice == SymbolSleep}).WithInstance(i); err != nil {
			t.Errorf("%s: %v", choice, err)
		}
	}
	if WardInstanceID(cast, WardStairs) == WardInstanceID(cast, "") {
		t.Error("the parts of a ward share a condition")
	}
	if WardWakes(ConditionInstance{ID: "sting:1", Condition: ConditionUnconscious}) {
		t.Error("another Unconscious condition counts as a ward's")
	}
}

// Discord gives Disadvantage on attack rolls and ability checks.
func TestDiscordDisadvantage(t *testing.T) {
	strike, _ := wardSpell(t, SymbolSpell).Strike(SymbolDiscord, 7, "", 0, "")
	held, err := (Conditions{}).WithInstance(strike.Instance(uuid.New(), "", 60))
	if err != nil {
		t.Fatal(err)
	}
	attack, err := ConditionAttack(Combatant{ID: "a", Conditions: held}, Combatant{ID: "b"}, true, nil)
	if err != nil || !slices.Contains(attack.Disadvantage, DiscordDisadvantage) {
		t.Errorf("attack: %+v, %v", attack, err)
	}
	_, disadvantage, _, err := ConditionCheck(Combatant{ID: "a", Conditions: held}, CheckSenses{}, nil)
	if err != nil || !slices.Contains(disadvantage, DiscordDisadvantage) {
		t.Errorf("check: %v, %v", disadvantage, err)
	}
}

// A ward renewed every day for 365 days lasts until dispelled. A missed day starts
// the count again, and a second casting on one day adds nothing.
func TestWardDays(t *testing.T) {
	d := WardDays{Area: uuid.New(), Spell: GuardsWardsSpell}
	for day := range WardPermanentDays {
		if d.Permanent() {
			t.Fatalf("permanent after %d days", day)
		}
		d = d.Renewed(day*storyDay + 100)
		if again := d.Renewed(day*storyDay + 5000); again.Days != day+1 {
			t.Fatalf("day %d counts as %d", day+1, again.Days)
		}
	}
	if !d.Permanent() || d.Days != WardPermanentDays {
		t.Errorf("after a year: %+v", d)
	}
	if missed := d.Renewed((d.Day + 2) * storyDay); missed.Days != 1 || d.Renews((d.Day+2)*storyDay) || !d.Renews((d.Day+1)*storyDay) {
		t.Errorf("after a missed day: %+v", missed)
	}
}

func TestSpendStoredSlot(t *testing.T) {
	cleric := &Build{Casting: &CastingBuild{SpellCohort: &SpellCohortFixture{Slots: [9]int{4, 3, 3}}}}
	r := &CohortCastReceipt{SlotLevel: 3, SlotsBefore: 4, SlotsAfter: 3}
	if err := SpendStoredSlot(cleric, 3, r); err != nil || cleric.Casting.SpellCohort.Slots[2] != 2 || r.SlotsAfter != 2 || r.Reason == "" {
		t.Errorf("%+v, %+v, %v", cleric.Casting.SpellCohort.Slots, r, err)
	}
	if err := SpendStoredSlot(cleric, 2, r); err != nil || cleric.Casting.SpellCohort.Slots[1] != 2 || r.SlotsAfter != 2 {
		t.Errorf("a slot of another level: %+v, %+v, %v", cleric.Casting.SpellCohort.Slots, r, err)
	}
	if err := SpendStoredSlot(cleric, 5, r); err == nil {
		t.Error("spent a slot that isn't there")
	}
}
