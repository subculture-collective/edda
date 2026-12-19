//go:build integration

package handlers_test

import (
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationAlterSelfEncounter(t *testing.T) {
	f := newCoverage7Table(t, srd521.AlterSelfSpell)
	f.roll(f.request(f.previewIntent(castIntent("alter-self:aquatic", 2)), f.actor))
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	swim := func(cost int) {
		eng := f.featureEngine()
		scene, err := eng.RulingScene(t.Context(), f.campaign, testUserID, f.actor)
		f.must(err)
		f.must(eng.DeclareMovementStep(t.Context(), f.campaign, testUserID, game.MovementRuling{Actor: f.actor, Location: *scene.Location, Revision: scene.MovementRevision, Mode: "swim", Check: "not-required"}))
		p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterMove})
		if !p.Available || len(p.Costs) != 1 || p.Costs[0].Amount != cost {
			t.Fatalf("swim: %s, costs %v", p.Reason, p.Costs)
		}
		f.roll(f.request(p, uuid.Nil))
	}
	swim(5)
	change := f.previewIntent(castIntent("alter-self:change-claws", 0))
	f.roll(f.request(change, f.actor))
	swim(10)
	f.endTurnAnyway()
	strike := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: "damage"}), f.target)
	result := f.roll(strike, 15, 4)
	f.replays(strike, result)
	r := receiptAs[srd521.UnarmedReceipt](t, result)
	if r.Attack == nil || r.Attack.Damage != 7 || r.Attack.DamageType != "slashing" {
		t.Fatalf("claws: %+v", r.Attack)
	}
}
