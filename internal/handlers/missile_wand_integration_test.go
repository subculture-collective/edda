//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func wandTable(t *testing.T, n int) (*classTable, uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	e := &circleEnv{t: t, campaign: c.campaign, mira: c.actor, location: c.location}
	a := e.creature("Near", 100, 30, "none")
	b := e.creature("Other", 100, 120, "none")
	e.creature("Too far", 100, 121, "none")
	w := c.item("Wand of Magic Missiles", "misc", fmt.Sprintf(`{"srd521_id":"wand-of-magic-missiles","srd521_charges":%d,"custom":"keep"}`, n), true)
	return c, w, a, b
}
func wandIntent(id uuid.UUID, level int) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.ItemUse, EntryID: fmt.Sprintf("%s:missiles-%d", id, level)}
}
func TestIntegrationMissileWand(t *testing.T) {
	for _, x := range []struct{ before, level, face, after int }{{7, 3, 0, 4}, {7, 1, 0, 6}, {2, 2, 1, -1}, {2, 2, 2, 0}, {3, 2, 0, 1}} {
		t.Run(fmt.Sprint(x), func(t *testing.T) {
			c, w, a, b := wandTable(t, x.before)
			before := campaignSnapshot(t, c.campaign)
			intent := wandIntent(w, x.level)
			p := c.prepare(intent)
			if !p.Available || len(p.Targets) != 2 || p.MaxTargets != x.level+2 || campaignSnapshot(t, c.campaign) != before {
				t.Fatal(p.Reason, p.MaxTargets, len(p.Targets))
			}
			req := c.request(intent, uuid.Nil)
			req.TargetIDs = []uuid.UUID{a}
			dice := []int{}
			if x.face != 0 {
				dice = append(dice, x.face-1)
			}
			for range p.MaxTargets {
				dice = append(dice, 2)
			}
			if x.level == 3 {
				req.TargetIDs = []uuid.UUID{a, b, a, b, a}
			}
			stages := [][2]string{{"items", "UPDATE"}, {"npcs", "UPDATE"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}}
			if x.after < 0 {
				stages = append(stages, [2]string{"items", "DELETE"})
			}
			c.rollsBack(req, dice, stages...)
			first := c.confirm(req, dice...)
			if !sameTurnResult(first, c.confirm(req)) || strings.Contains(first.Narrative, "charges") {
				t.Fatal("replay or disclosure")
			}
			var result struct {
				Receipt struct {
					Spend srd521.MissileExpenditure `json:"expenditure"`
					Cast  srd521.CohortCastReceipt  `json:"cast"`
				} `json:"receipt"`
			}
			c.must(json.Unmarshal(first.AppliedToolCalls[0].Result, &result))
			if result.Receipt.Spend.LastRoll != x.face || result.Receipt.Cast.Total != 4*p.MaxTargets {
				t.Fatal("dice or damage")
			}
			var charges, hp int
			c.must(testPool.QueryRow(context.Background(), `SELECT COALESCE((SELECT (properties->>'srd521_charges')::int FROM items WHERE id=$1 AND properties->>'custom'='keep'),-1),(SELECT sum(hp) FROM npcs WHERE id=$2 OR id=$3)`, w, a, b).Scan(&charges, &hp))
			if charges != x.after || hp != 200-4*p.MaxTargets {
				t.Fatal(charges, hp)
			}
			req.Intent = wandIntent(w, 4)
			c.refused(req, engine.ErrActionIDConflict)
			if x.after < 0 && c.prepare(intent).Available {
				t.Fatal("destroyed wand")
			}
		})
	}
}

