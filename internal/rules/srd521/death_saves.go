package srd521

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// DeathSave is the explicit action that rolls a player's Death Saving Throw
// outside encounters, where Edda keeps no turn order (SRD 5.2.1 PDF pp. 17-18;
// adapted, see Attribution). Inside an encounter the save is rolled at the
// start of the player's turn instead.
const DeathSave = "death-save"

// Zero-HP receipt events.
const (
	ZeroHPDropped       = "dropped-to-0"
	ZeroHPMassiveDamage = "massive-damage"
	// ZeroHPDust is a drop to 0 HP that turns the character to dust.
	ZeroHPDust           = "turned-to-dust"
	ZeroHPDamageAtZero   = "damage-at-0"
	ZeroHPDeathSave      = "death-save"
	ZeroHPStableRecovery = "stable-recovery"
	// ZeroHPUnconsciousRepair applies the Unconscious condition an older build
	// left off a character at 0 HP. It rolls nothing.
	ZeroHPUnconsciousRepair = "unconscious-repair"
)

// DeathSaves is a player character's durable 0-HP state, stats.srd521_death_saves.
// Successes and Failures count toward three; both reset when the character
// regains Hit Points or becomes Stable. Only a supported revival, such as the
// spell cohort's Revivify, ends Dead. Missing state is a living character with
// no saves.
type DeathSaves struct {
	Successes int  `json:"successes,omitempty"`
	Failures  int  `json:"failures,omitempty"`
	Stable    bool `json:"stable,omitempty"`
	Dead      bool `json:"dead,omitempty"`
}

// Validate refuses counts and combinations the rules cannot produce.
func (s DeathSaves) Validate() error {
	bad := s.Successes < 0 || s.Failures < 0 || s.Successes > 2
	if s.Dead {
		bad = bad || s.Failures > 3 || s.Stable
	} else {
		bad = bad || s.Failures > 2 || (s.Stable && (s.Successes > 0 || s.Failures > 0))
	}
	if !bad {
		return nil
	}
	return fmt.Errorf("this character's death saving throw state is not one the rules produce; it needs a GM ruling")
}

// DecodeDeathSaves reads stats.srd521_death_saves strictly, like DecodeConditions.
func DecodeDeathSaves(stats []byte) (DeathSaves, error) {
	var envelope struct {
		Saves json.RawMessage `json:"srd521_death_saves"`
	}
	var s DeathSaves
	if len(stats) == 0 {
		return s, nil
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return s, fmt.Errorf("character stats are unreadable")
	}
	if len(envelope.Saves) == 0 || string(envelope.Saves) == "null" {
		return s, nil
	}
	decoder := json.NewDecoder(bytes.NewReader(envelope.Saves))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&s); err != nil {
		return DeathSaves{}, fmt.Errorf("this character's death saving throw state is not one the rules produce; it needs a GM ruling")
	}
	return s, s.Validate()
}

