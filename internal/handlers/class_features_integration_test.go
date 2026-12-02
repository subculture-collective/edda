//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// featureTable is the spatial campaign with its Fighter replaced by one
// isolated class feature fixture. Its dice are queued 1-based faces.
type featureTable struct {
	*spatialFixture
	faces *fallFaces
}

func newFeatureTable(t *testing.T, fixture string) *featureTable {
	t.Helper()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	stats, err := os.ReadFile("../rules/srd521/testdata/" + fixture + "_features.json")
	f.must(err)
	vitals := map[string]struct{ level, hp, xp int }{"barbarian2": {2, 23, 300}, "barbarian7": {7, 68, 23000}, "monk7": {7, 52, 23000}, "barbarian18": {18, 185, 265000}}[fixture]
	f.exec(`UPDATE player_characters SET stats=$2::jsonb||'{"custom":{"keep":7}}'::jsonb,hp=$3,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, string(stats), vitals.hp, vitals.level, vitals.xp)
	return f
}

func (f *featureTable) exec(sql string, args ...any) {
	f.t.Helper()
	_, err := testPool.Exec(context.Background(), sql, args...)
	f.must(err)
}

func (f *featureTable) number(sql string, args ...any) int {
	f.t.Helper()
	var n int
	f.must(testPool.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

func (f *featureTable) hp() int {
	return f.number(`SELECT hp FROM player_characters WHERE id=$1`, f.actor)
}

func (f *featureTable) conditions(value string) {
	f.t.Helper()
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, f.actor, value)
}

func (f *featureTable) declare(effect string) {
	f.t.Helper()
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_save_damage}',$2::jsonb) WHERE id=$1`, f.actor, effect)
}

func (f *featureTable) declared() bool {
	return f.number(`SELECT (stats ? 'srd521_save_damage')::int FROM player_characters WHERE id=$1`, f.actor) == 1
}

func (f *featureTable) previewIntent(intent game.ActionIntent) *game.ActionPreview {
	f.t.Helper()
	ctx := context.Background()
	c, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	intent.ActorID = f.actor
	a, err := game.PrepareStoredAction(ctx, testPool, c, pc, intent, false)
	f.must(err)
	return a.Preview
}

func (f *featureTable) featureEngine() *engine.Engine {
	f.t.Helper()
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(f.faces))
	f.must(err)
	return e
}

func (f *featureTable) request(p *game.ActionPreview, target uuid.UUID) engine.PreparedAction {
	f.t.Helper()
	if !p.Available {
		f.t.Fatalf("unavailable: %s: %s", p.Intent.Kind, p.Reason)
	}
	return engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: target}
}

// roll confirms request with exactly the queued faces.
func (f *featureTable) roll(request engine.PreparedAction, faces ...int) *engine.TurnResult {
	f.t.Helper()
	f.faces.faces, f.faces.calls = slices.Clone(faces), 0
	result, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, request)
	f.must(err)
	if f.faces.calls != len(faces) {
		f.t.Fatalf("%s rolled %d dice, queued %d: %s", request.Intent.Kind, f.faces.calls, len(faces), result.Narrative)
	}
	return result
}

// rollsBack confirms request with a failure injected after each named write
// and requires that nothing changed.
func (f *featureTable) rollsBack(request engine.PreparedAction, faces []int, stages ...[2]string) {
	f.t.Helper()
	before := campaignSnapshot(f.t, f.campaign)
	for _, stage := range stages {
		f.faces.faces = slices.Clone(faces)
		restore := rejectWrite(f.t, stage[0], stage[1])
		_, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, request)
		restore()
		if err == nil || !strings.Contains(err.Error(), "injected stage failure") {
			f.t.Fatalf("%v: no injected failure: %v", stage, err)
		}
		if campaignSnapshot(f.t, f.campaign) != before {
			f.t.Fatalf("%v: partially committed", stage)
		}
	}
}

