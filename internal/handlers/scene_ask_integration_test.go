//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// sceneTeller answers scene questions with the arguments it is given, in order.
type sceneTeller struct {
	replies []map[string]any
	fail    error
	// asked are the messages and tools of every call.
	asked [][]llm.Message
	tools [][]llm.Tool
	// meanwhile runs while the storyteller thinks.
	meanwhile func()
}

func (p *sceneTeller) Complete(_ context.Context, messages []llm.Message, tools []llm.Tool) (*llm.Response, error) {
	p.asked, p.tools = append(p.asked, messages), append(p.tools, tools)
	if p.meanwhile != nil {
		p.meanwhile()
	}
	if p.fail != nil {
		return nil, p.fail
	}
	reply := p.replies[0]
	p.replies = p.replies[1:]
	if reply == nil {
		return &llm.Response{Content: "The flames fill the hall."}, nil
	}
	return &llm.Response{ToolCalls: []llm.ToolCall{{ID: "call-1", Name: "answer_scene", Arguments: reply}}}, nil
}

func (p *sceneTeller) Stream(context.Context, []llm.Message, []llm.Tool) (<-chan llm.StreamChunk, error) {
	return nil, errors.New("a scene question doesn't stream")
}

func (p *sceneTeller) question() string { m := p.asked[len(p.asked)-1]; return m[len(m)-1].Content }

// asks has the storyteller answer the form.
func (s sceneTable) asks(p *sceneTeller, form *game.SceneForm, values game.SceneAnswers, note string) error {
	s.t.Helper()
	e, err := engine.New(testPool, p, config.LLMConfig{}, engine.WithActionDice(ruledDice{}))
	s.must(err)
	p.asked, p.tools = nil, nil
	return e.AskScene(s.t.Context(), s.campaign, testUserID, game.SceneAskRequest{Note: note, SceneRulingRequest: game.SceneRulingRequest{SceneSubject: form.SceneSubject, Actor: form.Actor, Location: form.Location, Revision: form.Revision, Values: values}})
}

func (s sceneTable) mustNotAsk(p *sceneTeller, form *game.SceneForm, values game.SceneAnswers, note, want string) {
	s.t.Helper()
	before := campaignSnapshot(s.t, s.campaign)
	var refusal engine.RulingRefusal
	if err := s.asks(p, form, values, note); !errors.As(err, &refusal) || !strings.Contains(refusal.Reason, want) || len(p.asked) != 0 {
		s.t.Fatalf("asked %d times: %v, want %q", len(p.asked), err, want)
	}
	if campaignSnapshot(s.t, s.campaign) != before {
		s.t.Fatal("a refusal wrote")
	}
}

