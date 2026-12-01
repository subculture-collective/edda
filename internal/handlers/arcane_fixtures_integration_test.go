//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// newSorcererTable is an isolated Sorcerer of level facing the spatial
// fixture's foe at 5 feet.
func newSorcererTable(t *testing.T, level int) *featureTable {
	t.Helper()
	f := newResourceTable(t, "sorcerer", level, 16)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.openFoe()
	return f
}

func (f *featureTable) clock() int {
	f.t.Helper()
	return f.number(`SELECT COALESCE((SELECT (day-1)*86400+hour*3600+minute*60+second FROM campaign_time WHERE campaign_id=$1),28800)`, f.campaign)
}

func TestIntegrationInnateSorceryActivation(t *testing.T) {
	f := newSorcererTable(t, 3)
	innate := game.ActionIntent{Kind: combat.EncounterInnateSorcery}
	if got := f.resources(f.sheet()); got["innate-sorcery"] != "2/2" || got["sorcery-points"] != "3/3" {
		t.Fatalf("sheet: %v", got)
	}
	f.refused(innate, "No supported encounter")
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// Preview rolls and writes nothing, and names the cost and the minute.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(innate)
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "2 of 2 remain") || !strings.Contains(options, "1 minute") || len(p.Costs) != 2 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, intent := range []game.ActionIntent{{Kind: combat.EncounterInnateSorcery, Ability: "strength"}, {Kind: combat.EncounterInnateSorcery, Skill: "arcana"}, {Kind: combat.EncounterInnateSorcery, EntryID: "x"}} {
		f.refused(intent, "isolated class feature Sorcerer")
	}

	now := f.clock()
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.InnateSorceryReceipt](t, result)
	if receipt.UsesBefore != 2 || receipt.UsesAfter != 1 || receipt.StartedAt != now || receipt.EndsAt != now+60 || receipt.Concentration {
		t.Fatalf("receipt: %+v", receipt)
	}
	ledger := f.ledger()
	if ledger.InnateSorcerySpent != 1 || ledger.InnateSorceryUntil == nil || *ledger.InnateSorceryUntil != now+60 || f.encounter().Budget.BonusAction {
		t.Fatalf("saved: %+v %+v", ledger, f.encounter().Budget)
	}
	if !strings.Contains(result.Narrative, "No concentration is needed") || f.number(`SELECT (stats->'custom'->>'keep')::int FROM player_characters WHERE id=$1`, f.actor) != 7 {
		t.Fatalf("narrative: %s", result.Narrative)
	}
	// It starts no concentration, and the sheet lists it active.
	sheet := f.sheet()
	if sheet.Concentration != nil || f.resources(sheet)["innate-sorcery"] != "1/2" || !slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == "innate-sorcery-active" }) {
		t.Fatalf("sheet: %+v", sheet)
	}
	f.replays(request, result)

	// Not again while it lasts, and the Bonus Action is spent for the turn.
	f.refused(innate, "already active")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features}',(stats->'srd521'->'features')-'innate_sorcery_until') WHERE id=$1`, f.actor)
	f.refused(innate, "Bonus Action")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if p := f.previewIntent(innate); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "1 of 2 remain") {
		t.Fatalf("next turn: %+v", p)
	}
}

func TestIntegrationInnateSorceryWithNoUseOrAnotherClass(t *testing.T) {
	f := newSorcererTable(t, 3)
	f.spend(map[string]any{"innate_sorcery_spent": 2})
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(game.ActionIntent{Kind: combat.EncounterInnateSorcery}, "No Innate Sorcery use remains")

	wizard := newResourceTable(t, "wizard", 3, 10)
	wizard.openFoe()
	wizard.act(combat.EncounterStart, "", wizard.target, 18, 1)
	wizard.refused(game.ActionIntent{Kind: combat.EncounterInnateSorcery}, "isolated class feature Sorcerer")
}

