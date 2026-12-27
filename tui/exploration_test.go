package tui

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type explorationMock struct {
	tacticalMock
	wood, peak uuid.UUID
	declared   string
	prone      bool
	previews   []string
	dismissals []game.ActionTarget
}

func (m *explorationMock) PreviewDoor(_ context.Context, _ uuid.UUID, number int) ([]srd521.SheetDoor, *game.ActionPreview, error) {
	m.previews = append(m.previews, "door")
	doors := []srd521.SheetDoor{{ID: "d1", Name: "Oak door", State: "closed"}, {ID: "d2", Name: "Iron door"}}
	switch number {
	case 1:
		return doors, &game.ActionPreview{Available: true, ExpectedRevision: "door", Intent: game.ActionIntent{Kind: srd521.OpenDoor, EntryID: "d1"}, Options: []string{"Open Oak door."}}, nil
	case 2:
		return doors, &game.ActionPreview{Reason: "Locked doors are not supported."}, nil
	}
	return doors, nil, nil
}

func (m *explorationMock) PreviewTravel(_ context.Context, _ uuid.UUID, pace string) (*game.ActionPreview, error) {
	m.previews = append(m.previews, pace)
	return &game.ActionPreview{Available: true, ExpectedRevision: "travel", Intent: game.ActionIntent{Kind: srd521.TravelHour, EntryID: pace}, Options: []string{"Travel one segment."}, Targets: []game.ActionTarget{{ID: m.wood, Label: "Wood: 1.00 miles" + m.declared}, {ID: m.peak, Label: "Peak: 2.00 miles", UnavailableReason: "mountain terrain allows at most a slow pace"}}}, nil
}

func (m *explorationMock) PreviewStand(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	m.previews = append(m.previews, "stand")
	if !m.prone {
		return &game.ActionPreview{Reason: "No supported encounter is active."}, nil
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "stand", Intent: game.ActionIntent{Kind: combat.EncounterStand}, Options: []string{"Stand up from Prone."}}, nil
}

func (m *explorationMock) PreviewJump(_ context.Context, _ uuid.UUID, entry string) (*game.ActionPreview, error) {
	m.previews = append(m.previews, "jump")
	return &game.ActionPreview{Available: true, ExpectedRevision: "jump", Intent: game.ActionIntent{Kind: combat.EncounterJump, EntryID: entry}, Options: []string{"Jump."}}, nil
}

func (m *explorationMock) PreviewJumpDismissal(_ context.Context, _ uuid.UUID) (*game.ActionPreview, error) {
	m.previews = append(m.previews, "jump-dismiss")
	if len(m.dismissals) == 0 {
		return &game.ActionPreview{Reason: "No active Jump casts can be dismissed."}, nil
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "jump-dismiss", Intent: game.ActionIntent{Kind: "jump-dismiss"}, Options: []string{"Dismiss Jump."}, Targets: m.dismissals}, nil
}

type explorationTUI struct {
	t *testing.T
	a App
}

func newExplorationTUI(t *testing.T, m *explorationMock) *explorationTUI {
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 200, Height: 60})
	return &explorationTUI{t: t, a: model.(App)}
}

func (u *explorationTUI) send(input string) {
	u.t.Helper()
	model, cmd := u.a.Update(narrative.SubmitMsg{Input: input})
	u.a = model.(App)
	if cmd != nil {
		model, _ = u.a.Update(cmd())
		u.a = model.(App)
	}
}

func (u *explorationTUI) shows(want string) {
	u.t.Helper()
	if !strings.Contains(u.a.narrativeView().View(), want) {
		u.t.Fatalf("missing %q:\n%s", want, u.a.narrativeView().View())
	}
}

func TestTUIDoorListPreviewCancelConfirmAndRetry(t *testing.T) {
	m := &explorationMock{}
	m.fail = true
	u := newExplorationTUI(t, m)
	// A door fact is never an argument.
	for _, bad := range []string{"/confirm-door", "/door open", "/door 0", "/door 1 open", "/cancel-door now"} {
		u.send(bad)
	}
	if u.a.doorRequest != nil || len(m.previews) != 0 || len(m.requests) != 0 {
		t.Fatalf("bad input reached the engine: %v", m.previews)
	}
	u.send("/door")
	u.shows("1. Oak door (closed)")
	u.shows("2. Iron door")
	u.send("/door 3")
	u.shows("That door number is not offered.")
	u.send("/door 2")
	u.shows("Locked doors are not supported.")
	if u.a.doorRequest != nil {
		t.Fatal("refused door pending")
	}
	u.send("/door 1")
	u.shows("Preview only: Open Oak door.")
	u.send("/door 2")
	u.shows("Confirm/retry or cancel the pending door action first.")
	u.send("/cancel-door")
	if u.a.doorRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	u.send("/door 1")
	u.send("/confirm-door")
	if u.a.doorRequest == nil || len(m.requests) != 1 {
		t.Fatal("uncertain request lost")
	}
	m.fail = false
	u.send("/confirm-door")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != "d1" || m.requests[0].TargetID != uuid.Nil || u.a.doorRequest != nil {
		t.Fatalf("retry identity: %+v", m.requests)
	}
}

