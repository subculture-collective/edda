//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// startWaveEncounter starts the two-actor encounter against one Humanoid foe
// and returns it with the player's turn active.
func startWaveEncounter(t *testing.T, e *circleEnv, humanoid bool) uuid.UUID {
	t.Helper()
	rival := e.creature("Rival", 200, 5, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, rival, e.mira.String())
	if humanoid {
		e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','true') WHERE id=$1`, rival)
	}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, rival))
	if !e.encounter().Active().Player {
		e.action(combat.EncounterEndTurn)
	}
	return rival
}

// endTurnWith ends the player's turn with every die showing face and returns
// the receipts of what the turn forced.
func (e *circleEnv) endTurnWith(face int) circlePayload {
	e.t.Helper()
	e.dice.face = face
	p := payloadOf(e.t, e.action(combat.EncounterEndTurn))
	e.dice.face = 3
	if !e.encounter().Active().Player {
		e.t.Fatal("the turn did not return to the player")
	}
	return p
}

func (e *circleEnv) actorOf(id uuid.UUID) combat.EncounterActor {
	e.t.Helper()
	for _, a := range e.encounter().Actors {
		if a.ID == id {
			return a
		}
	}
	e.t.Fatal("no such actor")
	return combat.EncounterActor{}
}

func (e *circleEnv) concentrating() string {
	return e.scalar(`SELECT COALESCE(stats#>>'{srd521,casting,concentration,spell}','') FROM player_characters WHERE id=$1`, e.mira)
}

// mutateEncounter saves a changed copy of the encounter, as a trusted source
// would between two confirmations.
func (e *circleEnv) mutateEncounter(change func(enc *combat.Encounter)) {
	e.t.Helper()
	enc := e.encounter()
	change(enc)
	calls, err := json.Marshal([]map[string]any{{"Result": map[string]any{"encounter": enc}}})
	e.must(err)
	e.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,MAX(turn_number)+1,'Trusted state','meta','',$2 FROM session_logs WHERE campaign_id=$1`, e.campaign, calls)
}

func TestIntegrationFogCloudObscuresInEncounter(t *testing.T) {
	e := newCircleEnv(t, "Fog Cloud sight")
	rival := startWaveEncounter(t, e, false)

	// Before the fog the rival is a legal Fire Bolt target and attacks plainly.
	if p := e.prepare(e.spell("fire-bolt", 0)); !p.Available {
		t.Fatalf("Fire Bolt: %+v", p)
	}
	e.area("fog-cloud", areaOptions{distance: 120, size: 20, creatures: []uuid.UUID{rival}})
	fog := e.cast("fog-cloud", 1, e.mira)
	if !strings.Contains(fog.Results[0].Outcome, "Heavily Obscured 20-foot-radius") || strings.Contains(e.encode(fog), "damage") || e.hp(rival) != "200" {
		t.Fatalf("Fog Cloud: %+v", fog)
	}
	if z := e.encounter().Zone; z == nil || z.Spell != "fog-cloud" || !slices.Equal(z.Members, []uuid.UUID{rival}) || e.encounter().Obscurement(rival) != srd521.ObscurementHeavy {
		t.Fatalf("zone: %+v", e.encounter().Zone)
	}
	// No movement penalty: it is not Difficult Terrain.
	if e.encounter().MoveCost() != 5 {
		t.Fatalf("Fog Cloud slowed movement: %d", e.encounter().MoveCost())
	}

	// The caster can't see into the fog, so a spell that needs a target it can
	// see has none, and the preview says so without naming the cause's facts.
	e.refill()
	for _, spell := range []string{"fire-bolt", "ray-of-sickness", "sacred-flame"} {
		slot := 0
		if spell == "ray-of-sickness" {
			slot = 1
		}
		if p := e.prepare(e.spell(spell, slot)); p.Available {
			t.Fatalf("%s offered an unseen target: %+v", spell, p)
		}
	}
	// The foe attacks the player from where it can't be seen: Advantage.
	turn := e.endTurnWith(3)
	if len(turn.NPC) != 1 || !slices.Contains(turn.NPC[0].Advantage, srd521.AttackerObscured) {
		t.Fatalf("the foe's attack: %+v", turn.NPC)
	}

	// Ending the concentration ends the fog, and the foe is seen again.
	e.action(srd521.EndConcentration)
	if e.encounter().Zone != nil || e.encounter().Obscurement(rival) != "" {
		t.Fatal("the fog outlived its concentration")
	}
	if p := e.prepare(e.spell("fire-bolt", 0)); !p.Available {
		t.Fatalf("Fire Bolt after the fog: %+v", p)
	}
	if turn := e.endTurnWith(3); len(turn.NPC) != 1 || len(turn.NPC[0].Advantage) != 0 {
		t.Fatalf("after the fog: %+v", turn.NPC)
	}

	// The slot sets the radius; only a ruled wind for this cast disperses it,
	// in an encounter as well.
	e.area("fog-cloud", areaOptions{distance: 120, size: 40, creatures: []uuid.UUID{rival}})
	e.cast("fog-cloud", 2, e.mira)
	e.unavailable("fog-cloud:disperse", 0, "strong wind")
	castID := e.scalar(`SELECT stats#>>'{srd521,casting,concentration,id}' FROM player_characters WHERE id=$1`, e.mira)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_strong_wind}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"profile": "strong-wind-v1", "location_id": e.location, "cast_id": castID}))
	e.cast("fog-cloud:disperse", 0, e.mira)
	if e.encounter().Zone != nil || e.concentrating() != "" {
		t.Fatalf("dispersal: zone=%+v", e.encounter().Zone)
	}
}

