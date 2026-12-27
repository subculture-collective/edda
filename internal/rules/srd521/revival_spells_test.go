package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestRestorationSpells(t *testing.T) {
	for id, want := range map[string]struct {
		level   int
		classes []string
	}{
		MassHealSpell:         {9, []string{"cleric"}},
		RegenerateSpell:       {7, []string{"bard", "cleric", "druid"}},
		ResurrectionSpell:     {7, []string{"bard", "cleric"}},
		TrueResurrectionSpell: {9, []string{"cleric", "druid"}},
	} {
		spell, ok := CohortSpellByID(id)
		if !ok || spell.Level != want.level {
			t.Fatalf("%s: %+v %v", id, spell, ok)
		}
		for _, class := range []string{"bard", "cleric", "druid"} {
			list := ClassSpellList(class)
			if got := slices.ContainsFunc(list, func(s ClassSpell) bool { return s.ID == id }); got != slices.Contains(want.classes, class) {
				t.Errorf("%s on the %s list: %v", id, class, got)
			}
		}
	}
}

func TestResurrectable(t *testing.T) {
	const year, now = 365 * 86400, 300 * 365 * 86400
	body := func(diedAt int, cause string, undead, willing bool) []byte {
		raw, err := json.Marshal(map[string]any{
			DeathRecordKey:  DeathRecord{Profile: deathRecordProfile, DiedAt: diedAt, Cause: cause},
			ResurrectionKey: map[string]any{"profile": resurrectionProfile, "undead_at_death": undead, "spirit_willing": willing, "vital_parts_intact": false},
		})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	for name, c := range map[string]struct {
		raw         []byte
		plain, true bool
	}{
		"fresh":             {body(now-1, "damage", false, true), true, true},
		"a century":         {body(now-100*year, "damage", false, true), true, true},
		"past a century":    {body(now-100*year-1, "damage", false, true), false, true},
		"two centuries":     {body(now-200*year, "damage", false, true), false, true},
		"past two":          {body(now-200*year-1, "damage", false, true), false, false},
		"old age":           {body(now-1, DeathByOldAge, false, true), false, false},
		"hit point maximum": {body(now-1, DeathByHPMaximum, false, true), false, false},
		"dust":              {body(now-1, DeathByDust, false, true), false, true},
		"undead":            {body(now-1, "damage", true, true), false, true},
		"unwilling":         {body(now-1, "damage", false, false), false, false},
		"no ruling":         {[]byte(`{"srd521_death":{"profile":"death-v1","died_at":1,"cause":"damage"}}`), false, false},
	} {
		if got := Resurrectable(c.raw, now, ResurrectionSpell); got != c.plain {
			t.Errorf("Resurrection, %s: %v", name, got)
		}
		if got := Resurrectable(c.raw, now, TrueResurrectionSpell); got != c.true {
			t.Errorf("True Resurrection, %s: %v", name, got)
		}
	}
}

func TestRegenerateRoll(t *testing.T) {
	rolls, total, err := RegenerateRoll(maximizedDice{})
	if err != nil || len(rolls) != 4 || total != 47 {
		t.Fatalf("%v %d %v", rolls, total, err)
	}
}

// Raising the long dead stops the caster's spells and gives every D20 Test
// Disadvantage, whatever armor it wears.
func TestResurrectionStrain(t *testing.T) {
	b := wornRecord(t, "wizard", 1)
	b.Armor = "chain-mail"
	project := func(strain string) (*CharacterSheet, error) {
		raw, err := json.Marshal(map[string]any{"srd521": b, ResurrectionStrainKey: json.RawMessage(strain)})
		if err != nil {
			t.Fatal(err)
		}
		return Project(raw, 1, 8, 8, 0)
	}
	if _, err := project(`{"cast_id":""}`); err == nil {
		t.Error("a strain without its casting is accepted")
	}
	sheet, err := project(`{"cast_id":"one"}`)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Strain == "" || !strings.Contains(sheet.CastReason(), "until you finish a Long Rest") {
		t.Errorf("the sheet says %q and %q", sheet.Strain, sheet.CastReason())
	}
	if got := sheet.HinderedBy("wisdom", ""); !slices.Equal(got, []string{SourceID(ResurrectionSpell)}) {
		t.Errorf("a Wisdom save is hindered by %v", got)
	}
	if got := sheet.Hindered("dexterity", "stealth"); len(got) != 3 || len(sheet.HinderedBy("dexterity", "stealth")) != 2 {
		t.Errorf("sneaking in Chain Mail is hindered by %v", got)
	}
	save, err := ResolveChampionDeathSave(sheet, DeathSaves{}, 8, "", "", &faceDice{faces: []int{14, 3}})
	if err != nil || save.Die != 3 || save.DeathSaveMode != "disadvantage" || save.Outcome != "failure" {
		t.Errorf("death save: %+v %v", save, err)
	}
}
