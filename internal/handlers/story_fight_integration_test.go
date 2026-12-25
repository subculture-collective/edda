//go:build integration

package handlers_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"github.com/google/uuid"
)

// stages is a stage_fight call 30 feet away in dim light.
func stages(foes ...map[string]any) llm.ToolCall {
	list := make([]any, len(foes))
	for i, foe := range foes {
		list[i] = foe
	}
	return uses(domain.StageFightTool, map[string]any{"foes": list, "distance_feet": 30, "light": "dim"})
}

func newFoe(name, block string) map[string]any {
	return map[string]any{"name": name, "description": "It means harm.", "stat_block": block}
}

func (f *storyFixture) staged() *game.StagedFight {
	f.t.Helper()
	fight, err := game.ReadStagedFight(f.t.Context(), testPool, f.campaign, f.actor)
	f.must(err)
	return fight
}

func (f *storyFixture) exec(query string, args ...any) {
	f.t.Helper()
	_, err := testPool.Exec(f.t.Context(), query, args...)
	f.must(err)
}

func (f *storyFixture) experience() (xp int) {
	f.t.Helper()
	f.must(testPool.QueryRow(f.t.Context(), `SELECT experience FROM player_characters WHERE id=$1`, f.actor).Scan(&xp))
	return xp
}

// resultOf reads the result of the turn's call of tool.
func resultOf(t *testing.T, turn *engine.TurnResult, tool string) map[string]any {
	t.Helper()
	at := slices.IndexFunc(turn.AppliedToolCalls, func(call engine.AppliedToolCall) bool { return call.Tool == tool })
	if at < 0 {
		t.Fatalf("%s was not applied: %v", tool, applied(turn))
	}
	var data map[string]any
	if err := json.Unmarshal(turn.AppliedToolCalls[at].Result, &data); err != nil {
		t.Fatal(err)
	}
	return data
}

// refused plays a turn whose only call is refused, twice over, and checks that
// nothing was applied.
func (f *storyFixture) refused(call llm.ToolCall) {
	f.t.Helper()
	turn := f.say("I wait.", tells("Nothing stirs.", call), tells("", call), tells("Nothing stirs."))
	if len(turn.AppliedToolCalls) != 0 {
		f.t.Errorf("applied %s: %s", turn.AppliedToolCalls[0].Tool, turn.AppliedToolCalls[0].Result)
	}
}

// The storyteller stages a fight, and the player starts it on the sheet with
// every creature in it.
func TestIntegrationStoryStagesAFight(t *testing.T) {
	f := newStoryFixture(t)
	turn := f.say("I step onto the bridge.", tells("Two grey shapes rise from the reeds.", stages(newFoe("Reed Wolf", "wolf"), newFoe("Reed Wolf", "wolf"))))
	if !slices.Equal(applied(turn), []string{domain.StageFightTool}) || turn.Narrative != "Two grey shapes rise from the reeds." || len(turn.Choices) != 0 || turn.CombatActive {
		t.Fatalf("staging turn: %+v", turn)
	}
	if data := resultOf(t, turn, domain.StageFightTool); data["xp"] != 100.0 || data["difficulty"] != "high" {
		t.Fatalf("staged: %v", data)
	}
	for _, tool := range []string{domain.StageFightTool, domain.AwardExperienceTool, domain.GiveCoinsTool} {
		if !slices.Contains(f.model.offered[0], tool) {
			t.Errorf("%s was not offered", tool)
		}
	}
	if !strings.Contains(f.model.systems[0], "- Fight budget in XP: low 50, moderate 75, high 100") || strings.Contains(f.model.systems[0], "## Staged Fight") {
		t.Errorf("system: %s", f.model.systems[0])
	}

	character, body := f.response(t)
	fight := character.StagedFight
	if fight == nil || len(fight.Foes) != 2 || fight.Foes[0].Name != "Reed Wolf" || fight.Foes[1].Name != "Reed Wolf 2" || fight.DistanceFeet != 30 || fight.Light != "dim" {
		t.Fatalf("character response: %+v", fight)
	}
	if _, staged, _ := strings.Cut(body, `"staged_fight":`); strings.Contains(staged[:strings.Index(staged, "}],")+1], "wolf\"") {
		t.Fatal("the client was told the stat block")
	}
	for _, change := range turn.StateChanges {
		if strings.Contains(string(change.NewValue), "stat_block") {
			t.Errorf("a state change tells the stat block: %s", change.NewValue)
		}
	}

	// The owner's rulings lapse when the character changes. A staged fight holds.
	f.exec(`UPDATE player_characters SET hp=hp-1 WHERE id=$1`, f.actor)
	if again := f.staged(); again == nil || len(again.Foes) != 2 {
		t.Fatalf("after a change to the sheet: %+v", again)
	}

	preview, err := f.storyEngine().PreviewFight(t.Context(), f.campaign, game.ActionIntent{Kind: combat.EncounterStart})
	f.must(err)
	first := uuid.MustParse(fight.Foes[0].ID)
	if !preview.Available || preview.Intent.EntryID != f.weapon.String() || !slices.ContainsFunc(preview.Targets, func(target game.ActionTarget) bool { return target.ID == first && target.UnavailableReason == "" }) {
		t.Fatalf("start: %+v", preview)
	}
	f.faces.faces, f.faces.calls = []int{20, 5, 5}, 0
	started, err := f.storyEngine().ConfirmAction(t.Context(), f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent, TargetID: first})
	f.must(err)
	encounter, err := game.ReadEncounter(t.Context(), testPool, f.campaign)
	f.must(err)
	if encounter == nil || encounter.Status != "active" || len(encounter.Actors) != 3 {
		t.Fatalf("encounter: %+v (%s)", encounter, started.Narrative)
	}
	if character, _ := f.response(t); character.StagedFight != nil || f.staged() != nil {
		t.Fatalf("the fight still waits after it started: %+v", character.StagedFight)
	}
}

