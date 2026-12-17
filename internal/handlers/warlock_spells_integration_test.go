//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// #1608, #1610: Hex curses one creature for the slot's duration, adds 1d6
// Necrotic to each hit (two dice on a Critical Hit) as its own damage instance,
// and a higher slot lengthens it without adding dice.
func TestIntegrationHexCursesAndRidesEveryHit(t *testing.T) {
	e := newWarlockEnv(t, "Hex", warlockOptions{level: 9, charisma: 16}, "hex", "eldritch-blast")
	rival := e.creature("Rival", 200, 60, "none")
	e.unavailable("hex", 5, "option")
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("hex:strength", 5))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != rival || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 {
		t.Fatalf("preview: %+v", p)
	}
	cast := e.cast("hex:strength", 5, rival)
	if cast.After == nil || cast.After.Spell != "hex" || cast.After.Choice != "strength" || cast.After.ExpiresAt-cast.After.StartedAt != 24*3600 || e.warlockLedger().PactSlotsSpent != 1 || e.concentrating() != "hex" {
		t.Fatalf("cast: %+v", cast)
	}
	if !strings.Contains(cast.Results[0].Outcome, "24 hours") || !strings.Contains(cast.Results[0].Outcome, "strength") {
		t.Fatalf("outcome: %+v", cast.Results)
	}

	// In an encounter the curse rides Unarmed Strikes and spell attacks.
	rival = startWaveEncounter(t, e, false)
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}','60') WHERE id=$1`, rival)
	strike := func(face int) srd521.UnarmedReceipt {
		e.dice.face = face
		defer func() { e.dice.face = 3 }()
		return receiptAs[srd521.UnarmedReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterUnarmed, EntryID: "damage"}, rival)))
	}
	if plain := strike(15); plain.Attack == nil || plain.Attack.Hex != nil {
		t.Fatalf("an uncursed creature took Hex: %+v", plain.Attack)
	}
	e.endTurnWith(3)
	if c := e.cast("hex:wisdom", 5, rival); c.After == nil || e.concentrating() != "hex" {
		t.Fatalf("hex: %+v", c)
	}
	hpBefore := e.hp(rival)
	hit := strike(15)
	if hit.Attack == nil || hit.Attack.Outcome != "hit" || hit.Attack.Hex == nil || hit.Attack.Hex.Damage != 6 || len(hit.Attack.Hex.Dice) != 1 || hit.Attack.HuntersMark != nil {
		t.Fatalf("hit: %+v", hit.Attack)
	}
	if want := e.parseHP(hpBefore) - hit.Attack.Damage - 6; e.parseHP(e.hp(rival)) != want {
		t.Fatalf("Hit Points %s, want %d", e.hp(rival), want)
	}
	e.endTurnWith(3)
	crit := strike(20)
	if crit.Attack == nil || crit.Attack.Outcome != "critical-hit" || crit.Attack.Hex == nil || len(crit.Attack.Hex.Dice) != 2 || crit.Attack.Hex.Damage != 12 {
		t.Fatalf("critical: %+v", crit.Attack)
	}
	// Each Eldritch Blast beam that hits adds its own die: it is not once per turn.
	e.endTurnWith(3)
	e.dice.face = 15
	blast := e.cast("eldritch-blast", 0, rival, rival)
	e.dice.face = 3
	if len(blast.Results) != 2 || strings.Count(e.encode(blast.Results), "Necrotic from Hex") != 2 {
		t.Fatalf("beams: %+v", blast.Results)
	}
	// The curse is the caster's Concentration: without it nothing rides the hit.
	e.exec(`UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}' WHERE id=$1`, e.mira)
	e.endTurnWith(3)
	if after := strike(15); after.Attack == nil || after.Attack.Hex != nil {
		t.Fatalf("the curse outlived the concentration: %+v", after.Attack)
	}
}

