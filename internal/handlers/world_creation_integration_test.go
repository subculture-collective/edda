//go:build integration

package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/rules"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/world"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const creationSkeleton = `{"factions":[{"name":"Guild"}],"locations":[{"name":"Gate","location_type":"city"}],"npcs":[{"name":"Guard","faction":"Guild","location":"Gate"}],"world_facts":[{"fact":"The roads are old.","category":"history"}],"starting_location":"Gate"}`
const creationScene = `{"narrative":"You reach the gate.","choices":["Enter","Wait"]}`

type creationProvider struct {
	llm.Provider
	t      *testing.T
	calls  int
	failAt int
	cancel context.CancelFunc
}

func (p *creationProvider) Complete(ctx context.Context, _ []llm.Message, _ []llm.Tool) (*llm.Response, error) {
	p.t.Helper()
	// Model calls must finish before any connection is held by creation.
	if n := testPool.Stat().AcquiredConns(); n != 0 {
		p.t.Fatalf("model called while %d database connections were held", n)
	}
	p.calls++
	if p.calls == p.failAt {
		return nil, errors.New("injected model failure")
	}
	if p.cancel != nil && p.calls == 2 {
		p.cancel()
		return nil, ctx.Err()
	}
	if p.calls == 1 {
		return &llm.Response{Content: creationSkeleton}, nil
	}
	return &llm.Response{Content: creationScene}, nil
}

func creationInput(userID uuid.UUID) world.OrchestratorInput {
	return world.OrchestratorInput{
		Name: "Atomic creation", UserID: userID,
		Profile:          &world.CampaignProfile{Genre: "fantasy", Tone: "hopeful", Themes: []string{}},
		CharacterProfile: &world.CharacterProfile{Name: "Scout", Concept: "ranger"},
		SpawnPackage: &world.CharacterSpawnPackage{
			Items:         []world.StarterItem{{Name: "Lantern", ItemType: "misc", Quantity: 1}},
			KnownFacts:    []world.StarterKnownFact{{Fact: "I know this road.", Category: "history"}},
			Relationships: []world.StarterRelationship{{TargetEntityType: "npc", TargetEntityID: uuid.New(), RelationshipType: "knows"}},
		},
	}
}

func assertNoCreationRows(t *testing.T, userID uuid.UUID) {
	t.Helper()
	var count int
	if err := testPool.QueryRow(context.Background(), "SELECT count(*) FROM campaigns WHERE created_by = $1", userID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("failed creation left %d campaigns", count)
	}
	for _, table := range []string{"factions", "locations", "npcs", "world_facts", "player_characters", "items", "entity_relationships", "session_logs"} {
		// Every owned row must still have an existing campaign, even after rollback.
		sql := fmt.Sprintf("SELECT count(*) FROM %s c LEFT JOIN campaigns p ON p.id = c.campaign_id WHERE p.id IS NULL", table)
		if err := testPool.QueryRow(context.Background(), sql).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatalf("%s has %d orphan rows", table, count)
		}
	}
}

