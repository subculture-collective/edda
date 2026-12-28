package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const potionAction = "11111111-1111-4111-8111-111111111111"

func potionRecord(t *testing.T, family, variant string, extra map[string]any) []byte {
	t.Helper()
	record := map[string]any{"srd521_item": itemIdentityPrefix + family + "/variant/" + variant}
	for k, v := range extra {
		record[k] = v
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func drink(t *testing.T, properties []byte, now int, faces ...int) (Potion, *PotionEffect) {
	t.Helper()
	p, ok := ReadPotion(properties)
	if !ok {
		t.Fatalf("%s is no potion", properties)
	}
	dice := zeroFaces(faces)
	e, err := p.Drink(potionAction, now, &dice)
	if err != nil {
		t.Fatal(err)
	}
	if len(dice) != 0 {
		t.Errorf("%s left dice unrolled: %v", p.Name, dice)
	}
	return p, e
}

// #2357 I31, I32, I33: each potion and oil Edda plays is one of the catalogue's,
// says what it gives, and lasts as long as its description says.
func TestPotionCatalogue(t *testing.T) {
	for _, tc := range []struct {
		family, variant, name string
		extra                 map[string]any
		faces                 []int
		lasts                 int
		spell, choice, gives  string
	}{
		{PotionOfClimbingID, "standard", "Potion of Climbing", nil, nil, 3600, "", "", "Climb Speed"},
		{PotionOfDiminutionID, "standard", "Potion of Diminution", nil, []int{3}, 3 * 3600, EnlargeReduceSpell, ReduceChoice, "1d4 hours"},
		{PotionOfFlyingID, "standard", "Potion of Flying", nil, nil, 3600, FlySpell, "", "hover"},
		{PotionOfGaseousFormID, "standard", "Potion of Gaseous Form", nil, nil, 3600, GaseousFormSpell, "", "Bonus Action"},
		{PotionOfGiantStrengthID, "hill", "Potion of Hill Giant Strength", nil, nil, 3600, "", "", "Strength of 21"},
		{PotionOfGiantStrengthID, "frost-or-stone", "Potion of Frost or Stone Giant Strength", nil, nil, 3600, "", "", "Strength of 23"},
		{PotionOfGiantStrengthID, "fire", "Potion of Fire Giant Strength", nil, nil, 3600, "", "", "Strength of 25"},
		{PotionOfGiantStrengthID, "cloud", "Potion of Cloud Giant Strength", nil, nil, 3600, "", "", "Strength of 27"},
		{PotionOfGiantStrengthID, "storm", "Potion of Storm Giant Strength", nil, nil, 3600, "", "", "Strength of 29"},
		{PotionOfGrowthID, "standard", "Potion of Growth", nil, nil, 600, EnlargeReduceSpell, EnlargeChoice, "10 minutes"},
		{PotionOfHeroismID, "standard", "Potion of Heroism", nil, nil, 3600, BlessSpell, "", "10 Temporary Hit Points"},
		{PotionOfInvisibilityID, "standard", "Potion of Invisibility", nil, nil, 3600, InvisibilitySpell, "", "Invisible"},
		{PotionOfInvulnerabilityID, "standard", "Potion of Invulnerability", nil, nil, 60, "", "", "all damage"},
		{PotionOfResistanceID, "standard", "Potion of Resistance", nil, []int{4}, 3600, "", "force", "the type is rolled"},
		{PotionOfResistanceID, "standard", "Potion of Cold Resistance", map[string]any{"srd521_resistance": "cold"}, nil, 3600, "", "cold", "Cold damage"},
		{PotionOfSpeedID, "standard", "Potion of Speed", nil, nil, 0, "", "", "no lethargy"},
		{PotionOfVitalityID, "standard", "Potion of Vitality", nil, nil, 24 * 3600, "", "", "maximum"},
		{PotionOfWaterBreathingID, "standard", "Potion of Water Breathing", nil, nil, 0, "", "", "24 hours"},
		{ElixirOfHealthID, "standard", "Elixir of Health", nil, nil, 0, "", "", "contagion"},
		{OilOfSharpnessID, "standard", "Oil of Sharpness", nil, nil, 0, "", "", "+3 weapon"},
		{OilOfSlipperinessID, "standard", "Oil of Slipperiness", nil, nil, 0, "", "", "Freedom of Movement"},
	} {
		raw := potionRecord(t, tc.family, tc.variant, tc.extra)
		p, e := drink(t, raw, 500, tc.faces...)
		if p.Name != tc.name || !strings.Contains(p.Gives(), tc.gives) || p.SourceIDs()[0] != p.Source() {
			t.Errorf("%s/%s: %q gives %q, %v", tc.family, tc.variant, p.Name, p.Gives(), p.SourceIDs())
		}
		item, _ := ReadMagicItem(raw)
		if !item.Playable() || !item.Usable() || !strings.Contains(item.Gives(), p.Gives()) {
			t.Errorf("%s: playable %v, usable %v, gives %q", p.Name, item.Playable(), item.Usable(), item.Gives())
		}
		if tc.lasts == 0 {
			if e != nil {
				t.Errorf("%s leaves a record of its own: %+v", p.Name, e)
			}
			continue
		}
		if e == nil || e.StartedAt != 500 || e.ExpiresAt != 500+tc.lasts || e.Spell != tc.spell || e.Choice != tc.choice || !e.valid() {
			t.Errorf("%s: %+v", p.Name, e)
			continue
		}
		if cast := e.Cast("drinker"); cast.Spell != tc.spell || cast.Choice != tc.choice || cast.ExpiresAt != e.ExpiresAt || !slices.Equal(cast.RecipientIDs, []string{"drinker"}) {
			t.Errorf("%s as a cast: %+v", p.Name, cast)
		}
	}
	for name, raw := range map[string][]byte{
		"a healing potion":           potionRecord(t, healingPotionSlug, "greater", nil),
		"a Potion of Poison":         potionRecord(t, "potion-of-poison", "standard", nil),
		"a potion of no damage type": potionRecord(t, PotionOfResistanceID, "standard", map[string]any{"srd521_resistance": "slashing"}),
		"a typed potion of flying":   potionRecord(t, PotionOfFlyingID, "standard", map[string]any{"srd521_resistance": "fire"}),
		"a story object":             []byte(`{"kind":"potion"}`),
		"a cloak":                    magicRecord(t, CloakOfProtectionID, "standard", "", false),
	} {
		if p, ok := ReadPotion(raw); ok {
			t.Errorf("%s reads as %+v", name, p)
		}
	}
}

// Drinking the same potion again starts it over; another type of the same
// potion runs beside it. A record nothing could have written is refused.
func TestPotionRecords(t *testing.T) {
	_, fire := drink(t, potionRecord(t, PotionOfResistanceID, "standard", map[string]any{"srd521_resistance": "fire"}), 0)
	_, again := drink(t, potionRecord(t, PotionOfResistanceID, "standard", map[string]any{"srd521_resistance": "fire"}), 100)
	_, cold := drink(t, potionRecord(t, PotionOfResistanceID, "standard", map[string]any{"srd521_resistance": "cold"}), 100)
	live := AddPotionEffect(AddPotionEffect(AddPotionEffect(nil, *fire), *cold), *again)
	if len(live) != 2 || live[0].Choice != "cold" || live[1].ExpiresAt != 3700 {
		t.Fatalf("live: %+v", live)
	}
	stats := func(effects ...PotionEffect) []byte {
		raw, err := json.Marshal(map[string]any{PotionsKey: effects})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if got, err := DecodePotionEffects(stats(live...)); err != nil || !slices.Equal(got, live) {
		t.Errorf("decoded %+v, %v", got, err)
	}
	if got, err := DecodePotionEffects(nil); err != nil || got != nil {
		t.Errorf("no stats: %+v, %v", got, err)
	}
	for name, change := range map[string]func(*PotionEffect){
		"another potion":  func(e *PotionEffect) { e.Potion = "potion-of-longevity" },
		"no action":       func(e *PotionEffect) { e.ID = "x" },
		"no type":         func(e *PotionEffect) { e.Choice = "" },
		"another type":    func(e *PotionEffect) { e.Choice = "slashing" },
		"a spell":         func(e *PotionEffect) { e.Spell = FlySpell },
		"ended before it": func(e *PotionEffect) { e.ExpiresAt = e.StartedAt },
		"kept elsewhere":  func(e *PotionEffect) { e.Potion, e.Choice = PotionOfWaterBreathingID, "" },
	} {
		bad := *fire
		change(&bad)
		if _, err := DecodePotionEffects(stats(bad)); err == nil {
			t.Errorf("%s was accepted: %+v", name, bad)
		}
	}
	if _, err := DecodePotionEffects([]byte(`{"srd521_potions":"none"}`)); err == nil {
		t.Error("a list that is no list was accepted")
	}
}

// What a live potion changes on the sheet.
func TestPotionsOnTheSheet(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	own := f.sheet()
	with := func(properties ...[]byte) *CharacterSheet {
		t.Helper()
		var live []PotionEffect
		for _, raw := range properties {
			_, e := drink(t, raw, 0)
			live = AddPotionEffect(live, *e)
		}
		sheet, err := Project(f.stats(map[string]any{PotionsKey: live}), f.level, f.hp, f.hp, f.xp)
		if err != nil {
			t.Fatal(err)
		}
		return sheet
	}
	strong := with(potionRecord(t, PotionOfGiantStrengthID, "fire", nil))
	if s := strong.Abilities["strength"]; s.Score != 25 || s.Modifier.Value != 7 {
		t.Errorf("Strength: %+v", s)
	}
	if got, want := strong.Skills["athletics"].Value, own.Skills["athletics"].Value+4; got != want {
		t.Errorf("Athletics %d, want %d", got, want)
	}
	if !slices.ContainsFunc(strong.Capabilities, func(c Capability) bool {
		return c.ID == "potion:potion-of-giant-strength/fire" && strings.Contains(c.Label, "Potion of Fire Giant Strength: a Strength of 25")
	}) {
		t.Errorf("capabilities: %+v", strong.Capabilities)
	}
	hill, _ := ReadPotion(potionRecord(t, PotionOfGiantStrengthID, "hill", nil))
	if hill.Reason(own) != "" || !strings.Contains(hill.Reason(strong), "already 25") {
		t.Errorf("reasons: %q, %q", hill.Reason(own), hill.Reason(strong))
	}
	both := with(potionRecord(t, PotionOfGiantStrengthID, "fire", nil), potionRecord(t, PotionOfGiantStrengthID, "hill", nil))
	if both.Abilities["strength"].Score != 25 {
		t.Errorf("two potions: %+v", both.Abilities["strength"])
	}

	resists := func(s *CharacterSheet) (types []string) {
		for _, r := range s.Resistances {
			types = append(types, r.DamageType)
		}
		return types
	}
	if got := resists(with(potionRecord(t, PotionOfResistanceID, "standard", map[string]any{"srd521_resistance": "acid"}))); !slices.Equal(got, []string{"acid"}) {
		t.Errorf("a Potion of Acid Resistance: %v", got)
	}
	if got := resists(with(potionRecord(t, PotionOfInvulnerabilityID, "standard", nil))); len(got) != 13 || !slices.Contains(got, "slashing") || !slices.Contains(got, "force") {
		t.Errorf("a Potion of Invulnerability: %v", got)
	}

	vital := with(potionRecord(t, PotionOfVitalityID, "standard", nil))
	if got := vital.HitDice(&zeroFaces{}).Intn(10); got != 9 {
		t.Errorf("a Hit Point Die under a Potion of Vitality rolls %d", got+1)
	}
	if got := own.HitDice(&zeroFaces{4}).Intn(10); got != 3 {
		t.Errorf("a Hit Point Die rolls %d", got+1)
	}
	if _, err := Project(f.stats(map[string]any{PotionsKey: []map[string]any{{"id": "x"}}}), f.level, f.hp, f.hp, f.xp); err == nil {
		t.Error("a sheet with a broken potion record loaded")
	}
}

// A Beast's Strength isn't the drinker's.
func TestPotionOfGiantStrengthInWildShape(t *testing.T) {
	f := resourceBuild(t, "druid", 5, 10)
	_, e := drink(t, potionRecord(t, PotionOfGiantStrengthID, "storm", nil), 0)
	sheet, err := Project(f.stats(map[string]any{PotionsKey: []PotionEffect{*e}}), f.level, f.hp, f.hp, f.xp)
	if err != nil {
		t.Fatal(err)
	}
	if sheet.Abilities["strength"].Score != 29 {
		t.Fatalf("Strength %+v", sheet.Abilities["strength"])
	}
	setAsideWornItems(sheet)
	if own := f.sheet(); sheet.Abilities["strength"].Score != own.Abilities["strength"].Score || sheet.Skills["athletics"].Value != own.Skills["athletics"].Value {
		t.Errorf("set aside: %+v, Athletics %+v", sheet.Abilities["strength"], sheet.Skills["athletics"])
	}
}

// An Oil of Sharpness turns a nonmagical Melee weapon that cuts or pierces into
// a +3 one of its kind.
func TestOilOfSharpnessWeapons(t *testing.T) {
	bought := func(slug string) []byte {
		return []byte(`{"srd521_item":"` + EquipmentIdentityForSlug(slug) + `"}`)
	}
	for name, tc := range map[string]struct {
		raw  []byte
		want bool
	}{
		"longsword":    {bought("longsword"), true},
		"spear":        {bought("spear"), true},
		"dagger":       {[]byte(`{"srd521_id":"dagger"}`), true},
		"warhammer":    {bought("warhammer"), false},
		"longbow":      {bought("longbow"), false},
		"+1 longsword": {magicRecord(t, MagicWeaponFamily, "plus-1", "longsword", false), false},
		"chain mail":   {bought("chain-mail"), false},
		"no equipment": {[]byte(`{}`), false},
	} {
		if got := Coatable(tc.raw); got != tc.want {
			t.Errorf("%s: coatable %v", name, got)
		}
		keys, ok := SharpenedKeys(tc.raw)
		if ok != tc.want {
			t.Errorf("%s: %v", name, keys)
		}
		if !ok {
			continue
		}
		var record map[string]any
		_ = json.Unmarshal(tc.raw, &record)
		for k, v := range keys {
			record[k] = v
		}
		raw, _ := json.Marshal(record)
		item, magic := ReadMagicItem(raw)
		weapon, hand := HandWeapon(raw)
		before, _ := HandWeapon(tc.raw)
		if !magic || item.Bonus != 3 || !hand || weapon.ID != before.ID || Coatable(raw) {
			t.Errorf("%s coated: %+v %+v", name, item, weapon)
		}
	}
}

func TestPotionGifts(t *testing.T) {
	for name, want := range map[string]struct {
		item, rarity string
		level        int
	}{
		"Potion of Climbing":             {"Potion of Climbing", "common", 1},
		"Potion of Resistance":           {"Potion of Resistance", "uncommon", 1},
		"Potion of Fire Resistance":      {"Potion of Fire Resistance", "uncommon", 1},
		"Potion of Hill Giant Strength":  {"Potion of Hill Giant Strength", "uncommon", 1},
		"potion of stone giant strength": {"Potion of Frost or Stone Giant Strength", "rare", 5},
		"Potion of Storm Giant Strength": {"Potion of Storm Giant Strength", "legendary", 17},
		"Potion of Speed":                {"Potion of Speed", "very rare", 11},
		"Elixir of Health":               {"Elixir of Health", "rare", 5},
		"Oil of Sharpness":               {"Oil of Sharpness", "very rare", 11},
		"Potion of Longevity":            {"Potion of Longevity", "very rare", 11},
		"Philter of Love":                {"Philter of Love", "uncommon", 1},
	} {
		gift, found, err := MagicGiftNamed(name)
		if err != nil || !found || gift.Item.Name != want.item || gift.Rarity() != want.rarity || gift.FromLevel() != want.level || gift.Permanent() {
			t.Errorf("%s: %+v %v %v", name, gift, found, err)
			continue
		}
		raw, _ := json.Marshal(gift.Properties)
		if p, ok := ReadPotion(raw); !ok || p.Name != want.item {
			t.Errorf("%s gives %s", name, raw)
		}
	}
	if _, _, err := MagicGiftNamed("Potion of Giant Strength"); err == nil || !strings.Contains(err.Error(), "Potion of Hill Giant Strength") {
		t.Errorf("no giant named: %v", err)
	}
	if _, _, err := MagicGiftNamed("Rod of Lordly Might"); err == nil || !strings.Contains(err.Error(), "doesn't play") {
		t.Errorf("a rod that Edda doesn't play: %v", err)
	}
	named := PlayedMagicItems()
	for _, name := range []string{"Potion of Flying", "Oil of Slipperiness", "Elixir of Health", "Belt or Potion of Hill Giant Strength"} {
		if !strings.Contains(named, name) {
			t.Errorf("the give_item tool doesn't name %s", name)
		}
	}
}

func TestPotionSpells(t *testing.T) {
	for spell, want := range map[string]bool{FlySpell: true, GaseousFormSpell: true, InvisibilitySpell: true, EnlargeReduceSpell: true, BlessSpell: false, HasteSpell: false} {
		if PotionSpell(spell) != want {
			t.Errorf("%s: %v", spell, !want)
		}
	}
}
