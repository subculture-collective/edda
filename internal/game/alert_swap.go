package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
)

// prepareAlertSwap previews the answer to Alert's Initiative Swap window:
// swap with one listed ally, or keep the rolled order. Anything else waits
// for the answer. The preview writes nothing.
func prepareAlertSwap(result *StoredAction, encounter *combat.Encounter, intent ActionIntent, unavailable func(string) (*StoredAction, error)) (*StoredAction, error) {
	p := result.Preview
	if encounter == nil || encounter.Status != "active" || !encounter.AlertSwap {
		return unavailable("Alert's Initiative Swap is only between rolling Initiative and the first turn.")
	}
	if intent.Kind != combat.EncounterAlertSwap {
		return unavailable("Before the first turn, swap your Initiative with a willing ally or keep the rolled order (Alert).")
	}
	if !p.Available {
		return result, nil
	}
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return unavailable("Choose an ally to swap with, or keep the order.")
	}
	allies := encounter.AlertSwapAllies()
	p.Modifier = nil
	p.Costs = []ActionCost{}
	p.Targets = []ActionTarget{}
	for _, a := range allies {
		p.Targets = append(p.Targets, ActionTarget{ID: a.ID, Label: fmt.Sprintf("%s (Initiative %d)", a.Name, a.Initiative)})
	}
	p.CostStatus = "encounter"
	p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/feats/alert", "srd-5.2.1:content/combat/initiative")
	player := 0
	for _, a := range encounter.Actors {
		if a.Player {
			player = a.Initiative
		}
	}
	if intent.EntryID == combat.AlertKeep {
		p.Options = []string{fmt.Sprintf("Keep the rolled order: your Initiative stays %d. The first turn then starts.", player)}
		return result, nil
	}
	for _, a := range allies {
		if a.ID.String() == intent.EntryID {
			p.Options = []string{fmt.Sprintf("Swap Initiative with %s: you take %d and %s takes %d. Costs nothing; the first turn then starts in the new order.", a.Name, a.Initiative, a.Name, player)}
			return result, nil
		}
	}
	return unavailable("Swap only with a willing ally in this combat; neither of you may be Incapacitated.")
}
