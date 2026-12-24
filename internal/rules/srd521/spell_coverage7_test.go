package srd521

import (
	"slices"
	"testing"
)

// Dominate Person's source contract (PDF p. 126, #1299): a level 5 Action,
// 60 feet, V and S, Concentration, one visible Humanoid that makes a Wisdom
// saving throw with Advantage while the caster or its allies fight it. A failure
// is Charmed by the caster for the span the slot gives.
func TestDominatePersonContract(t *testing.T) {
	spell := mustCohort(t, DominatePersonSpell)
	if spell.Level != 5 || spell.Casting != CastingAction || spell.RangeFeet != 60 || spell.Concentration != 60 || !spell.Somatic || spell.MaterialText != "" || spell.Ritual {
		t.Fatalf("record: %+v", spell)
	}
	a, ok := AfflictionByID(DominatePersonSpell)
	if !ok || a.Ability != "wisdom" || !a.Humanoid || !a.Creator || !a.Concentration || !a.FightAdvantage || !a.DamageSave || a.DamageEnds || a.Repeat {
		t.Fatalf("affliction: %+v", a)
	}
	// Slot 5 is 1 minute, 6 is 10 minutes, 7 is 1 hour and 8 or more is 8 hours;
	// 8 hours is not the duration of a level 6 slot.
	for slot, want := range map[int]int{5: 60, 6: 600, 7: 3600, 8: 8 * 3600, 9: 8 * 3600} {
		if got := DominateSeconds(DominatePersonSpell, slot); got != want || AfflictionSeconds(DominatePersonSpell, slot) != want || spell.ConcentrationFor(slot) != want || !spell.Concentrates(slot) {
			t.Errorf("slot %d lasts %d, want %d", slot, got, want)
		}
	}
	for _, slot := range []int{0, 4, 10} {
		if DominateSeconds(DominatePersonSpell, slot) != 0 {
			t.Errorf("slot %d gives a duration", slot)
		}
	}
	if AfflictionTargets(DominatePersonSpell, 9) != 1 {
		t.Error("it takes one creature whatever the slot")
	}
	i, ok := AfflictionInstance(DominatePersonSpell, "", "cast-1", "caster-1")
	if !ok || i.Condition != ConditionCharmed || i.Source != DominatePersonSource || i.Creator != "caster-1" || i.ID != "dominate-person:cast-1" {
		t.Fatalf("instance: %+v", i)
	}
	if _, ok := AfflictionInstance(DominatePersonSpell, "", "cast-1", ""); ok {
		t.Error("a charm with no creator is not an instance")
	}
	_, bard := BardListSpell(DominatePersonSpell)
	_, sorcerer := SorcererListSpell(DominatePersonSpell)
	_, wizard := WizardListSpell(DominatePersonSpell)
	if !bard || !sorcerer || !wizard {
		t.Errorf("lists: bard %v sorcerer %v wizard %v", bard, sorcerer, wizard)
	}
	if _, ok := ClericListSpell(DominatePersonSpell); ok {
		t.Error("the Cleric list prints it")
	}
}

// Dominate Monster's source contract (PDF p. 125, #1296): the same save for any
// creature, at level 8, Concentration 1 hour, 8 hours with a level 9 slot.
func TestDominateMonsterContract(t *testing.T) {
	spell := mustCohort(t, DominateMonsterSpell)
	if spell.Level != 8 || spell.Casting != CastingAction || spell.RangeFeet != 60 || spell.Concentration != 3600 || !spell.Somatic {
		t.Fatalf("record: %+v", spell)
	}
	a, ok := AfflictionByID(DominateMonsterSpell)
	if !ok || a.Humanoid || !a.Creator || !a.Concentration || !a.FightAdvantage || !a.DamageSave || a.Ability != "wisdom" {
		t.Fatalf("affliction: %+v", a)
	}
	for slot, want := range map[int]int{8: 3600, 9: 8 * 3600, 7: 0} {
		if got := DominateSeconds(DominateMonsterSpell, slot); got != want || spell.ConcentrationFor(slot) != want {
			t.Errorf("slot %d lasts %d, want %d", slot, got, want)
		}
	}
	if !IsDominateSpell(DominateMonsterSpell) || IsDominateSpell(CharmMonsterSpell) || AfflictionSeconds(CharmMonsterSpell, 4) != 3600 {
		t.Error("Dominate and Charm Monster are mixed up")
	}
	if _, ok := WarlockListSpell(DominateMonsterSpell); !ok {
		t.Error("the Warlock list omits it")
	}
}

