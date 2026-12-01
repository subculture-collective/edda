//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const conditionTestSource = "srd-5.2.1:content/spells/test-source"

// TestIntegrationSourceBoundConditions plays an ordinary encounter whose
// actors hold source-bound conditions saved by a trusted caller: a Blinded
// NPC, a grapple the player escapes, and a Charmed NPC that cannot attack
// (#960, #962, #488, #778).
func TestIntegrationSourceBoundConditions(t *testing.T) {
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := statedb.New(testPool)
	stats, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	must(err)
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Condition fixture", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	must(err)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, c.ID) })
	pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: "Mira", Stats: stats, Hp: 12, MaxHp: 12, Level: 1, Status: "active", Abilities: []byte(`[]`)})
	must(err)
	campaign, actor := dbutil.FromPgtype(c.ID), dbutil.FromPgtype(pc.ID)
	var location, target, weapon uuid.UUID
	must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name)VALUES($1,'Court')RETURNING id`, c.ID).Scan(&location))
	_, err = testPool.Exec(ctx, `UPDATE player_characters SET current_location_id=$1 WHERE id=$2`, location, pc.ID)
	must(err)
	must(testPool.QueryRow(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Longsword','weapon','common',true,'{"srd521_id":"longsword"}')RETURNING id`, c.ID, pc.ID).Scan(&weapon))
	must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id,properties)VALUES($1,'Practice foe',100,$2,$3)RETURNING id`, c.ID, location, fmt.Sprintf(`{"srd521_target":{"profile":"unarmored-fixture-v1","actor_id":"%s","distance_feet":5}}`, actor)).Scan(&target))
	_, err = testPool.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved)VALUES($1,1,'Arrive','game_action','Practice foe waits.',ARRAY[$2]::uuid[])`, c.ID, target)
	must(err)
	dice := &encounterDice{}
	prepare := func(intent game.ActionIntent) *game.ActionPreview {
		t.Helper()
		intent.ActorID = actor
		c, p, err := game.ReadActionSnapshot(ctx, testPool, campaign, actor, testUserID, false)
		must(err)
		a, err := game.PrepareStoredAction(ctx, testPool, c, p, intent, false)
		must(err)
		return a.Preview
	}
	confirm := func(p *game.ActionPreview, targetID uuid.UUID) *engine.TurnResult {
		t.Helper()
		if !p.Available {
			t.Fatalf("unavailable: %+v", p)
		}
		e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice))
		must(err)
		result, err := e.ConfirmAction(ctx, campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: targetID})
		must(err)
		return result
	}
	// A trusted caller saves condition instances on the stored encounter.
	mutate := func(change func(e *combat.Encounter, player, npc *combat.EncounterActor)) {
		t.Helper()
		encounter, err := game.ReadEncounter(ctx, testPool, campaign)
		must(err)
		var player, npc *combat.EncounterActor
		for i := range encounter.Actors {
			if encounter.Actors[i].Player {
				player = &encounter.Actors[i]
			} else {
				npc = &encounter.Actors[i]
			}
		}
		change(encounter, player, npc)
		calls, err := json.Marshal([]map[string]any{{"Result": map[string]any{"encounter": encounter}}})
		must(err)
		_, err = testPool.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,MAX(turn_number)+1,'Trusted condition','meta','',$2 FROM session_logs WHERE campaign_id=$1`, c.ID, calls)
		must(err)
	}
	instance := func(id, condition string, creator uuid.UUID) srd521.ConditionInstance {
		i := srd521.ConditionInstance{ID: id, Condition: condition, Source: conditionTestSource}
		if creator != uuid.Nil {
			i.Creator = creator.String()
		}
		return i
	}
	confirm(prepare(game.ActionIntent{Kind: combat.EncounterStart, EntryID: weapon.String()}), target)

	// Blinded NPC: the player's attack has Advantage, the NPC's Disadvantage.
	mutate(func(_ *combat.Encounter, _, npc *combat.EncounterActor) {
		npc.Instances = append(npc.Instances, instance("blind", srd521.ConditionBlinded, uuid.Nil))
	})
	attack := prepare(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: weapon.String()})
	if !slices.Contains(attack.SourceIDs, "srd-5.2.1:content/rules-glossary/blinded") {
		t.Fatalf("attack preview omits Blinded: %+v", attack)
	}
	receipt := receiptAs[srd521.AttackReceipt](t, confirm(attack, target))
	if !slices.Equal(receipt.Advantage, []string{srd521.TargetBlinded}) || len(receipt.D20s) != 2 {
		t.Fatalf("attack on a Blinded NPC=%+v", receipt)
	}
	result := confirm(prepare(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	var payload struct {
		NPCReceipts []srd521.AttackReceipt `json:"npc_receipts"`
	}
	must(json.Unmarshal(result.AppliedToolCalls[0].Result, &payload))
	if len(payload.NPCReceipts) != 1 || !slices.Equal(payload.NPCReceipts[0].Disadvantage, []string{srd521.AttackerBlinded}) {
		t.Fatalf("Blinded NPC attack=%+v", payload.NPCReceipts)
	}

	// Grappled by the NPC: no movement, and the escape check fails against
	// DC 30, then ends the grapple against DC 5. The grappler's DC stays hidden.
	grapple := func(dc int) {
		mutate(func(e *combat.Encounter, player, npc *combat.EncounterActor) {
			npc.Instances = nil
			g := instance("grip", srd521.ConditionGrappled, npc.ID)
			g.Hand, g.ReachFeet, g.EscapeDC = srd521.GrappleHandMain, 5, dc
			player.Instances = []srd521.ConditionInstance{g}
			e.ResetBudget()
		})
	}
	grapple(30)
	if prepare(game.ActionIntent{Kind: combat.EncounterMove}).Available {
		t.Fatal("grappled player could move")
	}
	if prepare(game.ActionIntent{Kind: combat.EncounterEscape, Skill: "stealth"}).Available {
		t.Fatal("escape with an unsupported skill")
	}
	escape := prepare(game.ActionIntent{Kind: combat.EncounterEscape, Skill: "athletics"})
	got := receiptAs[engine.EscapeReceipt](t, confirm(escape, uuid.Nil))
	if got.Escaped || got.Check.DC != nil || got.Check.Outcome != "failure" {
		t.Fatalf("failed escape=%+v", got)
	}
	encounter, err := game.ReadEncounter(ctx, testPool, campaign)
	must(err)
	if !encounter.Actors[0].Has(srd521.ConditionGrappled) && !encounter.Actors[1].Has(srd521.ConditionGrappled) {
		t.Fatal("a failed escape ended the grapple")
	}
	if prepare(game.ActionIntent{Kind: combat.EncounterEscape, Skill: "athletics"}).Available {
		t.Fatal("second escape without an action")
	}
	grapple(5)
	confirm(prepare(game.ActionIntent{Kind: combat.EncounterEscape, Skill: "acrobatics"}), uuid.Nil)
	encounter, err = game.ReadEncounter(ctx, testPool, campaign)
	must(err)
	for _, a := range encounter.Actors {
		if a.Has(srd521.ConditionGrappled) {
			t.Fatal("a successful escape left the grapple")
		}
	}

	// A Charmed NPC takes its turn without attacking its charmer, and a
	// player Charmed by the NPC cannot attack it.
	mutate(func(_ *combat.Encounter, player, npc *combat.EncounterActor) {
		npc.Instances = []srd521.ConditionInstance{instance("charm", srd521.ConditionCharmed, player.ID)}
	})
	result = confirm(prepare(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	payload.NPCReceipts = nil
	must(json.Unmarshal(result.AppliedToolCalls[0].Result, &payload))
	if len(payload.NPCReceipts) != 0 {
		t.Fatalf("Charmed NPC attacked: %+v", payload.NPCReceipts)
	}
	mutate(func(_ *combat.Encounter, player, npc *combat.EncounterActor) {
		npc.Instances = nil
		player.Instances = []srd521.ConditionInstance{instance("charm", srd521.ConditionCharmed, npc.ID)}
	})
	if prepare(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: weapon.String()}).Available {
		t.Fatal("Charmed player can attack its charmer")
	}
}

// TestIntegrationTrustedConditionEnd ends Paralyzed, Poisoned and Stunned
// instances saved on a character through the trusted adapter and keeps
// unrelated sources (#504).
func TestIntegrationTrustedConditionEnd(t *testing.T) {
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	q := statedb.New(testPool)
	stats, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	must(err)
	var build map[string]any
	must(json.Unmarshal(stats, &build))
	build["srd521_conditions"] = map[string]any{"incapacitated": true, "instances": []map[string]any{
		{"id": "p", "condition": "paralyzed", "source": conditionTestSource},
		{"id": "s", "condition": "stunned", "source": conditionTestSource},
		{"id": "b", "condition": "blinded", "source": conditionTestSource},
	}}
	stats, err = json.Marshal(build)
	must(err)
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Condition end fixture", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	must(err)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, c.ID) })
	pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: "Mira", Stats: stats, Hp: 12, MaxHp: 12, Level: 1, Status: "active", Abilities: []byte(`[]`)})
	must(err)
	campaign, actor := dbutil.FromPgtype(c.ID), dbutil.FromPgtype(pc.ID)
	read := func() srd521.Conditions {
		t.Helper()
		var s []byte
		must(testPool.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1`, actor).Scan(&s))
		got, err := srd521.DecodeConditions(s)
		must(err)
		return got
	}
	end := func(campaignID uuid.UUID, event srd521.ConditionEndEvent, commit bool) error {
		t.Helper()
		tx, err := testPool.Begin(ctx)
		must(err)
		defer func() { _ = tx.Rollback(ctx) }()
		_, err = engine.EndConditionsByEffect(ctx, tx, campaignID, actor, nil, event)
		if err == nil && commit {
			must(tx.Commit(ctx))
		}
		return err
	}
	before := read()
	heal := srd521.ConditionEndEvent{Source: "srd-5.2.1:content/spells/power-word-heal", Conditions: []string{srd521.ConditionParalyzed, srd521.ConditionPoisoned, srd521.ConditionStunned}}
	if end(uuid.New(), heal, true) == nil {
		t.Fatal("foreign campaign accepted")
	}
	if end(campaign, srd521.ConditionEndEvent{Source: "client:cure", Conditions: []string{srd521.ConditionStunned}}, true) == nil {
		t.Fatal("client cure accepted")
	}
	// A rolled-back transaction leaves every instance.
	must(end(campaign, heal, false))
	if !read().Equal(before) {
		t.Fatal("rolled-back end changed state")
	}
	must(end(campaign, heal, true))
	after := read()
	if after.Has(srd521.ConditionParalyzed) || after.Has(srd521.ConditionStunned) || !after.Has(srd521.ConditionBlinded) || !after.Incapacitated {
		t.Fatalf("after=%+v", after)
	}
}
