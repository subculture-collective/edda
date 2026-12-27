package tui

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type rollMock struct {
	tacticalMock
	waiting bool
	actor   uuid.UUID
}

func (m *rollMock) PreviewAskedCheck(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	if !m.waiting {
		return &game.ActionPreview{Reason: "The story isn't waiting for a roll."}, nil
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "beam", Modifier: &srd521.Value{Value: 3},
		Intent: game.ActionIntent{ActorID: m.actor, Kind: srd521.SavingThrow, Ability: "dexterity"}}, nil
}

func TestTUIRollsTheAskedCheck(t *testing.T) {
	m := &rollMock{actor: uuid.New()}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	update := func(msg tea.Msg) tea.Cmd {
		model, cmd := a.Update(msg)
		a = model.(App)
		return cmd
	}
	update(tea.WindowSizeMsg{Width: 200, Height: 60})
	send := func(input string) {
		t.Helper()
		if cmd := update(narrative.SubmitMsg{Input: input}); cmd != nil {
			update(cmd())
		}
	}
	shows := func(want string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), want) {
			t.Fatalf("missing %q:\n%s", want, a.narrativeView().View())
		}
	}

	send("/confirm-roll")
	shows("When the story asks for a check, use /roll")
	send("/roll")
	shows("isn't waiting for a roll")

	// The request appears once the narration that leads to it is complete.
	m.waiting = true
	update(turnProcessedMsg{result: &engine.TurnResult{Narrative: "The beam cracks.", AppliedToolCalls: []engine.AppliedToolCall{
		{Tool: domain.RequestCheckTool, Result: json.RawMessage(`{"kind":"saving-throw","ability":"dexterity","dc":13,"reason":"Dodge the falling beam.","advantage":"the warning shout"}`)},
	}}})
	if strings.Contains(a.narrativeView().View(), "Dodge the falling beam") {
		t.Fatal("the request came before its narration")
	}
	update(narrativeStreamDoneMsg{})
	shows("Dexterity saving throw: Dodge the falling beam. Advantage: the warning shout. Type /roll to prepare it")
	if strings.Contains(a.narrativeView().View(), "13") {
		t.Fatal("the DC was shown")
	}

	send("/roll")
	shows("Preview only: Dexterity saving throw at +3. /confirm-roll")
	send("/cancel-roll")
	if a.rollRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	send("/roll")
	send("/confirm-roll")
	if a.rollRequest == nil || len(m.requests) != 1 {
		t.Fatal("uncertain request lost")
	}
	m.fail = false
	send("/confirm-roll")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.rollRequest != nil || m.requests[0].TargetID != m.actor {
		t.Fatalf("retry identity changed: %+v", m.requests)
	}

	send("/rol")
	shows(`Nothing was sent: "/rol" is not a command.`)
	if len(m.inputs) != 0 {
		t.Fatalf("a mistyped command reached the story: %q", m.inputs)
	}
}

