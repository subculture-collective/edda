package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// More Eldritch Invocations of a Warlock (SRD 5.2.1 PDF pp. 72-74;
// adapted, see Attribution). Each is a saved choice in the class feature
// fixture, listed as a capability row, that hooks into a system Edda already
// plays: Concentration saves (Eldritch Mind), a cantrip's range (Eldritch
// Spear), the pact weapon's attacks (Thirsting Blade and Lifedrinker) and a
// free False Life (Fiendish Vigor). Nothing here adds class creation or
// production eligibility.
const (
	FeatureEldritchMind     = "eldritch-mind"
	FeatureEldritchSpear    = "eldritch-spear"
	FeatureFiendishVigor    = "fiendish-vigor"
	FeatureDevilsSight      = "devils-sight"
	FeatureRepelling        = "repelling-blast"
	FeatureThirsting        = "thirsting-blade"
	FeatureLifedrinker      = "lifedrinker"
	FeatureDevouring        = "devouring-blade"
	FeatureEldritchSmite    = "eldritch-smite"
	FeatureWitchSight       = "witch-sight"
	FeatureOtherworldlyLeap = "otherworldly-leap"
	CohortOtherworldlyLeap  = FeatureOtherworldlyLeap
	OtherworldlyLeapSource  = "srd-5.2.1:character/feature/warlock/invocations/otherworldly-leap"
	FeatureWhispersGrave    = "whispers-of-the-grave"
	WhispersGraveLevel      = 7
	CohortWhispersGrave     = "whispers"
	WhispersGraveSource     = prefix + "warlock/invocations/whispers-of-the-grave"
	// Ascendant Step casts Levitate on yourself without a slot. Its choice is a way to
	// cast the spell: LiftChoice reads it as FloatSelf.
	FeatureAscendantStep = "ascendant-step"
	AscendantStepLevel   = 5
	CohortAscendantStep  = FeatureAscendantStep
	AscendantStepSource  = prefix + "warlock/invocations/ascendant-step"

	// CohortVigor casts False Life on yourself without a slot (Fiendish Vigor).
	CohortVigor = "vigor"

	// EldritchMindAdvantage labels the Advantage Eldritch Mind gives.
	EldritchMindAdvantage = "Eldritch Mind"

	eldritchMindSource  = prefix + "warlock/invocations/eldritch-mind"
	eldritchSpearSource = prefix + "warlock/invocations/eldritch-spear"
	fiendishVigorSource = prefix + "warlock/invocations/fiendish-vigor"
	devilsSightSource   = prefix + "warlock/invocations/devils-sight"
	repellingSource     = prefix + "warlock/invocations/repelling-blast"
	thirstingSource     = prefix + "warlock/invocations/thirsting-blade"
	lifedrinkerSource   = prefix + "warlock/invocations/lifedrinker"
	devouringSource     = prefix + "warlock/invocations/devouring-blade"
	eldritchSmiteSource = prefix + "warlock/invocations/eldritch-smite"
	witchSightSource    = prefix + "warlock/invocations/witch-sight"

	// EldritchSpearFeetPerLevel is the range Eldritch Spear adds for each
	// Warlock level, and EldritchSpearMinimumFeet the printed range a cantrip
	// needs for it.
	EldritchSpearFeetPerLevel = 30
	EldritchSpearMinimumFeet  = 10
	// DevilsSightFeet is how far Devil's Sight sees normally in Dim Light and
	// Darkness.
	DevilsSightFeet = 120
	// RepellingBlastFeet is how far a hit pushes a Large or smaller creature.
	RepellingBlastFeet = 10
	// ThirstingBladeLevel and LifedrinkerLevel are the Warlock levels they need.
	ThirstingBladeLevel = 5
	LifedrinkerLevel    = 9
	// EldritchSmiteLevel, DevouringBladeLevel and WitchSightLevel are the
	// Warlock levels Eldritch Smite, Devouring Blade and Witch Sight need.
	EldritchSmiteLevel  = 5
	DevouringBladeLevel = 12
	WitchSightLevel     = 15
	// WitchSightFeet is the range of Witch Sight's Truesight.
	WitchSightFeet = 30
	// EldritchSmiteDie is the extra damage die; the smite rolls one plus one
	// for each level of the expended Pact Magic slot.
	EldritchSmiteDie = 8
	// InvocationMinimumLevel is the Warlock level the invocations of level 2 need.
	InvocationMinimumLevel = 2
	// LifedrinkerDie is the extra damage die.
	LifedrinkerDie = 6
)

