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
)

// alsoEquip equips one more weapon beside the ones already equipped.
func (f *featureTable) alsoEquip(id, name string) uuid.UUID {
	f.t.Helper()
	var item uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,$3,'weapon','common',true,jsonb_build_object('srd521_id',$4::text))RETURNING id`, f.campaign, f.actor, name, id).Scan(&item))
	return item
}

// spellRuled gives the creature the trusted spell rulings its turn saves
// read: Constitution +2 and Wisdom +1.
func (f *featureTable) spellRuled(id uuid.UUID) {
	f.t.Helper()
	target := map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 5, "line_of_sight": true, "cover": "none", "willing": false, "max_hp": 200, "dexterity_save_modifier": 1}
	defense := map[string]any{"profile": "spell-defense-v1", "armor_class": 14, "constitution_save_modifier": 2, "wisdom_save_modifier": 1, "plant": false, "sleeps": true, "exhaustion_immune": false}
	f.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_spell_target',$2::jsonb,'srd521_spell_defense',$3::jsonb) WHERE id=$1`, id, encodeJSON(f.t, target), encodeJSON(f.t, defense))
}

// #491 (#2150): the Light property's extra attack, with the Bonus Action or,
// with Nick, as part of the Attack action. The Fighter (Strength 16) has the
// Dagger (Nick) and the Shortsword (Vex) as Weapon Mastery choices; the Wolf
// has 100 Hit Points.
func TestIntegrationLightExtraAttackAndNick(t *testing.T) {
	f := newMasteryTable(t, "Dagger", "Shortsword")
	dagger := f.equip("dagger", "Dagger")
	shortsword := f.alsoEquip("shortsword", "Shortsword")
	hp := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }

	// No Light attack yet this turn, so no extra attack.
	f.refused(attackIntent(shortsword, "light"), "follows an attack with a Light weapon")
	f.refused(attackIntent(dagger, "nick"), "follows an attack with a Light weapon")
	f.refused(attackIntent(shortsword, "light", "nick"), "")

	// The Attack action with the Dagger: d20 15, d4 3 + 3 = 6.
	first := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, dagger.String(), f.target, 15, 3))
	if first.Damage != 6 || f.encounter().Budget.LightWeapon != dagger.String() {
		t.Fatalf("first attack: %+v budget %+v", first, f.encounter().Budget)
	}
	// The same weapon can't make the extra attack, and the Shortsword has no Nick.
	f.refused(attackIntent(dagger, "light"), "different Light weapon")
	f.refused(attackIntent(shortsword, "nick"), "Nick needs")

	// The Bonus Action extra attack with the Shortsword: d20 15, d6 4, and no
	// Strength modifier.
	p := f.previewIntent(attackIntent(shortsword, "light", "no-mastery"))
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "bonus-action", Amount: 1}}) || !strings.Contains(strings.Join(p.Options, " "), "Light: one extra attack") {
		t.Fatalf("light preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 4}, actionStages[1:]...)
	request, result := f.races(request, 15, 4)
	extra := receiptAs[srd521.AttackReceipt](t, result)
	if extra.Outcome != "hit" || extra.Damage != 4 || hp() != 90 || f.encounter().Budget.BonusAction || !f.encounter().Budget.LightUsed || !strings.HasPrefix(result.Narrative, "Light:") {
		t.Fatalf("light: %+v hp %d budget %+v %s", extra, hp(), f.encounter().Budget, result.Narrative)
	}
	f.replays(request, result)
	f.refused(attackIntent(dagger, "light"), "different Light weapon")

	// Next turn: the Shortsword attacks, then the Dagger's Nick attack costs no
	// Bonus Action (d20 15, d4 2).
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.act(srd521.MartialAttack, shortsword.String()+"+no-mastery", f.target, 15, 4)
	p = f.previewIntent(attackIntent(dagger, "nick"))
	if !p.Available || len(p.Costs) != 0 || !strings.Contains(strings.Join(p.Options, " "), "Nick:") {
		t.Fatalf("nick preview: %+v", p)
	}
	nick := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 15, 2))
	if nick.Damage != 2 || hp() != 90-7-2 || !f.encounter().Budget.BonusAction || nick.Mastery != nil {
		t.Fatalf("nick: %+v hp %d budget %+v", nick, hp(), f.encounter().Budget)
	}
	// Once per turn, however it is paid.
	f.refused(attackIntent(dagger, "light"), "already made")
}

