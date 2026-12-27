// Package character provides the character sheet view for the TUI. It shows
// the saved character; an SRD 5.2.1 character's values come from the sheet the
// server derives.
package character

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"

	tea "github.com/charmbracelet/bubbletea"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/progression"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"git.subcult.tv/subculture-collective/edda/tui/msgs"
	"git.subcult.tv/subculture-collective/edda/tui/scrollbox"
	"git.subcult.tv/subculture-collective/edda/tui/styles"
)

// Model is the Bubble Tea model for the character sheet view.
type Model struct {
	width, height int
	box           scrollbox.Model

	character *game.CharacterRecord
	loaded    bool
	notice    string
}

// New returns a character Model that has nothing to show yet.
func New() Model {
	return Model{}
}

// Show replaces the sheet with the saved character. Nil means the campaign has
// none.
func (m *Model) Show(character *game.CharacterRecord) {
	m.character, m.loaded, m.notice = character, true, ""
}

// Notify says why the sheet is missing or may be out of date. A character that
// is already shown stays.
func (m *Model) Notify(notice string) { m.notice = notice }

// SetSize updates the viewport dimensions.
func (m *Model) SetSize(width, height int) {
	m.width = width
	m.height = height
}

// Init implements tea.Model.
func (m *Model) Init() tea.Cmd { return nil }

// Update implements tea.Model. Pressing Escape emits NavigateBackMsg so the
// parent App can return focus to the narrative view. Other messages scroll a
// sheet that does not fit.
func (m *Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if key, ok := msg.(tea.KeyMsg); ok && key.Type == tea.KeyEsc {
		return m, func() tea.Msg { return msgs.NavigateBackMsg{} }
	}
	return m, m.box.Update(msg, m.content(), m.width, m.height)
}

// View implements tea.Model and renders the character sheet.
func (m Model) View() string {
	return m.box.View(m.content(), m.width, m.height)
}

// content renders everything inside the box.
func (m Model) content() string {
	lines := []string{styles.Header.Render("⚔️  Character Sheet"), ""}
	if m.notice != "" {
		lines = append(lines, styles.SystemMessage.Render(m.notice))
	}
	switch {
	case !m.loaded:
	case m.character == nil:
		lines = append(lines, styles.Muted.Render("No character yet."))
	default:
		lines = append(lines, sheetLines(m.character)...)
	}
	lines = append(lines, "", styles.Muted.Render("Press Esc to return to the narrative view."))
	return styles.JoinVertical(lines...)
}

func sheetLines(c *game.CharacterRecord) []string {
	lines := []string{styles.SubHeader.Render(c.Name)}
	if c.Description != "" {
		lines = append(lines, styles.Body.Render(c.Description))
	}
	nextXP := progression.NextLevelThreshold(c.Level)
	if c.Sheet != nil {
		nextXP = c.Sheet.Progression.NextLevelXP
	}
	vitals := fmt.Sprintf("Level %d · %s · HP %d/%d · XP %d", c.Level, words(c.Status), c.HP, c.MaxHP, c.Experience)
	// A rules character without a sheet has no known XP threshold.
	if c.Sheet != nil || c.RulesVersion != rulesVersionSRD {
		vitals += fmt.Sprintf("/%d", nextXP)
	}
	lines = append(lines, styles.Body.Render(vitals))
	if c.Location != "" {
		lines = append(lines, styles.Body.Render("Location: "+c.Location))
	}

	switch {
	case c.Sheet != nil:
		lines = append(lines, rulesLines(c.Sheet)...)
	case errors.Is(c.SheetError, game.ErrSheetLoadFailed):
		lines = append(lines, "", styles.StatusWarning.Render("The character sheet could not be loaded. Open this tab again to retry; the Logs tab says why."))
	case c.SheetError != nil:
		// As on the web: it says what is wrong with the saved build.
		lines = append(lines, "", styles.StatusWarning.Render("Rules sheet unavailable: "+c.SheetError.Error()))
	default:
		lines = append(lines, freeformLines(c)...)
	}
	if c.Crunch != nil {
		lines = append(lines, allocationLines(c.Crunch)...)
	}
	if c.Sheet != nil {
		lines = append(lines, "", styles.Muted.Render("This is part of the SRD 5.2.1 rules, not all of them."))
	}
	return lines
}

