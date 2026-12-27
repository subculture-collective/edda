package character

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/tui/msgs"
)

// Compile-time checks: *Model must satisfy tea.Model and the sub-model
// interface (tea.Model + SetSize) expected by the Router. Importing the parent
// tui package here would create a cycle, so the interface is inlined.
var _ tea.Model = (*Model)(nil)
var _ interface {
	tea.Model
	SetSize(width, height int)
} = (*Model)(nil)

func TestNewReturnsModel(t *testing.T) {
	m := New()
	if m.width != 0 || m.height != 0 {
		t.Fatal("expected zero dimensions on a freshly created model")
	}
}

func TestSetSizeUpdatesDimensions(t *testing.T) {
	m := New()
	m.SetSize(80, 24)
	if m.width != 80 || m.height != 24 {
		t.Fatalf("expected 80x24, got %dx%d", m.width, m.height)
	}
}

func TestInitReturnsNil(t *testing.T) {
	m := New()
	if m.Init() != nil {
		t.Fatal("Init() should return nil")
	}
}

func TestEscEmitsNavigateBackMsg(t *testing.T) {
	m := New()
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	if cmd == nil {
		t.Fatal("expected a command on Esc, got nil")
	}
	msg := cmd()
	if _, ok := msg.(msgs.NavigateBackMsg); !ok {
		t.Fatalf("expected NavigateBackMsg, got %T", msg)
	}
}

func TestOtherKeyReturnsNoCmd(t *testing.T) {
	m := New()
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		t.Fatal("expected no command for non-Esc keys")
	}
}

func TestViewContainsCharacterSheetHeader(t *testing.T) {
	m := New()
	m.SetSize(80, 24)
	got := m.View()
	if !strings.Contains(got, "Character Sheet") {
		t.Fatalf("expected View to contain %q, got:\n%s", "Character Sheet", got)
	}
}

func TestViewContainsEscHint(t *testing.T) {
	m := New()
	m.SetSize(80, 24)
	got := m.View()
	if !strings.Contains(got, "Esc") {
		t.Fatalf("expected View to contain Esc key hint, got:\n%s", got)
	}
}

// screen renders the sheet of c in a box tall enough for all of it.
func screen(c *game.CharacterRecord) string {
	m := New()
	m.SetSize(100, 400)
	m.Show(c)
	return m.View()
}

func assertShows(t *testing.T, view string, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !strings.Contains(view, text) {
			t.Errorf("the sheet does not show %q:\n%s", text, view)
		}
	}
}

func TestViewShowsASavedCharacterWithoutSRDRules(t *testing.T) {
	view := screen(&game.CharacterRecord{
		PlayerCharacter: domain.PlayerCharacter{
			Name: "Mara Venn", Description: "Ledger keeper. Owes the drowned.", Status: "active",
			Level: 2, HP: 7, MaxHP: 12, Experience: 1200,
			Stats:     []byte(`{"personality":"wry","bonds":["the ledger","a debt"],"luck_points":3,"secret":""}`),
			Abilities: []byte(`[{"name":"Second Sight","description":"Sees old debts"},{"name":"Plain"}]`),
		},
		RulesVersion: "legacy", Location: "The Drowned Gate",
	})
	assertShows(t, view, "Mara Venn", "Owes the drowned.", "Level 2 · Active · HP 7/12 · XP 1200/3000",
		"Location: The Drowned Gate", "Personality: wry", "Bonds: the ledger, a debt", "Luck points: 3", "Secret: —",
		"Second Sight: Sees old debts", "◆ Plain")
	if strings.Contains(view, "Skills") || strings.Contains(view, "No character yet") {
		t.Errorf("unexpected text:\n%s", view)
	}
}

