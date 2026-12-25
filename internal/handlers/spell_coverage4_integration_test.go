//go:build integration

package handlers_test

import (
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// The fourth spell-coverage wave runs through the spell cohort path, so these
// tests entitle the isolated Cleric fixture to it. Mira is level 11 (spell save
// DC 15, spell attack +7; slots 4, 3, 3, 3, 2 and 1). A die shows min(face,
// sides): face 3 fails a save and misses Armor Class 14, face 15 hits.

func TestIntegrationStarryWisp(t *testing.T) {
	e := newCircleEnv(t, "Starry Wisp")
	e.entitle(srd521.StarryWispSpell)
	rival := startWaveEncounter(t, e, false)
	// A foe that is Invisible gives Disadvantage to the player's attack.
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if enc.Actors[i].ID == rival {
				enc.Actors[i].Instances = append(enc.Actors[i].Instances, srd521.ConditionInstance{ID: "invisibility-1", Condition: srd521.ConditionInvisible})
			}
		}
	})
	e.dice.face = 3
	miss := e.cast("starry-wisp", 0, rival)
	if miss.Total != 0 || e.encounter().Shining(rival) || !strings.Contains(miss.Results[0].Outcome, "no rider") {
		t.Fatalf("miss: %+v", miss.Results)
	}
	// A hit: Mira is level 11, so 3d8 Radiant; the foe is outlined, so it can't
	// benefit from Invisible, and nothing is concentrated.
	e.endTurnWith(3)
	e.dice.face = 15
	hit := e.cast("starry-wisp", 0, rival)
	e.dice.face = 3
	if hit.Total != 24 || len(hit.Dice) != 3 || hit.SlotLevel != 0 || !strings.Contains(hit.Results[0].Outcome, "can't benefit from the Invisible condition until the end of your next turn") {
		t.Fatalf("hit: %+v", hit)
	}
	if !e.encounter().Shining(rival) || e.concentrating() != "" {
		t.Fatal("the wisp did not outline its target, or took Concentration")
	}
	// It gives no Advantage, and the Invisible instance stays on the foe.
	if got := e.encounter().AdvantageAgainst(rival, e.mira); len(got.Labels) != 0 || !e.actorOf(rival).Has(srd521.ConditionInvisible) {
		t.Fatalf("advantage %+v, invisible %v", got, e.actorOf(rival).Has(srd521.ConditionInvisible))
	}
	facts, _, err := e.encounter().PlayerAttack()
	if err != nil || len(facts.Disadvantage) != 0 {
		t.Fatalf("an outlined Invisible foe: %+v %v", facts, err)
	}
	// The effect lasts through the foe's turn and the caster's next turn, then ends.
	e.endTurnWith(3)
	if !e.encounter().Shining(rival) {
		t.Fatal("the light ended before the caster's next turn")
	}
	e.endTurnWith(3)
	if e.encounter().Shining(rival) {
		t.Fatal("the light outlived the caster's next turn")
	}
	if facts, _, err := e.encounter().PlayerAttack(); err != nil || len(facts.Disadvantage) == 0 {
		t.Fatalf("after the light: %+v %v", facts, err)
	}
}

func TestIntegrationStarryWispHitsAnObject(t *testing.T) {
	e := newCircleEnv(t, "Starry Wisp object")
	e.entitle(srd521.StarryWispSpell)
	crate := e.object("Crate", 30, true, false)
	e.dice.face = 15
	cast := e.cast("starry-wisp", 0, crate)
	e.dice.face = 3
	if cast.Total != 24 || !strings.Contains(cast.Results[0].Outcome, "takes 24 radiant damage") || !strings.Contains(cast.Results[0].Outcome, "sheds Dim Light") || e.isBurning(crate) {
		t.Fatalf("object: %+v", cast.Results)
	}
}

