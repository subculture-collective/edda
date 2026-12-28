package srd521

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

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

// useWand casts Detect Magic from the wand.
func useWand(sheet *CharacterSheet, item ItemFacts, dice Dice) (*SpellItemUse, error) {
	spell, _ := CohortSpellByID(DetectMagicID)
	casting, reason := SpellItemCasting(item, spell, 0)
	if reason != "" {
		return nil, errors.New(reason)
	}
	return UseSpellItem(sheet, item, casting, dice)
}

// #1140, #1132: one charge casts Detect Magic with no slot and no attunement;
// a Thief's 1d6 can save the charge but never waives the need for one.
func TestWandOfMagicDetection(t *testing.T) {
	plain := rogueBuild(t, 3).sheet()
	cast, err := useWand(plain, wand(3), &zeroFaces{})
	if err != nil || cast.Before != 3 || cast.After != 2 || cast.Destroyed() || cast.Charge.Roll != 0 || !strings.Contains(cast.Line(), "has 2 left") {
		t.Fatalf("%v %+v", err, cast)
	}
	// The last charge does not destroy the wand.
	if last, err := useWand(plain, wand(1), &zeroFaces{}); err != nil || last.After != 0 || last.Destroyed() {
		t.Errorf("%v %+v", err, last)
	}
	foreign, notHeld, unknown := wand(3), wand(3), wand(3)
	foreign.Owned, notHeld.Held, unknown.Charges = false, false, nil
	for name, item := range map[string]ItemFacts{
		"no charges":     wand(0),
		"not held":       notHeld,
		"foreign":        foreign,
		"unknown":        unknown,
		"another item":   func() ItemFacts { w := wand(3); w.ID = "wand-of-secrets"; return w }(),
		"too many":       wand(4),
		"negative count": wand(-1),
	} {
		if r, err := useWand(plain, item, &zeroFaces{}); err == nil {
			t.Errorf("%s accepted: %+v", name, r)
		}
	}
	// The casting keeps Detect Magic's own Concentration and action.
	spell, _ := CohortSpellByID(DetectMagicID)
	casting, _ := SpellItemCasting(wand(3), spell, 0)
	if now := casting.Supplied(spell); now.Concentration != spell.Concentration || now.Casting != CastingAction || now.Costly {
		t.Errorf("the wand's spell: %+v", now)
	}
	if note := casting.CastNote(wand(3), spell); !strings.HasPrefix(note, "Cast Detect Magic from the Wand of Magic Detection at level 1. It takes 1 charge of the 3 left, no spell slot and no component.") {
		t.Errorf("the note: %s", note)
	}
}

// Fast Hands uses any magic item that takes the Magic action with the Bonus Action, and
// nothing that takes another time.
func TestFastHandsWithAnItem(t *testing.T) {
	thief := thiefBuild(t, 3).sheet()
	spell, _ := CohortSpellByID(DetectMagicID)
	casting, _ := SpellItemCasting(wand(3), spell, 0)
	if reason := casting.FastHands(rogueBuild(t, 3).sheet(), spell); reason == "" || casting.Quick {
		t.Error("a plain Rogue has Fast Hands")
	}
	if reason := casting.FastHands(thief, spell); reason != "" || casting.Supplied(spell).Casting != CastingBonusAction {
		t.Errorf("the wand with Fast Hands: %q", reason)
	}
	for name, c := range map[string]*ItemCasting{"an oil": {Dose: CastingTenMinutes}, "a drink": {Dose: CastingBonusAction}, "a fan at work": {Time: CastingBonusAction}, "a spell that came out": {Pending: &PendingSpell{}}, "a Wish": {PaidSlot: 9}, "the hat": {PaidSlot: 1, Pulled: true}} {
		if reason := c.FastHands(thief, spell); reason != FastHandsNeedsAction {
			t.Errorf("%s: %q", name, reason)
		}
	}
	shield, _ := CohortSpellByID("shield")
	if reason := (&ItemCasting{}).FastHands(thief, shield); reason != FastHandsNeedsAction {
		t.Errorf("a Reaction: %q", reason)
	}
}

