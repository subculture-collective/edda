package srd521

import "testing"

func TestIdentifySourceObject(t *testing.T) {
	charges := 3
	r, ok := IdentifyPinnedItem(MissileWandID, ItemRecord{ItemFacts: ItemFacts{Charges: &charges}})
	if !ok || r.Charges == nil || *r.Charges != 3 || r.AttunementRequired == nil || *r.AttunementRequired {
		t.Fatalf("wand: %+v", r)
	}
	charges = 8
	if _, ok := IdentifyPinnedItem(MissileWandID, ItemRecord{ItemFacts: ItemFacts{Charges: &charges}}); ok {
		t.Fatal("impossible charges")
	}
	if r, ok := IdentifyPinnedItem(CloakOfProtectionID, ItemRecord{}); !ok || r.AttunementRequired == nil || !*r.AttunementRequired {
		t.Fatal("attunement required")
	}
	if _, ok := IdentifyPinnedItem("invented", ItemRecord{}); ok {
		t.Fatal("unknown source")
	}
	charges = 3
	yes := true
	for want, r := range map[string]IdentifiedObject{
		"Bram: No ongoing spell is affecting this creature.":                    {Name: "Bram", Creature: true},
		"Bram: Ongoing spells affecting this creature: Aid, Bless.":             {Name: "Bram", Creature: true, Ongoing: []string{"Aid", "Bless"}},
		"Rock: It is a rock. No ongoing spells. Created by Creation.":           {Name: "Rock", Properties: []string{"It is a rock."}, CreatedBy: "Creation"},
		"Wand: Requires Attunement. Current charges: 3. Ongoing spells: Light.": {Name: "Wand", AttunementRequired: &yes, Charges: &charges, Ongoing: []string{"Light"}},
	} {
		if got := r.Summary(); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
