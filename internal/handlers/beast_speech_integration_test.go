//go:build integration

package handlers_test

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationBeastSpeechAuthorizedPerceptions(t *testing.T) {
	e := newDruidEnv(t, "Beast communication", druidOptions{level: 1, wisdom: 16}, "cure-wounds")
	e.setClock(90000)
	ctx := t.Context()
	en := e.engine()
	owner := testUserID
	_, version, err := srd521.BeastRecord("wolf-v1")
	e.must(err)
	profile := func(hidden bool) map[string]any {
		return map[string]any{"srd521_target": map[string]any{"profile": "wolf-v1", "actor_id": e.mira.String(), "distance_feet": 5, "line_of_sight": true, "cover": "none", "hidden": hidden, "pack_ally": map[string]any{"present": false}, "beast": map[string]any{"version": version, "action_id": "bite", "target_size": "medium"}}}
	}
	wolf := e.npc("Known wolf", true, 11, profile(false))
	hidden := e.npc("Hidden wolf", true, 11, profile(true))
	unknown := e.npc("Needs creature type", true, 11, map[string]any{"srd521_target": map[string]any{"profile": "unarmored-fixture-v1", "actor_id": e.mira.String(), "distance_feet": 5}})
	for _, id := range []uuid.UUID{wolf, hidden, unknown} {
		e.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,'look','meta','A scene is recorded.',ARRAY[$2]::uuid[] FROM session_logs WHERE campaign_id=$1`, e.campaign, id)
	}
	canSpeak, voluntary := true, false
	recent, older := 88000, 3000
	r := srd521.BeastSpeechRuling{MutualSpeech: &canSpeak, VoluntaryDisclosure: &voluntary, Attitude: "friendly", Perceptions: []srd521.BeastPerception{{At: &recent, Text: "A deer crossed the red creek."}, {At: &older, Text: "Excluded stale observation"}}, Influence: []srd521.BeastInfluenceRuling{{Skill: "animal-handling", Request: "Coax the wolf to share what it saw.", Posture: "hesitant"}, {Skill: "persuasion", Request: "Ask as a companion.", Posture: "willing"}, {Skill: "intimidation", Request: "Threaten to take its food.", Posture: "unwilling"}}}
	for _, id := range []uuid.UUID{hidden, unknown} {
		if err = en.SetBeastSpeechRuling(ctx, e.campaign, owner, e.mira, id, r); !errors.Is(err, engine.ErrRulingNotFound) {
			t.Fatalf("invalid known Beast %v", err)
		}
	}
	if err = en.SetBeastSpeechRuling(ctx, e.campaign, uuid.New(), e.mira, wolf, r); !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("foreign ruling %v", err)
	}
	e.must(en.SetBeastSpeechRuling(ctx, e.campaign, owner, e.mira, wolf, r))
	if _, err = en.PreviewBeastSpeech(ctx, e.campaign, owner, e.mira); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("missing live spell %v", err)
	}
	cast := e.cast("speak-with-animals", 1, e.mira)
	preview := func() engine.BeastSpeechChoice {
		xs, err := en.PreviewBeastSpeech(ctx, e.campaign, owner, e.mira)
		e.must(err)
		if len(xs) != 1 || xs[0].Target != wolf {
			t.Fatalf("choices %+v", xs)
		}
		return xs[0]
	}
	request := func(skill string) engine.BeastSpeechRequest {
		return engine.BeastSpeechRequest{Actor: e.mira, Target: wolf, ID: uuid.New(), Revision: preview().Revision, Skill: skill}
	}
	confirm := func(q engine.BeastSpeechRequest) engine.BeastSpeechReceipt {
		a, err := en.ConfirmBeastSpeech(ctx, e.campaign, owner, q)
		e.must(err)
		return a
	}
	unasked := request("")
	requests := []engine.BeastSpeechRequest{unasked, unasked}
	requests[1].ID = uuid.New()
	var group sync.WaitGroup
	failures := make([]error, 2)
	known := make([]engine.BeastSpeechReceipt, 2)
	for i := range requests {
		group.Add(1)
		go func() {
			defer group.Done()
			known[i], failures[i] = e.engine().ConfirmBeastSpeech(ctx, e.campaign, owner, requests[i])
		}()
	}
	group.Wait()
	winners := 0
	for i, err := range failures {
		if err == nil {
			winners++
			if len(known[i].Perceptions) != 0 || known[i].Check != nil {
				t.Fatalf("unpermitted disclosures %+v", known[i])
			}
		} else if !errors.Is(err, engine.ErrActionRefresh) && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	if winners != 1 {
		t.Fatalf("competing confirmations %v", failures)
	}

	if x := confirm(request("intimidation")); len(x.Perceptions) != 0 || x.Check != nil || x.Response != "unwilling" {
		t.Fatalf("coerced disclosure %+v", x)
	}
	if x := confirm(request("persuasion")); len(x.Perceptions) != 1 || x.Check != nil || !strings.Contains(x.Perceptions[0], "red creek") {
		t.Fatalf("willing %+v", x)
	}
	e.dice.face = 20
	q := request("animal-handling")
	snapshot := campaignSnapshot(t, e.campaign)
	reject := rejectWrite(t, "session_logs", "INSERT")
	_, err = en.ConfirmBeastSpeech(ctx, e.campaign, owner, q)
	reject()
	if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, e.campaign) != snapshot {
		t.Fatalf("rollback %v", err)
	}
	x := confirm(q)
	if x.Check == nil || x.Check.Ability != "wisdom" || x.Check.Skill != "animal-handling" || len(x.Check.Dice) != 2 || len(x.Perceptions) != 1 || x.Response != "hesitant-success" || x.Cast == "" {
		t.Fatalf("coaxed %+v", x)
	}
	if calls := e.dice.calls; confirm(q).Cast != x.Cast || calls != e.dice.calls {
		t.Fatal("retry rerolled")
	}
	competitor := q
	competitor.ID = uuid.New()
	if _, err = en.ConfirmBeastSpeech(ctx, e.campaign, owner, competitor); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("other request at same revision %v", err)
	}
	e.dice.face = 1
	failed := confirm(request("animal-handling"))
	if failed.Response != "hesitant-failure" || len(failed.Perceptions) != 0 {
		t.Fatalf("failed influence %+v", failed)
	}
	if _, err = en.ConfirmBeastSpeech(ctx, e.campaign, owner, request("animal-handling")); err == nil || !strings.Contains(err.Error(), "Wait") {
		t.Fatalf("retry cooldown %v", err)
	}
	if got, err := en.BeastSpeechResult(ctx, e.campaign, uuid.New(), e.mira, q.ID); got != nil || err != nil {
		t.Fatalf("foreign receipt %+v %v", got, err)
	}
	if got, err := en.BeastSpeechResult(ctx, e.campaign, owner, e.bram, q.ID); got != nil || err != nil {
		t.Fatalf("other actor receipt %+v %v", got, err)
	}
	if history := e.scalar(`SELECT json_agg(l)::text FROM session_logs l WHERE campaign_id=$1`, e.campaign); strings.Contains(history, "red creek") || strings.Contains(history, "Excluded stale") || strings.Contains(history, "Threaten") {
		t.Fatal("public history disclosed private data")
	}
	e.setClock(cast.TimeAfter + 599)
	preview()
	e.setClock(cast.TimeAfter + 600)
	if xs, err := en.PreviewBeastSpeech(ctx, e.campaign, owner, e.mira); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal(fmt.Sprintf("expired %+v %v", xs, err))
	}
	if y := confirm(q); y.Cast != x.Cast {
		t.Fatal("expired replay lost receipt")
	}
}
