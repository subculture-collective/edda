package srd521

import (
	"fmt"
	"slices"
	"strings"
)

// Class resources on the isolated class feature fixtures (SRD 5.2.1 PDF pp.
// 31-32, 36-37, 41-42, 47-49, 64-66 and 77-79; adapted, see Attribution). A
// Fighter, Bard, Cleric, Druid, Wizard or Sorcerer fixture of any level from 1 to 20 projects the uses and
// spell slots its class table gives, saves how many are spent, and recovers
// them only through the completed rest's recharge event (RecoverClassResources).
// They grant no creation, advancement or production eligibility.
const (
	FeatureSecondWind        = "second-wind"
	FeatureIndomitable       = "indomitable"
	FeatureBardicInspiration = "bardic-inspiration"
	FeatureFontOfInspiration = "font-of-inspiration"
	FeatureWildShape         = "wild-shape"

	secondWindSource        = prefix + "fighter/second-wind"
	actionSurgeSource       = prefix + "fighter/action-surge"
	indomitableSource       = prefix + "fighter/indomitable"
	extraAttackFighterSrc   = prefix + "fighter/extra-attack"
	bardicInspirationSource = prefix + "bard/bardic-inspiration"
	fontOfInspirationSource = prefix + "bard/font-of-inspiration"
	bardSpellcastingSource  = prefix + "bard/spellcasting"
	clericSpellcastingSrc   = prefix + "cleric/spellcasting"
	druidSpellcastingSource = prefix + "druid/spellcasting"
	wildShapeSource         = prefix + "druid/wild-shape"
)

// SecondWindUses is the Fighter table's Second Wind column: 2, 3 from level 4
// and 4 from level 10.
func SecondWindUses(level int) int {
	switch {
	case level >= 10:
		return 4
	case level >= 4:
		return 3
	}
	return 2
}

// ActionSurgeCapacity is 0 before level 2, 1 from level 2 and 2 from level 17.
func ActionSurgeCapacity(level int) int {
	switch {
	case level >= 17:
		return 2
	case level >= 2:
		return 1
	}
	return 0
}

// IndomitableUses is 0 before level 9, 1 from level 9, 2 from 13 and 3 from 17.
func IndomitableUses(level int) int {
	switch {
	case level >= 17:
		return 3
	case level >= 13:
		return 2
	case level >= 9:
		return 1
	}
	return 0
}

// WildShapeUses is 0 before level 2, 2 from level 2, 3 from 6 and 4 from 17.
func WildShapeUses(level int) int {
	switch {
	case level >= 17:
		return 4
	case level >= 6:
		return 3
	case level >= 2:
		return 2
	}
	return 0
}

// BardicInspirationUses is the Charisma modifier, at least 1.
func BardicInspirationUses(charisma int) int { return max(1, charisma) }

// BardicInspirationDie is the die's sides: d6, d8 from level 5, d10 from 10 and
// d12 from 15.
func BardicInspirationDie(level int) int {
	switch {
	case level >= 15:
		return 12
	case level >= 10:
		return 10
	case level >= 5:
		return 8
	}
	return 6
}

// FullCasterSlots returns the spell slots a Bard, Cleric, Druid, Wizard or Sorcerer of level has, by
// slot level 1 to 9; absent levels are 0 (PDF pp. 32 and 36).
func FullCasterSlots(level int) [9]int {
	if level < 1 || level > 20 {
		return [9]int{}
	}
	return clericSlots[level-1]
}

// recoveryAmount is what a completed rest gives back of one resource.
type recoveryAmount int

const (
	recoversNothing recoveryAmount = iota
	recoversOne
	recoversAll
)

// classResource is one saved use counter of a class feature fixture.
type classResource struct {
	id, label, source string
	maximum           int
	spent             *int
	onShortRest       recoveryAmount
	onLongRest        recoveryAmount
}

// classSlotClasses are the fixture classes with the full caster slot table.
var classSlotClasses = []string{"bard", "cleric", "druid", "wizard", "sorcerer", "ranger", "paladin"}