func TestIntegrationStinkingCloud(t *testing.T) {
	e := newCircleEnv(t, "Stinking Cloud")
	rival := startWaveEncounter(t, e, false)

	e.unavailable("stinking-cloud", 3, "ruled sphere")
	e.area("stinking-cloud", areaOptions{distance: 90, size: 20, creatures: []uuid.UUID{rival}})
	e.unavailable("stinking-cloud", 2, "level 3")
	cloud := e.cast("stinking-cloud", 3, e.mira)
	if strings.Contains(e.encode(cloud), "damage") || e.hp(rival) != "200" || cloud.After == nil || cloud.After.ExpiresAt-cloud.After.StartedAt != 60 {
		t.Fatalf("Stinking Cloud: %+v", cloud)
	}
	if e.encounter().Obscurement(rival) != srd521.ObscurementHeavy || e.encounter().MoveCost() != 5 {
		t.Fatal("a Heavily Obscured zone that is no Difficult Terrain")
	}

	// A creature that starts its turn inside saves (Constitution): success
	// leaves no condition and the foe attacks.
	turn := e.endTurnWith(20)
	if len(turn.Saves) != 1 || turn.Saves[0].Trigger != "turn-start" || !turn.Saves[0].Success || len(turn.NPC) != 1 || len(e.actorOf(rival).Instances) != 0 {
		t.Fatalf("success: %+v npc=%d", turn.Saves, len(turn.NPC))
	}
	// Failure: Poisoned until the end of this turn, and no attack, since it
	// can't take an action. The condition is gone with the turn.
	turn = e.endTurnWith(3)
	if len(turn.Saves) != 1 || turn.Saves[0].Success || !strings.Contains(turn.Saves[0].Reason, "can't take an action or a Bonus Action") || len(turn.NPC) != 0 {
		t.Fatalf("failure: %+v npc=%d", turn.Saves, len(turn.NPC))
	}
	if len(e.actorOf(rival).Instances) != 0 || len(e.encounter().Timed) != 0 {
		t.Fatalf("the poison outlived its turn: %+v", e.actorOf(rival).Instances)
	}

	// The caster ruled inside the cloud saves at the start of her own turn:
	// failing, she can't take an action or a Bonus Action that turn.
	e.area("stinking-cloud", areaOptions{distance: 90, size: 20, creatures: []uuid.UUID{rival, e.mira}})
	e.action(srd521.EndConcentration)
	e.refill()
	e.cast("stinking-cloud", 3, e.mira)
	e.endTurnWith(3)
	mira := e.actorOf(e.mira)
	if enc := e.encounter(); !mira.CantTakeActions() || enc.Budget.Action || enc.Budget.BonusAction || !mira.Has(srd521.ConditionPoisoned) {
		t.Fatalf("Mira: %+v budget=%+v", mira.Conditions, enc.Budget)
	}
	if p := e.prepare(e.spell("blur", 2)); p.Available || !strings.Contains(p.Reason, "Stinking Cloud") {
		t.Fatalf("a poisoned caster cast: %+v", p)
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDodge}); p.Available {
		t.Fatalf("a poisoned caster dodged: %+v", p)
	}
	// It can still move, and end its turn; the poison ends with the turn.
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterMove}); !p.Available {
		t.Fatalf("a poisoned creature can still move: %+v", p)
	}
	e.endTurnWith(20)
	if e.actorOf(e.mira).Has(srd521.ConditionPoisoned) || e.prepare(e.spell("blur", 2)).Available == false {
		t.Fatal("the poison outlived the turn")
	}
	// A strong wind disperses the cloud, in an encounter as well.
	castID := e.scalar(`SELECT stats#>>'{srd521,casting,concentration,id}' FROM player_characters WHERE id=$1`, e.mira)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_strong_wind}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"profile": "strong-wind-v1", "location_id": e.location, "cast_id": castID}))
	e.cast("stinking-cloud:disperse", 0, e.mira)
	if e.encounter().Zone != nil || e.concentrating() != "" {
		t.Fatal("the wind left the cloud")
	}
	if turn := e.endTurnWith(3); len(turn.Saves) != 0 {
		t.Fatalf("a dispersed cloud forced saves: %+v", turn.Saves)
	}
}

