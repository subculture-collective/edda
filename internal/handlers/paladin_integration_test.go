//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

const poisonedBySickness = `{"instances":[{"id":"p1","condition":"poisoned","source":"srd-5.2.1:content/spells/ray-of-sickness"},{"id":"p2","condition":"poisoned","source":"srd-5.2.1:content/monsters/giant-spider"}]}`

func (f *featureTable) layOnHands(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterLayOnHands, EntryID: entry}
}

func (f *featureTable) poolSpent() int { return f.featureField("lay_on_hands_spent") }

func TestIntegrationLayOnHandsHealsAndRemovesPoisonedInAnEncounter(t *testing.T) {
	// Level 2: pool 10, 20 maximum HP, 12 now.
	f := newResourceTable(t, "paladin", 2, 10)
	f.exec(`UPDATE player_characters SET hp=12 WHERE id=$1`, f.actor)
	f.conditions(poisonedBySickness)
	f.refused(f.layOnHands("heal-3"), "No supported encounter is active")
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// Entries the pool, the missing Hit Points or the grammar do not allow are refused.
	f.refused(f.layOnHands("heal-11"), "pool has 10 points")
	f.refused(f.layOnHands("heal-9"), "missing only 8")
	f.refused(f.layOnHands("heal-6+poison"), "pool has 10 points")
	f.refused(f.layOnHands("heal-0"), "choose heal-N")
	f.refused(f.layOnHands("heal-03"), "choose heal-N")
	f.refused(f.layOnHands("heal--3"), "choose heal-N")
	f.refused(f.layOnHands("cure-everything"), "choose heal-N")
	f.refused(f.layOnHands(""), "choose heal-N")
	f.refused(game.ActionIntent{Kind: combat.EncounterLayOnHands, EntryID: "heal-3", Ability: "charisma"}, "needs the isolated Paladin")

	// The preview is inert and states the whole cost: 3 healing and 5 for the removal.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(f.layOnHands("heal-3+poison"))
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "spend 8 of 10 pool points (2 left), restoring 3 Hit Points (12 to 15)") || !strings.Contains(options, "they heal nothing") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	if !containsCost(p.Costs, "bonus-action", 1) || !containsCost(p.Costs, srd521.FeatureLayOnHands, 8) {
		t.Fatalf("costs: %+v", p.Costs)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	laid := receiptAs[srd521.LayOnHandsReceipt](t, result)
	if laid.Healing != 3 || laid.Spent != 8 || laid.PoolAfter != 2 || laid.HPBefore != 12 || laid.HPAfter != 15 || !laid.RemovedPoison || len(laid.PoisonedEnded.Ended) != 2 {
		t.Fatalf("receipt: %+v", laid)
	}
	if f.hp() != 15 || f.poolSpent() != 8 || f.playerActor().HP != 15 || f.playerActor().Conditions.Has(srd521.ConditionPoisoned) || f.encounter().Budget.BonusAction {
		t.Fatalf("saved state: hp %d spent %d actor %+v budget %+v", f.hp(), f.poolSpent(), f.playerActor(), f.encounter().Budget)
	}
	f.replays(request, result)
	if got := f.resources(f.sheet())[srd521.FeatureLayOnHands]; got != "2/10" {
		t.Fatalf("pool %s", got)
	}

	// The Bonus Action is spent, and the pool cannot pay another removal or 3 more points.
	f.refused(f.layOnHands("heal-1"), "Bonus Action is already spent")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.refused(f.layOnHands("heal-3"), "pool has 2 points")
	f.refused(f.layOnHands("poison"), "pool has 2 points")
}

func containsCost(costs []game.ActionCost, resource string, amount int) bool {
	for _, c := range costs {
		if c.ResourceID == resource && c.Amount == amount {
			return true
		}
	}
	return false
}

