package srd521

import (
	"testing"
)

// faceDice returns each listed face once, for a die of any size.
type faceDice struct{ faces []int }

func (d *faceDice) Intn(n int) int {
	if len(d.faces) == 0 || d.faces[0] > n {
		panic("unexpected dice request")
	}
	f := d.faces[0]
	d.faces = d.faces[1:]
	return f - 1
}

func TestTemporaryHitPointsAbsorbDamageFirst(t *testing.T) {
	// False Life with 2d4 = 5 gives 9 (14 with a level 2 slot).
	if FalseLifeAmount(5, 1) != 9 || FalseLifeAmount(5, 2) != 14 {
		t.Fatalf("False Life: %d %d", FalseLifeAmount(5, 1), FalseLifeAmount(5, 2))
	}
	pool, offer, r, err := GrantTempHP(nil, 9, SourceID(FalseLifeSpell), 0)
	if err != nil || pool.Amount != 9 || offer != nil || r.Kept != KeptNew || r.Before != 0 {
		t.Fatalf("grant: %+v %+v %v", pool, r, err)
	}
	// 7 damage leaves 2 and no damage carries over; 5 more takes the 2 and
	// carries 3 to Hit Points.
	pool, absorbed := AbsorbTempHP(pool, 7)
	if pool.Amount != 2 || absorbed != 7 {
		t.Fatalf("7 damage: %+v %d", pool, absorbed)
	}
	pool, absorbed = AbsorbTempHP(pool, 5)
	if pool != nil || absorbed != 2 {
		t.Fatalf("5 damage: %+v %d", pool, absorbed)
	}
	// The source's example: 5 Temporary Hit Points and 7 damage lose the pool
	// and 2 Hit Points.
	five := &TempHP{Amount: 5, Source: TempHPSource}
	if left, absorbed := AbsorbTempHP(five, 7); left != nil || 7-absorbed != 2 || five.Amount != 5 {
		t.Fatalf("example: %+v %d", left, absorbed)
	}
	if left, absorbed := AbsorbTempHP(nil, 7); left != nil || absorbed != 0 {
		t.Fatal("no pool absorbed damage")
	}
}

func TestTemporaryHitPointsNeverStack(t *testing.T) {
	ten := &TempHP{Amount: 10, Source: SourceID(FalseLifeSpell), GrantedAt: 5}
	// Holding 10 and receiving 12 or 8 changes nothing yet: the grant waits as
	// an offer, and the creature decides which pool to keep.
	for _, amount := range []int{12, 8, 10} {
		pool, offer, r, err := GrantTempHP(ten, amount, tirelessSource, 9)
		if err != nil || pool != ten || offer == nil || offer.Amount != amount || offer.Source != tirelessSource || offer.GrantedAt != 9 || r.Kept != KeptPending || r.Before != 10 || r.After != 10 {
			t.Fatalf("receiving %d: %+v %+v %+v %v", amount, pool, offer, r, err)
		}
	}
	offer := &TempHP{Amount: 12, Source: tirelessSource, GrantedAt: 9}
	// Replacing takes 12, never 22; keeping holds 10, even though it is lower.
	if pool, r, err := ChooseTempHP(ten, offer, TempHPReplace); err != nil || pool.Amount != 12 || pool.Source != tirelessSource || r.Kept != KeptNew || r.Held != 10 || r.Offered != 12 || r.After != 12 {
		t.Fatalf("replace: %+v %+v %v", pool, r, err)
	}
	if pool, r, err := ChooseTempHP(ten, offer, TempHPKeep); err != nil || pool != ten || r.Kept != KeptOld || r.After != 10 {
		t.Fatalf("keep: %+v %+v %v", pool, r, err)
	}
	// A lower offer can still replace a higher pool: the creature chooses.
	if pool, _, err := ChooseTempHP(ten, &TempHP{Amount: 3, Source: tirelessSource}, TempHPReplace); err != nil || pool.Amount != 3 {
		t.Fatalf("lower replace: %+v %v", pool, err)
	}
	// Damage spent the held pool meanwhile: keeping holds none.
	if pool, r, err := ChooseTempHP(nil, offer, TempHPKeep); err != nil || pool != nil || r.Held != 0 || r.After != 0 {
		t.Fatalf("keep spent: %+v %+v %v", pool, r, err)
	}
	for name, c := range map[string]struct {
		current, offer *TempHP
		choice         string
	}{"no offer": {ten, nil, TempHPKeep}, "unknown choice": {ten, offer, "both"}, "add": {ten, offer, "add"}, "forged offer": {ten, &TempHP{Amount: 5, Source: "homebrew"}, TempHPReplace}} {
		if _, _, err := ChooseTempHP(c.current, c.offer, c.choice); err == nil {
			t.Errorf("%s chosen", name)
		}
	}
	// A pool can exceed the Hit Point maximum; nothing caps it here.
	if pool, _, _, err := GrantTempHP(nil, 500, tirelessSource, 0); err != nil || pool.Amount != 500 {
		t.Fatal("a large pool was capped")
	}
	for name, grant := range map[string]TempHP{"zero": {0, tirelessSource, 0}, "untrusted source": {5, "homebrew", 0}, "negative time": {5, tirelessSource, -1}} {
		if _, _, _, err := GrantTempHP(nil, grant.Amount, grant.Source, grant.GrantedAt); err == nil {
			t.Errorf("%s granted", name)
		}
	}
}

