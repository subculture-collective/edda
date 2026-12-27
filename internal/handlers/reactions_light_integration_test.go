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

// hitPlayer ends the player's turn with every die showing face, so the
// fixture foe's Unarmed Strike (+2, 1 bludgeoning) hits on 9 or more against
// Armor Class 11, and returns the turn's receipts.
func (e *circleEnv) hitPlayer(face int) circlePayload {
	e.t.Helper()
	e.dice.face = face
	defer func() { e.dice.face = 3 }()
	return payloadOf(e.t, e.action(combat.EncounterEndTurn))
}

func (e *circleEnv) playerHP() int {
	return e.parseHP(e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira))
}

func (e *circleEnv) rebuke(slot int) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterHellishRebuke, SlotLevel: slot}
}

// #1607: Hellish Rebuke is the Warlock's Reaction to a foe's hit that damaged
// it. Warlock 5: two level 3 Pact Magic slots, spell save DC 14; the foe's
// Dexterity save is +1.
func TestIntegrationHellishRebuke(t *testing.T) {
	e := newWarlockEnv(t, "Hellish Rebuke", warlockOptions{level: 5, charisma: 16}, "hellish-rebuke")
	e.unavailable("hellish-rebuke", 3, "reaction window")
	rival := startWaveEncounter(t, e, false)
	e.unavailable("hellish-rebuke", 3, "reaction window")
	if p := e.prepare(e.rebuke(3)); p.Available || !strings.Contains(p.Reason, "No eligible reaction is pending") {
		t.Fatalf("no window: %+v", p)
	}
	// A miss damages nothing and opens nothing.
	if turn := e.hitPlayer(3); len(turn.NPC) != 1 || turn.NPC[0].Outcome != "miss" || !e.encounter().Active().Player {
		t.Fatalf("miss: %+v", turn.NPC)
	}
	// A hit is applied first, then waits for the Reaction.
	hp := e.playerHP()
	turn := e.hitPlayer(15)
	enc := e.encounter()
	if len(turn.NPC) != 1 || turn.NPC[0].Outcome != "hit" || e.playerHP() != hp-1 || !enc.DamagedPending() || enc.Active().Player || !enc.Reaction.Pending.Damaged.Rebuke || enc.Reaction.Pending.Damaged.Retaliate || enc.Reaction.Pending.TargetID != rival {
		t.Fatalf("window: %+v %+v", turn.NPC, enc.Reaction)
	}
	// Nothing else goes on while it waits; a slot of another level doesn't exist.
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn}); p.Available || !strings.Contains(p.Reason, "Choose or decline") {
		t.Fatalf("other action: %+v", p)
	}
	if p := e.prepare(e.rebuke(1)); p.Available {
		t.Fatalf("level 1 slot: %+v", p)
	}
	before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
	p := e.prepare(e.rebuke(3))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "reaction", Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-3", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "4d10 Fire") || campaignSnapshot(t, e.campaign) != before || e.dice.calls != calls {
		t.Fatalf("preview: %+v", p)
	}
	// A failed save (10 + 1 against 14) takes four 10s: 40 Fire. The foe's turn
	// then ends and the player's starts.
	e.dice.face = 10
	cast := receiptAs[srd521.CohortCastReceipt](t, e.confirmTwice(e.request(e.rebuke(3))))
	e.dice.face = 3
	if cast.Spell != srd521.HellishRebukeSpell || cast.SlotLevel != 3 || cast.Total != 40 || e.hp(rival) != "160" || e.warlockLedger().PactSlotsSpent != 1 || !strings.Contains(cast.Results[0].Outcome, "fails the Dexterity save: takes 40 fire damage") {
		t.Fatalf("rebuke: %+v hp %s", cast, e.hp(rival))
	}
	if enc := e.encounter(); enc.Reaction.Pending != nil || !enc.Active().Player {
		t.Fatalf("after: %+v", enc.Reaction)
	}
	// A success halves it: 20.
	e.hitPlayer(15)
	e.dice.queue = []int{20}
	e.dice.face = 10
	saved := receiptAs[srd521.CohortCastReceipt](t, e.confirm(e.request(e.rebuke(3))))
	e.dice.face = 3
	if e.hp(rival) != "140" || !strings.Contains(saved.Results[0].Outcome, "succeeds on the Dexterity save: takes 20 fire damage") || e.warlockLedger().PactSlotsSpent != 2 {
		t.Fatalf("saved: %+v hp %s", saved, e.hp(rival))
	}
	// With no slot left a hit opens no window.
	if turn := e.hitPlayer(15); turn.NPC[0].Outcome != "hit" || !e.encounter().Active().Player {
		t.Fatalf("no slot: %+v", e.encounter().Reaction)
	}
	// Declining spends nothing and resumes the foe's turn.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,pact_slots_spent}','0') WHERE id=$1`, e.mira)
	e.hitPlayer(15)
	declined := e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDecline}))
	if !strings.Contains(declined.Narrative, "declined") || e.warlockLedger().PactSlotsSpent != 0 || e.hp(rival) != "140" || !e.encounter().Active().Player {
		t.Fatalf("decline: %s", declined.Narrative)
	}
}

