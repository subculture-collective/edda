//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type creatureActionView struct {
	Action  string           `json:"action"`
	Outcome string           `json:"outcome"`
	Damage  int              `json:"damage"`
	Save    *srd521.SaveRoll `json:"save"`
}

func creatureActionsOf(t *testing.T, r *engine.TurnResult) []creatureActionView {
	t.Helper()
	var p struct {
		Actions []creatureActionView `json:"creature_actions"`
	}
	if err := json.Unmarshal(r.AppliedToolCalls[0].Result, &p); err != nil {
		t.Fatal(err)
	}
	return p.Actions
}

// startTactic is startRoster with the GM's declared tactic.
func (e *circleEnv) startTactic(name, slug, tactic string, hp, distance int) uuid.UUID {
	e.t.Helper()
	id := e.creature(name, hp, distance, "none")
	var facts map[string]any
	e.must(json.Unmarshal([]byte(rosterRuling(e.t, e.mira, slug, distance)), &facts))
	if tactic != "" {
		facts["tactic"] = tactic
	}
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, id, e.encode(facts))
	e.dice.queue = []int{18, 1}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, id))
	if !e.encounter().Active().Player {
		e.t.Fatal("the foe went first")
	}
	return id
}

// endTurnDice ends Mira's turn with the dice showing faces, then face 3.
func (e *circleEnv) endTurnDice(faces ...int) *engine.TurnResult {
	e.t.Helper()
	e.dice.queue = faces
	defer func() { e.dice.queue = nil }()
	return e.action(combat.EncounterEndTurn)
}

func TestIntegrationPseudodragonSting(t *testing.T) {
	e := newCircleEnv(t, "Pseudodragon Sting")
	e.startRoster("Pseudodragon", srd521.FoePseudodragon, 10, 5)
	p := e.prepare(game.ActionIntent{Kind: combat.EncounterEndTurn, ActorID: e.mira})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "stings") {
		t.Fatalf("preview %+v", p)
	}
	req := e.request(p.Intent)
	hp := e.playerHP()
	before := campaignSnapshot(t, e.campaign)
	for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		e.dice.queue = []int{4, 3, 3}
		_, err := e.engine().ConfirmAction(t.Context(), e.campaign, req)
		restore()
		if err == nil || campaignSnapshot(t, e.campaign) != before {
			t.Fatalf("rollback %v: %v", stage, err)
		}
	}
	// 4 + 2 = 6 against DC 12 fails by 6.
	e.dice.queue = []int{4, 3, 3}
	result := e.confirm(req)
	acts := creatureActionsOf(t, result)
	if len(acts) != 1 || acts[0].Action != srd521.FoeSting || acts[0].Outcome != "unconscious" || acts[0].Damage != 6 || e.playerHP() != hp-6 ||
		!e.mira2().Has(srd521.ConditionPoisoned) || !e.mira2().Has(srd521.ConditionUnconscious) || !e.mira2().Prone {
		t.Fatalf("Sting %+v %+v %s", acts, e.mira2().Conditions, result.Narrative)
	}
	calls := e.dice.calls
	if !jsonEqual(t, e.confirm(req), result) || e.dice.calls != calls || e.playerHP() != hp-6 {
		t.Fatal("replay changed")
	}
	// A Poisoned target is bitten instead, and the damage wakes it.
	woke := e.endTurnDice(15, 15)
	if !strings.Contains(woke.Narrative, "The damage wakes you.") || e.mira2().Has(srd521.ConditionUnconscious) || !e.mira2().Has(srd521.ConditionPoisoned) {
		t.Fatalf("damage did not wake: %+v %s", e.mira2().Conditions, woke.Narrative)
	}
}

