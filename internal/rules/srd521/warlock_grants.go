package srd521

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// Warlock source grants and choices (SRD 5.2.1 PDF pp. 24-25, 71-76 and 83;
// adapted, see Attribution). Every grant of a Warlock names the one
// source instance that gave it: creation, a later entry, a Warlock level, the
// Pact Magic choices, an Eldritch Invocation, the Pact of the Tome's book, the
// Pact of the Blade's bond or the Fiend Patron. The record is derived from the
// saved choices, each saved under its own source, so removing one source's
// choice removes exactly that source's grants. Nothing here adds class
// creation, production multiclass entry or other production eligibility.

// Grant sources: the kind of source instance a WarlockGrant names.
const (
	GrantCreation    = "creation"
	GrantLaterEntry  = "later-entry"
	GrantLevel       = "warlock-level"
	GrantPactMagic   = "pact-magic"
	GrantInvocation  = "invocation"
	GrantFiendPatron = "fiend-patron"

	// ChooseWarlock is the Warlock's choice action. Its entry is one of
	//
	//	invocation/<invocation>
	//	replace-invocation/<old>/<new>
	//	cantrip/<spell>       replace-cantrip/<old>/<new>
	//	spell/<spell>         replace-spell/<old>/<new>
	ChooseWarlock = "warlock-choice"

	FeaturePactOfTheTome = "pact-of-the-tome"
	FeatureFiendSpells   = "fiend-spells"
	// BookOfShadows is the Pact of the Tome's book and Spellcasting Focus.
	BookOfShadows = "book-of-shadows"

	pactOfTheTomeSource = prefix + "warlock/invocations/pact-of-the-tome"
	fiendSpellsSource   = prefix + "warlock/fiend-patron/fiend-spells"

	// Tome choices: three cantrips and two level 1 Ritual spells.
	tomeCantrips = 3
	tomeRituals  = 2
)

// WarlockGrant is one thing the Warlock has and the one source instance that
// granted it. Instance is unique per source: "creation", "later-entry",
// "level-5", "pact-magic", "invocation/agonizing-blast:chill-touch",
// "fiend-patron". Kind says what is granted: a feature, proficiency, skill,
// capacity, cantrip, spell, focus or bond.
type WarlockGrant struct {
	Source   string `json:"source"`
	Instance string `json:"instance"`
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	SourceID string `json:"source_id"`
}

// WarlockChoice is what one confirmed Warlock choice changed: the grants it
// added and the grants of the source it removed. Nothing else changes.
type WarlockChoice struct {
	Entry   string         `json:"entry"`
	Added   []WarlockGrant `json:"added"`
	Removed []WarlockGrant `json:"removed,omitempty"`
}

// warlockLevelFeatures are the Warlock table's features by level (PDF p. 71).
var warlockLevelFeatures = map[int][]string{
	1: {FeatureEldritchInvocations, FeaturePactMagic}, 2: {FeatureMagicalCunning}, 3: {"warlock-subclass"},
	4: {"ability-score-improvement"}, 6: {"subclass-feature"}, 8: {"ability-score-improvement"}, 9: {"contact-patron"},
	10: {"subclass-feature"}, 11: {FeatureMysticArcanum}, 12: {"ability-score-improvement"}, 13: {FeatureMysticArcanum},
	14: {"subclass-feature"}, 15: {FeatureMysticArcanum}, 16: {"ability-score-improvement"}, 17: {FeatureMysticArcanum},
	19: {"epic-boon"}, 20: {"eldritch-master"},
}

// fiendSpells are the Fiend Spells by Warlock level (PDF p. 75): always
// prepared from that level, apart from the Prepared Spells count.
var fiendSpells = []struct {
	level  int
	spells []string
}{
	{3, []string{"burning-hands", "command", "scorching-ray", "suggestion"}},
	{5, []string{"fireball", "stinking-cloud"}},
	{7, []string{"fire-shield", "wall-of-fire"}},
	{9, []string{"geas", "insect-plague"}},
}

