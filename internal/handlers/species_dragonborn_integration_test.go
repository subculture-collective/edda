//go:build integration

package handlers_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// speciesPlayer is a character made in guided creation and played to a level.
func speciesPlayer(t *testing.T, class, species, lineage string, level, die int) (*circleEnv, *playthrough) {
	t.Helper()
	table, _, _ := newSpeciesTable(t, class, species, lineage)
	p := &playthrough{classTable: table}
	p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil))
	p.toLevel(level, class, die)
	e := &circleEnv{t: t, dice: &cohortDice{face: 3}, campaign: table.campaign, mira: table.actor, location: table.location}
	e.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, e.mira)
	return e, p
}

func (e *circleEnv) feature() *featureTable {
	return &featureTable{spatialFixture: &spatialFixture{t: e.t, campaign: e.campaign, actor: e.mira}, faces: &fallFaces{}}
}

func (e *circleEnv) breath(shape string) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterBreathWeapon, EntryID: shape}
}

// breathe exhales with the queued faces: the damage dice, then each save.
func (e *circleEnv) breathe(shape string, faces ...int) (srd521.BreathWeaponReceipt, string) {
	e.t.Helper()
	request := e.request(e.breath(shape))
	e.dice.queue = faces
	result := e.confirm(request)
	if len(e.dice.queue) != 0 {
		e.t.Fatalf("%d dice left: %s", len(e.dice.queue), result.Narrative)
	}
	playerText(e.t, result.Narrative)
	return receiptAs[srd521.BreathWeaponReceipt](e.t, result), result.Narrative
}

func TestIntegrationBreathWeapon(t *testing.T) {
	e := createdSpecies(t, "fighter", "soldier", "a", "dragonborn", "red")
	e.unreadable(e.breath("cone"), "encounter")
	zombie := e.startRoster("Zombie", srd521.FoeZombie, 60, 5)
	con := e.sheetOf(e.mira).Abilities["constitution"].Modifier.Value
	dc := 8 + con + 2

	e.area("breath-weapon-cone", areaOptions{size: 15, creatures: []uuid.UUID{zombie}})
	e.area("breath-weapon-line", areaOptions{size: 30, creatures: []uuid.UUID{zombie}})
	for _, shape := range []string{"", "sphere", "cone:fire"} {
		if p := e.prepare(e.breath(shape)); p.Available {
			t.Fatalf("exhaled %q", shape)
		}
	}
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.breath("cone"))
	text := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(text, "15-foot Cone") || !strings.Contains(text, "DC "+strconv.Itoa(dc)) || !strings.Contains(text, "1d10 fire") || !strings.Contains(text, "1 of 2 uses remain") || !strings.Contains(text, "Zombie") || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview %+v", p)
	}
	playerText(t, text)

	request := e.request(e.breath("cone"))
	f := e.feature()
	f.rollsBack(request, []int{7, 1}, actionStages...)
	request, result := f.races(request, 7, 1)
	f.replays(request, result)
	r := receiptAs[srd521.BreathWeaponReceipt](t, result)
	if r.DC != dc || r.DamageType != "fire" || r.Total != 7 || r.UsesAfter != 1 || r.SizeFeet != 15 || len(r.Results) != 1 || *r.Results[0].Saved || r.Results[0].Damage != 7 || e.npcHP(zombie) != 53 || e.resource(srd521.TraitDragonbornBreath) != "1/2" {
		t.Fatalf("%+v, HP %d, uses %s", r, e.npcHP(zombie), e.resource(srd521.TraitDragonbornBreath))
	}
	// The one attack of this Attack action is gone.
	if e.prepare(e.breath("line")).Available || e.encounter().Budget.Action || !e.encounter().Budget.BonusAction {
		t.Fatalf("after the breath: %+v", e.encounter().Budget)
	}
	e.turnWith(1)
	// A success takes half, rounded down.
	if r, _ := e.breathe("line", 9, 20); r.SizeFeet != 30 || !*r.Results[0].Saved || r.Results[0].Damage != 4 || e.npcHP(zombie) != 49 {
		t.Fatalf("%+v HP %d", r, e.npcHP(zombie))
	}
	e.turnWith(1)
	e.unreadable(e.breath("cone"), "no use of Breath Weapon left")
}

