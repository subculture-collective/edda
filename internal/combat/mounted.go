package combat

import (
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const EncounterMount = "combat-mount"

// HorseFacts comes only from an explicitly declared, visible encounter ally.
// The Riding Horse is domesticated (#2076). No inventory identity is read.
type HorseFacts struct {
	Form    srd521.FormSnapshot `json:"form"`
	Willing bool                `json:"willing"`
	Anatomy bool                `json:"appropriate_anatomy"`
}

func (h HorseFacts) Record() (srd521.Monster, error) {
	if h.Form.Form != srd521.RidingHorseForm {
		return srd521.Monster{}, errors.New("unsupported mount")
	}
	current, err := srd521.NewFormSnapshot(h.Form.Form, h.Form.Revision, h.Form.Size)
	if err != nil || current != h.Form {
		return srd521.Monster{}, errors.New("invalid Riding Horse record")
	}
	m, _, err := srd521.FormRecord(h.Form.Form)
	return m, err
}

// MountedTurn remains after dismount to prevent a second action on remount.
type MountedTurn struct {
	Horse              uuid.UUID  `json:"horse"`
	Rider              uuid.UUID  `json:"rider"`
	Controlled         bool       `json:"controlled"`
	OriginalInitiative int        `json:"original_initiative"`
	Round              int        `json:"round"`
	Budget             TurnBudget `json:"budget"`
}

func (e *Encounter) resetHorse() {
	m := e.Mount
	if m == nil || !m.Controlled || e.Active().ID != m.Rider || m.Round == e.Round {
		return
	}
	if a := e.actor(m.Horse); a != nil {
		next := *m
		next.Round = e.Round
		next.Budget = TurnBudget{Action: true, Movement: actorSpeed(*a)}
		e.Mount = &next
		a.Dodging = false
	}
}

func (e *Encounter) MountCost() (int, error) {
	speed, left, err := e.walkingBudget()
	if err != nil {
		return 0, err
	}
	return srd521.MountMovementCost(speed, left)
}

func (e *Encounter) spendMount(kind string) error {
	unavailable := errors.New("No eligible Riding Horse is available for that choice.")
	rider := e.Active()
	if !rider.Player || rider.IsIncapacitated() {
		return unavailable
	}
	var horse *EncounterActor
	for i := range e.Actors {
		a := &e.Actors[i]
		if a.HP > 0 && a.mounts(rider.ID) {
			if horse != nil {
				return unavailable
			}
			horse = a
		}
	}
	if horse == nil || horse.ID == uuid.Nil || horse.Foe.Space == nil || horse.Foe.Space.Validate() != nil {
		return unavailable
	}
	if !horse.eligibleMount(rider.Size, kind != "dismount") {
		return unavailable
	}
	var m MountedTurn
	if e.Mount != nil {
		m = *e.Mount
		if m.Horse != horse.ID {
			return unavailable
		}
	}
	switch kind {
	case EncounterMount, "mount-independent", "dismount":
		cost, err := e.MountCost()
		if err != nil {
			return err
		}
		if kind == "dismount" {
			if m.Rider != rider.ID {
				return unavailable
			}
			if m.Controlled {
				horse.Initiative = m.OriginalInitiative
			}
			m.Rider = uuid.Nil
			m.Controlled = false
		} else {
			// A ride goes on when Enlarge or Reduce changes the rider or the horse.
			if m.Rider != uuid.Nil || srd521.SizeRank(e.SizeNow(horse.ID, horse.Size)) <= srd521.SizeRank(e.SizeNow(rider.ID, rider.Size)) {
				return unavailable
			}
			m.Horse, m.Rider, m.OriginalInitiative = horse.ID, rider.ID, horse.Initiative
			m.Controlled = kind == EncounterMount
			if m.Controlled {
				horse.Initiative = rider.Initiative
				if m.Round != e.Round {
					m.Round = e.Round
					m.Budget = TurnBudget{Action: true, Movement: actorSpeed(*horse)}
					// A horse whose independent turn already occurred cannot act twice.
					for i := 0; i < e.Turn; i++ {
						if e.Actors[i].ID == horse.ID {
							m.Budget = TurnBudget{}
						}
					}
				}
			}
		}
		e.Budget.Movement -= cost
	default:
		if !m.Controlled || m.Rider != rider.ID || m.Round != e.Round {
			return unavailable
		}
		action := map[string]string{"horse-dash": EncounterDash, "horse-disengage": EncounterDisengage, "horse-dodge": EncounterDodge, "horse-move": EncounterMove}[kind]
		if action == "" {
			return unavailable
		}
		turn := *e
		turn.Actors = append([]EncounterActor(nil), e.Actors...)
		for i, a := range turn.Actors {
			if a.ID == horse.ID {
				turn.Turn = i
			}
		}
		turn.Budget = m.Budget
		if action == EncounterMove && turn.MoveCost() != 5 {
			return unavailable
		}
		if err := turn.Spend(horse.ID, action); err != nil {
			return errors.New("The Riding Horse cannot spend that movement or action.")
		}
		m.Budget = turn.Budget
		horse.Dodging = turn.Active().Dodging
	}
	e.Mount = &m
	return nil
}

// RidingHorse checks the current rider relation after the encounter's
// membership and spaces have been refreshed. A dismount retains a budget,
// and an independent horse has no controlled turn. Neither determines grip.
func (e *Encounter) RidingHorse(id uuid.UUID) bool {
	if e == nil || e.Status != "active" || id == uuid.Nil || e.Mount == nil || e.Mount.Rider != id || e.Mount.Horse == uuid.Nil {
		return false
	}
	rider, horse := e.actor(id), e.actor(e.Mount.Horse)
	if rider == nil || !rider.Player || rider.HP <= 0 || horse == nil || horse.HP <= 0 || !horse.mounts(id) || horse.Foe.Space == nil || horse.Foe.Space.Validate() != nil {
		return false
	}
	return horse.eligibleMount(rider.Size, true)
}

// mounts reports an ally the rider can ride: a declared Riding Horse or the
// rider's own steed.
func (a EncounterActor) mounts(rider uuid.UUID) bool {
	if !a.Ally || a.Foe == nil {
		return false
	}
	return a.Foe.Horse != nil || a.IsSteed() && a.Foe.Summon.CasterID == rider.String()
}

// eligibleMount checks the mount's current record and, to mount or ride it,
// that the rider can. A steed is willing and built to be ridden.
func (a EncounterActor) eligibleMount(riderSize string, riding bool) bool {
	eligibility := srd521.MountEligibility{RiderSize: riderSize, MountSize: a.Size, Willing: true, AppropriateAnatomy: true, DistanceFeet: a.Foe.Space.DistanceFeet}
	if a.Foe.Horse == nil {
		m, err := a.Foe.Summon.Record()
		return err == nil && a.Speed == m.Speeds["walk"] && a.Size == m.Sizes[0] && (!riding || eligibility.CanMount())
	}
	facts := a.Foe.Horse
	if a.Speed != facts.Form.Speed || a.Size != facts.Form.Size {
		return false
	}
	eligibility.Willing, eligibility.AppropriateAnatomy = facts.Willing, facts.Anatomy
	if !riding {
		_, err := facts.Record()
		return err == nil
	}
	_, err := eligibility.RidingHorse(facts.Form)
	return err == nil
}