func TestIntegrationWeb(t *testing.T) {
	e := newCircleEnv(t, "Web")
	rival := startWaveEncounter(t, e, false)

	// The ruling must state the anchoring; a missing or unknown one is no ruling.
	e.area("web", areaOptions{distance: 60, size: 20, creatures: []uuid.UUID{rival}})
	e.unavailable("web", 2, "ruled cube")
	for name, o := range map[string]areaOptions{
		"unknown anchor": {distance: 60, size: 20, creatures: []uuid.UUID{rival}, anchor: "tied"},
		"too far":        {distance: 61, size: 20, creatures: []uuid.UUID{rival}, anchor: srd521.WebAnchored},
		"too small":      {distance: 60, size: 15, creatures: []uuid.UUID{rival}, anchor: srd521.WebAnchored},
	} {
		e.area("web", o)
		if p := e.prepare(e.spell("web", 2)); p.Available {
			t.Fatalf("%s: offered", name)
		}
	}
	e.area("web", areaOptions{distance: 60, size: 20, creatures: []uuid.UUID{rival}, anchor: srd521.WebSurface})
	web := e.cast("web", 2, e.mira)
	if out := web.Results[0].Outcome; !strings.Contains(out, "20-foot Cube") || !strings.Contains(out, "5 feet deep") || web.After == nil || web.After.ExpiresAt-web.After.StartedAt != 3600 {
		t.Fatalf("Web: %+v", web)
	}
	enc := e.encounter()
	if enc.Zone == nil || enc.Zone.Anchor != srd521.WebSurface || enc.Obscurement(rival) != srd521.ObscurementLight || enc.Unseen(rival) {
		t.Fatalf("zone: %+v", enc.Zone)
	}
	// The foe starts its turn in the webs: one Dexterity save. A success
	// leaves it free, and it saves again only on a later turn.
	turn := e.endTurnWith(20)
	if len(turn.Saves) != 1 || turn.Saves[0].Trigger != "turn-start" || !turn.Saves[0].Success || e.actorOf(rival).Has(srd521.ConditionRestrained) {
		t.Fatalf("success: %+v", turn.Saves)
	}
	// Lightly Obscured: the foe is still a legal target; the web is Difficult
	// Terrain only for the creatures ruled inside.
	if p := e.prepare(e.spell("fire-bolt", 0)); !p.Available {
		t.Fatalf("a Lightly Obscured target: %+v", p)
	}
	if e.encounter().MoveCost() != 5 {
		t.Fatalf("outside the web: %d", e.encounter().MoveCost())
	}
	turn = e.endTurnWith(3)
	if len(turn.Saves) != 1 || turn.Saves[0].Success || !e.actorOf(rival).Has(srd521.ConditionRestrained) {
		t.Fatalf("failure: %+v", turn.Saves)
	}
	// It attacks with Disadvantage while Restrained, and rolls no second save
	// while the webs hold it.
	if len(turn.NPC) != 1 || !slices.Contains(turn.NPC[0].Disadvantage, srd521.AttackerRestrained) {
		t.Fatalf("Restrained foe's attack: %+v", turn.NPC)
	}
	if again := e.endTurnWith(3); len(again.Saves) != 0 || len(e.actorOf(rival).Instances) != 1 {
		t.Fatalf("a held creature saved again: %+v %+v", again.Saves, e.actorOf(rival).Instances)
	}
	// Ruled out of the webs, it is no longer Restrained by them.
	e.area("web", areaOptions{distance: 60, size: 20, anchor: srd521.WebSurface})
	e.action(combat.EncounterMove)
	if e.actorOf(rival).Has(srd521.ConditionRestrained) {
		t.Fatal("a creature outside the webs stayed Restrained")
	}
	// Ending the concentration takes the webs, and whoever they hold, away.
	e.area("web", areaOptions{distance: 60, size: 20, creatures: []uuid.UUID{rival}, anchor: srd521.WebSurface})
	e.action(combat.EncounterMove)
	e.endTurnWith(3)
	if !e.actorOf(rival).Has(srd521.ConditionRestrained) {
		t.Fatal("the foe was not held again")
	}
	e.action(srd521.EndConcentration)
	if e.encounter().Zone != nil || e.actorOf(rival).Has(srd521.ConditionRestrained) {
		t.Fatalf("the webs outlived the concentration: %+v", e.actorOf(rival).Instances)
	}
}