// With Extra Attack the breath takes the place of one attack and leaves the
// other, but only one breath fits in one Attack action.
func TestIntegrationBreathWeaponAtLevelFive(t *testing.T) {
	e, p := speciesPlayer(t, "fighter", "dragonborn", "red", 5, 10)
	weapon := p.ready()
	zombie := e.startRoster("Zombie", srd521.FoeZombie, 200, 5)
	// A Red Dragonborn beside the foe is in the Cone too.
	ash := e.character("Ash", []byte(e.scalar(`SELECT stats::text FROM player_characters WHERE id=$1`, e.mira)), 5, 44, 6500)
	e.exec(`UPDATE player_characters SET (hp,max_hp)=(SELECT max_hp,max_hp FROM player_characters WHERE id=$2),stats=jsonb_set(stats,'{srd521_spell_target}',$3::jsonb) WHERE id=$1`, ash, e.mira, e.encode(e.targetRuling(5, "none", true)))
	e.area("breath-weapon-cone", areaOptions{size: 15, creatures: []uuid.UUID{zombie, ash}})
	hp := e.parseHP(e.pcHP(ash))
	r, _ := e.breathe("cone", 7, 4, 1, 1)
	if r.Total != 11 || len(r.Dice) != 2 || r.UsesBefore != 3 || r.Results[0].Damage != 11 || r.Results[1].Damage != 5 || e.parseHP(e.pcHP(ash)) != hp-5 {
		t.Fatalf("failed saves %+v", r)
	}
	e.unreadable(e.breath("cone"), "already replaced an attack")
	attack := game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: attackIntent(weapon).EntryID}
	e.confirm(e.request(attack, zombie))
	if e.encounter().Active().Savage != nil {
		e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDamageChoice, EntryID: srd521.SavageSecond}))
	}
	if b := e.encounter().Budget; b.Action || b.Attacks != 0 || e.prepare(attack).Available {
		t.Fatalf("the breath and one attack: %+v", b)
	}
	e.turnWith(1)
	// Half of 11 is 5; the Red Dragonborn's Resistance then leaves 2.
	if r, _ := e.breathe("cone", 7, 4, 20, 20); r.Results[0].Damage != 5 || r.Results[1].Damage != 2 {
		t.Fatalf("saved %+v", r)
	}
	// Several foes and no ruling of who stands where leave it unavailable.
	e.exec(`UPDATE player_characters SET stats=stats-'srd521_spell_areas' WHERE id=$1`, e.mira)
	e.turnWith(1)
	e.unreadable(e.breath("cone"), "Breath Weapon needs")
}

// The owner's initiative ruling alone puts one foe in reach; the breath that
// drops the last foe ends the fight.
func TestIntegrationBreathWeaponFromTheInitiativeRuling(t *testing.T) {
	_, p := speciesPlayer(t, "fighter", "dragonborn", "blue", 1, 10)
	f := p.fighting()
	bones := f.ruled("skeleton", 30, "Bones")[0]
	f.fight(bones)
	f.refused(game.ActionIntent{Kind: combat.EncounterBreathWeapon, EntryID: "cone"}, "close enough for Breath Weapon")
	f.exec(`UPDATE npcs SET hp=3 WHERE id=$1`, bones)
	line := f.previewIntent(game.ActionIntent{Kind: combat.EncounterBreathWeapon, EntryID: "line"})
	if !line.Available || !strings.Contains(strings.Join(line.Options, " "), "1d10 lightning") {
		t.Fatalf("%+v", line)
	}
	f.confirm(f.request(line, uuid.Nil), 5)
	if enc := f.encounter(); f.hp(bones) != 0 || enc.Status != "completed" {
		t.Fatalf("HP %d, fight %s", f.hp(bones), enc.Status)
	}
	if got := f.number(`SELECT experience FROM player_characters WHERE id=$1`, p.actor); got != 50 {
		t.Fatalf("%d XP", got)
	}
}

// A breath extends a Rage, needs no Concentration and comes back on a Long
// Rest, not a Short one.
func TestIntegrationBreathWeaponInRage(t *testing.T) {
	e := createdSpecies(t, "barbarian", "soldier", "a", "dragonborn", "white")
	zombie := e.startRoster("Zombie", srd521.FoeZombie, 60, 5)
	e.area("breath-weapon-cone", areaOptions{size: 15, creatures: []uuid.UUID{zombie}})
	e.action(combat.EncounterRage)
	if r, _ := e.breathe("cone", 6, 1); r.DamageType != "cold" || r.Results[0].Damage != 6 {
		t.Fatalf("%+v", r)
	}
	e.turnWith(1)
	if e.encounter().PlayerRage() == nil {
		t.Fatal("the breath did not extend the Rage")
	}
	e.mutateEncounter(func(enc *combat.Encounter) { enc.Status = "completed" })
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.ShortRest}))
	if e.resource(srd521.TraitDragonbornBreath) != "1/2" {
		t.Fatalf("after a Short Rest: %s", e.resource(srd521.TraitDragonbornBreath))
	}
	e.rest("")
	if e.resource(srd521.TraitDragonbornBreath) != "2/2" {
		t.Fatalf("after a Long Rest: %s", e.resource(srd521.TraitDragonbornBreath))
	}
}

