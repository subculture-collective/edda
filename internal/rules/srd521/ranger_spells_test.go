package srd521

import (
	"encoding/json"
	"slices"
	"testing"
)

func rangerSheet(t *testing.T) *CharacterSheet {
	t.Helper()
	sheet, err := Project(rangerCohortStats(`["longstrider","barkskin","darkvision","enhance-ability","stoneskin","goodberry","find-traps","poison-spray"]`, "[4,3,3,1,0,0,0,0,0]", true), 13, 108, 108, 120000)
	if err != nil {
		t.Fatal(err)
	}
	return sheet
}

func effect(spell, cast string, start int) RangerEffect {
	return RangerEffect{Spell: spell, CastID: cast, CasterID: "mira", Potency: RangerEffectPotency(spell), StartedAt: start, ExpiresAt: start + RangerEffectSeconds(spell)}
}

func TestRangerEffectsDecodeStrictly(t *testing.T) {
	good, _ := json.Marshal(map[string]any{RangerEffectsKey: []RangerEffect{effect(LongstriderSpell, "a", 0)}})
	if got, err := DecodeRangerEffects(good); err != nil || len(got) != 1 {
		t.Fatalf("good: %v %v", got, err)
	}
	if got, err := DecodeRangerEffects([]byte(`{}`)); err != nil || got != nil {
		t.Fatalf("missing is none: %v %v", got, err)
	}
	for name, raw := range map[string]string{
		"+20 feet":      `{"srd521_ranger_effects":[{"spell":"longstrider","cast_id":"a","caster_id":"b","potency":20,"started_at":0,"expires_at":3600}]}`,
		"permanent":     `{"srd521_ranger_effects":[{"spell":"longstrider","cast_id":"a","caster_id":"b","potency":10,"started_at":0,"expires_at":9999999}]}`,
		"Barkskin 18":   `{"srd521_ranger_effects":[{"spell":"barkskin","cast_id":"a","caster_id":"b","potency":18,"started_at":0,"expires_at":3600}]}`,
		"unknown spell": `{"srd521_ranger_effects":[{"spell":"haste","cast_id":"a","caster_id":"b","potency":10,"started_at":0,"expires_at":3600}]}`,
		"unknown field": `{"srd521_ranger_effects":[{"spell":"longstrider","cast_id":"a","caster_id":"b","potency":10,"started_at":0,"expires_at":3600,"extra":1}]}`,
		"no cast":       `{"srd521_ranger_effects":[{"spell":"longstrider","cast_id":"","caster_id":"b","potency":10,"started_at":0,"expires_at":3600}]}`,
	} {
		if _, err := DecodeRangerEffects([]byte(raw)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestRangerEffectsApplyToTheSheet(t *testing.T) {
	sheet := rangerSheet(t)
	ac := sheet.Defenses["armor-class"].Value
	if ac != 12 {
		t.Fatalf("base Armor Class %d", ac)
	}
	all := []RangerEffect{effect(LongstriderSpell, "l", 100), effect(BarkskinSpell, "b", 100), effect(DarkvisionSpell, "d", 100)}
	ApplyRangerEffects(sheet, all, "mira", 100)
	if sheet.Speed.Value != 40 || sheet.Defenses["armor-class"].Value != 17 || len(sheet.Senses) != 1 || sheet.Senses[0].Feet != 150 {
		t.Fatalf("speed=%v ac=%d senses=%v", sheet.Speed, sheet.Defenses["armor-class"].Value, sheet.Senses)
	}
	// Barkskin adds the difference as its own term; the derivation still sums.
	sum := 0
	for _, term := range sheet.Defenses["armor-class"].Derivation {
		sum += term.Value
	}
	if sum != 17 {
		t.Fatalf("derivation sums to %d", sum)
	}
	// Longstrider adds to a Speed the sheet already derives.
	roving := rangerSheet(t)
	roving.Speed = &Value{Value: 40, Derivation: []Term{term("Roving", 40, "ranger/roving")}}
	ApplyRangerEffects(roving, []RangerEffect{effect(LongstriderSpell, "l", 0)}, "mira", 0)
	if roving.Speed.Value != 50 {
		t.Fatalf("Roving + Longstrider: %d", roving.Speed.Value)
	}
	// Armor Class 17 or more is never changed or lowered.
	armored := rangerSheet(t)
	armored.Defenses["armor-class"] = derived(term("Plate", 19, "armor/plate"))
	ApplyRangerEffects(armored, []RangerEffect{effect(BarkskinSpell, "b", 0)}, "mira", 0)
	if ac := armored.Defenses["armor-class"]; ac.Value != 19 || len(ac.Derivation) != 1 {
		t.Fatalf("Armor Class 19: %+v", ac)
	}
	// An ended or not-yet-started effect changes nothing.
	idle := rangerSheet(t)
	ApplyRangerEffects(idle, all, "mira", 100+RangerEffectSeconds(LongstriderSpell))
	if idle.Speed != nil || idle.Defenses["armor-class"].Value != 12 || len(idle.Senses) != 1 {
		t.Fatalf("after an hour: speed=%v ac=%d senses=%v", idle.Speed, idle.Defenses["armor-class"].Value, idle.Senses)
	}
	ApplyRangerEffects(idle, all, "mira", 99)
	if idle.Speed != nil {
		t.Fatal("an effect applied before it started")
	}
}

func TestRangerEffectsDoNotStackAndKeepTheirOwnClocks(t *testing.T) {
	first, second := effect(LongstriderSpell, "first", 0), effect(LongstriderSpell, "second", 1800)
	stored := AddRangerEffect(AddRangerEffect(nil, first, 0), second, 1800)
	sheet := rangerSheet(t)
	ApplyRangerEffects(sheet, stored, "mira", 1800)
	if sheet.Speed.Value != 40 {
		t.Fatalf("two casts stacked: %d", sheet.Speed.Value)
	}
	// The first ends at 3600 and the second still applies, on its own clock.
	sheet = rangerSheet(t)
	ApplyRangerEffects(sheet, stored, "mira", 3600)
	if sheet.Speed == nil || sheet.Speed.Value != 40 {
		t.Fatalf("the second cast stopped with the first: %v", sheet.Speed)
	}
	sheet = rangerSheet(t)
	ApplyRangerEffects(sheet, stored, "mira", 5400)
	if sheet.Speed != nil {
		t.Fatalf("both ended: %v", sheet.Speed)
	}
	// A later cast drops what already ended.
	if got := AddRangerEffect(stored, effect(LongstriderSpell, "third", 9000), 9000); len(got) != 1 || got[0].CastID != "third" {
		t.Fatalf("ended effects kept: %+v", got)
	}
}

func TestGoodberryLive(t *testing.T) {
	good := func(created, expires int) []byte {
		raw, _ := json.Marshal(map[string]any{GoodberryKey: map[string]any{"cast_id": "c", "caster_id": "m", "created_at": created, "expires_at": expires}})
		return raw
	}
	for name, c := range map[string]struct {
		properties []byte
		now        int
		want       bool
	}{
		"fresh":         {good(100, 100+GoodberrySeconds), 100, true},
		"last second":   {good(100, 100+GoodberrySeconds), 100 + GoodberrySeconds - 1, true},
		"expired":       {good(100, 100+GoodberrySeconds), 100 + GoodberrySeconds, false},
		"not created":   {good(100, 100+GoodberrySeconds), 99, false},
		"25 hours":      {good(100, 100+25*3600), 200, false},
		"not a berry":   {[]byte(`{"srd521_id":"goodberry"}`), 100, false},
		"extra field":   {[]byte(`{"srd521_goodberry":{"cast_id":"c","caster_id":"m","created_at":0,"expires_at":86400,"restarted":true}}`), 100, false},
		"empty cast":    {[]byte(`{"srd521_goodberry":{"cast_id":"","caster_id":"m","created_at":0,"expires_at":86400}}`), 100, false},
		"no properties": {nil, 100, false},
	} {
		if got := GoodberryLive(c.properties, c.now); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestEnhanceAbilityGivesAdvantageOnAbilityChecksOnly(t *testing.T) {
	sheet := rangerSheet(t)
	if !slices.Equal(EnhanceAbilities, []string{"strength", "dexterity", "intelligence", "wisdom", "charisma"}) {
		t.Fatalf("abilities: %v", EnhanceAbilities)
	}
	for _, c := range []struct {
		name  string
		check Check
		mode  string
	}{
		{"ability check", Check{Kind: AbilityCheck, Ability: "strength", Enhanced: "cast"}, "advantage"},
		{"no cast", Check{Kind: AbilityCheck, Ability: "strength"}, "ordinary"},
		{"saving throw", Check{Kind: SavingThrow, Ability: "strength", Enhanced: "cast"}, "ordinary"},
	} {
		r, err := ResolveCheck(sheet, c.check, Difficulty{}, cohortFace(7))
		if err != nil {
			t.Fatal(err)
		}
		receipt := r.PlayerReceipt()
		if receipt.Mode != c.mode || (c.mode == "advantage") != slices.Contains(receipt.AdvantageFrom, EnhanceAdvantage) {
			t.Errorf("%s: %+v", c.name, receipt)
		}
	}
	// Disadvantage cancels it, as any other source does.
	r, err := ResolveCheck(sheet, Check{Kind: AbilityCheck, Ability: "strength", Enhanced: "cast", Disadvantage: true}, Difficulty{}, cohortFace(7))
	if err != nil || r.PlayerReceipt().Mode != "ordinary" {
		t.Fatalf("with Disadvantage: %+v %v", r, err)
	}
}

func TestRangerSpellTargetCountsAndChoices(t *testing.T) {
	for slot, want := range map[int]int{1: 1, 2: 2, 5: 5} {
		if LongstriderTargets(slot) != want {
			t.Errorf("Longstrider at %d = %d", slot, LongstriderTargets(slot))
		}
	}
	for slot, want := range map[int]int{2: 1, 3: 2, 4: 3} {
		if EnhanceAbilityTargets(slot) != want {
			t.Errorf("Enhance Ability at %d = %d", slot, EnhanceAbilityTargets(slot))
		}
	}
	enhance, _ := CohortSpellByID(EnhanceAbilitySpell)
	if !enhance.ChoiceRequired() || len(enhance.Choices()) != 5 {
		t.Fatalf("Enhance Ability choices: %+v", enhance.Choices())
	}
	for _, c := range enhance.Choices() {
		if c.ID == "constitution" {
			t.Fatal("Constitution offered")
		}
	}
	if _, _, ok := ParseCohortEntry("enhance-ability:constitution"); ok {
		t.Fatal("Constitution accepted")
	}
	if _, choice, ok := ParseCohortEntry("enhance-ability:wisdom"); !ok || choice != "wisdom" {
		t.Fatal("Wisdom refused")
	}
	// Every Ranger spell here is on the printed Ranger list or is a Druid cantrip.
	for _, s := range append(slices.Clone(rangerCohortSpells), circleSpellByID(PoisonSpraySpell)) {
		if err := RangerSpellAccess(s.ID, true); err != nil {
			t.Errorf("%s: %v", s.ID, err)
		}
	}
	if err := RangerSpellAccess(PoisonSpraySpell, false); err == nil {
		t.Error("Poison Spray without Druidic Warrior")
	}
}

func circleSpellByID(id string) CohortSpell {
	for _, s := range circleSpells {
		if s.ID == id {
			return s
		}
	}
	return CohortSpell{}
}

func TestStoneskinResistsPhysicalDamageIncludingMagical(t *testing.T) {
	sources := StoneskinResistances("cast")
	if len(sources) != 3 {
		t.Fatalf("sources: %+v", sources)
	}
	for _, source := range sources {
		if err := source.Validate(); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		damageType string
		want       int
	}{{"bludgeoning", 5}, {"piercing", 5}, {"slashing", 5}, {"fire", 11}, {"psychic", 11}} {
		got, _, err := ApplyResistance(sources, DamagePart{Type: c.damageType, Amount: 11})
		if err != nil || got != c.want {
			t.Errorf("%s: %d %v", c.damageType, got, err)
		}
	}
}

func TestPoisonSprayIsARangedPoisonAttackCantrip(t *testing.T) {
	spell, ok := CohortSpellByID(PoisonSpraySpell)
	attack, isAttack := AttackSpellByID(PoisonSpraySpell)
	if !ok || !isAttack || spell.Level != 0 || spell.RangeFeet != 30 || attack.Sides != 12 || attack.Type != "poison" || !attack.Ranged {
		t.Fatalf("Poison Spray: %+v %+v", spell, attack)
	}
	sheet := rangerSheet(t)
	// Total level 13: three d12 on a hit, each showing 7. A natural 20 hits.
	hit, err := ResolveSpellAttack(sheet, spell, 13, 10, IncomingAttack{}, cohortFace(7))
	if err != nil || hit.Outcome != "hit" || len(hit.DamageDice) != 3 || hit.Damage != 21 || hit.DamageType != "poison" {
		t.Fatalf("hit: %+v %v", hit, err)
	}
	// Spell attack +8 (Wisdom 3 + proficiency 5): a 2 totals 10, short of 30.
	miss, err := ResolveSpellAttack(sheet, spell, 13, 30, IncomingAttack{}, cohortFace(2))
	if err != nil || miss.Outcome != "miss" || miss.Damage != 0 {
		t.Fatalf("miss: %+v %v", miss, err)
	}
}

func TestAlarmWardTriggers(t *testing.T) {
	ward := AlarmWard{CastID: "c", Mode: AlarmAudible, SizeFeet: 20, Excluded: []string{"friend"}, StartedAt: 100, ExpiresAt: 100 + AlarmSeconds}
	mile, far := AlarmMentalFeet, AlarmMentalFeet+1
	for name, c := range map[string]struct {
		ward     AlarmWard
		creature string
		distance *int
		now      int
		want     AlarmAlert
	}{
		"stranger sounds the bell":   {ward, "stranger", nil, 100, AlarmAlert{Sounds: true}},
		"designated creature":        {ward, "friend", nil, 100, AlarmAlert{}},
		"last second":                {ward, "stranger", nil, 100 + AlarmSeconds - 1, AlarmAlert{Sounds: true}},
		"ended":                      {ward, "stranger", nil, 100 + AlarmSeconds, AlarmAlert{}},
		"not yet started":            {ward, "stranger", nil, 99, AlarmAlert{}},
		"mental at one mile":         {AlarmWard{CastID: "c", Mode: AlarmMental, SizeFeet: 20, Excluded: []string{}, StartedAt: 100, ExpiresAt: 100 + AlarmSeconds}, "stranger", &mile, 100, AlarmAlert{Pings: true}},
		"mental beyond one mile":     {AlarmWard{CastID: "c", Mode: AlarmMental, SizeFeet: 20, Excluded: []string{}, StartedAt: 100, ExpiresAt: 100 + AlarmSeconds}, "stranger", &far, 100, AlarmAlert{}},
		"mental distance unknown":    {AlarmWard{CastID: "c", Mode: AlarmMental, SizeFeet: 20, Excluded: []string{}, StartedAt: 100, ExpiresAt: 100 + AlarmSeconds}, "stranger", nil, 100, AlarmAlert{}},
		"a 21-foot Cube is no ward":  {AlarmWard{CastID: "c", Mode: AlarmAudible, SizeFeet: 21, Excluded: []string{}, StartedAt: 100, ExpiresAt: 100 + AlarmSeconds}, "stranger", nil, 100, AlarmAlert{}},
		"a 9-hour ward is no ward":   {AlarmWard{CastID: "c", Mode: AlarmAudible, SizeFeet: 20, Excluded: []string{}, StartedAt: 100, ExpiresAt: 100 + 9*3600}, "stranger", nil, 100, AlarmAlert{}},
		"an unknown mode is no ward": {AlarmWard{CastID: "c", Mode: "loud", SizeFeet: 20, Excluded: []string{}, StartedAt: 100, ExpiresAt: 100 + AlarmSeconds}, "stranger", nil, 100, AlarmAlert{}},
	} {
		if got := c.ward.Trigger(c.creature, c.distance, c.now); got != c.want {
			t.Errorf("%s: %+v", name, got)
		}
	}
	wards := AddAlarm(AddAlarm(nil, ward, 100), AlarmWard{CastID: "later", Mode: AlarmMental, SizeFeet: 5, Excluded: []string{}, StartedAt: 100 + AlarmSeconds, ExpiresAt: 100 + 2*AlarmSeconds}, 100+AlarmSeconds)
	if len(wards) != 1 || wards[0].CastID != "later" {
		t.Fatalf("an ended ward was kept: %+v", wards)
	}
}

func TestAlarmChoicesAndTiming(t *testing.T) {
	alarm, ok := CohortSpellByID(AlarmSpell)
	if !ok || !alarm.ChoiceRequired() || alarm.Casting != CastingMinute || !alarm.Ritual {
		t.Fatalf("Alarm: %+v", alarm)
	}
	for _, entry := range []string{"alarm:audible", "alarm:mental", "alarm:ritual-audible", "alarm:ritual-mental"} {
		if _, _, ok := ParseCohortEntry(entry); !ok {
			t.Errorf("%s refused", entry)
		}
	}
	for _, entry := range []string{"alarm:ritual", "alarm:loud", "alarm:ritual-loud"} {
		if _, _, ok := ParseCohortEntry(entry); ok {
			t.Errorf("%s accepted", entry)
		}
	}
	// A 1-minute casting takes 60 seconds; the Ritual adds 10 minutes and no slot.
	if timing, err := alarm.CastTiming("audible", 1); err != nil || timing.Seconds != 60 || timing.Ritual {
		t.Fatalf("normal: %+v %v", timing, err)
	}
	if timing, err := alarm.CastTiming("ritual-mental", 0); err != nil || timing.Seconds != 660 || !timing.Ritual {
		t.Fatalf("Ritual: %+v %v", timing, err)
	}
	if _, err := alarm.CastTiming("ritual-mental", 1); err == nil {
		t.Fatal("a Ritual with a slot")
	}
	if AlarmMode("ritual-mental") != AlarmMental || AlarmMode("audible") != AlarmAudible {
		t.Fatal("mode")
	}
	area, _ := AreaSpellByID(AlarmSpell)
	for size, want := range map[int]bool{1: true, 5: true, 20: true, 0: false, 21: false, -5: false} {
		if area.AllowsSize(size, 1, 1) != want {
			t.Errorf("size %d: %v", size, !want)
		}
	}
}

func TestHuntersMark(t *testing.T) {
	mark := func(slot int) *Concentration {
		return &Concentration{ID: "c", Spell: HuntersMarkSpell, StartedAt: 100, ExpiresAt: 100 + HuntersMarkSeconds(slot), RecipientIDs: []string{"owl"}}
	}
	for slot, want := range map[int]int{1: 3600, 2: 3600, 3: 8 * 3600, 4: 8 * 3600, 5: 24 * 3600} {
		if HuntersMarkSeconds(slot) != want {
			t.Errorf("slot %d lasts %d", slot, HuntersMarkSeconds(slot))
		}
	}
	if !HuntersMarkMarks(mark(1), "owl", 100) || !HuntersMarkMarks(mark(1), "owl", 3699) || HuntersMarkMarks(mark(1), "owl", 3700) || HuntersMarkMarks(mark(1), "owl", 99) {
		t.Fatal("the 1-hour mark's window")
	}
	if HuntersMarkMarks(mark(1), "wolf", 100) || HuntersMarkMarks(nil, "owl", 100) || HuntersMarkMarks(&Concentration{Spell: "bless", ExpiresAt: 9999, RecipientIDs: []string{"owl"}}, "owl", 100) {
		t.Fatal("an unmarked creature, no concentration or another spell marked")
	}
	if !HuntersMarkMarks(mark(3), "owl", 100+8*3600-1) || HuntersMarkMarks(mark(3), "owl", 100+8*3600) {
		t.Fatal("the 8-hour mark")
	}
	// Every hit adds 1d6 Force; a Critical Hit rolls it twice; a miss adds nothing.
	for outcome, want := range map[string]int{"hit": 1, "critical-hit": 2} {
		extra, err := RollHuntersMark(outcome, cohortFace(4))
		if err != nil || len(extra.Dice) != want || extra.Damage != 4*want {
			t.Errorf("%s: %+v %v", outcome, extra, err)
		}
	}
	if extra, err := RollHuntersMark("miss", cohortFace(4)); err != nil || extra != nil {
		t.Fatalf("miss: %+v %v", extra, err)
	}
	if extra, err := RollHuntersMarkOn(mark(1), "wolf", 100, "hit", HuntersMarkDie, cohortFace(4)); err != nil || extra != nil {
		t.Fatalf("another creature: %+v %v", extra, err)
	}
	// The saved Concentration is valid at each duration with exactly one mark, and
	// at no other.
	stats := func(c string) []byte {
		return []byte(`{"srd521":{"class":"ranger","abilities":{"strength":10,"dexterity":14,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["survival","stealth","perception"],"armor":"none","hit_dice":5,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"concentration":` + c + `,"spell_cohort":{"profile":"ranger-spell-cohort-isolated-v1","isolated_entitlement":true,"spells":["hunters-mark"],"slots":[4,2,0,0,0,0,0,0,0]}}}}`)
	}
	for name, c := range map[string]struct {
		json string
		ok   bool
	}{
		"1 hour":    {`{"id":"c","spell":"hunters-mark","started_at":0,"expires_at":3600,"recipient_ids":["a"]}`, true},
		"8 hours":   {`{"id":"c","spell":"hunters-mark","started_at":0,"expires_at":28800,"recipient_ids":["a"]}`, true},
		"24 hours":  {`{"id":"c","spell":"hunters-mark","started_at":0,"expires_at":86400,"recipient_ids":["a"]}`, true},
		"2 hours":   {`{"id":"c","spell":"hunters-mark","started_at":0,"expires_at":7200,"recipient_ids":["a"]}`, false},
		"no mark":   {`{"id":"c","spell":"hunters-mark","started_at":0,"expires_at":3600}`, false},
		"two marks": {`{"id":"c","spell":"hunters-mark","started_at":0,"expires_at":3600,"recipient_ids":["a","b"]}`, false},
		"a choice":  {`{"id":"c","spell":"hunters-mark","started_at":0,"expires_at":3600,"recipient_ids":["a"],"choice":"necrotic"}`, false},
	} {
		_, err := Project(stats(c.json), 5, 44, 44, 6500)
		if (err == nil) != c.ok {
			t.Errorf("%s: %v", name, err)
		}
	}
	if ConcentrationLabel(HuntersMarkSpell) != "Hunter's Mark" {
		t.Fatal("label")
	}
}