// classResources lists the use counters and spell slots the fixture's class
// has at level. The spent counters point into f. A class without the table
// gets none, so a saved ledger for it fails validation.
func classResources(class string, level, charisma, wisdom int, f *FeatureFixture) []classResource {
	var out []classResource
	add := func(id, label, source string, maximum int, spent *int, short, long recoveryAmount) {
		if maximum > 0 {
			out = append(out, classResource{id, label, source, maximum, spent, short, long})
		}
	}
	switch class {
	case "fighter":
		add(FeatureSecondWind, "Second Wind", secondWindSource, SecondWindUses(level), &f.SecondWindSpent, recoversOne, recoversAll)
		add(ActionSurge, "Action Surge", actionSurgeSource, ActionSurgeCapacity(level), &f.ActionSurgeSpent, recoversAll, recoversAll)
		add(FeatureIndomitable, "Indomitable", indomitableSource, IndomitableUses(level), &f.IndomitableSpent, recoversNothing, recoversAll)
	case "bard":
		short := recoversNothing
		if level >= 5 {
			short = recoversAll
		}
		add(FeatureBardicInspiration, fmt.Sprintf("Bardic Inspiration (d%d)", BardicInspirationDie(level)), bardicInspirationSource, BardicInspirationUses(charisma), &f.InspirationSpent, short, recoversAll)
	case "paladin":
		// Lay On Hands' pool is all one resource: a Long Rest refills it, a
		// Short Rest does not.
		add(FeatureLayOnHands, "Lay On Hands (pool)", layOnHandsSource, LayOnHandsPool(level), &f.LayOnHandsSpent, recoversNothing, recoversAll)
		// Channel Divinity is one shared class pool: a Short Rest regains one
		// expended use, a Long Rest all of them.
		add(FeatureChannelDivinity, "Channel Divinity", channelDivinitySource, ChannelDivinityUses(level), &f.ChannelDivinitySpent, recoversOne, recoversAll)
		if level >= PaladinsSmiteLevel {
			add(ResourcePaladinsSmite, "Paladin's Smite: cast Divine Smite without a slot", paladinsSmiteSource, 1, &f.PaladinSmiteSpent, recoversNothing, recoversAll)
		}
		if level >= FaithfulSteedLevel {
			add(ResourceFaithfulSteed, "Faithful Steed: cast Find Steed without a slot", faithfulSteedSource, 1, &f.FaithfulSteedSpent, recoversNothing, recoversAll)
		}
		// Holy Nimbus' one use comes back on a Long Rest, or for a level 5 slot.
		if f.Subclass == OathOfDevotion && level >= HolyNimbusLevel {
			add(FeatureHolyNimbus, "Holy Nimbus", holyNimbusSource, 1, &f.HolyNimbusSpent, recoversNothing, recoversAll)
		}
	case "cleric":
		add(FeatureChannelDivinity, "Channel Divinity", clericChannelSource, ClericChannelDivinityUses(level), &f.ChannelDivinitySpent, recoversOne, recoversAll)
		// Divine Intervention's one use comes back on a Long Rest only.
		if level >= DivineInterventionLevel {
			label, onLongRest := "Divine Intervention: cast a Cleric spell with no slot or Material component", recoversAll
			if f.InterventionRests > 1 {
				label, onLongRest = fmt.Sprintf("%s; back after %d more Long Rests", label, f.InterventionRests), recoversNothing
			}
			add(ResourceDivineIntervention, label, divineInterventionSource, 1, &f.DivineInterventionSpent, recoversNothing, onLongRest)
		}
	case "barbarian":
		// Intimidating Presence's one use comes back on a Long Rest, or by
		// expending a Rage use (RestorePresence).
		if f.Subclass == Berserker && level >= IntimidatingPresenceLevel {
			add(ResourceIntimidatingPresence, "Intimidating Presence", IntimidatingPresenceSource, 1, &f.IntimidatingPresenceSpent, recoversNothing, recoversAll)
		}
	case "rogue":
		// Stroke of Luck's one use comes back on a Short or Long Rest.
		if level >= StrokeOfLuckLevel {
			add(FeatureStrokeOfLuck, "Stroke of Luck", strokeOfLuckSource, 1, &f.LuckSpent, recoversAll, recoversAll)
		}
	case "wizard":
		add(ResourceArcaneRecovery, "Arcane Recovery", arcaneRecoverySource, 1, &f.ArcaneRecoverySpent, recoversNothing, recoversAll)
		// Overchannel can be used again without this use; it then harms its
		// caster.
		if f.Subclass == Evoker && level >= overchannelLevel {
			add(FeatureOverchannel, "Overchannel without harm", evokerSource(FeatureOverchannel), 1, &f.OverchannelSpent, recoversNothing, recoversAll)
		}
		// Each Signature Spell has its own free cast; a Short or Long Rest
		// restores it.
		if book := f.Spellbook; book != nil && len(book.Signature) == 2 {
			for i, id := range book.Signature {
				label := id
				if listed, ok := WizardListSpell(id); ok {
					label = listed.Name
				}
				add([]string{ResourceSignatureFirst, ResourceSignatureSecond}[i], "Signature Spells: "+label+" without a slot", signatureSource, 1, signatureSpent(f, i), recoversAll, recoversAll)
			}
		}
	case "ranger":
		// Tireless: Wisdom modifier uses (at least one), all back on a Long Rest.
		if level >= TirelessLevel {
			add(FeatureTireless, "Tireless", tirelessSource, TirelessUses(wisdom), &f.TirelessSpent, recoversNothing, recoversAll)
		}
		// Nature's Veil: Wisdom modifier uses (at least one), all back on a Long Rest.
		if level >= NaturesVeilLevel {
			add(FeatureNaturesVeil, "Nature's Veil", naturesVeilSource, NaturesVeilUses(wisdom), &f.NaturesVeilSpent, recoversNothing, recoversAll)
		}
	case "warlock":
		warlockResources(level, charisma, f, add)
	case "druid":
		add(FeatureWildShape, "Wild Shape", wildShapeSource, WildShapeUses(level), &f.WildShapeSpent, recoversOne, recoversAll)
		// Natural Recovery's free cast comes back on a Long Rest only.
		if f.Subclass == CircleOfTheLand && level >= NaturalRecoveryLevel {
			add(ResourceNaturalRecovery, "Natural Recovery: cast a Circle spell without a slot", naturalRecoverySource, 1, &f.NaturalRecoverySpent, recoversNothing, recoversAll)
			add(ResourceNaturalRecoverySlots, "Natural Recovery: recover spell slots on a Short Rest", naturalRecoverySource, 1, &f.NaturalRecoverySlotsSpent, recoversNothing, recoversAll)
		}
		out = append(out, druidConversionResources(level, f)...)
	case "sorcerer":
		// Long Rest regains every Sorcery Point and Innate Sorcery use; a Short
		// Rest regains none.
		add(ResourceSorceryPoints, "Sorcery Points", fontOfMagicSource, SorceryPoints(level), &f.SorceryPointsSpent, recoversNothing, recoversAll)
		add(FeatureInnateSorcery, "Innate Sorcery", innateSorcerySource, InnateSorceryUses, &f.InnateSorcerySpent, recoversNothing, recoversAll)
		// Sorcerous Restoration is used once and comes back on a Long Rest;
		// Dragon Wings' one use does too, or for 3 points (RestoreDragonWings).
		if level >= SorcerousRestorationLevelMin {
			add(FeatureSorcerousRestoration, "Sorcerous Restoration", sorcerousRestorationSource, 1, &f.RestorationSpent, recoversNothing, recoversAll)
		}
		if hasDraconicFeature(level, f.Subclass, FeatureDragonCompanion) {
			add(FeatureDragonCompanion, "Dragon Companion", DragonCompanionSource(), 1, &f.DragonCompanionSpent, recoversNothing, recoversAll)
		}
		if hasDraconicFeature(level, f.Subclass, FeatureDragonWings) {
			add(FeatureDragonWings, "Dragon Wings", dragonWingsSourceID(), 1, &f.DragonWingsSpent, recoversNothing, recoversAll)
		}
	}
	if slices.Contains(classSlotClasses, class) {
		source := map[string]string{"bard": bardSpellcastingSource, "cleric": clericSpellcastingSrc, "druid": druidSpellcastingSource, "wizard": wizardSpellcastingSource, "sorcerer": sorcererSpellcastingSource, "ranger": rangerSpellcastingSource, "paladin": paladinSpellcastingSrc}[class]
		// Pad first: the pointers below must not move.
		for len(f.SlotsSpent) < 9 {
			f.SlotsSpent = append(f.SlotsSpent, 0)
		}
		slots := FullCasterSlots(level)
		if class == "ranger" || class == "paladin" {
			slots = RangerSlots(level)
		}
		for i, maximum := range slots {
			add(fmt.Sprintf("spell-slot-%d", i+1), fmt.Sprintf("Level %d spell slots", i+1), source, maximum, &f.SlotsSpent[i], recoversNothing, recoversAll)
		}
	}
	return out
}

