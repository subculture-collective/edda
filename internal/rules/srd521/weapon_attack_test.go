package srd521

import (
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func mustWeapon(t *testing.T, id string) Weapon {
	t.Helper()
	w, ok := LookupWeapon(id)
	if !ok {
		t.Fatalf("no weapon %q", id)
	}
	return w
}

func TestLookupWeaponReadsThePinnedTable(t *testing.T) {
	for id, want := range map[string]struct {
		name               string
		dice, sides        int
		damage, mastery    string
		reach, normal, far int
	}{
		"lance":          {"Lance", 1, 10, "piercing", "topple", 10, 0, 0},
		"whip":           {"Whip", 1, 4, "slashing", "slow", 10, 0, 0},
		"heavy-crossbow": {"Heavy Crossbow", 1, 10, "piercing", "push", 5, 100, 400},
		"greatsword":     {"Greatsword", 2, 6, "slashing", "graze", 5, 0, 0},
		"glaive":         {"Glaive", 1, 10, "slashing", "graze", 10, 0, 0},
		"shortbow":       {"Shortbow", 1, 6, "piercing", "vex", 5, 80, 320},
		"dagger":         {"Dagger", 1, 4, "piercing", "nick", 5, 20, 60},
	} {
		w := mustWeapon(t, id)
		if w.Name != want.name || w.Damage.Dice != want.dice || w.Damage.Sides != want.sides || w.Damage.Type != want.damage || w.Mastery != want.mastery || w.ReachFeet() != want.reach || w.Range.NormalFeet != want.normal || w.Range.LongFeet != want.far || w.SourceID != prefix+"weapons/"+id {
			t.Errorf("%s: %+v", id, w)
		}
	}
	if len(weaponsTable) != 38 {
		t.Fatalf("weapons=%d", len(weaponsTable))
	}
	if _, ok := LookupWeapon("lightsaber"); ok {
		t.Fatal("unknown weapon found")
	}
}

func TestWeaponTrainingByClass(t *testing.T) {
	longsword, rapier, scimitar, shortsword, club := mustWeapon(t, "longsword"), mustWeapon(t, "rapier"), mustWeapon(t, "scimitar"), mustWeapon(t, "shortsword"), mustWeapon(t, "club")
	for class, want := range map[string][5]bool{
		"fighter": {true, true, true, true, true},
		"cleric":  {false, false, false, false, true},
		"bard":    {false, false, false, false, true},
		"monk":    {false, false, true, true, true},
		"rogue":   {false, true, true, true, true},
	} {
		for i, w := range []Weapon{longsword, rapier, scimitar, shortsword, club} {
			if WeaponProficient(class, w.ItemWeapon) != want[i] {
				t.Errorf("%s %s: %t", class, w.ID, !want[i])
			}
		}
	}
	fighter, err := Project(mustRead(t, "testdata/fighter1.json"), 1, 12, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	cleric, err := Project(mustRead(t, "testdata/cleric1.json"), 1, 1, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	if WeaponAttackerClass(fighter) != "fighter" || WeaponAttackerClass(cleric) != "" || WeaponAttackerClass(rogueBuild(t, 3).sheet()) != "rogue" || WeaponAttackerClass(resourceBuild(t, "bard", 3, 14).sheet()) != "" || WeaponAttackerClass(arcaneCaster(resourceBuild(t, "sorcerer", 3, 14), FireBoltSpell).sheet()) != "" || WeaponAttackerClass(newFeatureBuild(t, "barbarian2").sheet()) != "barbarian" {
		t.Fatal("attacker classes")
	}
	// The Cleric has no Longsword training: its Strength alone.
	clericSheet := resourceBuild(t, "cleric", 7, 10).sheet()
	if v, err := WeaponModifier(clericSheet, longsword); err != nil || v.Value != 3 || len(v.Derivation) != 1 {
		t.Fatalf("untrained: %+v %v", v, err)
	}
	if v, _ := WeaponModifier(clericSheet, club); v.Value != 6 || v.Derivation[1].Label != "Cleric simple weapon proficiency" {
		t.Fatalf("trained: %+v", v)
	}
	if _, err := WeaponModifier(cleric, club); err == nil {
		t.Fatal("unknown training gave a modifier")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestWeaponAbilityRangeAndProperties(t *testing.T) {
	sheet := rogueBuild(t, 5).sheet() // Strength 10, Dexterity 16
	if WeaponAbility(sheet, mustWeapon(t, "rapier")) != "dexterity" || WeaponAbility(sheet, mustWeapon(t, "shortbow")) != "dexterity" || WeaponAbility(sheet, mustWeapon(t, "mace")) != "strength" {
		t.Fatal("abilities")
	}
	// Strength 10 under 13 makes a Heavy melee weapon roll with Disadvantage.
	if HeavyDisadvantage(sheet, mustWeapon(t, "greatsword")) == "" || HeavyDisadvantage(sheet, mustWeapon(t, "longbow")) != "" || HeavyDisadvantage(sheet, mustWeapon(t, "mace")) != "" {
		t.Fatal("heavy")
	}
	glaive, bow := mustWeapon(t, "glaive"), mustWeapon(t, "shortbow")
	for _, tc := range []struct {
		w            Weapon
		distance     int
		threat       bool
		reason       bool
		disadvantage []string
	}{
		{glaive, 10, true, false, nil},
		{glaive, 15, true, true, nil},
		{mustWeapon(t, "mace"), 10, true, true, nil},
		{bow, 80, true, false, nil},
		{bow, 85, true, false, []string{LongRangeDisadvantage}},
		{bow, 325, true, true, nil},
		{bow, 5, true, false, []string{CloseRangeDisadvantage}},
		{bow, 5, false, false, nil},
	} {
		r := WeaponRangeAt(tc.w, tc.distance, tc.threat)
		if (r.Reason != "") != tc.reason || !slices.Equal(r.Disadvantage, tc.disadvantage) {
			t.Errorf("%s at %d: %+v", tc.w.ID, tc.distance, r)
		}
	}
	if WeaponHandsReason(mustWeapon(t, "greatsword"), 0, true) == "" || WeaponHandsReason(mustWeapon(t, "greatsword"), 1, false) == "" || WeaponHandsReason(mustWeapon(t, "greatsword"), 0, false) != "" || WeaponHandsReason(mustWeapon(t, "longsword"), 0, true) != "" {
		t.Fatal("hands")
	}
	for _, id := range []string{"light-crossbow", "hand-crossbow", "heavy-crossbow", "blowgun", "musket", "pistol", "whip", "shortbow"} {
		if reason := WeaponPlayableReason(mustWeapon(t, id)); reason != "" {
			t.Errorf("%s: %s", id, reason)
		}
	}
}

func TestResolveWeaponAttackRollsTheWeaponsDice(t *testing.T) {
	sheet := resourceBuild(t, "fighter", 5, 10).sheet() // Strength 16, PB 3
	w := mustWeapon(t, "greatsword")
	// d20 10 + 3 + 3 = 16 hits AC 15; 2d6 of 4 and 5 + 3.
	r, err := ResolveWeaponAttack(sheet, w, 15, IncomingAttack{}, &zeroFaces{10, 4, 5})
	if err != nil || r.Weapon != "Greatsword" || r.Total != 16 || !slices.Equal(r.DamageDice, []int{4, 5}) || r.Damage != 12 || r.DamageType != "slashing" || !slices.Contains(r.SourceIDs, w.SourceID) || slices.Contains(r.SourceIDs, prefix+"weapons/longsword") {
		t.Fatalf("%+v %v", r, err)
	}
	// A 20 doubles to 4d6.
	r, err = ResolveWeaponAttack(sheet, w, 30, IncomingAttack{}, &zeroFaces{20, 1, 2, 3, 4})
	if err != nil || r.Outcome != "critical-hit" || r.Damage != 13 {
		t.Fatalf("%+v %v", r, err)
	}
	// The Longsword keeps its one-hand label through the shared attack.
	r, err = ResolveLongswordAgainst(sheet, 10, IncomingAttack{}, &zeroFaces{10, 8})
	if err != nil || r.Weapon != "Longsword (one hand)" || r.Damage != 11 || !slices.Contains(r.SourceIDs, prefix+"weapons/longsword") {
		t.Fatalf("%+v %v", r, err)
	}
	// The Blowgun's printed damage is a flat 1 plus the ability modifier, with no
	// dice to roll or double.
	blowgun := mustWeapon(t, "blowgun")
	dexterity := sheet.Abilities["dexterity"].Modifier.Value
	r, err = ResolveWeaponAttack(sheet, blowgun, 5, IncomingAttack{}, &zeroFaces{10})
	if err != nil || r.Weapon != "Blowgun" || r.Damage != 1+dexterity || len(r.DamageDice) != 0 || r.DamageType != "piercing" || !slices.Contains(r.SourceIDs, blowgun.SourceID) || slices.Contains(r.SourceIDs, prefix+"rules-glossary/unarmed-strike") {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = ResolveWeaponAttack(sheet, blowgun, 30, IncomingAttack{}, &zeroFaces{20})
	if err != nil || r.Outcome != "critical-hit" || r.Damage != 1+dexterity {
		t.Fatalf("a critical hit doubles dice only: %+v %v", r, err)
	}
	// The Heavy Crossbow and the Whip come from batch #250.
	r, err = ResolveWeaponAttack(sheet, mustWeapon(t, "heavy-crossbow"), 5, IncomingAttack{}, &zeroFaces{10, 6})
	if err != nil || r.Weapon != "Heavy Crossbow" || len(r.DamageDice) != 1 || r.DamageType != "piercing" {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = ResolveWeaponAttack(sheet, mustWeapon(t, "whip"), 5, IncomingAttack{}, &zeroFaces{10, 3})
	if err != nil || r.Weapon != "Whip" || len(r.DamageDice) != 1 || r.DamageDice[0] != 3 || r.DamageType != "slashing" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestVersatileWeaponInTwoHands(t *testing.T) {
	sheet := resourceBuild(t, "fighter", 5, 10).sheet()
	longsword := mustWeapon(t, "longsword")
	_, options, ok := ParseWeaponEntry("id+two-hands")
	if !ok || !options.TwoHands || options.Throw {
		t.Fatalf("%+v %t", options, ok)
	}
	two := AttackWeapon(longsword, options)
	if !two.BothHands || two.Damage.Dice != 1 || two.Damage.Sides != 10 || !two.TwoHanded() || WeaponLabel(two) != "Longsword (two hands)" || WeaponBaseLabel(WeaponLabel(two)) != "Longsword" {
		t.Fatalf("%+v", two)
	}
	// Gripped in two hands it needs the same free hands as a Two-Handed weapon.
	if WeaponHandsReason(two, 0, true) == "" || WeaponHandsReason(two, 1, false) == "" || WeaponHandsReason(two, 0, false) != "" || WeaponHandsReason(longsword, 0, true) != "" {
		t.Fatal("hands")
	}
	// d20 10 + 3 + 3 = 16 hits AC 15; the d10 rolls 6, plus Strength 3.
	r, err := ResolveWeaponAttack(sheet, two, 15, IncomingAttack{}, &zeroFaces{10, 6})
	if err != nil || r.Weapon != "Longsword (two hands)" || r.Total != 16 || !slices.Equal(r.DamageDice, []int{6}) || r.Damage != 9 {
		t.Fatalf("%+v %v", r, err)
	}
	// Every Versatile weapon rolls its own two-handed die; the table row is untouched.
	for id, sides := range map[string]int{"battleaxe": 10, "longsword": 10, "quarterstaff": 8, "spear": 8, "trident": 10, "war-pick": 10, "warhammer": 10} {
		w := mustWeapon(t, id)
		got := AttackWeapon(w, options)
		if got.Damage.Sides != sides || w.Damage.Sides >= sides || w.BothHands {
			t.Errorf("%s: %+v from %+v", id, got.Damage, w.Damage)
		}
	}
	for id, w := range map[string]Weapon{"mace": mustWeapon(t, "mace"), "greatsword": mustWeapon(t, "greatsword")} {
		if WeaponChoiceReason(w, options) == "" || AttackWeapon(w, options).BothHands {
			t.Errorf("%s gripped in two hands", id)
		}
	}
	if _, _, ok := ParseWeaponEntry("id+two-hands+throw"); !ok {
		t.Fatal("parse")
	} else if _, both, _ := ParseWeaponEntry("id+two-hands+throw"); WeaponChoiceReason(longsword, both) == "" {
		t.Fatal("two hands and a throw")
	}
	if _, _, ok := ParseWeaponEntry("id+two-hands+two-hands"); ok {
		t.Fatal("repeated grip")
	}
	// Great Weapon Fighting counts a Versatile weapon held in two hands.
	if gwf := savageSheet(t); !GreatWeaponFightingApplies(gwf, two) || GreatWeaponFightingApplies(gwf, longsword) {
		t.Fatal("Great Weapon Fighting")
	}
}

func TestThrownWeaponAttacksAtItsThrownRange(t *testing.T) {
	sheet := resourceBuild(t, "fighter", 5, 10).sheet()
	_, options, _ := ParseWeaponEntry("id+throw")
	for _, id := range []string{"dagger", "dart", "handaxe", "javelin", "light-hammer", "spear", "trident"} {
		w := mustWeapon(t, id)
		thrown := AttackWeapon(w, options)
		if !thrown.Thrown || WeaponLabel(thrown) != w.Name+" (thrown)" || WeaponBaseLabel(WeaponLabel(thrown)) != w.Name {
			t.Errorf("%s: %+v", id, thrown)
		}
		if WeaponRangeAt(thrown, w.Range.LongFeet, false).Reason != "" || WeaponRangeAt(thrown, w.Range.LongFeet+5, false).Reason == "" {
			t.Errorf("%s: long range %d", id, w.Range.LongFeet)
		}
		if d := WeaponRangeAt(thrown, w.Range.NormalFeet+5, false).Disadvantage; !slices.Equal(d, []string{LongRangeDisadvantage}) {
			t.Errorf("%s: beyond normal range %v", id, d)
		}
		if d := WeaponRangeAt(thrown, 5, true).Disadvantage; !slices.Equal(d, []string{CloseRangeDisadvantage}) {
			t.Errorf("%s: a hostile creature within 5 feet %v", id, d)
		}
	}
	// The same weapon in the hand still reaches 5 feet only.
	javelin := mustWeapon(t, "javelin")
	if WeaponRangeAt(javelin, 20, false).Reason == "" || WeaponRangeAt(AttackWeapon(javelin, options), 20, false).Reason != "" {
		t.Fatal("range")
	}
	// A thrown Javelin keeps Strength: only Finesse or a Ranged weapon uses Dexterity.
	if WeaponAbility(sheet, AttackWeapon(javelin, options)) != "strength" {
		t.Fatal("ability")
	}
	// A Heavy weapon, the Mace and the Greatsword can't be thrown.
	for _, id := range []string{"mace", "greatsword", "longsword", "shortbow"} {
		w := mustWeapon(t, id)
		if WeaponChoiceReason(w, options) == "" || AttackWeapon(w, options).Thrown {
			t.Errorf("%s thrown", id)
		}
	}
	r, err := ResolveWeaponAttack(sheet, AttackWeapon(javelin, options), 15, IncomingAttack{}, &zeroFaces{10, 3})
	if err != nil || r.Weapon != "Javelin (thrown)" || r.Total != 16 || r.Damage != 3+3 {
		t.Fatalf("%+v %v", r, err)
	}
}

// #1720: the Sickle is Light, and neither Finesse nor Thrown. Owning one trains nobody.
func TestSickle(t *testing.T) {
	sickle := mustWeapon(t, "sickle")
	if sickle.Damage.Dice != 1 || sickle.Damage.Sides != 4 || sickle.Damage.Type != "slashing" || sickle.Mastery != "nick" || !slices.Equal(sickle.Properties, []string{"light"}) || sickle.ReachFeet() != 5 {
		t.Fatalf("%+v", sickle)
	}
	_, thrown, _ := ParseWeaponEntry("id+throw")
	if WeaponChoiceReason(sickle, thrown) == "" || AttackWeapon(sickle, thrown).Thrown || WeaponRangeAt(sickle, 10, false).Reason == "" {
		t.Error("a Sickle was thrown")
	}
	build := resourceBuild(t, "fighter", 5, 10)
	build.build.Abilities["dexterity"] = 18
	sheet := build.sheet()
	if got := WeaponAbility(sheet, sickle); got != "strength" {
		t.Errorf("it attacks with %s", got)
	}
	if got := WeaponAbility(sheet, mustWeapon(t, "dagger")); got != "dexterity" {
		t.Errorf("a Dagger attacks with %s", got)
	}
	// Strength 16 and a Proficiency Bonus of 3.
	if r, err := ResolveWeaponAttack(sheet, sickle, 15, IncomingAttack{}, &zeroFaces{10, 4}); err != nil || r.Total != 16 || r.Damage != 4+3 {
		t.Errorf("%+v, %v", r, err)
	}
	wizard := resourceBuild(t, "wizard", 1, 10).sheet()
	if mastery, err := WeaponMastery(wizard, []byte(`{}`), "sickle"); !WeaponProficient("wizard", sickle.ItemWeapon) || err != nil || mastery != "" {
		t.Error("a Wizard with a Sickle has its mastery")
	}
}

func TestAmmunitionAndLoading(t *testing.T) {
	for id, want := range map[string][]string{
		"shortbow": {"arrows"}, "longbow": {"arrows"}, "light-crossbow": {"bolts"}, "hand-crossbow": {"bolts"}, "heavy-crossbow": {"bolts"},
		"blowgun": {"needles"}, "sling": {"bullets-sling"}, "musket": {"bullets-firearm"}, "pistol": {"bullets-firearm"}, "dagger": nil, "longsword": nil,
	} {
		if got := AmmunitionIDs(mustWeapon(t, id)); !slices.Equal(got, want) {
			t.Errorf("%s: %v want %v", id, got, want)
		}
	}
	crossbow, bow := mustWeapon(t, "light-crossbow"), mustWeapon(t, "shortbow")
	// One shot per action: no second shot while the Attack action has attacks left.
	if LoadingShotReason(crossbow, true, 1) == "" || LoadingShotReason(crossbow, true, 0) != "" || LoadingShotReason(crossbow, false, 1) != "" || LoadingShotReason(bow, true, 1) != "" {
		t.Fatal("loading")
	}
}

func TestParseWeaponEntry(t *testing.T) {
	for entry, want := range map[string]WeaponOptions{
		"id":                                 {},
		"id+no-mastery":                      {NoMastery: true},
		"id+divine-necrotic":                 {Divine: "necrotic"},
		"id+cunning-trip+no-mastery":         {Cunning: []string{"trip"}, NoMastery: true},
		"id+divine-radiant+cunning-withdraw": {Divine: "radiant", Cunning: []string{"withdraw"}},
		"id+shillelagh-force":                {Force: true},
	} {
		id, got, ok := ParseWeaponEntry(entry)
		if !ok || id != "id" || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %q %+v %t", entry, id, got, ok)
		}
	}
	for _, entry := range []string{"", "+no-mastery", "id+divine-fire", "id+cunning-stun", "id+shillelagh-force+shillelagh-force", "id+no-mastery+no-mastery", "id+divine-radiant+divine-necrotic", "id+"} {
		if _, _, ok := ParseWeaponEntry(entry); ok {
			t.Errorf("%q accepted", entry)
		}
	}
}

func TestDivineStrike(t *testing.T) {
	cleric := func(level int, choice string) *CharacterSheet {
		f := resourceBuild(t, "cleric", level, 10)
		f.build.Features.BlessedStrikes = choice
		return f.sheet()
	}
	seven, fourteen := cleric(7, BlessedStrikesDivine), cleric(14, BlessedStrikesDivine)
	if !HasFeature(seven, FeatureDivineStrike) || HasFeature(cleric(7, "potent-spellcasting"), FeatureDivineStrike) || HasFeature(resourceBuild(t, "cleric", 7, 10).sheet(), FeatureDivineStrike) {
		t.Fatal("feature")
	}
	for _, bad := range []struct {
		class  string
		level  int
		choice string
	}{{"cleric", 6, BlessedStrikesDivine}, {"fighter", 7, BlessedStrikesDivine}, {"cleric", 7, "smite"}} {
		f := resourceBuild(t, bad.class, bad.level, 10)
		f.build.Features.BlessedStrikes = bad.choice
		if _, err := f.project(); err == nil {
			t.Errorf("%+v projected", bad)
		}
	}
	hit := &AttackReceipt{Outcome: "hit", Damage: 5}
	if DivineStrikeReason(seven, hit, true, false) != "" || DivineStrikeReason(seven, hit, false, false) == "" || DivineStrikeReason(seven, hit, true, true) == "" || DivineStrikeReason(seven, &AttackReceipt{Outcome: "miss"}, true, false) == "" {
		t.Fatal("reasons")
	}
	if err := ApplyDivineStrike(seven, hit, "radiant", &zeroFaces{6}); err != nil || hit.DivineStrike.Damage != 6 || hit.Damage != 5 || hit.DivineStrike.DamageType != "radiant" {
		t.Fatalf("%+v %v", hit.DivineStrike, err)
	}
	crit := &AttackReceipt{Outcome: "critical-hit"}
	if err := ApplyDivineStrike(fourteen, crit, "necrotic", &zeroFaces{1, 2, 3, 4}); err != nil || len(crit.DivineStrike.Dice) != 4 || crit.DivineStrike.Damage != 10 {
		t.Fatalf("%+v %v", crit.DivineStrike, err)
	}
	// Improved Blessed Strikes (#572): from level 14 a hit rolls 2d8 in place
	// of the 1d8, never 1d8 + 2d8; level 13 still rolls one.
	if DivineStrikeDice(13) != 1 || DivineStrikeDice(14) != 2 || DivineStrikeDice(20) != 2 || DivineStrikeDice(6) != 0 {
		t.Fatal("dice by level")
	}
	improved := &AttackReceipt{Outcome: "hit", Damage: 5}
	if err := ApplyDivineStrike(fourteen, improved, "radiant", &zeroFaces{3, 5, 7}); err != nil || len(improved.DivineStrike.Dice) != 2 || improved.DivineStrike.Damage != 8 || improved.Damage != 5 {
		t.Fatalf("level 14 hit: %+v %v", improved.DivineStrike, err)
	}
	if ApplyDivineStrike(seven, &AttackReceipt{Outcome: "hit"}, "fire", &zeroFaces{1}) == nil {
		t.Fatal("fire accepted")
	}
}

func TestCunningStrike(t *testing.T) {
	five := rogueBuild(t, 5).sheet() // Dexterity +3, PB 3
	one := func(effect string) []string { return []string{effect} }
	if CunningStrikeReason(five, one(CunningTrip), false) != "" || CunningStrikeReason(five, one(CunningWithdraw), false) != "" || CunningStrikeReason(five, one(CunningPoison), true) != "" || CunningStrikeReason(rogueBuild(t, 4).sheet(), one(CunningTrip), false) == "" || CunningStrikeDC(five) != 14 {
		t.Fatal("reasons")
	}
	// Poison needs the kit on the Rogue's person; the Devious Strikes effects
	// need level 14 and a name outside the list is no effect.
	if r := CunningStrikeReason(five, one(CunningPoison), false); !strings.Contains(r, "Poisoner's Kit") {
		t.Fatalf("no kit: %q", r)
	}
	if r := CunningStrikeReason(rogueBuild(t, 13).sheet(), one(CunningDaze), false); !strings.Contains(r, "Devious Strikes") {
		t.Fatalf("daze at 13: %q", r)
	}
	if CunningStrikeReason(five, one("stun"), false) == "" || CunningStrikeReason(five, nil, false) == "" {
		t.Fatal("unknown or empty effect accepted")
	}
	// One effect before Improved Cunning Strike (level 11), two after, each
	// once.
	if r := CunningStrikeReason(rogueBuild(t, 10).sheet(), []string{CunningTrip, CunningWithdraw}, false); !strings.Contains(r, "Improved Cunning Strike") {
		t.Fatalf("two at 10: %q", r)
	}
	eleven := rogueBuild(t, 11).sheet() // 6d6
	if CunningStrikeReason(eleven, []string{CunningTrip, CunningPoison}, true) != "" || CunningStrikeReason(eleven, []string{CunningTrip, CunningTrip}, true) == "" || CunningStrikeReason(eleven, []string{CunningTrip, CunningWithdraw, CunningPoison}, true) == "" {
		t.Fatal("two effects")
	}
	// The costs are paid from the Sneak Attack dice, which must not run out:
	// 7d6 at level 13 and 14 pay Knock Out (6d6) and keep 1d6, but not Knock
	// Out with a second effect; 5d6 at level 9 can't pay 6d6.
	fourteen := rogueBuild(t, 14).sheet() // 7d6
	if CunningStrikeReason(fourteen, one(CunningKnockOut), false) != "" || CunningStrikeReason(fourteen, []string{CunningKnockOut, CunningTrip}, false) == "" || CunningStrikeReason(fourteen, []string{CunningDaze, CunningObscure}, false) != "" {
		t.Fatal("affordability")
	}
	for effect, want := range map[string]int{CunningTrip: 1, CunningWithdraw: 1, CunningPoison: 1, CunningDaze: 2, CunningObscure: 3, CunningKnockOut: 6, "stun": 0} {
		if CunningCost(effect) != want {
			t.Errorf("%s costs %d", effect, CunningCost(effect))
		}
	}
	if CunningStrikeDice([]string{CunningDaze, CunningObscure}) != 5 {
		t.Fatal("combined cost")
	}
	c := NewCunningStrike(fourteen, []string{CunningDaze, CunningObscure})
	if c.Forgone != 5 || c.DC != 8+3+5 || c.Effect != "daze+obscure" || !slices.Contains(c.SourceIDs, deviousStrikesSource) || !slices.Contains(c.SourceIDs, improvedStrikeSource) {
		t.Fatalf("receipt %+v", c)
	}
	// Forgoing one die: 3d6 becomes 2d6.
	r := &AttackReceipt{Outcome: "hit", Advantage: []string{"Steady Aim"}}
	applied, err := ApplySneakAttackForgoing(five, r, SneakAttackFacts{FinesseOrRanged: true, Creature: true}, CunningStrikeCost, &zeroFaces{3, 4})
	if err != nil || !applied || len(r.SneakAttack.Dice) != 2 || r.Damage != 7 {
		t.Fatalf("%+v %v", r, err)
	}
	// Daze with 7d6 leaves 5d6; Knock Out leaves 1d6.
	r = &AttackReceipt{Outcome: "hit", Advantage: []string{"Steady Aim"}}
	if applied, err := ApplySneakAttackForgoing(fourteen, r, SneakAttackFacts{FinesseOrRanged: true, Creature: true}, CunningCost(CunningDaze), &zeroFaces{1, 1, 1, 1, 1}); err != nil || !applied || len(r.SneakAttack.Dice) != 5 {
		t.Fatalf("daze dice: %+v %v", r.SneakAttack, err)
	}
	r = &AttackReceipt{Outcome: "hit", Advantage: []string{"Steady Aim"}}
	if applied, err := ApplySneakAttackForgoing(fourteen, r, SneakAttackFacts{FinesseOrRanged: true, Creature: true}, CunningCost(CunningKnockOut), &zeroFaces{1}); err != nil || !applied || len(r.SneakAttack.Dice) != 1 {
		t.Fatalf("knock out dice: %+v %v", r.SneakAttack, err)
	}
	if applied, _ := ApplySneakAttackForgoing(rogueBuild(t, 1).sheet(), &AttackReceipt{Outcome: "hit", Advantage: []string{"x"}}, SneakAttackFacts{FinesseOrRanged: true, Creature: true}, 1, &zeroFaces{}); applied {
		t.Fatal("forgoing the only die applied")
	}
	// The weapon entry takes one effect, or two that differ.
	for entry, want := range map[string][]string{
		"x+cunning-trip":                     {"trip"},
		"x+cunning-knock-out+cunning-poison": {"knock-out", "poison"},
	} {
		if item, o, ok := ParseWeaponEntry(entry); !ok || item != "x" || !slices.Equal(o.Cunning, want) {
			t.Errorf("%s: %v %+v", entry, ok, o)
		}
	}
	for _, entry := range []string{"x+cunning-stun", "x+cunning-trip+cunning-trip", "x+cunning-", "x+cunning-trip+divine-radiant+divine-necrotic"} {
		if _, _, ok := ParseWeaponEntry(entry); ok {
			t.Errorf("%s accepted", entry)
		}
	}
}

func TestMasteryHelpers(t *testing.T) {
	sheet := rogueBuild(t, 5).sheet() // Strength 10, Dexterity 16, PB 3
	if GrazeDamage(sheet, mustWeapon(t, "greatsword")) != 0 || GrazeDamage(sheet, mustWeapon(t, "rapier")) != 3 || ToppleDC(sheet, mustWeapon(t, "quarterstaff")) != 11 || ToppleDC(sheet, mustWeapon(t, "rapier")) != 14 {
		t.Fatal("graze or topple")
	}
	for size, want := range map[string]bool{"tiny": true, "large": true, "huge": false} {
		if ok, err := PushSizeAllows(size); err != nil || ok != want {
			t.Errorf("%s", size)
		}
	}
	if _, err := PushSizeAllows(""); err == nil {
		t.Fatal("unknown size")
	}
	r := &AttackReceipt{Weapon: "Warhammer (one hand)", Outcome: "hit"}
	if m := NewMastery(MasteryPush, r); r.Mastery != m || !slices.Contains(r.SourceIDs, MasterySource(MasteryPush)) || MasteryPreview(MasteryVex) == "" {
		t.Fatal("receipt")
	}
}

func TestLanceGrip(t *testing.T) {
	w := mustWeapon(t, "lance")
	riding := w.ForRider(true)
	sheet := savageSheet(t)
	if riding.TwoHanded() || !w.TwoHanded() || !mustWeapon(t, "lance").TwoHanded() || !mustWeapon(t, "pike").ForRider(true).TwoHanded() || !riding.Has("heavy") || riding.ReachFeet() != 10 || riding.Damage.Sides != 10 || riding.Mastery != "topple" {
		t.Fatal(riding)
	}
	if WeaponHandsReason(riding, 0, true) != "" || WeaponHandsReason(riding, 1, true) == "" || WeaponHandsReason(w, 0, true) == "" || GreatWeaponFightingApplies(sheet, riding) || !GreatWeaponFightingApplies(sheet, w) {
		t.Fatal("wrong hand or fighting style requirement")
	}
}