func TestIntegrationSorcererAndWizardRests(t *testing.T) {
	f := newResourceTable(t, "sorcerer", 5, 16)
	f.spend(map[string]any{"sorcery_points_spent": 5, "innate_sorcery_spent": 2, "slots_spent": []int{4, 3, 2}})
	if got := f.resources(f.sheet()); got["sorcery-points"] != "0/5" || got["innate-sorcery"] != "0/2" || got["spell-slot-3"] != "0/2" {
		t.Fatalf("sheet: %v", got)
	}
	// A Short Rest regains none of them.
	if short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest}); len(short.Recovered) != 0 {
		t.Fatalf("short rest: %+v", short)
	}
	if got := f.ledger(); got.SorceryPointsSpent != 5 || got.InnateSorcerySpent != 2 {
		t.Fatalf("short rest ledger: %+v", got)
	}
	long := f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if long.Recharge == nil || long.Recharge.Event != srd521.LongRestCompleted || len(long.Recovered) != 5 || long.Recovered[0] != (srd521.ResourceChange{ID: "sorcery-points", Label: "Sorcery Points", Before: 0, After: 5}) {
		t.Fatalf("long rest: %+v", long)
	}
	if got := f.ledger(); got.SorceryPointsSpent != 0 || got.InnateSorcerySpent != 0 || len(got.SlotsSpent) != 0 {
		t.Fatalf("long rest ledger: %+v", got)
	}
	// The next Long Rest waits 16 hours, so nothing recovers twice.
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}); p.Available || !strings.Contains(p.Reason, "16 hours") {
		t.Fatalf("again: %+v", p)
	}

	w := newResourceTable(t, "wizard", 5, 10)
	w.spend(map[string]any{"slots_spent": []int{4, 3, 2}})
	long = w.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if len(long.Recovered) != 3 || w.ledger().Spellbook == nil || len(w.ledger().Spellbook.Cantrips) != 4 {
		t.Fatalf("wizard long rest: %+v ledger %+v", long, w.ledger())
	}
	if sheet := w.sheet(); sheet.Spellbook == nil || sheet.Spellbook.PreparedMax != 9 || sheet.Spellbook.Pages != 100 || !slices.Contains(sheet.Spellbook.Book, "sleep") {
		t.Fatalf("wizard sheet: %+v", sheet.Spellbook)
	}
}

func TestIntegrationSorceryIncarnatePaysTwoPointsForInnateSorcery(t *testing.T) {
	f := newSorcererTable(t, 7)
	f.spend(map[string]any{"innate_sorcery_spent": 2, "sorcery_points_spent": 5})
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	innate := game.ActionIntent{Kind: combat.EncounterInnateSorcery}

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(innate)
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "Sorcery Incarnate") || len(p.Costs) != 2 || p.Costs[1].ResourceID != "sorcery-points" || p.Costs[1].Amount != 2 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.InnateSorceryReceipt](t, result)
	if receipt.PointsSpent != 2 || receipt.UsesBefore != 0 || receipt.UsesAfter != 0 || !strings.Contains(result.Narrative, "Sorcery Incarnate") {
		t.Fatalf("receipt: %+v %s", receipt, result.Narrative)
	}
	ledger := f.ledger()
	if ledger.SorceryPointsSpent != 7 || ledger.InnateSorcerySpent != 2 || ledger.InnateSorceryUntil == nil || f.encounter().Budget.BonusAction {
		t.Fatalf("saved: %+v %+v", ledger, f.encounter().Budget)
	}
	f.replays(request, result)
	if got := f.ledger(); got.SorceryPointsSpent != 7 {
		t.Fatalf("a replay charged again: %+v", got)
	}

	// One point left, or level 6, refuses; so does nothing left.
	g := newSorcererTable(t, 7)
	g.spend(map[string]any{"innate_sorcery_spent": 2, "sorcery_points_spent": 6})
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	g.refused(innate, "fewer than 2 Sorcery Points")
	h := newSorcererTable(t, 6)
	h.spend(map[string]any{"innate_sorcery_spent": 2})
	h.act(combat.EncounterStart, "", h.target, 18, 1)
	h.refused(innate, "No Innate Sorcery use remains")
}

func TestIntegrationSorcerousRestorationOnAShortRest(t *testing.T) {
	f := newResourceTable(t, "sorcerer", 5, 16)
	f.spend(map[string]any{"sorcery_points_spent": 5})
	restore := game.ActionIntent{Kind: srd521.ShortRest, EntryID: srd521.RestoreEntry(3)}
	if p := f.previewIntent(restore); p.Available || !strings.Contains(p.Reason, "from 1 to 2") {
		t.Fatalf("three points at level 5: %+v", p)
	}
	rest := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest, EntryID: srd521.RestoreEntry(2)})
	if len(rest.Recovered) != 1 || rest.Recovered[0] != (srd521.ResourceChange{ID: "sorcery-points", Label: "Sorcery Points", Before: 0, After: 2}) {
		t.Fatalf("short rest: %+v", rest)
	}
	if got := f.ledger(); got.SorceryPointsSpent != 3 || got.RestorationSpent != 1 {
		t.Fatalf("ledger: %+v", got)
	}
	// Not again before a Long Rest.
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest, EntryID: srd521.RestoreEntry(1)}); p.Available || !strings.Contains(p.Reason, "already used") {
		t.Fatalf("second restoration: %+v", p)
	}
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if got := f.ledger(); got.SorceryPointsSpent != 0 || got.RestorationSpent != 0 {
		t.Fatalf("long rest ledger: %+v", got)
	}
	// No expended points, no restoration.
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest, EntryID: srd521.RestoreEntry(1)}); p.Available {
		t.Fatalf("nothing expended: %+v", p)
	}
}