// #2349 F04: Hellish Rebuke is a cast, so it ends the Invisibility its caster
// holds, though the reaction is not a cast of the encounter's own turn.
func TestIntegrationHellishRebukeEndsInvisibility(t *testing.T) {
	e := newWarlockEnv(t, "Hellish Rebuke", warlockOptions{level: 5, charisma: 16}, "hellish-rebuke", "invisibility")
	startWaveEncounter(t, e, false)
	e.cast("invisibility", 3, e.mira)
	if e.concentrating() != "invisibility" || e.actorOf(e.mira).SpellInvisible != srd521.InvisibilitySource {
		t.Fatalf("not Invisible: %q", e.concentrating())
	}
	// The foe attacks with Disadvantage; two 15s still hit Armor Class 11.
	e.hitPlayer(15)
	if !e.encounter().DamagedPending() || e.actorOf(e.mira).SpellInvisible != srd521.InvisibilitySource {
		t.Fatalf("window: %+v", e.encounter().Reaction)
	}
	e.dice.face = 10
	e.confirm(e.request(e.rebuke(3)))
	e.dice.face = 3
	if e.concentrating() != "" || e.actorOf(e.mira).SpellInvisible != "" {
		t.Fatalf("Hellish Rebuke left Invisibility: %q", e.concentrating())
	}
}

// #1505 and the scene's light: a foe in ruled Darkness can't be seen without
// Darkvision in range, so Hellish Rebuke's window doesn't open; Devil's Sight
// sees it, even in a magical Darkness, which Darkvision can't.
func TestIntegrationLightDarkvisionAndDevilsSight(t *testing.T) {
	e := newWarlockEnv(t, "Light", warlockOptions{level: 5, charisma: 16}, "hellish-rebuke", "darkness")
	rival := startWaveEncounter(t, e, false)
	light := func(levels map[uuid.UUID]string) {
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_scene_light}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"profile": "scene-light-v1", "location_id": e.location, "light": levels}))
	}
	light(map[uuid.UUID]string{rival: "dark", e.mira: "bright"})
	// The ruling is read as the next action settles.
	e.hitPlayer(3)
	if enc := e.encounter(); enc.Light == nil || !enc.Unseen(rival) {
		t.Fatalf("dark: %+v", enc.Light)
	}
	// Unseen, the foe that hits opens no Hellish Rebuke.
	if turn := e.hitPlayer(15); turn.NPC[0].Outcome != "hit" || !e.encounter().Active().Player {
		t.Fatalf("unseen attacker: %+v", e.encounter().Reaction)
	}
	// Darkvision out to 60 feet sees it as in Dim Light.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_senses}','{"darkvision_feet":60}') WHERE id=$1`, e.mira)
	e.hitPlayer(3)
	if enc := e.encounter(); enc.Unseen(rival) || enc.Light.Darkvision[e.mira] != 60 {
		t.Fatalf("darkvision: %+v", enc.Light)
	}
	// Magical Darkness on the foe: Darkvision can't see through it. A
	// Continual Flame you carry, with you inside, is dispelled.
	var flame uuid.UUID
	e.must(testPool.QueryRow(t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties) VALUES($1,$2,'Torch','misc','common',jsonb_build_object('srd521_continual_flame',jsonb_build_object('cast_id','c','caster_id',$3::text,'started_at',0))) RETURNING id`, e.campaign, e.mira, e.mira.String()).Scan(&flame))
	e.area("darkness", areaOptions{distance: 60, size: 15, creatures: []uuid.UUID{rival, e.mira}})
	dark := e.cast("darkness", 3, e.mira)
	if !strings.Contains(dark.Results[0].Outcome, "magical Darkness") || !strings.Contains(dark.Results[0].Outcome, "Continual Flame you carry is dispelled") || e.scalar(`SELECT (properties ? 'srd521_continual_flame')::text FROM items WHERE id=$1`, flame) != "false" || e.concentrating() != "darkness" {
		t.Fatalf("darkness: %+v", dark.Results)
	}
	if !e.encounter().Unseen(rival) {
		t.Fatal("Darkvision saw into magical Darkness")
	}
	// Devil's Sight sees normally in it within 120 feet.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,invocations}','["devils-sight"]') WHERE id=$1`, e.mira)
	e.hitPlayer(3)
	if enc := e.encounter(); enc.Unseen(rival) || !slices.Contains(enc.Light.DevilsSight, e.mira) {
		t.Fatalf("Devil's Sight: %+v", enc.Light)
	}
	// Without a light ruling the encounter reads no light.
	e.exec(`UPDATE player_characters SET stats=stats-'srd521_scene_light' WHERE id=$1`, e.mira)
	e.hitPlayer(3)
	if e.encounter().Light != nil {
		t.Fatal("a light without a ruling")
	}
}