func TestDecodeTempHPIsStrict(t *testing.T) {
	if pool, err := DecodeTempHP([]byte(`{"srd521":{}}`)); pool != nil || err != nil {
		t.Fatal("a missing pool is not none")
	}
	if pool, err := DecodeTempHP([]byte(`{"srd521_temp_hp":{"amount":4,"source":"srd-5.2.1:content/ranger/tireless","granted_at":3}}`)); err != nil || pool.Amount != 4 {
		t.Fatalf("saved pool: %+v %v", pool, err)
	}
	for _, raw := range []string{
		`{"srd521_temp_hp":{"amount":0,"source":"srd-5.2.1:x","granted_at":0}}`,
		`{"srd521_temp_hp":{"amount":4,"source":"x","granted_at":0}}`,
		`{"srd521_temp_hp":{"amount":4,"source":"srd-5.2.1:x","granted_at":0,"max":9}}`,
		`{"srd521_temp_hp":4}`,
	} {
		if _, err := DecodeTempHP([]byte(raw)); err == nil {
			t.Errorf("read %s", raw)
		}
	}
}

func TestDecodeTempHPOfferIsStrict(t *testing.T) {
	if offer, err := DecodeTempHPOffer([]byte(`{"srd521_temp_hp":{"amount":4,"source":"srd-5.2.1:x","granted_at":0}}`)); offer != nil || err != nil {
		t.Fatal("a pool is not an offer")
	}
	if offer, err := DecodeTempHPOffer([]byte(`{"srd521_temp_hp_offer":{"amount":7,"source":"srd-5.2.1:content/ranger/tireless","granted_at":3}}`)); err != nil || offer.Amount != 7 {
		t.Fatalf("saved offer: %+v %v", offer, err)
	}
	for _, raw := range []string{`{"srd521_temp_hp_offer":{"amount":0,"source":"srd-5.2.1:x","granted_at":0}}`, `{"srd521_temp_hp_offer":{"amount":4,"source":"x","granted_at":0}}`, `{"srd521_temp_hp_offer":{"amount":4,"source":"srd-5.2.1:x","granted_at":0,"keep":true}}`} {
		if _, err := DecodeTempHPOffer([]byte(raw)); err == nil {
			t.Errorf("read %s", raw)
		}
	}
}

