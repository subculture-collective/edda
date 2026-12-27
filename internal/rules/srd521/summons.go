package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Summoned creatures (docs/summons.md). A summon is a creature a spell made,
// bound to its caster and to the cast that made it. It is stored on the
// creature's own NPC row (SummonKey), so it exists outside encounters, and it
// joins its caster's encounters as an ally. Its statistics are a pinned stat
// block: the Skeleton or the Zombie of Animate Dead (SRD 5.2.1 PDF p. 108;
// adapted, see Attribution), or those of the spells in the files beside this
// one.
const (
	SummonKey     = "srd521_summon"
	SummonProfile = "summon-v1"

	SummonSkeleton = "skeleton"
	SummonZombie   = "zombie"

	AnimateDeadSpell = "animate-dead"
	// FindFamiliarSpell makes a familiar: a summon of any of the small
	// creature Beasts (familiar.go) that stays until it is dismissed.
	FindFamiliarSpell = "find-familiar"
	// CohortReassert recasts Animate Dead or Create Undead to reassert control
	// over creatures the caster raised with it, instead of raising new ones.
	CohortReassert = "reassert"

	AnimateDeadRangeFeet      = 10
	AnimateDeadCommandFeet    = 60
	AnimateDeadControlSeconds = 24 * 3600

	// AnimateRemainsKey is the trusted ruling, on a dead NPC's row, of what
	// Animate Dead can raise from it.
	AnimateRemainsKey     = "srd521_animate_remains"
	AnimateRemainsProfile = "animate-remains-v1"

	// Commands a raised undead follows in an encounter. With none it takes the
	// Dodge action.
	SummonCommandAttack = "attack"
	SummonCommandDodge  = "dodge"

	animateDeadSource = prefix + "spells/animate-dead"
)

// Summon is a creature's bond to the spell that made it. Command is the order
// it follows in the current encounter; the stored row never holds one.
type Summon struct {
	Profile string `json:"profile"`
	Kind    string `json:"kind"`
	// Version pins the stat block's record revision.
	Version  string `json:"version"`
	Source   string `json:"source"`
	CasterID string `json:"caster_id"`
	CastID   string `json:"cast_id"`
	// ControlledUntil is the campaign second the caster's control ends. A
	// familiar has none: it is 0 and the familiar stays until it is dismissed
	// or drops to 0 Hit Points. Control over Finger of Death's Zombie has no end
	// either.
	ControlledUntil int    `json:"controlled_until"`
	Command         string `json:"command,omitempty"`
	// CommandFoe is the foe that a familiar was told to help against.
	CommandFoe string `json:"command_foe,omitempty"`
	// Type is the creature type a familiar's caster chose in place of Beast:
	// "celestial", "fey" or "fiend". Empty keeps Beast.
	Type string `json:"creature_type,omitempty"`
	// ChainForm records the special form authorized by a completed Pact cast.
	ChainForm bool `json:"chain_form,omitempty"`
	// WildCompanion marks a Druid's familiar, which disappears when the
	// Druid completes a Long Rest.
	WildCompanion bool `json:"wild_companion,omitempty"`
	// Size is a Mummy's, Medium or Small, or an animated object's, on which its
	// stat block depends: ObjectMedium, ObjectLarge or ObjectHuge. It is also the one a
	// creature that True Polymorph made of an object has.
	Size string `json:"size,omitempty"`
	// Investment is the Speed Investment of the Chain Master gave the
	// familiar, "fly" or "swim"; empty for a familiar it did not infuse.
	Investment string `json:"investment,omitempty"`
	// Dismissed marks a familiar the caster sent to a pocket dimension.
	Dismissed bool `json:"dismissed,omitempty"`
	// A steed, an animated object, a giant insect and a Draconic Spirit keep the cast's slot
	// level and the caster's spell attack bonus. An animated object keeps the caster's
	// spellcasting ability modifier too, and the others the save DC. A steed also keeps
	// whether its Bonus Action is spent until a Long Rest.
	Slot        int  `json:"slot,omitempty"`
	Modifier    int  `json:"modifier,omitempty"`
	AttackBonus int  `json:"attack_bonus,omitempty"`
	SaveDC      int  `json:"save_dc,omitempty"`
	BonusSpent  bool `json:"bonus_spent,omitempty"`
	// A Draconic Spirit has its caster's Proficiency Bonus and the breath damage chosen when
	// it was called. Brief marks one that needs no Concentration (Dragon Companion).
	ProficiencyBonus int    `json:"proficiency_bonus,omitempty"`
	Breath           string `json:"breath,omitempty"`
	Brief            bool   `json:"brief,omitempty"`
	// FromItem marks a steed an item's casting summoned: it keeps the item's
	// attack bonus and save DC when the caster's own change.
	FromItem bool `json:"from_item,omitempty"`
	// MaxHP is the Hit Point maximum of a simulacrum, and of a Phantom Steed, which fades
	// once it has fewer.
	MaxHP int `json:"max_hp,omitempty"`
	// Stays says that a servant keeps to where it is when its caster goes elsewhere.
	Stays bool `json:"stays,omitempty"`
	// Wight is the creature that a Zombie obeys, and through it the caster: the Wight
	// of Create Undead whose Life Drain killed the Humanoid that it was (wight.go).
	Wight string `json:"wight,omitempty"`
	// Fading marks a Phantom Steed whose spell is over. It is gone at ControlledUntil.
	Fading bool `json:"fading,omitempty"`
}

