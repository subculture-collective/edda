package combat

import (
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// RollWaitingReason is why the player's other actions wait while a failed
// roll's choice is open.
const RollWaitingReason = "Your failed roll waits for your choice; its outcome has not applied yet."

// The failed rolls a RollWindow holds.
const (
	RollWeaponAttack = "weapon-attack"
	RollHide         = "hide"
	RollEscape       = "escape"
)

// RollWindow is the player's open choice on its own failed roll (SRD 5.2.1;
// adapted, see Attribution): a missed weapon attack, or a failed Hide or
// Escape check, on its own turn. The miss or failure has no effect yet. The
// window holds the roll and what the rest of the action needs; it never holds
// a hidden DC or Armor Class, which the server reads again. It closes when
// the player chooses.
type RollWindow struct {
	// Action is RollWeaponAttack, RollHide or RollEscape.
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
	PactWeapon    bool                  `json:"pact_weapon,omitempty"`
	SpellAbility  string                `json:"spell_ability,omitempty"`
	CriticalOnHit string                `json:"critical_on_hit,omitempty"`
	Attack        *srd521.AttackReceipt `json:"attack,omitempty"`
	// Check fields: the failed check, and the grapple an Escape tried to end.
	Check   *srd521.CheckReceipt `json:"check,omitempty"`
	Grapple string               `json:"grapple,omitempty"`
}

// valid reports a window that holds exactly one failed roll of its action.
func (w RollWindow) valid() bool {
	if len(w.Options) < 2 || w.Options[len(w.Options)-1] != srd521.RollAccept {
		return false
	}
	switch w.Action {
	case RollWeaponAttack:
		_, ok := srd521.MissedAttackRoll(w.Attack)
		return ok && w.Check == nil && w.TargetID != uuid.Nil && w.Weapon != "" && w.Entry != ""
	case RollHide, RollEscape:
		if w.Check == nil || w.Attack != nil || (w.Action == RollEscape) != (w.Grapple != "") {
			return false
		}
		_, ok := srd521.FailedCheckRoll(*w.Check)
		return ok
	}
	return false
}

// Roll is the failed roll the window holds.
func (w RollWindow) Roll() srd521.FailedRoll {
	if w.Attack != nil {
		r, _ := srd521.MissedAttackRoll(w.Attack)
		return r
	}
	r, _ := srd521.FailedCheckRoll(*w.Check)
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
