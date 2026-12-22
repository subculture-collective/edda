//go:build integration

package handlers_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// goliathFight is a created Goliath Monk with a Shortsword, on its turn,
// 5 feet from a foe with 200 Hit Points.
func goliathFight(t *testing.T, ancestry string) (e *circleEnv, rival, sword uuid.UUID) {
	t.Helper()
	e = createdSpecies(t, "monk", "criminal", "a", "goliath", ancestry)
	rival = startWaveEncounter(t, e, false)
	return e, rival, e.rangerWeapon("shortsword", "Shortsword")
}

func (e *circleEnv) giant(kind string) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: kind}
}

// strike attacks with the d20 and then every die showing the faces given.
func (e *circleEnv) strike(item, rival uuid.UUID, faces ...int) *engine.TurnResult {
	e.t.Helper()
	e.dice.queue = faces
	defer func() { e.dice.queue = nil }()
	return e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: item.String()}, rival))
}

func (e *circleEnv) barred(intent game.ActionIntent, contains string) {
	e.t.Helper()
	p := e.prepare(intent)
	playerText(e.t, p.Reason)
	if p.Available || !strings.Contains(p.Reason, contains) {
		e.t.Fatalf("%s: available %v, %q", intent.Kind, p.Available, p.Reason)
	}
}

// #2102: Fire's Burn adds 1d10 Fire damage to a hit that dealt damage, twice
// at Proficiency Bonus 2, and a Critical Hit doubles its die.
func TestIntegrationGoliathFiresBurn(t *testing.T) {
	e, rival, sword := goliathFight(t, "fire")
	boon := e.giant(combat.EncounterGiantBoon)
	e.barred(boon, "follows a hit")
	e.strike(sword, rival, 2)
	if e.barred(boon, "follows a hit"); e.resource(srd521.TraitFiresBurn) != "2/2" {
		t.Fatal("a miss spent a use")
	}
	e.endTurnWith(3)

	if text := e.strike(sword, rival, 15).Narrative; !strings.Contains(text, "You can now use Fire's Burn on this hit") {
		t.Fatalf("offer: %s", text)
	}
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(boon)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != rival || !strings.Contains(strings.Join(p.Options, " "), "1d10 Fire damage more") || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, option := range p.Options {
		playerText(t, option)
	}
	hp, request := e.npcHP(rival), e.request(boon, rival)
	e.dice.queue = []int{6}
	e.failsWhole(request, append(actionStages[1:], [2]string{"npcs", "UPDATE"}, [2]string{"player_characters", "UPDATE"})...)
	e.dice.queue = []int{6}
	result := e.confirmTwice(request)
	r := receiptAs[srd521.GiantReceipt](t, result)
	if e.npcHP(rival) != hp-6 || r.Damage != 6 || r.Taken != 6 || r.DamageType != "fire" || r.UsesAfter != 1 || e.resource(srd521.TraitFiresBurn) != "1/2" || !e.encounter().Budget.BonusAction {
		t.Fatalf("burn: %+v, hp %d", r, e.npcHP(rival))
	}
	playerText(t, result.Narrative)
	e.barred(boon, "follows a hit")
	e.endTurnWith(3)

	// Any other action closes the window.
	e.strike(sword, rival, 15)
	e.action(combat.EncounterMove)
	e.barred(boon, "follows a hit")
	e.endTurnWith(3)

	// The benefit is Resisted like any damage, and doubled by a Critical Hit.
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_resistances}',$2::jsonb) WHERE id=$1`, rival, e.encode([]srd521.ResistanceSource{{ID: "fire-resistance", DamageType: "fire", Name: "Fire Resistance", Origin: "srd-5.2.1:content/test", Ends: "after this case"}}))
	e.strike(sword, rival, 20)
	hp = e.npcHP(rival)
	e.dice.queue = []int{7, 4}
	if r := receiptAs[srd521.GiantReceipt](t, e.confirm(e.request(boon, rival))); len(r.Dice) != 2 || r.Damage != 11 || r.Taken != 5 || e.npcHP(rival) != hp-5 {
		t.Fatalf("critical: %+v", r)
	}
	e.endTurnWith(3)
	e.strike(sword, rival, 15)
	e.barred(boon, "No use of Fire's Burn is left")
}

