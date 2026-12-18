//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationConjureMinorElementalsGroundMovement(t *testing.T) {
	for _, tt := range []struct {
		name                  string
		ground, ends, expires bool
		distance              int
	}{
		{"qualified ground", true, false, false, 10},
		{"unruled ground", false, false, false, 5},
		{"concentration ends", true, true, false, 5},
		{"exact expiry", true, false, true, 5},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newDruidChoiceTable(t, 7, map[string]any{}, srd521.ConjureMinorElementalsSpell)
			f.monkWolfFoe(40)
			if tt.ground {
				f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,ground_path}','true') WHERE id=$1`, f.target)
			}
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			p := f.cast(srd521.ConjureMinorElementalsSpell, 4)
			if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Difficult Terrain") {
				t.Fatalf("preview %+v", p)
			}
			req := f.request(p, f.actor)
			if tt.name == "qualified ground" {
				f.rollsBack(req, nil, actionStages...)
				req, out := f.races(req)
				f.replays(req, out)
			} else {
				f.roll(req)
			}
			c := f.concentrationOf()
			if c == nil || c.StartedAt+600 != c.ExpiresAt {
				t.Fatalf("actual source %+v", c)
			}
			if tt.ends {
				f.exec(`UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}' WHERE id=$1`, f.actor)
			}
			if tt.expires {
				f.exec(`UPDATE campaign_time SET day=1+($2::int/86400),hour=($2::int%86400)/3600,minute=($2::int%3600)/60,second=$2::int%60 WHERE campaign_id=$1`, f.campaign, c.ExpiresAt)
			}
			turn := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
			if tt.name == "qualified ground" {
				f.rollsBack(turn, nil, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
				turn, out := f.races(turn)
				f.replays(turn, out)
			} else {
				f.roll(turn, 3)
			}
			enc, err := game.ReadEncounter(t.Context(), testPool, f.campaign)
			f.must(err)
			if d := enc.DistanceTo(f.target); d != tt.distance {
				t.Fatalf("wolf stopped at %d feet instead of %d", d, tt.distance)
			}
		})
	}
}
