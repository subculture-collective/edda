//go:build integration

package handlers_test

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// The Sorcerer spell items of tracker #2151 that the cohort carries in this
// wave: Dominate Person (#1299), Dominate Monster (#1296), Prismatic Spray rays
// 1 to 5 (#1387) and Dragon's Breath (#1302). The table is a level 17 Sorcerer
// (Charisma 16: Proficiency Bonus 6, save DC 17; slots 4, 3, 3, 3, 3, 2, 2, 1
// and 1) facing the spatial fixture's foe at 5 feet. The foe's Wisdom and
// Dexterity saves are +1: a die shows its face minus one, so face 3 fails DC 17
// and face 20 succeeds. A save with Advantage rolls two d20.

func newCoverage7Table(t *testing.T, spells ...string) *featureTable {
	t.Helper()
	f := newSorcererTable(t, 17)
	f.entitleCasting(spells, nil)
	f.spellRuled(f.target)
	return f
}

// humanoid states whether the foe is a Humanoid.
func (f *featureTable) humanoid(is bool) {
	f.t.Helper()
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}',$2::jsonb) WHERE id=$1`, f.target, map[bool]string{true: "true", false: "false"}[is])
}

// endTurnAnyway ends the player's turn through the foe's, whatever it does.
func (f *featureTable) endTurnAnyway() {
	f.t.Helper()
	f.faces.faces, f.faces.calls = slices.Repeat([]int{3}, 40), 0
	_, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil))
	f.must(err)
	if !f.encounter().Active().Player {
		f.t.Fatal("the turn did not return to the player")
	}
}

// refill restores every spell slot.
func (f *featureTable) refill() {
	f.t.Helper()
	f.spend(map[string]any{"slots_spent": []int{}})
}

// bystander adds a known creature outside the encounter, 30 feet away, with the
// rulings its Dexterity save reads.
func (f *featureTable) bystander(name string) uuid.UUID {
	f.t.Helper()
	target := map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 30, "line_of_sight": true, "cover": "none", "willing": false, "max_hp": 200, "dexterity_save_modifier": 1}
	defense := map[string]any{"profile": "spell-defense-v1", "armor_class": 14, "constitution_save_modifier": 2, "wisdom_save_modifier": 1, "plant": false, "sleeps": true, "exhaustion_immune": false}
	var id uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id,properties)VALUES($1,$2,200,$3,jsonb_build_object('srd521_spell_target',$4::jsonb,'srd521_spell_defense',$5::jsonb))RETURNING id`, f.campaign, name, f.location(), encodeJSON(f.t, target), encodeJSON(f.t, defense)).Scan(&id))
	f.exec(`UPDATE session_logs SET npcs_involved=array_append(npcs_involved,$2) WHERE campaign_id=$1 AND turn_number=1`, f.campaign, id)
	return id
}

// ruleArea gives the caster a ruled area for spell that names creatures.
func (f *featureTable) ruleArea(spell string, size int, creatures ...uuid.UUID) {
	f.t.Helper()
	ruling := map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 0, "clear_path": true, "size_feet": size, "creature_ids": creatures, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',COALESCE(stats->'srd521_spell_areas','{}'::jsonb)||jsonb_build_object($2::text,$3::jsonb)) WHERE id=$1`, f.actor, spell, encodeJSON(f.t, ruling))
}

func (f *featureTable) hpOf(id uuid.UUID) int {
	f.t.Helper()
	return f.number(`SELECT hp FROM npcs WHERE id=$1`, id)
}

func (f *featureTable) slotSpent(level int) int {
	f.t.Helper()
	spent := f.ledger().SlotsSpent
	if level > len(spent) {
		return 0
	}
	return spent[level-1]
}