func TestIntegrationLayOnHandsMaxAndTheLongRestRefill(t *testing.T) {
	f := newResourceTable(t, "paladin", 1, 10)
	f.exec(`UPDATE player_characters SET hp=3 WHERE id=$1`, f.actor)
	// A creature that is not Poisoned wastes no points on a removal.
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(f.layOnHands("poison"), "not Poisoned")
	f.refused(f.layOnHands("heal-max+poison"), "not Poisoned")
	// heal-max heals what is missing, up to the pool: 5 of 9 missing.
	laid := receiptAs[srd521.LayOnHandsReceipt](t, f.act(combat.EncounterLayOnHands, "heal-max", uuid.Nil))
	if laid.Healing != 5 || laid.PoolAfter != 0 || f.hp() != 8 || f.poolSpent() != 5 {
		t.Fatalf("receipt: %+v hp %d", laid, f.hp())
	}
	// An empty pool offers nothing, and a Short Rest does not refill it.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.refused(f.layOnHands("heal-max"), "pool is empty")
}

func TestIntegrationLayOnHandsPoolRecoversOnlyOnACompletedLongRest(t *testing.T) {
	f := newResourceTable(t, "paladin", 4, 10)
	f.spend(map[string]any{"lay_on_hands_spent": 12})
	if got := f.resources(f.sheet())[srd521.FeatureLayOnHands]; got != "8/20" {
		t.Fatalf("pool %s", got)
	}
	short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if len(short.Recovered) != 0 || f.ledger().LayOnHandsSpent != 12 {
		t.Fatalf("short rest: %+v %+v", short.Recovered, f.ledger())
	}
	long := f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if len(long.Recovered) != 1 || long.Recovered[0].ID != srd521.FeatureLayOnHands || long.Recovered[0].Before != 8 || long.Recovered[0].After != 20 || f.ledger().LayOnHandsSpent != 0 {
		t.Fatalf("long rest: %+v %+v", long.Recovered, f.ledger())
	}
}

func TestIntegrationPaladinExtraAttackAndRadiantStrikes(t *testing.T) {
	// Level 11: Proficiency Bonus +4, Strength 16 (+3), two attacks, Radiant Strikes.
	f := newResourceTable(t, "paladin", 11, 10)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	strike := func() game.ActionIntent { return game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: "damage"} }
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(strike())
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 6}, actionStages[1:]...)
	request, result := f.races(request, 15, 6)
	first := receiptAs[srd521.UnarmedReceipt](t, result)
	// d20 15 + 7 hits; the 1d8 face 6 is its own Radiant part on top of 1 + Strength.
	rs := first.Attack.RadiantStrikes
	if first.Attack.Outcome != "hit" || rs == nil || rs.Damage != 6 || rs.DamageType != "radiant" || rs.Taken != 6 || first.Attack.Damage != 4 || !strings.Contains(first.Effect, "Radiant Strikes adds 6") {
		t.Fatalf("first strike: %+v %s", first.Attack, first.Effect)
	}
	if got := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target); got != hp-10 {
		t.Fatalf("foe hp %d, want %d", got, hp-10)
	}
	f.replays(request, result)

	// Extra Attack: the same Attack action makes a second strike, which has its own die and no once-per-turn limit.
	second := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage", f.target, 15, 8))
	if second.Attack.RadiantStrikes == nil || second.Attack.RadiantStrikes.Damage != 8 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-22 {
		t.Fatalf("second strike: %+v", second.Attack)
	}
	// A third attack is not part of the action.
	if p := f.previewIntent(strike()); p.Available {
		t.Fatalf("a third attack was offered: %+v", p)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)

	// A miss deals nothing extra.
	hp = f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	missed := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage", f.target, 2))
	if missed.Attack.Outcome != "miss" || missed.Attack.RadiantStrikes != nil || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp {
		t.Fatalf("miss: %+v", missed.Attack)
	}
}

func TestIntegrationPaladinBeforeLevelElevenAndBeforeFiveHaveNeitherFeature(t *testing.T) {
	f := newResourceTable(t, "paladin", 10, 10)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	hit := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage", f.target, 15))
	if hit.Attack.RadiantStrikes != nil || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-hit.Attack.Damage {
		t.Fatalf("level 10: %+v", hit.Attack)
	}
	// Level 10 still has Extra Attack: a second strike, then none.
	f.act(combat.EncounterUnarmed, "damage", f.target, 15)
	if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: "damage"}); p.Available {
		t.Fatalf("a third attack was offered: %+v", p)
	}

	young := newResourceTable(t, "paladin", 4, 10)
	young.openFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	young.act(combat.EncounterUnarmed, "damage", young.target, 15)
	if p := young.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: "damage"}); p.Available {
		t.Fatalf("level 4 made a second attack: %+v", p)
	}
}

