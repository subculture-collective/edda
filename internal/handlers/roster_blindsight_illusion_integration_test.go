//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func TestIntegrationPinnedRosterBlindsightBypassesOnlyVisualIllusions(t *testing.T) {
	for _, tc := range []struct {
		roster, spell string
		bypass        bool
	}{
		{srd521.FoeAnimatedArmor, srd521.BlurSpell, true},
		{srd521.FoeAnimatedArmor, srd521.MirrorImageSpell, true},
		{srd521.FoeLemure, srd521.BlurSpell, false},
		{srd521.FoeLemure, srd521.MirrorImageSpell, false},
	} {
		t.Run(tc.roster+"/"+tc.spell, func(t *testing.T) {
			e := newCircleEnv(t, "Pinned sight against visual illusion")
			if tc.spell != srd521.BlurSpell {
				e.entitle(tc.spell)
			}
			foe := e.startRoster(tc.roster, tc.roster, 25, 5)
			a, known := e.encounter().FactsOf(foe)
			if !known || a.Foe == nil || a.Foe.Slug != tc.roster {
				t.Fatalf("not actual pinned roster: %+v", a)
			}
			stats, err := a.Foe.Record()
			e.must(err)
			if (stats.Senses.Special["blindsight"] >= 5) != tc.bypass {
				t.Fatalf("unexpected pinned senses: %+v", stats.Senses)
			}
			cast := e.cast(tc.spell, 2, e.mira)
			if cast.SlotLevel != 2 || cast.SlotsAfter != cast.SlotsBefore-1 {
				t.Fatalf("not a real cast: %+v", cast)
			}
			if tc.spell == srd521.MirrorImageSpell && e.encounter().MirrorImages(e.mira) != 3 {
				t.Fatal("initial duplicates missing")
			}
			if tc.spell == srd521.BlurSpell && e.concentrating() != tc.spell {
				t.Fatal("no authorized Blur")
			}
			e.dice.face = 15
			budget := e.playerHP()
			req := e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn})
			result := e.confirm(req)
			again := e.confirm(req)
			if again.ActionID != result.ActionID || again.Narrative != result.Narrative {
				t.Fatal("end-turn replay changed settled result")
			}
			turn := payloadOf(t, result)
			if len(turn.NPC) == 0 {
				t.Fatal("not a real roster attack")
			}
			for _, attack := range turn.NPC {
				if tc.spell == srd521.BlurSpell {
					if slices.Contains(attack.Disadvantage, srd521.BlurDisadvantage) == tc.bypass {
						t.Fatalf("incorrect Blur disadvantage: %+v", attack)
					}
					continue
				}
				mirrors := attack.MirrorImage
				if mirrors == nil || mirrors.Redirected == tc.bypass || (tc.bypass && (!strings.Contains(mirrors.Bypassed, "Blindsight") || len(mirrors.Dice) != 0)) {
					t.Fatalf("incorrect Mirror Image effect: %+v", attack)
				}
			}
			if tc.spell == srd521.MirrorImageSpell && ((e.encounter().MirrorImages(e.mira) == 3) != tc.bypass || (e.playerHP() < budget) != tc.bypass) {
				t.Fatalf("wrong durable effect outcome, images %d and HP %d", e.encounter().MirrorImages(e.mira), e.playerHP())
			}
		})
	}
}
