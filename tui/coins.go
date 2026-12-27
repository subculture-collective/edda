package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

// coinEngine prepares and confirms coin actions for the owner's character.
type coinEngine interface {
	CoinState(context.Context, uuid.UUID) (*srd521.SheetEconomy, error)
	PreviewCoinAction(context.Context, uuid.UUID, game.ActionIntent) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

type coinStateMsg struct {
	state *srd521.SheetEconomy
	err   error
}

type coinPreparedMsg struct {
	preview *game.ActionPreview
	// item is the 1-based sale target the player named, or 0.
	item int
	// notice replaces the preview when the command could not be prepared.
	notice string
	err    error
}

type coinConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

const coinUsage = "Coins: /coins · /pay · /lifestyle NAME · /provision ROW QUANTITY · /buy OFFER · /sell OFFER [item N] · /copy-spell SCROLL-ID, or BOOK-ID=SPELL,SPELL; the preview picks coins that fit, or name them after the command as 2pp 5gp [change 5gp]; then /confirm-coins or /cancel-coins."

var coinCommands = []string{"/coins", "/pay", "/lifestyle", "/provision", "/buy", "/sell", "/copy-spell", "/confirm-coins", "/cancel-coins"}

// updateCoins handles the coin commands and their results. It reports whether
// the message belonged to them.
func (a *App) updateCoins(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, ok := a.updatePack(msg); ok {
		return cmd, true
	}
	switch msg := msg.(type) {
	case coinStateMsg:
		a.turnBusy = false
		if msg.err != nil || msg.state == nil {
			a.coinFailed("read coins", msg.err)
			return nil, true
		}
		a.systemSay(describeCoins(msg.state))
		return nil, true
	case coinPreparedMsg:
		a.turnBusy = false
		a.coinPrepared(msg)
		return nil, true
	case coinConfirmedMsg:
		a.turnBusy = false
		text := "Delivery uncertain; /confirm-coins retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.coinRequest = nil
			text = "Action changed; prepare it again."
		}
		if msg.err == nil && msg.result != nil {
			a.coinRequest = nil
			text = msg.result.Narrative
		} else if msg.err != nil && !errors.Is(msg.err, engine.ErrActionRefresh) {
			a.logger().Error("confirm coin action", "error", logging.Redact(msg.err.Error()))
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(strings.ToLower(msg.Input))
		if len(fields) == 0 || !slices.Contains(coinCommands, fields[0]) {
			return nil, false
		}
		return a.submitCoins(fields), true
	}
	return nil, false
}

func (a *App) coinFailed(action string, err error) {
	if err != nil {
		a.logger().Error(action, "error", logging.Redact(err.Error()))
	}
	a.systemSay("Coin actions are unavailable for this campaign's character.")
}

// parseCoinWords reads "2pp 5gp [change 5gp]". Prices are never typed: the
// server takes each from its own record or table.
func parseCoinWords(words []string, received bool) (*srd521.CoinTender, error) {
	if len(words) == 0 {
		return nil, nil
	}
	first, change := words, []string(nil)
	if i := slices.Index(words, "change"); i >= 0 {
		first, change = words[:i], words[i+1:]
		if received || len(first) == 0 || len(change) == 0 {
			return nil, errors.New("change follows the coins handed over")
		}
	}
	coins, err := srd521.ParseCoins(strings.Join(first, ","))
	if err != nil {
		return nil, err
	}
	returned, err := srd521.ParseCoins(strings.Join(change, ","))
	if err != nil {
		return nil, err
	}
	if received {
		return &srd521.CoinTender{Received: coins}, nil
	}
	return &srd521.CoinTender{Paid: coins, Change: returned}, nil
}

// coinCommand is one parsed preview request. offer is the 1-based offer a
// trade names.
type coinCommand struct {
	intent      game.ActionIntent
	offer, item int
}

func parseCoinCommand(fields []string) (coinCommand, error) {
	var c coinCommand
	command, args := fields[0], fields[1:]
	received := command == "/sell"
	positive := func(text string) (int, error) {
		n, err := strconv.Atoi(text)
		if err != nil || n < 1 {
			return 0, errors.New("expected a positive number")
		}
		return n, nil
	}
	var err error
	switch command {
	case "/pay":
		c.intent.Kind = srd521.CoinPayment
	case "/lifestyle", "/provision", "/buy", "/sell", "/copy-spell":
		if len(args) == 0 {
			return c, errors.New("missing argument")
		}
		switch command {
		case "/lifestyle":
			c.intent.Kind, c.intent.EntryID, args = srd521.LifestyleChoose, args[0], args[1:]
		case "/copy-spell":
			c.intent.Kind, c.intent.EntryID, args = srd521.SpellbookCopy, args[0], args[1:]
		case "/provision":
			if len(args) < 2 {
				return c, errors.New("name the row and quantity")
			}
			c.intent.Kind, c.intent.EntryID = srd521.ProvisionBuy, args[0]
			if c.intent.Quantity, err = positive(args[1]); err != nil {
				return c, err
			}
			args = args[2:]
		default:
			c.intent.Kind = srd521.TradeBuy
			if received {
				c.intent.Kind = srd521.TradeSell
				if i := slices.Index(args, "item"); i >= 0 {
					if i != len(args)-2 {
						return c, errors.New("item N ends the command")
					}
					if c.item, err = positive(args[i+1]); err != nil {
						return c, err
					}
					args = args[:i]
				}
				if len(args) == 0 {
					return c, errors.New("name the offer")
				}
			}
			if c.offer, err = positive(args[0]); err != nil {
				return c, err
			}
			args = args[1:]
		}
	}
	c.intent.Coins, err = parseCoinWords(args, received)
	return c, err
}

func (a *App) submitCoins(fields []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(coinEngine)
	if !ok {
		return nil
	}
	ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
	switch fields[0] {
	case "/coins":
		if len(fields) != 1 {
			a.systemSay(coinUsage)
			return nil
		}
		a.turnBusy = true
		return func() tea.Msg {
			state, err := se.CoinState(ctx, campaign)
			return coinStateMsg{state, err}
		}
	case "/cancel-coins":
		a.coinRequest = nil
		a.systemSay("Coin confirmation dismissed. Nothing was paid or traded.")
		return nil
	case "/confirm-coins":
		if a.coinRequest == nil {
			a.systemSay(coinUsage)
			return nil
		}
		request := *a.coinRequest
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return coinConfirmedMsg{result, err}
		}
	}
	if a.coinRequest != nil {
		a.systemSay("Confirm/retry or cancel the pending coin action first.")
		return nil
	}
	command, err := parseCoinCommand(fields)
	if err != nil {
		a.systemSay(coinUsage)
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		intent := command.intent
		if command.offer > 0 {
			state, err := se.CoinState(ctx, campaign)
			if err != nil || state == nil {
				return coinPreparedMsg{err: err}
			}
			if command.offer > len(state.Offers) {
				return coinPreparedMsg{notice: "No such offer here. /coins lists the current offers."}
			}
			intent.EntryID = state.Offers[command.offer-1].ID
		}
		preview, err := se.PreviewCoinAction(ctx, campaign, intent)
		return coinPreparedMsg{preview: preview, item: command.item, err: err}
	}
}