// #1299: Dominate Person. A Humanoid the caster sees within 60 feet saves with
// Advantage while the caster fights it, or is Charmed by the caster while it
// concentrates, for the span the slot gives. The preview writes nothing; the
// cast commits once under failure, a race and a replay.
func TestIntegrationDominatePersonCharmsAHumanoid(t *testing.T) {
	f := newCoverage7Table(t, srd521.DominatePersonSpell)
	dominate := func(slot int) game.ActionIntent { return castIntent(srd521.DominatePersonSpell, slot) }
	f.refused(dominate(7), "active encounter")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(dominate(4), "level 5")
	f.refused(castIntent(srd521.DominatePersonSpell+":attack", 7), "Choose one of the entitled spells")
	// The foe's type is unstated, so it is not offered.
	f.refused(dominate(7), "No eligible")

	// A creature that is not a Humanoid looks like a successful save: the slot
	// is spent, no die is rolled and nothing is charmed.
	f.humanoid(false)
	beast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(dominate(5)), f.target)))
	if len(beast.Results) != 1 || !strings.Contains(beast.Results[0].Outcome, "the spell has no effect on it") || f.foe().HasFromSource(srd521.ConditionCharmed, srd521.DominatePersonSource) || len(f.encounter().Afflictions) != 0 {
		t.Fatalf("Beast: %+v", beast)
	}
	if f.slotSpent(5) != 1 {
		t.Fatalf("slots: %v", f.ledger().SlotsSpent)
	}
	f.endTurnAnyway()

	// A Humanoid: slot 7 is 1 hour. The preview rolls nothing and writes nothing.
	f.humanoid(true)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(dominate(7))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-7", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "Replaces your current concentration") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	// Two d20: the caster fights the creature, so it saves with Advantage.
	f.rollsBack(request, []int{3, 3}, actionStages...)
	request, result := f.races(request, 3, 3)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "fails the Wisdom save") || !strings.Contains(receipt.Results[0].Outcome, "Charmed by you while you concentrate") || !strings.Contains(receipt.Results[0].Outcome, "not played yet") || receipt.SlotLevel != 7 {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)
	c := f.concentrationOf()
	if c == nil || c.Spell != srd521.DominatePersonSpell || c.ExpiresAt-c.StartedAt != 3600 || f.slotSpent(7) != 1 {
		t.Fatalf("concentration %+v slots %v", c, f.ledger().SlotsSpent)
	}
	enc := f.encounter()
	if !f.foe().HasFromSource(srd521.ConditionCharmed, srd521.DominatePersonSource) || !f.foe().HasFrom(srd521.ConditionCharmed, f.actor.String()) || len(enc.Afflictions) != 1 || !enc.Afflictions[0].Concentration || enc.Afflictions[0].Spell != srd521.DominatePersonSpell || enc.Afflictions[0].DamageEnds {
		t.Fatalf("charm: %+v %+v", f.foe().Instances, enc.Afflictions)
	}
	f.endTurnAnyway()

	// A level 6 slot lasts 10 minutes, a level 8 slot 8 hours. A success on the
	// save leaves nothing, and a creature charmed already is not charmed twice.
	for slot, seconds := range map[int]int{6: 600, 8: 28800} {
		got := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(dominate(slot)), f.target), 3, 3))
		if c := f.concentrationOf(); c == nil || c.Spell != srd521.DominatePersonSpell || c.ExpiresAt-c.StartedAt != seconds || got.SlotLevel != slot {
			t.Fatalf("slot %d: concentration %+v", slot, c)
		}
		f.endTurnAnyway()
	}
	saved := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(dominate(5)), f.target), 20, 20))
	if c := f.concentrationOf(); len(saved.Results) != 1 || !strings.Contains(saved.Results[0].Outcome, "succeeds on the Wisdom save: no effect") || c == nil || c.ExpiresAt-c.StartedAt != 60 {
		t.Fatalf("success: %+v %+v", saved.Results, f.concentrationOf())
	}
}

// Dominate Person's charm ends with the Concentration, as every Concentration
// charm does; the Charmed foe takes its turn without attacking its charmer.
func TestIntegrationDominatePersonEndsWithConcentration(t *testing.T) {
	f := newCoverage7Table(t, srd521.DominatePersonSpell, srd521.HoldPersonSpell)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.humanoid(true)
	f.roll(f.request(f.previewIntent(castIntent(srd521.DominatePersonSpell, 5)), f.target), 3, 3)
	if !f.foe().HasFromSource(srd521.ConditionCharmed, srd521.DominatePersonSource) {
		t.Fatal("not charmed")
	}
	// Its turn: a charmed creature rolls no attack against its charmer.
	turn := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil))
	if !f.foe().HasFromSource(srd521.ConditionCharmed, srd521.DominatePersonSource) || strings.Contains(turn.Narrative, "hit") && strings.Contains(turn.Narrative, "damage") {
		t.Fatalf("turn: %s %+v", turn.Narrative, f.foe().Instances)
	}
	// A new Concentration ends the charm.
	f.roll(f.request(f.previewIntent(castIntent(srd521.HoldPersonSpell, 2)), f.target), 3)
	if f.foe().HasFromSource(srd521.ConditionCharmed, srd521.DominatePersonSource) || len(f.encounter().Afflictions) != 0 {
		t.Fatalf("the charm outlived its Concentration: %+v %+v", f.foe().Instances, f.encounter().Afflictions)
	}
}