// ZeroHPReceipt records one 0-HP event for the player character: dropping to
// 0 HP, death by massive damage, damage taken at 0 HP, a Death Saving Throw or
// a Stable character's recovery. Die is the d20 (or the d4 hours of recovery).
type ZeroHPReceipt struct {
	RulesVersion     string     `json:"rules_version"`
	Event            string     `json:"event"`
	Reason           string     `json:"reason"`
	Damage           int        `json:"damage,omitempty"`
	Critical         bool       `json:"critical,omitempty"`
	Remaining        int        `json:"remaining,omitempty"`
	Die              int        `json:"die,omitempty"`
	DeathSaveDice    []CheckDie `json:"death_save_dice,omitempty"`
	DeathSaveMode    string     `json:"death_save_mode,omitempty"`
	AdvantageFrom    []string   `json:"advantage_from,omitempty"`
	DisadvantageFrom []string   `json:"disadvantage_from,omitempty"`
	// Luck records the 1 a Halfling's Luck rerolled on the Death Saving Throw;
	// Die holds the new face.
	Luck *LuckReroll `json:"luck,omitempty"`
	// Raised is the 10 that a Periapt of Wound Closure makes of a lower Die.
	Raised        int               `json:"raised,omitempty"`
	Outcome       string            `json:"outcome,omitempty"`
	HPBefore      int               `json:"hp_before"`
	HPAfter       int               `json:"hp_after"`
	MaxHP         int               `json:"max_hp"`
	Before        DeathSaves        `json:"before"`
	After         DeathSaves        `json:"after"`
	TimeBefore    int               `json:"time_before,omitempty"`
	TimeAfter     int               `json:"time_after,omitempty"`
	Condition     *ConditionReceipt `json:"condition,omitempty"`
	SourceIDs     []string          `json:"source_ids"`
	RecoveryHours int               `json:"recovery_hours,omitempty"`
	// Help from another creature (ally-stabilize, ally-healing): who helped,
	// the Wisdom (Medicine) check, the potion, and the Death Saving Throw that
	// starts the player's next turn when the help leaves it dying.
	Bless      *BlessRoll       `json:"bless,omitempty"`
	HelperID   string           `json:"helper_id,omitempty"`
	Helper     string           `json:"helper,omitempty"`
	Modifier   *int             `json:"modifier,omitempty"`
	Total      int              `json:"total,omitempty"`
	Lower      int              `json:"lower,omitempty"`
	DC         int              `json:"dc,omitempty"`
	Healing    *HealingReceipt  `json:"healing,omitempty"`
	DeathSave  *ZeroHPReceipt   `json:"death_save,omitempty"`
	HealersKit *HealersKitSpend `json:"healers_kit,omitempty"`
	// Answered records what a feature did to a failed Death Saving Throw.
	Answered *AnsweredSave `json:"answered,omitempty"`
	// Relentless is the Relentless Rage save a drop to 0 HP offered.
	Relentless *RelentlessRageReceipt `json:"relentless_rage,omitempty"`
}

// Regained reports a change that brings the character back from 0 HP: it
// ends Unconscious and leaves Prone.
func (r *ZeroHPReceipt) Regained() bool { return r.HPBefore == 0 && r.HPAfter > 0 }

func (s DeathSaves) counts() string {
	return fmt.Sprintf("%d successes, %d failures", s.Successes, s.Failures)
}

// ZeroHPMaximum is a death from a Hit Point maximum reaching 0.
const ZeroHPMaximum = "hit-point-maximum-0"

// MaximumZeroDeath kills a creature whose Hit Point maximum reaches 0 (PDF
// p. 17). It skips the 0 Hit Point flow: no Death Saving Throw, Unconscious
// condition or Stable state.
func MaximumZeroDeath(hp, damage int, saves DeathSaves) *ZeroHPReceipt {
	return &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: ZeroHPMaximum, Outcome: "dead", Damage: damage, HPBefore: hp, Before: saves, After: DeathSaves{Dead: true},
		SourceIDs: []string{prefix + "damage/instant-death"},
		Reason:    "The Hit Point maximum reaches 0: the character dies."}
}

