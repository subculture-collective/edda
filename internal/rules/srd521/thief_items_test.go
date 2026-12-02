package srd521

import "testing"

func intp(n int) *int { return &n }

func ownedItem(id string) ItemFacts { return ItemFacts{Instance: id + "-1", ID: id, Owned: true} }

// #1139: the Signal Whistle's blast carries 600 feet.
func TestSignalWhistleCarries600Feet(t *testing.T) {
	whistle := ownedItem(SignalWhistleID)
	for feet, heard := range map[int]bool{0: true, 600: true, 601: false, 1200: false} {
		r, err := UseSignalWhistle(whistle, ActionUtilize, intp(feet))
		if err != nil || r.Heard != heard || r.Consumed || r.DistanceFeet != feet {
			t.Errorf("%d feet: %v %+v", feet, err, r)
		}
	}
	foreign := whistle
	foreign.Owned = false
	for name, tc := range map[string]struct {
		item     ItemFacts
		action   string
		distance *int
	}{
		"unknown distance":  {whistle, ActionUtilize, nil},
		"negative":          {whistle, ActionUtilize, intp(-5)},
		"a foreign whistle": {foreign, ActionUtilize, intp(10)},
		"a spell action":    {whistle, "cast-spell", intp(10)},
		"the Magic action":  {whistle, ActionMagic, intp(10)},
		"another item":      {ownedItem("tinderbox"), ActionUtilize, intp(10)},
	} {
		if r, err := UseSignalWhistle(tc.item, tc.action, tc.distance); err == nil {
			t.Errorf("%s accepted: %+v", name, r)
		}
	}
}

func wand(charges int) ItemFacts {
	w := ownedItem(WandOfMagicDetectionID)
	w.Held, w.Charges = true, intp(charges)
	return w
}

// #1140, #1132: one charge casts Detect Magic with no slot and no attunement;
// a Thief's 1d6 can save the charge but never waives the need for one.
func TestWandOfMagicDetection(t *testing.T) {
	plain := rogueBuild(t, 3).sheet()
	cast, err := UseWand(plain, wand(3), ActionMagic, nil)
	if err != nil || cast.Spell != DetectMagicID || cast.ChargesBefore != 3 || cast.ChargesAfter != 2 || cast.SlotSpent != 0 || cast.Destroyed || cast.Charge.Roll != 0 {
		t.Fatalf("%v %+v", err, cast)
	}
	// The last charge does not destroy the wand.
	if last, err := UseWand(plain, wand(1), ActionMagic, nil); err != nil || last.ChargesAfter != 0 || last.Destroyed {
		t.Errorf("%v %+v", err, last)
	}
	foreign, notHeld, unknown := wand(3), wand(3), wand(3)
	foreign.Owned, notHeld.Held, unknown.Charges = false, false, nil
	for name, tc := range map[string]struct {
		item   ItemFacts
		action string
	}{
		"no charges":     {wand(0), ActionMagic},
		"not held":       {notHeld, ActionMagic},
		"foreign":        {foreign, ActionMagic},
		"unknown":        {unknown, ActionMagic},
		"another item":   {func() ItemFacts { w := wand(3); w.ID = "wand-of-secrets"; return w }(), ActionMagic},
		"wrong action":   {wand(3), ActionUtilize},
		"too many":       {wand(4), ActionMagic},
		"negative count": {wand(-1), ActionMagic},
	} {
		if r, err := UseWand(plain, tc.item, tc.action, nil); err == nil {
			t.Errorf("%s accepted: %+v", name, r)
		}
	}
}

