package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// namedWeapons are the base weapon each named magic weapon is tried on, and
// the name it gets.
var namedWeapons = map[string]struct{ base, name string }{
	DefenderID:          {"longsword", "Defender Longsword"},
	DragonSlayerID:      {"greatsword", "Dragon Slayer Greatsword"},
	FlameTongueID:       {"spear", "Flame Tongue Spear"},
	FrostBrandID:        {"scimitar", "Frost Brand Scimitar"},
	GiantSlayerID:       {"battleaxe", "Giant Slayer Battleaxe"},
	HolyAvengerID:       {"longsword", "Holy Avenger Longsword"},
	MaceOfDisruptionID:  {"mace", "Mace of Disruption"},
	MaceOfSmitingID:     {"mace", "Mace of Smiting"},
	MaceOfTerrorID:      {"mace", "Mace of Terror"},
	NineLivesStealerID:  {"shortsword", "Nine Lives Stealer Shortsword"},
	ScimitarOfSpeedID:   {"scimitar", "Scimitar of Speed"},
	SwordOfLifeStealing: {"rapier", "Rapier of Life Stealing"},
	SwordOfSharpnessID:  {"greatsword", "Greatsword of Sharpness"},
	SwordOfWoundingID:   {"longsword", "Longsword of Wounding"},
	ViciousWeaponID:     {"longbow", "Vicious Longbow"},
	VorpalSwordID:       {"longsword", "Vorpal Longsword"},
	WeaponOfWarningID:   {"dagger", "Dagger of Warning"},
}

// #2357 I19-I22: a named weapon is its base weapon in the hand, and its bonus and
// magic work only for whoever is attuned to it, when it needs that.
func TestWeaponItemRecords(t *testing.T) {
	if len(namedWeapons) != len(weaponItems) {
		t.Fatalf("%d weapons tried, %d played", len(namedWeapons), len(weaponItems))
	}
	for family, tc := range namedWeapons {
		item := weaponItems[family]
		attuned, _ := ReadMagicItem(magicRecord(t, family, "standard", tc.base, true))
		loose := magicRecord(t, family, "standard", tc.base, false)
		if attuned.Name != tc.name || attuned.Base != tc.base || !IsWeaponItem(family) || attuned.NeedsAttunement() != item.attune || !strings.HasPrefix(attuned.Gives(), item.gives) {
			t.Errorf("%s: %+v gives %q", family, attuned, attuned.Gives())
		}
		if m, _ := ReadMagicItem(loose); strings.HasSuffix(m.Gives(), "; you must be attuned to it") != item.attune {
			t.Errorf("%s without attunement gives %q", family, m.Gives())
		}
		if got := WeaponBonus(magicRecord(t, family, "standard", tc.base, true)); got != item.bonus {
			t.Errorf("%s: +%d attuned", family, got)
		}
		want := item.bonus
		if item.attune {
			want = 0
		}
		if got := WeaponBonus(loose); got != want {
			t.Errorf("%s: %+d without attunement, want %+d", family, got, want)
		}
		if _, active := ActiveWeaponItem(loose); active == item.attune {
			t.Errorf("%s: works without attunement: %v", family, active)
		}
		weapon, known := LookupWeapon(tc.base)
		if hand, ok := ReadHandItem(loose); !known || !ok || hand.Weapon != weapon.ID {
			t.Errorf("%s in the hand: %+v", family, hand)
		}
	}
	if IsWeaponItem(MagicWeaponFamily) || IsWeaponItem("longsword") {
		t.Error("a +1 weapon has no magic of its own")
	}
	fighter, paladin := resourceBuild(t, "fighter", 5, 10).sheet(), resourceBuild(t, "paladin", 5, 10).sheet()
	if CanAttuneTo(fighter, HolyAvengerID) == "" || CanAttuneTo(paladin, HolyAvengerID) != "" || CanAttuneTo(fighter, DefenderID) != "" {
		t.Error("only a Paladin attunes to a Holy Avenger")
	}
}

// strikeWith attacks AC 10 with the item against a creature of this type.
func strikeWith(t *testing.T, sheet *CharacterSheet, family, kind string, faces ...int) *AttackReceipt {
	t.Helper()
	base := namedWeapons[family].base
	m, _ := ReadMagicItem(magicRecord(t, family, "standard", base, true))
	w, _ := LookupWeapon(base)
	dice := zeroFaces(faces)
	r, err := ResolveWeaponAttack(sheet, w, 10, IncomingAttack{MagicWeapon: WeaponItemBonus(family, kind), MagicItem: family}, &dice)
	if err != nil {
		t.Fatal(err)
	}
	r.WeaponItem = NewWeaponItem(m, "blade")
	if err := ApplyWeaponItem(r, w.Damage.Type, kind, &dice); err != nil {
		t.Fatal(err)
	}
	if len(dice) != 0 {
		t.Fatalf("%s against %q left the dice %v", family, kind, dice)
	}
	return r
}

