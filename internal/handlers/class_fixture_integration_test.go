//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// classTable is one campaign whose character is an isolated class fixture.
type classTable struct {
	t               *testing.T
	campaign, actor uuid.UUID
	location        uuid.UUID
	dice            *lifecycleIntegrationDice
	queries         *statedb.Queries
}

// newClassTable stores a testdata build at a level, with its level's vitals.
func newClassTable(t *testing.T, fixture string, level, hp, xp int, edit func(map[string]any)) *classTable {
	t.Helper()
	ctx := context.Background()
	data, err := os.ReadFile("../rules/srd521/testdata/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	var stats map[string]any
	if err := json.Unmarshal(data, &stats); err != nil {
		t.Fatal(err)
	}
	build := stats["srd521"].(map[string]any)
	build["hit_dice"] = level
	if edit != nil {
		edit(build)
	}
	stats["custom"] = map[string]any{"keep": 7}
	if data, err = json.Marshal(stats); err != nil {
		t.Fatal(err)
	}
	q := statedb.New(testPool)
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Class fixture", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	if err != nil {
		t.Fatal(err)
	}
	table := &classTable{t: t, campaign: dbutil.FromPgtype(c.ID), dice: &lifecycleIntegrationDice{}, queries: q}
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, table.campaign) })
	pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: "Ives", Stats: data, Hp: int32(hp), MaxHp: int32(hp), Level: int32(level), Experience: int32(xp), Status: "active", Abilities: []byte(`[]`)})
	if err != nil {
		t.Fatal(err)
	}
	table.actor = dbutil.FromPgtype(pc.ID)
	table.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Yard','room') RETURNING id`, table.campaign).Scan(&table.location))
	table.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, table.actor, table.location)
	return table
}

func (c *classTable) must(err error) {
	c.t.Helper()
	if err != nil {
		c.t.Fatal(err)
	}
}

func (c *classTable) exec(sql string, args ...any) {
	c.t.Helper()
	_, err := testPool.Exec(context.Background(), sql, args...)
	c.must(err)
}

func (c *classTable) item(name, kind, properties string, equipped bool) uuid.UUID {
	c.t.Helper()
	var id uuid.UUID
	c.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,equipped,quantity) VALUES($1,$2,$3,$4,'common',$5,$6,1) RETURNING id`, c.campaign, c.actor, name, kind, properties, equipped).Scan(&id))
	return id
}

// foe adds one known ordinary creature at a declared distance.
func (c *classTable) foe(distance int, cover string) uuid.UUID {
	c.t.Helper()
	var id uuid.UUID
	c.must(testPool.QueryRow(context.Background(), `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,'Training construct',60,true,$2,'{}') RETURNING id`, c.campaign, c.location).Scan(&id))
	c.space(id, distance, cover)
	c.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1::uuid,COALESCE(MAX(turn_number),0)+1,'Arrive','game_action','A construct waits.',$2::uuid[] FROM session_logs WHERE campaign_id=$1`, c.campaign, []uuid.UUID{id})
	return id
}

func (c *classTable) space(foe uuid.UUID, distance int, cover string) {
	c.t.Helper()
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target}',$2::jsonb) WHERE id=$1`, foe, fmt.Sprintf(`{"profile":"ordinary-spatial-fixture-v1","actor_id":"%s","distance_feet":%d,"line_of_sight":true,"cover":"%s"}`, c.actor, distance, cover))
}

func (c *classTable) engine() *engine.Engine {
	c.t.Helper()
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(c.dice))
	c.must(err)
	return e
}

func (c *classTable) prepare(intent game.ActionIntent) *game.ActionPreview {
	c.t.Helper()
	campaign, pc, err := game.ReadActionSnapshot(context.Background(), testPool, c.campaign, c.actor, testUserID, false)
	c.must(err)
	intent.ActorID = c.actor
	stored, err := game.PrepareStoredAction(context.Background(), testPool, campaign, pc, intent, false)
	c.must(err)
	return stored.Preview
}

