//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

// #1510: Fiendish Vigor casts False Life on the Warlock at level 1 without a
// slot, each die at its maximum; the spell can't be cast any other way.
func TestIntegrationFiendishVigorCastsFalseLifeAtItsMaximum(t *testing.T) {
	e := newWarlockEnv(t, "Fiendish Vigor", warlockOptions{level: 5, charisma: 16, invocations: []string{"fiendish-vigor"}}, "charm-person")
	e.unavailable("false-life", 3, "Fiendish Vigor")
	e.unavailable("false-life:vigor", 3, "level 1")
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("false-life:vigor", 1))
	if !p.Available || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 || strings.Contains(e.encode(p.Costs), "spell-slot") {
		t.Fatalf("preview: %+v", p)
	}
	cast := e.cast("false-life:vigor", 1, e.mira)
	// 2d4 at its maximum is 8, plus 4; the dice show 3 here, so a roll would be 10.
	if cast.Total != 12 || cast.SlotLevel != 1 || e.tempHP(e.mira) != "12" || e.warlockLedger().PactSlotsSpent != 0 || len(cast.Dice) != 2 || cast.Dice[0] != 4 || cast.Dice[1] != 4 {
		t.Fatalf("cast: %+v temp=%s ledger=%+v", cast, e.tempHP(e.mira), e.warlockLedger())
	}
}

// #1509: Eldritch Spear adds 30 feet for each Warlock level to the range of the
// cantrip it chose: Eldritch Blast reaches 120 + 150 feet at Warlock 5.
func TestIntegrationEldritchSpearExtendsTheChosenCantripsRange(t *testing.T) {
	spear := newWarlockEnv(t, "Eldritch Spear", warlockOptions{level: 5, charisma: 16, invocations: []string{"eldritch-spear:eldritch-blast"}}, "eldritch-blast", "chill-touch")
	far := spear.creature("Far ghoul", 200, 250, "none")
	beyond := spear.creature("Beyond ghoul", 200, 271, "none")
	reach := func(e *circleEnv, spell string) []string {
		var names []string
		for _, target := range e.prepare(e.spell(spell, 0)).Targets {
			names = append(names, strings.TrimSuffix(target.Label, " (known creature)"))
		}
		return names
	}
	if got := reach(spear, "eldritch-blast"); len(got) != 1 || got[0] != "Far ghoul" {
		t.Fatalf("with the invocation: %v (%v %v)", got, far, beyond)
	}
	// Another cantrip keeps its own range.
	if got := reach(spear, "chill-touch"); len(got) != 0 {
		t.Fatalf("Chill Touch: %v", got)
	}
	plain := newWarlockEnv(t, "No Spear", warlockOptions{level: 5, charisma: 16}, "eldritch-blast")
	plain.creature("Far ghoul", 200, 250, "none")
	if got := reach(plain, "eldritch-blast"); len(got) != 0 {
		t.Fatalf("without the invocation: %v", got)
	}
}

// #1525: a hit with the cantrip Repelling Blast chose pushes a Large or smaller
// creature up to 10 feet straight away; a Huge one stays.
func TestIntegrationRepellingBlastPushesALargeOrSmallerCreature(t *testing.T) {
	for size, pushed := range map[string]bool{"large": true, "huge": false} {
		e := newWarlockEnv(t, "Repelling Blast "+size, warlockOptions{level: 5, charisma: 16, invocations: []string{"repelling-blast:eldritch-blast"}}, "eldritch-blast", "poison-spray")
		rival := startWaveEncounter(t, e, false)
		e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,size}',to_jsonb($2::text)) WHERE id=$1`, rival, size)
		distance := func() int { return *e.encounter().Space.DistanceFeet }
		before := distance()
		e.dice.face = 15
		cast := e.cast("eldritch-blast", 0, rival, rival)
		e.dice.face = 3
		out := cast.Results[0].Outcome
		if pushed {
			if distance() != before+20 || !strings.Contains(out, "Repelling Blast pushes it 10 feet") {
				t.Fatalf("%s: distance %d -> %d: %+v", size, before, distance(), cast.Results)
			}
		} else if distance() != before || !strings.Contains(out, "can't push a creature of its size") {
			t.Fatalf("%s: distance %d -> %d: %+v", size, before, distance(), cast.Results)
		}
		// A miss pushes nothing, and another cantrip isn't Repelling Blast's.
		e.endTurnWith(3)
		at := distance()
		e.dice.face = 1
		miss := e.cast("eldritch-blast", 0, rival, rival)
		e.endTurnWith(3)
		e.dice.face = 15
		touch := e.cast("poison-spray", 0, rival)
		e.dice.face = 3
		if distance() != at+0 || strings.Contains(e.encode(miss.Results), "Repelling") || strings.Contains(e.encode(touch.Results), "Repelling") {
			t.Fatalf("%s: distance %d -> %d: %+v %+v", size, at, distance(), miss.Results, touch.Results)
		}
	}
}

// #1507: a Warlock with Eldritch Mind keeps its Hex through a bite that breaks another's
// Concentration, because it rolls the Constitution save with Advantage.
func TestIntegrationEldritchMindKeepsConcentration(t *testing.T) {
	concentrates := func(f *featureTable) string {
		if c := f.concentrationOf(); c != nil {
			return c.Spell
		}
		return ""
	}
	bitten := func(invocations []string, save ...int) (*featureTable, *engine.TurnResult) {
		f := newWarlockTable(t, 5, map[string]any{"invocations": invocations}, "hex")
		f.spellWolf(5)
		p := f.previewIntent(castIntent("hex:wisdom", 3))
		f.roll(f.request(p, f.target))
		if concentrates(f) != "hex" {
			t.Fatalf("concentrating on %q", concentrates(f))
		}
		// The bite hits for 6 + 2; the save against DC 10 follows.
		end := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
		return f, f.roll(end, append([]int{15, 6}, save...)...)
	}
	f, result := bitten([]string{"eldritch-mind"}, 2, 19)
	if concentrates(f) != "hex" || !strings.Contains(result.Narrative, "Concentration maintained after damage.") {
		t.Fatalf("with Eldritch Mind: %q %s", concentrates(f), result.Narrative)
	}
	f, result = bitten([]string{"fiendish-vigor"}, 2)
	if concentrates(f) != "" {
		t.Fatalf("without it: %q %s", concentrates(f), result.Narrative)
	}
}
