//go:build integration

package handlers_test

import (
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// curseIDs lists the character's curse IDs, oldest first.
func (e *circleEnv) curseIDs(actor uuid.UUID) []string {
	e.t.Helper()
	stored, err := srd521.DecodeCurses([]byte(e.scalar(`SELECT stats::text FROM player_characters WHERE id=$1`, actor)))
	e.must(err)
	ids := []string{}
	for _, c := range stored {
		ids = append(ids, c.ID)
	}
	return ids
}

// fist checks one Rotting Fist receipt.
func fist(t *testing.T, r srd521.AttackReceipt, outcome string, damage int, condition string) {
	t.Helper()
	if r.Weapon != "Rotting Fist" || r.Outcome != outcome || r.Damage != damage || r.Condition != condition {
		t.Fatalf("want %s for %d %q: %+v", outcome, damage, condition, r)
	}
}

// #1708: from 25 feet the Mummy walks 20 feet and uses its whole Multiattack:
// two Rotting Fists and Dreadful Glare. A d10 of 10 and three 6s are 31 damage,
// and a hit curses the character once.
func TestIntegrationMummyMultiattack(t *testing.T) {
	e := newCircleEnv(t, "Mummy Multiattack")
	e.entitle("remove-curse")
	mummy := e.placeMummy("Mummy", "medium", 25)
	start := strings.Join(e.prepare(game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}).Options, " ")
	for _, want := range []string{"medium Mummy AC 11", "beyond its 5-foot range; it moves closer on its turn", "two Rotting Fist attacks and Dreadful Glare", "Remove Curse and Greater Restoration end"} {
		if !strings.Contains(start, want) {
			t.Fatalf("start preview misses %q: %s", want, start)
		}
	}
	e.startMummy(mummy)

	end := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn}
	before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
	p := e.prepare(end)
	text := strings.Join(p.Options, " ")
	for _, want := range []string{"moves 20 feet", "two Rotting Fist attacks, then Dreadful Glare", "+5, reach 5 ft", "DC 11 Wisdom", "turns to dust", "falls by 3d6 every 24 hours"} {
		if !p.Available || !strings.Contains(text, want) {
			t.Fatalf("preview misses %q: %+v", want, p)
		}
	}
	if campaignSnapshot(t, e.campaign) != before || e.dice.calls != calls {
		t.Fatal("the preview rolled or wrote")
	}

	// 11 + 5 hits Armor Class 11, 2 + 5 misses, and the Glare's 3 + 7 fails.
	faces := []int{11, 10, 6, 6, 6, 2, 3}
	req := e.request(end)
	for _, stage := range [][2]string{{"player_characters", "UPDATE"}, {"session_logs", "INSERT"}, {"turn_attempts", "INSERT"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		e.dice.queue = slices.Clone(faces)
		_, err := e.engine().ConfirmAction(t.Context(), e.campaign, req)
		restore()
		if err == nil || campaignSnapshot(t, e.campaign) != before {
			t.Fatalf("rollback %v: %v", stage, err)
		}
	}
	// Two confirmations of the same preview at once: one commits.
	other := req
	other.ActionID = uuid.New()
	reqs := []engine.PreparedAction{req, other}
	results, failed := make([]*engine.TurnResult, 2), make([]error, 2)
	var wg sync.WaitGroup
	for i, r := range reqs {
		en, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(&fallFaces{faces: slices.Clone(faces)}))
		e.must(err)
		wg.Add(1)
		go func() { defer wg.Done(); results[i], failed[i] = en.ConfirmAction(t.Context(), e.campaign, r) }()
	}
	wg.Wait()
	won := slices.Index(failed, nil)
	if won < 0 || !errors.Is(failed[1-won], engine.ErrActionRefresh) && !errors.Is(failed[1-won], engine.ErrTurnInProgress) {
		t.Fatalf("concurrent confirmations: %v", failed)
	}
	turn := results[won]
	hits, glares := payloadOf(t, turn).NPC, glareOf(t, turn).Saves
	if len(hits) != 2 || len(glares) != 1 || glares[0].Outcome != "frightened" {
		t.Fatalf("Multiattack: %+v %+v", hits, glares)
	}
	fist(t, hits[0], "hit", 31, srd521.RottingFistCursed)
	fist(t, hits[1], "miss", 0, "")
	if hits[0].Total != 16 || len(hits[0].FoeExtra) != 1 || hits[0].FoeExtra[0].Damage != 18 || e.vitals(e.mira) != "49/80" || e.encounter().DistanceTo(mummy) != 5 ||
		!strings.Contains(turn.Narrative, "is cursed by Rotting Fist") || !strings.Contains(turn.Narrative, "Dreadful Glare: Wisdom saving throw 10") {
		t.Fatalf("hit: %+v %s %s", hits[0], e.vitals(e.mira), turn.Narrative)
	}
	first := e.curseIDs(e.mira)
	if len(first) != 1 || !slices.Equal(e.curses(e.mira), []string{"Rotting Fist"}) || len(e.curseIDs(e.bram)) != 0 {
		t.Fatalf("curse: %v", e.curses(e.mira))
	}
	calls = e.dice.calls
	if !jsonEqual(t, e.confirm(reqs[won]), turn) || e.dice.calls != calls || !slices.Equal(e.curseIDs(e.mira), first) {
		t.Fatal("the replay changed something")
	}
	stale := req
	stale.ActionID = uuid.New()
	if _, err := e.engine().ConfirmAction(t.Context(), e.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale: %v", err)
	}

	// A second curse from the same source adds nothing. A successful Glare save
	// makes the character immune, and then both Fists are still used.
	next, hits := e.endWith(11, 1, 1, 1, 1, 2, 11)
	fist(t, hits[0], "hit", 7, srd521.RottingFistHeld)
	if len(hits) != 2 || !slices.Equal(e.curseIDs(e.mira), first) || glareOf(t, next).Saves[0].Outcome != "immune-to-this-mummy" {
		t.Fatalf("second curse: %+v %v", hits, e.curseIDs(e.mira))
	}
	// Remove Curse ends it, and two misses place no other.
	if cast := e.cast("remove-curse", 3, e.mira); !strings.Contains(cast.Results[0].Outcome, "Rotting Fist") || len(e.curseIDs(e.mira)) != 0 {
		t.Fatalf("Remove Curse: %+v", cast)
	}
	next, hits = e.endWith(2, 2)
	if len(hits) != 2 || len(glareOf(t, next).Saves) != 0 || !strings.Contains(next.Narrative, "still immune") || len(e.curseIDs(e.mira)) != 0 {
		t.Fatalf("two misses: %+v %v", hits, e.curseIDs(e.mira))
	}
}

