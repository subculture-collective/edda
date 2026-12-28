package game

import (
	"cmp"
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
	// Item is the item the spell is cast from, when that changes the size of the
	// spell's area, or the sapphire that Instant Summons crushes.
	Item uuid.UUID `json:"item_id,omitzero"`
	// From is the linked companion whose space the spell is cast from.
	From uuid.UUID `json:"cast_from,omitzero"`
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
	// StatBlocks names what a field with StatBlock takes.
	StatBlocks []string `json:"stat_blocks,omitempty"`
	// Asks is what the player has to tell the storyteller before it can answer,
	// such as the question Divination puts. It is empty where a note is optional.
	Asks string `json:"asks,omitempty"`

	// company marks the form that asks who is here, whatever spell it is for, and
	// party one that offers the owner's other characters.
	company, party bool
	// first marks a company form that a spell's own question waits for.
	first bool
	// told marks the form of a told spell, which a ruling by hand makes needless.
	told bool
	// own checks the player's answers beyond what their fields say.
	own    func(SceneAnswers) error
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
	Within string `json:"within,omitempty"`
	// When is the choice this question depends on. Without that choice it isn't
	// asked, and an answer isn't read.
	When     *SceneWhen    `json:"when,omitempty"`
	Options  []SceneOption `json:"options,omitempty"`
	Min      int           `json:"min,omitempty"`
	Max      int           `json:"max,omitempty"`
	Optional bool          `json:"optional,omitempty"`
	// StatBlock marks a text that names one of the form's StatBlocks.
	StatBlock bool `json:"stat_block,omitempty"`
	// Player marks what the player decides, such as the question a corpse is
	// asked. The storyteller doesn't answer it.
	Player bool `json:"player,omitempty"`
	// about names the player's text this field answers. The storyteller isn't
	// asked while that is blank.
	about string
	// Value is what holds now, for the owner to change.
	Value []string `json:"value,omitempty"`
}

