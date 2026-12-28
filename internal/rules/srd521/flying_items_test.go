package srd521

import (
	"encoding/json"
	"strings"
	"testing"
)

// The broom, the carpet, the bat's cloak and the X-ray ring do what their catalogue records
// say.
func TestFlyingItemsMatchTheCatalogue(t *testing.T) {
	records := catalogue(t)
	var bat struct {
		Fly    int      `json:"fly_speed_feet"`
		Spell  string   `json:"polymorph_spell"`
		Form   string   `json:"polymorph_form"`
		Target string   `json:"polymorph_target"`
		Skill  string   `json:"stealth_skill"`
		Keeps  []string `json:"retained_scores"`
	}
	if err := json.Unmarshal(records[CloakOfTheBatID].Details["bat"], &bat); err != nil {
		t.Fatal(err)
	}
	power, _ := WornPowerOf(CloakOfTheBatID)
	spell := spellItems[CloakOfTheBatID].spells[0]
	if power.Feet != bat.Fly || !power.Dark || spell.id != bat.Spell || !spell.self || bat.Target != "self" || !spell.daily || !spell.dark || !spell.mind || len(bat.Keeps) != 3 || spell.choices[0] != bat.Form {
		t.Errorf("the cloak: %+v casting %+v, printed %+v", power, spell, bat)
	}
	f := resourceBuild(t, "fighter", 5, 10)
	if _, ok := f.wornSheet(magicRecord(t, CloakOfTheBatID, "standard", "", true)).ItemAdvantage(bat.Skill); !ok {
		t.Error("the cloak gives no Advantage on Stealth")
	}
	for id, mode := range map[string]string{BroomOfFlyingID: "required", CarpetOfFlyingID: "none", CloakOfTheBatID: "required", XRayRingID: "required", CloakOfMantaRayID: "required", NecklaceOfAdaptationID: "required"} {
		if got := records[id].Attunement.Mode; got != mode || wornEffects[id].attune != (mode == "required") {
			t.Errorf("%s: attunement %s", id, got)
		}
	}
}

// A carpet's size is rolled, and what it carries follows from its size.
func TestCarpetSizes(t *testing.T) {
	last := 0
	for face := 1; face <= 100; face++ {
		rolled, err := RollContents(CarpetOfFlyingID, &seqDice{faces: []int{face}})
		if err != nil {
			t.Fatal(face, err)
		}
		size := rolled[ItemSizeKey].(int)
		if size < last {
			t.Errorf("face %d is size %d after %d", face, size, last)
		}
		last = size
		power, _ := WornPowerOf(CarpetOfFlyingID)
		power = power.sized(size)
		for _, laden := range []bool{false, true} {
			feet, choice := power.Feet, power.flying(size, laden)
			if laden {
				feet = power.Laden
			}
			if got, ok := power.chosen(choice); !ok || got.Feet != feet {
				t.Errorf("size %d, laden %v: %q reads as %+v", size, laden, choice, got)
			}
		}
	}
	if last != len(carpetSizes) {
		t.Errorf("no face gives the largest carpet: %d", last)
	}
	if _, ok := wornPowers[CarpetOfFlyingID].chosen("a kite"); ok {
		t.Error("an unknown choice was read")
	}
}

// Whoever wears a Necklace of Adaptation breathes anywhere.
func TestNecklaceOfAdaptation(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	if from, _ := WornImmunity(f.wearingStats(magicRecord(t, NecklaceOfAdaptationID, "standard", "", true)), WithoutAir, 0); !strings.Contains(from, "Necklace of Adaptation") {
		t.Errorf("immune through %q", from)
	}
	if from, _ := WornImmunity(f.wearingStats(magicRecord(t, NecklaceOfAdaptationID, "standard", "", false)), WithoutAir, 0); from != "" {
		t.Errorf("without the attunement: %q", from)
	}
}
