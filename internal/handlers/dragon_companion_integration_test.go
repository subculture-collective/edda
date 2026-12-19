//go:build integration

package handlers_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func companionSpace(t *testing.T, f *featureTable, x int) uuid.UUID {
	t.Helper()
	yes, dist := true, x
	d := srd521.DragonPlacement{SanctumCube: srd521.SanctumCube{Location: f.location(), Point: uuid.New(), Corner: []int{x, 0, 0}, Side: 10}, Distance: &dist, ClearPath: &yes, Visible: &yes, Unoccupied: &yes}
	f.must(f.featureEngine().SetSummonDragonPlacement(t.Context(), f.campaign, testUserID, f.actor, d))
	return d.Point
}

// Neither paid nor free casts need the 500 GP object at level 18. The
// one-minute mode is a separate choice for either payment method.
func TestIntegrationDragonCompanion(t *testing.T) {
	for _, mode := range []string{"", "free-", "brief-", "free-brief-"} {
		t.Run(mode+"cold-fire", func(t *testing.T) {
			f := newSorcererChoiceTable(t, 18, map[string]any{"subclass": srd521.DraconicSorcery})
			f.openFoe()
			point := companionSpace(t, f, 10)
			entry := "summon-dragon:" + mode + "cold-fire"
			free, brief := strings.HasPrefix(mode, "free-"), strings.Contains(mode, "brief-")
			slot, level, spent, resource := 6, 6, 1, "spell-slot-6"
			if free {
				slot, level, spent, resource = 0, 5, 0, srd521.FeatureDragonCompanion
			}
			before := campaignSnapshot(t, f.campaign)
			p := f.cast(entry, slot)
			if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: resource, Amount: 1}) || campaignSnapshot(t, f.campaign) != before || !slices.Contains(p.SourceIDs, srd521.DragonCompanionSource()) || strings.Contains(strings.Join(p.Options, " "), "Replaces your current concentration") == brief {
				t.Fatalf("preview %+v", p)
			}
			req := f.request(p, point)
			f.rollsBack(req, nil, append(actionStages, [2]string{"npcs", "INSERT"})...)
			req, result := f.races(req)
			f.replays(req, result)
			r := receiptAs[srd521.CohortCastReceipt](t, result)
			if r.SlotsBefore-r.SlotsAfter != spent || r.SlotLevel != level || (r.After == nil) != brief || f.ledger().DragonCompanionSpent != 1-spent || !slices.Contains(r.SourceIDs, srd521.DragonCompanionSource()) {
				t.Fatalf("cast %+v", r)
			}
			resistance, err := game.DraconicCasterResistance(t.Context(), testPool, f.campaign, f.actor, r.TimeAfter)
			f.must(err)
			if resistance == nil || resistance.DamageType != "cold" {
				t.Fatalf("missing cast resistance %+v", resistance)
			}
			start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
			if !start.Available || !strings.Contains(strings.Join(start.Options, " "), "Draconic Spirit") {
				t.Fatalf("no ally %+v", start)
			}
			f.roll(f.request(start, f.target), 18, 1)
			spirit := f.encounter().DragonSpirit()
			if spirit == nil || spirit.Foe.Dragon.Cast != req.ActionID || spirit.Foe.Dragon.Slot != level || spirit.Foe.Dragon.NonConcentrating != brief {
				t.Fatal("encounter did not retain selected casting mode")
			}
		})
	}
}

func TestIntegrationDragonCompanionRestAndConcentration(t *testing.T) {
	f := newSorcererChoiceTable(t, 18, map[string]any{"subclass": srd521.DraconicSorcery})
	const free = "summon-dragon:free-brief-cold-fire"
	point := companionSpace(t, f, 10)
	f.refused(castIntent(free, 5), "no spell slot")
	old := f.request(f.cast(free, 0), point)
	point = companionSpace(t, f, 20)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, old); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale placement: %v", err)
	}
	original := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("summon-dragon:fire-fire", 6), point)))
	point = companionSpace(t, f, 30)
	short := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(free, 0), point)))
	if original.After == nil || short.After == nil || short.After.ID != original.After.ID || short.After.ExpiresAt != original.After.ExpiresAt {
		t.Fatal("short casting replaced prior concentration")
	}
	point = companionSpace(t, f, 40)
	f.refused(castIntent(free, 0), "Long Rest")
	ordinary := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("summon-dragon:acid-fire", 5), point)))
	if ordinary.After == nil || ordinary.After.ID == original.After.ID || ordinary.After.ExpiresAt-ordinary.After.StartedAt != 3600 {
		t.Fatal("ordinary cast failed after free use")
	}
	f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	companionSpace(t, f, 10)
	f.refused(castIntent(free, 0), "Long Rest")
	if f.ledger().DragonCompanionSpent != 1 {
		t.Fatal("Short Rest restored free cast")
	}
	long := f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if !slices.Contains(long.Recovered, srd521.ResourceChange{ID: srd521.FeatureDragonCompanion, Label: "Dragon Companion", Before: 0, After: 1}) || f.ledger().DragonCompanionSpent != 0 {
		t.Fatalf("lost free use: %+v", long.Recovered)
	}
	companionSpace(t, f, 10)
	if p := f.cast(free, 0); !p.Available {
		t.Fatalf("after Long Rest: %s", p.Reason)
	}
}