func TestIntegrationIceKnife(t *testing.T) {
	e := newCircleEnv(t, "Ice Knife")
	e.entitle(srd521.IceKnifeSpell)
	e.unavailable("ice-knife", 1, "ruled sphere")
	rival := startWaveEncounter(t, e, false)
	bystander := e.creature("Bystander", 200, 30, "none")
	// The burst is ruled on the target: the foe and a bystander stand within 5
	// feet of the point it hits.
	e.area("ice-knife", areaOptions{distance: 5, size: 5, creatures: []uuid.UUID{rival, bystander}})
	// A miss (ranged within 5 feet of a foe rolls two d20s) still bursts: 2d6
	// Cold, 5 + 6 = 11, to each creature whose Dexterity save fails, and none to
	// one whose save succeeds. The bystander is outside the encounter.
	e.dice.queue = []int{3, 3, 5, 6, 3, 20}
	miss := e.cast("ice-knife", 1, rival)
	e.dice.queue = nil
	if miss.Total != 11 || len(miss.Dice) != 2 || e.hp(rival) != "189" || e.hp(bystander) != "200" {
		t.Fatalf("miss: %+v rival=%s bystander=%s", miss, e.hp(rival), e.hp(bystander))
	}
	if !strings.Contains(miss.Results[0].Outcome, "miss") || !strings.Contains(miss.Results[0].Outcome, "no Piercing damage") {
		t.Fatalf("miss outcome: %+v", miss.Results)
	}
	// A hit adds 1d10 Piercing (4); a level 3 slot makes the burst 4d6.
	e.endTurnWith(3)
	e.refill()
	e.dice.queue = []int{15, 15, 4, 1, 1, 1, 1, 3, 3}
	hit := e.cast("ice-knife", 3, rival)
	e.dice.queue = nil
	if len(hit.Dice) != 5 || hit.Total != 4+4 || e.hp(rival) != "181" || e.hp(bystander) != "196" {
		t.Fatalf("hit: %+v rival=%s bystander=%s", hit, e.hp(rival), e.hp(bystander))
	}
}

func TestIntegrationFlameBlade(t *testing.T) {
	e := newCircleEnv(t, "Flame Blade")
	e.entitle(srd521.FlameBladeSpell)
	e.unavailable("flame-blade", 2, "active encounter")
	rival := startWaveEncounter(t, e, false)
	e.unavailable("flame-blade:repeat", 0, "hold no Flame Blade")
	e.unavailable("flame-blade:release", 0, "no Flame Blade")
	e.unavailable("flame-blade:reinvoke", 0, "no released Flame Blade")
	e.unavailable("flame-blade", 1, "level 2")

	// The cast is a Bonus Action with a level 3 slot and Concentration.
	cast := e.cast("flame-blade", 3, e.mira)
	blade := e.encounter().FlameBlade(e.mira)
	if e.concentrating() != "flame-blade" || blade == nil || blade.Amount != 3 || !blade.Concentration || cast.Total != 0 || !strings.Contains(cast.Results[0].Outcome, "Bright Light in a 10-foot radius") {
		t.Fatalf("cast: %+v blade=%+v", cast, blade)
	}
	// A strike is a Magic action and spends no slot: a melee spell attack, d20
	// 15 + 7 against Armor Class 14, for 4d6 of 6 Fire (a level 3 slot) plus the
	// Wisdom modifier, 3.
	slots := e.slotsLeft()
	e.dice.face = 15
	hit := e.cast("flame-blade:repeat", 0, rival)
	e.dice.face = 3
	if hit.Total != 27 || len(hit.Dice) != 4 || e.hp(rival) != "173" || e.slotsLeft() != slots || e.concentrating() != "flame-blade" || !strings.Contains(hit.Results[0].Outcome, "spellcasting modifier, +3") || !strings.Contains(hit.Results[0].Outcome, "takes 27 fire damage") {
		t.Fatalf("strike: %+v hp=%s", hit, e.hp(rival))
	}
	// Letting go costs no action; the spell goes on but the blade is gone.
	e.cast("flame-blade:release", 0, e.mira)
	if e.concentrating() != "flame-blade" || e.encounter().FlameBlade(e.mira).Choice != combat.FlameBladeReleased {
		t.Fatal("the blade was not released, or the Concentration ended")
	}
	e.unavailable("flame-blade:repeat", 0, "hold no Flame Blade")
	e.unavailable("flame-blade:release", 0, "no Flame Blade to let go of")
	// Calling it back is a Bonus Action, and the one this turn is spent.
	e.unavailable("flame-blade:reinvoke", 0, "")
	e.endTurnWith(3)
	e.cast("flame-blade:reinvoke", 0, e.mira)
	if e.encounter().FlameBlade(e.mira).Choice != "" || e.slotsLeft() != slots {
		t.Fatalf("reinvoke: %+v slots %s", e.encounter().FlameBlade(e.mira), e.slotsLeft())
	}
	// A miss deals nothing, and ending the Concentration ends the blade.
	e.dice.face = 3
	if miss := e.cast("flame-blade:repeat", 0, rival); miss.Total != 0 || e.hp(rival) != "173" {
		t.Fatalf("miss: %+v", miss)
	}
	e.action(srd521.EndConcentration)
	if e.encounter().FlameBlade(e.mira) != nil {
		t.Fatal("the blade outlived the Concentration")
	}
}

