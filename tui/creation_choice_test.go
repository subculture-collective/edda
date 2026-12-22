package tui

import (
	"context"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type creationChoiceMock struct {
	results []string
	tacticalMock
	choices  []srd521.CreationChoice
	refusal  string
	previews []string
}

func (m *creationChoiceMock) OriginResults(context.Context, uuid.UUID) ([]string, error) {
	return m.results, nil
}

func (m *creationChoiceMock) CreationChoices(context.Context, uuid.UUID) ([]srd521.CreationChoice, error) {
	return m.choices, nil
}

func (m *creationChoiceMock) PreviewCreationChoice(_ context.Context, _ uuid.UUID, entry string) (*game.ActionPreview, error) {
	m.previews = append(m.previews, entry)
	if book, ok := strings.CutPrefix(entry, "protectors/"); ok {
		return &game.ActionPreview{Available: m.refusal == "", Reason: m.refusal, ExpectedRevision: "book-revision", Intent: game.ActionIntent{Kind: srd521.WarlockBookAction, EntryID: book}}, nil
	}
	for _, choice := range m.choices {
		if choice.EntryID == entry {
			return &game.ActionPreview{Available: m.refusal == "", Reason: m.refusal, ExpectedRevision: "choice", Intent: game.ActionIntent{Kind: choice.Kind, EntryID: entry}, Options: []string{"Take " + choice.Label + "."}}, nil
		}
	}
	return nil, nil
}

func TestTUICreationChoicePreviewConfirmRetryAndCancel(t *testing.T) {
	m := &creationChoiceMock{choices: []srd521.CreationChoice{
		{Kind: srd521.ChooseStartingEquipment, EntryID: "a", Label: "Package A: Leather Armor, 2 Daggers, Flute and Entertainer's Pack (19 GP). Confirm Bard level 1 with Bardic Inspiration and Spellcasting"},
		{Kind: srd521.ChooseStartingEquipment, EntryID: "b", Label: "Package B: 90 GP. Confirm Bard level 1 with Bardic Inspiration and Spellcasting"},
	}}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	shows := func(want string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), want) {
			t.Fatalf("missing %q:\n%s", want, a.narrativeView().View())
		}
	}
	send("/confirm-choice")
	send("/choices")
	shows("/choose a: Package A: Leather Armor")
	shows("/choose b: Package B: 90 GP")
	for _, bad := range []string{"/choices now", "/choose", "/choose a b"} {
		send(bad)
		if a.creationChoiceRequest != nil || len(m.previews) != 0 {
			t.Fatalf("%q previewed a choice", bad)
		}
	}
	send("/choose champion")
	shows("No open choice has that name.")
	m.refusal = "This character already has a coin record."
	send("/choose a")
	shows("already has a coin record")
	if a.creationChoiceRequest != nil {
		t.Fatal("unavailable preview held a request")
	}
	m.refusal = ""
	send("/choose a")
	shows("/confirm-choice to save it")
	send("/cancel-choice")
	shows("nothing was saved")
	if a.creationChoiceRequest != nil {
		t.Fatal("cancel kept the request")
	}
	send("/choose B")
	shows("Confirm Bard level 1 with Bardic Inspiration")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.Intent.EntryID != "b" {
		t.Fatalf("request: %+v", a.creationChoiceRequest)
	}
	send("/choose a")
	shows("cancel the pending choice first")
	// A lost confirmation keeps the same action ID for the retry.
	id := a.creationChoiceRequest.ActionID
	send("/confirm-choice")
	shows("Delivery uncertain")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.ActionID != id {
		t.Fatal("retry lost its action ID")
	}
	m.fail = false
	send("/confirm-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("confirmed request kept")
	}
	m.choices = nil
	send("/choices")
	shows("No starting equipment, subclass, spell or feat choice is open")
}

func TestTUIFighterAdmissionEquipmentPreview(t *testing.T) {
	m := &creationChoiceMock{choices: []srd521.CreationChoice{{
		Kind:    srd521.ChooseStartingEquipment,
		EntryID: "b",
		Label:   "Package B: Studded Leather Armor. Confirm Fighter level 1 with a d10 Hit Die, Defense, Second Wind and Weapon Mastery for Greataxe, Handaxe and Longsword",
	}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	shows := func(want string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), want) {
			t.Fatalf("missing %q:\n%s", want, a.narrativeView().View())
		}
	}
	send("/choices")
	shows("Confirm Fighter level 1")
	send("/choose b")
	shows("Second Wind and Weapon Mastery")
	shows("/confirm-choice to save it")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.Intent.EntryID != "b" {
		t.Fatalf("request: %+v", a.creationChoiceRequest)
	}
}

