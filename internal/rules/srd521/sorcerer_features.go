package srd521

import (
	"fmt"
	"slices"
)

// Sorcerer features on the isolated fixture (SRD 5.2.1 PDF pp. 64-70; adapted,
// see Attribution): Metamagic selections and replacement, Sorcerous
// Restoration, Sorcery Incarnate's point payment for Innate Sorcery, Draconic
// Resilience's Armor Class, Elemental Affinity and Dragon Wings. Metamagic
// itself, Flexible Casting and casting are not played.
const (
	FeatureMetamagic            = "metamagic"
	FeatureSorcerousRestoration = "sorcerous-restoration"
	FeatureSorceryIncarnate     = "sorcery-incarnate"
	FeatureDragonWings          = "dragon-wings"

	metamagicSource            = prefix + "sorcerer/metamagic"
	sorcerousRestorationSource = prefix + "sorcerer/sorcerous-restoration"
	sorceryIncarnateSource     = prefix + "sorcerer/sorcery-incarnate"

	// SorcerousRestorationLevelMin and SorceryIncarnateLevelMin are the
	// Sorcerer levels of those features.
	SorcerousRestorationLevelMin = 5
	SorceryIncarnateLevelMin     = 7
	// IncarnateCost is the Sorcery Points that pay for Innate Sorcery once no
	// use is left.
	IncarnateCost = 2

	elementalAffinityLevelMin = 6
	dragonWingsLevelMin       = 14
	// DragonWingsSeconds is the hour Dragon Wings last, DragonWingsFlySpeed
	// the Fly Speed they give and DragonWingsRestoreCost the Sorcery Points
	// that give the use back.
	DragonWingsSeconds     = 3600
	DragonWingsFlySpeed    = 60
	DragonWingsRestoreCost = 3
)

// MetamagicOptions are the ten printed options (PDF pp. 66-67).
var MetamagicOptions = []string{"careful-spell", "distant-spell", "empowered-spell", "extended-spell", "heightened-spell", "quickened-spell", "seeking-spell", "subtle-spell", "transmuted-spell", "twinned-spell"}

// ElementalAffinityTypes are the damage types Elemental Affinity offers.
var ElementalAffinityTypes = []string{"acid", "cold", "fire", "lightning", "poison"}

// MetamagicKnown is how many options a Sorcerer of level knows: none before
// level 2, 2, then 4 from level 10 and 6 from level 17.
func MetamagicKnown(level int) int {
	switch {
	case level >= 17:
		return 6
	case level >= 10:
		return 4
	case level >= 2:
		return 2
	}
	return 0
}

func validMetamagic(known []string, level int) error {
	if len(known) == 0 {
		return nil
	}
	if len(known) != MetamagicKnown(level) {
		return fmt.Errorf("a level %d Sorcerer knows %d Metamagic options", level, MetamagicKnown(level))
	}
	for i, id := range known {
		if !slices.Contains(MetamagicOptions, id) || slices.Contains(known[:i], id) {
			return fmt.Errorf("Metamagic option %q is not a distinct printed option", id)
		}
	}
	return nil
}

func sorcererFixture(b *Build, level int) (*FeatureFixture, error) {
	if b == nil || b.Features == nil || b.Class != "sorcerer" || level < 1 || level > 20 {
		return nil, fmt.Errorf("the isolated Sorcerer fixture is required")
	}
	return b.Features, nil
}

// ChooseMetamagic adds the two options a Sorcerer gains at level 2, 10 or 17.
// The picks must be two distinct printed options it does not know yet, and
// they must bring the count to the level's table value. It changes only b.
func ChooseMetamagic(b *Build, level int, picks []string) error {
	f, err := sorcererFixture(b, level)
	if err != nil {
		return err
	}
	if len(picks) != 2 || len(f.Metamagic)+2 != MetamagicKnown(level) {
		return fmt.Errorf("choose two Metamagic options when the table gives %d and you know %d", MetamagicKnown(level), len(f.Metamagic))
	}
	next := append(slices.Clone(f.Metamagic), picks...)
	if err := validMetamagic(next, level); err != nil {
		return err
	}
	f.Metamagic = next
	return nil
}