// #1609: after the cursed creature drops to 0 Hit Points, a Bonus Action on a
// later turn curses a new one with the same cast, ability and duration, and
// no slot. The turn the creature dropped on is too early.
func TestIntegrationHexMovesOnALaterTurn(t *testing.T) {
	e := newWarlockEnv(t, "Hex moves", warlockOptions{level: 5, charisma: 16}, "hex")
	owl := e.creature("Owl", 30, 40, "none")
	wolf := e.creature("Wolf", 30, 60, "none")
	e.setClock(1000)
	const reason = "only on a later turn after the cursed creature has dropped to 0"
	e.unavailable("hex:move", 0, reason)
	cast := e.cast("hex:dexterity", 3, owl)
	started, expires := cast.After.StartedAt, cast.After.ExpiresAt
	spent := e.warlockLedger().PactSlotsSpent
	e.unavailable("hex:move", 0, reason)
	// The owl dropped this very second: too early; a second later is a later turn.
	e.exec(`UPDATE npcs SET hp=0,alive=false,properties=properties||jsonb_build_object('srd521_death',jsonb_build_object('profile','death-v1','died_at',$2::int,'cause','damage')) WHERE id=$1`, owl, cast.TimeAfter)
	e.unavailable("hex:move", 0, reason)
	e.setClock(cast.TimeAfter + 6)
	p := e.prepare(e.spell("hex:move", 0))
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != wolf || len(p.Costs) != 1 || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("preview: %+v", p)
	}
	e.unavailable("hex:move", 3, "spends no slot")
	req := e.request(e.spell("hex:move", 0), wolf)
	first := e.confirm(req)
	moved := receiptAs[srd521.CohortCastReceipt](t, first)
	marked := e.scalar(`SELECT stats#>>'{srd521,casting,concentration,recipient_ids,0}' FROM player_characters WHERE id=$1`, e.mira)
	if !sameTurnResult(first, e.confirm(req)) || marked != wolf.String() || e.warlockLedger().PactSlotsSpent != spent || moved.After == nil || moved.After.StartedAt != started || moved.After.ExpiresAt != expires || moved.After.Choice != "dexterity" || moved.After.ID != cast.After.ID {
		t.Fatalf("move: %+v marked=%s", moved, marked)
	}
	// The curse can't move again while its new creature lives.
	e.unavailable("hex:move", 0, reason)
}

// #1608: a Hex that chose Strength gives the creature's Strength check
// Disadvantage; the one ability check Edda rolls for a creature is its break-free
// check against Ensnaring Strike. Another Hex ability changes nothing.
func TestIntegrationHexGivesDisadvantageOnTheChosenAbilityCheck(t *testing.T) {
	for ability, want := range map[string]bool{"strength": true, "wisdom": false} {
		e, rival, sword := ensnaringEncounter(t, "medium")
		e.attackWith(sword, rival)
		e.dice.face = 2
		e.cast("ensnaring-strike", 1, rival)
		e.dice.face = 3
		// Another character of the campaign concentrates on a Hex of the creature.
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',jsonb_build_object('concentration',jsonb_build_object('id',$2::text,'spell','hex','started_at',0,'expires_at',10000000,'recipient_ids',jsonb_build_array($3::text),'choice',$4::text))) WHERE id=$1`, e.bram, uuid.NewString(), rival.String(), ability)
		p := e.endTurnWith(3)
		if len(p.Saves) != 2 || strings.Contains(p.Saves[1].Reason, "Disadvantage from Hex") != want {
			t.Fatalf("%s: %+v", ability, p.Saves)
		}
	}
}

