package srd521

import (
	"slices"
	"testing"
)

// thiefBuild is the entitled isolated Rogue of level with the Thief: Dexterity
// 16 (+3), Strength 10, proficient in Stealth and Athletics.
func thiefBuild(t *testing.T, level int) *featureBuild {
	t.Helper()
	f := rogueBuild(t, level)
	f.build.Features.Subclass = Thief
	return f
}

// #1108: the Thief is the Rogue's one subclass, chosen at Rogue level 3, and
// gives its features at Rogue levels 3, 9, 13 and 17 only.
func TestThiefGrantsFollowRogueLevels(t *testing.T) {
	for level, want := range map[int][]string{
		3:  {FeatureFastHands, FeatureSecondStoryWork},
		8:  {FeatureFastHands, FeatureSecondStoryWork},
		9:  {FeatureFastHands, FeatureSecondStoryWork, FeatureSupremeSneak},
		12: {FeatureFastHands, FeatureSecondStoryWork, FeatureSupremeSneak},
		13: {FeatureFastHands, FeatureSecondStoryWork, FeatureSupremeSneak, FeatureUseMagicDevice},
		16: {FeatureFastHands, FeatureSecondStoryWork, FeatureSupremeSneak, FeatureUseMagicDevice},
		17: {FeatureFastHands, FeatureSecondStoryWork, FeatureSupremeSneak, FeatureUseMagicDevice, FeatureThiefsReflexes},
		20: {FeatureFastHands, FeatureSecondStoryWork, FeatureSupremeSneak, FeatureUseMagicDevice, FeatureThiefsReflexes},
	} {
		sheet := thiefBuild(t, level).sheet()
		ids := capabilityIDs(sheet)
		if !slices.Contains(ids, Thief) {
			t.Errorf("level %d: no Thief identity: %v", level, ids)
		}
		var got []string
		for _, id := range ids {
			if slices.Contains([]string{FeatureFastHands, FeatureSecondStoryWork, FeatureSupremeSneak, FeatureUseMagicDevice, FeatureThiefsReflexes}, id) {
				got = append(got, id)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("level %d: %v, want %v", level, got, want)
		}
		for _, c := range sheet.Capabilities {
			if slices.Contains(want, c.ID) && (c.Playable != (c.ID == FeatureSupremeSneak) || c.SourceID != subclassCatalogue+"feature/rogue/thief/"+c.ID) {
				t.Errorf("level %d: %+v", level, c)
			}
		}
	}
	// A Rogue without the choice has none of them.
	for _, id := range capabilityIDs(rogueBuild(t, 17).sheet()) {
		if slices.Contains([]string{Thief, FeatureFastHands, FeatureThiefsReflexes}, id) {
			t.Errorf("an unchosen subclass listed %s", id)
		}
	}
	// There is no subclass at level 2, no foreign subclass and no Thief on
	// another class.
	if f := thiefBuild(t, 2); true {
		if _, err := f.project(); err == nil {
			t.Error("a level 2 Thief projected")
		}
	}
	for _, other := range []string{"hunter", "champion", "berserker", "fiend", ""} {
		f := rogueBuild(t, 3)
		f.build.Features.Subclass = other
		_, err := f.project()
		if (other == "") != (err == nil) {
			t.Errorf("subclass %q: %v", other, err)
		}
	}
	for _, class := range []string{"fighter", "ranger", "bard"} {
		f := resourceBuild(t, class, 3, 10)
		f.build.Features.Subclass = Thief
		if _, err := f.project(); err == nil {
			t.Errorf("a Thief %s projected", class)
		}
	}
	// The identity predicate runs the catalogue: Rogue level 3 in that class.
	for _, tc := range []struct {
		class, subclass string
		level           int
		want            bool
	}{
		{"rogue", Thief, 3, true}, {"rogue", Thief, 2, false}, {"rogue", "", 5, false}, {"fighter", Thief, 5, false}, {"rogue", "hunter", 5, false},
	} {
		if got, err := ThiefIdentity(ClassStanding{Class: tc.class, Level: tc.level}, tc.subclass); err != nil || got != tc.want {
			t.Errorf("%+v: %v %v", tc, got, err)
		}
	}
}

// #1128: Climb Speed equals the current Speed: 30 gives 30, 0 gives 0.
func TestSecondStoryWorkClimbSpeedEqualsSpeed(t *testing.T) {
	sheet := thiefBuild(t, 3).sheet()
	if sheet.Speed == nil || sheet.Speed.Value != 30 || sheet.ClimbSpeed != 30 || ClimbSpeedFeet(sheet) != 30 || sheet.SwimSpeed != 0 {
		t.Fatalf("speed %+v climb %d swim %d", sheet.Speed, sheet.ClimbSpeed, sheet.SwimSpeed)
	}
	// At 0 Hit Points the creature is Unconscious, so both are 0.
	f := thiefBuild(t, 3)
	down, err := Project(f.stats(nil), 3, 0, f.hp, f.xp)
	if err != nil || down.Speed.Value != 0 || down.ClimbSpeed != 0 || ClimbSpeedFeet(down) != 0 {
		t.Fatalf("%v %+v %d", err, down.Speed, down.ClimbSpeed)
	}
	// A later change to Speed moves the Climb Speed with it, never a flat 30.
	slowed := *sheet
	slowed.Speed = &Value{Value: 15, Derivation: []Term{{Label: "Slowed", Value: 15}}}
	if ClimbSpeedFeet(&slowed) != 15 {
		t.Errorf("climb %d", ClimbSpeedFeet(&slowed))
	}
	// A Rogue without the Thief has no Climb Speed.
	plain := rogueBuild(t, 3).sheet()
	if plain.ClimbSpeed != 0 || ClimbSpeedFeet(plain) != 0 || plain.Speed != nil {
		t.Errorf("plain Rogue: %+v %d", plain.Speed, plain.ClimbSpeed)
	}
}

// #1129: a Thief may use Dexterity rather than Strength for jump distance, not
// both.
func TestSecondStoryWorkJumpUsesDexterityOrStrength(t *testing.T) {
	sheet := thiefBuild(t, 3).sheet()
	for _, tc := range []struct {
		ability           string
		running           bool
		long, high, label int
	}{
		{"strength", true, 10, 3, 0}, {"dexterity", true, 16, 6, 0}, {"strength", false, 5, 1, 0}, {"dexterity", false, 8, 3, 0},
	} {
		long, high, err := JumpDistance(sheet, tc.ability, tc.running)
		if err != nil || long != tc.long || high != tc.high {
			t.Errorf("%+v: %d %d %v", tc, long, high, err)
		}
	}
	// A weak score never has a negative High Jump.
	weak := *sheet
	weak.Abilities = map[string]Ability{"strength": {Score: 1, Modifier: Value{Value: -5}}}
	if _, high, _ := JumpDistance(&weak, "strength", true); high != 0 {
		t.Errorf("high jump %d", high)
	}
	if _, _, err := JumpDistance(rogueBuild(t, 3).sheet(), "dexterity", true); err == nil {
		t.Error("a plain Rogue jumped with Dexterity")
	}
	if _, _, err := JumpDistance(sheet, "wisdom", true); err == nil {
		t.Error("jumped with Wisdom")
	}
}

func objectFacts(kind string, dc int) ObjectFacts {
	return ObjectFacts{Kind: kind, DC: dc, Trusted: true, Tools: true}
}

// #1126, #1138: the Dexterity (Sleight of Hand) check against the trusted
// fixture's DC 15: 14 fails and 15 succeeds.
func TestFastHandsObjectCheckAgainstTheTrustedDC(t *testing.T) {
	sheet := thiefBuild(t, 3).sheet()
	// Dexterity +3 and no Sleight of Hand proficiency: a d20 of 11 is 14, 12 is 15.
	for _, kind := range []string{ObjectLock, ObjectTrap, ObjectPocket} {
		for roll, want := range map[int]string{11: "failure", 12: "success"} {
			r, err := ResolveObjectCheck(sheet, objectFacts(kind, ObjectCheckDC), true, &zeroFaces{roll})
			if err != nil || r.PlayerReceipt().Outcome != want || r.PlayerReceipt().Skill != "sleight-of-hand" || r.Success() != (want == "success") || r.PlayerReceipt().Total != roll+3 {
				t.Errorf("%s %d: %v %+v", kind, roll, err, r)
			}
		}
	}
	if r, _ := ResolveObjectCheck(sheet, objectFacts(ObjectLock, 15), true, &zeroFaces{12}); *r.PlayerReceipt().DC != 15 {
		t.Errorf("DC %v", r.PlayerReceipt().DC)
	}
	// The ordinary lock check is a Dexterity check with Thieves’ Tools, adding
	// the Proficiency Bonus: +3 +2, so a 10 is 15.
	for roll, want := range map[int]string{9: "failure", 10: "success"} {
		r, err := ResolveObjectCheck(sheet, objectFacts(ObjectLock, 15), false, &zeroFaces{roll})
		rc := r.PlayerReceipt()
		if err != nil || rc.Outcome != want || rc.Skill != "" || !hasTerm(rc.Modifier, prefix+"character/tool-proficiency") || rc.Total != roll+5 {
			t.Errorf("tools %d: %v %+v", roll, err, rc)
		}
	}
	// A pocket is always the Sleight of Hand check, with or without Fast Hands.
	if r, err := ResolveObjectCheck(sheet, objectFacts(ObjectPocket, 15), false, &zeroFaces{12}); err != nil || r.PlayerReceipt().Skill != "sleight-of-hand" {
		t.Errorf("pocket: %v %+v", err, r)
	}
	// Sleight of Hand proficiency and Expertise count, and Reliable Talent
	// (level 7) lifts a low die to 10.
	f := thiefBuild(t, 7)
	f.build.Skills = append(f.build.Skills, "sleight-of-hand")
	f.build.Expertise = []string{"sleight-of-hand", "stealth"}
	rich := f.sheet()
	r, err := ResolveObjectCheck(rich, objectFacts(ObjectLock, 15), true, &zeroFaces{4})
	// Dexterity +3, Proficiency +3, Expertise +3 = +9; the die counts as 10.
	if rc := r.PlayerReceipt(); err != nil || rc.ReliableTalent == nil || rc.Total != 10+9 || rc.Outcome != "success" {
		t.Errorf("expertise: %v %+v", err, rc)
	}
}

func TestObjectChecksRefuseUnknownForeignAndWrongObjects(t *testing.T) {
	sheet := thiefBuild(t, 3).sheet()
	for name, tc := range map[string]struct {
		facts ObjectFacts
		fast  bool
	}{
		"no tools for a lock":       {ObjectFacts{Kind: ObjectLock, DC: 15, Trusted: true}, true},
		"no tools for a trap":       {ObjectFacts{Kind: ObjectTrap, DC: 15, Trusted: true}, true},
		"unknown DC":                {ObjectFacts{Kind: ObjectLock, Trusted: true, Tools: true}, true},
		"a foreign pocket":          {ObjectFacts{Kind: ObjectPocket, DC: 15}, true},
		"a spell instead of a lock": {ObjectFacts{Kind: "knock", DC: 15, Trusted: true, Tools: true}, true},
		"no kind":                   {ObjectFacts{DC: 15, Trusted: true, Tools: true}, false},
	} {
		dice := zeroFaces{15}
		if r, err := ResolveObjectCheck(sheet, tc.facts, tc.fast, &dice); err == nil || len(dice) != 1 {
			t.Errorf("%s accepted: %+v (dice left %d)", name, r, len(dice))
		}
	}
	// No tools is fine for a pocket.
	if _, err := ResolveObjectCheck(sheet, ObjectFacts{Kind: ObjectPocket, DC: 15, Trusted: true}, true, &zeroFaces{12}); err != nil {
		t.Errorf("pocket without tools: %v", err)
	}
	// Fast Hands needs the Thief at level 3 and the Bonus Action.
	if _, err := ResolveObjectCheck(rogueBuild(t, 3).sheet(), objectFacts(ObjectLock, 15), true, &zeroFaces{12}); err == nil {
		t.Error("a plain Rogue used Fast Hands")
	}
	if FastHandsReason(sheet, true) != "" || FastHandsReason(sheet, false) == "" || FastHandsReason(rogueBuild(t, 3).sheet(), true) == "" || FastHandsReason(thiefBuild(t, 2).sheetOrNil(), true) == "" {
		t.Error("Fast Hands availability")
	}
}

// sheetOrNil is a projection that may be refused, for availability checks.
func (f *featureBuild) sheetOrNil() *CharacterSheet {
	sheet, _ := f.project()
	return sheet
}

// #1127: Use an Object takes Utilize, or Magic for a magic item that needs it.
func TestFastHandsUseAnObject(t *testing.T) {
	sheet := thiefBuild(t, 3).sheet()
	for _, tc := range []struct {
		item, action string
		bonus        bool
		ok           bool
	}{
		{SignalWhistleID, ActionUtilize, true, true},
		{WandOfMagicDetectionID, ActionMagic, true, true},
		{SignalWhistleID, ActionMagic, true, false},
		{WandOfMagicDetectionID, ActionUtilize, true, false},
		{"torch", ActionUtilize, true, false},
		{SignalWhistleID, "cast-spell", true, false},
		{SignalWhistleID, ActionUtilize, false, false},
	} {
		if got := FastHandsObjectReason(sheet, tc.bonus, tc.item, tc.action) == ""; got != tc.ok {
			t.Errorf("%+v: %q", tc, FastHandsObjectReason(sheet, tc.bonus, tc.item, tc.action))
		}
	}
	if FastHandsObjectReason(rogueBuild(t, 3).sheet(), true, SignalWhistleID, ActionUtilize) == "" {
		t.Error("a plain Rogue used an object with Fast Hands")
	}
	if ItemActivation(SignalWhistleID) != ActionUtilize || ItemActivation(WandOfMagicDetectionID) != ActionMagic || ItemActivation("spell-scroll") != "" {
		t.Error("item activation table")
	}
}

// #1130: Stealth Attack keeps Hide's Invisible only behind Three-Quarters or
// Total Cover at the end of the turn.
func TestStealthAttackKeepsHideOnlyBehindCover(t *testing.T) {
	hidden := Conditions{}
	hidden.Instances = append(hidden.Instances, HideInstance())
	other := Conditions{}
	other.Instances = append(other.Instances, ConditionInstance{ID: "spell", Condition: ConditionInvisible, Source: prefix + "spells/invisibility"})
	for _, tc := range []struct {
		name  string
		held  Conditions
		cover string
		want  bool
	}{
		{"three-quarters", hidden, "three-quarters", true},
		{"total", hidden, "total", true},
		{"half", hidden, "half", false},
		{"none", hidden, "none", false},
		{"unknown", hidden, "", false},
		{"another source's Invisible", other, "total", false},
		{"no Hide", Conditions{}, "total", false},
	} {
		if got := StealthAttackKeepsHide(tc.held, tc.cover); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}

// #1136: two turns in the first round only: Initiative and Initiative - 10.
func TestThiefsReflexesGiveTwoTurnsInTheFirstRoundOnly(t *testing.T) {
	sheet := thiefBuild(t, 17).sheet()
	turns, err := ReflexTurns(sheet, 1, 15, false)
	if err != nil || !slices.Equal(turns, []ReflexTurn{{15, false}, {5, true}}) {
		t.Fatalf("%v %v", turns, err)
	}
	for name, tc := range map[string]struct {
		sheet   *CharacterSheet
		round   int
		granted bool
	}{
		"round 2":              {sheet, 2, false},
		"already granted":      {sheet, 1, true},
		"level 16":             {thiefBuild(t, 16).sheet(), 1, false},
		"a Rogue with no path": {rogueBuild(t, 17).sheet(), 1, false},
	} {
		if turns, err := ReflexTurns(tc.sheet, tc.round, 15, tc.granted); err != nil || len(turns) != 1 || turns[0].Extra {
			t.Errorf("%s: %v %v", name, turns, err)
		}
	}
	if _, err := ReflexTurns(sheet, 0, 15, false); err == nil {
		t.Error("round 0 accepted")
	}
	// Equal totals put the player first; otherwise the order is Initiative.
	got := OrderTurns([]TurnEntry{{"foe", 5, false}, {"rogue-extra", 5, true}, {"rogue", 15, true}, {"foe2", 15, false}})
	var ids []string
	for _, e := range got {
		ids = append(ids, e.ID)
	}
	if !slices.Equal(ids, []string{"rogue", "foe2", "rogue-extra", "foe"}) {
		t.Errorf("order %v", ids)
	}
}

// #1130: Stealth Attack is a 1d6 Cunning Strike option for a Thief of level 9.
func TestStealthAttackIsACunningStrikeOption(t *testing.T) {
	if CunningCost(CunningStealth) != 1 || CunningLabel(CunningStealth) != "Stealth Attack" || CunningSave(CunningStealth) != "" || cunningDevious(CunningStealth) {
		t.Fatal("option table")
	}
	thief := thiefBuild(t, 9).sheet()
	// 5d6 at level 9: Stealth Attack forgoes one and leaves 4d6.
	if reason := CunningStrikeReason(thief, []string{CunningStealth}, false); reason != "" {
		t.Errorf("%q", reason)
	}
	if CunningStrikeDice([]string{CunningStealth}) != 1 || SneakAttackDice(9)-CunningStrikeDice([]string{CunningStealth}) != 4 {
		t.Error("dice")
	}
	if reason := CunningStrikeReason(rogueBuild(t, 9).sheet(), []string{CunningStealth}, false); reason == "" {
		t.Error("a Rogue with no subclass chose Stealth Attack")
	}
	if reason := CunningStrikeReason(thiefBuild(t, 8).sheet(), []string{CunningStealth}, false); reason == "" {
		t.Error("a level 8 Thief chose Stealth Attack")
	}
	// It is one of the two effects Improved Cunning Strike allows, and each is paid.
	if reason := CunningStrikeReason(thiefBuild(t, 11).sheet(), []string{CunningStealth, CunningTrip}, false); reason != "" {
		t.Errorf("%q", reason)
	}
	if reason := CunningStrikeReason(thief, []string{CunningStealth, CunningTrip}, false); reason == "" {
		t.Error("two effects before Improved Cunning Strike")
	}
	// The entry parses like any effect.
	id, o, ok := ParseWeaponEntry("dagger+cunning-" + CunningStealth)
	if !ok || id != "dagger" || len(o.Cunning) != 1 || o.Cunning[0] != CunningStealth {
		t.Errorf("%q %+v %v", id, o, ok)
	}
}
