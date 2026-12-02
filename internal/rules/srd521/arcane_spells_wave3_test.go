package srd521

import (
	"slices"
	"strings"
	"testing"
)

var arcaneWaveThreeSpells = map[string]struct {
	level, rangeFeet int
	concentration    int
	casting          string
	ritual, costly   bool
	somatic          bool
	material         string
	sorcerer         bool
}{
	ThunderwaveSpell:      {1, 0, 0, CastingAction, false, false, true, "", true},
	SunbeamSpell:          {6, 0, 60, CastingAction, false, false, true, "a magnifying glass", true},
	VampiricTouchSpell:    {3, 5, 60, CastingAction, false, false, true, "", true},
	FleshToStoneSpell:     {6, 60, 60, CastingAction, false, false, true, "a cockatrice feather", true},
	PrestidigitationSpell: {0, 10, 0, CastingAction, false, false, true, "", true},
	AugurySpell:           {2, 0, 0, CastingMinute, true, true, true, "specially marked sticks, bones, cards, or other divinatory tokens worth 25+ GP", false},
	DivinationSpell:       {4, 0, 0, CastingAction, true, true, true, "incense worth 25+ GP, consumed", false},
	ContinualFlameSpell:   {2, 5, 0, CastingAction, false, true, true, "ruby dust worth 50+ GP, consumed", false},
}

func TestArcaneWaveThreeSpellContracts(t *testing.T) {
	for id, want := range arcaneWaveThreeSpells {
		s := circle(t, id)
		if s.Level != want.level || s.RangeFeet != want.rangeFeet || s.Concentration != want.concentration || s.Casting != want.casting || s.Ritual != want.ritual || s.Costly != want.costly || s.Somatic != want.somatic || s.MaterialText != want.material {
			t.Errorf("%s: %+v", id, s)
		}
		// Every one is on the Wizard's printed list at its level; the Sorcerer's
		// names the combat spells and Prestidigitation only.
		if listed, ok := classListSpell("wizard", id); !ok || listed.Level != want.level {
			t.Errorf("%s is not on the Wizard list at level %d: %+v", id, want.level, listed)
		}
		if listed, ok := classListSpell("sorcerer", id); ok != want.sorcerer || (ok && listed.Level != want.level) {
			t.Errorf("%s on the Sorcerer list: %v %+v", id, ok, listed)
		}
		if IsArcaneUtility(id) == IsCircleSpell(id) {
			t.Errorf("%s is routed to both or neither cast path", id)
		}
	}
}

func TestThunderwaveAndSunbeamAreaTables(t *testing.T) {
	wave, _ := AreaSpellByID(ThunderwaveSpell)
	if wave.Shape != "cube" || wave.SizeFeet != 15 || !wave.FromCaster || wave.Ability != "constitution" || !wave.HalfOnSave || wave.PushFeet != 10 || wave.Fixed || len(wave.Damage) != 1 || wave.Damage[0] != (DamageDice{"thunder", 2, 8}) {
		t.Fatalf("Thunderwave: %+v", wave)
	}
	// 2d8, and one more d8 for each slot level above 1.
	for slot, count := range map[int]int{1: 2, 2: 3, 5: 6, 9: 10} {
		rolls, err := RollAreaDamage(circle(t, ThunderwaveSpell), 5, slot, &waveDice{faces: []int{4}})
		if err != nil || len(rolls[0].Dice) != count || rolls[0].Total != 4*count || rolls[0].Type != "thunder" {
			t.Errorf("Thunderwave slot %d: %+v %v", slot, rolls, err)
		}
	}
	// A save takes half and no push is stated by the table for a success.
	if wave.SaveDamage(10, true) != 5 || wave.SaveDamage(10, false) != 10 {
		t.Error("Thunderwave save damage")
	}
	if !wave.AllowsSize(15, 1, 1) || wave.AllowsSize(20, 1, 1) || wave.AllowsSize(10, 1, 1) {
		t.Error("Thunderwave is exactly a 15-foot Cube")
	}

	beam, _ := AreaSpellByID(SunbeamSpell)
	if beam.Shape != "line" || beam.SizeFeet != 60 || !beam.FromCaster || beam.Ability != "constitution" || !beam.HalfOnSave || !beam.Fixed || !beam.UntilStart || beam.Condition != ConditionBlinded || beam.Source != SunbeamSource || beam.ConditionSeconds != 0 || beam.Lasting || beam.Later != nil {
		t.Fatalf("Sunbeam: %+v", beam)
	}
	// 6d8 Radiant at every slot: a higher slot adds nothing.
	for _, slot := range []int{6, 7, 9} {
		rolls, err := RollAreaDamage(circle(t, SunbeamSpell), 20, slot, &waveDice{faces: []int{5}})
		if err != nil || len(rolls[0].Dice) != 6 || rolls[0].Total != 30 || rolls[0].Type != "radiant" {
			t.Errorf("Sunbeam slot %d: %+v %v", slot, rolls, err)
		}
	}
	if beam.SaveDamage(30, true) != 15 {
		t.Error("Sunbeam half on a success")
	}
}

