package srd521

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// SRD 5.2.1 pp. 20–22, 83 (adapted, see Attribution). These are
// deterministic records only. No client roll or GM decision is authoritative.
type AbilityRecord struct {
	Method     string
	Rolls      []int
	Base       map[string]int
	Background string
	Increases  map[string]int
}

var backgroundAbilities = map[string][3]string{
	"acolyte":  {"intelligence", "wisdom", "charisma"},
	"criminal": {"dexterity", "constitution", "intelligence"},
	"sage":     {"constitution", "intelligence", "wisdom"},
	"soldier":  {"strength", "dexterity", "constitution"},
}

// RolledScores rebuilds the six assignable totals from trusted dice.
func RolledScores(dice []int) ([]int, error) {
	if len(dice) != 24 {
		return nil, errors.New("expected six groups of four dice")
	}
	var totals []int
	for group := range slices.Chunk(dice, 4) {
		sum, low := 0, 6
		for _, d := range group {
			if d < 1 || d > 6 {
				return nil, errors.New("invalid ability die")
			}
			sum += d
			low = min(low, d)
		}
		totals = append(totals, sum-low)
	}
	return totals, nil
}

// Scores validates the entire assignment before applying one background.
func (a AbilityRecord) Scores() (map[string]int, error) {
	allowed, ok := backgroundAbilities[a.Background]
	if !ok {
		return nil, errors.New("invalid creation ability assignment")
	}
	return a.scoresFor(allowed)
}

func (a AbilityRecord) scoresFor(allowed [3]string) (map[string]int, error) {
	invalid := errors.New("invalid creation ability assignment")
	if len(a.Base) != 6 || a.Method != "random" && len(a.Rolls) > 0 {
		return nil, invalid
	}
	var expected []int
	switch a.Method {
	case "standard":
		expected = []int{8, 10, 12, 13, 14, 15}
	case "random":
		var err error
		expected, err = RolledScores(a.Rolls)
		if err != nil {
			return nil, err
		}
		slices.Sort(expected)
	case "point-cost":
	default:
		return nil, invalid
	}

	spent, total := 0, 0
	var assigned []int
	out := map[string]int{}
	for _, name := range abilityNames {
		score := a.Base[name]
		if score < 3 || score > 18 {
			return nil, invalid
		}
		if a.Method == "point-cost" {
			if score < 8 || score > 15 {
				return nil, invalid
			}
			spent += pointCosts[score-8]
		}
		assigned = append(assigned, score)
		out[name] = score
	}
	slices.Sort(assigned)
	if spent > 27 || expected != nil && !slices.Equal(assigned, expected) {
		return nil, invalid
	}
	for name, n := range a.Increases {
		if !slices.Contains(allowed[:], name) || n < 1 || n > 2 || out[name]+n > 20 {
			return nil, invalid
		}
		total += n
		out[name] += n
	}
	if total != 3 {
		return nil, invalid
	}
	return out, nil
}

// LanguageStep keeps each explicit choice or trusted roll, including repeats.
// A zero roll denotes a manual choice.
type LanguageStep struct {
	Language string
	Roll     int
}

// CreationLanguages replays a partial history. A repeated roll consumes a
// step but leaves the slot open. The caller must require complete to finish.
func CreationLanguages(history []LanguageStep) (records []LanguageProvenance, complete bool, err error) {
	rows := languageRows
	records = []LanguageProvenance{{"Common", "creation", languageTableSource}}
	for _, step := range history {
		index := slices.Index(StandardLanguages, step.Language)
		if len(records) == 3 || index <= 0 || step.Roll < 0 || step.Roll > len(rows) || step.Roll != 0 && rows[step.Roll-1] != index {
			return nil, false, errors.New("invalid creation language")
		}
		if len(records) == 2 && records[1].Language == step.Language {
			if step.Roll == 0 {
				return nil, false, errors.New("choose a distinct language")
			}
			continue
		}
		records = append(records, LanguageProvenance{step.Language, "creation", languageTableSource})
	}
	return records, len(records) == 3, nil
}

// AlignmentAllowed requires an approval supplied by the trusted owner.
func AlignmentAllowed(name string, approved bool) bool {
	switch name {
	case "Lawful Good", "Neutral Good", "Chaotic Good", "Lawful Neutral", "Neutral", "Chaotic Neutral":
		return true
	case "Lawful Evil", "Neutral Evil", "Chaotic Evil":
		return approved
	}
	return false
}

const ChooseOrigin = "choose-origin"

var languageRows = [...]int{1, 2, 3, 3, 4, 4, 5, 6, 7, 8, 8, 9}