// #1581: Bane takes a d4 off each attack roll and saving throw of a creature
// that fails its Charisma save. Mira's spell save DC is 15.
func TestIntegrationBane(t *testing.T) {
	e := newCircleEnv(t, "Bane")
	e.entitle(srd521.BaneSpell)
	e.unavailable("bane", 1, "active encounter")
	rival := startWaveEncounter(t, e, false)
	// A creature without a ruled Charisma save isn't offered.
	if p := e.prepare(e.spell("bane", 1)); p.Available {
		t.Fatalf("no Charisma save: %+v", p)
	}
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,charisma_save_modifier}','0') WHERE id=$1`, rival)
	if p := e.prepare(e.spell("bane", 3)); !p.Available || p.MaxTargets != 5 {
		t.Fatalf("slot 3: %+v", p)
	}
	cast := e.cast("bane", 1, rival)
	if e.encounter().BaneOn(rival) == "" || e.concentrating() != "bane" || !strings.Contains(cast.Results[0].Outcome, "subtracts 1d4") {
		t.Fatalf("cast: %+v", cast.Results)
	}
	// Its attack: 15 + 2 - 4 = 13.
	turn := e.endTurnWith(15)
	if a := turn.NPC[0]; a.Bane == nil || a.Bane.Die != 4 || a.Total != 13 || !slices.Contains(a.SourceIDs, srd521.BaneSource) {
		t.Fatalf("attack: %+v", turn.NPC)
	}
	// Its Dexterity save against Sacred Flame: 14 + 1 would make DC 15; Bane's
	// 3 takes it to 12.
	e.dice.queue = []int{14}
	flame := e.cast("sacred-flame", 0, rival)
	if !strings.Contains(flame.Results[0].Outcome, "fails") {
		t.Fatalf("save: %+v", flame.Results)
	}
	// Ending Concentration ends it; a creature that succeeds is not affected.
	e.action(srd521.EndConcentration)
	if e.encounter().BaneOn(rival) != "" {
		t.Fatal("Bane outlived its Concentration")
	}
	e.endTurnWith(3)
	e.dice.face = 20
	if saved := e.cast("bane", 1, rival); !strings.Contains(saved.Results[0].Outcome, "no effect") || e.encounter().BaneOn(rival) != "" {
		t.Fatalf("saved: %+v", saved.Results)
	}
	e.dice.face = 3
}