func TestTUIJumpPreviewsTheDeclaredDistanceAndRetries(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	for _, bad := range []string{"/jump", "/jump 0", "/jump 31", "/jump many", "/jump long 0", "/jump long far", "/jump long 5 5", "/confirm-jump"} {
		u.send(bad)
	}
	if len(m.previews) != 0 || u.a.crawlRequest != nil {
		t.Fatalf("bad jump reached engine: %v", m.previews)
	}
	u.send("/jump 20")
	u.shows("Preview only: Jump.")
	u.send("/confirm-step")
	u.send("/cancel-crawl")
	if len(m.requests) != 0 || u.a.crawlRequest == nil {
		t.Fatal("a different movement command handled Jump")
	}
	u.send("/confirm-jump")
	if len(m.requests) != 1 || m.requests[0].Intent.Kind != combat.EncounterJump || m.requests[0].Intent.EntryID != "20" {
		t.Fatalf("jump request = %+v", m.requests)
	}
	for command, entry := range map[string]string{"/jump long": "long", "/jump long 45": "long-45"} {
		u.send(command)
		if u.a.crawlRequest == nil || u.a.crawlRequest.Intent.EntryID != entry {
			t.Fatalf("%s: %+v", command, u.a.crawlRequest)
		}
		u.send("/cancel-jump")
	}
}

func TestTUIJumpDismissListsSelectsCancelsAndConfirms(t *testing.T) {
	first, second := uuid.New(), uuid.New()
	m := &explorationMock{dismissals: []game.ActionTarget{{ID: first, Label: "Jump cast on Mira"}, {ID: second, Label: "Jump cast on Bram", UnavailableReason: "not your cast"}}}
	u := newExplorationTUI(t, m)
	u.send("/jump dismiss")
	u.shows("1. Jump cast on Mira")
	u.shows("2. Jump cast on Bram. Unavailable: not your cast")
	u.send("/jump dismiss 3")
	u.shows("That Jump cast number is not offered")
	u.send("/jump dismiss 2")
	u.shows("Jump cast on Bram. Unavailable: not your cast")
	if u.a.crawlRequest != nil {
		t.Fatal("unavailable Jump dismissal became pending")
	}
	u.send("/jump dismiss 1")
	if r := u.a.crawlRequest; r == nil || r.Intent.Kind != "jump-dismiss" || r.TargetID != first {
		t.Fatalf("dismissal preview = %+v", r)
	}
	u.send("/cancel-jump")
	if u.a.crawlRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancelled Jump dismissal committed")
	}
	u.send("/jump dismiss 1")
	u.send("/confirm-jump")
	if len(m.requests) != 1 || m.requests[0].Intent.Kind != "jump-dismiss" || m.requests[0].TargetID != first || u.a.crawlRequest != nil {
		t.Fatalf("dismissal confirmation = %+v", m.requests)
	}
	m.dismissals = nil
	u.send("/jump dismiss")
	u.shows("No active Jump casts can be dismissed.")
}

func TestTUITravelPaceDestinationAndConfirm(t *testing.T) {
	m := &explorationMock{wood: uuid.New(), peak: uuid.New()}
	u := newExplorationTUI(t, m)
	// No distance or terrain is accepted.
	for _, bad := range []string{"/confirm-travel", "/travel", "/travel gallop", "/travel normal forest", "/travel normal 1 5280"} {
		u.send(bad)
	}
	if u.a.travelRequest != nil || len(m.previews) != 0 {
		t.Fatalf("bad input reached the engine: %v", m.previews)
	}
	u.send("/travel Normal")
	u.shows("1. Wood: 1.00 miles")
	u.shows("2. Peak: 2.00 miles. Unavailable: mountain terrain allows at most a slow pace")
	u.send("/travel normal 3")
	u.shows("That destination number is not offered")
	u.send("/travel normal 2")
	if u.a.travelRequest != nil {
		t.Fatal("unavailable destination pending")
	}
	u.send("/travel normal 1")
	u.shows("Destination: Wood: 1.00 miles. /confirm-travel to commit")
	if r := u.a.travelRequest; r == nil || r.TargetID != m.wood || r.Intent.EntryID != srd521.PaceNormal || len(m.requests) != 0 {
		t.Fatalf("travel preview: %+v", r)
	}
	u.send("/confirm-travel")
	if len(m.requests) != 1 || m.requests[0].TargetID != m.wood || u.a.travelRequest != nil {
		t.Fatalf("travel confirm: %+v", m.requests)
	}
	if !slices.Equal(m.previews, []string{"normal", "normal", "normal", "normal"}) {
		t.Fatalf("previewed paces: %v", m.previews)
	}
}

func TestTUIStandPreviewAndConfirm(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	u.send("/confirm-stand")
	u.send("/stand now")
	u.send("/stand")
	u.shows("No supported encounter is active.")
	if u.a.standRequest != nil || len(m.previews) != 1 {
		t.Fatalf("stand prepared: %v", m.previews)
	}
	m.prone = true
	u.send("/stand")
	u.shows("Preview only: Stand up from Prone.")
	u.send("/confirm-stand")
	if len(m.requests) != 1 || m.requests[0].Intent.Kind != combat.EncounterStand || m.requests[0].TargetID != uuid.Nil || u.a.standRequest != nil {
		t.Fatalf("stand confirm: %+v", m.requests)
	}
}

