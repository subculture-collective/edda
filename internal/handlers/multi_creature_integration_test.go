//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// packFacts declares a Wolf with 100 Hit Points at distance in encounter group
// "pack", ruled within 5 feet of near.
func (f *featureTable) packFacts(id uuid.UUID, distance int, near ...uuid.UUID) {
	f.t.Helper()
	_, version, err := srd521.BeastRecord("wolf-v1")
	f.must(err)
	within, err := json.Marshal(near)
	f.must(err)
	f.exec(`UPDATE npcs SET hp=100,properties=$2 WHERE id=$1`, id, fmt.Sprintf(`{"srd521_target":{"profile":"wolf-v1","actor_id":"%s","encounter_group":"pack","distance_feet":%d,"line_of_sight":true,"cover":"none","within_5_feet":%s,"pack_ally":{"present":false},"beast":{"version":"%s","action_id":"bite","target_size":"medium"}}}`, f.actor, distance, within, version))
}

// newPackTable is the level 1 Fighter (Strength 16, Proficiency Bonus 2)
// with Greataxe as its Weapon Mastery choice, facing two Wolves of one
// declared group, each 5 feet away and ruled within 5 feet of the other. It
// returns the table with the encounter started and the second Wolf.
func newPackTable(t *testing.T) (*featureTable, uuid.UUID) {
	t.Helper()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,shield}','false'),'{srd521_creation}','{"weapon_mastery":["Greataxe"]}') WHERE id=$1`, f.actor)
	var second uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id) SELECT campaign_id,'Second wolf',100,location_id FROM npcs WHERE id=$1 RETURNING id`, f.target).Scan(&second))
	f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved)VALUES($1,2,'Howl','game_action','A second wolf joins.',ARRAY[$2]::uuid[])`, f.campaign, second)
	f.packFacts(f.target, 5, second)
	f.packFacts(second, 5)
	// Initiative: the Fighter 18, each Wolf 1 (+2).
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart, EntryID: f.weapon.String()})
	if !strings.Contains(strings.Join(start.Options, " "), "fight together") {
		t.Fatalf("start preview: %+v", start.Options)
	}
	result := f.roll(f.request(start, f.target), 18, 1, 1)
	e := f.encounter()
	if len(e.Actors) != 3 || !e.Actors[0].Player || e.Focus != f.target || e.Status != "active" || !strings.Contains(result.Narrative, "2 foes") || !strings.Contains(result.Narrative, "Turn order") {
		t.Fatalf("start: %+v %s", e.Actors, result.Narrative)
	}
	return f, second
}

func (f *featureTable) actor2(id uuid.UUID) combat.EncounterActor {
	f.t.Helper()
	for _, a := range f.encounter().Actors {
		if a.ID == id {
			return a
		}
	}
	f.t.Fatal("no such actor")
	return combat.EncounterActor{}
}