// FiendSpells are the Fiend Patron's always prepared spells at a Warlock
// level.
func FiendSpells(level int) []string {
	var out []string
	for _, row := range fiendSpells {
		if level >= row.level {
			out = append(out, row.spells...)
		}
	}
	return out
}

//go:embed testdata/tome_spells.json
var tomeSpellsJSON []byte

// tomeSpells are the cantrips and level 1 Ritual spells of every class list a
// Book of Shadows may hold, from the pinned spell records.
var tomeSpells = sync.OnceValues(func() (map[string]string, error) {
	var lists struct{ Cantrips, Rituals []initiateSpell }
	if err := json.Unmarshal(tomeSpellsJSON, &lists); err != nil {
		return nil, fmt.Errorf("decode Pact of the Tome lists: %w", err)
	}
	if len(lists.Cantrips) != 27 || len(lists.Rituals) != 11 {
		return nil, fmt.Errorf("Pact of the Tome lists have %d cantrips and %d rituals", len(lists.Cantrips), len(lists.Rituals))
	}
	out := map[string]string{}
	for _, s := range lists.Cantrips {
		out[s.ID] = "cantrip"
	}
	for _, s := range lists.Rituals {
		out[s.ID] = "ritual"
	}
	return out, nil
})

// TomeSpellKind is "cantrip" or "ritual" for a spell a Book of Shadows may
// hold, or "".
func TomeSpellKind(id string) string {
	kinds, err := tomeSpells()
	if err != nil {
		return ""
	}
	return kinds[id]
}

// TomeChoice is the Book of Shadows a Pact of the Tome entry names:
// "pact-of-the-tome:<c1>,<c2>,<c3>+<r1>,<r2>".
type TomeChoice struct {
	Cantrips, Rituals []string
}

// parseTome reads a Pact of the Tome entry; ok is false for another entry.
func parseTome(invocation string) (TomeChoice, bool) {
	id, rest, _ := strings.Cut(invocation, ":")
	if id != FeaturePactOfTheTome {
		return TomeChoice{}, false
	}
	cantrips, rituals, _ := strings.Cut(rest, "+")
	return TomeChoice{strings.Split(cantrips, ","), strings.Split(rituals, ",")}, true
}

// tomeReason names why a Book of Shadows is invalid, or "": three distinct
// cantrips and two distinct level 1 Rituals from any class list, none of them
// already prepared.
func tomeReason(b *Build, t TomeChoice) string {
	if len(t.Cantrips) != tomeCantrips || len(t.Rituals) != tomeRituals {
		return "Pact of the Tome: choose three cantrips and two level 1 Ritual spells."
	}
	all := append(slices.Clone(t.Cantrips), t.Rituals...)
	for i, id := range all {
		want := "cantrip"
		if i >= tomeCantrips {
			want = "ritual"
		}
		if TomeSpellKind(id) != want {
			return fmt.Sprintf("Pact of the Tome: %q is not a %s of any class's list.", id, map[string]string{"cantrip": "cantrip", "ritual": "level 1 Ritual spell"}[want])
		}
		if slices.Contains(all[:i], id) {
			return fmt.Sprintf("Pact of the Tome: %q chosen twice.", id)
		}
		if b.Casting != nil && b.Casting.SpellCohort != nil && slices.Contains(b.Casting.SpellCohort.Spells, id) {
			return fmt.Sprintf("Pact of the Tome: %q is already prepared.", id)
		}
	}
	return ""
}

// warlockTome is the saved Book of Shadows, if the Warlock has one in hand: a
// book that disappeared when its Warlock died prepares nothing and is no focus
// until another is conjured (#1537).
func warlockTome(b *Build) (TomeChoice, bool) {
	if b == nil || b.Features == nil || b.Class != "warlock" || b.Features.BookGone != 0 {
		return TomeChoice{}, false
	}
	for _, invocation := range b.Features.Invocations {
		if t, ok := parseTome(invocation); ok {
			return t, true
		}
	}
	return TomeChoice{}, false
}

