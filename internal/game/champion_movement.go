package game

import (
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareChampionCriticalMove previews the no-action movement that remains
// open only after this Champion has scored the saved Critical Hit.
func prepareChampionCriticalMove(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Champion critical movement needs the saved Critical Hit window.")
		return
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.HasRemarkableAthlete(sheet) {
		unavailable("Champion critical movement requires Remarkable Athlete.")
		return
	}
	if encounter == nil || encounter.Status != "active" || encounter.CriticalMove == nil || (!encounter.Active().Player && !encounter.CriticalMove.Withdrawal) {
		unavailable("Champion critical movement must immediately follow your Critical Hit.")
		return
	}
	turn := *encounter
	turn.Actors = append([]combat.EncounterActor(nil), encounter.Actors...)
	for i := range turn.Actors {
		turn.Actors[i].Conditions = turn.Actors[i].Clone()
	}
	feet, direction, err := turn.ConsumeChampionCriticalMove(intent.EntryID)
	if err != nil {
		unavailable(err.Error())
		return
	}
	p.Modifier = nil
	p.Costs = nil
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{srd521.ChampionCriticalMoveSource}
	if feet == 0 {
		p.Options = []string{"Remarkable Athlete is declined. The Critical Hit movement window closes without movement."}
		return
	}
	if direction == srd521.TacticalShiftAway {
		direction = "away from"
	}
	p.Options = []string{fmt.Sprintf("Remarkable Athlete: immediately after your Critical Hit, move %d feet %s your foe without provoking Opportunity Attacks. It spends none of your movement.", feet, direction)}
}