// ReplaceMetamagic swaps one known option for one printed option the Sorcerer
// does not know. The caller offers it only when the Sorcerer gains a Sorcerer
// level.
func ReplaceMetamagic(b *Build, level int, drop, add string) error {
	f, err := sorcererFixture(b, level)
	if err != nil {
		return err
	}
	i := slices.Index(f.Metamagic, drop)
	if i < 0 || !slices.Contains(MetamagicOptions, add) || slices.Contains(f.Metamagic, add) {
		return fmt.Errorf("replace a known option with a printed option you do not know")
	}
	f.Metamagic = slices.Clone(f.Metamagic)
	f.Metamagic[i] = add
	return nil
}

// validateSorcererFeatures rejects saved Sorcerer state its level or subclass
// cannot have.
func validateSorcererFeatures(level int, f *FeatureFixture) error {
	draconic := f.Subclass == DraconicSorcery
	switch {
	case validMetamagic(f.Metamagic, level) != nil:
		return validMetamagic(f.Metamagic, level)
	case f.ElementalAffinity != "" && (!draconic || level < elementalAffinityLevelMin || !slices.Contains(ElementalAffinityTypes, f.ElementalAffinity)):
		return fmt.Errorf("invalid Elemental Affinity")
	case (f.DragonWingsUntil != nil || f.DragonWingsSpent != 0) && !hasDraconicFeature(level, f.Subclass, FeatureDragonWings):
		return fmt.Errorf("Dragon Wings need a Draconic Sorcerer of level %d or more", dragonWingsLevelMin)
	}
	return nil
}

// sorcererFieldsEmpty reports a fixture of another class holding none of the
// Sorcerer's saved state.
func sorcererFieldsEmpty(f *FeatureFixture) bool {
	return f.SorceryPointsSpent == 0 && f.InnateSorcerySpent == 0 && f.InnateSorceryUntil == nil && len(f.Metamagic) == 0 && f.RestorationSpent == 0 && f.ElementalAffinity == "" && f.DragonWingsSpent == 0 && f.DragonWingsUntil == nil
}

// sorcererLevel is the Sorcerer level the sheet's Hit Dice give.
func sorcererLevel(sheet *CharacterSheet) int {
	_, level := hitDiceResource(sheet)
	return level
}

// SorcerousRestorationMax is the most Sorcery Points a Short Rest can give
// back: half the Sorcerer level, rounded down.
func SorcerousRestorationMax(level int) int { return level / 2 }

// restorationReason names why a Short Rest cannot regain points Sorcery
// Points, or "".
func restorationReason(b *Build, sheet *CharacterSheet, points int) string {
	spentPoints, restorations := 0, 0
	if b != nil && b.Features != nil {
		spentPoints, restorations = b.Features.SorceryPointsSpent, b.Features.RestorationSpent
	}
	switch {
	case b == nil || b.Class != "sorcerer" || !HasFeature(sheet, FeatureSorcerousRestoration):
		return "Sorcerous Restoration requires the isolated class feature Sorcerer of level 5 or more."
	case restorations > 0:
		return "Sorcerous Restoration was already used since your last Long Rest."
	case points < 1 || points > SorcerousRestorationMax(sorcererLevel(sheet)):
		return fmt.Sprintf("Regain from 1 to %d Sorcery Points (half your Sorcerer level, rounded down).", SorcerousRestorationMax(sorcererLevel(sheet)))
	case points > spentPoints:
		return fmt.Sprintf("Only %d Sorcery Points are expended.", spentPoints)
	}
	return ""
}

// RestorationReason is restorationReason for a caller that previews a Short
// Rest.
func RestorationReason(b *Build, sheet *CharacterSheet, points int) string {
	return restorationReason(b, sheet, points)
}

