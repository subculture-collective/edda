package combat

import "github.com/google/uuid"

// SmiteWindow is the player's open Divine Smite window (SRD 5.2.1 PDF p. 125;
// adapted, see Attribution): a Paladin casts a smite as a Bonus Action
// immediately after a melee weapon or Unarmed Strike hit, so the window opens
// at a hit the server saw. It names the creature that was hit and the kind of
// hit, and closes when the player does anything else (any spent action or
// movement, or another attack), when its turn ends, or when a smite uses it.
type SmiteWindow struct {
	TargetID uuid.UUID `json:"target_id"`
	// Kind is srd521.StrikeMeleeWeapon or srd521.StrikeUnarmed.
	Kind  string `json:"kind"`
	Round int    `json:"round"`
	Turn  int    `json:"turn"`
}

// OpenSmite opens the player's window on target after a hit made on its own
// turn, replacing any earlier one. A reaction attack, an attack on the player
// and a finished encounter open nothing.
func (e *Encounter) OpenSmite(target uuid.UUID, kind string) {
	p := e.player()
	if e.Status != "active" || p == nil || e.Active().ID != p.ID || e.actor(target) == nil || target == p.ID {
		return
	}
	p.Smite = &SmiteWindow{TargetID: target, Kind: kind, Round: e.Round, Turn: e.Turn}
}

// SmiteWindowOpen returns the player's window when it is still the turn it
// opened on and the player's own turn, or nil.
func (e *Encounter) SmiteWindowOpen() *SmiteWindow {
	p := e.player()
	if e.Status != "active" || p == nil || p.Smite == nil || e.Active().ID != p.ID || p.Smite.Round != e.Round || p.Smite.Turn != e.Turn {
		return nil
	}
	w := *p.Smite
	return &w
}

// CloseSmite closes the player's window.
func (e *Encounter) CloseSmite() {
	if p := e.player(); p != nil {
		p.Smite = nil
	}
}
