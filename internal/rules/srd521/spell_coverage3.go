package srd521

import (
	"fmt"
	"slices"
)

// The third spell-coverage wave (SRD 5.2.1 PDF pp. 129, 132, 139, 141 and 150;
// adapted, see Attribution): spells whose effect lives in the encounter, on the
// player's own turns and on the foes' attacks against it. They are cohort
// spells: a caster whose printed list names one casts it through the spell
// cohort path, in an active encounter only. Nothing here grants production
// casting.
const (
	MirrorImageSpell        = "mirror-image"
	FireShieldSpell         = "fire-shield"
	ExpeditiousRetreatSpell = "expeditious-retreat"
	HasteSpell              = "haste"

	// MirrorImageCount is how many duplicates one casting makes, and
	// MirrorImageHitFrom is the lowest d6 face that sends a hit to one.
	MirrorImageCount   = 3
	MirrorImageHitFrom = 3
	// MirrorImageSource is the source of the duplicates' receipts.
	MirrorImageSource = prefix + "spells/mirror-image"

	// Fire Shield's choice of shield, and the damage its eruption deals.
	FireShieldWarm  = "warm"
	FireShieldChill = "chill"
	FireShieldDice  = 2
	FireShieldSides = 8
	// FireShieldSource is the source of the shield's Resistance and eruption.
	FireShieldSource = prefix + "spells/fire-shield"

	// HasteArmorBonus is the Armor Class Haste adds. Its Speed doubles and the
	// creature has Advantage on Dexterity saving throws.
	HasteArmorBonus = 2
	// HasteSource is the source of Haste's benefits and of its lethargy.
	HasteSource = prefix + "spells/haste"
	// HasteActionAttack and the rest are what Haste's extra action can be.
	HasteActionAttack = "attack"

	// BestowCurseSpell is a level 3 Action, Concentration up to 1 minute (10
	// minutes with a level 4 slot): a creature the caster touches makes a Wisdom
	// saving throw or is cursed with one effect of the caster's choice.
	BestowCurseSpell  = "bestow-curse"
	BestowCurseSource = prefix + "spells/bestow-curse"
	// The curses that are not an ability: Disadvantage on attack rolls against
	// the caster, the Dodge action unless a Wisdom save succeeds at the start
	// of each of its turns, and 1d8 Necrotic damage more from the caster's
	// attacks.
	BestowCurseAttack   = "attack"
	BestowCurseDodge    = "dodge"
	BestowCurseNecrotic = "necrotic"
	// BestowCurseDodgeCommand is the budget mark of a creature that must take
	// the Dodge action this turn.
	BestowCurseDodgeCommand = "bestow-curse-dodge"
	BestowCurseDie          = 8
	// BestowCurseAttackDisadvantage labels the Disadvantage a cursed creature
	// has on attack rolls against the caster.
	BestowCurseAttackDisadvantage = "Bestow Curse: the attacker has Disadvantage on attack rolls against its caster"
	// ConfusionSpell is a level 4 Action, Concentration up to 1 minute: each
	// creature in a 10-foot-radius Sphere within 90 feet (5 feet more for each
	// slot level above 4) makes a Wisdom saving throw. A creature that fails
	// can't take Bonus Actions or Reactions and rolls a d10 at the start of each
	// of its turns, and ends the spell on itself with a Wisdom save at the end
	// of each turn.
	ConfusionSpell  = "confusion"
	ConfusionSource = prefix + "spells/confusion"
	// The budget marks of the turn table's results: no action and no move, or
	// one melee attack without moving.
	ConfusionIdle   = "confusion-idle"
	ConfusionAttack = "confusion-attack"
	// ExpeditiousRetreatSource is the source of the Dash it grants.
	ExpeditiousRetreatSource = prefix + "spells/expeditious-retreat"
	// ExpeditiousRetreatEntry is the Dash intent's entry for the Bonus Action
	// Dash the spell allows while the caster concentrates.
	ExpeditiousRetreatEntry = "expeditious-retreat"
)

// coverage3Spells are the third wave's spells.
var coverage3Spells = []CohortSpell{
	{ID: MirrorImageSpell, Label: "Mirror Image", Level: 2, Casting: CastingAction, Somatic: true},
	{ID: FireShieldSpell, Label: "Fire Shield", Level: 4, Casting: CastingAction, Somatic: true, MaterialText: "a bit of phosphorus or a firefly"},
	{ID: ExpeditiousRetreatSpell, Label: "Expeditious Retreat", Level: 1, Casting: CastingBonusAction, Concentration: 600, Somatic: true},
	{ID: HasteSpell, Label: "Haste", Level: 3, Casting: CastingAction, Concentration: 60, RangeFeet: 30, Somatic: true, MaterialText: "a shaving of licorice root"},
}