func (c *classTable) request(intent game.ActionIntent, target uuid.UUID) engine.PreparedAction {
	c.t.Helper()
	preview := c.prepare(intent)
	if !preview.Available {
		c.t.Fatalf("unavailable: %s %s: %s", intent.Kind, intent.Skill, preview.Reason)
	}
	return engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent, TargetID: target}
}

// confirm rolls exactly the queued dice.
func (c *classTable) confirm(request engine.PreparedAction, dice ...int) *engine.TurnResult {
	c.t.Helper()
	c.dice.calls, c.dice.values = 0, slices.Clone(dice)
	result, err := c.engine().ConfirmAction(context.Background(), c.campaign, request)
	c.must(err)
	if c.dice.calls != len(dice) {
		c.t.Fatalf("%s rolled %d dice, queued %d: %s", request.Intent.Kind, c.dice.calls, len(dice), result.Narrative)
	}
	return result
}

// refused requires want and no change at all.
func (c *classTable) refused(request engine.PreparedAction, want error) {
	c.t.Helper()
	before := campaignSnapshot(c.t, c.campaign)
	if _, err := c.engine().ConfirmAction(context.Background(), c.campaign, request); !errors.Is(err, want) {
		c.t.Fatalf("%s: got %v, want %v", request.Intent.Kind, err, want)
	}
	if campaignSnapshot(c.t, c.campaign) != before {
		c.t.Fatalf("%s: a refusal changed state", request.Intent.Kind)
	}
}

// rollsBack injects a failure after each named write.
func (c *classTable) rollsBack(request engine.PreparedAction, dice []int, stages ...[2]string) {
	c.t.Helper()
	before := campaignSnapshot(c.t, c.campaign)
	for _, stage := range stages {
		c.dice.values = slices.Clone(dice)
		restore := rejectWrite(c.t, stage[0], stage[1])
		_, err := c.engine().ConfirmAction(context.Background(), c.campaign, request)
		restore()
		if err == nil || !strings.Contains(err.Error(), "injected stage failure") {
			c.t.Fatalf("%v: no injected failure: %v", stage, err)
		}
		if campaignSnapshot(c.t, c.campaign) != before {
			c.t.Fatalf("%v: partially committed", stage)
		}
	}
}

// sheet reads the character as a reload or reconnect does.
func (c *classTable) sheet() *srd521.CharacterSheet {
	c.t.Helper()
	handler := &handlers.CharacterHandlers{Queries: c.queries, Pool: testPool, Logger: log.New(io.Discard)}
	r := chi.NewRouter()
	r.Use(auth.NewNoOpMiddleware(testUserID).Authenticate)
	r.Get("/campaigns/{id}/character", handler.GetCharacter)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/campaigns/"+c.campaign.String()+"/character", nil))
	var response api.CharacterResponse
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &response) != nil || response.Sheet == nil {
		c.t.Fatalf("sheet: %d %s", w.Code, w.Body)
	}
	return response.Sheet
}

func checkReceipt(t *testing.T, result *engine.TurnResult) srd521.CheckReceipt {
	t.Helper()
	var payload struct {
		Receipt srd521.CheckReceipt `json:"receipt"`
	}
	if len(result.AppliedToolCalls) != 1 || json.Unmarshal(result.AppliedToolCalls[0].Result, &payload) != nil {
		t.Fatalf("receipt: %+v", result)
	}
	return payload.Receipt
}

const jackFeature = "srd-5.2.1:content/bard/jack-of-all-trades"

func jackBonus(receipt srd521.CheckReceipt) int {
	bonus := 0
	for _, term := range receipt.Modifier.Derivation {
		if term.SourceID == jackFeature {
			bonus += term.Value
		}
	}
	return bonus
}

func athletics() game.ActionIntent {
	return game.ActionIntent{Kind: srd521.AbilityCheck, Skill: "athletics"}
}