// LifedrinkerTypes are the damage types Lifedrinker can choose.
var LifedrinkerTypes = []string{"necrotic", "psychic", "radiant"}

// invocationLevels is the Warlock level each simple invocation needs.
var invocationLevels = map[string]int{
	FeatureOtherworldlyLeap: InvocationMinimumLevel, FeatureAscendantStep: AscendantStepLevel,
	FeatureEldritchSpear: InvocationMinimumLevel, FeatureFiendishVigor: InvocationMinimumLevel, FeatureDevilsSight: InvocationMinimumLevel,
	FeatureRepelling: InvocationMinimumLevel, FeatureThirsting: ThirstingBladeLevel, FeatureLifedrinker: LifedrinkerLevel,
	FeatureEldritchSmite: EldritchSmiteLevel, FeatureDevouring: DevouringBladeLevel, FeatureWitchSight: WitchSightLevel,
	FeatureWhispersGrave: WhispersGraveLevel, FeatureOneWithShadows: OneWithShadowsLevel, FeatureGiftOfTheDepths: GiftOfTheDepthsLevel, FeatureGiftOfTheProtectors: GiftOfTheProtectorsLevel, FeatureInvestment: InvestmentLevel,
}

// moreInvocationReason names why a Warlock can't hold one of these
// invocations, or "" (ok is false for another invocation). A needed pact
// invocation is one the Warlock already holds.
func moreInvocationReason(b *Build, level int, invocation string) (reason string, ok bool) {
	id, choice, _ := strings.Cut(invocation, ":")
	switch id {
	case FeatureOtherworldlyLeap, FeatureAscendantStep, FeatureWhispersGrave, FeatureEldritchMind, FeatureDevilsSight, FeatureFiendishVigor, FeatureThirsting, FeatureDevouring, FeatureEldritchSmite, FeatureWitchSight, FeatureOneWithShadows, FeatureGiftOfTheDepths, FeatureGiftOfTheProtectors, FeatureInvestment:
		if choice != "" {
			return fmt.Sprintf("Eldritch Invocation %q takes no choice.", invocation), true
		}
	case FeatureEldritchSpear, FeatureRepelling:
		if !agonizingCantrip(choice) {
			return fmt.Sprintf("%s needs a Warlock cantrip that deals damage, not %q.", invocationName(id), choice), true
		}
		if !isWarlockCaster(b) || !slices.Contains(b.Casting.SpellCohort.Spells, choice) {
			return fmt.Sprintf("%s needs a cantrip you know; %q is not one of yours.", invocationName(id), choice), true
		}
	case FeatureLifedrinker:
		if !slices.Contains(LifedrinkerTypes, choice) {
			return "Lifedrinker deals Necrotic, Psychic or Radiant damage.", true
		}
	default:
		return "", false
	}
	if need := invocationLevels[id]; level < need {
		return fmt.Sprintf("%s needs Warlock level %d.", invocationName(id), need), true
	}
	if id == FeatureOtherworldlyLeap && !isWarlockCaster(b) {
		return "Otherworldly Leap needs Pact Magic.", true
	}
	if id == FeatureAscendantStep && !isWarlockCaster(b) {
		return "Ascendant Step needs Pact Magic.", true
	}
	if id == FeatureWhispersGrave && !isWarlockCaster(b) {
		return "Whispers of the Grave needs Pact Magic.", true
	}
	if id == FeatureFiendishVigor && !isWarlockCaster(b) {
		return "Fiendish Vigor needs Pact Magic.", true
	}
	if id == FeatureOneWithShadows && !isWarlockCaster(b) {
		return "One with Shadows needs Pact Magic.", true
	}
	if need := invocationRequires[id]; need != "" && !slices.ContainsFunc(b.Features.Invocations, func(have string) bool { return invocationID(have) == need }) {
		return fmt.Sprintf("%s needs the %s invocation.", invocationName(id), need), true
	}
	return "", true
}

