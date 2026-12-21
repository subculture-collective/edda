//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// #1388: Indigo starts an independent Constitution-save track for each failed
// Dexterity save. Three successes end that ray, while three failures petrify;
// an affected ruled bystander is recorded until it next joins an encounter.
func TestIntegrationPrismaticIndigoTracksEachRayAndBystander(t *testing.T) {
	f := newCoverage7Table(t, srd521.PrismaticSpraySpell)
	f.facts(`"distance_feet":30,"line_of_sight":true,"cover":"none"`)
	f.spellRuled(f.target)
	spray := castIntent(srd521.PrismaticSpraySpell, 7)
	bystander := f.bystander("Indigo bystander")
	f.ruleArea(srd521.PrismaticSpraySpell, 60, f.target, bystander)
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// The active foe and the nonparticipant both fail Dexterity against Indigo.
	// Only the active foe has an end-of-turn save now; the bystander is durable
	// pending state rather than silently discarded for lacking an encounter actor.
	receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(spray), f.actor), 6, 3, 6, 3))
	if len(receipt.Results) != 2 || !strings.Contains(receipt.Results[0].Outcome, "Restrained and repeats a Constitution save") || !strings.Contains(receipt.Results[1].Outcome, "when it next enters an encounter") || !f.foe().Has(srd521.ConditionRestrained) {
		t.Fatalf("initial Indigo: %+v", receipt.Results)
	}
	if got := f.number(`SELECT jsonb_array_length(properties->'srd521_prismatic_indigo') FROM npcs WHERE id=$1`, bystander); got != 1 {
		t.Fatalf("bystander pending rays: %d", got)
	}

	// Successes need not be consecutive. The third one ends exactly Indigo's
	// Restrained instance, leaving no affliction or unrelated condition behind.
	end := func(face int) {
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), face)
	}
	end(20)
	end(3)
	end(20)
	end(20)
	if len(f.encounter().Afflictions) != 0 || f.foe().Has(srd521.ConditionRestrained) {
		t.Fatalf("three successes did not end Indigo: %+v %+v", f.encounter().Afflictions, f.foe().Conditions)
	}

	// A new ray has its own counter. Three failed Constitution saves petrify the
	// foe and persist the source-bound Petrified condition on its NPC record.
	f.refill()
	f.roll(f.request(f.previewIntent(spray), f.actor), 6, 3, 7, 20)
	end(3)
	end(20)
	end(3)
	end(20)
	end(3)
	if !f.foe().Has(srd521.ConditionPetrified) || f.number(`SELECT jsonb_array_length(properties->'srd521_conditions'->'instances') FROM npcs WHERE id=$1`, f.target) != 1 {
		t.Fatalf("Indigo did not persist Petrified: %+v", f.foe().Conditions)
	}
	f.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
		event := srd521.ConditionEndEvent{Source: srd521.HealSource, Conditions: []string{srd521.ConditionPetrified}}
		if _, err := engine.EndConditionsByEffect(t.Context(), tx, f.campaign, f.target, e, event); err == nil {
			t.Fatal("Heal ended Petrified")
		}
		event.Source = srd521.SourceID(srd521.GreaterRestoration)
		_, err := engine.EndConditionsByEffect(t.Context(), tx, f.campaign, f.target, e, event)
		return err
	})
	if f.foe().Has(srd521.ConditionPetrified) || f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties ? 'srd521_conditions'`, f.target) != 0 {
		t.Fatal("Greater Restoration left Petrified behind")
	}

}

// An eighth result may produce two Indigo rays. Their counters must never
// overwrite one another even though both contribute Restrained.
func TestIntegrationPrismaticIndigoKeepsTwoRayIDs(t *testing.T) {
	f := newCoverage7Table(t, srd521.PrismaticSpraySpell)
	f.ruleArea(srd521.PrismaticSpraySpell, 60, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.roll(f.request(f.previewIntent(castIntent(srd521.PrismaticSpraySpell, 7)), f.actor), 8, 6, 6, 3)
	if afflictions := f.encounter().Afflictions; len(afflictions) != 2 || afflictions[0].CastID == afflictions[1].CastID || afflictions[0].TargetID != f.target || afflictions[1].TargetID != f.target {
		t.Fatalf("two Indigo rays: %+v", afflictions)
	}
}
