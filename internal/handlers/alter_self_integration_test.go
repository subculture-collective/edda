//go:build integration

package handlers_test

import (
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestIntegrationAlterSelfCastAndChangeForm(t *testing.T) {
	f := newResourceTable(t, "sorcerer", 5, 16)
	f.entitleCasting([]string{srd521.AlterSelfSpell}, nil)
	if f.cast("alter-self:appearance", 2).Available || f.cast("alter-self:change-claws", 0).Available {
		t.Fatal("missing ruling or expired form offered")
	}
	p := f.cast(srd521.AlterSelfSpell+":"+srd521.AlterSelfAquatic, 2)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.actor {
		t.Fatalf("aquatic preview: %+v", p)
	}
	r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor)))
	if r.SlotLevel != 2 || len(r.Results) != 1 || !slices.Contains(r.SourceIDs, srd521.SourceID(srd521.AlterSelfSpell)) {
		t.Fatalf("cast: %+v", r)
	}
	c := f.concentrationOf()
	if c == nil || c.Spell != srd521.AlterSelfSpell || c.Choice != srd521.AlterSelfAquatic || c.ExpiresAt-c.StartedAt != 3600 {
		t.Fatalf("concentration: %+v", c)
	}
	sheet := f.sheet()
	if (sheet.Speed != nil && sheet.SwimSpeed != sheet.Speed.Value) || !slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == "alter-self-aquatic" }) {
		t.Fatalf("aquatic sheet: %+v", sheet)
	}
	change := f.cast(srd521.AlterSelfSpell+":change-claws", 0)
	if !change.Available || len(change.Costs) != 1 || change.Costs[0].ResourceID != "magic-action" {
		t.Fatalf("change preview: %+v", change)
	}
	changed := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(change, f.actor)))
	if changed.SlotLevel != 0 || f.concentrationOf().Choice != srd521.AlterSelfClaws {
		t.Fatalf("changed: %+v / %+v", changed, f.concentrationOf())
	}
	appearance := srd521.AlterSelfAppearanceRuling{Description: "silver scales and a resonant voice", SameSize: true, SameBasicShape: true}
	if err := f.featureEngine().SetAlterSelfAppearanceRuling(t.Context(), f.campaign, testUserID, f.actor, appearance); err != nil {
		t.Fatal(err)
	}
	if err := f.featureEngine().SetAlterSelfAppearanceRuling(t.Context(), f.campaign, testUserID, f.actor, srd521.AlterSelfAppearanceRuling{Description: "too broad", SameSize: false, SameBasicShape: true}); err == nil {
		t.Fatal("accepted changed-size ruling")
	}
	appearance.SameBasicShape = false
	if err := f.featureEngine().SetAlterSelfAppearanceRuling(t.Context(), f.campaign, testUserID, f.actor, appearance); err == nil {
		t.Fatal("changed basic shape")
	}
	req := f.request(f.cast("alter-self:change-appearance", 0), f.actor)
	f.rollsBack(req, nil, actionStages...)
	req, result := f.races(req)
	f.replays(req, result)
	appearanceCast := receiptAs[srd521.CohortCastReceipt](t, result)
	if appearanceCast.AlterSelfAppearance == nil || appearanceCast.AlterSelfAppearance.Description != appearance.Description || f.concentrationOf().Choice != srd521.AlterSelfAppearance {
		t.Fatalf("appearance: %+v", appearanceCast)
	}
	if f.cast("alter-self:change-appearance", 0).Available || f.concentrationOf().ID != c.ID || f.concentrationOf().ExpiresAt != c.ExpiresAt {
		t.Fatal("reused description or extended concentration")
	}
	visible := func() bool {
		return slices.ContainsFunc(f.sheet().Capabilities, func(c srd521.Capability) bool { return c.ID == "alter-self-appearance" })
	}
	if !visible() {
		t.Fatal("appearance not shown")
	}
	f.roll(f.request(f.cast("alter-self:change-hooves", 0), f.actor))
	if visible() {
		t.Fatal("obsolete appearance still shown")
	}
}
