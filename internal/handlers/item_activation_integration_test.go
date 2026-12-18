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

// itemStages are the writes an item use makes after the item row.
var itemStages = [][2]string{{"items", "UPDATE"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}, {"campaigns", "UPDATE"}}

// newThiefTable is the isolated Rogue of level, a Thief when thief is set.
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
	// Use Magic Device rolls 2: the charge is spent (3 to 2).
	got := f.itemOnce(srd521.ItemUse, wand.String(), []int{2}, itemStages...)
	if got.Wand == nil || got.Wand.ChargesBefore != 3 || got.Wand.ChargesAfter != 2 || got.Wand.Charge.Roll != 2 || got.MagicSensed == nil || *got.MagicSensed || got.Action != srd521.ActionMagic || f.itemProperty(wand, srd521.ItemChargesKey) != "2" {
		t.Fatalf("wand: %+v", got)
	}
	// A 6 saves it.
	if r := receiptAs[srd521.ItemReceipt](t, f.act(srd521.ItemUse, wand.String(), uuid.Nil, 6)); !r.Wand.Charge.Conserved || r.Wand.ChargesAfter != 2 {
		t.Fatalf("conserved: %+v", r.Wand)
	}
	// Fast Hands takes it with the Bonus Action.
	if r := receiptAs[srd521.ItemReceipt](t, f.act(srd521.ItemUse, wand.String()+":fast-hands", uuid.Nil, 1)); !r.FastHands || r.Action != "bonus" || r.Wand.ChargesAfter != 1 {
		t.Fatalf("fast hands: %+v", r)
	}
	f.exec(`UPDATE items SET properties=properties||'{"srd521_charges":0}' WHERE id=$1`, wand)
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: wand.String()}, "no charges")
	// A Long Rest from 23:00 passes dawn: the wand regains 1d3 (2).
	f.exec(`UPDATE campaign_time SET day=1,hour=23,minute=0,second=0 WHERE campaign_id=$1`, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.LongRest})
	long := receiptAs[srd521.EffectReceipt](t, f.roll(f.request(p, uuid.Nil), 2))
	if len(long.ItemRecharges) != 1 || long.ItemRecharges[0].EventID != "dawn:2" || long.ItemRecharges[0].Die != 2 || long.ItemRecharges[0].After != 2 || f.itemProperty(wand, srd521.ItemChargesKey) != "2" {
		t.Fatalf("dawn: %+v", long.ItemRecharges)
	}
	if !strings.Contains(f.itemProperty(wand, srd521.ItemRechargedKey), "dawn:2") {
		t.Fatal("the dawn was not recorded")
	}
	// A wand that is not held, and a wand in an encounter, are refused.
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, wand)
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: wand.String()}, "hold the wand")
	// Without Fast Hands there is no Bonus Action use.
	g := newThiefTable(t, 13, false)
	other := g.item("Wand of Magic Detection", `{"srd521_id":"wand-of-magic-detection"}`, true)
	g.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: other.String() + ":fast-hands"}, "Fast Hands")
	// A Rogue without Use Magic Device rolls nothing and spends the charge.
	if r := receiptAs[srd521.ItemReceipt](t, g.act(srd521.ItemUse, other.String(), uuid.Nil)); r.Wand.Charge.Roll != 0 || r.Wand.ChargesAfter != 2 {
		t.Fatalf("no device: %+v", r.Wand)
	}
}

// #1126, #1127, #1139, #1146: in an encounter the Signal Whistle takes the
// Utilize action, or the Bonus Action with Fast Hands, and the Ring of
// Jumping casts Jump with the Bonus Action. The wand waits for the encounter
// to end.
func TestIntegrationItemsInAnEncounter(t *testing.T) {
	f := newThiefTable(t, 9, true)
	whistle := f.item("Signal Whistle", `{"srd521_id":"signal-whistle"}`, false)
	jumping := f.item("Ring of Jumping", `{"srd521_id":"ring-of-jumping","srd521_attuned":true}`, true)
	wand := f.item("Wand of Magic Detection", `{"srd521_id":"wand-of-magic-detection"}`, true)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: wand.String()}, "outside encounters")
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

// #1133, #1135, #1142, #1143: a Spell Scroll casts its spell with no slot. The
// Thief reads a level 1 scroll reliably and a higher one with Intelligence
// (Arcana) against 10 + its level; anyone else needs the spell on their class
// list. The scroll is used up.
func TestIntegrationSpellScrolls(t *testing.T) {
	f := newThiefTable(t, 13, true)
	detect := f.item("Spell Scroll (Detect Magic)", `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"detect-magic","level":1}}`, false)
	got := f.itemOnce(srd521.ItemUse, detect.String(), nil, itemStages...)
	if got.Scroll == nil || !got.Scroll.Cast || !got.Scroll.Consumed || got.Scroll.Check != nil || got.Scroll.CastAbility != "intelligence" || got.MagicSensed == nil || f.number(`SELECT quantity FROM items WHERE id=$1`, detect) != 0 {
		t.Fatalf("detect magic: %+v", got)
	}
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: detect.String()}, "not one of your items")
	// The Aid scroll: Intelligence (Arcana) DC 12 rolls 9.
	aid := f.item("Spell Scroll (Aid)", `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"aid","level":2}}`, false)
	hp, maxHP := f.hp(), f.number(`SELECT max_hp FROM player_characters WHERE id=$1`, f.actor)
	got = f.itemOnce(srd521.ItemUse, aid.String(), []int{9}, append(itemStages, [2]string{"player_characters", "UPDATE"})...)
	if got.Scroll == nil || !got.Scroll.Cast || got.Scroll.CheckDC != 12 || got.Aid == nil || f.hp() != hp+5 || f.number(`SELECT max_hp FROM player_characters WHERE id=$1`, f.actor) != maxHP+5 {
		t.Fatalf("aid: %+v", got)
	}
	// A spell Edda doesn't play is refused before any roll.
	fireball := f.item("Spell Scroll (Fireball)", `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"fireball","level":3}}`, false)
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: fireball.String()}, "does not play")
	// A Rogue that is not a Thief has no spell list.
	g := newThiefTable(t, 13, false)
	other := g.item("Spell Scroll (Detect Magic)", `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"detect-magic","level":1}}`, false)
	g.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: other.String()}, "class's spell list")
	// Fast Hands does not read a scroll.
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: fireball.String() + ":fast-hands"}, "Utilize or Magic")
}