// #1708: beyond its reach the Mummy's Action is Dreadful Glare alone. A Mummy
// under Slow makes one attack, which is no Multiattack and has no Glare. A
// character it can't see meets both Fists and no Glare.
func TestIntegrationMummyWithoutItsWholeMultiattack(t *testing.T) {
	e := newCircleEnv(t, "Mummy partial turns")
	e.entitle("slow", "invisibility")
	mummy := e.placeMummy("Mummy", "medium", 60)
	e.startMummy(mummy)
	turn, hits := e.endWith(20)
	if len(hits) != 0 || len(glareOf(t, turn).Saves) != 1 || e.encounter().DistanceTo(mummy) != 40 {
		t.Fatalf("at a distance: %+v %s", hits, turn.Narrative)
	}

	e = newCircleEnv(t, "Mummy under Slow")
	e.entitle("slow", "invisibility")
	mummy = e.placeMummy("Mummy", "medium", 5)
	e.startMummy(mummy)
	e.area("slow", areaOptions{distance: 5, size: 40, creatures: []uuid.UUID{mummy}})
	e.dice.queue = []int{1}
	e.cast("slow", 3, mummy)
	if !e.encounter().Slowed(mummy) {
		t.Fatal("the Mummy is not slowed")
	}
	// The Fist misses, then the Mummy repeats the save against Slow.
	turn, hits = e.endWith(2, 20)
	if len(hits) != 1 || len(glareOf(t, turn).Saves) != 0 || strings.Contains(turn.Narrative, "Dreadful Glare") {
		t.Fatalf("slowed: %+v %s", hits, turn.Narrative)
	}
	e.cast("invisibility", 2, e.mira)
	// Two d20s for each Fist at Disadvantage.
	turn, hits = e.endWith(2, 2, 2, 2)
	if len(hits) != 2 || len(glareOf(t, turn).Saves) != 0 || !strings.Contains(turn.Narrative, "needs one visible creature") {
		t.Fatalf("unseen: %+v %s", hits, turn.Narrative)
	}
}