func TestIntegrationWorldCreationRollbackAndRetry(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	user, err := q.CreateUser(ctx, "creation-"+uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	userID := dbutil.FromPgtype(user.ID)
	input := creationInput(userID)
	// Each write boundary fails separately, including the second world-fact
	// write for the spawn package and the relationship awareness update.
	stages := []struct {
		name, table, event, when string
		deferred                 bool
	}{
		{name: "campaign", table: "campaigns", event: "INSERT"},
		{name: "faction", table: "factions", event: "INSERT"},
		{name: "location", table: "locations", event: "INSERT"},
		{name: "npc", table: "npcs", event: "INSERT"},
		{name: "world fact", table: "world_facts", event: "INSERT", when: "WHEN (NEW.source = 'world_generation')"},
		{name: "character", table: "player_characters", event: "INSERT"},
		{name: "item", table: "items", event: "INSERT"},
		{name: "spawn fact", table: "world_facts", event: "INSERT", when: "WHEN (NEW.source = 'character_spawn')"},
		{name: "relationship", table: "entity_relationships", event: "INSERT"},
		{name: "relationship awareness", table: "entity_relationships", event: "UPDATE"},
		{name: "scene", table: "session_logs", event: "INSERT"},
		{name: "commit", table: "session_logs", event: "INSERT", deferred: true},
	}
	_, err = testPool.Exec(ctx, `CREATE FUNCTION fail_creation_write() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected creation failure'; END $$`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := testPool.Exec(ctx, "DROP FUNCTION fail_creation_write() CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	for _, stage := range stages {
		t.Run(stage.name, func(t *testing.T) {
			timing, kind, deferral := "BEFORE", "", ""
			if stage.deferred {
				timing, kind, deferral = "AFTER", "CONSTRAINT ", "DEFERRABLE INITIALLY DEFERRED"
			}
			sql := fmt.Sprintf("CREATE %sTRIGGER fail_creation %s %s ON %s %s FOR EACH ROW %s EXECUTE FUNCTION fail_creation_write()", kind, timing, stage.event, stage.table, deferral, stage.when)
			if _, err := testPool.Exec(ctx, sql); err != nil {
				t.Fatal(err)
			}
			result, err := world.NewOrchestrator(&creationProvider{t: t}, q).Run(ctx, input, nil)
			if _, dropErr := testPool.Exec(ctx, "DROP TRIGGER fail_creation ON "+stage.table); dropErr != nil {
				t.Fatal(dropErr)
			}
			if err == nil || result != nil {
				t.Fatalf("expected failed creation, got result=%v err=%v", result, err)
			}
			assertNoCreationRows(t, userID)
			// Retry from the same wizard input creates exactly one complete aggregate.
			result, err = world.NewOrchestrator(&creationProvider{t: t}, q).Run(ctx, input, nil)
			if err != nil {
				t.Fatal(err)
			}
			campaigns, err := q.ListCampaignsByUser(ctx, user.ID)
			if err != nil || len(campaigns) != 1 {
				t.Fatalf("retry campaigns=%d err=%v", len(campaigns), err)
			}
			for table, want := range map[string]int{"factions": 1, "locations": 1, "npcs": 1, "world_facts": 2, "player_characters": 1, "items": 1, "entity_relationships": 1, "session_logs": 1} {
				var count int
				if err := testPool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE campaign_id = $1", result.Campaign.ID).Scan(&count); err != nil {
					t.Fatal(err)
				}
				if count != want {
					t.Fatalf("%s count=%d want=%d", table, count, want)
				}
			}
			if result.Campaign.RulesVersion != "legacy" {
				t.Fatalf("omitted rules version = %q", result.Campaign.RulesVersion)
			}
			if result.Campaign.Status != "active" {
				t.Fatalf("status=%s", result.Campaign.Status)
			}
			if err := q.DeleteCampaign(ctx, result.Campaign.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, failAt := range []int{1, 2} {
		t.Run(fmt.Sprintf("model failure %d", failAt), func(t *testing.T) {
			result, err := world.NewOrchestrator(&creationProvider{t: t, failAt: failAt}, q).Run(ctx, input, nil)
			if err == nil || result != nil {
				t.Fatalf("result=%v err=%v", result, err)
			}
			assertNoCreationRows(t, userID)
		})
	}
	t.Run("cancelled generation", func(t *testing.T) {
		cancelledCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		result, err := world.NewOrchestrator(&creationProvider{t: t, cancel: cancel}, q).Run(cancelledCtx, input, nil)
		if !errors.Is(err, context.Canceled) || result != nil {
			t.Fatalf("result=%v err=%v", result, err)
		}
		assertNoCreationRows(t, userID)
	})
	t.Run("cancelled persistence", func(t *testing.T) {
		cancelledCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		result, err := world.NewOrchestrator(&creationProvider{t: t}, q).Run(cancelledCtx, input, func(stage string) {
			if stage == "Bringing your character to life…" {
				cancel()
			}
		})
		if err == nil || result != nil {
			t.Fatalf("result=%v err=%v", result, err)
		}
		assertNoCreationRows(t, userID)
	})
}

func TestIntegrationSRDMartialCreationPersistsOnlySupportedBuild(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	user, err := q.CreateUser(ctx, "srd-creation-"+uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	userID := dbutil.FromPgtype(user.ID)
	input := creationInput(userID)
	input.Name = "SRD creation " + uuid.NewString()
	input.CharacterProfile = &world.CharacterProfile{Name: "Mira", Concept: "human fighter", Background: "Soldier", Personality: "Lawful Good"}
	input.RulesVersion = domain.RulesVersionSRD521
	input.SpawnPackage = &world.CharacterSpawnPackage{Items: []world.StarterItem{{Name: "Unearned magic sword", ItemType: "weapon", Quantity: 10}}}

	// Incomplete choices fail before inference; generation and gear failures
	// leave no playable campaign. The same complete input can then be retried.
	invalid := input
	invalid.CharacterProfile = &world.CharacterProfile{Name: "Mira", Concept: "elf fighter", Background: "Soldier"}
	provider := &creationProvider{t: t}
	if result, err := world.NewOrchestrator(provider, q).Run(ctx, invalid, nil); err == nil || result != nil || provider.calls != 0 {
		t.Fatalf("incomplete creation result=%+v error=%v calls=%d", result, err, provider.calls)
	}
	assertNoCreationRows(t, userID)
	invalidVersion := input
	invalidVersion.RulesVersion = "unreleased"
	provider = &creationProvider{t: t}
	if result, err := world.NewOrchestrator(provider, q).Run(ctx, invalidVersion, nil); err == nil || result != nil || provider.calls != 0 {
		t.Fatalf("unknown rules version admitted: result=%+v error=%v calls=%d", result, err, provider.calls)
	}
	if result, err := world.NewOrchestrator(&creationProvider{t: t, failAt: 2}, q).Run(ctx, input, nil); err == nil || result != nil {
		t.Fatalf("generation failure result=%+v error=%v", result, err)
	}
	assertNoCreationRows(t, userID)
	if _, err := testPool.Exec(ctx, `CREATE FUNCTION fail_srd_gear() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected SRD gear failure'; END $$; CREATE TRIGGER fail_srd_gear BEFORE INSERT ON items FOR EACH ROW WHEN (NEW.name='Shield') EXECUTE FUNCTION fail_srd_gear()`); err != nil {
		t.Fatal(err)
	}
	failed, creationErr := world.NewOrchestrator(&creationProvider{t: t}, q).Run(ctx, input, nil)
	if _, err := testPool.Exec(ctx, `DROP TRIGGER fail_srd_gear ON items; DROP FUNCTION fail_srd_gear()`); err != nil {
		t.Fatal(err)
	}
	if creationErr == nil || failed != nil {
		t.Fatalf("equipment failure result=%+v error=%v", failed, creationErr)
	}
	assertNoCreationRows(t, userID)
	result, err := world.NewOrchestrator(&creationProvider{t: t}, q).Run(ctx, input, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testPool.Exec(context.Background(), `DELETE FROM campaigns WHERE id=$1`, result.Campaign.ID)
	})
	if result.Campaign.RulesVersion != string(domain.RulesVersionSRD521) {
		t.Fatalf("rules version = %q", result.Campaign.RulesVersion)
	}
	pc, err := q.GetPlayerCharacterByCampaign(ctx, result.Campaign.ID)
	if err != nil || len(pc) != 1 {
		t.Fatalf("characters = %d, err = %v", len(pc), err)
	}
	if pc[0].Status != "active" || pc[0].Hp != 12 || pc[0].MaxHp != 12 {
		t.Fatalf("character state = %+v", pc[0])
	}
	if reloaded, err := srd521.Project(pc[0].Stats, 1, int(pc[0].Hp), int(pc[0].MaxHp), 0); err != nil || !strings.Contains(reloaded.StartingScores, "Soldier): STR 15 + 1, DEX 14 + 1, CON 13 + 1") {
		t.Fatalf("starting score record missing after reload: %v", err)
	}
	if !strings.Contains(string(pc[0].Stats), "Lawful Good") {
		t.Fatal("descriptive guided choices were lost")
	}
	sheet, err := srd521.Project(pc[0].Stats, int(pc[0].Level), int(pc[0].Hp), int(pc[0].MaxHp), int(pc[0].Experience))
	if err != nil || sheet.Defenses["armor-class"].Value != 19 || sheet.Skills["intimidation"].Value != 3 {
		t.Fatalf("projected sheet = %+v, err = %v", sheet, err)
	}
	items, err := q.ListItemsByPlayer(ctx, statedb.ListItemsByPlayerParams{CampaignID: result.Campaign.ID, PlayerCharacterID: pc[0].ID})
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 8 {
		t.Fatalf("expected only eight catalogue inventory rows, got %+v", items)
	}
	gotEquipment := map[string]statedb.Item{}
	for _, item := range items {
		gotEquipment[item.Name] = item
	}
	for _, name := range []string{"Chain Mail", "Shield", "Longsword", "Greatsword", "Flail", "Javelin", "Dungeoneer's Pack", "Coin Pouch (29 GP)"} {
		if _, ok := gotEquipment[name]; !ok {
			t.Fatalf("missing initial equipment %q in %+v", name, items)
		}
	}
	if !gotEquipment["Chain Mail"].Equipped || !gotEquipment["Shield"].Equipped || !gotEquipment["Longsword"].Equipped || !strings.Contains(string(gotEquipment["Longsword"].Properties), "longsword") {
		t.Fatalf("items = %+v, err = %v", items, err)
	}
}

func TestIntegrationWorldCreationRequiredSetup(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	user, err := q.CreateUser(ctx, "setup-"+uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	userID := dbutil.FromPgtype(user.ID)
	input := creationInput(userID)
	request := func(t *testing.T, mode string) *httptest.ResponseRecorder {
		t.Helper()
		// Required setup uses the transaction's database, even without a separate pool.
		h := handlers.NewStartupHandlers(&creationProvider{t: t}, q, log.Default(), nil)
		router := chi.NewRouter()
		router.Use(auth.NewNoOpMiddleware(userID).Authenticate)
		router.Post("/world", h.BuildWorld)
		body, err := json.Marshal(api.WorldBuildRequest{Name: input.Name, Profile: input.Profile, CharacterProfile: input.CharacterProfile, RulesMode: mode})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/world", bytes.NewReader(body)))
		return rec
	}
	_, err = testPool.Exec(ctx, `CREATE FUNCTION fail_required_setup() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected required setup failure'; END $$`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := testPool.Exec(ctx, "DROP FUNCTION fail_required_setup() CASCADE"); err != nil {
			t.Error(err)
		}
	}()
	for _, stage := range []struct{ name, table, event string }{
		{"clock", "campaign_time", "INSERT"},
		{"rules", "campaigns", "UPDATE"},
		{"feats", "feat_definitions", "INSERT"},
		{"skills", "skill_definitions", "INSERT"},
	} {
		t.Run(stage.name, func(t *testing.T) {
			sql := fmt.Sprintf("CREATE TRIGGER fail_setup BEFORE %s ON %s FOR EACH ROW EXECUTE FUNCTION fail_required_setup()", stage.event, stage.table)
			if _, err := testPool.Exec(ctx, sql); err != nil {
				t.Fatal(err)
			}
			rec := request(t, "crunch")
			if _, err := testPool.Exec(ctx, "DROP TRIGGER fail_setup ON "+stage.table); err != nil {
				t.Fatal(err)
			}
			if rec.Code != http.StatusInternalServerError {
				t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), `"campaign"`) {
				t.Fatalf("failed setup returned a campaign: %s", rec.Body.String())
			}
			assertNoCreationRows(t, userID)
			for _, table := range []string{"campaign_time", "feat_definitions", "skill_definitions"} {
				var count int
				if err := testPool.QueryRow(ctx, "SELECT count(*) FROM "+table+" c LEFT JOIN campaigns p ON p.id=c.campaign_id WHERE p.id IS NULL").Scan(&count); err != nil {
					t.Fatal(err)
				}
				if count != 0 {
					t.Fatalf("%s has %d orphan rows", table, count)
				}
			}
		})
	}
	for _, mode := range []string{"", "narrative", "crunch"} {
		t.Run("success "+mode, func(t *testing.T) {
			rec := request(t, mode)
			if rec.Code != http.StatusOK {
				t.Fatalf("got %d: %s", rec.Code, rec.Body.String())
			}
			var resp api.WorldBuildResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
				t.Fatal(err)
			}
			id, err := uuid.Parse(resp.Campaign.ID)
			if err != nil {
				t.Fatal(err)
			}
			saved, err := q.GetCampaignByID(ctx, dbutil.ToPgtype(id))
			if err != nil {
				t.Fatal(err)
			}
			want := mode
			if want == "" {
				want = "narrative"
			}
			if resp.Campaign.RulesMode != want || saved.RulesMode != want {
				t.Fatalf("response mode=%s saved=%s want=%s", resp.Campaign.RulesMode, saved.RulesMode, want)
			}
			var day, hour, minute int
			if err := testPool.QueryRow(ctx, "SELECT day,hour,minute FROM campaign_time WHERE campaign_id=$1", id).Scan(&day, &hour, &minute); err != nil {
				t.Fatal(err)
			}
			if day != 1 || hour != 8 || minute != 0 {
				t.Fatalf("clock=%d/%d:%d", day, hour, minute)
			}
			for table, wantCount := range map[string]int{"player_characters": 1, "session_logs": 1, "feat_definitions": 0, "skill_definitions": 0} {
				if want == "crunch" && table == "feat_definitions" {
					wantCount = len(rules.DefaultFeats)
				}
				if want == "crunch" && table == "skill_definitions" {
					wantCount = len(rules.DefaultSkills)
				}
				var count int
				if err := testPool.QueryRow(ctx, "SELECT count(*) FROM "+table+" WHERE campaign_id=$1", id).Scan(&count); err != nil {
					t.Fatal(err)
				}
				if count != wantCount {
					t.Fatalf("%s count=%d want=%d", table, count, wantCount)
				}
			}
			if err := q.DeleteCampaign(ctx, saved.ID); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestIntegrationSRDCasterCreationCanCast(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	input := creationInput(testUserID)
	input.RulesVersion = domain.RulesVersionSRD521
	input.CharacterProfile = &world.CharacterProfile{Name: "Acolyte", Concept: "human cleric", Background: "Acolyte"}
	input.SpawnPackage = &world.CharacterSpawnPackage{Items: []world.StarterItem{{Name: "Unearned wand", ItemType: "weapon", Quantity: 1}}}
	result, err := world.NewOrchestrator(&creationProvider{t: t}, q).Run(ctx, input, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, result.Campaign.ID) })
	pcs, err := q.GetPlayerCharacterByCampaign(ctx, result.Campaign.ID)
	if err != nil || len(pcs) != 1 {
		t.Fatalf("pcs=%v err=%v", pcs, err)
	}
	pc := pcs[0]
	sheet, err := srd521.Project(pc.Stats, 1, int(pc.Hp), int(pc.MaxHp), 0)
	if err != nil || sheet.Spellcasting.Modifier.Value != 3 || sheet.Resources[0].Current != 2 {
		t.Fatalf("sheet=%+v err=%v", sheet, err)
	}
	if reloaded, err := srd521.Project(pc.Stats, 1, int(pc.Hp), int(pc.MaxHp), 0); err != nil || !strings.Contains(reloaded.StartingScores, "Acolyte): STR 10, DEX 12, CON 14, INT 8 + 1, WIS 15 + 1, CHA 13 + 1") {
		t.Fatalf("starting score record missing after reload: %v", err)
	}
	items, err := q.ListItemsByPlayer(ctx, statedb.ListItemsByPlayerParams{CampaignID: result.Campaign.ID, PlayerCharacterID: pc.ID})
	if err != nil || len(items) != 6 {
		t.Fatalf("items=%+v err=%v", items, err)
	}
	names := map[string]bool{}
	for _, item := range items {
		names[item.Name] = true
	}
	for _, name := range []string{"Calligrapher's Supplies", "Prayer Book", "Holy Symbol", "Parchment (10)", "Robe", "Coin Pouch (118 GP)"} {
		if !names[name] {
			t.Fatalf("missing %s", name)
		}
	}
	campaign, actor, err := game.ReadActionSnapshot(ctx, testPool, dbutil.FromPgtype(result.Campaign.ID), dbutil.FromPgtype(pc.ID), testUserID, false)
	if err != nil {
		t.Fatal(err)
	}
	intent := game.ActionIntent{ActorID: actor.ID, Kind: srd521.SpellCast, EntryID: "cure-wounds", SlotLevel: 1}
	prepared, err := game.PrepareStoredAction(ctx, testPool, campaign, actor, intent, false)
	if err != nil || !prepared.Preview.Available {
		t.Fatalf("prepared=%+v err=%v", prepared, err)
	}
	e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(&castingDice{}))
	if err != nil {
		t.Fatal(err)
	}
	cast, err := e.ConfirmAction(ctx, campaign.ID, engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: prepared.Preview.ExpectedRevision, Intent: intent, TargetID: actor.ID})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cast.Narrative, "1 level 1 slots remain") {
		t.Fatal(cast.Narrative)
	}
}

func TestIntegrationSupportedScoreChoices(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	for _, tc := range []struct {
		class, background, method, adjustment string
		values                                []int
		hp                                    int
	}{
		{"Fighter", "Soldier", "random", "increase-all-three", []int{15, 3, 18, 15, 3, 18}, 14},
		{"Cleric", "Acolyte", "random", "increase-all-three", []int{15, 3, 18, 15, 3, 18}, 12},
		{"Fighter", "Soldier", "standard", "increase-strength-2-constitution-1", []int{15, 14, 13, 8, 10, 12}, 12},
		{"Cleric", "Acolyte", "point-cost", "increase-all-three", []int{8, 8, 8, 15, 15, 15}, 7},
		{"Fighter", "Soldier", "point-cost", "increase-all-three", []int{8, 8, 8, 8, 8, 8}, 9},
		{"Fighter", "Soldier", "standard", "increase-all-three", []int{15, 14, 13, 8, 10, 12}, 12},
	} {
		t.Run(tc.class+"/"+tc.method, func(t *testing.T) {
			input := creationInput(testUserID)
			input.RulesVersion = domain.RulesVersionSRD521
			input.CharacterProfile = &world.CharacterProfile{Name: "Mira", Concept: "Human " + tc.class, Background: tc.background}
			input.ScorePolicy = srd521.ScorePolicy{Standard: tc.method == "standard", PointCost: tc.method == "point-cost", Random: tc.method == "random"}
			result, err := world.NewOrchestrator(&creationProvider{t: t}, q).Run(ctx, input, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _, _ = testPool.Exec(ctx, "DELETE FROM campaigns WHERE id=$1", result.Campaign.ID) })
			pcs, err := q.GetPlayerCharacterByCampaign(ctx, result.Campaign.ID)
			if err != nil || len(pcs) != 1 {
				t.Fatal(err)
			}
			c := &classTable{t: t, campaign: dbutil.FromPgtype(result.Campaign.ID), actor: dbutil.FromPgtype(pcs[0].ID), queries: q, dice: &lifecycleIntegrationDice{}}
			intent := func(id string) game.ActionIntent { return game.ActionIntent{Kind: srd521.ChooseOrigin, EntryID: id} }
			compete := func(final engine.PreparedAction, rolls []int) engine.PreparedAction {
				t.Helper()
				c.dice.calls, c.dice.values = 0, slices.Clone(rolls)
				other := final
				other.ActionID = uuid.New()
				done := make(chan error, 2)
				for _, req := range []engine.PreparedAction{final, other} {
					e := c.engine()
					go func() { _, err := e.ConfirmAction(ctx, c.campaign, req); done <- err }()
				}
				first, second := <-done, <-done
				// The losing engine can observe either the turn lock or the committed revision.
				loser := errors.Join(first, second)
				if (first == nil) == (second == nil) || (!errors.Is(loser, engine.ErrActionRefresh) && !errors.Is(loser, engine.ErrTurnInProgress)) {
					t.Fatalf("concurrent confirmations %v %v", first, second)
				}
				var count int
				c.must(testPool.QueryRow(ctx, "SELECT count(*) FROM turn_attempts WHERE campaign_id=$1 AND id IN ($2,$3)", c.campaign, final.ActionID, other.ActionID).Scan(&count))
				if count != 1 {
					t.Fatalf("saved %d final attempts", count)
				}
				var winner uuid.UUID
				c.must(testPool.QueryRow(ctx, "SELECT id FROM turn_attempts WHERE campaign_id=$1 AND id IN ($2,$3)", c.campaign, final.ActionID, other.ActionID).Scan(&winner))
				final.ActionID = winner
				if c.dice.calls != len(rolls) {
					t.Fatalf("used %d dice across competing confirmations", c.dice.calls)
				}
				return final
			}
			entry := "method-" + tc.method
			var dice []int
			if tc.method == "random" {
				entry = "roll-abilities"
				dice = slices.Repeat([]int{5, 4, 3, 0, 0, 0, 0, 0, 5, 5, 5, 1}, 2)
			}
			if options := c.sheet().CreationChoices; len(options) != 1 || options[0].EntryID != entry {
				t.Fatalf("policy: %+v", options)
			}
			before := campaignSnapshot(t, c.campaign)
			request := c.request(intent(entry), uuid.Nil)
			if c.dice.calls != 0 || before != campaignSnapshot(t, c.campaign) {
				t.Fatal("preview consumed dice or wrote")
			}
			if tc.method == "random" {
				c.rollsBack(request, dice, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
			}
			request = compete(request, dice)
			resultRoll := c.confirm(request)
			replay := c.confirm(request)
			if resultRoll.TurnNumber != replay.TurnNumber || c.prepare(intent("roll-abilities")).Available {
				t.Fatal("method reopened")
			}
			if tc.method == "random" {
				lines := c.sheet().OriginResults
				if len(lines) != 6 || lines[0] != "4d6: [6 5 4 1] → 15" || lines[1] != "4d6: [1 1 1 1] → 3" || lines[2] != "4d6: [6 6 6 2] → 18" {
					t.Fatal(lines)
				}
				if c.prepare(intent("assign-strength-14")).Available {
					t.Fatal("forged total")
				}
			}
			conflict := request
			conflict.Intent.EntryID = "invalid-method"
			c.refused(conflict, engine.ErrActionIDConflict)
			for i, name := range []string{"strength", "dexterity", "constitution", "intelligence", "wisdom", "charisma"} {
				if c.prepare(intent("assign-" + name + "-16")).Available {
					t.Fatal("16 offered")
				}
				c.confirm(c.request(intent(fmt.Sprintf("assign-%s-%d", name, tc.values[i])), uuid.Nil))
			}
			if c.prepare(intent("increase-strength-2-wisdom-1")).Available {
				t.Fatal("unlisted adjustment")
			}
			final := c.request(intent(tc.adjustment), uuid.Nil)
			c.rollsBack(final, nil, [2]string{"player_characters", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"})
			final = compete(final, nil)
			c.confirm(final)
			final.ActionID = uuid.New()
			c.refused(final, engine.ErrActionRefresh)
			if tc.method == "random" {
				lines := c.sheet().OriginResults
				tui, err := c.engine().OriginResults(engine.WithActor(ctx, c.actor), c.campaign)
				if err != nil || len(lines) != 6 || !slices.Equal(tui, lines) {
					t.Fatal("lost dice after assignment", err)
				}
				var leaked bool
				c.must(testPool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND concat(player_input,llm_response,tool_calls::text) ~* '4d6|origin_results|rolls|roll-abilities|assign-strength')`, c.campaign).Scan(&leaked))
				if leaked {
					t.Fatal("dice or private choice in history")
				}
				router := chi.NewRouter()
				router.Use(auth.NewNoOpMiddleware(uuid.New()).Authenticate)
				router.Get("/campaigns/{id}/character", (&handlers.CharacterHandlers{Queries: q, Pool: testPool}).GetCharacter)
				w := httptest.NewRecorder()
				router.ServeHTTP(w, httptest.NewRequest("GET", "/campaigns/"+c.campaign.String()+"/character", nil))
				if w.Code != 404 || strings.Contains(w.Body.String(), "4d6") {
					t.Fatal("foreign read", w.Code)
				}
			}
			sheet := c.sheet()
			if len(sheet.CreationChoices) != 0 || sheet.HP.Value != tc.hp || sheet.MaxHP.Value != tc.hp || !strings.Contains(sheet.StartingScores, tc.background) {
				t.Fatalf("hp=%d scores=%s", sheet.HP.Value, sheet.StartingScores)
			}
			if tc.class == "Fighter" && tc.method == "point-cost" {
				for _, name := range []string{"strength", "dexterity", "constitution", "intelligence", "wisdom", "charisma"} {
					want := 8
					if name == "strength" || name == "dexterity" || name == "constitution" {
						want++
					}
					if sheet.Abilities[name].Score != want {
						t.Fatal("unspent points changed", name)
					}
				}
			}
			if tc.class == "Fighter" && tc.method == "standard" && tc.adjustment == "increase-all-three" {
				// Restoring a stale policy alongside a complete standard assignment
				// used to reopen creation because the scores exactly match the defaults.
				if sheet.Abilities["strength"].Score != 16 || sheet.Abilities["dexterity"].Score != 15 || sheet.Abilities["constitution"].Score != 14 {
					t.Fatal("all-three adjustment missing")
				}
				_, err := testPool.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_creation,pending_scores}',($2::jsonb)#>'{srd521_creation,pending_scores}') WHERE id=$1`, c.actor, pcs[0].Stats)
				c.must(err)
				before := campaignSnapshot(t, c.campaign)
				if c.prepare(intent("method-standard")).Available {
					t.Fatal("stale policy restored generation")
				}
				if before != campaignSnapshot(t, c.campaign) {
					t.Fatal("preview wrote")
				}
			}

		})
	}
}
