//go:build integration

package handlers_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type lifeDrains struct {
	Drains []srd521.LifeDrainReceipt `json:"life_drains"`
}

func lifeDrainsOf(t *testing.T, turn *engine.TurnResult) []srd521.LifeDrainReceipt {
	t.Helper()
	var p lifeDrains
	if err := json.Unmarshal(turn.AppliedToolCalls[0].Result, &p); err != nil {
		t.Fatal(err)
	}
	return p.Drains
}

// endWith confirms an end of turn with exactly these dice faces first.
func (e *circleEnv) endWith(faces ...int) (*engine.TurnResult, []srd521.AttackReceipt) {
	e.t.Helper()
	e.dice.queue = faces
	defer func() { e.dice.queue = nil }()
	calls := e.dice.calls
	result := e.confirmTwice(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn}))
	if used := e.dice.calls - calls; used != len(faces) {
		e.t.Fatalf("rolled %d dice, want %d: %s", used, len(faces), result.Narrative)
	}
	return result, payloadOf(e.t, result).NPC
}

func (e *circleEnv) maxHP() int {
	return e.parseHP(e.scalar(`SELECT max_hp::text FROM player_characters WHERE id=$1`, e.mira))
}

// startSunlit is startRoster for a foe ruled to stand in sunlight.
func (e *circleEnv) startSunlit(name, slug string, hp, distance int, dice ...int) uuid.UUID {
	e.t.Helper()
	id := e.creature(name, hp, distance, "none")
	raw := strings.TrimSuffix(rosterRuling(e.t, e.mira, slug, distance), "}") + `,"sunlight":true}`
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, id, raw)
	e.dice.queue = dice
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, id))
	e.dice.queue = nil
	return id
}

// #1702: the Ghast's Claw (+5, 2d6 + 3 Slashing) forces a DC 10 Constitution
// save on a turn and on an Opportunity Attack. Mira's save is +2.
func TestIntegrationGhastClawParalyzes(t *testing.T) {
	e := newCircleEnv(t, "Ghast claw")
	foe := e.placeStenchGhast("Ghast", 5, "")
	e.dice.queue = []int{18, 1, 20}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, foe))
	hp := e.playerHP()
	// d20 15 + 5 hits, the d6 show 4 and 3 for 10, and the save shows 4 + 2.
	result, hits := e.endWith(15, 4, 3, 4)
	if len(hits) != 1 || hits[0].Weapon != "Claw" || hits[0].Damage != 10 || e.playerHP() != hp-10 {
		t.Fatalf("claw: %+v", hits)
	}
	rider := hits[0].SaveRider
	if rider == nil || rider.Outcome != "failure" || rider.DC != 10 || rider.Roll == nil || rider.Roll.Total != 6 || !strings.Contains(result.Narrative, "has the paralyzed condition until the end of its next turn") {
		t.Fatalf("rider: %+v; %s", rider, result.Narrative)
	}
	enc := e.encounter()
	if !enc.Active().Player || !e.mira2().Conditions.Has(srd521.ConditionParalyzed) || len(enc.Timed) != 1 || enc.Timed[0].EndsOn != e.mira || enc.Timed[0].Source != srd521.GhastSource {
		t.Fatalf("paralyzed: %+v", enc.Timed)
	}
	// Mira's turn ends and takes the condition with it; the Ghast misses.
	if _, hits = e.endWith(2); len(hits) != 1 || hits[0].Weapon != "Claw" || hits[0].Outcome != "miss" || e.mira2().Conditions.Has(srd521.ConditionParalyzed) || len(e.encounter().Timed) != 0 {
		t.Fatalf("after: %+v", hits)
	}
	// An Opportunity Attack is the Claw too. A save during Mira's own turn
	// lasts through the end of her next one.
	e.dice.queue = []int{18, 6, 6, 3}
	move := e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterRetreat}))
	e.dice.queue = nil
	hits = payloadOf(t, move).NPC
	if len(hits) != 1 || hits[0].Weapon != "Claw" || hits[0].SaveRider == nil || hits[0].SaveRider.Outcome != "failure" || !slices.Contains(hits[0].SourceIDs, combat.OpportunitySource) {
		t.Fatalf("opportunity: %+v; %s", hits, move.Narrative)
	}
	// So the Ghast, finding her still Paralyzed, bites with Advantage.
	if _, hits = e.endWith(2, 2); len(hits) != 1 || hits[0].Weapon != "Bite" || !e.mira2().Conditions.Has(srd521.ConditionParalyzed) {
		t.Fatalf("bite: %+v", hits)
	}
	if _, hits = e.endWith(2); len(hits) != 1 || hits[0].Weapon != "Claw" || e.mira2().Conditions.Has(srd521.ConditionParalyzed) {
		t.Fatalf("after the bite: %+v", hits)
	}
}