func (s sceneTable) ruled() (said string) {
	s.t.Helper()
	s.must(testPool.QueryRow(s.t.Context(), `SELECT llm_response FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, s.campaign).Scan(&said))
	return said
}

func TestIntegrationStorytellerAnswersTheSceneInAFight(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, true, map[string]int{"Bones": 20, "Rattle": 60})
	s.hold("fireball")
	s.fight(s.names["Bones"])
	s.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response) SELECT $1::uuid,MAX(turn_number)+1,'I duck behind the altar.','narrative','Bones crouches behind the pews.' FROM session_logs WHERE campaign_id=$1`, s.campaign)
	cast := castIntent("fireball", 3)
	form := s.form(game.SceneFormSubject(s.previewIntent(cast).Intent))

	// The first answer names nobody here, so it goes back with the reason.
	p := &sceneTeller{replies: []map[string]any{
		nil,
		{"inside": []any{"Goblin"}, "half_cover": []any{}, "three_quarters_cover": []any{}},
		{"inside": []any{"Bones"}, "half_cover": []any{"Bones", "Rattle"}, "three_quarters_cover": []any{}},
	}}
	s.must(s.asks(p, form, nil, "  Catch the one\nbehind the pews. "))
	if len(p.asked) != 3 || len(p.tools[0]) != 1 {
		t.Fatalf("asked %d times", len(p.asked))
	}
	first := p.asked[0]
	question := first[len(first)-1].Content
	for _, want := range []string{"Fireball fills", "Bones (20 feet from you)", "Rattle (60 feet from you)", "A fight is on, round", "Rattle, 60 feet from you, 13 of 13 Hit Points", "What the player is trying to do: Catch the one behind the pews."} {
		if !strings.Contains(question, want) {
			t.Fatalf("the question lacks %q:\n%s", want, question)
		}
	}
	history := ""
	for _, m := range first {
		history += m.Content + "\n"
	}
	if first[0].Role != llm.RoleSystem || !strings.Contains(first[0].Content, "answer_scene tool exactly once") || !strings.Contains(first[0].Content, "### Current Location") || strings.Contains(first[0].Content, "present_choices") || !strings.Contains(history, "Bones crouches behind the pews.") {
		t.Fatalf("context:\n%s", history)
	}
	if last := p.asked[2][len(p.asked[2])-1]; last.Role != llm.RoleTool || last.ToolCallID != "call-1" || !strings.Contains(last.Content, "choose only from the offered list") {
		t.Fatalf("the refusal it was told: %+v", last)
	}
	after := s.previewIntent(cast)
	form = s.form(game.SceneFormSubject(after.Intent))
	if !after.Available || form.Needed || strings.Join(chosen(form, "inside"), " ") != s.names["Bones"].String() || strings.Join(chosen(form, "half_cover"), " ") != s.names["Bones"].String() {
		t.Fatalf("after the answer: %+v %+v", after, form)
	}
	if said := s.ruled(); !strings.HasPrefix(said, "The storyteller ruled") || !strings.HasSuffix(said, "You said: “Catch the one behind the pews.”") {
		t.Fatalf("history: %s", said)
	}

	// A creature that moves while the storyteller thinks makes its answer stale.
	p = &sceneTeller{replies: []map[string]any{{"inside": []any{"Bones", "Rattle"}, "half_cover": []any{}, "three_quarters_cover": []any{}}}, meanwhile: func() { s.moves("Rattle", 30, "none") }}
	var refusal engine.RulingRefusal
	if err := s.asks(p, form, nil, ""); !errors.As(err, &refusal) || !refusal.Conflict {
		t.Fatalf("a stale answer: %v", err)
	}
}

func TestIntegrationStorytellerAnswersForThePowersAndTheDead(t *testing.T) {
	s := newSceneTable(t, "cleric", 8, false, nil)
	s.meets("Guard")
	s.died("Guard", "npcs", "properties", 3600)
	p := &sceneTeller{}

	s.hold(srd521.CommuneSpell)
	form := s.form(game.SceneSubject{Spell: srd521.CommuneSpell, SlotLevel: 5})
	s.mustNotAsk(p, form, nil, " ", "Your questions, up to three: the storyteller needs this first.")
	s.mustNotAsk(p, form, nil, strings.Repeat("a", 401), "at most 400 characters")
	p.replies = []map[string]any{{"answer_1": "Yes.", "answer_2": "Unclear."}}
	s.must(s.asks(p, form, nil, "Is the duke alive? Will he return?"))
	if q := p.question(); !strings.Contains(q, "- Your questions, up to three: Is the duke alive? Will he return?") {
		t.Fatalf("question:\n%s", q)
	}
	if form = s.form(form.SceneSubject); form.Needed || strings.Contains(s.encode(form), "Unclear") || strings.Contains(s.ruled(), "Unclear") {
		t.Fatalf("the reply shows before the cast: %s %s", s.encode(form), s.ruled())
	}

	// The storyteller says who is dead beside the caster, then answers for them.
	s.hold(srd521.SpeakDeadSpell)
	subject := game.SceneSubject{Spell: srd521.SpeakDeadSpell, SlotLevel: 3}
	p.replies = []map[string]any{{"touch": []any{"Guard"}, "bones": []any{}, "spirit": []any{}, "broken": []any{}, "block_" + s.names["Guard"].String(): "Guard"}}
	s.must(s.asks(p, s.form(subject), nil, ""))
	form = s.form(subject)
	if form.Title != "What the dead answer" {
		t.Fatalf("the body: %+v", form)
	}
	guard := []string{s.names["Guard"].String()}
	s.mustNotAsk(p, form, game.SceneAnswers{"corpse": guard}, "", "Question 1: write 1 to")
	p.replies = []map[string]any{{"mouth": "Yes", "answer_1": "A man with a red scarf.", "answer_2": "Nobody asked this."}}
	s.must(s.asks(p, form, game.SceneAnswers{"corpse": guard, "language": {"Common"}, "question_1": {"Who killed you?"}, "answer_1": {"The player can't answer."}}, ""))
	properties := p.tools[0][0].Parameters["properties"].(map[string]any)
	if len(properties) != 2 || properties["mouth"] == nil || properties["answer_1"] == nil || !strings.Contains(p.question(), "- Question 1: Who killed you?") {
		t.Fatalf("asked %v:\n%s", properties, p.question())
	}
	form = s.form(subject)
	if form.Needed || strings.Join(chosen(form, "answer_1"), "") != "A man with a red scarf." || len(chosen(form, "answer_2")) != 0 {
		t.Fatalf("the dead: %+v", form)
	}
	if p := s.previewIntent(castIntent(srd521.SpeakDeadSpell, 3)); !p.Available {
		t.Fatalf("the cast: %+v", p)
	}
}

func TestIntegrationStorytellerSceneHTTP(t *testing.T) {
	s := newSceneTable(t, "wizard", 6, false, map[string]int{"Bones": 20})
	s.hold("web")
	p := &sceneTeller{}
	e, err := engine.New(testPool, p, config.LLMConfig{}, engine.WithActionDice(ruledDice{}))
	s.must(err)
	logger, queries := log.New(io.Discard), statedb.New(testPool)
	call := func(user uuid.UUID, body string, want int, says string) {
		t.Helper()
		r := chi.NewRouter()
		r.Use(auth.NewNoOpMiddleware(user).Authenticate)
		r.Route("/campaigns/{id}", func(r chi.Router) {
			(&handlers.CampaignHandlers{Queries: queries, Logger: logger}).CampaignRoutes(r).Post("/rulings/spell-scene/ask", handlers.AnyRulesWrite, (&handlers.ActionHandlers{Engine: e, Queries: queries, Logger: logger}).AskScene)
		})
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("POST", "/campaigns/"+s.campaign.String()+"/rulings/spell-scene/ask", strings.NewReader(body)))
		if rec.Code != want || !strings.Contains(rec.Body.String(), says) {
			t.Fatalf("%d %s, want %d %q", rec.Code, rec.Body.String(), want, says)
		}
	}
	form := s.form(game.SceneSubject{Spell: "web", SlotLevel: 2})
	body := s.encode(map[string]any{"actor_id": form.Actor, "location_id": form.Location, "spell": form.Spell, "slot_level": form.SlotLevel, "revision": form.Revision, "note": "Between the pillars"})
	before := campaignSnapshot(t, s.campaign)
	call(uuid.New(), body, http.StatusNotFound, "")
	call(testUserID, strings.Replace(body, form.Revision, "invented", 1), http.StatusConflict, "The scene changed.")
	call(testUserID, strings.TrimSuffix(body, "}")+`,"speed":60}`, http.StatusUnprocessableEntity, "")
	if len(p.asked) != 0 {
		t.Fatal("the storyteller was asked for a refused request")
	}
	p.fail = errors.New("https://model.example/v1 said no")
	call(testUserID, body, http.StatusBadGateway, "The storyteller gave no usable answer.")
	p.fail = llm.ErrProviderRequired
	call(testUserID, body, http.StatusPreconditionRequired, "llm_provider_required")
	p.fail = nil
	bad := map[string]any{"inside": []any{}, "anchor": "Glue"}
	p.replies = []map[string]any{bad, bad, bad}
	call(testUserID, body, http.StatusBadGateway, "The storyteller gave no usable answer.")
	if campaignSnapshot(t, s.campaign) != before {
		t.Fatal("an answer nobody could use was saved")
	}
	p.replies = []map[string]any{{"inside": []any{"Bones"}, "anchor": "Two solid masses, such as walls or trees"}}
	call(testUserID, body, http.StatusNoContent, "")
	if preview := s.previewIntent(castIntent("web", 2)); !preview.Available {
		t.Fatalf("after the answer: %+v", preview)
	}
}