func TestIntegrationJackOfAllTradesCheckConfirmation(t *testing.T) {
	// Proficiency Bonus +3 adds 1 and +4 adds 2 to a Strength 10 Athletics check.
	for level, want := range map[int]struct{ hp, xp, bonus int }{5: {38, 6500, 1}, 9: {66, 48000, 2}} {
		c := newClassTable(t, "bard5_jack_of_all_trades.json", level, want.hp, want.xp, nil)
		before := campaignSnapshot(t, c.campaign)
		preview := c.prepare(athletics())
		if !preview.Available || preview.Modifier == nil || preview.Modifier.Value != want.bonus || !slices.Contains(preview.SourceIDs, jackFeature) || campaignSnapshot(t, c.campaign) != before {
			t.Fatalf("level %d preview: %+v", level, preview)
		}
		request := c.request(athletics(), uuid.Nil)
		c.rollsBack(request, []int{11}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"}, [2]string{"campaigns", "UPDATE"})
		result := c.confirm(request, 11)
		receipt := checkReceipt(t, result)
		if receipt.Total != 12+want.bonus || receipt.Dice[0].Value != 12 || jackBonus(receipt) != want.bonus || !slices.Contains(receipt.SourceIDs, jackFeature) {
			t.Fatalf("level %d receipt: %+v", level, receipt)
		}
		// A retry or a reconnect returns the saved receipt without a die.
		saved := campaignSnapshot(t, c.campaign)
		replay := c.confirm(request)
		if checkReceipt(t, replay).Total != receipt.Total || replay.TurnNumber != result.TurnNumber || campaignSnapshot(t, c.campaign) != saved {
			t.Fatalf("level %d replay: %+v", level, replay)
		}
		conflict := request
		conflict.Intent.Skill = "stealth"
		conflict.Intent.Ability = "dexterity"
		c.refused(conflict, engine.ErrActionIDConflict)
		stale := request
		stale.ActionID = uuid.New()
		c.refused(stale, engine.ErrActionRefresh)
		foreign := c.request(athletics(), uuid.Nil)
		foreign.Intent.ActorID = uuid.New()
		c.refused(foreign, engine.ErrActionRefresh)
		if sheet := c.sheet(); sheet.PassivePerception.Value.Value != 11+want.bonus || sheet.Skills["athletics"].Value != want.bonus {
			t.Fatalf("level %d sheet: %+v", level, sheet.PassivePerception)
		}
	}
}

func TestIntegrationJackOfAllTradesRejectsOtherRolls(t *testing.T) {
	c := newClassTable(t, "bard5_jack_of_all_trades.json", 5, 38, 6500, nil)
	// A proficient check, a save and a check without a skill roll without it.
	for name, tc := range map[string]struct {
		intent game.ActionIntent
		target uuid.UUID
		total  int
	}{
		"proficient skill":  {game.ActionIntent{Kind: srd521.AbilityCheck, Skill: "persuasion"}, uuid.Nil, 10 + 3 + 3},
		"Expertise skill":   {game.ActionIntent{Kind: srd521.AbilityCheck, Skill: "performance"}, uuid.Nil, 10 + 3 + 6},
		"saving throw":      {game.ActionIntent{Kind: srd521.SavingThrow, Ability: "strength"}, c.actor, 10},
		"check, no skill":   {game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "dexterity"}, uuid.Nil, 10 + 2},
		"proficient save":   {game.ActionIntent{Kind: srd521.SavingThrow, Ability: "charisma"}, c.actor, 10 + 3 + 3},
		"unproficient save": {game.ActionIntent{Kind: srd521.SavingThrow, Ability: "wisdom"}, c.actor, 10 + 1},
	} {
		receipt := checkReceipt(t, c.confirm(c.request(tc.intent, tc.target), 9))
		if receipt.Total != tc.total || jackBonus(receipt) != 0 || slices.Contains(receipt.SourceIDs, jackFeature) {
			t.Fatalf("%s: %+v", name, receipt)
		}
	}
	// The fixture has no attack, encounter or Fighter advancement.
	sword := c.item("Longsword", "weapon", `{"srd521_id":"longsword"}`, true)
	c.foe(5, "none")
	for name, intent := range map[string]game.ActionIntent{
		"attack":    {Kind: srd521.MartialAttack, EntryID: sword.String()},
		"encounter": {Kind: combat.EncounterStart, EntryID: sword.String()},
		"no weapon": {Kind: combat.EncounterStart},
		"spell":     {Kind: srd521.SpellCast, EntryID: "cure-wounds", SlotLevel: 1},
		"rest":      {Kind: srd521.LongRest},
		"equipment": {Kind: srd521.EquipmentEquip, EntryID: sword.String()},
	} {
		if preview := c.prepare(intent); preview.Available {
			t.Fatalf("%s offered: %+v", name, preview)
		}
	}
	// A level 1 Bard has not gained the feature, and cannot advance as a Fighter.
	first := newClassTable(t, "bard5_jack_of_all_trades.json", 1, 10, 300, func(b map[string]any) { b["expertise"] = []string{} })
	receipt := checkReceipt(t, first.confirm(first.request(athletics(), uuid.Nil), 9))
	if receipt.Total != 10 || jackBonus(receipt) != 0 {
		t.Fatalf("level 1: %+v", receipt)
	}
	if preview := first.prepare(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}); preview.Available {
		t.Fatalf("Bard offered Fighter advancement: %+v", preview)
	}
}

