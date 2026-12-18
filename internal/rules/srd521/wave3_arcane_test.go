package srd521

import (
	"slices"
	"strings"
	"testing"
)

// longRest completes a Long Rest for g at campaign second now.
func longRest(t *testing.T, g *featureBuild, entry string, now int) (*EffectReceipt, error) {
	t.Helper()
	return FeatureLongRest(&g.build, g.sheet(), entry, "action-long", now)
}

func TestSorcerousRestorationComesBackOnlyOnACompletedLongRest(t *testing.T) {
	g := sorcerer(t, 6, 10)
	g.build.Features.SorceryPointsSpent = 4
	if _, err := shortRest(t, g, RestoreEntry(3)); err != nil || g.build.Features.RestorationSpent != 1 {
		t.Fatalf("restoration: %v %+v", err, g.build.Features)
	}
	// Starting a rest, a Short Rest and a rest stopped early reset nothing.
	if got := resourceMap(g.sheet())[FeatureSorcerousRestoration]; got != "0/1" {
		t.Fatalf("restoration %s", got)
	}
	if _, err := shortRest(t, g, "hit-dice-1"); err != nil || g.build.Features.RestorationSpent != 1 {
		t.Errorf("a Short Rest reset it: %v", err)
	}
	if _, err := longRest(t, g, "stopped-after-7", 100000); err != nil || g.build.Features.RestorationSpent != 1 {
		t.Errorf("a stopped Long Rest reset it: %v", err)
	}
	// A refused rest (16 hours not passed) changes nothing.
	last := 100000
	g.build.Features.LastLongRest = &last
	if _, err := longRest(t, g, "", last+3600); err == nil || g.build.Features.RestorationSpent != 1 {
		t.Errorf("an early Long Rest: %v %+v", err, g.build.Features)
	}
	// The event of a Short Rest or an unknown event recovers no use.
	if changes := RecoverClassResources(&g.build, g.sheet(), &RechargeEvent{Event: RestCompleted}); slices.ContainsFunc(changes, func(c ResourceChange) bool { return c.ID == FeatureSorcerousRestoration }) {
		t.Errorf("Short Rest event: %+v", changes)
	}
	if RecoverClassResources(&g.build, g.sheet(), nil) != nil || RecoverClassResources(&g.build, g.sheet(), &RechargeEvent{Event: "rest-started"}) != nil || g.build.Features.RestorationSpent != 1 {
		t.Error("another event recovered")
	}
	// A completed Long Rest restores it, to one use and no more.
	r, err := longRest(t, g, "", last+16*3600)
	if err != nil || g.build.Features.RestorationSpent != 0 || resourceMap(g.sheet())[FeatureSorcerousRestoration] != "1/1" {
		t.Fatalf("Long Rest: %v %+v", err, g.build.Features)
	}
	if !slices.ContainsFunc(r.Recovered, func(c ResourceChange) bool {
		return c.ID == FeatureSorcerousRestoration && c.Before == 0 && c.After == 1
	}) {
		t.Errorf("receipt %+v", r.Recovered)
	}
	// One charge: a ledger of two does not project, and a second use is refused.
	two := sorcerer(t, 6, 10)
	two.build.Features.RestorationSpent = 2
	if _, err := two.project(); err == nil {
		t.Error("two Restoration charges projected")
	}
	g.build.Features.SorceryPointsSpent = 4
	if _, err := shortRest(t, g, RestoreEntry(1)); err != nil {
		t.Fatal(err)
	}
	if _, err := shortRest(t, g, RestoreEntry(1)); err == nil {
		t.Error("used it twice")
	}
}

func TestElementalAffinityAddsCharismaToOneDamageRoll(t *testing.T) {
	g := draconic(t, 6)
	g.build.Features.ElementalAffinity = "fire"
	g.build.Abilities["charisma"] = 16 // +3
	rolls := []int{4, 6, 2}
	b, err := ApplyElementalAffinity(&g.build, g.sheet(), "fire", rolls, 1)
	if err != nil || b.Bonus != 3 || !slices.Equal(b.Rolls, []int{4, 9, 2}) || !slices.Equal(rolls, []int{4, 6, 2}) {
		t.Fatalf("%v %+v rolls %v", err, b, rolls)
	}
	// Only the one roll gets it, never all of them.
	if sum := b.Rolls[0] + b.Rolls[1] + b.Rolls[2]; sum != 4+6+2+3 {
		t.Errorf("sum %d", sum)
	}
	for reason, c := range map[string]struct {
		damageType string
		index      int
	}{
		"another type":  {"cold", 0},
		"no type":       {"", 0},
		"a weapon hit":  {"slashing", 0},
		"roll past end": {"fire", 3},
		"negative roll": {"fire", -1},
	} {
		if _, err := ApplyElementalAffinity(&g.build, g.sheet(), c.damageType, rolls, c.index); err == nil {
			t.Errorf("%s was accepted", reason)
		}
	}
	if _, err := ApplyElementalAffinity(&g.build, g.sheet(), "fire", nil, 0); err == nil {
		t.Error("a spell with no damage roll")
	}
	// An unselected affinity, level 5, no subclass and a Wizard add nothing.
	none := draconic(t, 6)
	low := draconic(t, 5)
	plain := sorcerer(t, 6, 16)
	plain.build.Features.ElementalAffinity = ""
	for reason, other := range map[string]*featureBuild{"unchosen": none, "level 5": low, "no subclass": plain, "a Wizard": resourceBuild(t, "wizard", 6, 16)} {
		if _, err := ApplyElementalAffinity(&other.build, other.sheet(), "fire", rolls, 0); err == nil {
			t.Errorf("%s added the bonus", reason)
		}
	}
	// A Charisma modifier below 1 adds nothing.
	g.build.Abilities["charisma"] = 8
	if b, err := ApplyElementalAffinity(&g.build, g.sheet(), "fire", rolls, 0); err != nil || b.Bonus != 0 || !slices.Equal(b.Rolls, rolls) {
		t.Errorf("%v %+v", err, b)
	}
}

