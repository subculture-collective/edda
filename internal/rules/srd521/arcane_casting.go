package srd521

import (
	"fmt"
	"slices"
)

// Arcane casting (SRD 5.2.1 PDF pp. 64-69 and 77-79 and 104-106; adapted, see
// Attribution): the isolated class feature Sorcerer and Wizard cast cohort
// spells through the spell cohort path. A Sorcerer casts with Charisma and a
// Wizard with Intelligence, each from its own slot table and slot ledger. The
// entitlement is `casting.spell_cohort` with ArcaneCastProfile beside the class
// feature fixture: a Sorcerer names its prepared cohort spells there, a Wizard
// casts from its saved spellbook. A spell is castable when the cohort has it
// (CohortSpellByID) and the class list prints it; adding a cohort spell adds it
// to both classes whose list names it.
const (
	ArcaneCastProfile = "arcane-cast-isolated-v1"

	// CohortMastery casts a Spell Mastery spell at its own level with no slot;
	// CohortSignature casts a Signature Spell at level 3 with no slot, once per
	// Short or Long Rest for each spell.
	CohortMastery   = "mastery"
	CohortSignature = "signature"
	// CohortNatural casts a Circle of the Land Druid's prepared Circle spell
	// at its own level with no slot (druid_circle.go).
	CohortNatural      = "natural"
	SignatureSlotLevel = 3

	// FlexibleToPoints expends one slot for Sorcery Points (no action);
	// FlexibleToSlot spends Sorcery Points to create one slot (Bonus Action).
	FlexibleToPoints = "flexible-casting-points"
	FlexibleToSlot   = "flexible-casting-slot"

	// ResourceSignatureFirst and ResourceSignatureSecond are the free casts
	// of the first and second Signature Spell.
	ResourceSignatureFirst  = "signature-first"
	ResourceSignatureSecond = "signature-second"

	createdSlotMaxLevel = 5
	createdSlotsMax     = 10
	signatureSource     = prefix + "wizard/signature-spells"
	spellMasterySource  = prefix + "wizard/spell-mastery"
	ritualAdeptSource   = prefix + "wizard/ritual-adept"
)

// sorcererCantrips is the Sorcerer table's Cantrips column.
func sorcererCantrips(level int) int {
	switch {
	case level >= 10:
		return 6
	case level >= 4:
		return 5
	}
	return 4
}

// createdSlotCosts is the Creating Spell Slots table (PDF p. 66): the Sorcery
// Point cost and minimum Sorcerer level of a created slot of each level.
var createdSlotCosts = [createdSlotMaxLevel]struct{ points, minLevel int }{{2, 2}, {3, 3}, {5, 5}, {6, 7}, {7, 9}}

// CreatedSlotCost is the Sorcery Point cost and minimum Sorcerer level of a
// created slot, or zeros for a level that cannot be created.
func CreatedSlotCost(level int) (points, minLevel int) {
	if level < 1 || level > createdSlotMaxLevel {
		return 0, 0
	}
	return createdSlotCosts[level-1].points, createdSlotCosts[level-1].minLevel
}

// FreeCast reports a choice that casts a leveled spell without a slot.
func FreeCast(choice string) bool {
	return choice == CohortOtherworldlyLeap || choice == CohortDistantRealms || choice == CohortMistyVisions || choice == CohortMaskOfManyFaces || ChainCast(choice) || WildCompanionShapeCast(choice) || choice == CohortWhispersGrave || choice == ContactPatronChoice || choice == CohortMastery || choice == CohortSignature || choice == CohortFavoredEnemy || choice == CohortPaladinSmite || choice == CohortNatural || choice == CohortIntervention || choice == CohortShadows || choice == CohortVigor || choice == CohortOneShadows || choice == CohortDepths || choice == CohortArcanum || isInitiateChoice(choice) || FaithfulSteedChoice(choice)
}

// isArcaneCaster reports a class feature Sorcerer or Wizard with the cast
// entitlement.
func isArcaneCaster(b *Build) bool {
	return b != nil && b.Features != nil && (b.Class == "sorcerer" || b.Class == "wizard") && b.Casting != nil && b.Casting.SpellCohort != nil
}