func (m *explorationMock) PreviewDropProne(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "drop", Intent: game.ActionIntent{Kind: combat.EncounterDropProne}, Options: []string{"Drop Prone."}}, nil
}
func (m *explorationMock) PreviewCrawl(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "crawl", Intent: game.ActionIntent{Kind: combat.EncounterMove, EntryID: "crawl"}, Options: []string{"Crawl 5 feet."}}, nil
}
func TestTUIPosture(t *testing.T) {
	for control, kind := range map[string]string{"stand": combat.EncounterStand, "drop-prone": combat.EncounterDropProne, "crawl": combat.EncounterMove, "step": combat.EncounterMove} {
		m := &explorationMock{prone: control != "drop-prone" && control != "step"}
		u := newExplorationTUI(t, m)
		u.send("/" + control)
		u.send("/cancel-" + control)
		u.send("/confirm-" + control)
		if len(m.requests) != 0 {
			t.Fatal("cancel")
		}
		u.send("/" + control)
		m.fail = true
		u.send("/confirm-" + control)
		if len(m.requests) != 1 || m.requests[0].Intent.Kind != kind {
			t.Fatal(m.requests)
		}
		m.fail = false
		u.send("/confirm-" + control)
		if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
			t.Fatal("changed request on retry", control)
		}
	}
}

func (m *explorationMock) PreviewMount(_ context.Context, _ uuid.UUID, choice string) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "ride", Intent: game.ActionIntent{Kind: combat.EncounterMount, EntryID: choice}}, nil
}
func TestTUIMount(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	u.send("/mount ride")
	u.send("/cancel-mount")
	u.send("/confirm-mount")
	u.send("/mount attack")
	u.send("/confirm-mount")
	if len(m.requests) != 0 {
		t.Fatal("cancel or attack")
	}
	u.send("/mount ride")
	m.fail = true
	u.send("/confirm-mount")
	m.fail = false
	u.send("/confirm-mount")
	if len(m.requests) != 2 || m.requests[0].Intent.EntryID != "ride" || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatal("retry")
	}
}

func (m *explorationMock) ConfirmAction(ctx context.Context, campaign uuid.UUID, request engine.PreparedAction) (*engine.TurnResult, error) {
	result, err := m.tacticalMock.ConfirmAction(ctx, campaign, request)
	if err == nil && request.Intent.Kind == srd521.ShortRest {
		result.Narrative = "Short Rest finished. Exhaustion level 2 to 1."
	}
	return result, err
}

func (m *explorationMock) PreviewRest(_ context.Context, _ uuid.UUID, kind string) (*game.ActionPreview, error) {
	kind, entry, _ := strings.Cut(kind, "+")
	if srd521.IsWeaponMasteryChoice(kind) && entry == "list" {
		return &game.ActionPreview{Intent: game.ActionIntent{Kind: kind, EntryID: entry}, Options: []string{"Available weapon kinds: Dagger, Longsword."}}, nil
	}
	if entry != "" && kind != srd521.HunterChoice && !srd521.IsWeaponMasteryChoice(kind) {
		entry, _ = srd521.RestEntry(kind, strings.Split(entry, "+"))
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "rest", Intent: game.ActionIntent{Kind: kind, EntryID: entry}}, nil
}
func TestTUIRest(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	u.send("/rest long")
	u.send("/cancel-rest")
	u.send("/rest dawn")
	u.send("/confirm-rest")
	if len(m.requests) != 0 {
		t.Fatal("unrequested rest")
	}
	u.send("/rest short")
	u.send("/confirm-travel")
	u.send("/cancel-travel")
	if len(m.requests) != 0 {
		t.Fatal("confirmed rest as travel")
	}
	m.fail = true
	u.send("/confirm-rest")
	m.fail = false
	u.send("/confirm-rest")
	if len(m.requests) != 2 || m.requests[0].Intent.Kind != srd521.ShortRest || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatal("rest retry")
	}
	u.shows("Exhaustion level 2 to 1")
}

func TestTUIForestCheckConfirmation(t *testing.T) {
	m := &explorationMock{wood: uuid.New(), declared: ". Search known trail, Wisdom (perception) +1 against DC 15"}
	u := newExplorationTUI(t, m)
	u.send("/travel normal 1")
	u.shows("Search known trail, Wisdom (perception) +1 against DC 15")
	u.send("/cancel-travel")
	if u.a.travelRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	u.send("/travel normal 1")
	u.send("/confirm-travel")
	if len(m.requests) != 1 || m.requests[0].TargetID != m.wood || m.requests[0].Intent.Skill != "" || m.requests[0].Intent.EntryID != "normal" {
		t.Fatal("expected one server-resolved travel request")
	}
}

func (m *explorationMock) PreviewStep(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "step", Intent: game.ActionIntent{Kind: combat.EncounterMove}, Options: []string{"Difficult Terrain: this 5-foot step costs 10 feet of movement in total."}}, nil
}