func TestMetamagicSpendsPointsForKnownOptions(t *testing.T) {
	g := sorcerer(t, 10, 16)
	g.build.Features.Metamagic = []string{"careful-spell", "heightened-spell", "empowered-spell", "seeking-spell"}
	s, err := SpendMetamagic(&g.build, g.sheet(), "heightened-spell", nil)
	if err != nil || s.PointsBefore != 10 || s.PointsAfter != 8 || g.build.Features.SorceryPointsSpent != 2 {
		t.Fatalf("%v %+v %d", err, s, g.build.Features.SorceryPointsSpent)
	}
	// Empowered and Seeking add to another option; others do not.
	if _, err := SpendMetamagic(&g.build, g.sheet(), "empowered-spell", []string{"heightened-spell"}); err != nil || g.build.Features.SorceryPointsSpent != 3 {
		t.Errorf("empowered after another: %v", err)
	}
	if _, err := SpendMetamagic(&g.build, g.sheet(), "seeking-spell", []string{"heightened-spell", "empowered-spell"}); err != nil {
		t.Errorf("seeking after two: %v", err)
	}
	spent := g.build.Features.SorceryPointsSpent
	for reason, c := range map[string]struct {
		option string
		used   []string
	}{
		"a second ordinary option": {"careful-spell", []string{"heightened-spell"}},
		"an unknown option":        {"distant-spell", nil},
		"a made-up option":         {"fast-spell", nil},
		"the same option twice":    {"empowered-spell", []string{"empowered-spell"}},
	} {
		if _, err := SpendMetamagic(&g.build, g.sheet(), c.option, c.used); err == nil {
			t.Errorf("%s was accepted", reason)
		}
	}
	// Too few points: Heightened costs 2.
	g.build.Features.SorceryPointsSpent = 9
	if _, err := SpendMetamagic(&g.build, g.sheet(), "heightened-spell", nil); err == nil || g.build.Features.SorceryPointsSpent != 9 {
		t.Errorf("one point for a two-point option: %v", err)
	}
	if spent != 4 {
		t.Errorf("failed spends changed points: %d", spent)
	}
	// Costs follow the printed table.
	for option, cost := range MetamagicCosts {
		if !slices.Contains(MetamagicOptions, option) || cost < 1 || cost > 2 {
			t.Errorf("%s costs %d", option, cost)
		}
	}
	if len(MetamagicCosts) != len(MetamagicOptions) || MetamagicCosts["heightened-spell"] != 2 || MetamagicCosts["quickened-spell"] != 2 {
		t.Errorf("costs %v", MetamagicCosts)
	}
	// A Wizard, and a Sorcerer with no options, spend nothing.
	if _, err := SpendMetamagic(&resourceBuild(t, "wizard", 10, 10).build, resourceBuild(t, "wizard", 10, 10).sheet(), "careful-spell", nil); err == nil {
		t.Error("a Wizard spent Metamagic")
	}
	if _, err := SpendMetamagic(&sorcerer(t, 10, 16).build, sorcerer(t, 10, 16).sheet(), "careful-spell", nil); err == nil {
		t.Error("an unchosen option was spent")
	}
}