func TestIntegrationWebEscapeAndCollapse(t *testing.T) {
	e := newCircleEnv(t, "Web escape")
	rival := startWaveEncounter(t, e, false)
	e.area("web", areaOptions{distance: 60, size: 20, creatures: []uuid.UUID{e.mira, rival}, anchor: srd521.WebAnchored})
	e.cast("web", 2, e.mira)
	// The caster saves at the start of her own turn; failing, she is Restrained.
	e.endTurnWith(3)
	if !e.actorOf(e.mira).Has(srd521.ConditionRestrained) {
		t.Fatalf("Mira: %+v", e.actorOf(e.mira).Instances)
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterMove}); p.Available {
		t.Fatal("a Restrained caster moved")
	}
	// The web is escaped with Strength (Athletics) against her spell save DC
	// (the DC stays hidden); Acrobatics isn't offered.
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEscape, Skill: "acrobatics"}); p.Available || !strings.Contains(p.Reason, "Athletics") {
		t.Fatalf("Acrobatics: %+v", p)
	}
	escape := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEscape, Skill: "athletics"}
	e.dice.face = 3
	failed := receiptAs[engine.EscapeReceipt](t, e.confirm(e.request(escape)))
	if failed.Escaped || failed.Check.DC != nil || !e.actorOf(e.mira).Has(srd521.ConditionRestrained) {
		t.Fatalf("failed escape: %+v", failed)
	}
	if e.prepare(escape).Available {
		t.Fatal("a second escape without an action")
	}
	e.endTurnWith(3)
	// A new turn: she is still held (no second save), and a high roll frees her.
	e.dice.face = 20
	freed := receiptAs[engine.EscapeReceipt](t, e.confirm(e.request(escape)))
	e.dice.face = 3
	if !freed.Escaped || e.actorOf(e.mira).Has(srd521.ConditionRestrained) {
		t.Fatalf("escape: %+v", freed)
	}
	e.action(srd521.EndConcentration)
	e.endTurnWith(3)
	e.refill()

	// An unanchored web collapses at the start of the caster's next turn: the
	// spell, its Concentration and the Restrained conditions it gave all end.
	e.area("web", areaOptions{distance: 60, size: 20, creatures: []uuid.UUID{rival}, anchor: srd521.WebUnanchored})
	e.cast("web", 2, e.mira)
	if e.encounter().Zone == nil || e.concentrating() != "web" {
		t.Fatal("the web did not hold on the turn it was cast")
	}
	turn := e.endTurnWith(3)
	if e.encounter().Zone != nil || e.concentrating() != "" || e.actorOf(rival).Has(srd521.ConditionRestrained) {
		t.Fatalf("the unanchored web held: zone=%+v", e.encounter().Zone)
	}
	collapsed := false
	for _, c := range turn.Concentration {
		collapsed = collapsed || strings.Contains(c.Reason, "Web ended")
	}
	if !collapsed {
		t.Fatalf("concentration receipts: %+v", turn.Concentration)
	}
}

// #726: fire in one 5-foot Cube of the webs burns it away in 1 round. A
// creature that starts its turn in the fire takes 2d4 Fire damage once, and
// leaves the webs when the Cube is gone; the rest of the Web stays.
func TestIntegrationWebFire(t *testing.T) {
	e := newCircleEnv(t, "Web fire")
	rival := startWaveEncounter(t, e, false)
	e.area("web", areaOptions{distance: 60, size: 20, creatures: []uuid.UUID{rival}, anchor: srd521.WebAnchored})
	e.cast("web", 2, e.mira)
	e.endTurnWith(3)
	if !e.actorOf(rival).Has(srd521.ConditionRestrained) {
		t.Fatal("the foe was not held")
	}
	castID := e.scalar(`SELECT stats#>>'{srd521,casting,concentration,id}' FROM player_characters WHERE id=$1`, e.mira)
	rule := func(ruling map[string]any) {
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_web_fire}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(ruling))
	}
	hp := func() int { return e.actorOf(rival).HP }
	before := hp()

	// Fire in another cast, another place or an unnamed Cube is no fire.
	for name, change := range map[string]map[string]any{
		"stale cast": {"cast_id": "gone"}, "elsewhere": {"location_id": uuid.New()}, "no cube": {"cube_id": ""}, "extra field": {"note": "x"},
	} {
		ruling := map[string]any{"profile": "web-fire-v1", "location_id": e.location, "cast_id": castID, "cube_id": name, "creatures": []uuid.UUID{rival}}
		for k, v := range change {
			ruling[k] = v
		}
		rule(ruling)
		e.endTurnWith(3)
		if z := e.encounter().Zone; z == nil || len(z.Fires) != 0 || hp() != before {
			t.Fatalf("%s: %+v", name, z)
		}
	}

	rule(map[string]any{"profile": "web-fire-v1", "location_id": e.location, "cast_id": castID, "cube_id": "north", "creatures": []uuid.UUID{rival}})
	turn := e.endTurnWith(3)
	zone := e.encounter().Zone
	if zone == nil || len(zone.Fires) != 1 || !zone.Fires[0].Burned || hp() != before-6 || e.actorOf(rival).Has(srd521.ConditionRestrained) || slices.Contains(zone.Members, rival) {
		t.Fatalf("burn: hp %d of %d zone %+v saves %+v", hp(), before, zone, turn.Saves)
	}
	if e.concentrating() != "web" {
		t.Fatal("burning one Cube ended Web")
	}
	// The Cube is gone: no more fire damage and no save for the creature in it.
	if turn = e.endTurnWith(3); hp() != before-6 || len(turn.Saves) != 0 {
		t.Fatalf("after: hp %d %+v", hp(), turn.Saves)
	}
}