func TestIntegrationBriefDragonCompanionExpiresWithoutConcentration(t *testing.T) {
	f := newSorcererChoiceTable(t, 18, map[string]any{"subclass": srd521.DraconicSorcery})
	point := companionSpace(t, f, 10)
	result := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("summon-dragon:free-brief-cold-fire", 0), point)))
	spirit := uuid.MustParse(result.Results[0].TargetID)
	if result.After != nil {
		t.Fatal("brief cast created concentration")
	}
	if _, _, _, err := db.AdvanceCampaignTime(t.Context(), testPool, f.campaign, 0, 1); err != nil {
		t.Fatal(err)
	}
	if f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive`, spirit) != 0 {
		t.Fatal("brief spirit survived one minute")
	}
	if f.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats ? 'srd521_dragon_companions'`, f.actor) != 0 {
		t.Fatal("expired companion record remained")
	}
	now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
	f.must(err)
	if resistance, err := game.DraconicCasterResistance(t.Context(), testPool, f.campaign, f.actor, now); err != nil || resistance != nil {
		t.Fatalf("expired resistance %+v, %v", resistance, err)
	}
}

func TestIntegrationDragonCompanionRejectsCopiedSpirit(t *testing.T) {
	f := newSorcererChoiceTable(t, 18, map[string]any{"subclass": srd521.DraconicSorcery})
	f.openFoe()
	point := companionSpace(t, f, 10)
	r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("summon-dragon:free-brief-cold-fire", 0), point)))
	id := uuid.MustParse(r.Results[0].TargetID)
	f.exec(`INSERT INTO npcs (campaign_id,name,hp,location_id,properties) SELECT campaign_id,name,hp,location_id,properties FROM npcs WHERE id=$1`, id)
	f.exec(`UPDATE npcs SET properties=properties-'srd521_draconic_spirit' WHERE id=$1`, id)
	resistance, err := game.DraconicCasterResistance(t.Context(), testPool, f.campaign, f.actor, r.TimeAfter)
	f.must(err)
	if resistance != nil {
		t.Error("copied spirit granted resistance")
	}
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	if !start.Available || strings.Contains(strings.Join(start.Options, " "), "Draconic Spirit") {
		t.Fatalf("copied spirit changed the encounter preview: %+v", start)
	}
}

func TestIntegrationDragonCompanionOverlappingCasts(t *testing.T) {
	f := newSorcererChoiceTable(t, 18, map[string]any{"subclass": srd521.DraconicSorcery})
	f.openFoe()
	point := companionSpace(t, f, 10)
	long := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("summon-dragon:free-fire-cold", 0), point)))
	point = companionSpace(t, f, 30)
	short := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast("summon-dragon:brief-cold-fire", 6), point)))
	if long.After == nil || short.After == nil || short.After.ID != long.After.ID {
		t.Fatal("lost original cast")
	}
	check := func(want string) {
		t.Helper()
		r, err := game.DraconicCasterResistance(t.Context(), testPool, f.campaign, f.actor, f.clock())
		f.must(err)
		if r == nil || r.DamageType != want {
			t.Fatalf("expected %s resistance, got %+v", want, r)
		}
	}
	check("cold")
	_, _, _, err := db.AdvanceCampaignTime(t.Context(), testPool, f.campaign, 0, 1)
	f.must(err)
	check("fire")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if a := f.encounter().DragonSpirit(); a == nil || a.ID.String() != long.Results[0].TargetID {
		t.Fatal("the hour-long cast did not survive the brief one")
	}
}
