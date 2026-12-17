//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"strings"
	"testing"
)

func horseTable(t *testing.T) (*classTable, uuid.UUID) {
	t.Helper()
	return horseTableAt(t, 60)
}

func horseTableAt(t *testing.T, distance int) (*classTable, uuid.UUID) {
	t.Helper()
	c := newClassTable(t, "fighter1.json", 1, 12, 0, nil)
	c.exec(`UPDATE player_characters SET stats=stats||'{"srd521_size":"medium"}' WHERE id=$1`, c.actor)
	weapon := c.item("Longsword", "weapon", `{"srd521_id":"longsword"}`, true)
	foe := c.foe(distance, "none")
	horse := c.foe(5, "none")
	_, revision, err := srd521.FormRecord(srd521.RidingHorseForm)
	c.must(err)
	form, err := srd521.NewFormSnapshot(srd521.RidingHorseForm, revision, "large")
	c.must(err)
	facts, err := json.Marshal(combat.HorseFacts{Form: form, Willing: true, Anatomy: true})
	c.must(err)
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target}',(properties->'srd521_target')||'{"encounter_group":"yard"}') WHERE id=$1 OR id=$2`, horse, foe)
	c.exec(`UPDATE npcs SET hp=13,name='Chestnut',properties=jsonb_set(properties,'{srd521_target}',(properties->'srd521_target')||jsonb_build_object('side','ally','riding_horse',$2::jsonb)) WHERE id=$1`, horse, facts)
	c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart, EntryID: weapon.String()}, foe), 18, 5, 1)
	return c, horse
}
func mountIntent(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterMount, EntryID: entry}
}
func TestIntegrationRidingHorse(t *testing.T) {
	c, id := horseTable(t)
	ctx := engine.WithActor(context.Background(), c.actor)
	for _, choice := range []string{"ride", "dash", "move", "dismount"} {
		before := campaignSnapshot(t, c.campaign)
		preview, err := c.engine().PreviewMount(ctx, c.campaign, choice)
		c.must(err)
		if !preview.Available || preview.Encounter != nil || before != campaignSnapshot(t, c.campaign) {
			t.Fatal(choice, preview.Reason)
		}
		req := c.request(mountIntent(choice), uuid.Nil)
		if req.ExpectedRevision != preview.ExpectedRevision {
			t.Fatal("different preview")
		}
		c.rollsBack(req, nil, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
		r := c.confirm(req)
		if !sameTurnResult(r, c.confirm(req)) || strings.Contains(r.Narrative, id.String()) {
			t.Fatal(choice)
		}
		req.Intent.EntryID = "attack"
		c.refused(req, engine.ErrActionIDConflict)
		e, err := game.ReadEncounter(ctx, testPool, c.campaign)
		c.must(err)
		if e.Mount == nil || e.Mount.Horse != id || !e.Budget.Action || !e.Budget.BonusAction {
			t.Fatal(choice)
		}
		switch choice {
		case "ride":
			if e.Mount.Rider != c.actor || !e.Mount.Controlled || e.Budget.Movement != 15 || e.Mount.Budget.Movement != 60 {
				t.Fatal("ride")
			}
		case "dash":
			if e.Mount.Budget.Movement != 120 || e.Mount.Budget.Action || c.prepare(mountIntent("dodge")).Available {
				t.Fatal("dash")
			}
		case "move":
			if e.Mount.Budget.Movement != 115 {
				t.Fatal("move")
			}
		case "dismount":
			if e.Mount.Rider != uuid.Nil || e.Budget.Movement != 0 || c.prepare(mountIntent("move")).Available {
				t.Fatal("dismount")
			}
		}
	}
}

func TestIntegrationRidingHorseClaims(t *testing.T) {
	c, id := horseTable(t)
	ctx := engine.WithActor(context.Background(), c.actor)
	ride := c.request(mountIntent("ride"), uuid.Nil)
	for _, field := range []string{"willing", "appropriate_anatomy"} {
		c.exec(`UPDATE npcs SET properties=jsonb_set(properties,ARRAY['srd521_target','riding_horse',$2::text],'false') WHERE id=$1`, id, field)
		c.refused(ride, engine.ErrActionRefresh)
		if c.prepare(mountIntent("ride")).Available {
			t.Fatal(field)
		}
		c.exec(`UPDATE npcs SET properties=jsonb_set(properties,ARRAY['srd521_target','riding_horse',$2::text],'true') WHERE id=$1`, id, field)
	}
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,distance_feet}','10') WHERE id=$1`, id)
	c.refused(ride, engine.ErrActionRefresh)
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,distance_feet}','5') WHERE id=$1`, id)
	for _, bad := range []string{"attack", "ride:60", "dash", "dodge", "move", ""} {
		if c.prepare(mountIntent(bad)).Available {
			t.Fatal("accepted", bad)
		}
	}
	forged := mountIntent("ride")
	forged.Quantity = 60
	if c.prepare(forged).Available {
		t.Fatal("forged speed")
	}
	requests := []engine.PreparedAction{c.request(mountIntent("ride"), uuid.Nil), c.request(mountIntent("independent"), uuid.Nil)}
	errs := make(chan error, 2)
	for _, req := range requests {
		e := c.engine()
		go func() { _, err := e.ConfirmAction(ctx, c.campaign, req); errs <- err }()
	}
	if (<-errs == nil) == (<-errs == nil) {
		t.Fatal("one rider claim must win")
	}
	e, err := game.ReadEncounter(ctx, testPool, c.campaign)
	c.must(err)
	if e.Mount == nil || e.Mount.Horse != id || e.Mount.Rider != c.actor || e.Budget.Movement != 15 {
		t.Fatal("claim")
	}
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,hidden}','true') WHERE id=$1`, id)
	p := c.prepare(mountIntent("dismount"))
	raw, err := json.Marshal(p)
	c.must(err)
	if p.Available || strings.Contains(string(raw), "Chestnut") || strings.Contains(string(raw), id.String()) || strings.Contains(string(raw), "willing") {
		t.Fatal("hidden ally disclosed")
	}
}
func TestIntegrationRidingHorseTurns(t *testing.T) {
	for _, entry := range []string{"independent", "ride"} {
		t.Run(entry, func(t *testing.T) {
			c, id := horseTable(t)
			read := func() *combat.Encounter {
				e, err := game.ReadEncounter(context.Background(), testPool, c.campaign)
				c.must(err)
				return e
			}
			initiative := func(e *combat.Encounter) int {
				for _, a := range e.Actors {
					if a.ID == id {
						return a.Initiative
					}
				}
				t.Fatal("missing horse")
				return 0
			}
			original := initiative(read())
			c.confirm(c.request(mountIntent(entry), uuid.Nil))
			e := read()
			if entry == "ride" {
				if initiative(e) != e.Active().Initiative {
					t.Fatal("initiative")
				}
				c.confirm(c.request(mountIntent("dodge"), uuid.Nil))
				if !read().Allies()[0].Dodging {
					t.Fatal("Dodge")
				}
			} else if initiative(e) != original || c.prepare(mountIntent("move")).Available || c.prepare(mountIntent("dash")).Available {
				t.Fatal("independent mount")
			}
			c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil))
			e = read()
			if e.Round != 2 || e.Active().ID != c.actor || e.Mount.Rider != c.actor {
				t.Fatal("turn")
			}
			if entry == "ride" {
				if e.Allies()[0].Dodging || !e.Mount.Budget.Action {
					t.Fatal("reset")
				}
				c.confirm(c.request(mountIntent("disengage"), uuid.Nil))
				if !read().Mount.Budget.Disengaged {
					t.Fatal("Disengage")
				}
			}
		})
	}
}

