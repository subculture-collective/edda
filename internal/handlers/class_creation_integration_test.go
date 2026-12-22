//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// creationAPI is the signed-in player's side of guided creation.
type creationAPI struct {
	t       *testing.T
	router  http.Handler
	token   string
	queries *statedb.Queries
}

func newCreationAPI(t *testing.T) *creationAPI {
	t.Helper()
	q := statedb.New(testPool)
	handler := handlers.NewStartupHandlers(&creationProvider{t: t}, q, nil, testPool)
	const secret = "class-creation-http"
	router := chi.NewRouter()
	router.Use(auth.NewJWTMiddleware(secret, q, nil).Authenticate)
	router.Get("/api/v1/campaigns/start/creation-options", handler.CreationOptions)
	router.Post("/api/v1/campaigns/start/world", handler.BuildWorld)
	token, err := auth.GenerateToken(testUserID, secret, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return &creationAPI{t, router, token, q}
}

func (a *creationAPI) serve(method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "/api/v1/campaigns/start/"+path, strings.NewReader(body))
	if a.token != "" {
		req.Header.Set("Authorization", "Bearer "+a.token)
	}
	rec := httptest.NewRecorder()
	a.router.ServeHTTP(rec, req)
	return rec
}

func (a *creationAPI) options() srd521.CreationCatalogue {
	a.t.Helper()
	rec := a.serve(http.MethodGet, "creation-options", "")
	var catalogue srd521.CreationCatalogue
	if err := json.Unmarshal(rec.Body.Bytes(), &catalogue); err != nil || rec.Code != http.StatusOK {
		a.t.Fatalf("creation options: %d %v", rec.Code, err)
	}
	return catalogue
}

func (a *creationAPI) create(class, background string, choices srd521.StartingChoices) *httptest.ResponseRecorder {
	a.t.Helper()
	species := "Human"
	if choices.Species != "" {
		species = srd521.SpeciesName(choices.Species)
	}
	body, err := json.Marshal(map[string]any{
		"name": "Class creation", "rules_version": "srd-5.2.1", "rules_mode": "crunch",
		"profile": map[string]any{"genre": "fantasy", "tone": "hopeful", "themes": []string{}},
		"character_profile": map[string]any{
			"name": "New " + class, "concept": species + " " + class, "background": background,
			"rules_choices": map[string]any{"origin": species, "class": class, "background": background, "choices": choices},
		},
	})
	if err != nil {
		a.t.Fatal(err)
	}
	return a.serve(http.MethodPost, "world", string(body))
}

// firstPicks takes the first open options of every pick, as a player who only
// presses Next would. A lineage given is the one picked.
func firstPicks(catalogue srd521.CreationCatalogue, species, lineage, class, background string) srd521.StartingChoices {
	c := srd521.StartingChoices{Species: species, Lineage: lineage, Alignment: "Neutral Good"}
	for _, p := range catalogue.Picks(species, class) {
		if p.Field == "lineage" && lineage != "" {
			continue
		}
		ids := []string{}
		for _, o := range p.Offered(background, &c)[:p.Required(&c)] {
			ids = append(ids, o.ID)
		}
		c.Pick(p.Field, ids)
	}
	return c
}

// newCreatedTable makes a level 1 Human of class in guided creation, with the
// first open option of every choice.
func newCreatedTable(t *testing.T, id string) (*classTable, srd521.BackgroundCreation, srd521.StartingChoices) {
	t.Helper()
	return newSpeciesTable(t, id, "human", "")
}

