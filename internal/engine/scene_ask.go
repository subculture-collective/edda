package engine

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"github.com/google/uuid"
)

const (
	// sceneAnswerTool is the one tool the storyteller answers a scene form with.
	sceneAnswerTool = "answer_scene"
	// sceneTries is how often the storyteller may answer one form. A refused
	// answer goes back to it with the reason.
	sceneTries = 3
	// sceneNoteMax is the longest note a player can give the storyteller.
	sceneNoteMax = 400
)

// ErrSceneUnanswered says the storyteller gave no answer the form accepts.
var ErrSceneUnanswered = errors.New("The storyteller gave no usable answer. Ask again, or answer the questions yourself.")

// AskScene has the storyteller answer a scene form in the owner's place and
// records the answers. The player's own questions, such as what a corpse is
// asked, stay the player's. The answers aren't returned: an omen or a reply
// shows when the spell is cast.
func (e *Engine) AskScene(ctx context.Context, campaign, owner uuid.UUID, r game.SceneAskRequest) error {
	c, pc, err := e.ruledCharacter(ctx, campaign, owner, r.Actor)
	if err != nil {
		return err
	}
	form, err := game.SceneFormFor(ctx, e.baseDB, c, pc, r.SceneSubject, false)
	if err != nil {
		return err
	}
	if err := sceneOpen(form, r.SceneRulingRequest); err != nil {
		return err
	}
	note := strings.Join(strings.FieldsFunc(r.Note, func(c rune) bool { return unicode.IsSpace(c) || !unicode.IsPrint(c) }), " ")
	if utf8.RuneCountInString(note) > sceneNoteMax {
		return RulingRefusal{Reason: fmt.Sprintf("Tell the storyteller in at most %d characters.", sceneNoteMax)}
	}
	if form.Asks != "" && note == "" {
		return RulingRefusal{Reason: form.Asks + ": the storyteller needs this first."}
	}
	own, err := form.PlayerAnswers(r.Values)
	if err != nil {
		return RulingRefusal{Reason: err.Error()}
	}
	sheet := newSceneSheet(form, own)
	if len(sheet.fields) == 0 {
		// The player's own answers settle it, and there is nothing to rule on.
		r.Values = own
		return e.declareScene(ctx, campaign, owner, r.SceneRulingRequest, func(ruled string) string { return ruled })
	}
	lines, err := game.SceneLines(ctx, e.baseDB, c, pc)
	if err != nil {
		return err
	}
	state, err := e.state.GatherState(ctx, campaign)
	if err != nil {
		return fmt.Errorf("gather state: %w", err)
	}
	logs, err := e.state.ListRecentSessionLogs(ctx, campaign, recentTurnLimit)
	if err != nil {
		return fmt.Errorf("list recent session logs: %w", err)
	}
	tc := &TurnContext{CampaignID: campaign, PlayerInput: note, State: state, Logger: e.logger}
	if note != "" {
		if err := e.memoryStage()(ctx, tc); err != nil {
			return err
		}
	}
	messages := e.assemblerFor(ctx).AssembleScene(state, logs, sheet.question(lines, note), tc.Memories...)
	if r.Values, err = e.sceneAnswers(ctx, sheet, messages); err != nil {
		return err
	}
	return e.declareScene(ctx, campaign, owner, r.SceneRulingRequest, func(ruled string) string {
		ruled = strings.Replace(ruled, "The GM", "The storyteller", 1)
		if note != "" {
			ruled += " You said: “" + note + "”"
		}
		return ruled
	})
}