// arcaneAbility is the class's spellcasting ability.
func arcaneAbility(class string) string {
	if class == "wizard" {
		return "intelligence"
	}
	return "charisma"
}

// classListSpell is the spell's printed entry on the caster's class list.
func classListSpell(class, id string) (WizardSpell, bool) {
	if class == "wizard" {
		return WizardListSpell(id)
	}
	return SorcererListSpell(id)
}

// validateArcaneCasting checks the cast entitlement of a class feature
// Sorcerer or Wizard of this level. The slots live in the feature ledger, so
// the entitlement holds none. A Sorcerer's spells are distinct cohort spells
// on its list within the table's Cantrips and Prepared Spells counts, of a
// level it has slots for; a Wizard's come from its spellbook.
func validateArcaneCasting(b *Build, level int) error {
	c := b.Casting
	f := c.SpellCohort
	other := *c
	other.SpellCohort, other.Concentration, other.Verbal, other.Somatic, other.Focus = nil, nil, false, false, false
	if !isArcaneCaster(b) || f.Profile != ArcaneCastProfile || !f.Entitled || f.Slots != [9]int{} || f.Bond != nil || other != (CastingBuild{}) {
		return fmt.Errorf("invalid arcane cast entitlement")
	}
	if b.Class == "wizard" && len(f.Spells) != 0 {
		return fmt.Errorf("a Wizard casts from its spellbook")
	}
	// These Wizards acquire their focus through inventory. Only the held-item
	// check during a cast can supply it, never a saved fixture flag.
	if b.Class == "wizard" && (b.Multiclass != nil || b.Features.WizardTraining) && c.Focus {
		return fmt.Errorf("a Wizard must hold an eligible focus or their own spellbook")
	}
	slots := FullCasterSlots(level)
	always := sorcererAlwaysPrepared(b, level)
	cantrips, leveled := 0, 0
	for i, id := range f.Spells {
		_, cohort := CohortSpellByID(id)
		listed, onList := SorcererListSpell(id)
		if !cohort || slices.Contains(f.Spells[:i], id) {
			return fmt.Errorf("invalid prepared Sorcerer spell %q", id)
		}
		// A Draconic Spells spell is always prepared and outside both counts.
		if slices.Contains(always, id) {
			continue
		}
		if !onList || (listed.Level > 0 && slots[listed.Level-1] == 0) {
			return fmt.Errorf("invalid prepared Sorcerer spell %q", id)
		}
		if listed.Level == 0 {
			cantrips++
		} else {
			leveled++
		}
	}
	if cantrips > sorcererCantrips(level) || leveled > sorcererPrepared[level-1] {
		return fmt.Errorf("too many prepared Sorcerer spells")
	}
	if c.Concentration != nil && !validCohortConcentration(c.Concentration) {
		return fmt.Errorf("invalid saved concentration")
	}
	if !f.validWave3() {
		return fmt.Errorf("invalid saved spell effects")
	}
	return nil
}

// arcaneAccess reports whether the caster has a cohort spell prepared (a known
// cantrip counts) and whether a Wizard's spellbook holds it.
func arcaneAccess(b *Build, level int, id string) (prepared, inBook bool) {
	if b.Class == "sorcerer" {
		return slices.Contains(b.Casting.SpellCohort.Spells, id) || slices.Contains(sorcererAlwaysPrepared(b, level), id), false
	}
	book := b.Features.Spellbook
	if book == nil {
		return false, false
	}
	prepared = slices.Contains(book.Cantrips, id) || slices.Contains(book.Prepared, id) || slices.Contains(book.Mastery, id) || slices.Contains(book.Signature, id)
	return prepared, slices.Contains(book.Book, id)
}

// CohortEntitled reports a cohort spell the caster can cast in some way: an
// entitled Cleric spell, a prepared Sorcerer or Wizard spell, or a Ritual in a
// Wizard's spellbook.
func CohortEntitled(b *Build, id string) bool { return CohortEntitledAt(b, 0, id) }

