package character

import (
	"os"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

func fixtureRecord(t *testing.T, name string, level, hp, xp int) *game.CharacterRecord {
	t.Helper()
	stats, err := os.ReadFile("../../internal/rules/srd521/testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	sheet, err := srd521.Project(stats, level, hp, hp, xp)
	if err != nil {
		t.Fatal(err)
	}
	return &game.CharacterRecord{
		PlayerCharacter: domain.PlayerCharacter{Name: "Mara", Level: level, HP: hp, MaxHP: hp, Status: "active"},
		RulesVersion:    rulesVersionSRD, Sheet: sheet,
	}
}

// wantInView checks the sheet's text with its wrapping removed.
func wantInView(t *testing.T, record *game.CharacterRecord, want []string, unwanted ...string) {
	t.Helper()
	m := New()
	m.SetSize(400, 300)
	m.Show(record)
	view := strings.Join(strings.Fields(m.View()), " ")
	for _, text := range want {
		if !strings.Contains(view, text) {
			t.Errorf("missing %q:\n%s", text, view)
		}
	}
	for _, text := range unwanted {
		if strings.Contains(view, text) {
			t.Errorf("unexpected %q:\n%s", text, view)
		}
	}
}

func TestSheetShowsPassivePerceptionWithItsSources(t *testing.T) {
	wantInView(t, fixtureRecord(t, "fighter1.json", 1, 12, 0), []string{
		"Passive Perception 13",
		"Passive Perception base +10 [rules-glossary/passive-perception]",
		"wisdom +1 [character/ability-modifiers]",
		"Recorded skill proficiency +2 [character/skill-proficiencies]",
	}, "Speed", "terminal has no")
}

func TestSheetShowsFastMovementAndItsTerminalLimit(t *testing.T) {
	wantInView(t, fixtureRecord(t, "barbarian5_fast_movement.json", 5, 50, 6500), []string{
		"Speed 40 feet",
		"Fast Movement (no Heavy armor) +10 [barbarian/fast-movement]",
		"Fast Movement (supported)",
		"The terminal has no Barbarian movement or armor commands; use the web app.",
	}, "without training")
}

func TestSheetShowsJackOfAllTradesAndItsTerminalLimit(t *testing.T) {
	wantInView(t, fixtureRecord(t, "bard5_jack_of_all_trades.json", 5, 38, 6500), []string{
		"Athletics +1",
		"Jack of All Trades (skill checks without proficiency) (supported)",
		"The terminal has no skill check command; confirm skill checks in the web app.",
		"Passive Perception 12",
		"Jack of All Trades (half Proficiency Bonus, rounded down) +1 [bard/jack-of-all-trades]",
	})
}

func TestSheetShowsFeatGrantsAndOpenFeats(t *testing.T) {
	wantInView(t, fixtureRecord(t, "feat_selection.json", 4, 36, 2700), []string{
		"Isolated feat selection test fixture.",
		"Background origin feat (Soldier): open",
		"Human Versatile origin feat: unavailable. Choose the earlier open feat first.",
		"Open feat grant (taken once)",
		"/choose background/savage-attacker: Background origin feat (Soldier): Savage Attacker",
	}, "Open creation choice")
}