// Two uses at Proficiency Bonus 2 come back with a Long Rest and not with a
// Short Rest, for every benefit.
func TestIntegrationGoliathRestsRestoreTheBenefit(t *testing.T) {
	for ancestry, trait := range map[string]string{"cloud": srd521.TraitCloudsJaunt, "fire": srd521.TraitFiresBurn, "frost": srd521.TraitFrostsChill, "hill": srd521.TraitHillsTumble, "stone": srd521.TraitStonesEndurance, "storm": srd521.TraitStormsThunder} {
		e := createdSpecies(t, "monk", "criminal", "a", "goliath", ancestry)
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,species,used}',jsonb_build_object($2::text,2)) WHERE id=$1`, e.mira, trait)
		e.confirm(e.request(e.giant(srd521.ShortRest)))
		if e.resource(trait) != "0/2" {
			t.Fatalf("%s after a Short Rest: %s", ancestry, e.resource(trait))
		}
		e.confirm(e.request(e.giant(srd521.LongRest)))
		if e.resource(trait) != "2/2" {
			t.Fatalf("%s after a Long Rest: %s", ancestry, e.resource(trait))
		}
	}
}

// #2102: Frost's Chill adds 1d6 Cold damage and takes 10 feet of Speed until
// the start of the Goliath's next turn.
func TestIntegrationGoliathFrostsChill(t *testing.T) {
	e, rival, sword := goliathFight(t, "frost")
	e.strike(sword, rival, 15)
	hp := e.npcHP(rival)
	e.dice.queue = []int{3}
	r := receiptAs[srd521.GiantReceipt](t, e.confirm(e.request(e.giant(combat.EncounterGiantBoon), rival)))
	if r.Damage != 3 || r.DamageType != "cold" || r.SlowedFeet != 10 || e.npcHP(rival) != hp-3 || e.actorOf(rival).ChilledBy != e.mira {
		t.Fatalf("chill: %+v %+v", r, e.actorOf(rival))
	}
	e.endTurnWith(3)
	if e.actorOf(rival).ChilledBy != uuid.Nil {
		t.Fatal("the Chill outlasted the start of the Goliath's next turn")
	}
}

// #2102: Hill's Tumble knocks a Large or smaller creature Prone.
func TestIntegrationGoliathHillsTumble(t *testing.T) {
	for size, reason := range map[string]string{"large": "", "huge": "Large or smaller", "": "needs this creature's size"} {
		e, rival, sword := goliathFight(t, "hill")
		if size != "" {
			e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,size}',to_jsonb($2::text)) WHERE id=$1`, rival, size)
		}
		e.strike(sword, rival, 15)
		boon := e.giant(combat.EncounterGiantBoon)
		if reason != "" {
			e.barred(boon, reason)
			if e.resource(srd521.TraitHillsTumble) != "2/2" {
				t.Fatalf("%q spent a use", size)
			}
			continue
		}
		hp := e.npcHP(rival)
		if r := receiptAs[srd521.GiantReceipt](t, e.confirm(e.request(boon, rival))); !r.Prone || len(r.Dice) != 0 || !e.actorOf(rival).Prone || e.npcHP(rival) != hp || e.resource(srd521.TraitHillsTumble) != "1/2" {
			t.Fatalf("tumble: %+v", r)
		}
	}
}

// Unarmed Strikes and spell attack rolls open the benefit; damage that needs
// no attack roll doesn't, and neither does a benefit the Goliath didn't choose.
func TestIntegrationGoliathBenefitFollowsUnarmedStrikesAndSpells(t *testing.T) {
	e, rival, _ := goliathFight(t, "fire")
	boon := e.giant(combat.EncounterGiantBoon)
	e.dice.queue = []int{15}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage}, rival))
	hp := e.npcHP(rival)
	e.dice.queue = []int{5}
	if e.confirm(e.request(boon, rival)); e.npcHP(rival) != hp-5 {
		t.Fatalf("after an Unarmed Strike: %d from %d", e.npcHP(rival), hp)
	}

	e = newCircleEnv(t, "Goliath spells")
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,species}','{"id":"goliath","lineage":"fire"}') WHERE id=$1`, e.mira)
	rival = startWaveEncounter(t, e, false)
	e.dice.face = 15
	e.cast("fire-bolt", 0, rival)
	e.dice.face, hp = 3, e.npcHP(rival)
	if e.confirm(e.request(boon2(e), rival)); e.npcHP(rival) != hp-3 {
		t.Fatalf("after Fire Bolt: %d from %d", e.npcHP(rival), hp)
	}
	e.endTurnWith(3)
	e.cast("sacred-flame", 0, rival)
	e.barred(boon2(e), "follows a hit")

	// A Skeleton is immune to Poison damage: the hit deals none.
	e = newDruidEnv(t, "Goliath immune hit", druidOptions{level: 7, wisdom: 18}, "poison-spray")
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,species}','{"id":"goliath","lineage":"fire"}') WHERE id=$1`, e.mira)
	bones := e.startRoster("Bones", "skeleton", 50, 5)
	e.dice.face = 15
	if hit := e.cast("poison-spray", 0, bones); e.npcHP(bones) != 50 {
		t.Fatalf("Poison Spray on a Skeleton: %+v", hit)
	}
	e.dice.face = 3
	if e.barred(boon2(e), "follows a hit"); e.resource(srd521.TraitFiresBurn) != "3/3" {
		t.Fatalf("a hit without damage: %s uses", e.resource(srd521.TraitFiresBurn))
	}

	e, _, _ = goliathFight(t, "cloud")
	e.barred(e.giant(combat.EncounterGiantBoon), "no Giant Ancestry benefit that follows a hit")
}