func TestDragonWingsRecoveryNeedsALongRestOrThreePoints(t *testing.T) {
	g := draconic(t, 14)
	if _, err := ManifestDragonWings(&g.build, g.sheet(), 1000); err != nil {
		t.Fatal(err)
	}
	// A Short Rest does not restore the use, and free wings are not manifested.
	if _, err := shortRest(t, g, "hit-dice-1"); err != nil || g.build.Features.DragonWingsSpent != 1 {
		t.Errorf("a Short Rest restored it: %v", err)
	}
	// 2 points do not restore it; 3 do, with no wings manifested by it.
	g.build.Features.SorceryPointsSpent = 12
	if reason := DragonWingsRestoreReason(&g.build, g.sheet()); reason == "" {
		t.Error("restored with 2 points")
	}
	g.build.Features.SorceryPointsSpent = 11
	if reason := DragonWingsRestoreReason(&g.build, g.sheet()); reason != "" {
		t.Fatalf("3 points: %s", reason)
	}
	until := *g.build.Features.DragonWingsUntil
	if _, err := RestoreDragonWings(&g.build, g.sheet()); err != nil || g.build.Features.DragonWingsSpent != 0 || g.build.Features.SorceryPointsSpent != 14 {
		t.Fatalf("restore: %v %+v", err, g.build.Features)
	}
	// Restoring is not manifesting: the earlier wings keep their own end.
	if g.build.Features.DragonWingsUntil == nil || *g.build.Features.DragonWingsUntil != until {
		t.Errorf("restoring changed the wings: %+v", g.build.Features)
	}
	// A Long Rest restores a spent use and never manifests wings.
	h := draconic(t, 14)
	h.build.Features.DragonWingsSpent = 1
	if _, err := longRest(t, h, "", 100000); err != nil || h.build.Features.DragonWingsSpent != 0 || h.build.Features.DragonWingsUntil != nil {
		t.Errorf("Long Rest: %v %+v", err, h.build.Features)
	}
	if got := DragonWingsFlyAt(&h.build, h.sheet(), 0); got != 0 {
		t.Errorf("fly speed %d without wings", got)
	}
}

func TestDragonWingsGiveAFlySpeedWhileManifested(t *testing.T) {
	g := draconic(t, 14)
	if _, err := ManifestDragonWings(&g.build, g.sheet(), 1000); err != nil {
		t.Fatal(err)
	}
	for now, want := range map[int]int{1000: 60, 4599: 60, 4600: 0, 999999: 0} {
		if got := DragonWingsFlyAt(&g.build, g.sheet(), now); got != want {
			t.Errorf("fly speed at %d is %d, want %d", now, got, want)
		}
	}
	if !slices.ContainsFunc(g.sheet().Capabilities, func(c Capability) bool { return c.ID == FeatureDragonWings && c.Playable }) {
		t.Error("Dragon Wings is not offered as an action")
	}
	if slices.ContainsFunc(draconic(t, 13).sheet().Capabilities, func(c Capability) bool { return c.ID == FeatureDragonWings }) {
		t.Error("level 13 has Dragon Wings")
	}
	// Dismissing ends the Fly Speed at once.
	if _, err := DismissDragonWings(&g.build, g.sheet(), 2000); err != nil || DragonWingsFlyAt(&g.build, g.sheet(), 2000) != 0 {
		t.Errorf("dismiss: %v", err)
	}
}

func TestCopyFoundSpellCostsTwoHoursAndFiftyGoldPerLevel(t *testing.T) {
	g := wizardAt(t, 5)
	two := spellsOf(g.build.Features.Spellbook, 2, "", 1)[0]
	if h, gp := CopyFoundSpellCost(2); h != 4 || gp != 100 {
		t.Fatalf("level 2 costs %d hours %d GP", h, gp)
	}
	c, err := CopyFoundSpell(&g.build, 5, two, 4, 100)
	if err != nil || c.Hours != 4 || c.Gold != 100 || !slices.Contains(g.build.Features.Spellbook.Book, two) {
		t.Fatalf("%v %+v", err, c)
	}
	// Afterwards it prepares like any other book spell.
	if err := PrepareSpells(&g.build, 5, append(slices.Clone(g.build.Features.Spellbook.Prepared[:8]), two)); err != nil {
		t.Errorf("prepare the copied spell: %v", err)
	}
	// The same spell, again, is already in the book.
	if _, err := CopyFoundSpell(&g.build, 5, two, 9, 999); err == nil {
		t.Error("copied a held spell")
	}
	h := wizardAt(t, 5)
	other := spellsOf(h.build.Features.Spellbook, 2, "", 2)
	three := spellsOf(h.build.Features.Spellbook, 3, "", 1)[0]
	four := spellsOf(h.build.Features.Spellbook, 4, "", 1)[0]
	before := slices.Clone(h.build.Features.Spellbook.Book)
	for reason, c := range map[string]struct {
		spell       string
		hours, gold int
	}{
		"3 hours for level 2":     {other[0], 3, 100},
		"99 GP for level 2":       {other[0], 4, 99},
		"a cantrip":               {"acid-splash", 9, 999},
		"a foreign list spell":    {"phantasmal-force", 9, 999},
		"an unknown spell":        {"made-up", 9, 999},
		"nothing offered":         {other[1], 0, 0},
		"a level 3 for level 2's": {three, 4, 100},
	} {
		if _, err := CopyFoundSpell(&h.build, 5, c.spell, c.hours, c.gold); err == nil {
			t.Errorf("%s was accepted", reason)
		}
	}
	// A level 5 Wizard has level 3 slots only, so a level 4 spell is out of reach.
	if _, err := CopyFoundSpell(&h.build, 5, four, 99, 9999); err == nil {
		t.Error("copied an inaccessible level")
	}
	if !slices.Equal(before, h.build.Features.Spellbook.Book) {
		t.Errorf("refusals changed the book: %v", h.build.Features.Spellbook.Book)
	}
	if _, err := CopyFoundSpell(&resourceBuild(t, "sorcerer", 5, 10).build, 5, two, 9, 999); err == nil {
		t.Error("a Sorcerer copied a spell")
	}
}

