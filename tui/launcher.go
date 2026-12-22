// Package tui – launcher model.
package tui

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/jackc/pgx/v5/pgtype"

	"git.subcult.tv/subculture-collective/edda/internal/bootstrap"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"git.subcult.tv/subculture-collective/edda/internal/world"
	"git.subcult.tv/subculture-collective/edda/tui/campaign"
	"git.subcult.tv/subculture-collective/edda/tui/styles"
)

// bootstrapDoneMsg carries the result of the DB bootstrap step.
type bootstrapDoneMsg struct {
	result bootstrap.Result
	err    error
}

// proposalsGeneratedMsg carries generated campaign proposals.
type proposalsGeneratedMsg struct {
	proposals []world.CampaignProposal
	err       error
}

// campaignNamedMsg carries a generated campaign name.
type campaignNamedMsg struct {
	name string
	err  error
}

// campaignLoadedMsg is sent after a campaign has been loaded in the engine.
type campaignLoadedMsg struct {
	c   statedb.Campaign
	err error
	// unnamed is a character to name before play, or nil.
	unnamed *statedb.PlayerCharacter
}

// characterRenameDoneMsg is sent after a chosen character name has been saved.
type characterRenameDoneMsg struct {
	c   statedb.Campaign
	err error
}

// launcherState is the internal phase of the Launcher model.
type launcherState int

const (
	launcherLoading launcherState = iota
	launcherSelecting
	launcherChooseMethod
	launcherInterviewing
	launcherAttributes
	launcherGeneratingProposals
	launcherProposals
	launcherGeneratingName
	launcherCharMethod
	launcherCharInterview
	launcherCharForm
	launcherConfirmation
	launcherWorldBuilding
	launcherLoadingCampaign
	launcherRenameCharacter
)

// Launcher is the root Bubble Tea model during start-up and campaign creation.
type Launcher struct {
	cfg      config.Config
	ctx      context.Context
	engine   engine.GameEngine
	queries  statedb.Querier
	provider llm.Provider
	logBuf   *logging.RingBuffer

	user  statedb.User
	state launcherState
	view  View

	campaignProfile  *world.CampaignProfile
	characterProfile *world.CharacterProfile
	proposalAttrs    campaign.AttributesReadyMsg
	campaignName     string
	campaignSummary  string
	openingScene     *world.SceneResult
	// renaming is the loaded campaign and unnamed character the player is
	// being asked to name.
	renaming campaignLoadedMsg

	spinner spinner.Model
	errMsg  string
	// errorOpen shows the whole of an error the banner cut short.
	errorOpen bool
	errorView viewport.Model
	width     int
	height    int
}

// LauncherOption configures the Launcher.
type LauncherOption func(*Launcher)

// WithLogBuffer attaches a RingBuffer so the log panel can display entries.
func WithLogBuffer(buf *logging.RingBuffer) LauncherOption {
	return func(l *Launcher) { l.logBuf = buf }
}

// WithLLMProvider attaches the LLM provider used by the creation wizard.
func WithLLMProvider(provider llm.Provider) LauncherOption {
	return func(l *Launcher) { l.provider = provider }
}

// NewLauncher creates the Launcher model.
func NewLauncher(cfg config.Config, ctx context.Context, queries statedb.Querier) Launcher {
	return NewLauncherWithEngine(cfg, ctx, queries, nil)
}

// NewLauncherWithEngine creates the Launcher model with a game engine dependency.
func NewLauncherWithEngine(cfg config.Config, ctx context.Context, queries statedb.Querier, gameEngine engine.GameEngine, opts ...LauncherOption) Launcher {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(styles.ColorAccent)

	l := Launcher{
		cfg:     cfg,
		ctx:     ctx,
		engine:  gameEngine,
		queries: queries,
		state:   launcherLoading,
		spinner: sp,
	}
	for _, opt := range opts {
		opt(&l)
	}
	return l
}

func (l Launcher) logger() *slog.Logger {
	return slog.Default().WithGroup("launcher")
}