// CohortEntitledAt is CohortEntitled for a caster of this class level: a
// Circle of the Land Druid's land spells are always prepared at their levels.
func CohortEntitledAt(b *Build, level int, id string) bool {
	spell, ok := CohortSpellByID(id)
	if !ok || b == nil || b.Casting == nil || b.Casting.SpellCohort == nil {
		return false
	}
	if id == DimensionDoorSpell && (!isSorcererCaster(b) || level < 7) {
		return false
	}
	if id == TeleportCircleSpell && !slices.Contains([]string{"bard", "sorcerer", "wizard"}, b.Class) {
		return false
	}
	if id == MisleadSpell && !slices.Contains([]string{"bard", "warlock", "wizard"}, b.Class) {
		return false
	}
	if id == ClairvoyanceSpell && !slices.Contains([]string{"bard", "cleric", "sorcerer", "wizard"}, b.Class) {
		return false
	}
	if (id == DancingLightsSpell || id == MageHandSpell) && !isArcaneCaster(b) {
		return false
	}
	if id == ArcaneSwordSpell && b.Class != "wizard" && b.Class != "bard" {
		return false
	}
	if id == HallucinatoryTerrainSpell && !slices.Contains([]string{"bard", "druid", "warlock", "wizard"}, b.Class) {
		return false
	}
	if id == TrueStrikeSpell && (!isSorcererCaster(b) || level < 1 || level > 20) {
		return false
	}
	if id == SummonDragonSpell && (b.Class != "sorcerer" || !isSorcererCaster(b) || level < 9 || !slices.Contains(sorcererAlwaysPrepared(b, level), id)) {
		return false
	}
	if id == ScryingSpell && !slices.Contains([]string{"bard", "cleric", "druid", "warlock", "wizard"}, b.Class) {
		return false
	}
	if id == PrivateSanctumSpell && (b.Class != "wizard" || !isArcaneCaster(b)) {
		return false
	}
	if id == ProgrammedIllusionSpell && b.Class != "bard" && b.Class != "wizard" {
		return false
	}
	if id == MagicMouthSpell && b.Class != "wizard" && b.Class != "bard" {
		return false
	}
	if id == InstantSummonsSpell && b.Class != "wizard" {
		return false
	}
	if id == GlibnessSpell && b.Class != "bard" && b.Class != "warlock" {
		return false
	}
	if id == SpeakDeadSpell && b.Class != "wizard" && b.Class != "cleric" && b.Class != "bard" && !(isWarlockCaster(b) && level >= WhispersGraveLevel && hasInvocation(b, FeatureWhispersGrave)) {
		return false
	}
	if id == IllusoryScriptSpell && !slices.Contains([]string{"bard", "warlock", "wizard"}, b.Class) {
		return false
	}
	if id == ContactOtherPlaneSpell && b.Class != "wizard" && b.Class != "warlock" {
		return false
	}
	if id == IdentifySpell && b.Class != "bard" && b.Class != "wizard" {
		return false
	}
	if id == LegendLoreSpell && !(b.Class == "bard" || b.Class == "cleric" || b.Class == "wizard" || (b.Class == "sorcerer" && level >= 9 && isSorcererCaster(b))) {
		return false
	}
	if id == SendingSpell && (!isArcaneCaster(b) || b.Class != "wizard") {
		return false
	}
	if id == MessageSpell {
		class, ok := cohortClassOf(b)
		return ok && class.id == "ranger" && level >= 2 && b.Casting.SpellCohort.DruidicWarrior && slices.Contains(b.Casting.SpellCohort.Spells, id)
	}
	if id == MagicAuraSpell && (!isArcaneCaster(b) || b.Class != "wizard") {
		return false
	}
	if id == CommuneNatureSpell && !((b.Class == "ranger" && level >= 17 && isCohortBuild(b)) || (b.Class == "druid" && level >= 9 && isDruidCaster(b))) {
		return false
	}
	if id == ShieldOfFaithSpell && !isPaladinCaster(b) && !isClericCaster(b) {
		return false
	}
	if (id == DivineSmiteSpell || id == DivineFavorSpell || id == SearingSmiteSpell || id == ShiningSmiteSpell) && !isPaladinCaster(b) {
		return false
	}
	// Magic Initiate's spells are always prepared, for every class.
	if initiateHolds(b, id) {
		return true
	}
	if isWarlockCaster(b) {
		return warlockEntitled(b, level, id)
	}
	if !isArcaneCaster(b) {
		return slices.Contains(b.Casting.SpellCohort.Spells, id) || (isDruidCaster(b) && slices.Contains(druidPreparedGrants(b, level), id)) || (id == FindFamiliarSpell && hasWildCompanion(b, level)) || (isClericCaster(b) && slices.Contains(clericAlwaysPrepared(b, level), id)) || (isBardCaster(b) && slices.Contains(bardAlwaysPrepared(b, level), id)) || (isPaladinCaster(b) && (slices.Contains(b.Features.BlessedCantrips, id) || slices.Contains(paladinAlwaysPrepared(b, level), id))) || (isRangerCaster(b) && id == HuntersMarkSpell)
	}
	// A Draconic Spells spell counts as a Sorcerer spell, listed or not.
	if _, listed := classListSpell(b.Class, id); !listed && !slices.Contains(sorcererAlwaysPrepared(b, level), id) {
		return false
	}
	prepared, inBook := arcaneAccess(b, level, id)
	return prepared || (inBook && spell.Ritual)
}

