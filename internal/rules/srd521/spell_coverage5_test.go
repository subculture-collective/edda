package srd521

import (
	"slices"
	"testing"
)

func TestCoverage5SpellsMatchTheirSourceRecords(t *testing.T) {
	pinned := coveragePinned(t)
	for _, s := range coverage5Spells {
		r, ok := pinned[s.ID]
		if !ok {
			t.Fatalf("%s has no pinned record", s.ID)
		}
		cost := r.Components.Material != nil && r.Components.Material.CostCP != nil && *r.Components.Material.CostCP > 0
		if s.Label != r.Name || s.Level != r.Level || s.Casting != CastingAction || s.Ritual != *r.Ritual || !*r.Concentration || s.Concentration != r.DurationSeconds || s.Somatic != *r.Components.Somatic || s.NoVerbal == *r.Components.Verbal || (s.MaterialText != "") != (r.Components.Material != nil) || s.Costly != cost {
			t.Errorf("%s: %+v does not match its record", s.ID, s)
		}
		if r.Range.Kind == "feet" && s.RangeFeet != r.Range.Feet || r.Range.Kind == "self" && s.RangeFeet != 0 {
			t.Errorf("%s: range %d for %+v", s.ID, s.RangeFeet, r.Range)
		}
		for _, class := range r.Lists {
			if class == "bard" || class == "druid" {
				continue
			}
			if level, listed := coverageList(class, s.ID); !listed || level != s.Level {
				t.Errorf("%s: the %s list names it at level %d: %v", s.ID, class, level, listed)
			}
		}
		if got, ok := CohortSpellByID(s.ID); !ok || got.ID != s.ID || !IsCoverage5Spell(s.ID) {
			t.Errorf("%s is not a cohort spell", s.ID)
		}
	}
	if !IsBuffSpell(EnlargeReduceSpell) || IsBuffSpell(DetectThoughtsSpell) {
		t.Fatal("Enlarge/Reduce is a buff spell and Detect Thoughts is not")
	}
}

func TestDetectThoughtsOffersSenseAndSurfaceThoughts(t *testing.T) {
	spell, _ := CohortSpellByID(DetectThoughtsSpell)
	if spell.ChoiceRequired() {
		t.Fatal("the first cast needs no choice: it senses")
	}
	choices := spell.Choices()
	if len(choices) != 4 || choices[0].ID != CohortSense || !choices[0].Slotless || choices[1].ID != CohortReadThoughts || choices[1].Slotless || choices[2].ID != CohortReadThoughtsAgain || !choices[2].Slotless || choices[3].ID != CohortProbeThoughts || !choices[3].Slotless {
		t.Fatalf("choices: %+v", choices)
	}
	for _, entry := range []string{"detect-thoughts", "detect-thoughts:sense", "detect-thoughts:read", "detect-thoughts:read-again", "detect-thoughts:probe"} {
		if _, _, ok := ParseCohortEntry(entry); !ok {
			t.Errorf("%s is refused", entry)
		}
	}
	// Unknown or misspelt options stay unavailable.
	for _, entry := range []string{"detect-thoughts:probe-again", "detect-thoughts:read-thoughts"} {
		if _, _, ok := ParseCohortEntry(entry); ok {
			t.Errorf("%s is accepted", entry)
		}
	}
}

func TestThoughtsBarriers(t *testing.T) {
	for barrier, want := range map[string]struct{ blocked, ok bool }{
		"none":      {false, true},
		"stone:12":  {true, true},
		"stone:11":  {false, true},
		"dirt:12":   {true, true},
		"dirt:6":    {false, true},
		"wood:12":   {true, true},
		"wood:1":    {false, true}, // 1 inch of wood does not block in place of 1 foot
		"metal:1":   {true, true},
		"metal:12":  {true, true},
		"lead:1":    {true, true}, // a thin sheet is enough
		"lead:30":   {true, true},
		"metal:0":   {false, false},
		"glass:12":  {false, false},
		"stone":     {false, false},
		"stone:":    {false, false},
		"stone:012": {false, false},
		"stone:-1":  {false, false},
		"":          {false, false},
	} {
		blocked, ok := ThoughtsBlocked(barrier)
		if blocked != want.blocked || ok != want.ok {
			t.Errorf("%q: blocked %v, ok %v; want %+v", barrier, blocked, ok, want)
		}
	}
}

