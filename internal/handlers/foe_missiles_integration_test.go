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

// #2349 F03, F04: a Night Hag 30 feet away casts Magic Missile (level 4, six darts)
// at Mira. Shield keeps her from all of it.
func TestIntegrationShieldAgainstMagicMissile(t *testing.T) {
	e := newCircleEnv(t, "Shield against darts")
	e.entitle(srd521.ShieldSpell, srd521.CounterspellSpell, srd521.ShieldOfFaithSpell)
	hag := e.startRoster("Hag", "night-hag", 112, 30)
	shown := strings.Join(e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn}).Options, " ")
	has(t, shown, "casts Magic Missile at Mira", "6 darts", "Shield")
	hp := e.playerHP()
	turn, story := e.turnWith(3)
	enc := e.encounter()
	if len(turn.NPC) != 0 || !enc.FoeSpellPending() || *enc.Reaction.Pending.FoeSpell != (combat.FoeSpellTrigger{Spell: srd521.MagicMissileSpell, Shield: true, Level: 4}) || enc.Reaction.Pending.TargetID != hag || e.playerHP() != hp {
		t.Fatalf("window: %+v; %s", enc.Reaction, story)
	}
	has(t, story, "Hag is casting Magic Missile at you. Cast Shield or Counterspell or decline")
	p := e.prepare(e.shieldIntent(1))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "reaction", Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-1", Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	has(t, strings.Join(p.Options, " "), "6 darts", "you take no damage from Magic Missile", "+5 Armor Class")
	calls := e.dice.calls
	result := e.confirmTwice(e.request(e.shieldIntent(1)))
	has(t, result.Narrative, "no damage from Magic Missile and +5 Armor Class", "Mira takes no damage from them (Shield).")
	if e.dice.calls != calls || e.playerHP() != hp || e.slotsLeft() != "[3, 3, 3, 3, 2, 1, 0, 0, 0]" || !e.encounter().Active().Player || e.encounter().DistanceTo(hag) != 30 {
		t.Fatalf("Shield: %d Hit Points lost, slots %s, %d dice; %s", hp-e.playerHP(), e.slotsLeft(), e.dice.calls-calls, result.Narrative)
	}

	// Declined, six darts of 3 + 1 each deal 24 Force damage at once: one save for
	// Mira's Concentration, against half of it.
	e.cast(srd521.ShieldOfFaithSpell, 1, e.mira)
	e.turnWith(3)
	e.dice.queue = []int{3, 3, 3, 3, 3, 3, 1}
	declined := e.confirmTwice(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDecline}))
	e.dice.queue = nil
	has(t, declined.Narrative, "Shield or Counterspell declined.", "Mira takes 24 Force damage (6d4 [3 3 3 3 3 3] + 6).", "Concentration lost after damage.")
	if e.playerHP() != hp-24 || e.concentrating() != "" || strings.Count(declined.Narrative, "Concentration") != 1 {
		t.Fatalf("declined: %d Hit Points lost; %s", hp-e.playerHP(), declined.Narrative)
	}
}

// A Counterspell stops the darts when the hag fails its save. Magic Resistance gives it
// Advantage: it rolls two dice.
func TestIntegrationCounterspellAgainstMagicMissile(t *testing.T) {
	for _, x := range []struct {
		name string
		dice []int
		lost int
		says string
	}{
		{"fails", []int{3, 11}, 0, "fails (d20 11 +3 = 14 against DC 15; the other d20 was 3, Magic Resistance"},
		{"succeeds", []int{12, 3, 1, 1, 1, 1, 1, 1}, 12, "succeeds (d20 12 +3 = 15 against DC 15"},
	} {
		e := newCircleEnv(t, "Counterspell "+x.name)
		e.entitle(srd521.CounterspellSpell)
		e.startRoster("Hag", "night-hag", 112, 30)
		hp := e.playerHP()
		if _, story := e.turnWith(3); !strings.Contains(story, "Cast Counterspell or decline") {
			t.Fatal(story)
		}
		if p := e.prepare(e.shieldIntent(1)); p.Available {
			t.Fatalf("Shield without the spell: %+v", p)
		}
		has(t, strings.Join(e.prepare(e.counterspell(3)).Options, " "), "its Action is wasted")
		e.dice.queue = x.dice
		result := e.confirm(e.request(e.counterspell(3)))
		has(t, result.Narrative, x.says)
		if len(e.dice.queue) != 0 || e.playerHP() != hp-x.lost || e.slotsLeft() != "[4, 3, 2, 3, 2, 1, 0, 0, 0]" || !e.encounter().Active().Player {
			t.Fatalf("%s: %d Hit Points lost, dice left %v; %s", x.name, hp-e.playerHP(), e.dice.queue, result.Narrative)
		}
	}
}

