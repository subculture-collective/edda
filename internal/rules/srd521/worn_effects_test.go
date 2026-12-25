package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// magicRecord is a record of the item, attuned to when it needs that.
func magicRecord(t *testing.T, family, variant, base string, attuned bool) []byte {
	t.Helper()
	record := map[string]any{"srd521_item": itemIdentityPrefix + family + "/variant/" + variant, "srd521_attuned": attuned}
	if base != "" {
		record["srd521_base"] = itemIdentityPrefix + base + "/variant/standard"
	}
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ReadMagicItem(raw); !ok {
		t.Fatalf("%s is no magic item", raw)
	}
	return raw
}

func (f *featureBuild) wearingStats(items ...[]byte) []byte {
	f.t.Helper()
	worn := make([]map[string]any, len(items))
	for i, raw := range items {
		if err := json.Unmarshal(raw, &worn[i]); err != nil {
			f.t.Fatal(err)
		}
		worn[i]["id"] = fmt.Sprint("item-", i)
	}
	return f.stats(map[string]any{WornItemsKey: worn})
}

func (f *featureBuild) wornSheet(items ...[]byte) *CharacterSheet {
	f.t.Helper()
	sheet, err := Project(f.wearingStats(items...), f.level, f.hp, f.hp, f.xp)
	if err != nil {
		f.t.Fatal(err)
	}
	return sheet
}

