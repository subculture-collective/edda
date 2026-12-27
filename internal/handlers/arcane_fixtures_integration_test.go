//go:build integration

package handlers_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// newSorcererTable is a Sorcerer of level facing the spatial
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
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// Preview rolls and writes nothing, and names the cost and the minute.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(innate)
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "2 of 2 remain") || !strings.Contains(options, "1 minute") || len(p.Costs) != 2 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, intent := range []game.ActionIntent{{Kind: combat.EncounterInnateSorcery, Ability: "strength"}, {Kind: combat.EncounterInnateSorcery, Skill: "arcana"}, {Kind: combat.EncounterInnateSorcery, EntryID: "x"}} {
		f.refused(intent, "a Sorcerer")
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
	wizard.refused(game.ActionIntent{Kind: combat.EncounterInnateSorcery}, "a Sorcerer")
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

func newDragonTable(t *testing.T, level int) *featureTable {
	t.Helper()
	f := newSorcererTable(t, level)
	f.spend(map[string]any{"subclass": srd521.DraconicSorcery})
	return f
}

func TestIntegrationDragonWingsManifestDismissAndRestore(t *testing.T) {
	f := newDragonTable(t, 14)
	wings := game.ActionIntent{Kind: combat.EncounterDragonWings}
	dismiss := game.ActionIntent{Kind: combat.EncounterDragonWings, EntryID: srd521.DragonWingsDismissEntry}
	restore := game.ActionIntent{Kind: combat.EncounterDragonWings, EntryID: srd521.DragonWingsRestoreEntry}
	if got := f.resources(f.sheet()); got["dragon-wings"] != "1/1" {
		t.Fatalf("sheet: %v", got)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	before := f.encounter()
	if before.Budget.Movement != 30 {
		t.Fatalf("walking movement %d", before.Budget.Movement)
	}

	// Nothing to dismiss or restore yet; the preview writes nothing.
	f.refused(dismiss, "no manifested Dragon Wings")
	f.refused(restore, "not spent")
	snapshot := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(wings)
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "60-foot Fly Speed for 1 hour") || len(p.Costs) != 2 || p.Costs[0].ResourceID != "bonus-action" || campaignSnapshot(t, f.campaign) != snapshot {
		t.Fatalf("preview: %+v", p)
	}
	for _, intent := range []game.ActionIntent{{Kind: combat.EncounterDragonWings, Ability: "strength"}, {Kind: combat.EncounterDragonWings, EntryID: "fly"}, {Kind: combat.EncounterDragonWings, SlotLevel: 1}} {
		if p := f.previewIntent(intent); p.Available {
			t.Fatalf("%+v was offered", intent)
		}
	}

	now := f.clock()
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.DragonWingsReceipt](t, result)
	if receipt.StartedAt != now || receipt.EndsAt != now+3600 || receipt.FlySpeedFeet != 60 {
		t.Fatalf("receipt: %+v", receipt)
	}
	ledger := f.ledger()
	e := f.encounter()
	if ledger.DragonWingsSpent != 1 || ledger.DragonWingsUntil == nil || *ledger.DragonWingsUntil != now+3600 || e.Budget.BonusAction || e.Budget.Movement != 60 || e.Active().Speed != 60 {
		t.Fatalf("saved: %+v %+v speed %d", ledger, e.Budget, e.Active().Speed)
	}
	if !strings.Contains(result.Narrative, "60-foot Fly Speed") || f.number(`SELECT (stats->'custom'->>'keep')::int FROM player_characters WHERE id=$1`, f.actor) != 7 {
		t.Fatalf("narrative: %s", result.Narrative)
	}
	sheet := f.sheet()
	if f.resources(sheet)["dragon-wings"] != "0/1" || !slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == "dragon-wings-active" }) {
		t.Fatalf("sheet: %+v", sheet.Capabilities)
	}
	f.replays(request, result)

	// Manifested wings cannot be manifested again, and the Bonus Action is spent.
	f.refused(wings, "already manifested")
	// Movement reads the Fly Speed: a 60-foot move is possible, and it persists on the next turn.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if got := f.encounter(); got.Budget.Movement != 60 || got.Active().Speed != 60 {
		t.Fatalf("next turn: %+v speed %d", got.Budget, got.Active().Speed)
	}

	// Dismissing takes no action, ends the Fly Speed and keeps the use spent.
	snapshot = campaignSnapshot(t, f.campaign)
	d := f.previewIntent(dismiss)
	if !d.Available || len(d.Costs) != 0 || campaignSnapshot(t, f.campaign) != snapshot {
		t.Fatalf("dismiss preview: %+v", d)
	}
	dismissRequest := f.request(d, uuid.Nil)
	f.rollsBack(dismissRequest, nil, actionStages...)
	dismissRequest, dismissed := f.races(dismissRequest)
	if got := receiptAs[srd521.DragonWingsReceipt](t, dismissed); got.EndsAt != 0 {
		t.Fatalf("dismiss receipt: %+v", got)
	}
	ledger, e = f.ledger(), f.encounter()
	if ledger.DragonWingsUntil != nil || ledger.DragonWingsSpent != 1 || !e.Budget.BonusAction || !e.Budget.Action || e.Budget.Movement != 30 || e.Active().Speed != 0 {
		t.Fatalf("after dismiss: %+v %+v speed %d", ledger, e.Budget, e.Active().Speed)
	}
	f.replays(dismissRequest, dismissed)
	f.refused(dismiss, "no manifested Dragon Wings")
	f.refused(wings, "No Dragon Wings use remains")

	// Restoring costs 3 Sorcery Points and no action; 2 do not restore.
	f.spend(map[string]any{"sorcery_points_spent": 12})
	f.refused(restore, "costs 3 Sorcery Points")
	f.spend(map[string]any{"sorcery_points_spent": 5})
	r := f.previewIntent(restore)
	if !r.Available || len(r.Costs) != 1 || r.Costs[0].ResourceID != "sorcery-points" || r.Costs[0].Amount != 3 {
		t.Fatalf("restore preview: %+v", r)
	}
	restoreRequest := f.request(r, uuid.Nil)
	f.rollsBack(restoreRequest, nil, actionStages...)
	restoreRequest, restored := f.races(restoreRequest)
	if got := receiptAs[srd521.DragonWingsReceipt](t, restored); got.PointsSpent != 3 {
		t.Fatalf("restore receipt: %+v", got)
	}
	ledger, e = f.ledger(), f.encounter()
	if ledger.DragonWingsSpent != 0 || ledger.SorceryPointsSpent != 8 || !e.Budget.BonusAction || !e.Budget.Action {
		t.Fatalf("after restore: %+v %+v", ledger, e.Budget)
	}
	f.replays(restoreRequest, restored)
	if got := f.ledger(); got.SorceryPointsSpent != 8 {
		t.Fatalf("a replay charged again: %+v", got)
	}
	// The restored use is not manifested wings: a Bonus Action manifests them.
	f.refused(restore, "not spent")
	if p := f.previewIntent(wings); !p.Available {
		t.Fatalf("manifest after restore: %+v", p)
	}
}

