//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// intervened duplicates a spell with a Wish that Divine Intervention casts.
func intervened(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, ItemID: game.InterventionSource}
}

// intervention is what the caster has spent of Divine Intervention, and the Long Rests
// until it comes back.
func (s sceneTable) intervention() (spent, rests int) {
	s.t.Helper()
	const field = `SELECT COALESCE((stats#>>ARRAY['srd521','features',$2])::int,0) FROM player_characters WHERE id=$1`
	return s.number(field, s.actor, "divine_intervention_spent"), s.number(field, s.actor, "intervention_rests")
}

// rested finishes a Long Rest a day after the last one.
func (s sceneTable) rested() {
	s.t.Helper()
	s.passes(day)
	s.featureTable.act(srd521.LongRest, "", uuid.Nil)
}

// A level 20 Cleric casts Wish with Divine Intervention, which then comes back only after
// 2d4 Long Rests, however long the stress lasts (#577).
func TestIntegrationGreaterDivineIntervention(t *testing.T) {
	s := travelTable(t, "cleric", srd521.HoldPersonSpell)
	slots := s.resources()
	p := s.previewIntent(castIntent(wishFire, 0))
	if !p.Available || !containsCost(p.Costs, srd521.ResourceDivineIntervention, 1) || !containsCost(p.Costs, "magic-action", 1) || len(p.Costs) != 2 || p.Intent.ItemID != game.InterventionSource {
		t.Fatalf("%s %+v, item %s", p.Reason, p.Costs, p.Intent.ItemID)
	}
	has(t, strings.Join(p.Options, " "), "Cast Wish with Divine Intervention: no spell slot. It spends Divine Intervention, which comes back after 2d4 Long Rests.", "33 percent chance")
	if !s.lists(wishFire) {
		t.Fatal("the sheet doesn't list it")
	}
	request := s.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{s.actor}
	// The lock's 2d4, and then the stress: 2d4 days of Strength 3 and the d100.
	result := s.roll(request, 1, 2, 3, 4, 50)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if spent, rests := s.intervention(); spent != 1 || rests != 3 || r.Intervention == nil || r.Intervention.Rests != 3 || s.stress() == nil || s.slotsSpent(9) != 0 {
		t.Fatalf("%d spent, %d rests, %+v, stress %+v", spent, rests, r.Intervention, s.stress())
	}
	has(t, r.Reason, "Divine Intervention comes back after 2d4 (1, 2) = 3 Long Rests.")
	if s.resources() == slots || !strings.Contains(s.resources(), "back after 3 more Long Rests") {
		t.Fatal(s.resources())
	}
	// A day of rest helps this caster too.
	if !s.lists(wishRest) {
		t.Fatal("no day of rest")
	}
	has(t, s.follow(wishRest), "2 days are off the time that your Strength stays lowered.")
	// Both uses of the feature are gone until then.
	const locked = "You cast Wish with Divine Intervention. It comes back after 3 more Long Rests."
	s.refused(castIntent(wishFire, 0), locked)
	s.refused(intervened(srd521.FireballSpell), locked)
	s.refused(castIntent("mass-healing-word:"+srd521.CohortIntervention, 3), locked)
	for left := 2; left > 0; left-- {
		s.rested()
		if spent, rests := s.intervention(); spent != 1 || rests != left {
			t.Fatalf("%d spent, %d rests, want %d", spent, rests, left)
		}
	}
	s.refused(castIntent(wishFire, 0), "since your last Long Rest")
	s.rested()
	if spent, rests := s.intervention(); spent != 0 || rests != 0 {
		t.Fatalf("%d spent, %d rests", spent, rests)
	}

	// Its first use comes back after one, and shuts out Wish until then.
	s.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, s.actor)
	heal := s.request(s.previewIntent(castIntent("mass-healing-word:"+srd521.CohortIntervention, 3)), uuid.Nil)
	heal.TargetIDs = []uuid.UUID{s.actor}
	s.confirm(heal, 1)
	if spent, rests := s.intervention(); spent != 1 || rests != 0 {
		t.Fatalf("%d spent, %d rests", spent, rests)
	}
	s.refused(castIntent(wishFire, 0), "You have used Divine Intervention since your last Long Rest.")
	s.refused(intervened(srd521.FireballSpell), "You have used Divine Intervention since your last Long Rest.")
}

