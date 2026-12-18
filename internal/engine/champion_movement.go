package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// PreviewChampionCriticalMove gives the trusted terminal the immediate,
// already-open Remarkable Athlete decision. The saved encounter binds it to
// the Critical Hit that opened it.
func (e *Engine) PreviewChampionCriticalMove(ctx context.Context, campaignID uuid.UUID, entry string) (*game.ActionPreview, error) {
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	intent := game.ActionIntent{ActorID: pc.ID, Kind: combat.EncounterChampionCriticalMove, EntryID: entry}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.HasRemarkableAthlete(sheet) {
		return &game.ActionPreview{Intent: intent, Reason: "Champion critical movement is unavailable: no qualified Champion is acting."}, nil
	}
	p, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}

// offerChampionMove uses the resolved outcome, independent of the attack's
// weapon, spell, or natural critical threshold. Call only for player attacks.
func offerChampionMove(encounter *combat.Encounter, sheet *srd521.CharacterSheet, request PreparedAction, target uuid.UUID, attack *srd521.AttackReceipt, sources *[]string) string {
	if encounter == nil || encounter.Status != "active" || attack == nil || attack.Outcome != "critical-hit" || !srd521.HasRemarkableAthlete(sheet) {
		return ""
	}
	withdrawal := request.Intent.Kind == combat.EncounterReact && !encounter.Active().Player
	encounter.OpenChampionCriticalMove(request.ActionID, target, withdrawal)
	if encounter.CriticalMove == nil {
		return ""
	}
	*sources = append(*sources, srd521.RemarkableAthleteSource)
	return " Remarkable Athlete: immediately move up to half your Speed without provoking Opportunity Attacks."
}
