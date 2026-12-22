//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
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
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// rejectWrite fails the next transaction right after it writes table, and
// returns the function that removes the trigger.
func rejectWrite(t *testing.T, table, operation string) func() {
	t.Helper()
	ctx := context.Background()
	if _, err := testPool.Exec(ctx, `CREATE FUNCTION reject_stage() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected stage failure'; END; $$; CREATE TRIGGER reject_stage AFTER `+operation+` ON `+table+` FOR EACH ROW EXECUTE FUNCTION reject_stage()`); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if _, err := testPool.Exec(ctx, `DROP TRIGGER reject_stage ON `+table+`; DROP FUNCTION reject_stage()`); err != nil {
			t.Fatal(err)
		}
	}
}

// guardianTable is one campaign with a Cleric and one known foe.
type guardianTable struct {
	t                                  *testing.T
	campaign, cleric, foe, location    uuid.UUID
	stranger, lurker                   uuid.UUID
	dice                               *lifecycleIntegrationDice
	queries                            *statedb.Queries
	characterStats                     []byte
	wisdomRuling, ordinaryTargetFormat string
}

type guardianPayload struct {
	Saves     []srd521.EmanationReceipt `json:"emanation_saves"`
	Speeds    []srd521.SpeedReceipt     `json:"emanation_speeds"`
	Attacks   []srd521.AttackReceipt    `json:"npc_receipts"`
	Effects   []srd521.EffectReceipt    `json:"concentration_receipts"`
	Encounter *combat.Encounter         `json:"encounter"`
}

func (g *guardianTable) must(err error) {
	g.t.Helper()
	if err != nil {
		g.t.Fatal(err)
	}
}

func (g *guardianTable) exec(sql string, args ...any) {
	g.t.Helper()
	_, err := testPool.Exec(context.Background(), sql, args...)
	g.must(err)
}

func newGuardianTable(t *testing.T, level int) *guardianTable {
	t.Helper()
	ctx := context.Background()
	q := statedb.New(testPool)
	g := &guardianTable{t: t, dice: &lifecycleIntegrationDice{}, queries: q, wisdomRuling: `{"profile":"wisdom-save-isolated-v1","modifier":1}`}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: "Spirit Guardians fixture", RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	g.must(err)
	g.campaign = dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, g.campaign) })
	g.characterStats, err = os.ReadFile(fmt.Sprintf("../rules/srd521/testdata/cleric%d_spirit_guardians.json", level))
	g.must(err)
	vitals := map[int][2]int32{5: {38, 6500}, 7: {52, 23000}}[level]
	pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: "Sera", Stats: g.characterStats, Hp: vitals[0], MaxHp: vitals[0], Level: int32(level), Experience: vitals[1], Status: "active", Abilities: []byte(`[]`)})
	g.must(err)
	g.cleric = dbutil.FromPgtype(pc.ID)
	g.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Nave','room') RETURNING id`, g.campaign).Scan(&g.location))
	g.exec(`UPDATE player_characters SET current_location_id=$2,stats=stats||'{"custom":{"keep":7}}'::jsonb WHERE id=$1`, g.cleric, g.location)
	g.foe = g.creature("Training construct", 60)
	g.stranger = g.creature("Unmet stranger", 60)
	g.lurker = g.creature("Hidden lurker", 60)
	g.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) VALUES($1,1,'Arrive','game_action','A construct waits.',$2)`, g.campaign, []uuid.UUID{g.foe, g.lurker})
	g.setSpace(20, "true", "none")
	g.exec(`UPDATE npcs SET properties=jsonb_build_object('srd521_target',jsonb_build_object('profile','ordinary-spatial-fixture-v1','actor_id',$2::text,'distance_feet',5,'line_of_sight',true,'cover','none','hidden',true)) WHERE id=$1`, g.lurker, g.cleric.String())
	return g
}

func (g *guardianTable) creature(name string, hp int) uuid.UUID {
	g.t.Helper()
	var id uuid.UUID
	g.must(testPool.QueryRow(context.Background(), `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,$2,$3,true,$4,jsonb_build_object('srd521_wisdom_save',$5::jsonb)) RETURNING id`, g.campaign, name, hp, g.location, g.wisdomRuling).Scan(&id))
	return id
}

// setSpace replaces the foe's trusted ruling for an ordinary fixture.
func (g *guardianTable) setSpace(distance int, sight, cover string) {
	g.t.Helper()
	g.setTarget(fmt.Sprintf(`{"profile":"ordinary-spatial-fixture-v1","actor_id":"%s","distance_feet":%d,"line_of_sight":%s,"cover":"%s"}`, g.cleric, distance, sight, cover))
}

func (g *guardianTable) setTarget(value string) {
	g.t.Helper()
	g.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target}',$2::jsonb) WHERE id=$1`, g.foe, value)
}

func (g *guardianTable) wolf(distance int) {
	g.t.Helper()
	_, version, err := srd521.BeastRecord("wolf-v1")
	g.must(err)
	g.setTarget(fmt.Sprintf(`{"profile":"wolf-v1","actor_id":"%s","distance_feet":%d,"line_of_sight":true,"cover":"none","pack_ally":{"present":false},"beast":{"version":"%s","action_id":"bite","target_size":"medium"}}`, g.cleric, distance, version))
}

func (g *guardianTable) engine() *engine.Engine {
	g.t.Helper()
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(g.dice))
	g.must(err)
	return e
}

func (g *guardianTable) prepare(intent game.ActionIntent) *game.ActionPreview {
	g.t.Helper()
	c, p, err := game.ReadActionSnapshot(context.Background(), testPool, g.campaign, g.cleric, testUserID, false)
	g.must(err)
	intent.ActorID = g.cleric
	a, err := game.PrepareStoredAction(context.Background(), testPool, c, p, intent, false)
	g.must(err)
	return a.Preview
}

func (g *guardianTable) request(intent game.ActionIntent, target uuid.UUID, designated ...uuid.UUID) engine.PreparedAction {
	g.t.Helper()
	p := g.prepare(intent)
	if !p.Available {
		g.t.Fatalf("unavailable: %s %s: %s", intent.Kind, intent.EntryID, p.Reason)
	}
	return engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent, TargetID: target, TargetIDs: designated}
}

func (g *guardianTable) confirm(r engine.PreparedAction) *engine.TurnResult {
	g.t.Helper()
	v, err := g.engine().ConfirmAction(context.Background(), g.campaign, r)
	g.must(err)
	return v
}

// act confirms one action with exactly the queued dice.
func (g *guardianTable) act(kind string, dice ...int) (*engine.TurnResult, guardianPayload) {
	g.t.Helper()
	request := g.request(game.ActionIntent{Kind: kind}, uuid.Nil)
	return g.roll(request, dice...)
}