func TestShatterReadsConstructsAndObjects(t *testing.T) {
	a, _ := AreaSpellByID(ShatterSpell)
	if !a.ConstructDisadvantage || !a.Objects || a.Ability != "constitution" {
		t.Fatalf("Shatter: %+v", a)
	}
	for _, id := range []string{ThunderwaveSpell, FreezingSphereSpell, CircleOfDeathSpell} {
		if other, _ := AreaSpellByID(id); other.ConstructDisadvantage || other.Objects {
			t.Errorf("%s reads Constructs or objects", id)
		}
	}
}

func TestAreaSaveDisadvantageKeepsTheLowerRoll(t *testing.T) {
	// DC 10 with no modifier: the d20s show 4 then 18.
	save := AreaSave{DC: 10}
	if ok, err := (AreaSave{DC: 10, Advantage: true}).Resolve(&waveDice{faces: []int{4, 18}}); err != nil || !ok {
		t.Errorf("Advantage keeps 18: %v %v", ok, err)
	}
	if ok, err := (AreaSave{DC: 10, Disadvantage: true}).Resolve(&waveDice{faces: []int{4, 18}}); err != nil || ok {
		t.Errorf("Disadvantage keeps 4: %v %v", ok, err)
	}
	if ok, err := (AreaSave{DC: 10, Advantage: true, Disadvantage: true}).Resolve(&waveDice{faces: []int{4, 18}}); err != nil || ok {
		t.Errorf("both cancel to one roll of 4: %v %v", ok, err)
	}
	if ok, err := save.Resolve(&waveDice{faces: []int{18}}); err != nil || !ok {
		t.Errorf("plain: %v %v", ok, err)
	}
}

func TestVampiricTouchAttackAndHeal(t *testing.T) {
	a, ok := AttackSpellByID(VampiricTouchSpell)
	if !ok || a.Ranged || a.Sides != 6 || a.Type != "necrotic" || a.Dice != 3 || a.Fixed {
		t.Fatalf("Vampiric Touch: %+v", a)
	}
	// 3d6 at level 3, one more d6 for each slot level above.
	g := arcaneCaster(sorcerer(t, 11, 18), VampiricTouchSpell)
	sheet := g.sheet()
	spell := circle(t, VampiricTouchSpell)
	for slot, count := range map[int]int{3: 3, 4: 4, 6: 6} {
		r, err := ResolveSlotSpellAttack(sheet, spell, 11, slot, 1, IncomingAttack{}, &waveDice{faces: []int{15, 2}})
		if err != nil || r.Outcome != "hit" || len(r.DamageDice) != count || r.Damage != 2*count {
			t.Errorf("slot %d: %+v %v", slot, r, err)
		}
	}
	// She regains half of the damage actually dealt, rounded down.
	for dealt, want := range map[int]int{0: 0, 1: 0, 3: 1, 7: 3, 21: 10} {
		if got := VampiricHeal(dealt); got != want {
			t.Errorf("heal for %d dealt: %d, want %d", dealt, got, want)
		}
	}
	if VampiricHeal(-4) != 0 {
		t.Error("negative damage heals")
	}
}