func TestTUIBookRest(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	const entry = "book=mending,minor-illusion,message:identify,alarm"
	u.send("/rest short " + entry)
	u.send("/cancel-rest")
	if len(m.requests) != 0 {
		t.Fatal("cancel spent a rest")
	}
	u.send("/rest long " + entry)
	m.fail = true
	u.send("/confirm-rest")
	m.fail = false
	u.send("/confirm-rest")
	if len(m.requests) != 2 || m.requests[0].Intent.Kind != srd521.LongRest || m.requests[0].Intent.EntryID != "+"+entry || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatalf("rest retry: %+v", m.requests)
	}
}

func TestTUIHighElfCantripRest(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	u.send("/rest short lineage-cantrip=mage-hand")
	u.send("/confirm-rest")
	if len(m.requests) != 0 {
		t.Fatal("changed the cantrip on a Short Rest")
	}
	u.send("/rest long lineage-cantrip=mage-hand")
	u.send("/confirm-rest")
	if len(m.requests) != 1 || m.requests[0].Intent.Kind != srd521.LongRest || m.requests[0].Intent.EntryID != "+lineage-cantrip=mage-hand" {
		t.Fatalf("requests: %+v", m.requests)
	}
}

func TestTUIStepAndCrawlRequireMatchingConfirmation(t *testing.T) {
	for _, pair := range [][2]string{{"crawl", "step"}, {"step", "crawl"}} {
		m := &explorationMock{prone: pair[0] == "crawl"}
		u := newExplorationTUI(t, m)
		u.send("/" + pair[0])
		u.send("/confirm-" + pair[1])
		u.send("/cancel-" + pair[1])
		if len(m.requests) != 0 {
			t.Fatal("confirmed the wrong move")
		}
		u.send("/confirm-" + pair[0])
		if len(m.requests) != 1 {
			t.Fatal("lost pending move")
		}
	}
}

func TestTUIHunterChoicesUseSharedConfirmation(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	u.send("/rest hunter colossus-slayer")
	u.send("/cancel-rest")
	u.send("/confirm-rest")
	if len(m.requests) != 0 {
		t.Fatal("cancelled initial choice submitted")
	}
	u.send("/rest hunter colossus-slayer")
	u.send("/confirm-rest")
	u.send("/rest short hunter=horde-breaker")
	m.fail = true
	u.send("/confirm-rest")
	m.fail = false
	u.send("/confirm-rest")
	if len(m.requests) != 3 || m.requests[0].Intent.Kind != srd521.HunterChoice || m.requests[0].Intent.EntryID != "colossus-slayer" ||
		m.requests[1].Intent.Kind != srd521.ShortRest || m.requests[1].Intent.EntryID != "+hunter=horde-breaker" || !reflect.DeepEqual(m.requests[1], m.requests[2]) {
		t.Fatalf("initial choice/Short Rest retry: %+v", m.requests)
	}
}

func TestTUIRangerMasteryCommands(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	u.send("/rest mastery list")
	u.shows("Available weapon kinds: Dagger")
	u.send("/rest mastery Dagger Longsword")
	u.send("/cancel-rest")
	u.send("/confirm-rest")
	if len(m.requests) != 0 {
		t.Fatal("cancelled mastery submitted")
	}
	u.send("/rest mastery Dagger Longsword")
	u.send("/confirm-rest")
	u.send("/rest long weapon-mastery=Dagger>Greatsword")
	m.fail = true
	u.send("/confirm-rest")
	m.fail = false
	u.send("/confirm-rest")
	if len(m.requests) != 3 || m.requests[0].Intent.Kind != srd521.RangerMasteryChoice ||
		m.requests[0].Intent.EntryID != "Dagger>Longsword" || m.requests[1].Intent.Kind != srd521.LongRest ||
		m.requests[1].Intent.EntryID != "+weapon-mastery=Dagger>Greatsword" || !reflect.DeepEqual(m.requests[1], m.requests[2]) {
		t.Fatalf("initial mastery/Long Rest retry: %+v", m.requests)
	}
}

func TestTUIArcaneRecovery(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	u.send("/rest short arcane-recovery=1,2")
	u.send("/cancel-rest")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	u.send("/rest short arcane-recovery=1,2")
	m.fail = true
	u.send("/confirm-rest")
	m.fail = false
	u.send("/confirm-rest")
	if len(m.requests) != 2 || m.requests[0].Intent.EntryID != "+arcane-recovery=1,2" || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatal("retry")
	}
}