// failure logs err and returns the text to show for it. An error can name hosts,
// tables and credentials, so the screen only says what failed and where the
// detail is.
func (l Launcher) failure(what string, err error, keyvals ...any) string {
	l.logger().Error(what, append(keyvals, "error", logging.Redact(err.Error()))...)
	return what + ". " + campaign.LogHint()
}

// renameFailure is failure for a rename, whose refusals the player may see.
func (l Launcher) renameFailure(c statedb.Campaign, err error) string {
	const what = "Rename character failed"
	text := l.failure(what, err, "campaign_id", dbutil.FromPgtype(c.ID))
	for _, refusal := range []error{domain.ErrCharacterNameRequired, domain.ErrCharacterNameTooLong, world.ErrCharacterNotFound} {
		if errors.Is(err, refusal) {
			return what + ": " + refusal.Error()
		}
	}
	return text
}

// Init implements tea.Model.
func (l Launcher) Init() tea.Cmd {
	return tea.Batch(l.spinner.Tick, l.runBootstrap())
}

// Update implements tea.Model.
func (l Launcher) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if next, handled := l.updateErrorDetails(msg); handled {
		return next, nil
	}
	model, cmd := l.update(msg)
	if next, ok := model.(Launcher); ok && next.errMsg != l.errMsg {
		next.errorOpen = false // it was open for another error
		return next, cmd
	}
	return model, cmd
}