func TestIntegrationHoldPerson(t *testing.T) {
	e := newCircleEnv(t, "Hold Person")
	rival := e.creature("Rival", 200, 5, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, rival, e.mira.String())

	// Outside an encounter only creatures the storyteller described are offered.
	e.unavailable("hold-person", 2, "No eligible known target")
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, rival))
	if !e.encounter().Active().Player {
		e.action(combat.EncounterEndTurn)
	}

	// Each operand fails alone: an unstated type, a hidden creature, one beyond
	// 60 feet, no sight and no slot. A refusal names no hidden fact.
	e.unavailable("hold-person", 2, "No eligible known target")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','true') WHERE id=$1`, rival)
	e.unavailable("hold-person", 1, "level 2")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,hidden}','true') WHERE id=$1`, rival)
	hidden := e.prepare(e.spell("hold-person", 2))
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,hidden}','false') WHERE id=$1`, rival)
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','false') WHERE id=$1`, rival)
	notHumanoid := e.prepare(e.spell("hold-person", 2))
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','true') WHERE id=$1`, rival)
	humanoid := e.prepare(e.spell("hold-person", 2))
	// A ruled non-Humanoid is a known invalid target: offered exactly as a
	// Humanoid is, so the offer discloses nothing.
	if hidden.Available || !notHumanoid.Available || !humanoid.Available || hidden.Reason == "" || !reflect.DeepEqual(notHumanoid.Targets, humanoid.Targets) || !reflect.DeepEqual(notHumanoid.Options, humanoid.Options) {
		t.Fatalf("hidden: %+v non-humanoid: %+v humanoid: %+v", hidden, notHumanoid, humanoid)
	}
	e.mutateEncounter(func(enc *combat.Encounter) {
		d := 65
		space := *enc.Space
		space.DistanceFeet = &d
		enc.Space = &space
	})
	e.unavailable("hold-person", 2, "No eligible known target")
	e.mutateEncounter(func(enc *combat.Encounter) {
		d := 5
		space := *enc.Space
		space.DistanceFeet = &d
		enc.Space = &space
	})

	// Slot 3 permits two targets; the encounter holds one.
	if p := e.prepare(e.spell("hold-person", 3)); !p.Available || p.MaxTargets != 2 || len(p.Targets) != 1 {
		t.Fatalf("slot 3: %+v", p)
	}
	if p := e.prepare(e.spell("hold-person", 2)); !p.Available || p.MaxTargets > 1 || p.Costs[0].ResourceID != "magic-action" {
		t.Fatalf("slot 2: %+v", p)
	}

	// A save that succeeds holds nobody, leaves nothing to concentrate on and spends the
	// slot.
	e.dice.face = 20
	slots := e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira)
	saved := e.cast("hold-person", 2, rival)
	if !strings.Contains(saved.Results[0].Outcome, "not held") || gripOf(e.encounter(), "hold-person") != nil || len(e.actorOf(rival).Instances) != 0 || e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira) == slots {
		t.Fatalf("a successful save: %+v", saved)
	}
	if got := e.concentrating(); got != "" {
		t.Fatalf("concentrating on nobody: %s", got)
	}
	e.dice.face = 3
	e.endTurnWith(3)
	e.refill()

	// A known non-Humanoid: the slot stays spent, no save is rolled (a roll of
	// 1 would fail), and the receipt reads exactly as a successful save.
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','false') WHERE id=$1`, rival)
	e.dice.face = 1
	slots = e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira)
	invalid := e.cast("hold-person", 2, rival)
	if invalid.Results[0].Outcome != saved.Results[0].Outcome || gripOf(e.encounter(), "hold-person") != nil || len(e.actorOf(rival).Instances) != 0 || e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira) == slots || strings.Contains(strings.ToLower(invalid.Reason), "humanoid") {
		t.Fatalf("an invalid target: %+v", invalid)
	}
	if got := e.concentrating(); got != "" {
		t.Fatalf("concentrating on nobody: %s", got)
	}
	// An unstated type is unverified: not offered, and nothing is spent.
	e.exec(`UPDATE npcs SET properties=properties #- '{srd521_spell_defense,humanoid}' WHERE id=$1`, rival)
	e.unavailable("hold-person", 2, "No eligible known target")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,humanoid}','true') WHERE id=$1`, rival)
	e.dice.face = 3
	e.endTurnWith(3)
	e.refill()

	// A failed Wisdom save: Paralyzed from this spell's own instance.
	held := e.cast("hold-person", 2, rival)
	hold := gripOf(e.encounter(), "hold-person")
	a := e.actorOf(rival)
	if !strings.Contains(held.Results[0].Outcome, "Paralyzed") || hold == nil || hold.DC != 15 || len(a.Instances) != 1 || a.Instances[0].Source != srd521.HoldPersonSource || a.Instances[0].Condition != srd521.ConditionParalyzed || !a.IsIncapacitated() {
		t.Fatalf("held: %+v %+v", held, a)
	}
	// The DC and the save modifier stay hidden.
	if strings.Contains(e.encode(held), `"dc"`) {
		t.Fatalf("receipt: %s", e.encode(held))
	}
	// Its turn: it can't act; at the end of it the repeated save fails again.
	turn := e.endTurnWith(3)
	if len(turn.NPC) != 0 || len(turn.Saves) != 1 || turn.Saves[0].Trigger != "repeat" || turn.Saves[0].Success || gripOf(e.encounter(), "hold-person") == nil {
		t.Fatalf("repeat 1: %+v", turn.Saves)
	}
	// A Paralyzed creature within 5 feet takes a Critical Hit.
	e.dice.face = 12
	if bolt := e.cast("fire-bolt", 0, rival); !strings.HasPrefix(bolt.Results[0].Outcome, "critical-hit") || !strings.Contains(bolt.Results[0].Outcome, "target is Paralyzed") {
		t.Fatalf("Fire Bolt: %+v", bolt)
	}
	e.dice.face = 3
	// A success ends the spell on it, and only its own instance.
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if !enc.Actors[i].Player {
				enc.Actors[i].Instances = append(enc.Actors[i].Instances, srd521.ConditionInstance{ID: "ghoul-claws", Condition: srd521.ConditionParalyzed, Source: "srd-5.2.1:content/monsters/ghoul"})
			}
		}
	})
	turn = e.endTurnWith(20)
	a = e.actorOf(rival)
	if len(turn.Saves) != 1 || !turn.Saves[0].Success || gripOf(e.encounter(), "hold-person") != nil || len(a.Instances) != 1 || a.Instances[0].ID != "ghoul-claws" || !a.Has(srd521.ConditionParalyzed) {
		t.Fatalf("repeat 2: %+v %+v", turn.Saves, a.Instances)
	}
	// Concentration ending takes the spell away from every target.
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if !enc.Actors[i].Player {
				enc.Actors[i].Instances = nil
			}
		}
	})
	e.action(srd521.EndConcentration)
	e.refill()
	e.cast("hold-person", 2, rival)
	if gripOf(e.encounter(), "hold-person") == nil {
		t.Fatal("held again")
	}
	e.action(srd521.EndConcentration)
	if gripOf(e.encounter(), "hold-person") != nil || len(e.actorOf(rival).Instances) != 0 {
		t.Fatalf("held after concentration: %+v", e.actorOf(rival).Instances)
	}
}

