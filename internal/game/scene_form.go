package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// SceneRulingTool names an answered scene form in the session log.
const SceneRulingTool = "gm_scene_ruling"

// SceneSubject is what a form is about: a spell, or another power that needs the
// same facts, with the choice of it the caster makes.
type SceneSubject struct {
	Spell     string `json:"spell"`
	Choice    string `json:"choice,omitempty"`
	SlotLevel int    `json:"slot_level,omitempty"`
}

// SceneForm is what the campaign owner answers about the scene so that a spell
// can resolve. Edda keeps no map, so it can't tell who stands in an area or how
// far away a point is. The server names every question and every choice, and
// checks the answers against the same form.
type SceneForm struct {
	SceneSubject
	Actor    uuid.UUID `json:"actor_id"`
	Location uuid.UUID `json:"location_id"`
	Title    string    `json:"title"`
	Help     string    `json:"help"`
	// Revision fingerprints what the form was built from.
	Revision string `json:"revision"`
	// Needed says the spell can't be used until the owner answers, or that what
	// the owner answered before no longer holds.
	Needed bool         `json:"needed"`
	Fields []SceneField `json:"fields"`

	answer func(SceneAnswers) (*SceneRuling, error)
}

// Kinds of scene field.
const (
	SceneMany   = "many"   // any number of the options
	SceneOne    = "one"    // exactly one option
	SceneNumber = "number" // a whole number from Min to Max
	SceneText   = "text"   // up to Max characters
)

// SceneField is one question of a scene form.
type SceneField struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Kind  string `json:"kind"`
	// Within names the field whose chosen options are the only ones this field
	// is about.
	Within   string        `json:"within,omitempty"`
	Options  []SceneOption `json:"options,omitempty"`
	Min      int           `json:"min,omitempty"`
	Max      int           `json:"max,omitempty"`
	Optional bool          `json:"optional,omitempty"`
	// Value is what holds now, for the owner to change.
	Value []string `json:"value,omitempty"`
}

// SceneOption is one choice of a scene field.
type SceneOption struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Detail string `json:"detail,omitempty"`
}

// SceneAnswers are the owner's answers by field.
type SceneAnswers map[string][]string

func (a SceneAnswers) one(field string) string {
	if len(a[field]) == 0 {
		return ""
	}
	return a[field][0]
}

func (a SceneAnswers) number(field string) int {
	n, _ := strconv.Atoi(a.one(field))
	return n
}

// ids are the creatures, objects or places chosen for a field. The form's
// options are IDs, so every checked answer parses.
func (a SceneAnswers) ids(field string) []uuid.UUID {
	out := []uuid.UUID{}
	for _, v := range a[field] {
		if id, err := uuid.Parse(v); err == nil {
			out = append(out, id)
		}
	}
	return out
}

// SceneRuling is an answered form: the facts to store on the caster and the
// sentence the history keeps.
type SceneRuling struct {
	Facts map[string]any
	Text  string
}

// SceneRulingRequest is the owner's answer to one form.
type SceneRulingRequest struct {
	SceneSubject
	Actor    uuid.UUID    `json:"actor_id"`
	Location uuid.UUID    `json:"location_id"`
	Revision string       `json:"revision"`
	Values   SceneAnswers `json:"values"`
}

// Answer checks the owner's answers against the form. The error is a sentence
// for the owner.
func (f *SceneForm) Answer(values SceneAnswers) (*SceneRuling, error) {
	clean := SceneAnswers{}
	for _, field := range f.Fields {
		given, err := field.check(values[field.ID])
		if err != nil {
			return nil, err
		}
		clean[field.ID] = given
	}
	for id := range values {
		if _, ok := clean[id]; !ok {
			return nil, errors.New("Answer only the questions of this form.")
		}
	}
	if f.answer == nil {
		// A form that was read rather than built can only check its fields.
		return &SceneRuling{}, nil
	}
	return f.answer(clean)
}

func (f SceneField) check(given []string) ([]string, error) {
	switch f.Kind {
	case SceneMany:
		out := []string{}
		for _, v := range given {
			if !f.offers(v) || slices.Contains(out, v) {
				return nil, fmt.Errorf("%s: choose only from the offered list, each once.", f.Label)
			}
			out = append(out, v)
		}
		return out, nil
	case SceneOne:
		if f.Optional && (len(given) == 0 || len(given) == 1 && given[0] == "") {
			return []string{}, nil
		}
		if len(given) != 1 || !f.offers(given[0]) {
			return nil, fmt.Errorf("%s: choose one.", f.Label)
		}
		return given, nil
	}
	text := ""
	if len(given) == 1 {
		text = strings.TrimSpace(given[0])
	}
	if text == "" && f.Optional && len(given) < 2 {
		return []string{}, nil
	}
	if f.Kind == SceneNumber {
		n, err := strconv.Atoi(text)
		if err != nil || n < f.Min || n > f.Max {
			return nil, fmt.Errorf("%s: give a whole number from %d to %d.", f.Label, f.Min, f.Max)
		}
		return []string{strconv.Itoa(n)}, nil
	}
	if text == "" || utf8.RuneCountInString(text) > f.Max || strings.IndexFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return nil, fmt.Errorf("%s: write 1 to %d characters on one line.", f.Label, f.Max)
	}
	return []string{text}, nil
}

func (f SceneField) offers(id string) bool {
	return slices.ContainsFunc(f.Options, func(o SceneOption) bool { return o.ID == id })
}

// sceneBuilder holds what the forms are built from.
type sceneBuilder struct {
	ctx      context.Context
	db       statedb.DBTX
	campaign domain.Campaign
	pc       domain.PlayerCharacter
	build    srd521.Build
	enc      *combat.Encounter
	now      int
	lock     bool
}

