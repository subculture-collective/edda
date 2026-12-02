package srd521

import (
	"errors"
	"slices"
)

// Shared spell-cast adapters (SRD 5.2.1 PDF pp. 104-106, 206 and 244; adapted,
// see Attribution). Each one owns one casting rule that every cast path calls,
// so a spell or class consumer never re-implements it. They read only facts the
// caller resolved on the server; a client cannot supply any of them.

// CastSource is the channel a spell is cast through.
type CastSource string

const (
	// CastFromClass is a normal cast from the caster's own prepared spells.
	CastFromClass CastSource = "class"
	// CastFromItem is a magic item's cast (PDF p. 206): no components unless
	// the item says otherwise.
	CastFromItem CastSource = "item"
	// CastFromScroll is a Spell Scroll (PDF p. 244): the spell must be on the
	// reader's spell list, and no Material component is needed.
	CastFromScroll CastSource = "scroll"
)

// ComponentNeed is a spell's components as its source states them.
type ComponentNeed struct {
	Label    string
	Verbal   bool
	Somatic  bool
	Material string
	// Costly marks a Material component with a stated price; Consumed one the
	// spell uses up. A Spellcasting Focus replaces neither.
	Costly   bool
	Consumed bool
}

// ComponentAccess is what the caster can supply, resolved on the server.
type ComponentAccess struct {
	Source CastSource
	// Voice is the ability to speak; FreeHand is a hand free for Somatic
	// gestures and to reach Material components (it can be the same hand).
	Voice    bool
	FreeHand bool
	Focus    bool
	// UntrainedArmor is armor worn without training: no spell can be cast.
	UntrainedArmor bool
	// MaterialOwned is the server's finding that the caster owns the priced or
	// consumed material; the caller's material resolver sets it.
	MaterialOwned bool
	// ItemNeed is a trusted magic item's own statement of the components its
	// cast needs; nil means it states none. Class casts ignore it.
	ItemNeed *ComponentNeed
	// ScrollOnList is the scroll resolver's finding that the spell is on the
	// reader's spell list.
	ScrollOnList bool
}

// ResolveCastComponents names the first missing component or casting gate for
// one cast, or returns "". A focus replaces only a Material component that
// states no price and is not consumed.
func ResolveCastComponents(need ComponentNeed, a ComponentAccess) string {
	if a.UntrainedArmor {
		return "You can't cast spells while wearing armor you lack training with."
	}
	switch a.Source {
	case CastFromClass:
	case CastFromItem:
		if a.ItemNeed == nil {
			return ""
		}
		label := need.Label
		need = *a.ItemNeed
		need.Label = label
	case CastFromScroll:
		if !a.ScrollOnList {
			return need.Label + " is not on your spell list, so the scroll is unintelligible to you."
		}
		need.Material, need.Costly, need.Consumed = "", false, false
	default:
		return need.Label + " has no supported casting source."
	}
	switch {
	case need.Verbal && !a.Voice:
		return need.Label + " requires a verbal component."
	case need.Somatic && !a.FreeHand:
		return need.Label + " requires a somatic component."
	case need.Material == "":
		return ""
	case !a.FreeHand:
		return need.Label + " requires a free hand to reach its Material component."
	case need.Costly || need.Consumed:
		if !a.MaterialOwned {
			return need.Label + " requires its own Material component (" + need.Material + "); a Spellcasting Focus can't replace it."
		}
	case !a.Focus:
		return need.Label + " requires its Material component or a Spellcasting Focus."
	}
	return ""
}

// OneSlotPerTurn refuses a second spell slot expended to cast a spell on the
// same turn (PDF p. 104). Other slot expenditures, such as converting a slot
// into Sorcery Points, never set or read this.
func OneSlotPerTurn(slotCastThisTurn bool) string {
	if slotCastThisTurn {
		return "You can expend only one spell slot to cast a spell on a turn."
	}
	return ""
}

// TargetValidity is the server's authoritative finding about whether a target
// can be affected by a spell.
type TargetValidity int

const (
	// TargetUnverified means no trusted fact decides it: the target is not
	// offered and nothing is spent.
	TargetUnverified TargetValidity = iota
	TargetValid
	// TargetInvalid is a known target the spell can't affect. Only the server
	// knows it; the caster is never told why.
	TargetInvalid
)

// StatedValidity reads an optional trusted fact: unstated is unverified.
func StatedValidity(stated *bool) TargetValidity {
	switch {
	case stated == nil:
		return TargetUnverified
	case *stated:
		return TargetValid
	}
	return TargetInvalid
}

// InvalidTargetOutcome is what the caster perceives when a confirmed cast
// meets an invalid target (PDF p. 106): the slot stays spent and nothing
// happens to it. A spell that does nothing on a successful save shows the
// apparent success it would show for a real one; any other spell shows that
// it did nothing. The reason is never shown.
func InvalidTargetOutcome(apparentSuccess string, noEffectOnSuccess bool) string {
	if noEffectOnSuccess {
		return apparentSuccess
	}
	return "the spell does nothing to it"
}

// RitualExtraSeconds is the 10 minutes a Ritual adds to the casting time.
const RitualExtraSeconds = 600

// ErrLongCastInterrupted is a longer casting that lost its Magic action or its
// Concentration: the spell fails, no slot is spent, and a new attempt starts
// over.
var ErrLongCastInterrupted = errors.New("the casting was interrupted: the spell fails, no spell slot is expended, and casting it again starts over")