func TestUseMagicDeviceConservesChargesOnASix(t *testing.T) {
	thief := thiefBuild(t, 13).sheet()
	// A 6 keeps both charges of a 2-charge wand; a 5 spends one.
	kept, err := useWand(thief, wand(2), &zeroFaces{6})
	if err != nil || kept.After != 2 || !kept.Charge.Conserved || kept.Charge.Roll != 6 || kept.Charge.Spent != 0 || kept.Charge.Cost != 1 {
		t.Fatalf("%v %+v", err, kept)
	}
	spent, err := useWand(thief, wand(2), &zeroFaces{5})
	if err != nil || spent.After != 1 || spent.Charge.Conserved || spent.Charge.Roll != 5 {
		t.Fatalf("%v %+v", err, spent)
	}
	// A 6 never waives the need for a charge: no roll is made without one.
	dice := zeroFaces{6}
	if r, err := useWand(thief, wand(0), &dice); err == nil || len(dice) != 1 {
		t.Errorf("an empty wand: %+v (dice left %d)", r, len(dice))
	}
	// Level 12 has no Use Magic Device and rolls nothing.
	if r, err := useWand(thiefBuild(t, 12).sheet(), wand(2), &zeroFaces{}); err != nil || r.Charge.Roll != 0 || r.After != 1 {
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

// #1148: 1d3 expended charges regained at each dawn, capped at 3, and once at the
// recharge the campaign's owner sets on a plane without a dawn.
func TestWandRechargesAtDawn(t *testing.T) {
	event := WandRechargeEvent{ID: "dawn-1", Kind: RechargeDawn}
	for _, tc := range []struct{ start, die, want int }{{1, 3, 3}, {0, 2, 2}, {2, 1, 3}, {0, 3, 3}} {
		item := wand(tc.start)
		r, err := Recharge(&item, []WandRechargeEvent{event}, &zeroFaces{tc.die})
		if err != nil || len(r) != 1 || r[0].After != tc.want || r[0].Before != tc.start || r[0].Die != tc.die || r[0].EventID != "dawn-1" || *item.Charges != tc.want {
			t.Errorf("%+v: %v %+v", tc, err, r)
		}
		// The same dawn never counts twice.
		if again, err := Recharge(&item, []WandRechargeEvent{event}, &zeroFaces{}); err != nil || len(again) != 0 {
			t.Errorf("again: %v %+v", err, again)
		}
	}
	// A full wand rolls nothing, and one whose charges aren't known regains none.
	full, unknown := wand(3), wand(1)
	unknown.Charges = nil
	if r, err := Recharge(&full, []WandRechargeEvent{event}, &zeroFaces{}); err != nil || len(r) != 1 || r[0].After != 3 || r[0].Die != 0 {
		t.Errorf("full: %v %+v", err, r)
	}
	if r, err := Recharge(&unknown, []WandRechargeEvent{event}, &zeroFaces{}); err != nil || r != nil {
		t.Errorf("unknown: %v %+v", err, r)
	}
	gm := wand(0)
	if r, err := Recharge(&gm, []WandRechargeEvent{{ID: "gm-2", Kind: RechargeGM}}, &zeroFaces{3}); err != nil || len(r) != 1 || r[0].After != 3 {
		t.Errorf("GM: %v %+v", err, r)
	}
	if !slices.Contains(ClockItems(), WandOfMagicDetectionID) {
		t.Error("a dawn doesn't reach the wand")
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
	unknown := attuneRequest("candle-of-invocation")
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
	// Ioun Stones of two types are two items.
	stone := func(instance, variant string) AttuneRequest {
		record, ok := DecodeItemRecord(instance, magicRecord(t, IounStoneID, variant, "", false), true, false)
		if !ok {
			t.Fatal("no Ioun Stone")
		}
		return AttuneRequest{ItemFacts: record.ItemFacts, FocusedShortRest: true}
	}
	strength, err := Attune(plain, nil, stone("stone", "strength"))
	if err != nil || AttuneReason(plain, strength, stone("stone-2", "strength")) == "" {
		t.Errorf("a second Ioun Stone of Strength: %v", err)
	}
	if reason := AttuneReason(plain, strength, stone("stone-2", "agility")); reason != "" {
		t.Errorf("an Ioun Stone of Agility beside one of Strength: %s", reason)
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

// wornStats is the build with item records worn, as the database mirrors them.
func (f *featureBuild) wornStats(items ...map[string]any) []byte {
	for i, item := range items {
		if item["id"] == nil {
			item["id"] = fmt.Sprintf("item-%d", i)
		}
	}
	return f.stats(map[string]any{WornItemsKey: items})
}

func (f *featureBuild) wearing(items ...map[string]any) *CharacterSheet {
	f.t.Helper()
	sheet, err := Project(f.wornStats(items...), f.level, f.hp, f.hp, f.xp)
	if err != nil {
		f.t.Fatal(err)
	}
	return sheet
}

func attunedItem(id string) map[string]any {
	return map[string]any{"srd521_id": id, "srd521_attuned": true}
}

// #1144, #1147: +1 to Armor Class and every save from each distinct worn,
// attuned item of protection.
func TestProtectionItems(t *testing.T) {
	f := rogueBuild(t, 3)
	f.build.Features.ArmorClass = 14
	sheet := f.sheet()
	for name, tc := range map[string]struct {
		items []map[string]any
		bonus int
	}{
		"none":           {nil, 0},
		"the cloak":      {[]map[string]any{attunedItem(CloakOfProtectionID)}, 1},
		"the ring":       {[]map[string]any{attunedItem(RingOfProtectionID)}, 1},
		"both":           {[]map[string]any{attunedItem(CloakOfProtectionID), attunedItem(RingOfProtectionID)}, 2},
		"a second cloak": {[]map[string]any{attunedItem(CloakOfProtectionID), attunedItem(CloakOfProtectionID)}, 1},
		"unattuned":      {[]map[string]any{{"srd521_id": CloakOfProtectionID}}, 0},
		"another cloak":  {[]map[string]any{attunedItem("cloak-of-displacement")}, 0},
	} {
		got := f.wearing(tc.items...)
		if got.Defenses["armor-class"].Value != 14+tc.bonus {
			t.Errorf("%s: AC %d", name, got.Defenses["armor-class"].Value)
		}
		for k, v := range got.Saves {
			if v.Value != sheet.Saves[k].Value+tc.bonus {
				t.Errorf("%s: %s save %d", name, k, v.Value)
			}
		}
		// Neither attacks nor checks change.
		if got.Skills["stealth"].Value != sheet.Skills["stealth"].Value || got.Abilities["dexterity"].Modifier.Value != 3 {
			t.Errorf("%s: changed more than AC and saves", name)
		}
	}
	got := f.wearing(attunedItem(CloakOfProtectionID), attunedItem(RingOfProtectionID))
	if !hasTerm(got.Defenses["armor-class"], prefix+"items/"+CloakOfProtectionID) || !hasTerm(got.Defenses["armor-class"], prefix+"items/"+RingOfProtectionID) {
		t.Errorf("sources %+v", got.Defenses["armor-class"].Derivation)
	}
}

// #1145: Strength becomes 19 while attuned and worn, never lowered, and never
// written to the base.
func TestGauntletsOfOgrePower(t *testing.T) {
	for _, tc := range []struct{ base, score, modifier int }{{10, 19, 4}, {8, 19, 4}, {18, 19, 4}, {19, 19, 4}, {20, 20, 5}} {
		f := rogueBuild(t, 3)
		f.build.Abilities["strength"] = tc.base
		sheet, got := f.sheet(), f.wearing(attunedItem(GauntletsOfOgrePowerID))
		if got.Abilities["strength"].Score != tc.score || got.Abilities["strength"].Modifier.Value != tc.modifier || got.ownScore("strength") != tc.base {
			t.Errorf("STR %d: %+v", tc.base, got.Abilities["strength"])
		}
		gain := tc.modifier - sheet.Abilities["strength"].Modifier.Value
		if got.Saves["strength"].Value != sheet.Saves["strength"].Value+gain || got.Skills["athletics"].Value != sheet.Skills["athletics"].Value+gain {
			t.Errorf("STR %d: save %d athletics %d", tc.base, got.Saves["strength"].Value, got.Skills["athletics"].Value)
		}
		if got.Abilities["dexterity"].Score != 16 || got.Skills["stealth"].Value != sheet.Skills["stealth"].Value {
			t.Errorf("STR %d: collateral change", tc.base)
		}
	}
	if got := rogueBuild(t, 3).wearing(map[string]any{"srd521_id": GauntletsOfOgrePowerID}); got.Abilities["strength"].Score != 10 {
		t.Errorf("unattuned: %+v", got.Abilities["strength"])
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