// newSpeciesTable does the same for any species. An empty lineage takes the
// species' first one.
func newSpeciesTable(t *testing.T, id, species, lineage string) (*classTable, srd521.BackgroundCreation, srd521.StartingChoices) {
	t.Helper()
	api := newCreationAPI(t)
	catalogue := api.options()
	class := catalogue.Classes[slices.IndexFunc(catalogue.Classes, func(c srd521.ClassCreation) bool { return c.ID == id })]
	background := catalogue.Backgrounds[slices.IndexFunc(catalogue.Backgrounds, func(b srd521.BackgroundCreation) bool { return b.ID == class.Background })]
	choices := firstPicks(catalogue, species, lineage, id, background.ID)
	rec := api.create(class.Name, background.Name, choices)
	if rec.Code != http.StatusOK {
		t.Fatalf("creation: %d %s", rec.Code, rec.Body.String())
	}
	var response struct {
		Campaign struct {
			ID uuid.UUID `json:"id"`
		} `json:"campaign"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	c := &classTable{t: t, campaign: response.Campaign.ID, dice: &lifecycleIntegrationDice{}, queries: api.queries}
	t.Cleanup(func() { _, _ = testPool.Exec(context.Background(), "DELETE FROM campaigns WHERE id=$1", c.campaign) })
	rows, err := api.queries.GetPlayerCharacterByCampaign(t.Context(), db.ToPgUUID(c.campaign))
	c.must(err)
	c.actor, c.location = db.FromPgUUID(rows[0].ID), db.FromPgUUID(rows[0].CurrentLocationID)
	return c, background, choices
}

func TestIntegrationCreationMakesEveryClass(t *testing.T) {
	for _, tc := range []struct {
		class, pack, saves, resources string
		hp, slots                     int
		inventory                     string
	}{
		{"barbarian", "a", "constitution,strength", "rage", 14, 0, "Greataxe"},
		{"bard", "a", "charisma,dexterity", "bardic-inspiration", 9, 2, "Leather Armor"},
		{"cleric", "b", "charisma,wisdom", "", 10, 2, ""},
		{"druid", "a", "intelligence,wisdom", "", 10, 2, "Leather Armor"},
		{"fighter", "c", "constitution,strength", "second-wind", 12, 0, ""},
		{"monk", "a", "dexterity,strength", "", 10, 0, "Spear"},
		{"paladin", "a", "charisma,wisdom", "lay-on-hands", 12, 2, "Chain Mail"},
		{"ranger", "b", "dexterity,strength", "", 12, 2, ""},
		{"rogue", "a", "dexterity,intelligence", "", 10, 0, "Leather Armor"},
		{"sorcerer", "a", "charisma,constitution", "innate-sorcery", 8, 2, "Dagger"},
		{"warlock", "a", "charisma,wisdom", "", 10, 1, "Leather Armor"},
		{"wizard", "a", "intelligence,wisdom", "arcane-recovery", 8, 2, "Quarterstaff"},
	} {
		t.Run(tc.class, func(t *testing.T) {
			c, background, choices := newCreatedTable(t, tc.class)
			c.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{custom}','{"keep":7}') WHERE id=$1`, c.actor)
			if items := characterItems(t, c.campaign); len(items) != 0 {
				t.Fatalf("equipment before the choice: %v", items)
			}
			intent := game.ActionIntent{Kind: srd521.ChooseStartingEquipment, EntryID: tc.pack}
			if preview := c.prepare(intent); !preview.Available {
				t.Fatalf("equipment preview %+v", preview)
			}
			confirmChoiceOnce(t, c, intent, [2]string{"items", "INSERT"})

			sheet := c.sheet()
			if sheet.HP.Value != tc.hp || sheet.MaxHP.Value != tc.hp {
				t.Errorf("HP %d of %d, want %d", sheet.HP.Value, sheet.MaxHP.Value, tc.hp)
			}
			saves := []string{}
			for name, save := range sheet.Saves {
				if save.Value == sheet.Abilities[name].Modifier.Value+2 {
					saves = append(saves, name)
				}
			}
			slices.Sort(saves)
			if got := strings.Join(saves, ","); got != tc.saves {
				t.Errorf("proficient saves %s, want %s", got, tc.saves)
			}
			for _, skill := range slices.Concat(choices.ClassSkills, []string{background.Skills[0], background.Skills[1]}) {
				if !slices.ContainsFunc(sheet.Skills[skill].Derivation, func(d srd521.Term) bool {
					return strings.Contains(d.Label, "roficiency") && d.Value > 0
				}) {
					t.Errorf("%s is not proficient: %+v", skill, sheet.Skills[skill])
				}
			}
			if tc.resources != "" && !slices.ContainsFunc(sheet.Resources, func(r srd521.Resource) bool { return r.ID == tc.resources && r.Current > 0 }) {
				t.Errorf("no %s: %+v", tc.resources, sheet.Resources)
			}
			if tc.slots == 0 {
				if sheet.Spellcasting != nil {
					t.Errorf("unexpected Spellcasting %+v", sheet.Spellcasting)
				}
			} else if sheet.Spellcasting == nil {
				t.Error("no Spellcasting")
			} else {
				for _, id := range slices.Concat(choices.Cantrips, choices.Prepared) {
					if !slices.ContainsFunc(sheet.Spellcasting.Spells, func(s srd521.Spell) bool { return strings.TrimPrefix(s.ID, tc.class+"-") == id && s.Playable }) {
						t.Errorf("%s is not playable: %+v", id, sheet.Spellcasting.Spells)
					}
				}
			}
			items := strings.Join(characterItems(t, c.campaign), "\n")
			if tc.inventory != "" && !strings.Contains(items, tc.inventory) || items == "" {
				t.Errorf("no %s in %s", tc.inventory, items)
			}
			if c.prepare(intent).Available {
				t.Error("equipment offered twice")
			}
		})
	}
}

func TestIntegrationCreationRefusesUnlawfulChoices(t *testing.T) {
	api := newCreationAPI(t)
	catalogue := api.options()
	bard := catalogue.Classes[1]
	campaigns := func() (n int) {
		if err := testPool.QueryRow(t.Context(), "SELECT COUNT(*) FROM campaigns").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := campaigns()
	for name, tc := range map[string]struct {
		class, want string
		change      func(*srd521.StartingChoices)
	}{
		"too few skills":     {"Bard", "choose 3", func(c *srd521.StartingChoices) { c.ClassSkills = c.ClassSkills[:2] }},
		"spell off the list": {"Bard", "fire-bolt", func(c *srd521.StartingChoices) { c.Cantrips[0] = "fire-bolt" }},
		"unknown class":      {"Artificer", "unknown class", func(*srd521.StartingChoices) {}},
	} {
		choices := firstPicks(catalogue, "human", "", "bard", bard.Background)
		tc.change(&choices)
		rec := api.create(tc.class, "Acolyte", choices)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.want) {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	if after := campaigns(); after != before {
		t.Errorf("refused creation saved %d campaigns", after-before)
	}
	api.token = ""
	if rec := api.serve(http.MethodGet, "creation-options", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("signed-out options: %d", rec.Code)
	}
}
