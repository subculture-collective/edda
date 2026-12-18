package tui

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type mountMock struct {
	coinMock
	transports *srd521.SheetTransports
	loads      []game.ActionIntent
}

func (m *mountMock) TransportState(context.Context, uuid.UUID) (*srd521.SheetTransports, error) {
	return m.transports, nil
}

func (m *mountMock) PreviewTransportAction(_ context.Context, _ uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	m.loads = append(m.loads, intent)
	return &game.ActionPreview{Available: m.refusal == "", Reason: m.refusal, ExpectedRevision: "load", Intent: intent, Options: []string{"Ruling for " + intent.Kind + "."}}, nil
}

func TestTUIMountPreviewConfirmRetryCancelAndRepair(t *testing.T) {
	mule, horse, wagon, ship, pouch := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	m := &mountMock{transports: &srd521.SheetTransports{
		Animals:  []srd521.SheetCarrier{{ID: mule.String(), Name: "Brownie", Row: "Mule", Capacity: "420 lb.", Total: "1 lb.", Limit: "420 lb.", Cargo: []srd521.SheetCargo{{Name: "Pouch", Quantity: 1}}}, {ID: horse.String(), Name: "Duke", Row: "Horse, Draft", HitchedTo: wagon.String()}},
		Vehicles: []srd521.SheetCarrier{{ID: wagon.String(), Name: "Big", Row: "Wagon", Total: "400 lb.", Limit: "2700 lb.", Animals: []string{horse.String()}, OutOfDate: "Pouch changed after it was loaded."}},
		Vessels:  []srd521.SheetVessel{{ID: ship.String(), Name: "Sea Wife", Row: "Sailing Ship", HP: 285, Maximum: 300, DamageThreshold: 15, Berth: "berthed"}},
		Gear:     []srd521.SheetGear{{ItemID: pouch.String(), Name: "Pouch", Quantity: 1, Weight: "1 lb.", LoadedOn: mule.String()}},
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
	send("/confirm-load")
	send("/mounts")
	for _, want := range []string{"Animal 1. Brownie (Mule), capacity 420 lb.: carries 1 lb. of 420 lb.; 1 × Pouch", "hitched to vehicle 1", "Vehicle 1. Big (Wagon): pulls 400 lb. of 2700 lb.; team animal 2", "Out of date: Pouch changed", "Vessel 1. Sea Wife (Sailing Ship): 285/300 HP, damage threshold 15, berthed", "Gear 1. 1 × Pouch: 1 lb., on animal 1"} {
		shows(want)
	}
	for _, bad := range []string{"/mounts now", "/load", "/load 0", "/load x", "/load 1 -1", "/hitch", "/hitch 1 2", "/hitch 1 team", "/hitch 1 team cargo 1", "/hitch 1 team 1 cargo", "/repair", "/repair 1", "/repair 1 1.5 20gp", "/repair 1 -1 20gp", "/repair 1 1 change 1gp"} {
		send(bad)
		if a.loadRequest != nil || a.coinRequest != nil || len(m.loads)+len(m.intents) != 0 {
			t.Fatalf("%q prepared an action", bad)
		}
	}
	for _, missing := range []string{"/load 3", "/load 1 2", "/hitch 2", "/hitch 1 team 3", "/repair 2 1 20gp"} {
		send(missing)
		shows("No such number")
		if a.loadRequest != nil || a.coinRequest != nil || len(m.loads)+len(m.intents) != 0 {
			t.Fatalf("%q prepared an action", missing)
		}
	}

	m.refusal = "Too heavy."
	send("/load 1 1")
	shows("Unavailable: Too heavy.")
	if a.loadRequest != nil {
		t.Fatal("unavailable load was held")
	}
	m.refusal = ""
	send("/hitch 1 team 2 1 cargo 1")
	want := &game.LoadSelection{Items: []uuid.UUID{pouch}, Animals: []uuid.UUID{horse, mule}}
	if a.loadRequest == nil || a.loadRequest.Intent.EntryID != wagon.String() || !reflect.DeepEqual(a.loadRequest.Intent.Load, want) {
		t.Fatalf("hitch request: %+v", a.loadRequest)
	}
	shows("/confirm-load to commit")
	first := *a.loadRequest
	send("/load 1")
	shows("pending load first")
	send("/confirm-load")
	shows("Delivery uncertain")
	m.fail = false
	send("/confirm-load")
	if a.loadRequest != nil || len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], first) || !reflect.DeepEqual(m.requests[1], first) {
		t.Fatalf("retry did not reuse the request: %+v", m.requests)
	}
	// Naming nothing empties the carrier.
	send("/load 1")
	if a.loadRequest == nil || a.loadRequest.Intent.Kind != srd521.AnimalLoad || len(a.loadRequest.Intent.Load.Items) != 0 {
		t.Fatalf("unload request: %+v", a.loadRequest)
	}
	send("/cancel-load")
	if a.loadRequest != nil {
		t.Fatal("cancel kept the request")
	}

	// A repair is a coin action.
	send("/repair 1 15 300gp")
	if a.coinRequest == nil || a.coinRequest.Intent.EntryID != ship.String() || a.coinRequest.Intent.Quantity != 15 || a.coinRequest.Intent.Coins.Paid != (srd521.Coins{GP: 300}) {
		t.Fatalf("repair request: %+v", a.coinRequest)
	}
	shows("/confirm-coins to commit")
	send("/repair 1 1 20gp")
	shows("pending coin action first")
	send("/confirm-coins")
	if a.coinRequest != nil || len(m.requests) != 3 {
		t.Fatalf("repair confirmation: %+v", m.requests)
	}
}

func TestTUIBackpackCapacityRetry(t *testing.T) {
	bag, item := uuid.New(), uuid.New()
	m := &mountMock{}
	a := NewAppWithEngine(testCfg, testCampaign, context.Background(), m, nil)
	model, _ := a.Update(tea.WindowSizeMsg{Width: 400, Height: 80})
	a = model.(App)
	send := func(input string) {
		model, cmd := a.Update(narrative.SubmitMsg{Input: input})
		a = model.(App)
		if cmd != nil {
			model, _ = a.Update(cmd())
			a = model.(App)
		}
	}
	send("/backpack " + bag.String() + " " + item.String())
	if a.loadRequest == nil || a.loadRequest.Intent.Kind != srd521.BackpackStore || a.loadRequest.Intent.EntryID != bag.String() || !reflect.DeepEqual(a.loadRequest.Intent.Load.Items, []uuid.UUID{item}) {
		t.Fatal(a.loadRequest)
	}
	send("/cancel-load")
	if len(m.requests) != 0 {
		t.Fatal(m.requests)
	}
	send("/backpack " + bag.String() + " " + item.String())
	m.fail = true
	send("/confirm-load")
	m.fail = false
	send("/confirm-load")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) {
		t.Fatal(m.requests)
	}
	send("/backpack " + bag.String())
	if a.loadRequest == nil || len(a.loadRequest.Intent.Load.Items) != 0 {
		t.Fatal(a.loadRequest)
	}
}