func TestIntegrationRidingHorseHTTP(t *testing.T) {
	c, id := horseTable(t)
	call := movementHTTP(t, c)
	path := "/character/action-preview?actor_id=" + c.actor.String() + "&kind=combat-mount&entry_id=ride"
	call("GET", path+"&speed=60", "", 400)
	var p game.ActionPreview
	c.must(json.Unmarshal([]byte(call("GET", path, "", 200)), &p))
	tui, err := c.engine().PreviewMount(engine.WithActor(context.Background(), c.actor), c.campaign, "ride")
	c.must(err)
	if !p.Available || p.ExpectedRevision != tui.ExpectedRevision || p.Intent != tui.Intent || p.Costs[0].Amount != 15 {
		t.Fatal("different routes")
	}
	req := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: id}
	body, err := json.Marshal(req)
	c.must(err)
	call("POST", "/action/confirm", string(body), 409)
	req.TargetID = uuid.Nil
	body, err = json.Marshal(req)
	c.must(err)
	call("POST", "/action/confirm", string(body), 200)
	saved := campaignSnapshot(t, c.campaign)
	call("POST", "/action/confirm", string(body), 200)
	if saved != campaignSnapshot(t, c.campaign) {
		t.Fatal("replayed twice")
	}
	call("GET", "/history", "", 200)
	c.must(json.Unmarshal([]byte(call("GET", path, "", 200)), &p))
	tui, err = c.engine().PreviewMount(engine.WithActor(context.Background(), c.actor), c.campaign, "ride")
	c.must(err)
	if p.Available || tui.Available || p.Reason == "" || p.Reason != tui.Reason {
		t.Fatal("different disabled reasons")
	}
}

