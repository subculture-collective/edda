//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// fly records the trusted fact that Mira is flying.
func (e *circleEnv) fly(flight string) {
	e.t.Helper()
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_flight}',$2::jsonb),updated_at=clock_timestamp() WHERE id=$1`, e.mira, flight)
}

// flightState is the declared fall's height and whether Mira still flies.
func (e *circleEnv) flightState() string {
	e.t.Helper()
	return e.scalar(`SELECT concat_ws(' ',stats#>>'{srd521_fall,height_feet}',CASE WHEN stats ? 'srd521_flight' THEN 'flying' END) FROM player_characters WHERE id=$1`, e.mira)
}

const flying30 = `{"height_feet":30,"landing":"solid","fly_speed":60}`

// #2062: dropping Prone grounds a flying character in the same confirmation,
// which declares one fall. Hovering keeps it aloft and Prone, and a flight of
// unknown height starts nothing.
func TestIntegrationFlyingFallFromProne(t *testing.T) {
	drop := game.ActionIntent{Kind: combat.EncounterDropProne}
	for _, tc := range []struct{ name, flight, want string }{
		{name: "falls", flight: flying30, want: "30"},
		{name: "hovers", flight: `{"height_feet":30,"landing":"solid","fly_speed":60,"hover":true}`, want: "flying"},
		{name: "unknown height", flight: `{"fly_speed":60}`, want: "flying"},
		{name: "on the ground"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCircleEnv(t, "Flying "+tc.name)
			e.startRoster("Wight", srd521.FoeWight, 82, 30)
			if tc.flight != "" {
				e.fly(tc.flight)
			}
			drop.ActorID = e.mira
			before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
			p := e.prepare(drop)
			options := strings.Join(p.Options, " ")
			if warned, unknown := strings.Contains(options, "30-foot fall"), strings.Contains(options, srd521.UnknownFlightReason); !p.Available || warned != (tc.name == "falls") || unknown != (tc.name == "unknown height") || campaignSnapshot(t, e.campaign) != before {
				t.Fatalf("preview %+v", p)
			}
			req := e.request(drop)
			if tc.name == "falls" {
				for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
					restore := rejectWrite(t, stage[0], stage[1])
					_, err := e.engine().ConfirmAction(t.Context(), e.campaign, req)
					restore()
					if err == nil || campaignSnapshot(t, e.campaign) != before {
						t.Fatalf("rollback %v: %v", stage, err)
					}
				}
			}
			result := e.confirmTwice(req)
			if got := e.flightState(); got != tc.want || !e.mira2().Conditions.IsProne() || e.dice.calls != calls {
				t.Fatalf("state %q prone %t: %s", got, e.mira2().Conditions.IsProne(), result.Narrative)
			}
			if fell := strings.Contains(result.Narrative, "you fall 30 feet"); fell != (tc.want == "30") {
				t.Fatalf("notice: %s", result.Narrative)
			}
			if unknown := strings.Contains(result.Narrative, srd521.UnknownFlightReason); unknown != (tc.name == "unknown height") {
				t.Fatalf("unknown height: %s", result.Narrative)
			}
			// A later action starts no second fall.
			id := e.scalar(`SELECT COALESCE(stats#>>'{srd521_fall,id}','') FROM player_characters WHERE id=$1`, e.mira)
			e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStand}))
			if after := e.scalar(`SELECT COALESCE(stats#>>'{srd521_fall,id}','') FROM player_characters WHERE id=$1`, e.mira); after != id {
				t.Fatalf("second fall %q after %q", after, id)
			}
		})
	}
}

// #2062: the Ghast's Claw paralyzes, which incapacitates, so a flying character
// falls on the Ghast's turn.
func TestIntegrationFlyingFallFromIncapacitated(t *testing.T) {
	e := newCircleEnv(t, "Flying paralyzed")
	foe := e.placeStenchGhast("Ghast", 5, "")
	e.dice.queue = []int{18, 1, 20}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, foe))
	e.fly(flying30)
	result, _ := e.endWith(15, 4, 3, 4)
	if got := e.flightState(); got != "30" || !strings.Contains(result.Narrative, "stay aloft with Incapacitated") {
		t.Fatalf("state %q: %s", got, result.Narrative)
	}
}