func TestIntegrationFireStormAndMeteorSwarm(t *testing.T) {
	e := newCircleEnv(t, "Fire Storm")
	e.entitle(srd521.FireStormSpell, srd521.MeteorSwarmSpell)
	// A level 17 Cleric has a level 9 slot (spell save DC 16, since the
	// proficiency bonus is +6).
	e.slots = "[4,3,3,3,2,1,1,1,1]"
	e.exec(`UPDATE player_characters SET level=17,hp=122,max_hp=122,experience=225000,stats=jsonb_set(stats,'{srd521,casting,spell_cohort,slots}',$2::jsonb) WHERE id=$1`, e.mira, e.slots)
	rival := e.creature("Rival", 200, 100, "none")
	crate := e.object("Crate", 100, true, false)
	torch := e.object("Torch", 100, true, true)
	e.setMagical(crate, false)
	e.setMagical(torch, false)
	// Fire Storm: the ruling's size is its cubes' edges end to end, 10 to 100
	// feet. Without one, or with 110 feet, it isn't offered.
	e.unavailable("fire-storm", 7, "ruled cube")
	e.area("fire-storm", areaOptions{distance: 100, size: 110, creatures: []uuid.UUID{rival}})
	e.unavailable("fire-storm", 7, "ruled cube")
	e.area("fire-storm", areaOptions{distance: 100, size: 60, creatures: []uuid.UUID{rival}, objects: []uuid.UUID{crate, torch}})
	// A failed Dexterity save (d20 3 + 1 against DC 15) takes 7d10 of 3, which a
	// higher slot doesn't grow; a flammable object nobody carries burns.
	storm := e.cast("fire-storm", 7, e.mira)
	if storm.Total != 21 || len(storm.Dice) != 7 || e.hp(rival) != "179" || !e.isBurning(crate) || e.isBurning(torch) {
		t.Fatalf("Fire Storm: %+v hp=%s crate=%v torch=%v", storm, e.hp(rival), e.isBurning(crate), e.isBurning(torch))
	}
	if !strings.Contains(strings.Join(resultOutcomes(storm), "|"), "takes 21 fire damage") {
		t.Fatalf("the crate's damage: %+v", storm.Results)
	}
	e.refill()
	if up := e.cast("fire-storm", 8, e.mira); len(up.Dice) != 7 {
		t.Fatalf("a level 8 slot: %+v", up)
	}
	// A success halves it.
	e.refill()
	e.dice.face = 20
	if saved := e.cast("fire-storm", 7, e.mira); !strings.Contains(saved.Results[0].Outcome, "succeeds") || e.hp(rival) != "123" {
		t.Fatalf("saved: %+v hp=%s", saved.Results, e.hp(rival))
	}
	e.dice.face = 3

	// Meteor Swarm: 20d6 Fire and 20d6 Bludgeoning, each its own damage type. A
	// character takes both as one instance of damage.
	e.refill()
	e.unavailable("meteor-swarm", 9, "ruled sphere")
	e.area("meteor-swarm", areaOptions{distance: 5000, size: 40, creatures: []uuid.UUID{rival, e.bram}})
	e.area("meteor-swarm", areaOptions{distance: 5000, size: 40, creatures: []uuid.UUID{rival, e.bram}, objects: []uuid.UUID{torch}})
	meteor := e.cast("meteor-swarm", 9, e.mira)
	if i := slices.IndexFunc(meteor.Results, func(r srd521.CohortResult) bool { return r.TargetID == e.bram.String() }); i < 0 || !strings.Contains(meteor.Results[i].Outcome, "takes 60 fire and 60 bludgeoning damage") || e.pcHP(e.bram) != "0" {
		t.Fatalf("Bram has %s Hit Points left: %+v", e.pcHP(e.bram), meteor.Results)
	}
	if meteor.Total != 120 || len(meteor.Dice) != 40 || e.hp(rival) != "3" || !strings.Contains(strings.Join(resultOutcomes(meteor), "|"), "takes 60 fire and 60 bludgeoning damage") {
		t.Fatalf("Meteor Swarm: %+v hp=%s", meteor, e.hp(rival))
	}
}

