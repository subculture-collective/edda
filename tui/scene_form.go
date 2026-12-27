package tui

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"
)

const sceneFormHelp = "/gm scene [SPELL[:OPTION]|teleport-space|natures-sanctuary|wild-shape-wear:FORM|sleight-of-hand:TASK|divine-sense|company|bodies] [slot=LEVEL] [item=ITEM-ID] [from=CREATURE-ID] (what a spell asks about the scene, such as who stands in its area; wild-shape-wear is what a Beast form can wear, divine-sense is what a Paladin's Divine Sense finds, company is who spells and class features can reach outside a fight, and bodies whose remains; without a name, the spell you previewed last), then /gm answer NUMBER=ANSWER; NUMBER=ANSWER, or /gm ask [YOUR AIM] to have the storyteller answer"

const sceneAnswerHelp = "Answer with /gm answer NUMBER=ANSWER; NUMBER=ANSWER, such as /gm answer 1=1,2; 2=15. Several choices take commas, and none chooses nobody or leaves a question blank. A question you leave out keeps its present answer."

type sceneFormEngine interface {
	SceneForm(context.Context, uuid.UUID, uuid.UUID, game.SceneSubject) (*game.SceneForm, error)
	DeclareScene(context.Context, uuid.UUID, uuid.UUID, game.SceneRulingRequest) error
	AskScene(context.Context, uuid.UUID, uuid.UUID, game.SceneAskRequest) error
}

// gmAskedMsg says how it went when the storyteller was asked to answer a form.
type gmAskedMsg struct{ err error }

type gmSceneFormMsg struct {
	form *game.SceneForm
	err  error
}

// sceneCommand is the command that opens a subject's form.
func sceneCommand(s game.SceneSubject) string {
	command := "/gm scene " + s.Spell
	if s.Choice != "" {
		command += ":" + s.Choice
	}
	if s.SlotLevel > 0 {
		command += fmt.Sprintf(" slot=%d", s.SlotLevel)
	}
	if s.Item != uuid.Nil {
		command += " item=" + s.Item.String()
	}
	if s.From != uuid.Nil {
		command += " from=" + s.From.String()
	}
	return command
}

// sceneAsked remembers the scene question behind a preview and tells the owner
// when it is still open.
func (a *App) sceneAsked(p *game.ActionPreview) {
	g := &a.records.gm
	if g.owner == uuid.Nil || g.owner != db.FromPgUUID(a.campaign.CreatedBy) {
		return
	}
	g.asked = game.SceneSubject{}
	if p.SceneForm == nil {
		return
	}
	g.asked, g.form = p.SceneForm.SceneSubject, p.SceneForm
	if p.SceneForm.Needed && !p.Available {
		a.systemSay("As the campaign owner you can answer what this needs to know about the scene: /gm scene. " + askHelp(p.SceneForm))
	}
}

func playerDecides(form *game.SceneForm) bool {
	return slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return f.Player })
}

// askHelp says how to have the storyteller answer this form.
func askHelp(form *game.SceneForm) string {
	switch {
	case !slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return !f.Player }):
		return "The questions are yours alone: /gm answer NUMBER=ANSWER; NUMBER=ANSWER."
	case playerDecides(form):
		return "Or answer only the questions marked yours, and the storyteller answers the rest: /gm ask NUMBER=ANSWER; NUMBER=ANSWER."
	case form.Asks != "":
		return "Or have the storyteller answer: /gm ask, then " + strings.ToLower(form.Asks[:1]) + form.Asks[1:] + "."
	}
	return "Or have the storyteller answer: /gm ask, then what you are trying to do if you like."
}

// askStoryteller reads "/gm ask ..." and has the storyteller answer the form.
func (a *App) askStoryteller(ctx context.Context, campaign, owner uuid.UUID, input string) tea.Cmd {
	form := a.records.gm.form
	service, ok := a.engine.(sceneFormEngine)
	if !ok || form == nil {
		a.systemSay("Load the questions first with /gm scene.")
		return nil
	}
	text := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(input), "/gm")), "ask"))
	request := game.SceneAskRequest{SceneRulingRequest: game.SceneRulingRequest{SceneSubject: form.SceneSubject, Actor: form.Actor, Location: form.Location, Revision: form.Revision}}
	if playerDecides(form) && text != "" {
		if request.Values, ok = sceneAnswers(form, text); !ok {
			a.systemSay("Those answers don't fit the questions. " + askHelp(form))
			return nil
		}
	} else {
		request.Note = text
	}
	a.turnBusy = true
	a.systemSay("The storyteller is deciding…")
	return func() tea.Msg { return gmAskedMsg{service.AskScene(ctx, campaign, owner, request)} }
}