// replays returns the saved result for the same action ID without rolling or
// writing, and refuses another payload under that ID.
func (f *featureTable) replays(request engine.PreparedAction, result *engine.TurnResult) {
	f.t.Helper()
	before := campaignSnapshot(f.t, f.campaign)
	f.faces.faces, f.faces.calls = nil, 0
	replayed, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, request)
	f.must(err)
	if f.faces.calls != 0 || replayed.Narrative != result.Narrative || !jsonEqual(f.t, replayed.AppliedToolCalls, result.AppliedToolCalls) || campaignSnapshot(f.t, f.campaign) != before {
		f.t.Fatalf("replay rolled or changed: %+v", replayed)
	}
	changed := request
	changed.ExpectedRevision += "x"
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, changed); !errors.Is(err, engine.ErrActionIDConflict) {
		f.t.Fatalf("conflicting payload: %v", err)
	}
}

func jsonEqual(t *testing.T, a, b any) bool {
	t.Helper()
	decode := func(v any) string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatal(err)
		}
		normalized, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return string(normalized)
	}
	return decode(a) == decode(b)
}

// races confirms two different actions prepared from one revision at once and
// requires that exactly one commits. It returns the winner and its result.
func (f *featureTable) races(first engine.PreparedAction, faces ...int) (engine.PreparedAction, *engine.TurnResult) {
	f.t.Helper()
	second := first
	second.ActionID = uuid.New()
	dice := []*fallFaces{{faces: slices.Clone(faces)}, {faces: slices.Clone(faces)}}
	results := make([]*engine.TurnResult, 2)
	failures := make([]error, 2)
	var wg sync.WaitGroup
	engines := make([]*engine.Engine, 2)
	for i := range engines {
		e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(dice[i]))
		f.must(err)
		engines[i] = e
	}
	requests := []engine.PreparedAction{first, second}
	for i, request := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], failures[i] = engines[i].ConfirmAction(context.Background(), f.campaign, request)
		}()
	}
	wg.Wait()
	winner := -1
	for i, err := range failures {
		switch {
		case err == nil:
			if winner >= 0 {
				f.t.Fatal("both racing confirmations committed")
			}
			winner = i
		case !errors.Is(err, engine.ErrActionRefresh) && !errors.Is(err, engine.ErrTurnInProgress):
			f.t.Fatal(err)
		}
	}
	if winner < 0 {
		f.t.Fatalf("neither racing confirmation committed: %v", failures)
	}
	if n := f.number(`SELECT count(*) FROM turn_attempts WHERE id=ANY($1)`, []uuid.UUID{first.ActionID, second.ActionID}); n != 1 {
		f.t.Fatalf("racing confirmations saved %d attempts", n)
	}
	return requests[winner], results[winner]
}

// characterBody is the character response the web client loads.
func (f *featureTable) characterBody() string {
	f.t.Helper()
	characters := &handlers.CharacterHandlers{Queries: statedb.New(testPool), Pool: testPool, Logger: log.New(io.Discard)}
	router := chi.NewRouter()
	router.Get("/campaigns/{id}/character", characters.GetCharacter)
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/campaigns/"+f.campaign.String()+"/character", nil))
	return recorder.Body.String()
}

func (f *featureTable) sheet() *srd521.CharacterSheet {
	f.t.Helper()
	body := f.characterBody()
	var response api.CharacterResponse
	f.must(json.Unmarshal([]byte(body), &response))
	if response.Sheet == nil {
		f.t.Fatalf("sheet unavailable: %s", body)
	}
	return response.Sheet
}

var actionStages = [][2]string{{"player_characters", "UPDATE"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}, {"campaigns", "UPDATE"}}