func TestIntegrationJackOfAllTradesConcurrentConfirmationsCommitOnce(t *testing.T) {
	c := newClassTable(t, "bard5_jack_of_all_trades.json", 5, 38, 6500, nil)
	first := c.request(athletics(), uuid.Nil)
	second := first
	second.ActionID = uuid.New()
	engines := []*engine.Engine{c.engine(), c.engine()}
	c.dice.values = []int{4, 4}
	errs := make([]error, 2)
	var wait sync.WaitGroup
	for i, request := range []engine.PreparedAction{first, second} {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, errs[i] = engines[i].ConfirmAction(context.Background(), c.campaign, request)
		}()
	}
	wait.Wait()
	committed := 0
	for _, err := range errs {
		if err == nil {
			committed++
		}
	}
	var attempts int
	c.must(testPool.QueryRow(context.Background(), `SELECT count(*) FROM turn_attempts WHERE campaign_id=$1`, c.campaign).Scan(&attempts))
	if committed != 1 || attempts != 1 || c.dice.calls != 1 {
		t.Fatalf("committed=%d attempts=%d dice=%d errors=%v", committed, attempts, c.dice.calls, errs)
	}
}

// actorSpeedAndMovement reads the saved encounter's player.
func (c *classTable) actorSpeedAndMovement() (speed, movement, distance int) {
	c.t.Helper()
	encounter, err := game.ReadEncounter(context.Background(), testPool, c.campaign)
	c.must(err)
	for _, actor := range encounter.Actors {
		if actor.Player {
			speed = actor.Speed
		}
	}
	return speed, encounter.Budget.Movement, *encounter.Space.DistanceFeet
}