// TestMageArmorBesideAnotherBaseFormula checks that a creature keeps one base
// Armor Class formula: Mage Armor's 13 replaces Unarmored Defense or Draconic
// Resilience only when it gives a higher total, and a Shield still adds.
func TestMageArmorBesideAnotherBaseFormula(t *testing.T) {
	effect := RangerEffect{Spell: MageArmorSpell, CastID: "cast", CasterID: "wizard", Potency: MageArmorBaseAC, StartedAt: 100, ExpiresAt: 100 + 8*3600}
	dex := func(n int) Term { return term("dexterity", n, "character/ability-modifiers") }
	barbarian := func(con int, extra ...Term) []Term {
		return append([]Term{{Label: "Unarmored Defense base", Value: 10, SourceID: barbarianUnarmoredDefenseSource}, dex(2), term("constitution (Unarmored Defense)", con, "barbarian/unarmored-defense")}, extra...)
	}
	monk := func(wis int) []Term {
		return []Term{{Label: "Unarmored Defense base", Value: 10, SourceID: unarmoredDefenseSource}, dex(2), term("wisdom (Unarmored Defense)", wis, "monk/unarmored-defense")}
	}
	subclass, _ := classSubclass("sorcerer")
	draconic := func(cha int) []Term {
		return []Term{{Label: "Draconic Resilience base Armor Class", Value: 10, SourceID: subclass.FeatureSourceID("draconic-resilience")}, dex(2), term("charisma", cha, "character/ability-modifiers")}
	}
	for _, c := range []struct {
		name  string
		terms []Term
		want  int
		label string
	}{
		{"Barbarian with Constitution +1: Mage Armor 15 beats 13", barbarian(1), 15, "Mage Armor base Armor Class"},
		{"Barbarian with Constitution +3 ties and keeps its formula", barbarian(3), 15, "Unarmored Defense base"},
		{"Barbarian with Constitution +4 keeps its higher formula", barbarian(4), 16, "Unarmored Defense base"},
		{"Barbarian with Constitution +1 and a Shield", barbarian(1, term("Shield", 2, "armor/shield")), 17, "Mage Armor base Armor Class"},
		{"Monk with Wisdom +1", monk(1), 15, "Mage Armor base Armor Class"},
		{"Monk with Wisdom +5 keeps its formula", monk(5), 17, "Unarmored Defense base"},
		{"Draconic Sorcerer with Charisma +2", draconic(2), 15, "Mage Armor base Armor Class"},
		{"Draconic Sorcerer with Charisma +4 keeps its formula", draconic(4), 16, "Draconic Resilience base Armor Class"},
	} {
		s := &CharacterSheet{Defenses: map[string]Value{"armor-class": derived(c.terms...)}}
		ApplyRangerEffects(s, []RangerEffect{effect}, "pc", 200)
		ac := s.Defenses["armor-class"]
		sum := 0
		for _, term := range ac.Derivation {
			sum += term.Value
		}
		if ac.Value != c.want || sum != ac.Value || ac.Derivation[0].Label != c.label {
			t.Errorf("%s: %+v", c.name, ac)
		}
	}
}