func (a *App) coinPrepared(msg coinPreparedMsg) {
	if msg.notice != "" {
		a.systemSay(msg.notice)
		return
	}
	if msg.err != nil || msg.preview == nil {
		a.coinFailed("prepare coin action", msg.err)
		return
	}
	preview := msg.preview
	if !preview.Available {
		a.systemSay(strings.TrimSpace(strings.Join(preview.Options, " ") + " Unavailable: " + preview.Reason))
		return
	}
	request := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
	lines := []string{strings.Join(preview.Options, " ")}
	if preview.Intent.Kind == srd521.TradeSell {
		eligible := []game.ActionTarget{}
		for _, target := range preview.Targets {
			if target.UnavailableReason == "" {
				eligible = append(eligible, target)
			}
		}
		choice := msg.item
		if choice == 0 && len(eligible) == 1 {
			choice = 1
		}
		if choice < 1 || choice > len(eligible) {
			for i, target := range eligible {
				lines = append(lines, fmt.Sprintf("%d. %s", i+1, target.Label))
			}
			a.systemSay(strings.Join(lines, "\n") + "\nRepeat /sell with item N.")
			return
		}
		request.TargetID = eligible[choice-1].ID
		lines = append(lines, "Item: "+eligible[choice-1].Label+".")
	}
	a.coinRequest = &request
	a.systemSay("Preview only: " + strings.Join(lines, " ") + " /confirm-coins to commit; /cancel-coins to dismiss.")
}

// describeCoins lists the holding and every coin action the sheet offers.
func describeCoins(state *srd521.SheetEconomy) string {
	lines := []string{}
	if p := state.Purse; p != nil {
		lines = append(lines, fmt.Sprintf("Coins: %s · worth %s · %d coins, %s.", p.Coins, srd521.FormatCoinValue(p.ValueCP), p.Count, game.FormatPounds(p.WeightNumerator, p.WeightDenominator)))
	} else {
		lines = append(lines, state.PurseUnavailable)
	}
	if c := state.Charge; c != nil {
		if c.Story {
			lines = append(lines, fmt.Sprintf("Asked for %s: %s. /pay", c.Label, srd521.FormatCoinValue(c.PriceCP)))
		} else {
			lines = append(lines, fmt.Sprintf("GM charge %q: %s. /pay", c.Label, srd521.FormatCoinValue(c.PriceCP)))
		}
	}
	for i, o := range state.Offers {
		verb, command := "For sale", "/buy"
		if o.Direction == srd521.OfferBuys {
			verb, command = "Buyer for", "/sell"
		}
		detail := srd521.FormatCoinValue(o.PriceCP)
		if o.Unavailable != "" {
			detail = o.Unavailable
		}
		lines = append(lines, fmt.Sprintf("Offer %d. %s %s: %s. %s %d", i+1, verb, o.Name, detail, command, i+1))
	}
	if l := state.Lifestyle; l != nil {
		if l.Choice != "" {
			chosen, _ := srd521.LifestyleNamed(l.Choice)
			lines = append(lines, fmt.Sprintf("Lifestyle for this %s of %d days: %s, recorded.", l.Unit, l.Days, chosen.Name))
		} else {
			prices := []string{}
			for _, option := range l.Options {
				price := "free"
				if option.PeriodCP > 0 {
					price = srd521.FormatCoinValue(option.PeriodCP)
				}
				prices = append(prices, option.ID+" "+price)
			}
			lines = append(lines, fmt.Sprintf("Choose a lifestyle for this %s of %d days: %s. /lifestyle NAME", l.Unit, l.Days, strings.Join(prices, "; ")))
		}
		for _, row := range l.IncludedRows {
			lines = append(lines, "Included by the GM, one purchase: "+row+". /provision "+row+" 1")
		}
	}
	rows := []string{}
	for _, row := range srd521.Provisions() {
		rows = append(rows, row.ID+" "+srd521.FormatCoinValue(row.PriceCP))
	}
	lines = append(lines, "Food, Drink, and Lodging: "+strings.Join(rows, "; ")+". /provision ROW QUANTITY")
	return strings.Join(lines, "\n")
}