func TestUseMagicDeviceConservesChargesOnASix(t *testing.T) {
	thief := thiefBuild(t, 13).sheet()
	// A 6 keeps both charges of a 2-charge wand; a 5 spends one.
	kept, err := UseWand(thief, wand(2), ActionMagic, &zeroFaces{6})
	if err != nil || kept.ChargesAfter != 2 || !kept.Charge.Conserved || kept.Charge.Roll != 6 || kept.Charge.Spent != 0 || kept.Charge.Cost != 1 {
		t.Fatalf("%v %+v", err, kept)
	}
	spent, err := UseWand(thief, wand(2), ActionMagic, &zeroFaces{5})
	if err != nil || spent.ChargesAfter != 1 || spent.Charge.Conserved || spent.Charge.Roll != 5 {
		t.Fatalf("%v %+v", err, spent)
	}
	// A 6 never waives the need for a charge: no roll is made without one.
	dice := zeroFaces{6}
	if r, err := UseWand(thief, wand(0), ActionMagic, &dice); err == nil || len(dice) != 1 {
		t.Errorf("an empty wand: %+v (dice left %d)", r, len(dice))
	}
	// Level 12 has no Use Magic Device and rolls nothing.
	if r, err := UseWand(thiefBuild(t, 12).sheet(), wand(2), ActionMagic, nil); err != nil || r.Charge.Roll != 0 || r.ChargesAfter != 1 {
		t.Errorf("%v %+v", err, r)
	}
	// The hook is generic over any charged property and cost.
	for cost, roll := range map[int]int{1: 1, 2: 3, 3: 5} {
		s, err := SpendCharges(thief, cost, &zeroFaces{roll})
		if err != nil || s.Spent != cost {
			t.Errorf("cost %d: %v %+v", cost, err, s)
		}
	}
	if s, _ := SpendCharges(thief, 3, &zeroFaces{6}); s.Spent != 0 || !s.Conserved {
		t.Errorf("%+v", s)
	}
	if _, err := SpendCharges(thief, 0, &zeroFaces{6}); err == nil {
		t.Error("a free property rolled")
	}
	if _, err := SpendCharges(thief, 1, nil); err == nil {
		t.Error("no dice accepted")
	}
}

// #1148: 1d3 expended charges regained at an authoritative dawn, capped at 3.
func TestWandRechargesAtDawn(t *testing.T) {
	event := WandRechargeEvent{ID: "dawn-1", Kind: RechargeDawn, Authoritative: true, PlaneHasDawn: true}
	for _, tc := range []struct{ start, die, want int }{{1, 3, 3}, {3, 2, 3}, {0, 2, 2}, {2, 1, 3}, {0, 3, 3}} {
		r, err := RechargeWand(wand(tc.start), event, &zeroFaces{tc.die})
		if err != nil || r.After != tc.want || r.Before != tc.start || r.Die != tc.die || r.EventID != "dawn-1" {
			t.Errorf("%+v: %v %+v", tc, err, r)
		}
	}
	applied := wand(1)
	applied.Recharged = []string{"dawn-1"}
	foreign, unknown := wand(1), wand(1)
	foreign.Owned, unknown.Charges = false, nil
	for name, tc := range map[string]struct {
		item  ItemFacts
		event WandRechargeEvent
	}{
		"a repeated dawn":                 {applied, event},
		"a client clock":                  {wand(1), WandRechargeEvent{ID: "dawn-2", Kind: RechargeDawn, PlaneHasDawn: true}},
		"a Long Rest":                     {wand(1), WandRechargeEvent{ID: "rest-1", Kind: "long-rest", Authoritative: true, PlaneHasDawn: true}},
		"a rest start":                    {wand(1), WandRechargeEvent{ID: "rest-2", Kind: "rest-start", Authoritative: true}},
		"a plane with no dawn":            {wand(1), WandRechargeEvent{ID: "dawn-3", Kind: RechargeDawn, Authoritative: true}},
		"a GM event on a plane with dawn": {wand(1), WandRechargeEvent{ID: "gm-1", Kind: RechargeGM, Authoritative: true, PlaneHasDawn: true}},
		"a foreign wand":                  {foreign, event},
		"unknown charges":                 {unknown, event},
		"no event identity":               {wand(1), WandRechargeEvent{Kind: RechargeDawn, Authoritative: true, PlaneHasDawn: true}},
	} {
		dice := zeroFaces{2}
		if r, err := RechargeWand(tc.item, tc.event, &dice); err == nil || len(dice) != 1 {
			t.Errorf("%s accepted: %+v", name, r)
		}
	}
	// A plane without a dawn takes a trusted GM event.
	gm := WandRechargeEvent{ID: "gm-2", Kind: RechargeGM, Authoritative: true}
	if r, err := RechargeWand(wand(0), gm, &zeroFaces{3}); err != nil || r.After != 3 {
		t.Errorf("%v %+v", err, r)
	}
	if _, err := RechargeWand(wand(0), event, nil); err == nil {
		t.Error("no dice accepted")
	}
}