// #2357 I19-I22: what each weapon adds to a hit. Its dice are doubled by a
// Critical Hit, its flat damage on a 20 is not, and a miss adds nothing.
func TestWeaponItemDamage(t *testing.T) {
	sheet := resourceBuild(t, "fighter", 5, 10).sheet()
	for name, tc := range map[string]struct {
		family, kind  string
		faces         []int
		extra, twenty int
		extraType     string
		twentyType    string
	}{
		"a Vicious Longbow":                    {ViciousWeaponID, "", []int{15, 4, 3, 5}, 8, 0, "piercing", ""},
		"a Dragon Slayer and a Dragon":         {DragonSlayerID, "dragon", []int{15, 1, 1, 2, 3, 4}, 9, 0, "slashing", ""},
		"a Dragon Slayer and a Beast":          {DragonSlayerID, "beast", []int{15, 1, 1}, 0, 0, "", ""},
		"a Dragon Slayer and an unknown thing": {DragonSlayerID, "", []int{15, 1, 1}, 0, 0, "", ""},
		"a Flame Tongue":                       {FlameTongueID, "", []int{15, 1, 2, 5}, 7, 0, "fire", ""},
		"a Frost Brand":                        {FrostBrandID, "", []int{15, 1, 6}, 6, 0, "cold", ""},
		"a Holy Avenger and a Fiend":           {HolyAvengerID, "fiend", []int{15, 1, 9, 10}, 19, 0, "radiant", ""},
		"a Holy Avenger's Critical Hit":        {HolyAvengerID, "undead", []int{20, 1, 1, 1, 2, 3, 4}, 10, 0, "radiant", ""},
		"a Mace of Disruption and an Undead":   {MaceOfDisruptionID, "undead", []int{15, 1, 2, 3}, 5, 0, "radiant", ""},
		"a Mace of Smiting":                    {MaceOfSmitingID, "beast", []int{20, 1, 1}, 0, 7, "", "bludgeoning"},
		"a Mace of Smiting and a Construct":    {MaceOfSmitingID, "construct", []int{20, 1, 1}, 0, 14, "", "bludgeoning"},
		"a Mace of Smiting's plain hit":        {MaceOfSmitingID, "construct", []int{15, 1}, 0, 0, "", ""},
		"a Rapier of Life Stealing":            {SwordOfLifeStealing, "", []int{20, 1, 1}, 0, 15, "", "necrotic"},
		"a Rapier of Life Stealing and Undead": {SwordOfLifeStealing, "undead", []int{20, 1, 1}, 0, 0, "", ""},
		"a Greatsword of Sharpness":            {SwordOfSharpnessID, "beast", []int{20, 1, 1, 1, 1}, 0, 14, "", "slashing"},
		"a Longsword of Wounding":              {SwordOfWoundingID, "beast", []int{15, 1, 4, 4}, 8, 0, "necrotic", ""},
		"a miss with a Vicious Longbow":        {ViciousWeaponID, "", []int{1}, 0, 0, "", ""},
		"a Defender":                           {DefenderID, "dragon", []int{20, 1, 1}, 0, 0, "", ""},
	} {
		r := strikeWith(t, sheet, tc.family, tc.kind, tc.faces...)
		own := r.Damage
		if want := sum(r.DamageDice) + r.DamageModifier; r.Outcome != "miss" && own != want {
			t.Errorf("%s: the weapon's own damage %d, want %d", name, own, want)
		}
		for i, part := range r.WeaponItem.Parts() {
			damage, kind := tc.extra, tc.extraType
			if i == 1 {
				damage, kind = tc.twenty, tc.twentyType
			}
			switch {
			case part == nil && damage == 0:
			case part == nil || part.Damage != damage || part.DamageType != kind:
				t.Errorf("%s: part %d is %+v, want %d %s", name, i, part, damage, kind)
			}
		}
		if cited := slices.Contains(r.SourceIDs, itemIdentityPrefix+tc.family); cited != (r.Outcome != "miss") {
			t.Errorf("%s: sources %v", name, r.SourceIDs)
		}
	}
	// The Mace of Smiting's bonus is +3 against a Construct.
	if a, b := strikeWith(t, sheet, MaceOfSmitingID, "construct", 15, 1), strikeWith(t, sheet, MaceOfSmitingID, "beast", 15, 1); a.Total != b.Total+2 || a.Damage != b.Damage+2 {
		t.Errorf("a Construct %+v, a Beast %+v", a, b)
	}
	var none *WeaponItemReceipt
	if none.Taken() != 0 || none.Parts() != nil || ApplyWeaponItem(nil, "", "", nil) != nil {
		t.Error("an ordinary weapon adds nothing")
	}
	taken := WeaponItemReceipt{Extra: &ExtraDamage{Taken: 3}, Twenty: &ExtraDamage{Taken: 4}}
	if taken.Taken() != 7 {
		t.Errorf("taken %d", taken.Taken())
	}
}