func TestIntegrationAuraOfProtectionAddsCharismaToSavesUntilIncapacitated(t *testing.T) {
	// Level 6, Charisma 16 (+3), Dexterity 14 (+2).
	f := newResourceTable(t, "paladin", 6, 16)
	dexterity := game.ActionIntent{Kind: srd521.SavingThrow, Ability: "dexterity"}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(dexterity)
	if !p.Available || p.Modifier == nil || p.Modifier.Value != 5 || !strings.Contains(strings.Join(p.Options, " "), "Aura of Protection") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v %+v", p, p.Modifier)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, []int{10}, actionStages[1:]...)
	request, result := f.races(request, 10)
	check := receiptAs[srd521.CheckReceipt](t, result)
	if check.Total != 15 || check.Modifier.Value != 5 {
		t.Fatalf("receipt: %+v", check)
	}
	f.replays(request, result)

	// Incapacitated, the aura is inactive; a Charisma modifier below +1 still gives +1.
	f.conditions(`{"incapacitated":true}`)
	if p := f.previewIntent(dexterity); !p.Available || p.Modifier.Value != 2 || strings.Contains(strings.Join(p.Options, " "), "Aura of Protection") {
		t.Fatalf("incapacitated: %+v %+v", p, p.Modifier)
	}
	f.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, f.actor)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,charisma}','6') WHERE id=$1`, f.actor)
	if p := f.previewIntent(dexterity); p.Modifier.Value != 3 {
		t.Fatalf("Charisma -2: %+v", p.Modifier)
	}
	// An ability check never takes it, and a level 5 Paladin has none.
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "dexterity"}); p.Modifier.Value != 2 {
		t.Fatalf("check: %+v", p.Modifier)
	}
	young := newResourceTable(t, "paladin", 5, 16)
	if p := young.previewIntent(dexterity); p.Modifier.Value != 2 {
		t.Fatalf("level 5: %+v", p.Modifier)
	}
}

func TestIntegrationPaladinAdvancesThroughTheSharedTransaction(t *testing.T) {
	f := newResourceTable(t, "paladin", 1, 10)
	f.exec(`UPDATE player_characters SET experience=300 WHERE id=$1`, f.actor)
	for choice, want := range map[string]int{"fixed": 8} {
		p := f.previewIntent(game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: choice})
		if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Paladin 1 to 2") {
			t.Fatalf("preview: %+v", p)
		}
		request := f.request(p, uuid.Nil)
		f.rollsBack(request, nil, actionStages[1:]...)
		request, result := f.races(request)
		receipt := receiptAs[srd521.AdvancementReceipt](t, result)
		if receipt.Class != "paladin" || receipt.HPGain != want || receipt.Die != 6 || receipt.LevelAfter != 2 || receipt.MaxHPAfter != 20 {
			t.Fatalf("receipt: %+v", receipt)
		}
		f.replays(request, result)
	}
	// The saved die is not rerolled and the pool grows with the level: 10 points at level 2.
	f.exec(`UPDATE player_characters SET level=2 WHERE id=$1`, f.actor)
	if got := f.resources(f.sheet())[srd521.FeatureLayOnHands]; got != "10/10" {
		t.Fatalf("pool %s", got)
	}
	// The next level opens with its experience, not before.
	next := game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}
	if p := f.previewIntent(next); p.Available {
		t.Fatalf("advanced without the experience: %+v", p)
	}
	f.exec(`UPDATE player_characters SET experience=900 WHERE id=$1`, f.actor)
	if p := f.previewIntent(next); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Paladin 2 to 3") {
		t.Fatalf("level 3: %+v", p)
	}
}