func attuneRequest(id string) AttuneRequest {
	return AttuneRequest{ItemFacts: ownedItem(id), FocusedShortRest: true}
}

// #1141, #1131: attunement to four items for the Thief, three otherwise.
func TestAttunementCapsAndRefusals(t *testing.T) {
	plain, thief := rogueBuild(t, 12).sheet(), thiefBuild(t, 13).sheet()
	if AttunementLimit(plain) != 3 || AttunementLimit(thief) != 4 || AttunementLimit(thiefBuild(t, 12).sheet()) != 3 {
		t.Fatal("limits")
	}
	var held []Attunement
	var err error
	for _, id := range []string{CloakOfProtectionID, GauntletsOfOgrePowerID, RingOfJumpingID} {
		if held, err = Attune(plain, held, attuneRequest(id)); err != nil {
			t.Fatalf("%s: %v", id, err)
		}
	}
	// The fourth is the Thief's; anyone else is capped at three.
	if _, err := Attune(plain, held, attuneRequest(RingOfProtectionID)); err == nil {
		t.Error("a fourth attunement without Use Magic Device")
	}
	held, err = Attune(thief, held, attuneRequest(RingOfProtectionID))
	if err != nil || len(held) != 4 {
		t.Fatalf("%v %+v", err, held)
	}
	// The input slice is never altered, and a fifth is refused.
	if _, err := Attune(thief, held, AttuneRequest{ItemFacts: ownedItem("ring-of-resistance"), FocusedShortRest: true}); err == nil {
		t.Error("a fifth item")
	}
	two := held[:2:2]
	if got, _ := Attune(thief, two, attuneRequest(RingOfProtectionID)); len(two) != 2 || len(got) != 3 {
		t.Errorf("%v %v", two, got)
	}

	foreign := attuneRequest(CloakOfProtectionID)
	foreign.Owned = false
	interrupted, none, identify := attuneRequest(CloakOfProtectionID), attuneRequest(CloakOfProtectionID), attuneRequest(CloakOfProtectionID)
	interrupted.RestInterrupted, none.FocusedShortRest, identify.IdentifyRest = true, false, true
	unknown := attuneRequest("amulet-of-health")
	noInstance := attuneRequest(CloakOfProtectionID)
	noInstance.Instance = ""
	for name, req := range map[string]AttuneRequest{
		"a foreign item":                   foreign,
		"an interrupted rest":              interrupted,
		"no focused rest":                  none,
		"the identification rest":          identify,
		"an item Edda has no protocol for": unknown,
		"no item identity":                 noInstance,
	} {
		if reason := AttuneReason(plain, nil, req); reason == "" {
			t.Errorf("%s accepted", name)
		}
	}
	// The same item twice, and two Rings of Protection, are refused.
	one, _ := Attune(plain, nil, attuneRequest(RingOfProtectionID))
	if AttuneReason(plain, one, attuneRequest(RingOfProtectionID)) == "" {
		t.Error("the same item twice")
	}
	second := attuneRequest(RingOfProtectionID)
	second.Instance = "ring-of-protection-2"
	if AttuneReason(plain, one, second) == "" {
		t.Error("two Rings of Protection")
	}
}

func TestAttunementEnds(t *testing.T) {
	for _, tc := range []struct {
		e    AttunementEvent
		want bool
	}{
		{AttunementEvent{Kind: AttunementPrerequisiteLost}, true},
		{AttunementEvent{Kind: AttunementDeath}, true},
		{AttunementEvent{Kind: AttunementOtherAttunes}, true},
		{AttunementEvent{Kind: AttunementDistance, DistanceFeet: 101, Hours: 24}, true},
		{AttunementEvent{Kind: AttunementDistance, DistanceFeet: 100, Hours: 24}, false},
		{AttunementEvent{Kind: AttunementDistance, DistanceFeet: 500, Hours: 23}, false},
		{AttunementEvent{Kind: AttunementShortRest}, true},
		{AttunementEvent{Kind: AttunementShortRest, Cursed: true}, false},
		{AttunementEvent{Kind: "sleep"}, false},
	} {
		if AttunementEnds(tc.e) != tc.want {
			t.Errorf("%+v", tc.e)
		}
	}
}