func TestLostBookRebuildsOnlyPreparedSpells(t *testing.T) {
	g := wizardAt(t, 5)
	book := g.build.Features.Spellbook
	two := spellsOf(book, 2, "", 2)
	book.Book = append(book.Book, two...)
	book.Prepared = append(slices.Clone(book.Prepared[:2]), two[0])
	// Prepared: two level 1 spells and one level 2 spell: 4 hours, 40 GP.
	if _, err := ReplaceLostBook(&g.build, 5, 3, 40); err == nil {
		t.Error("rebuilt for 3 hours")
	}
	if _, err := ReplaceLostBook(&g.build, 5, 4, 39); err == nil {
		t.Error("rebuilt for 39 GP")
	}
	if len(book.Book) != 6+2*4+2 {
		t.Fatalf("a refusal changed the book: %d", len(book.Book))
	}
	lost, err := ReplaceLostBook(&g.build, 5, 4, 40)
	if err != nil || lost.Hours != 4 || lost.Gold != 40 || len(lost.Spells) != 3 {
		t.Fatalf("%v %+v", err, lost)
	}
	if !slices.Equal(book.Prepared, []string{book.Prepared[0], book.Prepared[1], two[0]}) || len(book.Book) != 3 || slices.Contains(book.Book, two[1]) {
		t.Errorf("book %v prepared %v", book.Book, book.Prepared)
	}
	if err := validateWizardSpellbook(5, "", book); err != nil {
		t.Errorf("the rebuilt book: %v", err)
	}
	// Level 2 costs level 2: a prepared level 2 spell alone is 1h*2 = 2h, 20 GP.
	h := wizardAt(t, 5)
	hb := h.build.Features.Spellbook
	hb.Book = append(hb.Book, two[0])
	hb.Prepared = []string{two[0]}
	if l, err := ReplaceLostBook(&h.build, 5, 2, 20); err != nil || l.Hours != 2 || l.Gold != 20 {
		t.Errorf("%v %+v", err, l)
	}
	// Nothing prepared, nothing to rebuild; every unprepared spell is not given free.
	n := wizardAt(t, 5)
	n.build.Features.Spellbook.Prepared = nil
	if _, err := ReplaceLostBook(&n.build, 5, 99, 999); err == nil {
		t.Error("rebuilt a book with nothing prepared")
	}
	if _, err := ReplaceLostBook(&resourceBuild(t, "sorcerer", 5, 10).build, 5, 99, 999); err == nil {
		t.Error("a Sorcerer rebuilt a book")
	}
}

func TestLostBookKeepsSignatureAndSavantRecords(t *testing.T) {
	g := wizardAt(t, 20)
	b := g.build.Features.Spellbook
	threes := spellsOf(b, 3, "", 2)
	b.Book = append(b.Book, threes...)
	if err := ChooseSignatureSpells(&g.build, 20, threes); err != nil {
		t.Fatal(err)
	}
	g.build.Features.Subclass = Evoker
	savants := spellsOf(b, 2, "evocation", 2)
	// The initial Savant pair was earned at Wizard 3 and carried forward.
	b.Savant = slices.Clone(savants)
	b.Book = append(b.Book, savants...)
	b.Prepared = b.Prepared[:1]
	// The prepared spell is level 1; both Signature spells are level 3.
	lost, err := ReplaceLostBook(&g.build, 20, 7, 70)
	if err != nil || len(lost.Spells) != 3 || lost.Hours != 7 {
		t.Fatalf("%v %+v", err, lost)
	}
	if !slices.Contains(b.Book, threes[0]) || !slices.Contains(b.Book, threes[1]) || slices.Contains(b.Book, savants[0]) {
		t.Errorf("book %v", b.Book)
	}
	if err := validateWizardSpellbook(20, Evoker, b); err != nil {
		t.Errorf("the rebuilt book: %v", err)
	}
	// The free Savant choice stays used: it cannot be taken again.
	if !slices.Equal(b.Savant, savants) || ChooseEvocationSavant(&g.build, 20, savants) == nil {
		t.Error("the Savant choice was given again")
	}
}