// OriginRecord is stored only on the explicitly entitled creation fixture.
// The background is a preselected identity, never a request for equipment.
var pointCosts = [...]int{0, 1, 2, 3, 4, 5, 7, 9}

type OriginRecord struct {
	Alignment  string               `json:"alignment,omitempty"`
	Method     string               `json:"method,omitempty"`
	Assigned   []int                `json:"assigned,omitempty"`
	Adjustment map[string]int       `json:"adjustment,omitempty"`
	Languages  []LanguageProvenance `json:"languages,omitempty"`
	Version    string               `json:"version"`
	Background string               `json:"background"`
	History    []LanguageStep       `json:"history,omitempty"`
	Rolls      []int                `json:"rolls,omitempty"`
}

func languageEntry(name string) string {
	return "language-" + strings.ToLower(strings.ReplaceAll(name, " ", "-"))
}

func (o OriginRecord) options() ([]CreationChoice, error) {
	if _, ok := originBackgrounds[o.Background]; !ok || o.Version != "5.2.1" {
		return nil, errors.New("unsupported origin")
	}
	records, complete, err := CreationLanguages(o.History)
	if err != nil {
		return nil, err
	}
	var choices []CreationChoice
	add := func(id, label string) {
		choices = append(choices, CreationChoice{Kind: ChooseOrigin, EntryID: id, Label: label})
	}
	if len(o.History) > 0 && !matchingLanguageSources(records, o.Languages) || len(o.History) == 0 && len(o.Languages) > 0 {
		return nil, errors.New("invalid language provenance")
	}
	if o.Alignment == "" {
		for _, name := range alignments {
			add(alignmentEntry(name), "Record "+name)
		}
	} else if !AlignmentAllowed(o.Alignment, true) {
		return nil, errors.New("invalid alignment")
	}
	if !complete {
		for _, name := range StandardLanguages[1:] {
			if len(records) == 2 && name == records[1].Language {
				continue
			}
			add(languageEntry(name), "Choose "+name)
		}
		add("roll-language", "Roll 1d12 for a standard language. A repeated roll leaves the choice open.")
	}
	next, err := o.assignments()
	if err != nil {
		return nil, err
	}
	for _, id := range slices.Sorted(maps.Keys(next)) {
		label := strings.ReplaceAll(id, "-", " ")
		if strings.HasPrefix(id, "increase-") {
			var changes []string
			for _, ability := range abilityNames {
				if n := next[id].Adjustment[ability]; n > 0 {
					changes = append(changes, fmt.Sprintf("%s +%d", ability, n))
				}
			}
			label = o.Background + " adjustment: " + strings.Join(changes, ", ")
		}
		if id == "method-standard" {
			label = "Use Standard Array"
		}
		if id == "method-point-cost" {
			label = "Use Point Cost (27 points)"
		}
		add(id, label)
	}
	if o.Method == "" {
		add("roll-abilities", "Roll six sets of 4d6 once, keeping the highest three in each set.")
	}
	return choices, nil
}

// Confirm rechecks the open option and consumes dice only inside the owner's
// transaction. A rejected roll leaves the receiver unchanged.
func (o *OriginRecord) Confirm(entry string, dice Dice, approved bool) error {
	choices, err := o.options()
	i := slices.IndexFunc(choices, func(c CreationChoice) bool { return c.EntryID == entry })
	if err != nil || i < 0 {
		return errors.New("unavailable origin choice")
	}
	next, _ := o.assignments()
	if n, ok := next[entry]; ok {
		*o = n
		return nil
	}
	if name := AlignmentChoice(entry); name != "" {
		if !AlignmentAllowed(name, approved) {
			return errors.New("unavailable alignment")
		}
		o.Alignment = name
		return nil
	}
	switch entry {
	case "roll-abilities":
		rolls := make([]int, 24)
		for i := range rolls {
			rolls[i] = dice.Intn(6) + 1
		}
		if _, err := RolledScores(rolls); err != nil {
			return err
		}
		o.Method = "random"
		o.Rolls = rolls
		return nil
	case "roll-language":
		roll := dice.Intn(12) + 1
		if roll < 1 || roll > 12 {
			return errors.New("invalid language roll")
		}
		o.History = append(o.History, LanguageStep{StandardLanguages[languageRows[roll-1]], roll})
	default:
		for _, name := range StandardLanguages[1:] {
			if languageEntry(name) == entry {
				o.History = append(o.History, LanguageStep{Language: name})
				o.Languages, _, err = CreationLanguages(o.History)
				return err
			}
		}
		return errors.New("unavailable language")
	}
	o.Languages, _, err = CreationLanguages(o.History)
	return err
}

var alignments = []string{"Lawful Good", "Neutral Good", "Chaotic Good", "Lawful Neutral", "Neutral", "Chaotic Neutral", "Lawful Evil", "Neutral Evil", "Chaotic Evil"}

