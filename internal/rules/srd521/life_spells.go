package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// The spell cohort's healing and life spells (SRD 5.2.1 PDF pp. 111, 121, 122,
// 137, 147 and 159; adapted, see Attribution) and the durable facts they read:
// a creature's death, a Death Ward and reductions to a Hit Point maximum.
const (
	// DeathRecordKey holds the trusted account of one creature's death, in a
	// character's stats or an NPC's properties. The model can write neither.
	DeathRecordKey     = "srd521_death"
	deathRecordProfile = "death-v1"

	DeathByDamage        = "damage"
	DeathByMassiveDamage = "massive-damage"
	DeathBySaves         = "death-saves"
	DeathByInstantEffect = "instant-death"
	// DeathByOldAge is only ever a trusted ruling. Revivify refuses it.
	DeathByOldAge = "old-age"
	// DeathByHPMaximum is a Hit Point maximum reaching 0. No revival restores
	// a maximum, so Revivify and Raise Dead refuse it.
	DeathByHPMaximum = "hit-point-maximum"
	// DeathByDust leaves no body: every supported revival and Speak with Dead
	// refuse it.
	DeathByDust = "dust"
	// DeathRisen leaves no body either: it walks as Finger of Death's Zombie.
	DeathRisen = "risen"

	RevivifyMaxSeconds      = 60
	RevivifyDiamondID       = "diamond"
	RevivifyDiamondMinGP    = 300
	RestorationDustID       = "diamond-dust"
	RestorationDustMinGP    = 100
	AuraOfLifeRadiusFeet    = 30
	DeathWardDurationSecond = 8 * 3600

	// DeathWardKey holds a live Death Ward in a character's stats.
	DeathWardKey = "srd521_death_ward"

	// HPMaxReductionsKey holds the reductions to a character's Hit Point
	// maximum. While they are there, the saved maximum is lowered by them.
	HPMaxReductionsKey = "srd521_hp_max_reductions"

	ZeroHPDeathWard  = "death-ward"
	ZeroHPAuraOfLife = "aura-of-life"
)

var revivableCauses = []string{DeathByDamage, DeathByMassiveDamage, DeathBySaves, DeathByInstantEffect, DeathByExhaustion}

// DeathRecord states when, in campaign seconds, a creature died and of what.
type DeathRecord struct {
	Profile string `json:"profile"`
	DiedAt  int    `json:"died_at"`
	Cause   string `json:"cause"`
}

// NewDeathRecord records a death resolved by the server.
func NewDeathRecord(diedAt int, cause string) DeathRecord {
	return DeathRecord{Profile: deathRecordProfile, DiedAt: diedAt, Cause: cause}
}

// strictKey decodes the value saved under key, refusing unknown fields. found
// is false when the key is missing.
func strictKey(data []byte, key string, out any) (found bool, err error) {
	var envelope map[string]json.RawMessage
	if len(data) == 0 || json.Unmarshal(data, &envelope) != nil || len(envelope[key]) == 0 {
		return false, nil
	}
	d := json.NewDecoder(bytes.NewReader(envelope[key]))
	d.DisallowUnknownFields()
	return true, d.Decode(out)
}

// Revivable reports whether the creature whose stats or properties these are
// can be revived by Revivify at campaign second now: its death is recorded,
// was not from old age and left a body, and at most one minute of it counts. Time under Gentle
// Repose does not count. A missing, unreadable or future record is unknown.
func Revivable(data []byte, now int) bool {
	var death DeathRecord
	if found, err := strictKey(data, DeathRecordKey, &death); !found || err != nil {
		return false
	}
	var reposes []ReposeInterval
	if _, err := strictKey(data, "srd521_gentle_repose", &reposes); err != nil {
		return false
	}
	return death.Profile == deathRecordProfile && slices.Contains(revivableCauses, death.Cause) && death.DiedAt >= 0 && death.DiedAt <= now && RevivalElapsed(death.DiedAt, now, reposes) <= RevivifyMaxSeconds
}