func TestIntegrationDragonWingsRefusals(t *testing.T) {
	for name, f := range map[string]*featureTable{
		"level 13":    newDragonTable(t, 13),
		"no subclass": newSorcererTable(t, 14),
	} {
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		f.refused(game.ActionIntent{Kind: combat.EncounterDragonWings}, "Draconic Sorcery Sorcerer of level 14")
		_ = name
	}
	w := newResourceTable(t, "wizard", 14, 10)
	w.openFoe()
	w.act(combat.EncounterStart, "", w.target, 18, 1)
	w.refused(game.ActionIntent{Kind: combat.EncounterDragonWings}, "Draconic Sorcery Sorcerer of level 14")

	// The Bonus Action is spent: no manifestation, but dismissing takes none.
	f := newDragonTable(t, 14)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterInnateSorcery, "", uuid.Nil)
	f.refused(game.ActionIntent{Kind: combat.EncounterDragonWings}, "Bonus Action")

	// Wings still manifested when an encounter starts give its Fly Speed.
	g := newDragonTable(t, 14)
	g.spend(map[string]any{"dragon_wings_spent": 1, "dragon_wings_until": g.clock() + 600})
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	if e := g.encounter(); e.Budget.Movement != 60 || e.Active().Speed != 60 {
		t.Fatalf("encounter speed: %+v %d", e.Budget, e.Active().Speed)
	}
	// Expired wings do not.
	h := newDragonTable(t, 14)
	h.spend(map[string]any{"dragon_wings_spent": 1, "dragon_wings_until": h.clock() - 1})
	h.act(combat.EncounterStart, "", h.target, 18, 1)
	if e := h.encounter(); e.Budget.Movement != 30 {
		t.Fatalf("expired wings: %+v", e.Budget)
	}
}