func (g *guardianTable) roll(request engine.PreparedAction, dice ...int) (*engine.TurnResult, guardianPayload) {
	g.t.Helper()
	g.dice.calls, g.dice.values = 0, slices.Clone(dice)
	result := g.confirm(request)
	if g.dice.calls != len(dice) {
		g.t.Fatalf("%s rolled %d dice, queued %d: %s", request.Intent.Kind, g.dice.calls, len(dice), result.Narrative)
	}
	return result, g.payload(result)
}

func (g *guardianTable) payload(result *engine.TurnResult) guardianPayload {
	g.t.Helper()
	var payload guardianPayload
	g.must(json.Unmarshal(result.AppliedToolCalls[0].Result, &payload))
	return payload
}

// rollsBack confirms request with a failure injected after each named write
// and requires that nothing changed.
func (g *guardianTable) rollsBack(request engine.PreparedAction, dice []int, stages ...[2]string) {
	g.t.Helper()
	before := campaignSnapshot(g.t, g.campaign)
	for _, stage := range stages {
		g.dice.values = slices.Clone(dice)
		restore := rejectWrite(g.t, stage[0], stage[1])
		_, err := g.engine().ConfirmAction(context.Background(), g.campaign, request)
		restore()
		if err == nil || !strings.Contains(err.Error(), "injected stage failure") {
			g.t.Fatalf("%v: no injected failure: %v", stage, err)
		}
		if campaignSnapshot(g.t, g.campaign) != before {
			g.t.Fatalf("%v: partially committed", stage)
		}
	}
}

func (g *guardianTable) start(dice ...int) guardianPayload {
	g.t.Helper()
	_, payload := g.roll(g.request(game.ActionIntent{Kind: combat.EncounterStart}, g.foe), dice...)
	return payload
}

func (g *guardianTable) cast(slot int, designated ...uuid.UUID) (engine.PreparedAction, *engine.TurnResult) {
	g.t.Helper()
	request := g.request(guardianIntent(slot), uuid.Nil, designated...)
	result, _ := g.roll(request)
	return request, result
}

func guardianIntent(slot int) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.SpiritGuardians, SlotLevel: slot}
}

func (g *guardianTable) encounter() *combat.Encounter {
	g.t.Helper()
	e, err := game.ReadEncounter(context.Background(), testPool, g.campaign)
	g.must(err)
	return e
}

func (g *guardianTable) number(sql string, args ...any) int {
	g.t.Helper()
	var n int
	g.must(testPool.QueryRow(context.Background(), sql, args...).Scan(&n))
	return n
}

func (g *guardianTable) hp(creature uuid.UUID) int {
	return g.number(`SELECT hp FROM npcs WHERE id=$1`, creature)
}

func (g *guardianTable) slots(level int) int {
	return g.number(`SELECT (stats#>>ARRAY['srd521','casting','spirit_guardians',$2])::int FROM player_characters WHERE id=$1`, g.cleric, fmt.Sprintf("level_%d_slots", level))
}

func (g *guardianTable) rows() int {
	return g.number(`SELECT count(*) FROM emanation_saves s JOIN concentration_casts c ON c.id=s.cast_id WHERE c.campaign_id=$1`, g.campaign)
}

// requireNoCreatureStatistics refuses a public receipt that carries the save
// die, modifier, total or any Hit Points.
func requireNoCreatureStatistics(t *testing.T, value any) {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	for _, private := range []string{`"die"`, `"total"`, `"hp"`, `"hp_before"`, `"max_hp"`, `"record"`} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("public data discloses %s: %s", private, raw)
		}
	}
}

// faces3d8 are injected d8 faces 4, 5 and 6; fail and succeed are d20 faces
// 12 and 13 against the foe's +1 and DC 14.
var faces3d8 = []int{3, 4, 5}

const failFace, succeedFace = 11, 12

func guardianDice(d20 int) []int { return append(slices.Clone(faces3d8), d20) }

