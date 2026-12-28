//go:build integration

package handlers_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
)

// magic gives the actor a magic item of any kind, as the storyteller or a
// purchase saves it.
func (f *featureTable) magic(name, kind, rarity, properties string) uuid.UUID {
	f.t.Helper()
	id := f.item(name, properties, false)
	f.exec(`UPDATE items SET item_type=$2,rarity=$3 WHERE id=$1`, id, kind, rarity)
	return id
}

func boughtMagic(family, variant, base string) string {
	properties := map[string]any{"srd521_item": itemVariant(family, variant), "srd521_acquisition": map[string]any{"kind": "purchase", "receipt": uuid.New()}}
	if base != "" {
		properties["srd521_base"] = itemVariant(base, "standard")
	}
	encoded, err := json.Marshal(properties)
	if err != nil {
		panic(err)
	}
	return string(encoded)
}

func (f *featureTable) wear(item uuid.UUID) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.EquipmentEquip, EntryID: item.String()}
}

func (f *featureTable) takeOff(item uuid.UUID) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.EquipmentRemove, EntryID: item.String()}
}

func (f *featureTable) armorClass() int {
	f.t.Helper()
	return f.sheet().Defenses["armor-class"].Value
}

// A magic item that is no armor is put on and taken off with the equipment
// actions, takes no time, and gives nothing until its wearer is attuned to it.
func TestIntegrationWearingAMagicItem(t *testing.T) {
	f := newThiefTable(t, 5, false)
	cloak := f.magic("Grey Cloak", "misc", "uncommon", `{"srd521_id":"cloak-of-protection"}`)
	other := f.magic("Cloak of Protection", "misc", "uncommon", boughtMagic("cloak-of-protection", "standard", ""))
	ac, save := f.armorClass(), f.sheet().Saves["wisdom"].Value

	f.refused(f.takeOff(cloak), "aren't wearing")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(f.wear(cloak))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "You aren't attuned to it yet") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, itemStages...)
	request, result := f.races(request)
	f.replays(request, result)
	r := receiptAs[srd521.EquipmentReceipt](t, result)
	if r.Name != "Cloak of Protection" || r.EquippedBefore || !r.EquippedAfter || r.ACBefore != ac || r.ACAfter != ac || r.TimeAfter != r.TimeBefore {
		t.Fatalf("receipt: %+v", r)
	}
	f.refused(f.wear(cloak), "already wearing")
	f.refused(f.wear(other), "Take off the Cloak of Protection first")
	f.act(srd521.ItemAttune, cloak.String(), uuid.Nil)
	if s := f.sheet(); s.Defenses["armor-class"].Value != ac+1 || s.Saves["wisdom"].Value != save+1 {
		t.Fatalf("attuned: AC %d save %d", s.Defenses["armor-class"].Value, s.Saves["wisdom"].Value)
	}
	r = receiptAs[srd521.EquipmentReceipt](t, f.act(srd521.EquipmentRemove, cloak.String(), uuid.Nil))
	if r.ACBefore != ac+1 || r.ACAfter != ac || f.armorClass() != ac || f.itemProperty(cloak, srd521.ItemAttunedKey) != "true" {
		t.Fatalf("taken off: %+v", r)
	}

	// Two cloaks can't be worn, but a cloak and a ring can. A bought ring works
	// like a given one, and its Resistance halves the damage.
	f.act(srd521.EquipmentEquip, other.String(), uuid.Nil)
	ring := f.magic("Ring of Fire Resistance", "misc", "rare", `{"srd521_id":"ring-of-resistance","srd521_resistance":"fire"}`)
	f.act(srd521.EquipmentEquip, ring.String(), uuid.Nil)
	if s := f.sheet(); len(s.Resistances) != 1 || s.Resistances[0].DamageType != "fire" || s.Resistances[0].Name != "Ring of Fire Resistance" {
		t.Fatalf("resistances: %+v", s.Resistances)
	}
	// Nothing else on the character moved: the record goes with the item.
	f.exec(`DELETE FROM items WHERE id=$1`, ring)
	if s := f.sheet(); len(s.Resistances) != 0 {
		t.Fatalf("the ring is gone, its Resistance isn't: %+v", s.Resistances)
	}
	if got := f.number(`SELECT jsonb_array_length(stats->'srd521_worn') FROM player_characters WHERE id=$1`, f.actor); got != 1 {
		t.Fatalf("%d worn items", got)
	}
}

