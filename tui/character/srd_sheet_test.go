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
		"Background origin feat (Soldier): open",
		"Human Versatile origin feat: unavailable. Choose the earlier open feat first.",
		"Open feat grant (taken once)",
		"/choose background/savage-attacker: Background origin feat (Soldier): Savage Attacker",
	}, "Open creation choice")
}

// featRecord projects an isolated feat selection build from its JSON.
func featRecord(t *testing.T, stats string, level, hp int) *game.CharacterRecord {
	t.Helper()
	sheet, err := srd521.Project([]byte(stats), level, hp, hp, 300)
	if err != nil {
		t.Fatal(err)
	}
	return &game.CharacterRecord{PlayerCharacter: domain.PlayerCharacter{Name: "Ives", Level: level, HP: hp, MaxHP: hp, Status: "active"}, RulesVersion: rulesVersionSRD, Sheet: sheet}
}

func TestSheetShowsComposedFeatEntriesAndSavedChoices(t *testing.T) {
	const abilities = `"abilities":{"strength":10,"dexterity":12,"constitution":14,"intelligence":10,"wisdom":16,"charisma":8},"skills":["insight","religion"],"armor":"none","shield":false,"second_wind":0,"hit_dice":1,"fighting_style":""`
	// An Acolyte's Magic Initiate has several linked choices, so the sheet
	// names the entry shape for /choose instead of listing options.
	open := `{"srd521":{"class":"cleric",` + abilities + `,"feat_selection":{"profile":"feat-selection-isolated-v1","isolated_entitlement":true,"background":"acolyte"}}}`
	wantInView(t, featRecord(t, open, 1, 10), []string{
		"Background origin feat (Acolyte): open",
		"Several linked choices: /choose background/magic-initiate/list=cleric+ability=intelligence|wisdom|charisma+cantrips=ID,ID+spell=ID",
	}, "Open feat grant")
	saved := `{"srd521":{"class":"cleric",` + abilities + `,"feat_selection":{"profile":"feat-selection-isolated-v1","isolated_entitlement":true,"background":"acolyte","feats":[{"grant":"background","feat":"magic-initiate","magic_initiate":{"list":"cleric","ability":"wisdom","cantrips":["guidance","sacred-flame"],"spell":"bless"}}]}}}`
	wantInView(t, featRecord(t, saved, 1, 10), []string{
		"Background origin feat (Acolyte): Magic Initiate (Cleric list, Wisdom; cantrips Guidance and Sacred Flame; level 1 Bless; always prepared)",
		"Feat: Magic Initiate (supported)",
	})
}

// A class record names the spells its background's Magic Initiate offers, and
// the spells a later change can replace.
func TestSheetListsMagicInitiateSpellsOfAClassRecord(t *testing.T) {
	stats := func(feats string) string {
		return `{"srd521_creation":{"background":"Acolyte"},"srd521":{"class":"rogue","abilities":{"strength":10,"dexterity":15,"constitution":14,"intelligence":10,"wisdom":16,"charisma":8},"skills":["insight","religion"],"armor":"none","shield":false,"second_wind":0,"hit_dice":2,"fighting_style":"","features":{"profile":"` + srd521.FeatureFixtureProfile + `","isolated_entitlement":true,"armor_class":12` + feats + `}}}`
	}
	wantInView(t, featRecord(t, stats(""), 2, 17), []string{
		"Background origin feat (Acolyte): open",
		"/choose background/magic-initiate/list=cleric+ability=intelligence|wisdom|charisma+cantrips=ID,ID+spell=ID",
		"cleric cantrips: guidance,",
		"cleric level 1 spells: ",
	}, "To change one")
	saved := `,"feats":[{"grant":"background","feat":"magic-initiate","magic_initiate":{"list":"cleric","ability":"wisdom","cantrips":["guidance","sacred-flame"],"spell":"cure-wounds"}}]`
	wantInView(t, featRecord(t, stats(saved), 2, 17), []string{
		"To change one cleric spell: /choose replace/magic-initiate/list=cleric+drop=ID+add=ID",
		"Your cleric spells: guidance, sacred-flame, cure-wounds",
	})
}

// #2064: the terminal shows the level and both penalties, as the web sheet does.
func TestSheetShowsExhaustionPenalties(t *testing.T) {
	record := fixtureRecord(t, "fighter1.json", 1, 12, 0)
	wantInView(t, record, nil, "Exhaustion")
	record.Sheet.Exhaustion = 2
	wantInView(t, record, []string{"Exhaustion 2: -4 to D20 Tests, -10 feet Speed"})
}

// #1709: the terminal lists each curse with what it does, as the web sheet does.
func TestSheetShowsCurses(t *testing.T) {
	record := fixtureRecord(t, "fighter1.json", 1, 12, 0)
	wantInView(t, record, nil, "Curse (")
	record.Sheet.Curses = []srd521.SheetCurse{{Name: "Rotting Fist", Effect: "you can't regain Hit Points."}}
	wantInView(t, record, []string{"Curse (Rotting Fist): you can't regain Hit Points."})
}

// The terminal names what the worn armor costs, as the web sheet does.
func TestSheetShowsArmorPenalties(t *testing.T) {
	record := fixtureRecord(t, "fighter1.json", 1, 12, 0)
	wantInView(t, record, []string{"Chain Mail gives you Disadvantage on Dexterity (Stealth) checks."}, "no training")
	record.Sheet.ArmorPenalties = nil
	wantInView(t, record, nil, "Chain Mail gives you")
}

// The terminal shows what a return from the dead still costs, and what it cost whoever
// raised the long dead, as the web sheet does.
func TestSheetShowsWhatARevivalCosts(t *testing.T) {
	record := fixtureRecord(t, "fighter1.json", 1, 12, 0)
	wantInView(t, record, nil, "Back from the dead", "strained")
	record.Sheet.RaiseDeadPenalty, record.Sheet.Strain = 3, "Raising the long dead strained you."
	wantInView(t, record, []string{"Back from the dead: -3 to D20 Tests, one less after each Long Rest", "Raising the long dead strained you."})
}

// #1535: the terminal names what the character's familiar can be told to do.
func TestSheetShowsTheFamiliarsOrders(t *testing.T) {
	record := fixtureRecord(t, "fighter1.json", 1, 12, 0)
	wantInView(t, record, nil, "Familiar")
	record.Sheet.Familiar = &srd521.SheetFamiliar{Name: "Twig", Orders: []srd521.FamiliarOrder{{ID: "sting", What: "stings the nearest foe it can get to"}}}
	wantInView(t, record, []string{"Familiar: Twig", "/fight familiar sting: it stings the nearest foe it can get to"}, "familiar strike")
	record.Sheet.Familiar.Strikes = []string{"attack"}
	wantInView(t, record, []string{"/fight familiar strike TARGET-ID: it attacks in place of one of your attacks"})
}