func TestRepeatCastsNothingAgain(t *testing.T) {
	g := arcaneCaster(sorcerer(t, 11, 18), VampiricTouchSpell, SunbeamSpell)
	sheet := g.sheet()
	for _, id := range []string{VampiricTouchSpell, SunbeamSpell} {
		if !IsRepeatSpell(id) {
			t.Errorf("%s has no repeat", id)
		}
		s := circle(t, id)
		if !slices.ContainsFunc(s.Choices(), func(c SpellChoice) bool { return c.ID == CohortRepeat && c.Slotless }) {
			t.Errorf("%s offers no slotless repeat: %+v", id, s.Choices())
		}
		if s.NeedsComponents(CohortRepeat) || !s.NeedsComponents("") || s.CastingFor(CohortRepeat) != CastingAction {
			t.Errorf("%s repeat components or timing", id)
		}
		if s.ChoiceRequired() {
			t.Errorf("%s needs a choice", id)
		}
		if _, choice, ok := ParseCohortEntry(id + ":repeat"); !ok || choice != CohortRepeat {
			t.Errorf("%s:repeat is not an entry", id)
		}
	}
	// Without a live concentration, or with a slot, the repeat is refused.
	b := g.fresh()
	if _, err := BeginCohortCast(&b, sheet, VampiricTouchSpell+":repeat", 0, "again", 0); err == nil {
		t.Error("repeat with no live spell")
	}
	b = g.fresh()
	first, err := BeginCohortCast(&b, sheet, VampiricTouchSpell, 3, "cast", 100)
	if err != nil || b.Casting.Concentration == nil || b.Casting.Concentration.Spell != VampiricTouchSpell || b.Casting.SpellCohort.Area == nil || b.Casting.SpellCohort.Area.SlotLevel != 3 || b.Casting.SpellCohort.Area.CastID != "cast" {
		t.Fatalf("cast: %+v %v %+v", first, err, b.Casting)
	}
	if _, err := BeginCohortCast(&b, sheet, VampiricTouchSpell+":repeat", 3, "again", 110); err == nil {
		t.Error("repeat with a slot")
	}
	if _, err := BeginCohortCast(&b, sheet, SunbeamSpell+":repeat", 0, "again", 110); err == nil {
		t.Error("repeat of another spell's concentration")
	}
	if _, err := BeginCohortCast(&b, sheet, VampiricTouchSpell+":repeat", 0, "again", 160); err == nil {
		t.Error("repeat after the minute ended")
	}
	again, err := BeginCohortCast(&b, sheet, VampiricTouchSpell+":repeat", 0, "again", 110)
	if err != nil || again.SlotsAfter != again.SlotsBefore || again.After == nil || again.After.ID != "cast" || again.SlotLevel != 0 || b.Casting.Concentration.ID != "cast" {
		t.Errorf("repeat: %+v %v", again, err)
	}
}

func TestFleshToStoneIsAConcentrationAffliction(t *testing.T) {
	a, ok := AfflictionByID(FleshToStoneSpell)
	if !ok || a.Ability != "constitution" || a.Seconds != 60 || !a.Concentration || !a.SlowOnSave || !a.ConstructSucceeds || !a.Repeat || a.NoSave || a.Humanoid || a.DamageEnds || a.Creator || a.Source != FleshToStoneSource {
		t.Fatalf("affliction: %+v", a)
	}
	if AfflictionTargets(FleshToStoneSpell, 6) != 1 || AfflictionTargets(FleshToStoneSpell, 9) != 1 {
		t.Error("Flesh to Stone takes one creature")
	}
	i, ok := AfflictionInstance(FleshToStoneSpell, "", "cast", "caster")
	if !ok || i.Condition != ConditionRestrained || i.Source != FleshToStoneSource || i.Validate() != nil {
		t.Errorf("instance: %+v %v", i, ok)
	}
	if !strings.Contains(AfflictionLine(FleshToStoneSpell, ""), "Restrained while you concentrate") {
		t.Error("line")
	}
	// Other afflictions keep their rules.
	for _, id := range []string{BlindnessDeafnessSpell, CharmPersonSpell, CharmMonsterSpell, PowerWordStunSpell} {
		if o, _ := AfflictionByID(id); o.Concentration || o.SlowOnSave || o.ConstructSucceeds {
			t.Errorf("%s changed: %+v", id, o)
		}
	}
}

