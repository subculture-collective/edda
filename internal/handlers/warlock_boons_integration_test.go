//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const (
	boonTome = "pact-of-the-tome:fire-bolt,guidance,light+detect-magic,alarm"
	newBook  = "mending,minor-illusion,message:identify,alarm"
)

// boonCast is a cast by the Warlock.
func boonCast(entry string, slot int) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot}
}

// savedNames are the names on the Warlock's page.
func (f *featureTable) savedNames() []string { return f.ledger().BookNames }

// #1520: One with Shadows casts Invisibility on the Warlock at level 2 without
// a slot, only where the light at its space is ruled Dim Light or Darkness.
func TestIntegrationOneWithShadowsCastsInvisibilityInShadow(t *testing.T) {
	f := newWarlockTable(t, 5, map[string]any{"invocations": []string{srd521.FeatureOneWithShadows}}, "chill-touch")
	entry := srd521.InvisibilitySpell + ":" + srd521.CohortOneShadows
	if got := f.resources(f.sheet()); got["spell-slot-3"] != "2/2" {
		t.Fatalf("sheet: %v", got)
	}
	// No ruling, Bright Light, and the wrong level, spell or slot refuse it.
	f.refused(boonCast(entry, 2), "not ruled")
	f.light("bright")
	f.refused(boonCast(entry, 2), "Bright Light")
	f.light("dim")
	f.refused(boonCast(entry, 3), "level 2 without a slot")
	f.refused(boonCast(srd521.InvisibilitySpell, 3), "One with Shadows casts Invisibility without a slot")
	f.refused(boonCast(srd521.MageArmorSpell+":"+srd521.CohortOneShadows, 1), "not available")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(boonCast(entry, 2))
	if !p.Available || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) || len(p.Targets) != 1 || p.Targets[0].ID != f.actor || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// A preview in the dark is also available; the light changing under it
	// makes the confirmation refresh.
	request := f.request(p, f.actor)
	f.light("bright")
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, request); err == nil {
		t.Fatal("confirmed after the light became Bright")
	}
	f.light("dark")
	p = f.previewIntent(boonCast(entry, 2))
	request = f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	if cast.SlotLevel != 2 || cast.SlotsAfter != cast.SlotsBefore || f.ledger().PactSlotsSpent != 0 || !slices.Contains(cast.SourceIDs, "srd-5.2.1:content/warlock/invocations/one-with-shadows") {
		t.Fatalf("cast: %+v %+v", cast, f.ledger())
	}
	if cast.After == nil || cast.After.Spell != srd521.InvisibilitySpell || !slices.Contains(cast.After.RecipientIDs, f.actor.String()) {
		t.Fatalf("concentration: %+v", cast.After)
	}
	f.replays(request, result)
	if f.ledger().PactSlotsSpent != 0 {
		t.Fatal("a replay spent a slot")
	}
}

// #1542, #1543: Gift of the Depths gives a Swim Speed equal to the Speed and
// casts Water Breathing once without a slot; a Long Rest restores it, a Short
// Rest doesn't.
func TestIntegrationGiftOfTheDepths(t *testing.T) {
	f := newWarlockTable(t, 5, map[string]any{"invocations": []string{srd521.FeatureGiftOfTheDepths}}, "chill-touch")
	sheet := f.sheet()
	if sheet.Speed == nil || sheet.Speed.Value != 30 || sheet.SwimSpeed != 30 || f.resources(sheet)[srd521.FeatureGiftOfTheDepths] != "1/1" {
		t.Fatalf("sheet: speed %+v swim %d %v", sheet.Speed, sheet.SwimSpeed, f.resources(sheet))
	}
	entry := srd521.WaterBreathingSpell + ":" + srd521.CohortDepths
	f.refused(boonCast(entry, 4), "level 3 without a slot")
	f.refused(boonCast(srd521.WaterBreathingSpell, 3), "Gift of the Depths casts Water Breathing without a slot")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(boonCast(entry, 3))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.FeatureGiftOfTheDepths, Amount: 1}) || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{f.actor}
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	if cast.SlotLevel != 3 || cast.SlotsAfter != cast.SlotsBefore || f.ledger().DepthsSpent != 1 || f.ledger().PactSlotsSpent != 0 || !slices.Contains(cast.SourceIDs, "srd-5.2.1:content/warlock/invocations/gift-of-the-depths") {
		t.Fatalf("cast: %+v %+v", cast, f.ledger())
	}
	f.replays(request, result)
	if f.ledger().DepthsSpent != 1 || f.resources(f.sheet())[srd521.FeatureGiftOfTheDepths] != "0/1" {
		t.Fatalf("after the replay: %+v", f.ledger())
	}
	f.refused(boonCast(entry, 3), "since your last Long Rest")
	f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if f.ledger().DepthsSpent != 1 {
		t.Fatal("a Short Rest restored Gift of the Depths")
	}
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if f.ledger().DepthsSpent != 0 || !f.previewIntent(boonCast(entry, 3)).Available {
		t.Fatalf("a Long Rest did not restore it: %+v", f.ledger())
	}
}

