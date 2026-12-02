//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/auth"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/handlers"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/charmbracelet/log"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// trinketWorld drafts one small world: a skeleton, then a scene. ready, when
// set, holds the scene until every concurrent creation has drafted, so they
// all reach the save together.
type trinketWorld struct {
	llm.Provider
	calls int
	ready *sync.WaitGroup
}

func (p *trinketWorld) Complete(_ context.Context, _ []llm.Message, _ []llm.Tool) (*llm.Response, error) {
	p.calls++
	if p.calls == 1 {
		return &llm.Response{Content: creationSkeleton}, nil
	}
	if p.ready != nil {
		p.ready.Done()
		p.ready.Wait()
	}
	return &llm.Response{Content: creationScene}, nil
}

// trinketDie counts every roll so a replay can prove it rolled nothing.
type trinketDie struct {
	mu          sync.Mutex
	face, rolls int
}

func (d *trinketDie) Intn(n int) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.rolls++
	if n != 100 {
		panic("the Trinkets table is a d100")
	}
	return d.face - 1
}

type trinketTable struct {
	t       *testing.T
	user    uuid.UUID
	die     *trinketDie
	queries *statedb.Queries
}

func newTrinketTable(t *testing.T, face int) *trinketTable {
	t.Helper()
	q := statedb.New(testPool)
	user, err := q.CreateUser(context.Background(), "trinket-"+uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	id := dbutil.FromPgtype(user.ID)
	t.Cleanup(func() {
		ctx := context.Background()
		campaigns, err := q.ListCampaignsByUser(ctx, user.ID)
		if err != nil {
			t.Error(err)
		}
		for _, campaign := range campaigns {
			if err := q.DeleteCampaign(ctx, campaign.ID); err != nil {
				t.Error(err)
			}
		}
	})
	return &trinketTable{t: t, user: id, die: &trinketDie{face: face}, queries: q}
}

func (tt *trinketTable) serve(provider llm.Provider, method, path, body string) (int, []byte) {
	tt.t.Helper()
	startup := handlers.NewStartupHandlers(provider, tt.queries, log.New(io.Discard), testPool)
	startup.TrinketDice = tt.die
	campaigns := &handlers.CampaignHandlers{Queries: tt.queries, Logger: log.New(io.Discard)}
	r := chi.NewRouter()
	r.Use(auth.NewNoOpMiddleware(tt.user).Authenticate)
	r.Get("/campaigns/start/trinket", startup.PreviewCreationTrinket)
	r.Post("/campaigns/start/trinket", startup.RollCreationTrinket)
	r.Post("/campaigns/start/world", startup.BuildWorld)
	r.Get("/campaigns/{id}/history", campaigns.GetSessionHistory)
	w := httptest.NewRecorder()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, request)
	return w.Code, w.Body.Bytes()
}

type trinketRoll struct {
	RollID           string `json:"roll_id"`
	ExpectedRevision string `json:"expected_revision"`
	Receipt          struct {
		Die         int      `json:"die"`
		Printed     string   `json:"printed"`
		ID          string   `json:"id"`
		Description string   `json:"description"`
		Size        string   `json:"size"`
		Choices     []string `json:"choices"`
		Choice      string   `json:"choice"`
	} `json:"receipt"`
}

type trinketOffer struct {
	CanRoll          bool         `json:"can_roll"`
	Reason           string       `json:"reason"`
	ExpectedRevision string       `json:"expected_revision"`
	Roll             *trinketRoll `json:"roll"`
}

func (tt *trinketTable) offer() trinketOffer {
	tt.t.Helper()
	status, body := tt.serve(nil, http.MethodGet, "/campaigns/start/trinket", "")
	var offer trinketOffer
	if status != http.StatusOK || json.Unmarshal(body, &offer) != nil {
		tt.t.Fatalf("offer: %d %s", status, body)
	}
	return offer
}

func rollBody(requestID uuid.UUID, revision string) string {
	return fmt.Sprintf(`{"request_id":"%s","expected_revision":"%s"}`, requestID, revision)
}

func (tt *trinketTable) postRoll(body string) (int, []byte) {
	tt.t.Helper()
	return tt.serve(nil, http.MethodPost, "/campaigns/start/trinket", body)
}