func (a *App) storytellerAnswered(err error) {
	a.turnBusy = false
	var refusal engine.RulingRefusal
	switch {
	case err == nil:
		a.records.gm.form = nil
		a.systemSay("The storyteller answered. Preview the action again.")
	case errors.As(err, &refusal):
		a.systemSay("Nothing was recorded. " + refusal.Reason)
	case errors.Is(err, engine.ErrSceneUnanswered):
		a.systemSay(engine.ErrSceneUnanswered.Error())
	case errors.Is(err, llm.ErrProviderRequired):
		a.systemSay(llm.ProviderRequiredMessage(err))
	default:
		a.systemSay("The storyteller's answer isn't confirmed. Check history, then load the questions again with /gm scene.")
	}
}

// gmSceneForm reads "/gm scene ..." and asks for that form.
func (a *App) gmSceneForm(ctx context.Context, campaign, owner uuid.UUID, args []string) tea.Cmd {
	service, ok := a.engine.(sceneFormEngine)
	subject := a.records.gm.asked
	if len(args) > 0 {
		subject = game.SceneSubject{}
		subject.Spell, subject.Choice, _ = strings.Cut(strings.ToLower(args[0]), ":")
	}
	for _, last := range []struct {
		prefix string
		id     *uuid.UUID
	}{{"from=", &subject.From}, {"item=", &subject.Item}} {
		if len(args) < 2 {
			break
		}
		if raw, named := strings.CutPrefix(args[len(args)-1], last.prefix); named {
			var err error
			*last.id, err = uuid.Parse(raw)
			ok = ok && err == nil
			args = args[:len(args)-1]
		}
	}
	if len(args) == 2 {
		level, isSlot := strings.CutPrefix(args[1], "slot=")
		n, err := strconv.Atoi(level)
		if !isSlot || err != nil || n < 1 || n > 9 {
			ok = false
		}
		subject.SlotLevel = n
	}
	if !ok || len(args) > 2 || subject.Spell == "" {
		a.systemSay("Use " + sceneFormHelp + ".")
		return nil
	}
	a.turnBusy = true
	return func() tea.Msg {
		form, err := service.SceneForm(ctx, campaign, owner, subject)
		return gmSceneFormMsg{form, err}
	}
}

// showSceneForm lists a form's questions and choices by number.
func (a *App) showSceneForm(m gmSceneFormMsg) {
	a.turnBusy = false
	g := &a.records.gm
	g.form = m.form
	if m.err != nil {
		a.systemSay("The scene is unavailable.")
		return
	}
	if m.form == nil {
		a.systemSay("That asks nothing about the scene here.")
		return
	}
	lines := []string{m.form.Title + ". " + m.form.Help}
	for i, f := range m.form.Fields {
		lines = append(lines, fmt.Sprintf("%d. %s", i+1, sceneQuestion(m.form, f)))
	}
	a.systemSay(strings.Join(append(lines, sceneAnswerHelp, askHelp(m.form)), "\n"))
}

func sceneQuestion(form *game.SceneForm, f game.SceneField) string {
	text := f.Label
	if f.Player {
		text += " (yours)"
	}
	switch f.Kind {
	case game.SceneNumber:
		text += fmt.Sprintf(" (%d to %d)", f.Min, f.Max)
	case game.SceneText:
		text += fmt.Sprintf(" (up to %d characters)", f.Max)
	case game.SceneOne:
		text += " (one of)"
	default:
		text += " (any of)"
	}
	if f.Within != "" {
		i := slices.IndexFunc(form.Fields, func(o game.SceneField) bool { return o.ID == f.Within })
		text += fmt.Sprintf(", among those chosen for %d", i+1)
	}
	if w := f.When; w != nil {
		i := slices.IndexFunc(form.Fields, func(o game.SceneField) bool { return o.ID == w.Field })
		j := slices.IndexFunc(form.Fields[max(i, 0)].Options, func(o game.SceneOption) bool { return o.ID == w.Option })
		text += fmt.Sprintf(", if you choose %d for %d", j+1, i+1)
	}
	if f.Kind == game.SceneMany || f.Kind == game.SceneOne {
		text += ":"
		for i, o := range f.Options {
			text += fmt.Sprintf(" %d %s", i+1, o.Label)
			if o.Detail != "" {
				text += " (" + o.Detail + ")"
			}
			text += ","
		}
		if len(f.Options) == 0 {
			text += " nobody is near enough"
		}
		text = strings.TrimSuffix(text, ",")
	}
	if len(f.Value) > 0 {
		text += ". Now: " + sceneSaid(f, f.Value)
	}
	return text + "."
}

