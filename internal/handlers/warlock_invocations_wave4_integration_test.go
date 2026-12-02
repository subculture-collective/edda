//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #1500: a Fiend Patron Warlock 10 chooses Fiendish Resilience's damage type
// as a Short or Long Rest finishes. The choice replaces the earlier one, a rest
// without a choice keeps it, and Force or two types refuse the rest.
func TestIntegrationFiendishResilienceIsChosenOnARest(t *testing.T) {
	f := newResourceTable(t, "warlock", srd521.FiendishResilienceLevel, 16)
	f.spend(map[string]any{"subclass": srd521.FiendPatron})
	short := func(entry string) game.ActionIntent { return game.ActionIntent{Kind: srd521.ShortRest, EntryID: entry} }
	f.refused(short("+resilience=force"), "other than Force")
	f.refused(short("+resilience=fire,cold"), "other than Force")
	f.refused(game.ActionIntent{Kind: srd521.LongRest, EntryID: "+resilience=force"}, "other than Force")
	p := f.previewIntent(short("+resilience=fire"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Resistance to fire damage") {
		t.Fatalf("preview: %+v", p)
	}
	first := f.restOnce(short("+resilience=fire"))
	if first.Resilience != "fire" || first.ResilienceBefore != "" || f.ledger().Resilience != "fire" {
		t.Fatalf("short rest: %+v %+v", first, f.ledger())
	}
	second := f.restOnce(game.ActionIntent{Kind: srd521.LongRest, EntryID: "+resilience=cold"})
	if second.Resilience != "cold" || second.ResilienceBefore != "fire" || f.ledger().Resilience != "cold" {
		t.Fatalf("long rest: %+v %+v", second, f.ledger())
	}
	if plain := f.restOnce(short("")); plain.Resilience != "" || f.ledger().Resilience != "cold" {
		t.Fatalf("a rest without a choice: %+v %+v", plain, f.ledger())
	}
	// A Warlock 9 has no Fiendish Resilience to choose.
	low := newResourceTable(t, "warlock", srd521.FiendishResilienceLevel-1, 16)
	low.spend(map[string]any{"subclass": srd521.FiendPatron})
	low.refused(short("+resilience=fire"), "level 10")
}

// #1496: at Warlock 20 Magical Cunning's rite restores all four expended Pact
// Magic slots, still once per Long Rest.
func TestIntegrationEldritchMasterRestoresEveryPactSlot(t *testing.T) {
	rite := game.ActionIntent{Kind: srd521.FeatureMagicalCunning}
	f := newResourceTable(t, "warlock", srd521.EldritchMasterLevel, 16)
	f.spend(map[string]any{"pact_slots_spent": 4})
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(rite)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "regain 4 expended level 5") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.MagicalCunningReceipt](t, result)
	if receipt.Regained != 4 || receipt.SlotsAfter != 4 || !slices.Contains(receipt.SourceIDs, "srd-5.2.1:content/warlock/eldritch-master") {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)
	if got := f.ledger(); got.PactSlotsSpent != 0 || got.MagicalCunningSpent != 1 {
		t.Fatalf("saved: %+v", got)
	}
	f.spend(map[string]any{"pact_slots_spent": 4})
	f.refused(rite, "finish a Long Rest")
}

// #1506: with Devouring Blade the Attack action makes three attacks, the
// second and third with the bonded pact weapon only; a fourth is refused.
func TestIntegrationDevouringBladeAttacksThreeTimes(t *testing.T) {
	f := newWarlockTable(t, srd521.DevouringBladeLevel, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade, srd521.FeatureThirsting, srd521.FeatureDevouring}}, "eldritch-blast", "chill-touch")
	item := f.pactBonded()
	var dagger uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Dagger','weapon','common',true,'{"srd521_id":"dagger"}')RETURNING id`, f.campaign, f.actor).Scan(&dagger))
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, item.String(), f.target, 18, 1)
	attack := func(id uuid.UUID) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.MartialAttack, EntryID: id.String()}
	}
	for want := 2; want >= 0; want-- {
		f.act(srd521.MartialAttack, item.String(), f.target, 15, 4)
		if b := f.encounter().Budget; b.Attacks != want || b.PactExtra != (want > 0) {
			t.Fatalf("%d attacks left: %+v", want, b)
		}
		if want > 0 {
			f.refused(attack(dagger), "pact weapon only")
		}
	}
	f.refused(attack(item), "")
}

