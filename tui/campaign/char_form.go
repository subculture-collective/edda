package campaign

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/world"
	"git.subcult.tv/subculture-collective/edda/tui/styles"
)

const (
	narrativeRules = "narrative"
	srdRules       = "srd"

	// pickRows is the most rows one list of picks takes; longer lists scroll.
	pickRows = 14
	// summaryRows is the most rows the summary of one option takes.
	summaryRows = 3
	pickHint    = "Space picks or drops one, / searches, Enter continues, Shift+Tab goes back."
)

type charFormResult struct {
	Name       string
	Rules      string
	Race       string
	Class      string
	Background string
	Alignment  string
	// Picks holds the species' and the class's own choices by field, in SRD
	// rules.
	Picks map[string]*[]string
}

// CharFormModel builds a character through guided choices: the name and rules,
// then the character, then, with SRD rules, the species' and the class's own
// choices.
type CharFormModel struct {
	form   *huh.Form
	result *charFormResult // the forms write the choices here
	stage  int
	width  int
	height int
}

func selectOptions(values []string) []huh.Option[string] {
	opts := make([]huh.Option[string], len(values))
	for i, v := range values {
		opts[i] = huh.NewOption(v, v)
	}
	return opts
}

func creationOptions(values []srd521.CreationOption) []huh.Option[string] {
	opts := make([]huh.Option[string], len(values))
	for i, v := range values {
		opts[i] = huh.NewOption(v.Name, v.ID)
	}
	return opts
}

// NewCharFormModel starts the guided character form.
func NewCharFormModel() CharFormModel {
	result := &charFormResult{}
	m := CharFormModel{result: result}
	m.form = huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Character Name").
				Value(&result.Name).
				Validate(domain.ValidateCharacterName),
		),
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Rules").
				Options(
					huh.NewOption("Story only (any character, no rules sheet)", narrativeRules),
					huh.NewOption("SRD 5.2.1 (a level 1 character of any species and class)", srdRules),
				).
				Value(&result.Rules),
		),
	).WithShowHelp(false)
	return m
}

// SetSize updates the available rendering area.
func (m *CharFormModel) SetSize(width, height int) {
	m.width = width
	m.height = height
	m.form = m.sized(m.form)
}

// sized keeps a form inside the box, under the title and the line below it.
func (m *CharFormModel) sized(form *huh.Form) *huh.Form {
	if m.width <= 0 || m.height <= 0 {
		return form
	}
	return form.
		WithWidth(max(min(m.width-styles.Container.GetHorizontalFrameSize(), 80), 1)).
		WithHeight(max(m.height-styles.Container.GetVerticalFrameSize()-2, 1))
}

// Init implements tea.Model.
func (m CharFormModel) Init() tea.Cmd {
	return m.form.Init()
}

// Update implements tea.Model.
func (m CharFormModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	form, cmd := m.form.Update(msg)
	if f, ok := form.(*huh.Form); ok {
		m.form = f
	}

	switch m.form.State {
	case huh.StateCompleted:
		m.stage++
		switch {
		case m.stage == 1:
			m.form = m.sized(m.characterForm())
			return m, m.form.Init()
		case m.stage == 2 && m.result.Rules == srdRules:
			m.form = m.sized(m.picksForm())
			return m, m.form.Init()
		}
		profile := m.profile()
		return m, func() tea.Msg {
			return CharacterReadyMsg{Profile: *profile}
		}
	case huh.StateAborted:
		return m, func() tea.Msg { return BackMsg{} }
	}

	return m, cmd
}

// profile is the character the finished forms describe.
func (m CharFormModel) profile() *world.CharacterProfile {
	r := m.result
	profile := world.BuildCharacterFromAttributes(world.CharacterAttributes{
		Name:       strings.TrimSpace(r.Name),
		Race:       r.Race,
		Class:      r.Class,
		Background: r.Background,
		Alignment:  r.Alignment,
	})
	if r.Rules == srdRules {
		choices := r.choices()
		profile.RulesChoices = &world.RulesChoices{Origin: r.Race, Class: r.Class, Background: r.Background, Choices: &choices}
	}
	return profile
}

// choices are the picks made so far.
func (r *charFormResult) choices() srd521.StartingChoices {
	choices := srd521.StartingChoices{Species: srd521.SpeciesID(r.Race), Alignment: r.Alignment}
	for field, ids := range r.Picks {
		choices.Pick(field, *ids)
	}
	return choices
}

// View implements tea.Model.
func (m CharFormModel) View() string {
	title := styles.Header.Render("✦ Character Creation")
	body := m.form.View()
	content := styles.JoinVertical(title, "", body)
	return styles.Frame(styles.Container, m.width, m.height).
		Render(content)
}