// A rest takes several options at once, and refuses one the rest doesn't have.
func TestTUIRestOptions(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	for _, tc := range []struct{ command, kind, entry string }{
		{"/rest short dice=2", srd521.ShortRest, "hit-dice-2"},
		{"/rest short dice-d6=1", srd521.ShortRest, "hit-dice-d6-1"},
		{"/rest short arcane-recovery=1 dice-d6=1 dice=2", srd521.ShortRest, "hit-dice-2+hit-dice-d6-1+arcane-recovery=1"},
		{"/rest short natural-recovery=1,1,2 dice=1", srd521.ShortRest, "hit-dice-1+natural-recovery=1,1,2"},
		{"/rest long form=wolf>rat land=polar", srd521.LongRest, "+form=wolf>rat+land=polar"},
		{"/rest long prepare=shield,sleep weapon-mastery=Dagger>Light_Hammer", srd521.LongRest, "+prepare=shield,sleep+weapon-mastery=Dagger>Light Hammer"},
	} {
		sent := len(m.requests)
		u.send(tc.command)
		u.send("/confirm-rest")
		if len(m.requests) != sent+1 || m.requests[sent].Intent.Kind != tc.kind || m.requests[sent].Intent.EntryID != tc.entry {
			t.Fatalf("%s: %+v", tc.command, m.requests)
		}
	}
	sent := len(m.requests)
	for _, command := range []string{"/rest", "/rest short prepare=shield", "/rest long dice=2", "/rest short 2", "/rest short dice=1 dice=2", "/rest hunter", "/rest rogue-mastery Dagger"} {
		u.send(command)
		u.send("/confirm-rest")
	}
	if len(m.requests) != sent {
		t.Fatalf("a refused rest was confirmed: %+v", m.requests[sent:])
	}
	u.shows("Short Rest: dice=N (Hit Dice to spend; dice-d6=N")
	u.send("/rest barbarian-mastery list")
	u.shows("Available weapon kinds: Dagger")
	u.send("/rest rogue-mastery Dagger Rapier")
	u.send("/confirm-rest")
	if got := m.requests[len(m.requests)-1].Intent; got.Kind != srd521.RogueMasteryChoice || got.EntryID != "Dagger>Rapier" {
		t.Fatalf("Rogue's first choice: %+v", got)
	}
}

func TestTUIFighterMasteryCommands(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	u.send("/rest fighter-mastery list")
	u.shows("Available weapon kinds: Dagger")
	u.send("/rest fighter-mastery Dagger Longsword Sickle Greatsword")
	u.send("/cancel-rest")
	u.send("/confirm-rest")
	if len(m.requests) != 0 {
		t.Fatal("cancelled choice written")
	}
	u.send("/rest fighter-mastery Dagger Longsword Sickle Greatsword")
	u.send("/confirm-rest")
	u.send("/rest long weapon-mastery=Dagger>Greatsword")
	m.fail = true
	u.send("/confirm-rest")
	m.fail = false
	u.send("/confirm-rest")
	if len(m.requests) != 3 || m.requests[0].Intent.Kind != srd521.FighterMasteryChoice ||
		m.requests[0].Intent.EntryID != "Dagger>Longsword>Sickle>Greatsword" ||
		m.requests[1].Intent.EntryID != "+weapon-mastery=Dagger>Greatsword" || !reflect.DeepEqual(m.requests[1], m.requests[2]) {
		t.Fatalf("commands: %+v", m.requests)
	}
}

func TestTUIPaladinMasteryCommands(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	u.send("/rest paladin-mastery list")
	u.shows("Available weapon kinds: Dagger")
	u.send("/rest paladin-mastery Dagger Longsword")
	u.send("/cancel-rest")
	u.send("/confirm-rest")
	if len(m.requests) != 0 {
		t.Fatal("cancelled mastery submitted")
	}
	u.send("/rest paladin-mastery Dagger Longsword")
	u.send("/confirm-rest")
	u.send("/rest long weapon-mastery=Dagger>Greatsword")
	m.fail = true
	u.send("/confirm-rest")
	m.fail = false
	u.send("/confirm-rest")
	if len(m.requests) != 3 || m.requests[0].Intent.Kind != srd521.PaladinMasteryChoice ||
		m.requests[0].Intent.EntryID != "Dagger>Longsword" || m.requests[1].Intent.Kind != srd521.LongRest ||
		m.requests[1].Intent.EntryID != "+weapon-mastery=Dagger>Greatsword" || !reflect.DeepEqual(m.requests[1], m.requests[2]) {
		t.Fatalf("initial mastery/Long Rest retry: %+v", m.requests)
	}
}

func TestTUIForestForagingDeclaredYield(t *testing.T) {
	m := &explorationMock{wood: uuid.New(), peak: uuid.New(), declared: ". Declared foraging yield: 2 ration units, Wisdom (survival) +1 against DC 10"}
	u := newExplorationTUI(t, m)
	u.send("/travel normal")
	u.shows("Declared foraging yield: 2 ration units")
	u.send("/travel normal 1")
	u.shows("DC 10")
	u.send("/cancel-travel")
	if len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	u.send("/travel normal 1")
	m.fail = true
	u.send("/confirm-travel")
	m.fail = false
	u.send("/confirm-travel")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != m.wood {
		t.Fatal(m.requests)
	}
}

func (m *explorationMock) PreviewSwimHour(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	m.previews = append(m.previews, "swim-hour")
	return &game.ActionPreview{Available: true, ExpectedRevision: "swim", Intent: game.ActionIntent{Kind: srd521.DeepWaterSwimHour}, Options: []string{"One hour at 101 feet depth."}}, nil
}
func TestTUISwimHourConfirmation(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	u.send("/swim-hour 101")
	if len(m.previews) != 0 {
		t.Fatal("client depth")
	}
	u.send("/swim-hour")
	u.shows("Preview only: One hour at 101 feet depth.")
	u.send("/cancel-travel")
	if u.a.travelRequest == nil {
		t.Fatal("cross-control cancel")
	}
	u.send("/cancel-swim-hour")
	if u.a.travelRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	u.send("/swim-hour")
	m.fail = true
	u.send("/confirm-swim-hour")
	if u.a.travelRequest == nil || len(m.requests) != 1 {
		t.Fatal("uncertain delivery lost")
	}
	m.fail = false
	u.send("/confirm-swim-hour")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != uuid.Nil || u.a.travelRequest != nil {
		t.Fatal("retry mismatch")
	}
}

