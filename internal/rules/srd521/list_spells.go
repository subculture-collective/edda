package srd521

import (
	"encoding/json"
	"slices"
	"strings"
)

// Spells of the class lists that earlier waves left out (SRD 5.2.1 PDF pp.
// 110-112, 116, 124-125, 142-144, 146, 164-168 and 172-173; adapted, see
// Attribution): clouds, walls and lightning that lie on the ground, the
// spirits around a Cleric, two suggestions, whispers and a floating weapon.
const (
	// SpiritGuardiansSpell is a level 3 Action, Self, Concentration up to 10
	// minutes. Class casters cast it through the cohort; SpiritGuardians names
	// the same spell for the older isolated Cleric.
	SpiritGuardiansSpell = SpiritGuardians
	// GuardiansSpare casts it while designating foes it leaves unaffected.
	GuardiansSpare = "spare-foes"

	// CallLightningSpell is a level 3 Action, range 120 feet, Concentration up
	// to 10 minutes. A Magic action calls another bolt.
	CallLightningSpell = "call-lightning"

	// CloudkillSpell and IncendiaryCloudSpell are 20-foot-radius Spheres that
	// roll DriftFeet away from the caster at the start of each of its turns.
	CloudkillSpell       = "cloudkill"
	IncendiaryCloudSpell = "incendiary-cloud"
	DriftFeet            = 10

	// WallOfFireSpell burns whoever ends its turn within WallOfFireReach feet of
	// its hot side, with no saving throw.
	WallOfFireSpell   = "wall-of-fire"
	WallOfFireReach   = 10
	BladeBarrierSpell = "blade-barrier"
	WallOfThornsSpell = "wall-of-thorns"

	// DissonantWhispersSpell is a level 1 Action, range 60 feet, Verbal only.
	DissonantWhispersSpell = "dissonant-whispers"

	// SuggestionSpell charms one creature and MassSuggestionSpell up to twelve.
	// Edda plays two suggestions: to leave, and to stand down.
	SuggestionSpell       = "suggestion"
	MassSuggestionSpell   = "mass-suggestion"
	MassSuggestionTargets = 12
	SuggestLeave          = "suggest-leave"
	SuggestWait           = "suggest-wait"

	// SpiritualWeaponSpell is a level 2 Bonus Action, range 60 feet,
	// Concentration up to 1 minute. On later turns a Bonus Action moves the
	// weapon up to SpiritualWeaponMove feet and attacks again.
	SpiritualWeaponSpell = "spiritual-weapon"
	SpiritualWeaponMove  = 20
)

// listCircleSpells are this wave's spells with an area, a save or an attack.
var listCircleSpells = []CohortSpell{
	{ID: CallLightningSpell, Label: "Call Lightning", Level: 3, Casting: CastingAction, Concentration: 600, RangeFeet: 120, Somatic: true},
	{ID: CloudkillSpell, Label: "Cloudkill", Level: 5, Casting: CastingAction, Concentration: 600, RangeFeet: 120, Somatic: true},
	{ID: IncendiaryCloudSpell, Label: "Incendiary Cloud", Level: 8, Casting: CastingAction, Concentration: 60, RangeFeet: 150, Somatic: true},
	{ID: WallOfFireSpell, Label: "Wall of Fire", Level: 4, Casting: CastingAction, Concentration: 60, RangeFeet: 120, Somatic: true, MaterialText: "a piece of charcoal"},
	{ID: BladeBarrierSpell, Label: "Blade Barrier", Level: 6, Casting: CastingAction, Concentration: 600, RangeFeet: 90, Somatic: true},
	{ID: WallOfThornsSpell, Label: "Wall of Thorns", Level: 6, Casting: CastingAction, Concentration: 600, RangeFeet: 120, Somatic: true, MaterialText: "a handful of thorns"},
	{ID: DissonantWhispersSpell, Label: "Dissonant Whispers", Level: 1, Casting: CastingAction, RangeFeet: 60},
	{ID: SuggestionSpell, Label: "Suggestion", Level: 2, Casting: CastingAction, Concentration: 8 * 3600, RangeFeet: 30, MaterialText: "a drop of honey"},
	{ID: MassSuggestionSpell, Label: "Mass Suggestion", Level: 6, Casting: CastingAction, RangeFeet: 60, MaterialText: "a snake's tongue"},
	{ID: SpiritualWeaponSpell, Label: "Spiritual Weapon", Level: 2, Casting: CastingBonusAction, Concentration: 60, RangeFeet: 60, Somatic: true},
}

// listSelfSpells take no target but the caster.
var listSelfSpells = []CohortSpell{
	{ID: SpiritGuardiansSpell, Label: "Spirit Guardians", Level: 3, Casting: CastingAction, Concentration: SpiritGuardiansDurationSeconds, Somatic: true, MaterialText: "a prayer scroll"},
}