func TestIntegrationWizardChangesSpellsAsALongRestFinishes(t *testing.T) {
	w := newResourceTable(t, "wizard", 1, 10)
	// The table's book holds three spells and prepares two: swap to the other two.
	rest := func(entry string) game.ActionIntent { return game.ActionIntent{Kind: srd521.LongRest, EntryID: entry} }
	swap := srd521.LongRestEntry("", srd521.LongRestChoices{Prepare: []string{"shield", "sleep"}, Drop: "acid-splash", Add: "fire-bolt"})
	for reason, entry := range map[string]string{
		"a spell outside the book": srd521.LongRestEntry("", srd521.LongRestChoices{Prepare: []string{"shield", "fireball"}}),
		"a cantrip off the list":   srd521.LongRestEntry("", srd521.LongRestChoices{Drop: "acid-splash", Add: "aid"}),
		"a stopped rest":           "stopped-after-3+prepare=shield",
		"a bad spelling":           "+prepare=shield,,sleep",
	} {
		if p := w.previewIntent(rest(entry)); p.Available {
			t.Fatalf("%s was offered: %+v", reason, p)
		}
	}
	before := campaignSnapshot(t, w.campaign)
	p := w.previewIntent(rest(swap))
	if !p.Available || campaignSnapshot(t, w.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	if book := w.ledger().Spellbook; !slices.Equal(book.Prepared, []string{"magic-missile", "shield"}) || book.Cantrips[0] != "acid-splash" {
		t.Fatalf("the preview changed the book: %+v", book)
	}
	long := w.restOnce(rest(swap))
	if long.Recharge == nil || long.Recharge.Event != srd521.LongRestCompleted || !strings.Contains(long.Reason, "Prepared spells changed") {
		t.Fatalf("long rest: %+v", long)
	}
	book := w.ledger().Spellbook
	if !slices.Equal(book.Prepared, []string{"shield", "sleep"}) || !slices.Contains(book.Cantrips, "fire-bolt") || slices.Contains(book.Cantrips, "acid-splash") || len(book.Cantrips) != 3 {
		t.Fatalf("book: %+v", book)
	}
	if sheet := w.sheet(); sheet.Spellbook == nil || !slices.Equal(sheet.Spellbook.Prepared, []string{"shield", "sleep"}) {
		t.Fatalf("sheet: %+v", sheet.Spellbook)
	}
	// A Short Rest changes nothing about spells, and the plain rest still works.
	if p := w.previewIntent(game.ActionIntent{Kind: srd521.ShortRest, EntryID: "+prepare=shield"}); p.Available {
		t.Fatalf("short rest: %+v", p)
	}
}

func TestIntegrationWizardMemorizesASpellOnAShortRest(t *testing.T) {
	// Level 4 has no Memorize Spell.
	low := newResourceTable(t, "wizard", 4, 10)
	swap := srd521.ShortRestMemorizeEntry("", srd521.MemorizeSwap{Old: "shield", New: "sleep"})
	short := func(entry string) game.ActionIntent { return game.ActionIntent{Kind: srd521.ShortRest, EntryID: entry} }
	if p := low.previewIntent(short(swap)); p.Available || !strings.Contains(p.Reason, "level 5") {
		t.Fatalf("level 4: %+v", p)
	}

	w := newResourceTable(t, "wizard", 5, 10)
	// The table's book holds magic-missile, shield and sleep and prepares the first two.
	for reason, entry := range map[string]string{
		"a cantrip replaced":    srd521.ShortRestMemorizeEntry("", srd521.MemorizeSwap{Old: "acid-splash", New: "sleep"}),
		"a cantrip memorized":   srd521.ShortRestMemorizeEntry("", srd521.MemorizeSwap{Old: "shield", New: "acid-splash"}),
		"a spell outside":       srd521.ShortRestMemorizeEntry("", srd521.MemorizeSwap{Old: "shield", New: "fireball"}),
		"an unprepared spell":   srd521.ShortRestMemorizeEntry("", srd521.MemorizeSwap{Old: "sleep", New: "shield"}),
		"two swaps":             "+memorize=shield>sleep+memorize=magic-missile>sleep",
		"a swap list":           "+memorize=shield>sleep,magic-missile>sleep",
		"a Long Rest grammar":   "+prepare=shield,sleep",
		"an empty side":         "+memorize=shield>",
		"memorize with no step": "memorize=shield>sleep",
	} {
		if p := w.previewIntent(short(entry)); p.Available {
			t.Fatalf("%s was offered: %+v", reason, p)
		}
	}
	before := campaignSnapshot(t, w.campaign)
	p := w.previewIntent(short(swap))
	if !p.Available || campaignSnapshot(t, w.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "Memorize Spell") {
		t.Fatalf("preview: %+v", p)
	}
	if book := w.ledger().Spellbook; !slices.Equal(book.Prepared, []string{"magic-missile", "shield"}) {
		t.Fatalf("the preview changed the book: %+v", book)
	}
	rest := w.restOnce(short(swap))
	if rest.Recharge == nil || rest.Recharge.Event != srd521.RestCompleted || !strings.Contains(rest.Reason, "Memorized sleep in place of shield") {
		t.Fatalf("short rest: %+v", rest)
	}
	book := w.ledger().Spellbook
	if !slices.Equal(book.Prepared, []string{"magic-missile", "sleep"}) || !slices.Equal(book.Book, []string{"magic-missile", "shield", "sleep"}) {
		t.Fatalf("book: %+v", book)
	}
	if sheet := w.sheet(); sheet.Spellbook == nil || !slices.Equal(sheet.Spellbook.Prepared, []string{"magic-missile", "sleep"}) {
		t.Fatalf("sheet: %+v", sheet.Spellbook)
	}
	// A plain Short Rest still works and swaps nothing.
	w.restOnce(short(""))
	if book := w.ledger().Spellbook; !slices.Equal(book.Prepared, []string{"magic-missile", "sleep"}) {
		t.Fatalf("plain rest changed the book: %+v", book)
	}
}

func TestIntegrationWizardArcaneRecovery(t *testing.T) {
	w := newResourceTable(t, "wizard", 5, 10)
	w.spend(map[string]any{"slots_spent": []int{4, 3, 2}})
	rest := func(entry string) game.ActionIntent { return game.ActionIntent{Kind: srd521.ShortRest, EntryID: entry} }
	for _, invalid := range []string{"+arcane-recovery=2,2", "+arcane-recovery=6", "+arcane-recovery=2,1", "+arcane-recovery=", "+arcane-recovery=1,1,1,1"} {
		before := campaignSnapshot(t, w.campaign)
		if p := w.previewIntent(rest(invalid)); p.Available || before != campaignSnapshot(t, w.campaign) {
			t.Fatalf("invalid %s: %+v", invalid, p)
		}
	}
	// Studying the book is chosen explicitly; an ordinary rest recovers nothing.
	plain := w.restOnce(rest(""))
	if len(plain.Recovered) != 0 || w.ledger().ArcaneRecoverySpent != 0 {
		t.Fatalf("plain rest: %+v", plain)
	}
	if got := w.resources(w.sheet()); got["arcane-recovery"] != "1/1" {
		t.Fatalf("before: %v", got)
	}
	p := w.previewIntent(rest("+arcane-recovery=1,2"))
	terminal, err := w.engine().PreviewRest(engine.WithActor(context.Background(), w.actor), w.campaign, srd521.ShortRest+"+arcane-recovery=1,2")
	if err != nil || !terminal.Available || !reflect.DeepEqual(terminal.Intent, p.Intent) || terminal.ExpectedRevision != p.ExpectedRevision || !slices.Equal(terminal.Options, p.Options) {
		t.Fatalf("trusted terminal preview: %+v %v; browser preview: %+v", terminal, err, p)
	}
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "study your spellbook") {
		t.Fatalf("preview: %+v", p)
	}
	done := w.restOnce(rest("+arcane-recovery=1,2"))
	if !slices.Equal(w.ledger().SlotsSpent, []int{3, 2, 2}) || w.ledger().ArcaneRecoverySpent != 1 || len(done.Recovered) != 2 || !slices.Contains(done.SourceIDs, "srd-5.2.1:content/wizard/arcane-recovery") {
		t.Fatalf("recovery: %+v ledger: %+v", done, w.ledger())
	}
	w.refused(rest("+arcane-recovery=1"), "already recovered")
	if got := w.resources(w.sheet()); got["arcane-recovery"] != "0/1" {
		t.Fatalf("after: %v", got)
	}
	w.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if w.ledger().ArcaneRecoverySpent != 0 || len(w.ledger().SlotsSpent) != 0 {
		t.Fatalf("long rest: %+v", w.ledger())
	}
	w.refused(rest("+arcane-recovery=1"), "Only 0")
	w.spend(map[string]any{"slots_spent": []int{1}})
	w.restOnce(rest("+arcane-recovery=1"))
	other := newResourceTable(t, "sorcerer", 5, 16)
	other.spend(map[string]any{"slots_spent": []int{1}})
	other.refused(rest("+arcane-recovery=1"), "needs a Wizard")
}