// DecodeSummon strictly reads a stored summon. Missing is none.
func DecodeSummon(raw []byte) (*Summon, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var s Summon
	if err := decoder.Decode(&s); err != nil {
		return nil, fmt.Errorf("unsupported summon")
	}
	return &s, s.Validate()
}

// Validate requires the profile, a creature of a known spell with its current
// pinned revision, a caster and a cast.
func (s Summon) Validate() error {
	if s.Profile != SummonProfile || s.CasterID == "" || s.CastID == "" || s.ControlledUntil < 0 || !s.commandAllowed() || (s.Investment != "" && (s.Source != FindFamiliarSpell || !slices.Contains(investmentMovements, s.Investment))) {
		return fmt.Errorf("unsupported summon")
	}
	if s.Size != "" && s.Source != CreateUndeadSpell && !s.Animated() && !s.Transformed() && !s.Copied() || !s.SharesInitiative() && (s.Slot != 0 || s.AttackBonus != 0) ||
		!s.Animated() && s.Modifier != 0 || !s.Steed() && (s.SaveDC != 0 && !s.Insect() && !s.Draconic() || s.BonusSpent) || !s.Draconic() && (s.ProficiencyBonus != 0 || s.Breath != "" || s.Brief) || !s.Serves() && (s.MaxHP != 0 && !s.Phantom() || s.Stays) || s.Fading && !s.Phantom() {
		return fmt.Errorf("unsupported summon")
	}
	if s.Wight != "" && (s.Source != CreateUndeadSpell || s.Kind != SummonZombie) {
		return fmt.Errorf("unsupported summon")
	}
	switch s.Source {
	case FindSteedSpell:
		if s.ControlledUntil != 0 || s.Command != "" || s.Dismissed || s.ChainForm || s.SaveDC < 1 {
			return fmt.Errorf("unsupported summon")
		}
	case FingerOfDeathSpell:
		if s.Kind != SummonZombie || s.ControlledUntil != 0 || s.Type != "" || s.Dismissed || s.ChainForm || s.WildCompanion {
			return fmt.Errorf("unsupported summon")
		}
	case AnimateDeadSpell, CreateUndeadSpell, AnimateObjectsSpell, TruePolymorphSpell, GiantInsectSpell, SummonDragonSpell:
		if s.Type != "" || s.Dismissed || s.ChainForm || s.WildCompanion {
			return fmt.Errorf("unsupported summon")
		}
	case PhantomSteedSpell:
		if !s.phantomValid() {
			return fmt.Errorf("unsupported summon")
		}
	case PlanarAllySpell, PlanarBindingSpell, SimulacrumSpell:
		if !s.servantValid() {
			return fmt.Errorf("unsupported summon")
		}
	case FindFamiliarSpell:
		if s.ControlledUntil != 0 || (s.Type != "" && !slices.Contains(familiarTypes, s.Type)) || (s.WildCompanion && (s.Type != "fey" || s.ChainForm)) {
			return fmt.Errorf("unsupported summon")
		}
	default:
		return fmt.Errorf("unsupported summon")
	}
	if _, err := s.Record(); err != nil {
		return err
	}
	return nil
}