const rulesVersionSRD = string(domain.RulesVersionSRD521)

// freeformLines are the stats and abilities of a character without SRD rules.
func freeformLines(c *game.CharacterRecord) []string {
	var lines []string
	var stats map[string]any
	// Unreadable stats or abilities show as none, as they do in the web app.
	if json.Unmarshal(c.Stats, &stats) == nil && len(stats) > 0 {
		lines = section(lines, "Stats")
		for _, key := range slices.Sorted(maps.Keys(stats)) {
			lines = append(lines, styles.Body.Render("  "+words(key)+": "+statValue(stats[key])))
		}
	}
	var abilities []api.CharacterAbility
	if json.Unmarshal(c.Abilities, &abilities) == nil && len(abilities) > 0 {
		lines = section(lines, "Abilities")
		for _, ability := range abilities {
			line := "  ◆ " + ability.Name
			if ability.Description != "" {
				line += ": " + ability.Description
			}
			lines = append(lines, styles.Body.Render(line))
		}
	}
	return lines
}

// allocationLines are a crunch character's feats and skill points. The second
// heading differs from a derived sheet's "Skills", which are check modifiers.
func allocationLines(crunch *game.Allocations) []string {
	lines := section(nil, "Feats")
	if len(crunch.Feats) == 0 {
		lines = append(lines, styles.Muted.Render("  No feats have been granted yet."))
	}
	for _, feat := range crunch.Feats {
		line := "  ◆ " + feat.Name
		if feat.BonusValue != 0 {
			line += fmt.Sprintf(" (%+d %s)", feat.BonusValue, feat.BonusType)
		}
		if feat.Description != "" {
			line += ": " + feat.Description
		}
		lines = append(lines, styles.Body.Render(line))
	}
	lines = section(lines, "Skill points")
	if len(crunch.Skills) == 0 {
		lines = append(lines, styles.Muted.Render("  No skill points have been allocated yet."))
	}
	for _, skill := range crunch.Skills {
		line := fmt.Sprintf("  %s %d", skill.Name, skill.Points)
		if skill.BaseAbility != "" {
			line += " (" + words(skill.BaseAbility) + ")"
		}
		if skill.Description != "" {
			line += ": " + skill.Description
		}
		lines = append(lines, styles.Body.Render(line))
	}
	return lines
}

var abilityOrder = []string{"strength", "dexterity", "constitution", "intelligence", "wisdom", "charisma"}

// speciesCommands are the terminal commands that use a species trait.
var speciesCommands = map[string]string{
	srd521.TraitDragonbornBreath:  "/fight breath cone or /fight breath line",
	srd521.TraitDraconicFlight:    "/fight wings",
	srd521.TraitAdrenalineRush:    "/fight rush",
	srd521.TraitCloudsJaunt:       "/fight jaunt",
	srd521.TraitFiresBurn:         "/fight boon after a hit",
	srd521.TraitFrostsChill:       "/fight boon after a hit",
	srd521.TraitHillsTumble:       "/fight boon after a hit",
	srd521.TraitStonesEndurance:   "/fight stones-endurance when hit",
	srd521.TraitStormsThunder:     "/fight storms-thunder when hit",
	srd521.TraitLargeForm:         "/fight large-form",
	srd521.TraitNaturallyStealthy: "/fight hide",
	srd521.TraitStonecunning:      "/choose stonecunning",
	srd521.TraitClockworkDevice:   "/choices",
}