// Without an answer the darts strike at once; a Brooch of Shielding keeps their damage
// away, and the hag then comes with its claws. Within reach it claws anyway.
func TestIntegrationMagicMissileWithoutAnAnswer(t *testing.T) {
	e := newCircleEnv(t, "Darts")
	hag := e.startRoster("Hag", "night-hag", 112, 30)
	hp := e.playerHP()
	_, story := e.turnWith(2)
	has(t, story, "Hag casts Magic Missile at Mira (Action): 6 darts. Mira takes 18 Force damage")
	if e.playerHP() != hp-18 || !e.encounter().Active().Player || e.encounter().DistanceTo(hag) != 30 {
		t.Fatalf("darts: %s", story)
	}
	e.wears(srd521.BroochOfShieldingID, true)
	_, story = e.turnWith(2)
	has(t, story, "Mira takes no damage from them (Brooch of Shielding).")
	turn, story := e.turnWith(1)
	if strings.Contains(story, "Magic Missile") || len(turn.NPC) != 2 || turn.NPC[0].Weapon != "Claw" || e.playerHP() != hp-18 {
		t.Fatalf("claws: %+v; %s", turn.NPC, story)
	}

	e = newCircleEnv(t, "Claws")
	e.startRoster("Hag", "night-hag", 112, 5)
	if turn, story := e.turnWith(1); strings.Contains(story, "Magic Missile") || len(turn.NPC) != 2 {
		t.Fatalf("beside her: %+v; %s", turn.NPC, story)
	}
}

// The damage of the darts can be answered with Hellish Rebuke, after which the hag's
// turn is over.
func TestIntegrationHellishRebukeAfterMagicMissile(t *testing.T) {
	for _, answer := range []bool{true, false} {
		e := newWarlockEnv(t, "Rebuke the darts", warlockOptions{level: 5, charisma: 16}, srd521.HellishRebukeSpell)
		hag := e.startRoster("Hag", "night-hag", 112, 30)
		hp := e.playerHP()
		_, story := e.turnWith(1)
		enc := e.encounter()
		if !enc.DamagedPending() || !enc.Reaction.Pending.Damaged.Rebuke || enc.Reaction.Pending.Damaged.Taken != 12 || e.playerHP() != hp-12 || enc.Active().ID != hag {
			t.Fatalf("window: %+v; %s", enc.Reaction.Pending, story)
		}
		has(t, story, "You took 12 force damage from Hag. Answer it with Hellish Rebuke")
		intent := e.rebuke(3)
		if !answer {
			intent = game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDecline}
		}
		result := e.confirmTwice(e.request(intent))
		if hurt := e.npcHP(hag) < 112; hurt != answer || e.playerHP() != hp-12 || !e.encounter().Active().Player || strings.Contains(result.Narrative, "Claw") {
			t.Fatalf("answered %v: %s", answer, result.Narrative)
		}
	}
}

// A creature that fails Sanctuary's save loses the damaging spell it casts at its bearer.
// Hold Person deals no damage, so Sanctuary doesn't stop it.
func TestIntegrationSanctuaryAgainstFoeSpells(t *testing.T) {
	for block, stopped := range map[string]bool{"night-hag": true, "cultist-fanatic": false} {
		s := travelTable(t, "cleric", srd521.SanctuarySpell)
		s.refill()
		s.roll(s.request(s.previewIntent(castIntent(srd521.SanctuarySpell, 1)), s.actor))
		hp := s.myHP()
		story := s.against(30, map[string]string{"Bram": block})
		if s.myHP() != hp || !s.encounter().Active().Player || s.encounter().Reaction.Pending != nil {
			t.Fatalf("%s: %d Hit Points lost; %s", block, hp-s.myHP(), story)
		}
		if stopped {
			has(t, story, "Bram casts Magic Missile at you. Sanctuary: Wisdom saving throw 4", "Bram loses the spell.")
			continue
		}
		has(t, story, "Bram casts Hold Person on ")
		if strings.Contains(story, "Sanctuary") {
			t.Fatal(story)
		}
	}
}
