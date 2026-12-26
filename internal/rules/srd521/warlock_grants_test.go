package srd521

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

const testTome = "pact-of-the-tome:fire-bolt,guidance,light+detect-magic,alarm"

// instances lists a record's source instances in order, once each.
func instances(grants []WarlockGrant) []string {
	var out []string
	for _, g := range grants {
		if !slices.Contains(out, g.Instance) {
			out = append(out, g.Instance)
		}
	}
	return out
}

func hasGrant(grants []WarlockGrant, instance, kind, id string) bool {
	return slices.ContainsFunc(grants, func(g WarlockGrant) bool { return g.Instance == instance && g.Kind == kind && g.ID == id })
}

// #1738: creation and a later entry name their own grants. The class skills
// and proficiencies are the creation's; the background's stay its own.
func TestWarlockCreationAndLaterEntryGrants(t *testing.T) {
	grants, err := WarlockCreationGrants(ClassOrigin{Class: "warlock", Species: "human", Background: "sage", SpeciesSkill: "insight", ClassSkills: []string{"deception", "intimidation"}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range [][3]string{{GrantCreation, "skill", "deception"}, {GrantCreation, "skill", "intimidation"}, {GrantCreation, "hit-die", "d8"}, {SkillFromBackground, "skill", "arcana"}, {SkillFromSpecies, "skill", "insight"}} {
		if !hasGrant(grants, want[0], want[1], want[2]) {
			t.Errorf("no %v in %+v", want, grants)
		}
	}
	for _, g := range grants {
		if g.Instance == GrantCreation && g.Source != GrantCreation {
			t.Errorf("creation grant with source %q", g.Source)
		}
	}
	if !slices.ContainsFunc(grants, func(g WarlockGrant) bool { return g.Instance == GrantCreation && g.ID == "charisma" }) {
		t.Fatalf("no Charisma save from creation: %+v", grants)
	}
	// A class skill the background already gives, a skill off the list and
	// another class are refused.
	for _, bad := range []ClassOrigin{
		{Class: "warlock", Species: "human", Background: "sage", SpeciesSkill: "insight", ClassSkills: []string{"arcana", "deception"}},
		{Class: "warlock", Species: "human", Background: "sage", SpeciesSkill: "insight", ClassSkills: []string{"athletics", "deception"}},
		{Class: "barbarian", Species: "human", Background: "sage", SpeciesSkill: "insight", ClassSkills: []string{"athletics", "survival"}},
	} {
		if _, err := WarlockCreationGrants(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}

	entry, err := WarlockEntryGrants(map[string]int{"strength": 13, "charisma": 13}, "fighter")
	if err != nil || !hasGrant(entry, GrantLaterEntry, "proficiency", "light-armor") || !hasGrant(entry, GrantLaterEntry, "hit-die", "d8") {
		t.Fatalf("entry %+v %v", entry, err)
	}
	for _, g := range entry {
		if g.Kind == "proficiency" && g.ID != "light-armor" {
			t.Errorf("a later Warlock gains %s", g.ID)
		}
	}
	if _, err := WarlockEntryGrants(map[string]int{"strength": 13, "charisma": 12}, "fighter"); err == nil {
		t.Fatal("Charisma 12 entered")
	}
	if _, err := WarlockEntryGrants(map[string]int{"charisma": 13}, "warlock"); err == nil {
		t.Fatal("a Warlock entered the Warlock")
	}
}

// #1738: every grant of a Warlock 20 names one source instance: each of the
// twenty levels, the Pact Magic choices, each invocation, the Tome's book,
// the Blade's bond and the Fiend Patron.
func TestWarlockGrantRecordNamesEachSource(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 20, 16), []string{FeatureArmorOfShadows, "agonizing-blast:eldritch-blast", testTome, FeaturePactOfTheBlade}, EldritchBlastSpell, ChillTouchSpell, HoldPersonSpell)
	g.build.Features.Subclass = FiendPatron
	g.build.Features.PactWeapon = "longsword"
	g.build.Features.MysticArcanum = []string{CircleOfDeathSpell, FingerOfDeathSpell}
	g.sheet()
	grants := WarlockGrants(&g.build, 20)
	want := []string{}
	for l := 1; l <= 20; l++ {
		want = append(want, fmt.Sprintf("level-%d", l))
	}
	want = append(want, GrantPactMagic, "invocation/armor-of-shadows", "invocation/agonizing-blast:eldritch-blast", "invocation/"+testTome, "invocation/pact-of-the-blade", GrantFiendPatron)
	if got := instances(grants); !slices.Equal(got, want) {
		t.Fatalf("instances %v", got)
	}
	for _, c := range [][3]string{
		{"level-1", "feature", FeaturePactMagic}, {"level-1", "capacity", "invocations-1"}, {"level-2", "capacity", "invocations-3"}, {"level-9", "feature", "contact-patron"},
		{"level-11", "spell", CircleOfDeathSpell}, {"level-13", "spell", FingerOfDeathSpell}, {"level-20", "feature", "eldritch-master"},
		{GrantPactMagic, "cantrip", EldritchBlastSpell}, {GrantPactMagic, "spell", HoldPersonSpell},
		{"invocation/armor-of-shadows", "spell", MageArmorSpell}, {"invocation/agonizing-blast:eldritch-blast", "cantrip-rider", EldritchBlastSpell},
		{"invocation/" + testTome, "cantrip", "fire-bolt"}, {"invocation/" + testTome, "spell", "alarm"}, {"invocation/" + testTome, "focus", BookOfShadows},
		{"invocation/pact-of-the-blade", "proficiency", "longsword"}, {"invocation/pact-of-the-blade", "focus", "longsword"},
		{GrantFiendPatron, "feature", FeatureDarkOnesBlessing}, {GrantFiendPatron, "spell", "fireball"}, {GrantFiendPatron, "spell", "insect-plague"}, {GrantFiendPatron, "feature", "hurl-through-hell"},
	} {
		if !hasGrant(grants, c[0], c[1], c[2]) {
			t.Errorf("no %v", c)
		}
	}
	// A Warlock 3 has only its first three levels and the first Fiend Spells.
	low := resourceBuild(t, "warlock", 3, 16)
	low.build.Features.Subclass = FiendPatron
	grants = WarlockGrants(&low.build, 3)
	if hasGrant(grants, "level-4", "feature", "ability-score-improvement") || hasGrant(grants, GrantFiendPatron, "spell", "fireball") || !hasGrant(grants, GrantFiendPatron, "spell", "suggestion") {
		t.Fatalf("Warlock 3 grants %+v", grants)
	}
	if WarlockGrants(&resourceBuild(t, "wizard", 3, 16).build, 3) != nil {
		t.Fatal("a Wizard has Warlock grants")
	}
}

// #1738, #1486: replacing one invocation removes exactly its grants; every
// other source keeps its own. A level allows one replacement of each kind.
func TestWarlockChoiceRemovesOnlyItsSource(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), []string{FeatureArmorOfShadows, testTome, "agonizing-blast:eldritch-blast"}, EldritchBlastSpell, ChillTouchSpell, HoldPersonSpell)
	g.build.Features.Subclass = FiendPatron
	before := WarlockGrants(&g.build, 5)
	next, choice, err := ApplyWarlockChoice(&g.build, 5, "replace-invocation/"+testTome+"/"+FeaturePactOfTheBlade)
	if err != nil {
		t.Fatal(err)
	}
	after := WarlockGrants(next, 5)
	kept := WithoutWarlockSource(before, "invocation/"+testTome)
	if !slices.Equal(WithoutWarlockSource(after, "invocation/pact-of-the-blade"), kept) {
		t.Fatalf("other sources changed:\n%+v\n%+v", after, kept)
	}
	if len(choice.Removed) != 7 || len(choice.Added) != 1 || choice.Added[0].ID != FeaturePactOfTheBlade || next.Features.InvocationReplacedAt != 5 {
		t.Fatalf("choice %+v", choice)
	}
	// The original build is unchanged.
	if !slices.Contains(g.build.Features.Invocations, testTome) || g.build.Features.InvocationReplacedAt != 0 {
		t.Fatal("the choice changed its input")
	}
	// The same level allows no second replacement; the next level does.
	if _, _, err := ApplyWarlockChoice(next, 5, "replace-invocation/"+FeatureArmorOfShadows+"/"+testTome); err == nil {
		t.Fatal("two replacements at level 5")
	}
	if _, _, err := ApplyWarlockChoice(next, 6, "replace-invocation/"+FeatureArmorOfShadows+"/"+testTome); err != nil {
		t.Fatal(err)
	}
	for _, entry := range []string{
		"invocation/" + FeatureArmorOfShadows,                                   // over the count
		"replace-invocation/lessons-of-the-first-ones/" + FeaturePactOfTheBlade, // not held
		"replace-invocation/" + FeatureArmorOfShadows + "/" + FeatureArmorOfShadows,
		"replace-invocation/" + FeatureArmorOfShadows + "/lessons-of-the-first-ones",               // not played
		"replace-invocation/" + FeatureArmorOfShadows + "/pact-of-the-tome:fire-bolt+detect-magic", // two cantrips short
		"invocation", "replace-invocation/" + FeatureArmorOfShadows, "learn/armor-of-shadows",
	} {
		if _, _, err := ApplyWarlockChoice(&g.build, 5, entry); err == nil {
			t.Errorf("%s accepted", entry)
		}
	}
	// Agonizing Blast repeats with another cantrip; Armor of Shadows doesn't.
	g.build.Features.Invocations = []string{"agonizing-blast:eldritch-blast"}
	if _, _, err := ApplyWarlockChoice(&g.build, 5, "invocation/agonizing-blast:chill-touch"); err != nil {
		t.Fatal(err)
	}
	g.build.Features.Invocations = []string{FeatureArmorOfShadows}
	if _, _, err := ApplyWarlockChoice(&g.build, 5, "invocation/armor-of-shadows"); err == nil {
		t.Fatal("Armor of Shadows twice")
	}
	// Agonizing Blast's cantrip is its dependency: replacing that cantrip is
	// refused while the invocation names it.
	g.build.Features.Invocations = []string{"agonizing-blast:chill-touch"}
	if _, _, err := ApplyWarlockChoice(&g.build, 5, "replace-cantrip/chill-touch/poison-spray"); err == nil {
		t.Fatal("replaced Agonizing Blast's cantrip")
	}
}