func (m *explorationMock) PreviewExtinguish(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	m.previews = append(m.previews, "extinguish-burning")
	return &game.ActionPreview{Available: true, ExpectedRevision: "burning-confirm", Intent: game.ActionIntent{Kind: combat.EncounterExtinguish}, Options: []string{"Spend an action to drop Prone and roll."}}, nil
}
func TestTUIExtinguishBurning(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	u.send("/extinguish-burning 4")
	if len(m.previews) != 0 {
		t.Fatal("client damage")
	}
	u.send("/extinguish-burning")
	u.shows("Preview only: Spend an action")
	u.send("/cancel-drop-prone")
	if u.a.dropRequest == nil {
		t.Fatal("cross-control cancel")
	}
	u.send("/cancel-extinguish-burning")
	if u.a.dropRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	u.send("/extinguish-burning")
	m.fail = true
	u.send("/confirm-extinguish-burning")
	if u.a.dropRequest == nil || len(m.requests) != 1 {
		t.Fatal("uncertain delivery lost")
	}
	m.fail = false
	u.send("/confirm-extinguish-burning")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].TargetID != uuid.Nil || u.a.dropRequest != nil {
		t.Fatal("retry mismatch")
	}
}

func (m *explorationMock) PreviewMinorIllusionStudy(_ context.Context, _ uuid.UUID, actor uuid.UUID) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: true, ExpectedRevision: "sound-study", Intent: game.ActionIntent{ActorID: actor, Kind: srd521.AbilityCheck, EntryID: srd521.MinorIllusionStudy}, Options: []string{"You hear a discrete bell; one Study action."}}, nil
}
func TestTUIMinorIllusionStudy(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	actor := uuid.New()
	u.send("/study-sound " + actor.String())
	if p := u.a.records.gm.illusionRequest; p == nil || p.Intent.ActorID != actor || p.Intent.EntryID != srd521.MinorIllusionStudy {
		t.Fatalf("study selection %+v", p)
	}
	u.send("/cancel-study-sound")
	if u.a.records.gm.illusionRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed")
	}
	u.send("/study-sound " + actor.String())
	m.fail = true
	u.send("/confirm-study-sound")
	m.fail = false
	u.send("/confirm-study-sound")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || u.a.records.gm.illusionRequest != nil {
		t.Fatal("Study retry identity")
	}
}

func (m *explorationMock) PreviewMinorIllusionObject(_ context.Context, _ uuid.UUID, actor uuid.UUID, mode string) (*game.ActionPreview, error) {
	intent := game.ActionIntent{ActorID: actor, Kind: srd521.AbilityCheck, EntryID: mode}
	if mode == srd521.MinorIllusionTouch {
		intent.Kind = mode
		intent.EntryID = ""
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "image-observation", Intent: intent, Options: []string{"A chest is visible."}}, nil
}
func TestTUIMinorIllusionImageObservation(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	actor := uuid.New()
	u.send("/study-image " + actor.String())
	p := u.a.records.gm.imageStudyRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.EntryID != srd521.MinorIllusionImageStudy {
		t.Fatalf("Study %+v", p)
	}
	u.send("/cancel-study-image")
	if u.a.records.gm.imageStudyRequest != nil || len(m.requests) != 0 {
		t.Fatal("cancel Study committed")
	}
	u.send("/touch-image " + actor.String())
	p = u.a.records.gm.imageTouchRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.Kind != srd521.MinorIllusionTouch || p.Intent.EntryID != "" {
		t.Fatalf("contact %+v", p)
	}
	m.fail = true
	u.send("/confirm-touch-image")
	m.fail = false
	u.send("/confirm-touch-image")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || u.a.records.gm.imageTouchRequest != nil {
		t.Fatal("contact retry changed")
	}
}

func (m *explorationMock) PreviewMajorImageObservation(_ context.Context, _ uuid.UUID, actor uuid.UUID) (*game.ActionPreview, error) {
	m.previews = append(m.previews, actor.String())
	return &game.ActionPreview{Intent: game.ActionIntent{ActorID: actor, Kind: srd521.MajorImageObserve}, Reason: "Current sensory observation only.", Options: []string{"A warm golden blaze."}}, nil
}
func TestTUIMajorImageReadOnlyObserver(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	actor := uuid.New()
	u.send("/observe-major-image " + actor.String())
	u.send("/confirm-observe-major-image")
	if !slices.Contains(m.previews, actor.String()) || len(m.requests) != 0 || u.a.records.gm.imageStudyRequest != nil {
		t.Fatal("observer selection or read-only violated")
	}
}