// #1698: a roster Ghoul beside the party's enemies claws a creature that is
// not Undead, which saves with its own Constitution and loses its turn. The
// Imp is immune to Poison, which is not immunity to the Paralyzed condition.
func TestIntegrationAlliedGhoulClawParalyzesAnotherCreature(t *testing.T) {
	for name, slug := range map[string]string{"Cultist": srd521.FoeCultistFanatic, "Imp": srd521.FoeImp} {
		t.Run(name, func(t *testing.T) { testAlliedGhoulClaw(t, name, slug) })
	}
}

func testAlliedGhoulClaw(t *testing.T, name, slug string) {
	e := newCircleEnv(t, "Allied Ghoul claws "+name)
	target := e.creature(name, 21, 30, "none")
	ghoul := e.creature("Allied Ghoul", 22, 30, "none")
	bind := func(id uuid.UUID, slug string, ally bool, other uuid.UUID) {
		var facts map[string]any
		e.must(json.Unmarshal([]byte(rosterRuling(t, e.mira, slug, 30)), &facts))
		facts["encounter_group"], facts["within_5_feet"] = "allied-claw", []uuid.UUID{other}
		if ally {
			facts["side"] = "ally"
		}
		e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, id, e.encode(facts))
	}
	bind(target, slug, false, ghoul)
	bind(ghoul, srd521.FoeGhoul, true, target)
	e.dice.queue = []int{18, 1, 15}
	e.confirm(e.request(game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}, target))
	if !e.encounter().Active().Player {
		t.Fatal("a foe went first")
	}
	// The Claw hits for 1d4 + 2 and the target's save shows 2.
	result, hits := e.endWith(18, 3, 2)
	if len(hits) != 1 || hits[0].Weapon != "Claw" || hits[0].TargetID != target.String() || hits[0].SaveRider == nil || hits[0].SaveRider.Outcome != "failure" {
		t.Fatalf("claw: %+v; %s", hits, result.Narrative)
	}
	// Paralyzed, it did nothing, and the condition ended with its turn.
	if !strings.Contains(result.Narrative, name+" has the paralyzed condition") || strings.Contains(result.Narrative, "casts Hold Person") || strings.Contains(result.Narrative, "Sting:") || e.actorOf(target).Conditions.Has(srd521.ConditionParalyzed) || !e.encounter().Active().Player {
		t.Fatalf("its turn: %+v; %s", e.actorOf(target).Conditions, result.Narrative)
	}
}