func TestSpellMasteryChoosesOneLevelOneAndOneLevelTwoActionSpell(t *testing.T) {
	g := wizardAt(t, 18)
	b := g.build.Features.Spellbook
	var oneAction, oneBonus, oneReaction, oneLong string
	for _, s := range WizardSpellList() {
		switch {
		case s.Level == 1 && s.CastingTime == "action" && oneAction == "":
			oneAction = s.ID
		case s.Level == 1 && s.CastingTime == "bonus-action" && oneBonus == "":
			oneBonus = s.ID
		case s.Level == 1 && s.CastingTime == "reaction" && oneReaction == "":
			oneReaction = s.ID
		case s.Level == 1 && s.Ritual && s.CastingTime != "action" && oneLong == "":
			oneLong = s.ID
		}
	}
	var twoAction, twoBonus, twoOther string
	for _, s := range WizardSpellList() {
		switch {
		case s.Level == 2 && s.CastingTime == "action" && twoAction == "":
			twoAction = s.ID
		case s.Level == 2 && s.CastingTime == "bonus-action" && twoBonus == "":
			twoBonus = s.ID
		case s.Level == 2 && s.CastingTime == "action" && twoAction != "" && twoOther == "" && s.ID != twoAction:
			twoOther = s.ID
		}
	}
	for _, id := range []string{oneAction, oneBonus, oneReaction, oneLong, twoAction, twoBonus, twoOther} {
		if id == "" {
			t.Fatalf("the list lacks a sample spell: %v", []string{oneAction, oneBonus, oneReaction, oneLong, twoAction, twoBonus, twoOther})
		}
		if !slices.Contains(b.Book, id) {
			b.Book = append(b.Book, id)
		}
	}
	b.Prepared = slices.DeleteFunc(b.Prepared, func(id string) bool { return id == oneAction })
	if err := ChooseSpellMastery(&g.build, 18, oneAction, twoAction); err != nil || !slices.Equal(b.Mastery, []string{oneAction, twoAction}) {
		t.Fatalf("%v %v", err, b.Mastery)
	}
	if err := validateWizardSpellbook(18, "", b); err != nil {
		t.Errorf("saved: %v", err)
	}
	if err := ChooseSpellMastery(&g.build, 18, oneAction, twoOther); err == nil {
		t.Error("chose Spell Mastery twice")
	}
	h := wizardAt(t, 18)
	hb := h.build.Features.Spellbook
	for _, id := range []string{oneAction, oneBonus, oneReaction, oneLong, twoAction, twoBonus, twoOther} {
		if !slices.Contains(hb.Book, id) {
			hb.Book = append(hb.Book, id)
		}
	}
	hb.Prepared = slices.DeleteFunc(hb.Prepared, func(id string) bool { return slices.Contains([]string{oneAction, oneBonus, oneReaction, oneLong}, id) })
	for reason, c := range map[string][2]string{
		"a Bonus Action level 1":  {oneBonus, twoAction},
		"a Reaction level 1":      {oneReaction, twoAction},
		"a long ritual level 1":   {oneLong, twoAction},
		"a Bonus Action level 2":  {oneAction, twoBonus},
		"two level 1 spells":      {oneAction, oneAction},
		"the pair reversed":       {twoAction, oneAction},
		"a spell not in the book": {oneAction, "wall-of-force"},
		"a foreign list spell":    {oneAction, "phantasmal-force"},
	} {
		if err := ChooseSpellMastery(&h.build, 18, c[0], c[1]); err == nil || len(hb.Mastery) != 0 {
			t.Errorf("%s was accepted: %v", reason, err)
		}
	}
	// A prepared spell is outside the mastery pair: always prepared spells are outside the count.
	hb.Prepared = append(hb.Prepared, oneAction)
	if err := ChooseSpellMastery(&h.build, 18, oneAction, twoAction); err == nil {
		t.Error("chose a prepared spell")
	}
	hb.Prepared = slices.DeleteFunc(hb.Prepared, func(id string) bool { return id == oneAction })
	if err := ChooseSpellMastery(&wizardAt(t, 17).build, 17, oneAction, twoAction); err == nil {
		t.Error("level 17 chose Spell Mastery")
	}
	// Mastery spells are not prepared again.
	if err := PrepareSpells(&g.build, 18, append(slices.Clone(b.Prepared), oneAction)); err == nil {
		t.Error("prepared a Spell Mastery spell")
	}
}

func TestLongRestChoicesParseOnlyTheirCanonicalSpelling(t *testing.T) {
	ok := map[string]LongRestChoices{
		"":                                {},
		"resumed-2":                       {},
		"+prepare=a,b":                    {Prepare: []string{"a", "b"}},
		"resumed-1+prepare=a":             {Prepare: []string{"a"}},
		"+cantrip=light>mage-hand":        {Drop: "light", Add: "mage-hand"},
		"+prepare=a,b+cantrip=light>x":    {Prepare: []string{"a", "b"}, Drop: "light", Add: "x"},
		"resumed-3+prepare=a+cantrip=x>y": {Prepare: []string{"a"}, Drop: "x", Add: "y"},
	}
	for entry, want := range ok {
		base, got, valid := ParseLongRestChoices(entry)
		if !valid || !slices.Equal(got.Prepare, want.Prepare) || got.Drop != want.Drop || got.Add != want.Add || LongRestEntry(base, got) != entry {
			t.Errorf("%q: %q %+v %v", entry, base, got, valid)
		}
	}
	for _, entry := range []string{"stopped-after-4+prepare=a", "stopped-after-4+cantrip=a>b", "+prepare=", "+prepare=a,,b", "+cantrip=a", "+cantrip=>b", "+cantrip=a>", "+cantrip=a>b+prepare=c", "+prepare=a+prepare=b", "+other=a", "resumed-0+prepare=a", "+", "x+prepare=a"} {
		if _, _, valid := ParseLongRestChoices(entry); valid {
			t.Errorf("%q parsed", entry)
		}
	}
	// ParseLongRestEntry itself stays strict.
	if _, _, valid := ParseLongRestEntry("+prepare=a"); valid {
		t.Error("the plain parser read a Wizard choice")
	}
}

