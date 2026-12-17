package srd521

import (
	"errors"
	"slices"
)

// MountEligibility consumes encounter facts only (SRD 5.2.1 pp.15–16).
// Missing willingness or anatomy is never consent. A nil distance is
// unknown, distinct from two participants occupying the same space.
type MountEligibility struct {
	RiderSize, MountSize        string
	Willing, AppropriateAnatomy bool
	DistanceFeet                *int
}

// CanMount checks eligibility independently of control or training.
func (m MountEligibility) CanMount() bool {
	rider := slices.Index(creatureSizes, m.RiderSize)
	return rider >= 0 && slices.Index(creatureSizes, m.MountSize) > rider &&
		m.Willing && m.AppropriateAnatomy && m.DistanceFeet != nil &&
		*m.DistanceFeet >= 0 && *m.DistanceFeet <= 5
}

// MountMovementCost applies to mounting and dismounting on the rider's
// own move. The encounter supplies current walking Speed and movement left.
func MountMovementCost(speed, left int) (int, error) {
	if speed <= 0 || left < speed/2 {
		return 0, errors.New("Insufficient movement to mount or dismount.")
	}
	return speed / 2, nil
}

// RidingHorse checks the encounter's full executable creature snapshot.
// A catalogue reference or another spell's mount is insufficient.
func (m MountEligibility) RidingHorse(saved FormSnapshot) (Monster, error) {
	if !m.CanMount() || saved.Form != RidingHorseForm || m.MountSize != saved.Size {
		return Monster{}, errors.New("This mount is unavailable.")
	}
	current, err := NewFormSnapshot(RidingHorseForm, saved.Revision, saved.Size)
	if err != nil || saved != current {
		return Monster{}, errors.New("This mount needs a current Riding Horse record.")
	}
	horse, _, err := FormRecord(RidingHorseForm)
	return horse, err
}