// #1631 and #1632: Ray of Enfeeblement on a failed Constitution save gives the
// creature's Strength attacks Disadvantage and takes 1d8 off its damage until
// its end-of-turn save succeeds; on a success only its next attack roll before
// the caster's next turn has Disadvantage.
func TestIntegrationRayOfEnfeeblement(t *testing.T) {
	e := newCircleEnv(t, "Ray of Enfeeblement")
	e.entitle(srd521.RayOfEnfeeblementSpell)
	rival := startWaveEncounter(t, e, false)
	cast := e.cast("ray-of-enfeeblement", 2, rival)
	if !e.encounter().Enfeebled(rival) || !strings.Contains(cast.Results[0].Outcome, "subtracts 1d8") {
		t.Fatalf("cast: %+v", cast.Results)
	}
	// Its Unarmed Strike uses Strength: two d20s; its 1 damage loses 1d8 (8),
	// to 0. Its end-of-turn save, 15 + 2, ends the spell.
	hp := e.playerHP()
	turn := e.endTurnWith(15)
	a := turn.NPC[0]
	if !slices.Contains(a.Disadvantage, srd521.EnfeebledDisadvantage) || len(a.D20s) != 2 || a.Enfeebled == nil || a.Enfeebled.Before != 1 || a.Enfeebled.After != 0 || a.Damage != 0 || e.playerHP() != hp {
		t.Fatalf("attack: %+v", a)
	}
	if len(turn.Saves) != 1 || !turn.Saves[0].Success || e.encounter().Enfeebled(rival) {
		t.Fatalf("repeat: %+v", turn.Saves)
	}
	// A success: Disadvantage on its next attack roll only.
	e.refill()
	e.dice.face = 20
	if saved := e.cast("ray-of-enfeeblement", 2, rival); !strings.Contains(saved.Results[0].Outcome, "next attack roll") {
		t.Fatalf("saved: %+v", saved.Results)
	}
	e.dice.face = 3
	if turn := e.endTurnWith(15); !slices.Contains(turn.NPC[0].Disadvantage, srd521.EnfeebledNextDisadvantage) || turn.NPC[0].Enfeebled != nil {
		t.Fatalf("next attack: %+v", turn.NPC[0])
	}
	if turn := e.endTurnWith(15); len(turn.NPC[0].Disadvantage) != 0 {
		t.Fatalf("a later attack: %+v", turn.NPC[0])
	}
}

// #1611 and #1612: Hideous Laughter leaves a creature that fails its Wisdom
// save Prone and Incapacitated; it saves again at the end of its turns and,
// with Advantage, after taking damage. A success ends the spell and its
// conditions.
func TestIntegrationHideousLaughter(t *testing.T) {
	e := newCircleEnv(t, "Hideous Laughter")
	e.entitle(srd521.HideousLaughterSpell)
	rival := startWaveEncounter(t, e, false)
	if p := e.prepare(e.spell("hideous-laughter", 3)); !p.Available || p.MaxTargets != 3 {
		t.Fatalf("slot 3: %+v", p)
	}
	cast := e.cast("hideous-laughter", 1, rival)
	actor := e.actorOf(rival)
	if !actor.Prone || !actor.IsIncapacitated() || !strings.Contains(cast.Results[0].Outcome, "Prone and Incapacitated") {
		t.Fatalf("cast: %+v %+v", cast.Results, actor.Conditions)
	}
	// It takes no action and stays Prone; its end-of-turn save, 3 + 1, fails.
	turn := e.endTurnWith(3)
	if len(turn.NPC) != 0 || len(turn.Saves) != 1 || turn.Saves[0].Success || turn.Saves[0].Trigger != srd521.ZoneTurnEnd || !e.actorOf(rival).Prone {
		t.Fatalf("its turn: %+v %+v", turn.NPC, turn.Saves)
	}
	// Damage triggers a save with Advantage: Sacred Flame (save 3 fails, 3d8 of
	// 3s), then two d20s for the laughter, both 3: it fails.
	flame := payloadOf(t, e.confirm(e.request(e.spell("sacred-flame", 0), rival)))
	if len(flame.Saves) != 1 || flame.Saves[0].Trigger != "damage" || flame.Saves[0].Success || !strings.Contains(flame.Saves[0].Reason, "Advantage") {
		t.Fatalf("damage save: %+v", flame.Saves)
	}
	e.endTurnWith(3)
	// The next damage: 20 on the save ends the spell and both conditions.
	e.dice.queue = []int{3, 3, 3, 3, 20, 20}
	flame = payloadOf(t, e.confirm(e.request(e.spell("sacred-flame", 0), rival)))
	if len(flame.Saves) != 1 || !flame.Saves[0].Success || e.actorOf(rival).Prone || e.actorOf(rival).IsIncapacitated() {
		t.Fatalf("ending: %+v %+v", flame.Saves, e.actorOf(rival).Conditions)
	}
}