// CohortAccessReason names why the caster can't cast the spell in the chosen
// way at that level, or "". An unprepared Wizard book spell casts only as a
// Ritual (Ritual Adept; the fixture's book is always at hand to read). Spell
// Mastery and Signature Spells cast at their fixed level without a slot; a
// higher level spends a slot as an ordinary casting.
func CohortAccessReason(b *Build, spell CohortSpell, choice string, slot int) string {
	return CohortAccessReasonAt(b, 0, spell, choice, slot)
}

// CohortAccessReasonAt is CohortAccessReason for a caster of this class level.
func CohortAccessReasonAt(b *Build, level int, spell CohortSpell, choice string, slot int) string {
	if FaithfulSteedChoice(choice) {
		return FaithfulSteedAccessReason(b, level, spell, slot)
	}
	if ChainCast(choice) && (!isWarlockCaster(b) || spell.ID != FindFamiliarSpell || !hasInvocation(b, FeaturePactOfTheChain)) {
		return "Pact of the Chain requires the chosen invocation and casts only Find Familiar."
	}
	if WildCompanionCast(choice) || (isDruidCaster(b) && spell.ID == FindFamiliarSpell) {
		return wildCompanionAccessReason(b, level, spell, choice, slot)
	}
	if choice == CohortDistantRealms && (!isWarlockCaster(b) || level < DistantRealmsLevel || spell.ID != ArcaneEyeSpell || !hasInvocation(b, FeatureDistantRealms)) {
		return "Visions of Distant Realms requires Warlock level 9 and the selected invocation."
	}
	if choice == CohortMistyVisions && (!isWarlockCaster(b) || level < MistyVisionsLevel || spell.ID != SilentImageSpell || !hasInvocation(b, FeatureMistyVisions)) {
		return "Misty Visions requires Warlock level 2 and the selected invocation."
	}
	if choice == CohortMaskOfManyFaces && (!isWarlockCaster(b) || level < MaskOfManyFacesLevel || spell.ID != DisguiseSelfSpell || !hasInvocation(b, FeatureMaskOfManyFaces)) {
		return "Mask of Many Faces requires Warlock level 2 and the selected invocation."
	}
	if choice == CohortOtherworldlyLeap && (!isWarlockCaster(b) || level < InvocationMinimumLevel || spell.ID != JumpSpell || !hasInvocation(b, FeatureOtherworldlyLeap)) {
		return "Otherworldly Leap is not available to this caster."
	}
	if choice == CohortWhispersGrave && (!isWarlockCaster(b) || level < WhispersGraveLevel || spell.ID != SpeakDeadSpell || !hasInvocation(b, FeatureWhispersGrave)) {
		return "Whispers of the Grave requires Warlock level 7 and the chosen invocation, and casts only Speak with Dead."
	}
	if choice == ContactPatronChoice && (!isWarlockCaster(b) || level < ContactPatronLevel || spell.ID != ContactOtherPlaneSpell) {
		return "Contact Patron requires Warlock level 9 and Contact Other Plane."
	}
	if spell.ID == MessageSpell {
		class, ok := cohortClassOf(b)
		if !ok || class.id != "ranger" || level < 2 || !b.Casting.SpellCohort.DruidicWarrior {
			return "Message needs the isolated Ranger Druidic Warrior source."
		}
	}
	if spell.ID == IllusoryScriptSpell && choice == ScriptDismiss {
		if slot != 0 || !CohortEntitledFor(b, level, spell, choice) {
			return "Only the original caster can dismiss a live Illusory Script without a slot."
		}
		return ""
	}

	if !CohortEntitledFor(b, level, spell, choice) {
		if choice == CohortIntervention {
			return DivineInterventionReason(b, level, spell, slot)
		}
		return spell.Label + " is not available to this caster."
	}
	if spell.ID == TeleportCircleSpell && choice == TeleportCircleStudy {
		if slot != 0 {
			return "Studying sigils spends no spell slot."
		}
		return ""
	}
	if spell.ID == SummonDragonSpell {
		dragon, valid := ParseDragonCast(choice)
		switch {
		case !valid:
			return "Choose the resistance and breath damage types."
		case (dragon.Free || dragon.Brief) && !HasDragonCompanion(b, level):
			return "Dragon Companion requires Draconic Sorcery at Sorcerer level 18."
		case dragon.Free && slot != 0:
			return "The free Dragon Companion cast takes no spell slot."
		case dragon.Free && b.Features.DragonCompanionSpent != 0:
			return "You have used Dragon Companion’s free cast since your last Long Rest."
		}
	}
	if spell.ID == MisleadSpell && MisleadFollowUp(choice) {
		if slot != 0 {
			return "Using your double takes no slot."
		}
		return ""
	}
	if spell.ID == ArcaneSwordSpell && choice == ArcaneSwordRepeat {
		if slot != 0 {
			return "Repeating Arcane Sword takes no slot."
		}
		return ""
	}
	if spell.ID == ArcaneEyeSpell && (choice == ArcaneEyeMove || choice == ArcaneEyePerceive) {
		if slot != 0 {
			return "Using a live Arcane Eye spends no spell slot."
		}
		return ""
	}
	if _, retarget := EyebiteRetargetChoice(choice); spell.ID == EyebiteSpell && retarget {
		if slot != 0 {
			return "Retargeting Eyebite spends no spell slot."
		}
		return ""
	}
	if spell.ID == HallucinatoryTerrainSpell && choice == HallucinatoryWitness {
		if slot != 0 {
			return "The terrain witness review needs no slot."
		}
		return ""
	}
	if spell.ID == ScryingSpell && choice == ScryingObserve {
		if slot != 0 {
			return "Observing through your live Scrying sensor spends no spell slot."
		}
		return ""
	}
	if spell.ID == MagicMouthSpell && choice == MagicMouthTrigger {
		if slot != 0 {
			return "A Magic Mouth trigger does not spend a spell slot."
		}
		return ""
	}
	if spell.ID == PrivateSanctumSpell {
		if choice == PrivateSanctumStatus {
			if slot != 0 {
				return "Reviewing your ward spends no slot."
			}
			return ""
		}
		if choice == PrivateSanctumExpand && slot < 5 {
			return "Expanding Private Sanctum needs a level 5 or higher paid slot."
		}
	}
	if spell.ID == ProgrammedIllusionSpell && (choice == ProgrammedIllusionTrigger || choice == ProgrammedIllusionStatus) {
		if slot != 0 {
			return "Programmed Illusion playback and review spend no slot."
		}
		return ""
	}
	if choice == CohortIntervention {
		return DivineInterventionReason(b, level, spell, slot)
	}
	if choice == CohortNatural {
		return NaturalRecoveryCastReason(b, level, spell, slot)
	}
	if choice == CohortPaladinSmite {
		return PaladinSmiteReason(b, level, spell, slot)
	}
	if choice == CohortFavoredEnemy {
		return FavoredEnemyReason(b, level, spell, slot)
	}
	if isInitiateChoice(choice) || isInitiateCaster(b) || initiateHolds(b, spell.ID) && !classPrepares(b, level, spell.ID) {
		return initiateAccessReason(b, level, spell, choice, slot)
	}
	if isWarlockCaster(b) {
		return WarlockAccessReason(b, level, spell, choice, slot)
	}
	if !isArcaneCaster(b) {
		if FreeCast(choice) {
			return spell.Label + " has no free casting for this caster."
		}
		return ""
	}
	prepared, _ := arcaneAccess(b, level, spell.ID)
	book := b.Features.Spellbook
	switch {
	case choice == CohortMastery:
		if book == nil || !slices.Contains(book.Mastery, spell.ID) {
			return spell.Label + " is not one of your Spell Mastery spells."
		}
		if slot != spell.Level {
			return fmt.Sprintf("Spell Mastery casts %s at level %d only; cast it at a higher level with a slot instead.", spell.Label, spell.Level)
		}
	case choice == CohortSignature:
		i := -1
		if book != nil {
			i = slices.Index(book.Signature, spell.ID)
		}
		if i < 0 {
			return spell.Label + " is not one of your Signature Spells."
		}
		if slot != SignatureSlotLevel {
			return fmt.Sprintf("Signature Spells cast %s at level %d only; cast it at a higher level with a slot instead.", spell.Label, SignatureSlotLevel)
		}
		if *signatureSpent(b.Features, i) > 0 {
			return fmt.Sprintf("You have cast %s without a slot since your last Short or Long Rest.", spell.Label)
		}
	case choice != CohortRitual && !(spell.ID == FindFamiliarSpell && (IsRitualChoice(choice) || FamiliarFollowUp(choice))) && !prepared:
		return spell.Label + " is not prepared; it can be cast only as a Ritual from your spellbook."
	}
	return ""
}