func TestIntegrationDangerSenseSavingThrow(t *testing.T) {
	f := newFeatureTable(t, "barbarian2")
	dexterity := game.ActionIntent{Kind: srd521.SavingThrow, Ability: "dexterity"}

	// The preview names the Advantage and rolls and writes nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(dexterity)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Advantage from Danger Sense") || !slices.Contains(p.SourceIDs, "srd-5.2.1:content/barbarian/danger-sense") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for name, intent := range map[string]game.ActionIntent{
		"Strength save":   {Kind: srd521.SavingThrow, Ability: "strength"},
		"Dexterity check": {Kind: srd521.AbilityCheck, Ability: "dexterity"},
	} {
		if p := f.previewIntent(intent); !p.Available || strings.Contains(strings.Join(p.Options, " "), "Danger Sense") {
			t.Fatalf("%s: %+v", name, p)
		}
	}
	// A saving throw is not an action, so it stays open while Incapacitated,
	// without Danger Sense.
	f.conditions(`{"incapacitated":true}`)
	if p := f.previewIntent(dexterity); !p.Available || strings.Contains(strings.Join(p.Options, " "), "Danger Sense") {
		t.Fatalf("incapacitated: %+v", p)
	}
	// A condition applied after the preview makes it stale, with no roll.
	stale := f.request(p, f.actor)
	f.faces.faces, f.faces.calls = []int{4, 17}, 0
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 {
		t.Fatalf("stale: %v calls=%d", err, f.faces.calls)
	}
	f.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, f.actor)

	request := f.request(f.previewIntent(dexterity), f.actor)
	f.rollsBack(request, []int{4, 17}, actionStages[1:]...)
	request, result := f.races(request, 4, 17)
	check := receiptAs[srd521.CheckReceipt](t, result)
	if check.Mode != "advantage" || len(check.Dice) != 2 || check.Total != 19 || !slices.Equal(check.AdvantageFrom, []string{srd521.DangerSenseAdvantage}) || !strings.Contains(result.Narrative, "Advantage from Danger Sense") {
		t.Fatalf("receipt: %+v %s", check, result.Narrative)
	}
	f.replays(request, result)
}

func TestIntegrationFeralInstinctInitiative(t *testing.T) {
	start := game.ActionIntent{Kind: combat.EncounterStart}
	f := newFeatureTable(t, "barbarian7")

	// The Barbarian's Longsword reaches 5 feet; the foe is 15 feet away.
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: f.weapon.String()}); p.Available || len(p.Targets) != 1 || !strings.Contains(p.Targets[0].UnavailableReason, "Out of reach") {
		t.Fatalf("attack: %+v", p)
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(start)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Advantage from Feral Instinct") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// An Incapacitated Barbarian cannot start an encounter.
	f.conditions(`{"incapacitated":true}`)
	if p := f.previewIntent(start); p.Available {
		t.Fatalf("incapacitated start: %+v", p)
	}
	f.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, f.actor)

	// The player's two d20s, then the foe's one.
	faces := []int{3, 18, 2}
	request := f.request(f.previewIntent(start), f.target)
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	encounter, err := game.ReadEncounter(context.Background(), testPool, f.campaign)
	f.must(err)
	player := encounter.Actors[0]
	if !player.Player || player.InitiativeDie != 18 || player.Initiative != 20 || player.InitiativeRoll == nil || player.InitiativeRoll.Mode != "advantage" || len(player.InitiativeRoll.Dice) != 2 || !slices.Equal(player.InitiativeRoll.Advantage, []string{srd521.FeralInstinctAdvantage}) || encounter.Actors[1].InitiativeRoll != nil {
		t.Fatalf("saved initiative: %+v", encounter.Actors)
	}
	if !strings.Contains(result.Narrative, "Advantage (Feral Instinct): d20 3 and 18, kept 18") {
		t.Fatalf("narrative: %s", result.Narrative)
	}
	f.replays(request, result)

	// A level 2 Barbarian rolls one die each and saves no roll record.
	two := newFeatureTable(t, "barbarian2")
	p = two.previewIntent(start)
	if strings.Contains(strings.Join(p.Options, " "), "Feral Instinct") {
		t.Fatalf("level 2 preview: %+v", p)
	}
	result = two.roll(two.request(p, two.target), 18, 2)
	encounter, err = game.ReadEncounter(context.Background(), testPool, two.campaign)
	two.must(err)
	if encounter.Actors[0].InitiativeRoll != nil || strings.Contains(result.Narrative, "Advantage") {
		t.Fatalf("level 2 initiative: %+v %s", encounter.Actors, result.Narrative)
	}
}

func saveEffect(id, ability string, dc int, known bool) string {
	raw, _ := json.Marshal(map[string]any{"id": id, "ability": ability, "dc": dc, "dc_known": known, "on_success": "half", "damage_type": "fire", "dice_count": 2, "die_sides": 6})
	return string(raw)
}