func TestIntegrationRayOfSickness(t *testing.T) {
	e := newCircleEnv(t, "Ray of Sickness")
	rival := startWaveEncounter(t, e, false)
	// Spell attack +7 against AC 14: a d20 of 12 hits, 1 misses.
	e.dice.face = 12
	hit := e.cast("ray-of-sickness", 1, rival)
	if len(hit.Dice) != 2 || hit.Total != 16 || e.hp(rival) != "184" || !strings.HasPrefix(hit.Results[0].Outcome, "hit") || !strings.Contains(hit.Results[0].Outcome, "Poisoned condition until the end of your next turn") {
		t.Fatalf("hit: %+v hp=%s", hit, e.hp(rival))
	}
	a := e.actorOf(rival)
	if !a.Has(srd521.ConditionPoisoned) || a.Instances[0].Source != srd521.RayOfSicknessSource || len(e.encounter().Timed) != 1 {
		t.Fatalf("rival: %+v", a.Instances)
	}
	// Poisoned lasts through the foe's turn (its attack has Disadvantage) and
	// ends at the end of the caster's NEXT turn, not this one.
	turn := e.endTurnWith(3)
	if len(turn.NPC) != 1 || !slices.Contains(turn.NPC[0].Disadvantage, srd521.AttackerPoisoned) || !e.actorOf(rival).Has(srd521.ConditionPoisoned) {
		t.Fatalf("Poisoned foe: %+v", turn.NPC)
	}
	// No saving throw is invented: nothing in the receipt rolled a save.
	if strings.Contains(e.encode(hit), "save") {
		t.Fatalf("a save was invented: %s", e.encode(hit))
	}
	e.endTurnWith(3)
	if e.actorOf(rival).Has(srd521.ConditionPoisoned) || len(e.encounter().Timed) != 0 {
		t.Fatalf("the poison outlived the caster's next turn: %+v", e.actorOf(rival).Instances)
	}
	// Slot 2 adds 1d8; a miss neither damages nor poisons.
	e.dice.face = 12
	up := e.cast("ray-of-sickness", 2, rival)
	if len(up.Dice) != 3 || up.Total != 24 {
		t.Fatalf("slot 2: %+v", up)
	}
	e.endTurnWith(3)
	e.endTurnWith(3)
	before := e.hp(rival)
	e.dice.face = 1
	miss := e.cast("ray-of-sickness", 1, rival)
	e.dice.face = 3
	if !strings.HasPrefix(miss.Results[0].Outcome, "miss") || e.hp(rival) != before || e.actorOf(rival).Has(srd521.ConditionPoisoned) || len(miss.Dice) != 0 {
		t.Fatalf("miss: %+v", miss)
	}
	e.unavailable("ray-of-sickness", 0, "level 1")
}

