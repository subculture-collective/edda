package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// RollWaitingReason is why the player's other actions wait while a failed
// roll's choice is open.
const RollWaitingReason = "Your failed roll or spell damage waits for your choice; its outcome has not applied yet."

// The failed rolls a RollWindow holds.
const (
	RollWeaponAttack = "weapon-attack"
	RollSpellAttack  = "spell-attack"
	RollSpellDamage  = "spell-damage"
	RollHide         = "hide"
	RollEscape       = "escape"
	// RollLanding is the Acrobatics check of a Long Jump that ends in Difficult Terrain.
	RollLanding = "landing"
	// RollSleight is the check on a lock, a trap or a pocket. Entry says which.
	RollSleight = "sleight"
)

// RollWindow is the player's open choice on its own failed roll (SRD 5.2.1;
// adapted, see Attribution): a missed weapon attack, or a failed Hide or
// Escape check, on its own turn. The miss or failure has no effect yet. The
// window holds the roll and what the rest of the action needs; it never holds
// a hidden DC or Armor Class, which the server reads again. It closes when
// the player chooses.
type SeekingSpellWindow struct {
	CastID    string `json:"cast_id"`
	SpellID   string `json:"spell_id"`
	Slot      int    `json:"slot"`
	Level     int    `json:"level"`
	RangeFeet int    `json:"range_feet"`
	// KnockOut keeps the cast's choice to knock its target out.
	KnockOut bool `json:"knock_out,omitempty"`
}

type EmpoweredSpellWindow struct {
	SeekingSpellWindow
	Limit int `json:"limit"`
	Sides int `json:"sides"`
}

type RollWindow struct {
	Empowered *EmpoweredSpellWindow `json:"empowered,omitempty"`
	Seeking   *SeekingSpellWindow   `json:"seeking,omitempty"`
	// Action is RollWeaponAttack, RollHide, RollEscape, RollLanding or RollSleight.
	Action string `json:"action"`
	// Options are the choices the character had when the roll failed.
	Options []string `json:"options"`
	// Attack fields: the creature, the weapon entry and intent kind, the
	// weapon and the facts of the roll the damage needs.
	TargetID      uuid.UUID             `json:"target_id,omitempty"`
	Entry         string                `json:"entry,omitempty"`
	Kind          string                `json:"kind,omitempty"`
	Weapon        string                `json:"weapon,omitempty"`
	Shillelagh    bool                  `json:"shillelagh,omitempty"`
	PoisonersKit  bool                  `json:"poisoners_kit,omitempty"`
	MagicWeapon   int                   `json:"magic_weapon,omitempty"`
	MagicItem     bool                  `json:"magic_item,omitempty"`
	PactWeapon    bool                  `json:"pact_weapon,omitempty"`
	MartialArts   bool                  `json:"martial_arts,omitempty"`
	SpellAbility  string                `json:"spell_ability,omitempty"`
	CriticalOnHit string                `json:"critical_on_hit,omitempty"`
	Attack        *srd521.AttackReceipt `json:"attack,omitempty"`
	// Check fields: the failed check, and the grapple an Escape tried to end.
	Check   *srd521.CheckReceipt `json:"check,omitempty"`
	Grapple string               `json:"grapple,omitempty"`
}

