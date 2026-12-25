//go:build integration

package handlers_test

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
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
	if spell == srd521.PrismaticSpraySpell {
		f.ruleViolet()
	}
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
	f.refused(dominate(7), "No eligible")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(dominate(4), "level 5")
	f.refused(castIntent(srd521.DominatePersonSpell+":attack", 7), "Choose one of your spells")
	// The foe's type is unstated, so it is not offered.
	f.refused(dominate(7), "No eligible")

	// A creature that is not a Humanoid looks like a successful save: the slot
	// is spent, no die is rolled and nothing is charmed.
	f.humanoid(false)
	beast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(dominate(5)), f.target)))
	if len(beast.Results) != 1 || !strings.Contains(beast.Results[0].Outcome, ": no effect") || f.foe().HasFromSource(srd521.ConditionCharmed, srd521.DominatePersonSource) || len(f.encounter().Afflictions) != 0 {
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
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "fails the Wisdom save") || !strings.Contains(receipt.Results[0].Outcome, "Charmed by you while you concentrate") || !strings.Contains(receipt.Results[0].Outcome, "saves again each time it takes damage") || receipt.SlotLevel != 7 {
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

	// A level 6 slot lasts 10 minutes, a level 8 slot 8 hours. A success on the save
	// leaves nothing to concentrate on, and a creature charmed already is not charmed
	// twice.
	for slot, seconds := range map[int]int{6: 600, 8: 28800} {
		got := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(dominate(slot)), f.target), 3, 3))
		if c := f.concentrationOf(); c == nil || c.Spell != srd521.DominatePersonSpell || c.ExpiresAt-c.StartedAt != seconds || got.SlotLevel != slot {
			t.Fatalf("slot %d: concentration %+v", slot, c)
		}
		f.endTurnAnyway()
	}
	saved := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(dominate(5)), f.target), 20, 20))
	if c := f.concentrationOf(); len(saved.Results) != 1 || !strings.Contains(saved.Results[0].Outcome, "succeeds on the Wisdom save: no effect") || c != nil {
		t.Fatalf("success: %+v %+v", saved.Results, c)
	}
}

// Dominate Person's charm ends with the Concentration, as every Concentration
// charm does; the Charmed foe takes its turn without attacking its charmer.
func TestIntegrationDominatePersonEndsWithConcentration(t *testing.T) {
	f := newCoverage7Table(t, srd521.DominatePersonSpell, srd521.HoldPersonSpell)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.humanoid(true)
	f.roll(f.request(f.previewIntent(castIntent(srd521.DominatePersonSpell, 5)), f.target), 3, 3)
	// A level 5 slot lasts 1 minute.
	if c := f.concentrationOf(); c == nil || c.ExpiresAt-c.StartedAt != 60 || !f.foe().HasFromSource(srd521.ConditionCharmed, srd521.DominatePersonSource) {
		t.Fatalf("not charmed for a minute: %+v", c)
	}
	// Its turn: a charmed creature rolls no attack against its charmer.
	turn := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil))
	if !f.foe().HasFromSource(srd521.ConditionCharmed, srd521.DominatePersonSource) || strings.Contains(turn.Narrative, "hit") && strings.Contains(turn.Narrative, "damage") {
		t.Fatalf("turn: %s %+v", turn.Narrative, f.foe().Instances)
	}
	// A new Concentration ends the charm.
	f.roll(f.request(f.previewIntent(castIntent(srd521.HoldPersonSpell, 2)), f.target), 3)
	if f.foe().HasFromSource(srd521.ConditionCharmed, srd521.DominatePersonSource) || gripOf(f.encounter(), srd521.DominatePersonSpell) != nil {
		t.Fatalf("the charm outlived its Concentration: %+v %+v", f.foe().Instances, f.encounter().Afflictions)
	}
}

