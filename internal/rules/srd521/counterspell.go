package srd521

import "fmt"

// The bounded Counterspell fixture (SRD 5.2.1 PDF pp. 105, 120 and 179;
// adapted, see Attribution): one level-one Cure Wounds self cast stays pending
// while one trusted NPC reactor reacts or declines.
const (
	CounterspellReact   = "counterspell-react"
	CounterspellDecline = "counterspell-decline"

	CounterspellRangeFeet = 60
	CounterspellSlotLevel = 3

	CounterspellPending   = "pending"
	CounterspellResolved  = "resolved"
	CounterspellCountered = "countered"
	// CounterspellAbandoned is a pending cast whose caster can no longer
	// finish it. Nothing is rolled or spent.
	CounterspellAbandoned = "abandoned"

	counterspellSource = prefix + "spells/counterspell"
)

// IsCounterspell reports the two decisions that close a pending casting attempt.
func IsCounterspell(kind string) bool {
	return kind == CounterspellReact || kind == CounterspellDecline
}

// PendingCast is one durable casting attempt that has neither resolved nor
// spent its slot. ID is the action that started it; the Magic action is
// already spent. It holds only what the player has observed.
type PendingCast struct {
	ID        string `json:"id"`
	Spell     string `json:"spell"`
	SlotLevel int    `json:"slot_level"`
	TargetID  string `json:"target_id"`
	ReactorID string `json:"reactor_id"`
	Reactor   string `json:"reactor"`
	StartedAt int    `json:"started_at"`
}

// Validate refuses a saved attempt outside the one supported cast.
func (p PendingCast) Validate() error {
	if p.ID == "" || p.Spell != "cure-wounds" || p.SlotLevel != 1 || p.TargetID == "" || p.ReactorID == "" || p.Reactor == "" || p.StartedAt < 0 {
		return fmt.Errorf("invalid pending casting attempt")
	}
	return nil
}

// CounterspellReaction is the trusted input of a taken reaction: the reactor's
// spell save DC and the live Bless on the caster, if any.
type CounterspellReaction struct {
	SaveDC int
	Bless  string
	// Saver is the caster's ID when a feature may answer its failed save, or "".
	Saver string
}

// CounterspellReceipt is the public account of a casting attempt. It omits the
// reactor's DC, remaining slots and statistics.
type CounterspellReceipt struct {
	RulesVersion string        `json:"rules_version"`
	Status       string        `json:"status"`
	Reason       string        `json:"reason"`
	AttemptID    string        `json:"attempt_id"`
	ReactorID    string        `json:"reactor_id"`
	Reactor      string        `json:"reactor"`
	Reacted      bool          `json:"reacted"`
	SlotLevel    int           `json:"slot_level"`
	SlotsBefore  int           `json:"slots_before"`
	SlotsAfter   int           `json:"slots_after"`
	Check        *CheckReceipt `json:"check,omitempty"`
	Spell        *SpellReceipt `json:"spell,omitempty"`
	SourceIDs    []string      `json:"source_ids"`
}

func newCounterspellReceipt(p PendingCast, slots int) *CounterspellReceipt {
	return &CounterspellReceipt{RulesVersion: "srd-5.2.1", Status: CounterspellPending, AttemptID: p.ID, ReactorID: p.ReactorID, Reactor: p.Reactor, SlotLevel: p.SlotLevel, SlotsBefore: slots, SlotsAfter: slots,
		SourceIDs: []string{counterspellSource, prefix + "spells/cure-wounds"}}
}

// BeginPendingCast suspends a prepared Cure Wounds self cast before it
// resolves or spends its slot. It rolls nothing.
func BeginPendingCast(sheet *CharacterSheet, p PendingCast) (*CounterspellReceipt, error) {
	if sheet == nil || sheet.Spellcasting == nil || len(sheet.Resources) == 0 || sheet.Resources[0].ID != "spell-slot-1" || sheet.HP.Value <= 0 || sheet.PendingCast != nil {
		return nil, fmt.Errorf("supported conscious caster without a pending cast required")
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	spell := sheet.Spellcasting.Spells[0]
	if !spell.Prepared || !spell.ComponentsAvailable || sheet.Resources[0].Current <= 0 {
		return nil, fmt.Errorf("spell or slot unavailable")
	}
	r := newCounterspellReceipt(p, sheet.Resources[0].Current)
	r.Reason = fmt.Sprintf("Casting Cure Wounds is interrupted before it resolves: %s can react with Counterspell. The Magic action is spent; the level 1 slot is not yet spent.", p.Reactor)
	return r, nil
}

// ResolvePendingCast closes the attempt once. Without a reaction the original
// spell resolves. With one, the caster makes a Constitution saving throw:
// success resolves the original spell, and failure dissipates it with the
// casting action wasted and the slot not spent.
func ResolvePendingCast(sheet *CharacterSheet, reaction *CounterspellReaction, dice Dice) (*CounterspellReceipt, error) {
	if sheet == nil || sheet.PendingCast == nil || len(sheet.Resources) == 0 {
		return nil, fmt.Errorf("no casting attempt is pending")
	}
	p := *sheet.PendingCast
	r := newCounterspellReceipt(p, sheet.Resources[0].Current)
	if sheet.HP.Value <= 0 {
		if reaction != nil {
			return nil, fmt.Errorf("the caster can no longer finish the cast")
		}
		r.Status, r.Reason = CounterspellAbandoned, "The caster can no longer finish Cure Wounds. It has no effect and the level 1 slot is not spent."
		return r, nil
	}
	if reaction != nil {
		if reaction.SaveDC < 1 {
			return nil, fmt.Errorf("the reactor's spell save DC is required")
		}
		// The reactor's DC is its own statistic: the outcome is shown, not the DC.
		resolution, err := ResolveCheck(sheet, Check{Kind: SavingThrow, Ability: "constitution", Bless: reaction.Bless, Saver: reaction.Saver, SaveAgainst: "Counterspell"}, Difficulty{Value: reaction.SaveDC, OutcomeKnown: true}, dice)
		if err != nil {
			return nil, err
		}
		check := resolution.PlayerReceipt()
		r.Reacted, r.Check = true, &check
		if !resolution.Success() {
			r.Status = CounterspellCountered
			r.Reason = fmt.Sprintf("%s casts Counterspell and the Constitution saving throw fails (total %d). Cure Wounds dissipates with no effect. The Magic action is wasted; the level 1 slot is not spent.", p.Reactor, check.Total)
			return r, nil
		}
	}
	spell, err := ResolveCureWoundsTarget(sheet, sheet.HP.Value, sheet.MaxHP.Value, BeaconDice(sheet.BeaconOfHope, dice))
	if err != nil {
		return nil, err
	}
	spell.TargetID = p.TargetID
	r.Status, r.Spell, r.SlotsAfter = CounterspellResolved, spell, spell.SlotsAfter
	lead := fmt.Sprintf("%s does not react.", p.Reactor)
	if r.Reacted {
		lead = fmt.Sprintf("%s casts Counterspell and the Constitution saving throw succeeds (total %d).", p.Reactor, r.Check.Total)
	}
	r.Reason = fmt.Sprintf("%s Cure Wounds resolves once: regains %d HP (%d to %d); one level 1 slot spent.", lead, spell.Healing, spell.HPBefore, spell.HPAfter)
	return r, nil
}
