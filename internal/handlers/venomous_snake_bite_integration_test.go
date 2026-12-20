//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationVenomousSnakeBite(t *testing.T) {
	for _, route := range []string{combat.EncounterEndTurn, combat.EncounterRetreat} {
		t.Run(route, func(t *testing.T) {
			f := newFeatureTable(t, "barbarian2")
			f.openFoe()
			f.rosterFoe(srd521.FoeVenomousSnake)
			f.exec(`UPDATE npcs SET hp=5,name='Venomous Snake' WHERE id=$1`, f.target)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			e := f.encounter()
			if e.Foe == nil || e.Foe.Slug != srd521.FoeVenomousSnake || e.Light == nil || e.Light.Blindsight[f.target] != 10 || f.actor2(f.target).Size != "tiny" {
				t.Fatalf("encounter %+v", e)
			}
			before, hp := campaignSnapshot(t, f.campaign), f.hp()
			p := f.previewIntent(game.ActionIntent{Kind: route})
			if !p.Available || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview %+v", p)
			}
			if route == combat.EncounterEndTurn && !strings.Contains(strings.Join(p.Options, " "), "one Venomous Snake Bite") {
				t.Fatalf("preview %+v", p)
			}
			req := f.request(p, uuid.Nil)
			faces := []int{18, 4, 6}
			f.rollsBack(req, faces, actionStages...)
			req, result := f.races(req, faces...)
			hits := npcReceipts(t, result)
			if route == combat.EncounterRetreat {
				hits = opportunityReceipts(t, result)
			}
			if len(hits) != 1 {
				t.Fatalf("expected a single Bite: %+v %s", hits, result.Narrative)
			}
			h := hits[0]
			if h.Weapon != "Bite" || h.Modifier.Value != 4 || h.Total != 22 || h.Outcome != "hit" || h.Damage != 12 || h.DamageType != "piercing" || !slices.Equal(h.DamageDice, []int{4}) || len(h.FoeExtra) != 1 || h.FoeExtra[0].Damage != 6 || h.FoeExtra[0].DamageType != "poison" || !slices.Equal(h.FoeExtra[0].Dice, []int{6}) || h.SaveRider != nil || !slices.Contains(h.SourceIDs, "srd-5.2.1:content/animals/venomous-snake") || f.hp() != hp-12 || f.actor2(f.actor).Conditions.Has(srd521.ConditionPoisoned) {
				t.Fatalf("Bite did not settle one mixed hit: %+v HP %d→%d", h, hp, f.hp())
			}
			if tookReaction := f.actor2(f.target).ReactionSpent; tookReaction != (route == combat.EncounterRetreat) {
				t.Fatalf("unexpected Reaction state %v", tookReaction)
			}
			if !strings.Contains(result.Narrative, "12 damage total (6 piercing + 6 poison rolled)") {
				t.Fatalf("untyped result: %s", result.Narrative)
			}
			f.replays(req, result)
		})
	}
}