// rulesLines shows the server-derived values; it computes none of them.
func rulesLines(sheet *srd521.CharacterSheet) []string {
	var lines []string
	add := func(format string, args ...any) {
		lines = append(lines, styles.Body.Render("  "+fmt.Sprintf(format, args...)))
	}

	defenses := make([]string, 0, len(sheet.Defenses)+1)
	for _, name := range slices.Sorted(maps.Keys(sheet.Defenses)) {
		format := "%s %d"
		if name == "initiative" {
			format = "%s %+d"
		}
		defenses = append(defenses, fmt.Sprintf(format, words(name), sheet.Defenses[name].Value))
	}
	defenses = append(defenses, fmt.Sprintf("Proficiency %+d", sheet.Proficiency.Value))
	lines = append(lines, styles.Body.Render(strings.Join(defenses, " · ")))
	passive := sheet.PassivePerception
	lines = section(lines, fmt.Sprintf("Passive Perception %d", passive.Value.Value))
	add("%s", termList(passive.Derivation))
	for _, reason := range passive.Unavailable {
		add("Unavailable: %s", reason)
	}
	if speed := sheet.Speed; speed != nil {
		lines = section(lines, fmt.Sprintf("Speed %d feet", speed.Value))
		add("%s", termList(speed.Derivation))
	}
	if n := sheet.Exhaustion; n > 0 {
		add("Exhaustion %d: -%d to D20 Tests, -%d feet Speed", n, 2*n, srd521.ExhaustionSpeedFeet(n))
	}
	if n := sheet.RaiseDeadPenalty; n > 0 {
		add("Back from the dead: -%d to D20 Tests, one less after each Long Rest", n)
	}
	if sheet.Strain != "" {
		add("%s", sheet.Strain)
	}
	for _, curse := range sheet.Curses {
		add("Curse (%s): %s", curse.Name, curse.Effect)
	}
	for _, penalty := range sheet.ArmorPenalties {
		add("%s", penalty)
	}
	if srd521.IsBarbarianFixture(sheet) {
		add("The terminal has no Barbarian movement or armor commands; use the web app.")
	}
	if srd521.IsBardFixture(sheet) {
		add("Skill values include Jack of All Trades. The terminal has no skill check command; confirm skill checks in the web app.")
	}

	if srd521.IsCreationChoiceFixture(sheet) {
		add("This character has no Armor Class, attacks, spells or class features yet. They come with the choice below, once it is confirmed.")
	}
	if len(sheet.FeatGrants) > 0 {
		lines = section(lines, "Feats")
		for _, g := range sheet.FeatGrants {
			switch {
			case g.Feat != "" && g.Increases != "":
				add("%s: %s (%s)", g.Label, g.Name, g.Increases)
			case g.Feat != "" && g.Detail != "":
				add("%s: %s (%s)", g.Label, g.Name, g.Detail)
			case g.Feat != "":
				add("%s: %s", g.Label, g.Name)
			case g.Unavailable != "":
				add("%s: unavailable. %s", g.Label, g.Unavailable)
			case len(g.Compose) > 0:
				add("%s: open", g.Label)
				for _, entry := range g.Compose {
					add("  Several linked choices: /choose %s", entry)
				}
			default:
				add("%s: open", g.Label)
			}
			for _, offer := range g.InitiateSpells {
				if len(offer.Chosen) > 0 {
					add("  To change one %s spell: /choose replace/magic-initiate/list=%s+drop=ID+add=ID", offer.List, offer.List)
					add("  Your %s spells: %s", offer.List, optionIDs(offer.Chosen))
				}
				add("  %s cantrips: %s", offer.List, optionIDs(offer.Cantrips))
				add("  %s level 1 spells: %s", offer.List, optionIDs(offer.Spells))
			}
		}
	}
	if len(sheet.CreationChoices) > 0 {
		heading := "Open creation choice (taken once)"
		if srd521.IsFeatSelectionFixture(sheet) {
			heading = "Open feat grant (taken once)"
		}
		if sheet.CreationChoices[0].Kind == srd521.ChooseWarlock {
			heading = "Open Warlock choice (replacements: /choose replace-invocation/OLD/NEW, replace-cantrip/…, replace-spell/…)"
		}
		if sheet.CreationChoices[0].Kind == srd521.ChoosePaladinSpells {
			heading = "Open Paladin spell preparation"
		}
		lines = section(lines, heading)
		for _, choice := range sheet.CreationChoices {
			add("/choose %s: %s", choice.EntryID, choice.Label)
		}
	}

	if familiar := sheet.Familiar; familiar != nil {
		lines = section(lines, "Familiar: "+familiar.Name)
		add("In a fight it Dodges unless you say otherwise.")
		for _, order := range familiar.Orders {
			add("/fight familiar %s: it %s", order.ID, order.What)
		}
		if len(familiar.Strikes) > 0 {
			add("/fight familiar strike TARGET-ID: it attacks in place of one of your attacks")
		}
	}

	if groups := sheet.LevelChoices(); len(groups) > 0 && sheet.Progression.CurrentXP >= sheet.Progression.NextLevelXP {
		lines = section(lines, "Next level (/advance fixed or /advance roll, then each choice)")
		for _, g := range groups {
			form := "ID"
			if len(g.Replace) > 0 {
				form = "OLD/NEW"
			}
			add("%s: %s/%s, %s", g.Label, g.Verb, form, map[bool]string{true: "optional", false: fmt.Sprintf("choose %d", g.Count)}[len(g.Replace) > 0])
			if len(g.Replace) > 0 {
				add("  OLD: %s", strings.Join(g.Replace, ", "))
			}
			add("  %s", strings.Join(g.Options, ", "))
		}
	}

	if r := sheet.PaladinReplacement; r != nil {
		lines = section(lines, "Replace one prepared spell (/choose swap-paladin-spell/OLD/NEW)")
		ids := func(choices []srd521.SpellChoice) string {
			out := make([]string, len(choices))
			for i, c := range choices {
				out[i] = c.ID
			}
			return strings.Join(out, ", ")
		}
		add("OLD: %s", ids(r.From))
		add("NEW: %s", ids(r.To))
	}

	if swap := sheet.RangerSwap; swap != nil {
		lines = section(lines, swap.Label+" (after a Long Rest)")
		add("/choose %s/OLD/NEW", swap.Verb)
		add("OLD: %s", strings.Join(swap.Replace, ", "))
		add("NEW: %s", strings.Join(swap.Options, ", "))
	}

	if saves := sheet.DeathSaves; saves != nil {
		switch {
		case saves.Dead:
			lines = section(lines, "Dead")
		case saves.Stable:
			lines = section(lines, "At 0 HP: Unconscious")
			add("Stable at 0 HP; still Unconscious.")
		default:
			lines = section(lines, "At 0 HP: Unconscious")
			add("Death Saving Throws: %d successes, %d failures.", saves.Successes, saves.Failures)
		}
	}
	if fall := sheet.Fall; fall != nil {
		lines = section(lines, "Declared fall")
		if fall.HeightFeet == nil {
			add("A declared fall is waiting. /fall shows why it needs a GM ruling.")
		} else {
			landing := "solid ground"
			if fall.Landing == "water" {
				landing = "water"
			}
			add("A fall of %d feet onto %s is waiting. Preview it with /fall.", *fall.HeightFeet, landing)
		}
	}
	if effect := sheet.SaveDamage; effect != nil {
		lines = section(lines, "Declared saving throw")
		if effect.Ability == "" {
			add("A declared effect is waiting. /saving-throw shows why it needs a GM ruling.")
		} else {
			against := "a DC you don't know"
			if effect.DC != nil {
				against = fmt.Sprintf("DC %d", *effect.DC)
			}
			add("%s save against %s for half of %dd%d %s damage is waiting. Preview it with /saving-throw.", words(effect.Ability), against, effect.DiceCount, effect.DieSides, words(effect.DamageType))
		}
	}
	if len(sheet.Resistances) > 0 {
		lines = section(lines, "Damage Resistances")
		for _, source := range sheet.Resistances {
			add("%s: %s (ends: %s)", words(source.DamageType), source.Name, source.Ends)
			add("  Origin: %s", source.Origin)
		}
	}
	if len(sheet.Senses) > 0 {
		lines = section(lines, "Senses")
		for _, sense := range sheet.Senses {
			add("%s: %d feet", sense.Label, sense.Feet)
		}
	}
	if sheet.Prone {
		lines = section(lines, "Conditions")
		add("Prone")
	}

	lines = section(lines, "Abilities and saves")
	if sheet.StartingScores != "" {
		add("%s", sheet.StartingScores)
	}
	for _, name := range abilityOrder {
		ability := sheet.Abilities[name]
		add("%s %d (%+d), save %+d", words(name), ability.Score, ability.Modifier.Value, sheet.Saves[name].Value)
	}
	lines = section(lines, "Skills")
	skills := make([]string, 0, len(sheet.Skills))
	for _, name := range slices.Sorted(maps.Keys(sheet.Skills)) {
		skills = append(skills, fmt.Sprintf("%s %+d", words(name), sheet.Skills[name].Value))
	}
	add("%s", strings.Join(skills, " · "))

	if len(sheet.Resources) > 0 {
		lines = section(lines, "Resources")
		for _, resource := range sheet.Resources {
			add("%s %d/%d", resource.Label, resource.Current, resource.Maximum)
		}
		if dc := sheet.FocusSaveDC; dc != nil {
			add("Focus save DC %d", dc.Value)
		}
	}
	if len(sheet.Capabilities) > 0 {
		lines = section(lines, "Capabilities")
		for _, capability := range sheet.Capabilities {
			support := "read only"
			switch {
			case capability.ID == srd521.FeatureFeralInstinct && srd521.IsClassFeatureFixture(sheet):
				support = "supported; encounters and their Initiative rolls start in the web client"
			case capability.ID == srd521.FeatureDangerSense && srd521.IsClassFeatureFixture(sheet):
				support = "supported on /saving-throw; roll other Dexterity saves in the web client"
			case capability.ID == srd521.FeatureEvasion && srd521.IsClassFeatureFixture(sheet):
				support = "supported on /saving-throw"
			case capability.ID == srd521.FeatureRage && srd521.IsClassFeatureFixture(sheet):
				support = "entry, extension and ending only, in web client encounters"
			case capability.ID == srd521.FeatureIndomitableMight && srd521.IsClassFeatureFixture(sheet):
				support = "supported on Strength checks and saves"
			case capability.ID == srd521.FeatureSlowFall && srd521.IsMonkFixture(sheet):
				support = "supported on /fall slow-fall"
			case slices.Contains([]string{srd521.FeaturePrimalKnowledge, srd521.FeatureBrutalStrike, srd521.FeatureImprovedBrutalStrike, srd521.FeatureRelentlessRage, srd521.FeaturePersistentRage, srd521.FeatureFrenzy, srd521.FeatureTacticalShift, srd521.FeatureArchdruid, srd521.FeatureImprovedBrutalStrike17, srd521.FeatureMindlessRage, srd521.FeatureIntimidatingPresence, srd521.FeatureLandsAid, srd521.FeatureNaturesSanctuary}, capability.ID) && srd521.IsClassFeatureFixture(sheet),
				slices.Contains([]string{srd521.FeatureMartialArts, srd521.FeatureWholenessOfBody, srd521.FeatureFleetStep}, capability.ID) && srd521.IsMonkFixture(sheet):
				support = "supported in web client encounters; the TUI has none"
			case capability.ID == srd521.FeatureMonksFocus && srd521.IsMonkFixture(sheet):
				support = "points and save DC; the Monk features that spend Focus run in web client encounters"
			case slices.Contains([]string{srd521.FeatureFlurryOfBlows, srd521.FeatureUncannyMetabolism, srd521.FeatureStunningStrike, srd521.FeatureSuperiorDefense, srd521.FeatureQuiveringPalm}, capability.ID) && srd521.IsMonkFixture(sheet):
				support = "supported in web client encounters; the TUI has none"
			case (capability.ID == srd521.FeatureLayOnHands || capability.ID == srd521.FeatureRadiantStrikes) && srd521.IsPaladinFixture(sheet):
				support = "supported in web client encounters; the TUI has none"
			case capability.ID == srd521.FeatureDarkOnesBlessing && srd521.WarlockLevel(sheet) > 0:
				support = "supported when your action in a web client encounter drops an enemy to 0 Hit Points"
			case capability.ID == srd521.FeatureAuraOfProtection && srd521.IsPaladinFixture(sheet):
				support = "supported on your saving throws"
			case capability.ID == srd521.FeatureAuraOfCourage && srd521.IsPaladinFixture(sheet):
				support = "supported on your ability checks and in web client encounters; the TUI has no encounter command"
			case capability.ID == srd521.FeatureRestoringTouch && srd521.IsPaladinFixture(sheet):
				support = "supported in web client encounters; the TUI has none"
			case capability.ID == srd521.FeatureAuraExpansion && srd521.IsPaladinFixture(sheet):
				support = "the 30-foot radius is a rule; only your own aura is read in play"
			case capability.ID == srd521.FeatureDisciplinedSurvivor && srd521.IsMonkFixture(sheet):
				support = "supported on a declared save in the web client only"
			case (capability.ID == srd521.FeatureDeflectAttacks || capability.ID == srd521.FeatureExtraAttack) && srd521.IsMonkFixture(sheet):
				support = "supported in web client encounters; the TUI has none"
			case (capability.ID == srd521.FeatureInnateSorcery || capability.ID == srd521.FeatureDragonWings) && srd521.IsClassFeatureFixture(sheet):
				support = "supported in web client encounters; the TUI has none"
			case (capability.ID == srd521.FeatureSecondWind || capability.ID == srd521.ActionSurge || capability.ID == srd521.FeatureExtraAttack) && srd521.IsClassFeatureFixture(sheet):
				support = "supported in web client encounters; the TUI has none"
			case slices.Contains([]string{srd521.FeatureBardicInspiration, srd521.FeatureFontOfInspiration, srd521.FeatureSuperiorInspiration, srd521.FeatureFontOfMagic, srd521.FeatureMagicalCunning, srd521.FeaturePactOfTheBlade}, capability.ID) && srd521.IsClassFeatureFixture(sheet):
				support = "web client only; the TUI has no command"
			case capability.ID == srd521.FeatureGiftOfTheProtectors && srd521.IsClassFeatureFixture(sheet):
				support = "names are written in the web client; the rescue applies wherever you take damage"
			case capability.ID == srd521.FeatureIndomitable && srd521.IsClassFeatureFixture(sheet):
				support = "supported on a declared save in the web client only"
			case slices.Contains([]string{srd521.FeatureSneakAttack, srd521.FeatureSteadyAim, srd521.FeatureUncannyDodge, srd521.FeatureElusive}, capability.ID) && srd521.IsRogueFixture(sheet):
				support = "supported in web client encounters; the TUI has none"
			case capability.ID == srd521.FeatureSupremeSneak && srd521.IsRogueFixture(sheet):
				support = "Stealth Attack is a Cunning Strike choice in web client encounters; the TUI has none"
			case capability.ID == srd521.FeatureStrokeOfLuck && srd521.IsRogueFixture(sheet):
				support = "supported on a declared save in the web client only"
			case capability.ID == srd521.FeatureReliableTalent && srd521.IsRogueFixture(sheet):
				support = "supported on proficient skill checks"
			case capability.Playable && speciesCommands[capability.ID] != "":
				support = "use " + speciesCommands[capability.ID]
			case capability.Playable && capability.ID == srd521.TraitRelentlessEndurance:
				support = "applies by itself wherever you take damage"
			case capability.ID == "tactical-mind":
				support = "saved failed-check window only"
			case capability.Playable:
				support = "supported"
			}
			add("%s (%s)", capability.Label, support)
		}
	}
	if book := sheet.Spellbook; book != nil {
		lines = section(lines, "Spellbook")
		add("%s spellbook, %d lb, %d pages. Only you or an Identify reader can read it.", book.Size, book.WeightLb, book.Pages)
		if book.Appearance != "" || book.Material != "" {
			add("Appearance: %s · Material: %s", book.Appearance, book.Material)
		}
		add("Cantrips: %s", strings.Join(book.Cantrips, ", "))
		add("Book: %s", strings.Join(book.Book, ", "))
		add("Prepared (%d of %d): %s", len(book.Prepared), book.PreparedMax, strings.Join(book.Prepared, ", "))
		if len(book.Signature) > 0 {
			add("Signature Spells (always prepared): %s", strings.Join(book.Signature, ", "))
		}
		if len(book.Savant) > 0 {
			add("Evocation Savant (added free): %s", strings.Join(book.Savant, ", "))
		}
		if len(book.Mastery) > 0 {
			add("Spell Mastery (always prepared): %s", strings.Join(book.Mastery, ", "))
		}
		add("Casting these spells is not playable yet.")
	}
	if casting := sheet.Spellcasting; casting != nil {
		lines = section(lines, "Spellcasting")
		add("Casting ability: %s (%+d)", words(casting.Ability), casting.Modifier.Value)
		light := false
		for _, spell := range casting.Spells {
			if spell.GrantedAction {
				add("%s · Granted action", spell.Label)
				continue
			}
			known, prepared, use := "Unknown", "Not prepared", "Effect unavailable"
			if spell.Known {
				known = "Known"
			}
			if spell.Prepared {
				prepared = "Prepared"
			}
			if spell.Playable {
				use = "Supported"
				light = light || spell.ID == "light"
			}
			add("%s · %s · %s · %s", spell.Label, known, prepared, use)
		}
		if c := sheet.Concentration; c != nil {
			add("Concentration: %s, expires %s", c.SpellLabel, game.FormatCampaignTime(c.ExpiresAt))
		} else {
			add("No concentration effect active.")
		}
		switch active := sheet.Light; {
		case active != nil:
			item := sheet.LightItem
			if item == "" {
				item = "an object you no longer carry"
			}
			covered := ""
			if active.Covered {
				covered = " Covered: it sheds no light until uncovered."
			}
			add("Light on %s (%s), expires %s.%s", item, active.Color, game.FormatCampaignTime(active.ExpiresAt), covered)
		case light:
			add("No Light active.")
		}
	}
	if len(sheet.Doors) > 0 {
		lines = section(lines, "Doors here")
		for _, door := range sheet.Doors {
			if door.State == "" {
				add("%s", door.Name)
			} else {
				add("%s (%s)", door.Name, door.State)
			}
		}
	}
	if len(sheet.TravelPaces) > 0 {
		lines = section(lines, "Travel")
		add("A known route with declared facts leads from here.")
	}
	return lines
}

