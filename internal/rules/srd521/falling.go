package srd521

import "fmt"

// Falling (SRD 5.2.1 Rules Glossary, "Falling [Hazard]", pinned
// PDF, p. 182): 1d6 Bludgeoning damage for every 10 feet fallen, to a maximum of 20d6;
// the creature lands Prone unless it avoids taking any damage. A creature that
// falls into water can use its Reaction for a DC 15 Strength (Athletics) or
// Dexterity (Acrobatics) check; on a success the damage is halved.
const (
	FallResolve  = "fall-resolve"
	FallMaxDice  = 20
	FallWaterDC  = 15
	FallSolid    = "solid"
	FallWater    = "water"
	fallSourceID = "srd-5.2.1:content/rules-glossary/falling"
)

// FallDice is the number of d6s for a fall: one per full 10 feet, capped at 20.
// Falls shorter than 10 feet deal no damage.
func FallDice(heightFeet int) int { return min(max(heightFeet, 0)/10, FallMaxDice) }

// PendingFall is the declared fall waiting for the actor. A client can only
// name it by ID and, for water, choose the entry check. HeightFeet and Landing
// are set only for a declaration the supported rules accept.
type PendingFall struct {
	ID         string `json:"id"`
	HeightFeet *int   `json:"height_feet,omitempty"`
	Landing    string `json:"landing,omitempty"`
}

// Fall is one declared fall at the moment of landing. Halved is the trusted
// result of the water-entry check; callers never pass a damage amount.
type Fall struct {
	HeightFeet  int
	Landing     string
	Halved      bool
	HP          int
	ProneBefore bool
	// Resistances are the faller's sources of damage Resistance. A fall that
	// they reduce to no damage leaves no Prone condition.
	Resistances []ResistanceSource
	// SlowFall is the Slow Fall Reaction's reduction, five times the Monk
	// level. It comes before Resistance and cannot join the water check, which
	// needs the same Reaction.
	SlowFall int
	// FeatherFall is a live Feather Fall: the faller lands without damage.
	FeatherFall         bool
	ExtendedFeatherFall bool
	// Ring names the worn Ring of Feather Falling, which softens a fall from any
	// height.
	Ring string
}

// FallReceipt is the player-visible, inspectable result of one fall.
type FallReceipt struct {
	RulesVersion string `json:"rules_version"`
	HeightFeet   int    `json:"height_feet"`
	Landing      string `json:"landing"`
	DiceCount    int    `json:"dice_count"`
	Dice         []int  `json:"dice"`
	Rolled       int    `json:"rolled"`
	Halved       bool   `json:"halved"`
	// FeatherFall marks a fall a live Feather Fall softened: no dice are rolled.
	FeatherFall bool `json:"feather_fall,omitempty"`
	// Ring names the worn ring that softened it instead.
	Ring string `json:"ring,omitempty"`
	// SlowFall is the damage Slow Fall\'s Reaction took away, before Resistance.
	SlowFall int `json:"slow_fall,omitempty"`
	// Damage is what the faller takes, after halving and any Resistance.
	Damage      int                `json:"damage"`
	Resistance  *ResistanceReceipt `json:"resistance,omitempty"`
	DamageType  string             `json:"damage_type"`
	HPBefore    int                `json:"hp_before"`
	HPAfter     int                `json:"hp_after"`
	ProneBefore bool               `json:"prone_before"`
	ProneAfter  bool               `json:"prone_after"`
	WaterCheck  *CheckReceipt      `json:"water_check,omitempty"`
	// Concentration is the caster's Constitution save after the damage.
	Concentration *EffectReceipt `json:"concentration,omitempty"`
	// ZeroHP records dropping to 0 HP: Unconscious, or death by massive damage.
	ZeroHP    *ZeroHPReceipt `json:"zero_hp,omitempty"`
	SourceIDs []string       `json:"source_ids"`
}

// ResolveFall rolls the capped falling dice and derives damage and Prone.
// Halving rounds down, so a halved 1 deals no damage and leaves the creature
// standing. Resistance comes after the water check's halving. HP stops at 0; what 0 HP means is not decided here.
func ResolveFall(f Fall, dice Dice) (*FallReceipt, error) {
	if f.HeightFeet < 0 || f.HP <= 0 || (f.Landing != FallSolid && f.Landing != FallWater) || (f.Halved && f.Landing != FallWater) || f.SlowFall < 0 || (f.SlowFall > 0 && f.Halved) {
		return nil, fmt.Errorf("unsupported fall")
	}
	r := &FallReceipt{RulesVersion: "srd-5.2.1", HeightFeet: f.HeightFeet, Landing: f.Landing, DiceCount: FallDice(f.HeightFeet), Dice: []int{}, Halved: f.Halved, DamageType: "bludgeoning", HPBefore: f.HP, ProneBefore: f.ProneBefore, SourceIDs: []string{fallSourceID}}
	if f.Ring != "" {
		if f.Halved || f.SlowFall > 0 {
			return nil, fmt.Errorf("unsupported fall")
		}
		r.Ring, r.HPAfter, r.ProneAfter = f.Ring, f.HP, f.ProneBefore
		r.SourceIDs = append(r.SourceIDs, itemIdentityPrefix+RingOfFeatherFallID)
		return r, nil
	}
	if f.FeatherFall {
		// The faller descends 60 feet each round and lands before the spell
		// ends: no falling damage, so no dice and no Prone from the fall.
		maxFeet := FeatherFallMaxFeet
		if f.ExtendedFeatherFall {
			maxFeet = FeatherFallDescentFeet * (ExtendedOwnedSpellDuration(FeatherFallSpell) / 6)
		}
		if f.Halved || f.SlowFall > 0 || f.HeightFeet > maxFeet {
			return nil, fmt.Errorf("unsupported fall")
		}
		r.FeatherFall, r.HPAfter, r.ProneAfter = true, f.HP, f.ProneBefore
		r.SourceIDs = append(r.SourceIDs, SourceID(FeatherFallSpell))
		return r, nil
	}
	for range r.DiceCount {
		die := dice.Intn(6) + 1
		if die < 1 || die > 6 {
			return nil, fmt.Errorf("invalid falling die")
		}
		r.Dice = append(r.Dice, die)
		r.Rolled += die
	}
	r.Damage = r.Rolled
	if f.Halved {
		r.Damage /= 2
	}
	if f.SlowFall > 0 {
		r.SlowFall = min(r.Damage, f.SlowFall)
		r.Damage -= r.SlowFall
		r.SourceIDs = append(r.SourceIDs, slowFallSource)
	}
	var err error
	if r.Damage, r.Resistance, err = ApplyResistance(f.Resistances, DamagePart{r.DamageType, r.Damage}); err != nil {
		return nil, err
	}
	if r.Resistance != nil {
		r.SourceIDs = append(r.SourceIDs, r.Resistance.SourceIDs...)
	}
	r.HPAfter = max(0, f.HP-r.Damage)
	r.ProneAfter = f.ProneBefore || r.Damage > 0
	if r.ProneAfter {
		r.SourceIDs = append(r.SourceIDs, "srd-5.2.1:content/rules-glossary/prone")
	}
	return r, nil
}

// BeforeResistance is the fall's damage before any Resistance: what the damage
// pipeline takes, so that it halves the damage only once.
func (r *FallReceipt) BeforeResistance() int {
	if r.Resistance != nil {
		return r.Resistance.Before
	}
	return r.Damage
}