func resultOutcomes(r srd521.CohortCastReceipt) []string {
	out := make([]string, 0, len(r.Results))
	for _, x := range r.Results {
		out = append(out, x.Outcome)
	}
	return out
}

func TestIntegrationWeird(t *testing.T) {
	e := newCircleEnv(t, "Weird")
	e.entitle(srd521.WeirdSpell)
	e.slots = "[4,3,3,3,2,1,1,1,1]"
	e.exec(`UPDATE player_characters SET level=17,hp=122,max_hp=122,experience=225000,stats=jsonb_set(stats,'{srd521,casting,spell_cohort,slots}',$2::jsonb) WHERE id=$1`, e.mira, e.slots)
	rival := startWaveEncounter(t, e, false)
	e.unavailable("weird", 9, "ruled sphere")
	e.area("weird", areaOptions{distance: 60, size: 30, creatures: []uuid.UUID{rival}})
	// A failed Wisdom save (d20 3 + 1 against DC 17) takes 10d10 of 3 Psychic
	// and the Frightened condition, which the Concentration owns.
	cast := e.cast("weird", 9, e.mira)
	if cast.Total != 30 || len(cast.Dice) != 10 || e.hp(rival) != "170" || e.concentrating() != "weird" || !e.actorOf(rival).Has(srd521.ConditionFrightened) || !strings.Contains(cast.Results[0].Outcome, "Frightened condition while you concentrate") {
		t.Fatalf("cast: %+v hp=%s", cast, e.hp(rival))
	}
	// At the end of its turn it saves again: a failure takes 5d10 of 3.
	e.endTurnWith(3)
	if e.hp(rival) != "155" || !e.actorOf(rival).Has(srd521.ConditionFrightened) {
		t.Fatalf("after one turn: hp=%s frightened=%v", e.hp(rival), e.actorOf(rival).Has(srd521.ConditionFrightened))
	}
	// A success ends the spell on it, and only its own Frightened instance.
	e.dice.face = 3
	e.endTurnWith(20)
	if e.hp(rival) != "155" || e.actorOf(rival).Has(srd521.ConditionFrightened) || len(e.encounter().TurnEffectsOn(rival)) != 0 {
		t.Fatalf("after the success: hp=%s", e.hp(rival))
	}
	// A success on the first save takes half and leaves nothing.
	e.refill()
	e.action(srd521.EndConcentration)
	e.refill()
	e.dice.face = 20
	if saved := e.cast("weird", 9, e.mira); !strings.Contains(saved.Results[0].Outcome, "succeeds") || e.hp(rival) != "105" || e.actorOf(rival).Has(srd521.ConditionFrightened) {
		t.Fatalf("saved: %+v hp=%s", saved.Results, e.hp(rival))
	}
	e.dice.face = 3
}