// normalizeSlotsSpent trims trailing zeros, so an unspent character saves no
// slot field.
func normalizeSlotsSpent(f *FeatureFixture) {
	for len(f.SlotsSpent) > 0 && f.SlotsSpent[len(f.SlotsSpent)-1] == 0 {
		f.SlotsSpent = f.SlotsSpent[:len(f.SlotsSpent)-1]
	}
	if len(f.SlotsSpent) == 0 {
		f.SlotsSpent = nil
	}
}

// validateClassResources rejects a ledger that spends more than the class has,
// or any use of a resource the class and level do not have.
func validateClassResources(class string, level, charisma, wisdom int, f *FeatureFixture) error {
	spent := *f
	spent.SlotsSpent = slices.Clone(f.SlotsSpent)
	known := map[*int]bool{}
	for _, r := range classResources(class, level, charisma, wisdom, &spent) {
		known[r.spent] = true
		if *r.spent < 0 || *r.spent > r.maximum {
			return fmt.Errorf("the saved class resources don’t match the class level")
		}
	}
	counters := []*int{&spent.NaturesVeilSpent, &spent.SecondWindSpent, &spent.ActionSurgeSpent, &spent.IndomitableSpent, &spent.InspirationSpent, &spent.WildShapeSpent, &spent.SorceryPointsSpent, &spent.InnateSorcerySpent, &spent.RestorationSpent, &spent.DragonWingsSpent, &spent.DragonCompanionSpent, &spent.LayOnHandsSpent, &spent.ChannelDivinitySpent, &spent.HolyNimbusSpent, &spent.LuckSpent, &spent.SignatureFirstSpent, &spent.SignatureSecondSpent, &spent.TirelessSpent, &spent.WildResurgenceSpent, &spent.NatureMagicianSpent, &spent.NaturalRecoverySpent, &spent.NaturalRecoverySlotsSpent, &spent.ArcaneRecoverySpent, &spent.OverchannelSpent, &spent.DivineInterventionSpent, &spent.PactSlotsSpent, &spent.ContactPatronSpent, &spent.ArcanumSixSpent, &spent.ArcanumSevenSpent, &spent.ArcanumEightSpent, &spent.ArcanumNineSpent, &spent.OwnLuckSpent, &spent.MagicalCunningSpent, &spent.HurlSpent, &spent.DepthsSpent, &spent.ProtectorsSpent, &spent.IntimidatingPresenceSpent, &spent.PaladinSmiteSpent, &spent.FaithfulSteedSpent}
	for i := range spent.SlotsSpent {
		counters = append(counters, &spent.SlotsSpent[i])
	}
	for _, counter := range counters {
		if !known[counter] && *counter != 0 {
			return fmt.Errorf("the saved class resources don’t match the class level")
		}
	}
	if len(f.SlotsSpent) > 9 {
		return fmt.Errorf("the saved class resources don’t match the class level")
	}
	return f.validOverchannel()
}

