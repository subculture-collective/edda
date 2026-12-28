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

// mountEngine prepares and confirms loads, hitches and ship repairs for the
// owner's character.
type mountEngine interface {
	TransportState(context.Context, uuid.UUID) (*srd521.SheetTransports, error)
	PreviewTransportAction(context.Context, uuid.UUID, game.ActionIntent) (*game.ActionPreview, error)
	PreviewCoinAction(context.Context, uuid.UUID, game.ActionIntent) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

type mountStateMsg struct {
	state *srd521.SheetTransports
	err   error
}

type loadPreparedMsg struct {
	preview *game.ActionPreview
	// notice replaces the preview when the command could not be prepared.
	notice string
	err    error
}

type loadConfirmedMsg struct {
	result *engine.TurnResult
	err    error
}

const namedBackpackUsage = "Use /as ACTOR-UUID /backpack BAG-ID [ITEM-ID ...] with exact UUIDs."

const mountUsage = "Mounts: /mounts · /backpack BAG-ID [ITEM-ID...] · /load ANIMAL [GEAR...] · /hitch VEHICLE [team ANIMAL... [cargo GEAR...]] · /repair VESSEL HITPOINTS [COINS [change COINS]]; name each by its /mounts number. A load or hitch with nothing named empties it; confirm with /confirm-load or /cancel-load, and a repair with /confirm-coins."

var mountCommands = []string{"/mounts", "/backpack", "/load", "/hitch", "/repair", "/confirm-load", "/cancel-load"}

// updateMounts handles the mount commands and their results. It reports whether
// the message belonged to them.
func (a *App) updateMounts(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case mountStateMsg:
		a.turnBusy = false
		if msg.err != nil {
			a.mountsFailed("read mounts", msg.err)
			return nil, true
		}
		a.systemSay(describeMounts(msg.state))
		return nil, true
	case loadPreparedMsg:
		a.turnBusy = false
		a.loadPrepared(msg)
		return nil, true
	case loadConfirmedMsg:
		a.turnBusy = false
		text := "Delivery uncertain; /confirm-load retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			a.loadRequest = nil
			text = "Action changed; prepare it again."
		}
		if msg.err == nil && msg.result != nil {
			a.loadRequest = nil
			text = msg.result.Narrative
		} else if msg.err != nil && !errors.Is(msg.err, engine.ErrActionRefresh) {
			a.logger().Error("confirm load", "error", logging.Redact(msg.err.Error()))
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(strings.ToLower(msg.Input))
		if len(fields) == 0 || !slices.Contains(mountCommands, fields[0]) {
			return nil, false
		}
		if _, named := engine.ActorFromContext(a.ctx); named && fields[0] == "/backpack" {
			// Preserve spelling for strict named UUID operands; legacy
			// unscoped commands still accept the existing parser aliases.
			fields = strings.Fields(msg.Input)
		}
		return a.submitMounts(fields), true
	}
	return nil, false
}

func (a *App) mountsFailed(action string, err error) {
	if err != nil {
		a.logger().Error(action, "error", logging.Redact(err.Error()))
	}
	a.systemSay("Mount and vehicle actions are unavailable for this campaign's character.")
}

// mountCommand is one parsed request by /mounts numbers.
type mountCommand struct {
	kind       string
	carrier    int
	team, gear []int
	hitPoints  int
	coins      *srd521.CoinTender
}

func numbers(words []string) ([]int, error) {
	out := []int{}
	for _, word := range words {
		n, err := strconv.Atoi(word)
		if err != nil || n < 1 {
			return nil, errors.New("expected positive numbers")
		}
		out = append(out, n)
	}
	return out, nil
}

func parseMountCommand(fields []string) (mountCommand, error) {
	var c mountCommand
	command, args := fields[0], fields[1:]
	if len(args) == 0 {
		return c, errors.New("name the animal, vehicle or vessel")
	}
	first, err := numbers(args[:1])
	if err != nil {
		return c, err
	}
	c.carrier, args = first[0], args[1:]
	switch command {
	case "/load":
		c.kind = srd521.AnimalLoad
		c.gear, err = numbers(args)
	case "/hitch":
		c.kind = srd521.VehicleHitch
		c.team, c.gear = []int{}, []int{}
		if len(args) == 0 {
			return c, nil
		}
		if args[0] != "team" {
			return c, errors.New("team names the hitched animals")
		}
		team, cargo := args[1:], []string(nil)
		if i := slices.Index(team, "cargo"); i >= 0 {
			team, cargo = team[:i], team[i+1:]
			if len(cargo) == 0 {
				return c, errors.New("cargo names the gear")
			}
		}
		if len(team) == 0 {
			return c, errors.New("team names the hitched animals")
		}
		if c.team, err = numbers(team); err == nil {
			c.gear, err = numbers(cargo)
		}
	case "/repair":
		c.kind = srd521.ShipRepair
		if len(args) == 0 {
			return c, errors.New("name the Hit Points")
		}
		var points []int
		if points, err = numbers(args[:1]); err == nil {
			c.hitPoints = points[0]
			c.coins, err = parseCoinWords(args[1:], false)
		}
	}
	return c, err
}

