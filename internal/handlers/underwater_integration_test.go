//go:build integration

package handlers_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// The storyteller stages a fight underwater. The player reads it on the card, the
// storyteller in its next turn, and the fight that starts keeps the water.
func TestIntegrationStoryStagesAFightUnderwater(t *testing.T) {
	f := newStoryFixture(t)
	sunken := func(water string, foes ...map[string]any) llm.ToolCall {
		call := stages(foes...)
		call.Arguments["underwater"] = water
		return call
	}
	f.refused(sunken("lava", newFoe("Snapper", "crocodile")))
	turn := f.say("I dive after the chest.", tells("Something long turns towards you.", sunken(srd521.CalmWater, newFoe("Snapper", "crocodile"))))
	if data := resultOf(t, turn, domain.StageFightTool); data["underwater"] != srd521.CalmWater {
		t.Fatalf("staged: %v", data)
	}
	if character, _ := f.response(t); character.StagedFight == nil || character.StagedFight.Underwater != srd521.CalmWater {
		t.Fatalf("character response: %+v", character.StagedFight)
	}
	snapper := f.staged().Foes[0].ID
	f.say("I keep still.", tells("It circles.", sunken(srd521.StrongCurrent, map[string]any{"npc_id": snapper.String(), "stat_block": "crocodile"})))
	if want := "30 feet away in dim light, underwater (calm):"; !strings.Contains(f.model.systems[0], want) {
		t.Fatalf("want %q in: %s", want, f.model.systems[0])
	}

	preview, err := f.storyEngine().PreviewFight(t.Context(), f.campaign, game.ActionIntent{Kind: combat.EncounterStart})
	f.must(err)
	has(t, strings.Join(preview.Options, " "), "This fight is underwater.", "Everything has Resistance to Fire damage", "speed 30 feet")
	if !slices.Contains(preview.SourceIDs, srd521.UnderwaterSource) {
		t.Errorf("sources: %v", preview.SourceIDs)
	}
	f.faces.faces, f.faces.calls = []int{20, 5}, 0
	_, err = f.storyEngine().ConfirmAction(t.Context(), f.campaign, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent, TargetID: snapper})
	f.must(err)
	encounter, err := game.ReadEncounter(t.Context(), testPool, f.campaign)
	f.must(err)
	if encounter == nil || encounter.Water != srd521.StrongCurrent || !encounter.Swims(snapper) || encounter.Swims(f.actor) || encounter.MoveCost() != 10 {
		t.Fatalf("encounter: %+v", encounter)
	}
}

// sinks starts a fight in this water against creatures with these stat blocks, feet away.
// The character acts first, and Boon of Fate is spent, so no hit waits for it.
func (s sceneTable) sinks(water string, feet int, slugs map[string]string) string {
	s.t.Helper()
	plan := tools.FightPlan{DistanceFeet: feet, Light: "bright", Water: water}
	for _, name := range slices.Sorted(maps.Keys(slugs)) {
		plan.Foes = append(plan.Foes, tools.PlannedFoe{NPCID: s.names[name], StatBlock: slugs[name]})
	}
	_, err := game.NewStoryService(testPool).StageFight(s.t.Context(), s.campaign, s.actor, plan)
	s.must(err)
	p := s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	told := s.roll(s.request(p, p.Targets[0].ID), append([]int{20}, slices.Repeat([]int{1}, len(slugs))...)...).Narrative
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)
	return told
}

// reads is all that a preview tells about an action.
func (s sceneTable) reads(intent game.ActionIntent) string {
	s.t.Helper()
	p := s.previewIntent(intent)
	if !p.Available {
		s.t.Fatalf("%s: %s", intent.Kind, p.Reason)
	}
	return strings.Join(p.Options, " ")
}