func (l Launcher) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		l.width = msg.Width
		l.height = msg.Height
		if l.view != nil {
			l.sizeView(l.view)
		}
		if l.errorOpen {
			l.layoutErrorDetails()
		}
		return l, nil

	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return l, tea.Quit
		}

	case spinner.TickMsg:
		if l.usesRootSpinner() {
			var cmd tea.Cmd
			l.spinner, cmd = l.spinner.Update(msg)
			return l, cmd
		}

	case bootstrapDoneMsg:
		if msg.err != nil {
			l.errMsg = l.failure("Bootstrap failed", msg.err)
			l.state = launcherLoading
			l.view = nil
			return l, nil
		}
		l.user = msg.result.User
		l.logger().Info("bootstrap complete", "campaigns", len(msg.result.Campaigns), "user", msg.result.User.Name)
		picker := campaign.NewPicker(msg.result.Campaigns)
		return l.activateView(launcherSelecting, &picker)

	case campaign.SelectedMsg:
		l.errMsg = ""
		l.openingScene = nil
		l.logger().Info("loading existing campaign", "campaign_id", dbutil.FromPgtype(msg.Campaign.ID), "campaign", msg.Campaign.Name)
		l.state = launcherLoadingCampaign
		l.view = nil
		return l, tea.Batch(l.spinner.Tick, l.runLoadCampaign(msg.Campaign))

	case campaign.NewCampaignMsg:
		l.resetCreationState()
		l.errMsg = ""
		l.logger().Info("starting new campaign wizard")
		method := campaign.NewMethodModel()
		return l.activateView(launcherChooseMethod, &method)

	case campaign.MethodChosenMsg:
		l.errMsg = ""
		l.logger().Info("campaign creation method chosen", "method", creationMethodLabel(msg.Method))
		switch msg.Method {
		case campaign.MethodDescribe:
			if l.provider == nil {
				return l.showError("LLM provider unavailable")
			}
			iv := campaign.NewInterviewModel(l.ctx, l.provider)
			return l.activateView(launcherInterviewing, &iv)
		case campaign.MethodAttributes:
			attrs := campaign.NewAttributesModelWithValues(l.proposalAttrs.Genre, l.proposalAttrs.SettingStyle, l.proposalAttrs.Tone)
			return l.activateView(launcherAttributes, &attrs)
		}

	case campaign.ProfileReadyMsg:
		profile := msg.Profile
		l.campaignProfile = &profile
		l.campaignSummary = summarizeCampaignProfile(profile)
		l.state = launcherGeneratingName
		l.view = nil
		return l, tea.Batch(l.spinner.Tick, l.runGenerateCampaignName(&profile))

	case campaignNamedMsg:
		if msg.err != nil {
			l.errMsg = l.failure("Generate campaign name failed", msg.err)
			method := campaign.NewMethodModel()
			return l.activateView(launcherChooseMethod, &method)
		}
		l.campaignName = msg.name
		l.errMsg = ""
		charMethod := campaign.NewCharMethodModel()
		return l.activateView(launcherCharMethod, &charMethod)

	case campaign.AttributesReadyMsg:
		if l.provider == nil {
			return l.showError("LLM provider unavailable")
		}
		l.proposalAttrs = msg
		l.logger().Info("generating campaign proposals", "genre", msg.Genre, "setting_style", msg.SettingStyle, "tone", msg.Tone)
		l.errMsg = ""
		l.state = launcherGeneratingProposals
		l.view = nil
		return l, tea.Batch(l.spinner.Tick, l.runGenerateProposals(msg))

	case proposalsGeneratedMsg:
		if msg.err != nil {
			// The attributes view shows this error itself, where it can scroll.
			// A launcher banner would print it a second time.
			l.errMsg = ""
			text := l.failure("Generate proposals failed", msg.err,
				"genre", l.proposalAttrs.Genre,
				"setting_style", l.proposalAttrs.SettingStyle,
				"tone", l.proposalAttrs.Tone,
			)
			attrs := campaign.NewAttributesModelWithState(l.proposalAttrs.Genre, l.proposalAttrs.SettingStyle, l.proposalAttrs.Tone, text)
			return l.activateView(launcherAttributes, &attrs)
		}
		l.errMsg = ""
		l.logger().Info("campaign proposals generated", "count", len(msg.proposals))
		proposals := campaign.NewProposalsModel(msg.proposals)
		return l.activateView(launcherProposals, &proposals)

	case campaign.ProposalSelectedMsg:
		proposal := msg.Proposal
		l.campaignProfile = &proposal.Profile
		l.campaignName = proposal.Name
		l.campaignSummary = proposal.Summary
		l.errMsg = ""
		l.logger().Info("campaign proposal selected", "campaign", proposal.Name)
		charMethod := campaign.NewCharMethodModel()
		return l.activateView(launcherCharMethod, &charMethod)

	case campaign.CharMethodChosenMsg:
		l.errMsg = ""
		switch msg.Method {
		case campaign.MethodDescribe:
			if l.provider == nil {
				return l.showError("LLM provider unavailable")
			}
			if l.campaignProfile == nil {
				l.errMsg = "Campaign profile missing"
				method := campaign.NewMethodModel()
				return l.activateView(launcherChooseMethod, &method)
			}
			iv := campaign.NewCharInterviewModel(l.ctx, l.provider, l.campaignProfile)
			return l.activateView(launcherCharInterview, &iv)
		case campaign.MethodAttributes:
			form := campaign.NewCharFormModel()
			return l.activateView(launcherCharForm, &form)
		}

	case campaign.CharacterReadyMsg:
		profile := msg.Profile
		l.characterProfile = &profile
		if l.campaignProfile == nil {
			l.errMsg = "Campaign profile missing"
			method := campaign.NewMethodModel()
			return l.activateView(launcherChooseMethod, &method)
		}
		confirm := campaign.NewConfirmationModel(l.campaignName, l.campaignSummary, *l.campaignProfile, profile)
		return l.activateView(launcherConfirmation, &confirm)

	case campaign.ChangeMsg:
		l.errMsg = ""
		charMethod := campaign.NewCharMethodModel()
		return l.activateView(launcherCharMethod, &charMethod)

	case campaign.ConfirmedMsg:
		if l.provider == nil {
			return l.showError("LLM provider unavailable")
		}
		l.errMsg = ""
		profile := msg.Profile
		characterProfile := msg.CharacterProfile
		l.campaignProfile = &profile
		l.characterProfile = &characterProfile
		l.campaignName = msg.Name
		l.campaignSummary = msg.Summary
		l.logger().Info("building new campaign world", "campaign", msg.Name)
		var rulesVersion domain.RulesVersion
		if characterProfile.RulesChoices != nil && characterProfile.RulesChoices.Choices != nil {
			rulesVersion = domain.RulesVersionSRD521
		}
		wb := campaign.NewWorldBuildModel(l.ctx, world.NewOrchestrator(l.provider, l.queries), world.OrchestratorInput{
			RulesVersion:     rulesVersion,
			Name:             msg.Name,
			Summary:          msg.Summary,
			Profile:          &profile,
			CharacterProfile: &characterProfile,
			UserID:           dbutil.FromPgtype(l.user.ID),
		})
		return l.activateView(launcherWorldBuilding, &wb)

	case campaign.WorldReadyMsg:
		l.errMsg = ""
		l.openingScene = msg.Result.Scene
		l.logger().Info("world build complete", "campaign_id", dbutil.FromPgtype(msg.Result.Campaign.ID), "campaign", msg.Result.Campaign.Name)
		l.state = launcherLoadingCampaign
		l.view = nil
		return l, tea.Batch(l.spinner.Tick, l.runLoadCampaign(msg.Result.Campaign))

	case campaign.WorldErrorMsg:
		return l.reloadPicker(l.failure("World building failed", msg.Err, "campaign", l.campaignName))

	case campaign.BackMsg:
		return l.handleBack()

	case campaignLoadedMsg:
		if msg.err != nil {
			return l.reloadPicker(l.failure("Load campaign failed", msg.err, "campaign_id", dbutil.FromPgtype(msg.c.ID)))
		}
		if msg.unnamed != nil {
			l.errMsg = ""
			l.renaming = msg
			rename := campaign.NewRenameModel(msg.unnamed.Description.String)
			return l.activateView(launcherRenameCharacter, &rename)
		}
		return l.transitionToApp(msg.c, l.openingScene)

	case campaign.CharacterRenamedMsg:
		if l.state != launcherRenameCharacter {
			return l, nil
		}
		l.state = launcherLoadingCampaign
		l.view = nil
		return l, tea.Batch(l.spinner.Tick, l.runRenameCharacter(l.renaming.c, l.renaming.unnamed.ID, msg.Name))

	case characterRenameDoneMsg:
		if msg.err != nil {
			return l.reloadPicker(l.renameFailure(msg.c, msg.err))
		}
		return l, l.runLoadCampaign(msg.c)
	}

	if l.view != nil {
		updated, cmd := l.view.Update(msg)
		if next := normalizeLauncherView(updated); next != nil {
			l.sizeView(next)
			l.view = next
		}
		return l, cmd
	}

	return l, nil
}