func TestIntegrationFreedomOfMovement(t *testing.T) {
	e := newCircleEnv(t, "Freedom of Movement")
	// Willing creatures only: Bram's ruling says unwilling until it doesn't.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target,willing}','false') WHERE id=$1`, e.bram)
	p := e.prepare(e.spell("freedom-of-movement", 4))
	if !p.Available || len(p.Targets) != 1 || p.MaxTargets > 1 {
		t.Fatalf("an unwilling target: %+v", p)
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target,willing}','true') WHERE id=$1`, e.bram)
	e.unavailable("freedom-of-movement", 3, "level 4")
	if one := e.prepare(e.spell("freedom-of-movement", 4)); one.MaxTargets > 1 || len(one.Targets) != 2 {
		t.Fatalf("slot 4: %+v", one)
	}
	two := e.prepare(e.spell("freedom-of-movement", 5))
	if two.MaxTargets != 2 || len(two.Targets) != 2 {
		t.Fatalf("slot 5: %+v", two)
	}
	cast := e.cast("freedom-of-movement", 5, e.mira, e.bram)
	if len(cast.Results) != 2 || cast.After != nil || cast.SlotLevel != 5 {
		t.Fatalf("cast: %+v", cast)
	}
	for _, id := range []uuid.UUID{e.mira, e.bram} {
		raw := e.scalar(`SELECT stats->>'srd521_freedom_of_movement' FROM player_characters WHERE id=$1`, id)
		var effect srd521.FreedomOfMovementEffect
		if err := json.Unmarshal([]byte(raw), &effect); err != nil || effect.ExpiresAt-effect.StartedAt != 3600 || effect.CasterID != e.mira.String() {
			t.Fatalf("effect: %q %v", raw, err)
		}
	}

	// A spell can't paralyze or restrain the creature; a nonmagical source can.
	apply := func(id uuid.UUID, i srd521.ConditionInstance) *srd521.ConditionInstanceReceipt {
		t.Helper()
		tx, err := testPool.Begin(context.Background())
		e.must(err)
		defer func() { _ = tx.Rollback(context.Background()) }()
		r, err := engine.ApplyConditionInstance(context.Background(), tx, e.campaign, id, nil, i, e.dice)
		e.must(err)
		return r
	}
	for _, condition := range []string{srd521.ConditionParalyzed, srd521.ConditionRestrained} {
		spell := apply(e.mira, srd521.ConditionInstance{ID: "x", Condition: condition, Source: srd521.HoldPersonSource})
		other := apply(e.mira, srd521.ConditionInstance{ID: "y", Condition: condition, Source: "srd-5.2.1:content/monsters/ghoul"})
		if spell.Applied || !spell.Immune || !other.Applied {
			t.Fatalf("%s: spell=%+v other=%+v", condition, spell, other)
		}
	}
	// Other conditions from spells are untouched.
	if poisoned := apply(e.mira, srd521.ConditionInstance{ID: "p", Condition: srd521.ConditionPoisoned, Source: srd521.StinkingCloudSource}); !poisoned.Applied {
		t.Fatal("Freedom of Movement blanketed Poisoned")
	}
}

