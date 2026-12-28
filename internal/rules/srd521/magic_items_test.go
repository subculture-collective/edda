package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func magicProperties(t *testing.T, id, item, base string, extra map[string]any) []byte {
	t.Helper()
	record := map[string]any{"srd521_id": id}
	if item != "" {
		record["srd521_item"] = itemIdentityPrefix + item
	}
	if base != "" {
		record["srd521_base"] = EquipmentIdentityForSlug(base)
	}
	for key, value := range extra {
		record[key] = value
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Each record is read as the item it names, and one whose identities disagree
// as none.
func TestReadMagicItem(t *testing.T) {
	fire := map[string]any{ItemResistanceKey: "fire"}
	for name, tc := range map[string]struct {
		raw    []byte
		want   string
		slug   string
		bonus  int
		gives  string
		attune bool
	}{
		"a weapon":             {magicProperties(t, "longsword", "weapon-1-2-or-3/variant/plus-1", "longsword", nil), "+1 Longsword", "longsword", 1, "+1 to attack and damage rolls", false},
		"a bought weapon":      {magicProperties(t, "", "weapon-1-2-or-3/variant/plus-3", "dagger", nil), "+3 Dagger", "dagger", 3, "+3 to attack", false},
		"armor":                {magicProperties(t, "chain-mail", "armor-1-2-or-3/variant/plus-2", "chain-mail", nil), "+2 Chain Mail", "chain-mail", 2, "+2 to Armor Class", false},
		"a Shield":             {magicProperties(t, "shield", "shield-1-2-or-3/variant/plus-1", "shield", nil), "+1 Shield", "shield", 1, "beside the Shield's own +2", false},
		"armor of resistance":  {magicProperties(t, "chain-mail", "armor-of-resistance/variant/standard", "chain-mail", fire), "Chain Mail of Fire Resistance", "chain-mail", 0, "Resistance to Fire damage", true},
		"a ring of resistance": {magicProperties(t, "ring-of-resistance", "", "", fire), "Ring of Fire Resistance", "ring-of-resistance", 0, "Resistance to Fire damage", false},
		"a belt":               {magicProperties(t, "belt-of-giant-strength", "belt-of-giant-strength/variant/frost-or-stone", "", nil), "Belt of Frost or Stone Giant Strength", "belt-of-giant-strength", 0, "Strength is 23", true},
		"a cloak":              {magicProperties(t, CloakOfProtectionID, "", "", nil), "Cloak of Protection", CloakOfProtectionID, 0, "+1 to Armor Class and saving throws", true},
		"bracers":              {magicProperties(t, BracersOfDefenseID, "", "", nil), "Bracers of Defense", BracersOfDefenseID, 0, "no armor and no Shield", true},
		"a potion":             {magicProperties(t, healingPotionSlug, "potion-of-healing/variant/superior", "", nil), "Potion of Healing (superior)", healingPotionSlug, 0, "8d4 + 8", false},
		"a wand":               {magicProperties(t, MissileWandID, "", "", nil), "Wand of Magic Missiles", MissileWandID, 0, "7 charges", false},
	} {
		m, ok := ReadMagicItem(tc.raw)
		if !ok || m.Name != tc.want || m.Slug() != tc.slug || m.Bonus != tc.bonus || m.NeedsAttunement() != tc.attune || !m.Playable() || !strings.Contains(m.Gives(), tc.gives) {
			t.Errorf("%s: %v %+v %q", name, ok, m, m.Gives())
		}
	}
	for name, raw := range map[string][]byte{
		"ordinary gear":     magicProperties(t, "longsword", "", "", nil),
		"another base":      magicProperties(t, "longsword", "weapon-1-2-or-3/variant/plus-1", "dagger", nil),
		"another item":      magicProperties(t, CloakOfProtectionID, "ring-of-protection/variant/standard", "", nil),
		"a Shield as armor": magicProperties(t, "shield", "armor-1-2-or-3/variant/plus-1", "shield", nil),
		"no item":           []byte(`{"srd521_story_item":true}`),
		"not JSON":          []byte(`[`),
	} {
		if m, ok := ReadMagicItem(raw); ok {
			t.Errorf("%s: %+v", name, m)
		}
	}
	// Edda names an item it doesn't play, and says it doesn't.
	if m, ok := ReadMagicItem(magicProperties(t, "amulet-of-the-planes", "", "", nil)); !ok || m.Playable() || m.Gives() != "" {
		t.Errorf("%v %+v", ok, m)
	}
	if m, ok := ReadMagicItem(magicProperties(t, "ring-of-resistance", "", "", nil)); !ok || m.Playable() {
		t.Errorf("a ring with no damage type: %v %+v", ok, m)
	}
}

func TestMagicItemsInTheHand(t *testing.T) {
	sword := magicProperties(t, "longsword", "weapon-1-2-or-3/variant/plus-2", "longsword", nil)
	if item, ok := ReadHandItem(sword); !ok || item.Name != "+2 Longsword" || item.Weapon != "longsword" || item.Focus != "" {
		t.Errorf("%v %+v", ok, item)
	}
	if WeaponBonus(sword) != 2 || WeaponBonus([]byte(`{"srd521_id":"longsword"}`)) != 0 {
		t.Error("weapon bonus")
	}
	if item, ok := ReadHandItem([]byte(`{"srd521_id":"wand-of-magic-missiles"}`)); !ok || item.Weapon != "" || item.Focus != FocusArcane || item.Name != "Wand of Magic Missiles" {
		t.Errorf("%v %+v", ok, item)
	}
	if _, ok := ReadHandItem([]byte(`{"srd521_id":"cloak-of-protection"}`)); ok {
		t.Error("a cloak in the hand")
	}
	record, ok := DecodeItemRecord("w", []byte(`{"srd521_id":"wand-of-magic-missiles"}`), true, true)
	if !ok || !record.Held || record.Worn || record.Charges == nil || *record.Charges != MissileWandMax {
		t.Errorf("%v %+v", ok, record)
	}
	record, ok = DecodeItemRecord("a", magicProperties(t, "chain-mail", "armor-of-resistance/variant/standard", "chain-mail", map[string]any{ItemResistanceKey: "cold"}), true, true)
	if !ok || record.ID != ArmorOfResistanceID || !record.Worn || record.Name != "Chain Mail of Cold Resistance" || !Attunable(record.ID) || Attunable("chain-mail") {
		t.Errorf("%v %+v", ok, record)
	}
}

func fighterWearing(t *testing.T, armor string, shield bool, items ...map[string]any) *CharacterSheet {
	t.Helper()
	stats := statsWith(t, "fighter1.json", nil)
	var envelope map[string]json.RawMessage
	var build map[string]any
	if err := json.Unmarshal(stats, &envelope); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(envelope["srd521"], &build); err != nil {
		t.Fatal(err)
	}
	build["armor"], build["shield"] = armor, shield
	for i, item := range items {
		item["id"] = string(rune('a' + i))
	}
	stats, err := json.Marshal(map[string]any{"srd521": build, WornItemsKey: items})
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := Project(stats, 1, 12, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

func wornItemMap(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	item := map[string]any{}
	if err := json.Unmarshal(raw, &item); err != nil {
		t.Fatal(err)
	}
	return item
}

// Magic armor and a magic Shield add their bonus only to the armor and Shield
// the character wears, and the bracers only without either.
func TestWornArmorBonuses(t *testing.T) {
	mail := func() map[string]any {
		return wornItemMap(t, magicProperties(t, "chain-mail", "armor-1-2-or-3/variant/plus-1", "chain-mail", nil))
	}
	shield := func() map[string]any {
		return wornItemMap(t, magicProperties(t, "shield", "shield-1-2-or-3/variant/plus-2", "shield", nil))
	}
	ac := func(armor string, shielded bool, items ...map[string]any) int {
		t.Helper()
		return fighterWearing(t, armor, shielded, items...).Defenses["armor-class"].Value
	}
	plain, shielded, bare := ac("chain-mail", false), ac("chain-mail", true), ac("none", false)
	if got := ac("chain-mail", false, mail()); got != plain+1 {
		t.Errorf("+1 Chain Mail: %d, plain %d", got, plain)
	}
	if got := ac("chain-mail", true, mail(), shield()); got != shielded+3 {
		t.Errorf("both: %d, plain %d", got, shielded)
	}
	if got := ac("none", false, mail(), shield()); got != bare {
		t.Errorf("not worn: %d, plain %d", got, bare)
	}
	if got := ac("none", false, attunedItem(BracersOfDefenseID)); got != bare+2 {
		t.Errorf("bracers: %d, plain %d", got, bare)
	}
	if got := ac("chain-mail", false, attunedItem(BracersOfDefenseID)); got != plain {
		t.Errorf("bracers over armor: %d, plain %d", got, plain)
	}
	if got, want := ac("none", true, attunedItem(BracersOfDefenseID)), ac("none", true); got != want {
		t.Errorf("bracers beside a Shield: %d, plain %d", got, want)
	}
}

// The highest score an item sets counts, and Resistance names the item.
func TestWornScoresAndResistance(t *testing.T) {
	f := rogueBuild(t, 3)
	belt := wornItemMap(t, magicProperties(t, GiantStrengthBeltID, GiantStrengthBeltID+"/variant/hill", "", map[string]any{"srd521_attuned": true}))
	ring := map[string]any{"srd521_id": RingOfResistanceID, ItemResistanceKey: "cold"}
	sheet := f.wearing(attunedItem(GauntletsOfOgrePowerID), belt, ring, attunedItem(HeadbandID))
	if sheet.Abilities["strength"].Score != 21 || sheet.Abilities["strength"].Modifier.Value != 5 || sheet.ownScore("strength") != 10 || sheet.Abilities["intelligence"].Score != 19 {
		t.Errorf("%+v %+v", sheet.Abilities["strength"], sheet.Abilities["intelligence"])
	}
	i := slices.IndexFunc(sheet.Resistances, func(r ResistanceSource) bool { return r.DamageType == "cold" })
	if i < 0 || sheet.Resistances[i].Validate() != nil || sheet.Resistances[i].Name != "Ring of Cold Resistance" {
		t.Errorf("%+v", sheet.Resistances)
	}
	// A reduction lowers the character's own score, which the belt covers.
	receipt, err := ResolveAbilityReduction(sheet, 3, 0, nil, AbilityReduction{ID: "drain", Source: "srd-5.2.1:content/monsters/shadow", Ability: "strength", Amount: 4})
	if err != nil || receipt.ScoreBefore != 10 || receipt.ScoreAfter != 6 {
		t.Errorf("%v %+v", err, receipt)
	}
	setAsideWornItems(sheet)
	plain := f.sheet()
	if sheet.Abilities["strength"].Score != 10 || sheet.Saves["strength"].Value != plain.Saves["strength"].Value || sheet.Skills["athletics"].Value != plain.Skills["athletics"].Value || sheet.Abilities["intelligence"].Modifier.Value != plain.Abilities["intelligence"].Modifier.Value || len(sheet.Resistances) != len(plain.Resistances) {
		t.Errorf("set aside: %+v", sheet.Abilities)
	}
}

func TestWithWorn(t *testing.T) {
	f := rogueBuild(t, 3)
	f.build.Features.ArmorClass = 14
	raw, _ := json.Marshal(attunedItem(CloakOfProtectionID))
	on, err := WithWorn(f.stats(nil), "cloak", raw, true)
	if err != nil {
		t.Fatal(err)
	}
	again, err := WithWorn(on, "cloak", raw, true)
	if err != nil {
		t.Fatal(err)
	}
	off, err := WithWorn(again, "cloak", raw, false)
	if err != nil || strings.Contains(string(off), WornItemsKey) {
		t.Fatalf("%v %s", err, off)
	}
	for name, tc := range map[string]struct {
		stats []byte
		ac    int
	}{"on": {on, 15}, "twice": {again, 15}, "off": {off, 14}} {
		if sheet, err := Project(tc.stats, 3, f.hp, f.hp, f.xp); err != nil || sheet.Defenses["armor-class"].Value != tc.ac {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestHealingPotions(t *testing.T) {
	for variant, want := range map[string]string{"": "2d4 + 2", "greater": "4d4 + 4", "superior": "8d4 + 8", "supreme": "10d4 + 20"} {
		item := ""
		if variant != "" {
			item = "potion-of-healing/variant/" + variant
		}
		p, ok := ReadHealingPotion(magicProperties(t, healingPotionSlug, item, "", nil))
		if !ok || p.Heals() != want {
			t.Errorf("%q: %v %+v", variant, ok, p)
		}
	}
	const bought = "srd-5.2.1:content/items/potion-of-healing/variant/greater"
	greater, ok := ReadHealingPotion([]byte(`{"srd521_item":"` + bought + `"}`))
	if !ok || greater.Heals() != "4d4 + 4" {
		t.Errorf("a bought potion: %v %+v", ok, greater)
	}
	if _, ok := ReadHealingPotion([]byte(`{"srd521_item":"srd-5.2.1:content/items/potion-of-speed/variant/standard"}`)); ok {
		t.Error("a Potion of Speed heals")
	}
	r, err := ResolveHealingPotion(greater, 1, 50, &attackDice{values: []int{3, 3, 3, 3}})
	if err != nil || r.Healing != 20 || len(r.Dice) != 4 || r.Item != "Potion of Healing (greater)" {
		t.Errorf("%v %+v", err, r)
	}
}

// A magic weapon or armor weighs what it is made from. The source lists no
// weight for other magic items, so they count as nothing, and every Potion of
// Healing weighs what the basic one does.
func TestMagicItemWeight(t *testing.T) {
	mail, err := CargoWeight(CargoRecord{Identity: EquipmentIdentityForSlug("chain-mail"), ListedUnit: true, Quantity: 1})
	if err != nil {
		t.Fatal(err)
	}
	basic, err := CargoWeight(CargoRecord{Identity: EquipmentIdentityForSlug("potion-of-healing"), ListedUnit: true, Quantity: 2})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]Pounds{"+2 Chain Mail": mail, "Cloak of Protection": WholePounds(0), "Greater Healing Potion": basic, "Supreme Healing Potion": basic} {
		gift, found, err := MagicGiftNamed(name)
		if err != nil || !found {
			t.Fatalf("%s: %v", name, err)
		}
		quantity := 1
		if want == basic {
			quantity = 2
		}
		if got, known := gift.Item.Weight(quantity); !known || got != want {
			t.Errorf("%s: %v (known %t), want %v", name, got, known, want)
		}
	}
}
