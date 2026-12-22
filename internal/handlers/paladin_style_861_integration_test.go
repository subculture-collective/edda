//go:build integration

package handlers_test

import (
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"testing"
)

func TestIntegrationPaladinFightingStyleChoice(t *testing.T) {
	intent := func(id string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ChoosePaladinStyle, EntryID: "paladin-style/" + id}
	}
	early := newResourceTable(t, "paladin", 1, 16)
	early.refused(intent("defense"), "choice is open")
	for _, style := range []string{"defense", "blessed-warrior"} {
		t.Run(style, func(t *testing.T) {
			f := newResourceTable(t, "paladin", 2, 16)
			f.refused(intent("alert"), "Fighting Style feat or Blessed Warrior")
			f.refused(intent("defense+blessed-warrior"), "Fighting Style feat or Blessed Warrior")
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(intent(style))
			if !p.Available || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("preview %+v", p)
			}
			req := f.request(p, uuid.Nil)
			f.rollsBack(req, nil, choiceStages...)
			req, result := f.races(req)
			f.replays(req, result)
			if got := f.savedBuild(); got.Features.PaladinStyle != style || got.Casting != nil {
				t.Fatalf("choice or unexpected casting %+v", got)
			}
			f.refused(intent("archery"), "choice is open")
		})
	}
}