func boon2(e *circleEnv) game.ActionIntent { return e.giant(combat.EncounterGiantBoon) }

// Savage Attacker's choice of damage comes before the benefit.
func TestIntegrationGoliathBenefitAfterSavageAttacker(t *testing.T) {
	e := createdSpecies(t, "fighter", "soldier", "a", "goliath", "fire")
	rival := startWaveEncounter(t, e, false)
	sword := e.rangerWeapon("longsword", "Longsword")
	e.strike(sword, rival, 15)
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDamageChoice, EntryID: srd521.SavageSecond}))
	hp := e.npcHP(rival)
	if e.confirm(e.request(e.giant(combat.EncounterGiantBoon), rival)); e.npcHP(rival) != hp-3 {
		t.Fatalf("hp %d from %d", e.npcHP(rival), hp)
	}
}

// After an Opportunity Attack the foe's turn waits for the choice.
func TestIntegrationGoliathBenefitOnAnOpportunityAttack(t *testing.T) {
	for _, decline := range []bool{false, true} {
		e := createdSpecies(t, "monk", "criminal", "a", "goliath", "fire")
		sword := e.rangerWeapon("shortsword", "Shortsword")
		foe := e.startTactic("Bones", "skeleton", "withdraw", 50, 5)
		e.action(combat.EncounterEndTurn)
		if enc := e.encounter(); enc.Reaction == nil || enc.Reaction.Pending == nil {
			t.Fatal("no Opportunity Attack")
		}
		e.dice.queue = []int{15}
		if text := e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterReact, EntryID: sword.String()}, foe)).Narrative; !strings.Contains(text, "The creature's turn waits.") {
			t.Fatalf("offer: %s", text)
		}
		if enc := e.encounter(); !enc.GiantPaused() || enc.Active().Player || enc.Public().Reaction.Pending != nil {
			t.Fatalf("not waiting: %+v", enc.GiantHits)
		}
		e.barred(e.giant(combat.EncounterEndTurn), "before continuing")
		hp, want, uses := e.npcHP(foe), 0, "2/2"
		if decline {
			e.action(combat.EncounterDecline)
		} else {
			e.dice.queue, want, uses = []int{4}, 4, "1/2"
			e.confirmTwice(e.request(e.giant(combat.EncounterGiantBoon), foe))
		}
		if enc := e.encounter(); e.npcHP(foe) != hp-want || e.resource(srd521.TraitFiresBurn) != uses || enc.HitPaused() || !enc.Active().Player || *enc.SpaceOf(foe).DistanceFeet <= 5 {
			t.Fatalf("decline %v: hp %d from %d, uses %s, %+v", decline, e.npcHP(foe), hp, e.resource(srd521.TraitFiresBurn), enc.SpaceOf(foe))
		}
	}
}

// ruleSpace records the GM's space ruling the way the owner's controls do.
func (e *circleEnv) ruleSpace(r game.SpaceRuling) error {
	r.Actor, r.Location = e.mira, e.location
	return e.engine().DeclareSpace(e.t.Context(), e.campaign, testUserID, r)
}

