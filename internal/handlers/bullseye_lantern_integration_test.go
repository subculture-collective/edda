//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strconv"
	"strings"
	"testing"
)

func TestIntegrationBullseyeLantern(t *testing.T) {
	ctx := context.Background()
	f := newResourceTable(t, "fighter", 5, 13)
	f.openFoe()
	cast := &circleEnv{t: t, campaign: f.campaign, location: f.location(), mira: f.actor, known: []uuid.UUID{f.target}}
	bright := f.target
	dim := cast.npc("Dim target", true, 20, map[string]any{})
	edge := cast.npc("Cone edge", true, 20, map[string]any{})
	out := cast.npc("Behind Lantern", true, 20, map[string]any{})
	far := cast.npc("Beyond Lantern", true, 20, map[string]any{})
	sight := func(id uuid.UUID, dist int) *spatialFixture {
		s := &spatialFixture{t: t, actor: f.actor, campaign: f.campaign, target: id, dice: &spatialDice{}}
		s.facts(`"distance_feet":` + strconv.Itoa(dist) + `,"line_of_sight":true,"cover":"none","light":"dark","obscurement":"none"`)
		s.senses(`{"darkvision_feet":0}`)
		return s
	}
	b, d, e, o, x := sight(bright, 60), sight(dim, 61), sight(edge, 120), sight(out, 10), sight(far, 121)
	stillDark := func() {
		for _, s := range []*spatialFixture{b, d, e, o, x} {
			if s.sight(s.target).Available {
				t.Fatal("unlit directional source", s.target)
			}
		}
	}
	stillDark()
	lantern := f.item("Bullseye Lantern", `{"srd521_id":"bullseye-lantern"}`, false)
	f.exec(`UPDATE items SET rarity='common',quantity=1 WHERE id=$1`, lantern)
	q := lampIntent(lantern, true)
	if p := f.previewIntent(q); p.Available || !strings.Contains(p.Reason, "Tinderbox") {
		t.Fatal(p)
	}
	box := f.item("Tinderbox", `{"srd521_id":"tinderbox"}`, false)
	f.exec(`UPDATE items SET rarity='common',quantity=1 WHERE id=$1`, box)
	if p := f.previewIntent(q); p.Available || !strings.Contains(p.Reason, "Oil") {
		t.Fatal(p)
	}
	oil := f.item("Oil", `{"srd521_id":"oil"}`, false)
	f.exec(`UPDATE items SET rarity='common',quantity=1 WHERE id=$1`, oil)
	en := f.featureEngine()
	decl := func(ids ...uuid.UUID) game.BullseyeRuling {
		s, err := en.RulingScene(ctx, f.campaign, testUserID, f.actor)
		f.must(err)
		if s.BullseyeRevision == "" || len(s.BullseyeLanterns) != 1 || len(s.BullseyeTargets) != 4 {
			t.Fatal(s)
		}
		return game.BullseyeRuling{Actor: f.actor, Location: *s.Location, Revision: s.BullseyeRevision, Lantern: lantern, Inside: ids}
	}
	d0 := decl(bright, dim, edge, far)
	if en.DeclareBullseye(ctx, f.campaign, testUserID, d0) == nil {
		t.Fatal("beyond cone")
	}
	d0 = decl(bright, dim, edge)
	if en.DeclareBullseye(ctx, f.campaign, uuid.New(), d0) == nil {
		t.Fatal("foreign")
	}
	f.must(en.DeclareBullseye(ctx, f.campaign, testUserID, d0))
	if en.DeclareBullseye(ctx, f.campaign, testUserID, d0) == nil {
		t.Fatal("duplicate")
	}
	stillDark()
	p := f.previewIntent(q)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "cone") {
		t.Fatal(p)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, nil, [2]string{"items", "DELETE"}, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	winner, res := f.races(req)
	f.replays(winner, res)
	r := receiptAs[srd521.ItemReceipt](t, res)
	if r.Lamp == nil || r.Action != "bonus" || !r.Lamp.OilFlaskUsed || r.Lamp.After.Remaining != 21600 || r.Item != "Bullseye Lantern" {
		t.Fatal(r)
	}
	show := func(s *spatialFixture, dis bool) {
		p := s.sight(s.target)
		if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Bullseye") || strings.Contains(strings.Join(p.Options, " "), "Disadvantage") != dis {
			t.Fatal(p)
		}
	}
	show(b, false)
	show(d, true)
	show(e, true)
	if o.sight(out).Available || x.sight(far).Available {
		t.Fatal("radial guess")
	}
	// Stale target facts remove only that cone contribution.
	d.facts(`"distance_feet":62,"line_of_sight":true,"cover":"none","light":"dark","obscurement":"none"`)
	if d.sight(dim).Available {
		t.Fatal("stale geometry")
	}
	// Forged saved cone membership is never verified by the private receipt.
	var raw []byte
	f.must(testPool.QueryRow(ctx, `SELECT stats->'srd521_bullseye_beam' FROM player_characters WHERE id=$1`, f.actor).Scan(&raw))
	var forged game.BullseyeMark
	f.must(json.Unmarshal(raw, &forged))
	forged.Targets = append(forged.Targets, game.SphereLiveLight{ID: out, Distance: 10, Revision: "forged"})
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_bullseye_beam}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, forged))
	if b.sight(bright).Available {
		t.Fatal("forged mark")
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_bullseye_beam}',$2::jsonb) WHERE id=$1`, f.actor, raw)
	show(b, false)
	now := f.clock()
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,1,$2,$3,$4) ON CONFLICT(campaign_id) DO UPDATE SET day=1,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, f.campaign, (now+3600)/3600, (now+3600)%3600/60, (now+3600)%60)
	off := receiptAs[srd521.ItemReceipt](t, f.roll(f.request(f.previewIntent(lampIntent(lantern, false)), uuid.Nil)))
	if off.Lamp.After.Remaining != 18000 || off.Lamp.After.LitAt != nil || b.sight(bright).Available {
		t.Fatal(off)
	}
	on := receiptAs[srd521.ItemReceipt](t, f.roll(f.request(f.previewIntent(q), uuid.Nil)))
	if on.Lamp.OilFlaskUsed || on.Lamp.After.Remaining != 18000 {
		t.Fatal(on)
	}
	show(b, false)
}