// resolve turns /mounts numbers into the IDs the server prepares from.
func (c mountCommand) resolve(state *srd521.SheetTransports) (game.ActionIntent, error) {
	intent := game.ActionIntent{Kind: c.kind}
	missing := errors.New("No such number. /mounts lists them.")
	if state == nil {
		return intent, missing
	}
	pick := func(n, count int) bool { return n >= 1 && n <= count }
	switch c.kind {
	case srd521.ShipRepair:
		if !pick(c.carrier, len(state.Vessels)) {
			return intent, missing
		}
		intent.EntryID, intent.Quantity, intent.Coins = state.Vessels[c.carrier-1].ID, c.hitPoints, c.coins
		return intent, nil
	}
	carriers := state.Animals
	if c.kind == srd521.VehicleHitch {
		carriers = state.Vehicles
	}
	if !pick(c.carrier, len(carriers)) {
		return intent, missing
	}
	selection := &game.LoadSelection{Items: []uuid.UUID{}, Animals: []uuid.UUID{}}
	add := func(into *[]uuid.UUID, text string) error {
		id, err := uuid.Parse(text)
		if err != nil {
			return missing
		}
		*into = append(*into, id)
		return nil
	}
	for _, n := range c.gear {
		if !pick(n, len(state.Gear)) {
			return intent, missing
		}
		if err := add(&selection.Items, state.Gear[n-1].ItemID); err != nil {
			return intent, err
		}
	}
	for _, n := range c.team {
		if !pick(n, len(state.Animals)) {
			return intent, missing
		}
		if err := add(&selection.Animals, state.Animals[n-1].ID); err != nil {
			return intent, err
		}
	}
	intent.EntryID, intent.Load = carriers[c.carrier-1].ID, selection
	return intent, nil
}

func (a *App) submitMounts(fields []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(mountEngine)
	if !ok {
		return nil
	}
	ctx, campaign := a.ctx, dbutil.FromPgtype(a.campaign.ID)
	switch fields[0] {
	case "/mounts":
		if len(fields) != 1 {
			a.systemSay(mountUsage)
			return nil
		}
		a.turnBusy = true
		return func() tea.Msg {
			state, err := se.TransportState(ctx, campaign)
			return mountStateMsg{state, err}
		}
	case "/cancel-load":
		a.loadRequest = nil
		a.systemSay("Load confirmation dismissed. Nothing was loaded or hitched.")
		return nil
	case "/confirm-load":
		if a.loadRequest == nil {
			a.systemSay(mountUsage)
			return nil
		}
		request := *a.loadRequest
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return loadConfirmedMsg{result, err}
		}
	}
	if fields[0] == "/backpack" {
		if a.loadRequest != nil {
			a.systemSay("Confirm/retry or cancel the pending load first.")
			return nil
		}
		actor, named := engine.ActorFromContext(ctx)
		usage := mountUsage
		if named {
			usage = namedBackpackUsage
		}
		if len(fields) < 2 || (named && actor == uuid.Nil) {
			a.systemSay(usage)
			return nil
		}
		bag, err := uuid.Parse(fields[1])
		if err != nil || bag == uuid.Nil || (named && bag.String() != fields[1]) {
			a.systemSay(usage)
			return nil
		}
		selection := &game.LoadSelection{Items: []uuid.UUID{}, Animals: []uuid.UUID{}}
		for _, raw := range fields[2:] {
			id, err := uuid.Parse(raw)
			if err != nil || id == uuid.Nil || (named && id.String() != raw) {
				a.systemSay(usage)
				return nil
			}
			selection.Items = append(selection.Items, id)
		}
		a.turnBusy = true
		return func() tea.Msg {
			intent := game.ActionIntent{Kind: srd521.BackpackStore, EntryID: bag.String(), Load: selection}
			if named {
				intent.ActorID = actor
			}
			preview, err := se.PreviewTransportAction(ctx, campaign, intent)
			// The native planner proves ownership of the entire selection
			// only on an available preview. Its unavailable details may
			// describe state before all selected rows were checked.
			if named && (err != nil || !matchesNamedBackpack(preview, intent)) {
				return loadPreparedMsg{notice: "The exact selection for that container is unavailable."}
			}
			return loadPreparedMsg{preview: preview, err: err}
		}
	}
	command, err := parseMountCommand(fields)
	if err != nil {
		a.systemSay(mountUsage)
		return nil
	}
	// A repair pays coins, so it is confirmed and cancelled as a coin action.
	repair := command.kind == srd521.ShipRepair
	if repair && a.coinRequest != nil {
		a.systemSay("Confirm/retry or cancel the pending coin action first.")
		return nil
	}
	if !repair && a.loadRequest != nil {
		a.systemSay("Confirm/retry or cancel the pending load first.")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		fail := func(notice string, err error) tea.Msg {
			if repair {
				return coinPreparedMsg{notice: notice, err: err}
			}
			return loadPreparedMsg{notice: notice, err: err}
		}
		state, err := se.TransportState(ctx, campaign)
		if err != nil {
			return fail("", err)
		}
		intent, err := command.resolve(state)
		if err != nil {
			return fail(err.Error(), nil)
		}
		if repair {
			preview, err := se.PreviewCoinAction(ctx, campaign, intent)
			return coinPreparedMsg{preview: preview, err: err}
		}
		preview, err := se.PreviewTransportAction(ctx, campaign, intent)
		return loadPreparedMsg{preview: preview, err: err}
	}
}