func TestIntegrationMountedLance(t *testing.T) {
	for _, mode := range []string{"ride", "independent"} {
		t.Run(mode, func(t *testing.T) {
			c, horse := horseTableAt(t, 10)
			c.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, c.actor)
			lance := c.item("Lance", "weapon", `{"srd521_id":"lance","mounted":true}`, true)
			attack := attackIntent(lance)
			if p := c.prepare(attack); p.Available || !strings.Contains(p.Reason, "Two-Handed") {
				t.Fatal(p.Reason)
			}
			c.confirm(c.request(mountIntent(mode), uuid.Nil))
			before := campaignSnapshot(t, c.campaign)
			p := c.prepare(attack)
			if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Lance, one hand, melee, reach 10 feet") || campaignSnapshot(t, c.campaign) != before {
				t.Fatal(p.Reason, p.Options)
			}
			e, err := game.ReadEncounter(context.Background(), testPool, c.campaign)
			c.must(err)
			if !e.RidingHorse(c.actor) || e.RidingHorse(uuid.New()) {
				t.Fatal("wrong rider")
			}
			target := e.FocusFoe().ID
			req := c.request(attack, target)
			c.confirm(c.request(mountIntent("dismount"), uuid.Nil))
			c.refused(req, engine.ErrActionRefresh)
			if c.prepare(attack).Available {
				t.Fatal("dismounted lance with shield")
			}
			c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','false') WHERE id=$1`, c.actor)
			if foot := c.prepare(attack); !foot.Available || !strings.Contains(strings.Join(foot.Options, " "), "Lance, two hands") {
				t.Fatal(foot.Reason, foot.Options)
			}
			if e.RidingHorse(horse) {
				t.Fatal("horse is not its own rider")
			}
		})
	}
}

func TestIntegrationMountedLanceAttack(t *testing.T) {
	c, horse := horseTableAt(t, 10)
	c.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, c.actor)
	lance := c.item("Lance", "weapon", `{"srd521_id":"lance"}`, true)
	attack := attackIntent(lance)
	c.confirm(c.request(mountIntent("ride"), uuid.Nil))
	e, err := game.ReadEncounter(context.Background(), testPool, c.campaign)
	c.must(err)
	req := c.request(attack, e.FocusFoe().ID)
	call := campaignActionHTTP(t, c)
	path := "/character/action-preview?actor_id=" + c.actor.String() + "&kind=martial-attack&entry_id=" + lance.String()
	call("GET", path+"&mounted=true", "", 400)
	var p game.ActionPreview
	raw := call("GET", path, "", 200)
	for _, field := range []string{horse.String(), "Chestnut", `"encounter":{`, `"riding_horse"`, `"mounted_turn"`, `"appropriate_anatomy"`, `"willing"`} {
		if strings.Contains(raw, field) {
			t.Fatalf("disclosed %s", field)
		}
	}
	c.must(json.Unmarshal([]byte(raw), &p))
	// A weapon preview, unlike a movement choice, shows the legal target's distance.
	if len(p.Targets) != 1 || p.Targets[0].ID != e.FocusFoe().ID || p.Targets[0].DistanceFeet == nil || *p.Targets[0].DistanceFeet != 10 {
		t.Fatal(p.Targets)
	}
	if !p.Available || p.ExpectedRevision != req.ExpectedRevision || !strings.Contains(strings.Join(p.Options, " "), "Lance, one hand") {
		t.Fatal(p.Reason, p.Options)
	}
	foreign, _ := horseTableAt(t, 10)
	if foreign.prepare(attack).Available {
		t.Fatal("foreign lance admitted")
	}
	c.rollsBack(req, []int{15, 7}, [2]string{"session_logs", "INSERT"})
	result := c.confirm(req, 15, 7)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	if hit.Weapon != "Lance" || hit.DamageType != "piercing" || hit.Damage != 11 || len(hit.DamageDice) != 1 || hit.DamageDice[0] != 8 || !sameTurnResult(result, c.confirm(req)) {
		t.Fatal(hit)
	}
	saved, err := game.ReadEncounter(context.Background(), testPool, c.campaign)
	c.must(err)
	if !saved.RidingHorse(c.actor) || saved.Budget.Action || saved.Mount.Horse != horse {
		t.Fatal("lost rider or failed to spend action")
	}
}

func TestIntegrationMountedLanceRevoked(t *testing.T) {
	c, horse := horseTableAt(t, 10)
	c.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, c.actor)
	lance := c.item("Lance", "weapon", `{"srd521_id":"lance"}`, true)
	c.confirm(c.request(mountIntent("independent"), uuid.Nil))
	attack := attackIntent(lance)
	e, err := game.ReadEncounter(context.Background(), testPool, c.campaign)
	c.must(err)
	req := c.request(attack, e.FocusFoe().ID)
	c.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,hidden}','true') WHERE id=$1`, horse)
	c.refused(req, engine.ErrActionRefresh)
	p := c.prepare(attack)
	raw, err := json.Marshal(p)
	c.must(err)
	if p.Available || strings.Contains(string(raw), horse.String()) || strings.Contains(string(raw), "Chestnut") || strings.Contains(string(raw), "riding_horse") {
		t.Fatal("hidden mount disclosed")
	}
}