// #1624: Mind Spike is a Wisdom save for half of 3d8 Psychic (+1d8 for each
// slot level above 2) that needs no Verbal component and takes Concentration.
func TestIntegrationMindSpikeDamagesAndConcentrates(t *testing.T) {
	e := newWarlockEnv(t, "Mind Spike", warlockOptions{level: 9, charisma: 16}, "mind-spike")
	foe := e.creature("Ghoul", 200, 60, "none")
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','false') WHERE id=$1`, e.mira)
	// Wisdom +1 and DC 8 + 3 + 4 = 15: a d20 of 2 fails, a 20 saves. Every die
	// shows 2: 3d8 at level 2 and one more die for each slot level above 2, so
	// 6d8 = 12 from a level 5 slot.
	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("mind-spike", 5)); !p.Available || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 {
		t.Fatalf("preview: %+v", p)
	}
	e.dice.face = 2
	failed := e.cast("mind-spike", 5, foe)
	e.dice.face = 3
	if failed.Total != 12 || len(failed.Dice) != 6 || e.hp(foe) != "188" || e.concentrating() != "mind-spike" || e.warlockLedger().PactSlotsSpent != 1 || !strings.Contains(failed.Results[0].Outcome, "you always know its location") {
		t.Fatalf("failed save: %+v hp=%s", failed, e.hp(foe))
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,pact_slots_spent}','0') WHERE id=$1`, e.mira)
	e.dice.face = 20
	saved := e.cast("mind-spike", 5, foe)
	e.dice.face = 3
	if want := 188 - saved.Total/2; e.parseHP(e.hp(foe)) != want || strings.Contains(saved.Results[0].Outcome, "you always know") {
		t.Fatalf("saved: %+v hp=%s", saved, e.hp(foe))
	}
}