// #1296: Dominate Monster takes any creature, at level 8: 1 hour with a level 8
// slot and 8 hours with a level 9 slot, never the 1 minute of Dominate Person.
func TestIntegrationDominateMonsterCharmsAnyCreature(t *testing.T) {
	f := newCoverage7Table(t, srd521.DominateMonsterSpell)
	dominate := func(slot int) game.ActionIntent { return castIntent(srd521.DominateMonsterSpell, slot) }
	f.refused(dominate(8), "active encounter")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(dominate(7), "level 8")
	// No type is needed: a Beast or a Humanoid is eligible, and a type left
	// unstated is eligible alike.
	f.humanoid(false)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(dominate(8))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-8", Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{3, 3}, actionStages...)
	request, result := f.races(request, 3, 3)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "Charmed by you while you concentrate") || receipt.SlotLevel != 8 {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)
	c := f.concentrationOf()
	if c == nil || c.Spell != srd521.DominateMonsterSpell || c.ExpiresAt-c.StartedAt != 3600 || !f.foe().HasFromSource(srd521.ConditionCharmed, srd521.DominateMonsterSource) || f.slotSpent(8) != 1 {
		t.Fatalf("concentration %+v slots %v", c, f.ledger().SlotsSpent)
	}
	f.endTurnAnyway()
	f.humanoid(true)
	f.roll(f.request(f.previewIntent(dominate(9)), f.target), 3, 3)
	if c := f.concentrationOf(); c == nil || c.ExpiresAt-c.StartedAt != 28800 || f.slotSpent(9) != 1 {
		t.Fatalf("slot 9: %+v", c)
	}
}

var hexPattern = regexp.MustCompile(`[0-9a-f]{8,}`)

// #1387: Prismatic Spray. Each creature in the ruled 60-foot Cone rolls its own
// d8 and Dexterity save; rays 1 to 5 deal 12d6 of their type (half on a
// success), and a higher slot adds nothing. A creature that rolls 6, 7 or 8 is
// unaffected here (#1388, #1389, #1390), rolls no save and costs the cast no
// more. The preview picks no ray.
func TestIntegrationPrismaticSprayRollsEachCreaturesRay(t *testing.T) {
	f := newCoverage7Table(t, srd521.PrismaticSpraySpell)
	spray := func(slot int) game.ActionIntent { return castIntent(srd521.PrismaticSpraySpell, slot) }
	bystander := f.bystander("Bystander")
	f.refused(spray(7), "ruled")
	f.ruleArea("prismatic-spray", 60, f.target, bystander)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(spray(6), "level 7")

	foeHP := f.hpOf(f.target)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(spray(7))
	disclosed := hexPattern.ReplaceAllString(encodeJSON(t, p), "")
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-7", Amount: 1}) || strings.Contains(disclosed, "ray 2") || strings.Contains(disclosed, "ray 5") {
		t.Fatalf("preview: %+v", p)
	}
	// The foe rolls ray 2 (Acid) and fails: 12d6 of 4 is 48. The bystander rolls
	// ray 5 (Cold) and succeeds: 12d6 of 6 is 72, half 36. Each rolls its own d8.
	faces := slices.Concat([]int{2}, slices.Repeat([]int{4}, 12), []int{3}, []int{5}, slices.Repeat([]int{6}, 12), []int{20})
	request := f.request(p, f.actor)
	f.rollsBack(request, faces, actionStages...)
	request, result := f.races(request, faces...)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(receipt.Results) != 2 || receipt.SlotLevel != 7 {
		t.Fatalf("receipt: %+v", receipt)
	}
	if o := receipt.Results[0].Outcome; !strings.Contains(o, "ray 2 (Orange)") || !strings.Contains(o, "fails the Dexterity save") || !strings.Contains(o, "takes 48 acid damage") {
		t.Fatalf("foe: %s", o)
	}
	if o := receipt.Results[1].Outcome; !strings.Contains(o, "ray 5 (Blue)") || !strings.Contains(o, "succeeds on the Dexterity save") || !strings.Contains(o, "takes 36 cold damage") {
		t.Fatalf("bystander: %s", o)
	}
	f.replays(request, result)
	if f.hpOf(f.target) != foeHP-48 || f.hpOf(bystander) != 164 || f.slotSpent(7) != 1 || f.concentrationOf() != nil {
		t.Fatalf("hp %d %d slots %v concentration %+v", f.hpOf(f.target), f.hpOf(bystander), f.ledger().SlotsSpent, f.concentrationOf())
	}
	f.endTurnAnyway()

	// Rays 1 (Fire), 3 (Lightning) and 4 (Poison) take their own types; a higher
	// slot rolls the same 12d6, never more.
	for _, tc := range []struct {
		face int
		kind string
	}{{1, "fire"}, {3, "lightning"}, {4, "poison"}} {
		faces := slices.Concat([]int{tc.face}, slices.Repeat([]int{1}, 12), []int{20}, []int{tc.face}, slices.Repeat([]int{1}, 12), []int{20})
		got := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(spray(8)), f.actor), faces...))
		if len(got.Results) != 2 || !strings.Contains(got.Results[0].Outcome, "takes 6 "+tc.kind+" damage") || !strings.Contains(got.Results[1].Outcome, "takes 6 "+tc.kind+" damage") {
			t.Fatalf("ray %d: %+v", tc.face, got.Results)
		}
		f.refill()
		f.endTurnAnyway()
	}

	// Rays 6, 7 and 8 are not played: no save and no damage, only their d8s.
	f.refill()
	hp, bhp := f.hpOf(f.target), f.hpOf(bystander)
	other := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(spray(7)), f.actor), 6, 8))
	if len(other.Results) != 2 || !strings.Contains(other.Results[0].Outcome, "ray 6 (Indigo) is not played yet") || !strings.Contains(other.Results[1].Outcome, "ray 8 (the eighth ray) is not played yet") || f.hpOf(f.target) != hp || f.hpOf(bystander) != bhp {
		t.Fatalf("unplayed: %+v", other.Results)
	}
}

