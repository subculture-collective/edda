package srd521

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func wave2Sheet(t *testing.T, spells string, level int) (*CharacterSheet, []byte) {
	t.Helper()
	stats := rangerCohortStats(spells, "[4,3,3,1,0,0,0,0,0]", true)
	sheet, err := Project(stats, level, 108, 108, 120000)
	if err != nil {
		t.Fatal(err)
	}
	return sheet, stats
}

// buildOf is the saved build in stats.
func buildOf(t *testing.T, stats []byte) *Build {
	t.Helper()
	var envelope struct {
		Build Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		t.Fatal(err)
	}
	return &envelope.Build
}

func TestWave2SpellsAreOnTheRangerList(t *testing.T) {
	spells := `["druidcraft","elementalism","produce-flame","locate-animals-or-plants","protection-from-energy","water-breathing","water-walk","nondetection","wind-wall","hunters-mark"]`
	sheet, _ := wave2Sheet(t, spells, 13)
	if len(sheet.Spellcasting.Spells) != 10 {
		t.Fatalf("spells: %d", len(sheet.Spellcasting.Spells))
	}
	message, _ := wave2Sheet(t, `["message"]`, 13)
	if spells := message.Spellcasting.Spells; len(spells) != 1 || spells[0].ID != MessageSpell {
		t.Fatalf("Druidic Warrior: %+v", spells)
	}
	// A Druid cantrip needs Druidic Warrior; a spell off the Ranger list is refused.
	for name, stats := range map[string][]byte{
		"Druidcraft without the style": rangerCohortStats(`["druidcraft"]`, "[4,3,3,1,0,0,0,0,0]", false),
		"Message without the style":    rangerCohortStats(`["message"]`, "[4,3,3,1,0,0,0,0,0]", false),
		"Off-list Fireball":            rangerCohortStats(`["fireball"]`, "[4,3,3,1,0,0,0,0,0]", true),
	} {
		if _, err := Project(stats, 13, 108, 108, 120000); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestWave2Choices(t *testing.T) {
	byID := func(id string) CohortSpell {
		s, ok := CohortSpellByID(id)
		if !ok {
			t.Fatalf("no spell %s", id)
		}
		return s
	}
	for _, id := range []string{DruidcraftSpell, ElementalismSpell, ProtectionFromEnergySpell, LocateAnimalsOrPlants} {
		if !byID(id).ChoiceRequired() {
			t.Errorf("%s needs a choice", id)
		}
		if _, _, ok := ParseCohortEntry(id + ":nonsense"); ok {
			t.Errorf("%s accepted an unlisted choice", id)
		}
	}
	for entry, want := range map[string]bool{
		"druidcraft:weather": true, "druidcraft:bloom": true, "druidcraft:lightning": false,
		"elementalism:air": true, "elementalism:sculpt-water": true, "elementalism:sculpt-stone": false, "elementalism:sculpt-metal": false,
		"protection-from-energy:thunder": true, "protection-from-energy:force": false, "protection-from-energy:poison": false,
		"locate-animals-or-plants:wolf": true, "locate-animals-or-plants:ritual-wolf": true, "locate-animals-or-plants:dragon": false, "locate-animals-or-plants:ritual": false,
		"produce-flame:attack": true, "produce-flame:extinguish": true, "produce-flame:ritual": false,
		"hunters-mark:move": true, "water-walk:ritual": true, "water-breathing:ritual": true,
	} {
		if _, _, ok := ParseCohortEntry(entry); ok != want {
			t.Errorf("%s: %v", entry, ok)
		}
	}
	// Protection from Energy offers Acid, Cold, Fire, Lightning and Thunder only.
	var types []string
	for _, c := range byID(ProtectionFromEnergySpell).Choices() {
		types = append(types, c.ID)
	}
	if !slices.Equal(types, []string{"acid", "cold", "fire", "lightning", "thunder"}) {
		t.Fatalf("types: %v", types)
	}
	// Hurling the flame is a Magic action that casts nothing; casting is a Bonus Action.
	flame := byID(ProduceFlameSpell)
	if flame.CastingFor("") != CastingBonusAction || flame.CastingFor(FlameAttack) != CastingAction || flame.NeedsComponents(FlameAttack) || !flame.NeedsComponents("") || flame.NeedsComponents(CohortExtinguish) {
		t.Fatal("Produce Flame casting")
	}
	if byID(HuntersMarkSpell).NeedsComponents(CohortMove) || !FollowUp(CohortMove) {
		t.Fatal("moving Hunter's Mark casts nothing")
	}
}

func TestDruidcraftAndElementalismAreHarmlessEffects(t *testing.T) {
	for _, choice := range []string{DruidcraftBloom, DruidcraftSensory, DruidcraftFire} {
		if text, ok := DruidcraftOutcome(choice, ""); !ok || strings.Contains(text, "damage") {
			t.Errorf("%s: %q", choice, text)
		}
	}
	// The weather sensor shows only a ruled forecast, never an invented one.
	if _, ok := DruidcraftOutcome(DruidcraftWeather, ""); ok {
		t.Fatal("a forecast without a ruling")
	}
	if _, ok := DruidcraftOutcome(DruidcraftWeather, "meteor-shower"); ok {
		t.Fatal("an unknown forecast")
	}
	if text, ok := DruidcraftOutcome(DruidcraftWeather, "snow"); !ok || !strings.Contains(text, "falling snowflakes") || !strings.Contains(text, "24 hours") || !strings.Contains(text, "1 round") {
		t.Fatalf("snow: %q", text)
	}
	if _, ok := DruidcraftOutcome("control-weather", ""); ok {
		t.Fatal("weather control")
	}
	for _, choice := range []string{ElementalismAir, ElementalismEarth, ElementalismFire, ElementalismWater, "sculpt-dirt", "sculpt-sand", "sculpt-fire", "sculpt-smoke", "sculpt-mist", "sculpt-water"} {
		if text, ok := ElementalismOutcome(choice); !ok || text == "" {
			t.Errorf("%s refused", choice)
		}
	}
	for _, choice := range []string{"sculpt-stone", "sculpt-metal", "sculpt-", "lava", ""} {
		if _, ok := ElementalismOutcome(choice); ok {
			t.Errorf("%q accepted", choice)
		}
	}
	if text, _ := ElementalismOutcome(ElementalismAir); !strings.Contains(text, "holds open") {
		t.Fatalf("a held door is unaffected: %q", text)
	}
}

func TestProduceFlameAttackAndFlame(t *testing.T) {
	flame := &FlameEffect{CastID: "f", StartedAt: 100, ExpiresAt: 100 + ProduceFlameSeconds}
	if !flame.Live(100) || !flame.Live(699) || flame.Live(700) || flame.Live(99) || (*FlameEffect)(nil).Live(100) {
		t.Fatal("the flame lasts 10 minutes")
	}
	if (&FlameEffect{CastID: "f", StartedAt: 100, ExpiresAt: 100 + 3600}).Live(200) || (&FlameEffect{StartedAt: 100, ExpiresAt: 700}).Live(200) {
		t.Fatal("an invalid flame is not live")
	}
	// Dismissal costs no action but needs a live flame and a caster who isn't Incapacitated.
	if FlameDismissal(flame, "mira", false, 200) != "" {
		t.Fatal("a live flame can be dismissed")
	}
	for name, got := range map[string]string{
		"incapacitated": FlameDismissal(flame, "mira", true, 200),
		"expired":       FlameDismissal(flame, "mira", false, 700),
		"none":          FlameDismissal(nil, "mira", false, 200),
	} {
		if got == "" {
			t.Errorf("%s accepted", name)
		}
	}
	// The attack is a ranged Fire attack: 1d8, one more die at total levels 5, 11 and 17.
	if a, ok := AttackSpellByID(ProduceFlameSpell); !ok || a.Sides != 8 || a.Type != "fire" || !a.Ranged {
		t.Fatalf("attack: %+v", a)
	}
	// The saved flame is valid only for the spell's exact duration. A scroll can
	// make it for a caster who doesn't have the spell.
	stats := func(flame string, spells string) []byte {
		raw := string(rangerCohortStats(spells, "[4,3,3,1,0,0,0,0,0]", true))
		return []byte(strings.Replace(raw, `"druidic_warrior":true,`, `"druidic_warrior":true,"flame":`+flame+`,`, 1))
	}
	for name, c := range map[string]struct {
		flame, spells string
		ok            bool
	}{
		"live":          {`{"cast_id":"f","started_at":0,"expires_at":600}`, `["produce-flame"]`, true},
		"an hour":       {`{"cast_id":"f","started_at":0,"expires_at":3600}`, `["produce-flame"]`, false},
		"from a scroll": {`{"cast_id":"f","started_at":0,"expires_at":600}`, `["druidcraft"]`, true},
		"no cast":       {`{"cast_id":"","started_at":0,"expires_at":600}`, `["produce-flame"]`, false},
		"negative time": {`{"cast_id":"f","started_at":-5,"expires_at":595}`, `["produce-flame"]`, false},
	} {
		if _, err := Project(stats(c.flame, c.spells), 13, 108, 108, 120000); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestProtectionFromEnergyResistsOneChosenType(t *testing.T) {
	for _, damageType := range ProtectionTypes {
		got := ProtectionResistances("cast", damageType)
		if len(got) != 1 || got[0].DamageType != damageType || got[0].Validate() != nil {
			t.Errorf("%s: %+v", damageType, got)
		}
	}
	for _, damageType := range []string{"force", "poison", "necrotic", "radiant", "psychic", "bludgeoning", ""} {
		if got := ProtectionResistances("cast", damageType); got != nil {
			t.Errorf("%s resisted", damageType)
		}
	}
	// The saved concentration needs one of the five types and exactly one recipient.
	stats := func(c string) []byte {
		raw := string(rangerCohortStats(`["protection-from-energy"]`, "[4,3,3,1,0,0,0,0,0]", true))
		return []byte(strings.Replace(raw, `"casting":{`, `"casting":{"concentration":`+c+`,`, 1))
	}
	for name, c := range map[string]struct {
		json string
		ok   bool
	}{
		"fire":      {`{"id":"c","spell":"protection-from-energy","started_at":0,"expires_at":3600,"recipient_ids":["a"],"choice":"fire"}`, true},
		"force":     {`{"id":"c","spell":"protection-from-energy","started_at":0,"expires_at":3600,"recipient_ids":["a"],"choice":"force"}`, false},
		"no choice": {`{"id":"c","spell":"protection-from-energy","started_at":0,"expires_at":3600,"recipient_ids":["a"]}`, false},
		"two":       {`{"id":"c","spell":"protection-from-energy","started_at":0,"expires_at":3600,"recipient_ids":["a","b"],"choice":"fire"}`, false},
		"two hours": {`{"id":"c","spell":"protection-from-energy","started_at":0,"expires_at":7200,"recipient_ids":["a"],"choice":"fire"}`, false},
	} {
		if _, err := Project(stats(c.json), 13, 108, 108, 120000); (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWaterEffectsAndNondetectionAreListedOnTheSheet(t *testing.T) {
	for spell, seconds := range map[string]int{WaterBreathingSpell: 24 * 3600, WaterWalkSpell: 3600, NondetectionSpell: 8 * 3600} {
		if RangerEffectSeconds(spell) != seconds || RangerEffectPotency(spell) != 1 {
			t.Errorf("%s: %d", spell, RangerEffectSeconds(spell))
		}
		sheet, _ := wave2Sheet(t, `["water-breathing","water-walk","nondetection"]`, 13)
		ApplyRangerEffects(sheet, []RangerEffect{effect(spell, "a", 100)}, "mira", 100)
		if !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool { return c.ID == spell && !c.Playable }) {
			t.Errorf("%s not listed: %+v", spell, sheet.Capabilities)
		}
		// It ends at its duration.
		after, _ := wave2Sheet(t, `["water-breathing","water-walk","nondetection"]`, 13)
		ApplyRangerEffects(after, []RangerEffect{effect(spell, "a", 100)}, "mira", 100+seconds)
		if slices.ContainsFunc(after.Capabilities, func(c Capability) bool { return c.ID == spell }) {
			t.Errorf("%s outlived its duration", spell)
		}
	}
	// Casts don't stack: two casts list the effect once.
	sheet, _ := wave2Sheet(t, `["water-walk"]`, 13)
	ApplyRangerEffects(sheet, []RangerEffect{effect(WaterWalkSpell, "a", 100), effect(WaterWalkSpell, "b", 200)}, "mira", 300)
	if n := len(slices.DeleteFunc(slices.Clone(sheet.Capabilities), func(c Capability) bool { return c.ID != WaterWalkSpell })); n != 1 {
		t.Fatalf("stacked: %+v", sheet.Capabilities)
	}
	// Water Breathing and Water Walk cover ten creatures; Nondetection one, by touch.
	for _, id := range []string{WaterBreathingSpell, WaterWalkSpell} {
		if s, _ := CohortSpellByID(id); s.MaxTargets != 10 || s.RangeFeet != 30 || !s.Ritual {
			t.Errorf("%s: %+v", id, s)
		}
	}
	if s, _ := CohortSpellByID(NondetectionSpell); s.MaxTargets != 0 || s.RangeFeet != 5 || !s.Costly || s.Ritual {
		t.Errorf("Nondetection: %+v", s)
	}
}

func TestLocateAnimalsOrPlantsFindsTheClosestOfAKindWithinFiveMiles(t *testing.T) {
	finds := []NatureFind{
		{"wolf", "north", 3000}, {"wolf", "east", 900}, {"oak", "south", 100}, {"bear", "west", LocateNatureFeet}, {"deer", "up", LocateNatureFeet + 1}, {"snake", "sideways", 10},
	}
	if f, ok := ClosestNature(finds, "wolf"); !ok || f.Direction != "east" || f.DistanceFeet != 900 {
		t.Fatalf("wolf: %+v %v", f, ok)
	}
	if f, ok := ClosestNature(finds, "bear"); !ok || f.DistanceFeet != 26400 {
		t.Fatalf("exactly 5 miles: %+v %v", f, ok)
	}
	for _, kind := range []string{"deer", "snake", "spider", "dragon", ""} {
		if _, ok := ClosestNature(finds, kind); ok {
			t.Errorf("%q found: beyond 5 miles, an unstated direction, absent or not a kind", kind)
		}
	}
	if LocateKind("ritual-wolf") != "wolf" || LocateKind("wolf") != "wolf" {
		t.Fatal("the Ritual prefix")
	}
}

func TestWindWallIsAnAreaSpellThatDamagesOnAppearance(t *testing.T) {
	area, ok := AreaSpellByID(WindWallSpell)
	spell := circleSpellByID(WindWallSpell)
	if !ok || area.Ability != "strength" || !area.HalfOnSave || !area.AllowsSize(50, 3, 3) || !area.AllowsSize(1, 3, 3) || area.AllowsSize(51, 3, 3) || area.AllowsSize(0, 3, 3) {
		t.Fatalf("area: %+v", area)
	}
	if spell.Level != 3 || spell.Concentration != 60 || spell.RangeFeet != 120 || spell.MaterialText == "" || ZoneSpell(WindWallSpell) {
		t.Fatalf("spell: %+v", spell)
	}
	// 4d8 Bludgeoning at slot 3; one more die for each slot level above.
	for slot, count := range map[int]int{3: 4, 4: 5, 5: 6} {
		rolls, err := RollAreaDamage(spell, 13, slot, cohortFace(5))
		if err != nil || len(rolls) != 1 || rolls[0].Type != "bludgeoning" || len(rolls[0].Dice) != count || rolls[0].Total != 5*count {
			t.Errorf("slot %d: %+v %v", slot, rolls, err)
		}
	}
	if _, err := RollAreaDamage(spell, 13, 2, cohortFace(5)); err == nil {
		t.Fatal("a level 2 slot")
	}
	if area.SaveDamage(20, false) != 20 || area.SaveDamage(20, true) != 10 {
		t.Fatal("half on a success")
	}
}

func TestHuntersMarkMoveIsAFollowUp(t *testing.T) {
	sheet, stats := wave2Sheet(t, `["hunters-mark"]`, 13)
	b := buildOf(t, stats)
	b.Casting.Concentration = &Concentration{ID: "c", Spell: HuntersMarkSpell, StartedAt: 0, ExpiresAt: 3600, RecipientIDs: []string{"owl"}}
	r, err := BeginCohortCast(b, sheet, "hunters-mark:move", 0, "act", 100)
	if err != nil || r.SlotsAfter != r.SlotsBefore || r.After == nil || r.After.ID != "c" || r.After.ExpiresAt != 3600 || b.Casting.SpellCohort.Slots != [9]int{4, 3, 3, 1} {
		t.Fatalf("move: %+v %v", r, err)
	}
	// No slot, and only while the mark lives.
	if _, err := BeginCohortCast(b, sheet, "hunters-mark:move", 1, "act", 100); err == nil {
		t.Fatal("a slot was spent to move")
	}
	if _, err := BeginCohortCast(b, sheet, "hunters-mark:move", 0, "act", 3600); err == nil {
		t.Fatal("an expired mark moved")
	}
	b.Casting.Concentration = nil
	if _, err := BeginCohortCast(b, sheet, "hunters-mark:move", 0, "act", 100); err == nil {
		t.Fatal("moved without a mark")
	}
}

func TestProduceFlameBeginCast(t *testing.T) {
	sheet, stats := wave2Sheet(t, `["produce-flame"]`, 13)
	b := buildOf(t, stats)
	// Hurling needs a live flame, and spends nothing.
	if _, err := BeginCohortCast(b, sheet, "produce-flame:attack", 0, "act", 100); err == nil {
		t.Fatal("hurled no flame")
	}
	r, err := BeginCohortCast(b, sheet, "produce-flame", 0, "cast", 100)
	if err != nil || r.SlotsAfter != r.SlotsBefore || !strings.Contains(r.Reason, "Bonus Action") || b.Casting.Concentration != nil {
		t.Fatalf("cast: %+v %v", r, err)
	}
	b.Casting.SpellCohort.Flame = &FlameEffect{CastID: "cast", StartedAt: 100, ExpiresAt: 700}
	if r, err = BeginCohortCast(b, sheet, "produce-flame:attack", 0, "hurl", 200); err != nil || !strings.Contains(r.Reason, "the flame stays") {
		t.Fatalf("hurl: %+v %v", r, err)
	}
	// A gagged caster can still hurl the flame it holds: it casts nothing.
	b.Casting.Verbal = false
	if _, err = BeginCohortCast(b, sheet, "produce-flame:attack", 0, "hurl", 200); err != nil {
		t.Fatalf("a gagged caster hurled: %v", err)
	}
	if _, err = BeginCohortCast(b, sheet, "produce-flame:attack", 0, "hurl", 700); err == nil {
		t.Fatal("hurled an expired flame")
	}
	if _, err = BeginCohortCast(b, sheet, "produce-flame:extinguish", 0, "end", 200); err != nil || b.Casting.SpellCohort.Flame != nil {
		t.Fatalf("dismiss: %v flame=%v", err, b.Casting.SpellCohort.Flame)
	}
}

func TestPlantMemoryIsThePastDayOnly(t *testing.T) {
	got := PlantMemory([]PlantEvent{{20, "a cart passed"}, {3, "two riders rested"}, {25, "a fire, last night"}, {-1, "future"}, {5, ""}})
	if len(got) != 2 || got[0].HoursAgo != 3 || got[1].HoursAgo != 20 {
		t.Fatalf("memory: %+v", got)
	}
	if s, ok := CohortSpellByID(SpeakWithPlantsSpell); !ok || s.Level != 3 || s.Ritual || s.Concentration != 0 || s.RangeFeet != 0 {
		t.Fatalf("spell: %+v", s)
	}
}