func TestIntegrationHeldArcaneOrbSuppliesOnlyHexMaterial(t *testing.T) {
	e := newWarlockEnv(t, "Held Orb", warlockOptions{level: 5, charisma: 16}, "hex")
	const hex = "hex:strength"
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,focus}','false') WHERE id=$1`, e.mira)
	target := e.creature("Rival", 80, 30, "none")
	e.unavailable(hex, 3, "Material component or a Spellcasting Focus")
	orb, impostor, foreign, blocker := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	insert := func(id, actor uuid.UUID, name, kind, record string, held bool) {
		e.exec(`INSERT INTO items(id,campaign_id,player_character_id,name,item_type,rarity,properties,equipped,quantity)
			VALUES($1,$2,$3,$4,$5,'common',$6::jsonb,$7,1)`, id, e.campaign, actor, name, kind, record, held)
	}
	insert(orb, e.mira, "Orb", "misc", `{"srd521_id":"arcane-focus-orb"}`, false)
	insert(impostor, e.mira, "Arcane Focus (Orb)", "misc", `{}`, true)
	insert(foreign, e.bram, "Orb", "misc", `{"srd521_id":"arcane-focus-orb"}`, true)
	e.unavailable(hex, 3, "Material component or a Spellcasting Focus")
	e.exec(`UPDATE items SET equipped=false WHERE id=$1`, impostor)
	e.exec(`UPDATE items SET equipped=true WHERE id=$1`, orb)
	e.exec(`UPDATE items SET properties=properties||jsonb_build_object('srd521_item',$2::text) WHERE id=$1`, orb, game.ArcaneOrbSource)
	e.unavailable(hex, 3, "Material component or a Spellcasting Focus")
	e.exec(`UPDATE items SET properties=properties-'srd521_item',quantity=2 WHERE id=$1`, orb)
	e.unavailable(hex, 3, "Material component or a Spellcasting Focus")
	e.exec(`UPDATE items SET quantity=1,rarity='rare' WHERE id=$1`, orb)
	e.unavailable(hex, 3, "Material component or a Spellcasting Focus")
	e.exec(`UPDATE items SET rarity='common' WHERE id=$1`, orb)
	insert(blocker, e.mira, "Sword", "weapon", `{}`, true)
	shield := uuid.New()
	insert(shield, e.mira, "Shield", "armor", `{"srd521_id":"shield"}`, true)
	e.unavailable(hex, 3, "Material component or a Spellcasting Focus")
	e.exec(`UPDATE items SET equipped=false WHERE id=$1`, shield)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','false') WHERE id=$1`, e.mira)
	e.unavailable(hex, 3, "verbal component")
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,verbal}','true') WHERE id=$1`, e.mira)
	// The canonical trade variant is equivalent to the starting equipment
	// identity, without treating a mislabeled focus or other variant as an Orb.
	e.exec(`UPDATE items SET properties=jsonb_build_object('srd521_item',$2::text) WHERE id=$1`, orb, game.ArcaneOrbSource)

	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell(hex, 3))
	if !p.Available || !slices.Contains(p.SourceIDs, game.ArcaneOrbSource) || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	terminal, err := e.engine().PreviewSpellCohort(engine.WithActor(t.Context(), e.mira), e.campaign, hex, 3)
	e.must(err)
	if terminal == nil || !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("terminal preview: %+v", terminal)
	}

	request := e.request(e.spell(hex, 3), target)
	e.exec(`UPDATE items SET equipped=false WHERE id=$1`, orb)
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, request); err == nil {
		t.Fatal("stale Orb preview spent the spell")
	}
	e.exec(`UPDATE items SET equipped=true WHERE id=$1`, orb)
	request = e.request(e.spell(hex, 3), target)
	restore := rejectHistory(t, "Hex")
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, request); err == nil {
		restore()
		t.Fatal("expected history insertion failure")
	}
	restore()
	if e.warlockLedger().PactSlotsSpent != 0 || e.concentrating() == "hex" {
		t.Fatal("failed confirmation spent slot or kept Hex")
	}
	second := request
	second.ActionID = uuid.New()
	type result struct {
		request engine.PreparedAction
		turn    *engine.TurnResult
		err     error
	}
	results := make(chan result, 2)
	for _, req := range []engine.PreparedAction{request, second} {
		en := e.engine()
		go func() {
			turn, err := en.ConfirmAction(t.Context(), e.campaign, req)
			results <- result{req, turn, err}
		}()
	}
	winner, loser := <-results, <-results
	if winner.err != nil {
		winner, loser = loser, winner
	}
	if winner.err != nil || loser.err == nil {
		t.Fatalf("expected exactly one commit: %v / %v", winner.err, loser.err)
	}
	request, first := winner.request, winner.turn
	r := receiptAs[srd521.CohortCastReceipt](t, first)
	saved := campaignSnapshot(t, e.campaign)
	replay := e.confirm(request)
	if !slices.Contains(r.SourceIDs, game.ArcaneOrbSource) || r.After == nil || r.After.Spell != "hex" ||
		e.warlockLedger().PactSlotsSpent != 1 || replay.TurnNumber != first.TurnNumber || campaignSnapshot(t, e.campaign) != saved ||
		e.scalar(`SELECT stats#>>'{srd521,casting,focus}' FROM player_characters WHERE id=$1`, e.mira) != "false" {
		t.Fatalf("orb receipt or saved state: %+v", r)
	}
}

func TestIntegrationArcaneOrbDoesNotSupplyPricedConsumedMaterial(t *testing.T) {
	e := newWarlockEnv(t, "Orb is not powder", warlockOptions{level: 11, charisma: 16, arcanum: []string{srd521.TrueSeeingSpell}}, "hex")
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,focus}','false') WHERE id=$1`, e.mira)
	e.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,equipped,quantity)
		VALUES($1,$2,'Orb','misc','common','{"srd521_id":"arcane-focus-orb"}',true,1)`, e.campaign, e.mira)
	e.unavailable(srd521.TrueSeeingSpell+":"+srd521.CohortArcanum, 6, "mushroom powder")
}

func TestIntegrationArcaneOrbDoesNotGrantClericArcaneFocus(t *testing.T) {
	e := newClericEnv(t, "Cleric's Orb", clericOptions{level: 3, wisdom: 16}, "aid")
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,focus}','false') WHERE id=$1`, e.mira)
	e.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,equipped,quantity)
		VALUES($1,$2,'Orb','misc','common','{"srd521_id":"arcane-focus-orb"}',true,1)`, e.campaign, e.mira)
	e.unavailable("aid", 2, "Material component or a Spellcasting Focus")
}