// optionIDs lists the IDs a /choose entry takes.
func optionIDs(options []srd521.CreationOption) string {
	ids := make([]string, len(options))
	for i, o := range options {
		ids[i] = o.ID
	}
	return strings.Join(ids, ", ")
}

// termList writes a derived value's terms with the source of each.
func termList(terms []srd521.Term) string {
	parts := make([]string, len(terms))
	for i, term := range terms {
		parts[i] = fmt.Sprintf("%s %+d [%s]", term.Label, term.Value, strings.TrimPrefix(term.SourceID, "srd-5.2.1:content/"))
	}
	return strings.Join(parts, "\n  ")
}

// section appends a blank line and a heading.
func section(lines []string, title string) []string {
	return append(lines, "", styles.SubHeader.Render(title))
}

// words turns a saved key such as "armor-class" into "Armor class".
func words(key string) string {
	text := []rune(strings.NewReplacer("-", " ", "_", " ").Replace(key))
	if len(text) > 0 {
		text[0] = unicode.ToUpper(text[0])
	}
	return string(text)
}

// statValue is a saved free-form stat as text.
func statValue(value any) string {
	switch value := value.(type) {
	case string:
		if value != "" {
			return value
		}
	case nil:
	case []any:
		parts := make([]string, len(value))
		for i, part := range value {
			parts[i] = statValue(part)
		}
		if len(parts) > 0 {
			return strings.Join(parts, ", ")
		}
	default:
		if data, err := json.Marshal(value); err == nil {
			return string(data)
		}
	}
	return "—"
}