// sceneAnswers asks the storyteller until the form accepts an answer. No lock is
// held meanwhile: declareScene refuses an answer about a scene that changed.
func (e *Engine) sceneAnswers(ctx context.Context, sheet sceneSheet, messages []llm.Message) (game.SceneAnswers, error) {
	why := ""
	for range sceneTries {
		response, err := e.provider.Complete(ctx, messages, []llm.Tool{sheet.tool()})
		if errors.Is(err, llm.ErrProviderRequired) {
			return nil, err
		}
		if err != nil {
			return nil, fmt.Errorf("%w (%w)", ErrSceneUnanswered, err)
		}
		i := slices.IndexFunc(response.ToolCalls, func(call llm.ToolCall) bool { return call.Name == sceneAnswerTool })
		if i < 0 {
			why = "no " + sceneAnswerTool + " call"
			messages = append(messages, llm.Message{Role: llm.RoleAssistant, Content: orElse(response.Content, "(no answer)")},
				llm.Message{Role: llm.RoleUser, Content: "Answer the questions with the " + sceneAnswerTool + " tool."})
			continue
		}
		call := response.ToolCalls[i]
		values := sheet.values(call.Arguments)
		if _, err := sheet.form.Answer(values); err != nil {
			why = err.Error()
			messages = append(messages, llm.Message{Role: llm.RoleAssistant, Content: response.Content, ToolCalls: []llm.ToolCall{call}},
				llm.Message{Role: llm.RoleTool, ToolCallID: call.ID, Content: "Refused: " + why + " Call " + sceneAnswerTool + " again with every answer."})
			continue
		}
		return values, nil
	}
	return nil, fmt.Errorf("%w (%s)", ErrSceneUnanswered, why)
}

func orElse(text, other string) string {
	if strings.TrimSpace(text) == "" {
		return other
	}
	return text
}

// sceneSheet is a form as the storyteller reads it: the questions that are left
// for it, and a name for every option instead of its ID.
type sceneSheet struct {
	form   *game.SceneForm
	own    game.SceneAnswers
	fields []game.SceneField
	names  map[string]string
}

func newSceneSheet(form *game.SceneForm, own game.SceneAnswers) sceneSheet {
	s := sceneSheet{form: form, own: own, fields: form.StoryFields(own), names: map[string]string{}}
	taken := map[string]bool{}
	for _, f := range form.Fields {
		for _, o := range f.Options {
			if s.names[o.ID] != "" {
				continue
			}
			// Two creatures can share a name.
			name := o.Label
			for n := 2; taken[name]; n++ {
				name = fmt.Sprintf("%s (%d)", o.Label, n)
			}
			s.names[o.ID], taken[name] = name, true
		}
	}
	return s
}

// sceneKey is a field's name in the tool. Providers refuse some characters.
func sceneKey(field string) string { return strings.ReplaceAll(field, ":", "_") }

// about is a field's question in words, with what limits its answer.
func (s sceneSheet) about(f game.SceneField) string {
	text := f.Label + "."
	if f.Within != "" {
		text += " Only among those you choose for " + sceneKey(f.Within) + "."
	}
	if f.When != nil {
		text += fmt.Sprintf(" Answer this if you choose %s for %s, and otherwise leave it out.", s.names[f.When.Option], sceneKey(f.When.Field))
	}
	if f.StatBlock {
		text += " Name one of the stat blocks in the list."
	}
	if f.Optional {
		text += " Optional."
	}
	return text
}

func (s sceneSheet) tool() llm.Tool {
	properties, required := map[string]any{}, []string{}
	for _, f := range s.fields {
		p := map[string]any{"description": s.about(f)}
		options := []string{}
		for _, o := range f.Options {
			options = append(options, s.names[o.ID])
		}
		switch f.Kind {
		case game.SceneMany:
			items := map[string]any{"type": "string"}
			if len(options) > 0 {
				items["enum"] = options
			}
			p["type"], p["items"] = "array", items
		case game.SceneOne:
			p["type"], p["enum"] = "string", options
		case game.SceneNumber:
			p["type"], p["minimum"], p["maximum"] = "integer", f.Min, f.Max
		default:
			p["type"], p["maxLength"] = "string", f.Max
		}
		properties[sceneKey(f.ID)] = p
		if !f.Optional && f.When == nil {
			required = append(required, sceneKey(f.ID))
		}
	}
	return llm.Tool{Name: sceneAnswerTool, Description: "Answer what the rules engine asks about the scene: " + s.form.Title + ".",
		Parameters: map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}}
}