// #1537: a Short or Long Rest that finishes conjures a new Book of Shadows.
// The old book disappears with its page; nothing else conjures it, and a bad
// choice refuses the whole rest.
func TestIntegrationBookOfShadowsIsConjuredAsARestFinishes(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{"invocations": []string{boonTome, srd521.FeatureGiftOfTheProtectors}}, "chill-touch", "eldritch-blast")
	f.spend(map[string]any{"book_names": []string{f.actor.String()}})
	short := func(entry string) game.ActionIntent { return game.ActionIntent{Kind: srd521.ShortRest, EntryID: entry} }
	for _, entry := range []string{"+book=mending,minor-illusion:identify,alarm", "+book=mending,minor-illusion,message:identify", "+book=mending,mending,message:identify,alarm", "+book=eldritch-blast,minor-illusion,message:identify,alarm", "+book=mending,minor-illusion,message:identify,magic-missile", "+book=mending", "+book="} {
		f.refused(short(entry), "")
	}
	f.refused(game.ActionIntent{Kind: srd521.WarlockBookAction, EntryID: "conjure/mending"}, "Choose a character")
	f.refused(game.ActionIntent{Kind: srd521.WarlockBookAction, EntryID: "write/" + f.actor.String() + "+book=" + newBook}, "")
	if f.savedNames() == nil || f.ledger().Invocations[0] != boonTome {
		t.Fatal("a refused rest changed the book")
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(short("+book=" + newBook))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "every name on it is gone") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	terminal, err := f.engine().PreviewRest(engine.WithActor(context.Background(), f.actor), f.campaign, srd521.ShortRest+"+book="+newBook)
	if err != nil || terminal == nil || !terminal.Available || terminal.Intent.EntryID != p.Intent.EntryID || terminal.ExpectedRevision != p.ExpectedRevision || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("terminal preview: %+v, %v", terminal, err)
	}

	// Casting from the old book works until the rest.
	if s := spellOf(f.sheet(), "fire-bolt"); s == nil || !s.Prepared {
		t.Fatalf("the first book's spell: %+v", s)
	}
	// Detect Magic is prepared by the old book, not the Warlock's ordinary
	// spell list. The normal Ritual path costs time without a Pact slot.
	ritualEntry := srd521.DetectMagicID + ":" + srd521.CohortRitual
	f.refused(boonCast(ritualEntry, 1), "spends no slot")
	ritual := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(ritualEntry, 0), f.actor)))
	if ritual.TimeAfter-ritual.TimeBefore != 606 || ritual.SlotsAfter != ritual.SlotsBefore || f.ledger().PactSlotsSpent != 0 {
		t.Fatalf("book Ritual: %+v", ritual)
	}

	rest := f.restOnce(short("+book=" + newBook))
	if rest.Book == nil || rest.Book.NamesCleared != 1 || !slices.Equal(rest.Book.Before, []string{"fire-bolt", "guidance", "light", "detect-magic", "alarm"}) || !strings.Contains(rest.Reason, "Book of Shadows") {
		t.Fatalf("rest: %+v", rest)
	}
	got := f.ledger()
	if got.Invocations[0] != "pact-of-the-tome:mending,minor-illusion,message+identify,alarm" || got.BookNames != nil || got.BookGone != 0 {
		t.Fatalf("ledger: %+v", got)
	}
	sheet := f.sheet()
	if s := spellOf(sheet, "fire-bolt"); s != nil {
		t.Fatalf("the old book's spell is still prepared: %+v", s)
	}
	if s := spellOf(sheet, "mending"); s == nil || !s.Prepared {
		t.Fatalf("the new book's spell: %+v", s)
	}
	// A Long Rest conjures too, and keeps the book when it names none.
	long := f.restOnce(game.ActionIntent{Kind: srd521.LongRest, EntryID: "+book=" + newBook})
	if long.Book == nil || !slices.Equal(long.Book.After, []string{"mending", "minor-illusion", "message", "identify", "alarm"}) || long.Recharge == nil || long.Recharge.Event != srd521.LongRestCompleted {
		t.Fatalf("long rest: %+v", long)
	}
}