// #2102: Cloud's Jaunt teleports up to 30 feet as a Bonus Action.
func TestIntegrationGoliathCloudsJaunt(t *testing.T) {
	e, rival, sword := goliathFight(t, "cloud")
	jaunt := e.giant(combat.EncounterCloudsJaunt)
	const ask = "needs a free space you can see within 30 feet"
	e.barred(jaunt, ask)
	at := func(feet, foe int) game.SpaceRuling {
		return game.SpaceRuling{Teleport: &game.TeleportDestination{Distance: feet, Foe: &foe}}
	}
	if e.ruleSpace(at(35, 40)) == nil || e.ruleSpace(game.SpaceRuling{}) == nil || e.ruleSpace(game.SpaceRuling{Teleport: &game.TeleportDestination{Distance: 30}}) == nil {
		t.Fatal("ruled on a space too far, on nothing, or without the foe's distance")
	}
	// Only the campaign's owner rules.
	stranger := at(30, 35)
	stranger.Actor, stranger.Location = e.mira, e.location
	if err := e.engine().DeclareSpace(t.Context(), e.campaign, uuid.New(), stranger); !errors.Is(err, engine.ErrRulingNotFound) {
		t.Fatalf("a stranger ruled: %v", err)
	}
	for _, change := range []string{`{"occupied":true}`, `{"seen":false}`, `{"distance_feet":35}`} {
		e.must(e.ruleSpace(at(30, 35)))
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_teleport}',stats->'srd521_teleport'||$2::jsonb) WHERE id=$1`, e.mira, change)
		e.barred(jaunt, ask)
	}
	e.must(e.ruleSpace(at(30, 35)))
	moved := e.encounter().Budget.Movement
	p := e.prepare(jaunt)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.TraitCloudsJaunt, Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	playerText(t, strings.Join(p.Options, " "))
	request := e.request(jaunt)
	e.failsWhole(request, append(actionStages[1:], [2]string{"player_characters", "UPDATE"})...)
	result := e.confirmTwice(request)
	r := receiptAs[srd521.CloudsJauntReceipt](t, result)
	enc := e.encounter()
	if r.TeleportFeet != 30 || r.FoeDistanceFeet != 35 || *enc.SpaceOf(rival).DistanceFeet != 35 || enc.Budget.Movement != moved || enc.Budget.BonusAction || !enc.Budget.Action || !enc.Active().Player || len(payloadOf(t, result).NPC) != 0 || e.resource(srd521.TraitCloudsJaunt) != "1/2" {
		t.Fatalf("jaunt: %+v %+v", r, enc.Budget)
	}
	e.barred(jaunt, "already taken your Bonus Action")
	e.endTurnWith(3)
	e.barred(jaunt, ask)
	e.barred(attackAs(e, sword), "")
}

func attackAs(e *circleEnv, item uuid.UUID) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: srd521.MartialAttack, EntryID: item.String()}
}

// #2102: Stone's Endurance lowers a hit by 1d12 plus the Constitution modifier
// before Resistance and never heals.
func TestIntegrationGoliathStonesEndurance(t *testing.T) {
	e := createdSpecies(t, "monk", "criminal", "a", "goliath", "stone")
	e.startRoster("Bones", "skeleton", 50, 30)
	con := e.sheetOf(e.mira).Abilities["constitution"].Modifier.Value
	stone := e.giant(combat.EncounterStonesEndurance)
	e.barred(stone, "No hit is waiting")
	hp := e.playerHP()
	// The Shortbow hits for 1d6 + 3.
	e.endTurnDice(19, 6)
	enc := e.encounter()
	if !enc.StonesEndurancePending() || e.playerHP() != hp || enc.Active().Player {
		t.Fatalf("no window: %+v, hp %d of %d", enc.Reaction, e.playerHP(), hp)
	}
	p := e.prepare(stone)
	playerText(t, strings.Join(p.Options, " "))
	request := e.request(stone)
	e.dice.queue = []int{9 - con}
	e.failsWhole(request, append(actionStages[1:], [2]string{"player_characters", "UPDATE"})...)
	e.dice.queue = []int{9 - con}
	r := receiptAs[srd521.StonesEnduranceReceipt](t, e.confirmTwice(request))
	if r.DamageBefore != 9 || r.Reduction != 9 || r.DamageAfter != 0 || e.playerHP() != hp || e.resource(srd521.TraitStonesEndurance) != "1/2" || !e.encounter().Active().Player {
		t.Fatalf("endurance: %+v, hp %d of %d", r, e.playerHP(), hp)
	}
	// Declining spends nothing.
	e.endTurnDice(19, 1)
	e.action(combat.EncounterDecline)
	if e.playerHP() != hp-4 || e.resource(srd521.TraitStonesEndurance) != "1/2" {
		t.Fatalf("declined: hp %d of %d", e.playerHP(), hp)
	}
	// With no use left the hit lands at once.
	e.exec(`UPDATE player_characters SET hp=max_hp,stats=jsonb_set(stats,'{srd521,species,used,stones-endurance}','2') WHERE id=$1`, e.mira)
	e.endTurnDice(19, 1)
	if !e.encounter().Active().Player || e.encounter().StonesEndurancePending() {
		t.Fatal("a window with no use left")
	}
}

