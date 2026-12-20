//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationResistanceSameClockUsesLaterConfirmation(t *testing.T) {
	e := newCircleEnv(t, "Two confirmed Resistance casts")
	e.entitle(srd521.ResistanceSpell)
	var other uuid.UUID
	e.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,current_location_id,abilities)
 SELECT campaign_id,user_id,'Other cleric',stats,hp,max_hp,level,experience,'active',current_location_id,abilities FROM player_characters WHERE id=$1 RETURNING id`, e.mira).Scan(&other))
	earlier, later := e.mira, other
	if earlier.String() > later.String() {
		earlier, later = later, earlier
	}
	ruling := e.targetRuling(5, "none", true)
	ruling["actor_ids"] = []uuid.UUID{earlier, later}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(ruling))
	cast := func(id uuid.UUID) (string, int, int) {
		req := e.request(game.ActionIntent{ActorID: id, Kind: srd521.SpellCast, EntryID: "resistance:bludgeoning"}, e.bram)
		result := e.confirm(req)
		r := receiptAs[srd521.CohortCastReceipt](t, result)
		if r.SlotLevel != 0 || r.After == nil || r.After.ID != req.ActionID.String() || r.After.Choice != "bludgeoning" {
			t.Fatalf("not a real Resistance cast: %+v", r)
		}
		return req.ActionID.String(), r.After.StartedAt, result.TurnNumber
	}
	oldCast, oldTime, oldTurn := cast(earlier)
	recentCast, recentTime, recentTurn := cast(later)
	if oldTime != recentTime || oldTurn >= recentTurn {
		t.Fatalf("casts did not exercise a true tie: (%d,%d) then (%d,%d)", oldTime, oldTurn, recentTime, recentTurn)
	}
	e.dice.face = 3
	fall := e.fall(e.bram, 20)
	if fall.Damage != 3 || fall.Resistance == nil || fall.Resistance.Reduced == nil || fall.Resistance.Reduced.CastID != recentCast {
		t.Fatalf("same-clock Resistance selected wrong source; old %s, recent %s, receipt %+v", oldCast, recentCast, fall.Resistance)
	}
	used := func(id uuid.UUID) string {
		return e.scalar(`SELECT stats#>>'{srd521,casting,concentration,reduced_turn}' FROM player_characters WHERE id=$1`, id)
	}
	if used(earlier) != "" || !strings.HasPrefix(used(later), "clock-") {
		t.Fatalf("wrong ledger spent: old %q, new %q", used(earlier), used(later))
	}
	e.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, e.bram)
	again := e.fall(e.bram, 20)
	if again.Damage != 6 || (again.Resistance != nil && again.Resistance.Reduced != nil) || used(earlier) != "" {
		t.Fatalf("older overlapping Resistance fell through after latest was spent: %+v", again)
	}
}
