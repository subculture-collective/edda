//go:build integration

package handlers_test

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// A Bandit is worth the 25 XP its stat block prints (SRD 5.2.1 PDF p. 255).
// The blow that defeats it earns them, once per creature, and a level 1
// Fighter reaches level 2 on XP earned in play.
func TestIntegrationDefeatedFoeEarnsExperience(t *testing.T) {
	f := newBanditFixture(t, "scimitar", 5)
	set := func(query string, id uuid.UUID) {
		t.Helper()
		_, err := testPool.Exec(f.ctx, query, id)
		f.must(err)
	}
	set(`UPDATE player_characters SET experience=280 WHERE id=$1`, f.actor)
	set(`UPDATE npcs SET hp=1 WHERE id=$1`, f.target)
	xp := func() (n int) {
		f.must(testPool.QueryRow(f.ctx, `SELECT experience FROM player_characters WHERE id=$1`, f.actor).Scan(&n))
		return n
	}
	award := func(r *engine.TurnResult) *engine.ExperienceAward {
		var p struct {
			Award *engine.ExperienceAward `json:"experience_award"`
		}
		f.must(json.Unmarshal(r.AppliedToolCalls[0].Result, &p))
		return p.Award
	}
	if f.prepare(srd521.AdvanceLevel, "fixed").Available {
		t.Fatal("advanced without earned XP")
	}

	// A miss defeats nobody.
	missed := f.confirm(f.request(f.prepare(srd521.MartialAttack, f.weapon.String()), f.target), 1)
	if award(missed) != nil || xp() != 280 {
		t.Fatalf("miss earned XP: %s", missed.Narrative)
	}
	f.endBanditTurn("Bandit", 0)

	strike := f.request(f.prepare(srd521.MartialAttack, f.weapon.String()), f.target)
	won := f.confirm(strike, 17, 4)
	got := award(won)
	if got == nil || *got != (engine.ExperienceAward{XP: 25, Before: 280, After: 305, SourceID: "srd-5.2.1:monsters/experience-points-by-challenge-rating"}) || xp() != 305 || !strings.Contains(won.Narrative, "You earn 25 XP.") {
		t.Fatalf("award=%+v xp=%d narrative=%s", got, xp(), won.Narrative)
	}
	f.replay(strike, won)
	if xp() != 305 {
		t.Fatalf("replay changed XP to %d", xp())
	}

	// The same creature, back on its feet, earns nothing a second time.
	set(`UPDATE npcs SET hp=1,alive=true WHERE id=$1`, f.target)
	f.confirm(f.request(f.prepare(combat.EncounterStart, f.weapon.String()), f.target), 18, 0)
	again := f.confirm(f.request(f.prepare(srd521.MartialAttack, f.weapon.String()), f.target), 17, 4)
	if award(again) != nil || xp() != 305 || f.encounter().Status != "completed" {
		t.Fatalf("second defeat: award=%+v xp=%d", award(again), xp())
	}

	up := f.prepare(srd521.AdvanceLevel, "fixed")
	if !up.Available {
		t.Fatalf("level 2 unavailable at 305 XP: %+v", up)
	}
	f.confirm(f.request(up, uuid.Nil))
	var level int
	f.must(testPool.QueryRow(f.ctx, `SELECT level FROM player_characters WHERE id=$1`, f.actor).Scan(&level))
	if level != 2 {
		t.Fatalf("level=%d", level)
	}
}