// #1708: a character Rotting Fist reduces to 0 Hit Points dies and is dust. The
// rest of the Multiattack isn't rolled, nobody is left to curse, and Revivify
// has nothing to touch.
func TestIntegrationMummyFistTurnsToDust(t *testing.T) {
	e := newCircleEnv(t, "Rotting Fist dust")
	e.exec(`UPDATE player_characters SET hp=31 WHERE id=$1`, e.mira)
	mummy := e.placeMummy("Mummy", "medium", 5)
	e.startMummy(mummy)
	turn, hits := e.endWith(11, 10, 6, 6, 6)
	if len(hits) != 1 || len(glareOf(t, turn).Saves) != 0 || hits[0].ZeroHP == nil || hits[0].ZeroHP.Event != srd521.ZeroHPDust || !hits[0].ZeroHP.After.Dead || hits[0].ZeroHP.Condition != nil {
		t.Fatalf("dust: %+v", hits)
	}
	fist(t, hits[0], "hit", 31, "")
	if e.encounter() != nil && e.encounter().Status == "active" || !strings.Contains(turn.Narrative, "dies and turns to dust") || len(e.curseIDs(e.mira)) != 0 {
		t.Fatalf("after: %s", turn.Narrative)
	}
	if got := e.scalar(`SELECT concat_ws(' ',hp,stats#>>'{srd521_death_saves,dead}',stats#>>'{srd521_death,cause}') FROM player_characters WHERE id=$1`, e.mira); got != "0 true dust" {
		t.Fatalf("death: %q", got)
	}
	if srd521.Revivable([]byte(e.scalar(`SELECT stats::text FROM player_characters WHERE id=$1`, e.mira)), 28800) {
		t.Fatal("dust was revivable")
	}
}

// #1708: Death Ward leaves 1 Hit Point instead, so the living character is
// cursed, and the second Fist kills it.
func TestIntegrationMummyFistAgainstDeathWard(t *testing.T) {
	e := newCircleEnv(t, "Rotting Fist ward")
	e.exec(`UPDATE player_characters SET hp=31,stats=jsonb_set(stats,ARRAY[$2::text],$3::jsonb) WHERE id=$1`, e.mira, srd521.DeathWardKey,
		e.encode(srd521.DeathWardEffect{CastID: uuid.NewString(), CasterID: e.mira.String(), StartedAt: 28800, ExpiresAt: 28800 + srd521.DeathWardDurationSecond}))
	e.startMummy(e.placeMummy("Mummy", "medium", 5))
	_, hits := e.endWith(11, 10, 6, 6, 6, 11, 1, 1, 1, 1)
	if len(hits) != 2 || hits[0].ZeroHP == nil || hits[0].ZeroHP.Event != srd521.ZeroHPDeathWard || hits[1].ZeroHP == nil || hits[1].ZeroHP.Event != srd521.ZeroHPDust {
		t.Fatalf("ward: %+v", hits)
	}
	fist(t, hits[0], "hit", 31, srd521.RottingFistCursed)
	fist(t, hits[1], "hit", 7, "")
}

// #1708: an Opportunity Attack is one Fist, with its curse and without the
// Glare.
func TestIntegrationMummyOpportunityAttack(t *testing.T) {
	e := newCircleEnv(t, "Mummy opportunity")
	e.startMummy(e.placeMummy("Mummy", "small", 5))
	e.dice.queue = []int{11, 1, 1, 1, 1}
	move := e.confirmTwice(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterRetreat}))
	hits := payloadOf(t, move).NPC
	if len(hits) != 1 || len(glareOf(t, move).Saves) != 0 || len(e.curseIDs(e.mira)) != 1 || e.vitals(e.mira) != "73/80" {
		t.Fatalf("opportunity: %+v %s", hits, move.Narrative)
	}
	fist(t, hits[0], "hit", 7, srd521.RottingFistCursed)
}