// question is the message that puts the form to the storyteller.
func (s sceneSheet) question(here []string, note string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## The rules engine asks\n\nHere \"you\" is the player's character.\n\n%s. %s\n\n", s.form.Title, s.form.Help)
	for _, f := range s.fields {
		fmt.Fprintf(&b, "- %s: %s", sceneKey(f.ID), s.about(f))
		if len(f.Options) > 0 {
			options := []string{}
			for _, o := range f.Options {
				option := s.names[o.ID]
				if o.Detail != "" {
					option += " (" + o.Detail + ")"
				}
				options = append(options, option)
			}
			fmt.Fprintf(&b, " Options: %s.", strings.Join(options, "; "))
		} else if f.Kind == game.SceneMany {
			b.WriteString(" Nobody is near enough, so give an empty list.")
		}
		if len(f.Value) > 0 {
			fmt.Fprintf(&b, " Until now: %s.", s.said(f.Value))
		}
		b.WriteString("\n")
	}
	if slices.ContainsFunc(s.fields, func(f game.SceneField) bool { return f.StatBlock }) {
		fmt.Fprintf(&b, "\nStat blocks: %s.\n", strings.Join(s.form.StatBlocks, ", "))
	}
	if len(here) > 0 {
		fmt.Fprintf(&b, "\n## Who the rules engine knows here\n\n- %s\n", strings.Join(here, "\n- "))
	}
	if len(s.own) > 0 || note != "" {
		b.WriteString("\n## What the player says\n\n")
		for _, f := range s.form.Fields {
			if said := s.own[f.ID]; len(said) > 0 {
				fmt.Fprintf(&b, "- %s: %s", f.Label, s.said(said))
				for _, o := range f.Options {
					if o.Detail != "" && f.Kind == game.SceneOne && said[0] == o.ID {
						fmt.Fprintf(&b, " (%s)", o.Detail)
					}
				}
				b.WriteString("\n")
			}
		}
		if note != "" {
			label := s.form.Asks
			if label == "" {
				label = "What the player is trying to do"
			}
			fmt.Fprintf(&b, "- %s: %s\n", label, note)
		}
	}
	fmt.Fprintf(&b, "\nDecide, and call %s once.", sceneAnswerTool)
	return b.String()
}

func (s sceneSheet) said(values []string) string {
	said := []string{}
	for _, v := range values {
		said = append(said, orElse(s.names[v], v))
	}
	return strings.Join(said, ", ")
}

// values reads the storyteller's arguments as answers to the form, beside the
// player's own. What doesn't fit stays as it came, so that the form says why.
func (s sceneSheet) values(arguments map[string]any) game.SceneAnswers {
	out := maps.Clone(s.own)
	for _, f := range s.fields {
		given := []string{}
		items, many := arguments[sceneKey(f.ID)].([]any)
		if !many {
			items = []any{arguments[sceneKey(f.ID)]}
		}
		for _, item := range items {
			v := ""
			switch x := item.(type) {
			case nil:
				continue
			case bool:
				v = map[bool]string{true: "yes", false: "no"}[x]
			case float64:
				v = strconv.FormatFloat(x, 'f', -1, 64)
			default:
				v = strings.Join(strings.Fields(fmt.Sprint(x)), " ")
			}
			if v = s.option(f, v); v != "" && !slices.Contains(given, v) {
				given = append(given, v)
			}
		}
		out[f.ID] = given
	}
	// A creature that isn't in the area has no cover in it.
	for _, f := range s.fields {
		if f.Within != "" {
			out[f.ID] = slices.DeleteFunc(out[f.ID], func(v string) bool { return !slices.Contains(out[f.Within], v) })
		}
	}
	return out
}

// option is the ID of the option a storyteller named, or the text as it is.
func (s sceneSheet) option(f game.SceneField, said string) string {
	for _, o := range f.Options {
		if strings.EqualFold(s.names[o.ID], said) || o.ID == said {
			return o.ID
		}
	}
	return said
}