// #1134: the Thief's Use Magic Device casts Light from a level-zero Spell
// Scroll. The scroll provides the spell, so the Rogue does not gain learned
// spells, prepared spells, or a Spellcasting feature.
func TestIntegrationThiefScrollLight(t *testing.T) {
	f := newThiefTable(t, 13, true)
	const facts = `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"light","level":0}}`
	scroll := f.item("Spell Scroll (Light)", facts, false)
	torch := f.item("Torch", `{}`, false)
	big := f.item("Statue", `{"size":"huge"}`, false)
	missing := f.item("Unknown scroll", `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"light"}}`, false)
	g := newThiefTable(t, 12, true)
	foreign := g.item("Spell Scroll (Light)", facts, false)
	g.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: foreign.String() + ":light-blue"}, "Use Magic Device")
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: foreign.String() + ":light-blue"}, "not one of your items")
	for _, entry := range []string{scroll.String(), scroll.String() + ":light-invalid", scroll.String() + ":light-blue:fast-hands", scroll.String() + ":light-blue:ritual", torch.String() + ":light-blue", missing.String() + ":light-blue"} {
		f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: entry}, "")
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.ItemUse, EntryID: scroll.String() + ":light-blue"})
	if !p.Available || len(p.Targets) == 0 || p.Targets[0].ID == uuid.Nil || !strings.Contains(strings.Join(p.Options, " "), "no slot or components") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("scroll Light preview: %+v", p)
	}
	if !slices.ContainsFunc(p.Targets, func(target game.ActionTarget) bool { return target.ID == torch }) {
		t.Fatalf("Torch missing from Light targets: %+v", p.Targets)
	}
	// The preview does not grant a generic spellcasting sheet entry.
	if sheet := f.sheet(); sheet.Spellcasting != nil {
		t.Fatal("scroll Light granted the Rogue spellcasting")
	}
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: scroll.String() + ":light-blue", SlotLevel: 1}, "Choose one of your items")

	for _, id := range []uuid.UUID{uuid.Nil, f.actor, scroll, big, foreign} {
		if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, f.request(p, id)); err == nil || campaignSnapshot(t, f.campaign) != before {
			t.Fatal("ineligible Light target accepted or wrote state")
		}
	}
	request := f.request(p, torch)
	f.rollsBack(request, nil, append(itemStages, [2]string{"player_characters", "UPDATE"})...)
	request, result := f.races(request)
	f.replays(request, result)
	got := receiptAs[srd521.ItemReceipt](t, result)
	if got.Scroll == nil || got.Scroll.CastAbility != "intelligence" || got.Scroll.Check != nil || !got.Scroll.Cast || !got.Scroll.Consumed || got.Light == nil || got.Light.After == nil || got.Light.After.Color != "blue" || got.Light.After.ItemID != torch.String() || got.Light.After.ID != request.ActionID.String() || f.number(`SELECT quantity FROM items WHERE id=$1`, scroll) != 0 {
		t.Fatalf("scroll Light receipt: %+v", got)
	}
	if !slices.Contains(got.SourceIDs, "srd-5.2.1:content/items/spell-scroll") || !slices.Contains(got.SourceIDs, "srd-5.2.1:content/spells/light") {
		t.Fatalf("scroll Light sources: %+v", got.SourceIDs)
	}
	if s := f.sheet(); s.Spellcasting != nil || s.Light == nil || *s.Light != *got.Light.After || s.LightItem != "Torch" {
		t.Fatalf("reloaded light: %+v, item %q", s.Light, s.LightItem)
	}
	f.conditions(`{"incapacitated":true}`)
	f.refused(game.ActionIntent{Kind: srd521.DismissLight}, "Incapacitated")
	if s := f.sheet(); s.Light == nil || *s.Light != *got.Light.After {
		t.Fatal("Incapacitated ended Light")
	}
	f.conditions(`{}`)
	f.act(srd521.CoverLight, "", uuid.Nil)
	if s := f.sheet(); s.Light == nil || !s.Light.Covered || s.Spellcasting != nil {
		t.Fatal("cover did not survive reload")
	}
	f.act(srd521.UncoverLight, "", uuid.Nil)
	dismiss := f.previewIntent(game.ActionIntent{Kind: srd521.DismissLight})
	if !dismiss.Available || len(dismiss.Costs) != 0 {
		t.Fatalf("dismissal: %+v", dismiss)
	}
	request, result = f.races(f.request(dismiss, uuid.Nil))
	f.replays(request, result)
	if s := f.sheet(); s.Light != nil || s.Spellcasting != nil {
		t.Fatal("dismissal left light or spellcasting")
	}
}