// #1488: cantrips and prepared spells fill the table's counts, one of each is
// replaced per Warlock level, and another source's spell is never replaced
// or prepared twice.
func TestWarlockPreparationChoices(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 4, 16), []string{testTome}, EldritchBlastSpell, ChillTouchSpell, HoldPersonSpell, CharmPersonSpell, InvisibilitySpell)
	g.sheet()
	// Level 4 has a third cantrip and a fifth prepared spell.
	next, choice, err := ApplyWarlockChoice(&g.build, 4, "cantrip/"+PoisonSpraySpell)
	if err != nil || !slices.Contains(next.Casting.SpellCohort.Spells, PoisonSpraySpell) || len(choice.Added) != 1 || choice.Added[0].Instance != GrantPactMagic {
		t.Fatalf("third cantrip: %+v %v", choice, err)
	}
	if _, _, err := ApplyWarlockChoice(next, 4, "cantrip/"+PrestidigitationSpell); err == nil {
		t.Fatal("a fourth cantrip at level 4")
	}
	for _, entry := range []string{
		"spell/" + DetectMagicID,   // in the Book of Shadows
		"spell/" + HoldPersonSpell, // already prepared
		"spell/" + VampiricTouchSpell,
		"replace-spell/" + CharmPersonSpell + "/" + DetectMagicID,
		"replace-spell/" + CharmPersonSpell + "/" + VampiricTouchSpell, // level 3, slots of level 2
		"replace-spell/" + DetectMagicID + "/" + MistyStepSpell,        // the book's, not a class spell
		"replace-spell/alarm/" + MistyStepSpell,
		"replace-cantrip/fire-bolt/" + PoisonSpraySpell,
		"replace-spell/" + EldritchBlastSpell + "/" + MistyStepSpell,
		"replace-cantrip/" + ChillTouchSpell + "/" + MistyStepSpell,
	} {
		if _, _, err := ApplyWarlockChoice(&g.build, 4, entry); err == nil {
			t.Errorf("%s accepted", entry)
		}
	}
	next, choice, err = ApplyWarlockChoice(&g.build, 4, "replace-spell/"+CharmPersonSpell+"/"+MistyStepSpell)
	if err != nil || next.Features.SpellReplacedAt != 4 || len(choice.Removed) != 1 || choice.Removed[0].ID != CharmPersonSpell || len(choice.Added) != 1 {
		t.Fatalf("replace %+v %v", choice, err)
	}
	if _, _, err := ApplyWarlockChoice(next, 4, "replace-spell/"+MistyStepSpell+"/"+CharmPersonSpell); err == nil {
		t.Fatal("two spell replacements at level 4")
	}
	if next, _, err = ApplyWarlockChoice(next, 4, "replace-cantrip/"+ChillTouchSpell+"/"+PoisonSpraySpell); err != nil || next.Features.CantripReplacedAt != 4 {
		t.Fatalf("cantrip replacement %v", err)
	}
	// Without the cast entitlement there is no spell to choose.
	plain := resourceBuild(t, "warlock", 4, 16)
	if _, _, err := ApplyWarlockChoice(&plain.build, 4, "cantrip/"+PoisonSpraySpell); err == nil {
		t.Fatal("a cantrip without the entitlement")
	}
	// A replacement level above the Warlock's is unreadable.
	plain.build.Features.SpellReplacedAt = 5
	if _, err := plain.project(); err == nil {
		t.Fatal("replaced at level 5 by a Warlock 4")
	}
}