func TestIntegrationMissileWandHTTP(t *testing.T) {
	c, w, a, b := wandTable(t, 2)
	ctx := engine.WithActor(context.Background(), c.actor)
	call := movementHTTP(t, c)
	private := func(raw string) {
		t.Helper()
		for _, s := range []string{"srd521_charges", "srd521_recharged", "hp_before", "hp_after", "last_roll", "expenditure", "Too far", "Other"} {
			if strings.Contains(raw, s) {
				t.Fatal("disclosed", s)
			}
		}
	}
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,hidden}','true') WHERE id=$1`, b)
	private(call("GET", "/character/inventory", "", 200))
	path := "/character/action-preview?actor_id=" + c.actor.String() + "&kind=item-use&entry_id=" + wandIntent(w, 2).EntryID
	raw := call("GET", path, "", 200)
	private(raw)
	p := game.ActionPreview{}
	c.must(json.Unmarshal([]byte(raw), &p))
	tui, err := c.engine().PreviewSpellCohort(ctx, c.campaign, "wand:"+w.String()+":2", 0)
	c.must(err)
	if !p.Available || len(p.Targets) != 1 || tui.ExpectedRevision != p.ExpectedRevision || tui.Intent != p.Intent {
		t.Fatal("preview", p.Reason)
	}
	req := engine.PreparedAction{ActionID: uuid.New(), Intent: p.Intent, ExpectedRevision: p.ExpectedRevision, TargetIDs: []uuid.UUID{b}}
	post := func(status int) {
		body, err := json.Marshal(req)
		c.must(err)
		private(call("POST", "/action/confirm", string(body), status))
	}
	post(409)
	req.TargetIDs = []uuid.UUID{a}
	c.dice.values = []int{1, 2, 2, 2, 2}
	post(200)
	saved := campaignSnapshot(t, c.campaign)
	post(200)
	if saved != campaignSnapshot(t, c.campaign) || c.dice.calls != 5 {
		t.Fatal("rerolled")
	}
	private(call("GET", "/history", "", 200))
	private(call("GET", "/character/inventory", "", 200))
	// A depleted wand does not disclose its balance through preview.
	private(call("GET", path, "", 200))
	req = c.request(wandIntent(w, 2), uuid.Nil)
	req.TargetIDs = []uuid.UUID{a}
	post(409)
	if c.dice.calls != 5 {
		t.Fatal("rolled when depleted")
	}
}
func TestIntegrationMissileWandClaims(t *testing.T) {
	c, w, a, _ := wandTable(t, 3)
	ctx := engine.WithActor(context.Background(), c.actor)
	for _, bad := range []game.ActionIntent{wandIntent(w, 4), wandIntent(w, 0), wandIntent(uuid.New(), 1), {Kind: srd521.ItemAttune, EntryID: w.String()}, {Kind: srd521.ItemUse, EntryID: w.String()}} {
		if c.prepare(bad).Available {
			t.Fatal("unsupported intent")
		}
	}
	forged := wandIntent(w, 1)
	forged.SlotLevel = 1
	if c.prepare(forged).Available {
		t.Fatal("slot")
	}
	req := c.request(wandIntent(w, 2), uuid.Nil)
	req.TargetIDs = []uuid.UUID{a}
	c.exec(`UPDATE items SET equipped=false WHERE id=$1`, w)
	c.refused(req, engine.ErrActionRefresh)
	c.exec(`UPDATE items SET equipped=true WHERE id=$1`, w)
	c.exec(`UPDATE campaign_time SET hour=9 WHERE campaign_id=$1`, c.campaign)
	req = c.request(wandIntent(w, 2), uuid.Nil)
	req.TargetIDs = []uuid.UUID{a}
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}','121') WHERE id=$1`, a)
	c.refused(req, engine.ErrActionRefresh)
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}','30') WHERE id=$1`, a)
	req = c.request(wandIntent(w, 2), uuid.Nil)
	req.TargetIDs = []uuid.UUID{a}
	errs := make(chan error, 2)
	for range 2 {
		local := *c
		local.dice = &lifecycleIntegrationDice{}
		e := local.engine()
		r := req
		r.ActionID = uuid.New()
		go func() { _, err := e.ConfirmAction(ctx, c.campaign, r); errs <- err }()
	}
	if (<-errs == nil) == (<-errs == nil) {
		t.Fatal("competing confirmation")
	}
	var left, hp int
	c.must(testPool.QueryRow(ctx, `SELECT (properties->>'srd521_charges')::int,(SELECT hp FROM npcs WHERE id=$2) FROM items WHERE id=$1`, w, a).Scan(&left, &hp))
	if left != 1 || hp != 92 {
		t.Fatal(left, hp)
	}
}

