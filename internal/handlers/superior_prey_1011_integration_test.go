//go:build integration

package handlers_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// preyTable is a Ranger of level facing two Wolves of 100 Hit Points, each 5
// feet away and, when within30, ruled within 30 feet of each other, with its
// encounter started and its Hunter's Mark on the first.
func preyTable(t *testing.T, level int, subclass string, within30 bool) (*featureTable, uuid.UUID) {
	t.Helper()
	f := newHunterTable(t, level, subclass, "")
	var second uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id) SELECT campaign_id,'Second wolf',100,location_id FROM npcs WHERE id=$1 RETURNING id`, f.target).Scan(&second))
	f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved)VALUES($1,2,'Howl','game_action','A second wolf joins.',ARRAY[$2]::uuid[])`, f.campaign, second)
	f.packFacts(f.target, 5, uuid.New())
	f.packFacts(second, 5)
	ruled := []uuid.UUID{uuid.New()}
	if within30 {
		ruled = []uuid.UUID{second}
	}
	raw, err := json.Marshal(ruled)
	f.must(err)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,within_30_feet}',$2::jsonb) WHERE id=$1`, f.target, string(raw))
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart, EntryID: f.weapon.String()})
	f.roll(f.request(start, f.target), 18, 1, 1)
	f.mark(f.target)
	return f, second
}

func TestIntegrationSuperiorHuntersPrey(t *testing.T) {
	f, second := preyTable(t, 11, srd521.Hunter, true)
	prey := attackIntent(f.weapon, "superior-"+second.String())
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(prey)
	if !p.Available || len(p.PreyTargets) != 2 || !strings.Contains(strings.Join(p.Options, " "), "Superior Hunter's Prey") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// d20 15 hits; the Longsword's d8 rolls 4 (+3), Hunter's Mark's d6 3, and
	// the second Wolf takes one more d6, 5.
	request := f.request(p, f.target)
	result := f.roll(request, 15, 4, 3, 5)
	attack := receiptAs[srd521.AttackReceipt](t, result)
	got := attack.SuperiorPrey
	if attack.Outcome != "hit" || got == nil || got.TargetID != second.String() || got.Target != "Second wolf" || got.Damage == nil || got.Damage.Taken != 5 || got.Damage.DamageType != "force" {
		t.Fatalf("prey: %+v", attack)
	}
	if first, other := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target), f.number(`SELECT hp FROM npcs WHERE id=$1`, second); first != 90 || other != 95 || !strings.Contains(result.Narrative, "Superior Hunter's Prey deals 5") {
		t.Fatalf("hp %d %d: %s", first, other, result.Narrative)
	}
	f.replays(request, result)
	// Once per turn: it cannot be used again.
	if !f.encounter().Budget.SuperiorPreyUsed {
		t.Fatal("the use was not saved")
	}
	f.refused(prey, "already used this turn")
	f.passTurn(4)
	if p := f.previewIntent(prey); f.encounter().Budget.SuperiorPreyUsed || !p.Available {
		t.Fatalf("the next turn: %+v", p)
	}
	// A miss damages nothing, so the use is kept.
	result = f.roll(f.request(f.previewIntent(prey), f.target), 2)
	if attack := receiptAs[srd521.AttackReceipt](t, result); attack.SuperiorPrey != nil || f.encounter().Budget.SuperiorPreyUsed || f.number(`SELECT hp FROM npcs WHERE id=$1`, second) != 95 {
		t.Fatalf("miss: %+v", attack)
	}
}

func TestIntegrationSuperiorHuntersPreyRefusesWhatItCannotDo(t *testing.T) {
	for name, row := range map[string]struct {
		level    int
		subclass string
	}{"level 10": {10, srd521.Hunter}, "no subclass": {11, ""}} {
		f, second := preyTable(t, row.level, row.subclass, true)
		p := f.previewIntent(attackIntent(f.weapon, "superior-"+second.String()))
		if p.Available || len(p.PreyTargets) != 0 {
			t.Fatalf("%s: %+v", name, p)
		}
	}
	f, second := preyTable(t, 11, srd521.Hunter, true)
	f.refused(attackIntent(f.weapon, "superior-"+uuid.NewString()), "Superior Hunter's Prey needs")
	// Damage to a creature that is not marked, or "a different creature" that
	// is the one hit, harms nothing more and keeps the use.
	for _, attacked := range []uuid.UUID{second, f.target} {
		chosen := f.target
		if attacked == second {
			chosen = f.target
		}
		result := f.roll(f.request(f.previewIntent(attackIntent(f.weapon, "superior-"+chosen.String())), attacked), func() []int {
			if attacked == f.target {
				return []int{15, 4, 3}
			}
			return []int{15, 4}
		}()...)
		if attack := receiptAs[srd521.AttackReceipt](t, result); attack.SuperiorPrey != nil || f.encounter().Budget.SuperiorPreyUsed {
			t.Fatalf("attack on %s: %+v", attacked, attack)
		}
		f.passTurn(4)
	}
	// Without the mark it is not offered.
	f, second = preyTable(t, 11, srd521.Hunter, true)
	f.mark(uuid.New())
	f.refused(attackIntent(f.weapon, "superior-"+second.String()), "live Hunter's Mark")
	// A creature no one ruled within 30 feet of the marked one is unharmed.
	f, second = preyTable(t, 11, srd521.Hunter, false)
	result := f.roll(f.request(f.previewIntent(attackIntent(f.weapon, "superior-"+second.String())), f.target), 15, 4, 3)
	if attack := receiptAs[srd521.AttackReceipt](t, result); attack.SuperiorPrey != nil || f.number(`SELECT hp FROM npcs WHERE id=$1`, second) != 100 || !strings.Contains(result.Narrative, "not ruled within 30 feet") {
		t.Fatalf("too far: %+v %s", attack, result.Narrative)
	}
}