// Ritual Adept: a Wizard casts a book spell with the Ritual tag as a Ritual
// without preparing it, reading from the book. The spell takes 10 minutes more
// and no slot, and can't be cast the ordinary way.
func TestIntegrationWizardRitualFromTheBook(t *testing.T) {
	f := newResourceTable(t, "wizard", 5, 10)
	f.spend(map[string]any{"spellbook": map[string]any{"cantrips": []string{"acid-splash", "fire-bolt", "light", "mage-hand"}, "book": []string{"magic-missile", "shield", srd521.DetectMagicID}, "prepared": []string{"magic-missile", "shield"}}})
	f.entitleCasting([]string{}, nil)
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DetectMagicID, SlotLevel: 1}, "prepare")
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: "identify:" + srd521.CohortRitual}, "not available to this caster")
	clock := f.clock()
	request := f.request(f.cast(srd521.DetectMagicID+":"+srd521.CohortRitual, 0), f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	ritual := receiptAs[srd521.CohortCastReceipt](t, result)
	if ritual.SlotLevel != 0 || ritual.TimeAfter != clock+606 || len(f.ledger().SlotsSpent) != 0 || f.sheet().Concentration == nil || slices.Contains(f.ledger().Spellbook.Prepared, srd521.DetectMagicID) {
		t.Fatalf("ritual: %+v %+v", ritual, f.ledger())
	}
	f.replays(request, result)
}

