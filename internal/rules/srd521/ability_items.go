package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
)

// Magic items that change an ability score beyond what worn_effects.go says of
// them (SRD 5.2.1 "Magic Items A-Z", pp. 209-250; adapted, see Attribution):
// the Hit Points a higher Constitution gives, and the manuals and tomes that
// raise a score for good.
const (
	AmuletOfHealthID    = "amulet-of-health"
	BeltOfDwarvenkindID = "belt-of-dwarvenkind"

	// ItemHitPointsKey is, in a character's stats, the part of its saved Hit
	// Point maximum that magic gave through a higher Constitution. The engine
	// keeps it in step with the items after each confirmed action.
	ItemHitPointsKey = "srd521_item_hp"
	// StudiedKey lists in a character's stats what finished manuals and tomes
	// added to its scores.
	StudiedKey = "srd521_studied"
	// BookStudyKey lists on a manual or tome the sessions spent studying it, and
	// BookSpentKey is the campaign second it lost its magic.
	BookStudyKey = "srd521_study"
	BookSpentKey = "srd521_magic_spent_at"

	// A book takes bookHours of study within bookWindow, and Edda counts them in
	// sessions of BookSessionHours. It raises its score by bookRaise, to
	// bookHighest at most, and has its magic back after bookCentury.
	BookSessionHours = 8
	bookHours        = 48
	bookWindow       = 6 * 86400
	bookRaise        = 2
	bookHighest      = 30
	bookCentury      = 100 * 365 * 86400
)

// abilityBooks are the manuals and tomes and the score each raises.
var abilityBooks = map[string]string{
	"manual-of-bodily-health":          "constitution",
	"manual-of-gainful-exercise":       "strength",
	"manual-of-quickness-of-action":    "dexterity",
	"tome-of-clear-thought":            "intelligence",
	"tome-of-leadership-and-influence": "charisma",
	"tome-of-understanding":            "wisdom",
}

// StudySession is one session of BookSessionHours: who studied, and the
// campaign second it began.
type StudySession struct {
	By   string `json:"by"`
	From int    `json:"from"`
}

// AbilityBook is a manual or tome that raises an ability score.
type AbilityBook struct {
	Family, Name, Ability string
	Sessions              []StudySession
	// SpentAt is when it lost its magic, or nil.
	SpentAt *int
}

// ReadAbilityBook reads the manual or tome an item record is.
func ReadAbilityBook(properties []byte) (AbilityBook, bool) {
	m, ok := ReadMagicItem(properties)
	if !ok || abilityBooks[m.Family] == "" {
		return AbilityBook{}, false
	}
	var saved struct {
		Sessions []StudySession `json:"srd521_study"`
		SpentAt  *int           `json:"srd521_magic_spent_at"`
	}
	if json.Unmarshal(properties, &saved) != nil {
		return AbilityBook{}, false
	}
	return AbilityBook{Family: m.Family, Name: m.Name, Ability: abilityBooks[m.Family], Sessions: saved.Sessions, SpentAt: saved.SpentAt}, true
}

// recent are the sessions, of anyone, that still count when the next one begins
// at campaign second now: all of a character's study has to fit in six days.
func (b AbilityBook) recent(now int) []StudySession {
	end := now + BookSessionHours*3600
	return slices.DeleteFunc(slices.Clone(b.Sessions), func(s StudySession) bool { return s.From > now || end-s.From > bookWindow })
}

// HoursStudied are the hours a character's sessions before campaign second now
// count for.
func (b AbilityBook) HoursStudied(by string, now int) int {
	hours := 0
	for _, s := range b.recent(now) {
		if s.By == by {
			hours += BookSessionHours
		}
	}
	return hours
}

// returned is the second a spent book's magic comes back.
func (b AbilityBook) returned() int {
	if b.SpentAt == nil {
		return 0
	}
	return *b.SpentAt + bookCentury
}

func (b AbilityBook) magicAt(now int) bool { return b.SpentAt == nil || now >= b.returned() }

// StudyReason names why the character can't study the book now, or "".
func (b AbilityBook) StudyReason(sheet *CharacterSheet, now int) string {
	switch {
	case !b.magicAt(now):
		return "Its magic is spent: it comes back a century after someone finished studying it."
	case sheet.ownScore(b.Ability) >= bookHighest:
		return fmt.Sprintf("Your %s is already %d, the most this book can give.", abilityLabels[b.Ability], bookHighest)
	}
	return ""
}

