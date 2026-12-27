package srd521

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// The isolated Warlock (SRD 5.2.1 PDF pp. 71-76, 97 and 104-106; adapted,
// see Attribution). A class feature Warlock of any level from 1 to 20 has
// Pact Magic: a few slots, all of one level, that a Short or Long Rest
// restores. With the cast entitlement it casts cohort spells through the same
// preview and confirmation path as the Druid and the Sorcerer. Its Eldritch
// Invocations and Mystic Arcanum spells are saved choices in the class
// feature fixture. Nothing here adds class creation or production eligibility.
const (
	WarlockCastProfile = "warlock-cast-isolated-v1"

	FeaturePactMagic           = "pact-magic"
	FeatureEldritchInvocations = "eldritch-invocations"
	FeatureMysticArcanum       = "mystic-arcanum"
	// FeatureAgonizingBlast prefixes the capability row of each cantrip
	// Agonizing Blast chose: "agonizing-blast:chill-touch".
	FeatureAgonizingBlast   = "agonizing-blast"
	FeatureGazeTwoMinds     = "gaze-of-two-minds"
	GazeTwoMindsLevel       = 5
	GazeTwoMindsSource      = prefix + "warlock/invocations/gaze-of-two-minds"
	FeatureDistantRealms    = "visions-of-distant-realms"
	DistantRealmsSource     = prefix + "warlock/invocations/visions-of-distant-realms"
	DistantRealmsLevel      = 9
	CohortDistantRealms     = "visions-of-distant-realms"
	FeatureMyriadForms      = "master-of-myriad-forms"
	MyriadFormsSource       = prefix + "warlock/invocations/master-of-myriad-forms"
	MyriadFormsLevel        = 5
	FeatureMistyVisions     = "misty-visions"
	MistyVisionsSource      = prefix + "warlock/invocations/misty-visions"
	MistyVisionsLevel       = 2
	CohortMistyVisions      = "misty-visions"
	FeatureMaskOfManyFaces  = "mask-of-many-faces"
	MaskOfManyFacesSource   = prefix + "warlock/invocations/mask-of-many-faces"
	MaskOfManyFacesLevel    = 2
	CohortMaskOfManyFaces   = "mask-of-many-faces"
	FeatureArmorOfShadows   = "armor-of-shadows"
	FeaturePactOfTheBlade   = "pact-of-the-blade"
	FeatureDarkOnesBlessing = "dark-ones-blessing"
	FeatureDarkOnesOwnLuck  = "dark-ones-own-luck"
	// FeatureMagicalCunning is the capability row, the once-per-Long-Rest
	// resource and the intent kind of Magical Cunning.
	FeatureMagicalCunning = "magical-cunning"

	// FiendPatron is the Warlock subclass this fixture plays.
	FiendPatron = "fiend-patron"

	// CohortShadows casts Mage Armor on yourself without a slot (Armor of
	// Shadows); CohortArcanum casts a Mystic Arcanum spell without a slot.
	CohortShadows = "shadows"
	CohortArcanum = "arcanum"

	// MysticArcanumLevel is the Warlock level of the first Mystic Arcanum.
	MysticArcanumLevel = 11

	pactMagicSource = prefix + "warlock/pact-magic"
	// PactMagicSource names the source of the Warlock’s distinct casting pool.
	PactMagicSource        = pactMagicSource
	invocationsSource      = prefix + "warlock/eldritch-invocations"
	mysticArcanumSource    = prefix + "warlock/mystic-arcanum"
	agonizingBlastSource   = prefix + "warlock/invocations/agonizing-blast"
	armorOfShadowsSource   = prefix + "warlock/invocations/armor-of-shadows"
	pactOfTheBladeSource   = prefix + "warlock/invocations/pact-of-the-blade"
	darkOnesBlessingSource = prefix + "warlock/fiend-patron/dark-ones-blessing"
	darkOnesOwnLuckSource  = prefix + "warlock/fiend-patron/dark-ones-own-luck"
	magicalCunningSource   = prefix + "warlock/magical-cunning"
	eldritchMasterSource   = prefix + "warlock/eldritch-master"

	// MagicalCunningLevel is the Warlock level of Magical Cunning.
	MagicalCunningLevel = 2
	// FeatureEldritchMaster and EldritchMasterLevel: from Warlock level 20
	// Magical Cunning's rite restores every expended Pact Magic slot.
	FeatureEldritchMaster = "eldritch-master"
	EldritchMasterLevel   = 20

	// DarkOnesOwnLuckLevel is the Fiend Patron's level for Dark One's Own Luck.
	DarkOnesOwnLuckLevel = 6
)

//go:embed testdata/warlock_spell_list.json
var warlockSpellListJSON []byte

// WarlockSpellCounts is the number of printed entries of spell levels 0 to 9.
var WarlockSpellCounts = [10]int{7, 12, 10, 11, 5, 7, 4, 4, 5, 7}

// The Warlock table's columns by level 1 to 20 (PDF p. 71).
var (
	warlockInvocations = [20]int{1, 3, 3, 3, 5, 5, 6, 6, 7, 7, 7, 8, 8, 8, 9, 9, 9, 10, 10, 10}
	warlockCantrips    = [20]int{2, 2, 2, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4, 4}
	warlockPrepared    = [20]int{2, 3, 4, 5, 6, 7, 8, 9, 10, 10, 11, 11, 12, 12, 13, 13, 14, 14, 15, 15}
	warlockSlots       = [20]int{1, 2, 2, 2, 2, 2, 2, 2, 2, 2, 3, 3, 3, 3, 3, 3, 4, 4, 4, 4}
	warlockSlotLevel   = [20]int{1, 1, 2, 2, 3, 3, 4, 4, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}
)

// WarlockSpell is one printed Warlock list entry. Membership is list
// metadata: it grants no casting by itself.
type WarlockSpell struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Level         int    `json:"level"`
	School        string `json:"school"`
	CastingTime   string `json:"casting_time"`
	Ritual        bool   `json:"ritual"`
	Concentration bool   `json:"concentration"`
	Material      bool   `json:"material"`
}

var warlockSpells = sync.OnceValues(func() (map[string]WarlockSpell, error) {
	var list []WarlockSpell
	if err := json.Unmarshal(warlockSpellListJSON, &list); err != nil {
		return nil, fmt.Errorf("decode Warlock spell list: %w", err)
	}
	byID := make(map[string]WarlockSpell, len(list))
	var counts [10]int
	for _, s := range list {
		if _, dup := byID[s.ID]; dup || s.ID == "" || s.Name == "" || s.School == "" || s.Level < 0 || s.Level > 9 {
			return nil, fmt.Errorf("invalid Warlock spell list entry %q", s.ID)
		}
		counts[s.Level]++
		byID[s.ID] = s
	}
	if counts != WarlockSpellCounts {
		return nil, fmt.Errorf("Warlock spell list has %v entries per level, want %v", counts, WarlockSpellCounts)
	}
	return byID, nil
})

