//go:build integration

package handlers_test

import (
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

func newNativeWarlock(t *testing.T) *classTable {
	t.Helper()
	return newNativeWarlockWithInvocation(t, "armor-of-shadows")
}

func newNativeWarlockWithInvocation(t *testing.T, invocation string) *classTable {
	return newNativeWarlockLoadout(t, invocation, "expeditious-retreat", "charm-person")
}

func newNativeWarlockPrepared(t *testing.T, first, second string) *classTable {
	return newNativeWarlockLoadout(t, "armor-of-shadows", first, second)
}

func newNativeWarlockLoadout(t *testing.T, invocation, first, second string) *classTable {
	t.Helper()
	ctx := t.Context()
	q := statedb.New(testPool)
	handler := handlers.NewStartupHandlers(&creationProvider{t: t}, q, nil, testPool)
	router := chi.NewRouter()
	const secret = "isolated-warlock-native-http"
	router.Use(auth.NewJWTMiddleware(secret, q, nil).Authenticate)
	router.Post("/api/v1/campaigns/start/world", handler.BuildWorld)
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	draft := strings.Replace(`{"name":"Native Warlock","profile":{"genre":"fantasy","tone":"hopeful","themes":[]},"character_profile":{"name":"Native Warlock","concept":"Human Warlock","background":"Soldier","rules_choices":{"origin":"Human","class":"Warlock","background":"Soldier","warlock":{"alignment":"Lawful Good","class_skills":["arcana","deception"],"invocation":"armor-of-shadows","cantrips":["eldritch-blast","mage-hand"],"prepared":["expeditious-retreat","charm-person"]}}},"rules_version":"srd-5.2.1","rules_mode":"crunch"}`, `"invocation":"armor-of-shadows"`, `"invocation":"`+invocation+`"`, 1)
	selections, err := json.Marshal([]string{first, second})
	if err != nil {
		t.Fatal(err)
	}
	draft = strings.Replace(draft, `["expeditious-retreat","charm-person"]`, string(selections), 1)
	post := func(payload string, signedIn bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/campaigns/start/world", strings.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		if signedIn {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	if rejected := post(draft, false); rejected.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated startup: %d %s", rejected.Code, rejected.Body.String())
	}
	if rejected := post(strings.Replace(draft, "[\"arcana\",\"deception\"]", "[\"arcana\",\"arcana\"]", 1), true); rejected.Code != http.StatusBadRequest {
		t.Fatalf("duplicate skill startup: %d %s", rejected.Code, rejected.Body.String())
	}
	rec := post(draft, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("Warlock HTTP startup: %d %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Campaign struct {
			ID uuid.UUID `json:"id"`
		} `json:"campaign"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	c := &classTable{t: t, campaign: response.Campaign.ID, dice: &lifecycleIntegrationDice{}, queries: q}
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, "DELETE FROM campaigns WHERE id=$1", c.campaign) })
	rows, err := q.GetPlayerCharacterByCampaign(ctx, dbutil.ToPgtype(c.campaign))
	c.must(err)
	if len(rows) != 1 || dbutil.FromPgtype(rows[0].UserID) != testUserID || !rows[0].CurrentLocationID.Valid {
		t.Fatalf("startup actor %+v", rows)
	}
	c.actor = dbutil.FromPgtype(rows[0].ID)
	c.location = dbutil.FromPgtype(rows[0].CurrentLocationID)
	var alignment string
	c.must(testPool.QueryRow(ctx, `SELECT stats#>>'{srd521,creation_choices,origin,alignment}' FROM player_characters WHERE id=$1`, c.actor).Scan(&alignment))
	if alignment != "Lawful Good" {
		t.Fatalf("pending origin alignment %q", alignment)
	}

	// An unrelated saved note must survive confirmation and replay.
	c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{custom}','{"keep":7}') WHERE id=$1`, c.actor)
	return c
}

func TestIntegrationNativeWarlockLanding1480(t *testing.T) {
	for _, packageID := range []string{"a", "b"} {
		t.Run(packageID, func(t *testing.T) {
			c := newNativeWarlock(t)
			if c.sheet().Spellcasting != nil {
				t.Fatal("pending creation cast before equipment")
			}
			var original int
			c.must(testPool.QueryRow(t.Context(), "SELECT COUNT(*) FROM items WHERE player_character_id=$1", c.actor).Scan(&original))
			if original != 0 {
				t.Fatalf("pending equipment %d", original)
			}
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: packageID}
			preview := c.prepare(intent)
			if !preview.Available {
				t.Fatalf("equipment preview %+v", preview)
			}
			receipt := confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})
			sheet := c.sheet()
			if sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "charisma" || sheet.Proficiency.Value != 2 || sheet.MaxHP.Value != 10 || !srd521.HasFeature(sheet, srd521.FeatureArmorOfShadows) {
				t.Fatalf("native sheet %+v", sheet)
			}
			if c.prepare(intent).Available {
				t.Fatal("equipment allowed a second time")
			}
			records, err := testPool.Query(t.Context(), `SELECT coalesce(properties->>'srd521_id',''), item_type, quantity, equipped, coalesce((properties->>'srd521_gold')::int,0) FROM items WHERE player_character_id=$1`, c.actor)
			c.must(err)
			type equipment struct {
				kind     string
				quantity int
			}
			actual := map[string]equipment{}
			gold := 0
			for records.Next() {
				var id string
				var e equipment
				var equipped bool
				var coins int
				c.must(records.Scan(&id, &e.kind, &e.quantity, &equipped, &coins))
				if equipped {
					t.Fatalf("starting item equipped: %q", id)
				}
				if id == "" {
					if gold != 0 || coins < 1 || e.kind != "misc" || e.quantity != 1 {
						t.Fatalf("unexpected coin row %d %+v", coins, e)
					}
					gold = coins
					continue
				}
				if _, exists := actual[id]; exists {
					t.Fatalf("duplicate item row %q", id)
				}
				actual[id] = e
			}
			c.must(records.Err())
			records.Close()
			expected := map[string]equipment{}
			expectedGold := 100
			if packageID == "a" {
				expected = map[string]equipment{"leather-armor": {"armor", 1}, "sickle": {"weapon", 1}, "dagger": {"weapon", 2}, "arcane-focus-orb": {"misc", 1}, "book-occult-lore": {"misc", 1}, "backpack": {"misc", 1}, "book": {"misc", 1}, "ink": {"misc", 1}, "ink-pen": {"misc", 1}, "lamp": {"misc", 1}, "oil": {"misc", 10}, "parchment": {"misc", 10}, "tinderbox": {"misc", 1}}
				expectedGold = 15
			}
			if !reflect.DeepEqual(actual, expected) || gold != expectedGold || receipt.GoldPieces != expectedGold {
				t.Fatalf("inventory %v, gold %d, receipt %+v; want %v, %d", actual, gold, receipt, expected, expectedGold)
			}

			var finalAlignment string
			c.must(testPool.QueryRow(t.Context(), `SELECT stats#>>'{srd521_warlock_admission,origin,alignment}' FROM player_characters WHERE id=$1`, c.actor).Scan(&finalAlignment))
			if finalAlignment != "Lawful Good" {
				t.Fatalf("confirmed alignment %q", finalAlignment)
			}
			var backpack uuid.UUID
			if packageID == "a" {
				c.must(testPool.QueryRow(t.Context(), `SELECT id FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'='backpack'`, c.actor).Scan(&backpack))
				unpack := game.ActionIntent{Kind: srd521.ItemUse, EntryID: backpack.String() + ":unpack"}
				p := c.prepare(unpack)
				if p.Available {
					t.Fatalf("already allocated pack can be opened: %+v", p)
				}
				c.refused(engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}, engine.ErrActionRefresh)
			}
			foe := c.foe(60, "none")
			c.confirm(c.request(game.ActionIntent{Kind: combat.EncounterStart}, foe), 14, 0)
			spend := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.ExpeditiousRetreatSpell, SlotLevel: 1}
			if p := c.prepare(spend); !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-1", Amount: 1}) {
				t.Fatalf("native paid cast preview %+v", p)
			}
			c.confirm(c.request(spend, c.actor))
			var used int
			c.must(testPool.QueryRow(t.Context(), `SELECT (stats#>>'{srd521,features,pact_slots_spent}')::int FROM player_characters WHERE id=$1`, c.actor).Scan(&used))
			if used != 1 {
				t.Fatalf("Pact slot used %d", used)
			}
			if c.prepare(game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "b"}).Available {
				t.Fatal("re-entry allowed")
			}
		})
	}
}

func TestIntegrationNativeWarlockEquipmentRace1480(t *testing.T) {
	c := newNativeWarlock(t)
	intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: "a"}
	chosen := c.request(intent, uuid.Nil)
	f := &featureTable{spatialFixture: &spatialFixture{t: t, campaign: c.campaign, actor: c.actor}, faces: &fallFaces{}}
	won, saved := f.races(chosen)
	f.replays(won, saved)
	var coins int
	c.must(testPool.QueryRow(t.Context(), `SELECT COUNT(*) from items WHERE player_character_id=$1 and (properties->>'srd521_gold')::int=15`, c.actor).Scan(&coins))
	if coins != 1 {
		t.Fatalf("race produced %d coin grants", coins)
	}
}
