//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func familiarOrder(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterOrderFamiliar, EntryID: entry}
}

func familiarStrike(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterFamiliarAttack, EntryID: entry}
}

// foeAt puts the Bandit feet away from the Warlock, with these creatures beside it.
func (f *featureTable) foeAt(feet int, near ...uuid.UUID) {
	f.t.Helper()
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Space.DistanceFeet, e.Space.Near = &feet, near
		return nil
	})
}

// A Pseudodragon stings when its Warlock says so, with the Warlock's spell save DC, and a
// command has it Bite twice (#1535, #1547, #1549).
func TestIntegrationPseudodragonFamiliar(t *testing.T) {
	f, id := chained(t, srd521.FoePseudodragon, true)
	f.refused(familiarOrder(srd521.FoeTacticScare), "has no such action")
	f.refused(familiarOrder(""), "Choose what your familiar does")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(familiarOrder(srd521.FoeSting))
	if !p.Available || len(p.Costs) != 0 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("order preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	f.replays(request, result)
	has(t, result.Narrative, "on its next turn it stings the nearest foe")
	if b := f.encounter().Budget; !b.Action || !b.BonusAction {
		t.Fatalf("an order cost %+v", b)
	}

	// Constitution 12 + 1 fails DC 14, by 1: 2d4 is 3 and 3. The printed DC 12 would
	// have held. The Poisoned Bandit then misses the Pseudodragon.
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 12, 3, 3, 2, 2)
	has(t, result.Narrative, "Constitution saving throw 13 against DC 14", "6 Poison damage", "is Poisoned for 1 hour")
	if foe := f.actor2(f.target); !foe.Has(srd521.ConditionPoisoned) || foe.Has(srd521.ConditionUnconscious) || foe.HP != 34 || f.actor2(id).Foe.Summon.Command != "" {
		t.Fatalf("stung: %+v", foe)
	}

	// Without another order it Dodges.
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 2)
	has(t, result.Narrative, "takes the Dodge action")

	// A failure by 5 or more leaves the Bandit Unconscious, and damage wakes it: two Bites
	// for one Bonus Action, the second without the Critical Hits of an Unconscious target.
	f.act(combat.EncounterOrderFamiliar, srd521.FoeSting, uuid.Nil)
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 1, 1)
	has(t, result.Narrative, "Unconscious until it takes damage")
	if foe := f.actor2(f.target); !foe.Has(srd521.ConditionUnconscious) || !foe.Prone || foe.HP != 32 {
		t.Fatalf("asleep: %+v", foe)
	}
	p = f.previewIntent(familiarCommand(srd521.SummonCommandAttackNecrotic))
	has(t, strings.Join(p.Options, " "), "two Bite attacks at +4 (necrotic damage)")
	has(t, f.roll(f.request(p, uuid.Nil)).Narrative, "it makes two Bite attacks (necrotic damage)")
	f.refused(familiarCommand(srd521.SummonCommandAttack), "bonus action already spent")
	f.refused(familiarOrder(srd521.FoeSting), "already commanded your familiar to attack")
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 15, 1, 1, 15, 15, 1, 2, 2)
	got := npcReceipts(t, result)
	if len(got) < 2 || got[0].Weapon != "Bite" || got[1].Weapon != "Bite" || got[0].Outcome != "critical-hit" || got[1].Outcome != "hit" || got[0].DamageType != "necrotic" {
		t.Fatalf("bites: %+v %s", got, result.Narrative)
	}
	if foe := f.actor2(f.target); foe.Has(srd521.ConditionUnconscious) || !foe.Has(srd521.ConditionPoisoned) {
		t.Fatalf("awake: %+v", foe)
	}
}