// #1538: the Book of Shadows holds three cantrips and two level 1 Rituals of
// any class list, none already prepared; they are prepared outside the
// counts and cast as Warlock spells.
func TestPactOfTheTome(t *testing.T) {
	for _, bad := range []string{
		"pact-of-the-tome:fire-bolt,guidance,light,mending+detect-magic,alarm", // four cantrips
		"pact-of-the-tome:fire-bolt,guidance,light+detect-magic,gentle-repose", // level 2 Ritual
		"pact-of-the-tome:fire-bolt,guidance,light+detect-magic,magic-missile", // not a Ritual
		"pact-of-the-tome:fire-bolt,guidance,fire-bolt+detect-magic,alarm",     // repeated
		"pact-of-the-tome:eldritch-blast,guidance,light+detect-magic,alarm",    // already prepared
		"pact-of-the-tome",
	} {
		g := warlockCaster(resourceBuild(t, "warlock", 1, 16), []string{bad}, EldritchBlastSpell, ChillTouchSpell)
		if _, err := g.project(); err == nil {
			t.Errorf("%s held", bad)
		}
	}
	// A spell the book holds can't also be a class spell.
	g := warlockCaster(resourceBuild(t, "warlock", 1, 16), []string{testTome}, EldritchBlastSpell, ChillTouchSpell, DetectMagicID)
	if _, err := g.project(); err == nil {
		t.Fatal("Detect Magic prepared beside the book's")
	}
	g.build.Casting.SpellCohort.Spells = []string{EldritchBlastSpell, ChillTouchSpell, CharmPersonSpell}
	sheet := g.sheet()
	if !HasFeature(sheet, FeaturePactOfTheTome) {
		t.Fatal("no Pact of the Tome row")
	}
	for _, id := range []string{FireBoltSpell, GuidanceSpell, DetectMagicID, AlarmSpell} {
		if s := spellNamed(sheet, id); s == nil || !s.Prepared {
			t.Fatalf("%s not prepared: %+v", id, s)
		}
	}
	b := g.fresh()
	if r, err := BeginCohortCast(&b, sheet, DetectMagicID+":"+CohortRitual, 0, "cast-1", 100); err != nil || b.Features.PactSlotsSpent != 0 {
		t.Fatalf("Detect Magic as a Ritual: %+v %v", r, err)
	}
	b = g.fresh()
	if _, err := BeginCohortCast(&b, sheet, DetectMagicID, 1, "cast-2", 100); err != nil || b.Features.PactSlotsSpent != 1 {
		t.Fatalf("Detect Magic with a Pact Magic slot: %v", err)
	}
}