// ResolvePlayerDamage applies damage to a player character's Hit Points and
// returns the HP after it and, when the damage reaches or lands at 0 HP, the
// receipt. Reaching 0 HP with remaining damage of at least maxHP is death
// (massive damage); otherwise the character drops to 0 HP and the caller
// applies Unconscious. Damage at 0 HP is one failure, two from a Critical
// Hit, death at three failures, and death when it is at least maxHP. Damage
// also ends Stable. A dead character takes no further effect.
func ResolvePlayerDamage(hp, maxHP, damage int, critical bool, saves DeathSaves) (int, *ZeroHPReceipt, error) {
	if hp < 0 || maxHP < 1 || hp > maxHP || damage < 0 {
		return 0, nil, fmt.Errorf("invalid damage state")
	}
	if err := saves.Validate(); err != nil {
		return 0, nil, err
	}
	if saves.Dead {
		return 0, nil, fmt.Errorf("the character is dead")
	}
	if damage == 0 || hp-damage > 0 {
		return max(0, hp-damage), nil, nil
	}
	r := &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Damage: damage, Critical: critical, HPBefore: hp, MaxHP: maxHP, Before: saves}
	if hp > 0 {
		r.Remaining = damage - hp
		r.SourceIDs = []string{prefix + "damage/dropping-to-0-hit-points"}
		if r.Remaining >= maxHP {
			r.Event, r.After = ZeroHPMassiveDamage, DeathSaves{Dead: true}
			r.SourceIDs = append(r.SourceIDs, prefix+"damage/instant-death")
			r.Reason = fmt.Sprintf("Dropped to 0 HP with %d damage remaining, at least the %d HP maximum: the character dies.", r.Remaining, maxHP)
			return 0, r, nil
		}
		r.Event, r.After = ZeroHPDropped, DeathSaves{}
		r.SourceIDs = append(r.SourceIDs, prefix+"damage/falling-unconscious", prefix+"rules-glossary/unconscious")
		r.Reason = "Dropped to 0 HP: Unconscious and Prone, making Death Saving Throws at the start of each turn."
		return 0, r, nil
	}
	r.Event = ZeroHPDamageAtZero
	r.SourceIDs = []string{prefix + "damage/death-saving-throws"}
	if saves.Stable {
		r.SourceIDs = append(r.SourceIDs, prefix+"damage/stabilizing-a-character")
	}
	if damage >= maxHP {
		r.After = DeathSaves{Successes: saves.Successes, Failures: saves.Failures, Dead: true}
		r.Outcome = "dead"
		r.Reason = fmt.Sprintf("%d damage at 0 HP is at least the %d HP maximum: the character dies.", damage, maxHP)
		return 0, r, nil
	}
	failures := 1
	if critical {
		failures = 2
	}
	r.After = DeathSaves{Successes: saves.Successes, Failures: saves.Failures + failures}
	r.Outcome = "failure"
	if failures == 2 {
		r.Outcome = "two-failures"
	}
	r.Reason = fmt.Sprintf("Damage at 0 HP: %d Death Saving Throw failure", failures)
	if failures == 2 {
		r.Reason = "Damage from a Critical Hit at 0 HP: 2 Death Saving Throw failures"
	}
	if saves.Stable {
		r.Reason += "; no longer Stable"
	}
	if r.After.Failures >= 3 {
		r.After.Failures, r.After.Dead, r.Outcome = 3, true, "dead"
		r.Reason += ". Three failures: the character dies."
		return 0, r, nil
	}
	r.Reason += " (" + r.After.counts() + ")."
	return 0, r, nil
}

// ResolveDeathSave rolls one Death Saving Throw for a character at 0 HP that
// is neither Stable nor dead: a d20 of 10 or higher succeeds, a 1 is two
// failures and a 20 regains 1 Hit Point. Three successes make the character
// Stable and three failures kill it.
func ResolveDeathSave(saves DeathSaves, maxHP int, dice Dice) (*ZeroHPReceipt, error) {
	return ResolveBlessedDeathSave(saves, maxHP, "", dice)
}

// ResolveBlessedDeathSave is ResolveDeathSave for a character under the live
// Bless cast bless: its d4 adds to the total that must reach 10. A natural 1
// and a natural 20 keep their effects.
// bonus is any fixed saving throw bonus, such as Warding Bond's.
func ResolveBlessedDeathSave(saves DeathSaves, maxHP int, bless string, dice Dice, bonus ...Term) (*ZeroHPReceipt, error) {
	return resolveDeathSave(saves, maxHP, bless, "", dice, false, false, false, false, Wards{}, "", nil, bonus...)
}

// ResolveChampionDeathSave consumes only the sheet's qualified Defy Death
// capability, its live Beacon of Hope, its live wards, a worn Periapt of Wound
// Closure and the strain of a Resurrection it cast. saver is the character's ID
// when a feature may answer a failure (save_window.go), or "".
func ResolveChampionDeathSave(sheet *CharacterSheet, saves DeathSaves, maxHP int, bless, saver string, dice Dice, bonus ...Term) (*ZeroHPReceipt, error) {
	var wards Wards
	if sheet != nil {
		wards = sheet.Wards
	}
	return resolveDeathSave(saves, maxHP, bless, saver, dice, HasDefyDeath(sheet), sheet != nil && sheet.BeaconOfHope, HasLuck(sheet), sheet.NoHealing() != "", wards, sheet.Mending(), sheet.strained(), bonus...)
}