func TestTUIMonkOpenHandChoicePreviewConfirmRetryAndCancel(t *testing.T) {
	m := &creationChoiceMock{choices: []srd521.CreationChoice{{Kind: srd521.ChooseSubclass, EntryID: "warrior-of-the-open-hand", Label: "Warrior of the Open Hand"}}}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	shows := func(want string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), want) {
			t.Fatalf("missing %q:\n%s", want, a.narrativeView().View())
		}
	}
	send("/choices")
	shows("/choose warrior-of-the-open-hand: Warrior of the Open Hand")
	send("/choose warrior-of-the-open-hand")
	shows("/confirm-choice to save it")
	send("/cancel-choice")
	shows("nothing was saved")
	if a.creationChoiceRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel selected Open Hand")
	}
	send("/choose warrior-of-the-open-hand")
	id := a.creationChoiceRequest.ActionID
	send("/confirm-choice")
	shows("Delivery uncertain")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.ActionID != id {
		t.Fatal("lost response changed Open Hand request")
	}
	m.fail = false
	send("/confirm-choice")
	if a.creationChoiceRequest != nil || len(m.requests) != 2 || m.requests[0].ActionID != m.requests[1].ActionID {
		t.Fatal("Open Hand confirmation did not retry exactly once")
	}
	m.choices = nil
	send("/choices")
	shows("No starting equipment, subclass, spell or feat choice is open")
}

func TestTUIChampionSelection(t *testing.T) {
	m := &creationChoiceMock{choices: []srd521.CreationChoice{
		{Kind: srd521.ChooseSubclass, EntryID: "champion", Label: "Champion"},
	}}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	shows := func(want string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), want) {
			t.Fatalf("missing %q:\n%s", want, a.narrativeView().View())
		}
	}
	send("/confirm-choice")
	send("/choices")
	shows("/choose champion: Champion")
	for _, bad := range []string{"/choices now", "/choose", "/choose a b"} {
		send(bad)
		if a.creationChoiceRequest != nil || len(m.previews) != 0 {
			t.Fatalf("%q previewed a choice", bad)
		}
	}
	send("/choose thief")
	shows("No open choice has that name.")
	m.refusal = "This character already chose a subclass."
	send("/choose champion")
	shows("already chose a subclass")
	if a.creationChoiceRequest != nil {
		t.Fatal("unavailable preview held a request")
	}
	m.refusal = ""
	send("/choose champion")
	shows("/confirm-choice to save it")
	send("/cancel-choice")
	shows("nothing was saved")
	if a.creationChoiceRequest != nil {
		t.Fatal("cancel kept the request")
	}
	send("/choose Champion")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.Intent.EntryID != "champion" {
		t.Fatalf("request: %+v", a.creationChoiceRequest)
	}
	send("/choose champion")
	shows("cancel the pending choice first")
	// A lost confirmation keeps the same action ID for the retry.
	id := a.creationChoiceRequest.ActionID
	send("/confirm-choice")
	shows("Delivery uncertain")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.ActionID != id {
		t.Fatal("retry lost its action ID")
	}
	m.fail = false
	send("/confirm-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("confirmed request kept")
	}
	m.choices = nil
	send("/choices")
	shows("No starting equipment, subclass, spell or feat choice is open")
}