// CastTiming is one cast's casting time. A casting of 1 minute or longer takes
// the Magic action on each of the caster's turns, MagicActionTurns of them, and
// the caster's Concentration throughout.
type CastTiming struct {
	Seconds          int
	MagicActionTurns int
	Ritual           bool
}

// ResolveCastTiming applies the Ritual and longer-casting rules (PDF pp.
// 104-105). normalSeconds is the spell's casting time (6 for an action or a
// Bonus Action). A Ritual needs the Ritual tag and the spell prepared, spends no
// slot (so it can't be cast at a higher level) and takes 10 minutes longer.
func ResolveCastTiming(label string, normalSeconds int, ritualTag, prepared, ritual bool, slot int) (CastTiming, error) {
	if normalSeconds < 6 {
		return CastTiming{}, errors.New(label + " has no supported casting time")
	}
	t := CastTiming{Seconds: normalSeconds, Ritual: ritual}
	if ritual {
		switch {
		case !ritualTag:
			return CastTiming{}, errors.New(label + " has no Ritual tag")
		case !prepared:
			return CastTiming{}, errors.New("a Ritual needs " + label + " prepared")
		case slot != 0:
			return CastTiming{}, errors.New("a Ritual spends no slot and can't be cast at a higher level")
		}
		t.Seconds += RitualExtraSeconds
	}
	if t.Seconds >= 60 {
		t.MagicActionTurns = (t.Seconds + 5) / 6
	}
	return t, nil
}

// LongCast tracks a casting of 1 minute or longer turn by turn.
type LongCast struct {
	Timing    CastTiming
	TurnsDone int
}

// Turn records one of the caster's turns. Without the Magic action or the
// caster's Concentration the cast fails with ErrLongCastInterrupted and starts
// over. done is true on the turn the casting time is complete; only then is a
// slot spent and the spell's effect made.
func (l *LongCast) Turn(magicAction, concentrating bool) (done bool, err error) {
	if l.Timing.MagicActionTurns == 0 {
		return true, nil
	}
	if !magicAction || !concentrating {
		l.TurnsDone = 0
		return false, ErrLongCastInterrupted
	}
	l.TurnsDone++
	return l.TurnsDone >= l.Timing.MagicActionTurns, nil
}

// Uninterrupted runs every turn of the casting with the Magic action and
// Concentration held: a confirmation outside an encounter, where nothing can
// break in.
func (l *LongCast) Uninterrupted() {
	for done := false; !done; {
		done, _ = l.Turn(true, true)
	}
}

// LongCastEncounterReason is why an encounter refuses a casting of 1 minute
// or longer: it does not yet hold a casting across turns.
const LongCastEncounterReason = "A casting of 1 minute or longer, a Ritual included, takes the Magic action on each turn while concentrating; an encounter can't hold one across turns yet."

// EffectSpan is one cast's ongoing effect on one recipient.
type EffectSpan struct {
	CastID      string
	CasterID    string
	Spell       string
	RecipientID string
	// Potency orders overlapping effects of one spell; higher is stronger.
	Potency   int
	StartedAt int
	ExpiresAt int
	// Order is the persisted cast order, which breaks ties between casts in
	// the same second.
	Order         int
	Instantaneous bool
}

// Live reports an ongoing effect at now.
func (s EffectSpan) Live(now int) bool {
	return !s.Instantaneous && s.StartedAt <= now && now < s.ExpiresAt
}

// GoverningSpan picks the one effect of a spell that applies to a recipient
// (PDF p. 106): effects of the same spell don't combine. The most potent live
// one applies, and the most recent of equally potent ones. An ended or expired
// span never returns; a still-live older one applies again, on its own clock,
// once a newer one ends.
func GoverningSpan(spans []EffectSpan, spell, recipient string, now int) (EffectSpan, bool) {
	var best EffectSpan
	found := false
	for _, s := range spans {
		if s.Spell != spell || s.RecipientID != recipient || !s.Live(now) {
			continue
		}
		if !found || s.Potency > best.Potency || (s.Potency == best.Potency && (s.StartedAt > best.StartedAt || (s.StartedAt == best.StartedAt && s.Order > best.Order))) {
			best, found = s, true
		}
	}
	return best, found
}

// DismissSpan ends one cast's ongoing effect on every recipient, at no action
// cost and on any turn (PDF p. 106). Only its own caster can, and not while
// Incapacitated; an Instantaneous spell's consequences can't be dismissed.
// Other casts, the same spell's included, keep their recipient links.
func DismissSpan(spans []EffectSpan, castID, casterID string, incapacitated bool, now int) ([]EffectSpan, error) {
	i := slices.IndexFunc(spans, func(s EffectSpan) bool { return s.CastID == castID })
	switch {
	case i < 0 || spans[i].CasterID != casterID:
		return nil, errors.New("you can dismiss only your own ongoing spell")
	case spans[i].Instantaneous:
		return nil, errors.New("an Instantaneous spell's consequences can't be dismissed")
	case !spans[i].Live(now):
		return nil, errors.New("that spell has already ended")
	case incapacitated:
		return nil, errors.New("you can't dismiss a spell while Incapacitated")
	}
	return slices.DeleteFunc(slices.Clone(spans), func(s EffectSpan) bool { return s.CastID == castID }), nil
}