// #1704, #1705: a Wight beside Mira attacks once with its Sword and replaces
// the other attack with Life Drain, which lowers her Hit Point maximum by the
// damage she takes.
func TestIntegrationWightSwordAndLifeDrain(t *testing.T) {
	e := newCircleEnv(t, "Wight drain")
	e.startRoster("Wight", srd521.FoeWight, 82, 5)
	end := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn}
	before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
	p := e.prepare(end)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "attack and then Life Drain") || campaignSnapshot(t, e.campaign) != before || e.dice.calls != calls {
		t.Fatalf("preview %+v", p)
	}
	hp, maxHP := e.playerHP(), e.maxHP()

	// A failed write keeps nothing: no damage, no lower maximum.
	req := e.request(end)
	faces := []int{15, 3, 4, 4, 6}
	for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		e.dice.queue = slices.Clone(faces)
		_, err := e.engine().ConfirmAction(t.Context(), e.campaign, req)
		restore()
		if err == nil || campaignSnapshot(t, e.campaign) != before {
			t.Fatalf("rollback %v: %v", stage, err)
		}
	}

	// Sword +4: d20 15 hits, 1d8 + 2 Slashing (5) and 1d8 Necrotic (4). Life
	// Drain: the save shows 4 + 2 = 6 against DC 13, and 1d8 + 2 shows 6.
	e.dice.queue = slices.Clone(faces)
	result := e.confirmTwice(req)
	e.dice.queue = nil
	hits, drains := payloadOf(t, result).NPC, lifeDrainsOf(t, result)
	if len(hits) != 1 || hits[0].Weapon != "Necrotic Sword" || hits[0].Damage != 9 || len(drains) != 1 {
		t.Fatalf("sword %+v drains %+v", hits, drains)
	}
	d := drains[0]
	if d.Outcome != "failure" || d.Save.DC != 13 || d.Save.Total != 6 || d.Damage != 8 || d.Reduction != 8 || d.MaxHPBefore != maxHP || d.MaxHPAfter != maxHP-8 {
		t.Fatalf("drain %+v", d)
	}
	if e.playerHP() != hp-17 || e.maxHP() != maxHP-8 || !strings.Contains(result.Narrative, "uses Life Drain") {
		t.Fatalf("hp %d max %d: %s", e.playerHP(), e.maxHP(), result.Narrative)
	}

	// A new action against the old revision is refused and rolls nothing.
	stale := req
	stale.ActionID = uuid.New()
	before, calls = campaignSnapshot(t, e.campaign), e.dice.calls
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) || e.dice.calls != calls || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("stale: %v", err)
	}

	// A miss with the Sword and a successful save: no damage, no reduction.
	hp, maxHP = e.playerHP(), e.maxHP()
	result, hits = e.endWith(2, 11)
	drains = lifeDrainsOf(t, result)
	if len(hits) != 1 || hits[0].Outcome != "miss" || len(drains) != 1 || drains[0].Outcome != "success" || drains[0].Damage != 0 || drains[0].Reduction != 0 || e.playerHP() != hp || e.maxHP() != maxHP {
		t.Fatalf("success: %+v %+v hp %d max %d", hits, drains, e.playerHP(), e.maxHP())
	}

	// An Opportunity Attack is one Sword attack, never Life Drain.
	e.dice.queue = []int{15, 3, 4}
	move := e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterRetreat}))
	e.dice.queue = nil
	if hits := payloadOf(t, move).NPC; len(hits) != 1 || hits[0].Weapon != "Necrotic Sword" || e.maxHP() != maxHP {
		t.Fatalf("opportunity: %+v; %s", hits, move.Narrative)
	}
}

// #1705: Necrotic Resistance halves Life Drain, and the maximum falls by what
// was taken, not by what was rolled.
func TestIntegrationWightLifeDrainAgainstResistance(t *testing.T) {
	e := newCircleEnv(t, "Wight drain resisted")
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_resistances}','[{"id":"n","damage_type":"necrotic","name":"Ward","origin":"o","ends":"e"}]') WHERE id=$1`, e.mira)
	e.startRoster("Wight", srd521.FoeWight, 82, 5)
	hp, maxHP := e.playerHP(), e.maxHP()
	// The Sword misses; the save fails and the d8 shows 8: 10, halved to 5.
	result, _ := e.endWith(2, 4, 8)
	drains := lifeDrainsOf(t, result)
	if len(drains) != 1 || drains[0].Rolled != 10 || drains[0].Damage != 5 || drains[0].Reduction != 5 || drains[0].Resistance == nil || e.playerHP() != hp-5 || e.maxHP() != maxHP-5 {
		t.Fatalf("resisted: %+v hp %d max %d", drains, e.playerHP(), e.maxHP())
	}
}

// lowerMaximum leaves Mira with hp of a maximum already lowered to max.
func (e *circleEnv) lowerMaximum(hp, max int) {
	e.t.Helper()
	amount := e.maxHP() - max
	e.exec(`UPDATE player_characters SET hp=$2,max_hp=$3,stats=jsonb_set(stats,ARRAY[$4::text],$5::jsonb) WHERE id=$1`, e.mira, hp, max, srd521.HPMaxReductionsKey,
		e.encode([]srd521.HPMaxReduction{{ID: uuid.NewString(), Source: srd521.WightSource, Amount: amount}}))
}

