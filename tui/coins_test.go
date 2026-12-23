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

type coinMock struct {
	tacticalMock
	state   *srd521.SheetEconomy
	targets []game.ActionTarget
	refusal string
	intents []game.ActionIntent
}

func (m *coinMock) CoinState(context.Context, uuid.UUID) (*srd521.SheetEconomy, error) {
	return m.state, nil
}

func (m *coinMock) PreviewCoinAction(_ context.Context, _ uuid.UUID, intent game.ActionIntent) (*game.ActionPreview, error) {
	m.intents = append(m.intents, intent)
	p := &game.ActionPreview{Available: m.refusal == "", Reason: m.refusal, ExpectedRevision: "coins", Intent: intent, Options: []string{"Ruling for " + intent.Kind + "."}}
	if intent.Kind == srd521.TradeBuy && intent.EntryID == "offer-ammo" {
		p.Options = []string{"Buy one listed bundle of Crossbow Bolts (20 pieces) for 1 GP."}
	}
	if intent.Kind == srd521.TradeSell {
		p.Targets = m.targets
	}
	return p, nil
}

func TestTUICoinPreviewConfirmRetryCancelAndTrade(t *testing.T) {
	sword, spare := uuid.New(), uuid.New()
	m := &coinMock{state: &srd521.SheetEconomy{
		Purse:  &srd521.CoinPurse{Coins: srd521.Coins{GP: 20}, ValueCP: 2000, Count: 20, WeightNumerator: 2, WeightDenominator: 5},
		Charge: &srd521.PendingCharge{ID: "charge-1", Label: "Ferry", PriceCP: 1500},
		Offers: []srd521.SheetOffer{{ID: "offer-1", Direction: "sells", Name: "Longsword", PriceCP: 1500}, {ID: "offer-2", Direction: "buys", Name: "Longsword", PriceCP: 750}},
		Lifestyle: &srd521.SheetLifestyle{Unit: "week", Days: 7, Options: []srd521.Lifestyle{{ID: "wretched"}, {ID: "modest", PeriodCP: 700}},
			IncludedRows: []string{"meal-modest"}},
	}, targets: []game.ActionTarget{{ID: uuid.New(), Label: "Equipped sword", UnavailableReason: "Unequip it."}, {ID: sword, Label: "Longsword"}}}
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
	send("/confirm-coins")
	send("/coins")
	for _, want := range []string{"20 GP · worth 20 GP · 20 coins, 2/5 lb.", `GM charge "Ferry": 15 GP`, "Offer 2. Buyer for Longsword: 7 GP, 5 SP. /sell 2", "wretched free; modest 7 GP", "meal-modest"} {
		shows(want)
	}
	for _, bad := range []string{"/pay 15", "/pay -1gp", "/pay 1.5gp", "/pay change 1gp", "/pay 1gp change", "/coins now", "/lifestyle", "/provision ale", "/provision ale 0", "/provision ale -1", "/buy", "/buy x 15gp", "/copy-spell", "/copy-spell scroll 150", "/sell", "/sell 2 7gp item 0", "/sell 2 item 1 7gp", "/sell 2 7gp change 1gp"} {
		send(bad)
		if a.coinRequest != nil || len(m.intents) != 0 {
			t.Fatalf("%q prepared an action", bad)
		}
	}
	send("/buy 3 15gp")
	shows("No such offer here")

	// An unavailable preview shows the server's reason and holds no request.
	m.refusal = "Your coins are worth less than the price of 15 GP."
	send("/pay")
	shows("Unavailable: Your coins are worth less than the price of 15 GP.")
	if a.coinRequest != nil {
		t.Fatal("unavailable preview kept a request")
	}
	m.refusal = ""

	m.state.Charge.Story = true
	send("/coins")
	shows("Asked for Ferry: 15 GP. /pay")
	m.state.Charge.Story, m.state.Charge.Label = false, "skilled · 3 days at 500 CP each"
	send("/coins")
	shows("skilled · 3 days at 500 CP each")
	send("/pay 15gp")
	send("/cancel-coins")
	if a.coinRequest != nil || len(m.requests) != 0 {
		t.Fatal("dismissed agreement paid")
	}
	send("/pay 2pp change 5gp")
	want := srd521.CoinTender{Paid: srd521.Coins{PP: 2}, Change: srd521.Coins{GP: 5}}
	if a.coinRequest == nil || len(m.requests) != 0 || a.coinRequest.Intent.Kind != srd521.CoinPayment || *a.coinRequest.Intent.Coins != want {
		t.Fatalf("payment preview: %+v", a.coinRequest)
	}
	send("/pay 15gp")
	shows("pending coin action first")
	send("/confirm-coins")
	if a.coinRequest == nil || len(m.requests) != 1 {
		t.Fatal("uncertain request lost")
	}
	m.fail = false
	send("/confirm-coins")
	if len(m.requests) != 2 || !reflect.DeepEqual(m.requests[0], m.requests[1]) || a.coinRequest != nil {
		t.Fatal("retry identity changed")
	}

	for command, check := range map[string]func(game.ActionIntent) bool{
		"/lifestyle Modest 7gp": func(i game.ActionIntent) bool {
			return i.Kind == srd521.LifestyleChoose && i.EntryID == "modest" && i.Coins.Paid == (srd521.Coins{GP: 7})
		},
		"/lifestyle wretched": func(i game.ActionIntent) bool { return i.EntryID == "wretched" && i.Coins == nil },
		"/provision meal-modest 1": func(i game.ActionIntent) bool {
			return i.Kind == srd521.ProvisionBuy && i.EntryID == "meal-modest" && i.Quantity == 1 && i.Coins == nil
		},
		"/provision wine-fine 2 20gp": func(i game.ActionIntent) bool { return i.Quantity == 2 && i.Coins.Paid == (srd521.Coins{GP: 20}) },
		"/copy-spell scroll-1": func(i game.ActionIntent) bool {
			return i.Kind == srd521.SpellbookCopy && i.EntryID == "scroll-1" && i.Coins == nil && i.ItemID == uuid.Nil
		},
		"/copy-spell scroll-1 150gp": func(i game.ActionIntent) bool {
			return i.Kind == srd521.SpellbookCopy && i.Coins.Paid == (srd521.Coins{GP: 150})
		},
		"/buy 1 15gp": func(i game.ActionIntent) bool {
			return i.Kind == srd521.TradeBuy && i.EntryID == "offer-1" && i.Coins.Paid == (srd521.Coins{GP: 15})
		},
		"/buy 1": func(i game.ActionIntent) bool {
			return i.Kind == srd521.TradeBuy && i.EntryID == "offer-1" && i.Coins == nil
		},
		"/sell 2": func(i game.ActionIntent) bool {
			return i.Kind == srd521.TradeSell && i.EntryID == "offer-2" && i.Coins == nil
		},
		"/sell 2 7gp 5sp": func(i game.ActionIntent) bool {
			return i.Kind == srd521.TradeSell && i.EntryID == "offer-2" && i.Coins.Received == (srd521.Coins{GP: 7, SP: 5})
		},
	} {
		send(command)
		if a.coinRequest == nil || !check(a.coinRequest.Intent) {
			t.Fatalf("%s: %+v", command, a.coinRequest)
		}
		if a.coinRequest.Intent.Kind == srd521.TradeSell && a.coinRequest.TargetID != sword {
			t.Fatalf("sale target: %v", a.coinRequest.TargetID)
		}
		send("/cancel-coins")
		if a.coinRequest != nil || len(m.requests) != 2 {
			t.Fatal("cancel committed")
		}
	}

	m.state.Offers = append(m.state.Offers, srd521.SheetOffer{ID: "offer-ammo", Direction: "sells", Name: "Crossbow Bolts", PriceCP: 100})
	send("/coins")
	send("/buy 3 1gp")
	shows("Crossbow Bolts (20 pieces)")
	if a.coinRequest == nil || a.coinRequest.Intent.EntryID != "offer-ammo" {
		t.Fatal("lost the ammunition purchase")
	}
	send("/cancel-coins")
	if a.coinRequest != nil || len(m.requests) != 2 {
		t.Fatal("canceled ammunition purchase committed")
	}

	// With two eligible items the player names one.
	m.targets = []game.ActionTarget{{ID: sword, Label: "Longsword"}, {ID: spare, Label: "Spare longsword"}}
	send("/sell 2 7gp 5sp")
	shows("Repeat /sell with item N.")
	if a.coinRequest != nil {
		t.Fatal("chose an item for the player")
	}
	send("/sell 2 7gp 5sp item 2")
	if a.coinRequest == nil || a.coinRequest.TargetID != spare {
		t.Fatalf("named item: %+v", a.coinRequest)
	}
}
