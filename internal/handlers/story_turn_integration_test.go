//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/server"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/charmbracelet/log"
	"github.com/google/uuid"
)

// storyteller plays the model: it gives the scripted replies in order and
// remembers what it was shown.
type storyteller struct {
	replies []llm.Response
	systems []string
	offered [][]string
	// heard is what each request said after the system message, tool answers
	// included.
	heard []string
	fail  bool
}

func (s *storyteller) Complete(_ context.Context, messages []llm.Message, available []llm.Tool) (*llm.Response, error) {
	if s.fail {
		return nil, errors.New("the storyteller is away")
	}
	s.systems = append(s.systems, messages[0].Content)
	names := make([]string, 0, len(available))
	for _, tool := range available {
		names = append(names, tool.Name)
	}
	s.offered = append(s.offered, names)
	var heard strings.Builder
	for _, message := range messages[1:] {
		heard.WriteString(message.Content + "\n")
	}
	s.heard = append(s.heard, heard.String())
	if len(s.replies) == 0 {
		return &llm.Response{Content: "The wind turns.\n\nChoices:\n1. Wait.\n2. Look.\n3. Listen."}, nil
	}
	reply := s.replies[0]
	s.replies = s.replies[1:]
	return &reply, nil
}

func (s *storyteller) Stream(ctx context.Context, messages []llm.Message, available []llm.Tool) (<-chan llm.StreamChunk, error) {
	return streamReceiptResponse(s.Complete(ctx, messages, available))
}

func tells(text string, calls ...llm.ToolCall) llm.Response {
	return llm.Response{Content: text, ToolCalls: calls}
}

var storyCalls int

func uses(tool string, args map[string]any) llm.ToolCall {
	storyCalls++
	return llm.ToolCall{ID: fmt.Sprintf("story-%d", storyCalls), Name: tool, Arguments: args}
}

type storyFixture struct {
	*fallFixture
	model *storyteller
}

func newStoryFixture(t *testing.T) *storyFixture {
	return &storyFixture{fallFixture: newZeroFixture(t), model: &storyteller{}}
}

func (f *storyFixture) storyEngine() *engine.Engine {
	f.t.Helper()
	e, err := engine.New(testPool, f.model, config.LLMConfig{}, engine.WithActionDice(f.faces))
	f.must(err)
	return e
}

func (f *storyFixture) say(input string, replies ...llm.Response) *engine.TurnResult {
	f.t.Helper()
	f.model.replies, f.model.systems, f.model.offered, f.model.heard = replies, nil, nil, nil
	result, err := f.storyEngine().ProcessTurn(f.t.Context(), f.campaign, input)
	f.must(err)
	return result
}

func (f *storyFixture) roll(kind, ability, skill string, faces ...int) *engine.TurnResult {
	f.t.Helper()
	c, pc, err := game.ReadActionSnapshot(f.t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	a, err := game.PrepareStoredAction(f.t.Context(), testPool, c, pc, game.ActionIntent{ActorID: f.actor, Kind: kind, Ability: ability, Skill: skill}, false)
	f.must(err)
	if !a.Preview.Available {
		f.t.Fatalf("%s %s%s: %s", kind, ability, skill, a.Preview.Reason)
	}
	f.faces.faces, f.faces.calls = faces, 0
	request := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: a.Preview.ExpectedRevision, Intent: a.Preview.Intent}
	if kind == srd521.SavingThrow {
		request.TargetID = f.actor
	}
	result, err := f.storyEngine().ConfirmAction(f.t.Context(), f.campaign, request)
	f.must(err)
	return result
}

func (f *storyFixture) asked() *game.AskedCheck {
	f.t.Helper()
	asked, err := game.ReadAskedCheck(f.t.Context(), testPool, f.campaign)
	f.must(err)
	return asked
}

// shown is the check the character route gives a client.
func (f *storyFixture) shown(t *testing.T) *api.AskedCheck {
	t.Helper()
	character, body := f.response(t)
	if _, asked, ok := strings.Cut(body, `"asked_check":{`); ok && strings.Contains(asked, `"dc"`) {
		t.Fatal("the client was told the DC")
	}
	return character.AskedCheck
}