func TestIntegrationDraconicFlight(t *testing.T) {
	low := createdSpecies(t, "fighter", "soldier", "a", "dragonborn", "gold")
	low.unreadable(game.ActionIntent{ActorID: low.mira, Kind: combat.EncounterDraconicFlight}, "level 5")

	e, _ := speciesPlayer(t, "fighter", "dragonborn", "gold", 5, 10)
	fly := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDraconicFlight}
	dismiss := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDraconicFlight, EntryID: srd521.DraconicFlightDismissEntry}
	e.setClock(1000)
	e.unreadable(dismiss, "no spectral wings")
	height, yes, no := 30, true, false
	fall := game.DeclaredFall{HeightFeet: &height, Landing: srd521.FallSolid, Flying: &yes, OntoCreature: &no, FallPrevention: &no}
	aloft := func() *game.DeclaredFall {
		t.Helper()
		landing, err := e.engine().DeclareFall(t.Context(), e.campaign, testUserID, e.mira, fall)
		e.must(err)
		return landing
	}
	pending := func() string {
		return e.scalar(`SELECT COALESCE(stats#>>'{srd521_fall,id}','') FROM player_characters WHERE id=$1`, e.mira)
	}
	land := func(id string) {
		t.Helper()
		if pending() != id || e.sheetOf(e.mira).FlySpeed != 0 {
			t.Fatalf("no fall: %q, Fly Speed %d", pending(), e.sheetOf(e.mira).FlySpeed)
		}
		if got := receiptAs[srd521.FallReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.FallResolve, EntryID: id}))); got.DiceCount != 3 {
			t.Fatalf("%+v", got)
		}
	}
	refresh := func() {
		t.Helper()
		e.exec(`UPDATE player_characters SET stats=stats #- '{srd521,species,used}' #- '{srd521_conditions}',hp=max_hp WHERE id=$1`, e.mira)
	}
	if _, err := e.engine().DeclareFall(t.Context(), e.campaign, testUserID, e.mira, fall); err == nil {
		t.Fatal("aloft without wings")
	}

	request := e.request(fly)
	f := e.feature()
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	playerText(t, result.Narrative)
	r := receiptAs[srd521.DraconicFlightReceipt](t, result)
	if r.EndsAt != 1600 || r.FlySpeedFeet != 30 || e.sheetOf(e.mira).FlySpeed != 30 || e.resource(srd521.TraitDraconicFlight) != "0/1" {
		t.Fatalf("%+v", r)
	}
	e.unreadable(fly, "already out")
	landing := aloft()
	if narrative := e.confirm(e.request(dismiss)).Narrative; !strings.Contains(narrative, "resolve the fall") {
		t.Fatal(narrative)
	}
	land(landing.ID)
	e.unreadable(fly, "no use of Draconic Flight left")

	// Ten minutes later the wings are gone.
	refresh()
	e.confirm(e.request(fly))
	landing = aloft()
	_, _, _, err := db.AdvanceCampaignTime(t.Context(), testPool, e.campaign, 0, 10)
	e.must(err)
	land(landing.ID)

	// Incapacitated ends them at once.
	refresh()
	e.confirm(e.request(fly))
	landing = aloft()
	e.must(e.inTx(func(tx pgx.Tx) error {
		_, err := engine.ApplyConditionInstance(t.Context(), tx, e.campaign, e.mira, nil, srd521.ConditionInstance{ID: "stun", Condition: srd521.ConditionStunned, Source: unarmedTestSource}, e.dice)
		return err
	}))
	e.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, e.mira)
	e.unreadable(dismiss, "no spectral wings")
	land(landing.ID)

	// In a fight the wings take the Bonus Action, and dropping to 0 HP ends them.
	refresh()
	zombie := e.startRoster("Zombie", srd521.FoeZombie, 60, 5)
	p := e.prepare(fly)
	if !p.Available || !slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return c.ResourceID == "bonus-action" }) {
		t.Fatalf("%+v", p)
	}
	e.confirm(e.request(fly))
	if b := e.encounter().Budget; b.BonusAction || !b.Action {
		t.Fatalf("%+v", b)
	}
	e.confirm(e.request(dismiss))
	refresh()
	e.unreadable(fly, "onus action already spent")
	e.turnWith(1)
	e.confirm(e.request(fly))
	e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.mira)
	e.mutateEncounter(func(enc *combat.Encounter) { enc.SetHP(e.mira, 1) })
	e.turnWith(6, 19)
	if e.playerHP() != 0 || e.sheetOf(e.mira).FlySpeed != 0 || e.scalar(`SELECT COALESCE(stats#>>'{srd521,species,flight_until}','') FROM player_characters WHERE id=$1`, e.mira) != "" {
		t.Fatalf("HP %d, still flying at 0 HP beside %s", e.playerHP(), zombie)
	}
}