func TestIntegrationPseudodragonStingAllyWakesAndPoisonEnds(t *testing.T) {
	e := newCircleEnv(t, "Pseudodragon Sting with an ally")
	dragon := e.creature("Pseudodragon", 1, 5, "none")
	hound := e.creature("Hound", 30, 5, "none")
	var facts map[string]any
	e.must(json.Unmarshal([]byte(rosterRuling(t, e.mira, srd521.FoePseudodragon, 5)), &facts))
	facts["encounter_group"] = "pair"
	_, v, err := srd521.BeastRecord("wolf-v1")
	e.must(err)
	allyFacts := map[string]any{"profile": "wolf-v1", "actor_id": e.mira, "encounter_group": "pair", "side": "ally", "distance_feet": 5,
		"line_of_sight": true, "cover": "none", "pack_ally": map[string]any{"present": false},
		"within_5_feet": []uuid.UUID{e.mira},
		"beast":         map[string]any{"version": v, "action_id": "bite", "target_size": "medium"}}
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, dragon, e.encode(facts))
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, hound, e.encode(allyFacts))
	e.dice.queue = []int{18, 2, 1}
	e.confirm(e.request(game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}, dragon))
	// 4 fails by 6; the Hound then wakes Mira.
	result := e.endTurnDice(4, 3, 3)
	if !strings.Contains(result.Narrative, "Hound takes an action to wake you.") || e.mira2().Has(srd521.ConditionUnconscious) || !e.mira2().Has(srd521.ConditionPoisoned) {
		t.Fatalf("ally did not wake: %+v %s", e.mira2().Conditions, result.Narrative)
	}
	// Poisoned stays on the character after the fight, until its hour passes.
	e.dice.queue = []int{18, 18, 4, 4, 4}
	e.cast("fire-bolt", 0, dragon)
	if e.encounter().Status == "active" {
		t.Fatalf("the Pseudodragon still fights: %d", e.npcHP(dragon))
	}
	poisoned := func() bool {
		return strings.Contains(e.scalar(`SELECT stats::text FROM player_characters WHERE id=$1`, e.mira), srd521.PseudodragonStingSource)
	}
	if !poisoned() {
		t.Fatal("Poisoned did not outlast the encounter")
	}
	_, _, _, err = db.AdvanceCampaignTime(t.Context(), testPool, e.campaign, 0, 30)
	e.must(err)
	if !poisoned() {
		t.Fatal("Poisoned ended early")
	}
	_, _, _, err = db.AdvanceCampaignTime(t.Context(), testPool, e.campaign, 0, 30)
	e.must(err)
	if poisoned() {
		t.Fatal("Poisoned did not end with its hour")
	}
}

func TestIntegrationQuasitScare(t *testing.T) {
	e := newCircleEnv(t, "Quasit Scare")
	q := e.startTactic("Quasit", srd521.FoeQuasit, srd521.FoeTacticScare, 25, 30)
	p := e.prepare(game.ActionIntent{Kind: combat.EncounterEndTurn, ActorID: e.mira})
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "uses Scare") || e.scalar(`SELECT properties->>'srd521_scare' FROM npcs WHERE id=$1`, q) != "" {
		t.Fatalf("preview %+v", p)
	}
	result := e.endTurnDice(1)
	acts := creatureActionsOf(t, result)
	if len(acts) != 1 || acts[0].Outcome != "frightened" || !e.mira2().HasFromSource(srd521.ConditionFrightened, srd521.QuasitScareSource) ||
		e.encounter().DistanceTo(q) != 20 || e.scalar(`SELECT properties->>'srd521_scare' FROM npcs WHERE id=$1`, q) == "" {
		t.Fatalf("Scare %+v at %d %s", acts, e.encounter().DistanceTo(q), result.Narrative)
	}
	// The end-of-turn save fails; the spent Scare leaves only Rend.
	again := e.endTurnDice(1, 2)
	if len(creatureActionsOf(t, again)) != 0 || !e.mira2().Has(srd521.ConditionFrightened) || len(payloadOf(t, again).NPC) != 1 {
		t.Fatalf("second Scare turn %s", again.Narrative)
	}
	end := e.endTurnDice(20, 2)
	if e.mira2().Has(srd521.ConditionFrightened) || len(creatureActionsOf(t, end)) != 0 {
		t.Fatalf("repeat save did not end Scare: %s", end.Narrative)
	}
}

func TestIntegrationFamiliarInvisibility(t *testing.T) {
	e := newCircleEnv(t, "Familiar Invisibility")
	sprite := e.startTactic("Sprite", srd521.FoeSprite, srd521.FoeTacticInvisibility, 10, 5)
	result := e.endTurnDice()
	acts := creatureActionsOf(t, result)
	if a := e.actorOf(sprite); len(acts) != 1 || acts[0].Outcome != "invisible" || a.FoeInvisibility == nil {
		t.Fatalf("Invisibility %+v %s", acts, result.Narrative)
	}
	// Damage forces its Concentration save (3 + 0 fails DC 10).
	e.dice.queue = []int{18, 18, 1, 1, 1}
	e.cast("fire-bolt", 0, sprite)
	if e.actorOf(sprite).FoeInvisibility != nil || e.npcHP(sprite) >= 10 {
		t.Fatalf("Concentration kept: hp %d", e.npcHP(sprite))
	}
	// Visible again, it casts again; then its attack reveals it.
	if acts := creatureActionsOf(t, e.endTurnDice()); len(acts) != 1 || e.actorOf(sprite).FoeInvisibility == nil {
		t.Fatalf("recast %+v", acts)
	}
	attack := e.endTurnDice(1, 1)
	if len(payloadOf(t, attack).NPC) != 1 || e.actorOf(sprite).FoeInvisibility != nil {
		t.Fatalf("attack did not reveal: %s", attack.Narrative)
	}
}