func sum(faces []int) int {
	total := 0
	for _, face := range faces {
		total += face
	}
	return total
}

// #2357 I22: a Vorpal Sword's 20 takes a head that is there to take, and deals 30
// Slashing damage otherwise.
func TestVorpalSwordSevers(t *testing.T) {
	sheet := resourceBuild(t, "fighter", 5, 10).sheet()
	if !SeversAt(strikeWith(t, sheet, VorpalSwordID, "beast", 20, 1, 1)) || SeversAt(strikeWith(t, sheet, VorpalSwordID, "beast", 19, 1)) || SeversAt(strikeWith(t, sheet, DefenderID, "beast", 20, 1, 1)) || SeversAt(nil) {
		t.Error("only a Vorpal Sword's 20 severs")
	}
	for name, tc := range map[string]struct {
		kind, size string
		immune     bool
		want       bool
	}{
		"a Beast":            {"beast", "large", false, true},
		"a Beast, no size":   {"beast", "", false, true},
		"a Huge Giant":       {"giant", "huge", false, false},
		"a Gargantuan one":   {"dragon", "gargantuan", false, false},
		"an Ooze":            {"ooze", "medium", false, false},
		"an unknown thing":   {"", "medium", false, false},
		"immune to Slashing": {"fiend", "medium", true, false},
	} {
		if got := Beheads(tc.kind, tc.size, tc.immune); got != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	r := strikeWith(t, sheet, VorpalSwordID, "ooze", 20, 1, 1)
	if ApplyVorpal(r); r.WeaponItem.Twenty == nil || r.WeaponItem.Twenty.Damage != 30 || r.WeaponItem.Twenty.DamageType != "slashing" {
		t.Errorf("an Ooze: %+v", r.WeaponItem)
	}
	ApplyVorpal(nil)
}

// #2357 I19, I22: a Frost Brand's Resistance and the light of a Mace of Disruption or a
// burning Flame Tongue are the holder's while attuned to it.
func TestHeldWeaponEffects(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	for _, attuned := range []bool{true, false} {
		brand := f.wornSheet(magicRecord(t, FrostBrandID, "standard", "longsword", attuned))
		if got := len(brand.Resistances) == 1 && brand.Resistances[0].DamageType == "fire" && brand.Resistances[0].Name == "Frost Brand Longsword"; got != attuned {
			t.Errorf("attuned %v: %+v", attuned, brand.Resistances)
		}
	}
	for name, tc := range map[string]struct {
		stats string
		want  []int
	}{
		"mace":               {`{"id":"a","srd521_item":"` + itemIdentityPrefix + `mace-of-disruption/variant/standard","srd521_base":"` + itemIdentityPrefix + `mace/variant/standard","srd521_attuned":true}`, []int{20, 20}},
		"mace not attuned":   {`{"id":"a","srd521_item":"` + itemIdentityPrefix + `mace-of-disruption/variant/standard","srd521_base":"` + itemIdentityPrefix + `mace/variant/standard"}`, nil},
		"burning sword":      {`{"id":"a","srd521_item":"` + itemIdentityPrefix + `flame-tongue/variant/standard","srd521_base":"` + itemIdentityPrefix + `longsword/variant/standard","srd521_attuned":true,"srd521_lit":true}`, []int{40, 40}},
		"sword not burning":  {`{"id":"a","srd521_item":"` + itemIdentityPrefix + `flame-tongue/variant/standard","srd521_base":"` + itemIdentityPrefix + `longsword/variant/standard","srd521_attuned":true}`, nil},
		"ring without light": {`{"id":"a","srd521_id":"ring-of-warmth","srd521_attuned":true}`, nil},
	} {
		var got []int
		for _, l := range HeldLights([]byte(`{"srd521_worn":[`+tc.stats+`]}`), 0) {
			got = append(got, l.Bright, l.Dim)
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// #2357 I20: only a Scimitar of Speed attacks with "+speed", and that attack is
// neither the Light property's nor a throw.
func TestSpeedAttackEntry(t *testing.T) {
	for entry, want := range map[string]bool{"blade+speed": true, "blade+speed+no-mastery": true, "blade+speed+knock-out": true, "blade+speed+light": false, "blade+nick+speed": false, "blade+speed+throw": false, "blade+speed+speed": false, "blade+speed+true-strike-radiant": false} {
		_, o, ok := ParseWeaponEntry(entry)
		if ok != want || ok && (!o.Speed || !o.OutsideAttack() || o.Extra()) {
			t.Errorf("%s: %+v %v", entry, o, ok)
		}
	}
	if SpeedAttackReason(&WeaponItemReceipt{Family: ScimitarOfSpeedID}) != "" || SpeedAttackReason(nil) == "" || SpeedAttackReason(&WeaponItemReceipt{Family: DefenderID}) == "" {
		t.Error("only a Scimitar of Speed has the Bonus Action attack")
	}
}

// #2357 I19: a Flame Tongue's magic works while it burns, for whoever is attuned
// to it.
func TestFlameTongueBurns(t *testing.T) {
	for name, tc := range map[string]struct {
		attuned, lit bool
		gives        string
	}{
		"burning":     {true, true, "it is burning"},
		"out":         {true, false, "it is not burning"},
		"not attuned": {false, true, "you must be attuned to it"},
	} {
		record := map[string]any{}
		if err := json.Unmarshal(magicRecord(t, FlameTongueID, "standard", "longsword", tc.attuned), &record); err != nil {
			t.Fatal(err)
		}
		record[ItemLitKey] = tc.lit
		raw, _ := json.Marshal(record)
		m, active := ActiveWeaponItem(raw)
		if active != (tc.attuned && tc.lit) || !m.Usable() || !strings.HasSuffix(m.Gives(), "; "+tc.gives) {
			t.Errorf("%s: active %v, %q", name, active, m.Gives())
		}
		facts, _ := DecodeItemRecord("blade", raw, true, true)
		stowed, _ := DecodeItemRecord("blade", raw, true, false)
		if (LightToggleReason(facts.ItemFacts) == "") != tc.attuned || LightToggleReason(stowed.ItemFacts) == "" {
			t.Errorf("%s: %q in the hand, %q stowed", name, LightToggleReason(facts.ItemFacts), LightToggleReason(stowed.ItemFacts))
		}
	}
}

// #2357: the storyteller gives a named weapon by name.
func TestWeaponGiftsNamed(t *testing.T) {
	for name, want := range map[string]struct {
		item, rarity, family string
	}{
		"Vicious Longsword":          {"Vicious Longsword", "rare", ViciousWeaponID},
		"a Dragon Slayer Greatsword": {"Dragon Slayer Greatsword", "rare", DragonSlayerID},
		"Longsword of Wounding":      {"Longsword of Wounding", "rare", SwordOfWoundingID},
		"Rapier of Life Stealing":    {"Rapier of Life Stealing", "rare", SwordOfLifeStealing},
		"the Mace of Disruption":     {"Mace of Disruption", "rare", MaceOfDisruptionID},
		"Flame Tongue Greatsword":    {"Flame Tongue Greatsword", "rare", FlameTongueID},
		"Scimitar of Speed":          {"Scimitar of Speed", "very rare", ScimitarOfSpeedID},
		"Vorpal Greatsword":          {"Vorpal Greatsword", "legendary", VorpalSwordID},
		"Longbow of Warning":         {"Longbow of Warning", "uncommon", WeaponOfWarningID},
	} {
		gift, found, err := MagicGiftNamed(name)
		if err != nil || !found || gift.Item.Name != want.item || gift.Rarity() != want.rarity || gift.Item.Family != want.family {
			t.Errorf("%s: %+v %v %v", name, gift, found, err)
			continue
		}
		raw, _ := json.Marshal(gift.Properties)
		if m, ok := ReadMagicItem(raw); !ok || m.Name != want.item || m.Base == "" {
			t.Errorf("%s: the record reads as %+v", name, m)
		}
	}
	// A sword needs a sword, and a family made from several weapons its weapon.
	for name, want := range map[string]string{"Vicious Weapon": "Vicious Longsword", "Vorpal Sword": "Vorpal Longsword", "Defender": "Defender Longsword"} {
		if _, _, err := MagicGiftNamed(name); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, name := range []string{"Vorpal Mace", "Flame Tongue Longbow", "Longbow of Sharpness", "Club of Disruption"} {
		if gift, found, _ := MagicGiftNamed(name); found {
			t.Errorf("%s: %+v", name, gift)
		}
	}
}