// View implements tea.Model.
func (l Launcher) View() string {
	if l.errorOpen {
		return l.errorDetails()
	}
	switch l.state {
	case launcherLoading:
		if l.errMsg != "" {
			// There is no view under the banner, so it has the whole screen.
			banner, _ := l.errorBanner(l.height)
			return banner
		}
		return l.loadingView("Connecting to database…")
	case launcherGeneratingProposals:
		return l.loadingView("Drafting campaign proposals…")
	case launcherGeneratingName:
		return l.loadingView("Naming your campaign…")
	case launcherLoadingCampaign:
		return l.loadingView("Loading campaign…")
	}

	if l.view == nil {
		return ""
	}
	if l.errMsg == "" {
		return l.view.View()
	}
	banner, _ := l.errorBanner(l.bannerRows())
	return styles.JoinVertical(banner, l.view.View())
}

// bannerRows is the most rows the error banner takes above a view: a quarter of
// the terminal, from two to six. It is 0, for no limit, before the first resize.
func (l Launcher) bannerRows() int {
	if l.height <= 0 {
		return 0
	}
	return min(max(l.height/4, 2), 6)
}

// errorText is the launcher error wrapped to width columns. A width of 0 leaves
// it unwrapped.
func (l Launcher) errorText(width int) string {
	style := styles.StatusError
	if width > 0 {
		style = style.Width(width)
	}
	return style.Render("⚠  " + l.errMsg)
}

