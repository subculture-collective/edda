//go:build integration

package handlers_test

import (
	"encoding/json"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

func TestIntegrationNPCMixedBiteIsOneFortitudeEvent(t *testing.T) {
	cases := []struct {
		name, slug, resisted, exception string
		faces                           []int
		damage, dc, calls               int
	}{
		{"ordinary", srd521.FoeGhast, "", "", []int{18, 3, 2, 2, 10, 10}, 10, 15, 5},
		{"Piercing resistance", srd521.FoeGhast, "piercing", "", []int{18, 3, 2, 2, 8}, 7, 12, 5},
		{"critical bypass", srd521.FoeGhast, "", "Critical Hit", []int{20, 2, 2, 1, 1, 1, 1}, 11, 0, 7},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			testNPCMixedBite(t, c.slug, c.resisted, c.exception, c.faces, c.damage, c.dc, c.calls)
		})
	}
}

func testNPCMixedBite(t *testing.T, slug, resisted, exception string, faces []int, damage, dc, calls int) {
	e := newCircleEnv(t, "Allied Ghast bites a roster Zombie")
	zombie := e.creature("Zombie", 6, 30, "none")
	ghast := e.creature("Allied Ghast", 36, 30, "none")
	bind := func(id uuid.UUID, slug string, ally bool, other uuid.UUID) {
		var facts map[string]any
		e.must(json.Unmarshal([]byte(rosterRuling(t, e.mira, slug, 30)), &facts))
		facts["encounter_group"] = "mixed-bite"
		facts["within_5_feet"] = []uuid.UUID{other}
		if ally {
			facts["side"] = "ally"
		}
		e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, id, e.encode(facts))
	}
	bind(zombie, srd521.FoeZombie, false, ghast)
	bind(ghast, slug, true, zombie)
	if resisted != "" {
		src := []srd521.ResistanceSource{{ID: "mixed-bite-test", DamageType: resisted, Name: "Ruled Piercing Resistance", Origin: "fixture", Ends: "never"}}
		e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_resistances}',$2::jsonb) WHERE id=$1`, zombie, e.encode(src))
	}
	e.dice.queue = []int{18, 1, 15}
	e.confirm(e.request(game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}, zombie))
	if len(e.encounter().Allies()) != 1 || !e.encounter().Active().Player {
		t.Fatal("qualified allied initiative missing")
	}
	// Bite: d20 18, d8 3 + 3 Piercing, and 2+2 Necrotic. The Zombie's 10+3
	// misses DC 15 for one 10-damage hit, but would beat DC 11 for Piercing.
	e.dice.queue = faces
	before := e.dice.calls
	q := e.request(game.ActionIntent{Kind: combat.EncounterEndTurn, ActorID: e.mira})
	result := e.confirmTwice(q)
	var p struct {
		Fortitudes []*srd521.UndeadFortitudeReceipt `json:"foe_fortitude"`
	}
	e.must(json.Unmarshal(result.AppliedToolCalls[0].Result, &p))
	hits := payloadOf(t, result).NPC
	if len(p.Fortitudes) != 1 || p.Fortitudes[0].DC != dc || p.Fortitudes[0].Damage != damage || p.Fortitudes[0].Exception != exception || p.Fortitudes[0].Survived || e.npcHP(zombie) != 0 || e.dice.calls-before != calls || len(hits) != 1 || hits[0].TargetID != zombie.String() || hits[0].Damage != damage {
		t.Fatalf("expected one grouped Bite, got hits %+v fortitude %s hp %d dice %d: %s", hits, e.encode(p.Fortitudes), e.npcHP(zombie), e.dice.calls-before, result.Narrative)
	}
	if resisted != "" && (hits[0].Resistance == nil || hits[0].Resistance.Before != 10 || hits[0].Resistance.After != damage || len(hits[0].Resistance.Applied) != 1 || hits[0].Resistance.Applied[0].DamageType != resisted) {
		t.Fatalf("component-specific mitigation lost: %+v", hits[0].Resistance)
	}
}