// spellOf is a spell on the sheet.
func spellOf(sheet *srd521.CharacterSheet, id string) *srd521.Spell {
	if sheet.Spellcasting == nil {
		return nil
	}
	for i := range sheet.Spellcasting.Spells {
		if sheet.Spellcasting.Spells[i].ID == id {
			return &sheet.Spellcasting.Spells[i]
		}
	}
	return nil
}

// #1544: with the Warlock's permission a name is written on the page, up to
// the Charisma modifier (3 at Charisma 16); a character the owner doesn't own
// and a fourth name are refused, and erasing takes the name off the page.
func TestIntegrationGiftOfTheProtectorsPage(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{"invocations": []string{boonTome, srd521.FeatureGiftOfTheProtectors}}, "chill-touch")
	if !slices.ContainsFunc(f.sheet().Capabilities, func(c srd521.Capability) bool {
		return c.ID == srd521.FeatureGiftOfTheProtectors && strings.Contains(c.Label, "up to 3 names") && c.Playable
	}) {
		t.Fatal("no Gift of the Protectors row")
	}
	friend, second, third := f.friend("Ally", "{}"), f.friend("Second", "{}"), f.friend("Third", "{}")
	write := func(id uuid.UUID) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.WarlockBookAction, EntryID: "write/" + id.String()}
	}
	erase := func(id uuid.UUID) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.WarlockBookAction, EntryID: "erase/" + id.String()}
	}
	f.refused(write(uuid.New()), "characters you own")
	f.refused(erase(friend), "not on the page")
	f.refused(game.ActionIntent{Kind: srd521.WarlockBookAction, EntryID: "write/" + friend.String(), SlotLevel: 1}, "")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(write(friend))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "0 of 3 names") {
		t.Fatalf("preview: %+v", p)
	}
	terminal, err := f.engine().PreviewCreationChoice(engine.WithActor(context.Background(), f.actor), f.campaign, "protectors/"+write(friend).EntryID)
	if err != nil || terminal == nil || !terminal.Available || terminal.Intent.Kind != p.Intent.Kind || terminal.Intent.EntryID != p.Intent.EntryID || terminal.Intent.ActorID != p.Intent.ActorID || terminal.ExpectedRevision != p.ExpectedRevision || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("terminal preview differs from HTTP: %+v, %v", terminal, err)
	}
	p = terminal

	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	page := receiptAs[srd521.BookPageReceipt](t, result)
	if page.Action != "write" || !slices.Equal(page.Names, []string{friend.String()}) || page.Capacity != 3 || !slices.Equal(f.savedNames(), []string{friend.String()}) {
		t.Fatalf("page: %+v %v", page, f.savedNames())
	}
	f.replays(request, result)
	if len(f.savedNames()) != 1 {
		t.Fatalf("a replay wrote again: %v", f.savedNames())
	}
	f.refused(write(friend), "already on the page")
	f.confirmPage(write(f.actor))
	f.confirmPage(write(second))
	f.refused(write(third), "is full")
	// Erasing takes one name; the others stay.
	erased := f.confirmPage(erase(friend))
	if erased.Action != "erase" || len(erased.Names) != 2 || slices.Contains(f.savedNames(), friend.String()) || !slices.Contains(f.savedNames(), second.String()) {
		t.Fatalf("erase: %+v %v", erased, f.savedNames())
	}
	// Without the invocation, or in an encounter, nothing is written.
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(write(third), "outside an encounter")
	plain := newWarlockTable(t, 9, map[string]any{"invocations": []string{boonTome}}, "chill-touch")
	plain.refused(write(plain.actor), "Gift of the Protectors needs")
}

// confirmPage confirms one page entry and returns its receipt.
func (f *featureTable) confirmPage(intent game.ActionIntent) srd521.BookPageReceipt {
	f.t.Helper()
	result := f.roll(f.request(f.previewIntent(intent), uuid.Nil))
	return receiptAs[srd521.BookPageReceipt](f.t, result)
}