// signatureSpent is the spent counter of the i-th Signature Spell.
func signatureSpent(f *FeatureFixture, i int) *int {
	if i == 0 {
		return &f.SignatureFirstSpent
	}
	return &f.SignatureSecondSpent
}

// CastSlotsLeft is the caster's unexpended slots of one level, created slots
// included, as the sheet shows them.
func CastSlotsLeft(sheet *CharacterSheet, level int) int {
	slots, _ := resourceUses(sheet, fmt.Sprintf("spell-slot-%d", level))
	created, _ := resourceUses(sheet, fmt.Sprintf("created-slot-%d", level))
	return slots + created
}

// totalCastSlots is the caster's unexpended slots of every level.
func totalCastSlots(sheet *CharacterSheet) int {
	total := 0
	for level := 1; level <= 9; level++ {
		total += CastSlotsLeft(sheet, level)
	}
	return total
}

// spendFeatureSlot expends one slot of a level from a class feature ledger. A
// created slot goes first, because a Long Rest takes it away unused.
func spendFeatureSlot(f *FeatureFixture, level int) {
	if level <= len(f.CreatedSlots) && f.CreatedSlots[level-1] > 0 {
		f.CreatedSlots[level-1]--
		normalizeCreatedSlots(f)
		return
	}
	for len(f.SlotsSpent) < 9 {
		f.SlotsSpent = append(f.SlotsSpent, 0)
	}
	f.SlotsSpent[level-1]++
	normalizeSlotsSpent(f)
}