// Items that set an ability score, and Bracers of Defense, change every value
// that follows from it.
func TestIntegrationScoreItemsAndBracers(t *testing.T) {
	f := newThiefTable(t, 5, false)
	plain := f.sheet()
	headband := f.magic("Headband of Intellect", "misc", "uncommon", `{"srd521_id":"headband-of-intellect"}`)
	belt := f.magic("Belt of Hill Giant Strength", "misc", "rare", boughtMagic("belt-of-giant-strength", "hill", ""))
	for _, id := range []uuid.UUID{headband, belt} {
		f.act(srd521.EquipmentEquip, id.String(), uuid.Nil)
		f.act(srd521.ItemAttune, id.String(), uuid.Nil)
	}
	s := f.sheet()
	if s.Abilities["intelligence"].Score != 19 || s.Abilities["strength"].Score != 21 || s.Saves["intelligence"].Value-plain.Saves["intelligence"].Value != 4-plain.Abilities["intelligence"].Modifier.Value || s.Skills["athletics"].Value-plain.Skills["athletics"].Value != 5-plain.Abilities["strength"].Modifier.Value {
		t.Fatalf("scores: %+v, saves %+v", s.Abilities, s.Saves)
	}
	// Bracers of Defense add 2 while no armor is worn.
	bracers := f.magic("Bracers of Defense", "misc", "rare", `{"srd521_id":"bracers-of-defense"}`)
	ac := f.armorClass()
	f.act(srd521.EquipmentEquip, bracers.String(), uuid.Nil)
	f.act(srd521.ItemAttune, bracers.String(), uuid.Nil)
	if got := f.armorClass(); got != ac+2 {
		t.Fatalf("bracers: AC %d, want %d", got, ac+2)
	}
}

// Magic armor and a magic Shield are put on like the ones they are made from,
// with their bonus on top.
func TestIntegrationMagicArmor(t *testing.T) {
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,armor}','"none"'),'{srd521,shield}','false') WHERE id=$1`, f.actor)
	mail := f.magic("Armor, +2 (Chain Mail)", "armor", "very-rare", boughtMagic("armor-1-2-or-3", "plus-2", "chain-mail"))
	shield := f.magic("+1 Shield", "armor", "uncommon", `{"srd521_id":"shield","srd521_item":"`+itemVariant("shield-1-2-or-3", "plus-1")+`","srd521_base":"`+itemVariant("shield", "standard")+`"}`)
	unarmored := f.armorClass()
	r := receiptAs[srd521.EquipmentReceipt](t, f.act(srd521.EquipmentEquip, mail.String(), uuid.Nil))
	defense := r.ACAfter - 18
	if r.Name != "+2 Chain Mail" || r.ACBefore != unarmored || defense < 0 || defense > 1 || r.TimeAfter-r.TimeBefore != 600 || f.armorClass() != r.ACAfter {
		t.Fatalf("+2 Chain Mail: %+v", r)
	}
	r = receiptAs[srd521.EquipmentReceipt](t, f.act(srd521.EquipmentEquip, shield.String(), uuid.Nil))
	if r.Name != "+1 Shield" || r.ACAfter-r.ACBefore != 3 || f.armorClass() != r.ACAfter {
		t.Fatalf("+1 Shield: %+v", r)
	}
	worn := r.ACAfter
	r = receiptAs[srd521.EquipmentReceipt](t, f.act(srd521.EquipmentRemove, mail.String(), uuid.Nil))
	if r.ACBefore != worn || r.ACAfter != unarmored+3 {
		t.Fatalf("mail off: %+v", r)
	}
}

// A +1, +2 or +3 weapon adds its bonus to the attack roll and the damage roll.
func TestIntegrationMagicWeapon(t *testing.T) {
	f := newMasteryTable(t, "Greatsword", "Longsword", "Javelin")
	sword := f.equip("longsword", "Longsword")
	plain := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, sword.String()+"+no-mastery", f.target, 15, 4))
	f.act("combat-end-turn", "", uuid.Nil, 1)
	f.exec(`UPDATE items SET rarity='rare',properties=$2::jsonb WHERE id=$1`, sword, boughtMagic("weapon-1-2-or-3", "plus-2", "longsword"))
	p := f.previewIntent(attackIntent(sword, "no-mastery"))
	if !p.Available || p.Modifier == nil {
		t.Fatalf("preview: %+v", p)
	}
	got := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, sword.String()+"+no-mastery", f.target, 15, 4))
	if got.Total-plain.Total != 2 || got.Damage-plain.Damage != 2 {
		t.Fatalf("+2 Longsword: attack %d damage %d, plain attack %d damage %d", got.Total, got.Damage, plain.Total, plain.Damage)
	}
}

// A greater, superior or supreme potion heals with its own dice.
func TestIntegrationStrongerHealingPotions(t *testing.T) {
	f := newThiefTable(t, 11, false)
	potion := f.magic("Potion of Healing (superior)", "consumable", "rare", `{"srd521_id":"potion-of-healing","srd521_item":"`+itemVariant("potion-of-healing", "superior")+`"}`)
	f.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, f.actor)
	p := f.previewIntent(game.ActionIntent{Kind: srd521.ConsumableUse, EntryID: potion.String()})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "8d4 + 8") {
		t.Fatalf("preview: %+v", p)
	}
	r := receiptAs[srd521.HealingReceipt](t, f.act(srd521.ConsumableUse, potion.String(), f.actor, 1, 2, 3, 4, 1, 2, 3, 4))
	if len(r.Dice) != 8 || r.RolledHealing != 28 || r.HPAfter != 29 || r.Item != "Potion of Healing (superior)" {
		t.Fatalf("healing: %+v", r)
	}
}