// response is the character route's answer to the campaign's owner.
func (f *storyFixture) response(t *testing.T) (api.CharacterResponse, string) {
	t.Helper()
	cfg := config.Config{}
	cfg.Server.JWTSecret = "story-turn-fixture"
	router := server.NewRouterWithProvider(log.New(io.Discard), f.storyEngine(), statedb.New(testPool), nil, testPool, testUserID, cfg, nil)
	token, err := auth.GenerateToken(testUserID, cfg.Server.JWTSecret, time.Hour)
	f.must(err)
	r := httptest.NewRequest("GET", "/api/v1/campaigns/"+f.campaign.String()+"/character", nil)
	r.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, r)
	var character api.CharacterResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &character); err != nil || rec.Code != 200 {
		t.Fatalf("character: %d %s", rec.Code, rec.Body.String())
	}
	return character, rec.Body.String()
}

func (f *storyFixture) place(query string, id uuid.UUID) (location uuid.UUID) {
	f.t.Helper()
	f.must(testPool.QueryRow(f.t.Context(), query, id).Scan(&location))
	return location
}

func applied(result *engine.TurnResult) (names []string) {
	for _, call := range result.AppliedToolCalls {
		names = append(names, call.Tool)
	}
	return names
}

// A story turn asks for a check, the player rolls it on the sheet, and the
// next turn opens knowing the outcome.
func TestIntegrationStoryTurnAsksForACheck(t *testing.T) {
	f := newStoryFixture(t)
	stealth := uses(tools.RequestCheckToolName, map[string]any{"kind": "ability-check", "skill": "stealth", "dc": 14, "reason": "Slip past the foe unseen"})
	turn := f.say("I sneak around the practice foe.", tells("You drop low and edge along the wall.", stealth))
	if turn.TurnNumber != 2 || turn.Narrative != "You drop low and edge along the wall." || !slices.Equal(applied(turn), []string{tools.RequestCheckToolName}) || len(turn.Choices) != 0 {
		t.Fatalf("asking turn: %+v", turn)
	}
	system := f.model.systems[0]
	for _, want := range []string{"a separate rules engine", "- Class: Fighter", "- Passive Perception: ", "- HP: 12/12", "Practice foe"} {
		if !strings.Contains(strings.ToLower(system), strings.ToLower(want)) {
			t.Errorf("the storyteller wasn't told %q", want)
		}
	}
	if strings.Contains(system, "Rules Mode") || strings.Contains(system, "Asked Check\n") {
		t.Error("an SRD storyteller got the legacy rules mode or a check nobody asked for")
	}
	if offered := f.model.offered[0]; !slices.Contains(offered, tools.RequestCheckToolName) || slices.Contains(offered, "update_player_hp") || slices.Contains(offered, "roll_dice") || slices.Contains(offered, "initiate_combat") {
		t.Errorf("offered tools: %v", offered)
	}
	if a := f.asked(); a == nil || a.Rolled || a.Label() != "Dexterity (Stealth) check" || a.DC != 14 || a.ActorID != f.actor {
		t.Fatalf("asked check: %+v", a)
	}

	// The player's client learns what to roll, and never the DC.
	if shown := f.shown(t); shown == nil || shown.Status != api.AskedCheckWaiting || shown.Label != "Dexterity (Stealth) check" || shown.Reason != "Slip past the foe unseen" || shown.Total != nil {
		t.Fatalf("shown: %+v", shown)
	}

	// The TUI prepares the same roll.
	ready := func(want string) {
		t.Helper()
		p, err := f.storyEngine().PreviewAskedCheck(t.Context(), f.campaign)
		f.must(err)
		if want == "" && (!p.Available || p.Intent.ActorID != f.actor || p.Intent.Skill != "stealth") || want != "" && (p.Available || !strings.Contains(p.Reason, want)) {
			t.Fatalf("prepared roll: %+v", p)
		}
	}
	ready("")

	// Another roll doesn't answer it. The asked one does, and the first counts.
	if other := f.roll(srd521.AbilityCheck, "", "athletics", 20); strings.Contains(other.Narrative, "the story asked for") || f.asked().Rolled {
		t.Fatalf("an Athletics roll answered the Stealth check: %s", other.Narrative)
	}
	// The Fighter's Chain Mail gives it Disadvantage: the lower die counts.
	rolled := f.roll(srd521.AbilityCheck, "", "stealth", 18, 19)
	if !strings.Contains(rolled.Narrative, "This is the roll the story asked for") || strings.Contains(rolled.Narrative, "14") {
		t.Fatalf("roll narrative: %s", rolled.Narrative)
	}
	a := f.asked()
	if a == nil || !a.Rolled || !a.Success || a.Total < 14 {
		t.Fatalf("answered check: %+v", a)
	}
	if shown := f.shown(t); shown == nil || shown.Status != api.AskedCheckSuccess || shown.Total == nil || *shown.Total != a.Total {
		t.Fatalf("shown after the roll: %+v", shown)
	}
	if again := f.roll(srd521.AbilityCheck, "", "stealth", 1, 1); strings.Contains(again.Narrative, "the story asked for") || !f.asked().Success {
		t.Fatalf("a second roll replaced the first: %+v", f.asked())
	}

	ready("You already rolled the Dexterity (Stealth) check")

	next := f.say("I go on.", tells("The practice foe never turns its head."))
	if system := f.model.systems[0]; !strings.Contains(system, "You asked for a Dexterity (Stealth) check, DC 14: Slip past the foe unseen") || !strings.Contains(system, fmt.Sprintf("The player rolled %d: success.", a.Total)) {
		t.Fatalf("the storyteller wasn't told the outcome: %s", system)
	}
	if !slices.Contains(applied(next), "asked_check") || f.asked() != nil {
		t.Fatalf("the check stayed open: %v", applied(next))
	}
	if shown := f.shown(t); shown != nil {
		t.Fatalf("a settled check is still shown: %+v", shown)
	}
	ready("isn't waiting for a roll")
	record := next.AppliedToolCalls[slices.Index(applied(next), "asked_check")].Result
	if strings.Contains(string(record), "dc") || !strings.Contains(string(record), `"success":true`) {
		t.Fatalf("asked check record: %s", record)
	}
	f.say("I look back.", tells("Nothing follows."))
	if strings.Contains(f.model.systems[0], "## Asked Check") {
		t.Fatal("a settled check was told again")
	}
	// The character itself never changed.
	var hp, xp int
	f.must(testPool.QueryRow(t.Context(), `SELECT hp,experience FROM player_characters WHERE id=$1`, f.actor).Scan(&hp, &xp))
	if hp != 12 || xp != 0 {
		t.Fatalf("hp=%d xp=%d", hp, xp)
	}
}

