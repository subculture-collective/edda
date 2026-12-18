package engine

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestChampionMovementUsesScoredCriticalIncludingSpells(t *testing.T) {
	sheet := &srd521.CharacterSheet{Scope: "fighter-3-features-isolated-fixture", Capabilities: []srd521.Capability{
		{ID: "champion", SourceID: "srd-5.2.1:character/subclass/fighter/champion"},
		{ID: srd521.RemarkableAthlete, SourceID: srd521.RemarkableAthleteSource, Playable: true},
	}}
	request := PreparedAction{ActionID: uuid.New(), Intent: game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.AcidArrowSpell}}
	target := uuid.New()
	enc := &combat.Encounter{Status: "active", Actors: []combat.EncounterActor{{Player: true}}}
	cast := srd521.AcidArrowReceipt{Attack: srd521.AttackReceipt{Outcome: "hit", Die: 19}}
	offer := func() string {
		return offerChampionMove(enc, sheet, request, target, &cast.Attack, &cast.Attack.SourceIDs)
	}
	if offer() != "" || enc.CriticalMove != nil {
		t.Fatal("ordinary spell hit opened a window")
	}
	cast.Attack.Outcome = "critical-hit"
	for range 2 {
		request.ActionID = uuid.New()
		if offer() == "" || enc.CriticalMove == nil || enc.CriticalMove.ActionID != request.ActionID || enc.CriticalMove.TargetID != target {
			t.Fatal("scored critical did not open an action-bound window")
		}
		if _, _, err := enc.ConsumeChampionCriticalMove(""); err != nil {
			t.Fatal(err)
		}
	}
	sheet.Capabilities[1].Playable = false
	if offer() != "" || enc.CriticalMove != nil {
		t.Fatal("unqualified critical opened a window")
	}
}
