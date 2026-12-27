package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestBardicInspirationDieOnAFailedSave(t *testing.T) {
	// A Bard 3 recipient: Dexterity 14 with proficiency gives +4. DC 15, the
	// d20 is 8 (total 12) and fails; the held d8 rolls 5: 17 succeeds.
	effect := SaveDamage{Ability: "dexterity", DC: 15, DCKnown: true, DamageType: "fire", DiceCount: 2, DieSides: 6}
	sheet := resourceBuild(t, "bard", 3, 10).sheet()
	held := &HeldInspiration{Die: 8, GivenBy: "bard-1", GivenAt: 100, ExpiresAt: 100 + BardicInspirationSeconds}
	if got := FailedSaveOptions(sheet, SaveFacts{RollFacts: RollFacts{Held: held, Now: 200}}); !slices.Equal(got, []string{FailedSaveInspiration, FailedSaveAccept}) {
		t.Fatalf("options: %v", got)
	}
	r, err := ResolveSaveDamage(sheet, effect, &zeroFaces{6, 5, 8})
	if err != nil || r.Check.Total != 12 {
		t.Fatalf("save: %+v %v", r, err)
	}
	w, ok := OpenFailedSave(r, "c1", "s1", FailedSaveOptions(sheet, SaveFacts{RollFacts: RollFacts{Held: held, Now: 200}}))
	if !ok {
		t.Fatal("no window")
	}
	got, err := ResolveFailedSave(sheet, *w, FailedSaveInspiration, Conditions{}, "", SaveFacts{RollFacts: RollFacts{Held: held, Now: 200}}, &zeroFaces{5})
	if err != nil || got.Outcome != "success" || got.Check.Total != 17 || got.Inspiration == nil || got.Inspiration.Roll != 5 || got.Inspiration.Original != 12 || got.Inspiration.Die != 8 || got.SaveDamage != 5 {
		t.Fatalf("success: %+v %+v %v", got, got.Inspiration, err)
	}
	if !strings.Contains(got.Narrative("Mira"), "Bardic Inspiration: the d8 rolls 5 and is expended; the failed save (total 12) becomes 17") {
		t.Errorf("narrative: %s", got.Narrative("Mira"))
	}
	// A die that leaves the total short keeps the failure; it is still spent.
	if got, err = ResolveFailedSave(sheet, *w, FailedSaveInspiration, Conditions{}, "", SaveFacts{RollFacts: RollFacts{Held: held, Now: 200}}, &zeroFaces{2}); err != nil || got.Outcome != "failure" || got.Check.Total != 14 || got.SaveDamage != 11 {
		t.Fatalf("short: %+v %v", got, err)
	}
	// An expired die is gone: no option, and only accepting remains.
	expired := held.ExpiresAt
	if FailedSaveOptions(sheet, SaveFacts{RollFacts: RollFacts{Held: held, Now: expired}}) != nil {
		t.Fatal("an expired die offered")
	}
	if _, err := ResolveFailedSave(sheet, *w, FailedSaveInspiration, Conditions{}, "", SaveFacts{RollFacts: RollFacts{Held: held, Now: expired}}, &zeroFaces{5}); err == nil {
		t.Fatal("an expired die rolled")
	}
	if got, err = ResolveFailedSave(sheet, *w, FailedSaveAccept, Conditions{}, "", SaveFacts{RollFacts: RollFacts{Now: expired}}, nil); err != nil || got.Outcome != "failure" || got.SaveDamage != 11 {
		t.Fatalf("accept: %+v %v", got, err)
	}
	// No die held, no other feature: no window opens, so damage applies at once.
	if FailedSaveOptions(sheet, SaveFacts{RollFacts: RollFacts{Now: 200}}) != nil {
		t.Fatal("a window without a feature")
	}
	if _, ok := OpenFailedSave(r, "c1", "s1", nil); ok {
		t.Fatal("opened without options")
	}
}

func TestDecodeFailedSaveIsStrict(t *testing.T) {
	effect := SaveDamage{Ability: "dexterity", DC: 15, DCKnown: true, DamageType: "fire", DiceCount: 1, DieSides: 6}
	_, sheet := fighterSheet(t, 9, 50, nil)
	r, err := ResolveSaveDamage(sheet, effect, &zeroFaces{3, 2})
	if err != nil {
		t.Fatal(err)
	}
	w, ok := OpenFailedSave(r, "c1", "s1", FailedSaveOptions(sheet, SaveFacts{}))
	if !ok {
		t.Fatal("no window")
	}
	encoded, _ := json.Marshal(map[string]any{FailedSaveKey: w})
	if got, err := DecodeFailedSave(encoded); err != nil || got.CheckID != "c1" || got.Receipt.Check.Total != w.Receipt.Check.Total {
		t.Fatalf("round trip: %+v %v", got, err)
	}
	if got, err := DecodeFailedSave([]byte(`{"srd521":{}}`)); got != nil || err != nil {
		t.Fatal("missing is not none")
	}
	for _, raw := range []string{
		`{"srd521_failed_save":{"check_id":"","declaration_id":"s1","receipt":{}}}`,
		`{"srd521_failed_save":{"check_id":"c1","declaration_id":"s1","receipt":{"outcome":"success"}}}`,
		strings.Replace(string(encoded), `"check_id"`, `"extra":1,"check_id"`, 1),
	} {
		if _, err := DecodeFailedSave([]byte(raw)); err == nil {
			t.Errorf("read %s", raw)
		}
	}
}