// StudyReceipt is one session with a manual or tome and what it finished.
type StudyReceipt struct {
	Ability string `json:"ability"`
	// Hours are studied so far within the six days, of HoursNeeded.
	Hours       int `json:"hours"`
	HoursNeeded int `json:"hours_needed"`
	// ScoreBefore and ScoreAfter are the character's own score, without what it
	// wears. They differ once the study is finished.
	ScoreBefore int `json:"score_before"`
	ScoreAfter  int `json:"score_after"`
	// Sessions are the ones the book keeps, none once its magic is spent, and
	// Studied is what the character gains, or nil.
	Sessions []StudySession `json:"-"`
	Studied  *Studied       `json:"-"`
}

// Finished reports that the last session completed the study.
func (s *StudyReceipt) Finished() bool { return s.Studied != nil }

// Study spends one session on the book from campaign second now.
func (b AbilityBook) Study(sheet *CharacterSheet, level int, by string, now int) (*StudyReceipt, error) {
	if reason := b.StudyReason(sheet, now); reason != "" {
		return nil, fmt.Errorf("%s", reason)
	}
	score := sheet.ownScore(b.Ability)
	s := &StudyReceipt{Ability: b.Ability, Hours: b.HoursStudied(by, now) + BookSessionHours, HoursNeeded: bookHours, ScoreBefore: score, ScoreAfter: score, Sessions: append(b.recent(now), StudySession{by, now})}
	if s.Hours >= bookHours {
		s.ScoreAfter, s.Sessions = min(bookHighest, score+bookRaise), []StudySession{}
		s.Studied = &Studied{Item: b.Family, Raised: s.ScoreAfter - score, At: now + BookSessionHours*3600, Level: level}
	}
	return s, nil
}

// Studied is what one finished manual or tome added to a character's score, at
// which campaign second and character level.
type Studied struct {
	Item   string `json:"item"`
	Raised int    `json:"raised"`
	At     int    `json:"at"`
	Level  int    `json:"level"`
}

// DecodeStudied reads what finished manuals and tomes added to the scores.
func DecodeStudied(stats []byte) ([]Studied, error) {
	var envelope struct {
		Studied []Studied `json:"srd521_studied"`
	}
	if len(stats) == 0 {
		return nil, nil
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("invalid SRD build data")
	}
	for _, s := range envelope.Studied {
		if abilityBooks[s.Item] == "" || s.Raised < 1 || s.Raised > bookRaise {
			return nil, fmt.Errorf("invalid studied books")
		}
	}
	return envelope.Studied, nil
}

// applyStudied raises the projected scores by what the character has studied.
// The build's own scores stay as they are, so its levels still read them.
func applyStudied(sheet *CharacterSheet, studied []Studied) {
	for _, s := range studied {
		ability := abilityBooks[s.Item]
		own := sheet.Abilities[ability].Score
		score := min(bookHighest, own+s.Raised)
		if s.Level < 20 && (ability == "strength" || ability == "constitution") && HasFeature(sheet, FeaturePrimalChampion) {
			// Primal Champion came later, and raises a score to 25 at most.
			score = max(own, min(score, 25))
		}
		shiftAbility(sheet, ability, score, fmt.Sprintf("%s: %s %+d", itemLabel(s.Item), abilityLabels[ability], s.Raised), itemIdentityPrefix+s.Item)
		if sheet.studied == nil {
			sheet.studied = map[string]int{}
		}
		sheet.studied[ability] += s.Raised
	}
}

// DecodeItemHitPoints reads the part of the saved Hit Point maximum that magic
// gave through a higher Constitution.
func DecodeItemHitPoints(stats []byte) (int, error) {
	var envelope struct {
		HitPoints int `json:"srd521_item_hp"`
	}
	if len(stats) == 0 {
		return 0, nil
	}
	if err := json.Unmarshal(stats, &envelope); err != nil || envelope.HitPoints < 0 {
		return 0, fmt.Errorf("invalid Hit Points from magic items")
	}
	return envelope.HitPoints, nil
}

// buildConstitutionScore is the Constitution the character's levels have: with
// every reduction, but without what magic gives.
func (s *CharacterSheet) buildConstitutionScore() int {
	if s.buildConstitution == 0 {
		return s.Abilities["constitution"].Score
	}
	return s.buildConstitution
}

// ItemHitPoints is what the sheet's magic items and studied books add to the
// character's Hit Point maximum: a higher Constitution modifier counts for every
// level, as if the character had always had it.
func (s *CharacterSheet) ItemHitPoints(level int) int {
	return max(0, level*(abilityModifier(s.Abilities["constitution"].Score)-abilityModifier(s.buildConstitutionScore())))
}