// warlockAlwaysPrepared are the Warlock's prepared spells outside its
// Prepared Spells count: the Book of Shadows' spells and the Fiend Spells.
func warlockAlwaysPrepared(b *Build, level int) []string {
	var out []string
	if isWarlockCaster(b) && level >= ContactPatronLevel {
		out = append(out, ContactOtherPlaneSpell)
	}
	if t, ok := warlockTome(b); ok {
		out = append(append(out, t.Cantrips...), t.Rituals...)
	}
	if b != nil && b.Features != nil && b.Features.Subclass == FiendPatron {
		out = append(out, FiendSpells(level)...)
	}
	return out
}

// warlockHasPrepared reports a spell the Warlock has prepared from any source.
func warlockHasPrepared(b *Build, level int, id string) bool {
	return slices.Contains(b.Casting.SpellCohort.Spells, id) || slices.Contains(warlockAlwaysPrepared(b, level), id)
}

// invocationRequires is the invocation each one needs the Warlock to hold.
var invocationRequires = map[string]string{
	"thirsting-blade": FeaturePactOfTheBlade, "eldritch-smite": FeaturePactOfTheBlade, "lifedrinker": FeaturePactOfTheBlade,
	"devouring-blade": "thirsting-blade", "gift-of-the-protectors": FeaturePactOfTheTome, "investment-of-the-chain-master": "pact-of-the-chain",
}

// repeatableInvocations may be taken again with a different cantrip.
var repeatableInvocations = []string{FeatureAgonizingBlast, "eldritch-spear", "repelling-blast", FeatureLessons}

// invocationID is the invocation an entry names, without its choice.
func invocationID(invocation string) string {
	id, _, _ := strings.Cut(invocation, ":")
	return id
}