// #2071: a failed Life Drain that takes the Hit Point maximum to 0 kills in the
// same confirmation, without the 0 Hit Point flow. A maximum of 1 or more
// never does.
func TestIntegrationWightLifeDrainTakesMaximumToZero(t *testing.T) {
	for _, tc := range []struct {
		name              string
		hp, max, die      int
		resist            bool
		wantHP, wantMax   int
		wantDead, wantOut bool
	}{
		{name: "maximum reaches 0", hp: 7, max: 7, die: 5, wantDead: true},
		{name: "maximum stays 1", hp: 8, max: 8, die: 5, wantHP: 1, wantMax: 1},
		{name: "ordinary drop to 0 HP", hp: 3, max: 20, die: 5, wantMax: 13, wantOut: true},
		{name: "halved by Resistance", hp: 5, max: 5, die: 8, resist: true, wantDead: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newCircleEnv(t, "Wight "+tc.name)
			e.startRoster("Wight", srd521.FoeWight, 82, 5)
			e.lowerMaximum(tc.hp, tc.max)
			if tc.resist {
				e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_resistances}','[{"id":"n","damage_type":"necrotic","name":"Ward","origin":"o","ends":"e"}]') WHERE id=$1`, e.mira)
			}
			// The Sword misses and the save shows 4 + 2 = 6 against DC 13.
			faces := []int{2, 4, tc.die}
			req := e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn})
			before := campaignSnapshot(t, e.campaign)
			if tc.wantDead {
				for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
					restore := rejectWrite(t, stage[0], stage[1])
					e.dice.queue = slices.Clone(faces)
					_, err := e.engine().ConfirmAction(t.Context(), e.campaign, req)
					restore()
					if err == nil || campaignSnapshot(t, e.campaign) != before {
						t.Fatalf("rollback %v: %v", stage, err)
					}
				}
			}
			e.dice.queue = slices.Clone(faces)
			result := e.confirmTwice(req)
			e.dice.queue = nil
			drains := lifeDrainsOf(t, result)
			if len(drains) != 1 || drains[0].Outcome != "failure" || drains[0].Reduction != drains[0].Damage || drains[0].MaxHPAfter != tc.wantMax || e.playerHP() != tc.wantHP || e.maxHP() != tc.wantMax {
				t.Fatalf("drain %+v hp %d max %d: %s", drains, e.playerHP(), e.maxHP(), result.Narrative)
			}
			state := e.scalar(`SELECT concat_ws(' ',stats#>>'{srd521_death_saves,dead}',stats#>>'{srd521_death_saves,failures}',stats#>>'{srd521_death,cause}',stats#>>'{srd521_conditions,unconscious}') FROM player_characters WHERE id=$1`, e.mira)
			switch {
			case tc.wantDead:
				if !drains[0].Rises || !strings.Contains(result.Narrative, "will rise as a Zombie in 24 hours") {
					t.Fatalf("slain by Life Drain: %+v", drains[0])
				}
				zero := drains[0].ZeroHP
				if state != "true "+srd521.DeathByHPMaximum || zero == nil || zero.Event != srd521.ZeroHPMaximum || zero.Condition != nil || zero.After != (srd521.DeathSaves{Dead: true}) || e.encounter().Status != "completed" {
					t.Fatalf("dead: %q %+v", state, zero)
				}
				// The dead character starts no rest, so nothing restores it.
				for _, kind := range []string{srd521.ShortRest, srd521.LongRest} {
					if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: kind}); p.Available {
						t.Fatalf("%s: %+v", kind, p)
					}
				}
			case tc.wantOut:
				if zero := drains[0].ZeroHP; zero == nil || zero.Event != srd521.ZeroHPDropped || !e.mira2().Conditions.Unconscious {
					t.Fatalf("ordinary 0 HP: %+v", zero)
				}
			default:
				if drains[0].ZeroHP != nil || strings.HasPrefix(state, "true") {
					t.Fatalf("alive: %q %+v", state, drains[0].ZeroHP)
				}
			}
		})
	}
}

// #1704: while only Aid would hold the maximum above 0 after Life Drain's
// largest result, the Wight attacks twice with its Sword instead.
func TestIntegrationWightSparesATinyMaximum(t *testing.T) {
	e := newCircleEnv(t, "Wight two swords")
	e.startRoster("Wight", srd521.FoeWight, 82, 5)
	e.exec(`UPDATE player_characters SET hp=hp+5,max_hp=max_hp+5,stats=jsonb_set(stats,ARRAY[$2::text],$3::jsonb) WHERE id=$1`, e.mira, srd521.AidKey,
		e.encode(srd521.AidEffect{CastID: uuid.NewString(), CasterID: e.mira.String(), Bonus: 5, ExpiresAt: 28800}))
	e.lowerMaximum(15, 15)
	// Two Sword attacks that miss, and no saving throw.
	result, hits := e.endWith(2, 2)
	if len(hits) != 2 || hits[0].Weapon != "Necrotic Sword" || hits[1].Weapon != "Necrotic Sword" || len(lifeDrainsOf(t, result)) != 0 {
		t.Fatalf("two swords: %+v", hits)
	}
}

