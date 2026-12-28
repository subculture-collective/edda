//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func storeIntent(entry string, slot int, into uuid.UUID) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot, Into: into}
}

// storesMagic is an attuned ring or stone, in use, that holds no spell yet.
func (f *featureTable) storesMagic(id string) uuid.UUID {
	f.t.Helper()
	if id == srd521.RingOfSpellStoringID {
		return f.wearsMagic(id, "")
	}
	stone := f.magic("Ioun Stone of Reserve", "misc", "rare", boughtMagic(srd521.IounStoneID, "reserve", ""))
	f.exec(`UPDATE items SET equipped=true,properties=properties||'{"srd521_attuned":true}' WHERE id=$1`, stone)
	return stone
}

// spellsIn says what the item holds, as the inventory shows it.
func (f *featureTable) spellsIn(item uuid.UUID) string {
	f.t.Helper()
	records, err := game.LoadPlayerRecords(f.t.Context(), statedb.New(testPool), testPool, f.campaign)
	f.must(err)
	i := slices.IndexFunc(records.Inventory, func(i domain.Item) bool { return i.ID == item })
	magic, ok := srd521.ReadMagicItem(records.Inventory[i].Properties)
	if !ok {
		f.t.Fatalf("no magic item: %s", records.Inventory[i].Properties)
	}
	levels, room, spells := magic.Stores()
	return fmt.Sprintf("%s; %d of %d free", strings.Join(spells, ", "), room, levels)
}

// stores casts the spell into the item and returns the receipt.
func (f *featureTable) stores(entry string, slot int, into uuid.UUID, faces ...int) srd521.CohortCastReceipt {
	f.t.Helper()
	p := f.previewIntent(storeIntent(entry, slot, into))
	if !p.Available || len(p.Targets) != 1 || p.SceneForm != nil {
		f.t.Fatalf("%s into the item: %+v", entry, p)
	}
	return receiptAs[srd521.CohortCastReceipt](f.t, f.roll(f.request(p, p.Targets[0].ID), faces...))
}

// Every class casts each spell of its printed list, up to level 5, into a ring.
func TestIntegrationEveryClassStoresItsSpells(t *testing.T) {
	for _, class := range []string{"bard", "cleric", "druid", "paladin", "ranger", "sorcerer", "warlock", "wizard"} {
		t.Run(class, func(t *testing.T) {
			f := newResourceTable(t, class, 20, 16)
			ring := f.storesMagic(srd521.RingOfSpellStoringID)
			f.pouch(100)
			f.item("Ink", `{"srd521_item":"`+srd521.EquipmentIdentityForSlug("ink")+`"}`, false)
			missing := 0
			for _, spell := range printedList(class) {
				if spell.Level < 1 || spell.Level > 5 {
					continue
				}
				slot := spell.Level
				if class == "warlock" {
					slot = srd521.PactSlotLevel(20)
				}
				f.hold(class, 20, spell)
				p := f.previewIntent(storeIntent(spell.ID, slot, ring))
				if pieces, _ := srd521.SpellPieces(spell.ID); !p.Available && len(pieces) > 0 {
					missing++
					if !slices.ContainsFunc(pieces, func(piece srd521.SpellPiece) bool { return strings.Contains(p.Reason, piece.Name) }) {
						t.Errorf("%s: %s", spell.ID, p.Reason)
					}
					for _, piece := range pieces {
						for range piece.Count {
							f.component(piece.ID, piece.GP)
						}
					}
					p = f.previewIntent(storeIntent(spell.ID, slot, ring))
				}
				if !p.Available || p.SceneForm != nil || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.SlotResource(f.sheet(), slot), Amount: 1}) {
					t.Errorf("%s: %+v", spell.ID, p)
				}
			}
			t.Logf("%d spells needed something with a price", missing)
		})
	}
}