// #1708: a Reaction to the first Fist holds the Multiattack. Afterwards the
// second Fist and one Glare follow.
func TestIntegrationMummyMultiattackResumesAfterAReaction(t *testing.T) {
	e := newWarlockEnv(t, "Mummy and Hellish Rebuke", warlockOptions{level: 5, charisma: 16}, "hellish-rebuke")
	mummy := e.placeMummy("Mummy", "medium", 5)
	e.startMummy(mummy)
	turn, hits := e.endWith(11, 1, 1, 1, 1)
	if len(hits) != 1 || len(glareOf(t, turn).Saves) != 0 || !e.encounter().DamagedPending() || len(e.curseIDs(e.mira)) != 1 {
		t.Fatalf("window: %+v %+v", hits, e.encounter().Reaction)
	}
	e.dice.queue = []int{2, 20}
	calls := e.dice.calls
	rest := e.confirmTwice(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDecline}))
	hits = payloadOf(t, rest).NPC
	if len(hits) != 1 || hits[0].Outcome != "miss" || len(glareOf(t, rest).Saves) != 1 || e.dice.calls != calls+2 || !e.encounter().Active().Player {
		t.Fatalf("rest of the Multiattack: %+v %s", hits, rest.Narrative)
	}
}

// #1708: dust is death outright, so Relentless Rage has nothing to answer.
func TestIntegrationMummyFistAgainstRelentlessRage(t *testing.T) {
	f := newFeatureTable(t, "barbarian18")
	ruling := strings.TrimSuffix(rosterRuling(t, f.actor, srd521.FoeMummy, 5), "}}") + `,"size":"medium"}}`
	f.exec(`UPDATE npcs SET hp=58,properties=properties||jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, f.target, ruling)
	f.act(combat.EncounterStart, "", f.target, 18, 18, 1)
	f.act(combat.EncounterRage, "", uuid.Nil)
	f.exec(`UPDATE player_characters SET hp=2 WHERE id=$1`, f.actor)
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 18, 10, 6, 6, 6)
	if f.hp() != 0 || strings.Contains(result.Narrative, "Relentless Rage") || !strings.Contains(result.Narrative, "dies and turns to dust") {
		t.Fatalf("hp %d: %s", f.hp(), result.Narrative)
	}
}

// #1708: Dreadful Glare is supported only against one character alone, so a
// Mummy among several creatures takes no action rather than part of its
// Multiattack.
func TestIntegrationMummiesTogetherTakeNoAction(t *testing.T) {
	e := newCircleEnv(t, "Two Mummies")
	ids := []uuid.UUID{e.placeMummy("Mummy A", "medium", 5), e.placeMummy("Mummy B", "medium", 5)}
	for i, id := range ids {
		e.exec(`UPDATE npcs SET properties=jsonb_set(jsonb_set(properties,'{srd521_target,encounter_group}','"tomb"'),'{srd521_target,within_5_feet}',$2::jsonb) WHERE id=$1`, id, e.encode([]uuid.UUID{ids[1-i]}))
	}
	e.dice.queue = []int{18, 1, 1}
	e.confirm(e.request(game.ActionIntent{Kind: combat.EncounterStart, ActorID: e.mira}, ids[0]))
	if !e.encounter().Multi() || !e.encounter().Active().Player {
		t.Fatalf("group: %+v", e.encounter().Actors)
	}
	end := game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterEndTurn}
	if text := strings.Join(e.prepare(end).Options, " "); !strings.Contains(text, "The Mummy takes no action") {
		t.Fatalf("preview: %s", text)
	}
	turn, hits := e.endWith()
	if len(hits) != 0 || len(glareOf(t, turn).Saves) != 0 || !strings.Contains(turn.Narrative, "The Mummy takes no action") || e.vitals(e.mira) != "80/80" {
		t.Fatalf("turn: %+v %s", hits, turn.Narrative)
	}
}