func TestStoryNotices(t *testing.T) {
	wolf := uuid.NewString()
	call := func(tool, result string) engine.AppliedToolCall {
		return engine.AppliedToolCall{Tool: tool, Result: json.RawMessage(result)}
	}
	got := storyNotices([]engine.AppliedToolCall{
		call("create_npc", `{"name":"Harl"}`),
		call(domain.StageFightTool, `{"foes":[{"npc_id":"`+wolf+`","name":"Reed Wolf","stat_block":"wolf"},{"npc_id":"x","name":"Reed Wolf 2","stat_block":"wolf"}],"distance_feet":30,"light":"dim"}`),
		call(domain.AwardExperienceTool, `{"xp":75,"quest":"Find the ferryman","level_ready":true}`),
		call(domain.GiveCoinsTool, `{"coins":"5 GP, 3 SP","reason":"The ferryman's thanks."}`),
		call(domain.GiveItemTool, `{"name":"Sealed letter","quantity":1,"reason":"Pressed into your hand."}`),
		call(domain.GiveItemTool, `{"name":"Torch","quantity":3,"reason":"For the road"}`),
		call(domain.TakeItemTool, `{"name":"Rope","quantity":1,"reason":"Lent to the ferryman"}`),
		call(domain.TakeItemTool, `{"name":"Lantern","quantity":1,"reason":"She lights the way","person":"Mara"}`),
		call(domain.GiveItemTool, `{"name":"Lantern","quantity":1,"reason":"Dawn breaks","person":"Mara"}`),
		call(domain.EndMagicTool, `{"name":"Unseen Servant","reason":"The story broke it."}`),
		call(domain.EndMagicTool, `{"name":"Rotting Fist","curse":true,"reason":"The abbess lifts it"}`),
		call(domain.EndMagicTool, `{"name":"Life Drain","body":"Wat","reason":"The pyre takes it"}`),
		call(domain.PlaceObjectTool, `{"objects":[{"name":"Glass Bottle","state":"new","distance_feet":20},{"name":"Rope","state":"changed","distance_feet":5},{"name":"Lamp","state":"gone"}]}`),
		call(domain.AskPaymentTool, `{"label":"the crossing","price":"1 GP"}`),
		call(domain.AskPaymentTool, `{"label":"the ferry crossing","price":"5 SP"}`),
		call(domain.OfferGoodsTool, `{"sells":[{"name":"Rope","price":"1 GP"},{"name":"Torch","price":"1 CP"}],"buys":[{"name":"Longsword","price":"7 GP, 5 SP"}]}`),
	})
	want := []string{
		"You gain 75 XP for Find the ferryman. That is enough for the next level.",
		"You receive 5 GP, 3 SP: The ferryman's thanks.",
		"You receive Sealed letter: Pressed into your hand.",
		"You receive Torch × 3: For the road.",
		"You give up Rope: Lent to the ferryman.",
		"You hand Mara Lantern: She lights the way.",
		"Mara hands back Lantern: Dawn breaks.",
		"Your spell ends: Unseen Servant: The story broke it.",
		"A curse on you ends: Rotting Fist: The abbess lifts it.",
		"Nothing is left of the body of Wat: The pyre takes it.",
		"In the scene: Glass Bottle, 20 feet away; Rope, within reach; Lamp, gone.",
		"A fight is at hand: Reed Wolf, Reed Wolf 2, 30 feet away in dim light. Type /fight " + wolf + " to prepare Initiative, or write something else: talk, run or hide.",
		"A price to pay: 5 SP for the ferry crossing. Type /pay to prepare it, or write something else and keep your coins.",
		"You can trade here. For sale: Rope (1 GP), Torch (1 CP). They buy: Longsword (7 GP, 5 SP). Type /coins to number the offers, then /buy N or /sell N.",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("notices:\n%s", strings.Join(got, "\n"))
	}
	beside := storyNotices([]engine.AppliedToolCall{call(domain.StageFightTool, `{"foes":[{"npc_id":"`+wolf+`","name":"Reed Wolf"}],"allies":[{"npc_id":"y","name":"Mara"},{"npc_id":"z","name":"Tom"}],"distance_feet":30,"light":"dim"}`)})
	if len(beside) != 1 || !strings.Contains(beside[0], "Reed Wolf, 30 feet away in dim light. Beside you: Mara, Tom.") {
		t.Fatalf("companions: %q", beside)
	}
	sunken := storyNotices([]engine.AppliedToolCall{call(domain.StageFightTool, `{"foes":[{"npc_id":"`+wolf+`","name":"Reef Shark"}],"distance_feet":30,"light":"dim","underwater":"calm"}`)})
	if len(sunken) != 1 || !strings.Contains(sunken[0], "Reef Shark, 30 feet away in dim light, underwater. Type /fight") {
		t.Fatalf("underwater: %q", sunken)
	}
	if got := storyNotices([]engine.AppliedToolCall{call(domain.OfferGoodsTool, `{"sells":[],"buys":[]}`)}); got != nil {
		t.Fatalf("a closed shop has notices: %q", got)
	}
	if got := storyNotices(nil); got != nil {
		t.Fatalf("a plain turn has notices: %q", got)
	}
}