// DeathWardEffect is one Death Ward on one character.
type DeathWardEffect struct {
	CastID    string `json:"cast_id"`
	CasterID  string `json:"caster_id"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
}

// DecodeDeathWard strictly reads a stored Death Ward; missing is none.
func DecodeDeathWard(stats []byte) (*DeathWardEffect, error) {
	var ward DeathWardEffect
	found, err := strictKey(stats, DeathWardKey, &ward)
	if !found {
		return nil, nil
	}
	if err != nil || ward.CastID == "" || ward.CasterID == "" || ward.StartedAt < 0 || ward.ExpiresAt-ward.StartedAt != DeathWardDurationSecond {
		return nil, fmt.Errorf("invalid saved Death Ward effect")
	}
	return &ward, nil
}

// Live reports a ward that protects at campaign second now.
func (w *DeathWardEffect) Live(now int) bool {
	return w != nil && w.StartedAt <= now && w.ExpiresAt > now
}

// DeathWardDrop replaces the first drop to 0 Hit Points, death by massive
// damage included: the creature drops to 1 instead and the spell ends.
func DeathWardDrop(hp, maxHP, damage int, critical bool, saves DeathSaves) *ZeroHPReceipt {
	return &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: ZeroHPDeathWard, Outcome: "warded", Damage: damage, Critical: critical, HPBefore: hp, HPAfter: 1, MaxHP: maxHP, Before: saves, After: saves, SourceIDs: []string{prefix + "spells/death-ward"},
		Reason: "Death Ward: instead of dropping to 0 HP, drops to 1 HP. The spell ends."}
}

// DeathWardNegation ends a ward that negates an effect that would kill without
// dealing damage. Nothing else about the creature changes.
func DeathWardNegation(hp, maxHP int, saves DeathSaves) *ZeroHPReceipt {
	return &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: ZeroHPDeathWard, Outcome: "negated", HPBefore: hp, HPAfter: hp, MaxHP: maxHP, Before: saves, After: saves, SourceIDs: []string{prefix + "spells/death-ward"},
		Reason: "Death Ward: an effect that would kill instantly without dealing damage is negated. The spell ends."}
}

// AuraOfLifeRecovery is an ally that starts its turn with 0 Hit Points in an
// Aura of Life regaining 1 Hit Point. It rolls nothing.
func AuraOfLifeRecovery(saves DeathSaves, maxHP int) *ZeroHPReceipt {
	return &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: ZeroHPAuraOfLife, Outcome: "regain-1-hp", HPAfter: 1, MaxHP: maxHP, Before: saves, SourceIDs: []string{prefix + "spells/aura-of-life"},
		Reason: "Aura of Life: starts the turn at 0 HP in the aura and regains 1 HP. Unconscious ends and Prone remains."}
}

// AuraOfLifeResistance is the aura's Resistance to Necrotic damage.
func AuraOfLifeResistance(castID string) ResistanceSource {
	return ResistanceSource{ID: "aura-of-life-" + castID, DamageType: "necrotic", Name: "Aura of Life", Origin: "Aura of Life", Ends: "when you leave the aura or the spell ends"}
}

// HPMaxReduction is one effect lowering a Hit Point maximum. Its own source
// owns the amount and any other way it ends.
type HPMaxReduction struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Amount int    `json:"amount"`
}

// Validate requires an identity, a trusted source and a positive amount.
func (r HPMaxReduction) Validate() error {
	if r.ID == "" || !strings.HasPrefix(r.Source, "srd-5.2.1:") || r.Amount < 1 {
		return fmt.Errorf("a Hit Point maximum reduction needs an ID, a trusted source and a positive amount")
	}
	return nil
}

// DecodeHPMaxReductions strictly reads the stored reductions; missing is none.
func DecodeHPMaxReductions(stats []byte) ([]HPMaxReduction, error) {
	var out []HPMaxReduction
	found, err := strictKey(stats, HPMaxReductionsKey, &out)
	if !found {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("invalid saved Hit Point maximum reductions")
	}
	for i, r := range out {
		if r.Validate() != nil || slices.ContainsFunc(out[:i], func(o HPMaxReduction) bool { return o.ID == r.ID }) {
			return nil, fmt.Errorf("invalid saved Hit Point maximum reductions")
		}
	}
	return out, nil
}

// grows says that the reduction's source takes from the maximum again and again: what
// it takes is one reduction, with the curse's ID, which Greater Restoration ends as one.
func (r HPMaxReduction) grows() bool { return r.Source == RottingFistSource }

// AddHPMaxReduction is stored with one more reduction. A growing one adds to what the
// same curse has taken.
func AddHPMaxReduction(stored []HPMaxReduction, r HPMaxReduction) []HPMaxReduction {
	out := slices.Clone(stored)
	if i := slices.IndexFunc(out, func(o HPMaxReduction) bool { return o.ID == r.ID }); i >= 0 && r.grows() {
		out[i].Amount += r.Amount
		return out
	}
	return append(out, r)
}

func totalReduction(reductions []HPMaxReduction) int {
	total := 0
	for _, r := range reductions {
		total += r.Amount
	}
	return total
}

// HPMaxReductionReceipt records one trusted reduction, or the Aura of Life
// that prevented it.
type HPMaxReductionReceipt struct {
	RulesVersion string         `json:"rules_version"`
	Reduction    HPMaxReduction `json:"reduction"`
	Prevented    bool           `json:"prevented"`
	MaxHPBefore  int            `json:"max_hp_before"`
	MaxHPAfter   int            `json:"max_hp_after"`
	HPBefore     int            `json:"hp_before"`
	HPAfter      int            `json:"hp_after"`
	SourceIDs    []string       `json:"source_ids"`
}

// ResolveHPMaxReduction lowers a Hit Point maximum, capping current Hit Points
// there. aura is the Aura of Life cast the creature is within, or "": it
// prevents the reduction. A reduction of at least maxHP takes the maximum to 0,
// never below, and kills (MaximumZeroDeath). aidBonus is a live Aid's part of
// maxHP, which ends on its own, so a maximum that stays above 0 only because of
// it is not supported.
func ResolveHPMaxReduction(hp, maxHP, aidBonus int, stored []HPMaxReduction, r HPMaxReduction, aura string) (*HPMaxReductionReceipt, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	if slices.ContainsFunc(stored, func(o HPMaxReduction) bool { return o.ID == r.ID && (!r.grows() || o.Source != r.Source) }) {
		return nil, fmt.Errorf("this Hit Point maximum reduction is already recorded")
	}
	out := &HPMaxReductionReceipt{RulesVersion: "srd-5.2.1", Reduction: r, MaxHPBefore: maxHP, MaxHPAfter: maxHP, HPBefore: hp, HPAfter: hp, SourceIDs: []string{r.Source}}
	if aura != "" {
		out.Prevented = true
		out.SourceIDs = append(out.SourceIDs, prefix+"spells/aura-of-life")
		return out, nil
	}
	if r.Amount >= maxHP {
		r.Amount = maxHP
		out.Reduction = r
	} else if maxHP-aidBonus-r.Amount < 1 {
		return nil, fmt.Errorf("a Hit Point maximum held up only by Aid is not supported; this needs a GM ruling")
	}
	out.MaxHPAfter = maxHP - r.Amount
	out.HPAfter = min(hp, out.MaxHPAfter)
	return out, nil
}

// CureWoundsRoll rolls 2d8 per slot level, plus the casting modifier.
func CureWoundsRoll(slot, modifier int, dice Dice) ([]int, int, error) {
	if slot < 1 || slot > 9 {
		return nil, 0, fmt.Errorf("Cure Wounds takes a level 1 or higher slot")
	}
	rolls, total, err := RollCohortDice(2*slot, 8, dice)
	return rolls, max(0, total+modifier), err
}

// MassCureWoundsRoll rolls the one healing result every recipient regains:
// 5d8, plus 1d8 for each slot level above five, plus the casting modifier.
func MassCureWoundsRoll(slot, modifier int, dice Dice) ([]int, int, error) {
	if slot < 5 || slot > 9 {
		return nil, 0, fmt.Errorf("Mass Cure Wounds takes a level 5 or higher slot")
	}
	rolls, total, err := RollCohortDice(slot, 8, dice)
	return rolls, max(0, total+modifier), err
}