// Any creature of the source can be staged, by its name. The answer says what the fight
// leaves out of it.
func TestIntegrationStoryStagesAnyCreature(t *testing.T) {
	f := newStoryFixture(t)
	f.refused(stages(newFoe("Snik", "Goblin")))
	turn := f.say("I look under the bridge.", tells("Something small bares its teeth.", stages(newFoe("Snik", "Goblin Warrior"))))
	foe := resultOf(t, turn, domain.StageFightTool)["foes"].([]any)[0].(map[string]any)
	if foe["stat_block"] != "goblin-warrior" || foe["xp"] != 50.0 || !reflect.DeepEqual(foe["fight_leaves_out"], []any{"Nimble Escape"}) {
		t.Fatalf("staged: %v", foe)
	}
	if fight := f.staged(); fight == nil || len(fight.Foes) != 1 || fight.Foes[0].StatBlock != "goblin-warrior" {
		t.Fatalf("waiting: %+v", fight)
	}
}

// Someone the storyteller introduced earlier can turn hostile, with a stat
// block that fits.
func TestIntegrationStoryStagesSomeoneAlreadyHere(t *testing.T) {
	f := newStoryFixture(t)
	turn := f.say("Who guards the toll?", tells("Harl Venn lifts his crossbow.", uses("create_npc", map[string]any{"name": "Harl Venn", "description": "A toll keeper with a grudge.", "personality": "Sour and proud.", "disposition": -20})))
	harl := resultOf(t, turn, "create_npc")["id"]
	f.say("I spit at his feet.", tells("Harl Venn's finger tightens.", stages(map[string]any{"npc_id": harl, "stat_block": "bandit"})))
	if fight := f.staged(); fight == nil || len(fight.Foes) != 1 || fight.Foes[0].Name != "Harl Venn" || fight.Foes[0].ID.String() != harl {
		t.Fatalf("staged: %+v", fight)
	}
	var hp int
	f.must(testPool.QueryRow(t.Context(), `SELECT hp FROM npcs WHERE id=$1`, harl).Scan(&hp))
	if hp != 11 {
		t.Errorf("Hit Points: %d", hp)
	}
}

// Whoever writes on instead of fighting leaves the fight behind, unless the
// storyteller stages it again. Creatures the character got past give their
// experience once.
func TestIntegrationStoryLeavesAStagedFight(t *testing.T) {
	f := newStoryFixture(t)
	f.say("I step onto the bridge.", tells("A wolf rises from the reeds.", stages(newFoe("Reed Wolf", "wolf"))))
	wolf := f.staged().Foes[0]
	f.say("I back away slowly.", tells("The wolf follows, growling.", stages(map[string]any{"npc_id": wolf.ID.String(), "stat_block": "wolf"})))
	if want := "- Reed Wolf (npc_id " + wolf.ID.String() + ", stat block wolf)"; !strings.Contains(f.model.systems[0], want) {
		t.Fatalf("want %q in: %s", want, f.model.systems[0])
	}
	if fight := f.staged(); fight == nil || len(fight.Foes) != 1 || fight.Foes[0].ID != wolf.ID {
		t.Fatalf("staged again: %+v", fight)
	}

	turn := f.say("I throw it my dried meat and cross.", tells("The wolf tears at the meat and lets you pass.", uses(domain.AwardExperienceTool, map[string]any{"npc_ids": []any{wolf.ID.String()}})))
	if data := resultOf(t, turn, domain.AwardExperienceTool); data["xp"] != 50.0 || data["level_ready"] != false || f.experience() != 50 {
		t.Fatalf("award: %v, total %d", data, f.experience())
	}
	if f.staged() != nil {
		t.Fatal("the fight still waits after the story moved on")
	}
	preview, err := f.storyEngine().PreviewFight(t.Context(), f.campaign, game.ActionIntent{Kind: combat.EncounterStart})
	f.must(err)
	if slices.ContainsFunc(preview.Targets, func(target game.ActionTarget) bool { return target.ID == wolf.ID && target.UnavailableReason == "" }) {
		t.Fatalf("the wolf can still be fought: %+v", preview.Targets)
	}
	f.refused(uses(domain.AwardExperienceTool, map[string]any{"npc_ids": []any{wolf.ID.String()}}))
	f.refused(uses(domain.AwardExperienceTool, map[string]any{"npc_ids": []any{f.target.String()}}))
	if f.experience() != 50 {
		t.Fatalf("experience: %d", f.experience())
	}
}