// coverage3AreaSpells are the third wave's spells that save a creature the
// caster touches, cast like Bane and Ray of Enfeeblement.
var coverage3AreaSpells = []CohortSpell{
	{ID: BestowCurseSpell, Label: "Bestow Curse", Level: 3, Casting: CastingAction, Concentration: 60, RangeFeet: 5, Somatic: true},
	{ID: ConfusionSpell, Label: "Confusion", Level: 4, Casting: CastingAction, Concentration: 60, RangeFeet: 90, Somatic: true, MaterialText: "three nutshells"},
}

func init() {
	// Confusion: a Sphere that grows by 5 feet for each slot level above 4.
	areaSpells[ConfusionSpell] = AreaSpell{Shape: "sphere", SizeFeet: 10, SizePerSlot: 5, Ability: "wisdom", Effect: EffectConfusion}
}

// ConfusionTurn is what the d10 at the start of an affected creature's turn
// decides: Idle for no move and no action (1 to 6; a 1 also moves it in a
// random direction, which Edda has no map to apply), Attack for one melee
// attack against a creature within reach and no move (7 and 8), and Normal when
// the creature chooses its behavior (9 and 10).
func ConfusionTurn(d10 int) string {
	switch {
	case d10 >= 9:
		return "normal"
	case d10 >= 7:
		return ConfusionAttack
	}
	return ConfusionIdle
}

// BestowCurseSeconds is how long the caster concentrates on the curse with
// slot: 1 minute, or 10 minutes with a level 4 slot. A level 5 or higher slot
// needs no Concentration, so this says 0 for it (PDF p. 112).
func BestowCurseSeconds(slot int) int {
	switch slot {
	case 3:
		return 60
	case 4:
		return 600
	}
	return 0
}

// BestowCurseDuration is how long the curse lasts with slot: 1 minute (level 3
// slot), 10 minutes (4), 8 hours (5 and 6), 24 hours (7 and 8), and until
// dispelled with a level 9 slot, for which forever is true and seconds is 0. A
// level below 3 or above 9 is no casting and says 0, false.
func BestowCurseDuration(slot int) (seconds int, forever bool) {
	switch {
	case slot == 3 || slot == 4:
		return BestowCurseSeconds(slot), false
	case slot == 5 || slot == 6:
		return 8 * 3600, false
	case slot == 7 || slot == 8:
		return 24 * 3600, false
	case slot == 9:
		return 0, true
	}
	return 0, false
}

// BestowCurseChoice reads a curse choice: an ability name, or one of the three
// other curses. ability is the ability a curse of the first kind names.
func BestowCurseChoice(choice string) (kind, ability string, ok bool) {
	switch {
	case slices.Contains(abilityNames, choice):
		return "ability", choice, true
	case choice == BestowCurseAttack || choice == BestowCurseDodge || choice == BestowCurseNecrotic:
		return choice, "", true
	}
	return "", "", false
}

// RollBestowCurse rolls the extra 1d8 Necrotic damage of one attack that
// dealt damage to a cursed creature: two dice on a Critical Hit, nothing on a
// miss.
func RollBestowCurse(outcome string, dice Dice) (*ExtraDamage, error) {
	count := 1
	switch outcome {
	case "critical-hit":
		count = 2
	case "hit":
	default:
		return nil, nil
	}
	rolls, total, err := RollCohortDice(count, BestowCurseDie, dice)
	if err != nil {
		return nil, err
	}
	return &ExtraDamage{Dice: rolls, Damage: total, DamageType: "necrotic"}, nil
}

// IsCoverage3Spell reports a self spell of this wave.
func IsCoverage3Spell(id string) bool {
	return slices.ContainsFunc(coverage3Spells, func(s CohortSpell) bool { return s.ID == id })
}

func coverage3Choices(id string) []SpellChoice {
	if id == BestowCurseSpell {
		var out []SpellChoice
		for _, ability := range abilityNames {
			out = append(out, SpellChoice{ID: ability, Label: "Disadvantage on " + ability + " ability checks and saving throws"})
		}
		return append(out,
			SpellChoice{ID: BestowCurseAttack, Label: "Disadvantage on attack rolls against you"},
			SpellChoice{ID: BestowCurseDodge, Label: "A Wisdom save at the start of each of its turns or it takes the Dodge action"},
			SpellChoice{ID: BestowCurseNecrotic, Label: "1d8 Necrotic damage more when you damage it with an attack"})
	}
	if id == FireShieldSpell {
		return []SpellChoice{
			{ID: FireShieldWarm, Label: "A warm shield: Resistance to Cold damage, and a 2d8 Fire eruption against melee hitters"},
			{ID: FireShieldChill, Label: "A chill shield: Resistance to Fire damage, and a 2d8 Cold eruption against melee hitters"},
		}
	}
	return nil
}