func TestIntegrationSpiritGuardiansCastTriggersAndOncePerTurn(t *testing.T) {
	ctx := context.Background()
	g := newGuardianTable(t, 5)

	// Outside an encounter nothing tracks the triggers.
	if p := g.prepare(guardianIntent(3)); p.Available || !strings.Contains(p.Reason, "needs your turn in an active encounter") {
		t.Fatalf("outside an encounter: %+v", p)
	}
	// Initiative: the Cleric first.
	g.start(19, 0)

	for name, tc := range map[string]struct {
		intent game.ActionIntent
		want   string
	}{
		"level two slot":     {guardianIntent(2), "level 3 or higher"},
		"level four slot":    {guardianIntent(4), "no level 4 spell slot"},
		"include the caster": {game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.SpiritGuardiansIncludeCaster, SlotLevel: 3}, srd521.SpiritGuardiansCasterReason},
		"start of turn save": {game.ActionIntent{Kind: srd521.SpellCast, EntryID: "spirit-guardians:turn-start", SlotLevel: 3}, "doesn’t support this"},
		"another spell":      {game.ActionIntent{Kind: srd521.SpellCast, EntryID: "cure-wounds", SlotLevel: 1}, "doesn’t support this"},
		"a save action":      {game.ActionIntent{Kind: "spirit-guardians-save"}, ""},
		"long rest":          {game.ActionIntent{Kind: srd521.LongRest}, "doesn’t support this"},
		"short rest":         {game.ActionIntent{Kind: srd521.ShortRest}, "doesn’t support this"},
		"advancement":        {game.ActionIntent{Kind: srd521.AdvanceLevel, EntryID: "fixed"}, ""},
	} {
		if p := g.prepare(tc.intent); p.Available || p.Reason == "" || !strings.Contains(p.Reason, tc.want) {
			t.Fatalf("%s: %+v", name, p)
		}
	}
	for alignment, want := range map[string]string{"unaligned": "unaligned caster", "": "is unknown"} {
		g.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spirit_guardians,alignment}',to_jsonb($2::text)) WHERE id=$1`, g.cleric, alignment)
		if p := g.prepare(guardianIntent(3)); p.Available || !strings.Contains(p.Reason, want) {
			t.Fatalf("alignment %q: %+v", alignment, p)
		}
	}
	g.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spirit_guardians,alignment}','"good"') WHERE id=$1`, g.cleric)
	stale := g.request(guardianIntent(3), uuid.Nil)
	g.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spirit_guardians,isolated_entitlement}','false') WHERE id=$1`, g.cleric)
	before := campaignSnapshot(t, g.campaign)
	if p := g.prepare(guardianIntent(3)); p.Available {
		t.Fatalf("unentitled caster: %+v", p)
	}
	if _, err := g.engine().ConfirmAction(ctx, g.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) || campaignSnapshot(t, g.campaign) != before {
		t.Fatalf("unentitled cast: %v", err)
	}
	g.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spirit_guardians,isolated_entitlement}','true') WHERE id=$1`, g.cleric)

	// The choice list holds only the creature the player already sees, plus
	// the caster with the reason it cannot be included. Nothing rolls.
	g.dice.calls = 0
	preview := g.prepare(guardianIntent(3))
	if !preview.Available || len(preview.Targets) != 2 || preview.Targets[0].ID != g.foe || preview.Targets[0].UnavailableReason != "" || preview.Targets[1].ID != g.cleric || preview.Targets[1].UnavailableReason != srd521.SpiritGuardiansCasterReason || g.dice.calls != 0 {
		t.Fatalf("preview: %+v", preview)
	}
	raw, err := json.Marshal(preview)
	g.must(err)
	for _, private := range []string{"Hidden", "Unmet", g.lurker.String(), g.stranger.String(), "wisdom-save", "modifier\":1", `"hp":60`} {
		if strings.Contains(string(raw), private) {
			t.Fatalf("preview discloses %q: %s", private, raw)
		}
	}
	// The TUI prepares through the same engine path.
	if p, err := g.engine().PreviewSpiritGuardians(ctx, g.campaign, guardianIntent(3)); err != nil || !p.Available || len(p.Targets) != 2 || g.dice.calls != 0 {
		t.Fatalf("TUI preparation: %+v %v", p, err)
	}
	if p, err := g.engine().PreviewSpiritGuardians(ctx, uuid.New(), guardianIntent(3)); err != nil || p.Available {
		t.Fatalf("foreign campaign: %+v %v", p, err)
	}
	// With a newer character who has no entitlement, the current one is
	// refused and told how to act as the caster.
	var newer uuid.UUID
	g.must(testPool.QueryRow(ctx, `INSERT INTO player_characters(campaign_id,user_id,name,created_at) VALUES($1,$2,'Newcomer',clock_timestamp()) RETURNING id`, g.campaign, testUserID).Scan(&newer))
	for command, intent := range map[string]game.ActionIntent{
		"/spirit-guardians 3": guardianIntent(3),
		"/guardians approach": {Kind: combat.EncounterApproach},
		"/guardians end-turn": {Kind: combat.EncounterEndTurn},
		"/guardians decline":  {Kind: combat.EncounterDecline},
	} {
		if p, err := g.engine().PreviewSpiritGuardians(ctx, g.campaign, intent); err != nil || p.Available || !strings.HasSuffix(p.Reason, "/as Sera "+command) {
			t.Fatalf("current character, %s: %+v %v", command, p, err)
		}
	}
	if p, err := g.engine().PreviewSpiritGuardians(engine.WithActor(ctx, g.cleric), g.campaign, guardianIntent(3)); err != nil || !p.Available || p.Intent.ActorID != g.cleric {
		t.Fatalf("named caster: %+v %v", p, err)
	}
	g.exec(`DELETE FROM player_characters WHERE id=$1`, newer)

	// The authorized HTTP adapter refuses client-supplied operands.
	logger := log.New(io.Discard)
	ah := &handlers.ActionHandlers{Engine: g.engine(), Queries: g.queries, Logger: logger}
	owner := &handlers.CampaignHandlers{Queries: g.queries, Logger: logger}
	router := chi.NewRouter()
	router.Use(auth.NewNoOpMiddleware(testUserID).Authenticate)
	router.Route("/campaigns/{id}", func(r chi.Router) {
		owner.CampaignRoutes(r).Post("/action/confirm", handlers.AnyRulesWrite, ah.ConfirmAction)
	})
	post := func(body string) int {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/campaigns/"+g.campaign.String()+"/action/confirm", strings.NewReader(body)))
		return rec.Code
	}
	for _, field := range []string{`"save_dc":30`, `"damage_type":"force"`, `"dice":[8,8,8]`, `"costs":[]`, `"distance_feet":5`, `"turn_sequence":9`, `"speed":60`} {
		head := `{"action_id":"` + uuid.NewString() + `","expected_revision":"forged","intent":{"actor_id":"` + g.cleric.String() + `","kind":"spell-cast"`
		if code := post(head + `},` + field + `}`); code != http.StatusBadRequest {
			t.Fatalf("forged field accepted: %s %d", field, code)
		}
		if code := post(head + `,` + field + `}}`); code != http.StatusBadRequest {
			t.Fatalf("forged intent field accepted: %s %d", field, code)
		}
	}

	// A hidden, unmet, unknown, caster or repeated designation rejects the
	// whole cast without saying why, and writes nothing.
	good := g.request(guardianIntent(3), uuid.Nil)
	before = campaignSnapshot(t, g.campaign)
	for name, bad := range map[string]engine.PreparedAction{
		"hidden":   {TargetIDs: []uuid.UUID{g.lurker}},
		"unmet":    {TargetIDs: []uuid.UUID{g.stranger}},
		"unknown":  {TargetIDs: []uuid.UUID{uuid.New()}},
		"caster":   {TargetIDs: []uuid.UUID{g.cleric}},
		"repeated": {TargetIDs: []uuid.UUID{g.foe, g.foe}},
		"single":   {TargetID: g.foe},
	} {
		forged := good
		forged.ActionID, forged.TargetID, forged.TargetIDs = uuid.New(), bad.TargetID, bad.TargetIDs
		if _, err := g.engine().ConfirmAction(ctx, g.campaign, forged); err != engine.ErrActionRefresh {
			t.Fatalf("%s: %v", name, err)
		}
	}
	forged := good
	forged.ActionID, forged.Intent.ActorID = uuid.New(), uuid.New()
	if _, err := g.engine().ConfirmAction(ctx, g.campaign, forged); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("foreign actor: %v", err)
	}
	if _, err := g.engine().ConfirmAction(ctx, uuid.New(), good); err == nil {
		t.Fatal("foreign campaign accepted")
	}
	if campaignSnapshot(t, g.campaign) != before || g.dice.calls != 0 {
		t.Fatal("rejected cast wrote or rolled")
	}

	// The cast commits its slot, identity and history together.
	g.rollsBack(good, nil, [2]string{"concentration_casts", "INSERT"}, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"}, [2]string{"campaigns", "UPDATE"})
	cast, _ := g.roll(good)
	effect := receiptAs[srd521.EffectReceipt](t, cast)
	if effect.SlotsBefore != 2 || effect.SlotsAfter != 1 || effect.After == nil || effect.After.ID != good.ActionID.String() || effect.After.ExpiresAt != effect.TimeBefore+600 || g.slots(3) != 1 || g.hp(g.foe) != 60 || g.rows() != 0 {
		t.Fatalf("cast: %+v slots=%d", effect, g.slots(3))
	}
	saved := g.encounter()
	if saved.Emanation == nil || saved.Emanation.CastID != good.ActionID.String() || len(saved.Emanation.Inside) != 0 || len(saved.Emanation.UnaffectedIDs) != 0 || saved.Emanation.SaveDC != 14 || saved.Emanation.DamageType != "radiant" || saved.Emanation.DamageDice != 3 || saved.Budget.Action || !saved.Budget.SpellSlotSpent {
		t.Fatalf("reload after cast: %+v %+v", saved.Emanation, saved.Budget)
	}
	if changed := good; true {
		changed.TargetIDs = []uuid.UUID{g.foe}
		if _, err := g.engine().ConfirmAction(ctx, g.campaign, changed); !errors.Is(err, engine.ErrActionIDConflict) {
			t.Fatalf("conflicting payload: %v", err)
		}
	}
	// A creature cannot be designated after the cast.
	late := g.request(game.ActionIntent{Kind: combat.EncounterApproach}, uuid.Nil)
	late.TargetIDs = []uuid.UUID{g.foe}
	if _, err := g.engine().ConfirmAction(ctx, g.campaign, late); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("late designation: %v", err)
	}

	// The caster's step from 20 to 15 feet brings the Emanation onto the foe.
	// The preview lists that save without rolling or writing.
	before = campaignSnapshot(t, g.campaign)
	g.dice.calls = 0
	approach := g.prepare(game.ActionIntent{Kind: combat.EncounterApproach})
	options := strings.Join(approach.Options, " ")
	if !approach.Available || !strings.Contains(options, "Training construct is reached by the Emanation with this step: one DC 14 Wisdom saving throw; 3d8 radiant") || g.dice.calls != 0 || campaignSnapshot(t, g.campaign) != before {
		t.Fatalf("movement preview: %+v", approach)
	}
	requireNoCreatureStatistics(t, approach.Options)
	step := g.request(game.ActionIntent{Kind: combat.EncounterApproach}, uuid.Nil)
	g.rollsBack(step, guardianDice(failFace), [2]string{"emanation_saves", "INSERT"}, [2]string{"npcs", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"}, [2]string{"campaigns", "UPDATE"})
	restore := rejectHistory(t, "Spirit Guardians: Training construct")
	g.dice.values = guardianDice(failFace)
	_, failure := g.engine().ConfirmAction(ctx, g.campaign, step)
	restore()
	if failure == nil || campaignSnapshot(t, g.campaign) != before {
		t.Fatalf("history failure partially committed: %v", failure)
	}

	// Racing confirmations commit once.
	g.dice.calls, g.dice.values = 0, guardianDice(failFace)
	var wg sync.WaitGroup
	raced := make([]error, 2)
	for i := range raced {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, raced[i] = g.engine().ConfirmAction(ctx, g.campaign, step)
		}(i)
	}
	wg.Wait()
	for _, err := range raced {
		if err != nil && !errors.Is(err, engine.ErrTurnInProgress) {
			t.Fatal(err)
		}
	}
	first := g.confirm(step)
	reached := g.payload(first)
	if len(reached.Saves) != 1 || g.hp(g.foe) != 45 || g.rows() != 1 || g.dice.calls != 4 {
		t.Fatalf("first save: %+v hp=%d rows=%d calls=%d", reached.Saves, g.hp(g.foe), g.rows(), g.dice.calls)
	}
	save := reached.Saves[0]
	if save.Trigger != srd521.TriggerEmanationMoved || save.Outcome != "failure" || save.Damage != 15 || save.DamageType != "radiant" || save.SaveDC != 14 || !slices.Equal(save.DamageDice, []int{4, 5, 6}) || save.Turn.Sequence != 1 || save.Turn.OwnerID != g.cleric.String() || save.CreatureID != g.foe.String() {
		t.Fatalf("receipt: %+v", save)
	}
	requireNoCreatureStatistics(t, reached.Saves)
	if !strings.Contains(first.Narrative, "Spirit Guardians: Training construct fails the DC 14 Wisdom save as the Emanation reaches it and takes 15 Radiant damage.") {
		t.Fatalf("narrative: %s", first.Narrative)
	}
	// The private record keeps the die, modifier and total.
	if g.number(`SELECT (record->>'die')::int*10000+(record->>'modifier')::int*100+(record->>'total')::int FROM emanation_saves WHERE action_id=$1`, step.ActionID) != 12*10000+1*100+13 {
		t.Fatal("private save record")
	}
	// Reload restores the membership and the replay rolls nothing.
	if e := g.encounter(); e.Emanation == nil || !slices.Equal(e.Emanation.Inside, []uuid.UUID{g.foe}) {
		t.Fatalf("membership: %+v", e.Emanation)
	}
	if !sameTurnResult(first, g.confirm(step)) || g.dice.calls != 4 || g.hp(g.foe) != 45 {
		t.Fatal("replay rolled or damaged again")
	}

	// Stepping away and back on the same turn forces no second save.
	g.act(combat.EncounterRetreat)
	again := g.prepare(game.ActionIntent{Kind: combat.EncounterApproach})
	if !strings.Contains(strings.Join(again.Options, " "), "already made this turn's Spirit Guardians save") {
		t.Fatalf("same turn preview: %+v", again.Options)
	}
	if _, back := g.act(combat.EncounterApproach); len(back.Saves) != 0 || g.rows() != 1 {
		t.Fatalf("second save on one turn: %+v", back.Saves)
	}

	// On the foe's own turn it stays and ends its turn inside: a second save,
	// on a different turn.
	ending := g.prepare(game.ActionIntent{Kind: combat.EncounterEndTurn})
	if !ending.Available || !strings.Contains(strings.Join(ending.Options, " "), "Training construct ends this turn inside the Emanation: one DC 14") || !strings.Contains(strings.Join(ending.Options, " "), "has Speed 15 (base 30, unchanged)") {
		t.Fatalf("end turn preview: %+v", ending)
	}
	requireNoCreatureStatistics(t, ending.Options)
	end := g.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil)
	g.rollsBack(end, guardianDice(succeedFace), [2]string{"emanation_saves", "INSERT"}, [2]string{"npcs", "UPDATE"}, [2]string{"campaign_time", "INSERT"}, [2]string{"session_logs", "INSERT"})
	clock := g.number(`SELECT COALESCE((SELECT second FROM campaign_time WHERE campaign_id=$1),0)`, g.campaign)
	_, stayed := g.roll(end, guardianDice(succeedFace)...)
	if len(stayed.Saves) != 1 || stayed.Saves[0].Trigger != srd521.TriggerTurnEnd || stayed.Saves[0].Outcome != "success" || stayed.Saves[0].Damage != 7 || stayed.Saves[0].Turn.Sequence != 2 || stayed.Saves[0].Turn.Round != 1 || stayed.Saves[0].Turn.OwnerID != g.foe.String() || g.hp(g.foe) != 38 || g.rows() != 2 {
		t.Fatalf("turn end: %+v hp=%d", stayed.Saves, g.hp(g.foe))
	}
	if g.number(`SELECT second FROM campaign_time WHERE campaign_id=$1`, g.campaign) != clock+6 {
		t.Fatal("round did not advance")
	}
	// The same turn identity can never be recorded twice.
	if _, err := testPool.Exec(ctx, `INSERT INTO emanation_saves SELECT * FROM emanation_saves WHERE action_id=$1`, end.ActionID); err == nil {
		t.Fatal("duplicate once-per-turn record accepted")
	}

	// A second cast while one is active is unavailable and changes nothing.
	before = campaignSnapshot(t, g.campaign)
	if p := g.prepare(guardianIntent(3)); p.Available || !strings.Contains(p.Reason, "already active in this encounter") || campaignSnapshot(t, g.campaign) != before {
		t.Fatalf("overlap: %+v", p)
	}
	overlap := good
	overlap.ActionID = uuid.New()
	if _, err := g.engine().ConfirmAction(ctx, g.campaign, overlap); !errors.Is(err, engine.ErrActionRefresh) || campaignSnapshot(t, g.campaign) != before || g.slots(3) != 1 {
		t.Fatalf("overlap confirm: %v", err)
	}

	// Ending concentration between two triggers keeps the committed results
	// and forces no further save. The slot is not refunded.
	g.act(srd521.EndConcentration)
	if e := g.encounter(); e.Emanation != nil {
		t.Fatalf("emanation survived: %+v", e.Emanation)
	}
	if _, after := g.act(combat.EncounterEndTurn); len(after.Saves) != 0 || g.hp(g.foe) != 38 || g.rows() != 2 || g.slots(3) != 1 {
		t.Fatalf("after ending: %+v", after.Saves)
	}

	// A creature designated at the cast never saves and takes no damage.
	g.cast(3, g.foe)
	if e := g.encounter(); e.Emanation == nil || !slices.Equal(e.Emanation.UnaffectedIDs, []uuid.UUID{g.foe}) || len(e.Emanation.Inside) != 0 || g.slots(3) != 0 {
		t.Fatalf("designation: %+v", g.encounter().Emanation)
	}
	for _, kind := range []string{combat.EncounterRetreat, combat.EncounterApproach, combat.EncounterEndTurn} {
		if _, payload := g.act(kind); len(payload.Saves) != 0 || len(payload.Speeds) != 0 {
			t.Fatalf("designated creature at %s: %+v %+v", kind, payload.Saves, payload.Speeds)
		}
	}
	if g.hp(g.foe) != 38 || g.rows() != 2 {
		t.Fatalf("designated creature damaged: hp=%d", g.hp(g.foe))
	}
	if p := g.prepare(guardianIntent(3)); p.Available || !strings.Contains(p.Reason, "No level 3 spell slot") {
		t.Fatalf("spent slots: %+v", p)
	}
	if g.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats->'custom'='{"keep":7}'::jsonb`, g.cleric) != 1 {
		t.Fatal("unrelated JSON lost")
	}
}

func TestIntegrationSpiritGuardiansMembershipAndUnknownFacts(t *testing.T) {
	g := newGuardianTable(t, 5)
	g.setSpace(10, "true", "none")
	g.start(19, 0)
	// Already at 10 feet when the spell is cast: the cast forces no save.
	cast, _ := g.cast(3)
	if e := g.encounter(); g.rows() != 0 || g.hp(g.foe) != 60 || !slices.Equal(e.Emanation.Inside, []uuid.UUID{g.foe}) {
		t.Fatalf("cast-time save: %+v", e.Emanation)
	}
	// Staying inside during the caster's turn and ending the caster's turn
	// force nothing. The foe, starting its turn inside and never leaving, saves
	// only when that turn ends.
	end := g.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil)
	_, payload := g.roll(end, guardianDice(failFace)...)
	if len(payload.Saves) != 1 || payload.Saves[0].Trigger != srd521.TriggerTurnEnd || payload.Saves[0].Turn.OwnerID != g.foe.String() || g.rows() != 1 || g.hp(g.foe) != 45 || len(payload.Attacks) != 0 {
		t.Fatalf("starting inside: %+v", payload)
	}

	// Total Cover keeps a creature within 15 feet outside the area.
	g.setSpace(10, "true", "total")
	if _, covered := g.act(combat.EncounterEndTurn); len(covered.Saves) != 0 || len(g.encounter().Emanation.Inside) != 0 || g.rows() != 1 {
		t.Fatalf("total cover: %+v", covered.Saves)
	}
	// A new ruling that moves the foe is not an entry: no save until it ends
	// its turn inside. At 20 feet it is outside; at exactly 15 it is inside.
	g.setSpace(20, "true", "none")
	if _, far := g.act(combat.EncounterEndTurn); len(far.Saves) != 0 || g.rows() != 1 {
		t.Fatalf("20 feet: %+v", far.Saves)
	}
	g.setSpace(15, "true", "none")
	if _, ruled := g.act(combat.EncounterMove); len(ruled.Saves) != 0 || g.rows() != 1 {
		t.Fatalf("a ruling forced a save: %+v", ruled.Saves)
	}
	if _, edge := g.act(combat.EncounterEndTurn, guardianDice(failFace)...); len(edge.Saves) != 1 || g.hp(g.foe) != 30 {
		t.Fatalf("15 feet: %+v", edge.Saves)
	}

	// Unknown distance, sight or cover keeps movement and the turn end
	// unavailable with a reason.
	for name, ruling := range map[string][3]string{"sight": {"10", "null", "none"}, "cover": {"10", "true", "fog"}, "distance": {"null", "true", "none"}} {
		g.setTarget(fmt.Sprintf(`{"profile":"ordinary-spatial-fixture-v1","actor_id":"%s","distance_feet":%s,"line_of_sight":%s,"cover":"%s"}`, g.cleric, ruling[0], ruling[1], ruling[2]))
		for _, kind := range []string{combat.EncounterEndTurn, combat.EncounterApproach, combat.EncounterRetreat, combat.EncounterMove} {
			if p := g.prepare(game.ActionIntent{Kind: kind}); p.Available || p.Reason == "" {
				t.Fatalf("unknown %s allowed %s: %+v", name, kind, p)
			}
		}
	}
	g.setSpace(10, "true", "none")
	// An unknown Wisdom saving throw modifier refuses the turn end that would
	// force it, and ending concentration stays open.
	g.exec(`UPDATE npcs SET properties=properties-'srd521_wisdom_save' WHERE id=$1`, g.foe)
	if p := g.prepare(game.ActionIntent{Kind: combat.EncounterEndTurn}); p.Available || !strings.Contains(p.Reason, "Wisdom saving throw facts need clarification") {
		t.Fatalf("unknown modifier: %+v", p)
	}
	if p := g.prepare(game.ActionIntent{Kind: srd521.EndConcentration}); !p.Available {
		t.Fatalf("cannot end: %+v", p)
	}
	// A changed modifier ruling makes an earlier preview stale.
	g.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_wisdom_save}',$2::jsonb) WHERE id=$1`, g.foe, g.wisdomRuling)
	stale := g.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil)
	g.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_wisdom_save,modifier}','2') WHERE id=$1`, g.foe)
	before := campaignSnapshot(t, g.campaign)
	if _, err := g.engine().ConfirmAction(context.Background(), g.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) || campaignSnapshot(t, g.campaign) != before {
		t.Fatalf("stale modifier: %v", err)
	}

	// Another effect due at the same moment would need an ordering choice.
	e := g.encounter()
	e.Delayed = []srd521.DelayedDamage{{CastID: uuid.NewString(), Spell: srd521.AcidArrowSpell, CasterID: g.cleric.String(), TargetID: g.foe.String(), Target: "Training construct", Phase: srd521.DelayedTargetTurnEnd, Status: srd521.DelayedPending, DueRound: e.Round, DueTurn: 1, DamageType: "acid"}}
	g.saveEncounter(e)
	if p := g.prepare(game.ActionIntent{Kind: combat.EncounterEndTurn}); p.Available || !strings.Contains(p.Reason, "no ordering choice is supported") {
		t.Fatalf("same moment: %+v", p)
	}
	e.Delayed = nil
	g.saveEncounter(e)

	// Ten minutes end the Emanation with the concentration: the round that
	// reaches the expiry still lists no save after it.
	expires := g.encounter().Emanation.ExpiresAt
	g.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,$2,$3,$4,$5) ON CONFLICT(campaign_id) DO UPDATE SET day=EXCLUDED.day,hour=EXCLUDED.hour,minute=EXCLUDED.minute,second=EXCLUDED.second`, g.campaign, expires/86400+1, expires/3600%24, expires/60%60, expires%60)
	if _, expired := g.act(combat.EncounterEndTurn); len(expired.Saves) != 0 || expired.Encounter.Emanation != nil {
		t.Fatalf("expired: %+v", expired)
	}
	if g.slots(3) != 1 || cast.ActionID == uuid.Nil {
		t.Fatal("ending refunded the slot")
	}
}

// saveEncounter writes e as the latest saved encounter state.
func (g *guardianTable) saveEncounter(e *combat.Encounter) {
	g.t.Helper()
	raw, err := json.Marshal([]map[string]any{{"Tool": "srd_encounter", "Result": map[string]any{"encounter": e}}})
	g.must(err)
	g.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,COALESCE(MAX(turn_number),0)+1,'Fixture ruling','game_action','Ruling.',$2 FROM session_logs WHERE campaign_id=$1`, g.campaign, raw)
}

