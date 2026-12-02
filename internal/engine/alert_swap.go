package engine

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
)

// alertSwapReceipt records the answer to Alert's Initiative Swap window: the
// ally swapped with, if any, both totals before the swap and the turn order
// after it.
type alertSwapReceipt struct {
	RulesVersion     string   `json:"rules_version"`
	Kind             string   `json:"kind"`
	Swapped          bool     `json:"swapped"`
	AllyID           string   `json:"ally_id,omitempty"`
	Ally             string   `json:"ally,omitempty"`
	PlayerInitiative int      `json:"player_initiative"`
	AllyInitiative   int      `json:"ally_initiative,omitempty"`
	Order            []string `json:"order"`
	SourceIDs        []string `json:"source_ids"`
}

func (r *alertSwapReceipt) narrative() string {
	if !r.Swapped {
		return "Alert: you keep the rolled Initiative order."
	}
	return fmt.Sprintf("Alert: you swap Initiative with %s (%d and %d). Turn order: %s.", r.Ally, r.PlayerInitiative, r.AllyInitiative, strings.Join(r.Order, ", "))
}

// resolveAlertSwap answers the open window: entry is an ally's ID or
// combat.AlertKeep.
func resolveAlertSwap(encounter *combat.Encounter, entry string) (*alertSwapReceipt, error) {
	if encounter == nil {
		return nil, fmt.Errorf("no encounter")
	}
	ally := uuid.Nil
	if entry != combat.AlertKeep {
		id, err := uuid.Parse(entry)
		if err != nil || id == uuid.Nil {
			return nil, fmt.Errorf("unknown ally")
		}
		ally = id
	}
	r := &alertSwapReceipt{RulesVersion: "srd-5.2.1", Kind: combat.EncounterAlertSwap, SourceIDs: []string{"srd-5.2.1:content/feats/alert", "srd-5.2.1:content/combat/initiative"}}
	for _, a := range encounter.Actors {
		if a.Player {
			r.PlayerInitiative = a.Initiative
		}
		if ally != uuid.Nil && a.ID == ally {
			r.Swapped, r.AllyID, r.Ally, r.AllyInitiative = true, a.ID.String(), a.Name, a.Initiative
		}
	}
	if err := encounter.SwapInitiative(ally); err != nil {
		return nil, err
	}
	for _, a := range encounter.Actors {
		r.Order = append(r.Order, fmt.Sprintf("%s (%d)", a.Name, a.Initiative))
	}
	return r, nil
}