// resolveDeathSave rolls the save. mending is the source of the worn item that
// makes a 9 or lower a 10, or "". cursed says that the character can't regain Hit
// Points, so the roll that would give it 1 is a success like any other.
func resolveDeathSave(saves DeathSaves, maxHP int, bless, saver string, dice Dice, defy, beacon, lucky, cursed bool, wards Wards, mending string, disadvantage []string, bonus ...Term) (*ZeroHPReceipt, error) {
	if err := saves.Validate(); err != nil {
		return nil, err
	}
	if saves.Dead || saves.Stable || maxHP < 1 || dice == nil {
		return nil, fmt.Errorf("no Death Saving Throw is due")
	}
	var advantage []string
	if defy {
		advantage = []string{"Defy Death"}
	}
	if beacon {
		advantage = append(advantage, BeaconOfHopeAdvantage)
	}
	warded, wardSources := wards.Advantage(DeathSavingThrow, "")
	advantage = append(advantage, warded...)
	natural, rolledDice, mode, luck, err := rollNaturalD20(advantage, disadvantage, lucky, dice)
	if err != nil {
		return nil, err
	}
	r := &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: ZeroHPDeathSave, Die: natural, MaxHP: maxHP, Before: saves, After: saves, SourceIDs: []string{prefix + "damage/death-saving-throws", prefix + "rules-glossary/death-saving-throw"}}
	if r.Bless, err = rollBless(bless, dice); err != nil {
		return nil, err
	}
	// count is what the roll comes to: the d20, or the 10 of a worn Periapt, and
	// the total with every bonus.
	count := func(added int) (die, total int, rolled string) {
		die, rolled, r.Raised = r.Die, fmt.Sprintf("d20 %d", r.Die), 0
		if mending != "" && die < 10 {
			die, r.Raised = 10, 10
			rolled += " counts as 10 with the Periapt of Wound Closure"
		}
		total = die + r.Bless.Bonus() + added
		for _, t := range bonus {
			total += t.Value
		}
		return die, total, rolled
	}
	die, total, rolled := count(0)
	added := 0
	if saver != "" && (die == 1 || total < 10) {
		dc := 10
		facts := FailedSaveFacts{Saver: saver, Ability: DeathSavingThrow, Die: r.Die, Total: total, Single: len(rolledDice) == 1, DC: &dc, Fixed: die == 1}
		r.Answered, err = answerFailedSave(facts, dice, func(c saveChange) (int, bool, error) {
			added = c.Bonus
			if c.Natural != 0 {
				r.Die = c.Natural
				rolledDice = []CheckDie{{Sides: 20, Value: c.Natural, Kept: true}}
			} else {
				var err error
				if r.Die, rolledDice, mode, luck, err = rollNaturalD20(advantage, disadvantage, lucky && luck == nil, dice); err != nil {
					return 0, false, err
				}
				if r.Bless, err = rollBless(bless, dice); err != nil {
					return 0, false, err
				}
			}
			die, total, rolled = count(added)
			return total, die != 1 && total >= 10, nil
		})
		if err != nil {
			return nil, err
		}
	}
	if r.Answered != nil {
		r.SourceIDs = append(r.SourceIDs, r.Answered.SourceIDs...)
	}
	if r.Luck = luck; luck != nil {
		r.SourceIDs = append(r.SourceIDs, HalflingSource)
	}
	if len(advantage) > 0 || len(disadvantage) > 0 {
		r.DeathSaveDice, r.DeathSaveMode, r.AdvantageFrom, r.DisadvantageFrom = rolledDice, mode, advantage, disadvantage
		r.SourceIDs = append(r.SourceIDs, prefix+"d20-tests/advantage-disadvantage")
	}
	if defy {
		r.SourceIDs = append(r.SourceIDs, DefyDeathSource)
	}
	if beacon {
		r.SourceIDs = append(r.SourceIDs, SourceID(BeaconOfHopeSpell))
	}
	r.SourceIDs = append(r.SourceIDs, wardSources...)
	if r.Raised != 0 {
		r.SourceIDs = append(r.SourceIDs, mending)
	}
	if r.Bless != nil {
		r.SourceIDs = append(r.SourceIDs, blessSource)
	}
	for _, t := range bonus {
		r.SourceIDs = append(r.SourceIDs, t.SourceID)
	}
	if r.Bless != nil || len(bonus) > 0 || added != 0 {
		r.Total = total
	}
	regains := r.Die == 20 || (defy && r.Die >= 18)
	switch {
	case regains && !cursed:
		r.Outcome, r.HPAfter, r.After = "regain-1-hp", 1, DeathSaves{}
		r.Reason = "Death Saving Throw: natural 20. Regains 1 HP; Unconscious ends and Prone remains."
		if defy {
			r.Reason = fmt.Sprintf("Defy Death: kept natural %d on the Death Saving Throw. Regains 1 HP; Unconscious ends and Prone remains.", r.Die) + deathSaveDiceNote(r)
		}
		return r, nil
	case die == 1:
		r.Outcome = "two-failures"
		r.After.Failures += 2
	case total < 10:
		r.Outcome = "failure"
		r.After.Failures++
	default:
		r.Outcome = "success"
		r.After.Successes++
	}
	if r.Bless != nil {
		rolled += fmt.Sprintf(" + Bless %d", r.Bless.Die)
	}
	if added != 0 {
		rolled += fmt.Sprintf(" + %d", added)
	}
	if r.Bless != nil || added != 0 {
		rolled += fmt.Sprintf(" = %d", total)
	}
	r.Reason = fmt.Sprintf("Death Saving Throw: %s, %s", rolled, map[string]string{"two-failures": "a 1 counts as two failures", "failure": "failure", "success": "success"}[r.Outcome])
	switch {
	case r.After.Failures >= 3:
		r.After = DeathSaves{Successes: saves.Successes, Failures: 3, Dead: true}
		r.Outcome = "dead"
		r.Reason += ". Three failures: the character dies."
	case r.After.Successes >= 3:
		r.After = DeathSaves{Stable: true}
		r.Outcome = "stable"
		r.SourceIDs = append(r.SourceIDs, prefix+"damage/stabilizing-a-character", prefix+"rules-glossary/stable")
		r.Reason += ". Three successes: Stable at 0 HP, still Unconscious; no more Death Saving Throws."
	default:
		r.Reason += " (" + r.After.counts() + ")."
	}
	if regains {
		r.Reason += " " + RottingFistNoHealing
		r.SourceIDs = append(r.SourceIDs, RottingFistSource)
	}
	if defy || beacon {
		r.Reason += deathSaveDiceNote(r)
	}
	return r, nil
}