// #2357 I30: a Wizard casts spells into a Ring of Spell Storing outside a fight and in it,
// and casts them from the ring, with its own values and no slot.
func TestIntegrationRingOfSpellStoring(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	for _, spell := range []string{srd521.FireballSpell, srd521.ShieldSpell, srd521.WebSpell} {
		s.hold(spell)
	}
	ring := s.storesMagic(srd521.RingOfSpellStoringID)
	sheet := s.sheet()
	dc := srd521.SpellSaveDC(sheet)

	// A spell for a Reaction goes in while nothing happens.
	shield := storeIntent(srd521.ShieldSpell, 2, ring)
	p := s.previewIntent(shield)
	want := []game.ActionCost{{ResourceID: "reaction", Amount: 1}, {ResourceID: "spell-slot-2", Amount: 1}}
	if !p.Available || !slices.Equal(p.Costs, want) || p.Targets[0].Label != "The Ring of Spell Storing" {
		t.Fatalf("Shield: %+v", p)
	}
	has(t, strings.Join(p.Options, " "), "You cast Shield into the Ring of Spell Storing. It has no other effect now. Afterwards the Ring of Spell Storing holds Shield (level 2), with room for 3 levels more.", fmt.Sprintf("with your spell save DC %d", dc))
	request := s.request(p, p.Targets[0].ID)
	s.rollsBack(request, nil, itemStages...)
	request, result := s.races(request)
	s.replays(request, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	has(t, r.Reason+" "+outcomes(r), "Shield (level 2 slot), cast into an item.", "The Ring of Spell Storing: takes the spell, which has no effect now; the Ring of Spell Storing holds Shield (level 2), with room for 3 levels more")
	if r.SlotsAfter != r.SlotsBefore-1 || s.spellsIn(ring) != "Shield (level 2); 3 of 5 free" {
		t.Fatalf("%+v; %s", r, s.spellsIn(ring))
	}
	s.refused(storeIntent(srd521.FireballSpell, 4, ring), "has room for 3 levels more, so a spell cast at level 4 would be lost")
	s.refused(storeIntent(srd521.FireballSpell, 6, ring), "holds only spells cast at level 5 or lower")
	s.refused(storeIntent("light", 0, ring), "holds no cantrip")

	// In a fight it takes the spell's Action, and the turn's one spell slot.
	s.meets("Bram", "Rex")
	s.against(30, map[string]string{"Bram": "guard", "Rex": "guard"})
	s.refused(shield, "Store it outside a fight")
	r = s.stores(srd521.FireballSpell, 3, ring)
	if e := s.encounter(); e.Budget.Action || !e.Budget.BonusAction || r.SlotsAfter != r.SlotsBefore-1 || s.spellsIn(ring) != "Shield (level 2), Fireball (level 3); 0 of 5 free" {
		t.Fatalf("%+v; %s", s.encounter().Budget, s.spellsIn(ring))
	}
	if s.hp(s.names["Bram"]) != 11 || s.hp(s.names["Rex"]) != 11 {
		t.Fatalf("Bram has %d Hit Points and Rex %d", s.hp(s.names["Bram"]), s.hp(s.names["Rex"]))
	}
	s.round(1)
	s.refused(storeIntent(srd521.WebSpell, 2, ring), "is full")

	// The wearer casts it from there with the DC of whoever cast it.
	cast := chargeIntent(srd521.FireballSpell, ring, 0)
	s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"inside": {"Bram", "Rex"}}))
	p = s.previewIntent(cast)
	if !p.Available || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) {
		t.Fatalf("Fireball: %+v", p)
	}
	t.Log(p.Costs, p.Options)
	r = receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, s.actor), append([]int{1, 1}, slices.Repeat([]int{2}, 8)...)...))
	t.Log(r.Reason, outcomes(r))
	if r.SlotsBefore != r.SlotsAfter || s.spellsIn(ring) != "Shield (level 2); 3 of 5 free" {
		t.Fatalf("%+v; %s", r, s.spellsIn(ring))
	}
}

// Anybody attuned to the ring answers with a spell from it: a Rogue who can cast nothing
// has the Shield that somebody stored, at the level it was stored at.
func TestIntegrationShieldFromARing(t *testing.T) {
	f, _ := newRogueTable(t, 4)
	ring := f.storesMagic(srd521.RingOfSpellStoringID)
	f.exec(`UPDATE items SET properties=properties||$2::jsonb WHERE id=$1`, ring, `{"srd521_stored":[{"spell":"shield","level":2,"save_dc":17,"attack":9,"ability":"intelligence","modifier":5},{"spell":"cure-wounds","level":1,"save_dc":13,"attack":5,"ability":"wisdom","modifier":3}]}`)
	e := &circleEnv{t: t, campaign: f.campaign, location: f.location(), mira: f.actor, dice: &cohortDice{face: 3}}
	startWaveEncounter(t, e, false)
	hp := e.playerHP()
	shield := e.scrollReaction(combat.EncounterShield, ring)
	e.hitPlayer(13)
	if enc := e.encounter(); !enc.ShieldPending() {
		t.Fatalf("no window: %+v", enc.Reaction.Pending)
	}
	p := e.prepare(shield)
	want := []game.ActionCost{{ResourceID: "reaction", Amount: 1}}
	if !p.Available || !slices.Equal(p.Costs, want) {
		t.Fatalf("shield: %+v", p)
	}
	t.Log(p.Options)
	request := e.request(shield)
	e.failsWhole(request, reactionStages...)
	cast := e.confirmRaced(request)
	t.Log(cast.Reason)
	if cast.Spell != srd521.ShieldSpell || e.playerHP() != hp || f.spellsIn(ring) != "Cure Wounds (level 1); 4 of 5 free" {
		t.Fatalf("cast: %q, %d of %d Hit Points, %s", cast.Reason, e.playerHP(), hp, f.spellsIn(ring))
	}
	e.hitPlayer(13)
	if enc := e.encounter(); enc.ShieldPending() {
		t.Fatalf("a second Shield: %+v", enc.Reaction.Pending)
	}
}