// FireShieldType is the damage type of the eruption a shield deals: Fire for
// the warm shield, Cold for the chill one. A choice that names neither is "".
func FireShieldType(choice string) string {
	switch choice {
	case FireShieldWarm:
		return "fire"
	case FireShieldChill:
		return "cold"
	}
	return ""
}

// FireShieldResistedType is the damage type a shield resists: Cold for the warm
// shield, Fire for the chill one.
func FireShieldResistedType(choice string) string {
	switch choice {
	case FireShieldWarm:
		return "cold"
	case FireShieldChill:
		return "fire"
	}
	return ""
}

// FireShieldResistances is the Resistance the chosen shield gives, from one
// cast.
func FireShieldResistances(castID, choice string) []ResistanceSource {
	damageType := FireShieldResistedType(choice)
	if damageType == "" {
		return nil
	}
	return []ResistanceSource{{ID: FireShieldSpell + "-" + castID + "-" + damageType, DamageType: damageType, Name: "Fire Shield (" + choice + " shield)", Origin: "Fire Shield", Ends: "when the spell ends"}}
}

// FireShieldEruption is what the shield does to one creature that hit its
// wearer with a melee attack roll from within 5 feet.
type FireShieldEruption struct {
	Dice       []int    `json:"dice"`
	Damage     int      `json:"damage"`
	DamageType string   `json:"damage_type"`
	Shield     string   `json:"shield"`
	SourceIDs  []string `json:"source_ids"`
	// Resistance names the attacker's own Resistance that halved it.
	Resistance *ResistanceReceipt `json:"resistance,omitempty"`
}

// RollFireShield rolls the eruption's 2d8 for the chosen shield.
func RollFireShield(choice string, dice Dice) (*FireShieldEruption, error) {
	damageType := FireShieldType(choice)
	if damageType == "" {
		return nil, fmt.Errorf("choose a warm or a chill shield")
	}
	rolls, total, err := RollCohortDice(FireShieldDice, FireShieldSides, dice)
	if err != nil {
		return nil, err
	}
	return &FireShieldEruption{Dice: rolls, Damage: total, DamageType: damageType, Shield: choice, SourceIDs: []string{FireShieldSource}}, nil
}

// MirrorImageReceipt is the account of one hit on a creature with duplicates.
// Remaining is how many it had before the hit and After how many it has now.
// Redirected says one duplicate was hit instead; Bypassed names why the
// attacker was not fooled.
type MirrorImageReceipt struct {
	Dice       []int    `json:"dice,omitempty"`
	Remaining  int      `json:"remaining"`
	After      int      `json:"after"`
	Redirected bool     `json:"redirected"`
	Bypassed   string   `json:"bypassed,omitempty"`
	SourceIDs  []string `json:"source_ids"`
}

// ResolveMirrorImage settles one hit on a creature with images duplicates: a d6
// for each, and if any shows 3 or higher one duplicate is hit instead and
// destroyed. It rolls nothing without a duplicate.
func ResolveMirrorImage(images int, dice Dice) (*MirrorImageReceipt, error) {
	if images < 1 || images > MirrorImageCount {
		return nil, fmt.Errorf("no duplicates remain")
	}
	rolls, _, err := RollCohortDice(images, 6, dice)
	if err != nil {
		return nil, err
	}
	r := &MirrorImageReceipt{Dice: rolls, Remaining: images, After: images, SourceIDs: []string{MirrorImageSource}}
	if slices.ContainsFunc(rolls, func(d int) bool { return d >= MirrorImageHitFrom }) {
		r.Redirected = true
		r.After--
	}
	return r, nil
}

// MirrorImageBypass is the receipt of a hit by an attacker the duplicates don't
// fool: one that is Blinded or has Blindsight or Truesight.
func MirrorImageBypass(images int, reason string) *MirrorImageReceipt {
	return &MirrorImageReceipt{Remaining: images, After: images, Bypassed: reason, SourceIDs: []string{MirrorImageSource}}
}

// Note words the receipt for the turn's narrative; a nil receipt says nothing.
func (r *MirrorImageReceipt) Note() string {
	switch {
	case r == nil:
		return ""
	case r.Bypassed != "":
		return fmt.Sprintf(" Mirror Image: %d duplicates, but %s, so they don't fool it.", r.Remaining, r.Bypassed)
	case r.Redirected:
		return fmt.Sprintf(" Mirror Image: d6 %v, so a duplicate is hit instead and destroyed (%d left).", r.Dice, r.After)
	}
	return fmt.Sprintf(" Mirror Image: d6 %v, so no duplicate takes the hit (%d left).", r.Dice, r.After)
}

// Note words the eruption for the turn's narrative; a nil one says nothing.
func (e *FireShieldEruption) Note() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf(" Fire Shield (%s): the attacker takes %d %s damage (%v).", e.Shield, e.Damage, e.DamageType, e.Dice) + ResistanceNote(e.Resistance)
}