// #1498: the Fiend Spells are always prepared from their levels, outside the
// Prepared Spells count, and the cohort ones cast with Pact Magic slots.
func TestFiendSpells(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 5, 16), nil, EldritchBlastSpell, CharmPersonSpell, HoldPersonSpell, InvisibilitySpell, MistyStepSpell, FlySpell, VampiricTouchSpell)
	g.build.Features.Subclass = FiendPatron
	sheet := g.sheet()
	for _, id := range []string{BurningHandsSpell, ScorchingRaySpell, FireballSpell, StinkingCloudSpell} {
		if s := spellNamed(sheet, id); s == nil || !s.Prepared || !slices.Equal(s.SlotLevels, []int{3}) {
			t.Fatalf("%s: %+v", id, s)
		}
	}
	if spellNamed(sheet, InsectPlagueSpell) != nil || !HasFeature(sheet, FeatureFiendSpells) {
		t.Fatal("Insect Plague before level 9")
	}
	b := g.fresh()
	if r, err := BeginCohortCast(&b, sheet, FireballSpell, 3, "cast-1", 100); err != nil || r.SlotLevel != 3 || b.Features.PactSlotsSpent != 1 {
		t.Fatalf("Fireball %+v %v", r, err)
	}
	// Without the subclass none of them is prepared.
	g.build.Features.Subclass = ""
	if spellNamed(g.sheet(), FireballSpell) != nil {
		t.Fatal("Fireball without the Fiend Patron")
	}
}