// Pact of the Chain's exchange (#1536): one attack of the Attack action for one attack of
// the familiar with its Reaction, without Investment.
func TestIntegrationFamiliarExchange(t *testing.T) {
	f, id := chained(t, srd521.FoeSkeleton, false)
	f.refused(familiarStrike(srd521.SummonCommandAttackRadiant), "with Investment of the Chain Master")
	f.refused(familiarStrike(""), "choose the familiar's attack")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(familiarStrike(srd521.SummonCommandAttack))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "attack-action", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("exchange preview: %+v", p)
	}
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, f.request(p, id)); err == nil {
		t.Fatal("the familiar attacked itself")
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 4}, actionStages[1:]...)
	request, result := f.races(request, 15, 4)
	f.replays(request, result)
	has(t, result.Narrative, "you forgo one attack", "attacks "+f.actor2(f.target).Name+" with its Reaction", "Shortsword: hit")
	if b := f.encounter().Budget; b.Action || !b.BonusAction || b.Attacks != 0 || !f.actor2(id).ReactionSpent || f.actor2(f.target).HP != 33 {
		t.Fatalf("after: %+v %+v", b, f.actor2(f.target))
	}
	// No second attack: neither for the Warlock nor for the familiar.
	f.refused(familiarStrike(srd521.SummonCommandAttack), "used its Reaction")
	f.refused(game.ActionIntent{Kind: combat.EncounterUnarmed}, "")

	// The Reaction is back on its next turn, where it only Dodges. After the Warlock's
	// action went to something else there is no attack to forgo.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 2)
	if f.actor2(id).ReactionSpent {
		t.Fatal("the Reaction did not come back")
	}
	f.act(combat.EncounterDodge, "", uuid.Nil)
	f.refused(familiarStrike(srd521.SummonCommandAttack), "")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 2)

	// It shoots at a foe that isn't beside it, and can't without one in range.
	f.foeAt(60)
	p = f.previewIntent(familiarStrike(srd521.SummonCommandAttack))
	has(t, strings.Join(p.Options, " "), "Shortbow")
	result = f.roll(f.request(p, f.target), 15, 4)
	has(t, result.Narrative, "Shortbow: hit")
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Budget.Action = true
		for i := range e.Actors {
			e.Actors[i].ReactionSpent = false
		}
		return nil
	})
	f.foeAt(400)
	f.refused(familiarStrike(srd521.SummonCommandAttack), "no foe that it can attack")
}

// A Quasit scares, poisons and changes its shape; the form stays after the fight.
func TestIntegrationQuasitFamiliar(t *testing.T) {
	f, id := chained(t, srd521.FoeQuasit, false)
	f.act(combat.EncounterOrderFamiliar, srd521.FoeTacticScare, uuid.Nil)
	// The Bandit's Wisdom has no modifier: 9 fails DC 10. Frightened, it attacks with
	// Disadvantage and misses, and fails the repeated save.
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 9, 2, 2, 3)
	has(t, result.Narrative, "uses Scare on", "Wisdom saving throw 9 against DC 10 fails: it is Frightened", "Scare stays on it")
	if !f.actor2(f.target).Has(srd521.ConditionFrightened) || f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties ? '`+srd521.ScareKey+`'`, id) != 1 {
		t.Fatalf("scared: %+v", f.actor2(f.target))
	}
	f.refused(familiarOrder(srd521.FoeTacticScare), "after a Long Rest")

	// Its Rend in exchange poisons.
	result = f.act(combat.EncounterFamiliarAttack, srd521.SummonCommandAttack, f.target, 15, 2)
	has(t, result.Narrative, "Rend: hit", "is Poisoned until the start of the Quasit's next turn")

	f.act(combat.EncounterOrderFamiliar, "shape-shift-toad", uuid.Nil)
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 2, 20)
	has(t, result.Narrative, "takes the form of a toad", "Scare ends on it")
	form := func(want string) {
		t.Helper()
		var got string
		f.must(testPool.QueryRow(t.Context(), `SELECT COALESCE(properties#>>'{srd521_target,foe,form}','') FROM npcs WHERE id=$1`, id).Scan(&got))
		if got != want || f.actor2(id).Foe.Foe.Form != want {
			t.Fatalf("form %q and %q, want %q", got, f.actor2(id).Foe.Foe.Form, want)
		}
	}
	form("toad")
	sceneTable{ruledTable: ruledTable{f}}.breaksOff()
	f.act(combat.EncounterStart, "", f.target, 18, 1, 10)
	form("toad")
	f.refused(familiarOrder("shape-shift-toad"), "already has that form")
	f.refused(familiarOrder(srd521.FoeTacticScare), "after a Long Rest")
	f.act(combat.EncounterOrderFamiliar, "shape-shift-true", uuid.Nil)
	f.foeAt(30, id)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)
	form("")
}