func TestIntegrationQuasitShapeShift(t *testing.T) {
	e := newCircleEnv(t, "Quasit Shape-Shift")
	q := e.startTactic("Quasit", srd521.FoeQuasit, "shape-shift-bat", 20, 5)
	result := e.endTurnDice()
	if acts := creatureActionsOf(t, result); len(acts) != 1 || acts[0].Outcome != "bat" || e.actorOf(q).Speed != 10 || e.npcHP(q) != 20 ||
		e.scalar(`SELECT properties->'srd521_target'->'foe'->>'form' FROM npcs WHERE id=$1`, q) != "bat" {
		t.Fatalf("Shape-Shift %+v %s", acts, result.Narrative)
	}
	next := e.endTurnDice(2)
	if len(creatureActionsOf(t, next)) != 0 || len(payloadOf(t, next).NPC) != 1 {
		t.Fatalf("in bat form it attacks: %s", next.Narrative)
	}
}

// #1672-#1675: an Imp takes a raven's form with its own Hit Points and Sting,
// and walks no faster for it.
func TestIntegrationImpShapeShift(t *testing.T) {
	e := newCircleEnv(t, "Imp Shape-Shift")
	imp := e.startTactic("Imp", srd521.FoeImp, "shape-shift-raven", 21, 5)
	result := e.endTurnDice()
	if acts := creatureActionsOf(t, result); len(acts) != 1 || acts[0].Outcome != "raven" || e.actorOf(imp).Speed != 20 || e.actorOf(imp).Size != "tiny" || e.npcHP(imp) != 21 ||
		!strings.Contains(result.Narrative, "takes the form of a raven (Fly 60 feet)") ||
		e.scalar(`SELECT properties->'srd521_target'->'foe'->>'form' FROM npcs WHERE id=$1`, imp) != "raven" {
		t.Fatalf("Shape-Shift %+v %s", acts, result.Narrative)
	}
	// The d20 shows 18, the Sting's d6 a 6 and its poison 2d6 two 6s: 6+3+12.
	next := e.endTurnDice(18, 6, 6, 6)
	hits := npcReceipts(t, next)
	if len(creatureActionsOf(t, next)) != 0 || len(hits) != 1 || hits[0].Weapon != "Sting" || hits[0].Modifier.Value != 5 || hits[0].Damage != 21 {
		t.Fatalf("in raven form it stings: %+v %s", hits, next.Narrative)
	}
}

func TestIntegrationSpriteEnchantingBow(t *testing.T) {
	e := newCircleEnv(t, "Sprite Enchanting Bow")
	sprite := e.startRoster("Sprite", srd521.FoeSprite, 10, 30)
	targets := func() bool {
		return slices.ContainsFunc(e.prepare(e.spell("fire-bolt", 0)).Targets, func(a game.ActionTarget) bool { return a.ID == sprite && a.UnavailableReason == "" })
	}
	hp := e.playerHP()
	result := e.endTurnDice(15)
	hits := payloadOf(t, result).NPC
	if len(hits) != 1 || hits[0].Damage != 1 || hits[0].Condition != srd521.SpriteBowCharmed || e.playerHP() != hp-1 ||
		!e.mira2().HasFromSource(srd521.ConditionCharmed, srd521.SpriteBowSource) || targets() {
		t.Fatalf("Enchanting Bow %+v targets=%v %s", hits, targets(), result.Narrative)
	}
	// The condition ends at the start of the Sprite's next turn.
	miss := e.endTurnDice(2)
	if e.mira2().Has(srd521.ConditionCharmed) || !targets() {
		t.Fatalf("Charmed outlasted the Sprite's turn: %s", miss.Narrative)
	}
}

func TestIntegrationSpriteHeartSight(t *testing.T) {
	e := newCircleEnv(t, "Sprite Heart Sight")
	sprite := e.startTactic("Sprite", srd521.FoeSprite, srd521.FoeTacticHeartSight, 10, 5)
	result := e.endTurnDice(1)
	acts := creatureActionsOf(t, result)
	known := e.scalar(`SELECT properties->>'`+srd521.HeartSightKey+`' FROM npcs WHERE id=$1`, sprite)
	if len(acts) != 1 || acts[0].Outcome != "failure" || !strings.Contains(known, e.mira.String()) {
		t.Fatalf("Heart Sight %+v %q %s", acts, known, result.Narrative)
	}
	public := string(result.AppliedToolCalls[0].Result) + result.Narrative
	if strings.Contains(public, `"alignment"`) || strings.Contains(public, `"emotion"`) {
		t.Fatalf("Heart Sight leaked: %s", public)
	}
	// Once an encounter: the next turn it attacks.
	next := e.endTurnDice(2)
	if len(creatureActionsOf(t, next)) != 0 || len(payloadOf(t, next).NPC) != 1 {
		t.Fatalf("second Heart Sight: %s", next.Narrative)
	}
}