// #1530, #1532: the bond conjures a Simple or Martial Melee weapon; with it
// the Warlock is proficient and uses Charisma when that is higher. A new bond
// replaces the old one and the bond can be dismissed.
func TestPactOfTheBladeBond(t *testing.T) {
	g := resourceBuild(t, "warlock", 3, 18)
	g.build.Features.Invocations = []string{FeaturePactOfTheBlade}
	for _, bad := range []string{"longbow", "unknown", ""} {
		if PactBladeReason(&g.build, bad) == "" {
			t.Errorf("%q conjured", bad)
		}
	}
	if PactBladeReason(&g.build, PactBladeEnd) == "" {
		t.Fatal("dismissed with no bond")
	}
	b := g.fresh()
	r, err := BondPactWeapon(&b, "longsword", nil, "")
	if err != nil || r.Weapon != "longsword" || r.Ended != "" || b.Features.PactWeapon != "longsword" {
		t.Fatalf("bond %+v %v", r, err)
	}
	g.build = b
	sheet := g.sheet()
	w, _ := LookupWeapon("longsword")
	plain, _ := WeaponModifier(sheet, w)
	pact, err := PactWeaponModifier(sheet, w)
	// Strength 16 (+3) without martial proficiency; Charisma 18 (+4) plus +2.
	if err != nil || plain.Value != 3 || pact.Value != 6 {
		t.Fatalf("modifiers %d %d %v", plain.Value, pact.Value, err)
	}
	attack, err := ResolveWeaponAttack(sheet, w, 10, IncomingAttack{PactWeapon: true}, &attackDice{values: []int{9, 3}})
	if err != nil || attack.Total != 16 || !strings.Contains(fmt.Sprint(attack.Modifier), "Pact of the Blade") {
		t.Fatalf("attack %+v %v", attack, err)
	}
	// A greatsword bond ends the longsword's.
	r, err = BondPactWeapon(&b, "greatsword", nil, "")
	if err != nil || r.Ended != "longsword" || b.Features.PactWeapon != "greatsword" {
		t.Fatalf("rebond %+v %v", r, err)
	}
	r, err = BondPactWeapon(&b, PactBladeEnd, nil, "")
	if err != nil || r.Ended != "greatsword" || r.Weapon != "" || b.Features.PactWeapon != "" {
		t.Fatalf("dismiss %+v %v", r, err)
	}
	// A bond with a magic weapon keeps the weapon when it ends.
	carried := uuid.New()
	entry := PactTouchEntry(carried)
	if id, ok := PactTouched(entry); !ok || id != carried {
		t.Fatalf("%q names %v", entry, id)
	}
	for _, bad := range []string{"magic/", "magic/longsword", "magic/" + uuid.Nil.String(), strings.ToUpper(entry), carried.String()} {
		if _, ok := PactTouched(bad); ok || PactBladeReason(&g.build, bad) == "" {
			t.Errorf("%q names a carried weapon", bad)
		}
	}
	magic := []byte(`{"srd521_item":"` + itemIdentityPrefix + `weapon-1-2-or-3/variant/plus-1","srd521_base":"` + itemIdentityPrefix + `longsword/variant/standard"}`)
	for _, plain := range []string{`{"srd521_id":"longsword"}`, `{}`, `{"srd521_item":"` + itemIdentityPrefix + `ring-of-protection/variant/standard"}`} {
		if _, err := BondPactWeapon(&b, entry, []byte(plain), "Sword"); err == nil || b.Features.PactWeapon != "" {
			t.Errorf("bonded with %s", plain)
		}
	}
	r, err = BondPactWeapon(&b, entry, magic, "Dawn")
	if err != nil || r.Weapon != "longsword" || r.Item != "Dawn" || !b.Features.PactMagic || !strings.Contains(r.Narrative(), "You touch your Dawn and bond with it.") {
		t.Fatalf("magic bond %+v %v", r, err)
	}
	r, err = BondPactWeapon(&b, "greatsword", nil, "")
	if err != nil || !r.Kept || b.Features.PactMagic || !strings.Contains(r.Narrative(), "you keep the weapon") {
		t.Fatalf("rebond from magic %+v %v", r, err)
	}
	// A pact weapon without the invocation is unreadable.
	g.build.Features.Invocations, g.build.Features.PactWeapon = nil, "longsword"
	if _, err := g.project(); err == nil {
		t.Fatal("a pact weapon without Pact of the Blade")
	}
	if PactBladeReason(&g.build, "longsword") == "" {
		t.Fatal("bonded without the invocation")
	}
}