func TestIntegrationFreedomOfMovementInEncounter(t *testing.T) {
	e := newCircleEnv(t, "Freedom of Movement encounter")
	rival := startWaveEncounter(t, e, true)

	// In the webs without the spell: Difficult Terrain and Restrained.
	e.area("web", areaOptions{distance: 60, size: 20, creatures: []uuid.UUID{e.mira, rival}, anchor: srd521.WebAnchored})
	e.cast("web", 2, e.mira)
	if e.encounter().MoveCost() != 10 {
		t.Fatalf("in the webs: %d", e.encounter().MoveCost())
	}
	e.action(srd521.EndConcentration)
	e.endTurnWith(3)
	e.refill()

	// Cast on herself: Difficult Terrain no longer slows her, and the web
	// can't restrain her however low her save.
	e.cast("freedom-of-movement", 4, e.mira)
	if !e.actorOf(e.mira).FreeMovement {
		t.Fatal("the encounter does not know")
	}
	e.endTurnWith(3)
	e.cast("web", 2, e.mira)
	if e.encounter().MoveCost() != 5 {
		t.Fatalf("under Freedom of Movement: %d", e.encounter().MoveCost())
	}
	turn := e.endTurnWith(3)
	if e.actorOf(e.mira).Has(srd521.ConditionRestrained) || e.encounter().MoveCost() != 5 {
		t.Fatalf("Mira: %+v", e.actorOf(e.mira).Instances)
	}
	saw := false
	for _, s := range turn.Saves {
		saw = saw || (s.Creature == "Mira" && !s.Success && strings.Contains(s.Reason, "not Restrained"))
	}
	if !saw {
		t.Fatalf("saves: %+v", turn.Saves)
	}
	// The foe, with no such spell, is held by the web.
	if !e.actorOf(rival).Has(srd521.ConditionRestrained) {
		t.Fatal("the foe was not restrained")
	}
	e.action(srd521.EndConcentration)

	// A nonmagical grapple: 5 feet of movement frees her, with no check and no
	// action; without the movement, or against a web, it doesn't.
	grapple := func(speedMoved int) {
		e.mutateEncounter(func(enc *combat.Encounter) {
			for i := range enc.Actors {
				if enc.Actors[i].Player {
					enc.Actors[i].Instances = []srd521.ConditionInstance{{ID: "grip", Condition: srd521.ConditionGrappled, Source: "srd-5.2.1:content/rules-glossary/unarmed-strike", Creator: rival.String(), Hand: srd521.GrappleHandMain, ReachFeet: 5, EscapeDC: 30}}
				}
			}
			enc.ResetBudget()
			enc.Budget.Moved = speedMoved
		})
	}
	free := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEscape, Skill: srd521.FreeEscapeSkill}
	grapple(5)
	if p := e.prepare(free); p.Available {
		t.Fatalf("with movement already spent: %+v", p)
	}
	grapple(0)
	if !e.offersFreeEscape() {
		t.Fatal("the sheet does not offer the free escape")
	}
	p := e.prepare(free)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "movement-feet" || p.Costs[0].Amount != 5 || p.Modifier != nil {
		t.Fatalf("free escape: %+v", p)
	}
	calls := e.dice.calls
	escaped := receiptAs[engine.EscapeReceipt](t, e.confirm(e.request(free)))
	enc := e.encounter()
	if !escaped.Escaped || e.dice.calls != calls || e.actorOf(e.mira).Has(srd521.ConditionGrappled) || !enc.Budget.Action || enc.Budget.Movement != 25 {
		t.Fatalf("escape: %+v budget=%+v", escaped, enc.Budget)
	}
	if e.prepare(free).Available {
		t.Fatal("nothing left to escape")
	}
	// The magic of a restraint decides it: a web is escaped by check alone.
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if enc.Actors[i].Player {
				enc.Actors[i].Instances = []srd521.ConditionInstance{{ID: "web:x", Condition: srd521.ConditionRestrained, Source: srd521.WebSource}}
			}
		}
	})
	if e.prepare(free).Available {
		t.Fatal("a magical restraint was escaped for free")
	}
	// Without the spell the choice is not offered at all.
	e.exec(`UPDATE player_characters SET stats=stats-'srd521_freedom_of_movement' WHERE id=$1`, e.mira)
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.Actors {
			if enc.Actors[i].Player {
				enc.Actors[i].FreeMovement = false
				enc.Actors[i].Instances = []srd521.ConditionInstance{{ID: "grip", Condition: srd521.ConditionGrappled, Source: "srd-5.2.1:content/rules-glossary/unarmed-strike", Creator: rival.String(), Hand: srd521.GrappleHandMain, ReachFeet: 5, EscapeDC: 30}}
			}
		}
	})
	if e.prepare(free).Available {
		t.Fatal("a free escape without the spell")
	}
}

// #436: a Rage allows no spellcasting, whatever the route. The preview and the
// confirmation of a cast, including a forged direct one, refuse while the
// player's Rage is active; the cast works again once it ends. The caster is a
// spellcaster given a Rage by a trusted source, since no fixture holds both.
func TestIntegrationRageAllowsNoSpellcasting(t *testing.T) {
	e := newCircleEnv(t, "Rage casting")
	rival := startWaveEncounter(t, e, false)
	if p := e.prepare(e.spell("fire-bolt", 0)); !p.Available {
		t.Fatalf("Fire Bolt before the Rage: %+v", p)
	}
	forged := e.request(e.spell("fire-bolt", 0), rival)
	e.mutateEncounter(func(enc *combat.Encounter) {
		enc.StartRage(&srd521.RageState{ID: "trusted", StartRound: enc.Round, Round: enc.Round})
	})
	e.unavailable("fire-bolt", 0, "can't cast spells")
	// A forged confirmation of the earlier preview is refused and changes nothing.
	before := campaignSnapshot(t, e.campaign)
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, forged); !errors.Is(err, engine.ErrActionRefresh) || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("forged cast: %v", err)
	}
	e.mutateEncounter(func(enc *combat.Encounter) { enc.EndRage("test") })
	if p := e.prepare(e.spell("fire-bolt", 0)); !p.Available {
		t.Fatalf("Fire Bolt after the Rage: %+v", p)
	}
}

// offersFreeEscape reports whether Mira's sheet says that Freedom of Movement
// holds, which is how a client knows to offer the escape without a check.
func (e *circleEnv) offersFreeEscape() bool {
	e.t.Helper()
	row, err := statedb.New(testPool).GetPlayerCharacterByID(e.t.Context(), dbutil.ToPgtype(e.mira))
	if err != nil {
		e.t.Fatal(err)
	}
	sheet, err := game.ProjectCharacterSheet(e.t.Context(), testPool, row)
	if err != nil {
		e.t.Fatal(err)
	}
	return slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == srd521.FreedomOfMovementSpell && c.Playable })
}