// #2357 I16, I28, I36, I37, I48: what each worn or carried item changes on the
// sheet and in a roll, and nothing without the attunement it needs.
func TestWornEffects(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	own := f.sheet()
	mode := func(s *CharacterSheet, check Check) string {
		t.Helper()
		check.Conditions = &Conditions{}
		r, err := ResolveCheck(s, check, Difficulty{Value: 10}, &zeroFaces{10, 10})
		if err != nil {
			t.Fatal(err)
		}
		return r.PlayerReceipt().Mode
	}
	total := func(s *CharacterSheet, check Check) int {
		t.Helper()
		v, _, err := CheckModifier(s, check)
		if err != nil {
			t.Fatal(err)
		}
		return v.Value
	}
	skill := func(name string) Check {
		ability, _ := AbilityForSkill(name)
		return Check{Kind: AbilityCheck, Ability: ability, Skill: name}
	}
	sight := skill("perception")
	sight.Senses.Sight = true

	luck := f.wornSheet(magicRecord(t, LuckstoneID, "standard", "", true))
	for _, check := range []Check{skill("athletics"), skill("arcana"), {Kind: AbilityCheck, Ability: "strength"}, {Kind: SavingThrow, Ability: "wisdom"}} {
		if got, want := total(luck, check), total(own, check)+1; got != want {
			t.Errorf("a Luckstone gives %s %s %s %+d, want %+d", check.Kind, check.Ability, check.Skill, got, want)
		}
	}
	if luck.PassivePerception.Value.Value != own.PassivePerception.Value.Value+1 || luck.Defenses["initiative"].Value != own.Defenses["initiative"].Value+1 || luck.Abilities["strength"].Modifier.Value != own.Abilities["strength"].Modifier.Value {
		t.Errorf("a Luckstone: passive %+v, Initiative %+v", luck.PassivePerception.Value, luck.Defenses["initiative"])
	}

	boots, eagle := f.wornSheet(magicRecord(t, BootsOfElvenkindID, "standard", "", false)), f.wornSheet(magicRecord(t, EyesOfTheEagleID, "standard", "", false))
	stone := f.wornSheet(magicRecord(t, IounStoneID, "awareness", "", true))
	for name, tc := range map[string]struct {
		sheet *CharacterSheet
		check Check
		want  string
	}{
		"boots and Stealth":              {boots, skill("stealth"), "advantage"},
		"boots and Acrobatics":           {boots, skill("acrobatics"), "ordinary"},
		"eagle eyes and sight":           {eagle, sight, "advantage"},
		"eagle eyes and hearing":         {eagle, skill("perception"), "ordinary"},
		"a stone of Awareness":           {stone, skill("perception"), "advantage"},
		"a stone of Awareness and sight": {stone, sight, "advantage"},
		"nothing worn":                   {own, sight, "ordinary"},
	} {
		if got := mode(tc.sheet, tc.check); got != tc.want {
			t.Errorf("%s: %s", name, got)
		}
	}
	if advantage, _ := InitiativeCircumstances(stone, Conditions{}); !slices.Equal(advantage, []string{"Ioun Stone of Awareness"}) || stone.PassivePerception.Value.Value != own.PassivePerception.Value.Value+5 {
		t.Errorf("a stone of Awareness: %v, passive %d", advantage, stone.PassivePerception.Value.Value)
	}

	gloves := f.wornSheet(magicRecord(t, GlovesOfThieveryID, "standard", "", false))
	if gloves.Skills["sleight-of-hand"].Value != own.Skills["sleight-of-hand"].Value+5 || gloves.Skills["stealth"].Value != own.Skills["stealth"].Value {
		t.Errorf("gloves: %+v", gloves.Skills["sleight-of-hand"])
	}
	night := magicRecord(t, GogglesOfNightID, "standard", "", false)
	if s := f.wornSheet(night); len(s.Senses) != 1 || s.Senses[0].Feet != 60 || WornDarkvision(f.wearingStats(night), 0) != 60 || WornDarkvision(f.stats(nil), 0) != 0 {
		t.Errorf("goggles: %+v", s.Senses)
	}
	if s := f.wornSheet(magicRecord(t, RingOfSwimmingID, "standard", "", false)); s.SwimSpeed != 40 {
		t.Errorf("the ring swims %d feet", s.SwimSpeed)
	}
	for variant, ability := range map[string]string{"agility": "dexterity", "insight": "wisdom", "intellect": "intelligence", "leadership": "charisma", "strength": "strength"} {
		if s := f.wornSheet(magicRecord(t, IounStoneID, variant, "", true)); s.Abilities[ability].Score != own.Abilities[ability].Score+2 || s.Saves[ability].Value != own.Saves[ability].Value+1 {
			t.Errorf("a stone of %s: %+v", variant, s.Abilities[ability])
		}
	}
	strong := resourceBuild(t, "fighter", 5, 10)
	strong.build.Abilities["strength"] = 19
	if s := strong.wornSheet(magicRecord(t, IounStoneID, "strength", "", true)); s.Abilities["strength"].Score != 20 {
		t.Errorf("a stone of Strength raises 19 to %d", s.Abilities["strength"].Score)
	}

	periapt := f.wearingStats(magicRecord(t, PeriaptAgainstPoison, "standard", "", true))
	for to, want := range map[string]string{"poison": "Periapt of Proof against Poison", ConditionPoisoned: "Periapt of Proof against Poison", "fire": "", ConditionProne: ""} {
		if got, _ := WornImmunity(periapt, to, 0); got != want {
			t.Errorf("immune to %s by %q", to, got)
		}
	}
	if got, _ := WornImmunity(f.wearingStats(magicRecord(t, BroochOfShieldingID, "standard", "", true)), MagicMissileSpell, 0); got != "Brooch of Shielding" {
		t.Errorf("immune to Magic Missile by %q", got)
	}
	for family, damage := range map[string]string{BroochOfShieldingID: "force", BootsOfWinterlandsID: "cold"} {
		if s := f.wornSheet(magicRecord(t, family, "standard", "", true)); len(s.Resistances) != 1 || s.Resistances[0].DamageType != damage || strings.Contains(s.Resistances[0].Ends, "put it away") {
			t.Errorf("%s resists %+v", family, s.Resistances)
		}
	}

	// Without attunement an item that needs it changes nothing.
	for key := range wornEffects {
		family, variant, _ := strings.Cut(key, "/")
		if variant == "" {
			variant = "standard"
		}
		m, ok := MagicItem{}, false
		if listing, err := MagicListingFor(itemIdentityPrefix + family + "/variant/" + variant); err == nil && !listing.NeedsBase() {
			m, ok = ReadMagicItem(magicRecord(t, family, variant, "", false))
		}
		if !ok || !m.NeedsAttunement() {
			continue
		}
		if m.Gives() == "" || !strings.HasSuffix(m.Gives(), "; you must be attuned to it") {
			t.Errorf("%s gives %q", key, m.Gives())
		}
		a, _ := json.Marshal(f.wornSheet(magicRecord(t, family, variant, "", false)))
		b, _ := json.Marshal(own)
		if string(a) != string(b) {
			t.Errorf("%s works without attunement", key)
		}
	}
}

