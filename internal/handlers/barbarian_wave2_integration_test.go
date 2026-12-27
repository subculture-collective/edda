//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (f *featureTable) campaignClock() int {
	return f.number(`SELECT COALESCE((SELECT (day-1)*86400+hour*3600+minute*60+second FROM campaign_time WHERE campaign_id=$1),28800)`, f.campaign)
}

func TestIntegrationFeatureLongRest(t *testing.T) {
	f := newFeatureTable(t, "barbarian7")
	f.exec(`UPDATE player_characters SET hp=40,stats=jsonb_set(jsonb_set(stats,'{srd521,features,rage_spent}','3'),'{srd521,hit_dice}','2') WHERE id=$1`, f.actor)
	for _, entry := range []string{"resumed-0", "stopped-after-8", "hit-dice-1"} {
		if p := f.previewIntent(game.ActionIntent{Kind: srd521.LongRest, EntryID: entry}); p.Available {
			t.Fatalf("%s: %+v", entry, p)
		}
	}

	// Stopped after two hours: a Short Rest's benefits, one Rage use.
	clock := f.campaignClock()
	stopped := receiptAs[srd521.EffectReceipt](t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest, EntryID: "stopped-after-2"}), uuid.Nil)))
	if stopped.TimeAfter != clock+2*3600 || f.hp() != 40 || stopped.HitDiceAfter != 2 || f.rageSpent() != 2 || stopped.Recharge.Event != srd521.RestCompleted {
		t.Fatalf("stopped: %+v", stopped)
	}

	// The full rest: preview writes nothing; confirmation rolls back on each
	// failed write, applies once under a race and replays.
	rest := game.ActionIntent{Kind: srd521.LongRest, EntryID: "resumed-1"}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(rest)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "9 hours") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	clock = f.campaignClock()
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, append(actionStages, [2]string{"campaign_time", "UPDATE"})...)
	request, result := f.races(request)
	effect := receiptAs[srd521.EffectReceipt](t, result)
	if effect.TimeAfter != clock+9*3600 || effect.Resumed != 1 || f.hp() != 68 || effect.HitDiceAfter != 7 || f.rageSpent() != 0 || *effect.Rage != (srd521.UsesChange{Before: 2, After: 4}) {
		t.Fatalf("long rest: %+v", effect)
	}
	if effect.Recharge == nil || effect.Recharge.Event != srd521.LongRestCompleted || effect.Recharge.ActionID != request.ActionID.String() {
		t.Fatalf("recharge: %+v", effect.Recharge)
	}
	if f.number(`SELECT (stats->'srd521'->'features'->>'last_long_rest')::int FROM player_characters WHERE id=$1`, f.actor) != effect.TimeAfter || f.number(`SELECT (stats->'custom'->>'keep')::int FROM player_characters WHERE id=$1`, f.actor) != 7 {
		t.Fatal("saved state")
	}
	f.replays(request, result)
	// The next one waits 16 hours.
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}); p.Available || !strings.Contains(p.Reason, "16 hours") {
		t.Fatalf("again: %+v", p)
	}
}

