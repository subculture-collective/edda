//go:build integration

package handlers_test

import (
	"context"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The first spell-coverage wave runs through the spell cohort path, so these
// tests entitle the isolated Cleric fixture to it. Mira is level 11 (spell save
// DC 15; slots 4, 3, 3, 3, 2 and 1). A die shows min(face, sides): face 3 fails a
// save and rolls 3 on every damage die, face 20 passes a save.

func (e *circleEnv) mushroomPowder(gp int) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,properties,quantity) VALUES($1,$2,'Mushroom powder','misc','common',$3,1) RETURNING id`, e.campaign, e.mira, e.encode(map[string]any{"srd521_id": "mushroom-powder", "value_gp": gp})).Scan(&id))
	return id
}

func (e *circleEnv) capability(id uuid.UUID, spell string) bool {
	e.t.Helper()
	return slices.ContainsFunc(e.sheetOf(id).Capabilities, func(c srd521.Capability) bool { return c.ID == spell })
}

func TestIntegrationInflictWounds(t *testing.T) {
	e := newCircleEnv(t, "Inflict Wounds")
	e.entitle("inflict-wounds")
	touched := e.creature("Touched ghoul", 200, 5, "none")
	far := e.creature("Far ghoul", 200, 10, "none")
	hidden := e.creature("Hidden ghoul", 200, 5, "none")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,hidden}','true') WHERE id=$1`, hidden)

	// A creature in touch only: not one 10 feet away, not one hidden.
	var offered []uuid.UUID
	for _, target := range e.prepare(e.spell("inflict-wounds", 1)).Targets {
		offered = append(offered, target.ID)
	}
	if !slices.Contains(offered, touched) || slices.Contains(offered, far) || slices.Contains(offered, hidden) {
		t.Fatalf("targets: %v", offered)
	}
	e.unavailable("inflict-wounds", 0, "level 1")

	// d20 3 + Constitution 2 fails DC 15: 2d10 (3 each) Necrotic, one more d10
	// for each slot level above 1.
	hit := e.cast("inflict-wounds", 1, touched)
	if hit.SlotLevel != 1 || hit.Total != 6 || len(hit.Dice) != 2 || e.hp(touched) != "194" || !strings.Contains(hit.Results[0].Outcome, "fails") {
		t.Fatalf("Inflict Wounds: %+v hp=%s", hit, e.hp(touched))
	}
	if up := e.cast("inflict-wounds", 3, touched); up.Total != 12 || len(up.Dice) != 4 || e.hp(touched) != "182" {
		t.Fatalf("slot 3: %+v hp=%s", up, e.hp(touched))
	}
	// A success takes half of 2d10 (10 each at face 20): 20 rolled, 10 taken.
	e.dice.face = 20
	if saved := e.cast("inflict-wounds", 1, touched); saved.Total != 20 || e.hp(touched) != "172" || !strings.Contains(saved.Results[0].Outcome, "succeeds") {
		t.Fatalf("save: %+v hp=%s", saved, e.hp(touched))
	}
}