// A Cleric's Bless goes into an Ioun Stone of Reserve, ends the Concentration it had, and
// comes out of the stone with a Concentration of its own. What a stored spell uses up is
// used up when it goes in, and it takes its whole casting time.
func TestIntegrationIounStoneOfReserve(t *testing.T) {
	s := storyMagicTable(t, "cleric")
	for _, spell := range []string{srd521.RevivifySpell, srd521.GentleReposeSpell, srd521.RaiseDeadSpell, "shield-of-faith"} {
		s.hold(spell)
	}
	stone := s.storesMagic(srd521.ReserveStoneID)
	s.component("diamond", 300)
	s.refused(storeIntent(srd521.RaiseDeadSpell, 5, stone), "holds only spells cast at level 4 or lower")
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, stone)

	shield := s.previewIntent(castIntent("shield-of-faith", 1))
	s.confirm(s.request(shield, s.actor), 1)
	if held := s.concentrationOf(); held == nil || held.Spell != "shield-of-faith" {
		t.Fatalf("held: %+v", held)
	}
	bless := storeIntent("cleric-bless", 1, stone)
	p := s.previewIntent(bless)
	has(t, strings.Join(p.Options, " "), "The spell needs Concentration, so casting it ends your current one.")
	r := s.stores("cleric-bless", 1, stone)
	if s.concentrationOf() != nil || r.Spell != srd521.BlessSpell || s.spellsIn(stone) != "Bless (level 1); 3 of 4 free" {
		t.Fatalf("%+v; %s; %+v", r, s.spellsIn(stone), s.concentrationOf())
	}
	r = s.stores(srd521.RevivifySpell, 3, stone)
	if s.spellsIn(stone) != "Bless (level 1), Revivify (level 3); 0 of 4 free" || s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND quantity>0 AND properties->>'srd521_id'='diamond' AND (properties->>'value_gp')::int=300`, s.actor) != 0 {
		t.Fatalf("Revivify: %+v; %s", r, s.spellsIn(stone))
	}

	// Lying in the pocket it takes spells and gives none back.
	cast := chargeIntent(srd521.BlessSpell, stone, 0)
	s.refused(cast, "must orbit your head")
	s.featureTable.act(srd521.EquipmentEquip, stone.String(), uuid.Nil)
	p = s.previewIntent(cast)
	if options := strings.Join(p.Options, " "); !p.Available || strings.Contains(options, "Holy Symbol") {
		t.Fatalf("Bless: %+v", p)
	}
	request := s.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{s.actor}
	s.roll(request)
	if held := s.concentrationOf(); held == nil || held.Spell != srd521.BlessSpell || s.spellsIn(stone) != "Revivify (level 3); 1 of 4 free" {
		t.Fatalf("blessed: %+v; %s", held, s.spellsIn(stone))
	}

	ring := s.storesMagic(srd521.RingOfSpellStoringID)
	copper := func() int {
		t.Helper()
		holding, reason, err := game.ReadCoinHolding(t.Context(), testPool, s.campaign, s.actor, false)
		s.must(err)
		if holding == nil {
			t.Fatalf("no coins: %s", reason)
		}
		return int(holding.Coins.CP)
	}
	s.exec(`DELETE FROM items WHERE player_character_id=$1 AND properties ? 'srd521_gold'`, s.actor)
	s.pouch(10)
	s.stores(srd521.GentleReposeSpell, 2, ring)
	if copper() != 8 {
		t.Fatalf("%d Copper Pieces", copper())
	}
	s.exec(`UPDATE items SET properties=properties-'srd521_stored' WHERE id=$1`, ring)
	s.component("diamond", 500)
	before := s.clock()
	p = s.previewIntent(storeIntent(srd521.RaiseDeadSpell, 5, ring))
	if !slices.Contains(p.Costs, game.ActionCost{ResourceID: "campaign-minute", Amount: 60}) {
		t.Fatalf("Raise Dead: %+v", p)
	}
	s.stores(srd521.RaiseDeadSpell, 5, ring)
	if s.clock() != before+3600 || s.concentrationOf() != nil || s.spellsIn(ring) != "Raise Dead (level 5); 0 of 5 free" {
		t.Fatalf("%d seconds; %+v; %s", s.clock()-before, s.concentrationOf(), s.spellsIn(ring))
	}

	// A packed ring can't be touched.
	s.exec(`UPDATE items SET equipped=false,properties=properties-'srd521_stored' WHERE id=$1`, ring)
	s.item("Backpack", fmt.Sprintf(`{"srd521_item":%q,"srd521_backpack_contents":[%q]}`, srd521.BackpackIdentity, ring), false)
	if p := s.previewIntent(storeIntent(srd521.GentleReposeSpell, 2, ring)); p.Available || strings.Contains(p.Reason, "GP") {
		t.Fatalf("a packed ring: %+v", p)
	}
}

// The later uses of a spell from the ring keep the values of whoever cast it into it.
func TestIntegrationLaterUsesOfAStoredSpell(t *testing.T) {
	const touch = srd521.VampiricTouchSpell
	f, _ := newRogueTable(t, 5)
	ring := f.storesMagic(srd521.RingOfSpellStoringID)
	f.exec(`UPDATE items SET properties=properties||$2::jsonb WHERE id=$1`, ring, `{"srd521_stored":[{"spell":"vampiric-touch","level":4,"save_dc":17,"attack":9,"ability":"intelligence","modifier":5}]}`)
	f.spellWolf(5)
	f.toughens()
	f.refused(chargeIntent("fireball", ring, 0), "does not hold Fireball")
	before := f.foeHP()
	p := f.previewIntent(chargeIntent(touch, ring, 0))
	// 10 + 9 hits, and a level 4 slot rolls 4d6.
	first := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.target), 10, 1, 1, 1, 1))
	t.Log(p.Options, first.Reason, outcomes(first))
	has(t, outcomes(first), "d20 10, total 19")
	if f.foeHP() != before-4 || f.spellsIn(ring) != "; 5 of 5 free" {
		t.Fatalf("%d of %d Hit Points; %s", f.foeHP(), before, f.spellsIn(ring))
	}
	f.passTurn(1)
	again := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(castIntent(touch+":"+srd521.CohortRepeat, 0)), f.target), 10, 1, 1, 1, 1))
	has(t, outcomes(again), "d20 10, total 19")
	if f.foeHP() != before-8 {
		t.Fatalf("%d of %d Hit Points", f.foeHP(), before)
	}
}

// The storyteller gives a ring with spells in it, and lets a person who is there cast one
// into it.
func TestIntegrationStoryStoresSpells(t *testing.T) {
	f := newPurseFixture(t)
	f.exec(`UPDATE player_characters SET level=5 WHERE id=$1`, f.actor)
	found := func(spells ...any) map[string]any {
		return map[string]any{"equipment": "Ring of Spell Storing", "quantity": 1, "spells": spells, "reason": "On the dead mage's finger"}
	}
	for name, c := range map[string]struct {
		args map[string]any
		want string
	}{
		"too much":     {found("Fireball", "Fireball"), "has room for 2 levels more"},
		"no spell":     {found("Fnord"), "isn't an SRD spell"},
		"a wrong item": {map[string]any{"equipment": "Rope", "quantity": 1, "spells": []any{"Web"}, "reason": "Found"}, "only a Ring of Spell Storing"},
	} {
		t.Run(name, func(t *testing.T) {
			f.refused(uses(domain.GiveItemTool, c.args))
			if heard := strings.Join(f.model.heard, ""); !strings.Contains(heard, c.want) {
				t.Errorf("the storyteller heard %s", heard)
			}
		})
	}
	turn := f.say("I search the mage.", tells("A ring hums.", uses(domain.GiveItemTool, found("Fireball"))))
	t.Log(resultOf(t, turn, domain.GiveItemTool))
	table := &featureTable{spatialFixture: f.spatialFixture, faces: f.faces}
	ring := f.has("Ring of Spell Storing")[0].id
	if got := table.spellsIn(ring); got != "Fireball (level 3); 2 of 5 free" {
		t.Fatal(got)
	}
	var priest uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,description,hp,location_id) SELECT campaign_id,'Sister Oda','A priest',9,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor).Scan(&priest))
	stores := func(spells ...any) map[string]any {
		return map[string]any{"name": "Ring of Spell Storing", "quantity": 1, "from": priest.String(), "spells": spells, "reason": "She prays over it"}
	}
	f.refused(uses(domain.GiveItemTool, stores("Heal")))
	turn = f.say("Sister, would you?", tells("She nods.", uses(domain.GiveItemTool, stores("Cure Wounds (level 2)"))))
	t.Log(resultOf(t, turn, domain.GiveItemTool))
	if got := table.spellsIn(ring); got != "Fireball (level 3), Cure Wounds (level 2); 0 of 5 free" {
		t.Fatal(got)
	}
	f.say("I look at it.", tells("It hums."))
	if all := strings.Join(f.model.systems, " "); !strings.Contains(all, "it holds Fireball (level 3), Cure Wounds (level 2) and is full") {
		t.Error("the storyteller isn't told what the ring holds")
	}
}