// Spell Mastery: as a Long Rest finishes, a level 18 Wizard replaces one of the
// two spells with a book spell of the same level and an Action casting time.
func TestIntegrationWizardReplacesASpellMasterySpell(t *testing.T) {
	f := newResourceTable(t, "wizard", 18, 10)
	f.spend(map[string]any{"spellbook": map[string]any{"cantrips": []string{"acid-splash", "fire-bolt", "light", "mage-hand", "ray-of-frost"}, "book": []string{"magic-missile", "shield", "sleep", "burning-hands", "web", "misty-step", "shatter"}, "prepared": []string{"magic-missile", "shield"}, "mastery": []string{"burning-hands", "shatter"}}})
	rest := func(drop, add string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.LongRest, EntryID: srd521.LongRestEntry("", srd521.LongRestChoices{MasteryDrop: drop, MasteryAdd: add})}
	}
	for what, intent := range map[string]game.ActionIntent{
		"another level":      rest("burning-hands", "web"),
		"not in the book":    rest("burning-hands", "thunderwave"),
		"a Reaction":         rest("burning-hands", "shield"),
		"a Bonus Action":     rest("shatter", "misty-step"),
		"not mastered":       rest("sleep", "burning-hands"),
		"the same two again": rest("burning-hands", "burning-hands"),
	} {
		if p := f.previewIntent(intent); p.Available {
			t.Fatalf("%s: %+v", what, p)
		}
	}
	done := f.restOnce(rest("burning-hands", "sleep"))
	if !slices.Equal(f.ledger().Spellbook.Mastery, []string{"sleep", "shatter"}) || !slices.Equal(f.sheet().Spellbook.Mastery, []string{"sleep", "shatter"}) || done.Recharge == nil {
		t.Fatalf("mastery %v; %+v", f.ledger().Spellbook.Mastery, done)
	}
}