// ResourceChange is one class resource's remaining uses or slots before and
// after a completed rest.
type ResourceChange struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Before int    `json:"before"`
	After  int    `json:"after"`
}

// RecoverClassResources restores uses and slots from one completed rest's
// event. Only RestCompleted and LongRestCompleted recover anything, and an
// unknown or missing event recovers nothing, so a preview, an interrupted rest
// or a replayed receipt never does. It returns the resources that changed.
func RecoverClassResources(b *Build, sheet *CharacterSheet, event *RechargeEvent) []ResourceChange {
	if b == nil || b.Features == nil || sheet == nil || event == nil || (event.Event != RestCompleted && event.Event != LongRestCompleted) {
		return nil
	}
	if b.Multi() {
		return b.recoverClasses(sheet, event)
	}
	_, level := hitDiceResource(sheet)
	var changes []ResourceChange
	for _, r := range classResources(b.Class, level, sheet.Abilities["charisma"].Modifier.Value, sheet.Abilities["wisdom"].Modifier.Value, b.Features) {
		amount := r.onShortRest
		if event.Event == LongRestCompleted {
			amount = r.onLongRest
		}
		before := *r.spent
		switch amount {
		case recoversOne:
			*r.spent = max(0, *r.spent-1)
		case recoversAll:
			*r.spent = 0
		}
		if *r.spent != before {
			changes = append(changes, ResourceChange{r.id, r.label, r.maximum - before, r.maximum - *r.spent})
		}
	}
	if event.Event == LongRestCompleted {
		b.Features.InterventionRests = max(0, b.Features.InterventionRests-1)
	}
	if change := RecoverFavoredEnemy(b, level, event); change != nil {
		changes = append(changes, *change)
	}
	// A Long Rest takes away every slot Flexible Casting created.
	if event.Event == LongRestCompleted {
		for i, n := range b.Features.CreatedSlots {
			if n > 0 {
				changes = append(changes, ResourceChange{fmt.Sprintf("created-slot-%d", i+1), fmt.Sprintf("Created level %d spell slots", i+1), n, 0})
			}
		}
		b.Features.CreatedSlots = nil
		b.Features.OverchannelRepeats = 0
	}
	normalizeSlotsSpent(b.Features)
	return changes
}