// WarlockGrants is the Warlock's grant record: each grant with the source
// instance that gave it, in the order the sources were gained. It is empty
// for another build.
func WarlockGrants(b *Build, level int) []WarlockGrant {
	if b == nil || b.Features == nil || b.Class != "warlock" {
		return nil
	}
	f := b.Features
	var out []WarlockGrant
	add := func(source, instance, kind, id, sourceID string) {
		out = append(out, WarlockGrant{source, instance, kind, id, sourceID})
	}
	for l := 1; l <= level; l++ {
		instance := fmt.Sprintf("level-%d", l)
		levelSource := prefix + "character/level/warlock/" + fmt.Sprint(l)
		for _, feature := range warlockLevelFeatures[l] {
			add(GrantLevel, instance, "feature", feature, levelSource)
		}
		for _, column := range []struct {
			id  string
			col [20]int
		}{{"invocations", warlockInvocations}, {"cantrips", warlockCantrips}, {"prepared-spells", warlockPrepared}, {"pact-slots", warlockSlots}, {"pact-slot-level", warlockSlotLevel}} {
			if l == 1 || column.col[l-1] != column.col[l-2] {
				add(GrantLevel, instance, "capacity", fmt.Sprintf("%s-%d", column.id, column.col[l-1]), levelSource)
			}
		}
		if l == ContactPatronLevel && isWarlockCaster(b) {
			add(GrantLevel, instance, "spell", ContactOtherPlaneSpell, ContactPatronSource)
		}
		// Each Mystic Arcanum spell belongs to the level that gave it.
		if i := (l - MysticArcanumLevel) / 2; l >= MysticArcanumLevel && l%2 == 1 && i < len(f.MysticArcanum) {
			add(GrantLevel, instance, "spell", f.MysticArcanum[i], mysticArcanumSource)
		}
	}
	if b.Casting != nil && b.Casting.SpellCohort != nil {
		for _, id := range b.Casting.SpellCohort.Spells {
			kind := "spell"
			if listed, ok := WarlockListSpell(id); ok && listed.Level == 0 {
				kind = "cantrip"
			}
			add(GrantPactMagic, GrantPactMagic, kind, id, pactMagicSource)
		}
	}
	for _, invocation := range f.Invocations {
		instance := GrantInvocation + "/" + invocation
		id, choice, _ := strings.Cut(invocation, ":")
		source := prefix + "warlock/invocations/" + id
		add(GrantInvocation, instance, "invocation", id, source)
		switch id {
		case FeatureAgonizingBlast:
			add(GrantInvocation, instance, "cantrip-rider", choice, source)
		case FeaturePactOfTheChain:
			add(GrantInvocation, instance, "spell", FindFamiliarSpell, PactOfTheChainSource)
		case FeatureDistantRealms:
			add(GrantInvocation, instance, "spell", ArcaneEyeSpell, DistantRealmsSource)
		case FeatureMyriadForms:
			add(GrantInvocation, instance, "spell", AlterSelfSpell, MyriadFormsSource)
		case FeatureMistyVisions:
			add(GrantInvocation, instance, "spell", SilentImageSpell, MistyVisionsSource)
		case FeatureMaskOfManyFaces:
			add(GrantInvocation, instance, "spell", DisguiseSelfSpell, MaskOfManyFacesSource)
		case FeatureArmorOfShadows:
			add(GrantInvocation, instance, "spell", MageArmorSpell, source)
		case FeatureLessons:
			feat, proficiencies := lessonFeat(invocation)
			add(GrantInvocation, instance, "feat", feat, source)
			for _, p := range proficiencies {
				add(GrantInvocation, instance, "proficiency", p, source)
			}
		case FeatureOtherworldlyLeap:
			add(GrantInvocation, instance, "spell", JumpSpell, OtherworldlyLeapSource)
		case FeatureAscendantStep, FeatureWhispersGrave, FeatureEldritchSpear, FeatureRepelling, FeatureFiendishVigor, FeatureLifedrinker:
			moreInvocationGrants(func(kind, id string) { add(GrantInvocation, instance, kind, id, source) }, invocation)
		case FeaturePactOfTheTome:
			t, _ := parseTome(invocation)
			for _, c := range t.Cantrips {
				add(GrantInvocation, instance, "cantrip", c, source)
			}
			for _, r := range t.Rituals {
				add(GrantInvocation, instance, "spell", r, source)
			}
			add(GrantInvocation, instance, "focus", BookOfShadows, source)
		case FeaturePactOfTheBlade:
			if f.PactWeapon != "" {
				add(GrantInvocation, instance, "bond", f.PactWeapon, source)
				add(GrantInvocation, instance, "proficiency", f.PactWeapon, source)
				add(GrantInvocation, instance, "focus", f.PactWeapon, source)
			}
		}
	}
	if f.Subclass == FiendPatron {
		add(GrantFiendPatron, GrantFiendPatron, "subclass", FiendPatron, fiendPatron.SourceID())
		for _, feature := range fiendPatron.FeaturesAt(level) {
			add(GrantFiendPatron, GrantFiendPatron, "feature", feature.ID, fiendPatron.FeatureSourceID(feature.ID))
		}
		for _, id := range FiendSpells(level) {
			add(GrantFiendPatron, GrantFiendPatron, "spell", id, fiendSpellsSource)
		}
	}
	return out
}

// WithoutWarlockSource is the record with one source instance's grants
// removed; every other grant keeps its place.
func WithoutWarlockSource(grants []WarlockGrant, instance string) []WarlockGrant {
	return slices.DeleteFunc(slices.Clone(grants), func(g WarlockGrant) bool { return g.Instance == instance })
}

// WarlockCreationGrants previews a first-class Warlock: the combination's
// skills and proficiencies, each with its single source (#430). The class's
// own grants name the creation instance.
func WarlockCreationGrants(o ClassOrigin) ([]WarlockGrant, error) {
	if o.Class != "warlock" {
		return nil, fmt.Errorf("not a Warlock creation")
	}
	p, err := PreviewClassOrigin(o)
	if err != nil {
		return nil, err
	}
	instance := func(source string) (string, string) {
		if source == SkillFromClass {
			return GrantCreation, GrantCreation
		}
		return source, source
	}
	out := []WarlockGrant{{GrantCreation, GrantCreation, "hit-die", "d8", prefix + "warlock/core-traits"}}
	for _, s := range p.Skills {
		source, inst := instance(s.Source)
		out = append(out, WarlockGrant{source, inst, "skill", s.Skill, s.SourceID})
	}
	for _, q := range p.Proficiencies {
		source, inst := instance(q.Source)
		out = append(out, WarlockGrant{source, inst, q.Kind, q.ID, q.SourceID})
	}
	return out, nil
}