// #1302: Dragon's Breath. A Bonus Action grants the caster a breath of the
// chosen type for up to 1 minute of Concentration; each exhalation is a Magic
// action with no slot: a Dexterity save, 3d6 of the type (1d6 more for each slot
// level above 2), half on a success. Thunder is not a type, the breath is not
// free and needs the live Concentration.
func TestIntegrationDragonsBreathGrantsABreath(t *testing.T) {
	f := newCoverage7Table(t, srd521.DragonsBreathSpell)
	cast := func(choice string, slot int) game.ActionIntent {
		return castIntent(srd521.DragonsBreathSpell+":"+choice, slot)
	}
	breathe := castIntent(srd521.DragonsBreathSpell+":repeat", 0)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(castIntent(srd521.DragonsBreathSpell, 2), "Choose")
	f.refused(cast("thunder", 2), "Choose one of the entitled spells")
	f.refused(cast("poison", 1), "level 2")
	f.refused(breathe, "concentration is required")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(cast("poison", 3))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-3", Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "exhale a 15-foot Cone of poison") || receipt.SlotLevel != 3 {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)
	c := f.concentrationOf()
	if c == nil || c.Spell != srd521.DragonsBreathSpell || c.Choice != "poison" || c.ExpiresAt-c.StartedAt != 60 || !slices.Equal(c.RecipientIDs, []string{f.actor.String()}) || f.slotSpent(3) != 1 {
		t.Fatalf("concentration %+v slots %v", c, f.ledger().SlotsSpent)
	}
	if b := f.encounter().Budget; b.BonusAction {
		t.Fatalf("the Bonus Action is not spent: %+v", b)
	}

	// The breath needs a ruled 15-foot Cone, costs a Magic action and no slot.
	f.refused(breathe, "ruled")
	f.ruleArea("dragons-breath", 15, f.target)
	f.refused(castIntent(srd521.DragonsBreathSpell+":repeat", 3), "no slot")
	bp := f.previewIntent(breathe)
	if !bp.Available || !slices.Contains(bp.Costs, game.ActionCost{ResourceID: "magic-action", Amount: 1}) || slices.ContainsFunc(bp.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) {
		t.Fatalf("breath preview: %+v", bp)
	}
	// A level 3 cast breathes 4d6: four dice of 5 is 20 Poison, the foe fails
	// its save (face 3) and takes all of it.
	hp := f.hpOf(f.target)
	breath := f.request(bp, f.actor)
	f.rollsBack(breath, []int{5, 5, 5, 5, 3}, actionStages...)
	breath, result = f.races(breath, 5, 5, 5, 5, 3)
	b := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(b.Results) != 1 || !strings.Contains(b.Results[0].Outcome, "fails the Dexterity save") || !strings.Contains(b.Results[0].Outcome, "takes 20 poison damage") || f.hpOf(f.target) != hp-20 || f.slotSpent(3) != 1 {
		t.Fatalf("breath: %+v hp %d slots %v", b, f.hpOf(f.target), f.ledger().SlotsSpent)
	}
	f.replays(breath, result)
	if now := f.concentrationOf(); now == nil || now.ID != c.ID || now.Spell != srd521.DragonsBreathSpell || now.Choice != "poison" || now.ExpiresAt != c.ExpiresAt {
		t.Fatalf("the breath changed the Concentration: %+v", now)
	}

	// Next turn the foe succeeds on its save and takes half.
	f.endTurnAnyway()
	hp = f.hpOf(f.target)
	half := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(breathe), f.actor), 5, 5, 5, 5, 20))
	if len(half.Results) != 1 || !strings.Contains(half.Results[0].Outcome, "succeeds on the Dexterity save") || !strings.Contains(half.Results[0].Outcome, "takes 10 poison damage") || f.hpOf(f.target) != hp-10 {
		t.Fatalf("half: %+v", half.Results)
	}

	// With the Concentration gone there is no breath.
	f.endTurnAnyway()
	f.endConcentration()
	f.refused(breathe, "concentration is required")
}