// A Sprite reads a heart, turns invisible and shoots its bow, which charms.
func TestIntegrationSpriteFamiliar(t *testing.T) {
	f, id := chained(t, srd521.FoeSprite, true)
	f.act(combat.EncounterOrderFamiliar, srd521.FoeTacticHeartSight, uuid.Nil)
	// 13 fails the Warlock's DC 14.
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 13, 2)
	has(t, result.Narrative, "looks into the heart of", "against DC 14 fails: it reads the emotions and alignment (Neutral) and tells you")
	if f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties ? '`+srd521.HeartSightKey+`'`, id) != 1 {
		t.Fatal("the Sprite learned nothing")
	}
	f.refused(familiarOrder(srd521.FoeTacticHeartSight), "already used Heart Sight")

	f.act(combat.EncounterOrderFamiliar, srd521.FoeTacticInvisibility, uuid.Nil)
	// The Bandit attacks what it can't see with Disadvantage.
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 15)
	has(t, result.Narrative, "casts Invisibility on itself")
	if f.actor2(id).FoeInvisibility == nil {
		t.Fatal("not invisible")
	}
	f.refused(familiarOrder(srd521.FoeTacticInvisibility), "already invisible")

	// Its shot has Advantage, charms the Bandit and ends the Invisibility.
	f.foeAt(40)
	p := f.previewIntent(familiarStrike(srd521.SummonCommandAttackRadiant))
	has(t, strings.Join(p.Options, " "), "Enchanting Bow at +6 (radiant damage)")
	result = f.roll(f.request(p, f.target), 9, 15)
	has(t, result.Narrative, "Enchanting Bow: hit", "is Charmed until the start of the Sprite's next turn")
	if f.actor2(id).FoeInvisibility != nil || !f.actor2(f.target).Has(srd521.ConditionCharmed) {
		t.Fatalf("after the shot: %+v", f.actor2(id))
	}
}

// An Imp in a rat's form is slow, keeps its Sting and flies again in its true form.
func TestIntegrationImpFamiliar(t *testing.T) {
	f, id := chained(t, srd521.FoeImp, false)
	f.act(combat.EncounterOrderFamiliar, "shape-shift-rat", uuid.Nil)
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 2).Narrative, "takes the form of a rat (")
	if imp := f.actor2(id); imp.Foe.Foe.Form != "rat" {
		t.Fatalf("form: %+v", imp.Foe.Foe)
	}
	has(t, f.act(combat.EncounterFamiliarAttack, srd521.SummonCommandAttack, f.target, 15, 2, 1, 1).Narrative, "Sting: hit", "5 piercing + 2 poison")

	f.act(combat.EncounterOrderFamiliar, "shape-shift-true", uuid.Nil)
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 2).Narrative, "returns to its true form")
	f.act(combat.EncounterOrderFamiliar, srd521.FoeTacticInvisibility, uuid.Nil)
	has(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 1).Narrative, "casts Invisibility on itself")
	if imp := f.actor2(id); imp.Foe.Foe.Form != "" || imp.FoeInvisibility == nil {
		t.Fatalf("true form: %+v %+v", imp.Foe.Foe, imp.FoeInvisibility)
	}
}
