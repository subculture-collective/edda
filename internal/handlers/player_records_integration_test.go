//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
)

// The TUI's data tabs read through the engine. They must show what the web
// client's character, inventory and quest routes answer.
func TestIntegrationPlayerRecordsMatchTheWebRoutes(t *testing.T) {
	ctx := context.Background()
	q := statedb.New(testPool)
	fighter, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	if err != nil {
		t.Fatal(err)
	}
	gameEngine, err := engine.New(testPool, nil, config.LLMConfig{})
	if err != nil {
		t.Fatal(err)
	}
	characters := &handlers.CharacterHandlers{Queries: q, Pool: testPool, Logger: log.New(io.Discard)}
	world := &handlers.WorldHandlers{Queries: q, Logger: log.New(io.Discard)}
	router := chi.NewRouter()
	router.Get("/campaigns/{id}/character", characters.GetCharacter)
	router.Get("/campaigns/{id}/character/inventory", characters.GetCharacterInventory)
	router.Get("/campaigns/{id}/character/feats", characters.GetCharacterFeats)
	router.Get("/campaigns/{id}/character/skills", characters.GetCharacterSkills)
	router.Post("/campaigns/{id}/quests/{qid}/notes", world.CreateQuestNote)
	router.Get("/campaigns/{id}/quests/{qid}/notes", world.ListQuestNotes)
	router.Get("/campaigns/{id}/quests/{qid}/history", world.ListQuestHistory)
	router.Get("/campaigns/{id}/quests", world.ListQuests)
	router.Get("/campaigns/{id}/quests/{qid}", world.GetQuest)

	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	newCampaign := func(name, rules string) statedb.Campaign {
		t.Helper()
		c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: name, RulesVersion: rules, Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
		must(err)
		return c
	}

	// Another campaign's quest and item must not appear.
	other := newCampaign("Other", "legacy")
	foreign, err := q.CreateQuest(ctx, statedb.CreateQuestParams{CampaignID: other.ID, Title: "Foreign quest", QuestType: "short_term", Status: "active"})
	must(err)

	addDetails := func(id pgtype.UUID, text string) {
		_, err := q.CreateQuestNote(ctx, statedb.CreateQuestNoteParams{QuestID: id, Content: text})
		must(err)
		_, err = q.CreateQuestHistoryEntry(ctx, statedb.CreateQuestHistoryEntryParams{QuestID: id, Snapshot: `{"title":"` + text + `"}`})
		must(err)
	}
	addDetails(foreign.ID, "private")
	for _, rules := range []string{"legacy", "srd-5.2.1"} {
		t.Run(rules, func(t *testing.T) {
			c := newCampaign("Records "+rules, rules)
			base := "/campaigns/" + dbutil.FromPgtype(c.ID).String()
			get := func(path string, into any) {
				t.Helper()
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, base+path, nil))
				if rec.Code != http.StatusOK {
					t.Fatalf("GET %s: %d %s", path, rec.Code, rec.Body.String())
				}
				must(json.Unmarshal(rec.Body.Bytes(), into))
			}
			location, err := q.CreateLocation(ctx, statedb.CreateLocationParams{CampaignID: c.ID, Name: "The Drowned Gate"})
			must(err)
			var owners []pgtype.UUID
			for _, name := range []string{"Older", "Newer"} {
				pc, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: name, Stats: fighter, Hp: 9, MaxHp: 12, Level: 1, Status: "active", Abilities: []byte(`[]`), CurrentLocationID: location.ID})
				must(err)
				owners = append(owners, pc.ID)
				_, err = q.CreateItem(ctx, statedb.CreateItemParams{CampaignID: c.ID, PlayerCharacterID: pc.ID, Name: name + "'s lantern", ItemType: "misc", Rarity: "common", Quantity: 1})
				must(err)
			}
			for _, status := range []string{"completed", "active"} {
				quest, err := q.CreateQuest(ctx, statedb.CreateQuestParams{CampaignID: c.ID, Title: status + " debt", QuestType: "short_term", Status: status})
				must(err)
				addDetails(quest.ID, status)
				for i, description := range []string{"second", "first"} {
					_, err = q.CreateObjective(ctx, statedb.CreateObjectiveParams{QuestID: quest.ID, Description: description, OrderIndex: int32(1 - i)})
					must(err)
				}
			}

			// Both characters hold feats and skill points. Only a crunch campaign
			// shows them, and only the current character's.
			for i, name := range []string{"Older", "Newer"} {
				for _, suffix := range []string{" Zeal", " Alertness"} {
					allocate(t, c.ID, owners[i], name+suffix, i+2)
				}
			}
			records, err := gameEngine.PlayerRecords(ctx, dbutil.FromPgtype(c.ID))
			must(err)
			if records.Character == nil || records.Character.Crunch != nil {
				t.Fatalf("character = %+v, want no feats or skills outside crunch mode", records.Character)
			}
			_, err = testPool.Exec(ctx, `UPDATE campaigns SET rules_mode = 'crunch' WHERE id = $1`, c.ID)
			must(err)
			records, err = gameEngine.PlayerRecords(ctx, dbutil.FromPgtype(c.ID))
			must(err)
			var feats []api.FeatResponse
			get("/character/feats", &feats)
			var skills []api.SkillResponse
			get("/character/skills", &skills)
			assertSameAllocations(t, records.Character.Crunch, feats, skills)

			var character api.CharacterResponse
			get("/character", &character)
			got := records.Character
			if got == nil || got.Name != "Newer" || got.ID.String() != character.ID || got.HP != character.HP || got.MaxHP != character.MaxHP || got.RulesVersion != character.RulesVersion {
				t.Fatalf("character = %+v, web %+v", got, character)
			}
			if got.Location != "The Drowned Gate" || got.SheetError != nil {
				t.Errorf("location %q, sheet error %v", got.Location, got.SheetError)
			}
			if (got.Sheet != nil) != (rules == "srd-5.2.1") {
				t.Fatalf("sheet = %+v for %s", got.Sheet, rules)
			}
			if engineSheet, webSheet := encode(t, got.Sheet), encode(t, character.Sheet); engineSheet != webSheet {
				t.Errorf("sheet differs from the web's:\n%s\n%s", engineSheet, webSheet)
			}

			var items []api.ItemResponse
			get("/character/inventory", &items)
			if len(items) != 1 || len(records.Inventory) != 1 || records.Inventory[0].Name != "Newer's lantern" || records.Inventory[0].ID.String() != items[0].ID {
				t.Errorf("inventory = %+v, web %+v", records.Inventory, items)
			}

			var quests []api.QuestResponse
			get("/quests", &quests)
			if len(quests) != 2 || len(records.Quests) != 2 {
				t.Fatalf("quests = %+v, web %+v", records.Quests, quests)
			}
			for i, listed := range quests {
				var full api.QuestResponse
				get("/quests/"+listed.ID, &full)
				quest := records.Quests[i]
				var notes []api.QuestNoteResponse
				var history []api.QuestHistoryEntry
				get("/quests/"+listed.ID+"/notes", &notes)
				get("/quests/"+listed.ID+"/history", &history)
				if len(notes) != 1 || len(history) != 1 || len(quest.Notes) != 1 || len(quest.History) != 1 || quest.Notes[0].Text != notes[0].Content || quest.History[0].Text != history[0].Snapshot || notes[0].Content != full.Status {
					t.Fatal("quest details differ from scoped web routes")
				}

				if quest.ID.String() != full.ID || quest.Title != full.Title || string(quest.Status) != full.Status || len(quest.Objectives) != 2 || len(full.Objectives) != 2 {
					t.Fatalf("quest %d = %+v, web %+v", i, quest, full)
				}
				for j, objective := range quest.Objectives {
					if objective.Description != full.Objectives[j].Description {
						t.Errorf("quest %d objective %d = %q, web %q", i, j, objective.Description, full.Objectives[j].Description)
					}
				}
			}
			// A web edit races a terminal read. That read may see either
			// revision, but the following one must see the committed note.
			written := make(chan int, 1)
			go func() {
				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, base+"/quests/"+quests[0].ID+"/notes", strings.NewReader(`{"content":"web edit"}`)))
				written <- rec.Code
			}()
			during, err := gameEngine.PlayerRecords(ctx, dbutil.FromPgtype(c.ID))
			if status := <-written; status != http.StatusCreated {
				t.Fatalf("web edit returned %d", status)
			}
			must(err)
			after, err := gameEngine.PlayerRecords(ctx, dbutil.FromPgtype(c.ID))
			must(err)
			if n := len(during.Quests[0].Notes); n < 1 || n > 2 {
				t.Fatalf("unexpected concurrent note count %d", n)
			}
			if len(records.Quests[0].Notes) != 1 || len(after.Quests[0].Notes) != 2 || after.Quests[0].Notes[0].Text != "web edit" || len(after.Quests[1].Notes) != 1 {
				t.Fatal("web change missing or applied to wrong snapshot")
			}

		})
	}

	t.Run("a campaign with nothing yet", func(t *testing.T) {
		records, err := gameEngine.PlayerRecords(ctx, dbutil.FromPgtype(newCampaign("Empty", "legacy").ID))
		must(err)
		if records.Character != nil || len(records.Inventory) != 0 || len(records.Quests) != 0 {
			t.Errorf("records = %+v, want none", records)
		}
	})

	t.Run("a crunch character with no allocations", func(t *testing.T) {
		c := newCampaign("Bare", "legacy")
		_, err := testPool.Exec(ctx, `UPDATE campaigns SET rules_mode = 'crunch' WHERE id = $1`, c.ID)
		must(err)
		_, err = q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: "Bare", Stats: []byte(`{}`), Hp: 1, MaxHp: 1, Level: 1, Status: "active", Abilities: []byte(`[]`)})
		must(err)
		records, err := gameEngine.PlayerRecords(ctx, dbutil.FromPgtype(c.ID))
		must(err)
		if got := records.Character.Crunch; got == nil || len(got.Feats) != 0 || len(got.Skills) != 0 {
			t.Errorf("crunch = %+v, want it present and empty", got)
		}
	})

	t.Run("an unsupported SRD build", func(t *testing.T) {
		c := newCampaign("Unsupported", "srd-5.2.1")
		_, err := q.CreatePlayerCharacter(ctx, statedb.CreatePlayerCharacterParams{CampaignID: c.ID, UserID: dbutil.ToPgtype(testUserID), Name: "Odd", Stats: []byte(`{"srd521":{"class":"wizard"}}`), Hp: 1, MaxHp: 1, Level: 1, Status: "active", Abilities: []byte(`[]`)})
		must(err)
		records, err := gameEngine.PlayerRecords(ctx, dbutil.FromPgtype(c.ID))
		must(err)
		if records.Character == nil || records.Character.Sheet != nil || records.Character.SheetError == nil {
			t.Errorf("character = %+v, want a sheet error", records.Character)
		}
	})
}