// valid reports a window that holds exactly one failed roll of its action.
func (w RollWindow) valid() bool {
	if len(w.Options) < 2 || (w.Action != RollSpellDamage && w.Options[len(w.Options)-1] != srd521.RollAccept) {
		return false
	}
	switch w.Action {
	case RollSpellDamage:
		e := w.Empowered
		if e == nil || w.Seeking != nil || w.Check != nil || w.TargetID == uuid.Nil || w.Attack == nil || w.Attack.TargetID != w.TargetID.String() || e.Level < 1 || e.Level > 20 || e.Limit < 1 || e.Limit > len(w.Attack.DamageDice) || !slices.Equal(w.Options, []string{srd521.EmpoweredDecision, srd521.EmpoweredAccept}) {
			return false
		}
		spell, known := srd521.CohortSpellByID(e.SpellID)
		if _, err := uuid.Parse(e.CastID); err != nil || !known || (spell.Level == 0 && e.Slot != 0) || (spell.Level > 0 && (e.Slot < spell.Level || e.Slot > 9)) {
			return false
		}
		sides, ok := srd521.EmpoweredHitSpec(spell, e.Level, e.Slot, w.Attack)
		normal := srd521.CohortRange(spell, e.Level)
		distant, canDistant := srd521.DistantSpellRange(spell, normal)
		return ok && sides == e.Sides && (e.RangeFeet == normal || (canDistant && e.RangeFeet == distant))
	case RollSpellAttack:
		_, ok := srd521.MissedAttackRoll(w.Attack)
		if !ok || w.Check != nil || w.Seeking == nil || w.TargetID == uuid.Nil || w.Attack.TargetID != w.TargetID.String() || w.Seeking.Level < 1 || w.Seeking.Level > 20 || !slices.Equal(w.Options, srd521.SeekingDecisionOptions(w.Attack)) {
			return false
		}
		spell, known := srd521.CohortSpellByID(w.Seeking.SpellID)
		if _, err := uuid.Parse(w.Seeking.CastID); err != nil || !known || !srd521.SeekingDecisionSpell(spell.ID) || w.Attack.Weapon != spell.Label || (spell.Level == 0 && w.Seeking.Slot != 0) || (spell.Level > 0 && (w.Seeking.Slot < spell.Level || w.Seeking.Slot > 9)) {
			return false
		}
		for _, die := range w.Attack.D20s {
			if die < 1 || die > 20 {
				return false
			}
		}
		normal := srd521.CohortRange(spell, w.Seeking.Level)
		distant, canDistant := srd521.DistantSpellRange(spell, normal)
		return w.Seeking.RangeFeet == normal || (canDistant && w.Seeking.RangeFeet == distant)
	case RollWeaponAttack:
		_, ok := srd521.MissedAttackRoll(w.Attack)
		return ok && w.Check == nil && w.TargetID != uuid.Nil && w.Weapon != "" && w.Entry != ""
	case RollHide, RollEscape, RollLanding, RollSleight:
		if w.Check == nil || w.Attack != nil || (w.Action == RollEscape) != (w.Grapple != "") || (w.Action == RollSleight) != (w.Entry != "") {
			return false
		}
		_, ok := srd521.FailedCheckRoll(nil, *w.Check)
		return ok
	}
	return false
}

// Roll is the failed roll the window holds, as the character's sheet counts it.
func (w RollWindow) Roll(sheet *srd521.CharacterSheet) srd521.FailedRoll {
	if w.Attack != nil {
		r, _ := srd521.MissedAttackRoll(w.Attack)
		return r
	}
	r, _ := srd521.FailedCheckRoll(sheet, *w.Check)
	return r
}

// OpenRoll opens the player's window on its own turn. It reports false when
// there is no player turn to open it on or the window is not a failed roll.
func (e *Encounter) OpenRoll(w RollWindow) bool {
	p := e.player()
	if e.Status != "active" || p == nil || e.Active().ID != p.ID || !w.valid() {
		return false
	}
	w.Options = slices.Clone(w.Options)
	p.Roll = &w
	return true
}

// RollWindowOpen returns the player's open failed roll window, or nil.
func (e *Encounter) RollWindowOpen() *RollWindow {
	p := e.player()
	if e.Status != "active" || p == nil || p.Roll == nil || e.Active().ID != p.ID || !p.Roll.valid() {
		return nil
	}
	w := *p.Roll
	return &w
}

// CloseRoll closes the player's window.
func (e *Encounter) CloseRoll() {
	if p := e.player(); p != nil {
		p.Roll = nil
	}
}