// Stone's Endurance comes before Resistance.
func TestIntegrationGoliathStonesEnduranceBeforeResistance(t *testing.T) {
	e := createdSpecies(t, "barbarian", "soldier", "a", "goliath", "stone")
	e.startRoster("Bones", "skeleton", 50, 30)
	e.action(combat.EncounterRage)
	con := e.sheetOf(e.mira).Abilities["constitution"].Modifier.Value
	hp := e.playerHP()
	e.endTurnDice(19, 6)
	e.dice.queue = []int{1}
	r := receiptAs[srd521.StonesEnduranceReceipt](t, e.confirm(e.request(e.giant(combat.EncounterStonesEndurance))))
	if left := 9 - 1 - con; r.DamageAfter != left || e.playerHP() != hp-left/2 {
		t.Fatalf("resisted: %+v, hp %d of %d, Constitution %d", r, e.playerHP(), hp, con)
	}
}

// #2102: Storm's Thunder deals 1d8 Thunder damage to the creature that dealt
// the damage, within 60 feet, with no attack roll.
func TestIntegrationGoliathStormsThunder(t *testing.T) {
	e := createdSpecies(t, "monk", "criminal", "a", "goliath", "storm")
	foe := e.startRoster("Bones", "skeleton", 50, 60)
	thunder := e.giant(combat.EncounterStormsThunder)
	e.barred(thunder, "No eligible reaction is pending")
	hp := e.playerHP()
	e.endTurnDice(19, 1)
	if enc := e.encounter(); e.playerHP() != hp-4 || !enc.DamagedPending() || !enc.Reaction.Pending.Damaged.Thunder {
		t.Fatalf("no window: %+v", enc.Reaction)
	}
	playerText(t, strings.Join(e.prepare(thunder).Options, " "))
	e.dice.queue = []int{5}
	calls := e.dice.calls
	r := receiptAs[srd521.GiantReceipt](t, e.confirmTwice(e.request(thunder)))
	if r.Damage != 5 || r.DamageType != "thunder" || e.npcHP(foe) != 45 || e.dice.calls != calls+1 || e.resource(srd521.TraitStormsThunder) != "1/2" || !e.encounter().Active().Player {
		t.Fatalf("thunder: %+v, foe %d", r, e.npcHP(foe))
	}
	e.dice.queue = nil

	e = createdSpecies(t, "monk", "criminal", "a", "goliath", "storm")
	e.startRoster("Bones", "skeleton", 50, 65)
	hp = e.playerHP()
	e.endTurnDice(19, 1)
	if e.playerHP() != hp-4 || !e.encounter().Active().Player || e.resource(srd521.TraitStormsThunder) != "2/2" {
		t.Fatalf("65 feet: hp %d of %d, %+v", e.playerHP(), hp, e.encounter().Reaction)
	}
}