func (m *explorationMock) PreviewMajorObservation(_ context.Context, _ uuid.UUID, actor uuid.UUID, mode string) (*game.ActionPreview, error) {
	intent := game.ActionIntent{ActorID: actor, Kind: mode}
	if _, ok := srd521.ParseSeemingStudy(mode); ok {
		intent.Kind = srd521.AbilityCheck
		intent.EntryID = mode
	} else if prefix, raw, ok := strings.Cut(mode, ":"); ok && (prefix == srd521.SeemingTouch || prefix == srd521.SeemingDismiss) {
		intent.Kind = prefix
		intent.EntryID = raw
	} else if mode == srd521.TerrainStudy || mode == srd521.MajorImageStudy || mode == srd521.SilentImageStudy || mode == srd521.DisguiseStudy {
		intent.Kind = srd521.AbilityCheck
		intent.EntryID = mode
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "major-study", Intent: intent, Options: []string{"The figure is visible."}}, nil
}
func TestTUIMajorImageStudyAndContact(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	actor := uuid.New()
	u.send("/study-major-image " + actor.String())
	p := u.a.records.gm.majorStudyRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.EntryID != srd521.MajorImageStudy {
		t.Fatalf("Study %+v", p)
	}
	u.send("/cancel-study-major-image")
	if len(m.requests) != 0 || u.a.records.gm.majorStudyRequest != nil {
		t.Fatal("cancel committed")
	}
	u.send("/touch-major-image " + actor.String())
	p = u.a.records.gm.majorTouchRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.Kind != srd521.MajorImageTouch {
		t.Fatalf("contact %+v", p)
	}
	m.fail = true
	u.send("/confirm-touch-major-image")
	m.fail = false
	u.send("/confirm-touch-major-image")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || u.a.records.gm.majorTouchRequest != nil {
		t.Fatal("retry identity")
	}
}

func TestTUISilentImageStudyAndContact(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	actor := uuid.New()
	u.send("/observe-silent-image " + actor.String())
	u.send("/confirm-observe-silent-image")
	if len(m.requests) != 0 || u.a.records.gm.silentStudyRequest != nil {
		t.Fatal("observation committed")
	}
	u.send("/study-silent-image " + actor.String())
	p := u.a.records.gm.silentStudyRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.EntryID != srd521.SilentImageStudy {
		t.Fatalf("study %+v", p)
	}
	u.send("/cancel-study-silent-image")
	if len(m.requests) != 0 || u.a.records.gm.silentStudyRequest != nil {
		t.Fatal("cancel committed")
	}
	u.send("/touch-silent-image " + actor.String())
	p = u.a.records.gm.silentTouchRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.Kind != srd521.SilentImageTouch {
		t.Fatalf("contact %+v", p)
	}
	m.fail = true
	u.send("/confirm-touch-silent-image")
	m.fail = false
	u.send("/confirm-touch-silent-image")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || u.a.records.gm.silentTouchRequest != nil {
		t.Fatal("retry identity")
	}
}

func TestTUIDisguiseSelfStudyAndContact(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	actor := uuid.New()
	u.send("/observe-disguise-self " + actor.String())
	u.send("/confirm-observe-disguise-self")
	if len(m.requests) != 0 || u.a.records.gm.disguiseStudyRequest != nil {
		t.Fatal("observation committed")
	}
	u.send("/study-disguise-self " + actor.String())
	p := u.a.records.gm.disguiseStudyRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.EntryID != srd521.DisguiseStudy {
		t.Fatalf("study %+v", p)
	}
	u.send("/cancel-study-disguise-self")
	if len(m.requests) != 0 || u.a.records.gm.disguiseStudyRequest != nil {
		t.Fatal("cancel committed")
	}
	u.send("/touch-disguise-self " + actor.String())
	p = u.a.records.gm.disguiseTouchRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.Kind != srd521.DisguiseTouch {
		t.Fatalf("contact %+v", p)
	}
	m.fail = true
	u.send("/confirm-touch-disguise-self")
	m.fail = false
	u.send("/confirm-touch-disguise-self")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || u.a.records.gm.disguiseTouchRequest != nil {
		t.Fatal("retry identity")
	}
}

func TestTUISeemingReadOnly(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	actor := uuid.New()
	u.send("/observe-seeming " + actor.String())
	u.send("/confirm-observe-seeming")
	if len(m.requests) != 0 || u.a.records.gm.disguiseStudyRequest != nil {
		t.Fatal("read-only committed")
	}
}

func TestTUISeemingInspectionAndDismissal(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	observer, recipient, cast := uuid.New(), uuid.New(), uuid.New()
	u.send("/study-seeming " + observer.String() + " " + recipient.String())
	p := u.a.records.gm.seemingStudyRequest
	if p == nil || p.Intent.ActorID != observer || p.Intent.Kind != srd521.AbilityCheck || p.Intent.EntryID != srd521.SeemingStudyEntry(recipient) {
		t.Fatalf("study %+v", p)
	}
	u.send("/cancel-study-seeming")
	if len(m.requests) != 0 || u.a.records.gm.seemingStudyRequest != nil {
		t.Fatal("cancel")
	}
	u.send("/touch-seeming " + observer.String() + " " + recipient.String())
	p = u.a.records.gm.seemingTouchRequest
	if p == nil || p.Intent.ActorID != observer || p.Intent.Kind != srd521.SeemingTouch || p.Intent.EntryID != recipient.String() {
		t.Fatalf("contact %+v", p)
	}
	m.fail = true
	u.send("/confirm-touch-seeming")
	m.fail = false
	u.send("/confirm-touch-seeming")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatal("retry")
	}
	u.send("/dismiss-seeming " + cast.String())
	p = u.a.records.gm.seemingDismissRequest
	if p == nil || p.Intent.Kind != srd521.SeemingDismiss || p.Intent.EntryID != cast.String() {
		t.Fatalf("dismiss %+v", p)
	}
	u.send("/cancel-dismiss-seeming")
	if len(m.requests) != 2 || u.a.records.gm.seemingDismissRequest != nil {
		t.Fatal("dismiss cancel")
	}
}

