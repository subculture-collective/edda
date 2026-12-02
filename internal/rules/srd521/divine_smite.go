package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Divine Smite and Divine Favor (SRD 5.2.1 PDF p. 125; adapted, see
// Attribution): two Paladin spells that add Radiant damage to attacks.
//
// Divine Smite is a Bonus Action cast immediately after the caster hits a
// creature with a melee weapon or an Unarmed Strike: 2d8 Radiant, 1d8 more
// against a Fiend or Undead, and 1d8 more for each slot level above 1. The
// hit must be a known hit the server saw (the encounter's smite window). The
// isolated Paladin attacks only with the Unarmed Strike today, so a melee
// weapon hit opens the window once the weapon attack path calls it.
//
// Divine Favor is a Bonus Action, no Concentration, 1 minute: each hit of a
// weapon attack adds 1d4 Radiant. An Unarmed Strike is not a weapon attack,
// and a spell attack is neither.
const (
	DivineSmiteSpell = "divine-smite"
	DivineFavorSpell = "divine-favor"

	DivineFavorKey             = "srd521_divine_favor"
	DivineFavorDurationSeconds = 60
	DivineFavorSides           = 4

	smiteSides = 8
)

// SmiteTriggerKind reports a kind of hit a smite can follow: a melee weapon or
// an Unarmed Strike. A ranged weapon, a spell attack and an effect that forces
// a saving throw are not.
func SmiteTriggerKind(kind string) bool { return kind == StrikeMeleeWeapon || kind == StrikeUnarmed }

// SmiteHit reports a hit an attack outcome describes.
func SmiteHit(outcome string) bool { return outcome == "hit" || outcome == "critical-hit" }

// CreatureTypeOf reads the lowercase creature type from a stat block's type
// line, such as "Humanoid (Any Race)" or "Fiend (Devil)". An empty line is
// unknown.
func CreatureTypeOf(typeLine string) string {
	line := strings.ToLower(strings.TrimSpace(typeLine))
	if line == "" {
		return ""
	}
	return strings.Fields(strings.NewReplacer("(", " ", ",", " ").Replace(line))[0]
}

// DivineSmiteDice is how many d8 the smite rolls with slot: two, one more for
// each slot level above 1, and one more when the target is a Fiend or Undead.
func DivineSmiteDice(slot int, creatureType string) int {
	n := 2 + slot - 1
	if creatureType == "fiend" || creatureType == "undead" {
		n++
	}
	return n
}

// DivineSmiteResult is one smite's roll.
type DivineSmiteResult struct {
	SlotLevel    int    `json:"slot_level"`
	CreatureType string `json:"creature_type"`
	Dice         []int  `json:"dice"`
	Damage       int    `json:"damage"`
	TypeBonus    bool   `json:"type_bonus"`
}

// ResolveDivineSmite rolls the smite's Radiant damage for a slot of level 1 to
// 9 against a target of the creature type. The type must be known.
func ResolveDivineSmite(slot int, creatureType string, dice Dice) (*DivineSmiteResult, error) {
	if slot < 1 || slot > 9 {
		return nil, fmt.Errorf("Divine Smite takes a slot of level 1 to 9")
	}
	if creatureType == "" {
		return nil, fmt.Errorf("the target's creature type is unknown")
	}
	rolls, total, err := RollCohortDice(DivineSmiteDice(slot, creatureType), smiteSides, dice)
	if err != nil {
		return nil, err
	}
	return &DivineSmiteResult{SlotLevel: slot, CreatureType: creatureType, Dice: rolls, Damage: total, TypeBonus: creatureType == "fiend" || creatureType == "undead"}, nil
}

// DivineFavorEffect is the caster's live Divine Favor, saved in its stats.
type DivineFavorEffect struct {
	CastID    string `json:"cast_id"`
	StartedAt int    `json:"started_at"`
	ExpiresAt int    `json:"expires_at"`
}

// Live reports whether the effect applies at campaign second now.
func (e DivineFavorEffect) Live(now int) bool {
	return e.CastID != "" && e.StartedAt >= 0 && e.ExpiresAt-e.StartedAt == DivineFavorDurationSeconds && e.StartedAt <= now && now < e.ExpiresAt
}

// DivineFavorApplies reports whether a hit gets Divine Favor's extra damage:
// a live effect and a weapon attack that hit. A miss, an Unarmed Strike and a
// spell attack get nothing, and there is no once-per-turn limit.
func DivineFavorApplies(effect *DivineFavorEffect, now int, kind, outcome string) bool {
	return effect != nil && effect.Live(now) && (kind == StrikeMeleeWeapon || kind == StrikeRangedWeapon) && SmiteHit(outcome)
}

// ApplyDivineFavor rolls Divine Favor's 1d4 Radiant damage for a weapon hit,
// twice the dice on a Critical Hit. Like Radiant Strikes it is its own damage
// part: a Resistance to the weapon's type does not reduce it.
func ApplyDivineFavor(effect *DivineFavorEffect, now int, r *AttackReceipt, kind string, dice Dice) error {
	if r == nil || !DivineFavorApplies(effect, now, kind, r.Outcome) {
		return fmt.Errorf("Divine Favor needs a live effect and a weapon attack that hit")
	}
	before := r.Damage
	extra, err := rollExtra(r, DivineFavorSides, 1, dice)
	if err != nil {
		return err
	}
	r.Damage = before
	extra.DamageType = "radiant"
	r.DivineFavor = extra
	r.SourceIDs = append(r.SourceIDs, prefix+"spells/"+DivineFavorSpell)
	return nil
}

// DecodeDivineFavor strictly reads a character's stored Divine Favor; missing
// is none.
func DecodeDivineFavor(stats []byte) (*DivineFavorEffect, error) {
	var envelope map[string]json.RawMessage
	if len(stats) == 0 || json.Unmarshal(stats, &envelope) != nil || len(envelope[DivineFavorKey]) == 0 {
		return nil, nil
	}
	d := json.NewDecoder(bytes.NewReader(envelope[DivineFavorKey]))
	d.DisallowUnknownFields()
	var effect DivineFavorEffect
	if d.Decode(&effect) != nil || effect.CastID == "" || effect.StartedAt < 0 || effect.ExpiresAt-effect.StartedAt != DivineFavorDurationSeconds {
		return nil, fmt.Errorf("invalid saved Divine Favor")
	}
	return &effect, nil
}