func (tt *trinketTable) roll() trinketRoll {
	tt.t.Helper()
	status, body := tt.postRoll(rollBody(uuid.New(), tt.offer().ExpectedRevision))
	var roll trinketRoll
	if status != http.StatusOK || json.Unmarshal(body, &roll) != nil {
		tt.t.Fatalf("roll: %d %s", status, body)
	}
	return roll
}

// build confirms creation, taking the trinket object when it is not empty.
func (tt *trinketTable) build(provider llm.Provider, rules, trinket string) (int, []byte) {
	tt.t.Helper()
	version, concept, background := rules, "human fighter", "soldier"
	request := api.WorldBuildRequest{Name: "Trinket creation", RulesVersion: version, Profile: &api.CampaignProfile{Genre: "fantasy", Tone: "hopeful", Themes: []string{}}, CharacterProfile: &api.CharacterProfile{Name: "Mara", Concept: concept, Background: background}, RulesMode: "crunch"}
	data, err := json.Marshal(request)
	if err != nil {
		tt.t.Fatal(err)
	}
	if trinket != "" {
		data = []byte(strings.TrimSuffix(string(data), "}") + `,"trinket":` + trinket + "}")
	}
	return tt.serve(provider, http.MethodPost, "/campaigns/start/world", string(data))
}

func takeTrinket(roll trinketRoll, choice string) string {
	return fmt.Sprintf(`{"roll_id":"%s","expected_revision":"%s","choice":"%s"}`, roll.RollID, roll.ExpectedRevision, choice)
}

func (tt *trinketTable) count(sql string, args ...any) int {
	tt.t.Helper()
	var n int
	if err := testPool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		tt.t.Fatal(err)
	}
	return n
}

func (tt *trinketTable) campaigns() int {
	tt.t.Helper()
	return tt.count(`SELECT count(*) FROM campaigns WHERE created_by=$1`, tt.user)
}

