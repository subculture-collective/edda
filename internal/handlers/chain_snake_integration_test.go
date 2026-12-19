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

func TestIntegrationChainVenomousSnake(t *testing.T) {
	const form = srd521.VenomousSnakeForm
	const spell = srd521.FindFamiliarSpell + ":"
	const entry = srd521.ChainCastPrefix + form
	wiz := newFamiliarCaster(t)
	wiz.familiarSpace(10, true)
	wiz.incense(10)
	wiz.refused(familiarIntent(spell+form, 1), "Choose one")
	wiz.refused(familiarIntent(spell+"ritual-"+form, 0), "Choose one")
	p := wiz.previewIntent(familiarIntent(spell+entry, 0))
	if p.Available || wiz.familiars() != 0 {
		t.Fatalf("Wizard gained a Chain form: %+v", p)
	}

	f := newWarlockTable(t, 1, map[string]any{"pact_slots_spent": 1}, "eldritch-blast", "chill-touch", "hex")
	f.openFoe()
	intent := familiarIntent(spell+entry, 0)
	f.refused(intent, "not available")
	p = f.previewIntent(warlockChoice("invocation/" + srd521.FeaturePactOfTheChain))
	f.roll(f.request(p, uuid.Nil))
	f.familiarSpace(10, true)
	f.incense(10)
	f.refused(familiarIntent(spell+form, 1), "Choose one")
	f.refused(familiarIntent(spell+entry+".fey", 0), "Choose one")
	f.refused(familiarIntent(spell+entry, 1), "no spell slot")
	before := campaignSnapshot(t, f.campaign)
	p = f.previewIntent(intent)
	if !p.Available || len(p.Targets) != 1 || !containsCost(p.Costs, "magic-action", 1) || !containsCost(p.Costs, "incense", 1) || !slices.Contains(p.SourceIDs, srd521.PactOfTheChainSource) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	req := f.request(p, p.Targets[0].ID)
	f.rollsBack(req, nil, append(actionStages, [2]string{"npcs", "INSERT"}, [2]string{"items", "UPDATE"})...)
	req, result := f.races(req)
	f.replays(req, result)
	r := receiptAs[srd521.CohortCastReceipt](t, result)
	if r.TimeBefore != r.TimeAfter || r.SlotsBefore != 0 || r.SlotsAfter != 0 || !slices.Contains(r.SourceIDs, srd521.PactOfTheChainSource) || len(r.Results) != 1 || r.Results[0].HPAfter == nil || *r.Results[0].HPAfter != 5 || f.familiars() != 1 {
		t.Fatalf("cast %+v", r)
	}
	id := f.familiarID()
	s := f.summonOf(id)
	m, err := s.Record()
	if err != nil || !s.ChainForm || s.CastID != req.ActionID.String() || s.CasterID != f.actor.String() || s.Kind != form || s.CreatureType() != "beast" || m.AC != 12 || m.HP.Average != 5 || m.Speeds["walk"] != 30 || m.Speeds["swim"] != 30 || m.Senses.Special["blindsight"] != 10 || len(m.Senses.Special) != 1 || m.Senses.PassivePerception != 10 || len(m.Languages) != 0 || m.CR != "1/8" {
		t.Fatalf("snake %+v %+v %v", s, m, err)
	}
	if f.number(`SELECT COALESCE(SUM(quantity),0) FROM items WHERE campaign_id=$1 AND name='Incense'`, f.campaign) != 0 {
		t.Fatal("incense not consumed exactly once")
	}
	senses := f.confirmFollowUp(srd521.CohortFamiliarSenses)
	if len(senses.Results) != 1 || !strings.Contains(senses.Results[0].Outcome, "blindsight 10 feet") || strings.Contains(senses.Results[0].Outcome, "blindsight 30") {
		t.Fatalf("senses %+v", senses)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1, 10)
	e := f.encounter()
	if e.Light == nil || e.Light.Blindsight[id] != 10 || len(e.Allies()) != 1 || e.Actors[1].ID != id || e.Actors[1].Initiative != 12 {
		t.Fatalf("encounter %+v", e)
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: srd521.SummonCommandAttack}, "No creature you made with Animate Dead")
}