func TestIntegrationMissileWandDawn(t *testing.T) {
	for _, x := range []struct {
		start, hour, die, want int
		mode                   string
	}{
		{0, 23, 3, 4, ""}, {5, 23, 6, 7, ""}, {7, 23, 0, 7, ""}, {2, 8, 0, 2, ""}, {3, 23, 0, 3, "dark"}, {3, 23, 1, 5, "gm"},
	} {
		t.Run(fmt.Sprint(x), func(t *testing.T) {
			f := newThiefTable(t, 13, true)
			w := f.item("Wand of Magic Missiles", fmt.Sprintf(`{"srd521_id":"wand-of-magic-missiles","srd521_charges":%d}`, x.start), true)
			f.exec(`UPDATE campaign_time SET day=1,hour=$2,minute=0,second=0 WHERE campaign_id=$1`, f.campaign, x.hour)
			r := game.MissileDawn{ID: uuid.New()}
			set := func(owner uuid.UUID) error {
				return f.featureEngine().SetMissileDawn(context.Background(), f.campaign, owner, r)
			}
			if x.mode != "" {
				if x.mode == "gm" {
					r.At = 23*3600 + 1800
				}
				if set(uuid.New()) == nil {
					t.Fatal("foreign ruling")
				}
				f.must(set(testUserID))
			}
			intent := game.ActionIntent{Kind: srd521.LongRest}
			before := campaignSnapshot(t, f.campaign)
			req := f.request(f.previewIntent(intent), uuid.Nil)
			if before != campaignSnapshot(t, f.campaign) {
				t.Fatal("preview mutated")
			}
			var dice []int
			if x.die != 0 {
				dice = []int{x.die}
				f.rollsBack(req, dice, [2]string{"items", "UPDATE"}, [2]string{"campaign_time", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
			}
			winner, result := f.races(req, dice...)
			f.replays(winner, result)
			if got := f.itemProperty(w, srd521.ItemChargesKey); got != fmt.Sprint(x.want) {
				t.Fatalf("got %s want %d", got, x.want)
			}
			if x.mode == "gm" {
				f.must(set(testUserID))
				r.At++
				if set(testUserID) == nil {
					t.Fatal("conflicting ruling")
				}
			}
		})
	}
}

func TestIntegrationMissileWandEncounter(t *testing.T) {
	c, w, a, _ := wandTable(t, 7)
	weapon := c.item("Longsword", "weapon", `{"srd521_id":"longsword"}`, true)
	c.space(a, 30, "none")
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart, EntryID: weapon.String()}, a), 18, 0)
	req := c.request(wandIntent(w, 1), uuid.Nil)
	req.TargetIDs = []uuid.UUID{a}
	c.confirm(req, 0, 0, 0)
	e, err := game.ReadEncounter(context.Background(), testPool, c.campaign)
	c.must(err)
	if e.Budget.Action || !e.Budget.BonusAction || c.prepare(wandIntent(w, 1)).Available {
		t.Fatal("wand action budget")
	}
}