// applySorcerousRestoration regains the points at the end of a Short Rest and
// marks the feature used until the next Long Rest. The caller validated it.
func applySorcerousRestoration(b *Build, sheet *CharacterSheet, points int, r *EffectReceipt) {
	before := sorceryPointsLeft(sheet, b)
	b.Features.SorceryPointsSpent -= points
	b.Features.RestorationSpent = 1
	r.Recovered = append(r.Recovered, ResourceChange{ResourceSorceryPoints, "Sorcery Points", before, before + points})
	r.SourceIDs = append(r.SourceIDs, sorcerousRestorationSource)
}

// sorceryPointsLeft is the pool's remaining points, from the sheet's maximum
// and the build's spent count.
func sorceryPointsLeft(sheet *CharacterSheet, b *Build) int {
	for _, r := range sheet.Resources {
		if r.ID == ResourceSorceryPoints {
			return r.Maximum - b.Features.SorceryPointsSpent
		}
	}
	return 0
}

// canPayIncarnate reports a Sorcerer of level 7 or more with no Innate
// Sorcery use left and the points to pay for it.
func canPayIncarnate(b *Build, sheet *CharacterSheet) bool {
	if !HasFeature(sheet, FeatureSorceryIncarnate) || b == nil || b.Features == nil {
		return false
	}
	uses, _ := resourceUses(sheet, FeatureInnateSorcery)
	points, _ := resourceUses(sheet, ResourceSorceryPoints)
	return uses < 1 && points >= IncarnateCost
}

// DragonWingsReceipt is the public account of manifesting Dragon Wings.
type DragonWingsReceipt struct {
	RulesVersion string `json:"rules_version"`
	Kind         string `json:"kind"`
	// StartedAt and EndsAt are campaign seconds; EndsAt is 0 once dismissed.
	StartedAt    int      `json:"started_at"`
	EndsAt       int      `json:"ends_at"`
	FlySpeedFeet int      `json:"fly_speed_feet"`
	PointsSpent  int      `json:"points_spent,omitempty"`
	SourceIDs    []string `json:"source_ids"`
}

func dragonWingsSourceID() string {
	subclass, _ := classSubclass("sorcerer")
	return subclass.FeatureSourceID("dragon-wings")
}

// hasDragonWings reports a Draconic Sorcerer of level 14 or more, by the
// catalogue's class-level predicate.
func hasDragonWings(b *Build, sheet *CharacterSheet) bool {
	if b == nil || b.Features == nil || b.Class != "sorcerer" || !IsClassFeatureFixture(sheet) {
		return false
	}
	granted, err := DraconicGrants(ClassStanding{Class: b.Class, Level: sorcererLevel(sheet)}, b.Features.Subclass)
	return err == nil && slices.ContainsFunc(granted, func(f SubclassFeature) bool { return f.ID == FeatureDragonWings })
}

// DragonWingsActiveUntil returns the campaign second the manifested wings end,
// when they are still out at now.
func DragonWingsActiveUntil(b *Build, now int) (int, bool) {
	if b == nil || b.Features == nil || b.Features.DragonWingsUntil == nil || *b.Features.DragonWingsUntil <= now {
		return 0, false
	}
	return *b.Features.DragonWingsUntil, true
}

// DragonWingsReason names why the Sorcerer cannot manifest Dragon Wings at
// campaign second now, or "". The caller checks the Bonus Action.
func DragonWingsReason(b *Build, sheet *CharacterSheet, now int) string {
	if !hasDragonWings(b, sheet) {
		return "Dragon Wings requires a Draconic Sorcery Sorcerer of level 14 or more."
	}
	if _, active := DragonWingsActiveUntil(b, now); active {
		return "Your Dragon Wings are already manifested."
	}
	if left, _ := resourceUses(sheet, FeatureDragonWings); left < 1 {
		return "No Dragon Wings use remains; a Long Rest or 3 Sorcery Points restores it."
	}
	return ""
}