// errorBanner renders the launcher error in at most maxRows rows. A longer error
// is cut short, and the last row says how to read the rest.
func (l Launcher) errorBanner(maxRows int) (banner string, cut bool) {
	banner = l.errorText(l.width)
	if maxRows <= 0 || lipgloss.Height(banner) <= maxRows {
		return banner, false
	}
	hint := "… press ? for the full error"
	if l.width > 0 {
		hint = ansi.Truncate(hint, l.width, "…")
	}
	lines := strings.Split(banner, "\n")[:maxRows-1]
	return strings.Join(append(lines, styles.Muted.Render(hint)), "\n"), true
}

// errorIsCut reports whether the banner on screen leaves out part of the error.
func (l Launcher) errorIsCut() bool {
	if l.errMsg == "" {
		return false
	}
	rows := l.height
	if l.state != launcherLoading {
		if l.view == nil {
			return false // a loading screen, which has no banner
		}
		rows = l.bannerRows()
	}
	_, cut := l.errorBanner(rows)
	return cut
}

// updateErrorDetails opens, scrolls and closes the full error. It reports
// whether it used msg. While the full error is open it takes every key but
// Ctrl+C, so none reaches the hidden view.
func (l Launcher) updateErrorDetails(msg tea.Msg) (Launcher, bool) {
	switch msg := msg.(type) {
	case tea.MouseMsg:
		if !l.errorOpen {
			return l, false
		}
		l.errorView, _ = l.errorView.Update(msg)
		return l, true

	case tea.KeyMsg:
		if msg.Type == tea.KeyCtrlC {
			return l, false
		}
		if !l.errorOpen {
			// Only a cut banner offers "?", so otherwise the view gets it.
			if msg.String() != "?" || !l.errorIsCut() {
				return l, false
			}
			l.errorOpen = true
			l.errorView = viewport.New(0, 0)
			l.layoutErrorDetails()
			return l, true
		}
		switch msg.String() {
		case "?", "esc", "q":
			l.errorOpen = false
		case "up", "k", "down", "j", "pgup", "pgdown":
			l.errorView, _ = l.errorView.Update(msg)
		}
		return l, true
	}
	return l, false
}

// layoutErrorDetails wraps the full error to the box, above one row of help.
func (l *Launcher) layoutErrorDetails() {
	frame := styles.Container
	width := max(l.width-frame.GetHorizontalFrameSize(), 1)
	l.errorView.Width = width
	l.errorView.Height = max(l.height-frame.GetVerticalFrameSize()-1, 1)
	l.errorView.SetContent(l.errorText(width))
	l.errorView.SetYOffset(l.errorView.YOffset) // a taller box may need a smaller offset
}

// errorDetails renders the full error in place of the view.
func (l Launcher) errorDetails() string {
	hint := fmt.Sprintf("Esc: close · ↑/↓ PgUp/PgDn: scroll (%.0f%%)", l.errorView.ScrollPercent()*100)
	hint = styles.Muted.Render(ansi.Truncate(hint, l.errorView.Width, "…"))
	return styles.Frame(styles.Container, l.width, l.height).
		Render(l.errorView.View() + "\n" + hint)
}

// sizeView gives view the terminal size less the rows the error banner takes.
func (l Launcher) sizeView(view View) {
	height := l.height
	if l.errMsg != "" && height > 0 {
		banner, _ := l.errorBanner(l.bannerRows())
		height = max(height-lipgloss.Height(banner), 1)
	}
	view.SetSize(l.width, height)
}

// showError puts msg above the current view and makes room for it.
func (l Launcher) showError(msg string) (tea.Model, tea.Cmd) {
	l.errMsg = msg
	if l.view != nil {
		l.sizeView(l.view)
	}
	return l, nil
}

