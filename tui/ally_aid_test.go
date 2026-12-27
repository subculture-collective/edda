package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type allyAidPackMock struct {
	packMock
	newest, named, ally, unavailable, potion uuid.UUID
	previews                                 int
}

func (m *allyAidPackMock) FindActor(context.Context, uuid.UUID, string) (engine.Actor, error) {
	return engine.Actor{ID: m.named, Name: "Mira"}, nil
}

func (m *allyAidPackMock) PreviewAllyAid(ctx context.Context, _ uuid.UUID, entry string) (*game.ActionPreview, error) {
	m.previews++
	actor, named := engine.ActorFromContext(ctx)
	if !named {
		actor = m.newest
	}
	p := &game.ActionPreview{ExpectedRevision: "authorized-aid", Intent: game.ActionIntent{ActorID: actor, Kind: srd521.AllyAid, EntryID: entry}}
	if entry != m.potion.String() && entry != srd521.AllyAidMedicine {
		p.Reason = "Only a Potion of Healing you carry can be administered to you."
		return p, nil
	}
	p.Available = true
	p.Targets = []game.ActionTarget{
		{ID: m.ally, Label: "Rowan (within 5 feet)"},
		{ID: m.unavailable, Label: "Unavailable helper", UnavailableReason: "That helper cannot act."},
	}
	p.Options = []string{"Native aid preview."}
	return p, nil
}

func TestParseAllyAidOwnPotion(t *testing.T) {
	ally := uuid.New()
	for _, tc := range []struct {
		args   []string
		target uuid.UUID
	}{{[]string{"own-potion"}, uuid.Nil}, {[]string{"own-potion", ally.String()}, ally}} {
		if entry, target, ok := parseAllyAid(tc.args); !ok || entry != srd521.AllyAidOwnPotion || target != tc.target {
			t.Errorf("%v: %q, %s, %v", tc.args, entry, target, ok)
		}
	}
}

func TestTUIAllyAidDiscoveryCancelAndExactRetry(t *testing.T) {
	m := &allyAidPackMock{newest: uuid.New(), named: uuid.New(), ally: uuid.New(), unavailable: uuid.New(), potion: uuid.New()}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(s string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: s})
		a = model.(App)
		for cmd != nil {
			model, cmd = a.Update(cmd())
			a = model.(App)
		}
	}
	shows := func(text string) {
		t.Helper()
		if !strings.Contains(a.narrativeView().View(), text) {
			t.Fatalf("missing %q", text)
		}
	}

	for _, bad := range []string{"/ally-aid", "/ally-aid kit", "/ally-aid potion malformed", "/ally-aid medicine " + uuid.Nil.String(), "/ally-aid own-potion " + m.potion.String() + ":kit", "/ally-aid potion " + m.potion.String() + ":healers-kit"} {
		send(bad)
	}
	if m.previews != 0 {
		t.Fatalf("malformed input previewed %d times", m.previews)
	}
	send("/ally-aid potion " + uuid.NewString())
	shows("Only a Potion of Healing you carry")
	send("/ally-aid medicine")
	shows(m.ally.String())
	if strings.Contains(a.narrativeView().View(), m.unavailable.String()) {
		t.Fatal("unavailable helper ID shown")
	}

	send("/ally-aid medicine " + uuid.NewString())
	send("/ally-aid medicine " + m.unavailable.String())
	send("/confirm-ally-aid")
	if a.records.pack != nil || len(m.requests) != 0 {
		t.Fatal("unselected or unavailable ally queued")
	}

	send("/ally-aid medicine " + m.ally.String())
	p := a.records.pack
	if p == nil || p.Intent.ActorID != m.newest {
		t.Fatal("wrong default actor")
	}
	send("/as Mira /ally-aid potion " + m.potion.String() + " " + m.ally.String())
	if a.records.pack != p {
		t.Fatal("new actor overwrote pending Medicine receipt")
	}
	send("/cancel-ally-aid")
	send("/confirm-ally-aid")
	if a.records.pack != nil || len(m.requests) != 0 {
		t.Fatal("cancel committed a request")
	}

	send("/as Mira /ally-aid potion " + m.potion.String() + " " + m.ally.String())
	m.fail = true
	send("/confirm-ally-aid")
	shows("Delivery uncertain. Retry with /confirm-ally-aid")
	m.fail = false
	send("/confirm-ally-aid")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.records.pack != nil {
		t.Fatalf("retry did not preserve request: %+v", m.requests)
	}
	r := m.requests[0]
	if r.ActionID == uuid.Nil || r.ExpectedRevision != "authorized-aid" || r.Intent != (game.ActionIntent{ActorID: m.named, Kind: srd521.AllyAid, EntryID: m.potion.String()}) || r.TargetID != m.ally {
		t.Fatalf("wrong saved operands: %+v", r)
	}
	send("/ally-aid medicine " + m.ally.String())
	send("/confirm-ally-aid")
	if len(m.requests) != 3 || m.requests[2].Intent.ActorID != m.newest || m.requests[2].Intent.EntryID != srd521.AllyAidMedicine || m.requests[2].TargetID != m.ally {
		t.Fatalf("actor context or Medicine binding lost: %+v", m.requests)
	}
}