// SceneWhen names an option of another field of the form.
type SceneWhen struct {
	Field  string `json:"field"`
	Option string `json:"option"`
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

// SceneRuling is an answered form: the facts to store on the caster and on
// creatures of the scene, and the sentence the history keeps.
type SceneRuling struct {
	Facts     map[string]any
	Creatures []SceneCreatureFacts
	// Places are the places the facts name. The character knows of them from now on.
	Places []ScenePlace
	Text   string
}

// ScenePlace is a place that an answer names. Sees says what is there, for one that is
// new to the story.
type ScenePlace struct {
	TripPlace
	Sees string
}

// SceneCreatureFacts are facts to store on one creature, or with Party on another
// of the owner's characters. A nil fact removes what was there. HP is what a
// creature with no recorded Hit Points has.
type SceneCreatureFacts struct {
	ID    uuid.UUID
	Party bool
	Facts map[string]any
	HP    int
}

// SceneRulingRequest is the owner's answer to one form.
type SceneRulingRequest struct {
	SceneSubject
	Actor    uuid.UUID    `json:"actor_id"`
	Location uuid.UUID    `json:"location_id"`
	Revision string       `json:"revision"`
	Values   SceneAnswers `json:"values"`
}

// SceneAskRequest asks the storyteller to answer a form. Values holds the
// player's own answers, and Note what the player says about it.
type SceneAskRequest struct {
	SceneRulingRequest
	Note string `json:"note"`
}

// PlayerAnswers are the checked answers to the questions that are the player's.
// One that isn't given keeps its present value.
func (f *SceneForm) PlayerAnswers(values SceneAnswers) (SceneAnswers, error) {
	out := SceneAnswers{}
	for _, field := range f.Fields {
		if !field.Player {
			continue
		}
		if w := field.When; w != nil && !slices.Contains(out[w.Field], w.Option) {
			out[field.ID] = []string{}
			continue
		}
		given, ok := values[field.ID]
		if !ok {
			given = field.Value
		}
		checked, err := field.check(given)
		if err != nil {
			return nil, err
		}
		out[field.ID] = checked
	}
	if f.own != nil {
		if err := f.own(out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// StoryFields are the questions left to the storyteller once the player has
// given their own answers: without those the answers rule out, and only about the
// creatures the player chose.
func (f *SceneForm) StoryFields(own SceneAnswers) []SceneField {
	players := func(id string) bool {
		return slices.ContainsFunc(f.Fields, func(field SceneField) bool { return field.ID == id && field.Player })
	}
	out := []SceneField{}
	for _, field := range f.Fields {
		if field.Player || field.about != "" && own.one(field.about) == "" {
			continue
		}
		if w := field.When; w != nil && players(w.Field) {
			if !slices.Contains(own[w.Field], w.Option) {
				continue
			}
			field.When = nil
		}
		if field.Within != "" && players(field.Within) {
			field.Options = slices.DeleteFunc(slices.Clone(field.Options), func(o SceneOption) bool { return !slices.Contains(own[field.Within], o.ID) })
			if len(field.Options) == 0 {
				continue
			}
			field.Within = ""
		}
		out = append(out, field)
	}
	return out
}

// SceneLines say who is here, how far away and how hurt, for the storyteller.
func SceneLines(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter) ([]string, error) {
	b, err := newSceneBuilder(ctx, database, campaign, pc, false)
	if err != nil || b == nil {
		return nil, err
	}
	known, options, _, err := b.creatures(anywhereFeet)
	if err != nil {
		return nil, err
	}
	lines := []string{}
	if b.fighting() {
		lines = append(lines, fmt.Sprintf("A fight is on, round %d.", b.enc.Round))
	}
	for i, t := range known {
		line := options[i].Label
		if options[i].Detail != "" {
			line += ", " + options[i].Detail
		}
		if t.MaxHP > 0 {
			line += fmt.Sprintf(", %d of %d Hit Points", t.HP, t.MaxHP)
		}
		lines = append(lines, line)
	}
	return lines, nil
}

// Answer checks the owner's answers against the form. The error is a sentence
// for the owner.
func (f *SceneForm) Answer(values SceneAnswers) (*SceneRuling, error) {
	clean := SceneAnswers{}
	for _, field := range f.Fields {
		if w := field.When; w != nil && !slices.Contains(values[w.Field], w.Option) {
			clean[field.ID] = []string{}
			continue
		}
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
	// ethereal are the creatures on the Ethereal Plane.
	ethereal map[uuid.UUID]bool
	// imprisoned are the creatures under Imprisonment, each with its prison.
	imprisoned map[uuid.UUID]string
	// passing says that the player wants the next turn of a lasting area to come.
	passing bool
}

func (b *sceneBuilder) fighting() bool { return b.enc != nil && b.enc.Status == "active" }

// SceneFormFor is the form a subject needs, or nil for one that asks nothing of
// the scene. Breath Weapon's two shapes count as spells here.
func SceneFormFor(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, subject SceneSubject, lock bool) (*SceneForm, error) {
	if !sceneFormsOpen(campaign, pc) {
		return nil, nil
	}
	if subject.From != uuid.Nil {
		ctx = CastingFrom(ctx, subject.From)
	}
	b, err := newSceneBuilder(ctx, database, campaign, pc, lock)
	if err != nil || b == nil || b.enc.CastsFrom() != subject.From {
		return nil, err
	}
	return b.finished(subject)
}

// PreviewStoredAction previews an action and says what the campaign owner can
// answer about the scene for it.
func PreviewStoredAction(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent) (*StoredAction, error) {
	looked := companyLook{}
	prepared, err := PrepareStoredAction(context.WithValue(ctx, companyLookKey{}, &looked), database, campaign, pc, intent, false)
	if err != nil {
		return nil, err
	}
	subject := SceneFormSubject(prepared.Preview.Intent)
	if prepared.Item != nil && prepared.Item.Potion != nil && prepared.Item.Potion.ID == srd521.PhilterOfLoveID {
		subject = SceneSubject{Spell: SceneCompany}
	}
	if subject.Spell != "" {
		form, err := SceneFormFor(ctx, database, campaign, pc, subject, false)
		if err != nil {
			return nil, err
		}
		// Who is here matters only to a spell that looks for someone, or whose own
		// question waits for the answer.
		if form != nil && form.told && prepared.Preview.Available && prepared.Cohort != nil && prepared.Cohort.Story == nil {
			form = nil
		}
		if form != nil && (!form.company || looked.creatures || looked.party && form.party || form.first && !prepared.Preview.Available) {
			form.Needed = form.Needed && (!form.company || !prepared.Preview.Available)
			prepared.Preview.SceneForm = form
		}
	}
	prepared.Preview.TargetChoice = targetChoice(prepared)
	jumpChoices(prepared)
	return prepared, nil
}

// companyLook records whom a spell looked for besides the caster: creatures of the
// scene, and the owner's other characters.
type companyLook struct{ creatures, party bool }

// companyLookKey is the context key of a *companyLook.
type companyLookKey struct{}

// looksForCreatures notes that a spell looks for creatures of the scene.
func looksForCreatures(ctx context.Context) {
	if look, ok := ctx.Value(companyLookKey{}).(*companyLook); ok {
		look.creatures = true
	}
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
	if b.ethereal, err = etherealCreatures(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	if b.imprisoned, err = imprisonedCreatures(ctx, database, campaign.ID); err != nil {
		return nil, err
	}
	b.now, err = ReadSpellClock(ctx, database, campaign.ID)
	return b, err
}

// apart reports a creature that the border of the Ethereal Plane or a prison keeps
// from the caster.
func (b *sceneBuilder) apart(id uuid.UUID) bool {
	return b.ethereal[id] != b.ethereal[b.pc.ID] || srd521.PrisonHides(b.imprisoned[id])
}

// finished is a subject's form with its scene and fingerprint.
func (b *sceneBuilder) finished(s SceneSubject) (*SceneForm, error) {
	casting, err := b.itemArea(s)
	if err != nil {
		return nil, err
	}
	if casting.AreaFeet == 0 && casting.Reach == 0 && s.Choice != srd521.SummonsCrush && !itemTravels(s) {
		s.Item = uuid.Nil
	}
	form, err := b.form(s, casting)
	if err != nil || form == nil {
		return nil, err
	}
	b.fromElsewhere(form)
	form.SceneSubject, form.Actor, form.Location = s, b.pc.ID, *b.pc.CurrentLocationID
	encoded, err := json.Marshal([]any{form, ScenePose(b.pc.CurrentLocationID, b.enc)})
	if err != nil {
		return nil, err
	}
	form.Revision = fmt.Sprintf("scene-form-v1:%x", sha256.Sum256(encoded))
	return form, nil
}

// form is the subject's form. feet is the size the caster's item gives the
// spell's area, or 0 for its own.
func (b *sceneBuilder) form(s SceneSubject, casting srd521.ItemCasting) (*SceneForm, error) {
	if len(s.Choice) > 200 {
		return nil, nil
	}
	switch s.Spell {
	case SceneTeleport:
		return b.teleport(), nil
	case SceneSanctuary:
		return b.sanctuary(s.Choice), nil
	case SceneFormWear:
		return b.formWear(s.Choice), nil
	case SceneSleight:
		return b.sleight(s.Choice), nil
	case SceneDivineSense:
		return b.divineSense(), nil
	case SceneCompany, SceneBodies:
		form, err := b.company()
		if s.Spell == SceneBodies {
			form, err = b.bodies(bodyQuestionsFor(""))
		}
		if form != nil {
			// No spell waits for it.
			form.Needed = false
		}
		return form, err
	}
	if shape, ok := strings.CutPrefix(s.Spell, srd521.TraitDragonbornBreath+"-"); ok {
		spell, _, known := srd521.BreathArea(shape)
		if !known || s.SlotLevel != 0 {
			return nil, nil
		}
		if form, err := b.companyFirst(); form != nil || err != nil {
			return form, err
		}
		return b.area(spell, 0)
	}
	spell, ok := srd521.CohortSpellByID(s.Spell)
	if !ok || s.SlotLevel != 0 && (s.SlotLevel < spell.Level || s.SlotLevel > 9) || s.Choice == srd521.CohortShake || quietGlobe(s.Choice) {
		return nil, nil
	}
	if spell.ID == srd521.MistyStepSpell {
		return b.teleport(), nil
	}
	if spell.ID == srd521.InstantSummonsSpell {
		if s.Choice == srd521.SummonsCrush {
			return b.whoHas(s.Item)
		}
		return b.marking()
	}
	if spell.ID == srd521.WishSpell && s.Choice == srd521.WishImmunity {
		return b.wishImmunity(), nil
	}
	if spell.ID == srd521.WishSpell && s.Choice == srd521.WishLearning {
		return b.wishFeat()
	}
	if spell.ID == srd521.WishSpell && s.Choice == srd521.WishRedo {
		return b.wishRedo()
	}
	if _, asks := srd521.AskedSpellByID(spell.ID, s.Choice); asks && spell.ID == srd521.WishSpell || spell.ID == srd521.DisintegrateSpell || srd521.ResizesObject(s.Choice) {
		return b.story(s)
	}
	if s.Choice == srd521.FoesNotice {
		return b.notice(s), nil
	}
	if srd521.IsToldSpell(spell.ID) {
		return b.told(s)
	}
	if spell.ID == srd521.SecretChestSpell {
		return b.chest(s.Choice)
	}
	if srd521.DispelEvilUse(s.Choice) {
		return b.dispelEvil(s.Choice)
	}
	if spell.ID == srd521.TeleportCircleSpell {
		if srd521.StoryUse(s.Choice) {
			return b.trip(s)
		}
		return b.circle(s.Choice)
	}
	if srd521.IsStorySpell(spell.ID) {
		if form, err := b.trip(s); form != nil || err != nil {
			return form, err
		}
		switch {
		case s.Choice == srd521.StoryStride:
			return b.stride(s)
		case s.Choice == srd521.StoryBlinkBack:
			return b.blinkBack(), nil
		case spell.ID == srd521.EtherealnessSpell && s.Choice == srd521.StoryEnd:
			return b.comeBack(), nil
		case spell.ID == srd521.DreamSpell:
			return b.dream(s)
		case s.Choice == srd521.StorySpring:
			return b.spring(s)
		case s.Choice == srd521.StoryGround:
			return b.onGround(s)
		case s.Choice == srd521.StoryTerrain:
			return b.mirage(), nil
		case srd521.LiftRaises(s.Choice) && b.fighting():
			return b.headroom(), nil
		case spell.ID == srd521.TruePolymorphSpell:
			return b.truePolymorph(s)
		case srd521.GivesShape(spell.ID):
			return b.shapes(s)
		case spell.ID == srd521.PlanarBindingSpell || spell.ID == srd521.SimulacrumSpell || spell.ID == srd521.PlanarAllySpell:
			return b.service(s)
		}
		return b.story(s)
	}
	spell.AreaFeet, spell.RangeFeet = casting.AreaFeet, cmp.Or(casting.Reach, spell.RangeFeet)
	area, isArea := srd521.AreaSpellByID(spell.ID)
	isArea = isArea && area.Shape != "creature" && (area.Shape != "emanation" || srd521.IsItemStrike(spell.ID)) && s.Choice != srd521.GiveGlobe
	if isArea && spell.ID != srd521.AlarmSpell || slices.Contains(companySpells, spell.ID) || s.Choice == srd521.HeatObject || srd521.HeldAsks(spell.ID, s.Choice) {
		if form, err := b.companyFirst(); form != nil || err != nil {
			return form, err
		}
	}
	if form, err := b.spellForm(s, spell); form != nil || err != nil {
		return form, err
	}
	if srd521.MovesArea(s.Choice) || s.Choice == srd521.ThrowGlobe || s.Choice == sceneGlobe || s.Choice == srd521.NextTurn && !b.liveArea(spell.ID) {
		return nil, nil // Nothing is there to move or throw.
	}
	if isArea {
		slot := s.SlotLevel
		if live, ok := b.liveAreas()[spell.ID]; ok && slot == 0 {
			slot = live
		}
		b.passing = s.Choice == srd521.NextTurn
		return b.area(spell, slot)
	}
	if srd521.DeadFollowUp(s.Choice) {
		return nil, nil
	}
	if spell.ID == srd521.SpeakDeadSpell {
		return b.deadAnswers()
	}
	if ask := bodyQuestionsFor(spell.ID); ask.asked && s.Choice != srd521.CohortReassert {
		return b.bodies(ask)
	}
	return b.company()
}

// itemArea is how the item that the subject names casts the spell: it can change its area and
// its range. It is empty without an item.
func (b *sceneBuilder) itemArea(s SceneSubject) (srd521.ItemCasting, error) {
	none := srd521.ItemCasting{}
	spell, ok := srd521.CohortSpellByID(s.Spell)
	if s.Item == uuid.Nil || !ok {
		return none, nil
	}
	item, err := readOwnItem(b.ctx, b.db, b.campaign.ID, b.pc.ID, s.Item, b.lock)
	if err != nil || item == nil {
		return none, err
	}
	casting, _ := srd521.SpellItemCasting(item.Record.ItemFacts, spell, s.SlotLevel)
	if casting == nil {
		return none, nil
	}
	return *casting, nil
}

// companySpells ask a question of their own about the creatures here.
var companySpells = []string{srd521.MassCureWoundsSpell, srd521.ChainLightningSpell, srd521.ChromaticOrbSpell, srd521.GeasSpell}

// SceneFormSubject is the subject whose form an action's preview shows. Its
// spell is "" for an action that reads no scene ruling.
func SceneFormSubject(intent ActionIntent) SceneSubject {
	if intent.Into != uuid.Nil {
		return SceneSubject{} // The spell goes into an item and touches nothing here.
	}
	switch intent.Kind {
	case combat.EncounterBreathWeapon:
		return SceneSubject{Spell: srd521.TraitDragonbornBreath + "-" + intent.EntryID}
	case combat.EncounterBlinkSteps, combat.EncounterCloudsJaunt:
		return SceneSubject{Spell: SceneTeleport}
	case combat.EncounterSanctuary:
		return SceneSubject{Spell: SceneSanctuary}
	case combat.EncounterSanctuaryMove:
		return SceneSubject{Spell: SceneSanctuary, Choice: sceneMove}
	case combat.EncounterWildShape:
		if form, equipment, _ := srd521.ParseWildShapeEntry(intent.EntryID); equipment == srd521.EquipmentWear {
			return SceneSubject{Spell: SceneFormWear, Choice: form}
		}
	case combat.EncounterSleight:
		if task, _, ok := srd521.ParseSleight(intent.EntryID); ok {
			return SceneSubject{Spell: SceneSleight, Choice: task.ID}
		}
	case srd521.ItemUse:
		if gem, crushes := strings.CutSuffix(intent.EntryID, InstantSummonsCrushSuffix); crushes {
			if id, err := uuid.Parse(gem); err == nil {
				return SceneSubject{Spell: srd521.InstantSummonsSpell, Choice: srd521.SummonsCrush, Item: id}
			}
		}
	case srd521.BardicInspirationGive, combat.EncounterLayOnHands, combat.EncounterLandsAid, srd521.ConsumableUse:
		return SceneSubject{Spell: SceneCompany}
	case srd521.WarlockBookAction:
		if intent.EntryID == srd521.BookWrite {
			return SceneSubject{Spell: SceneCompany}
		}
	case combat.EncounterChannelDivinity:
		if srd521.ChannelEntryBase(intent.EntryID) == srd521.ChannelDivineSense {
			return SceneSubject{Spell: SceneDivineSense}
		}
		return SceneSubject{Spell: SceneCompany}
	case srd521.SpellCast:
		if srd521.IsBlessEntry(intent.EntryID) {
			return SceneSubject{Spell: SceneCompany}
		}
		if spell, choice, ok := srd521.ParseCohortEntry(intent.EntryID); ok {
			if srd521.FreeCast(choice) && choice != srd521.ContactPatronChoice {
				choice = ""
			}
			return SceneSubject{Spell: spell.ID, Choice: choice, SlotLevel: intent.SlotLevel, Item: intent.ItemID, From: intent.CastFrom}
		}
	}
	return SceneSubject{}
}