func (l Launcher) usesRootSpinner() bool {
	switch l.state {
	case launcherLoading, launcherGeneratingProposals, launcherGeneratingName, launcherLoadingCampaign:
		return true
	default:
		return false
	}
}

func (l Launcher) activateView(state launcherState, view View) (Launcher, tea.Cmd) {
	l.state = state
	l.view = view
	if view != nil {
		l.sizeView(view)
		return l, view.Init()
	}
	return l, nil
}

func (l Launcher) handleBack() (tea.Model, tea.Cmd) {
	l.errMsg = ""
	switch l.state {
	case launcherChooseMethod, launcherRenameCharacter:
		return l.reloadPicker("")
	case launcherInterviewing, launcherAttributes:
		method := campaign.NewMethodModel()
		return l.activateView(launcherChooseMethod, &method)
	case launcherProposals:
		attrs := campaign.NewAttributesModelWithValues(l.proposalAttrs.Genre, l.proposalAttrs.SettingStyle, l.proposalAttrs.Tone)
		return l.activateView(launcherAttributes, &attrs)
	case launcherCharMethod:
		method := campaign.NewMethodModel()
		return l.activateView(launcherChooseMethod, &method)
	case launcherCharInterview, launcherCharForm, launcherConfirmation:
		charMethod := campaign.NewCharMethodModel()
		return l.activateView(launcherCharMethod, &charMethod)
	default:
		return l, nil
	}
}

func (l Launcher) reloadPicker(errMsg string) (tea.Model, tea.Cmd) {
	l.errMsg = errMsg
	l.state = launcherLoading
	l.view = nil
	l.openingScene = nil
	return l, tea.Batch(l.spinner.Tick, l.runBootstrap())
}

func (l *Launcher) resetCreationState() {
	l.campaignProfile = nil
	l.characterProfile = nil
	l.proposalAttrs = campaign.AttributesReadyMsg{}
	l.campaignName = ""
	l.campaignSummary = ""
	l.openingScene = nil
}

// loadingView renders a centred spinner with a message.
func (l Launcher) loadingView(msg string) string {
	line := l.spinner.View() + "  " + styles.Body.Render(msg)
	if l.width > 0 && l.height > 0 {
		return styles.Place(l.width, l.height, line)
	}
	return line
}

// transitionToApp creates the main App model and returns it as the new model.
func (l Launcher) transitionToApp(c statedb.Campaign, scene *world.SceneResult) (tea.Model, tea.Cmd) {
	app := NewAppWithEngine(l.cfg, c, l.ctx, l.engine, l.logBuf)
	app.enableRulings(dbutil.FromPgtype(l.user.ID))
	// Bubble Tea reports the terminal size only at startup and on resize, so
	// the app has to take it from the launcher.
	app.resize(l.width, l.height)
	app.seedOpeningScene(scene)
	l.openingScene = nil
	// The CLI log panel supplies a single heartbeat for the session.
	if _, ok := app.engine.(recordsEngine); ok && l.logBuf != nil {
		live := startLiveRecords(app)
		return live, live.Init()
	}
	return app, app.Init()
}

// runBootstrap returns a tea.Cmd that runs the DB bootstrap asynchronously.
func (l Launcher) runBootstrap() tea.Cmd {
	ctx := l.ctx
	queries := l.queries
	return func() tea.Msg {
		result, err := bootstrap.Run(ctx, queries)
		return bootstrapDoneMsg{result: result, err: err}
	}
}

func (l Launcher) runGenerateProposals(attrs campaign.AttributesReadyMsg) tea.Cmd {
	ctx := l.ctx
	provider := l.provider
	return func() tea.Msg {
		generator := world.NewProposalGenerator(provider)
		proposals, err := generator.Generate(ctx, attrs.Genre, attrs.SettingStyle, attrs.Tone)
		return proposalsGeneratedMsg{proposals: proposals, err: err}
	}
}