// #916 and #917 (#2156): Searing Smite after a hit, then its burn and
// Constitution save at the start of each of the target's turns.
func TestIntegrationSearingSmiteBurnsEachTurn(t *testing.T) {
	// Level 5, Charisma 16: spell save DC 14, slots 4 and 2.
	f := newResourceTable(t, "paladin", 5, 16)
	f.entitlePaladinCasting(srd521.SearingSmiteSpell, srd521.CureWoundsSpell)
	f.wolfFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }
	searing := func(slot int) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.SearingSmiteSpell, SlotLevel: slot}
	}
	f.refused(searing(1), "needs a hit you made")

	// A hit opens the window; the burn needs the creature's ruled save.
	f.act(combat.EncounterUnarmed, "damage", f.target, 15)
	f.refused(searing(1), "Constitution saving throw")
	f.spellRuled(f.target)

	start := hp()
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(srd521.SearingSmiteSpell, 2)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{2, 3}, actionStages[1:]...)
	request, result := f.races(request, 2, 3)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	effects := f.encounter().TurnEffectsOn(f.target)
	// A level 2 slot is 2d6.
	if receipt.SlotLevel != 2 || len(receipt.Dice) != 2 || receipt.Total != 5 || hp() != start-5 || f.playerActor().Smite != nil || len(effects) != 1 || effects[0].Dice != 2 || effects[0].DC != 14 || effects[0].ID != request.ActionID.String() {
		t.Fatalf("receipt: %+v hp %d effects %+v", receipt, hp(), effects)
	}
	f.replays(request, result)

	// The Wolf's turn starts: 2d6 (1 and 1) first, then the save, d20 5 + 2,
	// fails; the bite (d20 1) misses.
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1, 5, 1)
	saves := payloadOf(t, turn).Saves
	if hp() != start-7 || len(saves) != 1 || saves[0].Damage != 2 || saves[0].Success || len(f.encounter().TurnEffectsOn(f.target)) != 1 || !strings.Contains(turn.Narrative, "keeps burning") {
		t.Fatalf("first burn: hp %d saves %+v %s", hp(), saves, turn.Narrative)
	}
	// Its next turn: 3 more damage, then a successful save ends the spell.
	turn = f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 2, 20, 1)
	saves = payloadOf(t, turn).Saves
	if hp() != start-10 || len(saves) != 1 || !saves[0].Success || len(f.encounter().TurnEffects) != 0 || !strings.Contains(turn.Narrative, "Searing Smite ends") {
		t.Fatalf("ending save: hp %d saves %+v %s", hp(), saves, turn.Narrative)
	}
	// No burn without the spell.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
}