// WarlockEntryGrants previews entering the Warlock as a later class: each
// class the character has and the Warlock need their primary ability at 13
// (Charisma for the Warlock), and the entry gives the Hit Die and the later
// class proficiencies only (PDF pp. 24-25).
func WarlockEntryGrants(abilities map[string]int, classes ...string) ([]WarlockGrant, error) {
	if len(classes) == 0 || slices.Contains(classes, "warlock") {
		return nil, fmt.Errorf("a later entry needs another first class")
	}
	if err := MulticlassEligible(abilities, append(slices.Clone(classes), "warlock")...); err != nil {
		return nil, err
	}
	grants, err := MulticlassProficiencies("warlock")
	if err != nil {
		return nil, err
	}
	source := prefix + "character/multiclassing"
	out := []WarlockGrant{{GrantLaterEntry, GrantLaterEntry, "hit-die", "d8", source}}
	for _, id := range grants {
		out = append(out, WarlockGrant{GrantLaterEntry, GrantLaterEntry, "proficiency", id, source})
	}
	return out, nil
}

// cloneWarlockBuild copies the parts of a build a Warlock choice changes.
func cloneWarlockBuild(b *Build) *Build {
	next := *b
	features := b.Features.clone()
	next.Features = &features
	if b.Casting != nil {
		casting := *b.Casting
		if c := b.Casting.SpellCohort; c != nil {
			cohort := *c
			cohort.Spells = slices.Clone(c.Spells)
			casting.SpellCohort = &cohort
		}
		next.Casting = &casting
	}
	return &next
}

// ComposedWarlockEntry reports an entry shaped like a Warlock choice, which
// the player composes rather than picks from the menu.
func ComposedWarlockEntry(entry string) bool {
	verb, _, ok := strings.Cut(entry, "/")
	return ok && slices.Contains([]string{"invocation", "replace-invocation", "cantrip", "replace-cantrip", "spell", "replace-spell", "arcanum", "replace-arcanum"}, verb)
}