// The saved Concentration of a Dominate spell holds the span its slot gave, no
// choice and no recipient: the charmed creature is in the encounter.
func TestDominateConcentrationIsValidatedBySlot(t *testing.T) {
	for _, tc := range []struct {
		spell    string
		duration int
		want     bool
	}{
		{DominatePersonSpell, 60, true}, {DominatePersonSpell, 600, true}, {DominatePersonSpell, 28800, true}, {DominatePersonSpell, 1200, false},
		{DominateMonsterSpell, 3600, true}, {DominateMonsterSpell, 28800, true}, {DominateMonsterSpell, 60, false},
	} {
		c := &Concentration{ID: "c", Spell: tc.spell, StartedAt: 100, ExpiresAt: 100 + tc.duration}
		if got := validCohortConcentration(c); got != tc.want {
			t.Errorf("%s %ds valid=%v, want %v", tc.spell, tc.duration, got, tc.want)
		}
	}
	forged := &Concentration{ID: "c", Spell: DominatePersonSpell, StartedAt: 100, ExpiresAt: 160, RecipientIDs: []string{"x"}}
	if validCohortConcentration(forged) {
		t.Error("a Dominate with a recipient is valid")
	}
}

// Prismatic Spray's source contract (PDF pp. 154-155, #1387): a level 7 Action,
// Self, V and S, a 60-foot Cone, a Dexterity save and a d8 for each creature.
func TestPrismaticSprayContract(t *testing.T) {
	spell := mustCohort(t, PrismaticSpraySpell)
	area, ok := AreaSpellByID(PrismaticSpraySpell)
	if spell.Level != 7 || spell.Casting != CastingAction || spell.RangeFeet != 0 || spell.Concentration != 0 || !spell.Somatic || !ok || area.Shape != "cone" || area.SizeFeet != 60 || !area.FromCaster || area.Ability != "dexterity" || !area.Fixed || len(area.Damage) != 0 {
		t.Fatalf("record %+v area %+v", spell, area)
	}
	for face, want := range map[int]string{1: "fire", 2: "acid", 3: "lightning", 4: "poison", 5: "cold"} {
		if got, ok := PrismaticRay(face); !ok || got != want {
			t.Errorf("ray %d is %q (%v), want %s", face, got, ok, want)
		}
	}
	for _, face := range []int{0, 6, 7, 8, 9} {
		if _, ok := PrismaticRay(face); ok {
			t.Errorf("ray %d deals damage", face)
		}
	}
}

func TestEyebiteContract(t *testing.T) {
	spell := mustCohort(t, EyebiteSpell)
	if spell.Level != 6 || spell.Casting != CastingAction || spell.RangeFeet != 0 || spell.Concentration != EyebiteSeconds || !spell.Somatic || !spell.ChoiceRequired() {
		t.Fatalf("record %+v", spell)
	}
	var choices []string
	for _, choice := range spell.Choices() {
		choices = append(choices, choice.ID)
	}
	if !slices.Equal(choices, []string{EyebiteAsleep, EyebitePanicked, EyebiteSickened, CohortShake, EyebiteRetarget + EyebiteAsleep, EyebiteRetarget + EyebitePanicked, EyebiteRetarget + EyebiteSickened}) {
		t.Fatalf("choices %v", choices)
	}
	for _, entry := range []string{"eyebite:asleep", "eyebite:panicked", "eyebite:sickened", "eyebite:retarget-asleep", "eyebite:retarget-panicked", "eyebite:retarget-sickened"} {
		if _, _, ok := ParseCohortEntry(entry); !ok {
			t.Errorf("%s is refused", entry)
		}
	}
	for _, entry := range []string{"eyebite:blinded", "eyebite:repeat"} {
		if _, _, ok := ParseCohortEntry(entry); ok {
			t.Errorf("%s is accepted", entry)
		}
	}
	if !FollowUp(EyebiteRetarget+EyebiteAsleep) || FollowUp(EyebiteAsleep) {
		t.Error("wrong Eyebite follow-up state")
	}
}