func TestMageArmorSetsTheUnarmoredBase(t *testing.T) {
	sheet := func(terms ...Term) *CharacterSheet {
		return &CharacterSheet{Defenses: map[string]Value{"armor-class": derived(terms...)}}
	}
	effect := RangerEffect{Spell: MageArmorSpell, CastID: "cast", CasterID: "wizard", Potency: MageArmorBaseAC, StartedAt: 100, ExpiresAt: 100 + 8*3600}
	// Dexterity +2: 15, not 13 added to the old AC.
	s := sheet(term("Unarmored", 10, "armor/unarmored"), term("dexterity", 2, "character/ability-modifiers"))
	ApplyRangerEffects(s, []RangerEffect{effect}, "pc", 200)
	if s.Defenses["armor-class"].Value != 15 {
		t.Fatalf("Mage Armor: %+v", s.Defenses["armor-class"])
	}
	// A Shield still adds.
	s = sheet(term("Unarmored", 10, "armor/unarmored"), term("dexterity", 2, "character/ability-modifiers"), term("Shield", 2, "armor/shield"))
	ApplyRangerEffects(s, []RangerEffect{effect}, "pc", 200)
	if s.Defenses["armor-class"].Value != 17 {
		t.Fatalf("with a Shield: %+v", s.Defenses["armor-class"])
	}
	// Armor keeps its own Armor Class; an ended spell changes nothing.
	s = sheet(term("Chain mail", 16, "armor/chain-mail"))
	ApplyRangerEffects(s, []RangerEffect{effect}, "pc", 200)
	if s.Defenses["armor-class"].Value != 16 {
		t.Fatalf("armored: %+v", s.Defenses["armor-class"])
	}
	s = sheet(term("Unarmored", 10, "armor/unarmored"), term("dexterity", 2, "character/ability-modifiers"))
	ApplyRangerEffects(s, []RangerEffect{effect}, "pc", 100+8*3600)
	if s.Defenses["armor-class"].Value != 12 {
		t.Fatalf("after 8 hours: %+v", s.Defenses["armor-class"])
	}
	// Barkskin's floor still applies over Mage Armor.
	bark := RangerEffect{Spell: BarkskinSpell, CastID: "bark", CasterID: "druid", Potency: 17, StartedAt: 100, ExpiresAt: 3700}
	s = sheet(term("Unarmored", 10, "armor/unarmored"), term("dexterity", 2, "character/ability-modifiers"))
	ApplyRangerEffects(s, []RangerEffect{effect, bark}, "pc", 200)
	if s.Defenses["armor-class"].Value != 17 {
		t.Fatalf("with Barkskin: %+v", s.Defenses["armor-class"])
	}
	// A saved Mage Armor with another potency or duration is refused.
	if _, err := DecodeRangerEffects([]byte(`{"srd521_ranger_effects":[{"spell":"mage-armor","cast_id":"c","caster_id":"w","potency":14,"started_at":0,"expires_at":28800}]}`)); err == nil {
		t.Fatal("a wrong Mage Armor was read")
	}
	if !WearsNoArmor([]byte(`{"srd521":{"armor":"none"}}`)) || WearsNoArmor([]byte(`{"srd521":{"armor":"chain-mail"}}`)) || WearsNoArmor([]byte(`{}`)) {
		t.Fatal("armor check")
	}
}

func TestBuffSpellsAreCohortSpellsOnTheirLists(t *testing.T) {
	for id, lists := range map[string][]string{
		FalseLifeSpell:           {"sorcerer", "wizard"},
		MageArmorSpell:           {"sorcerer", "wizard"},
		InvisibilitySpell:        {"sorcerer", "wizard"},
		GreaterInvisibilitySpell: {"sorcerer", "wizard"},
		FlySpell:                 {"sorcerer", "wizard"},
		GaseousFormSpell:         {"sorcerer", "warlock", "wizard"},
	} {
		spell, ok := CohortSpellByID(id)
		if !ok || !IsBuffSpell(id) {
			t.Fatalf("%s is not a cohort spell", id)
		}
		for _, class := range lists {
			if _, listed := classListSpell(class, id); !listed {
				t.Errorf("%s is not on the %s list", id, class)
			}
		}
		if (spell.Concentration > 0) != (id == InvisibilitySpell || id == GreaterInvisibilitySpell || FlightSpell(id)) {
			t.Errorf("%s concentration %d", id, spell.Concentration)
		}
	}
	for spell, want := range map[string][3]int{InvisibilitySpell: {1, 2, 3}, FlySpell: {1, 1, 2}, GaseousFormSpell: {1, 1, 2}, GreaterInvisibilitySpell: {1, 1, 1}} {
		if got := [3]int{BuffTargets(spell, 2), BuffTargets(spell, 3), BuffTargets(spell, 4)}; got != want {
			t.Errorf("%s targets %v, want %v", spell, got, want)
		}
	}
	if !InvisibilityEndsEarly(InvisibilitySpell) || InvisibilityEndsEarly(GreaterInvisibilitySpell) {
		t.Fatal("early ending")
	}
}