// Weapons, fire and swimming follow the rules for a fight underwater, for the character
// and for its foe.
func TestIntegrationFightsUnderwater(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.FireBoltSpell)
	s.hold("alter-self")
	s.meets("Rusk")
	s.sinks(srd521.CalmWater, 30, map[string]string{"Rusk": "ogre"})
	if e := s.encounter(); e.Water != srd521.CalmWater || !e.Active().Player {
		t.Fatalf("encounter: %+v", e)
	}
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)

	// Each foot costs 1 extra foot.
	before := s.encounter().Budget.Movement
	has(t, s.reads(game.ActionIntent{Kind: combat.EncounterApproach}), "each foot you swim costs 1 extra foot of movement")
	s.featureTable.act(combat.EncounterApproach, "", uuid.Nil)
	if left := s.encounter().Budget.Movement; before-left != 10 || s.feet("Rusk") != 25 {
		t.Fatalf("a step cost %d feet, and Rusk is %d feet away", before-left, s.feet("Rusk"))
	}

	// Fire does half its damage.
	s.exec(`UPDATE npcs SET hp=59 WHERE id=$1`, s.names["Rusk"])
	told := s.confirm(s.request(s.previewIntent(castIntent(srd521.FireBoltSpell, 0)), s.names["Rusk"]), 7).Narrative
	has(t, told, "Resistance to Fire damage (underwater) halves 43 to 21")
	if hurt := 59 - s.hp(s.names["Rusk"]); hurt != 21 {
		t.Fatalf("the fire took %d Hit Points: %s", hurt, told)
	}

	// The Ogre has no Swim Speed: it gets half as far, and its club strikes badly.
	s.moves("Rusk", 30, "none")
	has(t, s.reads(game.ActionIntent{Kind: combat.EncounterEndTurn}), "moves 20 feet toward")
	s.passesTurn()
	if s.feet("Rusk") != 10 {
		t.Fatalf("Rusk is %d feet away", s.feet("Rusk"))
	}
	s.moves("Rusk", 5, "none")
	has(t, s.reads(game.ActionIntent{Kind: combat.EncounterEndTurn}), "Underwater, its attack rolls with that weapon have Disadvantage.")

	// A longsword needs a Swim Speed underwater, and a spear doesn't.
	sword := s.wields("longsword", "Longsword")
	if p := s.previewIntent(attackIntent(sword)); !strings.Contains(strings.Join(p.Options, " "), srd521.WaterMeleeDisadvantage) || !slices.Contains(p.SourceIDs, srd521.UnderwaterSource) {
		t.Fatalf("a longsword: %+v", p)
	}
	spear := s.wields("spear", "Spear")
	if told := s.reads(attackIntent(spear)); strings.Contains(told, "underwater") {
		t.Fatalf("a spear: %s", told)
	}
	// A thrown weapon goes no farther than its normal range.
	s.moves("Rusk", 25, "none")
	s.refused(attackIntent(spear, "throw"), "Underwater the Spear always misses beyond its normal range of 20 feet.")
	s.moves("Rusk", 5, "none")

	// Alter Self gives a Swim Speed.
	s.refill()
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, spear)
	s.featureTable.roll(s.request(s.previewIntent(castIntent("alter-self:aquatic", 2)), s.actor))
	s.passesTurn()
	sword = s.wields("longsword", "Longsword")
	if told := s.reads(attackIntent(sword)); strings.Contains(told, srd521.WaterMeleeDisadvantage) {
		t.Fatalf("a longsword of one that swims: %s", told)
	}
	if e := s.encounter(); e.MoveCost() != 5 {
		t.Fatalf("a step costs %d feet", e.MoveCost())
	}

	// The next fight, on land, has none of it.
	s.breaksOff()
	s.meets("Tam")
	s.against(30, map[string]string{"Tam": "ogre"})
	if e := s.encounter(); e.Water != "" || e.MoveCost() != 5 {
		t.Fatalf("on land: %+v", e)
	}
}