func TestEyebiteLedgerAndConditionsAreCastScoped(t *testing.T) {
	cast, target := "cast", "target"
	c := &Concentration{ID: cast, Spell: EyebiteSpell, StartedAt: 20, ExpiresAt: 20 + EyebiteSeconds}
	ledger := &EyebiteLedger{CastID: cast, StartedAt: 20, ExpiresAt: 20 + EyebiteSeconds}
	if !ledger.Live(c, 20) || ledger.Live(c, 20+EyebiteSeconds) {
		t.Fatal("wrong live window")
	}
	for choice, condition := range map[string]string{EyebiteAsleep: ConditionUnconscious, EyebitePanicked: ConditionFrightened, EyebiteSickened: ConditionPoisoned} {
		got, ok := EyebiteCondition(cast, target, choice)
		if !ok || got.Condition != condition || got.Source != SourceID(EyebiteSpell) || got.ID != "eyebite:cast:target:"+choice {
			t.Errorf("%s condition %+v valid=%v", choice, got, ok)
		}
	}
	if _, ok := EyebiteCondition(cast, target, "blind"); ok {
		t.Fatal("unknown mode created a condition")
	}
}

// Each creature rolls its own d8 and, for rays 1 to 5, 12d6 (not 10d6); a ray of
// 6, 7 or 8 rolls no damage.
func TestRollPrismaticRay(t *testing.T) {
	// d8 2, then twelve d6 that show 1..6 twice over.
	faces := []int{2, 1, 2, 3, 4, 5, 6, 1, 2, 3, 4, 5, 6}
	r, err := RollPrismaticRay(&seqDice{faces: faces})
	if err != nil {
		t.Fatal(err)
	}
	if r.Face != 2 || r.DamageType != "acid" || len(r.Dice) != 12 || r.Total != 42 {
		t.Fatalf("ray: %+v", r)
	}
	for _, face := range []int{6, 7, 8} {
		d := &seqDice{faces: []int{face, 6}}
		r, err := RollPrismaticRay(d)
		if err != nil || r.DamageType != "" || len(r.Dice) != 0 || r.Total != 0 || d.i != 1 {
			t.Errorf("ray %d: %+v after %d rolls (%v)", face, r, d.i, err)
		}
	}
	if _, err := RollPrismaticRay(nil); err == nil {
		t.Error("a missing dice source rolled")
	}
	// Half on a success, all on a failure, whatever the slot.
	if PrismaticRayDamage(43, true) != 21 || PrismaticRayDamage(43, false) != 43 {
		t.Error("the save does not halve the roll")
	}
}

