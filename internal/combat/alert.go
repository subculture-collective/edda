package combat

import (
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// Alert's Initiative Swap (SRD 5.2.1 PDF p. 87; adapted, see Attribution):
// immediately after rolling Initiative, a character with the Alert feat may
// swap its Initiative with one willing ally in the same combat; neither may be
// Incapacitated. Edda's allies are friendly NPCs and the player's summons,
// which are always willing. The window stays open between the roll and the
// first turn: no turn starts until the player swaps or keeps the order.

const (
	// EncounterAlertSwap answers the window. Its entry is an ally's ID to swap
	// with, or AlertKeep to keep the rolled order.
	EncounterAlertSwap = "combat-alert-swap"
	// AlertKeep keeps the rolled order.
	AlertKeep = "keep"
)

// AlertSwapAllies lists the allies the player may swap with now: living
// allies in this encounter, neither they nor the player Incapacitated.
func (e *Encounter) AlertSwapAllies() []EncounterActor {
	player := e.player()
	if e.Status != "active" || player == nil || player.IsIncapacitated() {
		return nil
	}
	var out []EncounterActor
	for _, a := range e.Actors {
		if a.Ally && !a.SharesInitiative() && a.HP > 0 && !a.IsIncapacitated() {
			out = append(out, a)
		}
	}
	return out
}

// OpenAlertSwap opens the window when the encounter has just started and an
// ally can swap.
func (e *Encounter) OpenAlertSwap() {
	e.AlertSwap = e.Round == 1 && e.Turn == 0 && len(e.AlertSwapAllies()) > 0
}

// SwapInitiative closes the window. With an ally's ID it exchanges the
// player's and that ally's Initiative totals and places; with uuid.Nil it
// keeps the rolled order. The first turn's budget follows the new order.
func (e *Encounter) SwapInitiative(ally uuid.UUID) error {
	if !e.AlertSwap || e.Round != 1 || e.Turn != 0 {
		return fmt.Errorf("the Initiative Swap is only between rolling Initiative and the first turn")
	}
	if ally != uuid.Nil {
		if !slices.ContainsFunc(e.AlertSwapAllies(), func(a EncounterActor) bool { return a.ID == ally }) {
			return fmt.Errorf("swap only with a willing ally in this combat; neither of you may be Incapacitated")
		}
		p := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.Player })
		q := slices.IndexFunc(e.Actors, func(a EncounterActor) bool { return a.ID == ally })
		e.Actors[p].Initiative, e.Actors[q].Initiative = e.Actors[q].Initiative, e.Actors[p].Initiative
		e.Actors[p], e.Actors[q] = e.Actors[q], e.Actors[p]
		// The creatures that share your Initiative stay right after you, in their
		// order.
		var companions []EncounterActor
		for _, a := range e.Actors {
			if a.SharesInitiative() {
				companions = append(companions, a)
			}
		}
		for _, a := range companions {
			e.Leave(a.ID)
		}
		for _, a := range slices.Backward(companions) {
			e.JoinAlly(a)
		}
	}
	e.AlertSwap = false
	e.ResetBudget()
	return nil
}