// commandAllowed reports a command this creature can follow. A raised undead or
// an animated object attacks or dodges. A familiar takes an action of its stat block other
// than an attack, and attacks when Investment of the Chain Master infused it.
func (s Summon) commandAllowed() bool {
	switch s.Command {
	case "":
		return true
	case SummonCommandDodge:
		return s.Commanded()
	case SummonCommandAttack:
		return s.Commanded() || s.Investment != ""
	case SummonCommandAttackNecrotic, SummonCommandAttackRadiant:
		return s.Investment != ""
	}
	return s.Order() != nil
}

// Record is the summon's validated stat block at its pinned revision.
func (s Summon) Record() (Monster, error) {
	if s.Source == FindSteedSpell {
		return steedRecord(s)
	}
	if s.Animated() {
		return animatedObjectRecord(s)
	}
	if s.Insect() {
		return insectRecord(s)
	}
	if s.Draconic() {
		return draconicRecord(s)
	}
	if s.Phantom() {
		return phantomRecord(s)
	}
	if s.Source == FindFamiliarSpell {
		m, version, err := familiarRecord(s.Kind)
		if err != nil || (s.ChainForm && (!chainForm(s.Kind) || s.Type != "")) || (!s.ChainForm && !IsFamiliarForm(s.Kind)) {
			return Monster{}, fmt.Errorf("unsupported summon")
		}
		if version != s.Version {
			return Monster{}, fmt.Errorf("unsupported summon revision")
		}
		if s.Investment != "" {
			m.Speeds = investedSpeeds(m.Speeds, s.Investment)
		}
		return m, nil
	}
	if s.Transformed() {
		return transformedRecord(s)
	}
	if s.Serves() {
		return servantRecord(s)
	}
	if foe := s.Roster(); foe != nil {
		if _, ok := undeadRaised[s.Kind]; !ok {
			return Monster{}, fmt.Errorf("unsupported summon")
		}
		return foe.Record()
	}
	var m Monster
	var version string
	var err error
	switch s.Kind {
	case SummonSkeleton:
		m, version, err = SkeletonRecord()
	case SummonZombie:
		m, version, err = ZombieRecord()
	default:
		return Monster{}, fmt.Errorf("unsupported summon")
	}
	if err != nil {
		return Monster{}, err
	}
	if version != s.Version {
		return Monster{}, fmt.Errorf("unsupported summon revision")
	}
	return m, nil
}

// Controls reports that caster controls the creature at campaign second now.
// A dismissed familiar is in its pocket dimension and is not controlled.
func (s Summon) Controls(caster string, now int) bool {
	switch s.Source {
	case FindFamiliarSpell:
		return s.CasterID == caster && !s.Dismissed
	case FindSteedSpell, FingerOfDeathSpell, SimulacrumSpell:
		return s.CasterID == caster
	}
	return s.CasterID == caster && now < s.ControlledUntil
}

// ResolveSummonAttack makes the creature's melee attack at a target within 5
// feet: the Skeleton's Shortsword, the Zombie's or an animated object's Slam or,
// when Investment of the Chain Master infused it, a familiar's commanded attack. A Draconic
// Spirit's Rend reaches 10 feet.
func ResolveSummonAttack(s Summon, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	if s.Source == FindFamiliarSpell {
		if !s.Attacks() {
			return nil, fmt.Errorf("a familiar can't attack")
		}
		return resolveFamiliarAttack(s, armorClass, target, dice)
	}
	if s.Source == FindSteedSpell {
		return resolveSteedSlam(s, armorClass, target, dice)
	}
	if s.Animated() {
		return resolveObjectSlam(s, armorClass, target, dice)
	}
	if s.Draconic() {
		return resolveDraconicRend(s, armorClass, target, dice)
	}
	switch s.Kind {
	case SummonSkeleton:
		return ResolveSkeletonAttack(SkeletonProfile{Version: s.Version, ActionID: SkeletonShortsword}, armorClass, 5, target, dice)
	case SummonZombie:
		return ResolveZombieSlam(ZombieProfile{Version: s.Version, ActionID: "slam"}, armorClass, target, dice)
	}
	return nil, fmt.Errorf("unsupported summon")
}