// allocate gives a character a feat and points in a skill, both named name.
func allocate(t *testing.T, campaignID, characterID pgtype.UUID, name string, points int) {
	t.Helper()
	for _, statement := range []string{
		`WITH feat AS (
		   INSERT INTO feat_definitions (campaign_id, name, description, prerequisites, bonus_type, bonus_value)
		   VALUES ($1, $3, 'Feat of ' || $3, 'Level 1', 'perception', $4) RETURNING id)
		 INSERT INTO character_feats (character_id, feat_id) SELECT $2, id FROM feat`,
		`WITH skill AS (
		   INSERT INTO skill_definitions (campaign_id, name, description, base_ability)
		   VALUES ($1, $3, 'Skill of ' || $3, 'wisdom') RETURNING id)
		 INSERT INTO character_skills (character_id, skill_id, points) SELECT $2, id, $4 FROM skill`,
	} {
		if _, err := testPool.Exec(context.Background(), statement, campaignID, characterID, name, points); err != nil {
			t.Fatal(err)
		}
	}
}

// assertSameAllocations checks the engine's feats and skills against the web's,
// in the same order, and that they are the newer character's.
func assertSameAllocations(t *testing.T, got *game.Allocations, feats []api.FeatResponse, skills []api.SkillResponse) {
	t.Helper()
	if got == nil || len(got.Feats) != 2 || len(feats) != 2 || len(got.Skills) != 2 || len(skills) != 2 {
		t.Fatalf("allocations = %+v, web %+v and %+v", got, feats, skills)
	}
	for i, name := range []string{"Newer Alertness", "Newer Zeal"} {
		feat, skill := got.Feats[i], got.Skills[i]
		want := api.FeatResponse{ID: feat.ID.String(), FeatID: feat.FeatID.String(), Name: name, Description: "Feat of " + name, BonusType: "perception", BonusValue: 3, Prerequisites: "Level 1"}
		listed := api.FeatResponse{ID: feats[i].ID, FeatID: feats[i].FeatID, Name: feat.Name, Description: feat.Description, BonusType: feat.BonusType, BonusValue: feat.BonusValue, Prerequisites: feat.Prerequisites}
		if feats[i] != want || listed != want {
			t.Errorf("feat %d = %+v, web %+v, want %+v", i, feat, feats[i], want)
		}
		wantSkill := api.SkillResponse{ID: skill.ID.String(), SkillID: skill.SkillID.String(), Name: name, Description: "Skill of " + name, BaseAbility: "wisdom", Points: 3}
		listedSkill := api.SkillResponse{ID: skills[i].ID, SkillID: skills[i].SkillID, Name: skill.Name, Description: skill.Description, BaseAbility: skill.BaseAbility, Points: skill.Points}
		if skills[i] != wantSkill || listedSkill != wantSkill {
			t.Errorf("skill %d = %+v, web %+v, want %+v", i, skill, skills[i], wantSkill)
		}
	}
}

func encode(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