// normalizeCreatedSlots trims trailing zeros, so a Sorcerer with no created
// slot saves no field.
func normalizeCreatedSlots(f *FeatureFixture) {
	for len(f.CreatedSlots) > 0 && f.CreatedSlots[len(f.CreatedSlots)-1] == 0 {
		f.CreatedSlots = f.CreatedSlots[:len(f.CreatedSlots)-1]
	}
	if len(f.CreatedSlots) == 0 {
		f.CreatedSlots = nil
	}
}

// validateCreatedSlots rejects created slots above level 5, a negative count
// or more than any pool could pay for.
func validateCreatedSlots(f *FeatureFixture) error {
	total := 0
	for _, n := range f.CreatedSlots {
		if n < 0 {
			return fmt.Errorf("invalid created spell slots")
		}
		total += n
	}
	if len(f.CreatedSlots) > createdSlotMaxLevel || total > createdSlotsMax {
		return fmt.Errorf("invalid created spell slots")
	}
	return nil
}

// projectArcaneCasting adds the entitled caster's spells to its class feature
// sheet: the class ability, the castable cohort spells with the slot levels
// it has and their choices, and its saved concentration.
func projectArcaneCasting(sheet *CharacterSheet, b *Build, level int) error {
	if err := validateArcaneCasting(b, level); err != nil {
		return err
	}
	ability := arcaneAbility(b.Class)
	sheet.Spellcasting = &Spellcasting{Ability: ability, Modifier: sheet.Abilities[ability].Modifier, Spells: []Spell{}}
	var ids []string
	if b.Class == "wizard" {
		book := b.Features.Spellbook
		ids = slices.Concat(book.Cantrips, book.Book, book.Signature, book.Mastery)
	} else {
		ids = slices.Concat(b.Casting.SpellCohort.Spells, sorcererAlwaysPrepared(b, level))
	}
	for i, id := range ids {
		spell, cohort := CohortSpellByID(id)
		if !cohort || slices.Contains(ids[:i], id) || !CohortEntitledAt(b, level, id) {
			continue
		}
		prepared, _ := arcaneAccess(b, level, id)
		slots := []int{}
		for l := max(1, spell.Level); spell.Level > 0 && l <= 9; l++ {
			if CastSlotsLeft(sheet, l) > 0 || FullCasterSlots(level)[l-1] > 0 {
				slots = append(slots, l)
			}
		}
		choices := spell.Choices()
		if id == SummonDragonSpell && HasDragonCompanion(b, level) {
			spell.MaterialText, spell.Costly = "", false
			choices = dragonCompanionChoices()
		}
		if b.Class == "wizard" && prepared && id == ProtectionFromEnergySpell {
			for _, c := range spell.Choices() {
				choices = append(choices, SpellChoice{ID: FamiliarTouchChoicePrefix + c.ID, Label: "Deliver through your familiar: " + c.Label})
			}
		}
		if !prepared {
			choices = slices.DeleteFunc(choices, func(c SpellChoice) bool {
				return c.ID != CohortRitual && !(id == FindFamiliarSpell && (IsRitualChoice(c.ID) || FamiliarFollowUp(c.ID)))
			})
		}
		if book := b.Features.Spellbook; book != nil && slices.Contains(book.Mastery, id) {
			choices = append(choices, SpellChoice{ID: CohortMastery, Label: fmt.Sprintf("Spell Mastery: cast at level %d without a slot", spell.Level)})
		}
		if book := b.Features.Spellbook; book != nil && slices.Contains(book.Signature, id) {
			choices = append(choices, SpellChoice{ID: CohortSignature, Label: "Signature Spells: cast at level 3 without a slot, once per Short or Long Rest"})
		}
		components := verbalComponents(spell)
		if spell.Somatic {
			components = append(components, "somatic")
		}
		if spell.MaterialText != "" {
			components = append(components, "material ("+spell.MaterialText+")")
		}
		sheet.Spellcasting.Spells = append(sheet.Spellcasting.Spells, Spell{ID: id, Label: spell.Label, Known: true, Prepared: prepared, Playable: true, Components: components, ComponentsAvailable: b.Casting.CohortComponents(spell) == "", SlotLevels: slots, SourceID: prefix + "spells/" + id, Choices: choices, ChoiceRequired: spell.ChoiceRequired() || !prepared})
	}
	for i := range sheet.Capabilities {
		if c := &sheet.Capabilities[i]; c.ID == FeatureSorcererSpellcasting || c.ID == FeatureWizardSpellcasting {
			c.Label, c.Playable = fmt.Sprintf("Spellcasting (%s; the entitled cohort spells are playable)", abilityLabel(ability)), true
		}
	}
	sheet.Concentration = b.Casting.Concentration
	return nil
}