// Not rolling is an answer too: the player does something else.
func TestIntegrationStoryTurnLeavesACheckUnrolled(t *testing.T) {
	f := newStoryFixture(t)
	f.say("I listen at the door.", tells("You lean close.", uses(tools.RequestCheckToolName, map[string]any{"kind": "saving-throw", "ability": "wisdom", "dc": 12, "reason": "Resist the humming"})))
	if a := f.asked(); a == nil || a.Label() != "Wisdom saving throw" {
		t.Fatalf("asked: %+v", a)
	}
	next := f.say("Never mind, I leave.", tells("You step away."))
	if !strings.Contains(f.model.systems[0], "The player has not rolled it.") {
		t.Fatalf("system: %s", f.model.systems[0])
	}
	var record struct {
		Rolled bool  `json:"rolled"`
		Total  *int  `json:"total"`
		Passed *bool `json:"success"`
	}
	f.must(json.Unmarshal(next.AppliedToolCalls[0].Result, &record))
	if record.Rolled || record.Total != nil || record.Passed != nil || f.asked() != nil {
		t.Fatalf("unrolled record: %s", next.AppliedToolCalls[0].Result)
	}
}

// Tools that would change the character, a fight or the server's own rules
// records are refused, whatever the model asks for.
func TestIntegrationStoryTurnLeavesTheSheetAlone(t *testing.T) {
	f := newStoryFixture(t)
	forbidden := []llm.ToolCall{
		uses("update_player_hp", map[string]any{"player_character_id": f.actor.String(), "hp": 1}),
		uses("add_experience", map[string]any{"amount": 500}),
		uses("update_npc", map[string]any{"npc_id": f.target.String(), "alive": false}),
		uses("update_npc", map[string]any{"npc_id": f.target.String(), "properties": map[string]any{"srd521_target": map[string]any{"distance_feet": 5}}}),
	}
	for _, call := range forbidden {
		// The processor asks once for a corrected call; the model insists.
		f.say("I wait.", tells("The foe stands still.", call), tells("", call), tells("The foe stands still."))
	}
	var hp, xp int
	var alive bool
	var properties string
	f.must(testPool.QueryRow(t.Context(), `SELECT p.hp,p.experience,n.alive,n.properties::text FROM player_characters p, npcs n WHERE p.id=$1 AND n.id=$2`, f.actor, f.target).Scan(&hp, &xp, &alive, &properties))
	if hp != 12 || xp != 0 || !alive || !strings.Contains(properties, `"distance_feet": 15`) {
		t.Fatalf("the story changed the rules state: hp=%d xp=%d alive=%v %s", hp, xp, alive, properties)
	}
}