// ClassResourceSources are the source IDs of the resources a rest changed.
func ClassResourceSources(b *Build, level int, changes []ResourceChange) []string {
	var out []string
	if b.Multi() {
		for _, s := range b.Classes {
			part, classLevel := b.Part(s.Class, level)
			own := slices.Clone(changes)
			for i := range own {
				if id, ok := strings.CutPrefix(own[i].ID, "pact-slot-"); ok && s.Class == "warlock" {
					own[i].ID = "spell-slot-" + id
				}
			}
			for _, source := range ClassResourceSources(part, classLevel, own) {
				if !slices.Contains(out, source) {
					out = append(out, source)
				}
			}
		}
		return out
	}
	for _, r := range classResources(b.Class, level, 0, 0, &FeatureFixture{}) {
		if slices.ContainsFunc(changes, func(c ResourceChange) bool { return c.ID == r.id }) && !slices.Contains(out, r.source) {
			out = append(out, r.source)
		}
	}
	if slices.ContainsFunc(changes, func(c ResourceChange) bool { return c.ID == FeatureFavoredEnemy }) {
		out = append(out, favoredEnemySource)
	}
	return out
}

// PreviewClassRecovery is what a completed rest that emits event would recover
// for b, without changing b.
func PreviewClassRecovery(b *Build, sheet *CharacterSheet, event string) []ResourceChange {
	initiate := PreviewInitiateRecovery(b, sheet, event == LongRestCompleted)
	if b == nil || b.Features == nil {
		return initiate
	}
	preview := *b
	features := b.Features.clone()
	preview.Features = &features
	if isRangerCaster(b) {
		preview.Casting = cloneWarlockBuild(b).Casting
	}
	return append(RecoverClassResources(&preview, sheet, &RechargeEvent{Event: event}), initiate...)
}