// The Wish duplicates any spell with the Cleric's own values, and strains nobody.
func TestIntegrationInterventionDuplicatesSpells(t *testing.T) {
	s := travelTable(t, "cleric")
	s.meets("Rex")
	again := func() {
		s.exec(`UPDATE player_characters SET stats=stats#-'{srd521,features,divine_intervention_spent}'#-'{srd521,features,intervention_rests}' WHERE id=$1`, s.actor)
	}
	p := s.previewIntent(intervened(srd521.StoneskinSpell))
	if !p.Available || !containsCost(p.Costs, srd521.ResourceDivineIntervention, 1) || len(p.Costs) != 2 {
		t.Fatalf("%s %+v", p.Reason, p.Costs)
	}
	has(t, strings.Join(p.Options, " "), "Wish duplicates Stoneskin at level 4.", "It causes no stress. It spends Divine Intervention, which comes back after 2d4 Long Rests.")
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, s.actor), 4, 4))
	if _, rests := s.intervention(); !r.Wished() || rests != 8 || s.stress() != nil || s.concentrationOf() == nil {
		t.Fatalf("%d rests, %+v", rests, r)
	}
	s.does(srd521.EndConcentration)

	// Bless and Light have castings of their own.
	again()
	p = s.previewIntent(intervened(srd521.BlessSpell))
	request := s.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{s.actor}
	has(t, s.roll(request, 1, 1).Narrative, "comes back after 2d4 (1, 1) = 2 Long Rests")
	if c := s.concentrationOf(); c == nil || c.Spell != srd521.BlessSpell {
		t.Fatalf("%+v", c)
	}
	if spent, rests := s.intervention(); spent != 1 || rests != 2 || s.slotsSpent(1) != 0 {
		t.Fatalf("%d spent, %d rests, %d slots", spent, rests, s.slotsSpent(1))
	}
	again()
	torch := s.item("Torch", `{"srd521_id":"torch"}`, false)
	s.roll(s.request(s.previewIntent(intervened(srd521.LightSpell+":blue")), torch), 1, 1)
	if _, rests := s.intervention(); rests != 2 || s.word(`SELECT COALESCE(stats#>>'{srd521,casting,light,item_id}','') FROM player_characters WHERE id=$1`, s.actor) != torch.String() {
		t.Fatalf("no light, or %d rests", rests)
	}

	// In a fight the caster's save DC of 17 counts: the bear's 15 + 1 fails.
	again()
	s.against(30, map[string]string{"Rex": "brown-bear"})
	p = s.previewIntent(intervened(srd521.HoldMonsterSpell))
	if !p.Available {
		t.Fatal(p.Reason)
	}
	r = receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, s.names["Rex"]), 1, 1, 15))
	has(t, outcomes(r), "Rex: fails the Wisdom save: it has the Paralyzed condition")
}

// What the Wish can't do is refused before any roll, and the storyteller answers what it
// asks.
func TestIntegrationInterventionWishRefusals(t *testing.T) {
	s := travelTable(t, "cleric")
	s.refused(intervened(srd521.ShieldSpell), "A Wish can't duplicate Shield in Edda.")
	s.refused(wished(srd521.FireballSpell), "Wish is not available to this caster.")
	s.refused(castIntent(wishObject, 0), "ask the storyteller whether it can be done")
	lamp := words("A lantern that I can carry")
	lamp["tells"], lamp["item"] = []string{"It is already lit."}, []string{"Lamp"}
	s.must(s.answer(s.shown(castIntent(wishObject, 0)).SceneForm, lamp))
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(s.previewIntent(castIntent(wishObject, 0)), s.actor), 1, 1, 1, 1, 33))
	has(t, outcomes(r), "You take it with you: Lamp", "you can never cast Wish again")
	s.exec(`UPDATE player_characters SET stats=stats#-'{srd521,features,divine_intervention_spent}'#-'{srd521,features,intervention_rests}' WHERE id=$1`, s.actor)
	for _, intent := range []game.ActionIntent{castIntent(wishFire, 0), intervened(srd521.FireballSpell)} {
		s.refused(intent, "You can never cast Wish again.")
	}
	// The other use of the feature stays.
	s.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, s.actor)
	if p := s.previewIntent(castIntent("mass-healing-word:"+srd521.CohortIntervention, 3)); !p.Available {
		t.Fatal(p.Reason)
	}

	// A level 19 Cleric has no Wish.
	f := newClericTable(t, 19, nil, srd521.CureWoundsSpell)
	f.refused(castIntent(wishFire, 0), "")
	f.refused(intervened(srd521.FireballSpell), "")
}

// The clients list what this Wish duplicates, and the terminal names it like any other.
func TestIntegrationClientsListInterventionWishes(t *testing.T) {
	s := travelTable(t, "cleric")
	list, err := game.WishSpells(t.Context(), testPool, s.character(), game.OwnWish(s.character()))
	s.must(err)
	if len(list) < 200 || !slices.ContainsFunc(list, func(spell srd521.Spell) bool { return spell.ID == srd521.StoneskinSpell }) {
		t.Fatalf("%d duplicates", len(list))
	}
	for entry, want := range map[string]game.ActionIntent{
		"wish:" + srd521.StoneskinSpell: intervened(srd521.StoneskinSpell),
		wishFire:                        intervened(wishFire),
	} {
		p, err := s.featureEngine().PreviewSpellCohort(engine.WithActor(t.Context(), s.actor), s.campaign, entry, 0)
		if err != nil || !p.Available || p.Intent.EntryID != want.EntryID || p.Intent.ItemID != want.ItemID {
			t.Fatalf("%s: %v, %+v", entry, err, p)
		}
	}
}

