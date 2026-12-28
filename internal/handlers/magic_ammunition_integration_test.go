//go:build integration

package handlers_test

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// shots inserts magic ammunition as a gift writes it.
func (f *featureTable) shots(name string, quantity int) uuid.UUID {
	f.t.Helper()
	gift, found, err := srd521.MagicGiftNamed(name)
	if err != nil || !found {
		f.t.Fatalf("%s: %v %v", name, found, err)
	}
	gift.Properties["srd521_id"] = gift.Item.Slug()
	properties, err := json.Marshal(gift.Properties)
	f.must(err)
	id := f.magic(gift.Item.Name, "misc", gift.Item.Listing.Rarity, string(properties))
	f.exec(`UPDATE items SET quantity=$2 WHERE id=$1`, id, quantity)
	return id
}

// Ammunition +1, +2 and +3, and Ammunition of Slaying (#2357 I19).
func TestIntegrationMagicAmmunition(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	f.monkWolfFoe(30)
	bow := f.equip("shortbow", "Shortbow")
	keen, beasts, dragons := f.shots("+2 Arrows", 2), f.shots("Arrows of Beast Slaying", 2), f.shots("Arrows of Dragon Slaying", 1)
	with := func(stack uuid.UUID) game.ActionIntent { return attackIntent(bow, "shot-"+stack.String()) }
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.toughens()
	// With nothing else to shoot, a bow shoots its magic arrows.
	if p := f.previewIntent(attackIntent(bow)); !p.Available || len(p.Choices) != 3 {
		t.Fatalf("only magic arrows: %+v", p)
	}
	plain := f.ammunition("arrows", "Arrows", 5)
	p := f.previewIntent(attackIntent(bow))
	if !p.Available || p.Modifier.Value != 5 || len(p.Choices) != 4 || p.Choices[0].Label != "Arrows (you have 5)" || !strings.Contains(strings.Join(p.Options, " "), "one piece of your Arrows is spent") {
		t.Fatalf("ordinary arrows come first: %+v", p)
	}
	f.refused(attackIntent(bow, "shot-"+uuid.NewString()), "none of that ammunition")
	if p := f.previewIntent(with(keen)); !p.Available || p.Modifier.Value != 7 || len(p.Choices) != 4 || !strings.Contains(strings.Join(p.Options, " "), "+2 to the attack and damage rolls") {
		t.Fatalf("+2 arrows: %+v", p)
	}
	state := func(item uuid.UUID, quantity, expended int) {
		t.Helper()
		if q, _, e := f.itemState(item); q != quantity || e != expended {
			t.Fatalf("%d left and %d spent, want %d and %d", q, e, quantity, expended)
		}
	}
	// A hit makes the piece ordinary, so the search will find an ordinary arrow; a miss doesn't.
	hit := f.act(srd521.MartialAttack, with(keen).EntryID, f.target, 10, 4)
	if r := receiptAs[srd521.AttackReceipt](t, hit); r.Total != 17 || r.Damage != 8 || r.Shot == nil || !r.Shot.Spent {
		t.Fatalf("+2 arrow: %+v", r)
	}
	has(t, hit.Narrative, "no longer magical")
	state(keen, 1, 0)
	state(plain, 5, 1)
	f.act(srd521.MartialAttack, with(keen).EntryID, f.target, 2)
	state(keen, 0, 1)
	turn := func() {
		t.Helper()
		f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
		f.foeAt(30)
	}
	turn()
	// A Wolf is a Beast: it saves against the first arrow and takes 6d10 Force damage.
	slain := f.act(srd521.MartialAttack, with(beasts).EntryID, f.target, 10, 4, 2, 1, 2, 3, 4, 5, 6)
	has(t, slain.Narrative, "fails the DC 17 Constitution saving throw and takes 21 Force damage", "no longer magical")
	state(beasts, 1, 0)
	state(plain, 5, 2)
	half := f.act(srd521.MartialAttack, with(beasts).EntryID, f.target, 10, 4, 20, 1, 2, 3, 4, 5, 6)
	has(t, half.Narrative, "succeeds on the DC 17 Constitution saving throw and takes 10 Force damage")
	turn()
	// It is no Dragon, so nothing happens to it or to the arrow.
	if r := f.act(srd521.MartialAttack, with(dragons).EntryID, f.target, 10, 4); strings.Contains(r.Narrative, "Slaying") {
		t.Fatal(r.Narrative)
	}
	state(dragons, 0, 1)
	f.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, f.target)
	f.act(srd521.MartialAttack, attackIntent(bow).EntryID, f.target, 10, 4)
	if f.encounter().Status == "active" {
		t.Fatal("the fight goes on")
	}
	state(plain, 4, 4)
	recovery := receiptAs[srd521.AmmoRecoveryReceipt](t, f.act(srd521.AmmoRecoverAction, "", uuid.Nil))
	if len(recovery.Lines) != 3 {
		t.Fatalf("recovery %+v", recovery)
	}
	for _, line := range recovery.Lines {
		if want := map[string]int{"arrows": 4, "+2 Arrows": 1, "Arrows of Dragon Slaying": 1}[line.Slug]; line.Spent != want || line.Recovered != want/2 {
			t.Fatalf("recovery line %+v", line)
		}
	}
	state(plain, 6, 0)
	state(keen, 0, 0)
}