func alignmentEntry(name string) string {
	return "alignment-" + strings.ToLower(strings.ReplaceAll(name, " ", "-"))
}
func AlignmentChoice(entry string) string {
	for _, name := range alignments {
		if alignmentEntry(name) == entry {
			return name
		}
	}
	return ""
}

// PrivateOriginResults requires an owner-authorized, projected fixture.
// Never attach these lines to an action receipt, discovery or history.
func PrivateOriginResults(stats []byte) []string {
	var envelope struct {
		Build    Build           `json:"srd521"`
		Creation json.RawMessage `json:"srd521_creation"`
	}
	if json.Unmarshal(stats, &envelope) != nil {
		return nil
	}
	if b := &envelope.Build; b.Class == "ranger" && b.Features != nil && b.Features.Entitled && b.Features.Profile == FeatureFixtureProfile && len(b.Features.DeftLanguages) == 2 && len(b.Expertise) > 0 {
		return []string{"Deft Explorer: Expertise in " + b.Expertise[0], "Deft Explorer languages: " + strings.Join(b.Features.DeftLanguages, ", ") + " (" + languageTableSource + ")"}
	}
	if f := envelope.Build.FeatSelection; f != nil && f.Profile == FeatSelectionFixtureProfile && f.Entitled {
		var records []string
		if f.BackgroundChoice != nil && f.backgroundValid(1) {
			if c := f.BackgroundChoice.Campaign; c != nil {
				if f.BackgroundChoice.Entry == "" {
					return []string{"Choose a published campaign background. If none is available, ask the GM to publish one."}
				}
				_, _, label, err := c.resolve(f.BackgroundChoice.Entry)
				if err != nil {
					return nil
				}
				records = append(records, label)
			} else if pack, ok := backgroundEntry(f.BackgroundChoice.Entry); ok {
				records = append(records, pack.summary())
			} else {
				return []string{"Choose one background and its starting equipment."}
			}
		}
		if h := f.HumanChoice; h != nil && f.humanValid(1, CharacterSize(stats)) {
			if h.Skill == nil {
				return append(records, "Choose a Human size and one Skillful proficiency.")
			}
			records = append(records, humanSummary(CharacterSize(stats), h.Skill.ID))
		}
		return records
	}
	if len(envelope.Creation) > 0 {
		var c struct {
			Scores *startingScores `json:"ability_scores"`
		}
		pending, _, err := scoreOptions(envelope.Creation, &envelope.Build)
		if err != nil {
			return nil
		}
		if pending != nil {
			return privateScoreLines(pending.Record.Rolls)
		}
		if json.Unmarshal(envelope.Creation, &c) == nil && c.Scores != nil && c.Scores.Method == "random" && startingScoreSummary(envelope.Creation, envelope.Build.Class) != "" {
			return privateScoreLines(c.Scores.Rolls)
		}
	}
	f := envelope.Build.CreationChoices
	if f == nil || !f.Entitled || f.Profile != CreationChoiceFixtureProfile || f.Origin == nil {
		return nil
	}
	o := f.Origin
	if _, err := o.options(); err != nil {
		return nil
	}
	var lines []string
	seen := map[string]bool{}
	for _, step := range o.History {
		if step.Roll != 0 {
			line := fmt.Sprintf("d12: %d — %s", step.Roll, step.Language)
			if seen[step.Language] {
				line += " (repeat, no new language)"
			}
			lines = append(lines, line)
		}
		seen[step.Language] = true
	}
	lines = append(lines, privateScoreLines(o.Rolls)...)
	languages, _, _ := CreationLanguages(o.History)
	names := make([]string, 0, len(languages))
	for _, l := range languages {
		names = append(names, l.Language)
	}
	lines = append(lines, "Languages (communicate, read and write): "+strings.Join(names, ", "))
	if o.Alignment != "" {
		lines = append(lines, "Alignment: "+o.Alignment)
	}
	return lines
}
func privateScoreLines(rolls []int) []string {
	var lines []string
	if totals, err := RolledScores(rolls); err == nil {
		for i, total := range totals {
			lines = append(lines, fmt.Sprintf("4d6: %v → %d", rolls[i*4:i*4+4], total))
		}
	}
	return lines
}

// Before #2097 the same table used the content prefix. Accept only that
// exact alias on reload. New confirmations use the shared mechanic key.
func matchingLanguageSources(expected, saved []LanguageProvenance) bool {
	return slices.EqualFunc(expected, saved, func(want, got LanguageProvenance) bool {
		if got.SourceID == prefix+"languages/character-creation-tables" {
			got.SourceID = languageTableSource
		}
		return want == got
	})
}