func TestTirelessGivesTemporaryHitPointsAndRecoversOnALongRest(t *testing.T) {
	f := rangerBuild(t, 10)
	f.build.Abilities["wisdom"] = 16
	sheet := f.sheet()
	if !HasFeature(sheet, FeatureTireless) || resourceMap(sheet)[FeatureTireless] != "3/3" {
		t.Fatalf("level 10 Wisdom +3: %v", resourceMap(sheet))
	}
	// d8 4 + Wisdom 3 = 7. An existing pool waits for the Ranger's choice and
	// is never added to.
	pool, offer, r, err := UseTireless(&f.build, sheet, nil, 50, &faceDice{faces: []int{4}})
	if err != nil || pool.Amount != 7 || offer != nil || r.Die != 4 || r.UsesBefore != 3 || r.UsesAfter != 2 || f.build.Features.TirelessSpent != 1 {
		t.Fatalf("Tireless: %+v %+v %v", pool, r, err)
	}
	sheet = f.sheet()
	kept, offer, r, err := UseTireless(&f.build, sheet, &TempHP{Amount: 9, Source: TempHPSource}, 60, &faceDice{faces: []int{1}})
	if err != nil || kept.Amount != 9 || offer.Amount != 4 || r.TempHP.Kept != KeptPending || f.build.Features.TirelessSpent != 2 {
		t.Fatalf("kept: %+v %+v %+v %v", kept, offer, r, err)
	}
	f.build.Features.TirelessSpent = 3
	if TirelessReason(f.sheet()) == "" {
		t.Fatal("used with no use left")
	}
	// A Short Rest restores none, a Long Rest all.
	if RecoverClassResources(&f.build, f.sheet(), &RechargeEvent{Event: RestCompleted}); f.build.Features.TirelessSpent != 3 {
		t.Fatal("a Short Rest restored Tireless")
	}
	if RecoverClassResources(&f.build, f.sheet(), &RechargeEvent{Event: LongRestCompleted}); f.build.Features.TirelessSpent != 0 {
		t.Fatal("a Long Rest left Tireless spent")
	}
	// Wisdom -2 with d8 1: at least 1 Temporary Hit Point and one use.
	low := rangerBuild(t, 10)
	low.build.Abilities["wisdom"] = 6
	lowSheet := low.sheet()
	if resourceMap(lowSheet)[FeatureTireless] != "1/1" {
		t.Fatalf("Wisdom -2 uses: %v", resourceMap(lowSheet))
	}
	if pool, _, _, err := UseTireless(&low.build, lowSheet, nil, 0, &faceDice{faces: []int{1}}); err != nil || pool.Amount != 1 {
		t.Fatalf("minimum: %+v %v", pool, err)
	}
	// Level 9 has no Tireless, and a spent counter on it is refused.
	nine := rangerBuild(t, 9)
	if HasFeature(nine.sheet(), FeatureTireless) || TirelessReason(nine.sheet()) == "" {
		t.Fatal("a level 9 Ranger has Tireless")
	}
	nine.build.Features.TirelessSpent = 1
	if _, err := nine.project(); err == nil {
		t.Fatal("a level 9 Ranger saved a Tireless use")
	}
	over := rangerBuild(t, 10)
	over.build.Features.TirelessSpent = 2
	if _, err := over.project(); err == nil {
		t.Fatal("more Tireless uses spent than the Ranger has")
	}
	// Another class has no Tireless.
	if HasFeature(resourceBuild(t, "fighter", 10, 10).sheet(), FeatureTireless) {
		t.Fatal("a Fighter has Tireless")
	}
}

func TestAutomaticTemporaryHitPointsKeepTheHigher(t *testing.T) {
	ten := &TempHP{Amount: 10, Source: TempHPSource}
	if pool, r, err := RefreshTempHP(ten, 3, SourceID(HeroismSpell), 6); err != nil || pool != ten || r.Kept != KeptOld || r.After != 10 {
		t.Fatalf("lower: %+v %+v %v", pool, r, err)
	}
	one := &TempHP{Amount: 1, Source: TempHPSource}
	if pool, r, err := RefreshTempHP(one, 3, SourceID(HeroismSpell), 6); err != nil || pool.Amount != 3 || r.Kept != KeptNew || r.Before != 1 {
		t.Fatalf("higher: %+v %+v %v", pool, r, err)
	}
	if pool, r, err := RefreshTempHP(nil, 3, SourceID(HeroismSpell), 6); err != nil || pool.Amount != 3 || r.Kept != KeptNew {
		t.Fatalf("none: %+v %+v %v", pool, r, err)
	}
}
