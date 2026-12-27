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

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
)

type explorationEngine interface {
	PreviewDoor(context.Context, uuid.UUID, int) ([]srd521.SheetDoor, *game.ActionPreview, error)
	PreviewTravel(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
	PreviewRest(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
	PreviewMount(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
	PreviewDropProne(context.Context, uuid.UUID) (*game.ActionPreview, error)
	PreviewStep(context.Context, uuid.UUID) (*game.ActionPreview, error)
	PreviewCrawl(context.Context, uuid.UUID) (*game.ActionPreview, error)
	PreviewStand(context.Context, uuid.UUID) (*game.ActionPreview, error)
	ConfirmAction(context.Context, uuid.UUID, engine.PreparedAction) (*engine.TurnResult, error)
}

// Each exploration or posture control keeps its own pending request.
const (
	doorControl              = "door"
	travelControl            = "travel"
	swimControl              = "swim-hour"
	standControl             = "stand"
	restControl              = "rest"
	mountControl             = "mount"
	dropControl              = "drop-prone"
	burnControl              = "extinguish-burning"
	illusionControl          = "study-sound"
	imageStudyControl        = "study-image"
	imageTouchControl        = "touch-image"
	majorObserveControl      = "observe-major-image"
	majorStudyControl        = "study-major-image"
	majorTouchControl        = "touch-major-image"
	seemingObserveControl    = "observe-seeming"
	seemingStudyControl      = "study-seeming"
	seemingTouchControl      = "touch-seeming"
	seemingDismissControl    = "dismiss-seeming"
	disguiseObserveControl   = "observe-disguise-self"
	disguiseStudyControl     = "study-disguise-self"
	disguiseTouchControl     = "touch-disguise-self"
	silentObserveControl     = "observe-silent-image"
	silentStudyControl       = "study-silent-image"
	silentTouchControl       = "touch-silent-image"
	stepControl              = "step"
	jumpControl              = "jump"
	crawlControl             = "crawl"
	programmedObserveControl = "observe-programmed-illusion"
	programmedStudyControl   = "study-programmed-illusion"
	programmedTouchControl   = "touch-programmed-illusion"
	terrainObserveControl    = "observe-hallucinatory-terrain"
	terrainStudyControl      = "study-hallucinatory-terrain"
	terrainTouchControl      = "touch-hallucinatory-terrain"
	gazeObserveControl       = "perceive-gaze"
	gazeConnectControl       = "connect-gaze"
	gazeMaintainControl      = "maintain-gaze"
)

var explorationUsage = map[string]string{
	seemingStudyControl:   "Use /study-seeming OBSERVER_UUID RECIPIENT_UUID then /confirm-study-seeming or /cancel-study-seeming.",
	seemingTouchControl:   "Use /touch-seeming OBSERVER_UUID RECIPIENT_UUID then matching confirm/cancel.",
	seemingDismissControl: "Use /dismiss-seeming CAST_UUID then matching confirm/cancel.",
	seemingObserveControl: "Use /observe-seeming [owned observer UUID]; read-only.",
	majorStudyControl:     "Use /study-major-image [owned observer UUID], then /confirm-study-major-image or /cancel-study-major-image.",
	majorTouchControl:     "Use /touch-major-image [owned observer UUID], then /confirm-touch-major-image or /cancel-touch-major-image.",
	majorObserveControl:   "Use /observe-major-image [owned observer UUID]; read-only.",
	illusionControl:       "Use /study-sound [owned observer UUID], then /confirm-study-sound or /cancel-study-sound.",
	imageStudyControl:     "Use /study-image [owned observer UUID], then /confirm-study-image or /cancel-study-image.",
	imageTouchControl:     "Use /touch-image [owned observer UUID], then /confirm-touch-image or /cancel-touch-image.",
	swimControl:           "Use /swim-hour to preview the declared continuous swimming interval, then /confirm-swim-hour or /cancel-swim-hour.",
	burnControl:           "Use /extinguish-burning to preview rolling on the ground; /confirm-extinguish-burning or /cancel-extinguish-burning.",
	doorControl:           "Use /door to list the doors you know here, /door <number> to preview opening one; then /confirm-door or /cancel-door.",
	travelControl:         "Use /travel slow|normal|fast for ordinary segments up to one hour, or /travel scaled:slow|scaled:normal|scaled:fast for an enrolled exact minute/hour/day route, or /travel extended:slow|extended:normal|extended:fast for explicit Extended Travel, or /travel special:slow|special:normal|special:fast for a sustained special movement leg, or /travel mounted:slow|mounted:normal|mounted:fast for a whole-hour increased mounted route. Add the destination number to preview; then /confirm-travel or /cancel-travel.",
	restControl: "Use /rest short or /rest long, then any options with spaces between them; then /confirm-rest or /cancel-rest. " +
		"Short Rest: dice=N (Hit Dice to spend; dice-d6=N, dice-d8=N, dice-d10=N or dice-d12=N for those of another class), arcane-recovery=1,2 or natural-recovery=1,2 (levels of the spell slots to regain), restore=N (Sorcery Points), memorize=OLD>NEW. " +
		"Long Rest: prepare=SPELL,SPELL, cantrip=OLD>NEW, mastery=OLD>NEW (Spell Mastery), form=OLD>NEW, land=LAND, weapon-mastery=OLD>NEW, lineage-cantrip=CANTRIP, resumed=N, stopped-after=HOURS. " +
		"Either rest: hunter=OPTION, resilience=DAMAGE-TYPE, book=CANTRIP,CANTRIP,CANTRIP:RITUAL,RITUAL. " +
		"First choices: /rest hunter OPTION, /rest mastery WEAPON WEAPON (Ranger), /rest fighter-mastery WEAPON WEAPON WEAPON [WEAPON ...], /rest paladin-mastery or /rest rogue-mastery WEAPON WEAPON. " +
		"/rest mastery list, or the same with fighter-, paladin-, barbarian- or rogue-mastery, shows the weapons. Write _ for a space in a weapon's name.",
	mountControl:             "Use /mount ride, independent, dismount, move, dash, dodge or disengage, then /confirm-mount or /cancel-mount.",
	dropControl:              "Use /drop-prone, then /confirm-drop-prone or /cancel-drop-prone.",
	stepControl:              "Use /step, then /confirm-step or /cancel-step.",
	jumpControl:              "Use /jump FEET (1 through 30) for a Jump spell, Boots of Striding or your own legs, /jump long [FEET] for a Long Jump that costs as much movement as feet, or /jump dismiss to list active Jump casts and /jump dismiss NUMBER to preview dismissing one; then /confirm-jump or /cancel-jump.",
	crawlControl:             "Use /crawl, then /confirm-crawl or /cancel-crawl.",
	standControl:             "Use /stand to preview standing from Prone; then /confirm-stand or /cancel-stand.",
	silentObserveControl:     "Use /observe-silent-image [owned observer UUID]; read-only.",
	silentStudyControl:       "Use /study-silent-image [owned observer UUID], then /confirm-study-silent-image or /cancel-study-silent-image.",
	silentTouchControl:       "Use /touch-silent-image [owned observer UUID], then /confirm-touch-silent-image or /cancel-touch-silent-image.",
	disguiseObserveControl:   "Use /observe-disguise-self [owned observer UUID]; read-only.",
	disguiseStudyControl:     "Use /study-disguise-self UUID then matching confirm/cancel.",
	disguiseTouchControl:     "Use /touch-disguise-self UUID then matching confirm/cancel.",
	programmedObserveControl: "Use /observe-programmed-illusion OBSERVER_UUID; read-only.",
	programmedStudyControl:   "Use /study-programmed-illusion OBSERVER_UUID POINT_UUID then confirm/cancel.",
	programmedTouchControl:   "Use /touch-programmed-illusion OBSERVER_UUID POINT_UUID then confirm/cancel.",
	terrainObserveControl:    "Use /observe-hallucinatory-terrain [owned observer UUID].",
	terrainStudyControl:      "Use /study-hallucinatory-terrain [owned observer UUID], then matching confirm or cancel.",
	terrainTouchControl:      "Use /touch-hallucinatory-terrain [owned observer UUID], then matching confirm or cancel.",
	gazeObserveControl:       "Use /perceive-gaze [owned Warlock UUID].",
	gazeConnectControl:       "Use /connect-gaze, then /confirm-connect-gaze or /cancel-connect-gaze.",
	gazeMaintainControl:      "Use /maintain-gaze, then /confirm-maintain-gaze or /cancel-maintain-gaze.",
}

var explorationLabel = map[string]string{gazeObserveControl: "Read Gaze", terrainStudyControl: "Study terrain", terrainTouchControl: "Examine terrain", terrainObserveControl: "Observe terrain", programmedObserveControl: "Read current programmed performance", programmedStudyControl: "Study programmed image", programmedTouchControl: "Interact with programmed image", seemingStudyControl: "Study one appearance", seemingTouchControl: "Physically inspect one body", seemingDismissControl: "Dismiss Seeming", seemingObserveControl: "Read current bodily appearances", disguiseObserveControl: "Read appearance", disguiseStudyControl: "Study appearance", disguiseTouchControl: "Inspect apparent body", silentObserveControl: "Read visual depiction", silentStudyControl: "Study visual depiction", silentTouchControl: "Interact with visual depiction", majorStudyControl: "Study scene depiction", majorTouchControl: "Interact with scene depiction", majorObserveControl: "Read scene depiction", illusionControl: "Study audible sound", imageStudyControl: "Study visible object", imageTouchControl: "Interact with visible object", burnControl: "Extinguish Burning", swimControl: "Swimming hour", restControl: "Rest", mountControl: "Mounted action", doorControl: "Opening the door", travelControl: "Travel", dropControl: "Dropping Prone", stepControl: "Moving", jumpControl: "Jump", crawlControl: "Crawling", standControl: "Standing up"}

// masteryCommands are the words after /rest that name a Weapon Mastery choice.
var masteryCommands = map[string]string{
	"mastery": srd521.RangerMasteryChoice, "fighter-mastery": srd521.FighterMasteryChoice, "paladin-mastery": srd521.PaladinMasteryChoice,
	"barbarian-mastery": srd521.BarbarianMasteryChoice, "rogue-mastery": srd521.RogueMasteryChoice,
}

// restChoice reads what follows /rest: a rest with its options, a Hunter
// option, or the weapons to master. The engine checks what it names.
func restChoice(args []string) (string, bool) {
	if len(args) == 0 {
		return "", false
	}
	if args[0] == "hunter" {
		return srd521.HunterChoice + "+" + strings.Join(args[1:], ""), len(args) == 2
	}
	if kind := masteryCommands[args[0]]; kind != "" {
		list := len(args) == 2 && args[1] == "list"
		return kind + "+" + strings.Join(args[1:], ">"), list || len(args) >= 3 && len(args) <= 7
	}
	kind := "rest-" + args[0]
	if _, ok := srd521.RestEntry(kind, args[1:]); !ok {
		return "", false
	}
	return strings.Join(append([]string{kind}, args[1:]...), "+"), true
}

// explorationPreparedMsg answers one preview command. number is the 1-based
// door or destination chosen; zero lists the choices.
type explorationPreparedMsg struct {
	control string
	number  int
	doors   []srd521.SheetDoor
	preview *game.ActionPreview
	err     error
}

type explorationConfirmedMsg struct {
	control string
	result  *engine.TurnResult
	err     error
}

func (a *App) explorationRequest(control string) **engine.PreparedAction {
	switch control {
	case seemingStudyControl:
		return &a.records.gm.seemingStudyRequest
	case seemingTouchControl:
		return &a.records.gm.seemingTouchRequest
	case seemingDismissControl:
		return &a.records.gm.seemingDismissRequest
	case disguiseStudyControl, disguiseObserveControl, seemingObserveControl:
		return &a.records.gm.disguiseStudyRequest
	case disguiseTouchControl:
		return &a.records.gm.disguiseTouchRequest
	case silentStudyControl:
		return &a.records.gm.silentStudyRequest
	case silentTouchControl:
		return &a.records.gm.silentTouchRequest
	case silentObserveControl:
		return &a.records.gm.silentStudyRequest
	case terrainStudyControl, terrainObserveControl:
		return &a.records.gm.terrainStudyRequest
	case terrainTouchControl:
		return &a.records.gm.terrainTouchRequest
	case gazeObserveControl, gazeConnectControl, gazeMaintainControl:
		return &a.records.gm.gazeRequest
	case majorStudyControl:
		return &a.records.gm.majorStudyRequest
	case majorTouchControl:
		return &a.records.gm.majorTouchRequest
	case majorObserveControl:
		return &a.records.gm.imageStudyRequest
	case programmedObserveControl, programmedStudyControl:
		return &a.records.gm.programmedStudyRequest
	case programmedTouchControl:
		return &a.records.gm.programmedTouchRequest
	case imageStudyControl:
		return &a.records.gm.imageStudyRequest
	case imageTouchControl:
		return &a.records.gm.imageTouchRequest
	case illusionControl:
		return &a.records.gm.illusionRequest
	case doorControl:
		return &a.doorRequest
	case travelControl, restControl, swimControl:
		return &a.travelRequest
	case mountControl:
		return &a.mountRequest
	case burnControl, dropControl:
		return &a.dropRequest
	case stepControl, crawlControl, jumpControl:
		return &a.crawlRequest
	}
	return &a.standRequest
}

// updateExploration handles the door, travel and stand commands and their
// results. It reports whether the message belonged to them.
func (a *App) updateExploration(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, handled := a.updateRulings(msg); handled {
		return cmd, true
	}
	switch msg := msg.(type) {
	case explorationPreparedMsg:
		a.turnBusy = false
		a.logActionError(msg.control+" preview failed", msg.err)
		a.explorationPrepared(msg)
		return nil, true
	case explorationConfirmedMsg:
		a.turnBusy = false
		a.logActionError(msg.control+" confirmation failed", msg.err)
		pending := a.explorationRequest(msg.control)
		text := "Delivery uncertain; /confirm-" + msg.control + " retries the same action ID."
		if errors.Is(msg.err, engine.ErrActionRefresh) {
			*pending = nil
			text = "Action changed; prepare it again with /" + msg.control + "."
		}
		if msg.err == nil && msg.result != nil {
			*pending = nil
			text = msg.result.Narrative
		}
		a.systemSay(text)
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(msg.Input)
		if len(fields) == 0 {
			return nil, false
		}
		for _, control := range []string{gazeObserveControl, gazeConnectControl, gazeMaintainControl, doorControl, travelControl, standControl, dropControl, crawlControl, stepControl, jumpControl, mountControl, restControl, swimControl, burnControl, illusionControl, imageStudyControl, imageTouchControl, terrainObserveControl, terrainStudyControl, terrainTouchControl, majorObserveControl, majorStudyControl, majorTouchControl, silentObserveControl, silentStudyControl, silentTouchControl, disguiseObserveControl, disguiseStudyControl, disguiseTouchControl, seemingObserveControl, seemingStudyControl, seemingTouchControl, seemingDismissControl, programmedObserveControl, programmedStudyControl, programmedTouchControl} {
			if slices.Contains([]string{"/" + control, "/confirm-" + control, "/cancel-" + control}, fields[0]) {
				return a.submitExploration(control, fields[0], fields[1:]), true
			}
		}
	}
	return nil, false
}

// submitExploration accepts no door state, distance or terrain: the only
// arguments name a pace and a number from the server's list.
func (a *App) submitExploration(control, command string, args []string) tea.Cmd {
	if a.turnBusy {
		return nil
	}
	se, ok := a.engine.(explorationEngine)
	if !ok {
		return nil
	}
	ctx, campaign, usage := a.ctx, dbutil.FromPgtype(a.campaign.ID), explorationUsage[control]
	if (control == gazeObserveControl || control == terrainObserveControl || control == majorObserveControl || control == silentObserveControl || control == disguiseObserveControl || control == seemingObserveControl) && command != "/"+control {
		a.systemSay(usage)
		return nil
	}
	if control == programmedObserveControl && command != "/"+control {
		a.systemSay(usage)
		return nil
	}
	pending := a.explorationRequest(control)
	if *pending != nil && (control == burnControl || control == dropControl) && ((*pending).Intent.Kind == combat.EncounterExtinguish) != (control == burnControl) {
		a.systemSay("Confirm or cancel the pending Prone or extinguishing action first.")
		return nil
	}
	if *pending != nil && (control == stepControl || control == crawlControl || control == jumpControl) {
		intent := (*pending).Intent
		jump := intent.Kind == combat.EncounterJump || intent.Kind == game.DismissJump
		if jump != (control == jumpControl) || (intent.EntryID == "crawl") != (control == crawlControl) {
			a.systemSay("Confirm or cancel the pending movement choice first.")
			return nil
		}
	}
	// Rest and travel both advance the campaign clock. Resolve the first
	// pending journey or rest before starting or confirming the other.
	if *pending != nil && (control == travelControl || control == restControl || control == swimControl) {
		kind := (*pending).Intent.Kind
		rest := kind == srd521.LongRest || kind == srd521.ShortRest || kind == srd521.HunterChoice || srd521.IsWeaponMasteryChoice(kind)
		if rest != (control == restControl) || (kind == srd521.DeepWaterSwimHour) != (control == swimControl) {
			if kind == srd521.DeepWaterSwimHour {
				a.systemSay("Confirm or cancel the pending swimming hour first.")
			} else {
				a.systemSay("Confirm or cancel the pending rest or travel first.")
			}
			return nil
		}
	}
	switch command {
	case "/cancel-" + control:
		if len(args) != 0 {
			a.systemSay(usage)
			return nil
		}
		*pending = nil
		a.systemSay(explorationLabel[control] + " confirmation dismissed; nothing changed.")
		return nil
	case "/confirm-" + control:
		if len(args) != 0 || *pending == nil {
			a.systemSay(usage)
			return nil
		}
		request := **pending
		a.turnBusy = true
		return func() tea.Msg {
			result, err := se.ConfirmAction(ctx, campaign, request)
			return explorationConfirmedMsg{control, result, err}
		}
	}

	prepared := explorationPreparedMsg{control: control}
	pace, numbers := "", args
	if control == travelControl {
		if len(args) == 0 {
			a.systemSay(usage)
			return nil
		}
		pace, numbers = strings.ToLower(args[0]), args[1:]
		if !slices.Contains(srd521.TravelPaces, travelPaceEntry(pace)) {
			a.systemSay(usage)
			return nil
		}
	}
	choice := ""
	if control == restControl {
		var ok bool
		if choice, ok = restChoice(args); !ok {
			a.systemSay(usage)
			return nil
		}
		numbers = nil
	}
	if control == mountControl {
		if len(args) != 1 || game.MountChoice(args[0]) == "" {
			a.systemSay(usage)
			return nil
		}
		choice, numbers = args[0], nil
	}
	var observer uuid.UUID
	if control == gazeObserveControl || control == gazeConnectControl || control == gazeMaintainControl || control == illusionControl || control == imageStudyControl || control == imageTouchControl || control == terrainObserveControl || control == majorObserveControl || control == terrainStudyControl || control == terrainTouchControl || control == majorStudyControl || control == majorTouchControl || control == silentObserveControl || control == disguiseObserveControl || control == seemingObserveControl || control == disguiseStudyControl || control == disguiseTouchControl || control == silentStudyControl || control == silentTouchControl {
		if len(args) > 1 {
			a.systemSay(usage)
			return nil
		}
		if len(args) == 1 {
			var err error
			observer, err = uuid.Parse(args[0])
			if err != nil || observer == uuid.Nil {
				a.systemSay(usage)
				return nil
			}
		}
		numbers = nil
	}
	if control == programmedObserveControl || control == programmedStudyControl || control == programmedTouchControl {
		expected := 2
		if control == programmedObserveControl {
			expected = 1
		}
		if len(args) != expected {
			a.systemSay(usage)
			return nil
		}
		var err error
		observer, err = uuid.Parse(args[0])
		if err != nil || observer == uuid.Nil {
			a.systemSay(usage)
			return nil
		}
		if expected == 2 {
			point, e := uuid.Parse(args[1])
			if e != nil || point == uuid.Nil {
				a.systemSay(usage)
				return nil
			}
			choice = point.String()
		}
		numbers = nil
	}
	if control == seemingStudyControl || control == seemingTouchControl {
		if len(args) != 2 {
			a.systemSay(usage)
			return nil
		}
		var err error
		observer, err = uuid.Parse(args[0])
		target, e := uuid.Parse(args[1])
		if err != nil || e != nil || observer == uuid.Nil || target == uuid.Nil {
			a.systemSay(usage)
			return nil
		}
		choice = target.String()
		numbers = nil
	} else if control == seemingDismissControl {
		if len(args) != 1 {
			a.systemSay(usage)
			return nil
		}
		cast, err := uuid.Parse(args[0])
		if err != nil || cast == uuid.Nil {
			a.systemSay(usage)
			return nil
		}
		choice = cast.String()
		numbers = nil
	}
	jumpEntry := ""
	jumpDismiss := false
	if control == jumpControl {
		if len(args) > 0 && args[0] == "dismiss" {
			jumpDismiss, numbers = true, args[1:]
		} else if jumpEntry = jumpChoice(args); jumpEntry == "" {
			a.systemSay(usage)
			return nil
		} else {
			numbers = nil
		}
	}
	posture := control == gazeObserveControl || control == gazeConnectControl || control == gazeMaintainControl || control == terrainObserveControl || control == terrainStudyControl || control == terrainTouchControl || control == programmedObserveControl || control == programmedStudyControl || control == programmedTouchControl || control == seemingStudyControl || control == seemingTouchControl || control == seemingDismissControl || control == majorObserveControl || control == silentObserveControl || control == disguiseObserveControl || control == seemingObserveControl || control == silentStudyControl || control == silentTouchControl || control == disguiseStudyControl || control == disguiseTouchControl || control == majorStudyControl || control == majorTouchControl || control == illusionControl || control == imageStudyControl || control == imageTouchControl || control == burnControl || control == swimControl || control == restControl || control == mountControl || control == standControl || control == dropControl || control == crawlControl || control == stepControl || (control == jumpControl && !jumpDismiss)
	if len(numbers) > 1 || (posture && len(numbers) != 0) {
		a.systemSay(usage)
		return nil
	}
	if len(numbers) == 1 {
		number, err := strconv.Atoi(numbers[0])
		if err != nil || number < 1 {
			a.systemSay(usage)
			return nil
		}
		prepared.number = number
	}
	// Listing is read-only, so it stays open while a request is pending.
	if *pending != nil && (posture || prepared.number > 0) {
		a.systemSay("Confirm/retry or cancel the pending " + control + " action first.")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		switch control {
		case doorControl:
			prepared.doors, prepared.preview, prepared.err = se.PreviewDoor(ctx, campaign, prepared.number)
		case travelControl:
			prepared.preview, prepared.err = se.PreviewTravel(ctx, campaign, pace)
		case swimControl:
			if service, ok := a.engine.(interface {
				PreviewSwimHour(context.Context, uuid.UUID) (*game.ActionPreview, error)
			}); ok {
				prepared.preview, prepared.err = service.PreviewSwimHour(ctx, campaign)
			} else {
				prepared.err = errors.New("swimming hour unavailable")
			}
		case restControl:
			prepared.preview, prepared.err = se.PreviewRest(ctx, campaign, choice)
		case mountControl:
			prepared.preview, prepared.err = se.PreviewMount(ctx, campaign, choice)
		case seemingStudyControl, seemingTouchControl, seemingDismissControl:
			if svc, ok := a.engine.(interface {
				PreviewMajorObservation(context.Context, uuid.UUID, uuid.UUID, string) (*game.ActionPreview, error)
			}); ok {
				prepared.preview, prepared.err = svc.PreviewMajorObservation(ctx, campaign, observer, control+":"+choice)
			} else {
				prepared.err = errors.New("Seeming action unavailable")
			}
		case seemingObserveControl:
			if svc, ok := a.engine.(interface {
				PreviewMajorObservation(context.Context, uuid.UUID, uuid.UUID, string) (*game.ActionPreview, error)
			}); ok {
				prepared.preview, prepared.err = svc.PreviewMajorObservation(ctx, campaign, observer, srd521.SeemingObserve)
			} else {
				prepared.err = errors.New("Current appearances unavailable")
			}
		case disguiseObserveControl, disguiseStudyControl, disguiseTouchControl:
			if svc, ok := a.engine.(interface {
				PreviewMajorObservation(context.Context, uuid.UUID, uuid.UUID, string) (*game.ActionPreview, error)
			}); ok {
				mode := srd521.DisguiseObserve
				if control == disguiseStudyControl {
					mode = srd521.DisguiseStudy
				}
				if control == disguiseTouchControl {
					mode = srd521.DisguiseTouch
				}
				prepared.preview, prepared.err = svc.PreviewMajorObservation(ctx, campaign, observer, mode)
			} else {
				prepared.err = errors.New("Appearance unavailable")
			}
		case terrainObserveControl, terrainStudyControl, terrainTouchControl:
			if svc, ok := a.engine.(interface {
				PreviewMajorObservation(context.Context, uuid.UUID, uuid.UUID, string) (*game.ActionPreview, error)
			}); ok {
				mode := srd521.TerrainObserve
				if control == terrainStudyControl {
					mode = srd521.TerrainStudy
				}
				if control == terrainTouchControl {
					mode = srd521.TerrainTouch
				}
				prepared.preview, prepared.err = svc.PreviewMajorObservation(ctx, campaign, observer, mode)
			} else {
				prepared.err = errors.New("Terrain observation unavailable")
			}
		case gazeObserveControl, gazeConnectControl, gazeMaintainControl:
			if svc, ok := a.engine.(interface {
				PreviewGaze(context.Context, uuid.UUID, uuid.UUID, string) (*game.ActionPreview, error)
			}); ok {
				mode := game.GazePerceive
				if control == gazeConnectControl {
					mode = game.GazeConnect
				}
				if control == gazeMaintainControl {
					mode = game.GazeMaintain
				}
				prepared.preview, prepared.err = svc.PreviewGaze(ctx, campaign, observer, mode)
			} else {
				prepared.err = errors.New("Gaze unavailable")
			}
		case silentObserveControl, silentStudyControl, silentTouchControl:
			if svc, ok := a.engine.(interface {
				PreviewMajorObservation(context.Context, uuid.UUID, uuid.UUID, string) (*game.ActionPreview, error)
			}); ok {
				mode := srd521.SilentImageObserve
				if control == silentStudyControl {
					mode = srd521.SilentImageStudy
				}
				if control == silentTouchControl {
					mode = srd521.SilentImageTouch
				}
				prepared.preview, prepared.err = svc.PreviewMajorObservation(ctx, campaign, observer, mode)
			} else {
				prepared.err = errors.New("Silent depiction unavailable")
			}
		case majorStudyControl, majorTouchControl:
			if svc, ok := a.engine.(interface {
				PreviewMajorObservation(context.Context, uuid.UUID, uuid.UUID, string) (*game.ActionPreview, error)
			}); ok {
				mode := srd521.MajorImageStudy
				if control == majorTouchControl {
					mode = srd521.MajorImageTouch
				}
				prepared.preview, prepared.err = svc.PreviewMajorObservation(ctx, campaign, observer, mode)
			} else {
				prepared.err = errors.New("depiction observation unavailable")
			}
		case majorObserveControl:
			if svc, ok := a.engine.(interface {
				PreviewMajorImageObservation(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
			}); ok {
				prepared.preview, prepared.err = svc.PreviewMajorImageObservation(ctx, campaign, observer)
			} else {
				prepared.err = errors.New("scene depiction unavailable")
			}
		case programmedObserveControl, programmedStudyControl, programmedTouchControl:
			if svc, ok := a.engine.(interface {
				PreviewProgrammedDiscovery(context.Context, uuid.UUID, uuid.UUID, string) (*game.ActionPreview, error)
			}); ok {
				mode := control
				if control != programmedObserveControl {
					mode += ":" + choice
				}
				prepared.preview, prepared.err = svc.PreviewProgrammedDiscovery(ctx, campaign, observer, mode)
			} else {
				prepared.err = errors.New("Programmed performance unavailable")
			}
		case imageStudyControl, imageTouchControl:
			if svc, ok := a.engine.(interface {
				PreviewMinorIllusionObject(context.Context, uuid.UUID, uuid.UUID, string) (*game.ActionPreview, error)
			}); ok {
				mode := srd521.MinorIllusionImageStudy
				if control == imageTouchControl {
					mode = srd521.MinorIllusionTouch
				}
				prepared.preview, prepared.err = svc.PreviewMinorIllusionObject(ctx, campaign, observer, mode)
			} else {
				prepared.err = errors.New("image observation unavailable")
			}
		case illusionControl:
			if svc, ok := a.engine.(interface {
				PreviewMinorIllusionStudy(context.Context, uuid.UUID, uuid.UUID) (*game.ActionPreview, error)
			}); ok {
				prepared.preview, prepared.err = svc.PreviewMinorIllusionStudy(ctx, campaign, observer)
			} else {
				prepared.err = errors.New("sound Study unavailable")
			}
		case burnControl:
			if svc, ok := a.engine.(interface {
				PreviewExtinguish(context.Context, uuid.UUID) (*game.ActionPreview, error)
			}); ok {
				prepared.preview, prepared.err = svc.PreviewExtinguish(ctx, campaign)
			} else {
				prepared.err = errors.New("extinguishing unavailable")
			}
		case dropControl:
			prepared.preview, prepared.err = se.PreviewDropProne(ctx, campaign)
		case stepControl:
			prepared.preview, prepared.err = se.PreviewStep(ctx, campaign)
		case jumpControl:
			if jumpDismiss {
				if service, ok := a.engine.(interface {
					PreviewJumpDismissal(context.Context, uuid.UUID) (*game.ActionPreview, error)
				}); ok {
					prepared.preview, prepared.err = service.PreviewJumpDismissal(ctx, campaign)
				} else {
					prepared.err = errors.New("jump dismissal unavailable")
				}
			} else if service, ok := a.engine.(interface {
				PreviewJump(context.Context, uuid.UUID, string) (*game.ActionPreview, error)
			}); ok {
				prepared.preview, prepared.err = service.PreviewJump(ctx, campaign, jumpEntry)
			} else {
				prepared.err = errors.New("jump unavailable")
			}
		case crawlControl:
			prepared.preview, prepared.err = se.PreviewCrawl(ctx, campaign)
		default:
			prepared.preview, prepared.err = se.PreviewStand(ctx, campaign)
		}
		return prepared
	}
}

func (a *App) explorationPrepared(msg explorationPreparedMsg) {
	usage := explorationUsage[msg.control]
	label := explorationLabel[msg.control]
	if msg.err == nil && msg.control == doorControl && msg.preview == nil {
		a.systemSay(doorList(msg.doors, msg.number) + " " + usage)
		return
	}
	if msg.err != nil || msg.preview == nil {
		a.systemSay(label + " is unavailable for this campaign's character.")
		return
	}
	preview := msg.preview
	if msg.control == gazeObserveControl || msg.control == terrainObserveControl || msg.control == majorObserveControl || msg.control == silentObserveControl || msg.control == disguiseObserveControl || msg.control == seemingObserveControl {
		a.systemSay(strings.Join(preview.Options, " ") + " " + preview.Reason)
		return
	}
	if msg.control == programmedObserveControl {
		a.systemSay(strings.Join(preview.Options, " ") + " " + preview.Reason)
		return
	}
	var target uuid.UUID
	destination := ""
	if msg.control == travelControl || (msg.control == jumpControl && preview.Intent.Kind == game.DismissJump) {
		if msg.number == 0 {
			a.systemSay(destinationList(preview) + usage)
			return
		}
		if msg.number > len(preview.Targets) {
			if msg.control == jumpControl {
				a.systemSay("That Jump cast number is not offered; list the casts again with /jump dismiss.")
			} else {
				a.systemSay("That destination number is not offered; list the destinations again with /travel <pace>.")
			}
			return
		}
		chosen := preview.Targets[msg.number-1]
		if chosen.UnavailableReason != "" {
			a.systemSay(chosen.Label + ". Unavailable: " + chosen.UnavailableReason)
			return
		}
		target = chosen.ID
		if msg.control == travelControl {
			destination = " Destination: " + chosen.Label + "."
		} else {
			destination = " " + chosen.Label + "."
		}
	}
	if !preview.Available && msg.control == restControl && srd521.IsWeaponMasteryChoice(preview.Intent.Kind) && preview.Intent.EntryID == "list" && len(preview.Options) > 0 {
		a.systemSay(strings.Join(preview.Options, " ") + " " + usage)
		return
	}
	if !preview.Available && (msg.control == gazeObserveControl || msg.control == gazeConnectControl || msg.control == gazeMaintainControl || msg.control == terrainObserveControl || msg.control == terrainStudyControl || msg.control == terrainTouchControl || msg.control == programmedStudyControl || msg.control == programmedTouchControl || msg.control == illusionControl || msg.control == imageStudyControl || msg.control == imageTouchControl || (msg.control == majorObserveControl || msg.control == majorStudyControl || msg.control == majorTouchControl || msg.control == silentStudyControl || msg.control == silentTouchControl || msg.control == disguiseStudyControl || msg.control == disguiseTouchControl || msg.control == seemingStudyControl || msg.control == seemingTouchControl)) && len(preview.Options) > 0 {
		a.systemSay(strings.Join(preview.Options, " ") + " " + preview.Reason)
		return
	}
	if !preview.Available {
		a.systemSay(preview.Reason + " " + usage)
		return
	}
	*a.explorationRequest(msg.control) = &engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: preview.ExpectedRevision, Intent: preview.Intent, TargetID: target}
	a.systemSay("Preview only: " + strings.Join(preview.Options, " ") + destination + " /confirm-" + msg.control + " to commit; /cancel-" + msg.control + " to dismiss.")
}

func doorList(doors []srd521.SheetDoor, number int) string {
	if len(doors) == 0 {
		return "You know no door here."
	}
	lines := []string{"Doors you know here:"}
	if number > len(doors) {
		lines = []string{"That door number is not offered. Doors you know here:"}
	}
	for i, door := range doors {
		state := ""
		if door.State != "" {
			state = " (" + door.State + ")"
		}
		lines = append(lines, fmt.Sprintf("%d. %s%s", i+1, door.Name, state))
	}
	return strings.Join(lines, "\n") + "\n"
}

func destinationList(preview *game.ActionPreview) string {
	lines := []string{}
	if !preview.Available {
		lines = append(lines, preview.Reason)
	}
	for i, target := range preview.Targets {
		line := fmt.Sprintf("%d. %s", i+1, target.Label)
		if target.UnavailableReason != "" {
			line += ". Unavailable: " + target.UnavailableReason
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func travelPaceEntry(entry string) string {
	for _, prefix := range []string{"scaled:", "extended:", "special:", "mounted:"} {
		if strings.HasPrefix(entry, prefix) {
			return strings.TrimPrefix(entry, prefix)
		}
	}
	return entry
}

// jumpChoice is the jump that /jump names: FEET, long, or long FEET. It is empty for
// anything else.
func jumpChoice(args []string) string {
	long := len(args) > 0 && args[0] == game.LongJumpEntry
	if long {
		if args = args[1:]; len(args) == 0 {
			return game.LongJumpEntry
		}
	}
	if len(args) != 1 {
		return ""
	}
	feet, err := strconv.Atoi(args[0])
	switch {
	case err != nil || feet < 1:
		return ""
	case long:
		return fmt.Sprintf("%s-%d", game.LongJumpEntry, feet)
	case feet > srd521.JumpMaxFeet:
		return ""
	}
	return strconv.Itoa(feet)
}