func abilityLabel(ability string) string {
	if ability == "intelligence" {
		return "Intelligence"
	}
	return "Charisma"
}

// FlexibleCastingReason names why the Sorcerer can't make this Font of Magic
// conversion now, or "". Expending a slot for points takes no action and is
// not casting; creating a slot takes a Bonus Action (checked by the caller in
// an encounter).
func FlexibleCastingReason(b *Build, sheet *CharacterSheet, kind string, slot int) string {
	if b == nil || b.Features == nil || b.Class != "sorcerer" || !HasFeature(sheet, FeatureFontOfMagic) {
		return "Flexible Casting requires the isolated class feature Sorcerer of level 2 or higher."
	}
	if sheet.HP.Value < 1 {
		return "Flexible Casting needs at least 1 Hit Point."
	}
	points, maximum := resourceUses(sheet, ResourceSorceryPoints)
	switch kind {
	case FlexibleToPoints:
		switch {
		case slot < 1 || slot > 9:
			return "Choose the level of the spell slot to expend."
		case CastSlotsLeft(sheet, slot) < 1:
			return fmt.Sprintf("No level %d spell slot remains.", slot)
		case points >= maximum:
			return "Every Sorcery Point is unexpended; there is nothing to gain."
		}
	case FlexibleToSlot:
		cost, minLevel := CreatedSlotCost(slot)
		switch {
		case cost == 0:
			return "You can create a spell slot of level 1 to 5 only."
		case sorcererLevel(sheet) < minLevel:
			return fmt.Sprintf("Creating a level %d spell slot needs Sorcerer level %d.", slot, minLevel)
		case points < cost:
			return fmt.Sprintf("Creating a level %d spell slot costs %d Sorcery Points; %d remain.", slot, cost, points)
		}
	default:
		return "Unknown Flexible Casting conversion."
	}
	return ""
}