func TestViewShowsTheServerDerivedSRDSheet(t *testing.T) {
	stats, err := os.ReadFile("../../internal/rules/srd521/testdata/fighter1.json")
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := srd521.Project(stats, 1, 9, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	height := 30
	sheet.Fall = &srd521.PendingFall{HeightFeet: &height, Landing: "water"}
	sheet.DeathSaves = &srd521.DeathSaves{Successes: 1, Failures: 2}
	sheet.Prone = true
	sheet.Doors = []srd521.SheetDoor{{Name: "Iron door", State: "closed"}}
	sheet.TravelPaces = srd521.TravelPaces

	view := screen(&game.CharacterRecord{
		PlayerCharacter: domain.PlayerCharacter{Name: "Fixture fighter", Level: 1, HP: 9, MaxHP: 12, Status: "active", Stats: stats},
		RulesVersion:    "srd-5.2.1", Sheet: sheet,
	})
	strength := sheet.Abilities["strength"]
	assertShows(t, view, "Fixture fighter", "HP 9/12 · XP 0/300",
		fmt.Sprintf("Armor class %d", sheet.Defenses["armor-class"].Value),
		fmt.Sprintf("Initiative %+d", sheet.Defenses["initiative"].Value),
		fmt.Sprintf("Strength %d (%+d), save %+d", strength.Score, strength.Modifier.Value, sheet.Saves["strength"].Value),
		fmt.Sprintf("Athletics %+d", sheet.Skills["athletics"].Value),
		"Second Wind", "Weapon Mastery (read only)",
		"At 0 HP: Unconscious", "1 successes, 2 failures", "A fall of 30 feet onto water", "Prone",
		"Iron door (closed)", "known route", "not all of them")
	// The raw build is not shown beside the derived values.
	if strings.Contains(view, "fighting_style") || strings.Contains(view, "Srd521") {
		t.Errorf("the raw SRD build is on screen:\n%s", view)
	}
}

func TestViewShowsSpellcastingEffects(t *testing.T) {
	sheet := &srd521.CharacterSheet{
		Spellcasting: &srd521.Spellcasting{Ability: "wisdom", Modifier: srd521.Value{Value: 3}, Spells: []srd521.Spell{
			{ID: "light", Label: "Light", Known: true, Prepared: true, Playable: true},
			{ID: "guidance", Label: "Guidance", Known: true},
			{ID: "wish", Label: "Wish, with Divine Intervention", GrantedAction: true, Playable: true},
		}},
		Concentration: &srd521.Concentration{SpellLabel: "Shield of Faith", ExpiresAt: 29400},
		Light:         &srd521.LightEffect{Color: "blue", ExpiresAt: 32400},
		LightItem:     "Mace",
	}
	assertShows(t, screen(&game.CharacterRecord{RulesVersion: "srd-5.2.1", Sheet: sheet}),
		"Casting ability: Wisdom (+3)", "Light · Known · Prepared · Supported",
		"Guidance · Known · Not prepared · Effect unavailable", "Wish, with Divine Intervention · Granted action  ",
		"Concentration: Shield of Faith, expires Day 1, 08:10:00", "Light on Mace (blue), expires Day 1, 09:00:00.")

	sheet.Light, sheet.Concentration = nil, nil
	assertShows(t, screen(&game.CharacterRecord{RulesVersion: "srd-5.2.1", Sheet: sheet}),
		"No concentration effect active.", "No Light active.")
}

// The numbers are the ones /feature takes.
func TestViewListsWhatClassFeaturesDo(t *testing.T) {
	sheet := &srd521.CharacterSheet{ClassActions: []srd521.ClassAction{{Kind: "combat-rage", Label: "Rage"}, {Kind: "combat-second-wind", Label: "Second Wind"}}}
	assertShows(t, screen(&game.CharacterRecord{RulesVersion: "srd-5.2.1", Sheet: sheet}),
		"What your class features can do (/feature NUMBER)", "1. Rage", "2. Second Wind")
}

func TestViewShowsThePaladinSpellReplacement(t *testing.T) {
	sheet := &srd521.CharacterSheet{PaladinReplacement: &srd521.PaladinReplacement{
		From: []srd521.SpellChoice{{ID: "heroism"}, {ID: "bless"}},
		To:   []srd521.SpellChoice{{ID: "command"}},
	}}
	assertShows(t, screen(&game.CharacterRecord{RulesVersion: "srd-5.2.1", Sheet: sheet}),
		"Replace one prepared spell (/choose swap-paladin-spell/OLD/NEW)", "OLD: heroism, bless", "NEW: command")
}

// As on the web, what is wrong with a saved build is shown, and a failure
// inside the server is not.
func TestViewSaysWhenTheRulesSheetIsUnavailable(t *testing.T) {
	for name, tc := range map[string]struct {
		err    error
		shown  []string
		hidden []string
	}{
		"unsupported build": {
			err:   errors.New("six explicit ability scores required"),
			shown: []string{"Rules sheet unavailable: six explicit ability scores required"},
		},
		"failed load": {
			err:    fmt.Errorf("%w: %w", game.ErrSheetLoadFailed, errors.New(`relation "secret_table" does not exist`)),
			shown:  []string{"The character sheet could not be loaded."},
			hidden: []string{"secret_table", "unavailable:"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			view := screen(&game.CharacterRecord{
				PlayerCharacter: domain.PlayerCharacter{Name: "Odd build", Level: 1, Stats: []byte(`{"srd521":{"class":"wizard"}}`)},
				RulesVersion:    "srd-5.2.1", SheetError: tc.err,
			})
			assertShows(t, view, append(tc.shown, "Odd build")...)
			for _, unwanted := range append(tc.hidden, "wizard", "XP 0/") {
				if strings.Contains(view, unwanted) {
					t.Errorf("the sheet shows %q:\n%s", unwanted, view)
				}
			}
		})
	}
}

func TestStartingScoresOnCharacterSheet(t *testing.T) {
	b, err := srd521.SupportedBuildForConcept("Human Fighter", "Soldier")
	if err != nil {
		t.Fatal(err)
	}
	stats, err := b.Stats()
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := srd521.Project(stats, 1, 12, 12, 0)
	if err != nil {
		t.Fatal(err)
	}
	view := screen(&game.CharacterRecord{PlayerCharacter: domain.PlayerCharacter{Name: "Fighter", Level: 1, HP: 12, MaxHP: 12, Status: "active", Stats: stats}, RulesVersion: "srd-5.2.1", Sheet: sheet})
	assertShows(t, view, "Standard Array, Soldier", "STR 15 + 1", "CON 13 + 1")
}

// A character with several classes has a line that names them, and its earned
// level lists the classes it can be taken in.
func TestSheetShowsSeveralClasses(t *testing.T) {
	sheet := &srd521.CharacterSheet{
		Classes: []srd521.SheetClass{{Class: "fighter", Label: "Fighter", Level: 4}, {Class: "sorcerer", Label: "Sorcerer", Level: 1}},
		ClassOptions: []srd521.ClassOption{
			{Class: "fighter", Label: "Fighter", Level: 5, HitDie: 10},
			{Class: "druid", Label: "Druid", Level: 1, HitDie: 8},
			{Class: "wizard", Label: "Wizard", Level: 1, HitDie: 6, Reason: "Wizard needs Intelligence 13 or higher to multiclass."},
		},
	}
	assertShows(t, screen(&game.CharacterRecord{RulesVersion: "srd-5.2.1", Sheet: sheet}),
		"Classes: Fighter 4, Sorcerer 1", "Next level (/advance CLASS lists what it asks for)", "/advance fighter: Fighter level 5, d10 Hit Die",
		"/advance druid: Druid level 1, d8 Hit Die", "Wizard needs Intelligence 13 or higher to multiclass.")

	// With one class, only the other classes are listed here.
	sheet.Classes = nil
	view := screen(&game.CharacterRecord{RulesVersion: "srd-5.2.1", Sheet: sheet})
	assertShows(t, view, "Next level in another class (/advance CLASS lists what it asks for)", "/advance druid")
	if strings.Contains(view, "Classes: ") || strings.Contains(view, "/advance fighter") {
		t.Fatalf("one class shown as several: %s", view)
	}
}