// Dragon's Breath's source contract (PDF p. 126, #1302): a level 2 Bonus Action,
// Touch, V, S and a hot pepper, Concentration up to 1 minute. The breath is a
// 15-foot Cone, 3d6 of the chosen type, 1d6 more for each slot level above 2.
func TestDragonsBreathContract(t *testing.T) {
	spell := mustCohort(t, DragonsBreathSpell)
	area, ok := AreaSpellByID(DragonsBreathSpell)
	if spell.Level != 2 || spell.Casting != CastingBonusAction || spell.Concentration != 60 || !spell.Somatic || spell.MaterialText != "a hot pepper" || !ok || area.SizeFeet != 15 || !area.FromCaster || area.Ability != "dexterity" || !area.HalfOnSave || area.Fixed {
		t.Fatalf("record %+v area %+v", spell, area)
	}
	if !spell.ChoiceRequired() || !IsRepeatSpell(DragonsBreathSpell) {
		t.Error("the type is not required or the breath is not a repeat")
	}
	var ids []string
	for _, c := range spell.Choices() {
		ids = append(ids, c.ID)
	}
	if !slices.Equal(ids, []string{"acid", "cold", "fire", "lightning", "poison", "repeat"}) {
		t.Errorf("choices: %v", ids)
	}
	for _, entry := range []string{"dragons-breath:poison", "dragons-breath:repeat"} {
		if _, _, ok := ParseCohortEntry(entry); !ok {
			t.Errorf("%s is refused", entry)
		}
	}
	// Thunder is not one of the five types.
	if _, _, ok := ParseCohortEntry("dragons-breath:thunder"); ok {
		t.Error("Thunder is accepted")
	}
	for slot, want := range map[int]int{2: 3, 3: 4, 9: 10} {
		if DragonsBreathDiceFor(slot) != want {
			t.Errorf("slot %d rolls %dd6", slot, DragonsBreathDiceFor(slot))
		}
	}
	if _, ok := WarlockListSpell(DragonsBreathSpell); ok {
		t.Error("the Warlock list prints it")
	}
	_, sorcerer := SorcererListSpell(DragonsBreathSpell)
	_, wizard := WizardListSpell(DragonsBreathSpell)
	if !sorcerer || !wizard {
		t.Errorf("lists: sorcerer %v wizard %v", sorcerer, wizard)
	}
}

// The live breath is read from the saved Concentration: the type, the recipient
// and the minute must all match.
func TestDragonsBreathLive(t *testing.T) {
	live := &Concentration{ID: "c", Spell: DragonsBreathSpell, StartedAt: 100, ExpiresAt: 160, Choice: "poison", RecipientIDs: []string{"pc"}}
	if got := DragonsBreathLive(live, "pc", 130); got != "poison" {
		t.Fatalf("live: %q", got)
	}
	for name, tc := range map[string]struct {
		c      *Concentration
		caster string
		now    int
	}{
		"nothing":      {nil, "pc", 130},
		"another":      {live, "other", 130},
		"not started":  {live, "pc", 99},
		"ended":        {live, "pc", 160},
		"thunder":      {&Concentration{Spell: DragonsBreathSpell, StartedAt: 100, ExpiresAt: 160, Choice: "thunder", RecipientIDs: []string{"pc"}}, "pc", 130},
		"two":          {&Concentration{Spell: DragonsBreathSpell, StartedAt: 100, ExpiresAt: 160, Choice: "fire", RecipientIDs: []string{"pc", "x"}}, "pc", 130},
		"another cast": {&Concentration{Spell: FlySpell, StartedAt: 100, ExpiresAt: 160, Choice: "fire", RecipientIDs: []string{"pc"}}, "pc", 130},
	} {
		if got := DragonsBreathLive(tc.c, tc.caster, tc.now); got != "" {
			t.Errorf("%s: %q", name, got)
		}
	}
	if !validCohortConcentration(live) || validCohortConcentration(&Concentration{ID: "c", Spell: DragonsBreathSpell, StartedAt: 100, ExpiresAt: 160, Choice: "thunder", RecipientIDs: []string{"pc"}}) {
		t.Error("the saved concentration is not validated by its type")
	}
}

// Levitate's rules (PDF pp. 144-145, #1364), as functions with no caller.
func TestResolveLevitate(t *testing.T) {
	// A willing creature rises 20 feet; so does an object of 500 pounds.
	for _, f := range []LevitateFacts{
		{Target: "creature", Willing: true, RiseFeet: 20, DistanceFeet: 0},
		{Target: "object", Pounds: 500, RiseFeet: 20, DistanceFeet: 60},
		{Target: "creature", Willing: false, SaveSucceeded: false, RiseFeet: 10, DistanceFeet: 30},
	} {
		if r, err := ResolveLevitate(f); err != nil || !r.Affected || r.RiseFeet != f.RiseFeet {
			t.Errorf("%+v: %+v %v", f, r, err)
		}
	}
	// An unwilling creature that succeeds on its save is unaffected, and an
	// unwilling creature's success is not an automatic success.
	if r, err := ResolveLevitate(LevitateFacts{Target: "creature", Willing: false, SaveSucceeded: true, RiseFeet: 20}); err != nil || r.Affected {
		t.Errorf("unwilling success: %+v %v", r, err)
	}
	if r, err := ResolveLevitate(LevitateFacts{Target: "creature", Willing: true, SaveSucceeded: true, RiseFeet: 20}); err != nil || !r.Affected {
		t.Errorf("a willing creature needs no save: %+v %v", r, err)
	}
	for name, f := range map[string]LevitateFacts{
		"501 pounds": {Target: "object", Pounds: 501, RiseFeet: 20},
		"21 feet":    {Target: "creature", Willing: true, RiseFeet: 21},
		"61 feet":    {Target: "creature", Willing: true, DistanceFeet: 61},
		"negative":   {Target: "creature", Willing: true, RiseFeet: -1},
		"nothing":    {Willing: true},
	} {
		if _, err := ResolveLevitate(f); err == nil {
			t.Errorf("%s was lifted", name)
		}
	}
}