func (b *sceneBuilder) fighting() bool { return b.enc != nil && b.enc.Status == "active" }

// SceneFormFor is the form a subject needs, or nil for one that asks nothing of
// the scene. Breath Weapon's two shapes count as spells here.
func SceneFormFor(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, subject SceneSubject, lock bool) (*SceneForm, error) {
	if !sceneFormsOpen(campaign, pc) {
		return nil, nil
	}
	b, err := newSceneBuilder(ctx, database, campaign, pc, lock)
	if err != nil || b == nil {
		return nil, err
	}
	return b.finished(subject)
}

// PreviewStoredAction previews an action and says what the campaign owner can
// answer about the scene for it.
func PreviewStoredAction(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	prepared, err := PrepareStoredAction(ctx, database, campaign, pc, intent, false)
	if err != nil {
		return nil, err
	}
	if subject := SceneFormSubject(prepared.Preview.Intent); subject.Spell != "" {
		if prepared.Preview.SceneForm, err = SceneFormFor(ctx, database, campaign, pc, subject, false); err != nil {
			return nil, err
		}
	}
	return prepared, nil
}

// LiveSceneForms are the forms of the caster's own lasting effects, around which
// creatures come and go after the cast.
func LiveSceneForms(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter) ([]SceneForm, error) {
	if !sceneFormsOpen(campaign, pc) {
		return nil, nil
	}
	b, err := newSceneBuilder(ctx, database, campaign, pc, false)
	if err != nil || b == nil {
		return nil, err
	}
	forms := []SceneForm{}
	for _, subject := range b.liveSubjects() {
		form, err := b.finished(subject)
		if err != nil {
			return nil, err
		}
		if form != nil {
			forms = append(forms, *form)
		}
	}
	return forms, nil
}

func sceneFormsOpen(campaign domain.Campaign, pc domain.PlayerCharacter) bool {
	return campaign.RulesVersion == domain.RulesVersionSRD521 && campaign.Status == domain.CampaignStatusActive && pc.Status == "active" && pc.CurrentLocationID != nil && pc.UserID == campaign.CreatedBy
}

// newSceneBuilder reads what every form is built from, or nil for a character
// without an SRD build.
func newSceneBuilder(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, lock bool) (*sceneBuilder, error) {
	b := &sceneBuilder{ctx: ctx, db: database, campaign: campaign, pc: pc, lock: lock}
	var envelope struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil || envelope.Build == nil {
		return nil, nil
	}
	b.build = *envelope.Build
	var err error
	if b.enc, err = ReadEncounter(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	b.now, err = ReadSpellClock(ctx, database, campaign.ID)
	return b, err
}

// finished is a subject's form with its scene and fingerprint.
func (b *sceneBuilder) finished(s SceneSubject) (*SceneForm, error) {
	form, err := b.form(s)
	if err != nil || form == nil {
		return nil, err
	}
	form.SceneSubject, form.Actor, form.Location = s, b.pc.ID, *b.pc.CurrentLocationID
	encoded, err := json.Marshal([]any{form, ScenePose(b.pc.CurrentLocationID, b.enc)})
	if err != nil {
		return nil, err
	}
	form.Revision = fmt.Sprintf("scene-form-v1:%x", sha256.Sum256(encoded))
	return form, nil
}

func (b *sceneBuilder) form(s SceneSubject) (*SceneForm, error) {
	if len(s.Choice) > 200 {
		return nil, nil
	}
	switch s.Spell {
	case SceneTeleport:
		return b.teleport(), nil
	case SceneSanctuary:
		return b.sanctuary(s.Choice), nil
	}
	if shape, ok := strings.CutPrefix(s.Spell, srd521.TraitDragonbornBreath+"-"); ok {
		spell, _, known := srd521.BreathArea(shape)
		if !known || s.SlotLevel != 0 {
			return nil, nil
		}
		return b.area(spell, 0)
	}
	spell, ok := srd521.CohortSpellByID(s.Spell)
	if !ok || s.SlotLevel != 0 && (s.SlotLevel < spell.Level || s.SlotLevel > 9) || s.Choice == srd521.CohortShake {
		return nil, nil
	}
	if spell.ID == srd521.MistyStepSpell {
		return b.teleport(), nil
	}
	if form, err := b.spellForm(s, spell); form != nil || err != nil {
		return form, err
	}
	if area, ok := srd521.AreaSpellByID(spell.ID); ok && area.Shape != "creature" && area.Shape != "emanation" {
		slot := s.SlotLevel
		if live, ok := b.liveAreas()[spell.ID]; ok && slot == 0 {
			slot = live
		}
		return b.area(spell, slot)
	}
	return nil, nil
}

// SceneFormSubject is the subject whose form an action's preview shows. Its
// spell is "" for an action that reads no scene ruling.
func SceneFormSubject(intent ActionIntent) SceneSubject {
	switch intent.Kind {
	case combat.EncounterBreathWeapon:
		return SceneSubject{Spell: srd521.TraitDragonbornBreath + "-" + intent.EntryID}
	case combat.EncounterBlinkSteps, combat.EncounterCloudsJaunt:
		return SceneSubject{Spell: SceneTeleport}
	case combat.EncounterSanctuary:
		return SceneSubject{Spell: SceneSanctuary}
	case combat.EncounterSanctuaryMove:
		return SceneSubject{Spell: SceneSanctuary, Choice: sceneMove}
	case srd521.SpellCast:
		if spell, choice, ok := srd521.ParseCohortEntry(intent.EntryID); ok {
			if srd521.FreeCast(choice) {
				choice = ""
			}
			return SceneSubject{Spell: spell.ID, Choice: choice, SlotLevel: intent.SlotLevel}
		}
	}
	return SceneSubject{}
}