func TestIntegrationRageModifiersAndRecklessAttack(t *testing.T) {
	f := newFeatureTable(t, "barbarian2")
	_, version, err := srd521.BeastRecord("wolf-v1")
	f.must(err)
	f.exec(`UPDATE npcs SET properties=$2 WHERE id=$1`, f.target, fmt.Sprintf(`{"srd521_target":{"profile":"wolf-v1","actor_id":"%s","distance_feet":5,"line_of_sight":true,"cover":"none","pack_ally":{"present":false},"beast":{"version":"%s","action_id":"bite","target_size":"medium"}}}`, f.actor, version))
	f.act(combat.EncounterStart, "", f.target, 18, 2)
	f.act(combat.EncounterRage, "", uuid.Nil)
	f.refused(game.ActionIntent{Kind: combat.EncounterRage, EntryID: srd521.PounceEntry(5)}, "Instinctive Pounce")

	// The Reckless Attack preview shows its Advantage and the Rage Damage.
	reckless := game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedRecklessDamage}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(reckless)
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "Rage Damage") || !strings.Contains(options, srd521.RecklessAdvantage) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	request := f.request(p, f.target)
	f.rollsBack(request, []int{3, 15}, actionStages[1:]...)
	request, result := f.races(request, 3, 15)
	strike := receiptAs[srd521.UnarmedReceipt](t, result)
	// The higher d20 (15) + 5 hits; 1 + Strength 3 + Rage Damage 2.
	if strike.Attack == nil || strike.Attack.Die != 15 || !slices.Contains(strike.Attack.Advantage, srd521.RecklessAdvantage) || strike.Attack.RageDamage != 2 || strike.Attack.Damage != 6 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-6 {
		t.Fatalf("strike: %+v", strike.Attack)
	}
	f.replays(request, result)
	if e := f.encounter(); !e.Actors[0].Reckless || !e.Budget.AttackRolled {
		t.Fatalf("saved: %+v", e.Actors[0])
	}

	// The wolf attacks with Advantage, and Rage halves its Piercing damage:
	// 1d6 (6) + 2 = 8, taken as 4.
	hp = f.hp()
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 3, 15, 6)
	if f.hp() != hp-4 || !strings.Contains(result.Narrative, "(Rage)") {
		t.Fatalf("wolf: hp %d→%d %s", hp, f.hp(), result.Narrative)
	}
	// The player's next turn: Reckless Attack ended, the Rage continues
	// because the attack roll extended it.
	if e := f.encounter(); !e.Active().Player || e.Active().Reckless || e.PlayerRage() == nil {
		t.Fatalf("next turn: %+v", e.Active())
	}
}

func TestIntegrationInstinctivePounce(t *testing.T) {
	f := newFeatureTable(t, "barbarian7")
	// Feral Instinct rolls the player's Initiative twice.
	f.act(combat.EncounterStart, "", f.target, 18, 2, 2)
	f.refused(game.ActionIntent{Kind: combat.EncounterRage, EntryID: srd521.PounceEntry(20)}, "half your Speed")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterRage, EntryID: srd521.PounceEntry(10)})
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request, result := f.races(f.request(p, uuid.Nil))
	rage := receiptAs[srd521.RageReceipt](t, result)
	e := f.encounter()
	if rage.PounceFeet != 10 || *e.Space.DistanceFeet != 5 || e.Budget.Movement != 30 || e.Budget.BonusAction || e.PlayerRage() == nil {
		t.Fatalf("pounce: %+v %+v", rage, e.Budget)
	}
	f.replays(request, result)

	// Extending the Rage on the next turn moves nobody.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		feet := 15
		e.Space.DistanceFeet = &feet
		return nil
	})
	f.refused(game.ActionIntent{Kind: combat.EncounterRage, EntryID: srd521.PounceEntry(10)}, "Instinctive Pounce comes only with entering a Rage, not extending one.")
	if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterRage}); !p.Available {
		t.Fatalf("extending: %+v", p)
	}
}

// #446: from level 5 the Attack action makes two attacks, and only one.
func TestIntegrationBarbarianAttacksTwice(t *testing.T) {
	f := newFeatureTable(t, "barbarian7")
	f.openFoe()
	f.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 2, 1)
	attack := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: f.weapon.String()}
	for i := range 2 {
		before := f.foeHP()
		hit := receiptAs[srd521.AttackReceipt](t, f.act(attack.Kind, attack.EntryID, f.target, 15, 1))
		if hit.Outcome != "hit" || f.foeHP() >= before || f.encounter().Budget.Attacks != 1-i || f.encounter().Budget.Action {
			t.Fatalf("attack %d: %+v %+v", i+1, hit, f.encounter().Budget)
		}
	}
	f.refused(attack, "action")
	// The next turn has two again.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.act(attack.Kind, attack.EntryID, f.target, 15, 1)
	if got := f.encounter().Budget.Attacks; got != 1 {
		t.Fatalf("%d attacks left on the next turn", got)
	}
}