// #2357 I17: magic armor and Shields that change more than the Armor Class.
func TestWornArmorEffects(t *testing.T) {
	f := completeProgressionWizard(t, 5)
	dress := func(armor string, shield bool, family, base string) *CharacterSheet {
		t.Helper()
		f.build.Armor, f.build.Shield, f.build.Features.ArmorClass = armor, shield, 0
		if family == "" {
			return f.wornSheet()
		}
		return f.wornSheet(magicRecord(t, family, "standard", base, false))
	}
	plain, chain := dress("chain-mail", false, "", ""), dress("chain-mail", false, ElvenChainID, "chain-mail")
	if len(plain.Hindered("strength", "")) == 0 || len(chain.Hindered("strength", "")) != 0 || chain.CastReason() != "" || chain.Defenses["armor-class"].Value != plain.Defenses["armor-class"].Value+1 || len(chain.Hindered("dexterity", "stealth")) == 0 {
		t.Errorf("Elven Chain: %v, AC %+v", chain.ArmorPenalties, chain.Defenses["armor-class"])
	}
	f.build.Abilities["strength"] = 10
	plain, mithral := dress("plate-armor", false, "", ""), dress("plate-armor", false, MithralArmorID, "plate-armor")
	if len(plain.ArmorPenalties) != 3 || len(mithral.ArmorPenalties) != 1 || !strings.Contains(mithral.ArmorPenalties[0], "no training") || mithral.Speed != nil || plain.Speed == nil {
		t.Errorf("Mithral: %v at %+v, plain %v at %+v", mithral.ArmorPenalties, mithral.Speed, plain.ArmorPenalties, plain.Speed)
	}
	if s := dress("plate-armor", false, AdamantineArmorID, "plate-armor"); s.NoCriticalHits() != "Adamantine Plate Armor" || plain.NoCriticalHits() != "" {
		t.Errorf("Adamantine: %q", s.NoCriticalHits())
	}
	// Another suit in the pack does nothing.
	if s := dress("chain-mail", false, AdamantineArmorID, "plate-armor"); s.NoCriticalHits() != "" {
		t.Errorf("armor that isn't worn: %q", s.NoCriticalHits())
	}
	if s := dress("none", true, SentinelShieldID, "shield"); !slices.Contains(first(InitiativeCircumstances(s, Conditions{})), "Sentinel Shield") {
		t.Errorf("Sentinel Shield: %+v", s.itemAdvantage)
	}
	for name, want := range map[string]string{"Mithral Chain Mail": MithralArmorID, "Adamantine Half Plate Armor": AdamantineArmorID, "Elven Chain": ElvenChainID, "Elven Chain Shirt": ElvenChainID, "Dwarven Plate": DwarvenPlateID, "Sentinel Shield": SentinelShieldID, "Glamoured Studded Leather": GlamouredLeatherID, "Ioun Stone of Agility": IounStoneID, "Luckstone": LuckstoneID} {
		if gift, found, err := MagicGiftNamed(name); err != nil || !found || gift.Item.Family != want {
			t.Errorf("%s: %v %v %q", name, err, found, gift.Item.Name)
		}
	}

	for _, target := range []IncomingAttack{{NoCritical: "Adamantine Plate Armor"}, {NoCritical: "Adamantine Plate Armor", CriticalOnHit: "you are Unconscious"}, {}} {
		r, err := resolveAttackRoll("srd-5.2.1", "Claw", Value{Value: 4}, 2, 6, "slashing", 30, target, &zeroFaces{20, 3, 4})
		if err != nil {
			t.Fatal(err)
		}
		if soft := target.NoCritical != ""; (r.Outcome == "hit") != soft || (len(r.DamageDice) == 1) != soft || strings.Contains(r.RollNote(), "Adamantine Plate Armor turns the Critical Hit into a normal hit.") != soft || r.AutoCritical != "" {
			t.Errorf("%+v: %+v", target, r)
		}
	}
}

func first(a, _ []string) []string { return a }