// characterForm asks for the character itself. SRD rules offer what the rules
// create; a story takes any description.
func (m CharFormModel) characterForm() *huh.Form {
	r := m.result
	question := func(title string, options []huh.Option[string], value *string) *huh.Select[string] {
		return huh.NewSelect[string]().Title(title).Options(options...).Value(value)
	}
	if r.Rules != srdRules {
		return huh.NewForm(
			huh.NewGroup(question("Race", selectOptions(world.D5ERaces), &r.Race)),
			huh.NewGroup(question("Class", selectOptions(world.D5EClasses), &r.Class)),
			huh.NewGroup(question("Background", selectOptions(world.D5EBackgrounds), &r.Background)),
			huh.NewGroup(question("Alignment", selectOptions(world.D5EAlignments), &r.Alignment)),
		).WithShowHelp(false)
	}
	catalogue := srd521.CreationOptions()
	species, summaries := make([]string, len(catalogue.Species)), map[string]string{}
	for i, s := range catalogue.Species {
		species[i], summaries[s.Name] = s.Name, s.Summary
	}
	classes := make([]huh.Option[string], len(catalogue.Classes))
	for i, class := range catalogue.Classes {
		suggested := catalogue.Backgrounds[slices.IndexFunc(catalogue.Backgrounds, func(b srd521.BackgroundCreation) bool { return b.ID == class.Background })]
		classes[i] = huh.NewOption(fmt.Sprintf("%s (suggested background: %s)", class.Name, suggested.Name), class.Name)
	}
	backgrounds := make([]string, len(catalogue.Backgrounds))
	for i, background := range catalogue.Backgrounds {
		backgrounds[i] = background.Name
	}
	alignments := make([]string, len(catalogue.Alignments))
	for i, alignment := range catalogue.Alignments {
		alignments[i] = alignment.Name
	}
	return huh.NewForm(
		huh.NewGroup(question("Species", selectOptions(species), &r.Race).DescriptionFunc(func() string { return summaries[r.Race] }, &r.Race)),
		huh.NewGroup(question("Class", classes, &r.Class)),
		huh.NewGroup(question("Background", selectOptions(backgrounds), &r.Background)),
		huh.NewGroup(question("Alignment", selectOptions(alignments), &r.Alignment)),
	).WithShowHelp(false)
}

// picksForm asks for the chosen species' and class's own choices, one list a
// page.
func (m CharFormModel) picksForm() *huh.Form {
	r := m.result
	catalogue := srd521.CreationOptions()
	class, _ := catalogue.Class(strings.ToLower(r.Class))
	background := strings.ToLower(r.Background)
	r.Picks = map[string]*[]string{}
	groups := []*huh.Group{huh.NewGroup(huh.NewNote().
		Title("Level 1 " + r.Race + " " + class.Name + ": " + class.Summary).
		Description(strings.Join(catalogue.Notes, "\n") + "\n\nEnter continues; Shift+Tab goes back."))}
	// before holds the choices of the earlier pages, which can close options.
	var before []*[]string
	for _, pick := range catalogue.Picks(srd521.SpeciesID(r.Race), class.ID) {
		ids, earlier := &[]string{}, slices.Clone(before)
		r.Picks[pick.Field], before = ids, append(before, ids)
		choices := r.choices()
		offered := creationOptions(pick.Offered(background, &choices))
		title := strings.ToUpper(pick.Label[:1]) + pick.Label[1:]
		if !pick.List {
			one := huh.NewSelect[string]().Title(title)
			rows := len(offered) + 1
			if slices.ContainsFunc(pick.Options, func(o srd521.CreationOption) bool { return o.Summary != "" }) {
				rows += summaryRows
				one.DescriptionFunc(func() string { return pick.Summary(onePick{ids}.Get()) }, ids)
			}
			groups = append(groups, huh.NewGroup(one.Options(offered...).Height(min(rows, pickRows)).Accessor(onePick{ids})))
			continue
		}
		list := huh.NewMultiSelect[string]().
			Title(title).
			Description(fmt.Sprintf("Choose %d. %s", pick.Count, pickHint)).
			Value(ids).
			Validate(func(chosen []string) error {
				choices := r.choices()
				if want := pick.Required(&choices); len(chosen) != want {
					return fmt.Errorf("choose %d; you have %d", want, len(chosen))
				}
				return nil
			})
		if pick.Extra != nil {
			list.DescriptionFunc(func() string {
				choices := r.choices()
				return fmt.Sprintf("Choose %d. %s", pick.Required(&choices), pickHint)
			}, r.Picks["order"])
		}
		if len(earlier) == 0 {
			list.Options(offered...)
		} else {
			// What an earlier page chose can close or open options here.
			list.OptionsFunc(func() []huh.Option[string] {
				choices := r.choices()
				return creationOptions(pick.Offered(background, &choices))
			}, earlier)
		}
		groups = append(groups, huh.NewGroup(list.Height(pickRows)))
	}
	return huh.NewForm(groups...).WithShowHelp(false)
}

// onePick lets a single-answer list write a pick of one.
type onePick struct{ ids *[]string }

func (p onePick) Get() string {
	if len(*p.ids) == 0 {
		return ""
	}
	return (*p.ids)[0]
}

func (p onePick) Set(id string) { *p.ids = []string{id} }