// WarlockListSpell returns the printed Warlock entry for a spell ID.
func WarlockListSpell(id string) (WarlockSpell, bool) {
	byID, err := warlockSpells()
	if err != nil {
		return WarlockSpell{}, false
	}
	s, ok := byID[id]
	return s, ok
}

// WarlockSpellList returns the printed Warlock list, ordered by level then
// ID. It is empty if the embedded list is invalid.
func WarlockSpellList() []WarlockSpell {
	byID, err := warlockSpells()
	if err != nil {
		return nil
	}
	out := make([]WarlockSpell, 0, len(byID))
	for _, s := range byID {
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b WarlockSpell) int {
		if a.Level != b.Level {
			return a.Level - b.Level
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// warlockColumn reads one column of the Warlock table, or 0 off the table.
func warlockColumn(column [20]int, level int) int {
	if level < 1 || level > 20 {
		return 0
	}
	return column[level-1]
}

// InvocationCount is the Eldritch Invocations column for a Warlock level.
func InvocationCount(level int) int { return warlockColumn(warlockInvocations, level) }

// WarlockCantrips is the Cantrips column for a Warlock level.
func WarlockCantrips(level int) int { return warlockColumn(warlockCantrips, level) }

// WarlockPreparedCount is the Prepared Spells column for a Warlock level.
func WarlockPreparedCount(level int) int { return warlockColumn(warlockPrepared, level) }

// PactSlots is the Spell Slots column: how many Pact Magic slots a Warlock of
// this level has.
func PactSlots(level int) int { return warlockColumn(warlockSlots, level) }

// PactSlotLevel is the Slot Level column: every Pact Magic slot has it.
func PactSlotLevel(level int) int { return warlockColumn(warlockSlotLevel, level) }

// WarlockLevel is the Warlock's class level, or 0 for any other sheet.
func WarlockLevel(sheet *CharacterSheet) int { return fixtureClassLevel(sheet, "warlock") }

// CasterClassLevel is the class level the cohort cast rules need: a Druid's
// for its Circle spells, a Warlock's for its Mystic Arcanum, and a
// Sorcerer's for its source-owned Draconic Spells. A class without such rules
// gives its level too, which its species' spells need. The sheet of a character
// with several classes gives its whole level.
func CasterClassLevel(sheet *CharacterSheet) int {
	if len(sheet.Classes) > 0 {
		return CharacterLevel(sheet)
	}
	return cmp.Or(max(DruidLevel(sheet), WarlockLevel(sheet), ClericLevel(sheet), BardLevel(sheet), RangerCohortLevel(sheet), SorcererLevel(sheet), PaladinLevel(sheet)), hitDiceLevel(sheet))
}

// isWarlockCaster reports a class feature Warlock with the cast entitlement.
func isWarlockCaster(b *Build) bool {
	return b != nil && b.Features != nil && b.Is("warlock") && b.Casting != nil && b.Casting.SpellCohort != nil
}

// warlockCapabilities are the Warlock rows at level.
func warlockCapabilities(level int, add func(int, string, string, string)) {
	add(1, FeatureEldritchInvocations, "Eldritch Invocations (chosen invocations are listed below)", invocationsSource)
	add(1, FeaturePactMagic, "Pact Magic (Charisma; slots of one level, back on a Short or Long Rest)", pactMagicSource)
	add(MagicalCunningLevel, FeatureMagicalCunning, "Magical Cunning (1-minute rite; once per Long Rest)", magicalCunningSource)
	add(ContactPatronLevel, FeatureContactPatron, "Contact Patron (always-prepared Contact Other Plane; one patron-only free casting per Long Rest)", ContactPatronSource)
	add(MysticArcanumLevel, FeatureMysticArcanum, "Mystic Arcanum (one spell of each level 6 to 9 without a slot, once per Long Rest)", mysticArcanumSource)
	add(EldritchMasterLevel, FeatureEldritchMaster, "Eldritch Master (Magical Cunning restores all your expended Pact Magic slots)", eldritchMasterSource)
}

// warlockResources are the Pact Magic slots and the Mystic Arcanum casts.
// Every Pact Magic slot has the same level, so the sheet lists them as that
// level's spell slots; a Short Rest restores them all. Each Mystic Arcanum
// spell has its own use that only a Long Rest restores.
func warlockResources(level, charisma int, f *FeatureFixture, add func(string, string, string, int, *int, recoveryAmount, recoveryAmount)) {
	slot := PactSlotLevel(level)
	add(fmt.Sprintf("spell-slot-%d", slot), fmt.Sprintf("Pact Magic slots (level %d)", slot), pactMagicSource, PactSlots(level), &f.PactSlotsSpent, recoversAll, recoversAll)
	if level >= MagicalCunningLevel {
		add(FeatureMagicalCunning, "Magical Cunning (once per Long Rest)", magicalCunningSource, 1, &f.MagicalCunningSpent, recoversNothing, recoversAll)
	}
	if level >= ContactPatronLevel {
		add(FeatureContactPatron, "Contact Patron (once per Long Rest)", ContactPatronSource, 1, &f.ContactPatronSpent, recoversNothing, recoversAll)
	}
	for i, id := range f.MysticArcanum {
		spellLevel := 6 + i
		label := id
		if listed, ok := WarlockListSpell(id); ok {
			label = listed.Name
		}
		add(fmt.Sprintf("mystic-arcanum-%d", spellLevel), fmt.Sprintf("Mystic Arcanum: %s (level %d) without a slot", label, spellLevel), mysticArcanumSource, 1, arcanumSpent(f, spellLevel), recoversNothing, recoversAll)
	}
	// Dark One's Own Luck: the Charisma modifier in uses, at least one, all
	// back on a Long Rest.
	if f.Subclass == FiendPatron && level >= DarkOnesOwnLuckLevel {
		add(FeatureDarkOnesOwnLuck, "Dark One’s Own Luck (1d10)", darkOnesOwnLuckSource, max(1, charisma), &f.OwnLuckSpent, recoversNothing, recoversAll)
	}
	// Hurl Through Hell: one use, back on a Long Rest (or a Pact Magic slot).
	if f.Subclass == FiendPatron && level >= HurlThroughHellLevel {
		add(FeatureHurlThroughHell, "Hurl Through Hell (once per Long Rest; a Pact Magic slot restores it)", HurlThroughHellSource, 1, &f.HurlSpent, recoversNothing, recoversAll)
	}
	// Gift of the Depths casts Water Breathing once, and Gift of the
	// Protectors' page rescues one creature once; a Long Rest restores each.
	if invocationHeld(f.Invocations, FeatureGiftOfTheDepths) {
		add(FeatureGiftOfTheDepths, "Gift of the Depths: Water Breathing without a slot (once per Long Rest)", giftOfTheDepthsSource, 1, &f.DepthsSpent, recoversNothing, recoversAll)
	}
	if invocationHeld(f.Invocations, FeatureGiftOfTheProtectors) {
		add(FeatureGiftOfTheProtectors, "Gift of the Protectors: the page's rescue (once per Long Rest)", giftOfTheProtectorsSource, 1, &f.ProtectorsSpent, recoversNothing, recoversAll)
	}
}

// arcanumSpent is the spent counter of the Mystic Arcanum spell of a level.
func arcanumSpent(f *FeatureFixture, spellLevel int) *int {
	switch spellLevel {
	case 6:
		return &f.ArcanumSixSpent
	case 7:
		return &f.ArcanumSevenSpent
	case 8:
		return &f.ArcanumEightSpent
	}
	return &f.ArcanumNineSpent
}

// arcanumLevels is how many Mystic Arcanum spells a Warlock level has: one of
// level 6 at Warlock level 11, then level 7 at 13, 8 at 15 and 9 at 17.
func arcanumLevels(level int) int {
	if level < MysticArcanumLevel {
		return 0
	}
	return min(4, (level-MysticArcanumLevel)/2+1)
}

// warlockFieldsEmpty reports a fixture with no Warlock field set.
func warlockFieldsEmpty(f *FeatureFixture) bool {
	return f.ContactPatronSpent == 0 && f.PactSlotsSpent == 0 && f.Resilience == "" && f.OwnLuckSpent == 0 && f.HurlSpent == 0 && f.MagicalCunningSpent == 0 && len(f.Invocations) == 0 && len(f.MysticArcanum) == 0 && f.ArcanumSixSpent == 0 && f.ArcanumSevenSpent == 0 && f.ArcanumEightSpent == 0 && f.ArcanumNineSpent == 0 && f.InvocationReplacedAt == 0 && f.CantripReplacedAt == 0 && f.SpellReplacedAt == 0 && f.ArcanumReplacedAt == 0 && f.PactWeapon == "" && !f.PactMagic && f.DepthsSpent == 0 && f.ProtectorsSpent == 0 && f.BookGone == 0 && len(f.BookNames) == 0
}

// validateWarlockFeatures checks a Warlock's saved invocations and Mystic
// Arcanum spells. Each Mystic Arcanum spell is a Warlock spell of its own
// level, one for each level the Warlock has reached. Invocations are distinct,
// within the table's count, and each meets its prerequisite: Agonizing Blast
// needs Warlock level 2 and names a damaging Warlock cantrip the Warlock knows.
func validateWarlockFeatures(b *Build, level int) error {
	f := b.Features
	if b.Class != "warlock" {
		if !warlockFieldsEmpty(f) {
			return fmt.Errorf("the saved class resources don’t match the class level")
		}
		return nil
	}
	if f.ContactPatronSpent < 0 || f.ContactPatronSpent > 1 || (level < ContactPatronLevel && f.ContactPatronSpent != 0) {
		return fmt.Errorf("invalid Contact Patron resource")
	}
	for _, at := range []int{f.InvocationReplacedAt, f.CantripReplacedAt, f.SpellReplacedAt} {
		if at < 0 || at > level {
			return fmt.Errorf("invalid Warlock replacement level")
		}
	}
	if f.ArcanumReplacedAt < 0 || f.ArcanumReplacedAt > level || (f.ArcanumReplacedAt != 0 && (f.ArcanumReplacedAt < MysticArcanumLevel || len(f.MysticArcanum) == 0)) {
		return fmt.Errorf("invalid Mystic Arcanum replacement level")
	}
	if err := validateResilience(f, level); err != nil {
		return err
	}
	_, known := LookupWeapon(f.PactWeapon)
	if f.PactWeapon != "" && (!slices.Contains(f.Invocations, FeaturePactOfTheBlade) || !PactWeaponOption(f.PactWeapon) && !(f.PactMagic && known)) || f.PactMagic && f.PactWeapon == "" {
		return fmt.Errorf("a pact weapon needs Pact of the Blade and a Simple or Martial Melee weapon, or a magic weapon")
	}
	if err := validateBook(f); err != nil {
		return err
	}
	if len(f.MysticArcanum) > arcanumLevels(level) {
		return fmt.Errorf("Mystic Arcanum: one Warlock spell of each level from 6 at Warlock level 11, 7 at 13, 8 at 15 and 9 at 17")
	}
	for i, id := range f.MysticArcanum {
		if listed, ok := WarlockListSpell(id); !ok || listed.Level != 6+i {
			return fmt.Errorf("Mystic Arcanum: %q is not a level %d Warlock spell", id, 6+i)
		}
	}
	if len(f.Invocations) > InvocationCount(level) {
		return fmt.Errorf("a Warlock of level %d has %d Eldritch Invocations", level, InvocationCount(level))
	}
	for i, invocation := range f.Invocations {
		if slices.Contains(f.Invocations[:i], invocation) {
			return fmt.Errorf("Eldritch Invocation %q chosen twice", invocation)
		}
		if lessonHeld(f.Invocations[:i], invocation) {
			return fmt.Errorf("each Lessons of the First Ones gives a different Origin feat")
		}
		if reason := invocationReason(b, level, invocation); reason != "" {
			return fmt.Errorf("%s", reason)
		}
	}
	return nil
}

// invocationReason names why a Warlock can't hold an invocation, or "".
func invocationReason(b *Build, level int, invocation string) string {
	id, cantrip, _ := strings.Cut(invocation, ":")
	switch id {
	case FeatureArmorOfShadows, FeaturePactOfTheBlade:
		if cantrip == "" {
			return ""
		}
	case FeatureGazeTwoMinds:
		if invocation == FeatureGazeTwoMinds && level >= GazeTwoMindsLevel && isWarlockCaster(b) {
			return ""
		}
		return "Gaze of Two Minds requires Warlock level 5 and Pact Magic, with no subchoice."
	case FeatureDistantRealms:
		if invocation == FeatureDistantRealms && level >= DistantRealmsLevel && isWarlockCaster(b) {
			return ""
		}
		return "Visions of Distant Realms requires Warlock level 9 and Pact Magic, with no subchoice."
	case FeatureMyriadForms:
		if invocation == FeatureMyriadForms && level >= MyriadFormsLevel && isWarlockCaster(b) {
			return ""
		}
		return "Master of Myriad Forms requires Warlock level 5 and Pact Magic, with no subchoice."
	case FeatureMistyVisions:
		if invocation == FeatureMistyVisions && level >= MistyVisionsLevel && isWarlockCaster(b) {
			return ""
		}
		return "Misty Visions requires Warlock level 2 and Pact Magic, with no subchoice."
	case FeatureMaskOfManyFaces:
		if invocation == FeatureMaskOfManyFaces && level >= MaskOfManyFacesLevel && isWarlockCaster(b) {
			return ""
		}
		return "Mask of Many Faces requires Warlock level 2 and Pact Magic, with no subchoice."
	case FeaturePactOfTheChain:
		if invocation == FeaturePactOfTheChain && isWarlockCaster(b) {
			return ""
		}
		return "Pact of the Chain needs Pact Magic and takes no invocation subchoice."
	case FeaturePactOfTheTome:
		t, _ := parseTome(invocation)
		return tomeReason(b, t)
	case FeatureLessons:
		return lessonReason(b, level, invocation)
	case FeatureAgonizingBlast:
		if level < 2 {
			return "Agonizing Blast needs Warlock level 2."
		}
		if !agonizingCantrip(cantrip) {
			return fmt.Sprintf("Agonizing Blast needs a Warlock cantrip that deals damage, not %q.", cantrip)
		}
		if !isWarlockCaster(b) || !slices.Contains(b.Casting.SpellCohort.Spells, cantrip) {
			return fmt.Sprintf("Agonizing Blast needs a cantrip you know; %q is not one of yours.", cantrip)
		}
		return ""
	}
	if reason, ok := moreInvocationReason(b, level, invocation); ok {
		return reason
	}
	return fmt.Sprintf("Eldritch Invocation %q is not played yet.", invocation)
}

// agonizingCantrip reports a Warlock cantrip that deals damage through a
// spell attack Edda plays.
func agonizingCantrip(id string) bool {
	listed, onList := WarlockListSpell(id)
	_, attack := AttackSpellByID(id)
	return onList && listed.Level == 0 && attack
}

// hasInvocation reports a saved invocation of a Warlock.
func hasInvocation(b *Build, invocation string) bool {
	return b != nil && b.Features != nil && b.Is("warlock") && slices.Contains(b.Features.Invocations, invocation)
}

// fiendPatron is the Fiend Patron and its features at their Warlock levels.
// The creation choice fixture chooses it at Warlock level 3 (subclasses), and
// the class feature fixture saves it.
var fiendPatron = Subclass{FiendPatron, "warlock", "Fiend Patron", []SubclassFeature{{FeatureDarkOnesBlessing, "Dark One’s Blessing (Temporary Hit Points when you reduce an enemy to 0 Hit Points, or someone else does within 10 feet of you)", 3}, {FeatureFiendSpells, "Fiend Spells", 3}, {FeatureDarkOnesOwnLuck, "Dark One’s Own Luck (add 1d10 to a failed saving throw you see)", DarkOnesOwnLuckLevel}, {FeatureFiendishResilience, "Fiendish Resilience", FiendishResilienceLevel}, {FeatureHurlThroughHell, "Hurl Through Hell (once per turn on a hit: Charisma save or 8d10 Psychic damage, none to a Fiend, and Incapacitated and away until the end of your next turn)", HurlThroughHellLevel}}, "/identity"}

// projectWarlockFeatures lists the Fiend Patron's features at the Warlock's
// level and each chosen invocation as capability rows. Dark One's Blessing,
// Agonizing Blast and Armor of Shadows are playable; the other Fiend Patron
// features are listed only.
func projectWarlockFeatures(sheet *CharacterSheet, b *Build, level int, f *FeatureFixture) {
	if f.Subclass == FiendPatron {
		sheet.Capabilities = append(sheet.Capabilities, Capability{fiendPatron.ID, fiendPatron.Name, fiendPatron.SourceID(), false})
		for _, feature := range fiendPatron.FeaturesAt(level) {
			name := feature.Name
			if feature.ID == FeatureFiendSpells {
				name += " (always prepared: " + strings.Join(FiendSpells(level), ", ") + "; cast with Pact Magic)"
			}
			if feature.ID == FeatureFiendishResilience {
				name = projectResilience(sheet, f)
			}
			sheet.Capabilities = append(sheet.Capabilities, Capability{feature.ID, name, fiendPatron.FeatureSourceID(feature.ID), feature.ID == FeatureDarkOnesBlessing || feature.ID == FeatureDarkOnesOwnLuck || feature.ID == FeatureFiendSpells || feature.ID == FeatureFiendishResilience || feature.ID == FeatureHurlThroughHell})
		}
	}
	for _, invocation := range f.Invocations {
		id, cantrip, _ := strings.Cut(invocation, ":")
		switch id {
		case FeatureAgonizingBlast:
			label := cantrip
			if listed, ok := WarlockListSpell(cantrip); ok {
				label = listed.Name
			}
			sheet.Capabilities = append(sheet.Capabilities, Capability{invocation, "Agonizing Blast (" + label + ": add your Charisma modifier to its damage rolls)", agonizingBlastSource, true})
		case FeatureGazeTwoMinds:
			sheet.Capabilities = append(sheet.Capabilities, Capability{id, "Gaze of Two Minds (connect and maintain with a Bonus Action; perceive through a willing creature)", GazeTwoMindsSource, true})
		case FeatureDistantRealms:
			sheet.Capabilities = append(sheet.Capabilities, Capability{id, "Visions of Distant Realms (cast Arcane Eye without a spell slot)", DistantRealmsSource, true})
		case FeatureMyriadForms:
			sheet.Capabilities = append(sheet.Capabilities, Capability{id, "Master of Myriad Forms (cast Alter Self without a spell slot)", MyriadFormsSource, true})
		case FeatureMistyVisions:
			sheet.Capabilities = append(sheet.Capabilities, Capability{id, "Misty Visions (cast Silent Image without a spell slot)", MistyVisionsSource, true})
		case FeatureMaskOfManyFaces:
			sheet.Capabilities = append(sheet.Capabilities, Capability{id, "Mask of Many Faces (cast Disguise Self without a spell slot)", MaskOfManyFacesSource, true})
		case FeatureArmorOfShadows:
			sheet.Capabilities = append(sheet.Capabilities, Capability{id, "Armor of Shadows (cast Mage Armor on yourself without a slot)", armorOfShadowsSource, true})
		case FeatureOtherworldlyLeap, FeatureAscendantStep, FeatureWhispersGrave, FeatureEldritchMind, FeatureEldritchSpear, FeatureFiendishVigor, FeatureDevilsSight, FeatureRepelling, FeatureThirsting, FeatureLifedrinker, FeatureDevouring, FeatureEldritchSmite, FeatureWitchSight, FeatureOneWithShadows, FeatureGiftOfTheDepths, FeatureInvestment:
			projectMoreInvocation(sheet, b, invocation)
		case FeatureGiftOfTheProtectors:
			label := fmt.Sprintf("Gift of the Protectors (a page of your Book of Shadows holds up to %d names; the first named creature reduced to 0 HP but not killed outright drops to 1 HP instead, once until a Long Rest; %d now written)", BookCapacity(sheet), len(f.BookNames))
			sheet.Capabilities = append(sheet.Capabilities, Capability{id, label, giftOfTheProtectorsSource, true})
		case FeaturePactOfTheChain:
			sheet.Capabilities = append(sheet.Capabilities, Capability{id, "Pact of the Chain (cast Find Familiar as a Magic action without a spell slot; consumed incense required)", PactOfTheChainSource, true})
		case FeatureLessons:
			projectLesson(sheet, invocation)
		case FeaturePactOfTheTome:
			t, _ := parseTome(invocation)
			label := "Pact of the Tome (Book of Shadows, a Spellcasting Focus; prepared: " + strings.Join(append(slices.Clone(t.Cantrips), t.Rituals...), ", ") + ")"
			if f.BookGone != 0 {
				label = "Pact of the Tome (the Book of Shadows disappeared when you died; conjure another as a Short or Long Rest finishes)"
			}
			sheet.Capabilities = append(sheet.Capabilities, Capability{id, label, pactOfTheTomeSource, true})
		case FeaturePactOfTheBlade:
			sheet.Capabilities = append(sheet.Capabilities, Capability{id, "Pact of the Blade (conjure a Simple or Martial Melee weapon, or touch a magic weapon, and bond with it)", pactOfTheBladeSource, true})
			if f.PactWeapon != "" {
				w, _ := LookupWeapon(f.PactWeapon)
				if f.PactMagic {
					w.Name = "magic " + w.Name
				}
				sheet.Capabilities = append(sheet.Capabilities, Capability{id + ":" + f.PactWeapon, "Pact weapon: " + w.Name + " (proficient; Charisma for attack and damage when higher; a Spellcasting Focus)", pactOfTheBladeSource, true})
			}
		}
	}
}

// validateWarlockCasting checks the cast entitlement of a class feature
// Warlock of this level. The Pact Magic slots live in the feature ledger, so
// the entitlement holds none. The prepared spells are distinct cohort spells
// on the printed Warlock list within the table's Cantrips and Prepared Spells
// counts, a leveled one no higher than the Pact Magic slot level.
func validateWarlockCasting(b *Build, level int) error {
	c := b.Casting
	f := c.SpellCohort
	other := otherCasting(c)
	if !isWarlockCaster(b) || f.Profile != WarlockCastProfile || !f.Entitled || f.Slots != [9]int{} || f.Bond != nil || other != (CastingBuild{}) {
		return fmt.Errorf("invalid Warlock cast entitlement")
	}
	cantrips, leveled := 0, 0
	for i, id := range f.Spells {
		_, cohort := CohortSpellByID(id)
		listed, onList := WarlockListSpell(id)
		if !cohort || !onList || slices.Contains(f.Spells[:i], id) || listed.Level > PactSlotLevel(level) {
			return fmt.Errorf("invalid prepared Warlock spell %q", id)
		}
		if id == ContactOtherPlaneSpell && level >= ContactPatronLevel {
			continue
		}
		if listed.Level == 0 {
			cantrips++
		} else {
			leveled++
		}
	}
	if cantrips > WarlockCantrips(level) || leveled > WarlockPreparedCount(level) {
		return fmt.Errorf("too many prepared Warlock spells")
	}
	if c.Concentration != nil && !validCohortConcentration(c.Concentration) {
		return fmt.Errorf("invalid saved concentration")
	}
	if !f.validWave3() {
		return fmt.Errorf("invalid saved spell effects")
	}
	return nil
}

// warlockCastIDs are the cohort spells a Warlock can cast: its prepared
// spells, those its Book of Shadows and Fiend Spells prepare, Mage Armor
// through Armor of Shadows and its Mystic Arcanum spells.
func warlockCastIDs(b *Build, level int) []string {
	ids := append(slices.Clone(b.Casting.SpellCohort.Spells), warlockAlwaysPrepared(b, level)...)
	if hasInvocation(b, FeaturePactOfTheChain) {
		ids = append(ids, FindFamiliarSpell)
	}
	if level >= DistantRealmsLevel && hasInvocation(b, FeatureDistantRealms) {
		ids = append(ids, ArcaneEyeSpell)
	}
	if level >= MyriadFormsLevel && hasInvocation(b, FeatureMyriadForms) {
		ids = append(ids, AlterSelfSpell)
	}
	if level >= MistyVisionsLevel && hasInvocation(b, FeatureMistyVisions) {
		ids = append(ids, SilentImageSpell)
	}
	if level >= MaskOfManyFacesLevel && hasInvocation(b, FeatureMaskOfManyFaces) {
		ids = append(ids, DisguiseSelfSpell)
	}
	if hasInvocation(b, FeatureArmorOfShadows) {
		ids = append(ids, MageArmorSpell)
	}
	if hasInvocation(b, FeatureFiendishVigor) {
		ids = append(ids, FalseLifeSpell)
	}
	if hasInvocation(b, FeatureOneWithShadows) {
		ids = append(ids, InvisibilitySpell)
	}
	if hasInvocation(b, FeatureWhispersGrave) && level >= WhispersGraveLevel {
		ids = append(ids, SpeakDeadSpell)
	}
	if hasInvocation(b, FeatureOtherworldlyLeap) {
		ids = append(ids, JumpSpell)
	}
	if level >= AscendantStepLevel && hasInvocation(b, FeatureAscendantStep) {
		ids = append(ids, LevitateSpell)
	}
	if hasInvocation(b, FeatureGiftOfTheDepths) {
		ids = append(ids, WaterBreathingSpell)
	}
	return append(ids, b.Features.MysticArcanum...)
}

// warlockEntitled reports a cohort spell the Warlock can cast in some way.
func warlockEntitled(b *Build, level int, id string) bool {
	return slices.Contains(warlockCastIDs(b, level), id)
}

// WarlockAccessReason names why the Warlock can't cast the spell in the
// chosen way, or "". Mage Armor through Armor of Shadows and a Mystic Arcanum
// spell cast only their own way, at their own level, without a slot; a
// prepared spell spends a Pact Magic slot of the slot level.
func WarlockAccessReason(b *Build, level int, spell CohortSpell, choice string, slot int) string {
	prepared := warlockHasPrepared(b, level, spell.ID)
	arcanum := slices.Index(b.Features.MysticArcanum, spell.ID)
	switch {
	case choice == CohortDistantRealms:
		if spell.ID != ArcaneEyeSpell || level < DistantRealmsLevel || !hasInvocation(b, FeatureDistantRealms) || slot != 0 {
			return "Visions of Distant Realms requires Warlock level 9, the selected invocation, Arcane Eye and no spell slot."
		}
	case spell.ID == AlterSelfSpell:
		if level < MyriadFormsLevel || !hasInvocation(b, FeatureMyriadForms) || slot != 0 {
			return "Master of Myriad Forms requires the selected own level 5 Warlock invocation and no spell slot."
		}
		if _, change := AlterSelfChange(choice); !AlterSelfChoice(choice) && !change {
			return "Choose an actual Alter Self form."
		}
	case choice == CohortMistyVisions:
		if spell.ID != SilentImageSpell || level < MistyVisionsLevel || !hasInvocation(b, FeatureMistyVisions) || slot != 0 {
			return "Misty Visions requires Warlock level 2, the selected invocation, Silent Image and no spell slot."
		}
	case spell.ID == SilentImageSpell && choice == SilentImageMove && hasInvocation(b, FeatureMistyVisions):
		if slot != 0 {
			return "Moving the Silent Image spends no spell slot."
		}
	case choice == CohortMaskOfManyFaces:
		if spell.ID != DisguiseSelfSpell || level < MaskOfManyFacesLevel || !hasInvocation(b, FeatureMaskOfManyFaces) || slot != 0 {
			return "Mask of Many Faces requires Warlock level 2, the selected invocation, Disguise Self and no spell slot."
		}
	case ChainCast(choice):
		if spell.ID != FindFamiliarSpell || !hasInvocation(b, FeaturePactOfTheChain) || slot != 0 {
			return "Pact of the Chain casts only Find Familiar as a Magic action with no spell slot."
		}
		if invested := hasInvocation(b, FeatureInvestment); invested != (InvestmentChoice(choice) != "") {
			if invested {
				return "Investment of the Chain Master: choose the familiar's Fly or Swim Speed with the casting."
			}
			return "A familiar's Fly or Swim Speed of 40 feet needs Investment of the Chain Master."
		}
	case spell.ID == FindFamiliarSpell && FamiliarFollowUp(choice) && hasInvocation(b, FeaturePactOfTheChain):
		if slot != 0 {
			return "Familiar follow-up spends no slot."
		}
	case spell.ID == FindFamiliarSpell && !prepared:
		return "Choose Pact of the Chain to cast Find Familiar without a spell slot."
	case choice == CohortOtherworldlyLeap:
		if spell.ID != JumpSpell || level < InvocationMinimumLevel || !hasInvocation(b, FeatureOtherworldlyLeap) || slot != 0 {
			return "Otherworldly Leap casts only Jump for yourself with no slot."
		}
	case choice == CohortAscendantStep:
		if spell.ID != LevitateSpell || level < AscendantStepLevel || !hasInvocation(b, FeatureAscendantStep) || slot != 0 {
			return "Ascendant Step casts only Levitate on yourself, with no slot, from Warlock level 5."
		}
	case choice == CohortWhispersGrave:
		if spell.ID != SpeakDeadSpell || level < WhispersGraveLevel || !hasInvocation(b, FeatureWhispersGrave) {
			return "Whispers of the Grave requires Warlock level 7 and the chosen invocation, and casts only Speak with Dead."
		}
		if slot != 0 {
			return "Whispers of the Grave spends no spell slot."
		}
	case spell.ID == GlibnessSpell && GlibnessFollowUp(choice):
		if arcanum < 0 || slot != 0 {
			return "Glibness must be your Mystic Arcanum and its live choice spends no slot."
		}
	case arcanum >= 0 && FollowUp(choice):
		if slot != 0 {
			return "Using your live " + spell.Label + " spends no spell slot."
		}
	case spell.ID == SpeakDeadSpell && DeadFollowUp(choice):
		if level < WhispersGraveLevel || !hasInvocation(b, FeatureWhispersGrave) || slot != 0 {
			return "Whispers of the Grave needs the invocation and no slot for its live question session."
		}
	case choice == CohortShadows:
		if spell.ID != MageArmorSpell || !hasInvocation(b, FeatureArmorOfShadows) {
			return "Armor of Shadows casts only Mage Armor, for a Warlock that chose it."
		}
		if slot != spell.Level {
			return "Armor of Shadows casts Mage Armor at level 1 without a slot."
		}
	case choice == CohortVigor:
		if spell.ID != FalseLifeSpell || !hasInvocation(b, FeatureFiendishVigor) {
			return "Fiendish Vigor casts only False Life, for a Warlock that chose it."
		}
		if slot != spell.Level {
			return "Fiendish Vigor casts False Life at level 1 without a slot."
		}
	case choice == CohortOneShadows:
		if spell.ID != InvisibilitySpell || !hasInvocation(b, FeatureOneWithShadows) {
			return "One with Shadows casts only Invisibility, for a Warlock that chose it."
		}
		if slot != spell.Level {
			return "One with Shadows casts Invisibility at level 2 without a slot."
		}
	case choice == ContactPatronChoice:
		if spell.ID != ContactOtherPlaneSpell || level < ContactPatronLevel {
			return "Contact Patron requires Warlock level 9 and Contact Other Plane."
		}
		if slot != 0 && slot != spell.Level {
			return "Contact Patron casts Contact Other Plane at level 5 without a slot."
		}
		if b.Features.ContactPatronSpent > 0 {
			return "Contact Patron was used since your last Long Rest."
		}
	case choice == CohortDepths:
		if spell.ID != WaterBreathingSpell || !hasInvocation(b, FeatureGiftOfTheDepths) {
			return "Gift of the Depths casts only Water Breathing, for a Warlock that chose it."
		}
		if slot != spell.Level {
			return "Gift of the Depths casts Water Breathing at level 3 without a slot."
		}
		if b.Features.DepthsSpent > 0 {
			return "You have cast Water Breathing with Gift of the Depths since your last Long Rest."
		}
	case ArcanumCast(b, spell, choice):
		if arcanum < 0 {
			return spell.Label + " is not one of your Mystic Arcanum spells."
		}
		if slot != spell.Level {
			return fmt.Sprintf("Mystic Arcanum casts %s at level %d only, without a slot.", spell.Label, spell.Level)
		}
		if *arcanumSpent(b.Features, spell.Level) > 0 {
			return fmt.Sprintf("You have cast %s with Mystic Arcanum since your last Long Rest.", spell.Label)
		}
	case FreeCast(choice):
		return spell.Label + " has no such free casting for this caster."
	case !prepared && spell.ID == ArcaneEyeSpell:
		return "Choose Visions of Distant Realms to cast Arcane Eye without a spell slot."
	case !prepared && spell.ID == SilentImageSpell:
		return "Choose Misty Visions to cast Silent Image without a spell slot."
	case !prepared && spell.ID == DisguiseSelfSpell:
		return "Choose Mask of Many Faces to cast Disguise Self without a spell slot."
	case !prepared && spell.ID == MageArmorSpell:
		return "Armor of Shadows casts Mage Armor without a slot; choose that casting."
	case !prepared && spell.ID == FalseLifeSpell && !slices.Contains(b.Features.MysticArcanum, spell.ID):
		return "Fiendish Vigor casts False Life without a slot; choose that casting."
	case !prepared && spell.ID == InvisibilitySpell && !slices.Contains(b.Features.MysticArcanum, spell.ID):
		return "One with Shadows casts Invisibility without a slot; choose that casting."
	case spell.ID == JumpSpell && !prepared:
		return "Otherworldly Leap casts Jump without a slot; choose that casting."
	case spell.ID == LevitateSpell && !prepared:
		return "Ascendant Step casts Levitate on yourself without a slot; choose that casting."
	case spell.ID == SpeakDeadSpell && !prepared:
		return "Choose Whispers of the Grave to cast Speak with Dead, without a spell slot."
	case !prepared && spell.ID == WaterBreathingSpell && !slices.Contains(b.Features.MysticArcanum, spell.ID):
		return "Gift of the Depths casts Water Breathing without a slot; choose that casting."
	case !prepared:
		return "Mystic Arcanum casts " + spell.Label + " without a slot, once per Long Rest; choose that casting."
	}
	return ""
}

// ArcanumCast reports a casting of a Mystic Arcanum spell. Eyebite needs an
// effect chosen with every casting, and Imprisonment a prison. A Warlock has them
// only as an Arcanum, so that choice is that casting.
func ArcanumCast(b *Build, spell CohortSpell, choice string) bool {
	return choice == CohortArcanum || isWarlockCaster(b) && (spell.ID == EyebiteSpell && EyebiteChoice(choice) || spell.ID == ImprisonmentSpell && HeldAsks(spell.ID, choice))
}

// warlockChoices are the free castings a Warlock adds to a spell's choices.
func warlockChoices(b *Build, spell CohortSpell) []SpellChoice {
	var out []SpellChoice
	if spell.ID == FindFamiliarSpell && hasInvocation(b, FeaturePactOfTheChain) {
		out = append(out, chainCastChoices(hasInvocation(b, FeatureInvestment))...)
	}
	if spell.ID == JumpSpell && hasInvocation(b, FeatureOtherworldlyLeap) {
		out = append(out, SpellChoice{ID: CohortOtherworldlyLeap, Label: "Otherworldly Leap: cast Jump on yourself without a slot", Slotless: true})
	}
	if spell.ID == LevitateSpell && hasInvocation(b, FeatureAscendantStep) {
		out = append(out, SpellChoice{ID: CohortAscendantStep, Label: "Ascendant Step: rise into the air yourself, without a slot", Slotless: true})
	}
	if spell.ID == SpeakDeadSpell && hasInvocation(b, FeatureWhispersGrave) {
		out = append(out, SpellChoice{ID: CohortWhispersGrave, Label: "Whispers of the Grave: cast Speak with Dead without a spell slot", Slotless: true})
	}
	if spell.ID == ArcaneEyeSpell && hasInvocation(b, FeatureDistantRealms) {
		out = append(out, SpellChoice{ID: CohortDistantRealms, Label: "Visions of Distant Realms: cast Arcane Eye without a spell slot", Slotless: true})
		out = append(out, spell.Choices()...)
	}
	if spell.ID == AlterSelfSpell && hasInvocation(b, FeatureMyriadForms) {
		for _, c := range AlterSelfSpellChoices() {
			c.Slotless = true
			out = append(out, c)
		}
	}
	if spell.ID == SilentImageSpell && hasInvocation(b, FeatureMistyVisions) {
		out = append(out, SpellChoice{ID: CohortMistyVisions, Label: "Misty Visions: cast Silent Image without a spell slot", Slotless: true})
		out = append(out, spell.Choices()...)
	}
	if spell.ID == DisguiseSelfSpell && hasInvocation(b, FeatureMaskOfManyFaces) {
		out = append(out, SpellChoice{ID: CohortMaskOfManyFaces, Label: "Mask of Many Faces: cast Disguise Self without a spell slot", Slotless: true})
	}
	if spell.ID == MageArmorSpell && hasInvocation(b, FeatureArmorOfShadows) {
		out = append(out, SpellChoice{ID: CohortShadows, Label: "Armor of Shadows: cast on yourself at level 1 without a slot"})
	}
	if spell.ID == FalseLifeSpell && hasInvocation(b, FeatureFiendishVigor) {
		out = append(out, SpellChoice{ID: CohortVigor, Label: "Fiendish Vigor: cast on yourself at level 1 without a slot, with the dice at their maximum"})
	}
	if spell.ID == InvisibilitySpell && hasInvocation(b, FeatureOneWithShadows) {
		out = append(out, SpellChoice{ID: CohortOneShadows, Label: "One with Shadows: cast on yourself at level 2 without a slot, in Dim Light or Darkness"})
	}
	if spell.ID == WaterBreathingSpell && hasInvocation(b, FeatureGiftOfTheDepths) {
		out = append(out, SpellChoice{ID: CohortDepths, Label: "Gift of the Depths: cast at level 3 without a slot, once until a Long Rest"})
	}
	if slices.Contains(b.Features.MysticArcanum, spell.ID) && !spell.ChoiceRequired() {
		out = append(out, SpellChoice{ID: CohortArcanum, Label: fmt.Sprintf("Mystic Arcanum: cast at level %d without a slot, once until a Long Rest", spell.Level)})
	}
	return out
}

// projectWarlockCasting adds the entitled Warlock's spells to its class
// feature sheet: Charisma as the casting ability, each castable cohort spell
// with the Pact Magic slot level, their choices, and its saved concentration.
func projectWarlockCasting(sheet *CharacterSheet, b *Build, level int) error {
	if err := validateWarlockCasting(b, level); err != nil {
		return err
	}
	sheet.Spellcasting = &Spellcasting{Ability: "charisma", Modifier: sheet.Abilities["charisma"].Modifier, Spells: []Spell{}}
	slot := PactSlotLevel(level)
	ids := warlockCastIDs(b, level)
	for i, id := range ids {
		spell, cohort := CohortSpellByID(id)
		if !cohort || slices.Contains(ids[:i], id) {
			continue
		}
		prepared := warlockHasPrepared(b, level, id)
		levels := []int{}
		switch {
		case (id == ArcaneEyeSpell || id == AlterSelfSpell || id == SilentImageSpell || id == DisguiseSelfSpell) && !prepared:
		case !prepared:
			levels = append(levels, spell.Level)
		case spell.Level > 0:
			levels = append(levels, slot)
		}
		components := verbalComponents(spell)
		if spell.Somatic {
			components = append(components, "somatic")
		}
		if spell.MaterialText != "" {
			components = append(components, "material ("+spell.MaterialText+")")
		}
		choices := warlockChoices(b, spell)
		if id == ContactOtherPlaneSpell && level >= ContactPatronLevel {
			choices = append(choices, SpellChoice{ID: ContactPatronChoice, Label: "Contact Patron: contact your own patron without a slot (successful save; once per Long Rest)", Slotless: true})
		}
		if prepared {
			if id == FindFamiliarSpell {
				choices = slices.DeleteFunc(choices, func(c SpellChoice) bool { return FamiliarFollowUp(c.ID) })
			}
			choices = append(spell.Choices(), choices...)
		} else if spell.ChoiceRequired() && slices.Contains(b.Features.MysticArcanum, id) {
			// Its own choice is the Arcanum casting (ArcanumCast).
			choices = append(choices, spell.Choices()...)
		}
		sourceID := prefix + "spells/" + id
		if id == ArcaneEyeSpell && hasInvocation(b, FeatureDistantRealms) {
			sourceID = DistantRealmsSource
		}
		if id == AlterSelfSpell && hasInvocation(b, FeatureMyriadForms) {
			sourceID = MyriadFormsSource
		}
		if id == SilentImageSpell && hasInvocation(b, FeatureMistyVisions) {
			sourceID = MistyVisionsSource
		}
		if id == DisguiseSelfSpell && hasInvocation(b, FeatureMaskOfManyFaces) {
			sourceID = MaskOfManyFacesSource
		}
		if id == FindFamiliarSpell && hasInvocation(b, FeaturePactOfTheChain) {
			sourceID = PactOfTheChainSource
		}
		if id == JumpSpell && hasInvocation(b, FeatureOtherworldlyLeap) {
			sourceID = OtherworldlyLeapSource
		}
		if id == LevitateSpell && hasInvocation(b, FeatureAscendantStep) {
			sourceID = AscendantStepSource
		}
		if id == SpeakDeadSpell && hasInvocation(b, FeatureWhispersGrave) {
			sourceID = WhispersGraveSource
		}
		if id == ContactOtherPlaneSpell && level >= ContactPatronLevel {
			sourceID = ContactPatronSource
		}
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, Spell{ID: id, Label: spell.Label, Known: true, Prepared: prepared, Playable: true, Components: components, ComponentsAvailable: CohortBuildComponents(b, spell) == "", SlotLevels: levels, SourceID: sourceID, Choices: choices, ChoiceRequired: spell.ChoiceRequired() || !prepared})
	}
	for i := range sheet.Capabilities {
		if c := &sheet.Capabilities[i]; c.ID == FeatureContactPatron {
			c.Playable = true
		}
		if c := &sheet.Capabilities[i]; c.ID == FeaturePactMagic {
			c.Label, c.Playable = fmt.Sprintf("Pact Magic (Charisma; %d level %d slots, back on a Short or Long Rest)", PactSlots(level), slot), true
		}
		if c := &sheet.Capabilities[i]; c.ID == FeatureMysticArcanum {
			c.Playable = true
		}
	}
	sheet.Concentration = b.Casting.Concentration
	return nil
}

// AgonizingBlastBonus is the Charisma modifier Agonizing Blast adds to a
// damage roll of the cantrip it chose, or 0.
func AgonizingBlastBonus(sheet *CharacterSheet, spell CohortSpell) int {
	if spell.Level != 0 || sheet.Spellcasting == nil || WarlockLevel(sheet) < 1 || !HasFeature(sheet, FeatureAgonizingBlast+":"+spell.ID) {
		return 0
	}
	return sheet.Abilities["charisma"].Modifier.Value
}

// DarkOnesBlessingTempHP is the Temporary Hit Points Dark One's Blessing
// grants: the Charisma modifier plus the Warlock level, at least 1. It is 0
// for a sheet without the feature.
func DarkOnesBlessingTempHP(sheet *CharacterSheet) int {
	if !HasFeature(sheet, FeatureDarkOnesBlessing) {
		return 0
	}
	return max(1, sheet.Abilities["charisma"].Modifier.Value+WarlockLevel(sheet.all()))
}

// DarkOnesBlessingFeet is how near an enemy that someone else drops must be.
const DarkOnesBlessingFeet = 10

// DarkOnesBlessingSource is the feature's source ID.
const DarkOnesBlessingSource = darkOnesBlessingSource

// DarkOnesOwnLuckUses is the Fiend Patron Warlock's unexpended and maximum
// Dark One's Own Luck uses.
func DarkOnesOwnLuckUses(sheet *CharacterSheet) (int, int) {
	return resourceUses(sheet, FeatureDarkOnesOwnLuck)
}

// MagicalCunningReceipt is the public account of one Magical Cunning rite.
type MagicalCunningReceipt struct {
	RulesVersion string   `json:"rules_version"`
	SlotLevel    int      `json:"slot_level"`
	Regained     int      `json:"regained"`
	SlotsBefore  int      `json:"slots_before"`
	SlotsAfter   int      `json:"slots_after"`
	SlotsMaximum int      `json:"slots_maximum"`
	SourceIDs    []string `json:"source_ids"`
}

// MagicalCunningRegain is how many expended Pact Magic slots the rite
// restores: all of them, but no more than half the maximum, rounded up. With
// Eldritch Master (master) it restores every expended slot.
func MagicalCunningRegain(maximum, expended int, master bool) int {
	if master {
		return expended
	}
	return min(expended, (maximum+1)/2)
}

// MagicalCunningReason names why the Warlock can't finish Magical Cunning's
// rite now, or "". The rite restores only Pact Magic slots, so it needs one
// expended, and it needs its once-per-Long-Rest use.
func MagicalCunningReason(b *Build, sheet *CharacterSheet) string {
	if b == nil || b.Features == nil || !b.Is("warlock") || !HasFeature(sheet, FeatureMagicalCunning) {
		return fmt.Sprintf("Magical Cunning needs a Warlock of level %d or more.", MagicalCunningLevel)
	}
	if left, _ := resourceUses(sheet, FeatureMagicalCunning); left < 1 {
		return "You already performed Magical Cunning's rite; finish a Long Rest first."
	}
	if b.Features.PactSlotsSpent < 1 {
		return "No Pact Magic slot is expended, so the rite would restore nothing."
	}
	return ""
}

// UseMagicalCunning finishes the rite: it restores expended Pact Magic slots
// up to half the maximum, rounded up, or all of them with Eldritch Master, and
// spends the use until a Long Rest. It changes only b.
func UseMagicalCunning(b *Build, sheet *CharacterSheet) (*MagicalCunningReceipt, error) {
	if reason := MagicalCunningReason(b, sheet); reason != "" {
		return nil, fmt.Errorf("Magical Cunning unavailable: %s", reason)
	}
	level := WarlockLevel(sheet)
	maximum := PactSlots(level)
	master := HasFeature(sheet, FeatureEldritchMaster)
	regained := MagicalCunningRegain(maximum, b.Features.PactSlotsSpent, master)
	before := maximum - b.Features.PactSlotsSpent
	b.Features.PactSlotsSpent -= regained
	b.Features.MagicalCunningSpent = 1
	sources := []string{magicalCunningSource, pactMagicSource}
	if master {
		sources = append(sources, eldritchMasterSource)
	}
	return &MagicalCunningReceipt{RulesVersion: "srd-5.2.1", SlotLevel: PactSlotLevel(level), Regained: regained, SlotsBefore: before, SlotsAfter: before + regained, SlotsMaximum: maximum, SourceIDs: sources}, nil
}
