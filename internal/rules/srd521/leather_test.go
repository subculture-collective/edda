package srd521

import "testing"

func TestLeatherSourceAndTraining(t *testing.T) {
	row, err := EquipmentListingFor(EquipmentIdentityForSlug("leather-armor"))
	if err != nil || row.PriceCP != 1000 || row.weight.pounds != WholePounds(10) {
		t.Fatalf("Leather: %+v %v", row, err)
	}
	b := Build{Class: "warlock", Armor: "chain-mail", Features: &FeatureFixture{Profile: FeatureFixtureProfile, Entitled: true}}
	if _, err := ChangeEquipment(&b, EquipmentEquip, "leather-armor", false, 0); err == nil {
		t.Fatal("Leather went on over other armor")
	}
}