func TestIntegrationGrease(t *testing.T) {
	e := newCircleEnv(t, "Grease")
	e.entitle(srd521.GreaseSpell)
	rival := startWaveEncounter(t, e, false)
	e.unavailable("grease", 1, "ruled square")
	e.area("grease", areaOptions{distance: 30, size: 10, creatures: []uuid.UUID{rival}})
	// It spends no Concentration. The rival fails its Dexterity save (d20 3 + 1
	// against DC 15) and falls Prone; the ground is Difficult Terrain.
	cast := e.cast("grease", 1, e.mira)
	ground := e.encounter().Ground
	if e.concentrating() != "" || !e.actorOf(rival).Prone || len(ground) != 1 || ground[0].Spell != srd521.GreaseSpell || !e.encounter().Difficult(rival) || !strings.Contains(strings.Join(resultOutcomes(cast), "|"), "falls Prone") {
		t.Fatalf("cast: %+v ground=%+v", cast, ground)
	}
	// The foe stands up on its turn and, in the grease at the end of it, saves
	// again, falling Prone once more; a success keeps it standing.
	turn := e.endTurnWith(3)
	if !e.actorOf(rival).Prone || !strings.Contains(e.encode(turn), "falls Prone") {
		t.Fatalf("a failed end-of-turn save: %+v prone=%v", turn, e.actorOf(rival).Prone)
	}
	e.endTurnWith(20)
	if e.actorOf(rival).Prone {
		t.Fatal("a saved creature fell Prone")
	}
	// The grease lasts 1 minute and holds beside a Concentration zone.
	if len(e.encounter().Ground) == 0 {
		t.Fatal("the grease ended early")
	}
	for i := 0; i < 7; i++ {
		e.endTurnWith(20)
	}
	if len(e.encounter().Ground) == 0 {
		t.Fatal("the grease ended before its minute")
	}
	e.endTurnWith(20)
	if len(e.encounter().Ground) != 0 || e.encounter().Difficult(rival) {
		t.Fatalf("the grease outlived its minute: %+v", e.encounter().Ground)
	}
}

func TestIntegrationZoneOfTruth(t *testing.T) {
	e := newCircleEnv(t, "Zone of Truth")
	e.entitle(srd521.ZoneOfTruthSpell)
	rival := startWaveEncounter(t, e, false)
	e.defense(rival, "charisma_save_modifier", 2)
	other := e.creature("Bystander", 200, 30, "none")
	e.defense(other, "charisma_save_modifier", 2)
	e.unavailable("zone-of-truth", 2, "ruled sphere")
	e.area("zone-of-truth", areaOptions{distance: 30, size: 15, creatures: []uuid.UUID{rival, other}})
	// The Rival fails its Charisma save (d20 3 + 2 against DC 15) and can't lie
	// inside; the caster is told who failed. No Concentration is spent.
	e.dice.queue = []int{3, 20}
	cast := e.cast("zone-of-truth", 2, e.mira)
	e.dice.queue = nil
	outcomes := strings.Join(resultOutcomes(cast), "|")
	if e.concentrating() != "" || !e.encounter().Bound(rival) || !strings.Contains(outcomes, "can't speak a deliberate lie while in the Sphere, and you know it") || !strings.Contains(outcomes, "is unaffected, and you know it") {
		t.Fatalf("cast: %+v bound=%v", cast.Results, e.encounter().Bound(rival))
	}
	// Starting its turn there is another save, once for the turn; a success
	// frees it, and the Sphere lasts 10 minutes.
	e.endTurnWith(20)
	if e.encounter().Bound(rival) {
		t.Fatal("a creature that saved is still held to the truth")
	}
	e.endTurnWith(3)
	if !e.encounter().Bound(rival) {
		t.Fatal("a creature that failed is not held to the truth")
	}
	if g := e.encounter().Ground; len(g) != 1 || g[0].EndsRound-g[0].Round != 100 {
		t.Fatalf("ground: %+v", g)
	}
}