func TestWizardPreparesAndReplacesACantripAsALongRestFinishes(t *testing.T) {
	g := wizardAt(t, 1)
	b := g.build.Features.Spellbook
	// A level 1 Wizard prepares 4 of 6 spells and may swap all four.
	b.Book = spellsOf(&WizardSpellbook{}, 1, "", 6)
	b.Prepared = slices.Clone(b.Book[:4])
	swap := slices.Clone(b.Book[2:])
	cantrips := slices.Clone(b.Cantrips)
	newCantrip := ""
	for _, s := range WizardSpellList() {
		if s.Level == 0 && !slices.Contains(cantrips, s.ID) {
			newCantrip = s.ID
			break
		}
	}
	entry := LongRestEntry("", LongRestChoices{Prepare: swap, Drop: cantrips[0], Add: newCantrip})
	if reason := LongRestChoiceReason(&g.build, g.sheet(), entry); reason != "" {
		t.Fatalf("preview: %s", reason)
	}
	if !slices.Equal(b.Prepared, b.Book[:4]) || b.Cantrips[0] != cantrips[0] {
		t.Fatal("the preview changed the book")
	}
	r, err := longRest(t, g, entry, 100000)
	if err != nil || !slices.Equal(b.Prepared, swap) || b.Cantrips[0] != newCantrip || len(b.Cantrips) != 3 {
		t.Fatalf("%v prepared %v cantrips %v", err, b.Prepared, b.Cantrips)
	}
	if r.Recharge == nil || r.Recharge.Event != LongRestCompleted || !slices.Contains(r.SourceIDs, wizardSpellcastingSource) {
		t.Errorf("receipt %+v", r)
	}
	if err := validateWizardSpellbook(1, "", b); err != nil {
		t.Errorf("saved: %v", err)
	}

	// Each refusal refuses the whole rest and leaves the build alone.
	for reason, entry := range map[string]string{
		"a spell not in the book":    LongRestEntry("", LongRestChoices{Prepare: []string{b.Book[0], "wall-of-force"}}),
		"too many spells":            LongRestEntry("", LongRestChoices{Prepare: b.Book[:5]}),
		"a duplicate":                LongRestEntry("", LongRestChoices{Prepare: []string{b.Book[0], b.Book[0]}}),
		"a cantrip not on the list":  LongRestEntry("", LongRestChoices{Drop: b.Cantrips[0], Add: "phantasmal-force"}),
		"a cantrip already known":    LongRestEntry("", LongRestChoices{Drop: b.Cantrips[0], Add: b.Cantrips[1]}),
		"a cantrip not known":        LongRestEntry("", LongRestChoices{Drop: "fire-bolt", Add: b.Cantrips[1]}),
		"a leveled spell as cantrip": LongRestEntry("", LongRestChoices{Drop: b.Cantrips[0], Add: b.Book[0]}),
	} {
		h := wizardAt(t, 1)
		h.build.Features.Spellbook = b.clone()
		before := h.build.Features.Spellbook.clone()
		hd := h.build.HitDice
		if _, err := longRest(t, h, entry, 100000); err == nil {
			t.Errorf("%s was accepted", reason)
		}
		got := h.build.Features.Spellbook
		if !slices.Equal(got.Prepared, before.Prepared) || !slices.Equal(got.Cantrips, before.Cantrips) || h.build.HitDice != hd || h.build.Features.LastLongRest != nil {
			t.Errorf("%s changed the build", reason)
		}
		if LongRestChoiceReason(&h.build, h.sheet(), entry) == "" {
			t.Errorf("%s has no preview reason", reason)
		}
	}
	// A Short Rest swaps nothing: its entry parser refuses the Long Rest grammar.
	if _, err := shortRest(t, g, "+prepare="+b.Book[0]); err == nil {
		t.Error("a Short Rest changed prepared spells")
	}
	// A stopped rest gives a Short Rest's benefits and swaps nothing.
	if _, err := longRest(t, wizardAt(t, 1), "stopped-after-3+prepare="+b.Book[0], 100000); err == nil {
		t.Error("a stopped rest changed prepared spells")
	}
	// A Sorcerer, a Bard and no spellbook change nothing.
	s := sorcerer(t, 3, 10)
	if _, err := longRest(t, s, "+prepare=magic-missile", 100000); err == nil {
		t.Error("a Sorcerer prepared a spell")
	}
	// Plain rests still parse and run.
	if _, err := longRest(t, sorcerer(t, 3, 10), "resumed-1", 100000); err != nil {
		t.Errorf("a plain rest: %v", err)
	}
}