func matchesNamedBackpack(preview *game.ActionPreview, requested game.ActionIntent) bool {
	if preview == nil || !preview.Available || preview.ExpectedRevision == "" ||
		preview.Intent.Load == nil || len(preview.Intent.Load.Animals) != 0 ||
		!slices.Equal(preview.Intent.Load.Items, requested.Load.Items) || len(preview.Targets) != 0 {
		return false
	}
	requested.Load = preview.Intent.Load
	return preview.Intent == requested
}

func (a *App) loadPrepared(msg loadPreparedMsg) {
	if msg.notice != "" {
		a.systemSay(msg.notice)
		return
	}
	if msg.err != nil || msg.preview == nil {
		a.mountsFailed("prepare load", msg.err)
		return
	}
	preview := msg.preview
	if !preview.Available {
		a.systemSay(strings.TrimSpace(strings.Join(preview.Options, " ") + " Unavailable: " + preview.Reason))
		return
	}
	a.loadRequest = &engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent}
	a.systemSay("Preview only: " + strings.Join(preview.Options, " ") + " /confirm-load to commit; /cancel-load to dismiss.")
}

// describeMounts lists every animal, drawn vehicle, vessel and record by the
// number the commands use.
func describeMounts(state *srd521.SheetTransports) string {
	if state == nil {
		return "You have no declared animals, drawn vehicles or vessels."
	}
	number := map[string]string{}
	for i, animal := range state.Animals {
		number[animal.ID] = fmt.Sprintf("animal %d", i+1)
	}
	for i, vehicle := range state.Vehicles {
		number[vehicle.ID] = fmt.Sprintf("vehicle %d", i+1)
	}
	lines := []string{}
	carrier := func(label string, i int, c srd521.SheetCarrier, verb string) {
		line := fmt.Sprintf("%s %d. %s (%s)", label, i+1, c.Name, c.Row)
		if c.Capacity != "" {
			line += ", capacity " + c.Capacity
		}
		if c.Total != "" {
			line += fmt.Sprintf(": %s %s of %s", verb, c.Total, c.Limit)
		}
		if len(c.Animals) > 0 {
			team := []string{}
			for _, id := range c.Animals {
				team = append(team, number[id])
			}
			line += "; team " + strings.Join(team, ", ")
		}
		cargo := []string{}
		for _, entry := range c.Cargo {
			cargo = append(cargo, fmt.Sprintf("%d × %s", entry.Quantity, entry.Name))
		}
		if len(cargo) > 0 {
			line += "; " + strings.Join(cargo, ", ")
		}
		if c.HitchedTo != "" {
			line += "; hitched to " + number[c.HitchedTo]
		}
		if c.OutOfDate != "" {
			line += ". Out of date: " + c.OutOfDate + " Commit it again."
		}
		lines = append(lines, line)
	}
	for i, animal := range state.Animals {
		carrier("Animal", i, animal, "carries")
	}
	for i, vehicle := range state.Vehicles {
		carrier("Vehicle", i, vehicle, "pulls")
	}
	berths := map[string]string{"unknown": "berth unknown", "at-sea": "at sea", "berthed": "berthed", "berthed-abundant": "berthed, abundant supplies and labor"}
	for i, vessel := range state.Vessels {
		threshold := "no damage threshold"
		if vessel.DamageThreshold > 0 {
			threshold = fmt.Sprintf("damage threshold %d", vessel.DamageThreshold)
		}
		lines = append(lines, fmt.Sprintf("Vessel %d. %s (%s): %d/%d HP, %s, %s", i+1, vessel.Name, vessel.Row, vessel.HP, vessel.Maximum, threshold, berths[vessel.Berth]))
	}
	for i, item := range state.Gear {
		detail := item.Weight
		if item.Unavailable != "" {
			detail = item.Unavailable
		}
		if item.LoadedOn != "" {
			detail += ", on " + number[item.LoadedOn]
		}
		lines = append(lines, fmt.Sprintf("Gear %d. %d × %s: %s", i+1, item.Quantity, item.Name, detail))
	}
	return strings.Join(append(lines, mountUsage), "\n")
}