func TestIntegrationSpiritGuardiansConcentrationEndsOnDamage(t *testing.T) {
	g := newGuardianTable(t, 5)
	g.setSpace(5, "true", "none")
	g.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,tactic}','"withdraw"') WHERE id=$1`, g.foe)
	g.start(19, 0)
	g.cast(3)
	// The foe, halved to Speed 15, hits the caster; the failed Constitution
	// save ends concentration through the damage owner. Its withdrawal step then
	// uses the full Speed and ending its turn forces no save.
	_, payload := g.act(combat.EncounterEndTurn, 18, 0)
	if len(payload.Attacks) != 1 || len(payload.Effects) != 1 || payload.Effects[0].After != nil || payload.Effects[0].Check == nil || len(payload.Saves) != 0 || g.rows() != 0 || payload.Encounter.Emanation != nil || g.slots(3) != 1 {
		t.Fatalf("damage ending: %+v", payload)
	}
	if len(payload.Speeds) != 1 || payload.Speeds[0].Halved || payload.Speeds[0].Speed.Value != 30 || payload.Speeds[0].Moved != 5 || payload.Speeds[0].Left != 25 || *payload.Encounter.Space.DistanceFeet != 10 || !strings.Contains(payload.Speeds[0].Reason, "Spirit Guardians has ended") {
		t.Fatalf("speed after ending: %+v", payload.Speeds)
	}
}