func TestLongRestPreparationAddsSpellsWhenTheTableGrows(t *testing.T) {
	g := wizardAt(t, 5)
	b := g.build.Features.Spellbook
	b.Prepared = slices.Clone(b.Book[:5])
	// The table gives 9 at level 5: add four more in one rest.
	next := slices.Clone(b.Book[:9])
	if _, err := longRest(t, g, LongRestEntry("", LongRestChoices{Prepare: next}), 100000); err != nil || len(b.Prepared) != 9 {
		t.Fatalf("%v %v", err, b.Prepared)
	}
	// A tenth is over the table's count, and a spell above the Wizard's slots is refused.
	h := wizardAt(t, 5)
	hb := h.build.Features.Spellbook
	four := spellsOf(hb, 4, "", 1)
	hb.Book = append(hb.Book, four...)
	if _, err := longRest(t, h, LongRestEntry("", LongRestChoices{Prepare: append(slices.Clone(hb.Book[:8]), four...)}), 100000); err == nil {
		t.Error("prepared a level 4 spell at Wizard 5")
	}
}

func barbarianCombination(t *testing.T) *ClassProvenance {
	t.Helper()
	p, err := PreviewBarbarianOrigin(barbarianOrigin(nil))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPrimalKnowledgeAddsOneDistinctClassSkillWithProvenance(t *testing.T) {
	p := barbarianCombination(t)
	// The soldier holds athletics and intimidation, and perception and survival from the class.
	next, err := PreviewPrimalKnowledgeSkill(p, 3, "nature")
	if err != nil {
		t.Fatal(err)
	}
	if got := next.Skills[len(next.Skills)-1]; got != (SkillProvenance{"nature", SkillFromClass, prefix + "barbarian/primal-knowledge"}) || len(next.Skills) != len(p.Skills)+1 {
		t.Fatalf("%+v", next.Skills)
	}
	// The preview changes nothing, and every earlier skill keeps its source.
	if len(p.Skills) != 8 || !slices.Equal(next.Skills[:8], p.Skills) || !slices.Equal(next.Proficiencies, p.Proficiencies) {
		t.Errorf("the preview changed the combination: %+v", p.Skills)
	}
	for _, level := range []int{3, 11, 20} {
		if _, err := PreviewPrimalKnowledgeSkill(p, level, "animal-handling"); err != nil {
			t.Errorf("level %d: %v", level, err)
		}
	}
	// Only one skill, once.
	if _, err := PreviewPrimalKnowledgeSkill(next, 3, "animal-handling"); err == nil {
		t.Error("a second Primal Knowledge skill")
	}
	for reason, c := range map[string]struct {
		level  int
		chosen string
	}{
		"level 2":                    {2, "nature"},
		"level 21":                   {21, "nature"},
		"an owned background skill":  {3, "athletics"},
		"an owned class skill":       {3, "perception"},
		"a skill outside the list":   {3, "stealth"},
		"an unknown skill":           {3, "cooking"},
		"no skill":                   {3, ""},
		"a Strength substitution id": {3, "strength"},
	} {
		if _, err := PreviewPrimalKnowledgeSkill(p, c.level, c.chosen); err == nil {
			t.Errorf("%s was accepted", reason)
		}
	}
	if _, err := PreviewPrimalKnowledgeSkill(nil, 3, "nature"); err == nil {
		t.Error("no combination")
	}
	fighter, err := PreviewClassOrigin(ClassOrigin{Class: "fighter", Species: "human", Background: "soldier", SpeciesSkill: "insight", ClassSkills: []string{"acrobatics", "history"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := PreviewPrimalKnowledgeSkill(fighter, 3, "nature"); err == nil {
		t.Error("a Fighter took Primal Knowledge")
	}
}

func TestMonkStartingEquipmentPackages(t *testing.T) {
	a, ok := StartingEquipmentFor("monk", EquipmentPackageA, "smiths-tools")
	if !ok || a.Gold != 11 || a.Summary() != "Spear, Dagger (5), Smith's Tools, Explorer's Pack, 11 GP" {
		t.Fatalf("%v %+v %s", ok, a, a.Summary())
	}
	want := []EquipmentGrant{grant("spear", "Spear", "weapon", 1), grant("dagger", "Dagger", "weapon", 5), grant("smiths-tools", "Smith's Tools", "misc", 1), grant("explorers-pack", "Explorer's Pack", "misc", 1)}
	if !slices.Equal(a.Items, want) {
		t.Errorf("items %+v", a.Items)
	}
	b, ok := StartingEquipmentFor("monk", EquipmentPackageB, "")
	if !ok || b.Gold != 50 || len(b.Items) != 0 {
		t.Fatalf("%v %+v", ok, b)
	}
	// Every tool option names a display name and builds a package.
	for _, tool := range monkTools {
		pack, ok := StartingEquipmentFor("monk", EquipmentPackageA, tool)
		if !ok || pack.Items[2].ID != tool || strings.Contains(pack.Items[2].Name, "-") {
			t.Errorf("%s: %v %+v", tool, ok, pack.Items)
		}
	}
	if pack, _ := StartingEquipmentFor("monk", EquipmentPackageA, "cooks-utensils"); pack.Items[2].Name != "Cook's Utensils" {
		t.Errorf("name %q", pack.Items[2].Name)
	}
	if pack, _ := StartingEquipmentFor("monk", EquipmentPackageA, "pan-flute"); pack.Items[2].Name != "Pan Flute" {
		t.Errorf("name %q", pack.Items[2].Name)
	}
	// The package never takes the wrong tool or a second package.
	for reason, c := range map[string][3]string{
		"a weapon as the tool":      {"monk", "a", "longsword"},
		"no tool in A":              {"monk", "a", ""},
		"a tool in B":               {"monk", "b", "lute"},
		"a Fighter's package D":     {"fighter", "d", ""},
		"a tool in a Fighter's A":   {"fighter", "a", "lute"},
		"A and B together":          {"monk", "ab", "lute"},
		"another class with a tool": {"barbarian", "a", "lute"},
		"a gaming set":              {"monk", "a", "dice-set"},
	} {
		if _, ok := StartingEquipmentFor(c[0], c[1], c[2]); ok {
			t.Errorf("%s was offered", reason)
		}
	}
	// A shared table cannot be changed through a package.
	a.Items[0].Quantity = 9
	if again, _ := StartingEquipmentFor("monk", EquipmentPackageA, "lute"); again.Items[0].Quantity != 1 {
		t.Error("package aliases the table")
	}
	if _, ok := StartingEquipmentPackage("monk", EquipmentPackageA); ok {
		t.Error("package A offered with no tool")
	}
	if pack, ok := StartingEquipmentPackage("monk", EquipmentPackageB); !ok || pack.Gold != 50 {
		t.Errorf("package B: %v %+v", ok, pack)
	}
}

func TestMonkCreationFixtureOffersItsProficientToolOnly(t *testing.T) {
	v := creationFixtureVitals("monk", 1)
	b := creationBuild("monk")
	b.CreationChoices.Tool = "lute"
	sheet, err := projectCreation(b, v)
	if err != nil {
		t.Fatal(err)
	}
	if len(sheet.CreationChoices) != 2 || sheet.CreationChoices[0].Tool != "lute" || !strings.Contains(sheet.CreationChoices[0].Label, "Lute") || sheet.CreationChoices[1].Tool != "" {
		t.Fatalf("%+v", sheet.CreationChoices)
	}
	receipt, err := ResolveCreationChoice(sheet, "monk", 1, ChooseStartingEquipment, "a")
	if err != nil || receipt.GoldPieces != 11 || len(receipt.Items) != 4 || receipt.Items[2].ID != "lute" || receipt.Items[3].Quantity != 1 {
		t.Fatalf("%v %+v", err, receipt)
	}
	receipt.Apply(b.CreationChoices)
	after, err := projectCreation(b, v)
	if err != nil || len(after.CreationChoices) != 0 {
		t.Fatalf("%v %+v", err, after.CreationChoices)
	}
	if _, err := ResolveCreationChoice(after, "monk", 1, ChooseStartingEquipment, "b"); err == nil {
		t.Error("took both packages")
	}
	// Package B is gold only and keeps the tool out.
	b = creationBuild("monk")
	b.CreationChoices.Tool = "lute"
	sheet, _ = projectCreation(b, v)
	if receipt, err := ResolveCreationChoice(sheet, "monk", 1, ChooseStartingEquipment, "b"); err != nil || receipt.GoldPieces != 50 || len(receipt.Items) != 0 {
		t.Errorf("%v %+v", err, receipt)
	}
	// A Monk that took package B keeps its tool proficiency.
	b = creationBuild("monk")
	b.CreationChoices.Tool, b.CreationChoices.EquipmentPackage = "lute", "b"
	if after, err := projectCreation(b, v); err != nil || len(after.CreationChoices) != 0 {
		t.Errorf("%v %+v", err, after)
	}
	// With no recorded tool, only package B is offered.
	none, err := projectCreation(creationBuild("monk"), v)
	if err != nil || len(none.CreationChoices) != 1 || none.CreationChoices[0].EntryID != "b" {
		t.Fatalf("%v %+v", err, none.CreationChoices)
	}
	if _, err := ResolveCreationChoice(none, "monk", 1, ChooseStartingEquipment, "a"); err == nil {
		t.Error("package A without a tool")
	}
	// A tool that is not a Monk option, or on another class, or a saved package A
	// with no tool, does not project.
	for name, edit := range map[string]func(*Build){
		"a weapon as the tool":    func(b *Build) { b.CreationChoices.Tool = "longsword" },
		"a Barbarian with a tool": func(b *Build) { b.Class, b.CreationChoices.Tool = "barbarian", "lute" },
		"package A with no tool":  func(b *Build) { b.CreationChoices.Tool, b.CreationChoices.EquipmentPackage = "", "a" },
	} {
		bad := creationBuild("monk")
		edit(&bad)
		vitals := v
		if bad.Class == "barbarian" {
			vitals = creationFixtureVitals("barbarian", 1)
		}
		if _, err := projectCreation(bad, vitals); err == nil {
			t.Errorf("%s projected", name)
		}
	}
}