// #1717: an Octopus releases its ink when its enemy ends a turn beside it, once until its
// own Long Rest.
func TestIntegrationInkCloud(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.meets("Inky")
	id := s.names["Inky"]
	spent := func() int {
		return s.number(`SELECT COALESCE((properties->$2->>'spent_at')::int,-1) FROM npcs WHERE id=$1`, id, srd521.InkKey)
	}
	octopus := map[string]string{"Inky": "octopus"}
	s.sinks(srd521.StrongCurrent, 5, octopus)
	if told := s.reads(game.ActionIntent{Kind: combat.EncounterEndTurn}); strings.Contains(told, "Ink Cloud") {
		t.Fatalf("a current sweeps the ink away: %s", told)
	}
	s.breaksOff()

	plan := tools.FightPlan{Foes: []tools.PlannedFoe{{NPCID: id, StatBlock: "octopus"}}, DistanceFeet: 5, Light: "bright", Water: srd521.CalmWater}
	_, err := game.NewStoryService(testPool).StageFight(t.Context(), s.campaign, s.actor, plan)
	s.must(err)
	start := strings.Join(s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}).Options, " ")
	if has(t, start, "Ink Cloud (1/Day): when an enemy ends its turn within 5 feet of it"); strings.Contains(start, "Edda does not play") {
		t.Errorf("start: %s", start)
	}
	s.sinks(srd521.CalmWater, 5, octopus)
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)

	before := campaignSnapshot(t, s.campaign)
	end := game.ActionIntent{Kind: combat.EncounterEndTurn}
	p := s.previewIntent(end)
	has(t, strings.Join(p.Options, " "), "Inky releases a cloud of ink (Ink Cloud) and swims 30 feet away.")
	if !slices.Contains(p.SourceIDs, srd521.InkCloudSource) || campaignSnapshot(t, s.campaign) != before || spent() != -1 {
		t.Fatalf("the preview: %v, spent %d", p.SourceIDs, spent())
	}
	request := s.request(p, uuid.Nil)
	s.rollsBack(request, nil, append(slices.Clone(actionStages[1:]), [2]string{"npcs", "UPDATE"})...)
	request, result := s.races(request)
	s.replays(request, result)
	has(t, result.Narrative, "Inky releases a cloud of ink (Ink Cloud) and swims 30 feet away.")
	at := s.clock()
	if s.feet("Inky") != 35 || spent() < 0 || len(s.encounter().Ink) != 1 {
		t.Fatalf("%d feet away, spent at %d: %+v", s.feet("Inky"), spent(), s.encounter().Ink)
	}

	// The ink hides it until the character has moved.
	s.hold(srd521.FireBoltSpell)
	s.refused(castIntent(srd521.FireBoltSpell, 0), "No eligible known target")
	s.featureTable.act(combat.EncounterApproach, "", uuid.Nil)
	if p := s.previewIntent(castIntent(srd521.FireBoltSpell, 0)); !p.Available {
		t.Fatalf("after a step: %s", p.Reason)
	}
	// It has no more ink today, and stays away.
	s.moves("Inky", 10, "none")
	if told := s.reads(end); strings.Contains(told, "Ink Cloud") {
		t.Fatalf("a second cloud: %s", told)
	}
	s.passesTurn()
	if s.feet("Inky") != 10 {
		t.Fatalf("Inky came back to %d feet", s.feet("Inky"))
	}

	// The use is still spent in the next fight, even after a dawn, and back after a rest
	// that the Octopus takes too.
	s.breaksOff()
	s.later(2 * 86400)
	s.sinks(srd521.CalmWater, 5, octopus)
	if told := s.reads(end); strings.Contains(told, "Ink Cloud") {
		t.Fatalf("without a rest: %s", told)
	}
	s.breaksOff()
	s.exec(`UPDATE npcs SET hp=3 WHERE id=$1`, id)
	_, rested := s.rests()
	if strings.Contains(rested, "heals Inky") || s.number(`SELECT (properties->$2->>'completed_at')::int FROM npcs WHERE id=$1`, id, srd521.CreatureLongRestKey) <= at {
		t.Fatalf("the rest: %s", rested)
	}
	s.sinks(srd521.CalmWater, 5, octopus)
	has(t, s.reads(end), "Inky releases a cloud of ink")
}

// An Octopus on the character's side flees in its ink from the foe that ends its turn
// beside it: a familiar, and one that the story put there.
func TestIntegrationInkOfACompanion(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.FindFamiliarSpell)
	s.familiarSpace(5, true)
	s.incense(10)
	s.confirmCast(s.previewIntent(familiarIntent(srd521.FindFamiliarSpell+":octopus.fey", 1)))
	familiar := s.familiarID()
	s.meets("Snapper", "Inky")
	_, err := game.NewStoryService(testPool).StageFight(t.Context(), s.campaign, s.actor, tools.FightPlan{
		Foes: []tools.PlannedFoe{{NPCID: s.names["Snapper"], StatBlock: "crocodile"}}, Allies: []tools.PlannedFoe{{NPCID: s.names["Inky"], StatBlock: "octopus"}},
		DistanceFeet: 30, Light: "bright", Water: srd521.CalmWater,
	})
	s.must(err)
	p := s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	s.confirm(s.request(p, p.Targets[0].ID), 10)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)
	swims := func(id uuid.UUID) (int, bool) {
		return s.encounter().DistanceTo(id), s.number(`SELECT (properties ? $2)::int FROM npcs WHERE id=$1`, id, srd521.InkKey) == 1
	}
	told := s.passesTurn()
	has(t, told, "Snapper attacks Inky", "Inky keeps away while its ink lasts.", "Inky releases a cloud of ink (Ink Cloud) and swims 30 feet away.")
	if feet, inked := swims(s.names["Inky"]); feet != 55 || !inked || strings.Contains(told, "familiar (Octopus, fey) releases") {
		t.Fatalf("Inky is %d feet away: %s", feet, told)
	}
	// Next it goes for the character, and for the familiar beside them.
	told = s.passesTurn()
	has(t, told, "familiar (Octopus, fey) releases a cloud of ink (Ink Cloud) and swims 30 feet away.")
	if feet, inked := swims(familiar); feet != 35 || !inked {
		t.Fatalf("the familiar is %d feet away: %s", feet, told)
	}

	// The night gives both their ink back.
	s.breaksOff()
	s.rests()
	if rested := s.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1 AND properties ? $2`, s.campaign, srd521.CreatureLongRestKey); rested != 2 {
		t.Fatalf("%d creatures rested", rested)
	}
}
