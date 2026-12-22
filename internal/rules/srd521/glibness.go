package srd521

import (
	"fmt"
	"github.com/google/uuid"
	"slices"
)

const GlibnessSpell = "glibness"
const GlibnessSource = prefix + "spells/glibness"
const GlibnessStateKey = "srd521_glibness"
const GlibnessWindowKey = "srd521_glibness_window"
const GlibnessReplace = "glibness-replace"
const GlibnessKeep = "glibness-keep"
const GlibnessDismiss = "glibness-dismiss"
const GlibnessDuration = 3600

func GlibnessFollowUp(choice string) bool {
	return choice == GlibnessReplace || choice == GlibnessKeep || choice == GlibnessDismiss
}

type GlibnessState struct {
	CastID    uuid.UUID `json:"cast_id"`
	StartedAt int       `json:"started_at"`
	ExpiresAt int       `json:"expires_at"`
}

func (s GlibnessState) Live(now int) bool {
	return s.CastID != uuid.Nil && s.StartedAt >= 0 && s.ExpiresAt-s.StartedAt == GlibnessDuration && s.StartedAt <= now && now < s.ExpiresAt
}

type GlibnessWindow struct {
	CheckID uuid.UUID    `json:"check_id"`
	CastID  uuid.UUID    `json:"cast_id"`
	Turn    int          `json:"turn"`
	Receipt CheckReceipt `json:"receipt"`
}

func GlibnessKept(r CheckReceipt) (int, bool) {
	if r.Kind != AbilityCheck || r.Ability != "charisma" || r.AutomaticFailure != "" || r.ReliableTalent != nil || r.IndomitableMight != nil || r.DC != nil || r.Outcome != "unknown" || len(r.Dice) < 1 || len(r.Dice) > 2 {
		return 0, false
	}
	kept := 0
	for _, d := range r.Dice {
		if d.Sides != 20 || d.Value < 1 || d.Value > 20 {
			return 0, false
		}
		if d.Kept {
			if kept != 0 {
				return 0, false
			}
			kept = d.Value
		}
	}
	return kept, kept != 0 && r.Total == kept+r.Modifier.Value+r.Bless.Bonus()+r.Guidance.Bonus()+r.Burst
}
func (w GlibnessWindow) Valid() bool {
	_, ok := GlibnessKept(w.Receipt)
	return w.CheckID != uuid.Nil && w.CastID != uuid.Nil && w.Turn > 0 && ok
}

type GlibnessReceipt struct {
	Effect      *GlibnessState `json:"effect,omitempty"`
	CheckID     uuid.UUID      `json:"check_id,omitempty"`
	Original    *CheckReceipt  `json:"original,omitempty"`
	Final       *CheckReceipt  `json:"final,omitempty"`
	Replacement *ReplacedDie   `json:"replacement,omitempty"`
}

func ResolveGlibness(w GlibnessWindow, choice string) (*GlibnessReceipt, error) {
	die, ok := GlibnessKept(w.Receipt)
	if !ok || !w.Valid() || choice != GlibnessKeep && choice != GlibnessReplace {
		return nil, fmt.Errorf("invalid Glibness check choice")
	}
	original, final := w.Receipt, w.Receipt
	final.Dice = slices.Clone(original.Dice)
	r := &GlibnessReceipt{CheckID: w.CheckID, Original: &original, Final: &final}
	if choice == GlibnessReplace {
		r.Replacement = &ReplacedDie{Rolled: die, Used: 15}
		final.Total = original.Total - die + 15
		final.SourceIDs = append(slices.Clone(final.SourceIDs), GlibnessSource)
	}
	return r, nil
}
