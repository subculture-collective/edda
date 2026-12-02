//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func (e *circleEnv) shieldIntent(slot int) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterShield, SlotLevel: slot}
}

// #1399: Shield is the caster's Reaction to a foe's hit, +5 Armor Class
// until the start of its next turn, including against the hit that waits.
// Mira has Armor Class 11 and the fixture foe's Unarmed Strike is +2, so a d20
// of 9 hits it and of 14 or more hits Armor Class 16.
func TestIntegrationShield(t *testing.T) {
	e := newCircleEnv(t, "Shield")
	e.entitle(srd521.ShieldSpell)
	e.unavailable("shield", 1, "reaction window")
	startWaveEncounter(t, e, false)
	e.unavailable("shield", 1, "reaction window")
	if p := e.prepare(e.shieldIntent(1)); p.Available || !strings.Contains(p.Reason, "No eligible reaction is pending") {
		t.Fatalf("no window: %+v", p)
	}
	// A miss opens no window.
	if turn := e.hitPlayer(3); turn.NPC[0].Outcome != "miss" || e.encounter().ShieldPending() || !e.encounter().Active().Player {
		t.Fatalf("miss: %+v", turn.NPC)
	}
	// A hit waits before any damage, with nothing spent.
	hp := e.playerHP()
	turn := e.hitPlayer(12)
	enc := e.encounter()
	if len(turn.NPC) != 0 || !enc.ShieldPending() || enc.Reaction.Pending.Shield.ArmorClass != 11 || e.playerHP() != hp || !enc.Reaction.Available {
		t.Fatalf("window: %+v %+v", turn.NPC, enc.Reaction)
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn}); p.Available || !strings.Contains(p.Reason, "Choose or decline") {
		t.Fatalf("other action: %+v", p)
	}
	if p := e.prepare(e.shieldIntent(0)); p.Available {
		t.Fatalf("no slot chosen: %+v", p)
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterReact, EntryID: "x"}); p.Available {
		t.Fatalf("opportunity attack: %+v", p)
	}
	before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
	p := e.prepare(e.shieldIntent(1))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "reaction", Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-1", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "the hit becomes a miss") || campaignSnapshot(t, e.campaign) != before || e.dice.calls != calls {
		t.Fatalf("preview: %+v", p)
	}
	// Shield: 14 against 16 is a miss, and the foe's turn ends.
	result := e.confirmTwice(e.request(e.shieldIntent(1)))
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	npc := payloadOf(t, result).NPC
	if cast.Spell != srd521.ShieldSpell || cast.SlotLevel != 1 || e.slotsLeft() != "[3, 3, 3, 3, 2, 1, 0, 0, 0]" || e.playerHP() != hp || !strings.Contains(cast.Results[0].Outcome, "Armor Class 11 to 16") {
		t.Fatalf("cast: %+v slots %s", cast, e.slotsLeft())
	}
	if len(npc) != 1 || npc[0].Outcome != "miss" || npc[0].Damage != 0 || npc[0].Shield == nil || npc[0].Shield.OutcomeBefore != "hit" || npc[0].Shield.ArmorClassAfter != 16 || !strings.Contains(result.Narrative, "The attack misses") {
		t.Fatalf("receipts: %+v", npc)
	}
	// The foe's turn ended and the caster's began, so Shield has run out and
	// the Reaction is back.
	enc = e.encounter()
	if enc.Reaction.Pending != nil || !enc.Reaction.Available || !enc.Active().Player || enc.Shielded(e.mira) || enc.ArmorBonus(e.mira) != 0 {
		t.Fatalf("after: %+v %+v", enc.Reaction, enc.TurnEffects)
	}

	// A hit that meets the new Armor Class still lands: 17 against 16. The
	// slot and Reaction are spent all the same.
	e.hitPlayer(15)
	if !e.encounter().ShieldPending() {
		t.Fatal("no second window")
	}
	if p := e.prepare(e.shieldIntent(1)); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "the hit still lands") {
		t.Fatalf("preview: %+v", p)
	}
	result = e.confirm(e.request(e.shieldIntent(1)))
	npc = payloadOf(t, result).NPC
	if len(npc) != 1 || npc[0].Outcome != "hit" || npc[0].Shield == nil || npc[0].Shield.OutcomeAfter != "hit" || e.playerHP() != hp-1 || e.slotsLeft() != "[2, 3, 3, 3, 2, 1, 0, 0, 0]" {
		t.Fatalf("still hits: %+v hp %d", npc, e.playerHP())
	}

	// Declining spends nothing and the hit lands.
	e.hitPlayer(12)
	declined := e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDecline}))
	if !strings.Contains(declined.Narrative, "Shield declined") || e.slotsLeft() != "[2, 3, 3, 3, 2, 1, 0, 0, 0]" || e.playerHP() != hp-2 || !e.encounter().Active().Player {
		t.Fatalf("decline: %s hp %d", declined.Narrative, e.playerHP())
	}

	// A live Shield raises the Armor Class the foe's next attack meets, and
	// opens no second window: 14 against 16 misses at once.
	e.mutateEncounter(func(enc *combat.Encounter) { enc.AddShield(e.mira, "held") })
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.TurnEffects {
			enc.TurnEffects[i].EndsRound = enc.Round + 5
		}
	})
	turn = e.hitPlayer(12)
	if len(turn.NPC) != 1 || turn.NPC[0].Outcome != "miss" || e.encounter().ShieldPending() {
		t.Fatalf("held shield: %+v", turn.NPC)
	}

	// With no slot left a hit opens no window.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,slots}','[0,0,0,0,0,0,0,0,0]') WHERE id=$1`, e.mira)
	if turn := e.hitPlayer(15); turn.NPC[0].Outcome != "hit" || e.encounter().ShieldPending() {
		t.Fatalf("no slot: %+v", turn.NPC)
	}
}