func init() {
	areaSpells[SpiritGuardiansSpell] = AreaSpell{Shape: "emanation", SizeFeet: SpiritGuardiansRadiusFeet, FromCaster: true, Ability: "wisdom", Damage: []DamageDice{{"radiant", 3, 8}}, HalfOnSave: true}
	areaSpells[CallLightningSpell] = AreaSpell{Shape: "sphere", SizeFeet: 5, Ability: "dexterity", Damage: []DamageDice{{"lightning", 3, 10}}, HalfOnSave: true}
	areaSpells[CloudkillSpell] = AreaSpell{Shape: "sphere", SizeFeet: 20, Ability: "constitution", Damage: []DamageDice{{"poison", 5, 8}}, HalfOnSave: true}
	areaSpells[IncendiaryCloudSpell] = AreaSpell{Shape: "sphere", SizeFeet: 20, Ability: "dexterity", Damage: []DamageDice{{"fire", 10, 8}}, HalfOnSave: true, Fixed: true}
	areaSpells[WallOfFireSpell] = AreaSpell{Shape: "wall", SizeFeet: 60, UpTo: true, Ability: "dexterity", Damage: []DamageDice{{"fire", 5, 8}}, HalfOnSave: true}
	areaSpells[BladeBarrierSpell] = AreaSpell{Shape: "wall", SizeFeet: 100, UpTo: true, Ability: "dexterity", Damage: []DamageDice{{"force", 6, 10}}, HalfOnSave: true, Fixed: true}
	areaSpells[WallOfThornsSpell] = AreaSpell{Shape: "wall", SizeFeet: 60, UpTo: true, Ability: "dexterity", Damage: []DamageDice{{"piercing", 7, 8}}, HalfOnSave: true}
	areaSpells[DissonantWhispersSpell] = AreaSpell{Shape: "creature", Ability: "wisdom", Damage: []DamageDice{{"psychic", 3, 6}}, HalfOnSave: true}

	passing := []string{ZoneEnters, ZoneTurnEnd}
	zoneRules[SpiritGuardiansSpell] = ZoneRule{Triggers: passing, Damage: true, Halves: true}
	zoneRules[CloudkillSpell] = ZoneRule{Obscurement: ObscurementHeavy, Triggers: passing, Damage: true, Drifts: true}
	zoneRules[IncendiaryCloudSpell] = ZoneRule{Obscurement: ObscurementHeavy, Triggers: passing, Damage: true, Drifts: true}
	zoneRules[WallOfFireSpell] = ZoneRule{Triggers: passing, Damage: true, Sure: true}
	zoneRules[BladeBarrierSpell] = ZoneRule{Difficult: true, Triggers: passing, Damage: true}
	zoneRules[WallOfThornsSpell] = ZoneRule{Thick: true, Triggers: passing, Damage: true, LaterType: "slashing"}

	afflictions[SuggestionSpell] = Affliction{Source: SourceID(SuggestionSpell), Ability: "wisdom", Seconds: 8 * 3600, DamageEnds: true, PlainSave: true, Creator: true, Concentration: true}
	afflictions[MassSuggestionSpell] = Affliction{Source: SourceID(MassSuggestionSpell), Ability: "wisdom", Seconds: 24 * 3600, DamageEnds: true, PlainSave: true, Creator: true}

	attackSpells[SpiritualWeaponSpell] = AttackSpell{Sides: 8, Type: "force", Dice: 1, AddModifier: true}
}

// IsListSelfSpell reports one of this wave's spells on the caster itself.
func IsListSelfSpell(id string) bool {
	return slices.ContainsFunc(listSelfSpells, func(s CohortSpell) bool { return s.ID == id })
}

// listChoices are this wave's explicit options.
func listChoices(id string) []SpellChoice {
	switch id {
	case SpiritGuardiansSpell:
		return []SpellChoice{{ID: GuardiansSpare, Label: "Spare the foes you choose"}}
	case CallLightningSpell:
		return []SpellChoice{{ID: CohortRepeat, Label: "Call down another bolt (Magic action; no slot)", Slotless: true}}
	case SpiritualWeaponSpell:
		return []SpellChoice{{ID: CohortRepeat, Label: "Move the weapon up to 20 feet and attack again (Bonus Action; no slot)", Slotless: true}}
	case CloudkillSpell, IncendiaryCloudSpell:
		return []SpellChoice{{CohortDisperse, "A strong wind disperses your cloud (no cost)", true}}
	case SuggestionSpell, MassSuggestionSpell:
		return []SpellChoice{
			{ID: SuggestWords, Label: "Suggest something in your own words"},
			{ID: SuggestLeave, Label: "Suggest leaving: it goes away from you on its turns"},
			{ID: SuggestWait, Label: "Suggest standing down: it stays put and does nothing on its turns"},
		}
	}
	return nil
}

// Suggested reports a course of activity a Suggestion gives. A creature follows
// it on every turn while the spell lasts, unlike a Dominate command.
func Suggested(choice string) bool { return choice == SuggestLeave || choice == SuggestWait }

// MassSuggestionSeconds is how long Mass Suggestion lasts with slot: 24 hours,
// or 10, 30 or 366 days with a level 7, 8 or 9 slot.
func MassSuggestionSeconds(slot int) int {
	const day = 24 * 3600
	switch slot {
	case 7:
		return 10 * day
	case 8:
		return 30 * day
	case 9:
		return 366 * day
	}
	return day
}

// SpiritGuardianDamage is the damage type of a class caster's Spirit Guardians, from
// the alignment its creation saved: Necrotic for an evil caster and Radiant for
// a good or neutral one.
func SpiritGuardianDamage(stats []byte) string {
	var stored struct {
		Cleric struct {
			Origin struct {
				Alignment string `json:"alignment"`
			} `json:"origin"`
		} `json:"srd521_cleric_admission"`
	}
	if json.Unmarshal(stats, &stored) == nil && strings.HasSuffix(strings.ToLower(stored.Cleric.Origin.Alignment), "evil") {
		return "necrotic"
	}
	return "radiant"
}
