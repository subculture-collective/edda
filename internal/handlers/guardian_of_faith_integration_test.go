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
	"github.com/jackc/pgx/v5"
)

// guardianScene is the GM's ruling of the guardian's space and who is within
// 10 feet of it.
func (f *featureTable) guardianScene(feet int, unoccupied bool, within ...uuid.UUID) {
	f.t.Helper()
	ruling := map[string]any{"profile": srd521.GuardianSceneProfile, "location_id": f.location(), "space": map[string]any{"distance_feet": feet, "line_of_sight": true, "unoccupied": unoccupied}, "within_10_feet_ids": append([]uuid.UUID{}, within...)}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.GuardianSceneKey+`}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(f.t, ruling))
}

func (f *featureTable) guardianDealt() (int, bool) {
	f.t.Helper()
	dealt := f.number(`SELECT COALESCE((stats->'`+srd521.GuardianKey+`'->>'dealt')::int,-1) FROM player_characters WHERE id=$1`, f.actor)
	return dealt, dealt >= 0
}

// Guardian of Faith (#950, #951): the guardian takes a ruled space; an enemy
// that comes within 10 feet of it once a turn, or starts its turn there, takes
// 20 Radiant damage or 10 on a Dexterity save, until it has dealt 60.
func TestIntegrationGuardianOfFaith(t *testing.T) {
	f := newClericTable(t, 9, map[string]any{}, srd521.GuardianOfFaithSpell)
	f.wolfFoe()
	f.spellRuled(f.target)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	ally := f.addSkeleton("Bone guard", 13, 20)
	cast := familiarIntent(srd521.GuardianOfFaithSpell, 4)

	f.refused(cast, "Large unoccupied space within 30 feet")
	f.guardianScene(31, true)
	f.refused(cast, "Large unoccupied space within 30 feet")
	f.guardianScene(30, false)
	f.refused(cast, "Large unoccupied space within 30 feet")
	f.guardianScene(30, true, ally)
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(srd521.GuardianOfFaithSpell, 4)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-4", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, p.Targets[0].ID)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if dealt, ok := f.guardianDealt(); !ok || dealt != 0 || !strings.Contains(receiptAs[srd521.CohortCastReceipt](t, result).Results[0].Outcome, "for 8 hours or until it has dealt 60 damage") {
		t.Fatalf("cast: %d %v", dealt, ok)
	}

	foeHP := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), f.target), 18, 1, 10)
	// The Wolf moves within 10 feet on the Cleric's turn and fails: 20.
	f.guardianScene(30, true, ally, f.target)
	dodge := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterDodge}), uuid.Nil)
	f.rollsBack(dodge, []int{1}, [2]string{"player_characters", "UPDATE"}, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	moved := f.roll(dodge, 1)
	f.replays(dodge, moved)
	if dealt, _ := f.guardianDealt(); dealt != 20 || foeHP() != 80 || !strings.Contains(moved.Narrative, "takes 20 radiant damage") {
		t.Fatalf("entry: %d %d %s", dealt, foeHP(), moved.Narrative)
	}

	// Leaving and coming back on the same turn forces nothing; starting its
	// own turn there does: 10 on a success. The ally forces nothing.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for _, z := range e.Ground {
			z.Members = nil
		}
		return nil
	})
	end := func(faces ...int) string {
		return f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), faces...).Narrative
	}
	end(19, 1, 1)
	if dealt, _ := f.guardianDealt(); dealt != 30 || foeHP() != 70 || f.number(`SELECT hp FROM npcs WHERE id=$1`, ally) != 13 {
		t.Fatalf("turn start: %d %d", dealt, foeHP())
	}
	end(1, 1)
	// 20 + 10 + 20 + 10: it has dealt 60 and vanishes.
	if got := end(19, 1); !strings.Contains(got, "vanishes") || foeHP() != 40 {
		t.Fatalf("fourth strike: %d %s", foeHP(), got)
	}
	if _, ok := f.guardianDealt(); ok || len(f.encounter().Ground) != 0 {
		t.Fatal("the guardian outlasted 60 damage")
	}
	end(1)
	if foeHP() != 40 {
		t.Fatalf("struck after vanishing: %d", foeHP())
	}
}

// The guardian lasts 8 hours (#951), and a creature outside its reach is left
// alone.
func TestIntegrationGuardianOfFaithExpires(t *testing.T) {
	f := newClericTable(t, 9, map[string]any{}, srd521.GuardianOfFaithSpell)
	f.wolfFoe()
	f.spellRuled(f.target)
	f.guardianScene(10, true)
	f.roll(f.request(f.cast(srd521.GuardianOfFaithSpell, 4), f.actor))
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), f.target), 18, 1)
	end := func(faces ...int) {
		f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), faces...)
	}
	end(1) // Not within 10 feet: only the Wolf's bite.
	f.exec(`UPDATE campaign_time SET day=day+1 WHERE campaign_id=$1`, f.campaign)
	f.guardianScene(10, true, f.target)
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	end(1)
	if len(f.encounter().Ground) != 0 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp {
		t.Fatalf("expired guardian struck: %+v", f.encounter().Ground)
	}
}

// An Oath of Devotion Paladin has Guardian of Faith from level 13 (#877), with
// its Charisma save DC of 16. A foe that wins Initiative beside the guardian
// starts its turn there, so it saves before it acts (#951).
func TestIntegrationDevotionGuardianStrikesOnTheOpeningTurn(t *testing.T) {
	table := func(level int) *featureTable {
		f := newResourceTable(t, "paladin", level, 16)
		f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
		f.entitlePaladinCasting()
		f.wolfFoe()
		f.spellRuled(f.target)
		f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
		f.guardianScene(10, true)
		return f
	}
	table(12).refused(familiarIntent(srd521.GuardianOfFaithSpell, 3), "not available")
	for face, want := range map[int]int{14: 80, 15: 90} { // Dexterity +1 against DC 16.
		f := table(13)
		f.roll(f.request(f.cast(srd521.GuardianOfFaithSpell, 4), f.actor))
		f.guardianScene(10, true, f.target)
		hp := f.hp()
		// Initiative 1 against 18, the Wolf's save, then its bite misses on a 1.
		started := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}), f.target), 1, 18, face, 1)
		if got := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target); got != want || f.hp() != hp {
			t.Fatalf("save %d: Wolf %d, want %d; Paladin %d: %s", face, got, want, f.hp(), started.Narrative)
		}
		if dealt, _ := f.guardianDealt(); dealt != 100-want {
			t.Fatalf("save %d: dealt %d", face, dealt)
		}
	}
}