func worn(id string) ItemFacts {
	i := ownedItem(id)
	i.Worn, i.Attuned = true, true
	return i
}

// #1144, #1147: +1 to Armor Class and every save from each distinct worn,
// attuned item of protection.
func TestProtectionItems(t *testing.T) {
	f := rogueBuild(t, 3)
	f.build.Features.ArmorClass = 14
	sheet := f.sheet()
	saves := map[string]int{}
	for k, v := range sheet.Saves {
		saves[k] = v.Value
	}
	cloak, ring := worn(CloakOfProtectionID), worn(RingOfProtectionID)
	for name, tc := range map[string]struct {
		items []ItemFacts
		bonus int
	}{
		"none": {nil, 0}, "the cloak": {[]ItemFacts{cloak}, 1}, "the ring": {[]ItemFacts{ring}, 1}, "both": {[]ItemFacts{cloak, ring}, 2},
		"a second cloak": {[]ItemFacts{cloak, func() ItemFacts { c := cloak; c.Instance = "cloak-2"; return c }()}, 1},
	} {
		got := WithProtectionItems(sheet, tc.items)
		if got.Defenses["armor-class"].Value != 14+tc.bonus {
			t.Errorf("%s: AC %d", name, got.Defenses["armor-class"].Value)
		}
		for k, v := range got.Saves {
			if v.Value != saves[k]+tc.bonus {
				t.Errorf("%s: %s save %d", name, k, v.Value)
			}
		}
		// Neither attacks nor checks change, and the source sheet is untouched.
		if got.Skills["stealth"].Value != sheet.Skills["stealth"].Value || got.Abilities["dexterity"].Score != 16 || sheet.Defenses["armor-class"].Value != 14 || sheet.Saves["dexterity"].Value != saves["dexterity"] {
			t.Errorf("%s: changed more than AC and saves", name)
		}
	}
	for name, item := range map[string]ItemFacts{
		"merely held":   func() ItemFacts { c := cloak; c.Worn = false; c.Held = true; return c }(),
		"unattuned":     func() ItemFacts { c := cloak; c.Attuned = false; return c }(),
		"foreign":       func() ItemFacts { c := cloak; c.Owned = false; return c }(),
		"another cloak": func() ItemFacts { c := cloak; c.ID = "cloak-of-displacement"; return c }(),
	} {
		if bonus, _ := ProtectionBonus([]ItemFacts{item}); bonus != 0 || WithProtectionItems(sheet, []ItemFacts{item}) != sheet {
			t.Errorf("%s gave a bonus", name)
		}
	}
	got := WithProtectionItems(sheet, []ItemFacts{cloak, ring})
	if !hasTerm(got.Defenses["armor-class"], prefix+"items/"+CloakOfProtectionID) || !hasTerm(got.Defenses["armor-class"], prefix+"items/"+RingOfProtectionID) {
		t.Errorf("sources %+v", got.Defenses["armor-class"].Derivation)
	}
}

