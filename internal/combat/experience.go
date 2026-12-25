package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// FoeExperience is what one defeated foe is worth.
type FoeExperience struct {
	ID uuid.UUID
	XP int
}

// DefeatedExperience lists the defeated foes of a completed encounter with the
// Experience Points their pinned stat blocks print (SRD 5.2.1 PDF p. 255). An
// encounter that ended with a foe standing defeated nobody, unless that foe had
// stopped fighting. An ally, and a creature without a pinned stat block, is
// worth nothing here.
func (e *Encounter) DefeatedExperience() ([]FoeExperience, error) {
	if e.Status != "completed" || !e.Defeated() && !e.StoodDown {
		return nil, nil
	}
	var foes []FoeExperience
	for _, a := range e.Actors {
		// A creature that Polymorph holds is worth what it is in its own shape.
		facts, ok := e.OwnBlocks(a.ID)
		if !ok || a.Ally || a.Standing() {
			continue
		}
		var record srd521.Monster
		var err error
		switch {
		case facts.Bandit != nil:
			record, _, err = facts.Bandit.Record()
		case facts.Beast != nil:
			record, err = facts.Beast.Pinned()
		case facts.Foe != nil:
			record, err = facts.Foe.Record()
		default:
			continue
		}
		if err != nil {
			return nil, err
		}
		if record.XP > 0 {
			foes = append(foes, FoeExperience{ID: a.ID, XP: record.XP})
		}
	}
	return foes, nil
}