func (m *explorationMock) PreviewProgrammedDiscovery(_ context.Context, _ uuid.UUID, actor uuid.UUID, mode string) (*game.ActionPreview, error) {
	intent := game.ActionIntent{ActorID: actor, Kind: mode}
	if prefix, raw, ok := strings.Cut(mode, ":"); ok {
		if prefix == srd521.ProgrammedStudy {
			intent.Kind = srd521.AbilityCheck
			intent.EntryID = mode
		} else {
			intent.Kind = prefix
			intent.EntryID = raw
		}
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "programmed-private", Intent: intent, Options: []string{"Current performance."}}, nil
}
func TestTUIProgrammedDiscovery(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	actor, point := uuid.New(), uuid.New()
	u.send("/observe-programmed-illusion " + actor.String())
	u.send("/confirm-observe-programmed-illusion")
	if len(m.requests) != 0 || u.a.records.gm.programmedStudyRequest != nil {
		t.Fatal("read committed")
	}
	u.send("/study-programmed-illusion " + actor.String() + " " + point.String())
	p := u.a.records.gm.programmedStudyRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.EntryID != srd521.ProgrammedStudyEntry(point) {
		t.Fatalf("study %+v", p)
	}
	u.send("/cancel-study-programmed-illusion")
	if len(m.requests) != 0 || u.a.records.gm.programmedStudyRequest != nil {
		t.Fatal("cancel")
	}
	u.send("/touch-programmed-illusion " + actor.String() + " " + point.String())
	p = u.a.records.gm.programmedTouchRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.Kind != srd521.ProgrammedTouch || p.Intent.EntryID != point.String() {
		t.Fatalf("touch %+v", p)
	}
	m.fail = true
	u.send("/confirm-touch-programmed-illusion")
	m.fail = false
	u.send("/confirm-touch-programmed-illusion")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || u.a.records.gm.programmedTouchRequest != nil {
		t.Fatal("retry")
	}
}

func TestTUITerrainDiscoveryStudyAndTouch(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	actor := uuid.New()
	u.send("/study-hallucinatory-terrain " + actor.String())
	p := u.a.records.gm.terrainStudyRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.EntryID != srd521.TerrainStudy {
		t.Fatalf("Study %+v", p)
	}
	u.send("/cancel-study-hallucinatory-terrain")
	if len(m.requests) != 0 || u.a.records.gm.terrainStudyRequest != nil {
		t.Fatal("cancel committed")
	}
	u.send("/touch-hallucinatory-terrain " + actor.String())
	p = u.a.records.gm.terrainTouchRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.Kind != srd521.TerrainTouch {
		t.Fatalf("contact %+v", p)
	}
	m.fail = true
	u.send("/confirm-touch-hallucinatory-terrain")
	m.fail = false
	u.send("/confirm-touch-hallucinatory-terrain")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || u.a.records.gm.terrainTouchRequest != nil {
		t.Fatal("retry identity")
	}
}

func (m *explorationMock) PreviewGaze(_ context.Context, _ uuid.UUID, actor uuid.UUID, mode string) (*game.ActionPreview, error) {
	return &game.ActionPreview{Available: mode != game.GazePerceive, ExpectedRevision: "gaze", Intent: game.ActionIntent{ActorID: actor, Kind: srd521.FeatureGazeTwoMinds, EntryID: mode}, Options: []string{"Private borrowed sight."}}, nil
}
func TestTUIGazeControl(t *testing.T) {
	m := &explorationMock{}
	u := newExplorationTUI(t, m)
	actor := uuid.New()
	u.send("/perceive-gaze " + actor.String())
	if len(m.requests) != 0 {
		t.Fatal("read committed")
	}
	u.send("/connect-gaze " + actor.String())
	p := u.a.records.gm.gazeRequest
	if p == nil || p.Intent.ActorID != actor || p.Intent.EntryID != game.GazeConnect {
		t.Fatalf("connect %+v", p)
	}
	u.send("/cancel-connect-gaze")
	if len(m.requests) != 0 || u.a.records.gm.gazeRequest != nil {
		t.Fatal("cancel committed")
	}
	u.send("/maintain-gaze " + actor.String())
	m.fail = true
	u.send("/confirm-maintain-gaze")
	m.fail = false
	u.send("/confirm-maintain-gaze")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.EntryID != game.GazeMaintain {
		t.Fatal("retry changed identity")
	}
}
