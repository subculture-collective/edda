package campaign

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/world"
	"git.subcult.tv/subculture-collective/edda/tui/styles"
)

type charFormResult struct {
	Name                                                           string
	Race                                                           string
	Class                                                          string
	Background                                                     string
	Alignment                                                      string
	Rules                                                          string
	Skill1, Skill2, Invocation, Cantrip1, Cantrip2, Spell1, Spell2 string
}

// CharFormModel is a huh.Form-backed sub-model for building a D&D 5e
// character through guided attribute selection.
type CharFormModel struct {
	form         *huh.Form
	result       *charFormResult // the form writes the choices here
	width        int
	height       int
	warlockStage int
}

func selectOptions(values []string) []huh.Option[string] {
	opts := make([]huh.Option[string], len(values))
	for i, v := range values {
		opts[i] = huh.NewOption(v, v)
	}
	return opts
}

// NewCharFormModel builds the five-step character creation form.
func NewCharFormModel() CharFormModel {
	result := &charFormResult{}

	form := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().
				Title("Character Name").
				Value(&result.Name).
				Validate(domain.ValidateCharacterName),
		),
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Race").
				Options(selectOptions(world.D5ERaces)...).
				Value(&result.Race),
		),
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Class").
				Options(selectOptions(world.D5EClasses)...).
				Value(&result.Class),
		),
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Background").
				Options(selectOptions(world.D5EBackgrounds)...).
				Value(&result.Background),
		),
		huh.NewGroup(
			huh.NewSelect[string]().
				Title("Alignment").
				Options(selectOptions(world.D5EAlignments)...).
				Value(&result.Alignment),
		),
	).WithShowHelp(false)

	return CharFormModel{
		form:   form,
		result: result,
	}
}

// SetSize updates the available rendering area.
func (m *CharFormModel) SetSize(width, height int) {
	m.width = width
	m.height = height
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
		if m.result.Race == "Human" && m.result.Class == "Warlock" && m.result.Background == "Soldier" {
			if m.warlockStage == 0 {
				m.warlockStage = 1
				m.form = huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Title("Warlock rules").Options(huh.NewOption("Narrative", "narrative"), huh.NewOption("SRD 5.2.1 Pact Magic", "srd")).Value(&m.result.Rules))).WithShowHelp(false)
				return m, m.form.Init()
			}
			if m.warlockStage == 1 && m.result.Rules == "srd" {
				m.warlockStage = 2
				m.form = warlockChoiceForm(m.result)
				return m, m.form.Init()
			}
		}
		profile := world.BuildCharacterFromAttributes(world.CharacterAttributes{
			Name:       strings.TrimSpace(m.result.Name),
			Race:       m.result.Race,
			Class:      m.result.Class,
			Background: m.result.Background,
			Alignment:  m.result.Alignment,
		})
		if m.result.Rules == "srd" {
			profile.RulesChoices = &world.RulesChoices{Origin: "Human", Class: "Warlock", Background: "Soldier", Warlock: &srd521.WarlockStartingChoices{Alignment: m.result.Alignment, ClassSkills: []string{m.result.Skill1, m.result.Skill2}, Invocation: m.result.Invocation, Cantrips: []string{m.result.Cantrip1, m.result.Cantrip2}, Prepared: []string{m.result.Spell1, m.result.Spell2}}}
		}
		return m, func() tea.Msg {
			return CharacterReadyMsg{Profile: *profile}
		}
	case huh.StateAborted:
		return m, func() tea.Msg { return BackMsg{} }
	}

	return m, cmd
}

// View implements tea.Model.
func (m CharFormModel) View() string {
	title := styles.Header.Render("✦ Character Creation")
	body := m.form.View()
	content := styles.JoinVertical(title, "", body)
	return styles.Frame(styles.Container, m.width, m.height).
		Render(content)
}

func warlockChoiceForm(r *charFormResult) *huh.Form {
	skills := []string{"arcana", "deception", "history", "intimidation", "investigation", "nature", "religion"}
	cantrips := []string{"eldritch-blast", "mage-hand", "minor-illusion", "poison-spray", "prestidigitation", "true-strike"}
	spells := []string{"charm-person", "expeditious-retreat", "hellish-rebuke", "hex", "protection-from-evil-and-good"}
	return huh.NewForm(
		huh.NewGroup(huh.NewSelect[string]().Title("First Warlock class skill").Options(selectOptions(skills)...).Value(&r.Skill1)),
		huh.NewGroup(huh.NewSelect[string]().Title("Second Warlock class skill").OptionsFunc(func() []huh.Option[string] { return distinctOptions(skills, r.Skill1) }, &r.Skill1).Value(&r.Skill2)),
		huh.NewGroup(huh.NewSelect[string]().Title("Eldritch Invocation").Options(selectOptions([]string{"armor-of-shadows", "pact-of-the-blade", "pact-of-the-chain"})...).Value(&r.Invocation)),
		huh.NewGroup(huh.NewSelect[string]().Title("First Warlock cantrip").Options(selectOptions(cantrips)...).Value(&r.Cantrip1)),
		huh.NewGroup(huh.NewSelect[string]().Title("Second Warlock cantrip").OptionsFunc(func() []huh.Option[string] { return distinctOptions(cantrips, r.Cantrip1) }, &r.Cantrip1).Value(&r.Cantrip2)),
		huh.NewGroup(huh.NewSelect[string]().Title("First prepared Warlock spell").Options(selectOptions(spells)...).Value(&r.Spell1)),
		huh.NewGroup(huh.NewSelect[string]().Title("Second prepared Warlock spell").OptionsFunc(func() []huh.Option[string] { return distinctOptions(spells, r.Spell1) }, &r.Spell1).Value(&r.Spell2)),
	).WithShowHelp(false)
}
func distinctOptions(values []string, prior string) []huh.Option[string] {
	var out []huh.Option[string]
	for _, v := range values {
		if v != prior {
			out = append(out, huh.NewOption(v, v))
		}
	}
	return out
}
