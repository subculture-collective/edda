package tui

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const foeRulingHelp = "/gm foes [STAT-BLOCK] (list disclosed creatures, stat blocks and the budget) · /gm foe-name EXACT NAME (disclose a creature; then /confirm-gm) · /gm foe NUMBER STAT-BLOCK FEET none|half|three-quarters bright|dim visible-clear [fresh-uninjured], or /gm foe-withdraw NUMBER (then /confirm-gm)"

type foeRulingEngine interface {
	PreviewBanditDisclosure(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) (*game.BanditDisclosureChoice, error)
	ConfirmBanditDisclosure(context.Context, uuid.UUID, uuid.UUID, game.BanditDisclosureDeclaration) error
	ListBanditAdmissions(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) (*game.BanditAdmissionScene, error)
	SetBanditAdmission(context.Context, uuid.UUID, uuid.UUID, game.BanditAdmissionDeclaration) error
}

type gmFoesMsg struct {
	campaign uuid.UUID
	view     *game.BanditAdmissionScene
	err      error
}

type gmFoeNameMsg struct {
	campaign uuid.UUID
	choice   *game.BanditDisclosureChoice
	err      error
}

type gmFoeSavedMsg struct{ err error }

// gmFoes prepares the owner's initiative ruling (docs/gm-rulings.md) for the
// character the current scene belongs to.
func (a *App) gmFoes(ctx context.Context, campaign, owner uuid.UUID, scenes gmEngine, input string, fields []string) tea.Cmd {
	g := &a.records.gm
	service, ok := a.engine.(foeRulingEngine)
	if !ok {
		a.systemSay("Foe rulings are unavailable.")
		return nil
	}
	switch {
	case fields[1] == "foes" && len(fields) <= 3:
		statBlock := ""
		if len(fields) == 3 {
			statBlock = fields[2]
			if !slices.Contains(game.RuledFoeSlugs(), statBlock) {
				a.systemSay("Unknown stat block. Choose one of: " + strings.Join(game.RuledFoeSlugs(), ", ") + ".")
				return nil
			}
		}
		g.foes = nil
		a.turnBusy = true
		return func() tea.Msg {
			scene, err := scenes.RulingScene(ctx, campaign, owner, uuid.Nil)
			if err != nil {
				return gmFoesMsg{campaign: campaign, err: err}
			}
			v, err := service.ListBanditAdmissions(ctx, campaign, owner, scene.Actor, statBlock)
			return gmFoesMsg{campaign, v, err}
		}
	case fields[1] == "foe-name":
		_, name, _ := strings.Cut(input, "foe-name")
		if name = strings.TrimSpace(name); !game.ValidBanditDisclosureName(name) {
			break
		}
		a.turnBusy = true
		return func() tea.Msg {
			scene, err := scenes.RulingScene(ctx, campaign, owner, uuid.Nil)
			if err != nil {
				return gmFoeNameMsg{campaign: campaign, err: err}
			}
			q, err := service.PreviewBanditDisclosure(ctx, campaign, owner, scene.Actor, name)
			return gmFoeNameMsg{campaign, q, err}
		}
	case fields[1] == "foe" && (len(fields) == 8 || len(fields) == 9) || fields[1] == "foe-withdraw" && len(fields) == 3:
		if g.foes == nil {
			a.systemSay("List the creatures with /gm foes first.")
			return nil
		}
		n, err := strconv.Atoi(fields[2])
		if err != nil || n < 1 || n > len(g.foes.Candidates) {
			a.systemSay("Choose a creature number from /gm foes.")
			return nil
		}
		q := g.foes.Candidates[n-1]
		admit := fields[1] == "foe"
		d := game.BanditAdmissionDeclaration{ActorID: g.foes.ActorID, LocationID: g.foes.LocationID, NPCID: q.ID, Revision: q.Revision, Admit: &admit}
		summary := "Withdraw " + q.Name + " from the next fight."
		if admit {
			feet, err := strconv.Atoi(fields[4])
			fresh := len(fields) == 9 && fields[8] == "fresh-uninjured"
			if err != nil || fields[7] != "visible-clear" || len(fields) == 9 && !fresh || fresh != q.NeedsFreshAttestation {
				break
			}
			yes := true
			d.StatBlock, d.Distance, d.Cover, d.Light = fields[3], &feet, fields[5], fields[6]
			d.Visible, d.ClearGround, d.Obscurement = &yes, &yes, "none"
			if fresh {
				d.FreshUninjured = &yes
			}
			summary = fmt.Sprintf("Admit %s as %s at %d feet with %s cover and %s light: visible, unobscured, clear ground path.", q.Name, d.StatBlock, feet, d.Cover, d.Light)
			if fresh {
				summary += " Confirmed fresh and uninjured."
			}
		}
		if !d.Valid() {
			break
		}
		g.pending = func() tea.Msg { return gmFoeSavedMsg{service.SetBanditAdmission(ctx, campaign, owner, d)} }
		a.systemSay(summary + " This does not start an encounter. /confirm-gm or /cancel-gm.")
		return nil
	}
	a.systemSay(foeRulingHelp)
	return nil
}

func (a *App) gmFoesListed(m gmFoesMsg) {
	if m.campaign != db.FromPgUUID(a.campaign.ID) {
		return
	}
	a.turnBusy = false
	if m.err != nil || m.view == nil {
		a.systemSay("Foe rulings are unavailable for this character right now.")
		return
	}
	a.records.gm.foes = m.view
	v := m.view
	var text strings.Builder
	for i, c := range v.Candidates {
		state := "not admitted"
		if c.Admitted {
			state = "admitted as " + c.StatBlock
		}
		if c.NeedsFreshAttestation {
			state += ", needs fresh-uninjured"
		}
		fmt.Fprintf(&text, "%d. %s (%s). ", i+1, c.Name, state)
	}
	if len(v.Candidates) == 0 {
		text.WriteString("No disclosed creature is available. ")
	}
	text.WriteString("Stat blocks: ")
	for _, b := range v.StatBlocks {
		fmt.Fprintf(&text, "%s (CR %s, %d XP), ", b.Slug, b.CR, b.XP)
	}
	fmt.Fprintf(&text, "admitted now: %d XP. Budget for one level %d character: low %d, moderate %d, high %d XP. ",
		v.AdmittedXP, v.Level, v.Budget.Low, v.Budget.Moderate, v.Budget.High)
	a.systemSay(text.String() + foeRulingHelp)
}

func (a *App) gmFoeNamed(ctx context.Context, m gmFoeNameMsg) {
	if m.campaign != db.FromPgUUID(a.campaign.ID) {
		return
	}
	a.turnBusy = false
	service, ok := a.engine.(foeRulingEngine)
	if !ok || m.err != nil || m.choice == nil {
		a.systemSay("No exact eligible name could be reviewed here. Nothing was submitted.")
		return
	}
	if m.choice.Disclosed {
		a.systemSay("This exact name is already disclosed here. Use /gm foes.")
		return
	}
	owner := a.records.gm.owner
	q := *m.choice
	d := game.BanditDisclosureDeclaration{ActorID: q.ActorID, LocationID: q.LocationID, Name: q.Name, Revision: q.Revision}
	a.records.gm.pending = func() tea.Msg { return gmFoeSavedMsg{service.ConfirmBanditDisclosure(ctx, m.campaign, owner, d)} }
	a.systemSay("Share only the name " + q.Name + " in the player log. This does not admit the creature. /confirm-gm or /cancel-gm.")
}