// Fights that don't fit the character, the place or the turn are refused.
func TestIntegrationStoryFightRefusals(t *testing.T) {
	f := newStoryFixture(t)
	var elsewhere, away uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO locations(campaign_id,name) VALUES($1,'Cellar') RETURNING id`, f.campaign).Scan(&elsewhere))
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,location_id) VALUES($1,'Cellar Guard',$2) RETURNING id`, f.campaign, elsewhere).Scan(&away))
	for name, call := range map[string]llm.ToolCall{
		"over the budget":        stages(newFoe("Reed Wolf", "wolf"), newFoe("Reed Wolf", "wolf"), newFoe("Reed Wolf", "wolf")),
		"unknown stat block":     stages(newFoe("Ancient Red", "ancient-red-dragon")),
		"somewhere else":         stages(map[string]any{"npc_id": away.String(), "stat_block": "bandit"}),
		"rules facts of its own": stages(map[string]any{"npc_id": f.target.String(), "stat_block": "bandit"}),
	} {
		t.Run(name, func(t *testing.T) {
			f.refused(call)
			if f.staged() != nil {
				t.Error("a fight waits")
			}
		})
	}
	var made int
	f.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM npcs WHERE campaign_id=$1 AND name LIKE 'Reed Wolf%'`, f.campaign).Scan(&made))
	if made != 0 {
		t.Errorf("a refused fight left %d creatures", made)
	}

	check := uses(domain.RequestCheckTool, map[string]any{"kind": "ability-check", "skill": "stealth", "dc": 14, "reason": "Slip past"})
	turn := f.say("I creep closer.", tells("A twig snaps.", stages(newFoe("Reed Wolf", "wolf")), check), tells("", check), tells("A twig snaps."))
	if !slices.Equal(applied(turn), []string{domain.StageFightTool}) || f.asked() != nil || f.staged() == nil {
		t.Fatalf("a fight and a check in one turn: %v", applied(turn))
	}
}

// A completed quest gives its experience once, by the size of its reward.
func TestIntegrationStoryAwardsAQuest(t *testing.T) {
	f := newStoryFixture(t)
	f.exec(`UPDATE player_characters SET experience=240 WHERE id=$1`, f.actor)
	var quest uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO quests(campaign_id,title,description,quest_type,status) VALUES($1,'Find the ferryman','He is missing.','short_term','active') RETURNING id`, f.campaign).Scan(&quest))
	award := uses(domain.AwardExperienceTool, map[string]any{"quest_id": quest.String(), "reward": "moderate"})
	f.refused(award)
	turn := f.say("I bring him home.", tells("His daughter weeps with joy.", uses("update_quest", map[string]any{"quest_id": quest.String(), "status": "completed"}), award))
	data := resultOf(t, turn, domain.AwardExperienceTool)
	if data["xp"] != 75.0 || data["quest"] != "Find the ferryman" || data["level_ready"] != true || f.experience() != 315 {
		t.Fatalf("award: %v, total %d", data, f.experience())
	}
	f.refused(award)
	if f.experience() != 315 {
		t.Fatalf("the quest gave %d XP twice", f.experience())
	}
}

// Coins go into the purse the sheet already keeps, within the character's level.
func TestIntegrationStoryGivesCoins(t *testing.T) {
	f := newStoryFixture(t)
	give := func(gp, sp int) llm.ToolCall {
		return uses(domain.GiveCoinsTool, map[string]any{"gp": gp, "sp": sp, "reason": "The ferryman's thanks"})
	}
	f.refused(give(5, 0)) // The fixture has no purse yet.
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties) VALUES($1,$2,'Coin Pouch (10 GP)','misc','common','{"srd521_gold":10}')`, f.campaign, f.actor)
	f.refused(give(101, 0))
	turn := f.say("I hold out my hand.", tells("He counts five gold and three silver into it.", give(5, 3)))
	data := resultOf(t, turn, domain.GiveCoinsTool)
	holding, reason, err := game.ReadCoinHolding(t.Context(), testPool, f.campaign, f.actor, false)
	f.must(err)
	if holding == nil || holding.Coins.GP != 15 || holding.Coins.SP != 3 || data["reason"] != "The ferryman's thanks" {
		t.Fatalf("purse: %+v %s, result %v", holding, reason, data)
	}
	var receipts int
	f.must(testPool.QueryRow(t.Context(), `SELECT count(*) FROM srd521_coin_receipts WHERE campaign_id=$1 AND kind=$2`, f.campaign, game.StoryCoinReceipt).Scan(&receipts))
	if receipts != 1 {
		t.Errorf("%d receipts", receipts)
	}
	if !slices.ContainsFunc(turn.StateChanges, func(change engine.StateChange) bool {
		return change.Entity == "inventory_item" && change.EntityID == holding.ItemID
	}) {
		t.Errorf("state changes: %+v", turn.StateChanges)
	}
}