// #464: a Berserker of level 10 or more answers a hit from a creature within
// 5 feet with one melee attack against it, with its Reaction.
func TestIntegrationBerserkerRetaliation(t *testing.T) {
	f := newFeatureTable(t, "barbarian18")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"berserker"') WHERE id=$1`, f.actor)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 2, 2)
	hp := f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 20)
	enc := f.encounter()
	if !enc.DamagedPending() || !enc.Reaction.Pending.Damaged.Retaliate || enc.Reaction.Pending.Damaged.Rebuke || f.hp() != hp-1 {
		t.Fatalf("window: %+v hp %d", enc.Reaction, f.hp())
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterHellishRebuke, SlotLevel: 1}, "Hellish Rebuke can't answer this hit")
	f.refused(game.ActionIntent{Kind: combat.EncounterReact, EntryID: uuid.NewString()}, "a weapon you own")
	stowed := f.alsoEquip("mace", "Mace")
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, stowed)
	f.refused(game.ActionIntent{Kind: combat.EncounterReact, EntryID: stowed.String()}, "Hold the Mace first")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterReact, EntryID: f.weapon.String()})
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "reaction", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "Retaliation") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	foe := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 4}, actionStages[1:]...)
	request, result := f.races(request, 15, 4)
	attack := receiptAs[srd521.AttackReceipt](t, result)
	if attack.Outcome != "hit" || !slices.Contains(attack.SourceIDs, srd521.RetaliationSource) || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != foe-attack.Damage || !strings.Contains(result.Narrative, "Retaliation") {
		t.Fatalf("attack: %+v %s", attack, result.Narrative)
	}
	f.replays(request, result)
	if enc := f.encounter(); enc.Reaction.Pending != nil || !enc.Active().Player {
		t.Fatalf("after: %+v", enc.Reaction)
	}

	// #464: an Unarmed Strike needs no weapon. It deals 1 + Strength.
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 20)
	if enc := f.encounter(); !enc.DamagedPending() || !enc.Reaction.Pending.Damaged.Retaliate {
		t.Fatalf("empty-handed: %+v", enc.Reaction)
	}
	unarmed := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterReact, EntryID: entry}
	}
	f.refused(unarmed("grapple"), "Choose a weapon you own")
	f.refused(unarmed("damage+reckless"), "Choose a weapon you own")
	f.refused(unarmed(f.weapon.String()), "Hold the")
	p = f.previewIntent(unarmed(srd521.UnarmedDamage))
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "reaction", Amount: 1}}) || !strings.Contains(strings.Join(p.Options, " "), "Retaliation") || !slices.Contains(p.SourceIDs, srd521.RetaliationSource) {
		t.Fatalf("preview: %+v", p)
	}
	foe = f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	request = f.request(p, f.target)
	f.rollsBack(request, []int{15}, actionStages[1:]...)
	request, result = f.races(request, 15)
	f.replays(request, result)
	strike := receiptAs[srd521.UnarmedReceipt](t, result)
	if strike.Attack == nil || strike.Attack.Outcome != "hit" || strike.Attack.Damage < 2 || !slices.Contains(strike.SourceIDs, srd521.RetaliationSource) || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != foe-strike.Attack.Damage {
		t.Fatalf("strike: %+v %s", strike, result.Narrative)
	}
	has(t, result.Narrative, "Retaliation.")
	if enc := f.encounter(); enc.Reaction.Pending != nil || !enc.Active().Player || !enc.Budget.Action {
		t.Fatalf("after the strike: %+v", enc)
	}
	// It can knock the creature out.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 20)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		f.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, f.target)
		e.SetHP(f.target, 1)
		return nil
	})
	f.roll(f.request(f.previewIntent(unarmed(srd521.UnarmedDamage+"+"+srd521.KnockOutOption)), f.target), 15)
	f.asleep(f.target, srd521.KnockOutResting)

	// A level 7 Berserker has no Retaliation: the hit opens nothing.
	young := newFeatureTable(t, "barbarian7")
	young.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"berserker"') WHERE id=$1`, young.actor)
	young.openFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 2, 2)
	young.act(combat.EncounterEndTurn, "", uuid.Nil, 20)
	if enc := young.encounter(); enc.Reaction.Pending != nil || !enc.Active().Player {
		t.Fatalf("level 7: %+v", enc.Reaction)
	}
}
