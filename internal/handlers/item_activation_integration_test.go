//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// itemStages are the writes an item use makes after the item row.
var itemStages = [][2]string{{"items", "UPDATE"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}, {"campaigns", "UPDATE"}}

// newThiefTable is a Rogue of level, a Thief when thief is set.
func newThiefTable(t *testing.T, level int, thief bool) *featureTable {
	t.Helper()
	f, _ := newRogueTable(t, level)
	if thief {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"thief"') WHERE id=$1`, f.actor)
	}
	return f
}

// item gives the actor one item record with properties.
func (f *featureTable) item(name, properties string, equipped bool) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,$3,'misc','uncommon',$4,$5::jsonb)RETURNING id`, f.campaign, f.actor, name, equipped, properties).Scan(&id))
	return id
}

// itemOnce previews an item action, confirms it under rollback, race and
// replay, and returns its receipt.
func (f *featureTable) itemOnce(kind, entry string, faces []int, stages ...[2]string) srd521.ItemReceipt {
	f.t.Helper()
	before := campaignSnapshot(f.t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: kind, EntryID: entry})
	if !p.Available || campaignSnapshot(f.t, f.campaign) != before {
		f.t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, faces, stages...)
	request, result := f.races(request, faces...)
	f.replays(request, result)
	return receiptAs[srd521.ItemReceipt](f.t, result)
}

func (f *featureTable) itemProperty(item uuid.UUID, key string) string {
	f.t.Helper()
	var value string
	f.must(testPool.QueryRow(f.t.Context(), `SELECT COALESCE(properties->>$2,'') FROM items WHERE id=$1`, item, key).Scan(&value))
	return value
}

// #1131, #1141, #1144, #1145, #1147: attunement is a Short Rest spent on the
// item, stored on its row. The worn, attuned Cloak and Ring of Protection add
// +1 each to Armor Class and saving throws, and the Gauntlets set Strength 19.
// A Thief attunes to four items, anyone else to three.
func TestIntegrationItemAttunementAndWornItems(t *testing.T) {
	f := newThiefTable(t, 13, true)
	cloak := f.item("Cloak of Protection", `{"srd521_id":"cloak-of-protection"}`, true)
	ring := f.item("Ring of Protection", `{"srd521_id":"ring-of-protection"}`, true)
	gauntlets := f.item("Gauntlets of Ogre Power", `{"srd521_id":"gauntlets-of-ogre-power"}`, true)
	jumping := f.item("Ring of Jumping", `{"srd521_id":"ring-of-jumping"}`, true)
	spare := f.item("Cloak of Protection", `{"srd521_id":"cloak-of-protection"}`, false)
	sheet := f.sheet()
	ac, wisdom, strength := sheet.Defenses["armor-class"].Value, sheet.Saves["wisdom"].Value, sheet.Abilities["strength"].Score

	// An item that is not attuned gives nothing; the preview writes nothing.
	f.refused(game.ActionIntent{Kind: srd521.ItemUnattune, EntryID: cloak.String()}, "not attuned")
	f.refused(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: cloak.String() + ":fast-hands"}, "Choose one of your items")
	got := f.itemOnce(srd521.ItemAttune, cloak.String(), nil, append(itemStages, [2]string{"campaign_time", "UPDATE"})...)
	if got.TimeAfter-got.TimeBefore != 3600 || got.AttunedBefore != 0 || got.AttunedAfter != 1 || got.Action != "short-rest" || f.itemProperty(cloak, srd521.ItemAttunedKey) != "true" {
		t.Fatalf("attune: %+v", got)
	}
	if s := f.sheet(); s.Defenses["armor-class"].Value != ac+1 || s.Saves["wisdom"].Value != wisdom+1 {
		t.Fatalf("cloak: AC %d save %d", s.Defenses["armor-class"].Value, s.Saves["wisdom"].Value)
	}
	f.refused(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: cloak.String()}, "already attuned")
	f.refused(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: spare.String()}, "of that kind")
	f.itemOnce(srd521.ItemAttune, ring.String(), nil)
	f.itemOnce(srd521.ItemAttune, gauntlets.String(), nil)
	s := f.sheet()
	if s.Defenses["armor-class"].Value != ac+2 || s.Saves["wisdom"].Value != wisdom+2 || s.Abilities["strength"].Score != 19 || strength >= 19 {
		t.Fatalf("worn items: AC %d save %d Strength %d", s.Defenses["armor-class"].Value, s.Saves["wisdom"].Value, s.Abilities["strength"].Score)
	}
	// The Thief's fourth attunement.
	if got := f.itemOnce(srd521.ItemAttune, jumping.String(), nil); got.AttunedAfter != 4 {
		t.Fatalf("fourth: %+v", got)
	}
	// Taking the ring off removes exactly its bonus.
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, ring)
	if s := f.sheet(); s.Defenses["armor-class"].Value != ac+1 {
		t.Fatalf("ring off: AC %d", s.Defenses["armor-class"].Value)
	}
	// A Short Rest ends an attunement, but not a cursed one.
	if got := f.itemOnce(srd521.ItemUnattune, cloak.String(), nil); got.AttunedAfter != 3 || f.itemProperty(cloak, srd521.ItemAttunedKey) != "" {
		t.Fatalf("unattune: %+v", got)
	}
	f.exec(`UPDATE items SET properties=properties||'{"srd521_cursed":true}' WHERE id=$1`, gauntlets)
	f.refused(game.ActionIntent{Kind: srd521.ItemUnattune, EntryID: gauntlets.String()}, "cursed")

	// A Rogue that is not a Thief attunes to three.
	g := newThiefTable(t, 13, false)
	for _, id := range []string{"cloak-of-protection", "ring-of-protection", "gauntlets-of-ogre-power"} {
		g.item(id, `{"srd521_id":"`+id+`","srd521_attuned":true}`, true)
	}
	fourth := g.item("Ring of Jumping", `{"srd521_id":"ring-of-jumping"}`, true)
	g.refused(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: fourth.String()}, "at most 3")
	// Another character's item, and an item Edda doesn't attune to, are refused.
	g.refused(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: cloak.String()}, "not one of your items")
	whistle := g.item("Signal Whistle", `{"srd521_id":"signal-whistle"}`, false)
	g.refused(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: whistle.String()}, "does not attune")
}

// #1132, #1140, #1148: the Wand of Magic Detection spends a stored charge to
// cast Detect Magic; Use Magic Device's 6 saves the charge, and a rest that
// passes dawn regains 1d3, once per dawn.
func TestIntegrationWandChargesAndDawnRecharge(t *testing.T) {
	f := newThiefTable(t, 13, true)
	wand := f.item("Wand of Magic Detection", `{"srd521_id":"wand-of-magic-detection"}`, true)
	detect := chargeIntent(srd521.DetectMagicID, wand, 0)
	use := func(f *featureTable, intent game.ActionIntent, faces ...int) srd521.CohortCastReceipt {
		t.Helper()
		p := f.previewIntent(intent)
		return receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor), faces...))
	}
	// Use Magic Device rolls 2: the charge is spent (3 to 2). The spell is an ordinary Detect
	// Magic, which its caster concentrates on.
	got := use(f, detect, 2)
	if got.Charges == nil || got.Charges.Before != 3 || got.Charges.After != 2 || got.Charges.Charge.Roll != 2 || got.After == nil || got.After.Spell != srd521.DetectMagicID || f.itemProperty(wand, srd521.ItemChargesKey) != "2" {
		t.Fatalf("wand: %+v", got)
	}
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.DetectMagicStudy}); p.Available || !strings.Contains(p.Reason, "is sensed within 30 feet") {
		t.Fatalf("a study of the wand's Detect Magic: %q", p.Reason)
	}
	// A 6 saves it.
	if r := use(f, detect, 6); !r.Charges.Charge.Conserved || r.Charges.After != 2 {
		t.Fatalf("conserved: %+v", r.Charges)
	}
	// Fast Hands takes it with the Bonus Action.
	quick := detect
	quick.FastHands = true
	if p := f.previewIntent(quick); !containsCost(p.Costs, "bonus-action", 1) || containsCost(p.Costs, "magic-action", 1) || !strings.Contains(strings.Join(p.Options, " "), "Fast Hands: it takes your Bonus Action") {
		t.Fatalf("fast hands: %+v", p)
	}
	if r := use(f, quick, 1); r.Charges.After != 1 {
		t.Fatalf("fast hands: %+v", r)
	}
	f.exec(`UPDATE items SET properties=properties||'{"srd521_charges":0}' WHERE id=$1`, wand)
	f.refused(detect, "has 0 charges left, and this takes 1")
	// A Long Rest from 23:00 passes dawn: the wand regains 1d3 (2).
	f.exec(`UPDATE campaign_time SET day=1,hour=23,minute=0,second=0 WHERE campaign_id=$1`, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.LongRest})
	if long := f.roll(f.request(p, uuid.Nil), 2); !strings.Contains(long.Narrative, "Wand of Magic Detection regains 2 charges (0 to 2).") || f.itemProperty(wand, srd521.ItemChargesKey) != "2" {
		t.Fatalf("dawn: %s", long.Narrative)
	}
	if !strings.Contains(f.itemProperty(wand, srd521.ItemRechargedKey), "dawn:2") {
		t.Fatal("the dawn was not recorded")
	}
	// A wand that is not held, and a wand in an encounter, are refused.
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, wand)
	f.refused(detect, "You must hold the Wand of Magic Detection.")
	// Without Fast Hands there is no Bonus Action use.
	g := newThiefTable(t, 13, false)
	other := g.item("Wand of Magic Detection", `{"srd521_id":"wand-of-magic-detection"}`, true)
	quick.ItemID = other
	g.refused(quick, "Fast Hands needs a Thief")
	// A Rogue without Use Magic Device rolls nothing and spends the charge.
	if r := use(g, chargeIntent(srd521.DetectMagicID, other, 0)); r.Charges.Charge.Roll != 0 || r.Charges.After != 2 {
		t.Fatalf("no device: %+v", r.Charges)
	}
}

// #1126, #1127, #1139, #1146: in an encounter the Signal Whistle takes the
// Utilize action, or the Bonus Action with Fast Hands, and the Ring of
// Jumping casts Jump with the Bonus Action. Fast Hands casts from a wand as well.
func TestIntegrationItemsInAnEncounter(t *testing.T) {
	f := newThiefTable(t, 9, true)
	whistle := f.item("Signal Whistle", `{"srd521_id":"signal-whistle"}`, false)
	jumping := f.item("Ring of Jumping", `{"srd521_id":"ring-of-jumping","srd521_attuned":true}`, true)
	wand := f.item("Wand of Magic Detection", `{"srd521_id":"wand-of-magic-detection"}`, true)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	// The Bonus Action casts Detect Magic, and the action is still there. The Wolf misses.
	detect := chargeIntent(srd521.DetectMagicID, wand, 0)
	detect.FastHands = true
	cast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(detect), f.actor)))
	if b := f.encounter().Budget; cast.Charges.After != 2 || b.BonusAction || !b.Action || !b.LeveledCast || b.SpellSlotSpent {
		t.Fatalf("the wand with Fast Hands: %+v, %+v", cast.Charges, b)
	}
	f.refused(detect, "bonus action already spent")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)
	f.refused(game.ActionIntent{Kind: srd521.ItemUnattune, EntryID: jumping.String()}, "outside encounters")
	r := receiptAs[srd521.ItemReceipt](t, f.act(srd521.ItemUse, whistle.String()+":fast-hands", uuid.Nil))
	if r.Whistle == nil || !r.Whistle.Heard || r.Whistle.DistanceFeet != srd521.SignalWhistleFeet || r.Whistle.Consumed || f.encounter().Budget.BonusAction {
		t.Fatalf("whistle: %+v budget %+v", r, f.encounter().Budget)
	}
	// The Bonus Action is spent, so the ring waits; the whistle's Utilize
	// action is still open.
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: jumping.String()}, "bonus action already spent")
	f.act(srd521.ItemUse, whistle.String(), uuid.Nil)
	if f.encounter().Budget.Action {
		t.Fatal("the Utilize action was not spent")
	}
	// The Wolf's bite misses (d20 2).
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)
	r = receiptAs[srd521.ItemReceipt](t, f.act(srd521.ItemUse, jumping.String(), uuid.Nil))
	if !f.encounter().Budget.LeveledCast || f.encounter().Budget.SpellSlotSpent || r.Jump == nil || r.Jump.Spell != srd521.JumpSpell || r.Jump.ExpiresAt-r.Jump.StartedAt != 60 || f.encounter().Budget.BonusAction {
		t.Fatalf("ring: %+v", r)
	}
	if !strings.Contains(f.characterBody(), "Jump: once on each of its turns") {
		t.Fatal("the sheet does not list Jump")
	}
	// The Gauntlets have no action, and an unattuned ring casts nothing.
	gauntlets := f.item("Gauntlets of Ogre Power", `{"srd521_id":"gauntlets-of-ogre-power"}`, true)
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: gauntlets.String()}, "no action")
	f.exec(`UPDATE items SET properties=properties-'srd521_attuned' WHERE id=$1`, jumping)
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: jumping.String()}, "attuned")
}

// A Spell Scroll is no item action: its use says how the spell is cast from it,
// or why this character can't.
func TestIntegrationScrollUseReasons(t *testing.T) {
	const detect = `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"detect-magic","level":1}}`
	f := newThiefTable(t, 13, true)
	scroll := f.item("Spell Scroll (Detect Magic)", detect, false)
	use := func(id uuid.UUID) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ItemUse, EntryID: id.String()}
	}
	f.refused(use(scroll), "Choose Detect Magic among your spells to cast it from this scroll.")
	f.refused(use(f.item("Unknown scroll", `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"light"}}`, false)), "spell and level are not known")
	f.refused(use(f.item("Spell Scroll (Wish)", `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"wish","level":9}}`, false)), "Choose Wish among your spells to cast it from this scroll.")
	f.refused(use(f.item("Spell Scroll (Chronal Shift)", `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"chronal-shift","level":9}}`, false)), "does not play")
	// A Rogue that is not a Thief has no spell list.
	g := newThiefTable(t, 13, false)
	g.refused(use(g.item("Spell Scroll (Detect Magic)", detect, false)), "class's spell list")
	g.refused(use(scroll), "not one of your items")
	// Fast Hands does not read a scroll.
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: scroll.String() + ":fast-hands"}, "Utilize or Magic")
}