// #907 (#2156): Command. Mira is the level 11 Cleric (spell save DC 15); the
// rival's Wisdom save is +1.
func TestIntegrationCommand(t *testing.T) {
	e := newCircleEnv(t, "Command")
	e.entitle(srd521.CommandSpell)
	e.unavailable("command:grovel", 1, "active encounter")
	rival := startWaveEncounter(t, e, false)

	// Only the five words, and one of them is required.
	for _, entry := range []string{"command", "command:dance"} {
		if p := e.prepare(e.spell(entry, 1)); p.Available {
			t.Fatalf("%s: %+v", entry, p)
		}
	}
	if p := e.prepare(e.spell("command:halt", 2)); !p.Available || p.MaxTargets != 2 {
		t.Fatalf("slot 2: %+v", p)
	}

	// Grovel: the save (d20 3) fails; on its turn the rival falls Prone and
	// takes no action.
	cast := e.cast("command:grovel", 1, rival)
	if !strings.Contains(cast.Results[0].Outcome, "fails the Wisdom save") || !strings.Contains(cast.Results[0].Outcome, "Prone") || len(e.encounter().TurnEffectsOn(rival)) != 1 {
		t.Fatalf("grovel: %+v", cast)
	}
	turn := e.endTurnWith(3)
	if len(turn.NPC) != 0 || !e.actorOf(rival).Prone || len(e.encounter().TurnEffects) != 0 {
		t.Fatalf("groveling turn: %+v prone %t", turn.NPC, e.actorOf(rival).Prone)
	}
	// The word lasts one turn: the next one is ordinary.
	if turn = e.endTurnWith(3); len(turn.NPC) != 1 {
		t.Fatalf("ordinary turn: %+v", turn.NPC)
	}

	// A successful save does nothing.
	e.refill()
	e.dice.face = 20
	if saved := e.cast("command:halt", 1, rival); !strings.Contains(saved.Results[0].Outcome, "succeeds") || len(e.encounter().TurnEffects) != 0 {
		t.Fatalf("saved: %+v", saved)
	}
	e.dice.face = 3
	e.endTurnWith(3)

	// Approach: from 30 feet the rival comes within 5 feet and ends its turn.
	e.mutateEncounter(func(enc *combat.Encounter) {
		d := 30
		enc.Space.DistanceFeet = &d
	})
	e.refill()
	e.cast("command:approach", 1, rival)
	if turn = e.endTurnWith(3); len(turn.NPC) != 0 || *e.encounter().Space.DistanceFeet != 5 {
		t.Fatalf("approach: %+v distance %d", turn.NPC, *e.encounter().Space.DistanceFeet)
	}

	// Flee: it moves away and does not attack.
	e.refill()
	e.cast("command:flee", 1, rival)
	if turn = e.endTurnWith(3); len(turn.NPC) != 0 || *e.encounter().Space.DistanceFeet <= 5 {
		t.Fatalf("flee: %+v distance %d", turn.NPC, *e.encounter().Space.DistanceFeet)
	}

	// Beyond 60 feet no creature is offered.
	e.mutateEncounter(func(enc *combat.Encounter) {
		d := 65
		enc.Space.DistanceFeet = &d
	})
	e.refill()
	e.unavailable("command:halt", 1, "No eligible")
}

// #928 (#2156): Shining Smite after a hit; attack rolls against the target
// have Advantage while the Paladin concentrates.
func TestIntegrationShiningSmiteGivesAdvantageWhileConcentrating(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.entitlePaladinCasting(srd521.ShiningSmiteSpell, srd521.CureWoundsSpell)
	f.wolfFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }
	f.act(combat.EncounterUnarmed, "damage", f.target, 15)
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.ShiningSmiteSpell, SlotLevel: 1}, "")

	start := hp()
	p := f.cast(srd521.ShiningSmiteSpell, 2)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{2, 3}, actionStages[1:]...)
	request, result := f.races(request, 2, 3)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.Total != 5 || len(receipt.Dice) != 2 || hp() != start-5 || !f.encounter().Shining(f.target) || f.sheet().Concentration == nil {
		t.Fatalf("receipt: %+v hp %d effects %+v", receipt, hp(), f.encounter().TurnEffects)
	}
	f.replays(request, result)

	// The Wolf's turn (a bite missing on 1) does nothing to it; the next
	// Unarmed Strike rolls two d20s.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	strike := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage", f.target, 2, 15))
	if strike.Attack.Outcome != "hit" || !slices.Contains(strike.Attack.Advantage, combat.ShiningAdvantage) {
		t.Fatalf("strike: %+v", strike.Attack)
	}
	// When the Concentration ends, the next action ends the spell before its
	// roll, and with it the Advantage.
	f.exec(`UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}' WHERE id=$1`, f.actor)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	strike = receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage", f.target, 15))
	if slices.Contains(strike.Attack.Advantage, combat.ShiningAdvantage) || f.encounter().Shining(f.target) {
		t.Fatalf("after: %+v effects %+v", strike.Attack, f.encounter().TurnEffects)
	}
}
