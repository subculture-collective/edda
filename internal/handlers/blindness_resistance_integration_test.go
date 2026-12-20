//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestIntegrationBlindnessInitialSavePreservesMagicResistance(t *testing.T) {
	for _, tc := range []struct {
		name, roster, choice string
		faces                []int
		succeeds             bool
	}{
		{"Imp blinded choice", srd521.FoeImp, "blinded", []int{3, 20}, true},
		{"Imp deafened choice", srd521.FoeImp, "deafened", []int{3, 20}, true},
		{"Lemure control", srd521.FoeLemure, "blinded", []int{3}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCircleEnv(t, "Blindness saving throw")
			e.entitle(srd521.BlindnessDeafnessSpell)
			target := e.startRoster(tc.name, tc.roster, 21, 30)
			f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: e.campaign, actor: e.mira}, faces: &fallFaces{}}
			spec := e.spell(srd521.BlindnessDeafnessSpell+":"+tc.choice, 2)
			before := campaignSnapshot(t, e.campaign)
			p := e.prepare(spec)
			if !p.Available || before != campaignSnapshot(t, e.campaign) {
				t.Fatalf("missing or mutable native cast preview: %+v", p)
			}
			req := e.request(spec, target)
			f.rollsBack(req, tc.faces, actionStages...)
			req, result := f.races(req, tc.faces...)
			f.replays(req, result)
			r := receiptAs[srd521.CohortCastReceipt](t, result)
			expected := "fails the Constitution save"
			if tc.succeeds {
				expected = "succeeds on the Constitution save"
			}
			if len(r.Results) != 1 || !strings.Contains(r.Results[0].Outcome, expected) || e.actorOf(target).HasFromSource(tc.choice, srd521.BlindnessDeafnessSource) == tc.succeeds || r.SlotsAfter != r.SlotsBefore-1 {
				t.Fatalf("wrong actual affliction outcome: %+v", r)
			}
		})
	}
}