func TestIntegrationEvasionDeclaredSave(t *testing.T) {
	ctx := context.Background()
	f := newFeatureTable(t, "monk7")
	intent := func(id string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: id}
	}
	unavailable := func(p *game.ActionPreview, reason string) {
		t.Helper()
		if p.Available || !strings.Contains(p.Reason, reason) {
			t.Fatalf("want unavailable %q: %+v", reason, p)
		}
	}
	unavailable(f.previewIntent(intent("s1")), "No declared effect")
	f.declare(`{"id":"s1","ability":"dexterity","dc":14,"dc_known":true,"on_success":"half","damage_type":"fire","dice_count":2,"die_sides":6,"damage":3}`)
	unavailable(f.previewIntent(intent("s1")), "requires adjudication")
	if got := f.sheet().SaveDamage; got == nil || got.ID != "s1" || got.Ability != "" || got.DC != nil {
		t.Fatalf("refused declaration projected: %+v", got)
	}
	f.declare(`{"id":"s1","ability":"dexterity","dc":14,"dc_known":true,"on_success":"none","damage_type":"fire","dice_count":2,"die_sides":6}`)
	unavailable(f.previewIntent(intent("s1")), "halves the damage")
	f.declare(`{"id":"s1","ability":"dexterity","on_success":"half","damage_type":"fire","dice_count":2,"die_sides":6}`)
	unavailable(f.previewIntent(intent("s1")), "Clarify")
	f.declare(saveEffect("s1", "luck", 14, true))
	unavailable(f.previewIntent(intent("s1")), "requires adjudication")

	// A DC the player does not know stays out of the sheet and the preview.
	f.declare(saveEffect("s1", "dexterity", 14, false))
	if got := f.sheet().SaveDamage; got == nil || got.DC != nil || got.Ability != "dexterity" || got.DiceCount != 2 {
		t.Fatalf("pending: %+v", got)
	}
	// Nor does the raw stats object beside the sheet carry the declaration.
	if raw := f.characterBody(); strings.Contains(raw, "srd521_save_damage") || strings.Contains(raw, "dc_known") || strings.Contains(raw, `"dc":14`) {
		t.Fatalf("character response discloses the declaration: %s", raw)
	}
	hidden := f.previewIntent(intent("s1"))
	if raw, _ := json.Marshal(hidden); !hidden.Available || !strings.Contains(string(raw), "a DC you don't know") || strings.Contains(string(raw), "DC 14") {
		t.Fatalf("hidden DC preview: %+v", hidden)
	}

	f.declare(saveEffect("s1", "dexterity", 14, true))
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(intent("s1"))
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "DC 14 for half of 2d6 Fire damage") || !strings.Contains(options, "Evasion: a success takes no damage") || p.Modifier == nil || p.Modifier.Value != 6 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	unavailable(f.previewIntent(intent("other")), "No declared effect")
	unavailable(f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "s1", Skill: "acrobatics"}), "no choices")
	// The TUI previews the same declaration without naming it.
	tui, err := f.featureEngine().PreviewSaveDamage(ctx, f.campaign)
	f.must(err)
	if !tui.Available || tui.Intent.EntryID != "s1" || tui.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("TUI preview: %+v", tui)
	}

	// A changed declaration makes an open preview stale without rolling.
	stale := f.request(p, uuid.Nil)
	f.declare(saveEffect("s1", "dexterity", 15, true))
	f.faces.faces, f.faces.calls = []int{6, 5, 7}, 0
	if _, err := f.featureEngine().ConfirmAction(ctx, f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) || f.faces.calls != 0 {
		t.Fatalf("stale: %v calls=%d", err, f.faces.calls)
	}
	f.declare(saveEffect("s1", "dexterity", 14, true))
	request := f.request(f.previewIntent(intent("s1")), uuid.Nil)

	// Client-supplied dice, damage or halving never reach the engine.
	actions := &handlers.ActionHandlers{Engine: f.featureEngine(), Queries: statedb.New(testPool), Logger: log.New(io.Discard)}
	owner := &handlers.CampaignHandlers{Queries: statedb.New(testPool), Logger: log.New(io.Discard)}
	router := chi.NewRouter()
	router.Use(auth.NewNoOpMiddleware(testUserID).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		owner.CampaignRoutes(r).Post("/action/confirm", handlers.AnyRulesWrite, actions.ConfirmAction)
	})
	for _, field := range []string{`"damage":0`, `"halved_amount":5`, `"dice":[1,1]`, `"evasion":true`, `"dc":1`, `"resistances":[]`} {
		body := `{"action_id":"` + uuid.NewString() + `","expected_revision":"forged","intent":{"actor_id":"` + f.actor.String() + `","kind":"save-damage-resolve","entry_id":"s1"},` + field + `}`
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, "/campaigns/"+f.campaign.String()+"/action/confirm", strings.NewReader(body)))
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("forged %s: %d", field, recorder.Code)
		}
	}
	foreign := request
	foreign.ActionID, foreign.Intent.ActorID = uuid.New(), uuid.New()
	if _, err := f.featureEngine().ConfirmAction(ctx, f.campaign, foreign); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("foreign actor: %v", err)
	}
	targeted := request
	targeted.ActionID, targeted.TargetID = uuid.New(), f.target
	if _, err := f.featureEngine().ConfirmAction(ctx, f.campaign, targeted); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("targeted: %v", err)
	}

	// A bad die, every write and the history entry each roll back whole.
	whole := campaignSnapshot(t, f.campaign)
	f.faces.faces = []int{6, 5}
	if _, err := f.featureEngine().ConfirmAction(ctx, f.campaign, request); err == nil || campaignSnapshot(t, f.campaign) != whole {
		t.Fatalf("missing d20 committed: %v", err)
	}
	f.rollsBack(request, []int{6, 5, 7}, actionStages...)
	restore := rejectHistory(t, "saving throw against 2d6 Fire")
	f.faces.faces = []int{6, 5, 7}
	_, failure := f.featureEngine().ConfirmAction(ctx, f.campaign, request)
	restore()
	if failure == nil || campaignSnapshot(t, f.campaign) != whole {
		t.Fatalf("history failure partially committed: %v", failure)
	}

	// A failed save for 11 deals 5 with Evasion, once.
	request, result := f.races(request, 6, 5, 7)
	r := receiptAs[srd521.SaveDamageReceipt](t, result)
	if result.AppliedToolCalls[0].Tool != "srd_save_damage" || r.Rolled != 11 || r.Outcome != "failure" || !r.Evasion || r.SaveDamage != 5 || r.Damage != 5 || r.Resistance != nil || r.HPBefore != 52 || r.HPAfter != 47 || r.DC == nil || *r.DC != 14 || f.hp() != 47 || f.declared() {
		t.Fatalf("receipt: %+v hp=%d", r, f.hp())
	}
	if !strings.Contains(result.Narrative, "Evasion: a failure takes half, 5.") || !strings.Contains(result.Narrative, "HP 52 to 47") {
		t.Fatalf("narrative: %s", result.Narrative)
	}
	if f.number(`SELECT (stats#>>'{custom,keep}')::int FROM player_characters WHERE id=$1`, f.actor) != 7 || f.sheet().SaveDamage != nil {
		t.Fatal("other stats lost or the effect is still pending")
	}
	unavailable(f.previewIntent(intent("s1")), "No declared effect")
	f.replays(request, result)

	for _, tc := range []struct {
		name, ability, conditions string
		faces                     []int
		evasion                   bool
		damage                    int
	}{
		{"success takes none", "dexterity", "", []int{6, 5, 8}, true, 0},
		{"Constitution failure", "constitution", "", []int{6, 5, 2}, false, 11},
		{"Constitution success", "constitution", "", []int{6, 5, 20}, false, 5},
		{"Incapacitated", "dexterity", `{"incapacitated":true}`, []int{6, 5, 7}, false, 11},
		{"Unconscious fails without a d20", "dexterity", `{"unconscious":true,"prone":true}`, []int{6, 5}, false, 11},
	} {
		f.exec(`UPDATE player_characters SET hp=52,stats=stats-'srd521_conditions' WHERE id=$1`, f.actor)
		if tc.conditions != "" {
			f.conditions(tc.conditions)
		}
		id := "case-" + uuid.NewString()
		f.declare(saveEffect(id, tc.ability, 14, true))
		p := f.previewIntent(intent(id))
		if tc.conditions != "" && !strings.Contains(strings.Join(p.Options, " "), "Evasion is unavailable while you are Incapacitated") {
			t.Fatalf("%s preview: %+v", tc.name, p)
		}
		result := f.roll(f.request(p, uuid.Nil), tc.faces...)
		r := receiptAs[srd521.SaveDamageReceipt](t, result)
		if r.Evasion != tc.evasion || r.Damage != tc.damage || f.hp() != 52-tc.damage || (r.Check == nil) != (len(tc.faces) == 2) {
			t.Fatalf("%s: %+v hp=%d", tc.name, r, f.hp())
		}
	}
}