// #1545: a named creature that drops to 0 Hit Points without dying outright
// drops to 1 instead, once until the Warlock's Long Rest. An unnamed creature,
// Temporary Hit Points and a second drop get nothing.
func TestIntegrationGiftOfTheProtectorsRescuesANamedCreature(t *testing.T) {
	table := func(names ...string) *featureTable {
		f := newWarlockTable(t, 9, map[string]any{"invocations": []string{boonTome, srd521.FeatureGiftOfTheProtectors}}, "chill-touch")
		f.spend(map[string]any{"book_names": names})
		f.wolfFoe()
		f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		return f
	}
	// The Warlock's name is not on the page: the wolf's bite (6 + 2) drops it.
	f := table(uuid.NewString())
	f.exec(`UPDATE player_characters SET hp=2 WHERE id=$1`, f.actor)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6, 10)
	if f.hp() != 0 || f.ledger().ProtectorsSpent != 0 {
		t.Fatalf("an unnamed creature: hp %d %+v", f.hp(), f.ledger())
	}

	// Named: Temporary Hit Points take the bite first, so nothing is used.
	f = table()
	f.spend(map[string]any{"book_names": []string{f.actor.String()}})
	f.exec(`UPDATE player_characters SET hp=2,stats=jsonb_set(stats,'{srd521_temp_hp}',$2::jsonb) WHERE id=$1`, f.actor, `{"amount":20,"source":"`+srd521.SourceID(srd521.FalseLifeSpell)+`","granted_at":0}`)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	if f.hp() != 2 || f.ledger().ProtectorsSpent != 0 {
		t.Fatalf("Temporary Hit Points: hp %d %+v", f.hp(), f.ledger())
	}
	f.exec(`UPDATE player_characters SET hp=2,stats=stats-'srd521_temp_hp' WHERE id=$1`, f.actor)

	// The drop is replaced with 1 Hit Point, atomically with the use.
	end := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	// The temporary-Hit-Point bite left the Warlock Prone, so the wolf rolls two d20s.
	f.rollsBack(end, []int{15, 15, 6}, actionStages...)
	end, result := f.races(end, 15, 15, 6)
	if f.hp() != 1 || f.ledger().ProtectorsSpent != 1 || !strings.Contains(result.Narrative, "Gift of the Protectors") || f.playerActor().Unconscious {
		t.Fatalf("rescue: hp %d %+v %s", f.hp(), f.ledger(), result.Narrative)
	}
	f.replays(end, result)
	if f.hp() != 1 || f.ledger().ProtectorsSpent != 1 {
		t.Fatalf("a replay: hp %d %+v", f.hp(), f.ledger())
	}
	// No creature benefits again before a Long Rest: the next drop stands.
	f.exec(`UPDATE player_characters SET hp=2 WHERE id=$1`, f.actor)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 15, 6, 10)
	if f.hp() != 0 || !f.playerActor().Unconscious {
		t.Fatalf("a second drop: hp %d", f.hp())
	}
}

// #1537: the Book of Shadows disappears when its Warlock dies, with the names
// on its page, and prepares nothing until another is conjured as a rest ends.
func TestIntegrationBookOfShadowsDisappearsAtDeath(t *testing.T) {
	f := newWarlockTable(t, 9, map[string]any{"invocations": []string{boonTome, srd521.FeatureGiftOfTheProtectors}}, "chill-touch")
	f.spend(map[string]any{"book_names": []string{uuid.NewString()}})
	f.wolfFoe()
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.exec(`UPDATE player_characters SET hp=2 WHERE id=$1`, f.actor)
	// The bite drops the Warlock; its first Death Saving Throw is a 1: two
	// failures. The wolf's next bite on the dying Warlock is a Critical Hit.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6, 1)
	if got := f.ledger(); f.hp() != 0 || got.BookGone != 0 || len(got.BookNames) != 1 {
		t.Fatalf("while dying: hp %d %+v", f.hp(), got)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 15, 6, 6)
	got := f.ledger()
	var dead bool
	f.must(testPool.QueryRow(t.Context(), `SELECT COALESCE((stats->'srd521_death_saves'->>'dead')::boolean,false) FROM player_characters WHERE id=$1`, f.actor).Scan(&dead))
	if !dead || got.BookGone != 1 || got.BookNames != nil || len(got.Invocations) != 2 {
		t.Fatalf("after death: dead %t %+v", dead, got)
	}
}