// ApplyWarlockChoice applies one Warlock choice to a copy of b and returns
// the copy and what changed. A level gain allows one replacement of each kind
// at that Warlock level: an invocation, a cantrip and a prepared spell. A new
// choice must be one the Warlock qualifies for, within the table's counts,
// and an invocation another one needs can't be replaced. A prepared spell
// never replaces a spell another source prepared.
func ApplyWarlockChoice(b *Build, level int, entry string) (*Build, *WarlockChoice, error) {
	if b == nil || b.Features == nil || b.Class != "warlock" || level < 1 || level > 20 {
		return nil, nil, fmt.Errorf("Warlock choices need a Warlock.")
	}
	parts := strings.Split(entry, "/")
	verb := parts[0]
	replace := strings.HasPrefix(verb, "replace-")
	if (replace && len(parts) != 3) || (!replace && len(parts) != 2) || slices.Contains(parts, "") || !ComposedWarlockEntry(entry) {
		return nil, nil, fmt.Errorf("A Warlock choice is invocation/, cantrip/, spell/ or arcanum/ and its choice, or replace-…/old/new.")
	}
	next := cloneWarlockBuild(b)
	f := next.Features
	before := WarlockGrants(b, level)
	removed := ""
	switch strings.TrimPrefix(verb, "replace-") {
	case "invocation":
		if replace {
			old := parts[1]
			if old == parts[2] {
				return nil, nil, fmt.Errorf("Replace %s with a different invocation.", old)
			}
			if f.InvocationReplacedAt >= level {
				return nil, nil, fmt.Errorf("You already replaced an invocation at Warlock level %d.", level)
			}
			i := slices.Index(f.Invocations, old)
			if i < 0 {
				return nil, nil, fmt.Errorf("You don't have the invocation %q.", old)
			}
			for _, other := range f.Invocations {
				if invocationRequires[invocationID(other)] == invocationID(old) && invocationID(parts[2]) != invocationID(old) {
					return nil, nil, fmt.Errorf("%s needs %s, so it can't be replaced.", invocationID(other), invocationID(old))
				}
			}
			f.Invocations = slices.Delete(f.Invocations, i, i+1)
			f.InvocationReplacedAt = level
			f.endLesson(old)
			removed = GrantInvocation + "/" + old
			if invocationID(old) == FeaturePactOfTheBlade {
				f.endPactBond()
			}
			// The page goes with Gift of the Protectors.
			if invocationID(old) == FeatureGiftOfTheProtectors {
				f.BookNames = nil
			}
		} else if len(f.Invocations) >= InvocationCount(level) {
			return nil, nil, fmt.Errorf("A Warlock of level %d has %d Eldritch Invocations; replace one on a level gain instead.", level, InvocationCount(level))
		}
		chosen := parts[len(parts)-1]
		if slices.Contains(f.Invocations, chosen) || (!slices.Contains(repeatableInvocations, invocationID(chosen)) && slices.ContainsFunc(f.Invocations, func(have string) bool { return invocationID(have) == invocationID(chosen) })) {
			return nil, nil, fmt.Errorf("You already have %s.", chosen)
		}
		f.Invocations = append(f.Invocations, chosen)
	case "arcanum":
		if !isWarlockCaster(next) || level < MysticArcanumLevel {
			return nil, nil, fmt.Errorf("Mystic Arcanum needs Warlock level 11.")
		}
		chosen := parts[len(parts)-1]
		listed, ok := WarlockListSpell(chosen)
		if !ok || listed.Level < 6 || listed.Level > 9 {
			return nil, nil, fmt.Errorf("%q is not a level 6–9 Warlock spell.", chosen)
		}
		if _, ready := CohortSpellByID(chosen); !ready {
			return nil, nil, fmt.Errorf("Edda can’t play %s yet.", listed.Name)
		}
		if replace {
			old := parts[1]
			i := slices.Index(f.MysticArcanum, old)
			if i < 0 || old == chosen || listed.Level != 6+i {
				return nil, nil, fmt.Errorf("Replace one of your Mystic Arcana with a different Warlock spell of the same level.")
			}
			if f.ArcanumReplacedAt >= level {
				return nil, nil, fmt.Errorf("You already replaced one Mystic Arcanum at Warlock level %d.", level)
			}
			f.MysticArcanum[i] = chosen
			f.ArcanumReplacedAt = level
			removed = fmt.Sprintf("level-%d", MysticArcanumLevel+i*2)
		} else {
			if len(f.MysticArcanum) >= arcanumLevels(level) || listed.Level != 6+len(f.MysticArcanum) {
				return nil, nil, fmt.Errorf("Choose the next Mystic Arcanum tier unlocked at Warlock levels 11, 13, 15 and 17.")
			}
			f.MysticArcanum = append(f.MysticArcanum, chosen)
		}
	case "cantrip", "spell":
		if !isWarlockCaster(next) {
			return nil, nil, fmt.Errorf("Warlock spells need Pact Magic.")
		}
		spells := &next.Casting.SpellCohort.Spells
		chosen := parts[len(parts)-1]
		listed, ok := WarlockListSpell(chosen)
		cantrip := strings.HasSuffix(verb, "cantrip")
		if !ok || (listed.Level == 0) != cantrip {
			return nil, nil, fmt.Errorf("%q is not a Warlock %s.", chosen, map[bool]string{true: "cantrip", false: "spell of level 1 or more"}[cantrip])
		}
		if warlockHasPrepared(next, level, chosen) {
			return nil, nil, fmt.Errorf("%s is already prepared.", listed.Name)
		}
		if replace {
			old := parts[1]
			at := &f.SpellReplacedAt
			if cantrip {
				at = &f.CantripReplacedAt
			}
			if *at >= level {
				return nil, nil, fmt.Errorf("You already replaced a %s at Warlock level %d.", map[bool]string{true: "cantrip", false: "prepared spell"}[cantrip], level)
			}
			i := slices.Index(*spells, old)
			if prior, ok := WarlockListSpell(old); i < 0 || !ok || (prior.Level == 0) != cantrip {
				return nil, nil, fmt.Errorf("%q is not one of your Warlock %ss; another source's spell can't be replaced.", old, map[bool]string{true: "cantrip", false: "spell"}[cantrip])
			}
			*spells = slices.Delete(*spells, i, i+1)
			*at = level
		}
		*spells = append(*spells, chosen)
	}
	if err := validateWarlockFeatures(next, level); err != nil {
		return nil, nil, err
	}
	if next.Casting != nil && isWarlockCaster(next) {
		if err := validateWarlockCasting(next, level); err != nil {
			return nil, nil, err
		}
	}
	after := WarlockGrants(next, level)
	choice := &WarlockChoice{Entry: entry, Added: []WarlockGrant{}}
	for _, g := range after {
		if !slices.Contains(before, g) {
			choice.Added = append(choice.Added, g)
		}
	}
	for _, g := range before {
		if !slices.Contains(after, g) {
			choice.Removed = append(choice.Removed, g)
		}
	}
	// Only the removed source's grants may go; anything else would be a
	// grant of another source.
	for _, g := range choice.Removed {
		if g.Instance != removed && g.Instance != GrantPactMagic {
			return nil, nil, fmt.Errorf("that choice would remove a grant of %s", g.Instance)
		}
	}
	return next, choice, nil
}

