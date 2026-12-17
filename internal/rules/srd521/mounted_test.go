package srd521

import "testing"

func TestMountEligibility(t *testing.T) {
	distance := 5
	m := MountEligibility{RiderSize: "medium", MountSize: "large", Willing: true, AppropriateAnatomy: true, DistanceFeet: &distance}
	_, rev, err := FormRecord(RidingHorseForm)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := NewFormSnapshot(RidingHorseForm, rev, m.MountSize)
	if err != nil {
		t.Fatal(err)
	}
	horse, err := m.RidingHorse(saved)
	if err != nil || horse.Speeds["walk"] != 60 || horse.Initiative.Modifier != 1 {
		t.Fatal(err)
	}
	for _, change := range []func(*FormSnapshot){
		func(s *FormSnapshot) { s.Speed = 100 }, func(s *FormSnapshot) { s.Revision = "stale" }, func(s *FormSnapshot) { s.Form = RidingHorseID }, func(s *FormSnapshot) { s.Size = "medium" },
	} {
		bad := saved
		change(&bad)
		if _, err := m.RidingHorse(bad); err == nil {
			t.Fatal("invalid mount accepted")
		}
	}
	for _, change := range []func(*MountEligibility){
		func(f *MountEligibility) { f.DistanceFeet = nil }, func(f *MountEligibility) { f.Willing = false }, func(f *MountEligibility) { f.AppropriateAnatomy = false }, func(f *MountEligibility) { f.RiderSize = "" }, func(f *MountEligibility) { f.MountSize = "medium" },
	} {
		bad := m
		change(&bad)
		if bad.CanMount() {
			t.Fatal("ineligible mount")
		}
	}
	distance = 10
	if m.CanMount() {
		t.Fatal("too far")
	}
	distance = 5
	m.MountSize = "medium"
	m.RiderSize = "small"
	if !m.CanMount() {
		t.Fatal("one size larger")
	}
	if _, err := m.RidingHorse(saved); err == nil {
		t.Fatal("size mismatch")
	}
}
func TestMountMovementCost(t *testing.T) {
	for _, row := range []struct{ speed, left, cost int }{{30, 30, 15}, {25, 12, 12}, {30, 14, -1}, {0, 10, -1}} {
		cost, err := MountMovementCost(row.speed, row.left)
		if (err != nil) != (row.cost < 0) || err == nil && cost != row.cost {
			t.Fatal(row, cost, err)
		}
	}
}