func TestPrestidigitationOptionsAndTheThreeEffectCap(t *testing.T) {
	spell := circle(t, PrestidigitationSpell)
	if !spell.ChoiceRequired() || len(spell.Choices()) != 11 {
		t.Fatalf("choices: %+v", spell.Choices())
	}
	instant, lasting := 0, 0
	for _, c := range spell.Choices() {
		outcome, long, seconds, ok := PrestidigitationOutcome(c.ID)
		if !ok || outcome == "" || c.Slotless {
			t.Errorf("%s: %q %v", c.ID, outcome, ok)
		}
		switch {
		case !long && seconds == 0:
			instant++
		case long && (seconds == PrestidigitationHour || seconds == PrestidigitationTurn):
			lasting++
		default:
			t.Errorf("%s: lasting %v for %d seconds", c.ID, long, seconds)
		}
	}
	if instant != 5 || lasting != 6 {
		t.Errorf("%d instant and %d lasting options", instant, lasting)
	}
	for _, id := range []string{PrestiChill, PrestiWarm, PrestiFlavor, PrestiMarkSign} {
		if _, _, seconds, _ := PrestidigitationOutcome(id); seconds != 3600 {
			t.Errorf("%s lasts %d seconds", id, seconds)
		}
	}
	for _, id := range []string{PrestiTrinket, PrestiImage} {
		if _, _, seconds, _ := PrestidigitationOutcome(id); seconds != PrestidigitationTurn {
			t.Errorf("%s lasts %d seconds", id, seconds)
		}
	}
	if _, _, _, ok := PrestidigitationOutcome("fireball"); ok {
		t.Error("a fireball is not an option")
	}

	// Three lasting effects fit; a fourth does not, an instant one always does.
	var effects []PrestidigitationEffect
	for i, kind := range []string{PrestiChill, PrestiMarkSign, PrestiWarm} {
		if reason := PrestidigitationRoom(effects, kind, 100); reason != "" {
			t.Fatalf("effect %d refused: %s", i, reason)
		}
		effects = AddPrestidigitation(effects, PrestidigitationEffect{CastID: kind, Kind: kind, StartedAt: 100, ExpiresAt: 100 + PrestidigitationHour}, 100)
	}
	if len(effects) != 3 {
		t.Fatalf("effects: %+v", effects)
	}
	if PrestidigitationRoom(effects, PrestiFlavor, 200) == "" || PrestidigitationRoom(effects, PrestiTrinket, 200) == "" {
		t.Error("a fourth lasting effect fit")
	}
	if PrestidigitationRoom(effects, PrestiSnuff, 200) != "" || PrestidigitationRoom(effects, PrestiSensory, 200) != "" {
		t.Error("an instant effect is capped")
	}
	if PrestidigitationRoom(effects, "bogus", 200) == "" {
		t.Error("a bogus option fit")
	}
	// Casting again never ends the older ones: they end on their own clocks.
	if got := LivePrestidigitation(effects, 3700); len(got) != 0 {
		t.Errorf("after an hour: %+v", got)
	}
	if PrestidigitationRoom(effects, PrestiFlavor, 3700) != "" {
		t.Error("room after the hour")
	}
	// A trinket lasts only a round.
	effects = AddPrestidigitation(effects[:2], PrestidigitationEffect{CastID: "t", Kind: PrestiTrinket, StartedAt: 100, ExpiresAt: 106}, 100)
	if len(LivePrestidigitation(effects, 105)) != 3 || len(LivePrestidigitation(effects, 106)) != 2 {
		t.Error("trinket span")
	}
}