func (tt *trinketTable) trinketItems() []string {
	tt.t.Helper()
	rows, err := testPool.Query(context.Background(), `SELECT i.name||' | '||i.description||' | '||i.item_type||' '||i.rarity||' '||i.quantity||' '||i.equipped||' | '||i.properties::text FROM items i JOIN campaigns c ON c.id=i.campaign_id WHERE c.created_by=$1 AND i.properties ? 'srd521_trinket' ORDER BY 1`, tt.user)
	if err != nil {
		tt.t.Fatal(err)
	}
	defer rows.Close()
	var items []string
	for rows.Next() {
		var item string
		if err := rows.Scan(&item); err != nil {
			tt.t.Fatal(err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		tt.t.Fatal(err)
	}
	return items
}

// state is every saved roll of the user, to show a refusal changed nothing.
func (tt *trinketTable) state() string {
	tt.t.Helper()
	var state string
	if err := testPool.QueryRow(context.Background(), `SELECT COALESCE(string_agg(t::text, ';' ORDER BY id), '') FROM srd521_creation_trinkets t WHERE user_id=$1`, tt.user).Scan(&state); err != nil {
		tt.t.Fatal(err)
	}
	return state
}

func TestIntegrationCreationTrinketRollIsSavedOnce(t *testing.T) {
	tt := newTrinketTable(t, 47)

	// The preview is inert.
	first, second := tt.offer(), tt.offer()
	if !first.CanRoll || first.Roll != nil || first.ExpectedRevision != second.ExpectedRevision || tt.die.rolls != 0 || tt.state() != "" {
		t.Fatalf("preview: %+v %+v rolls=%d", first, second, tt.die.rolls)
	}
	// A client can't name a die, a row or a stale preview.
	requestID := uuid.New()
	for name, tc := range map[string]struct {
		body   string
		status int
	}{
		"client die":      {`{"request_id":"` + requestID.String() + `","expected_revision":"` + first.ExpectedRevision + `","die":1}`, http.StatusBadRequest},
		"client row":      {`{"request_id":"` + requestID.String() + `","expected_revision":"` + first.ExpectedRevision + `","row":50}`, http.StatusBadRequest},
		"no request ID":   {`{"expected_revision":"` + first.ExpectedRevision + `"}`, http.StatusBadRequest},
		"stale revision":  {rollBody(requestID, "trinket-offer-v1:stale"), http.StatusConflict},
		"two JSON values": {rollBody(requestID, first.ExpectedRevision) + `{}`, http.StatusBadRequest},
	} {
		if status, body := tt.postRoll(tc.body); status != tc.status {
			t.Fatalf("%s: %d %s", name, status, body)
		}
	}
	if tt.die.rolls != 0 || tt.state() != "" {
		t.Fatalf("refusals rolled or wrote: %d %q", tt.die.rolls, tt.state())
	}
	// A failed save and a failed commit leave no roll.
	remove := rejectWrite(t, "srd521_creation_trinkets", "INSERT")
	if status, body := tt.postRoll(rollBody(requestID, first.ExpectedRevision)); status != http.StatusInternalServerError || strings.Contains(string(body), "injected") {
		t.Fatalf("injected failure: %d %s", status, body)
	}
	remove()
	if tt.state() != "" {
		t.Fatalf("rolled back roll stayed: %q", tt.state())
	}
	tt.die.rolls = 0

	status, body := tt.postRoll(rollBody(requestID, first.ExpectedRevision))
	var roll trinketRoll
	if status != http.StatusOK || json.Unmarshal(body, &roll) != nil || roll.Receipt.Die != 47 || roll.Receipt.ID != "srd-5.2.1:content/trinkets/47" || roll.Receipt.Size != "Tiny" || !slices.Equal(roll.Receipt.Choices, []string{"liquid", "sand", "spiders", "broken glass"}) || roll.Receipt.Choice != "" || tt.die.rolls != 1 {
		t.Fatalf("roll: %d %s rolls=%d", status, body, tt.die.rolls)
	}
	saved := tt.state()

	// The same request returns the saved die; so does a reload.
	tt.die.face = 1
	if status, again := tt.postRoll(rollBody(requestID, first.ExpectedRevision)); status != http.StatusOK || string(again) != string(body) {
		t.Fatalf("replay: %d %s", status, again)
	}
	reloaded := tt.offer()
	if reloaded.CanRoll || reloaded.Roll == nil || reloaded.Roll.RollID != requestID.String() || reloaded.Roll.Receipt.Die != 47 || reloaded.Roll.ExpectedRevision != roll.ExpectedRevision || reloaded.Reason == "" {
		t.Fatalf("reload: %+v", reloaded)
	}
	// No reroll, and the request ID is bound to its payload and user.
	for name, tc := range map[string]struct{ body, want string }{
		"reroll":              {rollBody(uuid.New(), reloaded.ExpectedRevision), "already saved"},
		"reroll, old preview": {rollBody(uuid.New(), first.ExpectedRevision), "already saved"},
		"conflicting payload": {rollBody(requestID, reloaded.ExpectedRevision), "belongs to a different trinket request"},
	} {
		if status, response := tt.postRoll(tc.body); status != http.StatusConflict || !strings.Contains(string(response), tc.want) {
			t.Fatalf("%s: %d %s", name, status, response)
		}
	}
	stranger := newTrinketTable(t, 3)
	if status, response := stranger.postRoll(rollBody(requestID, first.ExpectedRevision)); status != http.StatusConflict || strings.Contains(uuidPattern.ReplaceAllString(string(response), ""), "47") || strings.Contains(string(response), "metal can") {
		t.Fatalf("another user's request ID: %d %s", status, response)
	}
	if offer := stranger.offer(); !offer.CanRoll || offer.Roll != nil || stranger.die.rolls != 0 {
		t.Fatalf("another user sees the roll: %+v", offer)
	}
	if tt.die.rolls != 1 || tt.state() != saved {
		t.Fatalf("saved roll changed: rolls=%d %q", tt.die.rolls, tt.state())
	}
}

func TestIntegrationCreationTrinketConcurrentRolls(t *testing.T) {
	tt := newTrinketTable(t, 50)
	revision := tt.offer().ExpectedRevision
	statuses := make([]int, 6)
	var wait sync.WaitGroup
	for i := range statuses {
		wait.Add(1)
		go func() {
			defer wait.Done()
			statuses[i], _ = tt.postRoll(rollBody(uuid.New(), revision))
		}()
	}
	wait.Wait()
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{200, 409, 409, 409, 409, 409}) || tt.die.rolls != 1 || tt.count(`SELECT count(*) FROM srd521_creation_trinkets WHERE user_id=$1`, tt.user) != 1 {
		t.Fatalf("concurrent rolls: %v rolls=%d", statuses, tt.die.rolls)
	}
}

func TestIntegrationCreationTrinketGrant(t *testing.T) {
	for face, want := range map[int]struct{ choice, name, description string }{
		1:   {"", "A mummified goblin hand", "A Tiny trinket: SRD 5.2.1 Trinkets table, roll 01."},
		50:  {"", "A whistle made from gold-colored wood", "A Tiny trinket: SRD 5.2.1 Trinkets table, roll 50."},
		100: {"", "A metal urn containing the ashes of a hero", "A Tiny trinket: SRD 5.2.1 Trinkets table, roll 00."},
		47:  {"spiders", "A metal can that has no opening but sounds as if it is filled with liquid, sand, spiders, or broken glass (your choice)", "A Tiny trinket: SRD 5.2.1 Trinkets table, roll 47. It sounds as if it is filled with spiders."},
	} {
		t.Run(fmt.Sprint(face), func(t *testing.T) {
			tt := newTrinketTable(t, face)
			roll := tt.roll()
			status, body := tt.build(&trinketWorld{}, "srd-5.2.1", takeTrinket(roll, want.choice))
			var built api.WorldBuildResponse
			if status != http.StatusOK || json.Unmarshal(body, &built) != nil {
				t.Fatalf("build: %d %s", status, body)
			}
			properties := fmt.Sprintf(`{"size": "Tiny", "srd521_trinket": {"id": "%s", "die": %d}}`, roll.Receipt.ID, face)
			if want.choice != "" {
				properties = fmt.Sprintf(`{"size": "Tiny", "srd521_trinket": {"id": "%s", "die": %d, "choice": "%s"}}`, roll.Receipt.ID, face, want.choice)
			}
			item := fmt.Sprintf("%s | %s | misc common 1 false | %s", want.name, want.description, properties)
			if items := tt.trinketItems(); !slices.Equal(items, []string{item}) {
				t.Fatalf("items:\n%q\nwant\n%q", items, item)
			}
			// The public history shows the saved die, row and choice.
			status, history := tt.serve(nil, http.MethodGet, "/campaigns/"+built.Campaign.ID+"/history", "")
			var saved api.SessionHistoryResponse
			if status != http.StatusOK || json.Unmarshal(history, &saved) != nil || len(saved.Entries) != 1 || len(saved.Entries[0].ResolutionEvents) != 1 {
				t.Fatalf("history: %d %s", status, history)
			}
			event := saved.Entries[0].ResolutionEvents[0]
			receipt, _ := event.Details["receipt"].(map[string]any)
			if event.Type != "srd_trinket" || event.Outcome != want.name || receipt["die"] != float64(face) || (want.choice != "" && receipt["choice"] != want.choice) {
				t.Fatalf("event: %+v", event)
			}
			if !slices.Equal(saved.Entries[0].Choices, []string{"Enter", "Wait"}) {
				t.Fatalf("opening choices changed: %+v", saved.Entries[0])
			}
			if tt.count(`SELECT count(*) FROM srd521_creation_trinkets WHERE user_id=$1 AND campaign_id=$2 AND choice=$3 AND granted_at IS NOT NULL`, tt.user, built.Campaign.ID, want.choice) != 1 {
				t.Fatalf("grant not saved: %q", tt.state())
			}
			granted := tt.state()
			// A replayed creation grants nothing again, and calls no model.
			model := &trinketWorld{}
			if status, body := tt.build(model, "srd-5.2.1", takeTrinket(roll, want.choice)); status != http.StatusConflict || !strings.Contains(string(body), "already granted") || model.calls != 0 {
				t.Fatalf("replay: %d %s calls=%d", status, body, model.calls)
			}
			if tt.campaigns() != 1 || len(tt.trinketItems()) != 1 || tt.state() != granted {
				t.Fatal("replay changed state")
			}
			// The roll's request still returns its receipt, without a new die.
			rollID := uuid.MustParse(roll.RollID)
			var offered string
			if err := testPool.QueryRow(context.Background(), `SELECT offer_revision FROM srd521_creation_trinkets WHERE id=$1`, rollID).Scan(&offered); err != nil {
				t.Fatal(err)
			}
			if status, body := tt.postRoll(rollBody(rollID, offered)); status != http.StatusOK || !strings.Contains(string(body), roll.ExpectedRevision) || tt.die.rolls != 1 {
				t.Fatalf("roll replay after the grant: %d %s", status, body)
			}
			// The next character may roll once.
			next := tt.offer()
			if !next.CanRoll || next.Roll != nil || next.ExpectedRevision == offered {
				t.Fatalf("next offer: %+v", next)
			}
			// Deleting the campaign does not free the granted roll.
			if err := tt.queries.DeleteCampaign(context.Background(), dbutil.ToPgtype(uuid.MustParse(built.Campaign.ID))); err != nil {
				t.Fatal(err)
			}
			if status, body := tt.build(&trinketWorld{}, "srd-5.2.1", takeTrinket(roll, want.choice)); status != http.StatusConflict {
				t.Fatalf("regrant after delete: %d %s", status, body)
			}
		})
	}
}

func TestIntegrationCreationTrinketRefusalsAndDecline(t *testing.T) {
	tt := newTrinketTable(t, 47)
	roll := tt.roll()
	saved := tt.state()
	other := newTrinketTable(t, 56)
	otherRoll := other.roll()
	for name, tc := range map[string]struct {
		rules, trinket string
		status         int
	}{
		"row 47 without a choice":        {"srd-5.2.1", takeTrinket(roll, ""), http.StatusBadRequest},
		"row 47 with an unlisted choice": {"srd-5.2.1", takeTrinket(roll, "water"), http.StatusBadRequest},
		"client row without a saved die": {"srd-5.2.1", `{"row":1}`, http.StatusBadRequest},
		"unknown roll":                   {"srd-5.2.1", `{"roll_id":"` + uuid.NewString() + `","expected_revision":"` + roll.ExpectedRevision + `"}`, http.StatusConflict},
		"another user's roll":            {"srd-5.2.1", takeTrinket(otherRoll, ""), http.StatusConflict},
		"stale revision":                 {"srd-5.2.1", `{"roll_id":"` + roll.RollID + `","expected_revision":"trinket-roll-v1:stale","choice":"sand"}`, http.StatusConflict},
		"legacy rules":                   {"legacy", takeTrinket(roll, "sand"), http.StatusBadRequest},
	} {
		model := &trinketWorld{}
		status, body := tt.build(model, tc.rules, tc.trinket)
		if status != tc.status || model.calls != 0 || strings.Contains(string(body), "old key") {
			t.Fatalf("%s: %d %s calls=%d", name, status, body, model.calls)
		}
	}
	if tt.campaigns() != 0 || tt.state() != saved {
		t.Fatalf("refusals wrote: %d %q", tt.campaigns(), tt.state())
	}
	// A row without choices refuses one.
	if status, body := other.build(&trinketWorld{}, "srd-5.2.1", takeTrinket(otherRoll, "spiders")); status != http.StatusBadRequest || other.campaigns() != 0 {
		t.Fatalf("choice on row 56: %d %s", status, body)
	}

	// Declining grants nothing and keeps the die.
	status, body := tt.build(&trinketWorld{}, "srd-5.2.1", "")
	var built api.WorldBuildResponse
	if status != http.StatusOK || json.Unmarshal(body, &built) != nil {
		t.Fatalf("declined build: %d %s", status, body)
	}
	if items := tt.count(`SELECT count(*) FROM items WHERE campaign_id=$1`, built.Campaign.ID); items != 8 || len(tt.trinketItems()) != 0 || tt.state() != saved {
		t.Fatalf("declined roll changed inventory: %d %v", items, tt.trinketItems())
	}
	if tt.count(`SELECT count(*) FROM session_logs WHERE campaign_id=$1 AND tool_calls::text LIKE '%srd_trinket%'`, built.Campaign.ID) != 0 {
		t.Fatal("declined roll reached history")
	}
	if offer := tt.offer(); offer.CanRoll || offer.Roll == nil || offer.Roll.Receipt.Die != 47 {
		t.Fatalf("die after declining: %+v", offer)
	}
	// Nothing grants to a campaign that already exists: taking the saved roll
	// creates a new character and leaves the earlier one alone.
	if status, body := tt.build(&trinketWorld{}, "srd-5.2.1", takeTrinket(roll, "sand")); status != http.StatusOK {
		t.Fatalf("later creation: %d %s", status, body)
	}
	if tt.count(`SELECT count(*) FROM items WHERE campaign_id=$1`, built.Campaign.ID) != 8 || len(tt.trinketItems()) != 1 {
		t.Fatalf("earlier campaign changed: %v", tt.trinketItems())
	}
}

func TestIntegrationCreationTrinketGrantRollsBackAtEveryStage(t *testing.T) {
	tt := newTrinketTable(t, 50)
	roll := tt.roll()
	saved := tt.state()
	ctx := context.Background()
	if _, err := testPool.Exec(ctx, `CREATE FUNCTION reject_trinket() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected stage failure'; END $$`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := testPool.Exec(ctx, `DROP FUNCTION reject_trinket() CASCADE`); err != nil {
			t.Error(err)
		}
	})
	for name, trigger := range map[string][2]string{
		"item grant":   {"items", `BEFORE INSERT ON items FOR EACH ROW WHEN (NEW.properties ? 'srd521_trinket')`},
		"roll consume": {"srd521_creation_trinkets", `BEFORE UPDATE ON srd521_creation_trinkets FOR EACH ROW`},
		"history":      {"session_logs", `BEFORE UPDATE ON session_logs FOR EACH ROW`},
		"commit":       {"session_logs", `AFTER UPDATE ON session_logs DEFERRABLE INITIALLY DEFERRED FOR EACH ROW`},
	} {
		kind := "TRIGGER"
		if name == "commit" {
			kind = "CONSTRAINT TRIGGER"
		}
		if _, err := testPool.Exec(ctx, fmt.Sprintf(`CREATE %s reject_trinket %s EXECUTE FUNCTION reject_trinket()`, kind, trigger[1])); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		status, body := tt.build(&trinketWorld{}, "srd-5.2.1", takeTrinket(roll, ""))
		if _, err := testPool.Exec(ctx, `DROP TRIGGER reject_trinket ON `+trigger[0]); err != nil {
			t.Fatal(err)
		}
		if status != http.StatusInternalServerError || strings.Contains(string(body), "injected") {
			t.Fatalf("%s: %d %s", name, status, body)
		}
		if tt.campaigns() != 0 || len(tt.trinketItems()) != 0 || tt.state() != saved {
			t.Fatalf("%s left state: campaigns=%d %q", name, tt.campaigns(), tt.state())
		}
	}
	// The same roll is then granted once.
	if status, body := tt.build(&trinketWorld{}, "srd-5.2.1", takeTrinket(roll, "")); status != http.StatusOK || tt.campaigns() != 1 || len(tt.trinketItems()) != 1 {
		t.Fatalf("retry: %d %s", status, body)
	}
}

func TestIntegrationCreationTrinketConcurrentCreationsGrantOnce(t *testing.T) {
	tt := newTrinketTable(t, 50)
	roll := tt.roll()
	var ready, done sync.WaitGroup
	ready.Add(2)
	statuses := make([]int, 2)
	for i := range statuses {
		done.Add(1)
		go func() {
			defer done.Done()
			statuses[i], _ = tt.build(&trinketWorld{ready: &ready}, "srd-5.2.1", takeTrinket(roll, ""))
		}()
	}
	done.Wait()
	slices.Sort(statuses)
	if !slices.Equal(statuses, []int{http.StatusOK, http.StatusConflict}) || tt.campaigns() != 1 || len(tt.trinketItems()) != 1 {
		t.Fatalf("concurrent creations: %v campaigns=%d items=%v", statuses, tt.campaigns(), tt.trinketItems())
	}
}