func resistanceSource(id, damageType, name string) srd521.ResistanceSource {
	return srd521.ResistanceSource{ID: id, DamageType: damageType, Name: name, Origin: "test:origin/" + id, Ends: "when its test ends it"}
}

// changeResistance registers or ends a source through the trusted adapter.
func changeResistance(t *testing.T, campaign, creature uuid.UUID, change srd521.ResistanceChange) error {
	t.Helper()
	ctx := context.Background()
	tx, err := testPool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := engine.ApplyResistanceChange(ctx, tx, campaign, creature, change); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func TestIntegrationTypedResistance(t *testing.T) {
	f := newFeatureTable(t, "monk7")
	register := func(creature uuid.UUID, source srd521.ResistanceSource) {
		t.Helper()
		f.must(changeResistance(t, f.campaign, creature, srd521.ResistanceChange{Source: source}))
	}
	remove := func(creature uuid.UUID, id string) {
		t.Helper()
		f.must(changeResistance(t, f.campaign, creature, srd521.ResistanceChange{Source: srd521.ResistanceSource{ID: id}, Remove: true}))
	}
	if err := changeResistance(t, f.campaign, uuid.New(), srd521.ResistanceChange{Source: resistanceSource("a", "fire", "Ember ward")}); !errors.Is(err, engine.ErrResistanceHolder) {
		t.Fatalf("foreign creature: %v", err)
	}
	if err := changeResistance(t, uuid.New(), f.actor, srd521.ResistanceChange{Source: resistanceSource("a", "fire", "Ember ward")}); !errors.Is(err, engine.ErrResistanceHolder) {
		t.Fatalf("foreign campaign: %v", err)
	}
	unnamed := resistanceSource("a", "fire", "Ember ward")
	unnamed.Origin = ""
	before := campaignSnapshot(t, f.campaign)
	if err := changeResistance(t, f.campaign, f.actor, srd521.ResistanceChange{Source: unnamed}); err == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("source without origin: %v", err)
	}
	register(f.actor, resistanceSource("a", "fire", "Ember ward"))
	register(f.actor, resistanceSource("b", "fire", "Ash cloak"))
	if got := f.sheet().Resistances; len(got) != 2 || got[0].Name != "Ember ward" || got[1].Origin != "test:origin/b" {
		t.Fatalf("sheet: %+v", got)
	}

	// save declares 2d6 Fire against DC 14 and confirms it with the faces.
	save := func(id string, faces ...int) (engine.PreparedAction, *engine.TurnResult, srd521.SaveDamageReceipt) {
		t.Helper()
		f.exec(`UPDATE player_characters SET hp=52 WHERE id=$1`, f.actor)
		f.declare(saveEffect(id, "dexterity", 14, true))
		p := f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: id})
		request := f.request(p, uuid.Nil)
		result := f.roll(request, faces...)
		return request, result, receiptAs[srd521.SaveDamageReceipt](t, result)
	}
	// Evasion first, then Resistance once: 11 fails to 5, then 2.
	request, result, r := save("r1", 6, 5, 7)
	if r.SaveDamage != 5 || r.Damage != 2 || f.hp() != 50 || r.Resistance == nil || r.Resistance.Before != 5 || r.Resistance.After != 2 || len(r.Resistance.Applied) != 1 || r.Resistance.Applied[0].SourceID != "a" {
		t.Fatalf("two sources: %+v hp=%d", r, f.hp())
	}
	if !strings.Contains(result.Narrative, "Resistance to Fire damage (Ember ward) halves 5 to 2") {
		t.Fatalf("narrative: %s", result.Narrative)
	}
	// A replay returns the receipt without halving again.
	f.replays(request, result)
	if f.hp() != 50 {
		t.Fatalf("replay changed HP: %d", f.hp())
	}
	remove(f.actor, "a")
	if _, _, r = save("r2", 6, 5, 7); r.Damage != 2 || r.Resistance.Applied[0].SourceID != "b" {
		t.Fatalf("one source left: %+v", r)
	}
	remove(f.actor, "b")
	if _, _, r = save("r3", 6, 5, 7); r.Damage != 5 || r.Resistance != nil || len(f.sheet().Resistances) != 0 {
		t.Fatalf("no source left: %+v", r)
	}
	register(f.actor, resistanceSource("c", "cold", "Frost hide"))
	if _, _, r = save("r4", 6, 5, 7); r.Damage != 5 || r.Resistance != nil {
		t.Fatalf("other type: %+v", r)
	}

	// A store the rules cannot read fails closed: no preview and no damage.
	f.declare(saveEffect("r5", "dexterity", 14, true))
	open := f.request(f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "r5"}), uuid.Nil)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_resistances}','[{"id":"v","damage_type":"fire","name":"V","origin":"o","ends":"e","kind":"vulnerability"}]') WHERE id=$1`, f.actor)
	whole := campaignSnapshot(t, f.campaign)
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.SaveDamageResolve, EntryID: "r5"}); p.Available {
		t.Fatalf("unreadable store preview: %+v", p)
	}
	f.faces.faces, f.faces.calls = []int{6, 5, 7}, 0
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, open); err == nil || f.faces.calls != 0 || campaignSnapshot(t, f.campaign) != whole {
		t.Fatalf("unreadable store: %v", err)
	}
}