// A zone no Concentration owns holds beside the Concentration's zone and beside
// another such zone; a second cast of the same spell replaces the first.
func TestIntegrationGroundZonesHoldTogether(t *testing.T) {
	e := newCircleEnv(t, "Ground zones")
	e.entitle(srd521.GreaseSpell, srd521.ZoneOfTruthSpell)
	rival := startWaveEncounter(t, e, false)
	e.defense(rival, "charisma_save_modifier", 2)
	e.area("grease", areaOptions{distance: 30, size: 10, creatures: []uuid.UUID{rival}})
	e.area("zone-of-truth", areaOptions{distance: 30, size: 15, creatures: []uuid.UUID{rival}})
	e.area("web", areaOptions{distance: 30, size: 20, creatures: []uuid.UUID{rival}, anchor: "anchored"})
	e.cast("grease", 1, e.mira)
	e.endTurnWith(20)
	e.cast("zone-of-truth", 2, e.mira)
	e.endTurnWith(20)
	e.cast("web", 2, e.mira)
	if len(e.encounter().Ground) != 2 || e.encounter().Zone == nil || e.encounter().Zone.Spell != srd521.WebSpell {
		t.Fatalf("zones: ground=%d zone=%+v", len(e.encounter().Ground), e.encounter().Zone)
	}
	e.endTurnWith(20)
	e.cast("grease", 1, e.mira)
	if len(e.encounter().Ground) != 2 {
		t.Fatalf("a second grease did not replace the first: %d", len(e.encounter().Ground))
	}
}

// declareFall declares a fall for actor and returns its ID, without resolving it.
func (e *circleEnv) declareFall(actor uuid.UUID, feet int) string {
	e.t.Helper()
	id := uuid.NewString()
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_fall}',$2::jsonb) WHERE id=$1`, actor, e.encode(map[string]any{"id": id, "height_feet": feet, "landing": "solid", "flying": false, "onto_creature": false, "fall_prevention": false}))
	return id
}

func TestIntegrationFeatherFall(t *testing.T) {
	e := newCircleEnv(t, "Feather Fall")
	e.entitle(srd521.FeatherFallSpell)
	e.setClock(1000)
	// Nobody is falling: nothing is offered.
	e.unavailable("feather-fall", 1, "falling")
	mira, bram := e.declareFall(e.mira, 200), e.declareFall(e.bram, 700)
	// The caster and a visible character within 60 feet, each with a declared fall.
	p := e.prepare(e.spell("feather-fall", 1))
	if !p.Available || p.MaxTargets != srd521.FeatherFallTargets || len(p.Targets) != 2 || p.Costs[0].ResourceID != "reaction" {
		t.Fatalf("preview: %+v", p)
	}
	// A character farther than 60 feet isn't offered.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(61, "none", true)))
	if far := e.prepare(e.spell("feather-fall", 1)); len(far.Targets) != 1 {
		t.Fatalf("61 feet: %+v", far.Targets)
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))
	cast := e.cast("feather-fall", 1, e.mira, e.bram)
	if e.concentrating() != "" || len(cast.Results) != 2 || !strings.Contains(cast.Results[0].Outcome, "takes no falling damage") {
		t.Fatalf("cast: %+v", cast)
	}
	// Mira's 200-foot fall lands within the minute: no damage and not Prone, and
	// the spell ends for her.
	got := receiptAs[srd521.FallReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.FallResolve, EntryID: mira})))
	if !got.FeatherFall || got.Damage != 0 || got.HPAfter != got.HPBefore || got.ProneAfter || len(got.Dice) != 0 {
		t.Fatalf("Mira's fall: %+v", got)
	}
	if e.scalar(`SELECT (stats ? 'srd521_feather_fall')::text FROM player_characters WHERE id=$1`, e.mira) != "false" {
		t.Fatal("the spell outlived the landing")
	}
	// Bram falls 700 feet: more than ten rounds of descent, so the minute ends
	// first and the fall is rolled as usual. A fall under 10 feet is softened too.
	e.dice.face = 3
	long := receiptAs[srd521.FallReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.bram, Kind: srd521.FallResolve, EntryID: bram})))
	if long.FeatherFall || long.Damage == 0 {
		t.Fatalf("Bram's fall: %+v", long)
	}
	// The effect expires with its minute: a fall after it is rolled.
	e.refill()
	later := e.declareFall(e.mira, 100)
	e.cast("feather-fall", 1, e.mira)
	e.setClock(1000 + srd521.FeatherFallSeconds + 600)
	late := receiptAs[srd521.FallReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.FallResolve, EntryID: later})))
	if late.FeatherFall || late.Damage == 0 {
		t.Fatalf("a fall after the minute: %+v", late)
	}
}
