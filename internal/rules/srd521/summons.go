package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
)

// Summoned creatures (docs/summons.md). A summon is a creature a spell made,
// bound to its caster and to the cast that made it. It is stored on the
// creature's own NPC row (SummonKey), so it exists outside encounters, and it
// joins its caster's encounters as an ally. Its statistics are a pinned stat
// block: the Skeleton or the Zombie of Animate Dead (SRD 5.2.1 PDF p. 108;
// adapted, see Attribution).
const (
	SummonKey     = "srd521_summon"
	SummonProfile = "summon-v1"

	SummonSkeleton = "skeleton"
	SummonZombie   = "zombie"

	AnimateDeadSpell = "animate-dead"
	// CohortReassert recasts Animate Dead to reassert control over creatures
	// the caster animated, instead of animating a new one.
	CohortReassert = "reassert"

	AnimateDeadRangeFeet      = 10
	AnimateDeadCommandFeet    = 60
	AnimateDeadControlSeconds = 24 * 3600

	// AnimateRemainsKey is the trusted ruling, on a dead NPC's row, of what
	// Animate Dead can raise from it.
	AnimateRemainsKey     = "srd521_animate_remains"
	AnimateRemainsProfile = "animate-remains-v1"

	// Commands an Animate Dead creature follows in an encounter. With none it
	// takes the Dodge action.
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
	// ControlledUntil is the campaign second the caster's control ends.
	ControlledUntil int    `json:"controlled_until"`
	Command         string `json:"command,omitempty"`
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

// Validate requires the profile, an Animate Dead creature with its current
// pinned revision, a caster and a cast.
func (s Summon) Validate() error {
	if s.Profile != SummonProfile || s.Source != AnimateDeadSpell || s.CasterID == "" || s.CastID == "" || s.ControlledUntil < 0 || (s.Command != "" && s.Command != SummonCommandAttack && s.Command != SummonCommandDodge) {
		return fmt.Errorf("unsupported summon")
	}
	if _, err := s.Record(); err != nil {
		return err
	}
	return nil
}

// Record is the summon's validated stat block at its pinned revision.
func (s Summon) Record() (Monster, error) {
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
func (s Summon) Controls(caster string, now int) bool {
	return s.CasterID == caster && now < s.ControlledUntil
}

// ResolveSummonAttack makes the creature's melee attack at a target within 5
// feet: the Skeleton's Shortsword or the Zombie's Slam.
func ResolveSummonAttack(s Summon, armorClass int, target IncomingAttack, dice Dice) (*AttackReceipt, error) {
	switch s.Kind {
	case SummonSkeleton:
		return ResolveSkeletonAttack(SkeletonProfile{Version: s.Version, ActionID: SkeletonShortsword}, armorClass, 5, target, dice)
	case SummonZombie:
		return ResolveZombieSlam(ZombieProfile{Version: s.Version, ActionID: "slam"}, armorClass, target, dice)
	}
	return nil, fmt.Errorf("unsupported summon")
}

// SummonDamage is the damage the creature takes from one instance after its
// stat block's Vulnerability and Immunity.
func SummonDamage(s Summon, damageType string, amount int) int {
	switch {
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

// Reassert renews the caster's control for 24 hours from now. Control that
// has already ended can't be reasserted.
func (s Summon) Reassert(caster string, now int) (Summon, error) {
	if s.Source != AnimateDeadSpell || !s.Controls(caster, now) {
		return Summon{}, fmt.Errorf("Animate Dead reasserts control only over your own creatures before your control ends")
	}
	s.ControlledUntil = now + AnimateDeadControlSeconds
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