func TestThoughtsAreSensedOnlyOfCreaturesWithThoughtsToSense(t *testing.T) {
	for name, c := range map[string]struct {
		subject  string
		distance int
		barrier  string
		want     bool
	}{
		"a telepathic creature":      {ThoughtsTelepathy, 20, "none", true},
		"a creature with a language": {ThoughtsLanguage, 30, "none", true},
		"31 feet":                    {ThoughtsTelepathy, 31, "none", false},
		"no language, no telepathy":  {"none", 10, "none", false},
		"an unknown subject":         {"instinct", 10, "none", false},
		"behind a foot of stone":     {ThoughtsLanguage, 10, "stone:12", false},
		"behind an inch of wood":     {ThoughtsLanguage, 10, "wood:1", true},
		"behind thin lead":           {ThoughtsTelepathy, 10, "lead:1", false},
		"an unreadable barrier":      {ThoughtsLanguage, 10, "steel", false},
		"a negative distance":        {ThoughtsLanguage, -1, "none", false},
	} {
		if got := ThoughtsSensed(c.subject, c.distance, c.barrier); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestEnlargeGrowsOneSizeCategory(t *testing.T) {
	for size, want := range map[string]string{"tiny": "small", "small": "medium", "medium": "large", "large": "huge", "huge": "gargantuan"} {
		if got, ok := EnlargedSize(size); !ok || got != want {
			t.Errorf("%s grows to %q, %v; want %q", size, got, ok, want)
		}
	}
	for _, size := range []string{"gargantuan", "", "colossal", "Medium"} {
		if got, ok := EnlargedSize(size); ok {
			t.Errorf("%q grows to %q", size, got)
		}
	}
	if CharacterSize([]byte(`{"srd521_size":"medium"}`)) != "medium" {
		t.Fatal("a stated size is read")
	}
	for _, stats := range []string{`{}`, `{"srd521_size":"colossal"}`, `{"srd521_size":3}`, `not json`, ``} {
		if got := CharacterSize([]byte(stats)); got != "" {
			t.Errorf("%q reads as %q: a size is never inferred", stats, got)
		}
	}
}

func TestEnlargeGivesStrengthChecksAndSavesAdvantageOnly(t *testing.T) {
	sheet := rangerSheet(t)
	plain, enlarged := *sheet, *sheet
	enlarged.EnlargedBy = "cast"
	for _, c := range []struct {
		name  string
		sheet *CharacterSheet
		check Check
		mode  string
	}{
		{"a Strength check", &enlarged, Check{Kind: AbilityCheck, Ability: "strength"}, "advantage"},
		{"a Strength saving throw", &enlarged, Check{Kind: SavingThrow, Ability: "strength"}, "advantage"},
		{"a Dexterity check", &enlarged, Check{Kind: AbilityCheck, Ability: "dexterity"}, "ordinary"},
		{"a Dexterity saving throw", &enlarged, Check{Kind: SavingThrow, Ability: "dexterity"}, "ordinary"},
		{"a Strength check without the spell", &plain, Check{Kind: AbilityCheck, Ability: "strength"}, "ordinary"},
		{"a Strength saving throw without the spell", &plain, Check{Kind: SavingThrow, Ability: "strength"}, "ordinary"},
	} {
		r, err := ResolveCheck(c.sheet, c.check, Difficulty{}, cohortFace(7))
		if err != nil {
			t.Fatal(err)
		}
		receipt := r.PlayerReceipt()
		if receipt.Mode != c.mode || (c.mode == "advantage") != slices.Contains(receipt.AdvantageFrom, EnlargeAdvantage) || (c.mode == "advantage") != slices.Contains(receipt.SourceIDs, EnlargeSource) {
			t.Errorf("%s: %+v", c.name, receipt)
		}
	}
	// Disadvantage cancels it, as any other source does.
	r, err := ResolveCheck(&enlarged, Check{Kind: AbilityCheck, Ability: "strength", Disadvantage: true}, Difficulty{}, cohortFace(7))
	if err != nil || r.PlayerReceipt().Mode != "ordinary" {
		t.Fatalf("with Disadvantage: %+v %v", r, err)
	}
	if EnlargeStrengthAdvantage(nil, Check{Kind: AbilityCheck, Ability: "strength"}) {
		t.Fatal("no sheet, no Advantage")
	}
}

func TestEnlargeAddsOneD4OnlyToAHit(t *testing.T) {
	sheet := rangerSheet(t)
	enlarged := *sheet
	enlarged.EnlargedBy = "cast"
	hit := func(outcome string) *AttackReceipt {
		return &AttackReceipt{Outcome: outcome, Damage: 7, DamageType: "slashing"}
	}
	r := hit("hit")
	if err := ApplyEnlargeDamage(&enlarged, r, cohortFace(3)); err != nil {
		t.Fatal(err)
	}
	// A separate part in the attack's own type; the weapon's damage is unchanged.
	if r.Damage != 7 || r.Enlarge == nil || r.Enlarge.Damage != 3 || len(r.Enlarge.Dice) != 1 || r.Enlarge.DamageType != "slashing" || !slices.Contains(r.SourceIDs, EnlargeSource) {
		t.Fatalf("hit: %+v %+v", r, r.Enlarge)
	}
	// The die is a d4: a face above 4 is a 4.
	r = hit("hit")
	if err := ApplyEnlargeDamage(&enlarged, r, cohortFace(20)); err != nil || r.Enlarge.Damage != 4 {
		t.Fatalf("d4: %+v %v", r.Enlarge, err)
	}
	// A Critical Hit doubles the die.
	r = hit("critical-hit")
	if err := ApplyEnlargeDamage(&enlarged, r, cohortFace(2)); err != nil || len(r.Enlarge.Dice) != 2 || r.Enlarge.Damage != 4 {
		t.Fatalf("critical: %+v %v", r.Enlarge, err)
	}
	// A miss, no spell and a missing dice source add nothing.
	for name, c := range map[string]struct {
		sheet *CharacterSheet
		r     *AttackReceipt
	}{"a miss": {&enlarged, hit("miss")}, "no Enlarge": {sheet, hit("hit")}, "no receipt": {&enlarged, nil}} {
		if err := ApplyEnlargeDamage(c.sheet, c.r, cohortFace(3)); err == nil {
			t.Errorf("%s: damage added", name)
		}
	}
	if err := ApplyEnlargeDamage(&enlarged, hit("hit"), nil); err == nil {
		t.Error("no dice source: damage added")
	}
	if EnlargeAppliesToHit(&enlarged, "miss") || !EnlargeAppliesToHit(&enlarged, "hit") || EnlargeAppliesToHit(sheet, "hit") {
		t.Error("EnlargeAppliesToHit")
	}
}

func TestEnlargeConcentrationNamesOneWillingRecipient(t *testing.T) {
	spell, _ := CohortSpellByID(EnlargeReduceSpell)
	if !spell.ChoiceRequired() || len(spell.Choices()) != 1 || spell.Choices()[0].ID != EnlargeChoice {
		t.Fatalf("Enlarge needs its one option: %+v", spell.Choices())
	}
	if _, choice, ok := ParseCohortEntry("enlarge-reduce:enlarge"); !ok || choice != EnlargeChoice {
		t.Fatal("the Enlarge option is refused")
	}
	if _, _, ok := ParseCohortEntry("enlarge-reduce:reduce"); ok {
		t.Fatal("Reduce is not played")
	}
	good := &Concentration{ID: "c", Spell: EnlargeReduceSpell, StartedAt: 0, ExpiresAt: EnlargeSeconds, Choice: EnlargeChoice, RecipientIDs: []string{"a"}}
	if !validCohortConcentration(good) {
		t.Fatal("a one-recipient Enlarge is valid")
	}
	for name, c := range map[string]Concentration{
		"no recipient":   {ID: "c", Spell: EnlargeReduceSpell, ExpiresAt: EnlargeSeconds, Choice: EnlargeChoice},
		"two recipients": {ID: "c", Spell: EnlargeReduceSpell, ExpiresAt: EnlargeSeconds, Choice: EnlargeChoice, RecipientIDs: []string{"a", "b"}},
		"Reduce":         {ID: "c", Spell: EnlargeReduceSpell, ExpiresAt: EnlargeSeconds, Choice: "reduce", RecipientIDs: []string{"a"}},
		"no option":      {ID: "c", Spell: EnlargeReduceSpell, ExpiresAt: EnlargeSeconds, RecipientIDs: []string{"a"}},
		"a long spell":   {ID: "c", Spell: EnlargeReduceSpell, ExpiresAt: 3600, Choice: EnlargeChoice, RecipientIDs: []string{"a"}},
	} {
		if validCohortConcentration(&c) {
			t.Errorf("%s: valid", name)
		}
	}
}

func TestSlowTurnLimits(t *testing.T) {
	for name, c := range map[string]struct {
		action, bonus bool
		next          string
		refused       bool
	}{
		"an action on a fresh turn":       {false, false, "action", false},
		"a Bonus Action on a fresh turn":  {false, false, "bonus-action", false},
		"an action after a Bonus Action":  {false, true, "action", true},
		"a Bonus Action after an action":  {true, false, "bonus-action", true},
		"a second action":                 {true, false, "action", false},
		"a second Bonus Action":           {false, true, "bonus-action", false},
		"an unknown kind of action":       {false, false, "reaction", true},
		"an action after both were taken": {true, true, "action", true},
	} {
		if got := SlowTurnReason(c.action, c.bonus, c.next); (got != "") != c.refused {
			t.Errorf("%s: %q", name, got)
		}
	}
	// One attack with the Attack action, never more and never fewer than none.
	for requested, want := range map[int]int{-1: 0, 0: 0, 1: 1, 2: 1, 4: 1} {
		if got := SlowAttacks(requested); got != want {
			t.Errorf("SlowAttacks(%d) = %d, want %d", requested, got, want)
		}
	}
	if SlowDexteritySavePenalty != 2 || SlowArmorPenalty != 2 {
		t.Fatal("Slow takes 2 from Armor Class and Dexterity saving throws")
	}
}

func TestSlowSomaticFailureIsAD100OfTwentyFivePercent(t *testing.T) {
	for _, c := range []struct {
		name    string
		somatic bool
		face    int
		failed  bool
		draw    int
	}{
		{"the injected 25 fails", true, 25, true, 25},
		{"1 fails", true, 1, true, 1},
		{"26 passes", true, 26, false, 26},
		{"100 passes", true, 100, false, 100},
		{"no Somatic component draws nothing", false, 1, false, 0},
	} {
		d := &waveDice{faces: []int{c.face}}
		r, err := RollSlowCast(c.somatic, d)
		if err != nil || r.Failed != c.failed || r.Percent != c.draw || !r.CostSpent || r.Somatic != c.somatic {
			t.Errorf("%s: %+v %v", c.name, r, err)
		}
		if (d.calls == 1) != c.somatic {
			t.Errorf("%s: %d dice rolled", c.name, d.calls)
		}
	}
	// The old d20 next-turn delay is not the rule: no draw is a d20.
	if _, err := RollSlowCast(true, nil); err == nil {
		t.Error("no dice source")
	}
	if SlowSomaticFailurePercent != 25 {
		t.Error("the chance is 25 percent")
	}
}

func TestFlyEndingFall(t *testing.T) {
	feet := func(n int) *int { return &n }
	for name, c := range map[string]struct {
		end   FlyEnd
		falls bool
		feet  int
		err   bool
	}{
		"aloft with nothing to stop it": {FlyEnd{AloftFeet: feet(60)}, true, 60, false},
		"on the ground":                 {FlyEnd{AloftFeet: feet(0)}, false, 0, false},
		"an unknown height":             {FlyEnd{}, false, 0, true},
		"a negative height":             {FlyEnd{AloftFeet: feet(-5)}, false, 0, true},
		"another Fly keeps it up":       {FlyEnd{AloftFeet: feet(60), OtherFlySources: 1}, false, 0, false},
		"a Feather Fall stops it":       {FlyEnd{AloftFeet: feet(60), CanStopFall: true}, false, 0, false},
	} {
		got, err := ResolveFlyEnd(c.end)
		if (err != nil) != c.err || got.Falls != c.falls || got.HeightFeet != c.feet || got.Reason == "" {
			t.Errorf("%s: %+v %v", name, got, err)
		}
	}
}

func TestGlobeStopsSpellsCastFromOutsideAtTheInside(t *testing.T) {
	for name, c := range map[string]struct {
		slot, level                   int
		spell, casterInside, targetIn bool
		want                          bool
	}{
		"a level 3 spell from outside at the inside": {6, 3, true, false, true, true},
		"a level 5 spell":                        {6, 5, true, false, true, true},
		"a level 6 spell":                        {6, 6, true, false, true, false},
		"a level 6 spell against a slot 7 Globe": {7, 6, true, false, true, true},
		"a level 7 spell against a slot 7 Globe": {7, 7, true, false, true, false},
		"a cantrip":                              {6, 0, true, false, true, true},
		"a spell cast from inside":               {6, 3, true, true, true, false},
		"a target outside":                       {6, 3, true, false, false, false},
		"an attack that is not a spell":          {6, 3, false, false, true, false},
	} {
		if got := GlobeBlocks(c.slot, c.level, c.spell, c.casterInside, c.targetIn); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
	if GlobeStops(6) != 5 || GlobeStops(9) != 8 || GlobeStops(2) != 5 {
		t.Fatalf("the barrier level: %d %d", GlobeStops(6), GlobeStops(9))
	}
}