// FlexibleCastingReceipt is the public account of one Font of Magic
// conversion.
type FlexibleCastingReceipt struct {
	RulesVersion string   `json:"rules_version"`
	Kind         string   `json:"kind"`
	SlotLevel    int      `json:"slot_level"`
	SlotsBefore  int      `json:"slots_before"`
	SlotsAfter   int      `json:"slots_after"`
	PointsBefore int      `json:"points_before"`
	PointsAfter  int      `json:"points_after"`
	SourceIDs    []string `json:"source_ids"`
}

// UseFlexibleCasting makes one conversion on b. Expending a slot gains points
// equal to its level, up to the pool's maximum; creating a slot spends the
// table's cost and adds one created slot, which a Long Rest takes away.
func UseFlexibleCasting(b *Build, sheet *CharacterSheet, kind string, slot int) (*FlexibleCastingReceipt, error) {
	if reason := FlexibleCastingReason(b, sheet, kind, slot); reason != "" {
		return nil, fmt.Errorf("Flexible Casting unavailable: %s", reason)
	}
	points, maximum := resourceUses(sheet, ResourceSorceryPoints)
	slots := CastSlotsLeft(sheet, slot)
	r := &FlexibleCastingReceipt{RulesVersion: "srd-5.2.1", Kind: kind, SlotLevel: slot, SlotsBefore: slots, PointsBefore: points, SourceIDs: []string{fontOfMagicSource}}
	f := b.Features
	if kind == FlexibleToPoints {
		gain := min(slot, maximum-points)
		spendFeatureSlot(f, slot)
		f.SorceryPointsSpent -= gain
		r.SlotsAfter, r.PointsAfter = slots-1, points+gain
		return r, nil
	}
	cost, _ := CreatedSlotCost(slot)
	f.SorceryPointsSpent += cost
	for len(f.CreatedSlots) < slot {
		f.CreatedSlots = append(f.CreatedSlots, 0)
	}
	f.CreatedSlots[slot-1]++
	r.SlotsAfter, r.PointsAfter = slots+1, points-cost
	return r, nil
}