func TestIntegrationHeal(t *testing.T) {
	e := newCircleEnv(t, "Heal")
	e.entitle("heal")
	instance := func(id, condition, source string) map[string]any {
		return map[string]any{"id": id, "condition": condition, "source": "srd-5.2.1:content/" + source}
	}
	e.exec(`UPDATE player_characters SET hp=10,max_hp=200,stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(map[string]any{"instances": []map[string]any{
		instance("venom-a", "poisoned", "monsters/giant-spider"), instance("venom-b", "poisoned", "monsters/giant-wasp"),
		instance("dark", "blinded", "spells/darkness"), instance("held", "paralyzed", "monsters/ghoul"),
	}}))
	e.exec(`UPDATE player_characters SET hp=40 WHERE id=$1`, e.mira)

	// Only the caster and its owner's characters are offered; no slot below 6.
	var offered []uuid.UUID
	for _, target := range e.prepare(e.spell("heal", 6)).Targets {
		offered = append(offered, target.ID)
	}
	if len(offered) != 2 || !slices.Contains(offered, e.mira) || !slices.Contains(offered, e.bram) {
		t.Fatalf("targets: %v", offered)
	}
	e.unavailable("heal", 5, "level 6")

	// 70 Hit Points, the Blinded and Poisoned conditions gone from every source,
	// Paralyzed kept. It rolls nothing.
	calls := e.dice.calls
	heal := e.cast("heal", 6, e.bram)
	conditions := e.scalar(`SELECT stats->'srd521_conditions'->>'instances' FROM player_characters WHERE id=$1`, e.bram)
	if heal.SlotLevel != 6 || heal.Total != 70 || e.dice.calls != calls || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.bram) != "80" || !strings.Contains(heal.Results[0].Outcome, "poisoned") || !strings.Contains(heal.Results[0].Outcome, "blinded") {
		t.Fatalf("Heal: %+v", heal)
	}
	if strings.Contains(conditions, "venom") || strings.Contains(conditions, "dark") || !strings.Contains(conditions, "held") {
		t.Fatalf("conditions left: %s", conditions)
	}

	// A level 7 slot heals 80, and the cap is the Hit Point maximum.
	e.promote()
	e.exec(`UPDATE player_characters SET hp=190,max_hp=200 WHERE id=$1`, e.bram)
	if up := e.cast("heal", 7, e.bram); up.Total != 80 || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.bram) != "200" || !strings.Contains(up.Results[0].Outcome, "no Blinded, Deafened or Poisoned condition") {
		t.Fatalf("slot 7: %+v", up)
	}
}

func TestIntegrationCapabilitySpells(t *testing.T) {
	e := newCircleEnv(t, "Capability spells")
	e.entitle("comprehend-languages", "speak-with-animals", "see-invisibility", "tongues", "true-seeing", "jump", "telepathic-bond")
	e.setClock(1000)

	// Self spells: the caster alone, listed from the cast to the end of the span.
	for _, c := range []struct {
		spell   string
		seconds int
	}{{"comprehend-languages", 3600}, {"speak-with-animals", 600}, {"see-invisibility", 3600}} {
		slot := 2
		cast := e.cast(c.spell, slot, e.mira)
		if p := e.prepare(e.spell(c.spell, slot)); len(p.Targets) != 1 || p.Targets[0].ID != e.mira {
			t.Fatalf("%s targets: %+v", c.spell, p.Targets)
		}
		if !e.capability(e.mira, c.spell) || e.capability(e.bram, c.spell) {
			t.Fatalf("%s: not listed on the caster alone", c.spell)
		}
		e.setClock(cast.TimeAfter + c.seconds - 1)
		if !e.capability(e.mira, c.spell) {
			t.Fatalf("%s ended early", c.spell)
		}
		e.setClock(cast.TimeAfter + c.seconds)
		if e.capability(e.mira, c.spell) {
			t.Fatalf("%s outlived its span", c.spell)
		}
		e.setClock(1000)
	}

	// Comprehend Languages and Speak with Animals are Rituals: no slot, 10 minutes more.
	slots := e.slotsLeft()
	ritual := e.cast("comprehend-languages:ritual", 0, e.mira)
	if ritual.SlotLevel != 0 || ritual.TimeAfter-ritual.TimeBefore != 606 || e.slotsLeft() != slots || !e.capability(e.mira, "comprehend-languages") {
		t.Fatalf("ritual: %+v", ritual)
	}
	e.unavailable("see-invisibility:ritual", 0, "Choose one")
	e.setClock(1000)

	// Tongues: a willing creature in touch. An unwilling one is not offered.
	e.cast("tongues", 3, e.bram)
	if !e.capability(e.bram, "tongues") || e.capability(e.mira, "tongues") {
		t.Fatal("Tongues is on its target alone")
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", false)))
	if p := e.prepare(e.spell("tongues", 3)); len(p.Targets) != 1 {
		t.Fatalf("an unwilling creature was offered: %+v", p.Targets)
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))

	e.refill()
	// Jump: a Bonus Action, one creature, one more for each slot level above 1.
	if p := e.prepare(e.spell("jump", 1)); !p.Available || p.MaxTargets > 1 || p.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("Jump at slot 1: %+v", p)
	}
	if p := e.prepare(e.spell("jump", 3)); p.MaxTargets != 3 {
		t.Fatalf("Jump at slot 3: %+v", p)
	}
	e.cast("jump", 2, e.mira, e.bram)
	if !e.capability(e.mira, "jump") || !e.capability(e.bram, "jump") {
		t.Fatal("Jump on both")
	}
	e.setClock(1000 + 60)
	if e.capability(e.bram, "jump") {
		t.Fatal("Jump outlived its minute")
	}

	// Telepathic Bond links up to eight willing creatures in sight within 30 feet,
	// and can be cast as a Ritual.
	if p := e.prepare(e.spell("telepathic-bond", 5)); !p.Available || p.MaxTargets != 8 || len(p.Targets) != 2 {
		t.Fatalf("Telepathic Bond: %+v", p)
	}
	e.cast("telepathic-bond", 5, e.mira, e.bram)
	if !e.capability(e.mira, "telepathic-bond") || !e.capability(e.bram, "telepathic-bond") {
		t.Fatal("Telepathic Bond on both")
	}
	if ritual := e.cast("telepathic-bond:ritual", 0, e.bram); ritual.SlotLevel != 0 || ritual.TimeAfter-ritual.TimeBefore != 606 {
		t.Fatalf("ritual: %+v", ritual)
	}

	// True Seeing consumes mushroom powder worth 25+ GP, once.
	e.setClock(5000)
	e.unavailable("true-seeing", 6, "mushroom powder")
	e.mushroomPowder(24)
	e.unavailable("true-seeing", 6, "mushroom powder")
	powder := e.mushroomPowder(25)
	if p := e.prepare(e.spell("true-seeing", 6)); !p.Available || len(p.Costs) < 2 || p.Costs[len(p.Costs)-1].ResourceID != "mushroom-powder" {
		t.Fatalf("preview: %+v", p)
	}
	req := e.request(e.spell("true-seeing", 6), e.bram)
	first := e.confirm(req)
	if !sameTurnResult(first, e.confirm(req)) || e.scalar(`SELECT quantity::text FROM items WHERE id=$1`, powder) != "0" || !e.capability(e.bram, "true-seeing") || e.capability(e.mira, "true-seeing") {
		t.Fatal("True Seeing")
	}
	if !strings.Contains(receiptAs[srd521.CohortCastReceipt](t, first).Results[0].Outcome, "Truesight") {
		t.Fatal("the receipt names the sense")
	}
}

func TestIntegrationMoonbeamZone(t *testing.T) {
	e := newCircleEnv(t, "Moonbeam")
	e.entitle("moonbeam", "inflict-wounds")
	rival := e.creature("Rival", 200, 5, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, rival, e.mira.String())
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, rival))
	if !e.encounter().Active().Player {
		e.action(combat.EncounterEndTurn)
	}

	// Inflict Wounds reaches the foe within touch, in an encounter.
	e.dice.face = 3
	if touch := e.cast("inflict-wounds", 1, rival); touch.Total != 6 || e.hp(rival) != "194" {
		t.Fatalf("Inflict Wounds: %+v hp=%s", touch, e.hp(rival))
	}
	e.action(combat.EncounterEndTurn)
	e.dice.face = 3
	e.refill()

	// The Cylinder is exactly 5 feet in radius, within 120 feet.
	e.area("moonbeam", areaOptions{distance: 121, size: 5, creatures: []uuid.UUID{rival}})
	e.unavailable("moonbeam", 2, "ruled")
	e.area("moonbeam", areaOptions{distance: 120, size: 10, creatures: []uuid.UUID{rival}})
	e.unavailable("moonbeam", 2, "ruled")
	e.area("moonbeam", areaOptions{distance: 120, size: 5, creatures: []uuid.UUID{rival}})
	hp := e.hp(rival)
	beam := e.cast("moonbeam", 2, e.mira)
	if beam.Total != 6 || len(beam.Dice) != 2 || e.encounter().Zone == nil || e.encounter().Zone.Spell != "moonbeam" || e.hp(rival) == hp {
		t.Fatalf("Moonbeam: %+v zone=%+v", beam, e.encounter().Zone)
	}
	// The creature saves again where it ends its turn, once per turn, and the
	// receipt says what type of damage it took.
	hp = e.hp(rival)
	e.dice.face = 3
	turn := payloadOf(t, e.action(combat.EncounterEndTurn))
	if len(turn.Saves) != 1 || turn.Saves[0].Trigger != "turn-end" || turn.Saves[0].Damage != 6 || !strings.Contains(turn.Saves[0].Reason, "radiant") || e.hp(rival) == hp {
		t.Fatalf("turn end: %+v", turn.Saves)
	}
	// Concentration ends: the zone is gone.
	e.action(srd521.EndConcentration)
	if e.encounter().Zone != nil {
		t.Fatal("the zone outlived its concentration")
	}
}