// A feat option is chosen like any other: its entry names the grant, feat
// and increases, and the preview states the change before it is saved.
func TestTUIFeatSelectionPreviewAndConfirm(t *testing.T) {
	m := &creationChoiceMock{choices: []srd521.CreationChoice{
		{Kind: srd521.SelectFeat, EntryID: "level-4/ability-score-improvement/strength+2", Label: "Fighter level 4 Ability Score Improvement: Ability Score Improvement (Strength +2)"},
		{Kind: srd521.SelectFeat, EntryID: "level-4/grappler/strength+1", Label: "Fighter level 4 Ability Score Improvement: Grappler (Strength +1)"},
	}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/choices")
	if view := a.narrativeView().View(); !strings.Contains(view, "/choose level-4/grappler/strength+1") {
		t.Fatalf("list:\n%s", view)
	}
	send("/choose level-4/grappler/strength+1")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.Intent.Kind != srd521.SelectFeat || a.creationChoiceRequest.Intent.EntryID != "level-4/grappler/strength+1" {
		t.Fatalf("request: %+v", a.creationChoiceRequest)
	}
	send("/confirm-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("confirmed request kept")
	}
}

func TestTUIOriginPreviewConfirmRetryAndCancel(t *testing.T) {
	m := &creationChoiceMock{choices: []srd521.CreationChoice{
		{Kind: srd521.ChooseOrigin, EntryID: "roll-language", Label: "Roll a language"},
		{Kind: srd521.ChooseOrigin, EntryID: "language-orc", Label: "Choose Orc"},
		{Kind: srd521.ChooseOrigin, EntryID: "background/gm/b90cdb50-ec1f-4001-86cc-53483fb94dcb/a/210", Label: "Deckhand A: Navigator’s Tools, 25 GP"},
		{Kind: srd521.ChooseOrigin, EntryID: "background/soldier/a/dragonchess", Label: "Soldier A: Gaming Set (Dragonchess), 14 GP"},
	}}
	m.fail = true
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	shows := func(want string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), want) {
			t.Fatalf("missing %q:\n%s", want, a.narrativeView().View())
		}
	}
	send("/confirm-choice")
	send("/choices")
	shows("/choose roll-language: Roll a language")
	shows("/choose language-orc: Choose Orc")
	for _, bad := range []string{"/choices now", "/choose", "/choose a b"} {
		send(bad)
		if a.creationChoiceRequest != nil || len(m.previews) != 0 {
			t.Fatalf("%q previewed a choice", bad)
		}
	}
	send("/choose champion")
	shows("No open choice has that name.")
	m.refusal = "Origin unavailable."
	send("/choose roll-language")
	shows("Origin unavailable")
	if a.creationChoiceRequest != nil {
		t.Fatal("unavailable preview held a request")
	}
	m.refusal = ""
	send("/choose roll-language")
	shows("/confirm-choice to save it")
	send("/cancel-choice")
	shows("nothing was saved")
	if a.creationChoiceRequest != nil {
		t.Fatal("cancel kept the request")
	}
	send("/choose background/gm/b90cdb50-ec1f-4001-86cc-53483fb94dcb/a/210")
	shows("Deckhand A")
	send("/cancel-choice")
	send("/choose background/soldier/a/dragonchess")
	shows("Gaming Set (Dragonchess)")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.Intent.EntryID != "background/soldier/a/dragonchess" {
		t.Fatalf("request: %+v", a.creationChoiceRequest)
	}
	send("/choose roll-language")
	shows("cancel the pending choice first")
	// A lost confirmation keeps the same action ID for the retry.
	id := a.creationChoiceRequest.ActionID
	send("/confirm-choice")
	shows("Delivery uncertain")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.ActionID != id {
		t.Fatal("retry lost its action ID")
	}
	m.fail = false
	send("/confirm-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("confirmed request kept")
	}
	m.choices = nil
	send("/choices")
	shows("No starting equipment, subclass, spell or feat choice is open")
	m.results = []string{"d12: 11 — Halfling (repeat, no new language)", "Languages (communicate, read and write): Common, Halfling", "Alignment: Neutral Good", "Soldier A: Gaming Set (Dragonchess), 14 GP"}
	a = NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ = a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send("/choices")
	shows(m.results[0])
	shows("Common, Halfling")
	shows("Alignment: Neutral Good")
	shows("Soldier A: Gaming Set (Dragonchess), 14 GP")
}

func TestTUIStartingScores(t *testing.T) {
	b, err := srd521.SupportedBuildForConcept("Human Cleric", "Acolyte")
	if err != nil {
		t.Fatal(err)
	}
	b.ScorePolicy = srd521.ScorePolicy{PointCost: true, Random: true}
	stats, err := b.Stats()
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := srd521.Project(stats, 1, 10, 10, 0)
	if err != nil {
		t.Fatal(err)
	}
	m := &creationChoiceMock{choices: sheet.CreationChoices}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 150, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/choices")
	if !strings.Contains(a.narrativeView().View(), "Use Point Cost (27 points)") {
		t.Fatal("missing policy option")
	}
	send("/choose roll-abilities")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.Intent.EntryID != "roll-abilities" {
		t.Fatal("missing roll preview")
	}
	send("/cancel-choice")
	send("/choose method-point-cost")
	send("/cancel-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("cancel kept request")
	}
	send("/choose method-point-cost")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.Intent.EntryID != "method-point-cost" {
		t.Fatal("missing selection")
	}
	send("/confirm-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("confirmation still pending")
	}
}