func TestIntegrationMissileWandLastChargeThroughDawn(t *testing.T) {
	for _, face := range []int{1, 2} {
		t.Run(fmt.Sprint(face), func(t *testing.T) {
			f := newResourceTable(t, "fighter", 17, 10)
			c := &classTable{t: t, campaign: f.campaign, actor: f.actor, dice: &lifecycleIntegrationDice{}, queries: statedb.New(testPool)}
			c.must(testPool.QueryRow(context.Background(), `SELECT current_location_id FROM player_characters WHERE id=$1`, c.actor).Scan(&c.location))
			e := &circleEnv{t: t, campaign: c.campaign, mira: c.actor, location: c.location}
			a := e.creature("Near", 100, 30, "none")
			w := f.item("Wand of Magic Missiles", `{"srd521_id":"wand-of-magic-missiles","srd521_charges":1}`, true)
			c.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,5,30,0) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=5,minute=30,second=0`, c.campaign)
			req := c.request(wandIntent(w, 1), uuid.Nil)
			req.TargetIDs = []uuid.UUID{a}
			c.confirm(req, face-1, 0, 0, 0)
			call := movementHTTP(t, c)
			call("PUT", "/missile-wand/dawn", fmt.Sprintf(`{"id":"%s","plane_has_dawn":true,"clock":123}`, uuid.New()), 422)
			call("PUT", "/missile-wand/dawn", fmt.Sprintf(`{"id":"%s","plane_has_dawn":true}`, uuid.New()), 204)
			ctx := engine.WithActor(context.Background(), c.actor)
			p, err := c.engine().PreviewRest(ctx, c.campaign, srd521.ShortRest)
			c.must(err)
			raw := call("GET", "/character/action-preview?actor_id="+c.actor.String()+"&kind=rest-short", "", 200)
			var web game.ActionPreview
			c.must(json.Unmarshal([]byte(raw), &web))
			if !p.Available || web.ExpectedRevision != p.ExpectedRevision || web.Intent != p.Intent {
				t.Fatal("rest preview", p.Reason)
			}
			body, err := json.Marshal(engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent})
			c.must(err)
			c.dice.calls = 0
			want := -1
			if face == 2 {
				c.dice.values = []int{2}
				want = 4
			}
			for _, s := range []string{raw, call("POST", "/action/confirm", string(body), 200), call("POST", "/action/confirm", string(body), 200), call("GET", "/history", "", 200), call("GET", "/character/inventory", "", 200)} {
				for _, key := range []string{"missile_recharges", "srd521_charges", "srd521_recharged", "last_roll", "expenditure", "dawn:2"} {
					if strings.Contains(s, key) {
						t.Fatal("leak", key)
					}
				}
			}
			var got int
			c.must(testPool.QueryRow(ctx, `SELECT COALESCE((SELECT (properties->>'srd521_charges')::int FROM items WHERE id=$1),-1)`, w).Scan(&got))
			if got != want || c.dice.calls != face-1 {
				t.Fatal(got, c.dice.calls)
			}
		})
	}
}

func TestIntegrationMissileWandDuplicateDawn(t *testing.T) {
	f := newResourceTable(t, "fighter", 17, 10)
	w := f.item("Wand of Magic Missiles", `{"srd521_id":"wand-of-magic-missiles","srd521_charges":2}`, true)
	foreign := newResourceTable(t, "fighter", 17, 10)
	other := foreign.item("Wand of Magic Missiles", `{"srd521_id":"wand-of-magic-missiles","srd521_charges":2}`, true)
	rest := func() engine.PreparedAction {
		return f.request(f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest}), uuid.Nil)
	}
	stale := rest()
	cross := func() {
		f.exec(`UPDATE campaign_time SET day=1,hour=5,minute=30,second=0 WHERE campaign_id=$1`, f.campaign)
	}
	cross()
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatal("stale clock", err)
	}
	f.roll(rest(), 1)
	// Redeliver the same clock interval with a distinct action ID. The saved
	// event, independently of the action receipt, must prevent a second roll.
	cross()
	f.roll(rest())
	if f.itemProperty(w, srd521.ItemChargesKey) != "4" || foreign.itemProperty(other, srd521.ItemChargesKey) != "2" {
		t.Fatal("duplicate or foreign recharge")
	}
}