func TestSavedWaveThreeStateIsValidated(t *testing.T) {
	good := PrestidigitationEffect{CastID: "c", Kind: PrestiChill, StartedAt: 5, ExpiresAt: 5 + PrestidigitationHour}
	rest := 40
	cases := map[string]struct {
		f  SpellCohortFixture
		ok bool
	}{
		"empty":            {SpellCohortFixture{}, true},
		"one effect":       {SpellCohortFixture{Prestidigitation: []PrestidigitationEffect{good}}, true},
		"four effects":     {SpellCohortFixture{Prestidigitation: []PrestidigitationEffect{good, good, good, good}}, false},
		"wrong span":       {SpellCohortFixture{Prestidigitation: []PrestidigitationEffect{{CastID: "c", Kind: PrestiChill, StartedAt: 5, ExpiresAt: 9}}}, false},
		"instant kind":     {SpellCohortFixture{Prestidigitation: []PrestidigitationEffect{{CastID: "c", Kind: PrestiLight, StartedAt: 5, ExpiresAt: 5}}}, false},
		"no cast":          {SpellCohortFixture{Prestidigitation: []PrestidigitationEffect{{Kind: PrestiChill, StartedAt: 5, ExpiresAt: 5 + PrestidigitationHour}}}, false},
		"ledger":           {SpellCohortFixture{Divinations: &DivinationLedger{Rest: &rest, Casts: map[string]int{AugurySpell: 2}}}, true},
		"ledger spell":     {SpellCohortFixture{Divinations: &DivinationLedger{Casts: map[string]int{FireballSpell: 1}}}, false},
		"ledger zero":      {SpellCohortFixture{Divinations: &DivinationLedger{Casts: map[string]int{AugurySpell: 0}}}, false},
		"ledger rest sign": {SpellCohortFixture{Divinations: &DivinationLedger{Rest: new(int), Casts: map[string]int{AugurySpell: 1}}}, true},
	}
	for name, c := range cases {
		if got := c.f.validWave3(); got != c.ok {
			t.Errorf("%s: valid %v, want %v", name, got, c.ok)
		}
	}
	// A saved ledger or effect list the caster's sheet cannot read is refused.
	g := arcaneCaster(sorcerer(t, 5, 16), PrestidigitationSpell)
	g.build.Casting.SpellCohort.Prestidigitation = []PrestidigitationEffect{good, good, good, good}
	if err := validateArcaneCasting(&g.build, 5); err == nil {
		t.Error("an invalid saved effect list was accepted")
	}
	g.build.Casting.SpellCohort.Prestidigitation = []PrestidigitationEffect{good}
	if err := validateArcaneCasting(&g.build, 5); err != nil {
		t.Errorf("a valid one was refused: %v", err)
	}
}

func TestDivinationLedgerAndTheNoAnswerChance(t *testing.T) {
	// 25 percent for each casting after the first, cumulative.
	for prior, want := range map[int]int{0: 0, 1: 25, 2: 50, 3: 75, 4: 100, 9: 100, -1: 0} {
		if got := NoAnswerPercent(prior); got != want {
			t.Errorf("after %d castings: %d percent, want %d", prior, got, want)
		}
	}
	// The first casting rolls nothing and always answers.
	if none, rolls, err := NoAnswer(0, &waveDice{faces: []int{1}}); err != nil || none || rolls != nil {
		t.Errorf("first casting: %v %v %v", none, rolls, err)
	}
	// The second fails on a 25 or less and answers on a 26 or more.
	for roll, want := range map[int]bool{1: true, 25: true, 26: false, 100: false} {
		none, rolls, err := NoAnswer(1, &waveDice{faces: []int{roll}})
		if err != nil || none != want || len(rolls) != 1 || rolls[0] != roll {
			t.Errorf("second casting roll %d: none=%v %v %v", roll, none, rolls, err)
		}
	}
	// The fifth casting never answers.
	if none, _, _ := NoAnswer(4, &waveDice{faces: []int{100}}); !none {
		t.Error("the fifth casting answered")
	}

	// The count starts again when the recorded Long Rest changes.
	var l *DivinationLedger
	if l.Prior(AugurySpell, nil) != 0 {
		t.Error("nil ledger")
	}
	rest1, rest2 := 100, 900
	l = l.Record(AugurySpell, &rest1)
	l = l.Record(AugurySpell, &rest1)
	l = l.Record(DivinationSpell, &rest1)
	if l.Prior(AugurySpell, &rest1) != 2 || l.Prior(DivinationSpell, &rest1) != 1 || l.Prior(AugurySpell, &rest2) != 0 || l.Prior(AugurySpell, nil) != 0 {
		t.Errorf("ledger: %+v", l)
	}
	l = l.Record(AugurySpell, &rest2)
	if l.Prior(AugurySpell, &rest2) != 1 || l.Prior(DivinationSpell, &rest2) != 0 || l.Prior(AugurySpell, &rest1) != 0 {
		t.Errorf("after the rest: %+v", l)
	}
	// With no recorded Long Rest the count never starts again.
	n := (*DivinationLedger)(nil).Record(AugurySpell, nil).Record(AugurySpell, nil)
	if n.Prior(AugurySpell, nil) != 2 {
		t.Errorf("no rest: %+v", n)
	}
}

