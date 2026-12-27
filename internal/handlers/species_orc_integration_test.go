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

func TestIntegrationAdrenalineRush(t *testing.T) {
	e := createdSpecies(t, "fighter", "soldier", "a", "orc", "")
	rush := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDash, EntryID: srd521.AdrenalineRushEntry}
	e.unreadable(rush, "encounter")
	e.startRoster("Zombie", srd521.FoeZombie, 60, 60)

	p := e.prepare(rush)
	if text := strings.Join(p.Options, " "); !p.Available || !strings.Contains(text, "2 Temporary Hit Points") || !strings.Contains(text, "1 of 2 uses remain") {
		t.Fatalf("%+v", p)
	}
	request := e.request(rush)
	f := e.feature()
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	playerText(t, result.Narrative)
	r := receiptAs[srd521.AdrenalineRushReceipt](t, result)
	b := e.encounter().Budget
	if r.UsesAfter != 1 || r.TempHP.Granted != 2 || e.tempHP(e.mira) != "2" || b.BonusAction || !b.Action || b.Movement != 60 || e.resource(srd521.TraitAdrenalineRush) != "1/2" {
		t.Fatalf("%+v budget %+v", r, b)
	}
	e.unreadable(rush, "onus action already spent")
	// An ordinary Dash gives no Temporary Hit Points.
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDash}))
	if e.tempHP(e.mira) != "2" || e.encounter().Budget.Movement != 90 {
		t.Fatalf("Dash: %s Temporary HP, %+v", e.tempHP(e.mira), e.encounter().Budget)
	}

	// With 5 held, the player keeps 5 or takes 2; never 7.
	e.turnWith(1)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_temp_hp,amount}','5') WHERE id=$1`, e.mira)
	e.confirm(e.request(rush))
	if e.tempHP(e.mira) != "5" {
		t.Fatalf("%s Temporary HP", e.tempHP(e.mira))
	}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.TempHPChoice, EntryID: srd521.TempHPReplace}))
	if e.tempHP(e.mira) != "2" {
		t.Fatalf("%s Temporary HP after taking the new ones", e.tempHP(e.mira))
	}
	e.turnWith(1)
	e.unreadable(rush, "no use of Adrenaline Rush left")

	e.mutateEncounter(func(enc *combat.Encounter) { enc.Status = "completed" })
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.ShortRest}))
	if e.resource(srd521.TraitAdrenalineRush) != "2/2" {
		t.Fatalf("after a Short Rest: %s", e.resource(srd521.TraitAdrenalineRush))
	}

	human := createdSpecies(t, "fighter", "soldier", "a", "human", "")
	human.startRoster("Zombie", srd521.FoeZombie, 60, 60)
	rush.ActorID = human.mira
	human.unreadable(rush, "needs an Orc")
}

func TestIntegrationRelentlessEndurance(t *testing.T) {
	e := createdSpecies(t, "fighter", "soldier", "a", "orc", "")
	e.setClock(1000)
	maximum := e.maxHP()
	drop := func(hp int, faces ...int) srd521.FallReceipt {
		t.Helper()
		e.exec(`UPDATE player_characters SET hp=$2,stats=stats-'srd521_conditions'-'srd521_death_saves' WHERE id=$1`, e.mira, hp)
		e.dice.queue = faces
		return e.fall(e.mira, 10*len(faces))
	}
	uses := func() string { return e.resource(srd521.TraitRelentlessEndurance) }
	dead := func() string {
		return e.scalar(`SELECT COALESCE(stats#>>'{srd521_death_saves,dead}','false') FROM player_characters WHERE id=$1`, e.mira)
	}
	// Damage that leaves a remainder one short of the maximum is no death.
	faces := func(total int) (out []int) {
		for total > 6 {
			out, total = append(out, 6), total-6
		}
		return append(out, total)
	}
	drop(6, faces(6+maximum-1)...)
	if e.playerHP() != 1 || uses() != "0/1" || dead() != "false" {
		t.Fatalf("HP %d, uses %s, dead %s", e.playerHP(), uses(), dead())
	}
	// Once a day: the next drop is a drop.
	drop(6, 6)
	if e.playerHP() != 0 || dead() != "false" {
		t.Fatalf("HP %d", e.playerHP())
	}
	e.exec(`UPDATE player_characters SET hp=max_hp-1,stats=stats-'srd521_conditions'-'srd521_death_saves' WHERE id=$1`, e.mira)
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.ShortRest}))
	if uses() != "0/1" {
		t.Fatal("a Short Rest restored Relentless Endurance")
	}
	e.rest("")
	if uses() != "1/1" {
		t.Fatal("a Long Rest did not restore Relentless Endurance")
	}

	// A Death Ward costs the character nothing, so it answers first.
	now := e.feature().number(`SELECT (day-1)*86400+hour*3600+minute*60+second FROM campaign_time WHERE campaign_id=$1`, e.campaign)
	e.setStat(srd521.DeathWardKey, srd521.DeathWardEffect{CastID: uuid.NewString(), CasterID: uuid.NewString(), StartedAt: now, ExpiresAt: now + srd521.DeathWardDurationSecond})
	drop(6, 6)
	if e.playerHP() != 1 || uses() != "1/1" {
		t.Fatalf("with a Death Ward: HP %d, uses %s", e.playerHP(), uses())
	}
	// Damage left over that equals the maximum kills outright, use unspent.
	drop(6, faces(6+maximum)...)
	if e.playerHP() != 0 || dead() != "true" || uses() != "1/1" {
		t.Fatalf("massive damage: HP %d, dead %s, uses %s", e.playerHP(), dead(), uses())
	}
}

// A foe's hit is answered in the fight, and a failed Relentless Rage save
// leaves Relentless Endurance to keep the Barbarian up.
func TestIntegrationRelentlessEnduranceInAFight(t *testing.T) {
	e, _ := speciesPlayer(t, "barbarian", "orc", "", 11, 12)
	e.startRoster("Zombie", srd521.FoeZombie, 200, 5)
	weaken := func() {
		e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.mira)
		e.mutateEncounter(func(enc *combat.Encounter) { enc.SetHP(e.mira, 1) })
	}
	uses := func() string { return e.resource(srd521.TraitRelentlessEndurance) }
	e.action(combat.EncounterRage)
	weaken()
	// The save succeeds, so the Orc's use stays.
	_, text := e.turnWith(20, 19)
	if !strings.Contains(text, "Relentless Rage") || e.playerHP() <= 1 || uses() != "1/1" {
		t.Fatalf("HP %d, uses %s: %s", e.playerHP(), uses(), text)
	}
	// A Berserker without a weapon may still Retaliate with an Unarmed Strike.
	e.action(combat.EncounterDecline)
	e.action(combat.EncounterRage)
	weaken()
	_, text = e.turnWith(1, 19, 6)
	playerText(t, text)
	if !strings.Contains(text, "Relentless Rage") || !strings.Contains(text, "Relentless Endurance: instead of dropping to 0 HP you drop to 1 HP") || e.playerHP() != 1 || uses() != "0/1" || e.encounter().PlayerRage() == nil {
		t.Fatalf("HP %d, uses %s: %s", e.playerHP(), uses(), text)
	}
	if a := e.actorOf(e.mira); a.HP != 1 || a.Unconscious {
		t.Fatalf("in the fight: %+v", a)
	}
}
