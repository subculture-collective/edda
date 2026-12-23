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

// #949: any number of creatures within 30 feet get Advantage on Wisdom and
// Death Saving Throws and the most Hit Points from any healing, while the
// caster concentrates.
func TestIntegrationBeaconOfHope(t *testing.T) {
	e := newCircleEnv(t, "Beacon of Hope")
	e.entitle("beacon-of-hope", "cure-wounds")
	e.setClock(100)
	dummy := e.creature("Dummy", 1, 5, "none")
	edge := e.creature("Edge", 1, 30, "none")
	far := e.creature("Far", 1, 31, "none")
	var potion uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Potion of Healing','consumable','common',3,'{"srd521_id":"potion-of-healing"}') RETURNING id`, e.campaign, e.bram).Scan(&potion))
	drink := game.ActionIntent{ActorID: e.bram, Kind: srd521.ConsumableUse, EntryID: potion.String()}
	hurtBram := func() { e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.bram) }
	bramHP := func() string { return e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.bram) }
	saveOf := func(ability string) srd521.CheckReceipt {
		intent := game.ActionIntent{ActorID: e.bram, Kind: srd521.SavingThrow, Ability: ability}
		return receiptAs[srd521.CheckReceipt](t, e.confirm(e.request(intent, e.bram)))
	}

	// The preview offers every creature in range, rolls nothing and writes
	// nothing.
	before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
	p := e.prepare(e.spell("beacon-of-hope", 3))
	offered := []uuid.UUID{}
	for _, target := range p.Targets {
		offered = append(offered, target.ID)
	}
	slices.SortFunc(offered, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	want := []uuid.UUID{e.mira, e.bram, dummy, edge}
	slices.SortFunc(want, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	if !p.Available || p.MaxTargets != 4 || !slices.Equal(offered, want) || e.dice.calls != calls || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	unreachable := e.request(e.spell("beacon-of-hope", 3), e.bram, far)
	if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, unreachable); err == nil {
		t.Fatal("a creature 31 feet away was accepted")
	}

	request := e.request(e.spell("beacon-of-hope", 3), e.mira, e.bram, dummy)
	// A failed write of the caster or of the history leaves nothing behind.
	before = campaignSnapshot(t, e.campaign)
	for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"session_logs", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		_, err := e.engine().ConfirmAction(context.Background(), e.campaign, request)
		restore()
		if err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, e.campaign) != before {
			t.Fatalf("%v: %v", stage, err)
		}
	}
	cast := receiptAs[srd521.CohortCastReceipt](t, e.confirm(request))
	if cast.After == nil || cast.After.Spell != "beacon-of-hope" || len(cast.After.RecipientIDs) != 3 || cast.After.ExpiresAt-cast.After.StartedAt != 60 || len(cast.Results) != 3 || cast.SlotsAfter != cast.SlotsBefore-1 {
		t.Fatalf("cast: %+v", cast)
	}
	if again := receiptAs[srd521.CohortCastReceipt](t, e.confirm(request)); e.encode(again) != e.encode(cast) {
		t.Fatalf("retry: %+v", again)
	}

	if sheet := e.sheetOf(e.bram); !sheet.BeaconOfHope {
		t.Fatal("Bram's sheet has no Beacon of Hope")
	}
	save := game.ActionIntent{ActorID: e.bram, Kind: srd521.SavingThrow, Ability: "wisdom"}
	if p := e.prepare(save); !slices.Contains(p.Options, srd521.BeaconOfHopeNote) {
		t.Fatalf("preview note: %v", p.Options)
	}
	e.dice.queue = []int{2, 17}
	wisdom := saveOf("wisdom")
	if wisdom.Mode != "advantage" || !slices.Contains(wisdom.AdvantageFrom, srd521.BeaconOfHopeAdvantage) {
		t.Fatalf("Wisdom save: %+v", wisdom)
	}
	if dex := saveOf("dexterity"); dex.Mode != "ordinary" {
		t.Fatalf("Dexterity save: %+v", dex)
	}

	// 2d8 + Wisdom 3 heals 19, whatever the dice show.
	heal := e.cast("cure-wounds", 1, dummy)
	if got := e.scalar(`SELECT hp::text FROM npcs WHERE id=$1`, dummy); got != "20" || !strings.Contains(heal.Results[0].Outcome, "Beacon of Hope") {
		t.Fatalf("Cure Wounds: hp %s, %+v", got, heal.Results)
	}
	// A potion's 2d4 + 2 heals 10.
	hurtBram()
	e.confirm(e.request(drink, e.bram))
	if got := bramHP(); got != "11" {
		t.Fatalf("potion under Beacon of Hope: hp %s", got)
	}

	// Death Saving Throws have Advantage.
	e.exec(`UPDATE player_characters SET hp=0 WHERE id=$1`, e.bram)
	// The first death save intent only records that Bram is Unconscious.
	deathIntent := game.ActionIntent{ActorID: e.bram, Kind: srd521.DeathSave}
	e.confirm(e.request(deathIntent))
	e.dice.queue = []int{3, 14}
	death := receiptAs[srd521.ZeroHPReceipt](t, e.confirm(e.request(deathIntent)))
	if death.Die != 14 || death.DeathSaveMode != "advantage" || death.Outcome != "success" {
		t.Fatalf("death save: %+v", death)
	}
	e.exec(`UPDATE player_characters SET hp=1,stats=stats-'srd521_death_saves'-'srd521_conditions' WHERE id=$1`, e.bram)

	// After a minute nothing remains: one die for the save and rolled healing.
	stale := e.request(save, e.bram)
	e.setClock(161)
	if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, stale); err == nil {
		t.Fatal("a preview from before the spell ended was confirmed")
	}
	if wisdom := saveOf("wisdom"); wisdom.Mode != "ordinary" {
		t.Fatalf("expired: %+v", wisdom)
	}
	hurtBram()
	e.confirm(e.request(drink, e.bram))
	if got := bramHP(); got != "9" {
		t.Fatalf("potion after the minute: hp %s", got)
	}
}

// Cast in a fight it takes the caster's side: a Wisdom save has Advantage, and
// healing dice show their largest face.
func TestIntegrationBeaconOfHopeInAFight(t *testing.T) {
	e := newCircleEnv(t, "Beacon in a fight")
	e.entitle(srd521.BeaconOfHopeSpell, srd521.CureWoundsSpell)
	fanatic := e.startRoster("Fanatic", srd521.FoeCultistFanatic, 100, 30)
	if ids := e.offered(srd521.BeaconOfHopeSpell, 3); !slices.Equal(ids, []uuid.UUID{e.mira}) {
		t.Fatalf("offered %v, not the Fanatic %s", ids, fanatic)
	}
	e.cast(srd521.BeaconOfHopeSpell, 3, e.mira)
	if e.concentrating() != srd521.BeaconOfHopeSpell || e.encounter().Budget.Action {
		t.Fatalf("cast: %+v", e.encounter().Budget)
	}
	// It answers with Hold Person: 1 and 20.
	turn := e.endTurnDice(1, 20)
	if !strings.Contains(turn.Narrative, "Hold Person") || e.mira2().Has(srd521.ConditionParalyzed) {
		t.Fatalf("Hold Person: %s", turn.Narrative)
	}
	e.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, e.mira)
	e.mutateEncounter(func(enc *combat.Encounter) { enc.SetHP(e.mira, 10) })
	// 2d8 + 3 is 19.
	e.cast(srd521.CureWoundsSpell, 1, e.mira)
	if hp := e.casterHP(); hp != "29" {
		t.Fatalf("healed to %s", hp)
	}
}