func TestLevitateAltitude(t *testing.T) {
	// The caster moves itself up 20 feet as part of its move.
	if h, err := LevitateAltitudeChange(0, 20, true, false, 0); err != nil || h != 20 {
		t.Errorf("self: %d %v", h, err)
	}
	// Another target needs a Magic action and must stay within 60 feet.
	if _, err := LevitateAltitudeChange(10, -5, false, false, 30); err == nil {
		t.Error("another target moved with no Magic action")
	}
	if _, err := LevitateAltitudeChange(10, -5, false, true, 61); err == nil {
		t.Error("a target out of range moved")
	}
	if h, err := LevitateAltitudeChange(10, -20, false, true, 60); err != nil || h != 0 {
		t.Errorf("down: %d %v", h, err)
	}
	for _, change := range []int{21, -21} {
		if _, err := LevitateAltitudeChange(10, change, true, false, 0); err == nil {
			t.Errorf("a change of %d feet", change)
		}
	}
	// The ending floats gently down: no fall.
	if landed, falls := LevitateEnds(20); landed != 0 || falls {
		t.Errorf("ending: %d %v", landed, falls)
	}
}

func TestPrismaticPair(t *testing.T) {
	stream := slices.Concat(slices.Repeat([]int{8}, 40), []int{2, 8, 8, 7})
	d := &seqDice{faces: slices.Concat(stream, slices.Repeat([]int{4}, 12))}
	r, err := RollPrismaticSpray(d)
	if err != nil || !slices.Equal(r.Selections, stream) || len(r.Rays) != 2 || r.Rays[0].Total != 48 || r.Rays[1].Face != 7 || d.i != len(d.faces) {
		t.Fatalf("pair %+v %v", r, err)
	}
	if r, err := RollPrismaticSpray(&seqDice{faces: slices.Repeat([]int{8}, 4096)}); err == nil || r != nil {
		t.Fatal("a broken provider returned a partial pair")
	}
	if r, err := RollPrismaticSpray(&seqDice{faces: []int{8, 6, 6}}); err != nil || len(r.Rays) != 2 || r.Rays[0].Face != 6 || r.Rays[1].Face != 6 {
		t.Fatalf("repeated ray: %+v %v", r, err)
	}
}

// #1047: Dominate Beast lasts by slot, takes one Beast and repeats its save on
// damage.
func TestDominateBeast(t *testing.T) {
	spell, ok := CohortSpellByID(DominateBeastSpell)
	if !ok || spell.Level != 4 {
		t.Fatalf("spell: %+v", spell)
	}
	for slot, want := range map[int]int{3: 0, 4: 60, 5: 600, 6: 3600, 7: 8 * 3600, 9: 8 * 3600, 10: 0} {
		if got := DominateSeconds(DominateBeastSpell, slot); got != want {
			t.Errorf("slot %d lasts %d, want %d", slot, got, want)
		}
	}
	a, ok := AfflictionByID(DominateBeastSpell)
	if !ok || !a.Beast || a.Humanoid || !a.DamageSave || a.DamageEnds || !a.Concentration || !a.FightAdvantage || a.Ability != "wisdom" || a.Repeat {
		t.Fatalf("affliction: %+v", a)
	}
}