func TestIntegrationSpiritGuardiansHalvedMovementAndReaction(t *testing.T) {
	g := newGuardianTable(t, 5)
	g.setSpace(5, "true", "none")
	g.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,tactic}','"withdraw"') WHERE id=$1`, g.foe)
	g.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties) VALUES($1,$2,'Longsword','weapon','common',true,'{"srd521_id":"longsword"}')`, g.campaign, g.cleric)
	g.start(19, 0)
	g.cast(3)
	// The attack misses, and the withdrawal waits for the player's reaction:
	// the foe's turn is saved part way with its halved Speed.
	_, suspended := g.act(combat.EncounterEndTurn, 0)
	if suspended.Encounter.Reaction.Pending == nil || len(suspended.Speeds) != 1 || len(suspended.Saves) != 0 {
		t.Fatalf("suspended: %+v", suspended)
	}
	speed := suspended.Speeds[0]
	if !speed.Halved || speed.BaseSpeed != 30 || speed.Speed.Value != 15 || speed.Speeds["walk"] != 15 || speed.Moved != 0 || speed.Left != 15 || !slices.ContainsFunc(speed.Speed.Derivation, func(term srd521.Term) bool { return term.SourceID == srd521.SwitchingSpeedAdaptationSource }) {
		t.Fatalf("speed: %+v", speed)
	}
	reloaded := g.encounter()
	if halved, err := reloaded.Halved(g.foe); err != nil || !halved || reloaded.Budget.Movement != 30 || reloaded.Budget.Moved != 0 || reloaded.Actors[reloaded.Turn].ID != g.foe {
		t.Fatalf("reload mid-turn: %+v %v", reloaded.Budget, err)
	}
	for _, actor := range reloaded.Actors {
		if !actor.Player && actor.Speed != 0 {
			t.Fatalf("base Speed changed: %d", actor.Speed)
		}
	}
	// Declining resumes the step, paid at the halved Speed, and the foe ends
	// its turn inside.
	decline := g.prepare(game.ActionIntent{Kind: combat.EncounterDecline})
	if !decline.Available || !strings.Contains(strings.Join(decline.Options, " "), "ends this turn inside the Emanation") {
		t.Fatalf("decline preview: %+v", decline)
	}
	_, resumed := g.act(combat.EncounterDecline, guardianDice(failFace)...)
	if len(resumed.Saves) != 1 || resumed.Saves[0].Trigger != srd521.TriggerTurnEnd || len(resumed.Speeds) != 1 || resumed.Speeds[0].Moved != 5 || resumed.Speeds[0].Left != 10 || *resumed.Encounter.Space.DistanceFeet != 10 || g.hp(g.foe) != 45 {
		t.Fatalf("resumed: %+v", resumed)
	}
}

func TestIntegrationSpiritGuardiansCreatureEntry(t *testing.T) {
	// A Wolf 20 feet away enters at 15 on its own turn, saves once there,
	// moves on at half Speed and bites; ending its turn inside forces no
	// second save.
	g := newGuardianTable(t, 5)
	g.wolf(20)
	g.start(19, 0)
	g.cast(3)
	ending := g.prepare(game.ActionIntent{Kind: combat.EncounterEndTurn})
	options := strings.Join(ending.Options, " ")
	if !ending.Available || !strings.Contains(options, "enters the Emanation on this turn") || !strings.Contains(options, "ending the turn inside forces no second one") || strings.Contains(options, "ends this turn inside the Emanation:") || !strings.Contains(options, "Speed 20 (base 40, unchanged)") {
		t.Fatalf("entry preview: %+v", ending)
	}
	request := g.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil)
	hp := g.hp(g.foe)
	result, entered := g.roll(request, append(guardianDice(failFace), 0)...)
	if len(entered.Saves) != 1 || entered.Saves[0].Trigger != srd521.TriggerCreatureEnters || len(entered.Attacks) != 1 || *entered.Encounter.Space.DistanceFeet != 5 || g.hp(g.foe) != hp-15 || g.rows() != 1 {
		t.Fatalf("entry: %+v", entered)
	}
	// 40 Speed: 5 feet outside, then 20 in force and 15 moved leaves 5.
	if len(entered.Speeds) != 1 || entered.Speeds[0].Speed.Value != 20 || entered.Speeds[0].Moved != 15 || entered.Speeds[0].Left != 5 {
		t.Fatalf("speed: %+v", entered.Speeds)
	}
	inOrder(t, result.Narrative, "as it enters the Emanation", "Bite")

	// From 45 feet it has moved 30 when it enters, so it stops at 15: one save,
	// at entry, and none at the turn end.
	g = newGuardianTable(t, 5)
	g.wolf(45)
	g.start(19, 0)
	g.cast(3)
	_, stopped := g.act(combat.EncounterEndTurn, guardianDice(succeedFace)...)
	if len(stopped.Saves) != 1 || stopped.Saves[0].Trigger != srd521.TriggerCreatureEnters || stopped.Saves[0].Damage != 7 || len(stopped.Attacks) != 0 || *stopped.Encounter.Space.DistanceFeet != 15 || g.rows() != 1 {
		t.Fatalf("stopped: %+v", stopped)
	}
	if len(stopped.Speeds) != 1 || stopped.Speeds[0].Moved != 30 || stopped.Speeds[0].Left != 0 {
		t.Fatalf("speed: %+v", stopped.Speeds)
	}

	// A save on the way can defeat the creature where it entered: it moves no
	// further and does not attack. A failure after that save rolls back.
	g = newGuardianTable(t, 5)
	g.wolf(20)
	g.exec(`UPDATE npcs SET hp=10 WHERE id=$1`, g.foe)
	g.start(19, 0)
	g.cast(3)
	lethal := g.request(game.ActionIntent{Kind: combat.EncounterEndTurn}, uuid.Nil)
	g.rollsBack(lethal, guardianDice(failFace), [2]string{"emanation_saves", "INSERT"}, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	_, defeated := g.roll(lethal, guardianDice(failFace)...)
	if defeated.Encounter.Status != "completed" || len(defeated.Attacks) != 0 || *defeated.Encounter.Space.DistanceFeet != 15 || g.hp(g.foe) != 0 || g.rows() != 1 {
		t.Fatalf("defeated: %+v", defeated)
	}

	// The concentration continues into a later encounter. Starting inside is
	// not an entry; the cast stays the same.
	castID := defeated.Saves[0].CastID
	second := g.creature("Second construct", 60)
	g.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','ordinary-spatial-fixture-v1','actor_id',$2::text,'distance_feet',10,'line_of_sight',true,'cover','none')) WHERE id=$1`, second, g.cleric.String())
	g.exec(`UPDATE session_logs SET npcs_involved=array_append(npcs_involved,$2) WHERE campaign_id=$1 AND turn_number=1`, g.campaign, second)
	g.foe = second
	g.exec(`UPDATE npcs SET properties=properties-'srd521_wisdom_save' WHERE id=$1`, second)
	if p := g.prepare(game.ActionIntent{Kind: combat.EncounterStart}); p.Available || !strings.Contains(p.Reason, "Wisdom saving throw facts need clarification") {
		t.Fatalf("unknown carried facts: %+v", p)
	}
	g.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_wisdom_save}',$2::jsonb) WHERE id=$1`, second, g.wisdomRuling)
	if p := g.prepare(game.ActionIntent{Kind: combat.EncounterStart}); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Your Spirit Guardians is still active") {
		t.Fatalf("carried preview: %+v", p)
	}
	carried := g.start(19, 0)
	if carried.Encounter.Emanation == nil || carried.Encounter.Emanation.CastID != castID || len(carried.Saves) != 0 || g.rows() != 1 {
		t.Fatalf("carried: %+v", carried.Encounter.Emanation)
	}
	if p := g.prepare(guardianIntent(3)); p.Available || !strings.Contains(p.Reason, "already active in this encounter") {
		t.Fatalf("overlap: %+v", p)
	}
	if _, ended := g.act(combat.EncounterEndTurn, guardianDice(failFace)...); len(ended.Saves) != 1 || ended.Saves[0].Turn.EncounterID == defeated.Saves[0].Turn.EncounterID {
		t.Fatalf("second encounter: %+v", ended.Saves)
	}
}