// WithStudied returns the stats with what a finished manual or tome adds, for a
// preview.
func WithStudied(stats []byte, gained Studied) ([]byte, error) {
	studied, err := DecodeStudied(stats)
	if err != nil {
		return nil, err
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, fmt.Errorf("character stats are unreadable")
	}
	if envelope[StudiedKey], err = json.Marshal(append(studied, gained)); err != nil {
		return nil, err
	}
	return json.Marshal(envelope)
}

// ItemMaximum is a Hit Point maximum that moved with the character's magic
// items.
type ItemMaximum struct {
	Name        string `json:"name"`
	MaxHPBefore int    `json:"max_hp_before"`
	MaxHPAfter  int    `json:"max_hp_after"`
	HPAfter     int    `json:"hp_after"`
}

// SettleItemMaximum compares the part of a saved Hit Point maximum that magic
// items gave with what they give now. It returns the part to save and the new
// maximum, or nil when nothing changes. Raising the maximum leaves current Hit
// Points alone. A shape that isn't its own keeps the character's Hit Points, so nothing moves
// until it ends, and a Magic Jar's host keeps the ones of its stat block. Losing an item
// never takes the last Hit Point of a maximum.
func SettleItemMaximum(stats []byte, level, hp, maxHP, xp, now int) (gives int, changed *ItemMaximum, err error) {
	if b := readBuild(stats); maxHP < 1 || Shifted(b, now) || b.host() != nil {
		return 0, nil, nil
	}
	sheet, err := Project(stats, level, hp, maxHP, xp)
	if err != nil {
		return 0, nil, err
	}
	had := sheet.itemHitPoints
	if gives = max(sheet.ItemHitPoints(level), had-maxHP+1); gives == had {
		return gives, nil, nil
	}
	after := maxHP - had + gives
	return gives, &ItemMaximum{MaxHPBefore: maxHP, MaxHPAfter: after, HPAfter: min(hp, after)}, nil
}

// Change says how the maximum moves: "rises from 31 to 38".
func (m *ItemMaximum) Change() string {
	verb := "rises"
	if m.MaxHPAfter < m.MaxHPBefore {
		verb = "falls"
	}
	return fmt.Sprintf("%s from %d to %d", verb, m.MaxHPBefore, m.MaxHPAfter)
}

// Note is its line for the turn's narrative.
func (m *ItemMaximum) Note() string {
	return fmt.Sprintf(" The Hit Point maximum of %s %s with the Constitution that magic gives.", m.Name, m.Change())
}

// bookGives says what a manual or tome gives.
func bookGives(ability string) string {
	return fmt.Sprintf("whoever studies it for %d hours within 6 days, in sessions of %d hours, raises their %s by %d for good, to a maximum of %d; its magic is then spent for a century", bookHours, BookSessionHours, abilityLabels[ability], bookRaise, bookHighest)
}

// beardChance is the percent chance, each day at dawn, that a Belt of Dwarvenkind
// grows a beard on whoever is attuned to it.
const beardChance = 50

// BeardGrowth is a Belt of Dwarvenkind's roll at one dawn.
type BeardGrowth struct {
	Name    string `json:"name"`
	ItemID  string `json:"item_id"`
	EventID string `json:"event_id"`
	Roll    int    `json:"roll"`
	Grown   bool   `json:"grown"`
}

// GrowBeard rolls d100 for each dawn an attuned Belt of Dwarvenkind hasn't had.
func GrowBeard(item *ItemFacts, events []WandRechargeEvent, dice Dice) ([]BeardGrowth, error) {
	if item.ID != BeltOfDwarvenkindID || !item.Attuned {
		return nil, nil
	}
	var out []BeardGrowth
	for _, event := range events {
		if slices.Contains(item.Recharged, event.ID) {
			continue
		}
		roll := dice.Intn(100)
		if roll < 0 || roll >= 100 {
			return nil, fmt.Errorf("invalid beard roll")
		}
		item.Recharged = RecordRecharge(item.Recharged, event.ID)
		out = append(out, BeardGrowth{ItemID: item.Instance, EventID: event.ID, Roll: roll + 1, Grown: roll < beardChance})
	}
	return out, nil
}

// BeardNote is the belt's line for the turn's narrative, or "". Whether the
// character can grow a beard at all is the player's to say.
func BeardNote(name string, growths []BeardGrowth) string {
	if !slices.ContainsFunc(growths, func(g BeardGrowth) bool { return g.Grown }) {
		return ""
	}
	return fmt.Sprintf(" By dawn the Belt of Dwarvenkind has grown %s a full beard, or a thicker one, if %s can grow one.", name, name)
}
