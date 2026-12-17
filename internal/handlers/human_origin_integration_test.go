//go:build integration

package handlers_test

import (
	"context"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func newHumanTable(t *testing.T) *classTable {
	return newClassTable(t, "feat_selection.json", 1, 12, 0, func(b map[string]any) {
		f := b["feat_selection"].(map[string]any)
		delete(f, "species")
		delete(f, "background")
		f["background_choice"] = map[string]string{"version": "5.2.1"}
		f["human_choice"] = map[string]string{"version": "5.2.1"}
	})
}

func (c *classTable) inspiration(id uuid.UUID) bool {
	var held bool
	c.must(testPool.QueryRow(context.Background(), `SELECT COALESCE((stats->>'srd521_heroic_inspiration')::boolean,false) FROM player_characters WHERE id=$1`, id).Scan(&held))
	return held
}

func TestIntegrationHumanOrigin(t *testing.T) {
	c := newHumanTable(t)
	origin := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: entry}
	}
	c.confirm(c.request(origin("background/soldier/b/dice"), uuid.Nil))
	before := c.sheet()
	if len(before.CreationChoices) != 36 {
		t.Fatal("expected 2 sizes × 18 skills", len(before.CreationChoices))
	}
	for _, bad := range []string{"human//insight", "human/large/insight", "human/small/insight/stealth", "human/small/other"} {
		if c.prepare(origin(bad)).Available {
			t.Fatal(bad)
		}
	}
	if c.prepare(featIntent("versatile/alert")).Available {
		t.Fatal("early Versatile")
	}
	req := c.request(origin("human/small/insight"), uuid.Nil)
	c.rollsBack(req, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
	if c.confirm(req).TurnNumber != c.confirm(req).TurnNumber {
		t.Fatal("duplicate")
	}
	after := c.sheet()
	if after.Size != "small" || after.Speed == nil || after.Speed.Value != 30 || after.Skills["insight"].Value != before.Skills["insight"].Value+2 || c.prepare(origin("human/medium/insight")).Available {
		t.Fatal("bad Human projection", after.Size, after.Speed, after.OriginResults)
	}
	if len(after.FeatGrants) < 2 || after.FeatGrants[0].Feat != "savage-attacker" || after.FeatGrants[1].Feat != "" {
		t.Fatal(after.FeatGrants)
	}
	for _, bad := range []string{"versatile/savage-attacker", "versatile/archery", "versatile/skilled/insight+stealth+perception", "versatile/ability-score-improvement/strength+2"} {
		if c.prepare(featIntent(bad)).Available {
			t.Fatal(bad)
		}
	}
	c.confirm(c.request(featIntent(skilledEntry), uuid.Nil))
	if c.sheet().FeatGrants[1].Feat != "skilled" {
		t.Fatal("lost Skilled")
	}
	for _, intent := range []game.ActionIntent{{Kind: srd521.ShortRest}, {Kind: srd521.LongRest, EntryID: "stopped-after-2"}} {
		c.confirm(c.request(intent, uuid.Nil))
		if c.inspiration(c.actor) {
			t.Fatal("early inspiration")
		}
	}
	ctx := engine.WithActor(context.Background(), c.actor)
	preview, err := c.engine().PreviewCreationChoice(ctx, c.campaign, srd521.ResourcefulRest)
	c.must(err)
	if preview == nil || !preview.Available || c.inspiration(c.actor) {
		t.Fatal("preview", preview)
	}
	rest := c.request(preview.Intent, uuid.Nil)
	c.rollsBack(rest, nil, [2]string{"session_logs", "INSERT"})
	if c.confirm(rest).TurnNumber != c.confirm(rest).TurnNumber || !c.inspiration(c.actor) {
		t.Fatal("gain")
	}
	if c.prepare(preview.Intent).Available {
		t.Fatal("ignored wait")
	}
}

func TestIntegrationHumanTransfer(t *testing.T) {
	c := newHumanTable(t)
	for _, entry := range []string{"background/soldier/b/dice", "human/medium/athletics"} {
		c.confirm(c.request(game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: entry}, uuid.Nil))
	}
	if c.sheet().Skills["athletics"].Value != 5 {
		t.Fatal("duplicate skill")
	}
	ctx := context.Background()
	var other uuid.UUID
	c.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,hp,max_hp,status) SELECT campaign_id,user_id,'Other',8,8,'active' FROM player_characters WHERE id=$1 RETURNING id`, c.actor).Scan(&other))
	intent := game.ActionIntent{Kind: srd521.LongRest, EntryID: srd521.ResourcefulShare}
	c.exec(`UPDATE player_characters SET stats=stats||jsonb_build_object('srd521_resourceful_recipient',$2::text) WHERE id=$1`, c.actor, other.String())
	if c.prepare(intent).Available {
		t.Fatal("shared first gain")
	}
	c.exec(`UPDATE player_characters SET stats=stats||'{"srd521_heroic_inspiration":true}'::jsonb WHERE id=$1`, c.actor)
	req := c.request(intent, uuid.Nil)
	c.exec(`UPDATE player_characters SET stats=stats||'{"srd521_heroic_inspiration":true}'::jsonb WHERE id=$1`, other)
	c.refused(req, engine.ErrActionRefresh)
	c.exec(`UPDATE player_characters SET stats='{}' WHERE id=$1`, other)
	req = c.request(intent, uuid.Nil)
	c.rollsBack(req, nil, [2]string{"session_logs", "INSERT"})
	if c.inspiration(other) {
		t.Fatal("partial transfer")
	}
	r := c.confirm(req)
	if c.confirm(req).TurnNumber != r.TurnNumber || !c.inspiration(other) || !c.inspiration(c.actor) || strings.Contains(r.Narrative, "Other") {
		t.Fatal("transfer")
	}
}

func TestIntegrationHumanCompeting(t *testing.T) {
	c := newHumanTable(t)
	c.confirm(c.request(game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: "background/soldier/b/dice"}, uuid.Nil))
	var requests []engine.PreparedAction
	for _, entry := range []string{"human/small/insight", "human/medium/stealth"} {
		requests = append(requests, c.request(game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: entry}, uuid.Nil))
	}
	errs := make(chan error, 2)
	for _, req := range requests {
		e := c.engine()
		go func() { _, err := e.ConfirmAction(context.Background(), c.campaign, req); errs <- err }()
	}
	if (<-errs == nil) == (<-errs == nil) {
		t.Fatal("expected one winner")
	}
	c.exec(`UPDATE player_characters SET stats=stats||'{"srd521_heroic_inspiration":true}'::jsonb WHERE id=$1`, c.actor)
	other := newHumanTable(t)
	c.exec(`UPDATE player_characters SET stats=stats||jsonb_build_object('srd521_resourceful_recipient',$2::text) WHERE id=$1`, c.actor, other.actor.String())
	if p := c.prepare(game.ActionIntent{Kind: srd521.LongRest, EntryID: srd521.ResourcefulShare}); p.Available || strings.Contains(p.Reason, other.actor.String()) {
		t.Fatal("foreign transfer")
	}
	req := c.request(game.ActionIntent{Kind: srd521.LongRest}, uuid.Nil)
	c.confirm(req)
	if !c.inspiration(c.actor) || other.inspiration(other.actor) {
		t.Fatal("unexpected gain")
	}
	var leak bool
	c.must(testPool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND concat(player_input,llm_response,tool_calls::text) ~* 'human/|small human|medium human|skillful|resourceful_recipient')`, c.campaign).Scan(&leak))
	if leak {
		t.Fatal("private origin in public log")
	}
}