// warlockOpenChoices are the menu's Warlock choices: each invocation the
// Warlock qualifies for while it has fewer than the table's count, and each
// cohort cantrip and spell it may prepare while it has fewer than its counts.
// Replacements and the Pact of the Tome's book are composed entries.
func warlockOpenChoices(b *Build, level int) []CreationChoice {
	var out []CreationChoice
	try := func(entry, label string) {
		if _, _, err := ApplyWarlockChoice(b, level, entry); err == nil {
			out = append(out, CreationChoice{ChooseWarlock, entry, label, ""})
		}
	}
	if len(b.Features.Invocations) < InvocationCount(level) {
		try("invocation/"+FeatureGazeTwoMinds, "Eldritch Invocation: Gaze of Two Minds")
		try("invocation/"+FeatureDistantRealms, "Eldritch Invocation: Visions of Distant Realms")
		try("invocation/"+FeatureMyriadForms, "Eldritch Invocation: Master of Myriad Forms")
		try("invocation/"+FeatureMistyVisions, "Eldritch Invocation: Misty Visions")
		try("invocation/"+FeatureMaskOfManyFaces, "Eldritch Invocation: Mask of Many Faces")
		try("invocation/"+FeatureArmorOfShadows, "Eldritch Invocation: Armor of Shadows")
		try("invocation/"+FeaturePactOfTheBlade, "Eldritch Invocation: Pact of the Blade")
		try("invocation/"+FeaturePactOfTheChain, "Eldritch Invocation: Pact of the Chain")
		for _, id := range []string{FeatureOtherworldlyLeap, FeatureAscendantStep, FeatureWhispersGrave, FeatureEldritchMind, FeatureDevilsSight, FeatureFiendishVigor, FeatureThirsting, FeatureDevouring, FeatureEldritchSmite, FeatureWitchSight, FeatureOneWithShadows, FeatureGiftOfTheDepths, FeatureGiftOfTheProtectors, FeatureInvestment} {
			try("invocation/"+id, "Eldritch Invocation: "+invocationName(id))
		}
		try("invocation/"+FeatureLessons+":"+FeatAlert, "Eldritch Invocation: Lessons of the First Ones (Alert)")
		try("invocation/"+FeatureLessons+":"+FeatSavageAttacker, "Eldritch Invocation: Lessons of the First Ones (Savage Attacker)")
		try("invocation/"+initiateLesson, "Eldritch Invocation: Lessons of the First Ones (Magic Initiate: then choose its spells as a feat)")
		if skilledLessonOpen(b, level) {
			out = append(out, CreationChoice{ChooseWarlock, "invocation/" + skilledLesson, "Eldritch Invocation: Lessons of the First Ones (Skilled: add three skills or tools)", ""})
		}
		for _, damageType := range LifedrinkerTypes {
			try("invocation/"+FeatureLifedrinker+":"+damageType, "Eldritch Invocation: Lifedrinker ("+damageLabel(damageType)+")")
		}
		if isWarlockCaster(b) {
			for _, id := range b.Casting.SpellCohort.Spells {
				if listed, _ := WarlockListSpell(id); listed.Level == 0 {
					try("invocation/"+FeatureAgonizingBlast+":"+id, "Eldritch Invocation: Agonizing Blast ("+listed.Name+")")
					try("invocation/"+FeatureEldritchSpear+":"+id, "Eldritch Invocation: Eldritch Spear ("+listed.Name+")")
					try("invocation/"+FeatureRepelling+":"+id, "Eldritch Invocation: Repelling Blast ("+listed.Name+")")
				}
			}
		}
	}
	if !isWarlockCaster(b) {
		return out
	}
	// High tier choices grant only their Mystic Arcanum source, never prepared
	// Pact Magic spells. Enumerate the same bounded choices for web and TUI.
	if level >= MysticArcanumLevel {
		for _, s := range WarlockSpellList() {
			if s.Level < 6 || s.Level > 9 {
				continue
			}
			if _, ready := CohortSpellByID(s.ID); !ready {
				continue
			}
			try("arcanum/"+s.ID, fmt.Sprintf("Mystic Arcanum level %d: %s", s.Level, s.Name))
			i := s.Level - 6
			if i < len(b.Features.MysticArcanum) {
				old := b.Features.MysticArcanum[i]
				try("replace-arcanum/"+old+"/"+s.ID, fmt.Sprintf("Replace level %d Mystic Arcanum: %s → %s", s.Level, old, s.Name))
			}
		}
	}
	for _, s := range WarlockSpellList() {
		if _, cohort := CohortSpellByID(s.ID); !cohort {
			continue
		}
		if s.Level == 0 {
			try("cantrip/"+s.ID, "Warlock cantrip: "+s.Name)
		} else {
			try("spell/"+s.ID, fmt.Sprintf("Prepared Warlock spell: %s (level %d)", s.Name, s.Level))
		}
	}
	return out
}