// The piece of a spent magic stack becomes a row of its own when its owner has no ordinary
// ammunition, and outside a fight nobody looks for it.
func TestIntegrationMagicAmmunitionBecomesOrdinary(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	f.monkWolfFoe(30)
	bow := f.equip("light-crossbow", "Light Crossbow")
	bolts := f.shots("+1 Bolts", 3)
	f.act(srd521.MartialAttack, attackIntent(bow).EntryID, f.target, 10, 1)
	if q, _, e := f.itemState(bolts); q != 2 || e != 0 {
		t.Fatalf("outside a fight: %d left, %d spent", q, e)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.toughens()
	f.act(srd521.MartialAttack, attackIntent(bow).EntryID, f.target, 10, 1)
	var plain uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE player_character_id=$1 AND name='Bolts' AND quantity=0`, f.actor).Scan(&plain))
	if _, _, e := f.itemState(plain); e != 1 {
		t.Fatalf("%d ordinary bolts spent", e)
	}
}

// #2357 I33: an Oil of Sharpness coats one weapon of a stack, or 20 pieces of ammunition.
func TestIntegrationOilOfSharpnessOnAStack(t *testing.T) {
	f := newPotionTable(t)
	spears := f.item("Spear", `{"srd521_id":"spear"}`, false)
	f.exec(`UPDATE items SET quantity=3 WHERE id=$1`, spears)
	arrows := f.ammunition("arrows", "Arrows", 30)
	f.ammunition("bullets-sling", "Sling bullets", 30)
	oil := func() string { return f.potion(srd521.OilOfSharpnessID, "standard").String() }
	p := f.previewIntent(game.ActionIntent{Kind: srd521.ItemUse, EntryID: oil()})
	var labels []string
	for _, target := range p.Targets {
		labels = append(labels, target.Label)
	}
	if all := strings.Join(labels, "; "); !strings.Contains(all, "one Spear") || !strings.Contains(all, "20 of your Arrows") || strings.Contains(all, "bullets") {
		t.Fatalf("what it coats: %s", all)
	}
	has(t, receiptAs[srd521.ItemReceipt](t, f.act(srd521.ItemUse, oil(), spears)).Reason, "Spear: it is now a +3 weapon")
	has(t, receiptAs[srd521.ItemReceipt](t, f.act(srd521.ItemUse, oil(), arrows)).Reason, "Arrows: 20 pieces are now +3 ammunition")
	if f.quantity(spears) != 2 || f.quantity(arrows) != 10 {
		t.Fatalf("%d Spears and %d Arrows left", f.quantity(spears), f.quantity(arrows))
	}
	if n := f.number(`SELECT sum(quantity)::int FROM items WHERE player_character_id=$1 AND name IN ('+3 Spear','+3 Arrows')`, f.actor); n != 21 {
		t.Fatalf("%d coated", n)
	}
	bow := f.equip("shortbow", "Shortbow")
	if p := f.previewIntent(attackIntent(bow)); len(p.Choices) != 2 || p.Choices[1].Label != "+3 Arrows (you have 20)" {
		t.Fatalf("shooting them: %+v", p)
	}
}