// #1296: Dominate Monster takes any creature, at level 8: 1 hour with a level 8
// slot and 8 hours with a level 9 slot, never the 1 minute of Dominate Person.
func TestIntegrationDominateMonsterCharmsAnyCreature(t *testing.T) {
	f := newCoverage7Table(t, srd521.DominateMonsterSpell)
	dominate := func(slot int) game.ActionIntent { return castIntent(srd521.DominateMonsterSpell, slot) }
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

// #1300, #1301, #1297 and #1298: the caster of Dominate Person or Dominate
// Monster commands the creature as Dominate Beast's does, and the creature saves
// again each time it takes damage.
func TestIntegrationDominatedCreaturesObeyAndSaveAfterDamage(t *testing.T) {
	for spell, slot := range map[string]int{srd521.DominatePersonSpell: 5, srd521.DominateMonsterSpell: 8} {
		t.Run(spell, func(t *testing.T) {
			f := newCoverage7Table(t, spell, srd521.MagicMissileSpell)
			halt := castIntent(spell+":"+srd521.DominateHalt, 0)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			f.humanoid(true)
			f.refused(halt, "no creature to command")
			f.roll(f.request(f.previewIntent(castIntent(spell, slot)), f.target), 3, 3)
			f.endTurnAnyway()

			p := f.previewIntent(halt)
			if !p.Available || len(p.Costs) != 0 || len(p.Targets) != 1 {
				t.Fatalf("command: %+v", p)
			}
			r := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.target)))
			if len(r.Results) != 1 || !strings.Contains(r.Results[0].Outcome, "will stay where it is on its turn") || f.encounter().Afflictions[0].Order != srd521.DominateHalt || f.slotSpent(slot) != 1 {
				t.Fatalf("command: %+v %+v", r.Results, f.encounter().Afflictions)
			}
			missiles := func(faces ...int) []srd521.AreaSaveReceipt {
				t.Helper()
				request := f.request(f.previewIntent(castIntent(srd521.MagicMissileSpell, 1)), uuid.Nil)
				request.TargetIDs = []uuid.UUID{f.target, f.target, f.target}
				return payloadOf(t, f.roll(request, faces...)).Saves
			}
			saves := missiles(1, 1, 1, 3, 3)
			if len(saves) != 1 || saves[0].Trigger != "damage" || saves[0].Success || len(f.encounter().Afflictions) != 1 {
				t.Fatalf("a failed save: %+v", saves)
			}
			f.endTurnAnyway()
			if order := f.encounter().Afflictions[0].Order; order != combat.OrderSelfDefense {
				t.Fatalf("after the command: %q", order)
			}
			saves = missiles(1, 1, 1, 20, 3)
			if len(saves) != 1 || !saves[0].Success || len(f.encounter().Afflictions) != 0 || f.foe().HasFromSource(srd521.ConditionCharmed, srd521.SourceID(spell)) {
				t.Fatalf("a passed save: %+v", saves)
			}
			f.refused(halt, "no creature to command")
		})
	}
}

var hexPattern = regexp.MustCompile(`[0-9a-f]{8,}`)