func TestTUIHumanRestChoice(t *testing.T) {
	m := &creationChoiceMock{choices: []srd521.CreationChoice{{Kind: srd521.LongRest, EntryID: srd521.ResourcefulShare, Label: "Give the extra Heroic Inspiration"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 180, Height: 60})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/choices")
	if !strings.Contains(a.narrativeView().View(), "/choose resourceful-share") {
		t.Fatal("missing share")
	}
	send("/choose resourceful-share")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.Intent.Kind != srd521.LongRest {
		t.Fatal("not a rest")
	}
	send("/cancel-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("cancel")
	}
	send("/choose resourceful-share")
	send("/confirm-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("unconfirmed")
	}
}

func TestTUIProtectorsWriteCancelAndEraseRetry(t *testing.T) {
	m := &creationChoiceMock{}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	id := uuid.NewString()
	send("/choose protectors/write/" + id)
	if r := a.creationChoiceRequest; r == nil || r.Intent.Kind != srd521.WarlockBookAction || r.Intent.EntryID != "write/"+id {
		t.Fatalf("write: %+v", r)
	}
	send("/cancel-choice")
	if a.creationChoiceRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed a write")
	}
	send("/choose protectors/erase/" + id)
	m.fail = true
	send("/confirm-choice")
	m.fail = false
	send("/confirm-choice")
	if len(m.requests) != 2 || a.creationChoiceRequest != nil {
		t.Fatalf("confirmation count/state: %+v", m.requests)
	}
	first, second := m.requests[0], m.requests[1]
	if first.ActionID != second.ActionID || first.ExpectedRevision != "book-revision" ||
		first.Intent.Kind != srd521.WarlockBookAction || first.Intent.EntryID != "erase/"+id ||
		second.Intent.EntryID != first.Intent.EntryID || second.ExpectedRevision != first.ExpectedRevision {
		t.Fatalf("erase retry changed: %+v %+v", first, second)
	}
}

func TestTUIMysticArcanumReplacement(t *testing.T) {
	entry := "replace-arcanum/true-seeing/circle-of-death"
	m := &creationChoiceMock{choices: []srd521.CreationChoice{{Kind: srd521.ChooseWarlock, EntryID: entry, Label: "Replace Mystic Arcanum level 6"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	send := func(input string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/choose " + entry)
	if a.creationChoiceRequest == nil {
		t.Fatal("no preview")
	}
	send("/cancel-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("cancel retained request")
	}
	send("/choose " + entry)
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.Intent.EntryID != entry || a.creationChoiceRequest.Intent.Kind != srd521.ChooseWarlock {
		t.Fatal("wrong request")
	}
	id := a.creationChoiceRequest.ActionID
	m.fail = true
	send("/confirm-choice")
	if a.creationChoiceRequest == nil || a.creationChoiceRequest.ActionID != id {
		t.Fatal("delivery lost identity")
	}
	m.fail = false
	send("/confirm-choice")
	if a.creationChoiceRequest != nil {
		t.Fatal("request remained")
	}
}

// A species trait's action goes through the same list, preview and
// confirmation, but isn't taken once.
func TestTUISpeciesTraitAction(t *testing.T) {
	m := &creationChoiceMock{choices: []srd521.CreationChoice{{Kind: srd521.SpeciesAction, EntryID: srd521.StonecunningEntry, Label: "Stonecunning"}}}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) string {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
		return a.narrativeView().View()
	}
	if view := send("/choices"); !strings.Contains(view, "/choose "+srd521.StonecunningEntry+": Stonecunning") || !strings.Contains(view, "again") || strings.Contains(view, "taken once") {
		t.Fatal(view)
	}
	send("/choose " + srd521.StonecunningEntry)
	send("/confirm-choice")
	if len(m.requests) != 1 || m.requests[0].Intent.Kind != srd521.SpeciesAction || m.requests[0].Intent.EntryID != srd521.StonecunningEntry {
		t.Fatalf("requests: %+v", m.requests)
	}
}
