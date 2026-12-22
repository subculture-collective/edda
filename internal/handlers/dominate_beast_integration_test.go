//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// dominateBeast is a Ranger facing a rival ruled to be a Beast, ruled not one
// (false), or with no statement (nil).
func dominateBeast(t *testing.T, name string, beast *bool) (*circleEnv, uuid.UUID) {
	t.Helper()
	e := newRangerEnv(t, name, srd521.DominateBeastSpell, "starry-wisp")
	rival := startWaveEncounter(t, e, false)
	if beast != nil {
		e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,beast}',$2::jsonb) WHERE id=$1`, rival, e.encode(*beast))
	}
	return e, rival
}

// #1047: Dominate Beast. Only a creature ruled a Beast is charmed, it saves
// with Advantage in a fight, and it repeats the save each time it takes damage.
func TestIntegrationDominateBeastCharm(t *testing.T) {
	yes, no := true, false
	t.Run("an unstated creature is not offered", func(t *testing.T) {
		e, rival := dominateBeast(t, "Dominate unstated", nil)
		p := e.prepare(e.spell(srd521.DominateBeastSpell, 4))
		if p.Available || len(p.Targets) != 0 {
			t.Fatalf("rival %s", rival)
		}
		if len(e.encounter().Afflictions) != 0 {
			t.Fatalf("offered %+v", p)
		}
	})
	t.Run("a creature ruled not a Beast spends the slot and seems to save", func(t *testing.T) {
		e, rival := dominateBeast(t, "Dominate non-Beast", &no)
		r := e.cast(srd521.DominateBeastSpell, 4, rival)
		if !strings.Contains(r.Results[0].Outcome, "no effect") || len(e.encounter().Afflictions) != 0 || e.actorOf(rival).HasFromSource(srd521.ConditionCharmed, srd521.DominateBeastSource) {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("Advantage saves it", func(t *testing.T) {
		e, rival := dominateBeast(t, "Dominate resisted", &yes)
		e.dice.queue = []int{2, 19}
		r := e.cast(srd521.DominateBeastSpell, 4, rival)
		if !strings.Contains(r.Results[0].Outcome, "no effect") || len(e.encounter().Afflictions) != 0 {
			t.Fatalf("%+v", r)
		}
	})
	t.Run("charm, then damage saves", func(t *testing.T) {
		e, rival := dominateBeast(t, "Dominate charm", &yes)
		req := e.request(e.spell(srd521.DominateBeastSpell, 4), rival)
		first := e.confirm(req)
		if !sameTurnResult(first, e.confirm(req)) {
			t.Fatal("the retry returned another receipt")
		}
		enc := e.encounter()
		if len(enc.Afflictions) != 1 || enc.Afflictions[0].DamageSave != "wisdom" || !e.actorOf(rival).HasFromSource(srd521.ConditionCharmed, srd521.DominateBeastSource) || e.concentrating() != srd521.DominateBeastSpell {
			t.Fatalf("%+v", enc.Afflictions)
		}
		// No save at the end of its turn: only damage repeats it.
		if p := e.endTurnWith(19); len(p.Saves) != 0 || len(e.encounter().Afflictions) != 1 {
			t.Fatalf("turn end %+v", p.Saves)
		}
		damage := func(save int) []srd521.AreaSaveReceipt {
			e.dice.queue = []int{18, 18, 4, 4, 4, save, save} // two d20s (in melee), 3d8, two d20s
			p := payloadOf(t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: e.spell("starry-wisp", 0).Kind, EntryID: e.spell("starry-wisp", 0).EntryID}, rival)))
			return p.Saves
		}
		saves := damage(2)
		if len(saves) != 1 || saves[0].Trigger != "damage" || saves[0].Success || len(e.encounter().Afflictions) != 1 || e.encounter().Afflictions[0].Damaged {
			t.Fatalf("failed save %+v", saves)
		}
		e.endTurnWith(3)
		saves = damage(19)
		if len(saves) != 1 || !saves[0].Success || len(e.encounter().Afflictions) != 0 || e.actorOf(rival).HasFromSource(srd521.ConditionCharmed, srd521.DominateBeastSource) {
			t.Fatalf("passed save %+v", saves)
		}
	})
}