func TestIntegrationSpiritGuardiansLevelSeven(t *testing.T) {
	for _, tc := range []struct {
		alignment, damageType string
		d20, damage           int
	}{{"good", "radiant", failFace, 18}, {"good", "radiant", succeedFace, 9}, {"evil", "necrotic", failFace, 18}} {
		g := newGuardianTable(t, 7)
		g.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spirit_guardians,alignment}',to_jsonb($2::text)) WHERE id=$1`, g.cleric, tc.alignment)
		g.start(19, 0)
		g.cast(4)
		if g.slots(4) != 0 || g.slots(3) != 3 {
			t.Fatalf("slots: %d %d", g.slots(3), g.slots(4))
		}
		_, payload := g.act(combat.EncounterApproach, 3, 4, 5, 2, tc.d20)
		if len(payload.Saves) != 1 || payload.Saves[0].Damage != tc.damage || payload.Saves[0].DamageType != tc.damageType || !slices.Equal(payload.Saves[0].DamageDice, []int{4, 5, 6, 3}) || g.hp(g.foe) != 60-tc.damage {
			t.Fatalf("%+v: %+v", tc, payload.Saves)
		}
	}
}

// One caster step can force more creatures than the two-actor encounter holds;
// the trusted adapter resolves them in isolated handler state.
func TestIntegrationSpiritGuardiansSharedRollAndDamagedConcentration(t *testing.T) {
	ctx := context.Background()
	g := newGuardianTable(t, 5)
	g.start(19, 0)
	cast, _ := g.cast(3, g.foe)
	first, second := g.creature("First walker", 40), g.creature("Second walker", 40)
	g.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_wisdom_save,modifier}','0') WHERE id=$1`, second)
	// A concentrating character among them takes the same damage and saves.
	creation, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	g.must(err)
	stats, err := creation.Stats()
	g.must(err)
	pc, err := g.queries.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: dbutil.ToPgtype(g.campaign), UserID: dbutil.ToPgtype(testUserID), Name: "Iona", Stats: stats, Hp: 10, MaxHp: 10, Level: 1, Status: "active", Abilities: []byte(`[]`)})
	g.must(err)
	iona := dbutil.FromPgtype(pc.ID)
	g.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration}',$2::jsonb) WHERE id=$1`, iona, `{"id":"`+uuid.NewString()+`","spell":"shield-of-faith","started_at":28800,"expires_at":29400}`)

	turn := g.encounter().TurnIdentity()
	trigger := engine.EmanationTrigger{ActionID: uuid.New(), CasterID: g.cleric, Kind: srd521.TriggerEmanationMoved, Turn: turn, CreatureIDs: []uuid.UUID{first, second, iona, g.foe, g.cleric}, Now: 28800}
	apply := func(trigger engine.EmanationTrigger, commit bool, dice ...int) (*engine.EmanationOutcome, error) {
		t.Helper()
		g.dice.calls, g.dice.values = 0, dice
		tx, err := testPool.Begin(ctx)
		g.must(err)
		defer func() { _ = tx.Rollback(ctx) }()
		outcome, err := engine.ApplyEmanationTrigger(ctx, tx, g.campaign, trigger, g.dice)
		if err == nil && commit {
			g.must(tx.Commit(ctx))
		}
		return outcome, err
	}
	before := campaignSnapshot(t, g.campaign)
	// Three d8 once, a d20 for each of the three affected creatures, then the
	// damaged character's Constitution save.
	dice := []int{3, 4, 5, failFace, failFace, failFace, 0}
	for _, stage := range [][2]string{{"emanation_saves", "INSERT"}, {"npcs", "UPDATE"}, {"player_characters", "UPDATE"}} {
		restore := rejectWrite(t, stage[0], stage[1])
		_, err := apply(trigger, true, slices.Clone(dice)...)
		restore()
		if err == nil || campaignSnapshot(t, g.campaign) != before {
			t.Fatalf("%v: %v", stage, err)
		}
	}
	bad := trigger
	bad.Kind = "creature-starts-turn-inside"
	if _, err := apply(bad, true); err == nil {
		t.Fatal("start-of-turn trigger accepted")
	}
	if _, err := apply(trigger, false, slices.Clone(dice)...); err != nil || campaignSnapshot(t, g.campaign) != before {
		t.Fatalf("uncommitted trigger wrote: %v", err)
	}
	outcome, err := apply(trigger, true, slices.Clone(dice)...)
	g.must(err)
	if len(outcome.Saves) != 3 || g.dice.calls != 7 || g.rows() != 3 {
		t.Fatalf("saves: %+v calls=%d rows=%d", outcome.Saves, g.dice.calls, g.rows())
	}
	for _, save := range outcome.Saves {
		// Modifiers +1 and +0 fail on 12; Iona's Wisdom save +5 succeeds.
		want, outcomeName := 15, "failure"
		if save.CreatureID == iona.String() {
			want, outcomeName = 7, "success"
		}
		if save.RolledDamage != 15 || !slices.Equal(save.DamageDice, []int{4, 5, 6}) || save.Damage != want || save.Outcome != outcomeName {
			t.Fatalf("shared roll: %+v", save)
		}
	}
	requireNoCreatureStatistics(t, outcome.Saves)
	if g.hp(first) != 25 || g.hp(second) != 25 || g.hp(g.foe) != 60 || g.number(`SELECT hp FROM player_characters WHERE id=$1`, iona) != 3 {
		t.Fatal("damage")
	}
	if len(outcome.Concentration) != 1 || outcome.Concentration[0].After != nil || outcome.Concentration[0].Check == nil {
		t.Fatalf("damaged concentration: %+v", outcome.Concentration)
	}
	// Each creature has its own record: the same turn forces and rolls
	// nothing more, and a later turn forces a new save.
	if again, err := apply(trigger, true); err != nil || len(again.Saves) != 0 || g.dice.calls != 0 || g.rows() != 3 {
		t.Fatalf("same turn: %+v %v", again, err)
	}
	later := trigger
	later.ActionID, later.Kind, later.CreatureIDs = uuid.New(), srd521.TriggerTurnEnd, []uuid.UUID{first}
	later.Turn.Sequence, later.Turn.OwnerID = turn.Sequence+1, first.String()
	if next, err := apply(later, true, guardianDice(failFace)...); err != nil || len(next.Saves) != 1 || g.rows() != 4 {
		t.Fatalf("later turn: %+v %v", next, err)
	}
	// Ending the cast forces no further save.
	g.act(srd521.EndConcentration)
	later.ActionID, later.Turn.Sequence = uuid.New(), turn.Sequence+2
	if none, err := apply(later, true); err != nil || len(none.Saves) != 0 || g.dice.calls != 0 || g.rows() != 4 {
		t.Fatalf("after ending: %+v %v", none, err)
	}
	if g.number(`SELECT count(*) FROM concentration_casts WHERE id=$1`, cast.ActionID) != 1 {
		t.Fatal("cast identity lost")
	}
}