// ResolveStableRecovery is a Stable character that is not healed regaining
// 1 Hit Point after 1d4 hours. The caller advances the campaign clock by
// RecoveryHours and ends Unconscious. A cursed character that can't regain Hit
// Points waits as long and stays Stable at 0.
func ResolveStableRecovery(saves DeathSaves, maxHP int, cursed bool, dice Dice) (*ZeroHPReceipt, error) {
	if err := saves.Validate(); err != nil {
		return nil, err
	}
	if !saves.Stable || saves.Dead || maxHP < 1 || dice == nil {
		return nil, fmt.Errorf("the character is not Stable")
	}
	roll := dice.Intn(4)
	if roll < 0 || roll >= 4 {
		return nil, fmt.Errorf("invalid d4")
	}
	if cursed {
		return &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: ZeroHPStableRecovery, Die: roll + 1, RecoveryHours: roll + 1, Outcome: "stable", MaxHP: maxHP, Before: saves, After: saves, SourceIDs: []string{prefix + "damage/stabilizing-a-character", RottingFistSource}, Reason: fmt.Sprintf("Stable: 1d4 = %d hours pass. %s Still Unconscious at 0 HP.", roll+1, RottingFistNoHealing)}, nil
	}
	return &ZeroHPReceipt{RulesVersion: "srd-5.2.1", Event: ZeroHPStableRecovery, Die: roll + 1, RecoveryHours: roll + 1, Outcome: "regain-1-hp", HPAfter: 1, MaxHP: maxHP, Before: saves, SourceIDs: []string{prefix + "damage/stabilizing-a-character"}, Reason: fmt.Sprintf("Stable and not healed: after 1d4 = %d hours, regains 1 HP. Unconscious ends and Prone remains.", roll+1)}, nil
}