func TestIntegrationFastMovementFollowsHeavyArmor(t *testing.T) {
	c := newClassTable(t, "barbarian5_fast_movement.json", 5, 50, 6500, func(b map[string]any) { b["armor"] = "chain-mail" })
	armor := c.item("Chain Mail", "armor", `{"srd521_id":"chain-mail"}`, true)
	c.foe(20, "none")
	if sheet := c.sheet(); sheet.Speed == nil || sheet.Speed.Value != 30 || len(sheet.ArmorPenalties) != 2 || sheet.Defenses["armor-class"].Value != 16 {
		t.Fatalf("armored sheet: %+v", sheet.Speed)
	}
	// Untrained Heavy armor gives Strength and Dexterity tests Disadvantage.
	for name, tc := range map[string]struct {
		intent game.ActionIntent
		roll   string
	}{
		"Athletics":      {athletics(), "this roll"},
		"Dexterity save": {game.ActionIntent{Kind: srd521.SavingThrow, Ability: "dexterity"}, "this roll"},
		"Initiative":     {game.ActionIntent{Kind: combat.EncounterStart}, "your Initiative roll"},
	} {
		note := "Disadvantage on " + tc.roll + " (no training with Chain Mail): roll two d20s and keep the lower."
		if preview := c.prepare(tc.intent); !preview.Available || !slices.Contains(preview.Options, note) {
			t.Fatalf("%s: %+v", name, preview)
		}
	}
	if preview := c.prepare(game.ActionIntent{Kind: srd521.AbilityCheck, Skill: "perception"}); !preview.Available || strings.Contains(strings.Join(preview.Options, " "), "Disadvantage") {
		t.Fatalf("Wisdom check: %+v", preview)
	}

	// Taking the chain mail off recomputes Speed on the shared equipment path.
	remove := game.ActionIntent{Kind: srd521.EquipmentRemove, EntryID: armor.String()}
	before := campaignSnapshot(t, c.campaign)
	preview := c.prepare(remove)
	if !preview.Available || !slices.Contains(preview.Options, "Speed 30 to 40 feet.") || campaignSnapshot(t, c.campaign) != before {
		t.Fatalf("doffing preview: %+v", preview)
	}
	request := c.request(remove, uuid.Nil)
	c.rollsBack(request, nil, [2]string{"items", "UPDATE"}, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	if sheet := c.sheet(); sheet.Speed.Value != 30 {
		t.Fatalf("rolled back Speed: %+v", sheet.Speed)
	}
	result := c.confirm(request)
	if !strings.Contains(result.Narrative, "Speed 30 to 40 feet.") || !strings.Contains(string(result.AppliedToolCalls[0].Result), `"speed_before":30,"speed_after":40`) {
		t.Fatalf("doffing: %+v %s", result, result.AppliedToolCalls[0].Result)
	}
	// Replay and reload keep one bonus; nothing about Speed is stored.
	saved := campaignSnapshot(t, c.campaign)
	if replay := c.confirm(request); replay.Narrative != result.Narrative || campaignSnapshot(t, c.campaign) != saved {
		t.Fatal("replay changed state")
	}
	sheet := c.sheet()
	if sheet.Speed.Value != 40 || len(sheet.Speed.Derivation) != 2 || len(sheet.ArmorPenalties) != 0 || sheet.Defenses["armor-class"].Value != 14 {
		t.Fatalf("unarmored sheet: %+v", sheet.Speed)
	}
	var stored int
	c.must(testPool.QueryRow(context.Background(), `SELECT count(*) FROM player_characters WHERE id=$1 AND (stats::text LIKE '%speed%' OR stats::text LIKE '%passive_perception%') AND stats->'custom'->>'keep'='7'`, c.actor).Scan(&stored))
	if stored != 0 {
		t.Fatal("a derived value was stored")
	}
	// It can't be put back on.
	if preview := c.prepare(game.ActionIntent{Kind: srd521.EquipmentEquip, EntryID: armor.String()}); preview.Available || !strings.Contains(preview.Reason, "no Heavy armor training") {
		t.Fatalf("donning: %+v", preview)
	}
}

func TestIntegrationFastMovementInAnEncounter(t *testing.T) {
	for level, want := range map[int]struct{ hp, xp, speed int }{5: {50, 6500, 40}, 4: {41, 2700, 30}} {
		t.Run(fmt.Sprintf("level %d", level), func(t *testing.T) {
			c := newClassTable(t, "barbarian5_fast_movement.json", level, want.hp, want.xp, nil)
			foe := c.foe(60, "none")
			start := c.prepare(game.ActionIntent{Kind: combat.EncounterStart})
			if !start.Available || !slices.Contains(start.Options, fmt.Sprintf("Your walking Speed is %d feet; it is your movement each turn.", want.speed)) {
				t.Fatalf("start preview: %+v", start)
			}
			// The Barbarian wins Initiative: 15 + 2 against 1.
			c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, foe), 14, 0)
			if speed, movement, _ := c.actorSpeedAndMovement(); speed != want.speed || movement != want.speed {
				t.Fatalf("start: speed %d movement %d", speed, movement)
			}
			c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterApproach}, uuid.Nil))
			if speed, movement, distance := c.actorSpeedAndMovement(); speed != want.speed || movement != want.speed-5 || distance != 55 {
				t.Fatalf("step: speed %d movement %d distance %d", speed, movement, distance)
			}
			dash := c.prepare(game.ActionIntent{Kind: combat.EncounterDash})
			if !slices.Equal(dash.Options, []string{fmt.Sprintf("Dash adds %d feet of movement this turn.", want.speed)}) {
				t.Fatalf("Dash preview: %v", dash.Options)
			}
			c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterDash}, uuid.Nil))
			if _, movement, _ := c.actorSpeedAndMovement(); movement != 2*want.speed-5 {
				t.Fatalf("Dash movement %d", movement)
			}
			// Speed buys no step through blocked geometry.
			c.space(foe, 55, "total")
			blocked := c.prepare(game.ActionIntent{Kind: combat.EncounterApproach})
			c.refused(engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: blocked.ExpectedRevision, Intent: blocked.Intent}, engine.ErrActionRefresh)
			c.space(foe, 55, "none")
			// The next turn starts with the same Speed, not a stacked one. The
			// construct is beyond its reach and passes its turn.
			c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil))
			if speed, movement, _ := c.actorSpeedAndMovement(); speed != want.speed || movement != want.speed {
				t.Fatalf("next turn: speed %d movement %d", speed, movement)
			}
			// Weapon attacks stay unavailable to the fixture.
			sword := c.item("Longsword", "weapon", `{"srd521_id":"longsword"}`, true)
			if preview := c.prepare(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: sword.String()}); preview.Available {
				t.Fatalf("attack offered: %+v", preview)
			}
		})
	}
}