func TestIntegrationTypedResistanceInEncounterAndFall(t *testing.T) {
	ctx := context.Background()
	f := newSpatialFixture(t)
	register := func(creature uuid.UUID, source srd521.ResistanceSource) {
		t.Helper()
		f.must(changeResistance(t, f.campaign, creature, srd521.ResistanceChange{Source: source}))
	}
	// The scene ruling replaces the foe's properties, so it comes first.
	f.facts(`"distance_feet":5,"line_of_sight":true,"cover":"none"`)
	register(f.target, resistanceSource("n", "slashing", "Secret hide"))
	register(f.actor, resistanceSource("p", "bludgeoning", "Padded ward"))

	// Neither NPC route hands a client the creature's stored sources.
	world := &handlers.WorldHandlers{Queries: statedb.New(testPool), Logger: log.New(io.Discard)}
	router := chi.NewRouter()
	router.Get("/campaigns/{id}/npcs", world.ListNPCs)
	router.Get("/campaigns/{id}/npcs/{nid}", world.GetNPC)
	router.Get("/campaigns/{id}/npcs/encountered", world.ListEncounteredNPCs)
	for _, path := range []string{"/npcs", "/npcs/" + f.target.String(), "/npcs/encountered"} {
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/campaigns/"+f.campaign.String()+path, nil))
		if body := recorder.Body.String(); recorder.Code != http.StatusOK || !strings.Contains(body, "Practice foe") || strings.Contains(body, "Secret hide") || strings.Contains(body, "srd521_resistances") {
			t.Fatalf("%s: %d %s", path, recorder.Code, body)
		}
	}

	// A creature's Resistance is not disclosed before it applies.
	for _, kind := range []string{combat.EncounterStart, srd521.MartialAttack} {
		raw, err := json.Marshal(f.prepare(kind))
		f.must(err)
		if strings.Contains(string(raw), "Secret hide") || strings.Contains(string(raw), "resistance") {
			t.Fatalf("%s discloses a hidden Resistance: %s", kind, raw)
		}
	}
	f.confirm(f.prepare(combat.EncounterStart))

	// 1d8 (1, the fixture dice) + 3 Strength is 4 slashing: the foe takes 2.
	_, result := f.confirm(f.prepare(srd521.MartialAttack))
	attack := receiptAs[srd521.AttackReceipt](t, result)
	var foeHP int
	f.must(testPool.QueryRow(ctx, `SELECT hp FROM npcs WHERE id=$1`, f.target).Scan(&foeHP))
	if attack.Resistance == nil || attack.Resistance.Before != 4 || attack.Resistance.After != 2 || attack.Damage != 2 || foeHP != 98 || !strings.Contains(result.Narrative, "(Secret hide) halves 4 to 2") {
		t.Fatalf("attack: %+v hp=%d %s", attack, foeHP, result.Narrative)
	}
	// The NPC's 1 bludgeoning is halved to 0 and costs no Hit Points.
	_, result = f.confirm(f.prepare(combat.EncounterEndTurn))
	var payload struct {
		Attacks []srd521.AttackReceipt `json:"npc_receipts"`
	}
	f.must(json.Unmarshal(result.AppliedToolCalls[0].Result, &payload))
	var hp int
	f.must(testPool.QueryRow(ctx, `SELECT hp FROM player_characters WHERE id=$1`, f.actor).Scan(&hp))
	if len(payload.Attacks) != 1 || payload.Attacks[0].Damage != 0 || payload.Attacks[0].Resistance == nil || payload.Attacks[0].Resistance.Before != 1 || hp != 12 {
		t.Fatalf("NPC attack: %+v hp=%d", payload.Attacks, hp)
	}

	// A fall: 3d6 = 8 Bludgeoning is halved to 4, and 1d6 = 1 to nothing,
	// which leaves the faller standing.
	for _, tc := range []struct {
		height, damage, before, hp int
		faces                      []int
		prone                      bool
	}{{30, 4, 8, 8, []int{2, 5, 1}, true}, {10, 0, 1, 12, []int{1}, false}} {
		fall := &fallFixture{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
		fall.must(changeResistance(t, fall.campaign, fall.actor, srd521.ResistanceChange{Source: resistanceSource("p", "bludgeoning", "Padded ward")}))
		id := "f-" + uuid.NewString()
		fall.declare(fallDecl(id, tc.height, "solid"))
		_, result, err := fall.confirmWith(fall.preview(srd521.FallResolve, id, ""), tc.faces...)
		fall.must(err)
		r := fallReceipt(t, result)
		hp, _, prone := fall.state()
		if r.Damage != tc.damage || r.Resistance == nil || r.Resistance.Before != tc.before || r.HPAfter != tc.hp || hp != tc.hp || prone != tc.prone || r.ProneAfter != tc.prone {
			t.Fatalf("%d-foot fall: %+v hp=%d prone=%t", tc.height, r, hp, prone)
		}
	}
}

func TestIntegrationTypedResistanceAgainstSpiritGuardians(t *testing.T) {
	g := newGuardianTable(t, 5)
	g.must(changeResistance(t, g.campaign, g.foe, srd521.ResistanceChange{Source: resistanceSource("n", "radiant", "Dawn shell")}))
	g.setSpace(20, "true", "none")
	g.start(19, 0)
	g.cast(3)
	step := g.request(game.ActionIntent{Kind: combat.EncounterApproach}, uuid.Nil)
	g.rollsBack(step, guardianDice(failFace), [2]string{"npcs", "UPDATE"}, [2]string{"emanation_saves", "INSERT"}, [2]string{"session_logs", "INSERT"})
	result, payload := g.roll(step, guardianDice(failFace)...)
	if len(payload.Saves) != 1 {
		t.Fatalf("saves: %+v", payload.Saves)
	}
	// A failed save takes all 15; Resistance then halves it to 7.
	save := payload.Saves[0]
	if save.RolledDamage != 15 || save.Damage != 7 || save.Resistance == nil || save.Resistance.Before != 15 || save.Resistance.After != 7 || g.hp(g.foe) != 53 || !strings.Contains(result.Narrative, "(Dawn shell) halves 15 to 7") {
		t.Fatalf("save: %+v hp=%d", save, g.hp(g.foe))
	}
	if g.number(`SELECT (record->>'damage')::int FROM emanation_saves s JOIN concentration_casts c ON c.id=s.cast_id WHERE c.campaign_id=$1`, g.campaign) != 7 {
		t.Fatal("the private record does not hold the damage taken")
	}
	requireNoCreatureStatistics(t, payload.Saves)
	replayed := g.confirm(step)
	if replayed.Narrative != result.Narrative || g.hp(g.foe) != 53 {
		t.Fatalf("replay: %s hp=%d", replayed.Narrative, g.hp(g.foe))
	}
}