// The inventory tells the clients what a magic item does and how it is used.
func TestIntegrationInventoryShowsMagicItems(t *testing.T) {
	f := newThiefTable(t, 5, false)
	cloak := f.magic("Cloak of Protection", "misc", "uncommon", boughtMagic("cloak-of-protection", "standard", ""))
	sword := f.magic("Weapon, +1 (Longsword)", "weapon", "uncommon", boughtMagic("weapon-1-2-or-3", "plus-1", "longsword"))
	rope := f.item("Rope", `{"srd521_id":"rope"}`, false)
	characters := &handlers.CharacterHandlers{Queries: statedb.New(testPool), Pool: testPool, Logger: log.New(io.Discard)}
	router := chi.NewRouter()
	router.Get("/campaigns/{id}/character/inventory", characters.GetCharacterInventory)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/campaigns/"+f.campaign.String()+"/character/inventory", nil))
	var items []api.ItemResponse
	if recorder.Code != http.StatusOK {
		t.Fatalf("inventory: %d %s", recorder.Code, recorder.Body)
	}
	f.must(json.Unmarshal(recorder.Body.Bytes(), &items))
	found := map[string]api.ItemResponse{}
	for _, item := range items {
		found[item.ID] = item
	}
	if m := found[cloak.String()].MagicItem; m == nil || m.ID != "cloak-of-protection" || !m.Worn || m.Held || !m.NeedsAttunement || m.Attuned || !strings.HasPrefix(m.Gives, "+1 to Armor Class") || !found[cloak.String()].CanChangeArmor {
		t.Errorf("cloak: %+v", found[cloak.String()])
	}
	if m := found[sword.String()].MagicItem; m == nil || !m.Held || m.Worn || m.NeedsAttunement {
		t.Errorf("sword: %+v", found[sword.String()])
	}
	if m := found[rope.String()].MagicItem; m != nil {
		t.Errorf("rope: %+v", m)
	}
}

// The storyteller gives magic items Edda plays, by rarity and one lasting item
// for each character level, and takes back one the character isn't using.
func TestIntegrationStoryGivesMagicItems(t *testing.T) {
	f := newPurseFixture(t)
	turn := f.say("What is in the chest?", tells("A blade lies on black cloth.", gives("+1 Longsword", 1), gives("Greater Healing Potion", 2)))
	if len(turn.AppliedToolCalls) != 2 {
		t.Fatalf("applied: %v", applied(turn))
	}
	sword := f.has("+1 Longsword")
	if len(sword) != 1 || sword[0].itemType != "weapon" || f.itemRarity(sword[0].id) != "uncommon" {
		t.Fatalf("sword: %+v", sword)
	}
	item, ok := srd521.ReadMagicItem([]byte(sword[0].properties))
	if !ok || item.Bonus != 1 || item.Slug() != "longsword" {
		t.Fatalf("sword record: %+v %s", item, sword[0].properties)
	}
	if data := resultOf(t, turn, domain.GiveItemTool); data["gives"] == nil {
		t.Errorf("the storyteller isn't told what it gave: %v", data)
	}
	for name, c := range map[string]struct {
		call llm.ToolCall
		want string
	}{
		"a second lasting item": {gives("Cloak of Protection", 1), "one for each level"},
		"too rare":              {gives("Bracers of Defense", 1), "level 5 or higher"},
		"too many potions":      {gives("Greater Healing Potion", 3), "at most 2"},
		"kills its holder":      {gives("Talisman of Ultimate Evil", 1), "takes 8d6 Necrotic damage at the touch"},
		"not played":            {gives("Candle of Invocation", 1), "doesn't play"},
		"as a story object":     {uses(domain.GiveItemTool, map[string]any{"name": "Cloak of Protection", "description": "Grey wool.", "reason": "Found"}), "give it as equipment"},
	} {
		t.Run(name, func(t *testing.T) {
			f.refused(c.call)
			if heard := strings.Join(f.model.heard, ""); !strings.Contains(heard, c.want) {
				t.Errorf("the storyteller heard %s", heard)
			}
		})
	}
	f.exec(`UPDATE player_characters SET level=2 WHERE id=$1`, f.actor)
	f.say("And the cloak on the hook?", tells("It is yours.", gives("Cloak of Protection", 1)))
	cloak := f.has("Cloak of Protection")[0].id
	f.exec(`UPDATE items SET properties=properties||'{"srd521_attuned":true}' WHERE id=$1`, cloak)
	f.refused(takes("Cloak of Protection", 1))
	f.exec(`UPDATE items SET properties=properties-'srd521_attuned' WHERE id=$1`, cloak)
	f.say("I leave the cloak and the blade.", tells("He takes both.", takes("Cloak of Protection", 1), takes("+1 Longsword", 1)))
	if len(f.has("Cloak of Protection"))+len(f.has("+1 Longsword")) != 0 {
		t.Fatal("not taken")
	}
}

func (f *storyFixture) itemRarity(item uuid.UUID) (rarity string) {
	f.t.Helper()
	f.must(testPool.QueryRow(f.t.Context(), `SELECT rarity FROM items WHERE id=$1`, item).Scan(&rarity))
	return rarity
}