// A Ring of Three Wishes grants anyone who wears it three wishes, and is an ordinary ring
// after the last (#2357).
func TestIntegrationRingOfThreeWishes(t *testing.T) {
	s := travelTable(t, "druid")
	ring := s.item("Ring of Three Wishes", `{"srd521_id":"ring-of-three-wishes","srd521_charges":3}`, false)
	s.refused(scrollIntent(wishFire, ring), "You must wear the Ring of Three Wishes.")
	s.exec(`UPDATE items SET equipped=true WHERE id=$1`, ring)
	if spells, err := game.WishSpells(t.Context(), testPool, s.character(), ring); err != nil || len(spells) < 200 {
		t.Fatalf("%d duplicates, %v", len(spells), err)
	}
	for _, entry := range []string{srd521.StoneskinSpell, wishFire} {
		p, err := s.featureEngine().PreviewSpellCohort(engine.WithActor(t.Context(), s.actor), s.campaign, "item:"+ring.String()+":"+entry, 0)
		if err != nil || !p.Available || p.Intent.EntryID != entry || p.Intent.ItemID != ring {
			t.Fatalf("%s: %v, %+v", entry, err, p)
		}
	}
	slots := s.resources()
	p := s.previewIntent(scrollIntent(srd521.StoneskinSpell, ring))
	if !p.Available || !containsCost(p.Costs, "item-charge:"+ring.String(), 1) || len(p.Costs) != 2 {
		t.Fatalf("%s %+v", p.Reason, p.Costs)
	}
	has(t, strings.Join(p.Options, " "), "Cast Wish from the Ring of Three Wishes at level 9.", "Wish duplicates Stoneskin at level 4.")
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, s.actor)))
	if !r.Wished() || r.SlotLevel != 4 || r.Charges == nil || r.Charges.After != 2 || s.stress() != nil || s.resources() != slots {
		t.Fatalf("%+v", r)
	}
	// Its own uses strain the wearer, who has no Wish of their own.
	fire := func(faces ...int) srd521.CohortCastReceipt {
		t.Helper()
		request := s.request(s.previewIntent(scrollIntent(wishFire, ring)), uuid.Nil)
		request.TargetIDs = []uuid.UUID{s.actor}
		return receiptAs[srd521.CohortCastReceipt](t, s.roll(request, faces...))
	}
	fire(1, 2, 50)
	has(t, s.follow(wishRest), "2 days are off the time that your Strength stays lowered.")
	if s.number(`SELECT (properties->>'srd521_charges')::int FROM items WHERE id=$1`, ring) != 1 {
		t.Fatalf("%+v", s.stress())
	}
	s.exec(`UPDATE player_characters SET hp=max_hp,stats=stats-$2 WHERE id=$1`, s.actor, srd521.WishStressKey)
	// Only an attuned owner or an Identify spell knows what is left in an item.
	p = s.previewIntent(scrollIntent(wishFire, ring))
	if text := strings.Join(p.Options, " "); !strings.Contains(text, "It takes 1 charge,") || strings.Contains(text, "the last of them") {
		t.Fatal(text)
	}
	r = fire(1, 1, 50)
	has(t, r.Reason, "That was the last: the Ring of Three Wishes loses its magic and is an ordinary ring.")
	if got := s.word(`SELECT concat_ws('|',name,item_type,rarity,equipped,properties::text) FROM items WHERE id=$1`, ring); got != `Ring|quest|common|f|{"srd521_story_item": true}` {
		t.Fatal(got)
	}
	s.refused(scrollIntent(wishFire, ring), "")
	s.sheet()
}

// A Fighter wishes with the ring, and rests off its stress.
func TestIntegrationFighterWishesWithTheRing(t *testing.T) {
	s := sceneTable{ruledTable: ruledTable{featureTable: newResourceTable(t, "fighter", 5, 10)}}
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, s.actor)
	ring := s.item("Ring of Three Wishes", `{"srd521_id":"ring-of-three-wishes","srd521_charges":3}`, true)
	request := s.request(s.previewIntent(scrollIntent(wishFire, ring)), uuid.Nil)
	request.TargetIDs = []uuid.UUID{s.actor}
	s.roll(request, 1, 2, 50)
	stress := s.stress()
	if stress == nil || s.sheet().Abilities["strength"].Score != 3 {
		t.Fatalf("%+v", stress)
	}
	if !s.lists(wishRest) {
		t.Fatal("no day of rest")
	}
	has(t, s.follow(wishRest), "2 days are off the time that your Strength stays lowered.")
	if s.stress().RecoversAt != stress.RecoversAt-day {
		t.Fatalf("%+v", s.stress())
	}
	p := s.previewIntent(scrollIntent(srd521.FireballSpell, ring))
	has(t, strings.Join(p.Options, " "), "deals you 9d10 Necrotic")
}