// #1486, #1488: the menu lists what the Warlock may add now.
func TestWarlockOpenChoices(t *testing.T) {
	g := warlockCaster(resourceBuild(t, "warlock", 3, 16), []string{FeatureArmorOfShadows}, EldritchBlastSpell, CharmPersonSpell)
	sheet := g.sheet()
	var entries []string
	for _, c := range sheet.CreationChoices {
		if c.Kind != ChooseWarlock {
			t.Fatalf("choice %+v", c)
		}
		entries = append(entries, c.EntryID)
	}
	for _, want := range []string{"invocation/pact-of-the-blade", "invocation/agonizing-blast:eldritch-blast", "cantrip/chill-touch", "spell/hold-person"} {
		if !slices.Contains(entries, want) {
			t.Errorf("no %s in %v", want, entries)
		}
	}
	for _, not := range []string{"invocation/armor-of-shadows", "spell/charm-person", "spell/fly", "cantrip/eldritch-blast"} {
		if slices.Contains(entries, not) {
			t.Errorf("%s offered", not)
		}
	}
	// A full Warlock 1 has nothing open.
	full := warlockCaster(resourceBuild(t, "warlock", 1, 16), []string{FeatureArmorOfShadows}, EldritchBlastSpell, ChillTouchSpell, CharmPersonSpell, DetectMagicID)
	if c := full.sheet().CreationChoices; len(c) != 0 {
		t.Fatalf("open %+v", c)
	}
}

func TestMysticArcanumSourceChoicePreservesSpentTier(t *testing.T) {
	b := warlockCaster(resourceBuild(t, "warlock", 16, 16), nil, CharmPersonSpell).fresh()
	var err error
	for _, id := range []string{CircleOfDeathSpell, FingerOfDeathSpell, PowerWordStunSpell} {
		next, choice, e := ApplyWarlockChoice(&b, 16, "arcanum/"+id)
		if e != nil || len(choice.Added) != 1 {
			t.Fatalf("choice %v %v", choice, e)
		}
		b = *next
	}
	if _, _, err = ApplyWarlockChoice(&b, 16, "arcanum/"+PowerWordKillSpell); err == nil {
		t.Fatal("level 9 granted at own 16")
	}
	b.Features.ArcanumSixSpent = 1
	next, receipt, err := ApplyWarlockChoice(&b, 16, "replace-arcanum/"+CircleOfDeathSpell+"/"+TrueSeeingSpell)
	if err != nil || next.Features.ArcanumSixSpent != 1 || next.Features.ArcanumReplacedAt != 16 || len(receipt.Removed) != 1 || receipt.Removed[0].Instance != "level-11" || receipt.Added[0].Instance != "level-11" {
		t.Fatalf("source taken or refreshed: %+v %v", receipt, err)
	}
	if _, _, err = ApplyWarlockChoice(next, 16, "replace-arcanum/"+TrueSeeingSpell+"/"+CircleOfDeathSpell); err == nil {
		t.Fatal("second replacement same level")
	}
	if _, _, err = ApplyWarlockChoice(next, 17, "replace-arcanum/"+TrueSeeingSpell+"/"+CircleOfDeathSpell); err != nil {
		t.Fatal("earned next level didn't permit one replacement", err)
	}
}
