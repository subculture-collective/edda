package tui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/narrative"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

type gmEngine interface {
	RulingScene(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (*game.RulingScene, error)
	DeclareDoor(context.Context, uuid.UUID, uuid.UUID, game.DoorDeclaration) (uuid.UUID, error)
	DeclareFall(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.DeclaredFall) (*game.DeclaredFall, error)
	DeclareRoute(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, []byte) (*engine.RouteRuling, error)
}

type gmControls struct {
	owner                uuid.UUID
	scene                *game.RulingScene
	circle               *game.CircleAuthoringView
	medicine             *gmMedicineViewMsg
	medicinePendingActor uuid.UUID
	foes                 *game.BanditAdmissionScene
	magicOfferWithdrawal *magicOfferWithdrawal
	magicOfferCreation   *magicOfferCreation
	inkMaterial          *inkMaterialDraft
	bookStudyChoices     *engine.BookStudyReview
	bookStudyPending     *bookStudyDraft
	// asked is the scene question behind the last preview, and form the one shown.
	asked                  game.SceneSubject
	form                   *game.SceneForm
	pending                tea.Cmd
	druidic                *engine.DruidicRequest
	age                    *engine.BodyAgeRequest
	beastSpeech            *engine.BeastSpeechRequest
	illusionRequest        *engine.PreparedAction
	imageStudyRequest      *engine.PreparedAction
	imageTouchRequest      *engine.PreparedAction
	majorStudyRequest      *engine.PreparedAction
	majorTouchRequest      *engine.PreparedAction
	silentStudyRequest     *engine.PreparedAction
	silentTouchRequest     *engine.PreparedAction
	disguiseStudyRequest   *engine.PreparedAction
	disguiseTouchRequest   *engine.PreparedAction
	seemingStudyRequest    *engine.PreparedAction
	seemingTouchRequest    *engine.PreparedAction
	seemingDismissRequest  *engine.PreparedAction
	programmedStudyRequest *engine.PreparedAction
	programmedTouchRequest *engine.PreparedAction
	terrainStudyRequest    *engine.PreparedAction
	terrainTouchRequest    *engine.PreparedAction
	gazeRequest            *engine.PreparedAction
}
type gmSceneMsg struct {
	scene *game.RulingScene
	err   error
}
type gmSavedMsg struct{ err error }
type gmFoodSavedMsg struct {
	receipt *game.NutritionReceipt
	err     error
}
type gmMountSavedMsg struct {
	receipt *game.MountReceipt
	err     error
	retry   tea.Cmd
}
type gmHearingsMsg struct {
	contacts []game.HearingContact
	err      error
}
type hearingProjection interface {
	PreviewHearingContacts(context.Context, uuid.UUID) ([]game.HearingContact, error)
}
type gmWeatherSavedMsg struct {
	receipt *engine.WeatherRulingReceipt
	err     error
}
type gmAirSavedMsg struct {
	receipt *srd521.SuffocationReceipt
	err     error
}

func (a *App) enableRulings(user uuid.UUID) {
	if user != uuid.Nil && user == dbutil.FromPgtype(a.campaign.CreatedBy) && a.campaign.RulesVersion == "srd-5.2.1" && a.campaign.Status == "active" {
		a.records.gm.owner = user
		a.systemSay("Campaign owner: /gm lists known exits and ruling commands.")
	}
}

const gmHelp = sceneFormHelp + " · " + "/gm teleport FEET [FOE-FEET] (a free space the character sees, for Cloud's Jaunt or Misty Step; with several foes use /gm scene teleport) · /gm large-room yes|no (room for Large Form) · " + bookStudyHelp + " · " + inkMaterialHelp + " · " + magicPolicyStatusHelp + " · " + magicOfferHelp + " · " + magicOfferWithdrawHelp + " · " + magicOfferCreateHelp + " · " + medicineRulingHelp + " · " + foeRulingHelp + " · " + circleHelp + " · " + "/gm route NUMBER FEET TERRAIN road|no-road [navigation|search-known-trail|track-known-trail DC] · /gm door open|closed FEET NAME (known, unlocked) · /gm fall FEET solid|water · /gm fly-height FEET solid|water · /gm backpack-volume ITEM-ID MILLIFTCUBED · /gm movement walk|climb|swim|acrobatic-wall|acrobatic-liquid not-required|required-unresolved|required-passed · /gm route-scale NUMBER FEET TERRAIN road|no-road minute|hour|day [perception|survival|stealth DC] · /gm route-special NUMBER FEET TERRAIN road|no-road HOURS · /gm party NUMBER [NUMBER...] (explicit walking roster) · /gm script-read ITEM-ID FEET readable|unreadable clear|blocked known-effect|unknown-effect · /gm sunburst-overlap FEET · /gm hearing (private current listener contacts) · /gm illusion JSON (sound or image declaration; then /confirm-gm) · /gm terrain-discovery JSON (observer and exact linked cast; then /confirm-gm) · /gm major-image JSON (sensory depiction; then /confirm-gm) · /gm major-image-move JSON (current live move; then /confirm-gm) · /gm silent-image or /gm silent-image-move JSON (visual-only source; then /confirm-gm) · /gm swim-hour DEPTH not-required|required-unresolved|required-passed air · /gm altitude FEET native|not-native · /gm route-altitude NUMBER FEET TERRAIN road|no-road ELEVATION · /gm food 0 | /gm food 1|2|3 NUMBER discard | /gm food 4 NUMBER · /gm burning NUMBER caught ground|no-ground · /gm burning-ground · /gm air airless-nonwater|choking|breathing · /gm flame NUMBER open|protected · /gm weather clear|heavy-rain|heavy-snow whole-scene · /gm ground stone|other whole-scene · /gm ice enter|stay|leave|outside step|approach|retreat · /gm oil-square FEET current|step [creature IDs] · /gm between NUMBER FOE-NUMBER[,FOE-NUMBER...] [SIZE] | /gm between none (which creature stands between a Halfling and its foes) · /gm flaming-sphere FEET [contact=NUMBER] [light=NUMBER:FEET] · /gm tinderbox-fire NUMBER exposed|prepared-unexposed · /gm bullseye NUMBER [target NUMBER ...] · /gm gaze JSON (current recipient facts; then /confirm-gm) · /gm pack-place FEET wolves|serpents|birds visible-clear-unoccupied · /gm pack-range FEET · /gm pack-move TRAVEL DISTANCE visible-clear-unoccupied [NUMBER...] · /gm dispel-image SOURCE-ACTOR-ID CAST-ID FEET clear"

func (a *App) updateRulings(msg tea.Msg) (tea.Cmd, bool) {
	if cmd, handled := a.updateDruidic(msg); handled {
		return cmd, true
	}
	if cmd, handled := a.updateBodyAge(msg); handled {
		return cmd, true
	}
	if cmd, handled := a.updateBeastSpeech(msg); handled {
		return cmd, true
	}
	g := &a.records.gm
	switch m := msg.(type) {
	case gmBookStudyListedMsg:
		a.showBookStudyList(m)
		return nil, true
	case gmBookStudyReviewedMsg:
		a.showBookStudyReview(m)
		return nil, true
	case gmBookStudySavedMsg:
		a.showBookStudySaved(m)
		return nil, true
	case gmMagicPolicyStatusMsg:
		a.showMagicPolicyStatus(m)
		return nil, true
	case gmInkMaterialMsg:
		a.showInkMaterial(m)
		return nil, true
	case gmInkMaterialSavedMsg:
		a.showInkMaterialSaved(m)
		return nil, true
	case gmMagicOfferCreateReviewMsg:
		a.showMagicOfferCreateReview(m)
		return nil, true
	case gmMagicOfferCreatedMsg:
		a.showMagicOfferCreated(m)
		return nil, true
	case gmMagicOfferReviewMsg:
		a.showMagicOfferReview(m)
		return nil, true
	case gmMagicOfferWithdrawnMsg:
		a.showMagicOfferWithdrawal(m)
		return nil, true
	case gmMagicOfferMsg:
		a.showMagicOffer(m)
		return nil, true
	case gmMedicineSavedMsg:
		a.turnBusy = false
		if m.err != nil {
			a.systemSay("Medicine ruling not confirmed. Refresh /gm before trying again.")
		} else {
			a.systemSay("Medicine authorization recorded for the confirmed Priest Acolyte (printed Medicine +4). Use /ally-aid medicine to prepare aid.")
		}
		return nil, true
	case gmMedicineViewMsg:
		a.gmMedicineViewed(m)
		return nil, true
	case gmFoesMsg:
		a.gmFoesListed(m)
		return nil, true
	case gmFoeNameMsg:
		a.gmFoeNamed(a.ctx, m)
		return nil, true
	case gmFoeSavedMsg:
		a.turnBusy = false
		if m.err != nil {
			a.systemSay("Foe ruling not confirmed. Check /gm foes before trying again.")
		} else {
			a.systemSay("Foe ruling recorded. Use /gm foes to see the current list.")
		}
		return nil, true
	case gmCircleViewMsg:
		a.gmCircleViewed(m)
		return nil, true
	case gmSceneMsg:
		g.medicine = nil
		g.circle = nil
		a.turnBusy = false
		g.scene = m.scene
		if m.err != nil || g.scene == nil {
			a.systemSay("GM scene unavailable.")
			return nil, true
		}
		text := "GM scene for " + g.scene.Name + ". "
		for i, x := range g.scene.Exits {
			text += fmt.Sprintf("%d. %s. ", i+1, x.Name)
		}
		for i, x := range g.scene.PartyChoices {
			text += fmt.Sprintf("Traveller %d. %s. ", i+1, x.Name)
		}
		if food := g.scene.Nutrition; food != nil {
			text += fmt.Sprintf("Daily food: campaign day %d; %d whole days without food. ", food.Day, food.ZeroStreak)
			if food.GoodberryCovered {
				text += "Actual Goodberry covers this full day. /gm food berry or /gm water berry PINTS ... if water tracked. "
			}
			if food.GoodberryPartial {
				text += "Partial Goodberry nourishment is not a ration fraction. "
			}
			if food.WaterTracked {
				text += "Daily water also must be settled at midnight. "
			}
			for i, skin := range food.Waterskins {
				text += fmt.Sprintf("Waterskin %d: %s. ", i+1, skin.Name)
			}
			if food.Waterskins != nil || food.WaterTracked {
				text += "/gm water FOOD PINTS [SKIN SOURCE AVAILABLE FILLS empty], where FOOD is skip, 0, or QUARTERS:RATION (partial disposal explicit as QUARTERS:RATION:discard); FILLS are comma-separated actual pints. "
			}
			if food.LastReason != "" {
				if food.WaterTracked {
					text += "Last private intake receipt: " + food.LastReason + " "
				} else {
					text += "Last private food receipt: " + food.LastReason + " "
				}
			}
			for i, r := range food.Rations {
				text += fmt.Sprintf("Ration %d: %s (%d day packages). ", i+1, r.Name, r.Quantity)
			}
		}
		if m := g.scene.TravelMount; m != nil {
			for i, x := range m.Animals {
				text += fmt.Sprintf("Mount animal %d: %s. ", i+1, x.Name)
			}
			for i, x := range m.Horses {
				text += fmt.Sprintf("Living horse %d: %s. ", i+1, x.Name)
			}
			if m.Binding == nil {
				text += "/gm mount-bind ANIMAL-NUM HORSE-NUM same-mount. "
			} else if m.CanRest {
				text += "/gm mount-rest uninterrupted. "
			}
			if m.RestVerified {
				text += "Actual mount Short Rest recorded. "
			}
			text += "Use /travel mounted:normal (or slow/fast) only with an unused actual rest for every enrolled mount. "
		}
		if d := g.scene.TravelRecord; d != nil {
			days := append(append([]srd521.TravelPastDay(nil), d.Previous...), srd521.TravelPastDay{Day: d.Day, Seconds: d.Seconds, Saves: d.Saves, AltitudeSeconds: d.AltitudeSeconds})
			text += "Your private travel record: "
			for _, day := range days {
				text += fmt.Sprintf("Day %d: %d minutes. ", day.Day, day.Seconds/60)
				if day.AltitudeSeconds > 0 {
					text += fmt.Sprintf("%d minutes charged. ", (day.Seconds+day.AltitudeSeconds)/60)
				}
				for _, save := range day.Saves {
					text += fmt.Sprintf("Hour %d: Constitution save %d vs DC %d, %s. ", save.Hour, save.Check.Total, save.DC, save.Check.Outcome)
					if save.Exhaustion != nil {
						text += fmt.Sprintf("Exhaustion %d -> %d. ", save.Exhaustion.Before, save.Exhaustion.After)
					}
				}
			}
		}
		for _, receipt := range g.scene.SwimHistory {
			text += "Private swimming history: " + receipt.Reason + " "
		}
		if r := g.scene.Altitude; r != nil {
			text += fmt.Sprintf("Current declared elevation %d feet, %d days residence, acclimated: %t. ", r.Feet, g.scene.AltitudeResidenceDays, g.scene.AltitudeAcclimated)
		}
		for i, o := range g.scene.BurningObjects {
			text += fmt.Sprintf("Known burning object %d. %s. ", i+1, o.Name)
		}
		if g.scene.BurningActive {
			text += "You are Burning. "
		}
		for i, o := range g.scene.WeatherFlames {
			text += fmt.Sprintf("Flame %d. %s (%s). ", i+1, o.Name, o.Mode)
		}
		if g.scene.BullseyeRevision != "" {
			text += "Actual Bullseye cone: /gm bullseye NUMBER [target NUMBER ...]. "
			for i, o := range g.scene.BullseyeLanterns {
				text += fmt.Sprintf("lantern %d: %s; ", i+1, o.Name)
			}
			for i, t := range g.scene.BullseyeTargets {
				text += fmt.Sprintf("target %d: %s; ", i+1, t.Name)
			}
		}
		if g.scene.TinderboxFireRevision != "" {
			text += "Known ready fire fuel: /gm tinderbox-fire NUMBER exposed|prepared-unexposed. "
			for i, c := range g.scene.TinderboxFireChoices {
				text += fmt.Sprintf("%d: %s; ", i+1, c.Name)
			}
		}
		if g.scene.OilSquareRevision != "" {
			text += "Known Oil square: use /gm oil-square FEET current|step [creature IDs]. "
			for _, c := range g.scene.OilSquareChoices {
				text += fmt.Sprintf("%s (%s). ", c.Name, c.ID)
			}
		}
		if g.scene.BetweenRevision != "" {
			text += "Creature between a Halfling and its foes: /gm between NUMBER FOE-NUMBER[,FOE-NUMBER...] [SIZE], or /gm between none. "
			for i, c := range g.scene.BetweenCreatures {
				side := "ally"
				if c.Foe {
					side = "foe"
				}
				text += fmt.Sprintf("Creature %d: %s (%s, %s). ", i+1, c.Name, side, strings.Join(c.Sizes, " or "))
			}
		}
		for _, f := range g.scene.LiveAreas {
			text += f.Title + ": " + sceneCommand(f.SceneSubject) + ". "
		}
		if g.scene.SunburstOverlapRevision != "" {
			text += fmt.Sprintf("Current known Darkness slot %d. /gm sunburst-overlap FEET declares actual center separation. ", g.scene.SunburstDarknessSlot)
		}
		if d := g.scene.DimensionDoor; d != nil {
			if d.Revision != "" {
				text += "Dimension Door: /gm dimension-door DESTINATION seen|visualized|mapped EAST,NORTH,UP free|resolve:none|resolve:partial:IDS|resolve:full:IDS [COMPANION START-E,N,U ARRIVAL END-E,N,U ARRIVAL-RULING], then /confirm-gm. "
				for i, x := range d.Destinations {
					text += fmt.Sprintf("Door point %d: %s. ", i+1, x.Name)
				}
				for i, x := range d.Companions {
					text += fmt.Sprintf("Door companion %d: %s. ", i+1, x.Name)
				}
			}
			for i, x := range d.Incoming {
				text += fmt.Sprintf("Offer %d from %s to %s. Accepted: %t. /gm dimension-consent %d accept|decline then /confirm-gm. ", i+1, x.Label, x.Arrival, x.Willing, i+1)
			}
		}
		if g.scene.SpectralPackCast != nil {
			text += "Spectral pack move: /gm pack-move TRAVEL DISTANCE visible-clear-unoccupied [NUMBER...], naming who is within 10 feet of the destination and seen. "
			for i, x := range g.scene.SpectralPackCreatures {
				text += fmt.Sprintf("pack creature %d: %s; ", i+1, x.Name)
			}
		}
		if g.scene.FlamingSphereRevision != "" {
			text += "Stationary Flaming Sphere: /gm flaming-sphere FEET [contact=NUMBER] [light=NUMBER:FEET]. Confirm actual unoccupied ground. "
			for i, o := range g.scene.FlamingSphereObjects {
				text += fmt.Sprintf("contact %d: %s; ", i+1, o.Name)
			}
			for i, t := range g.scene.FlamingSphereTargets {
				text += fmt.Sprintf("light %d: %s; ", i+1, t.Name)
			}
		}
		if g.scene.IceRevision != "" {
			text += fmt.Sprintf("Ice occupancy tracked: %t, currently on ice: %t. ", g.scene.IceTracked, g.scene.IceOccupied)
		}
		if g.scene.WeatherRevision != "" {
			text += fmt.Sprintf("Whole-scene precipitation %s, rain available: %t. ", g.scene.WeatherMode, g.scene.RainReady)
		}
		if g.scene.GroundRevision != "" {
			ground := map[string]string{"": "no ruling yet", srd521.GroundStone: "stone", srd521.GroundOther: "not stone"}[g.scene.GroundMode]
			text += "Ground of the whole scene: " + ground + ". "
		}
		if air := g.scene.Air; air != nil {
			text += fmt.Sprintf("Current breathing fact %s: %d seconds remaining of %d. ", air.Mode, air.Remaining, air.BreathSeconds)
		}
		a.systemSay(text + gmHelp)
		return nil, true
	case gmSceneFormMsg:
		a.showSceneForm(m)
		return nil, true
	case gmAskedMsg:
		a.storytellerAnswered(m.err)
		return nil, true
	case gmHearingsMsg:
		a.turnBusy = false
		if m.err != nil {
			a.systemSay("Private hearing contacts unavailable.")
			return nil, true
		}
		if len(m.contacts) == 0 {
			a.systemSay("No current private hearing contacts.")
			return nil, true
		}
		text := "Private hearing contacts: "
		for i, c := range m.contacts {
			text += fmt.Sprintf("%d. %s (token %s). ", i+1, c.Label, c.Token)
		}
		a.systemSay(text)
		return nil, true
	case gmWeatherSavedMsg:
		a.turnBusy = false
		if m.err != nil || m.receipt == nil {
			a.systemSay("Weather ruling not confirmed. Check history and refresh with /gm.")
		} else {
			a.systemSay("GM ruling recorded. " + m.receipt.Reason + " Use /gm to refresh.")
		}
		return nil, true
	case gmAirSavedMsg:
		a.turnBusy = false
		if m.err != nil || m.receipt == nil {
			a.systemSay("Breathing ruling not confirmed. Check history and refresh with /gm.")
		} else {
			a.systemSay("GM ruling recorded. " + m.receipt.Reason + " Use /gm to refresh.")
		}
		return nil, true
	case gmFoodSavedMsg:
		a.turnBusy = false
		if m.err != nil || m.receipt == nil {
			a.systemSay("Food day unconfirmed. Refresh /gm and check the last private food receipt before trying again.")
		} else {
			a.systemSay("Food day settled. " + m.receipt.Reason + " Use /gm to refresh.")
		}
		return nil, true
	case gmMountSavedMsg:
		a.turnBusy = false
		if m.err != nil || m.receipt == nil {
			g.pending = m.retry
			a.systemSay("Mount event not confirmed. Retry /confirm-gm with the same event or /cancel-gm.")
		} else {
			a.systemSay(m.receipt.Reason)
		}
		return nil, true
	case gmSavedMsg:
		a.turnBusy = false
		var refusal engine.RulingRefusal
		switch {
		case errors.As(m.err, &refusal):
			a.systemSay("Ruling refused, and nothing was recorded. " + refusal.Reason)
		case m.err != nil:
			a.systemSay("Ruling not confirmed. Check history and refresh with /gm before trying again.")
		default:
			a.systemSay("GM ruling recorded. Use /gm to refresh.")
		}
		return nil, true
	case narrative.SubmitMsg:
		fields := strings.Fields(m.Input)
		if len(fields) == 0 || (fields[0] != "/gm" && fields[0] != "/confirm-gm" && fields[0] != "/cancel-gm") {
			return nil, false
		}
		if a.turnBusy {
			return nil, true
		}
		service, ok := a.engine.(gmEngine)
		if !ok || g.owner == uuid.Nil || g.owner != dbutil.FromPgtype(a.campaign.CreatedBy) {
			a.systemSay("GM controls unavailable.")
			return nil, true
		}
		campaign, owner, ctx := dbutil.FromPgtype(a.campaign.ID), g.owner, a.ctx
		if cmd, handled := a.submitPendingBookStudy(ctx, fields); handled {
			return cmd, true
		}
		if len(fields) >= 2 && fields[0] == "/gm" && fields[1] == "magic-item-policy" {
			return a.readMagicPolicyStatus(ctx, campaign, owner, fields[2:]), true
		}
		if cmd, handled := a.submitPendingInkMaterial(ctx, service, fields); handled {
			return cmd, true
		}
		if cmd, handled := a.submitPendingMagicCreation(ctx, fields); handled {
			return cmd, true
		}
		if cmd, handled := a.submitPendingMagicOffer(ctx, fields); handled {
			return cmd, true
		}
		if actor, named := engine.ActorFromContext(ctx); named {
			if len(fields) >= 2 && fields[0] == "/gm" && fields[1] == "medicine" && (g.scene == nil || g.scene.Actor != actor) {
				if g.pending != nil {
					a.systemSay("Medicine is scoped to a different character. Confirm the pending ruling without /as or cancel it before switching.")
					return nil, true
				}
				g.medicine = nil
				a.systemSay("Refresh /gm as the selected character before requesting Medicine.")
				return nil, true
			}
			if len(fields) == 1 && fields[0] == "/confirm-gm" && g.pending != nil && g.medicinePendingActor != uuid.Nil && g.medicinePendingActor != actor {
				a.systemSay("That Medicine ruling belongs to the previewed character. Confirm it without /as or cancel it.")
				return nil, true
			}
		}
		if len(fields) == 1 && fields[0] == "/cancel-gm" {
			g.pending = nil
			g.medicinePendingActor = uuid.Nil
			a.systemSay("Ruling dismissed.")
			return nil, true
		}
		if len(fields) == 1 && fields[0] == "/confirm-gm" && g.pending != nil {
			cmd := g.pending
			g.pending = nil
			g.medicinePendingActor = uuid.Nil
			g.scene = nil
			g.medicine = nil
			g.circle = nil
			g.foes = nil
			g.form = nil
			a.turnBusy = true
			return cmd, true
		}
		if g.pending != nil {
			a.systemSay("Use /confirm-gm or /cancel-gm first.")
			return nil, true
		}
		if fields[0] != "/gm" {
			a.systemSay("No ruling prepared.")
			return nil, true
		}
		if len(fields) == 1 {
			a.turnBusy = true
			return func() tea.Msg {
				s, err := service.RulingScene(ctx, campaign, owner, uuid.Nil)
				return gmSceneMsg{s, err}
			}, true
		}
		if len(fields) == 2 && fields[1] == "hearing" {
			hearing, ok := a.engine.(hearingProjection)
			if !ok {
				a.systemSay("Private hearing contacts unavailable.")
				return nil, true
			}
			a.turnBusy = true
			return func() tea.Msg {
				contacts, err := hearing.PreviewHearingContacts(ctx, campaign)
				return gmHearingsMsg{contacts, err}
			}, true
		}
		if fields[1] == "book-study" {
			return a.gmBookStudy(ctx, campaign, owner, fields[2:]), true
		}
		if fields[1] == "scene" {
			return a.gmSceneForm(ctx, campaign, owner, fields[2:]), true
		}
		if fields[1] == "answer" {
			a.answerSceneForm(ctx, campaign, owner, m.Input)
			return nil, true
		}
		if fields[1] == "ask" {
			return a.askStoryteller(ctx, campaign, owner, m.Input), true
		}
		if fields[1] == "ink-material" {
			return a.gmInkMaterial(ctx, campaign, owner, service, fields[2:]), true
		}
		if fields[1] == "potion-offer" {
			return a.gmMagicOffer(ctx, campaign, owner, service, fields[2:]), true
		}
		if fields[1] == "foes" || fields[1] == "foe" || fields[1] == "foe-name" || fields[1] == "foe-withdraw" {
			return a.gmFoes(ctx, campaign, owner, service, m.Input, fields), true
		}
		if g.scene == nil {
			a.systemSay("Load the current scene with /gm first.")
			return nil, true
		}
		s := g.scene
		if fields[1] == "medicine" {
			return a.gmMedicine(ctx, campaign, owner, s.Actor, fields[2:]), true
		}
		if fields[1] == "circle" {
			return a.gmCircle(ctx, campaign, owner, s.Actor, fields[2:]), true
		}
		summary := ""
		switch {
		case (fields[1] == "pack-place" && len(fields) == 5 || fields[1] == "pack-range" && len(fields) == 3) && s.Location != nil && s.SpectralPackRevision != "":
			svc, ok := a.engine.(interface {
				DeclareSpectralPack(context.Context, uuid.UUID, uuid.UUID, game.PackRuling) error
			})
			feet, err := strconv.Atoi(fields[2])
			if !ok || err != nil {
				break
			}
			d := game.PackRuling{Actor: s.Actor, Scene: *s.Location, Revision: s.SpectralPackRevision, Distance: &feet}
			if fields[1] == "pack-range" {
				d.Cast = s.SpectralPackCast
				if d.Cast == nil {
					break
				}
			} else {
				if fields[4] != "visible-clear-unoccupied" {
					break
				}
				yes := true
				d.Form = fields[3]
				d.Visible = &yes
				d.Clear = &yes
				d.Unoccupied = &yes
			}
			if !d.Valid() {
				break
			}
			summary = fmt.Sprintf("Record a confirmed spectral pack distance of %d feet. This does not cast the spell.", feet)
			g.pending = func() tea.Msg { return gmSavedMsg{svc.DeclareSpectralPack(ctx, campaign, owner, d)} }
		case fields[1] == "pack-move" && len(fields) >= 5 && fields[4] == "visible-clear-unoccupied" && s.Location != nil && s.SpectralPackRevision != "" && s.SpectralPackCast != nil:
			svc, ok := a.engine.(interface {
				DeclareSpectralPack(context.Context, uuid.UUID, uuid.UUID, game.PackRuling) error
			})
			travel, travelErr := strconv.Atoi(fields[2])
			feet, feetErr := strconv.Atoi(fields[3])
			if !ok || travelErr != nil || feetErr != nil {
				break
			}
			yes := true
			d := game.PackRuling{Actor: s.Actor, Scene: *s.Location, Revision: s.SpectralPackRevision, Cast: s.SpectralPackCast, Distance: &feet, Travel: &travel, Visible: &yes, Clear: &yes, Unoccupied: &yes, Creatures: []uuid.UUID{}}
			names := []string{}
			for _, raw := range fields[5:] {
				n, err := strconv.Atoi(raw)
				if err != nil || n < 1 || n > len(s.SpectralPackCreatures) {
					d.Creatures = nil // An unknown number refuses the whole ruling.
					break
				}
				d.Creatures = append(d.Creatures, s.SpectralPackCreatures[n-1].ID)
				names = append(names, s.SpectralPackCreatures[n-1].Name)
			}
			if !d.Valid() {
				break
			}
			within := "nobody"
			if len(names) > 0 {
				within = strings.Join(names, ", ")
			}
			summary = fmt.Sprintf("Record a spectral pack destination %d feet away after a %d foot move, with %s within 10 feet of it. This does not move the pack.", feet, travel, within)
			g.pending = func() tea.Msg { return gmSavedMsg{svc.DeclareSpectralPack(ctx, campaign, owner, d)} }
		case fields[1] == "dispel-image" && len(fields) == 6 && s.Location != nil:
			svc, ok := a.engine.(interface {
				DeclareDispelDepiction(context.Context, uuid.UUID, uuid.UUID, game.DispelDepictionRuling) error
			})
			source, sourceErr := uuid.Parse(fields[2])
			cast, castErr := uuid.Parse(fields[3])
			feet, feetErr := strconv.Atoi(fields[4])
			clear := fields[5] == "clear"
			d := game.DispelDepictionRuling{Actor: s.Actor, Source: source, Cast: cast, Scene: *s.Location, Feet: &feet, Clear: &clear}
			if !ok || sourceErr != nil || castErr != nil || feetErr != nil || !d.Valid() {
				break
			}
			summary = fmt.Sprintf("Authorize the known Major Image as a Dispel target at %d feet with a clear path. This does not cast Dispel Magic.", feet)
			g.pending = func() tea.Msg { return gmSavedMsg{svc.DeclareDispelDepiction(ctx, campaign, owner, d)} }
		case fields[1] == "script-read" && len(fields) == 7 && s.Location != nil:
			reader, ok := a.engine.(interface {
				SetScriptRead(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.ScriptReadRuling) error
			})
			item, err := uuid.Parse(fields[2])
			feet, parse := strconv.Atoi(fields[3])
			if !ok || err != nil || parse != nil || item == uuid.Nil || feet < 0 || (fields[4] != "readable" && fields[4] != "unreadable") || (fields[5] != "clear" && fields[5] != "blocked") || (fields[6] != "known-effect" && fields[6] != "unknown-effect") {
				break
			}
			readable, clear, known := fields[4] == "readable", fields[5] == "clear", fields[6] == "known-effect"
			ruling := srd521.ScriptReadRuling{Profile: "illusory-script-read-v1", Location: *s.Location, Item: item, Readable: &readable, Distance: &feet, ClearPath: &clear, EffectKnown: &known}
			summary = fmt.Sprintf("Record this writing's measured reading distance: %d feet; %s; %s path; %s. This does not cast a spell.", feet, fields[4], fields[5], fields[6])
			g.pending = func() tea.Msg { return gmSavedMsg{reader.SetScriptRead(ctx, campaign, owner, s.Actor, ruling)} }
		case fields[1] == "sunburst-overlap" && len(fields) == 3 && s.Location != nil && s.SunburstOverlapRevision != "":
			reader, ok := a.engine.(interface {
				DeclareSunburstOverlap(context.Context, uuid.UUID, uuid.UUID, game.SunburstOverlapDeclaration) error
			})
			feet, err := strconv.Atoi(fields[2])
			if !ok || err != nil || feet < 0 {
				break
			}
			d := game.SunburstOverlapDeclaration{Actor: s.Actor, Location: *s.Location, Revision: s.SunburstOverlapRevision, Centers: &feet}
			summary = fmt.Sprintf("Record actual center separation %d feet: %s. This does not cast Sunburst.", feet, srd521.SunburstDarknessRelation(feet))
			g.pending = func() tea.Msg { return gmSavedMsg{reader.DeclareSunburstOverlap(ctx, campaign, owner, d)} }
		case fields[1] == "backpack-volume" && len(fields) == 4:
			reader, ok := a.engine.(interface {
				DeclareBackpackVolume(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, int64) error
			})
			id, err := uuid.Parse(fields[2])
			volume, parse := strconv.ParseInt(fields[3], 10, 64)
			if !ok || err != nil || parse != nil || id == uuid.Nil || volume <= 0 {
				break
			}
			summary = fmt.Sprintf("Record the actual occupied unit volume of this item: %d thousandths of a cubic foot.", volume)
			g.pending = func() tea.Msg {
				return gmSavedMsg{reader.DeclareBackpackVolume(ctx, campaign, owner, s.Actor, id, volume)}
			}

		case fields[1] == "water" && (len(fields) == 4 || len(fields) == 9) && s.Location != nil && s.Nutrition != nil:
			yes := true
			n, err := strconv.Atoi(fields[3])
			if err != nil {
				break
			}
			d := game.NutritionDeclaration{Actor: s.Actor, Location: *s.Location, Revision: s.Nutrition.Revision, WholeDay: &yes, Water: &game.WaterDeclaration{Pints: &n}}
			if fields[2] == "berry" {
				q := 4
				d.Quarters = &q
				d.GoodberryNourished = true
				if !s.Nutrition.GoodberryCovered {
					break
				}
			} else if fields[2] != "skip" {
				parts := strings.Split(fields[2], ":")
				q, err := strconv.Atoi(parts[0])
				if err != nil || q < 0 || q > 4 {
					break
				}
				d.Quarters = &q
				if q == 0 {
					if len(parts) != 1 {
						break
					}
				} else {
					if len(parts) < 2 {
						break
					}
					i, err := strconv.Atoi(parts[1])
					if err != nil || i < 1 || i > len(s.Nutrition.Rations) {
						break
					}
					id := s.Nutrition.Rations[i-1].ID
					d.Item = &id
					if q < 4 {
						if len(parts) != 3 || parts[2] != "discard" {
							break
						}
						d.Discard = &yes
					} else if len(parts) != 2 {
						break
					}
				}
			}
			if n == 0 {
				if len(fields) != 4 {
					break
				}
			} else {
				if len(fields) != 9 || fields[8] != "empty" {
					break
				}
				i, err := strconv.Atoi(fields[4])
				if err != nil || i < 1 || i > len(s.Nutrition.Waterskins) {
					break
				}
				id := s.Nutrition.Waterskins[i-1].ID
				d.Water.Waterskin = &id
				d.Water.Source = fields[5]
				a, err := strconv.Atoi(fields[6])
				if err != nil {
					break
				}
				d.Water.Available = a
				d.Water.Empty = &yes
				for _, piece := range strings.Split(fields[7], ",") {
					k, err := strconv.Atoi(piece)
					if err != nil {
						k = -1
					}
					d.Water.Fills = append(d.Water.Fills, k)
				}
			}
			service, ok := a.engine.(interface {
				DeclareNutritionDay(context.Context, uuid.UUID, uuid.UUID, game.NutritionDeclaration) (*game.NutritionReceipt, error)
			})
			if !ok || d.Validate() != nil || s.Nutrition.Tracked && d.Quarters == nil {
				break
			}
			summary = fmt.Sprintf("Settle day %d: actual food %s; %d of 8 required water pints, source %s measured %d pints, fills %v each fully drunk and waterskin empty afterward. Advance exactly to midnight; below half gains an Exhaustion level, full unlocks dehydration recovery only", s.Nutrition.Day, fields[2], n, d.Water.Source, d.Water.Available, d.Water.Fills)
			g.pending = func() tea.Msg {
				r, err := service.DeclareNutritionDay(ctx, campaign, owner, d)
				return gmFoodSavedMsg{r, err}
			}
		case fields[1] == "food" && len(fields) == 3 && fields[2] == "berry" && s.Location != nil && s.Nutrition != nil && s.Nutrition.GoodberryCovered && !s.Nutrition.WaterTracked:
			yes := true
			q := 4
			d := game.NutritionDeclaration{Actor: s.Actor, Location: *s.Location, Revision: s.Nutrition.Revision, Quarters: &q, WholeDay: &yes, GoodberryNourished: true}
			service, ok := a.engine.(interface {
				DeclareNutritionDay(context.Context, uuid.UUID, uuid.UUID, game.NutritionDeclaration) (*game.NutritionReceipt, error)
			})
			if !ok {
				break
			}
			summary = "Settle full day of actual Goodberry nourishment, no ration spent; advance exactly to midnight."
			g.pending = func() tea.Msg {
				r, err := service.DeclareNutritionDay(ctx, campaign, owner, d)
				return gmFoodSavedMsg{r, err}
			}
		case fields[1] == "food" && len(fields) >= 3 && len(fields) <= 5 && s.Location != nil && s.Nutrition != nil && !s.Nutrition.WaterTracked:
			n, err := strconv.Atoi(fields[2])
			if err != nil || n < 0 || n > 4 {
				break
			}
			yes := true
			d := game.NutritionDeclaration{Actor: s.Actor, Location: *s.Location, Revision: s.Nutrition.Revision, Quarters: &n, WholeDay: &yes}
			if n == 0 {
				if len(fields) != 3 {
					break
				}
			} else {
				if len(fields) < 4 {
					break
				}
				i, err := strconv.Atoi(fields[3])
				if err != nil || i < 1 || i > len(s.Nutrition.Rations) {
					break
				}
				id := s.Nutrition.Rations[i-1].ID
				d.Item = &id
				if n < 4 {
					if len(fields) != 5 || fields[4] != "discard" {
						break
					}
					d.Discard = &yes
				} else if len(fields) != 4 {
					break
				}
			}
			service, ok := a.engine.(interface {
				DeclareNutritionDay(context.Context, uuid.UUID, uuid.UUID, game.NutritionDeclaration) (*game.NutritionReceipt, error)
			})
			if !ok || d.Validate() != nil {
				break
			}
			summary = fmt.Sprintf("Settle all actual food on day %d, stable known Small/Medium actor, eat %d/4 of a daily ration, next midnight in %d seconds. Any partial package remainder is explicitly discarded; below half is DC 10 Constitution", s.Nutrition.Day, n, s.Nutrition.SecondsRemaining)
			g.pending = func() tea.Msg {
				r, err := service.DeclareNutritionDay(ctx, campaign, owner, d)
				return gmFoodSavedMsg{r, err}
			}
		case fields[1] == "silent-image-move" && len(fields) >= 3 && s.Location != nil:
			var d srd521.MajorImageMoveRuling
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm silent-image-move"))
			svc, ok := a.engine.(interface {
				SetSilentImageMoveRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.MajorImageMoveRuling) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !ok || d.Destination.Scene != *s.Location || d.Destination.SpellID() != srd521.SilentImageSpell || !d.Destination.ValidMove() {
				break
			}
			summary = "Authorize the current Silent Image's next visual destination; confirm its Magic action separately"
			g.pending = func() tea.Msg { return gmSavedMsg{svc.SetSilentImageMoveRuling(ctx, campaign, owner, s.Actor, d)} }
		case fields[1] == "disguise-audience" && len(fields) >= 3 && s.Location != nil:
			var d srd521.DisguiseAudience
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm disguise-audience"))
			svc, ok := a.engine.(interface {
				SetDisguiseAudience(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.DisguiseAudience) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !ok || d.Scene != *s.Location || !d.Valid() {
				break
			}
			summary = "Authorize or revoke observers of the exact still-live body disguise"
			g.pending = func() tea.Msg { return gmSavedMsg{svc.SetDisguiseAudience(ctx, campaign, owner, s.Actor, d)} }
		case fields[1] == "seeming-audience" && len(fields) >= 3 && s.Location != nil:
			var d srd521.DisguiseAudience
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm seeming-audience"))
			svc, ok := a.engine.(interface {
				SetSeemingAudience(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.DisguiseAudience) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !ok || d.Scene != *s.Location || !d.Valid() {
				break
			}
			summary = "Authorize or revoke observers of the exact live Seeming on this recipient"
			g.pending = func() tea.Msg { return gmSavedMsg{svc.SetSeemingAudience(ctx, campaign, owner, s.Actor, d)} }
		case fields[1] == "seeming" && len(fields) >= 3 && s.Location != nil:
			var d srd521.SeemingRuling
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm seeming"))
			svc, ok := a.engine.(interface {
				SetSeemingRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.SeemingRuling) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !ok || d.Scene != *s.Location || !d.Valid() {
				break
			}
			summary = "Authorize per-recipient witnessed bodies; cast and select recipients separately"
			g.pending = func() tea.Msg { return gmSavedMsg{svc.SetSeemingRuling(ctx, campaign, owner, s.Actor, d)} }
		case fields[1] == "disguise-self" && len(fields) >= 3 && s.Location != nil:
			var d srd521.DisguiseRuling
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm disguise-self"))
			svc, ok := a.engine.(interface {
				SetDisguiseSelfRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.DisguiseRuling) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !ok || d.Scene != *s.Location || !d.Valid() {
				break
			}
			summary = "Authorize witnessed body and apparent personal gear; cast separately"
			g.pending = func() tea.Msg { return gmSavedMsg{svc.SetDisguiseSelfRuling(ctx, campaign, owner, s.Actor, d)} }
		case fields[1] == "terrain-discovery" && len(fields) >= 3:
			var d srd521.TerrainDiscoveryRuling
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm terrain-discovery"))
			svc, ok := a.engine.(interface {
				SetTerrainDiscovery(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.TerrainDiscoveryRuling) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !d.Valid() || !ok {
				break
			}
			summary = "Authorize this independent observer's actual current natural terrain facts"
			g.pending = func() tea.Msg {
				return gmSavedMsg{svc.SetTerrainDiscovery(ctx, campaign, owner, d.Witness.Creature, d)}
			}
		case fields[1] == "gaze" && len(fields) >= 3:
			var d game.GazeRuling
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm gaze"))
			svc, ok := a.engine.(interface {
				SetGazeRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, game.GazeRuling) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !d.Valid() || !ok {
				break
			}
			summary = "Authorize the known recipient's current contact, plane and private senses"
			g.pending = func() tea.Msg { return gmSavedMsg{svc.SetGazeRuling(ctx, campaign, owner, s.Actor, d)} }
		case fields[1] == "silent-image" && len(fields) >= 3 && s.Location != nil:
			var d srd521.MajorImageRuling
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm silent-image"))
			svc, ok := a.engine.(interface {
				SetSilentImageRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.MajorImageRuling) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !ok || d.Scene != *s.Location || d.SpellID() != srd521.SilentImageSpell || !d.Valid() {
				break
			}
			summary = "Authorize a visual-only Silent Image at the chosen point; cast separately"
			g.pending = func() tea.Msg { return gmSavedMsg{svc.SetSilentImageRuling(ctx, campaign, owner, s.Actor, d)} }
		case fields[1] == "major-image-move" && len(fields) >= 3 && s.Location != nil:
			var d srd521.MajorImageMoveRuling
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm major-image-move"))
			svc, ok := a.engine.(interface {
				SetMajorImageMoveRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.MajorImageMoveRuling) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !ok || d.Destination.Scene != *s.Location || !d.Destination.ValidMove() {
				break
			}
			summary = "Authorize the current cast's next moved depiction; the actual Magic action is separately confirmed"
			g.pending = func() tea.Msg { return gmSavedMsg{svc.SetMajorImageMoveRuling(ctx, campaign, owner, s.Actor, d)} }
		case fields[1] == "major-image" && len(fields) >= 3 && s.Location != nil:
			var d srd521.MajorImageRuling
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm major-image"))
			svc, ok := a.engine.(interface {
				SetMajorImageRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.MajorImageRuling) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !ok || d.Scene != *s.Location || !d.Valid() {
				break
			}
			summary = "Record the current sensory depiction declaration; the level 3 spell is confirmed separately"
			g.pending = func() tea.Msg { return gmSavedMsg{svc.SetMajorImageRuling(ctx, campaign, owner, s.Actor, d)} }
		case fields[1] == "programmed-discovery" && len(fields) >= 3:
			var d srd521.ProgrammedAudience
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm programmed-discovery"))
			svc, ok := a.engine.(interface {
				SetProgrammedDiscoveryAudience(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.ProgrammedAudience) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !ok || !d.Valid() {
				break
			}
			summary = "Authorize independent witnesses of this exact live programmed performance."
			g.pending = func() tea.Msg {
				return gmSavedMsg{svc.SetProgrammedDiscoveryAudience(ctx, campaign, owner, s.Actor, d)}
			}
		case fields[1] == "illusion" && len(fields) >= 3 && s.Location != nil:
			var d srd521.MinorIllusionRuling
			raw := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(m.Input), "/gm illusion"))
			svc, ok := a.engine.(interface {
				SetMinorIllusionRuling(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, srd521.MinorIllusionRuling) error
			})
			decoder := json.NewDecoder(strings.NewReader(raw))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&d) != nil || decoder.Decode(new(any)) != io.EOF || !ok || d.Scene != *s.Location || !d.Valid() {
				break
			}
			summary = "Record a current authorized illusion declaration; the effect is created only by the later cantrip"
			g.pending = func() tea.Msg { return gmSavedMsg{svc.SetMinorIllusionRuling(ctx, campaign, owner, s.Actor, d)} }
		case (fields[1] == "mount-bind" || fields[1] == "mount-rest") && s.TravelMount != nil && s.Location != nil:
			m := s.TravelMount
			yes := true
			d := game.MountDeclaration{Event: uuid.New(), Actor: s.Actor, Location: *s.Location, Revision: m.Revision}
			if fields[1] == "mount-bind" {
				if len(fields) != 5 || fields[4] != "same-mount" || m.Binding != nil {
					break
				}
				a, erra := strconv.Atoi(fields[2])
				h, errh := strconv.Atoi(fields[3])
				if erra != nil || errh != nil || a < 1 || a > len(m.Animals) || h < 1 || h > len(m.Horses) {
					break
				}
				animal, horse := m.Animals[a-1].ID, m.Horses[h-1].ID
				d.Kind = "bind"
				d.Animal = &animal
				d.Horse = &horse
				d.SameMount = &yes
				summary = "Bind actual owned animal and known living horse as the same mount; no travel or rest granted"
			} else {
				if len(fields) != 3 || fields[2] != "uninterrupted" || m.Binding == nil || !m.CanRest {
					break
				}
				d.Kind = "rest"
				d.Uninterrupted = &yes
				summary = "Complete one actual uninterrupted stationary mount Short Rest; advance campaign clock precisely one hour, no HP change or Hit Dice"
			}
			svc, ok := a.engine.(interface {
				DeclareTravelMount(context.Context, uuid.UUID, uuid.UUID, game.MountDeclaration) (*game.MountReceipt, error)
			})
			if !ok {
				break
			}
			var cmd tea.Cmd
			cmd = func() tea.Msg {
				r, err := svc.DeclareTravelMount(ctx, campaign, owner, d)
				return gmMountSavedMsg{r, err, cmd}
			}
			g.pending = cmd

		case fields[1] == "altitude" && len(fields) == 4 && s.Location != nil && s.AltitudeRevision != "" && (fields[3] == "native" || fields[3] == "not-native"):
			feet, err := strconv.Atoi(fields[2])
			native := fields[3] == "native"
			d := game.AltitudeDeclaration{Actor: s.Actor, Location: *s.Location, Revision: s.AltitudeRevision, Feet: &feet, Native: &native}
			svc, ok := a.engine.(interface {
				DeclareAltitude(context.Context, uuid.UUID, uuid.UUID, game.AltitudeDeclaration) (*game.AltitudeResidence, error)
			})
			if err != nil || d.Validate() != nil || !ok {
				break
			}
			summary = fmt.Sprintf("Record current residence at %d feet, %s to this elevation; current time only", feet, fields[3])
			g.pending = func() tea.Msg { _, err := svc.DeclareAltitude(ctx, campaign, owner, d); return gmSavedMsg{err} }
		case fields[1] == "route-altitude" && len(fields) == 7 && s.Location != nil:
			i, err := strconv.Atoi(fields[2])
			feet, parse := strconv.Atoi(fields[3])
			elev, elevErr := strconv.Atoi(fields[6])
			if err != nil || parse != nil || elevErr != nil || i < 1 || i > len(s.Exits) || (fields[5] != "road" && fields[5] != "no-road") {
				break
			}
			road := fields[5] == "road"
			route := srd521.TravelRoute{Profile: srd521.TravelRouteProfile, DistanceFeet: &feet, Terrain: fields[4], GoodRoad: &road, AltitudeFeet: &elev}
			raw, _ := json.Marshal(route)
			if _, err := game.ParseTravelRoute(raw); err != nil {
				break
			}
			dest := s.Exits[i-1]
			summary = fmt.Sprintf("Route to %s, %d feet of %s, elevation %d feet throughout including endpoints", dest.Name, feet, fields[4], elev)
			g.pending = func() tea.Msg {
				_, err := service.DeclareRoute(ctx, campaign, owner, *s.Location, dest.ID, raw)
				return gmSavedMsg{err}
			}
		case fields[1] == "swim-hour" && len(fields) == 5 && s.Location != nil && s.SwimRevision != "" && fields[4] == "air":
			depth, err := strconv.Atoi(fields[2])
			yes := true
			d := game.SwimHourDeclaration{Actor: s.Actor, Location: *s.Location, Revision: s.SwimRevision, Depth: &depth, Air: &yes, Continuous: &yes, Check: fields[3]}
			if err != nil || d.Validate() != nil {
				break
			}
			svc, ok := a.engine.(interface {
				DeclareSwimHour(context.Context, uuid.UUID, uuid.UUID, game.SwimHourDeclaration) (*game.SwimHourRuling, error)
			})
			if !ok {
				break
			}
			summary = fmt.Sprintf("Declare one continuous swimming hour at %d feet depth, with breathing throughout and water check %s; exposure is confirmed separately", depth, d.Check)
			g.pending = func() tea.Msg { _, err := svc.DeclareSwimHour(ctx, campaign, owner, d); return gmSavedMsg{err} }
		case (fields[1] == "flame" || fields[1] == "weather") && len(fields) == 4 && s.Location != nil && s.WeatherRevision != "":
			svc, ok := a.engine.(interface {
				DeclareWeather(context.Context, uuid.UUID, uuid.UUID, game.WeatherDeclaration) (*engine.WeatherRulingReceipt, error)
			})
			if !ok {
				break
			}
			d := game.WeatherDeclaration{Actor: s.Actor, Location: *s.Location, Revision: s.WeatherRevision}
			if fields[1] == "flame" {
				n, err := strconv.Atoi(fields[2])
				if err != nil || n < 1 || n > len(s.WeatherFlames) {
					break
				}
				o := s.WeatherFlames[n-1]
				d.Object = o.ID
				d.Mode = fields[3]
				summary = "Rule on " + o.Name + " flame exposure: " + d.Mode
			} else {
				if fields[3] != "whole-scene" || fields[2] == srd521.HeavyRain && !s.RainReady {
					break
				}
				yes := true
				d.WholeScene = &yes
				d.Mode = fields[2]
				summary = "Rule on whole-scene precipitation: " + d.Mode + "; rain only extinguishes open flames"
			}
			if d.Validate() != nil {
				break
			}
			g.pending = func() tea.Msg {
				r, err := svc.DeclareWeather(ctx, campaign, owner, d)
				return gmWeatherSavedMsg{r, err}
			}
		case fields[1] == "ground" && len(fields) == 4 && fields[3] == "whole-scene" && s.Location != nil && s.GroundRevision != "":
			svc, ok := a.engine.(interface {
				DeclareGround(context.Context, uuid.UUID, uuid.UUID, game.GroundDeclaration) (*engine.GroundRulingReceipt, error)
			})
			d := game.GroundDeclaration{Actor: s.Actor, Location: *s.Location, Revision: s.GroundRevision, Mode: fields[2]}
			if !ok || d.Refusal() != "" {
				break
			}
			summary = "Rule that the ground of the whole scene is stone"
			if d.Mode != srd521.GroundStone {
				summary = "Rule that the ground of the whole scene isn't stone"
			}
			g.pending = func() tea.Msg { _, err := svc.DeclareGround(ctx, campaign, owner, d); return gmSavedMsg{err} }
		case fields[1] == "air" && len(fields) == 3 && s.Location != nil && s.AirRevision != "":
			mode := fields[2]
			d := game.AirDeclaration{Actor: s.Actor, Location: *s.Location, Revision: s.AirRevision, Mode: mode}
			svc, ok := a.engine.(interface {
				DeclareAir(context.Context, uuid.UUID, uuid.UUID, game.AirDeclaration) (*srd521.SuffocationReceipt, error)
			})
			if !ok || d.Validate() != nil || (mode == srd521.BreathingMode && (!s.AirRecoveryAvailable || s.Air == nil)) || (mode != srd521.BreathingMode && !s.AirActiveTurn) || (mode == srd521.AirlessMode && s.Air != nil && s.Air.Mode == srd521.ChokingMode) {
				break
			}
			summary = fmt.Sprintf("Rule on current breathing fact: %s; no player-entered duration or Exhaustion", mode)
			g.pending = func() tea.Msg {
				receipt, err := svc.DeclareAir(ctx, campaign, owner, d)
				return gmAirSavedMsg{receipt, err}
			}
		case fields[1] == "burning" && len(fields) == 5 && s.Location != nil && s.BurningRevision != "" && fields[3] == "caught" && (fields[4] == "ground" || fields[4] == "no-ground"):
			n, err := strconv.Atoi(fields[2])
			ground := fields[4] == "ground"
			yes := true
			if err != nil || n < 1 || n > len(s.BurningObjects) || ground && !s.BurningGroundAvailable || s.BurningActive {
				break
			}
			object := s.BurningObjects[n-1]
			d := game.BurningContactDeclaration{Actor: s.Actor, Location: *s.Location, Revision: s.BurningRevision, Object: object.ID, Contact: &yes, Ground: &ground}
			svc, ok := a.engine.(interface {
				DeclareBurningContact(context.Context, uuid.UUID, uuid.UUID, game.BurningContactDeclaration) (*game.BurningHazard, error)
			})
			if !ok || d.Validate() != nil {
				break
			}
			summary = fmt.Sprintf("Rule that %s caught fire from %s; grounded rolling: %t", s.Name, object.Name, ground)
			g.pending = func() tea.Msg { _, err := svc.DeclareBurningContact(ctx, campaign, owner, d); return gmSavedMsg{err} }
		case fields[1] == "burning-ground" && len(fields) == 2 && s.Location != nil && s.BurningRevision != "" && s.BurningActive && s.BurningGroundAvailable:
			yes := true
			d := game.BurningContactDeclaration{Actor: s.Actor, Location: *s.Location, Revision: s.BurningRevision, Ground: &yes}
			svc, ok := a.engine.(interface {
				DeclareBurningContact(context.Context, uuid.UUID, uuid.UUID, game.BurningContactDeclaration) (*game.BurningHazard, error)
			})
			if !ok || d.Validate() != nil {
				break
			}
			summary = "Rule on safe ground to roll and extinguish the current Burning hazard; no new fire created"
			g.pending = func() tea.Msg { _, err := svc.DeclareBurningContact(ctx, campaign, owner, d); return gmSavedMsg{err} }
		case fields[1] == "party" && len(fields) >= 3 && s.Location != nil:
			roster := []uuid.UUID{}
			names := []string{}
			for _, field := range fields[2:] {
				i, err := strconv.Atoi(field)
				if err != nil || i < 1 || i > len(s.PartyChoices) {
					roster = nil
					break
				}
				roster = append(roster, s.PartyChoices[i-1].ID)
				names = append(names, s.PartyChoices[i-1].Name)
			}
			if !game.ValidPartyIDs(roster) || !slices.Contains(roster, s.Actor) {
				break
			}
			partyService, ok := a.engine.(interface {
				DeclareTravelParty(context.Context, uuid.UUID, uuid.UUID, engine.TravelPartyDeclaration) (*game.TravelParty, error)
			})
			if !ok {
				break
			}
			d := engine.TravelPartyDeclaration{Actor: s.Actor, Location: *s.Location, Members: roster}
			if s.Party != nil {
				d.ExpectedRevision = s.Party.Revision
			}
			summary = "Enroll " + strings.Join(names, ", ") + " as the only walking travellers; replace any earlier roster"
			g.pending = func() tea.Msg {
				_, err := partyService.DeclareTravelParty(ctx, campaign, owner, d)
				return gmSavedMsg{err}
			}
		case fields[1] == "route-special" && len(fields) == 7 && s.Location != nil:
			i, err := strconv.Atoi(fields[2])
			feet, parse := strconv.Atoi(fields[3])
			hours, parseHours := strconv.Atoi(fields[6])
			if err != nil || parse != nil || parseHours != nil || i < 1 || i > len(s.Exits) || (fields[5] != "road" && fields[5] != "no-road") {
				break
			}
			road := fields[5] == "road"
			route := srd521.TravelRoute{Profile: srd521.TravelRouteProfile, DistanceFeet: &feet, Terrain: fields[4], GoodRoad: &road, SpecialHours: &hours}
			raw, _ := json.Marshal(route)
			if _, err := game.ParseTravelRoute(raw); err != nil {
				break
			}
			dest := s.Exits[i-1]
			summary = fmt.Sprintf("Special movement leg to %s, %d feet, %s, %s; exactly %d whole hours, actual sustained source required", dest.Name, feet, fields[4], fields[5], hours)
			g.pending = func() tea.Msg {
				_, err := service.DeclareRoute(ctx, campaign, owner, *s.Location, dest.ID, raw)
				return gmSavedMsg{err}
			}
		case fields[1] == "route-scale" && (len(fields) == 7 || len(fields) == 9) && s.Location != nil:
			i, err := strconv.Atoi(fields[2])
			feet, parse := strconv.Atoi(fields[3])
			if err != nil || parse != nil || i < 1 || i > len(s.Exits) || (fields[5] != "road" && fields[5] != "no-road") {
				break
			}
			road := fields[5] == "road"
			route := srd521.TravelRoute{Profile: srd521.TravelRouteProfile, DistanceFeet: &feet, Terrain: fields[4], GoodRoad: &road, Scale: fields[6]}
			if len(fields) == 9 {
				dc, err := strconv.Atoi(fields[8])
				if err != nil {
					break
				}
				route.PaceCheck = &srd521.TravelPaceCheck{Skill: fields[7], DC: dc}
			}
			raw, _ := json.Marshal(route)
			if _, err := game.ParseTravelRoute(raw); err != nil {
				break
			}
			dest := s.Exits[i-1]
			summary = fmt.Sprintf("Route to %s, %d feet, %s, %s; exact %s scale, enrolled walking party only", dest.Name, feet, fields[4], fields[5], route.Scale)
			if route.PaceCheck != nil {
				summary += fmt.Sprintf(". Public %s departure check, DC %d.", route.PaceCheck.Skill, route.PaceCheck.DC)
			}
			g.pending = func() tea.Msg {
				_, err := service.DeclareRoute(ctx, campaign, owner, *s.Location, dest.ID, raw)
				return gmSavedMsg{err}
			}
		case fields[1] == "route" && len(fields) >= 6 && len(fields) <= 8 && s.Location != nil:
			i, err := strconv.Atoi(fields[2])
			feet, parse := strconv.Atoi(fields[3])
			if err != nil || parse != nil || i < 1 || i > len(s.Exits) || (fields[5] != "road" && fields[5] != "no-road") {
				break
			}
			road := fields[5] == "road"
			route := srd521.TravelRoute{Profile: srd521.TravelRouteProfile, DistanceFeet: &feet, Terrain: fields[4], GoodRoad: &road}
			if len(fields) >= 7 {
				route.ForestCheck = fields[6]
			}
			if len(fields) == 8 {
				dc, err := strconv.Atoi(fields[7])
				if err != nil {
					break
				}
				route.TrackingDC = &dc
			}
			raw, _ := json.Marshal(route)
			if _, err := game.ParseTravelRoute(raw); err != nil {
				break
			}
			dest := s.Exits[i-1]
			summary = fmt.Sprintf("Route to %s, %d feet, %s, %s", dest.Name, feet, fields[4], fields[5])
			if route.ForestCheck != "" {
				plan, _ := srd521.PlanTravel(route, srd521.PaceSlow)
				summary += fmt.Sprintf(". Public check: %s (%s), DC %d", plan.CheckLabel, plan.CheckSkill, plan.CheckDC)
			}
			g.pending = func() tea.Msg {
				_, err := service.DeclareRoute(ctx, campaign, owner, *s.Location, dest.ID, raw)
				return gmSavedMsg{err}
			}
		case fields[1] == "door" && len(fields) >= 5 && s.Location != nil:
			feet, err := strconv.Atoi(fields[3])
			if err != nil {
				break
			}
			no := false
			d := game.DoorDeclaration{Actor: s.Actor, Location: *s.Location, Name: strings.Join(fields[4:], " "), State: fields[2], Distance: &feet, Locked: &no, Hidden: &no}
			if _, err := d.Facts(); err != nil {
				break
			}
			summary = fmt.Sprintf("Known unlocked door %s, %s, %d feet away", d.Name, d.State, feet)
			g.pending = func() tea.Msg { _, err := service.DeclareDoor(ctx, campaign, owner, d); return gmSavedMsg{err} }
		case fields[1] == "bullseye" && len(fields) >= 3 && s.Location != nil && s.BullseyeRevision != "":
			service, ok := service.(interface {
				DeclareBullseye(context.Context, uuid.UUID, uuid.UUID, game.BullseyeRuling) error
			})
			if !ok {
				break
			}
			n, err := strconv.Atoi(fields[2])
			if err != nil || n < 1 || n > len(s.BullseyeLanterns) {
				break
			}
			d := game.BullseyeRuling{Actor: s.Actor, Location: *s.Location, Revision: s.BullseyeRevision, Lantern: s.BullseyeLanterns[n-1].ID, Inside: []uuid.UUID{}}
			valid := true
			for _, v := range fields[3:] {
				i, err := strconv.Atoi(v)
				if err != nil || i < 1 || i > len(s.BullseyeTargets) {
					valid = false
					break
				}
				d.Inside = append(d.Inside, s.BullseyeTargets[i-1].ID)
			}
			if !valid || d.Validate() != nil {
				break
			}
			summary = fmt.Sprintf("Confirm actual Bullseye Lantern directional cone with %d known targets inside; no ignition.", len(d.Inside))
			g.pending = func() tea.Msg { return gmSavedMsg{service.DeclareBullseye(ctx, campaign, owner, d)} }
		case fields[1] == "tinderbox-fire" && len(fields) == 4 && s.Location != nil && s.TinderboxFireRevision != "":
			service, ok := service.(interface {
				DeclareTinderboxFire(context.Context, uuid.UUID, uuid.UUID, game.TinderboxFireRuling) error
			})
			if !ok {
				break
			}
			n, err := strconv.Atoi(fields[2])
			if err != nil || n < 1 || n > len(s.TinderboxFireChoices) {
				break
			}
			o := s.TinderboxFireChoices[n-1]
			d := game.TinderboxFireRuling{Actor: s.Actor, Location: *s.Location, Revision: s.TinderboxFireRevision, Target: o.ID, Fuel: fields[3]}
			if d.Validate() != nil {
				break
			}
			summary = fmt.Sprintf("Confirm actual ready %s fuel at %s; separate ignition required.", d.Fuel, o.Name)
			g.pending = func() tea.Msg { return gmSavedMsg{service.DeclareTinderboxFire(ctx, campaign, owner, d)} }
		case fields[1] == "oil-square" && len(fields) >= 4 && s.Location != nil && s.OilSquareRevision != "":
			service, ok := service.(interface {
				DeclareOilSquare(context.Context, uuid.UUID, uuid.UUID, game.OilSquareRuling) error
			})
			if !ok {
				break
			}
			feet, err := strconv.Atoi(fields[2])
			if err != nil || fields[3] != "current" && fields[3] != "step" {
				break
			}
			members := []uuid.UUID{}
			valid := true
			for _, arg := range fields[4:] {
				id, err := uuid.Parse(arg)
				if err != nil {
					valid = false
					break
				}
				members = append(members, id)
			}
			if !valid {
				break
			}
			level := true
			d := game.OilSquareRuling{Actor: s.Actor, Location: *s.Location, Revision: s.OilSquareRevision, Square: s.OilSquareID, Distance: &feet, Level: &level, Size: 5, Members: members, Step: fields[3] == "step"}
			if d.Validate() != nil {
				break
			}
			summary = fmt.Sprintf("Confirm actual level 5-foot Oil square, %d feet, %s membership of %d known creatures", feet, fields[3], len(members))
			g.pending = func() tea.Msg { return gmSavedMsg{service.DeclareOilSquare(ctx, campaign, owner, d)} }
		case fields[1] == "between" && len(fields) >= 3 && len(fields) <= 5 && s.Location != nil && s.BetweenRevision != "":
			service, ok := service.(interface {
				DeclareCreatureBetween(context.Context, uuid.UUID, uuid.UUID, game.CreatureBetween) error
			})
			if !ok {
				break
			}
			d := game.CreatureBetween{Actor: s.Actor, Location: *s.Location, Revision: s.BetweenRevision}
			if text, ok := betweenRuling(&d, s.BetweenCreatures, fields[2:]); ok && d.Validate() == nil {
				summary = text
				g.pending = func() tea.Msg { return gmSavedMsg{service.DeclareCreatureBetween(ctx, campaign, owner, d)} }
			}
		case fields[1] == "dimension-door" && (len(fields) == 6 || len(fields) == 11) && s.Location != nil && s.DimensionDoor != nil && s.DimensionDoor.Revision != "":
			svc, ok := service.(interface {
				DeclareDimensionDoor(context.Context, uuid.UUID, uuid.UUID, srd521.DimensionDoorRuling) (uuid.UUID, error)
			})
			if !ok {
				break
			}
			d := s.DimensionDoor
			dest, ok := doorNumber(fields[2], len(d.Destinations))
			offset := doorVector(fields[4])
			free, fill, good := doorArrival(fields[5])
			if !ok || offset == nil || !good {
				break
			}
			offer := srd521.DimensionDoorRuling{Actor: s.Actor, Origin: *s.Location, Arrival: d.Destinations[dest].ID, Revision: d.Revision, Mode: fields[3], Offset: offset, Free: free, Fill: fill}
			if len(fields) == 11 {
				member, ok := doorNumber(fields[6], len(d.Companions))
				there, valid := doorNumber(fields[8], len(d.Destinations))
				free, fill, good := doorArrival(fields[10])
				if !ok || !valid || !good {
					break
				}
				offer.Companion = &srd521.DimensionDoorCompanion{Actor: d.Companions[member].ID, Arrival: d.Destinations[there].ID, FromCaster: doorVector(fields[7]), FromArrival: doorVector(fields[9]), Free: free, Fill: fill}
			}
			if !offer.Valid() {
				break
			}
			summary = fmt.Sprintf("Record independently surveyed point %s at %v (east, north, up feet). A proposed companion must accept independently before casting.", d.Destinations[dest].Name, *offset)
			g.pending = func() tea.Msg {
				_, err := svc.DeclareDimensionDoor(ctx, campaign, owner, offer)
				return gmSavedMsg{err}
			}
		case fields[1] == "dimension-consent" && len(fields) == 4 && s.DimensionDoor != nil:
			svc, ok := service.(interface {
				ConsentDimensionDoor(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, uuid.UUID, bool) error
			})
			if !ok {
				break
			}
			index, ok := doorNumber(fields[2], len(s.DimensionDoor.Incoming))
			if !ok || fields[3] != "accept" && fields[3] != "decline" {
				break
			}
			x := s.DimensionDoor.Incoming[index]
			willing := fields[3] == "accept"
			summary = fmt.Sprintf("As %s, %s %s's exact offer to arrive at %s.", s.Name, fields[3], x.Label, x.Arrival)
			g.pending = func() tea.Msg {
				return gmSavedMsg{svc.ConsentDimensionDoor(ctx, campaign, owner, s.Actor, x.Caster, x.ID, willing)}
			}
		case fields[1] == "flaming-sphere" && len(fields) >= 3 && s.Location != nil && s.FlamingSphereRevision != "":
			service, ok := service.(interface {
				DeclareFlamingSphere(context.Context, uuid.UUID, uuid.UUID, game.FlamingSphereRuling) error
			})
			if !ok {
				break
			}
			feet, err := strconv.Atoi(fields[2])
			if err != nil {
				break
			}
			yes := true
			d := game.FlamingSphereRuling{Actor: s.Actor, Location: *s.Location, Revision: s.FlamingSphereRevision, Distance: &feet, Diameter: 5, Ground: &yes, Unoccupied: &yes, ClearPath: &yes, Contacts: []uuid.UUID{}, LightTargets: []game.SphereLightTarget{}}
			valid := true
			for _, a := range fields[3:] {
				if raw, ok := strings.CutPrefix(a, "contact="); ok {
					n, err := strconv.Atoi(raw)
					if err != nil || n < 1 || n > len(s.FlamingSphereObjects) {
						valid = false
						break
					}
					d.Contacts = append(d.Contacts, s.FlamingSphereObjects[n-1].ID)
					continue
				}
				if raw, ok := strings.CutPrefix(a, "light="); ok {
					idx, dist, sep := strings.Cut(raw, ":")
					n, err := strconv.Atoi(idx)
					f, derr := strconv.Atoi(dist)
					if !sep || err != nil || derr != nil || n < 1 || n > len(s.FlamingSphereTargets) {
						valid = false
						break
					}
					d.LightTargets = append(d.LightTargets, game.SphereLightTarget{ID: s.FlamingSphereTargets[n-1].ID, Distance: f})
					continue
				}
				valid = false
				break
			}
			if !valid || d.Validate() != nil {
				break
			}
			summary = fmt.Sprintf("Rule on actual empty ground and clear path, 5-foot-diameter stationary sphere %d feet away, %d touching objects and %d point-relative light distances.", feet, len(d.Contacts), len(d.LightTargets))
			g.pending = func() tea.Msg { return gmSavedMsg{service.DeclareFlamingSphere(ctx, campaign, owner, d)} }
		case fields[1] == "ice" && len(fields) == 4 && s.Location != nil && s.IceRevision != "":
			movement, ok := service.(interface {
				DeclareMovementStep(context.Context, uuid.UUID, uuid.UUID, game.MovementRuling) error
			})
			if !ok {
				break
			}
			kind := map[string]string{"step": combat.EncounterMove, "approach": combat.EncounterApproach, "retreat": combat.EncounterRetreat}[fields[3]]
			d := game.MovementRuling{Actor: s.Actor, Location: *s.Location, Revision: s.IceRevision, Mode: "walk", Check: "not-required", Ice: fields[2], IceStepKind: kind}
			if d.Validate() != nil || s.IceOccupied && (d.Ice != "stay" && d.Ice != "leave") || !s.IceOccupied && (d.Ice != "enter" && (!s.IceTracked || d.Ice != "outside")) {
				break
			}
			summary = fmt.Sprintf("Known ice transition %s on next five-foot %s; first entry on turn or own turn start DC 10 Dexterity save, failure Prone", d.Ice, fields[3])
			g.pending = func() tea.Msg { return gmSavedMsg{movement.DeclareMovementStep(ctx, campaign, owner, d)} }
		case fields[1] == "movement" && len(fields) == 4 && s.Location != nil && s.MovementRevision != "":
			movement, ok := service.(interface {
				DeclareMovementStep(context.Context, uuid.UUID, uuid.UUID, game.MovementRuling) error
			})
			if !ok {
				break
			}
			d := game.MovementRuling{Actor: s.Actor, Location: *s.Location, Revision: s.MovementRevision, Mode: fields[2], Check: fields[3]}
			if d.Validate() != nil {
				break
			}
			summary = fmt.Sprintf("Next %d-foot %s step, check %s", d.StepFeet(), d.Mode, d.Check)
			if d.Mode == "acrobatic-wall" || d.Mode == "acrobatic-liquid" {
				summary += ". The crossing ends on safe ground."
			}
			g.pending = func() tea.Msg { return gmSavedMsg{movement.DeclareMovementStep(ctx, campaign, owner, d)} }
		case (fields[1] == "teleport" && (len(fields) == 3 || len(fields) == 4) || fields[1] == "large-room" && len(fields) == 3 && (fields[2] == "yes" || fields[2] == "no")) && s.Location != nil:
			space, ok := service.(interface {
				DeclareSpace(context.Context, uuid.UUID, uuid.UUID, game.SpaceRuling) error
			})
			if !ok {
				break
			}
			d := game.SpaceRuling{Actor: s.Actor, Location: *s.Location}
			if fields[1] == "large-room" {
				room := fields[2] == "yes"
				d.Room = &room
				summary = fmt.Sprintf("Room for %s to become Large where they stand: %s", s.Name, fields[2])
			} else {
				feet := make([]int, len(fields)-2)
				var err error
				for i := range feet {
					if feet[i], err = strconv.Atoi(fields[i+2]); err != nil {
						break
					}
				}
				if err != nil {
					break
				}
				d.Teleport = &game.TeleportDestination{Distance: feet[0]}
				summary = fmt.Sprintf("A free space %s can see, %d feet away", s.Name, feet[0])
				if len(feet) == 2 {
					d.Teleport.Foe = &feet[1]
					summary += fmt.Sprintf(" and %d feet from the foe", feet[1])
				}
			}
			if _, _, reason := d.Fact(); reason != "" {
				summary = ""
				break
			}
			g.pending = func() tea.Msg { return gmSavedMsg{space.DeclareSpace(ctx, campaign, owner, d)} }
		case (fields[1] == "fall" || fields[1] == "fly-height") && len(fields) == 4:
			feet, err := strconv.Atoi(fields[2])
			if err != nil {
				break
			}
			no := false
			d := game.DeclaredFall{HeightFeet: &feet, Landing: fields[3], Flying: &no, OntoCreature: &no, FallPrevention: &no}
			if d.Validate() != nil {
				break
			}
			summary = fmt.Sprintf("Fall %d feet onto %s, no flight, creature or fall prevention", feet, d.Landing)
			if fields[1] == "fly-height" {
				flying := true
				d.Flying = &flying
				summary = fmt.Sprintf("Record Fly height of %d feet above %s. Zero means grounded", feet, d.Landing)
			}
			g.pending = func() tea.Msg {
				_, err := service.DeclareFall(ctx, campaign, owner, s.Actor, d)
				return gmSavedMsg{err}
			}
		}
		if g.pending == nil {
			a.systemSay(gmHelp)
		} else {
			a.systemSay("Review for " + s.Name + ": " + summary + ". Adds a history turn and closes any open Tactical Mind window. /confirm-gm or /cancel-gm.")
		}
		return nil, true
	}
	return nil, false
}