// #2110: Large Form.
func TestIntegrationGoliathLargeForm(t *testing.T) {
	atLevel := func(level int) *circleEnv {
		table, _, _ := newSpeciesTable(t, "fighter", "goliath", "fire")
		p := &playthrough{classTable: table}
		p.confirm(p.request(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}, uuid.Nil))
		p.toLevel(level, "fighter", 10)
		return &circleEnv{t: t, dice: &cohortDice{face: 3}, campaign: table.campaign, location: table.location, mira: table.actor}
	}
	large, end := func(e *circleEnv) game.ActionIntent { return e.giant(combat.EncounterLargeForm) }, srd521.LargeFormEndEntry
	yes, no := true, false

	e := atLevel(4)
	e.must(e.ruleSpace(game.SpaceRuling{Room: &yes}))
	e.barred(large(e), "needs a Goliath of level 5")

	e = atLevel(5)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,strength}','16') WHERE id=$1`, e.mira)
	e.barred(large(e), "Ask the GM whether you have room")
	e.must(e.ruleSpace(game.SpaceRuling{Room: &no}))
	e.barred(large(e), "don't have room")
	e.must(e.ruleSpace(game.SpaceRuling{Room: &yes}))

	projected := func() (*srd521.CharacterSheet, int) {
		t.Helper()
		sheet := e.sheetOf(e.mira)
		return sheet, sheet.Speed.Value
	}
	items := e.scalar(`SELECT jsonb_agg(to_jsonb(i) ORDER BY id)::text FROM items i WHERE player_character_id=$1`, e.mira)
	_, base := projected()
	request := e.request(large(e))
	e.failsWhole(request, append(actionStages[1:], [2]string{"player_characters", "UPDATE"})...)
	e.confirmTwice(request)
	sheet, speed := projected()
	if sheet.Size != "large" || speed != base+10 || srd521.CarryingSize(sheet) != "huge" || e.resource(srd521.TraitLargeForm) != "0/1" {
		t.Fatalf("large: size %s, speed %d from %d, carries as %s", sheet.Size, speed, base, srd521.CarryingSize(sheet))
	}
	// Strength 16, carried as a Huge creature.
	if carry, err := srd521.CreatureCarryCapacity(sheet.Abilities["strength"].Score, srd521.CarryingSize(sheet)); err != nil || carry != srd521.WholePounds(960) {
		t.Fatalf("carries %+v, %v", carry, err)
	}
	if after := e.scalar(`SELECT jsonb_agg(to_jsonb(i) ORDER BY id)::text FROM items i WHERE player_character_id=$1`, e.mira); after != items {
		t.Fatal("Large Form changed equipment")
	}
	if check := e.checkOf(e.mira, srd521.AbilityCheck, "strength", ""); check.Mode != "advantage" {
		t.Fatalf("Strength check: %+v", check)
	}
	save := game.ActionIntent{ActorID: e.mira, Kind: srd521.SavingThrow, Ability: "strength"}
	if save := receiptAs[srd521.CheckReceipt](t, e.confirm(e.request(save, e.mira))); save.Mode == "advantage" {
		t.Fatalf("Strength save: %+v", save)
	}
	if check := e.checkOf(e.mira, srd521.AbilityCheck, "dexterity", ""); check.Mode == "advantage" {
		t.Fatalf("Dexterity check: %+v", check)
	}
	stop := large(e)
	stop.EntryID = end
	e.confirmTwice(e.request(stop))
	if sheet, speed := projected(); sheet.Size != "medium" || speed != base || srd521.CarryingSize(sheet) != "large" {
		t.Fatalf("ended: %s, speed %d, carries as %s", sheet.Size, speed, srd521.CarryingSize(sheet))
	}
	e.must(e.ruleSpace(game.SpaceRuling{Room: &yes}))
	e.barred(large(e), "No use of Large Form is left")
	e.confirm(e.request(e.giant(srd521.ShortRest)))
	e.barred(large(e), "No use of Large Form is left")
	e.confirm(e.request(e.giant(srd521.LongRest)))

	// In an encounter it takes the Bonus Action, and its Speed counts at once.
	rival := startWaveEncounter(t, e, false)
	before := e.encounter().Budget
	e.action(combat.EncounterLargeForm)
	enc := e.encounter()
	if enc.Budget.BonusAction || !enc.Budget.Action || enc.Budget.Movement != before.Movement+10 || e.actorOf(e.mira).Size != "large" {
		t.Fatalf("in the encounter: %+v from %+v", enc.Budget, before)
	}
	sword := e.rangerWeapon("longsword", "Longsword")
	if hit := receiptAs[srd521.AttackReceipt](t, e.strike(sword, rival, 2, 19)); hit.Die != 2 {
		t.Fatalf("the attack roll had Advantage: %+v", hit)
	}
	// Ten minutes later it is over, during the fight.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,species,large_until}',to_jsonb((stats#>>'{srd521,species,large_until}')::int-597)) WHERE id=$1`, e.mira)
	e.endTurnWith(3)
	if a := e.actorOf(e.mira); a.LargeForm || a.Size != "medium" || a.Speed != base || e.encounter().Budget.Movement != before.Movement {
		t.Fatalf("after ten minutes: %+v", a)
	}
}