// #1703, #1704: beyond 5 feet the Wight shoots twice. In sunlight its attack
// rolls and Initiative have Disadvantage, and its Life Drain save does not
// change.
func TestIntegrationWightBowAndSunlight(t *testing.T) {
	e := newCircleEnv(t, "Wight bow")
	e.startRoster("Wight", srd521.FoeWight, 82, 30)
	hp := e.playerHP()
	result, hits := e.endWith(15, 3, 4, 2)
	if len(hits) != 2 || hits[0].Weapon != "Necrotic Bow" || hits[0].Damage != 9 || hits[1].Outcome != "miss" || e.playerHP() != hp-9 || len(lifeDrainsOf(t, result)) != 0 {
		t.Fatalf("bow: %+v", hits)
	}

	e = newCircleEnv(t, "Wight in sunlight")
	// Mira rolls 9 and the Wight 18, then 1: the lower makes its Initiative 5.
	wight := e.startSunlit("Wight", srd521.FoeWight, 82, 5, 9, 18, 1)
	if enc := e.encounter(); !enc.Active().Player || e.actorOf(wight).InitiativeDie != 1 {
		t.Fatalf("initiative: %+v", enc.Actors)
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn}); !strings.Contains(strings.Join(p.Options, " "), "in sunlight") {
		t.Fatalf("preview %+v", p)
	}
	// The Wight's own saving throws don't change: Sacred Flame's three damage
	// dice and one d20.
	calls := e.dice.calls
	if e.cast("sacred-flame", 0, wight); e.dice.calls-calls != 4 {
		t.Fatalf("a sunlit Wight's save rolled %d dice", e.dice.calls-calls)
	}
	hp = e.playerHP()
	// The Sword keeps the 2 of 15 and 2 and misses; the save of 11 succeeds.
	result, hits = e.endWith(15, 2, 11)
	if len(hits) != 1 || hits[0].Outcome != "miss" || !strings.Contains(e.encode(hits[0]), srd521.SunlightSensitivityDisadvantage) || e.playerHP() != hp {
		t.Fatalf("sunlit sword: %s", e.encode(hits))
	}
	if drains := lifeDrainsOf(t, result); len(drains) != 1 || len(drains[0].Save.Dice) != 1 || drains[0].Outcome != "success" {
		t.Fatalf("drain %+v", drains)
	}
}

// #934: the Bright Light of a live Daylight is sunlight to a creature that sunlight
// weakens; its Dim Light is not.
func TestIntegrationDaylightWeakensAWight(t *testing.T) {
	e := newCircleEnv(t, "Daylight and a Wight")
	e.entitle(srd521.DaylightSpell)
	shines := func(bright, dim []uuid.UUID) {
		if dim == nil {
			dim = []uuid.UUID{}
		}
		e.rule("srd521_daylight_ruling", map[string]any{"profile": "daylight-v1", "location_id": e.location, "hidden": false, "distance_feet": 30, "clear_path": true, "bright_ids": bright, "dim_ids": dim})
	}
	inSun := func() bool {
		p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn})
		return strings.Contains(strings.Join(p.Options, " "), "in sunlight")
	}
	wight := e.startRoster("Wight", srd521.FoeWight, 82, 5)
	if inSun() {
		t.Fatal("sunlight before the spell")
	}
	shines([]uuid.UUID{e.mira, wight}, nil)
	e.cast(srd521.DaylightSpell, 3, e.mira)
	if !inSun() {
		t.Fatal("no sunlight in Daylight")
	}
	hp := e.playerHP()
	if _, hits := e.endWith(15, 2, 11); len(hits) != 1 || hits[0].Outcome != "miss" || !strings.Contains(e.encode(hits[0]), srd521.SunlightSensitivityDisadvantage) || e.playerHP() != hp {
		t.Fatalf("sword in Daylight: %s", e.encode(hits))
	}
	shines([]uuid.UUID{e.mira}, []uuid.UUID{wight})
	if inSun() {
		t.Fatal("Dim Light is no sunlight")
	}
}