type purchasedAidMock struct {
	allyAidPackMock
	owner        uuid.UUID
	requestsRead []uuid.UUID
	sceneReads   int
	wrong        bool
}

func (m *purchasedAidMock) RulingScene(_ context.Context, _ uuid.UUID, owner, actor uuid.UUID) (*game.RulingScene, error) {
	m.sceneReads++
	if owner != m.owner || actor != uuid.Nil {
		return nil, engine.ErrRulingNotFound
	}
	return &game.RulingScene{Actor: m.newest}, nil
}

func (m *purchasedAidMock) ListPotionHelpers(_ context.Context, _ uuid.UUID, owner, actor uuid.UUID) (*game.PotionHelperScene, error) {
	m.requestsRead = append(m.requestsRead, actor)
	if owner != m.owner {
		return nil, engine.ErrRulingNotFound
	}
	view := &game.PotionHelperScene{ActorID: actor, LocationID: uuid.New()}
	if m.wrong {
		view.ActorID = uuid.New()
	}
	if actor == m.named {
		view.Potions = []game.PotionHelperPotion{{ID: m.potion, Name: "Potion of Healing", Revision: "private authoring revision"}, {ID: uuid.Nil, Name: "Do not display invalid item"}}
		view.Helpers = []game.PotionHelperChoice{{ID: m.unavailable, Name: "Unapproved GM candidate"}}
	}
	return view, nil
}

func TestTUIPurchasedPotionDiscoveryBindsOwnerAndSelectedActor(t *testing.T) {
	m := &purchasedAidMock{owner: uuid.New(), allyAidPackMock: allyAidPackMock{newest: uuid.New(), named: uuid.New(), ally: uuid.New(), unavailable: uuid.New(), potion: uuid.New()}}
	campaign := testCampaign
	campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	campaign.RulesVersion = "srd-5.2.1"
	campaign.Status = "active"
	a := NewAppWithEngine(testCfg, campaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 100})
	a = model.(App)
	send := func(s string) {
		t.Helper()
		model, cmd := a.Update(narrative.SubmitMsg{Input: s})
		a = model.(App)
		for cmd != nil {
			model, cmd = a.Update(cmd())
			a = model.(App)
		}
	}
	find := func(s string) bool { return strings.Contains(a.narrativeView().View(), s) }
	send("/ally-aid potion")
	if len(m.requestsRead) != 0 || !find("discovery is unavailable") {
		t.Fatal("unauthorized read reached engine")
	}
	a.enableRulings(m.owner)
	send("/ally-aid potion")
	if m.sceneReads != 1 || len(m.requestsRead) != 1 || m.requestsRead[0] != m.newest || !find("No eligible purchased") {
		t.Fatal("default current owner actor not respected")
	}
	m.wrong = true
	send("/as Mira /ally-aid potion")
	if find(m.potion.String()) {
		t.Fatal("mismatched scoped discovery leaked items")
	}
	m.wrong = false
	send("/as Mira /ally-aid potion")
	if m.sceneReads != 1 || len(m.requestsRead) != 3 || m.requestsRead[2] != m.named || !find("Potion of Healing") || !find(m.potion.String()) {
		t.Fatal("explicit actor did not show its owned potion")
	}
	for _, hidden := range []string{"private authoring revision", "Unapproved GM candidate", "Do not display invalid item", m.unavailable.String()} {
		if find(hidden) {
			t.Fatalf("disclosed %q", hidden)
		}
	}
	if a.records.pack != nil || m.previews != 0 || len(m.requests) != 0 {
		t.Fatal("discovery wrote or prepared aid")
	}
	send("/as Mira /ally-aid potion " + m.potion.String())
	if !find(m.ally.String()) || find(m.unavailable.String()) {
		t.Fatal("native preview did not pick only authorized helpers")
	}
	send("/as Mira /ally-aid potion " + m.potion.String() + " " + m.ally.String())
	m.fail = true
	send("/confirm-ally-aid")
	m.fail = false
	send("/confirm-ally-aid")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || m.requests[0].Intent.ActorID != m.named || m.requests[0].TargetID != m.ally || a.records.pack != nil {
		t.Fatalf("not exact retry %+v", m.requests)
	}
}