// Passive Perception is read from committed state: a reload gives the same
// score and terms, and a rolled-back or saved level change stores none.
func TestIntegrationPassivePerceptionAcrossReloadAndLevelChange(t *testing.T) {
	c := newClassTable(t, "fighter1.json", 1, 12, 300, nil)
	first := c.sheet().PassivePerception
	if first.Value.Value != 13 || len(first.Derivation) != 3 || !reflect.DeepEqual(c.sheet().PassivePerception, first) {
		t.Fatalf("sheet: %+v", first)
	}
	request := c.request(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}, uuid.Nil)
	c.rollsBack(request, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	if got := c.sheet().PassivePerception; !reflect.DeepEqual(got, first) {
		t.Fatalf("after rollback: %+v", got)
	}
	c.confirm(request)
	// Level 2 keeps the +2 Proficiency Bonus, so the score stays.
	if sheet := c.sheet(); sheet.Scope != "fighter-2-chain-mail-defense-fixture" || !reflect.DeepEqual(sheet.PassivePerception, first) {
		t.Fatalf("after level 2: %+v", sheet.PassivePerception)
	}
	// A changed committed input changes the next read; the old score isn't kept.
	c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,wisdom}','8') WHERE id=$1`, c.actor)
	if got := c.sheet().PassivePerception.Value.Value; got != 11 {
		t.Fatalf("after a Wisdom change: %d", got)
	}
	var stored int
	c.must(testPool.QueryRow(context.Background(), `SELECT count(*) FROM player_characters WHERE id=$1 AND stats::text LIKE '%passive%'`, c.actor).Scan(&stored))
	if stored != 0 {
		t.Fatal("the score was stored")
	}
}