// A move in the story brings the owner's other character and a summoned
// creature, passes the travel time and makes the place known.
func TestIntegrationStoryTurnMovesTheParty(t *testing.T) {
	f := newStoryFixture(t)
	ctx := t.Context()
	court := f.place(`SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor)
	var garden, friend, familiar uuid.UUID
	f.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name)VALUES($1,'Garden')RETURNING id`, f.campaign).Scan(&garden))
	_, err := testPool.Exec(ctx, `INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,description,bidirectional,travel_time)VALUES($1,$2,$3,'A gate',true,'10 minutes')`, f.campaign, court, garden)
	f.must(err)
	f.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id,created_at)
 SELECT campaign_id,user_id,'Tam',stats,hp,max_hp,level,status,abilities,current_location_id,created_at-interval '1 day' FROM player_characters WHERE id=$1 RETURNING id`, f.actor).Scan(&friend))
	f.must(testPool.QueryRow(ctx, `INSERT INTO npcs(campaign_id,name,hp,location_id,properties)VALUES($1,'Owl',1,$2,jsonb_build_object($3::text,jsonb_build_object('caster_id',$4::uuid)))RETURNING id`, f.campaign, court, srd521.SummonKey, friend).Scan(&familiar))
	_, err = testPool.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_mage_hand}','{"cast":"old"}') WHERE id=$1`, f.actor)
	f.must(err)
	before, err := game.ReadSpellClock(ctx, testPool, f.campaign)
	f.must(err)

	turn := f.say("We go through to the garden.", tells("You pass the gate into the Garden, Tam behind you. Old Bramwell looks up from the roses.",
		uses("move_player", map[string]any{"location_id": garden.String()}),
		uses("create_npc", map[string]any{"name": "Bramwell Oake", "description": "A gardener.", "personality": "Patient."})))
	if !slices.Contains(applied(turn), "move_player") {
		t.Fatalf("applied: %v", applied(turn))
	}
	for name, at := range map[string]uuid.UUID{
		"Mira": f.place(`SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor),
		"Tam":  f.place(`SELECT current_location_id FROM player_characters WHERE id=$1`, friend),
		"Owl":  f.place(`SELECT location_id FROM npcs WHERE id=$1`, familiar),
	} {
		if at != garden {
			t.Errorf("%s stayed behind", name)
		}
	}
	if f.place(`SELECT location_id FROM npcs WHERE id=$1`, f.target) != court {
		t.Error("the practice foe came along")
	}
	after, err := game.ReadSpellClock(ctx, testPool, f.campaign)
	f.must(err)
	if after-before != 600 {
		t.Errorf("ten minutes on foot took %d seconds", after-before)
	}
	var hand, visited, known, seen bool
	f.must(testPool.QueryRow(ctx, `SELECT p.stats?'srd521_mage_hand',p.stats->'srd521_travel_visits'?$2,l.player_visited,l.player_known FROM player_characters p,locations l WHERE p.id=$1 AND l.id=$2::uuid`, f.actor, garden.String()).Scan(&hand, &visited, &seen, &known))
	if hand || !visited || !seen || !known {
		t.Errorf("hand=%v visited=%v seen=%v known=%v", hand, visited, seen, known)
	}
	// The gardener the story named can be met on the sheet; nobody unnamed can.
	var met []uuid.UUID
	f.must(testPool.QueryRow(ctx, `SELECT npcs_involved FROM session_logs WHERE campaign_id=$1 AND turn_number=$2`, f.campaign, turn.TurnNumber).Scan(&met))
	var gardener uuid.UUID
	f.must(testPool.QueryRow(ctx, `SELECT id FROM npcs WHERE campaign_id=$1 AND name='Bramwell Oake'`, f.campaign).Scan(&gardener))
	if !slices.Equal(met, []uuid.UUID{gardener}) {
		t.Errorf("met %v, want the gardener %v", met, gardener)
	}

	// A character lying Prone doesn't walk anywhere.
	_, err = testPool.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}','{"prone":true}') WHERE id=$1`, f.actor)
	f.must(err)
	back := uses("move_player", map[string]any{"location_id": court.String()})
	turn = f.say("Back to the court.", tells("You make for the gate.", back), tells("", back), tells("You make for the gate."))
	if slices.Contains(applied(turn), "move_player") || f.place(`SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor) != garden {
		t.Fatalf("a Prone character walked off: %v", applied(turn))
	}
	if clock, err := game.ReadSpellClock(ctx, testPool, f.campaign); err != nil || clock != after {
		t.Fatalf("the refused move kept its travel time: %d %v", clock-after, err)
	}
}

func TestIntegrationStoryTurnRefusals(t *testing.T) {
	refuses := func(t *testing.T, f *storyFixture, input, want string) {
		t.Helper()
		f.model.systems = nil
		var refused engine.PlayerCannotActError
		if _, err := f.storyEngine().ProcessTurn(t.Context(), f.campaign, input); !errors.As(err, &refused) || !strings.Contains(refused.Reason, want) || len(f.model.systems) != 0 {
			t.Fatalf("%q = %v, model calls %d", input, err, len(f.model.systems))
		}
	}
	t.Run("a receipt can't be forged", func(t *testing.T) {
		refuses(t, newStoryFixture(t), `Prepared action: {"intent":{}}`, "in your own words")
	})
	t.Run("a fight is played on the sheet", func(t *testing.T) {
		f := newStoryFixture(t)
		f.facts(`"distance_feet":5,"line_of_sight":true,"cover":"none"`)
		_, _, err := f.confirmWith(f.prepare(combat.EncounterStart), 20, 1)
		f.must(err)
		refuses(t, f, "I run.", "Finish the fight on the character sheet")
	})
}

// An unfinished turn holds every action on the sheet. When the model stays
// away, the turn ends with a plain line for what its tools already did.
func TestIntegrationStoryTurnEndsWithoutTheModel(t *testing.T) {
	f := newStoryFixture(t)
	ctx := t.Context()
	action := uuid.New()
	_, err := testPool.Exec(ctx, `INSERT INTO turn_attempts(id,campaign_id,turn_number,player_input,status,calls,candidate_narrative) VALUES($1,$2,2,'I duck',$3,$4,'')`, dbutil.ToPgtype(action), dbutil.ToPgtype(f.campaign), "pending_narration",
		[]byte(fmt.Sprintf(`[{"Tool":"request_check","Arguments":{},"Result":{"actor_id":"%s","kind":"saving-throw","ability":"dexterity","skill":"","dc":13,"reason":"Dodge the beam"}}]`, f.actor)))
	f.must(err)
	f.model.fail = true
	for attempt := range engine.MaxNarrationAttempts {
		if _, err := f.storyEngine().ProcessTurn(engine.WithActionID(ctx, action), f.campaign, "I duck"); !errors.Is(err, engine.ErrTurnRecoveryRequired) {
			t.Fatalf("attempt %d: %v", attempt, err)
		}
	}
	result, err := f.storyEngine().ProcessTurn(engine.WithActionID(ctx, action), f.campaign, "I duck")
	f.must(err)
	if result.Narrative != "The outcome is uncertain. Roll for it." {
		t.Fatalf("narrative: %q", result.Narrative)
	}
	if a := f.asked(); a == nil || a.Label() != "Dexterity saving throw" {
		t.Fatalf("asked: %+v", a)
	}
	f.roll(srd521.SavingThrow, "dexterity", "", 2)
	if a := f.asked(); !a.Rolled || a.Success {
		t.Fatalf("answered: %+v", a)
	}
}