// #1387: Prismatic Spray. Each creature in the ruled 60-foot Cone rolls its own
// d8 and Dexterity save; rays 1 to 5 deal 12d6 of their type (half on a
// success), and a higher slot adds nothing. The preview picks no ray.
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

	// A successful save prevents both riders of the eighth ray.
	f.refill()
	hp, bhp := f.hpOf(f.target), f.hpOf(bystander)
	other := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(spray(7)), f.actor), 6, 20, 8, 6, 7, 20))
	if len(other.Results) != 2 || !slices.Equal(other.Results[1].Prismatic.Selections, []int{8, 6, 7}) || len(f.encounter().Violet) != 0 || f.foe().Has(srd521.ConditionRestrained) || f.hpOf(f.target) != hp || f.hpOf(bystander) != bhp {
		t.Fatalf("saved riders: %+v", other.Results)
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
	f.refused(cast("thunder", 2), "Choose one of your spells")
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

// #1303: the willing noncaster recipient, rather than the concentrating
// Sorcerer, owns the later slotless Magic action. This stays outside an
// encounter so the test isolates the durable grant and recipient actor path.
func TestIntegrationDragonsBreathRecipientExhales(t *testing.T) {
	f := newCoverage7Table(t, srd521.DragonsBreathSpell)
	var bram uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,experience,status,current_location_id,abilities)
SELECT campaign_id,user_id,'Bram',jsonb_set(stats,'{srd521,casting}','null'::jsonb),hp,max_hp,level,experience,'active',current_location_id,abilities
FROM player_characters WHERE id=$1 RETURNING id`, f.actor).Scan(&bram))
	target := map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 0, "line_of_sight": true, "cover": "none", "willing": true}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, bram, encodeJSON(t, target))

	cast := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DragonsBreathSpell + ":fire", SlotLevel: 3}
	p := f.previewIntent(cast)
	if !p.Available || len(p.Targets) != 2 || !slices.ContainsFunc(p.Targets, func(target game.ActionTarget) bool { return target.ID == bram }) {
		t.Fatalf("recipient cast preview: %+v", p)
	}
	grant := f.request(p, bram)
	f.rollsBack(grant, nil, actionStages...)
	grant, result := f.races(grant)
	f.replays(grant, result)
	var got string
	f.must(testPool.QueryRow(t.Context(), `SELECT stats#>>'{srd521,casting,concentration,recipient_ids,0}' FROM player_characters WHERE id=$1`, f.actor).Scan(&got))
	if got != bram.String() {
		t.Fatalf("grant recipient %q, want %s", got, bram)
	}
	records, err := game.LoadPlayerRecords(t.Context(), statedb.New(testPool), testPool, f.campaign)
	f.must(err)
	if records.Character == nil || records.Character.ID != bram || records.Character.Sheet == nil || records.Character.Sheet.Spellcasting == nil || !slices.ContainsFunc(records.Character.Sheet.Spellcasting.Spells, func(spell srd521.Spell) bool {
		return spell.ID == srd521.DragonsBreathSpell && spell.GrantedAction && !spell.Known && !spell.Prepared && spell.Components != nil && spell.SlotLevels != nil && spell.ChoiceRequired && len(spell.Choices) == 1 && spell.Choices[0].ID == srd521.CohortRepeat && spell.Choices[0].Slotless
	}) {
		t.Fatalf("recipient projection: %+v", records.Character)
	}

	// The recipient's projection exposes only the explicit slotless repeat.
	preview := func(actor uuid.UUID, intent game.ActionIntent) *game.ActionPreview {
		campaign, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, actor, testUserID, false)
		f.must(err)
		intent.ActorID = actor
		action, err := game.PrepareStoredAction(t.Context(), testPool, campaign, pc, intent, false)
		f.must(err)
		return action.Preview
	}
	repeat := game.ActionIntent{ActorID: bram, Kind: srd521.SpellCast, EntryID: srd521.DragonsBreathSpell + ":repeat", SlotLevel: 0}
	if p := preview(bram, game.ActionIntent{ActorID: bram, Kind: srd521.SpellCast, EntryID: srd521.DragonsBreathSpell + ":repeat", SlotLevel: 3}); p.Available || !strings.Contains(p.Reason, "no slot") {
		t.Fatalf("slotful repeat: %+v", p)
	}

	// Areas are actor-local: rule Bram's 15-foot Cone and make the target's
	// Dexterity fact address Bram instead of the Sorcerer.
	area := map[string]any{"profile": "spell-area-v1", "location_id": f.location(), "hidden": false, "distance_feet": 0, "clear_path": true, "size_feet": 15, "creature_ids": []uuid.UUID{f.target}, "half_cover_ids": []uuid.UUID{}, "three_quarters_cover_ids": []uuid.UUID{}, "object_ids": []uuid.UUID{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',jsonb_build_object('dragons-breath',$2::jsonb)) WHERE id=$1`, bram, encodeJSON(t, area))
	foe := map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{bram}, "location_id": f.location(), "hidden": false, "distance_feet": 5, "line_of_sight": true, "cover": "none", "willing": false, "max_hp": 200, "dexterity_save_modifier": 1}
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, f.target, encodeJSON(t, foe))
	p = preview(bram, repeat)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "magic-action", Amount: 1}) {
		t.Fatalf("recipient repeat preview: %+v", p)
	}
	req := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: bram}
	f.rollsBack(req, []int{5, 5, 5, 5, 3}, actionStages[1:]...)
	req, result = f.races(req, 5, 5, 5, 5, 3)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	f.replays(req, result)
	if receipt.SlotLevel != 0 || len(receipt.Dice) != 4 || !strings.Contains(receipt.Results[0].Outcome, "20 fire damage") || f.hpOf(f.target) != 80 {
		t.Fatalf("recipient breath: %+v hp=%d", receipt, f.hpOf(f.target))
	}
	// Use a fresh revision so only the loss of concentration invalidates it.
	p = preview(bram, repeat)
	if !p.Available || p.ExpectedRevision == "" {
		t.Fatalf("second breath while grant is live: %+v", p)
	}
	stale := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: bram}
	f.exec(`UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}' WHERE id=$1`, f.actor)
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("revoked grant confirmation returned %v, want refresh", err)
	}
	if preview(bram, repeat).Available || f.hpOf(f.target) != 80 {
		t.Fatal("revoked breath remained available or dealt more damage")
	}
}