func TestIntegrationMultiCreatureEncounterAndCleave(t *testing.T) {
	f, second := newPackTable(t)
	greataxe := f.equip("greataxe", "Greataxe")

	// Preview: every living foe is a target with its own distance; a Cleave
	// target must be one of them.
	p := f.previewIntent(attackIntent(greataxe, "cleave-"+second.String()))
	if !p.Available || len(p.Targets) != 2 || !strings.Contains(strings.Join(p.Options, " "), "Cleave") {
		t.Fatalf("cleave preview: %+v", p)
	}
	f.refused(attackIntent(greataxe, "cleave-"+uuid.NewString()), "Cleave target")
	f.refused(attackIntent(f.equip("longsword", "Longsword"), "cleave-"+second.String()), "Cleave property")
	greataxe = f.equip("greataxe", "Greataxe")
	p = f.previewIntent(attackIntent(greataxe, "cleave-"+second.String()))

	// d20 15 hits the first Wolf (AC 12) for d12 6 + 3; Cleave's d20 14 hits
	// the second for d12 5 without the Strength modifier. One receipt.
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 6, 14, 5}, actionStages[1:]...)
	request, result := f.races(request, 15, 6, 14, 5)
	r := receiptAs[srd521.AttackReceipt](t, result)
	c := r.Mastery
	if r.Outcome != "hit" || r.Damage != 9 || c == nil || c.Property != srd521.MasteryCleave || !c.Applied || c.Cleave == nil || c.Cleave.Outcome != "hit" || c.Cleave.Damage != 5 || c.Cleave.TargetID != second.String() {
		t.Fatalf("cleave: %+v %+v", r, c)
	}
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 91 || f.number(`SELECT hp FROM npcs WHERE id=$1`, second) != 95 || !strings.Contains(result.Narrative, "Cleave") {
		t.Fatalf("damage: %s", result.Narrative)
	}
	e := f.encounter()
	if e.Focus != f.target || !e.Budget.CleaveUsed || f.actor2(second).HP != 95 {
		t.Fatalf("after cleave: %+v", e.Budget)
	}
	f.replays(request, result)

	// Once per turn: another attack this turn (a trusted Extra Attack) hits but
	// does not cleave.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Budget.Attacks = 1; return nil })
	r = receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, greataxe.String()+"+cleave-"+second.String(), f.target, 15, 6))
	if r.Mastery == nil || r.Mastery.Applied || !strings.Contains(r.Mastery.Effect, "already used") {
		t.Fatalf("second cleave: %+v", r.Mastery)
	}

	// Each Wolf takes its own turn in initiative order and misses (d20 1). The
	// other Wolf is within 5 feet of the Fighter and not Incapacitated, so each
	// has Pack Tactics: two d20s apiece.
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1, 1, 1)
	e = f.encounter()
	var npc struct {
		Receipts []srd521.AttackReceipt `json:"npc_receipts"`
	}
	f.must(json.Unmarshal(result.AppliedToolCalls[0].Result, &npc))
	if len(npc.Receipts) != 2 || e.Round != 2 || !e.Active().Player || e.Focus != f.target || e.Budget.CleaveUsed {
		t.Fatalf("npc turns: %d receipts, round %d: %s", len(npc.Receipts), e.Round, result.Narrative)
	}
	for _, r := range npc.Receipts {
		if !slices.Contains(r.Advantage, combat.PackTacticsReason) {
			t.Fatalf("no Pack Tactics between the Wolves: %+v", r.Advantage)
		}
	}

	// A move names the foe it leaves; the other foe's distance keeps its ruling.
	// Only the foe left behind makes an Opportunity Attack, and misses (d20 1,
	// twice: the first Wolf, within 5 feet of the Fighter, is its pack).
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterRetreat}), second), 1, 1)
	e = f.encounter()
	if e.DistanceTo(second) != 10 || e.DistanceTo(f.target) != 5 || e.Focus != second {
		t.Fatalf("retreat: second %d first %d", e.DistanceTo(second), e.DistanceTo(f.target))
	}

	// Dropping the first Wolf leaves the encounter running; the second goes on.
	f.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, f.target)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Budget.Attacks = 1; return nil })
	f.act(srd521.MartialAttack, greataxe.String(), f.target, 15, 6)
	e = f.encounter()
	if e.Status != "active" || f.actor2(f.target).HP > 0 {
		t.Fatalf("first wolf down: %s %+v", e.Status, f.actor2(f.target))
	}
	p = f.previewIntent(attackIntent(greataxe))
	if len(p.Targets) != 1 || p.Targets[0].ID != second {
		t.Fatalf("targets after a defeat: %+v", p.Targets)
	}
	// Only the second Wolf acts: it closes 5 feet and misses.
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if e = f.encounter(); e.Round != 3 || e.Focus != second || e.DistanceTo(second) != 5 || !strings.Contains(result.Narrative, "Second wolf moved 5 feet closer") {
		t.Fatalf("one wolf left: %s", result.Narrative)
	}
	// Dropping it completes the encounter.
	f.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, second)
	f.act(srd521.MartialAttack, greataxe.String(), second, 15, 6)
	if f.encounter().Status != "completed" {
		t.Fatalf("status %s", f.encounter().Status)
	}
}
