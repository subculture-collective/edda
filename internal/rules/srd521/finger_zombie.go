package srd521

import "fmt"

// The Zombie of Finger of Death (SRD 5.2.1 PDF p. 131; adapted, see Attribution). A
// Humanoid the spell kills rises at the start of the caster's next turn as a Zombie
// that follows the caster's verbal orders. It is a summon (summons.go) whose control
// never ends, so nothing has to reassert it, and an order costs no action.
//
// A Humanoid that a Wight's Life Drain kills carries the same mark, and rises as the
// Wight's Zombie (wight.go).
const (
	// RisesKey marks the body of a creature that will rise.
	RisesKey = "srd521_rises"
	// FingerOfDeathCommandFeet is how far Edda lets a spoken order carry. The rules
	// name no distance.
	FingerOfDeathCommandFeet = 60
)

// Rises says who killed a creature that will rise. Turn is the turn of the fight it
// died on, and Feet is how far it lay from the caster.
type Rises struct {
	CasterID string `json:"caster_id,omitempty"`
	CastID   string `json:"cast_id,omitempty"`
	Turn     string `json:"turn,omitempty"`
	Feet     int    `json:"feet"`
	// Wight is the Wight whose Life Drain killed it, in place of a caster and a cast,
	// and At the campaign second it rises.
	Wight string `json:"wight,omitempty"`
	At    int    `json:"at,omitempty"`
}

// valid reports a mark of one spell's caster or of one Wight.
func (r Rises) valid() bool {
	if r.Wight != "" {
		return r.CasterID == "" && r.CastID == "" && r.At > 0 && r.Feet >= 0
	}
	return r.CasterID != "" && r.CastID != "" && r.At == 0 && r.Feet >= 0
}

// ReadRises reads the mark on a body, or nil. A mark that can't be read is none.
func ReadRises(properties []byte) *Rises {
	var r Rises
	if found, err := strictKey(properties, RisesKey, &r); !found || err != nil || !r.valid() {
		return nil
	}
	return &r
}

// Zombie is the creature that rises, with its stat block.
func (r Rises) Zombie() (Summon, Monster, error) {
	m, version, err := ZombieRecord()
	if err != nil {
		return Summon{}, Monster{}, err
	}
	s := Summon{Profile: SummonProfile, Kind: SummonZombie, Version: version, Source: FingerOfDeathSpell, CasterID: r.CasterID, CastID: r.CastID}
	if err := s.Validate(); err != nil {
		return Summon{}, Monster{}, fmt.Errorf("raise the slain: %w", err)
	}
	return s, m, nil
}

// Forever reports an undead whose caster's control never ends.
func (s Summon) Forever() bool { return s.Source == FingerOfDeathSpell }
