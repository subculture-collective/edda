package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

// #2357 I34, I37: Speeds, the jump, proficiency and damage with bows, and
// Truesight from what a character wears.
func TestWornMovementAndBows(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	f.build.Armor, f.build.Abilities["strength"], f.build.Features.ArmorClass = "plate-armor", 10, 0
	own := f.wornSheet()
	boots := magicRecord(t, BootsOfStridingID, "standard", "", true)
	striding := f.wornSheet(boots)
	if own.SpeedFeet() != 20 || striding.SpeedFeet() != 30 || !SpringingBoots(f.wearingStats(boots), 0) || SpringingBoots(f.stats(nil), 0) {
		t.Errorf("Speed %d, in the boots %d", own.SpeedFeet(), striding.SpeedFeet())
	}
	if !slices.ContainsFunc(striding.Capabilities, func(c Capability) bool { return c.ID == JumpSpell }) {
		t.Error("the boots offer no jump")
	}

	// A Climb or Swim Speed equal to the Speed follows it, also under the armor's
	// penalty.
	gloves, slippers := f.wornSheet(magicRecord(t, GlovesOfSwimmingID, "standard", "", true)), f.wornSheet(magicRecord(t, SpiderSlippersID, "standard", "", true))
	if gloves.ClimbSpeed != 20 || gloves.SwimSpeed != 20 || slippers.ClimbSpeed != 20 || slippers.SwimSpeed != own.SwimSpeed {
		t.Errorf("gloves %d/%d, slippers %d/%d", gloves.ClimbSpeed, gloves.SwimSpeed, slippers.ClimbSpeed, slippers.SwimSpeed)
	}
	if !slices.ContainsFunc(slippers.Capabilities, func(c Capability) bool { return strings.Contains(c.Label, "walls and ceilings") }) {
		t.Error("the slippers say nothing of walls")
	}
	fast := f.wornSheet(magicRecord(t, GlovesOfSwimmingID, "standard", "", true))
	fast.changeSpeed(fast.SpeedFeet(), derived(append(slices.Clone(fast.Speed.Derivation), Term{Label: "Longstrider", Value: 10})...))
	if fast.SpeedFeet() != 30 || fast.ClimbSpeed != 30 || fast.SwimSpeed != 30 {
		t.Errorf("faster: %d, %d, %d", fast.SpeedFeet(), fast.ClimbSpeed, fast.SwimSpeed)
	}

	robe := f.wornSheet(magicRecord(t, RobeOfEyesID, "standard", "", true))
	senses := map[string]int{}
	for _, s := range robe.Senses {
		senses[s.ID] = s.Feet
	}
	if senses["darkvision"] != 120 || senses[TruesightSense] != 120 || len(robe.Senses) != 2 {
		t.Errorf("Robe of Eyes: %+v", robe.Senses)
	}

	// A Rogue has no training with a Longbow.
	w := resourceBuild(t, "rogue", 5, 10)
	bracers := magicRecord(t, BracersOfArcheryID, "standard", "", true)
	plain, archer := w.wornSheet(), w.wornSheet(bracers)
	for id, bow := range map[string]bool{"longbow": true, "shortbow": true, "light-crossbow": false, "dagger": false} {
		weapon, ok := LookupWeapon(id)
		if !ok {
			t.Fatal(id)
		}
		before, err := WeaponModifier(plain, weapon)
		if err != nil {
			t.Fatal(err)
		}
		after, err := WeaponModifier(archer, weapon)
		if err != nil {
			t.Fatal(err)
		}
		gain := 0
		if bow && !WeaponProficient("rogue", weapon.ItemWeapon) {
			gain = plain.Proficiency.Value
		}
		bonus := 0
		if bow {
			bonus = 2
		}
		if after.Value != before.Value+gain || archer.BowItem(weapon).Value != bonus || WeaponDamageModifier(archer, weapon, IncomingAttack{}, false) != WeaponDamageModifier(plain, weapon, IncomingAttack{}, false)+bonus {
			t.Errorf("%s: %+v then %+v", id, before, after)
		}
	}
}

// #2357 I37: with a Periapt of Wound Closure a 9 or lower on a Death Saving Throw
// counts as a 10, and a Hit Point Die gives back twice as much.
func TestPeriaptOfWoundClosure(t *testing.T) {
	f := resourceBuild(t, "fighter", 5, 10)
	periapt := f.wornSheet(magicRecord(t, PeriaptOfWoundsID, "standard", "", true))
	if f.sheet().Mending() != "" || f.sheet().HitDieHeals(7) != 7 || periapt.HitDieHeals(7) != 14 || (*CharacterSheet)(nil).HitDieHeals(7) != 7 {
		t.Fatal("Hit Dice")
	}
	for face, want := range map[int]struct {
		outcome, says string
		raised        int
	}{
		1:  {"success", "d20 1 counts as 10 with the Periapt of Wound Closure", 10},
		9:  {"success", "d20 9 counts as 10 with the Periapt of Wound Closure", 10},
		10: {"success", "d20 10", 0},
		20: {"natural-20", "", 0},
	} {
		r, err := resolveDeathSave(DeathSaves{}, 40, "", "", &zeroFaces{face}, false, false, false, false, Wards{}, periapt.Mending(), nil)
		if err != nil {
			t.Fatal(err)
		}
		if r.Die != face || r.Raised != want.raised || !strings.Contains(r.Reason, want.says) || slices.Contains(r.SourceIDs, periapt.Mending()) != (want.raised > 0) || face < 20 && (r.Outcome != want.outcome || r.After.Successes != 1 || r.After.Failures != 0) || face == 20 && r.HPAfter != 1 {
			t.Errorf("a %d: %+v", face, r)
		}
	}
}