// #1508: Eldritch Smite expends one Pact Magic slot on a pact weapon hit for
// 1d8 plus 1d8 per slot level of Force damage and may knock the creature
// Prone, once per turn; a failure after any write commits nothing.
func TestIntegrationEldritchSmiteExpendsAPactSlot(t *testing.T) {
	f := newWarlockTable(t, srd521.EldritchSmiteLevel, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade, srd521.FeatureThirsting, srd521.FeatureEldritchSmite}}, "eldritch-blast", "chill-touch")
	item := f.pactBonded()
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, item.String(), f.target, 18, 1)
	smite := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: item.String() + "+eldritch-smite-prone"}
	p := f.previewIntent(smite)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "expends one Pact Magic slot (level 3) to deal an extra 4d8 Force damage") {
		t.Fatalf("preview: %+v", p)
	}
	// d20 15 hits; the longsword's d8 shows 4; the smite's 4d8 show 5 each.
	faces := []int{15, 4, 5, 5, 5, 5}
	request := f.request(p, f.target)
	f.rollsBack(request, faces, actionStages...)
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(request, faces...))
	if hit.Outcome != "hit" || hit.EldritchSmite == nil || hit.EldritchSmite.Damage != 20 || hit.EldritchSmite.DamageType != "force" || hit.EldritchSmiteSlot != 3 || !hit.EldritchSmiteProne {
		t.Fatalf("hit: %+v", hit)
	}
	prone := slices.ContainsFunc(f.encounter().Actors, func(a combat.EncounterActor) bool { return a.ID == f.target && a.Prone })
	if f.ledger().PactSlotsSpent != 1 || !prone {
		t.Fatalf("after the smite: %+v", f.ledger())
	}
	// Thirsting Blade's second attack this turn gets no second smite.
	// The Prone wolf gives the melee attack Advantage: two d20s.
	again := f.act(srd521.MartialAttack, item.String()+"+eldritch-smite", f.target, 15, 15, 4)
	if r := receiptAs[srd521.AttackReceipt](t, again); r.EldritchSmite != nil || f.ledger().PactSlotsSpent != 1 || !strings.Contains(again.Narrative, "already used this turn") {
		t.Fatalf("second smite: %+v %s", r, again.Narrative)
	}
	// With no slot left nothing is expended.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 3)
	f.spend(map[string]any{"pact_slots_spent": 2})
	dry := f.act(srd521.MartialAttack, item.String()+"+eldritch-smite", f.target, 15, 4)
	if r := receiptAs[srd521.AttackReceipt](t, dry); r.EldritchSmite != nil || f.ledger().PactSlotsSpent != 2 || !strings.Contains(dry.Narrative, "none is left") {
		t.Fatalf("no slot: %+v %s", r, dry.Narrative)
	}
	// Another weapon can't smite.
	var dagger uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Dagger','weapon','common',true,'{"srd521_id":"dagger"}')RETURNING id`, f.campaign, f.actor).Scan(&dagger))
	f.refused(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: dagger.String() + "+eldritch-smite"}, "bonded pact weapon")
}

// #1529: Witch Sight lists Truesight 30 feet on a Warlock 15's sheet.
func TestIntegrationWitchSightGivesTruesight(t *testing.T) {
	e := newWarlockEnv(t, "Witch Sight", warlockOptions{level: srd521.WitchSightLevel, charisma: 16, invocations: []string{srd521.FeatureWitchSight}}, "eldritch-blast", "chill-touch")
	sheet := e.sheetOf(e.mira)
	if !slices.ContainsFunc(sheet.Senses, func(s srd521.SheetSense) bool {
		return s.ID == srd521.TruesightSense && s.Feet == srd521.WitchSightFeet
	}) {
		t.Fatalf("senses: %+v", sheet.Senses)
	}
}
