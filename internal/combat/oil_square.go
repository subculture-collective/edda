package combat

import (
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
)

// OilSquare is a distinct GM-known 5-foot level square, not a spell zone.
// Members are exact source-adjudicated encounter creatures, never coordinates.
type OilSquare struct {
	ID         uuid.UUID                      `json:"id"`
	Location   uuid.UUID                      `json:"location_id"`
	Owner      uuid.UUID                      `json:"owner_id"`
	LastRuling uuid.UUID                      `json:"last_ruling"`
	Members    []uuid.UUID                    `json:"members"`
	Ignited    bool                           `json:"ignited"`
	EndsRound  int                            `json:"ends_round,omitempty"`
	EndsOwner  uuid.UUID                      `json:"ends_owner,omitempty"`
	LastDamage map[string]srd521.TurnIdentity `json:"last_damage,omitempty"`
}

func (e *Encounter) OilSquareFixture() bool {
	if e == nil || e.Status != "active" || e.Multi() || len(e.Actors) != 2 || e.Mount != nil || e.dragging() || e.AlertSwap || e.Zone != nil || len(e.Ground) > 0 || e.Emanation != nil || e.IceTracked() || e.Space == nil || e.Space.Validate() != nil || e.Space.Melee() != nil {
		return false
	}
	for _, a := range e.Actors {
		if a.WalkBeforeFlight != 0 || a.Has(srd521.ConditionGrappled) || !a.Player && e.Unseen(a.ID) {
			return false
		}
	}
	return true
}
func (o *OilSquare) Entered(members []uuid.UUID) []uuid.UUID {
	var entered []uuid.UUID
	for _, id := range members {
		if !slices.Contains(o.Members, id) {
			entered = append(entered, id)
		}
	}
	o.Members = slices.Clone(members)
	return entered
}
func (e *Encounter) OilDamageDue(id uuid.UUID) bool {
	o := e.OilSquare
	if o == nil || !o.Ignited || e.Status != "active" || !slices.Contains(o.Members, id) {
		return false
	}
	turn := e.TurnIdentity()
	if !turn.Valid() || o.LastDamage[id.String()] == turn {
		return false
	}
	if o.LastDamage == nil {
		o.LastDamage = make(map[string]srd521.TurnIdentity)
	}
	o.LastDamage[id.String()] = turn
	return true
}
func (e *Encounter) OilEndsHere() bool {
	o := e.OilSquare
	return o != nil && o.Ignited && e.Round >= o.EndsRound && e.Active().ID == o.EndsOwner
}