func TestDivinationAnswerAndOmenValues(t *testing.T) {
	for omen := range AuguryOmens {
		if !slices.Contains([]string{"weal", "woe", "weal-and-woe", "indifference"}, omen) {
			t.Errorf("unexpected omen %q", omen)
		}
	}
	if len(AuguryOmens) != 4 {
		t.Errorf("omens: %v", AuguryOmens)
	}
	for answer, want := range map[string]bool{"": false, "The door stays shut.": true, " padded ": false, "line\nbreak": false, "tab\there": false, strings.Repeat("a", 200): true, strings.Repeat("a", 201): false, "del\x7f": false} {
		if DivinationAnswerValid(answer) != want {
			t.Errorf("answer %q: valid %v", answer, !want)
		}
	}
	if !IsDivination(AugurySpell) || !IsDivination(DivinationSpell) || IsDivination(ContinualFlameSpell) {
		t.Error("IsDivination")
	}
}

func TestWizardPreparesAndCastsTheArcaneWaveThreeSpells(t *testing.T) {
	ids := []string{ThunderwaveSpell, VampiricTouchSpell, SunbeamSpell, FleshToStoneSpell, PrestidigitationSpell, AugurySpell, DivinationSpell, ContinualFlameSpell}
	g := arcaneCaster(sorcerer(t, 20, 18), ids[:5]...)
	sheet := g.sheet()
	for _, id := range ids[:5] {
		if s := spellNamed(sheet, id); s == nil || !s.Prepared || !s.Playable {
			t.Errorf("Sorcerer %s: %+v", id, s)
		}
	}
	if s := spellNamed(sheet, PrestidigitationSpell); !s.ChoiceRequired || len(s.Choices) != 11 {
		t.Errorf("Prestidigitation choices: %+v", s)
	}
	// The Wizard-only spells are not on the Sorcerer's list.
	for _, id := range ids[5:] {
		if CohortEntitled(&Build{Class: "sorcerer", Features: &FeatureFixture{}, Casting: &CastingBuild{SpellCohort: &SpellCohortFixture{Spells: []string{id}}}}, id) {
			t.Errorf("a Sorcerer is entitled to %s", id)
		}
	}
	b := g.fresh()
	if r, err := BeginCohortCast(&b, sheet, FleshToStoneSpell, 6, "cast", 0); err != nil || r.SlotLevel != 6 || b.Casting.Concentration == nil || b.Casting.Concentration.Spell != FleshToStoneSpell {
		t.Errorf("Flesh to Stone: %+v %v", r, err)
	}
	b = g.fresh()
	if _, err := BeginCohortCast(&b, sheet, FleshToStoneSpell, 5, "cast", 0); err == nil {
		t.Error("Flesh to Stone from a level 5 slot")
	}
	b = g.fresh()
	if _, err := BeginCohortCast(&b, sheet, PrestidigitationSpell, 0, "cast", 0); err == nil {
		t.Error("Prestidigitation with no option")
	}
	b = g.fresh()
	if r, err := BeginCohortCast(&b, sheet, PrestidigitationSpell+":"+PrestiMarkSign, 0, "cast", 0); err != nil || r.SlotLevel != 0 || r.SlotsAfter != r.SlotsBefore {
		t.Errorf("Prestidigitation: %+v %v", r, err)
	}
	if _, _, ok := ParseCohortEntry(PrestidigitationSpell + ":sculpt"); ok {
		t.Error("an unlisted Prestidigitation option")
	}

	// A Wizard casts its Rituals from the book without preparing them.
	book := wizardBook(5)
	book.Book = append(slices.Clone(book.Book), AugurySpell, DivinationSpell)
	w := arcaneWizard(t, 9, book)
	if !CohortEntitled(&w.build, AugurySpell) || !CohortEntitled(&w.build, DivinationSpell) {
		t.Fatal("a Wizard with the book is not entitled to its Rituals")
	}
	if CohortEntitled(&w.build, ContinualFlameSpell) {
		t.Error("an unprepared, unbooked spell")
	}
	if reason := CohortAccessReason(&w.build, circle(t, AugurySpell), "", 2); reason == "" {
		t.Error("a Wizard cast an unprepared Augury with a slot")
	}
	if reason := CohortAccessReason(&w.build, circle(t, AugurySpell), CohortRitual, 0); reason != "" {
		t.Errorf("the Ritual was refused: %s", reason)
	}
}