// invocationName is an invocation's name for a refusal.
func invocationName(id string) string {
	return map[string]string{FeatureOtherworldlyLeap: "Otherworldly Leap", FeatureAscendantStep: "Ascendant Step", FeatureWhispersGrave: "Whispers of the Grave", FeatureEldritchSpear: "Eldritch Spear", FeatureRepelling: "Repelling Blast", FeatureFiendishVigor: "Fiendish Vigor", FeatureDevilsSight: "Devil’s Sight", FeatureThirsting: "Thirsting Blade", FeatureLifedrinker: "Lifedrinker", FeatureEldritchMind: "Eldritch Mind", FeatureDevouring: "Devouring Blade", FeatureEldritchSmite: "Eldritch Smite", FeatureWitchSight: "Witch Sight", FeatureOneWithShadows: "One with Shadows", FeatureGiftOfTheDepths: "Gift of the Depths", FeatureGiftOfTheProtectors: "Gift of the Protectors", FeatureInvestment: "Investment of the Chain Master"}[id]
}

// projectMoreInvocation adds the capability row of one of these invocations.
func projectMoreInvocation(sheet *CharacterSheet, b *Build, invocation string) {
	id, choice, _ := strings.Cut(invocation, ":")
	label := choice
	if listed, ok := WarlockListSpell(choice); ok {
		label = listed.Name
	}
	add := func(text, source string) {
		sheet.Capabilities = append(sheet.Capabilities, Capability{invocation, text, source, true})
	}
	switch id {
	case FeatureEldritchMind:
		add("Eldritch Mind (Advantage on Constitution saving throws to maintain Concentration)", eldritchMindSource)
	case FeatureEldritchSpear:
		add("Eldritch Spear ("+label+": its range of 10 feet or more grows by 30 feet for each Warlock level)", eldritchSpearSource)
	case FeatureFiendishVigor:
		add("Fiendish Vigor (cast False Life on yourself at level 1 without a slot, its dice at their maximum)", fiendishVigorSource)
	case FeatureDevilsSight:
		add("Devil’s Sight (see normally in Dim Light and Darkness, magical or not, within 120 feet)", devilsSightSource)
	case FeatureRepelling:
		add("Repelling Blast ("+label+": a hit pushes a Large or smaller creature up to 10 feet straight away)", repellingSource)
	case FeatureThirsting:
		add("Thirsting Blade (attack twice with your pact weapon when you take the Attack action)", thirstingSource)
	case FeatureLifedrinker:
		add("Lifedrinker (once per turn a pact weapon hit deals 1d6 more "+damageLabel(choice)+" damage; you may spend a Hit Die to heal)", lifedrinkerSource)
	case FeatureDevouring:
		add("Devouring Blade (Thirsting Blade's Extra Attack makes two extra attacks with your pact weapon: three in all)", devouringSource)
	case FeatureEldritchSmite:
		add("Eldritch Smite (once per turn on a pact weapon hit, expend a Pact Magic slot: 1d8 Force damage plus 1d8 per slot level, and you may knock a Huge or smaller target Prone)", eldritchSmiteSource)
	case FeatureOtherworldlyLeap:
		add("Otherworldly Leap (cast Jump on yourself without a slot)", OtherworldlyLeapSource)
	case FeatureAscendantStep:
		add("Ascendant Step (cast Levitate on yourself without a slot)", AscendantStepSource)
	case FeatureWhispersGrave:
		add("Whispers of the Grave (cast Speak with Dead without a spell slot)", WhispersGraveSource)
	case FeatureOneWithShadows:
		add("One with Shadows (while in Dim Light or Darkness, cast Invisibility on yourself without a slot)", oneWithShadowsSource)
	case FeatureGiftOfTheDepths:
		add("Gift of the Depths (breathe underwater; Swim Speed equal to your Speed; cast Water Breathing once without a slot until a Long Rest)", giftOfTheDepthsSource)
		speed := sheet.Speed
		if speed == nil {
			speed = rangerSpeed(b, 0, sheet.HP.Value)
		}
		sheet.Speed, sheet.SwimSpeed = speed, GiftOfTheDepthsSpeed(speed.Value)
	case FeatureInvestment:
		add("Investment of the Chain Master (your Pact of the Chain familiar gains a 40-foot Fly or Swim Speed, attacks on your Bonus Action command and can take Resistance with your Reaction)", investmentSource)
	case FeatureWitchSight:
		add("Witch Sight (Truesight 30 feet)", witchSightSource)
		sheet.Senses = append(sheet.Senses, SheetSense{ID: TruesightSense, Label: "Truesight (Witch Sight)", Feet: WitchSightFeet, Source: witchSightSource})
	}
}