// #1145: Strength becomes 19 while attuned and worn, never lowered, and never
// written to the base.
func TestGauntletsOfOgrePower(t *testing.T) {
	gauntlets := worn(GauntletsOfOgrePowerID)
	for _, tc := range []struct{ base, score, modifier int }{{10, 19, 4}, {8, 19, 4}, {18, 19, 4}, {19, 19, 4}, {20, 20, 5}} {
		f := rogueBuild(t, 3)
		f.build.Abilities["strength"] = tc.base
		sheet := f.sheet()
		got := WithGauntlets(sheet, []ItemFacts{gauntlets})
		if got.Abilities["strength"].Score != tc.score || got.Abilities["strength"].Modifier.Value != tc.modifier {
			t.Errorf("STR %d: %+v", tc.base, got.Abilities["strength"])
		}
		if got.Saves["strength"].Value != sheet.Saves["strength"].Value+tc.modifier-sheet.Abilities["strength"].Modifier.Value || got.Skills["athletics"].Value != sheet.Skills["athletics"].Value+tc.modifier-sheet.Abilities["strength"].Modifier.Value {
			t.Errorf("STR %d: save %d athletics %d", tc.base, got.Saves["strength"].Value, got.Skills["athletics"].Value)
		}
		// Dexterity is not substituted, and the base sheet is not mutated.
		if got.Abilities["dexterity"].Score != 16 || sheet.Abilities["strength"].Score != tc.base || got.Skills["stealth"].Value != sheet.Skills["stealth"].Value {
			t.Errorf("STR %d: collateral change", tc.base)
		}
	}
	sheet := rogueBuild(t, 3).sheet()
	for name, item := range map[string]ItemFacts{
		"held":       func() ItemFacts { g := gauntlets; g.Worn = false; g.Held = true; return g }(),
		"unattuned":  func() ItemFacts { g := gauntlets; g.Attuned = false; return g }(),
		"foreign":    func() ItemFacts { g := gauntlets; g.Owned = false; return g }(),
		"other item": func() ItemFacts { g := gauntlets; g.ID = "belt-of-giant-strength"; return g }(),
	} {
		if WithGauntlets(sheet, []ItemFacts{item}) != sheet {
			t.Errorf("%s changed Strength", name)
		}
	}
	// Removing the gauntlets restores the real score, not a stale 10.
	if again := WithGauntlets(sheet, nil); again.Abilities["strength"].Score != 10 {
		t.Errorf("%+v", again.Abilities["strength"])
	}
}

func ring(worn bool) ItemFacts {
	r := ownedItem(RingOfJumpingID)
	r.Worn, r.Attuned = worn, worn
	return r
}

// #1146: the Ring of Jumping casts Jump on its wearer, a Bonus Action, no slot.
func TestRingOfJumping(t *testing.T) {
	effect, err := CastRingOfJumping(ring(true), true, "rogue", "rogue", "cast-1", 100)
	if err != nil || effect.Spell != JumpSpell || effect.Potency != 30 || effect.ExpiresAt != 160 || effect.CasterID != "rogue" || !effect.valid() {
		t.Fatalf("%v %+v", err, effect)
	}
	unattuned := ring(true)
	unattuned.Attuned = false
	unworn := ring(true)
	unworn.Worn = false
	foreign := ring(true)
	foreign.Owned = false
	other := ring(true)
	other.ID = RingOfProtectionID
	for name, tc := range map[string]struct {
		item        ItemFacts
		bonus       bool
		target, own string
	}{
		"another creature": {ring(true), true, "ally", "rogue"},
		"no target":        {ring(true), true, "", "rogue"},
		"unattuned":        {unattuned, true, "rogue", "rogue"},
		"unworn":           {unworn, true, "rogue", "rogue"},
		"foreign":          {foreign, true, "rogue", "rogue"},
		"another ring":     {other, true, "rogue", "rogue"},
		"no Bonus Action":  {ring(true), false, "rogue", "rogue"},
	} {
		if _, err := CastRingOfJumping(tc.item, tc.bonus, tc.target, tc.own, "cast-2", 0); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := CastRingOfJumping(ring(true), true, "rogue", "rogue", "", 0); err == nil {
		t.Error("no cast identity")
	}
	// Taking the ring off prevents new casts; the cast already made is its own
	// effect and is unchanged by the item.
	if RingOfJumpingReason(ring(false), true, "rogue", "rogue") == "" || !effect.valid() {
		t.Error("the ring's removal changed the stored effect or allowed a cast")
	}
}

func TestSpellJumpSpendsTenFeetOncePerTurn(t *testing.T) {
	for _, feet := range []int{1, 20, 30} {
		if cost, err := SpellJumpCost(feet, false, 30); err != nil || cost != 10 {
			t.Errorf("%d feet: %d %v", feet, cost, err)
		}
	}
	for name, tc := range map[string]struct {
		feet, left int
		used       bool
	}{"31 feet": {31, 30, false}, "0 feet": {0, 30, false}, "a second jump": {20, 30, true}, "9 feet of movement": {20, 9, false}} {
		if _, err := SpellJumpCost(tc.feet, tc.used, tc.left); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}
