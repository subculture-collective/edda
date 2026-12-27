package game

import (
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareDragonWings previews the isolated Draconic Sorcerer's Dragon Wings on
// the player's encounter turn: manifest them (Bonus Action, the use), dismiss
// them (no action) or restore the spent use with 3 Sorcery Points (no action).
// It rolls nothing.
func prepareDragonWings(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, now int, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err != nil || json.Unmarshal(pc.Stats, &envelope) != nil || intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Dragon Wings requires a Draconic Sorcerer.")
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("Dragon Wings requires your active encounter turn.")
		return
	}
	source := "srd-5.2.1:character/feature/sorcerer/draconic-sorcery/dragon-wings"
	p.Modifier = nil
	p.Targets = []ActionTarget{}
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{source}
	switch intent.EntryID {
	case "":
		if reason := srd521.DragonWingsReason(envelope.Build, sheet, now); reason != "" {
			unavailable(reason)
			return
		}
		if !encounter.Budget.BonusAction {
			unavailable("Your Bonus Action is already spent this turn.")
			return
		}
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}, {ResourceID: srd521.FeatureDragonWings, Amount: 1}}
		speed := ""
		if !encounter.Gathered() {
			speed = fmt.Sprintf("Your Speed this encounter becomes %d feet, with the extra movement added to this turn. ", srd521.DragonWingsFlySpeed)
		}
		p.Options = []string{
			fmt.Sprintf("Dragon Wings: with a Bonus Action, spend the use and manifest wings that give a %d-foot Fly Speed for 1 hour, until campaign second %d, or until you dismiss them with no action.", srd521.DragonWingsFlySpeed, now+srd521.DragonWingsSeconds),
			speed + fmt.Sprintf("A Long Rest or %d Sorcery Points (no action) restores the use.", srd521.DragonWingsRestoreCost),
		}
	case srd521.DragonWingsDismissEntry:
		if _, active := srd521.DragonWingsActiveUntil(envelope.Build, now); !active || srd521.DragonWingsFlyAt(envelope.Build, sheet, now) == 0 {
			unavailable("You have no manifested Dragon Wings to dismiss.")
			return
		}
		p.Costs = []ActionCost{}
		p.Options = []string{"Dismiss your Dragon Wings with no action. The use stays spent, and your Speed returns to your walking Speed."}
	case srd521.DragonWingsRestoreEntry:
		if reason := srd521.DragonWingsRestoreReason(envelope.Build, sheet); reason != "" {
			unavailable(reason)
			return
		}
		p.Costs = []ActionCost{{ResourceID: srd521.ResourceSorceryPoints, Amount: srd521.DragonWingsRestoreCost}}
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/sorcerer/font-of-magic")
		p.Options = []string{fmt.Sprintf("Restore your Dragon Wings use with no action by spending %d Sorcery Points. Manifesting them again is a separate Bonus Action.", srd521.DragonWingsRestoreCost)}
	default:
		unavailable("Choose to manifest, dismiss or restore Dragon Wings.")
	}
}