// moreInvocationGrants adds the grants of one of these invocations.
func moreInvocationGrants(add func(kind, id string), invocation string) {
	id, choice, _ := strings.Cut(invocation, ":")
	switch id {
	case FeatureEldritchSpear, FeatureRepelling:
		add("cantrip-rider", choice)
	case FeatureAscendantStep:
		add("spell", LevitateSpell)
	case FeatureWhispersGrave:
		add("spell", SpeakDeadSpell)
	case FeatureFiendishVigor:
		add("spell", FalseLifeSpell)
	case FeatureLifedrinker:
		add("damage-type", choice)
	}
}

// EldritchSpearBonus is the range Eldritch Spear adds to a Warlock cantrip of
// 10 feet or more that it chose: 30 feet for each Warlock level, never total
// level. Another cantrip, a leveled spell and a shorter range gain nothing.
func EldritchSpearBonus(sheet *CharacterSheet, spell CohortSpell, rangeFeet int) int {
	if spell.Level != 0 || rangeFeet < EldritchSpearMinimumFeet || !HasFeature(sheet, FeatureEldritchSpear+":"+spell.ID) {
		return 0
	}
	return EldritchSpearFeetPerLevel * WarlockLevel(sheet)
}

// EldritchMindApplies reports a Constitution saving throw to maintain
// Concentration by a Warlock with Eldritch Mind. No other ability, ordinary
// save or other save gets it.
func EldritchMindApplies(sheet *CharacterSheet, check Check) bool {
	return check.Kind == SavingThrow && check.Ability == "constitution" && check.Concentration && HasFeature(sheet, FeatureEldritchMind)
}

// WarlockFocus names what serves the Warlock as a Spellcasting Focus beyond the
// fixture's own focus flag: its bonded pact weapon while the bond lasts (Pact
// of the Blade) and its Book of Shadows (Pact of the Tome), or "". Another
// item, a book of another Warlock and a lost bond give nothing.
func WarlockFocus(b *Build) string {
	switch {
	case hasInvocation(b, FeaturePactOfTheBlade) && b.Features.PactWeapon != "":
		return "pact weapon"
	case func() bool { _, ok := warlockTome(b); return ok }():
		return BookOfShadows
	}
	return ""
}

// CohortBuildComponents names the component a cohort cast lacks, or "": the
// shared adapter's answer with the Warlock's pact weapon and Book of Shadows
// counted as Spellcasting Foci. A focus covers only a Material component with
// no stated cost that the spell doesn't consume.
func CohortBuildComponents(b *Build, spell CohortSpell) string {
	casting := *b.Casting
	if isWarlockCaster(b) && WarlockFocus(b) != "" {
		casting.Focus = true
	}
	return casting.CohortComponents(spell)
}

// LifedrinkerType is the damage type the Warlock's Lifedrinker deals, or "".
func LifedrinkerType(sheet *CharacterSheet) string {
	for _, damageType := range LifedrinkerTypes {
		if HasFeature(sheet, FeatureLifedrinker+":"+damageType) {
			return damageType
		}
	}
	return ""
}

// LifedrinkerReason names why a hit gets no Lifedrinker damage, or "": it needs
// the invocation, a hit with the bonded pact weapon and once per turn on the
// Warlock's own turn.
func LifedrinkerReason(sheet *CharacterSheet, pactWeapon bool, r *AttackReceipt, ownTurn, usedThisTurn bool) string {
	switch {
	case LifedrinkerType(sheet) == "":
		return "Lifedrinker needs a Warlock of level 9 or higher that chose it."
	case !pactWeapon:
		return "Lifedrinker works only with your bonded pact weapon."
	case !ownTurn:
		return "Lifedrinker works only on your own turn."
	case usedThisTurn:
		return "Lifedrinker was already used this turn."
	case r == nil || r.Outcome == "miss":
		return "Lifedrinker needs a hit."
	}
	return ""
}

// ApplyLifedrinker rolls Lifedrinker's 1d6 as a separate damage part of the
// chosen type, two dice on a Critical Hit. Like the other extra parts it is not
// added to r.Damage.
func ApplyLifedrinker(sheet *CharacterSheet, r *AttackReceipt, dice Dice) error {
	before := r.Damage
	extra, err := rollExtra(r, LifedrinkerDie, 1, dice)
	if err != nil {
		return err
	}
	r.Damage = before
	extra.DamageType = LifedrinkerType(sheet)
	r.Lifedrinker = extra
	r.SourceIDs = append(r.SourceIDs, lifedrinkerSource)
	return nil
}

