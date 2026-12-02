package combat

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// PassengerReason names why the creature id can't ride along with the Monk's
// paid Step of the Wind, or "" when it can (SRD 5.2.1 PDF p. 52; adapted, see
// Attribution): a living ally that is willing, so not Incapacitated, ruled
// within 5 feet of the player, whose size is Large or smaller. An ally's size
// is declared only by a stat block; an undeclared size is refused rather than
// guessed. A foe is never willing.
func (e *Encounter) PassengerReason(id uuid.UUID) string {
	a := e.actor(id)
	switch {
	case a == nil || !a.Ally || a.HP <= 0:
		return "Only a willing ally can ride along with Step of the Wind."
	case a.IsIncapacitated():
		return "An Incapacitated creature is not willing to ride along."
	case !e.within5(e.player().ID, id):
		return fmt.Sprintf("The creature must be ruled within %d feet of you.", srd521.PassengerFeet)
	}
	var sizes []string
	if a.Foe != nil && a.Foe.Foe != nil {
		if m, err := a.Foe.Foe.Record(); err == nil {
			sizes = m.Sizes
		}
	}
	return srd521.PassengerSizeReason(sizes)
}

// StartPassenger records the creature the Monk carries until its turn ends.
func (e *Encounter) StartPassenger(id uuid.UUID) { e.Budget.Passenger = id.String() }