// #2062: a Grappled or Restrained instance in the encounter makes the Fly Speed
// 0, whatever the Speed is, so the action that commits it starts one fall.
func TestIntegrationFlyingFallFromSpeedZero(t *testing.T) {
	for _, tc := range []struct {
		name, flight, want string
		instance           srd521.ConditionInstance
	}{
		{"Grappled", flying30, "30", srd521.ConditionInstance{Condition: srd521.ConditionGrappled, Hand: srd521.GrappleHandMain, ReachFeet: 5, EscapeDC: 30}},
		{"Grappled hovering", `{"height_feet":30,"landing":"solid","fly_speed":60,"hover":true}`, "flying", srd521.ConditionInstance{Condition: srd521.ConditionGrappled, Hand: srd521.GrappleHandMain, ReachFeet: 5, EscapeDC: 30}},
		{"Restrained", flying30, "30", srd521.ConditionInstance{Condition: srd521.ConditionRestrained}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCircleEnv(t, "Flying "+tc.name)
			foe := e.startRoster("Wight", srd521.FoeWight, 82, 5)
			e.fly(tc.flight)
			tc.instance.ID, tc.instance.Source = "hold", conditionTestSource
			if tc.instance.Condition == srd521.ConditionGrappled {
				tc.instance.Creator = foe.String()
			}
			e.mutateEncounter(func(enc *combat.Encounter) {
				for i := range enc.Actors {
					if enc.Actors[i].Player {
						enc.Actors[i].Speed = 40 // a +10 bonus changes nothing
						enc.Actors[i].Instances = append(enc.Actors[i].Instances, tc.instance)
					}
				}
				enc.ResetBudget()
			})
			result := e.confirmTwice(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDodge}))
			if got := e.flightState(); got != tc.want || strings.Contains(result.Narrative, "a Fly Speed of 0: you fall 30 feet") != (tc.want == "30") {
				t.Fatalf("state %q: %s", got, result.Narrative)
			}
			if !e.mira2().Has(tc.instance.Condition) {
				t.Fatal("the fall ended the condition")
			}
		})
	}
}

// #2062, #2064: Exhaustion level 4 takes 20 feet from a Fly Speed. From 20 the
// character falls, and the declared fall owns the damage and the landing; from
// 30, or hovering, it stays aloft.
func TestIntegrationFlyingFallFromExhaustion(t *testing.T) {
	for _, tc := range []struct{ name, flight, want string }{
		{"Fly Speed 20", `{"height_feet":30,"landing":"solid","fly_speed":20}`, "30"},
		{"Fly Speed 30", `{"height_feet":30,"landing":"solid","fly_speed":30}`, "flying"},
		{"hover", `{"height_feet":30,"landing":"solid","fly_speed":20,"hover":true}`, "flying"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCircleEnv(t, "Exhausted "+tc.name)
			e.fly(tc.flight)
			for _, id := range []string{"a", "b", "c", "d"} {
				e.gainExhaustion(id)
			}
			if got := e.flightState(); got != tc.want {
				t.Fatalf("state %q, want %q", got, tc.want)
			}
			if tc.want != "30" {
				return
			}
			// The declared fall (#147) rolls 3d6 and leaves Prone.
			hp := e.playerHP()
			fall := e.scalar(`SELECT stats#>>'{srd521_fall,id}' FROM player_characters WHERE id=$1`, e.mira)
			e.dice.queue = []int{2, 3, 4}
			e.confirmTwice(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.FallResolve, EntryID: fall}))
			if !slices.Equal([]int{e.playerHP(), len(e.dice.queue)}, []int{hp - 9, 0}) || e.scalar(`SELECT stats#>>'{srd521_conditions,prone}' FROM player_characters WHERE id=$1`, e.mira) != "true" {
				t.Fatalf("landing: hp %d from %d", e.playerHP(), hp)
			}
		})
	}
}

// gainExhaustion adds one Exhaustion level through the trusted adapter.
func (e *circleEnv) gainExhaustion(id string) {
	e.t.Helper()
	ctx := e.t.Context()
	tx, err := testPool.Begin(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := engine.GainExhaustion(ctx, tx, e.campaign, e.mira, nil, srd521.ExhaustionLevel{ID: id, Source: "srd-5.2.1:content/rules-glossary/dehydration"}, 28800); err != nil {
		e.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		e.t.Fatal(err)
	}
}