// LifedrinkerHeal is what a spent Hit Die restores: its roll plus the
// Constitution modifier, at least 1.
func LifedrinkerHeal(die, constitution int) int { return max(1, die+constitution) }

// HitDiceLeft is the unspent Hit Dice on a sheet.
func HitDiceLeft(sheet *CharacterSheet) int {
	left := 0
	for _, r := range sheet.Resources {
		if r.ID == "hit-dice" || strings.HasPrefix(r.ID, "hit-dice-d") {
			left += r.Current
		}
	}
	return left
}

// ThirstingAttacks is how many attacks Thirsting Blade lets the Attack action
// make with the bonded pact weapon: two, with the invocation and a bond, and
// three when Devouring Blade replaces its one extra attack with two; else 1.
func ThirstingAttacks(sheet *CharacterSheet) int {
	if !HasFeature(sheet, FeatureThirsting) || !slices.ContainsFunc(sheet.Capabilities, func(c Capability) bool {
		return strings.HasPrefix(c.ID, FeaturePactOfTheBlade+":") && c.Playable
	}) {
		return 1
	}
	if HasFeature(sheet, FeatureDevouring) {
		return 3
	}
	return 2
}

// ThirstingOnly reports that Thirsting Blade (with Devouring Blade, its
// replacement) alone gives the Warlock its extra attacks. Another feature's
// Extra Attack applies to every weapon and doesn't stack with it, so then the
// pact weapon rule is moot.
func ThirstingOnly(sheet *CharacterSheet) bool {
	other := max(FighterAttacks(sheet), RangerAttacks(sheet), BarbarianAttacks(sheet), PaladinAttacks(sheet))
	return ThirstingAttacks(sheet) > 1 && other < 2 && !(IsMonkFixture(sheet) && HasFeature(sheet, FeatureExtraAttack))
}

// EldritchSmiteReason names why a hit gets no Eldritch Smite, or "": it needs
// the invocation, a hit with the bonded pact weapon on the Warlock's own turn,
// once per turn, and an unexpended Pact Magic slot.
func EldritchSmiteReason(sheet *CharacterSheet, pactWeapon bool, r *AttackReceipt, ownTurn, usedThisTurn bool) string {
	switch {
	case !HasFeature(sheet, FeatureEldritchSmite):
		return "Eldritch Smite needs a Warlock of level 5 or higher that chose it."
	case !pactWeapon:
		return "Eldritch Smite works only with your bonded pact weapon."
	case !ownTurn:
		return "Eldritch Smite works only on your own turn."
	case usedThisTurn:
		return "Eldritch Smite was already used this turn."
	case r == nil || r.Outcome == "miss":
		return "Eldritch Smite needs a hit."
	}
	if PactMagicLeft(sheet) < 1 {
		return "Eldritch Smite expends a Pact Magic slot, and none is left."
	}
	return ""
}

// EldritchSmiteDice is how many d8 the smite rolls with a Pact Magic slot of
// slotLevel: one plus one for each slot level.
func EldritchSmiteDice(slotLevel int) int { return 1 + slotLevel }

// ApplyEldritchSmite rolls the smite's Force damage as a separate damage part:
// one d8 plus one per level of the Pact Magic slot, doubled on a Critical Hit.
// It records the slot level; the caller expends the slot. Like the other
// extra parts it is not added to r.Damage.
func ApplyEldritchSmite(sheet *CharacterSheet, r *AttackReceipt, dice Dice) error {
	slot := PactSlotLevel(WarlockLevel(sheet))
	if slot < 1 {
		return fmt.Errorf("Eldritch Smite needs a Pact Magic slot")
	}
	before := r.Damage
	extra, err := rollExtra(r, EldritchSmiteDie, EldritchSmiteDice(slot), dice)
	if err != nil {
		return err
	}
	r.Damage = before
	extra.DamageType = "force"
	r.EldritchSmite, r.EldritchSmiteSlot = extra, slot
	r.SourceIDs = append(r.SourceIDs, eldritchSmiteSource, pactMagicSource)
	return nil
}

// EldritchSmiteProneSize reports a creature size Eldritch Smite may knock
// Prone: Huge or smaller.
func EldritchSmiteProneSize(size string) bool {
	return slices.Contains([]string{"tiny", "small", "medium", "large", "huge"}, size)
}