// SummonDamage is the damage the creature takes from one instance after its
// stat block's Vulnerability and Immunity. A Draconic Spirit's Resistances count with
// whatever else it has (StatBlockDamage), since Resistances don't stack.
func SummonDamage(s Summon, damageType string, amount int) int {
	if s.Source == FindFamiliarSpell {
		// Whoever damages a roster form reads its stat block's own defenses.
		if s.familiarBlock() != nil {
			return amount
		}
		if c, err := SmallCreature(s.Kind); err == nil {
			return c.Damage(damageType, amount)
		}
		return amount
	}
	switch {
	case s.Animated():
		if m, err := s.Record(); err == nil && slices.Contains(m.Immunities, strings.ToLower(damageType)) {
			return 0
		}
	case s.Kind == SummonSkeleton:
		return SkeletonDamage(damageType, amount)
	case s.Kind == SummonZombie && ZombieImmuneTo(damageType):
		return 0
	}
	return amount
}

// AnimateRemains is the trusted ruling of what a dead creature's remains are:
// a pile of bones or a corpse, of the creature type and size it had.
type AnimateRemains struct {
	Profile string `json:"profile"`
	Remains string `json:"remains"`
	Type    string `json:"creature_type"`
	Size    string `json:"size"`
}

// DecodeAnimateRemains strictly reads a ruling; anything else is unknown.
func DecodeAnimateRemains(raw []byte) (AnimateRemains, error) {
	var r AnimateRemains
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if len(raw) == 0 || decoder.Decode(&r) != nil || r.Profile != AnimateRemainsProfile || (r.Remains != "bones" && r.Remains != "corpse") || r.Type == "" || r.Size == "" {
		return AnimateRemains{}, fmt.Errorf("unknown remains")
	}
	return r, nil
}

// Animatable reports remains Animate Dead can raise: the bones or corpse of a
// Medium or Small Humanoid.
func (r AnimateRemains) Animatable() bool {
	return r.Type == "humanoid" && (r.Size == "medium" || r.Size == "small")
}

// UnderGentleRepose reports remains a live Gentle Repose keeps from becoming
// Undead at campaign second now. Unreadable reposes count as protected, so
// the cast fails closed.
func UnderGentleRepose(properties []byte, now int) bool {
	var reposes []ReposeInterval
	if _, err := strictKey(properties, "srd521_gentle_repose", &reposes); err != nil {
		return true
	}
	return slices.ContainsFunc(reposes, func(r ReposeInterval) bool { return r.StartedAt <= now && now < r.ExpiresAt })
}

// NewAnimateDeadSummon is the creature Animate Dead makes of the remains: a
// Skeleton from bones or a Zombie from a corpse, under the caster's control
// for 24 hours from now. It returns the creature's stat block too.
func NewAnimateDeadSummon(r AnimateRemains, caster, cast string, now int) (Summon, Monster, error) {
	if !r.Animatable() || caster == "" || cast == "" || now < 0 {
		return Summon{}, Monster{}, fmt.Errorf("Animate Dead raises only the bones or corpse of a Medium or Small Humanoid")
	}
	kind := SummonZombie
	record := ZombieRecord
	if r.Remains == "bones" {
		kind, record = SummonSkeleton, SkeletonRecord
	}
	m, version, err := record()
	if err != nil {
		return Summon{}, Monster{}, err
	}
	return Summon{Profile: SummonProfile, Kind: kind, Version: version, Source: AnimateDeadSpell, CasterID: caster, CastID: cast, ControlledUntil: now + AnimateDeadControlSeconds}, m, nil
}

// Reassert renews the caster's control for 24 hours from cast, the second its
// casting ends. Control that ended before the casting began can't be reasserted.
func (s Summon) Reassert(caster string, began, cast int) (Summon, error) {
	if !s.Raised() || s.Forever() || s.Wight != "" || !s.Controls(caster, began) {
		return Summon{}, fmt.Errorf("control is reasserted only over your own creatures before your control ends")
	}
	s.ControlledUntil = cast + AnimateDeadControlSeconds
	return s, nil
}

// AnimateDeadCount is how many creatures a cast animates (one) or reasserts
// control over (four), plus two for each slot level above 3. Zero is an
// invalid slot.
func AnimateDeadCount(slot int, reassert bool) int {
	if slot < 3 || slot > 9 {
		return 0
	}
	base := 1
	if reassert {
		base = 4
	}
	return base + 2*(slot-3)
}