// ManifestDragonWings spends the use and gives a 60-foot Fly Speed for one
// hour from campaign second now, as a Bonus Action the caller spent. It
// changes only b.
func ManifestDragonWings(b *Build, sheet *CharacterSheet, now int) (*DragonWingsReceipt, error) {
	if reason := DragonWingsReason(b, sheet, now); reason != "" {
		return nil, fmt.Errorf("Dragon Wings unavailable: %s", reason)
	}
	end := now + DragonWingsSeconds
	b.Features.DragonWingsSpent = 1
	b.Features.DragonWingsUntil = &end
	return &DragonWingsReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureDragonWings, StartedAt: now, EndsAt: end, FlySpeedFeet: DragonWingsFlySpeed, SourceIDs: []string{dragonWingsSourceID()}}, nil
}

// DismissDragonWings ends manifested wings early. It takes no action and gives
// the use back to no one.
func DismissDragonWings(b *Build, sheet *CharacterSheet, now int) (*DragonWingsReceipt, error) {
	end, active := DragonWingsActiveUntil(b, now)
	if !hasDragonWings(b, sheet) || !active {
		return nil, fmt.Errorf("no manifested Dragon Wings to dismiss")
	}
	b.Features.DragonWingsUntil = nil
	return &DragonWingsReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureDragonWings, StartedAt: end - DragonWingsSeconds, EndsAt: 0, SourceIDs: []string{dragonWingsSourceID()}}, nil
}

// RestoreDragonWings spends 3 Sorcery Points to regain the spent use. The use
// must be spent, and the points must remain.
func RestoreDragonWings(b *Build, sheet *CharacterSheet) (*DragonWingsReceipt, error) {
	points, _ := resourceUses(sheet, ResourceSorceryPoints)
	if !hasDragonWings(b, sheet) || b.Features.DragonWingsSpent != 1 || points < DragonWingsRestoreCost {
		return nil, fmt.Errorf("Dragon Wings restoration needs a spent use and %d Sorcery Points", DragonWingsRestoreCost)
	}
	b.Features.SorceryPointsSpent += DragonWingsRestoreCost
	b.Features.DragonWingsSpent = 0
	return &DragonWingsReceipt{RulesVersion: "srd-5.2.1", Kind: FeatureDragonWings, PointsSpent: DragonWingsRestoreCost, SourceIDs: []string{dragonWingsSourceID(), fontOfMagicSource}}, nil
}

// ApplyDragonWings lists manifested wings and their Fly Speed on the sheet.
func ApplyDragonWings(b *Build, sheet *CharacterSheet, now int) {
	if end, active := DragonWingsActiveUntil(b, now); active && hasDragonWings(b, sheet) {
		sheet.Capabilities = append(sheet.Capabilities, Capability{"dragon-wings-active", fmt.Sprintf("Dragon Wings manifested: Fly Speed %d feet until campaign second %d (%d seconds left)", DragonWingsFlySpeed, end, end-now), dragonWingsSourceID(), false})
	}
}

// draconicResilienceAC is the Armor Class an unarmored Draconic Sorcerer
// derives: 10 plus Dexterity and Charisma modifiers.
func draconicResilienceAC(sheet *CharacterSheet) Value {
	subclass, _ := classSubclass("sorcerer")
	return derived(Term{Label: "Draconic Resilience base Armor Class", Value: 10, SourceID: subclass.FeatureSourceID("draconic-resilience")},
		term("dexterity", sheet.Abilities["dexterity"].Modifier.Value, "character/ability-modifiers"),
		term("charisma", sheet.Abilities["charisma"].Modifier.Value, "character/ability-modifiers"))
}

// elementalAffinityResistance is the Resistance the chosen type gives.
func elementalAffinityResistance(damageType string) ResistanceSource {
	subclass, _ := classSubclass("sorcerer")
	return ResistanceSource{ID: "draconic-elemental-affinity", DamageType: damageType, Name: "Elemental Affinity", Origin: subclass.FeatureSourceID("elemental-affinity"), Ends: "never while you keep the feature"}
}

// hasDraconicFeature reports a Draconic Sorcerer whose class level reaches the
// feature, by running the catalogue's predicates.
func hasDraconicFeature(level int, subclass, feature string) bool {
	granted, err := DraconicGrants(ClassStanding{Class: "sorcerer", Level: level}, subclass)
	return err == nil && slices.ContainsFunc(granted, func(f SubclassFeature) bool { return f.ID == feature })
}