// ResolveWarlockChoice describes the Warlock choice an entry names. It writes
// nothing; the returned build is what the confirmation saves.
func ResolveWarlockChoice(b *Build, sheet *CharacterSheet, entry string) (*CreationChoiceReceipt, *Build, error) {
	level := WarlockLevel(sheet)
	if !IsClassFeatureFixture(sheet) || level < 1 {
		return nil, nil, fmt.Errorf("Warlock choices need a Warlock.")
	}
	next, choice, err := ApplyWarlockChoice(b, level, entry)
	if err != nil {
		return nil, nil, err
	}
	var added, removed []string
	for _, g := range choice.Added {
		added = append(added, g.Kind+" "+g.ID)
	}
	for _, g := range choice.Removed {
		removed = append(removed, g.Kind+" "+g.ID)
	}
	reason := fmt.Sprintf("Warlock choice %s adds %s.", entry, strings.Join(added, ", "))
	if len(removed) > 0 {
		reason += fmt.Sprintf(" It removes %s; no other source's grant changes.", strings.Join(removed, ", "))
	}
	sources := []string{invocationsSource}
	if strings.HasPrefix(entry, "arcanum/") || strings.HasPrefix(entry, "replace-arcanum/") {
		sources = []string{mysticArcanumSource}
	} else if !strings.Contains(entry, "invocation") {
		sources = []string{pactMagicSource}
	}
	return &CreationChoiceReceipt{RulesVersion: "srd-5.2.1", Kind: ChooseWarlock, Class: "warlock", ClassLevel: level, Choice: entry, Name: "Warlock choice", SourceIDs: sources, Reason: reason, Warlock: choice}, next, nil
}