// #2357 I37, I44: when the Periapt of Health and the Pearl of Power can be used,
// and the slot the pearl gives back.
func TestWornUses(t *testing.T) {
	f := resourceBuild(t, "wizard", 9, 10)
	record := func(family string, attuned bool, charges int) ItemRecord {
		var keys map[string]any
		_ = json.Unmarshal(magicRecord(t, family, "standard", "", attuned), &keys)
		if charges >= 0 {
			keys[ItemChargesKey] = charges
		}
		raw, _ := json.Marshal(keys)
		r, ok := DecodeItemRecord("item", raw, true, false)
		if !ok {
			t.Fatal(family)
		}
		return r
	}
	worn := func(r ItemRecord) ItemRecord { r.Worn = true; return r }
	hurt, whole, down := f.sheet(), f.sheet(), f.sheet()
	hurt.HP.Value, down.HP.Value = 5, 0
	stats := f.stats(nil)
	for name, tc := range map[string]struct {
		sheet *CharacterSheet
		item  ItemRecord
		want  string
	}{
		"ready":          {hurt, worn(record(PeriaptOfHealthID, true, -1)), ""},
		"not worn":       {hurt, record(PeriaptOfHealthID, true, -1), "Put on"},
		"not attuned":    {hurt, worn(record(PeriaptOfHealthID, false, -1)), "Attune"},
		"used":           {hurt, worn(record(PeriaptOfHealthID, true, 0)), "until the next dawn"},
		"unhurt":         {whole, worn(record(PeriaptOfHealthID, true, 1)), "all your Hit Points"},
		"at 0":           {down, worn(record(PeriaptOfHealthID, true, 1)), "at least 1 Hit Point"},
		"no slot is out": {hurt, record(PearlOfPowerID, true, 1), "no expended spell slot"},
		"another item":   {hurt, worn(record(RingOfWarmthID, true, -1)), "not an item"},
	} {
		if got := WornUseReason(tc.sheet, stats, tc.item, 0); (got == "") != (tc.want == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q", name, got)
		}
	}

	f.build.Features.SlotsSpent = []int{1, 0, 0, 2}
	if level := PearlSlot(f.sheet()); level != 1 {
		t.Fatalf("a level 4 slot counts: %d", level)
	}
	f.build.Features.SlotsSpent = []int{1, 2}
	if level := PearlSlot(f.sheet()); level != 2 || WornUseReason(f.sheet(), stats, record(PearlOfPowerID, true, 1), 0) != "" {
		t.Fatalf("the highest expended slot: %d", level)
	}
	if !RegainSlot(&f.build, 2) || !slices.Equal(f.build.Features.SlotsSpent, []int{1, 1}) || RegainSlot(&f.build, 3) || !RegainSlot(&f.build, 1) || !RegainSlot(&f.build, 2) || f.build.Features.SlotsSpent != nil {
		t.Fatalf("slots: %v", f.build.Features.SlotsSpent)
	}

	warlock := resourceBuild(t, "warlock", 5, 10)
	warlock.build.Features.PactSlotsSpent = 2
	if level := PearlSlot(warlock.sheet()); level != 3 || !RegainSlot(&warlock.build, level) || warlock.build.Features.PactSlotsSpent != 1 {
		t.Fatalf("a Pact Magic slot: level %d, %d spent", level, warlock.build.Features.PactSlotsSpent)
	}

	healed, err := RollPeriaptHealing(hurt, &zeroFaces{3, 4})
	if err != nil || healed.Total != 9 || healed.Bonus != 2 {
		t.Fatalf("2d4 + 2: %+v %v", healed, err)
	}
	if ids := ClockItems(); !slices.Contains(ids, PeriaptOfHealthID) || !slices.Contains(ids, PearlOfPowerID) || MaxCharges(PearlOfPowerID) != 1 {
		t.Fatalf("dawn: %v", ids)
	}
	sheet, stones := f.wornSheet(), magicRecord(t, PeriaptOfHealthID, "standard", "", true)
	if name, _ := SpeciesSaveAdvantage(sheet, "constitution", ConditionPoisoned); name != "" {
		t.Fatal("Advantage without the periapt")
	}
	if name, _ := SpeciesSaveAdvantage(f.wornSheet(stones), "constitution", ConditionPoisoned); name != "Periapt of Health" {
		t.Fatalf("against Poisoned: %q", name)
	}
}