// sceneSaid is an answer in words.
func sceneSaid(f game.SceneField, values []string) string {
	said := []string{}
	for _, v := range values {
		if i := slices.IndexFunc(f.Options, func(o game.SceneOption) bool { return o.ID == v }); i >= 0 {
			v = f.Options[i].Label
		}
		said = append(said, v)
	}
	if len(said) == 0 {
		return "none"
	}
	return strings.Join(said, ", ")
}

// sceneAnswers reads "1=1,2; 3=some words". What it doesn't name keeps its
// present answer.
func sceneAnswers(form *game.SceneForm, text string) (game.SceneAnswers, bool) {
	given := map[int]string{}
	last := -1
	for _, part := range strings.Split(text, ";") {
		number, answer, named := strings.Cut(part, "=")
		n, err := strconv.Atoi(strings.TrimSpace(number))
		switch {
		case named && err == nil && n >= 1 && n <= len(form.Fields):
			if _, twice := given[n-1]; twice {
				return nil, false
			}
			last = n - 1
			given[last] = strings.TrimSpace(answer)
		case last >= 0 && form.Fields[last].Kind == game.SceneText:
			// A semicolon inside a sentence.
			given[last] += ";" + part
		default:
			return nil, false
		}
	}
	values := game.SceneAnswers{}
	for i, f := range form.Fields {
		answer, answered := given[i]
		values[f.ID] = slices.Clone(f.Value)
		switch {
		case !answered:
		case answer == "" || f.Kind != game.SceneText && strings.EqualFold(answer, "none"):
			values[f.ID] = []string{}
		case f.Kind == game.SceneMany || f.Kind == game.SceneOne:
			values[f.ID] = []string{}
			for _, raw := range strings.Split(answer, ",") {
				n, err := strconv.Atoi(strings.TrimSpace(raw))
				if err != nil || n < 1 || n > len(f.Options) {
					return nil, false
				}
				values[f.ID] = append(values[f.ID], f.Options[n-1].ID)
			}
		default:
			values[f.ID] = []string{answer}
		}
		if f.Within != "" {
			values[f.ID] = slices.DeleteFunc(values[f.ID], func(v string) bool { return !slices.Contains(values[f.Within], v) })
		}
		if f.When != nil && !slices.Contains(values[f.When.Field], f.When.Option) {
			values[f.ID] = nil
		}
	}
	return values, true
}

// answerSceneForm reads "/gm answer ..." and holds the ruling for /confirm-gm.
func (a *App) answerSceneForm(ctx context.Context, campaign, owner uuid.UUID, input string) {
	g := &a.records.gm
	service, ok := a.engine.(sceneFormEngine)
	if !ok || g.form == nil {
		a.systemSay("Load the questions first with /gm scene.")
		return
	}
	form := g.form
	values, ok := sceneAnswers(form, strings.TrimPrefix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(input), "/gm")), "answer"))
	if !ok {
		a.systemSay("Those answers don't fit the questions. " + sceneAnswerHelp)
		return
	}
	if _, err := form.Answer(values); err != nil {
		a.systemSay(err.Error())
		return
	}
	said := []string{}
	for _, f := range form.Fields {
		if f.When == nil || slices.Contains(values[f.When.Field], f.When.Option) {
			said = append(said, f.Label+": "+sceneSaid(f, values[f.ID]))
		}
	}
	request := game.SceneRulingRequest{SceneSubject: form.SceneSubject, Actor: form.Actor, Location: form.Location, Revision: form.Revision, Values: values}
	g.pending = func() tea.Msg { return gmSavedMsg{service.DeclareScene(ctx, campaign, owner, request)} }
	a.systemSay("Review: " + form.Title + ".\n" + strings.Join(said, "\n") + "\n/confirm-gm or /cancel-gm.")
}