func (l Launcher) runGenerateCampaignName(profile *world.CampaignProfile) tea.Cmd {
	ctx := l.ctx
	provider := l.provider
	return func() tea.Msg {
		name, err := world.GenerateCampaignName(ctx, provider, profile)
		return campaignNamedMsg{name: name, err: err}
	}
}

// runLoadCampaign returns a tea.Cmd that loads a campaign in the game engine
// before transitioning to the main app.
func (l Launcher) runLoadCampaign(c statedb.Campaign) tea.Cmd {
	ctx := l.ctx
	gameEngine := l.engine
	queries := l.queries
	logger := l.logger()
	return func() tea.Msg {
		if gameEngine != nil {
			if err := gameEngine.LoadCampaign(ctx, dbutil.FromPgtype(c.ID)); err != nil {
				return campaignLoadedMsg{c: c, err: err}
			}
		}
		if queries == nil {
			return campaignLoadedMsg{c: c}
		}
		unnamed, err := world.UnnamedCharacter(ctx, queries, c.ID)
		if err != nil {
			// The check only offers a repair, so its failure does not block play.
			logger.Warn("unnamed character check failed", "campaign_id", dbutil.FromPgtype(c.ID), "error", logging.Redact(err.Error()))
		}
		return campaignLoadedMsg{c: c, unnamed: unnamed}
	}
}

// runRenameCharacter returns a tea.Cmd that saves a character's new name.
func (l Launcher) runRenameCharacter(c statedb.Campaign, characterID pgtype.UUID, name string) tea.Cmd {
	ctx := l.ctx
	queries := l.queries
	return func() tea.Msg {
		return characterRenameDoneMsg{c: c, err: world.RenameCharacter(ctx, queries, c.ID, characterID, name)}
	}
}

func summarizeCampaignProfile(profile world.CampaignProfile) string {
	parts := make([]string, 0, 5)
	if profile.Tone != "" || profile.Genre != "" {
		parts = append(parts, strings.TrimSpace(profile.Tone+" "+profile.Genre))
	}
	if len(profile.Themes) > 0 {
		parts = append(parts, "themes of "+strings.Join(profile.Themes, ", "))
	}
	if profile.WorldType != "" {
		parts = append(parts, "set in a "+profile.WorldType+" world")
	}
	if profile.DangerLevel != "" {
		parts = append(parts, "with "+profile.DangerLevel+" danger")
	}
	if profile.PoliticalComplexity != "" {
		parts = append(parts, "and "+profile.PoliticalComplexity+" politics")
	}
	if len(parts) == 0 {
		return "A new adventure awaits."
	}
	return strings.TrimSpace(strings.Join(parts, " ")) + "."
}

func normalizeLauncherView(model tea.Model) View {
	switch v := model.(type) {
	case campaign.Picker:
		return &v
	case *campaign.Picker:
		return v
	case campaign.MethodModel:
		return &v
	case *campaign.MethodModel:
		return v
	case campaign.InterviewModel:
		return &v
	case *campaign.InterviewModel:
		return v
	case campaign.AttributesModel:
		return &v
	case *campaign.AttributesModel:
		return v
	case campaign.ProposalsModel:
		return &v
	case *campaign.ProposalsModel:
		return v
	case campaign.CharMethodModel:
		return &v
	case *campaign.CharMethodModel:
		return v
	case campaign.CharInterviewModel:
		return &v
	case *campaign.CharInterviewModel:
		return v
	case campaign.CharFormModel:
		return &v
	case *campaign.CharFormModel:
		return v
	case campaign.ConfirmationModel:
		return &v
	case *campaign.ConfirmationModel:
		return v
	case campaign.WorldBuildModel:
		return &v
	case *campaign.WorldBuildModel:
		return v
	case campaign.RenameModel:
		return &v
	case *campaign.RenameModel:
		return v
	default:
		return nil
	}
}

func creationMethodLabel(method campaign.CreationMethod) string {
	switch method {
	case campaign.MethodDescribe:
		return "describe"
	case campaign.MethodAttributes:
		return "attributes"
	default:
		return "unknown"
	}
}
