package game

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func init() {
	cohortRules[srd521.PolymorphSpell] = "One creature you can see within 60 feet makes a Wisdom saving throw; a willing one can fail it. On a failure it becomes the Beast you choose, with a Challenge Rating no higher than its own (or its level), while you concentrate, up to 1 hour. It has the Beast's stat block and keeps its own creature type and Hit Points. It gains the Beast's Hit Points as Temporary Hit Points; the spell ends when it has none left. It can't speak or cast spells, and its gear melds into the form."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.PolymorphSpell)
}

// ShapeTarget is what Polymorph asks about a creature.
type ShapeTarget struct {
	// Willing says that it may fail the saving throw by choice.
	Willing bool
	// Limit is its Challenge Rating or, for a character, its level.
	Limit string
	// Own is a creature's stat block in its own shape; a character has none.
	Own *srd521.Monster
	// Live is the shape that a spell gives it already.
	Live *srd521.Polymorphed
	// Serves marks a creature that Planar Binding holds or Simulacrum made.
	Serves bool
}

// CreatureShape is the live shape of a spell written on a creature's properties, or nil.
// A creature that is an object has none, nor has an object that became a creature: that
// one is nothing but the creature.
func CreatureShape(properties []byte) *srd521.Polymorphed {
	if p := shapeMarker(properties); p != nil && p.Object == nil {
		return p
	}
	return nil
}

func shapeMarker(properties []byte) *srd521.Polymorphed {
	var stored struct {
		Shape *srd521.Polymorphed `json:"srd521_polymorph"`
	}
	_ = json.Unmarshal(properties, &stored)
	return stored.Shape
}

// madeObject reports a creature that True Polymorph turned into an object. It takes part
// in nothing until it is itself again.
func madeObject(properties []byte) bool { return shapeMarker(properties).IsObject() }

// CharacterShape is the live Polymorph in a character's stats, or nil.
func CharacterShape(stats []byte) *srd521.Polymorphed {
	var stored struct {
		Build struct {
			Shape *srd521.Polymorphed `json:"polymorph"`
		} `json:"srd521"`
	}
	_ = json.Unmarshal(stats, &stored)
	return stored.Build.Shape
}

// WornShape is the shape a character has at campaign second now that isn't its own: the
// one a spell gave it, or a Druid's Wild Shape form.
func WornShape(stats []byte, now int) *srd521.Polymorphed {
	var stored struct {
		Build *srd521.Build `json:"srd521"`
	}
	_ = json.Unmarshal(stats, &stored)
	return srd521.WornShape(stored.Build, now)
}

// CastsInShape reports a character who can cast spell at campaign second now in whatever
// shape it has: its own, Shapechange's, or a Wild Shape form with Beast Spells.
func CastsInShape(stats []byte, level int, spell string, now int) bool {
	var stored struct {
		Build *srd521.Build `json:"srd521"`
	}
	_ = json.Unmarshal(stats, &stored)
	shape := srd521.WornShape(stored.Build, now)
	return shape == nil || shape.Shapechanged() || shape.WildShaped() && srd521.BeastSpellsReason(stored.Build.LevelIn("druid", level), spell) == ""
}

// Shifted is a creature in the shape that Polymorph or another shape spell gives it.
type Shifted struct {
	ID   uuid.UUID
	Name string
	// Character says it has a character sheet.
	Character bool
	Shape     srd521.Polymorphed
}

// ReadShifted lists the creatures of the campaign in such a shape.
func ReadShifted(ctx context.Context, db statedb.DBTX, campaign uuid.UUID) ([]Shifted, error) {
	rows, err := db.Query(ctx, `SELECT id,name,true,stats#>'{srd521,polymorph}' FROM player_characters WHERE campaign_id=$1 AND stats#>'{srd521,polymorph}' IS NOT NULL
UNION ALL SELECT id,name,false,properties->'`+srd521.PolymorphKey+`' FROM npcs WHERE campaign_id=$1 AND properties ? '`+srd521.PolymorphKey+`' ORDER BY 2,1`, campaign)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Shifted, error) {
		var s Shifted
		var raw []byte
		if err := row.Scan(&s.ID, &s.Name, &s.Character, &raw); err != nil {
			return s, err
		}
		return s, json.Unmarshal(raw, &s.Shape)
	})
}

// left says how much longer the shape lasts at campaign second now.
func (s Shifted) left(now int) string {
	if s.Shape.Lasting(now) {
		return "until it is dispelled"
	}
	return "for another " + srd521.TimeLeft(s.Shape.Until-now) + " at most"
}

// shapeLines tell the storyteller who is in the shape that a spell gave them.
func shapeLines(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, now int) ([]string, error) {
	all, err := ReadShifted(ctx, db, campaign)
	if err != nil {
		return nil, err
	}
	const objects, creatures = "objects", "creatures"
	lasts := map[string]string{
		srd521.PolymorphSpell:     "keeps its personality and has the beast's body, senses and wits, can't speak or cast spells, and its gear is part of the shape",
		srd521.TruePolymorphSpell: "keeps its personality and has that creature's body, senses and wits, can't speak or cast spells, and its gear is part of the shape",
		srd521.ShapechangeSpell:   "keeps its mind and its speech, casts its spells, and has that creature's body and senses; its gear has changed to fit or lies on the ground",
		srd521.AnimalShapesSpell:  "keeps its mind and its languages and has the beast's body and senses, can't cast spells, and its gear is part of the shape",
	}
	var out []string
	others := map[string][]string{}
	for _, s := range all {
		if o := s.Shape.Object; o != nil {
			if s.Shape.IsObject() {
				others[objects] = append(others[objects], fmt.Sprintf("%s, now %s (%s), %s", s.Name, o.Is(), o.Facts(), s.left(now)))
			} else {
				others[creatures] = append(others[creatures], fmt.Sprintf("%s, once %s, %s", s.Name, o.Is(), s.left(now)))
			}
			continue
		}
		form, err := s.Shape.Shape()
		if err != nil || s.Shape.Until <= now && !s.Shape.Lasting(now) {
			continue
		}
		what, spell := strings.ToLower(form.WithArticle()), s.Shape.SpellID()
		if s.ID == actor {
			out = append(out, fmt.Sprintf("is %s (%s, %s): it %s", what, s.Shape.Label(), s.left(now), lasts[spell]))
			continue
		}
		others[spell] = append(others[spell], fmt.Sprintf("%s, now %s, %s", s.Name, what, s.left(now)))
	}
	for _, spell := range []string{srd521.PolymorphSpell, srd521.TruePolymorphSpell, srd521.ShapechangeSpell, srd521.AnimalShapesSpell} {
		if len(others[spell]) > 0 {
			label := (&srd521.Polymorphed{Spell: spell}).Label()
			out = append(out, "creatures in the shape that "+label+" gave them: "+strings.Join(others[spell], "; ")+". Each "+lasts[spell])
		}
	}
	if len(others[objects]) > 0 {
		out = append(out, "creatures that True Polymorph made objects of: "+strings.Join(others[objects], "; ")+". Each is that object with everything it carried, does and notices nothing, and will remember nothing of this time. What breaks the object ends the spell on it: say so with end_magic")
	}
	if len(others[creatures]) > 0 {
		out = append(out, "objects that True Polymorph made creatures of: "+strings.Join(others[creatures], "; ")+". Each is Friendly to its caster and their allies. After the first hour it no longer obeys, and how it was treated decides what it does")
	}
	return out, nil
}

// shaped is the ruled stat block that a creature has while p lasts.
func (r ruledFoe) shaped(p *srd521.Polymorphed) (ruledFoe, error) {
	if p == nil {
		return r, nil
	}
	block, err := p.Block(r.monster)
	if err != nil {
		return ruledFoe{}, err
	}
	return shapedBlock(block)
}

// shapedBlock is a Beast's shape as a stat block that spells and fights read.
func shapedBlock(block *srd521.FoeStatBlock) (ruledFoe, error) {
	m, err := block.Record()
	if err != nil {
		return ruledFoe{}, err
	}
	return ruledFoe{monster: m, version: block.Version, foe: block}, nil
}

// BeastFacts are what a creature with this stat block of its own is in a fight while p
// lasts.
func BeastFacts(p *srd521.Polymorphed, own srd521.Monster) (*combat.ShapeFacts, error) {
	block, err := p.Block(own)
	if err != nil {
		return nil, err
	}
	m, err := block.Record()
	if err != nil {
		return nil, err
	}
	return &combat.ShapeFacts{Cast: p.Cast, Foe: block, Speed: m.Speeds["walk"], Size: m.Sizes[0], Initiative: m.Initiative.Modifier}, nil
}

// polymorphTargets lists the creatures the caster can see within range whose
// Challenge Rating or level the chosen Beast doesn't exceed. blocked says why there
// is none.
func polymorphTargets(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, held *srd521.Concentration, rangeFeet int, lock bool) (blocked string, err error) {
	conditions, err := casterConditions(ctx, db, c, pc)
	if err != nil {
		return "", err
	}
	if conditions.Has(srd521.ConditionBlinded) {
		return "Polymorph needs a creature you can see.", nil
	}
	form, err := srd521.BeastFormRecord(plan.Choice)
	if err != nil {
		return "Choose the Beast that the creature becomes.", nil
	}
	all, refused, err := shapeable(ctx, db, c, pc, self, cohortNeeds{rangeFeet: rangeFeet, visible: true}, lock)
	if err != nil {
		return "", err
	}
	own := ""
	if held != nil {
		own = held.ID
	}
	plan.MaxTargets = 1
	for _, t := range all {
		reason := srd521.PolymorphReason(plan.Choice, t.Name, t.Shape.Limit)
		if reason = cmp.Or(reason, t.Shape.barred(t.Name, own)); reason != "" {
			refused = append(refused, reason)
			continue
		}
		plan.Targets = append(plan.Targets, t)
	}
	if len(plan.Targets) == 0 {
		if len(refused) > 0 {
			return strings.Join(refused, " "), nil
		}
		return "No creature you can see is within range.", nil
	}
	plan.Form = append(form.Describe(), refused...)
	return "", nil
}

// InBeastShape reports a character whom Polymorph has turned into a Beast.
func InBeastShape(stats []byte) bool { return CharacterShape(stats) != nil }

// isFormAttack reports an intent that takes an action of the shape a character has,
// through a spell or Wild Shape: on its turn, or as an Opportunity Attack.
func isFormAttack(intent ActionIntent) bool {
	return (intent.Kind == combat.EncounterWildShape || intent.Kind == combat.EncounterReact) && strings.HasPrefix(intent.EntryID, srd521.FormAttackPrefix)
}

// shapeKinds are what a character can still do in a Beast's shape besides the
// Beast's own actions: move, take the common actions, roll what is asked of it and
// answer what waits.
var shapeKinds = []string{
	combat.EncounterStart, combat.EncounterEndTurn, combat.EncounterMove, combat.EncounterJump, combat.EncounterApproach, combat.EncounterRetreat,
	combat.EncounterDropProne, combat.EncounterStand, combat.EncounterExtinguish, combat.EncounterDash, combat.EncounterDodge, combat.EncounterDisengage, combat.EncounterHelp,
	combat.EncounterHide, combat.EncounterEscape, combat.EncounterStandDown, srd521.WindWalkTurn, combat.EncounterDecline, combat.EncounterRollChoice, combat.EncounterDamageChoice, combat.EncounterAlertSwap,
	srd521.AbilityCheck, srd521.SavingThrow, srd521.SaveDamageResolve, srd521.FailedSaveChoice, srd521.FallResolve, srd521.DeathSave, srd521.TempHPChoice, srd521.EndConcentration,
}

// shapechangeKinds are what else a caster can do in the shape that Shapechange gives:
// cast its spells, direct what they made and use its gear.
var shapechangeKinds = []string{
	srd521.SpellCast, combat.EncounterShield, combat.EncounterCounterspell, srd521.CounterspellReact, combat.EncounterHellishRebuke,
	srd521.ConsumableUse, srd521.ItemUse, srd521.GearUse, combat.EncounterSleight, srd521.DetectMagicStudy, srd521.SeemingDismiss,
	combat.EncounterCommandFamiliar, combat.EncounterOrderFamiliar, combat.EncounterFamiliarAttack, combat.EncounterCommandUndead, combat.EncounterMount,
}

// ownShapes reports a later use of the actor's own Animal Shapes, which casts nothing.
func ownShapes(intent ActionIntent) bool {
	spell, choice, ok := srd521.ParseCohortEntry(intent.EntryID)
	return ok && intent.Kind == srd521.SpellCast && spell.ID == srd521.AnimalShapesSpell && srd521.StoryUse(choice)
}

// shapeReason names why a character in another shape can't take intent, or "".
func shapeReason(pc domain.PlayerCharacter, intent ActionIntent) string {
	live := CharacterShape(pc.Stats)
	if live == nil {
		return ""
	}
	form, err := live.Shape()
	if err != nil {
		return err.Error()
	}
	if isFormAttack(intent) {
		return ""
	}
	name, spell, acts, animal := form.WithArticle(), "the Polymorph", "the Beast", live.Spell == srd521.AnimalShapesSpell
	if live.Spell != "" {
		spell = live.Label()
	}
	if live.Outlasts() {
		acts = "that creature"
	}
	switch rests := intent.Kind == srd521.ShortRest || intent.Kind == srd521.LongRest || intent.Kind == srd521.TravelHour; {
	case live.Shapechanged() && slices.Contains(shapechangeKinds, intent.Kind), animal && (intent.Kind == srd521.EndAnimalShape || ownShapes(intent)), rests && (animal || live.Outlasts()):
		return ""
	case rests:
		return fmt.Sprintf("You are %s until %s ends, within the hour. Wait for your own shape first.", name, spell)
	case intent.Kind == srd521.SpellCast && animal:
		return fmt.Sprintf("You are %s: you can't cast spells until %s ends.", name, spell)
	case intent.Kind == srd521.SpellCast:
		return fmt.Sprintf("You are %s: you can't speak or cast spells until %s ends.", name, spell)
	case live.Shapechanged() && !slices.Contains(shapeKinds, intent.Kind):
		return fmt.Sprintf("You are %s until %s ends: you can cast your spells and act as that creature can, and your other abilities wait.", name, spell)
	case !slices.Contains(shapeKinds, intent.Kind) || intent.ItemID != uuid.Nil:
		return fmt.Sprintf("You are %s until %s ends: your gear and your own abilities wait, and you act as %s can.", name, spell, acts)
	}
	_, sight := SightPerceptionTarget(intent.EntryID)
	nimble := intent.EntryID == combat.CunningActionEntry && form.NimbleEscape() && (intent.Kind == combat.EncounterDisengage || intent.Kind == combat.EncounterHide)
	plain := intent.EntryID == "" || slices.Contains([]string{combat.EncounterMove, combat.EncounterJump, combat.EncounterRollChoice, combat.EncounterDamageChoice, combat.EncounterAlertSwap, srd521.SavingThrow, srd521.SaveDamageResolve, srd521.FailedSaveChoice, srd521.FallResolve, srd521.TempHPChoice, srd521.EndConcentration, combat.EncounterEscape}, intent.Kind)
	if !plain && !nimble && !(sight && intent.Kind == srd521.AbilityCheck) {
		return fmt.Sprintf("You are %s, which can't do that.", name)
	}
	return ""
}

// FormStrike is an action of the shape a character has, and what its player chose for it.
type FormStrike struct {
	Shape *srd521.Polymorphed
	Form  srd521.CreatureForm
	// Action has the attacks it makes, in order.
	Action srd521.FormAction
	// Primal is the damage type of a Druid's Primal Strike, or "".
	Primal   string
	KnockOut bool
}

// FormAttack reads what a form attack's intent makes at campaign second now: an action of
// the form on its turn, or the one melee attack of its Opportunity Attack.
func FormAttack(stats []byte, now int, intent ActionIntent) (*FormStrike, error) {
	shape := WornShape(stats, now)
	form, err := shape.Shape()
	if err != nil {
		return nil, fmt.Errorf("You are not in a Beast's shape.")
	}
	id, primal, knockOut, ok := srd521.ParseFormAttack(strings.TrimPrefix(intent.EntryID, srd521.FormAttackPrefix))
	s := &FormStrike{Shape: shape, Form: form, Primal: primal, KnockOut: knockOut}
	if intent.Kind == combat.EncounterReact {
		part, err := form.Part(id)
		if !ok || err != nil || part.Attack == nil {
			return nil, fmt.Errorf("Choose one of your form's melee attacks.")
		}
		if primal != "" {
			return nil, fmt.Errorf("Primal Strike adds to a hit on your own turn, not to a Reaction.")
		}
		s.Action = srd521.FormAction{ID: id, Name: part.Name, Attacks: []string{id}}
		return s, nil
	}
	if !ok {
		return nil, fmt.Errorf("Choose one of your form's actions.")
	}
	s.Action, err = form.Action(id)
	return s, err
}

// IsFormAttack is isFormAttack for the engine.
func IsFormAttack(intent ActionIntent) bool { return isFormAttack(intent) }

// NimbleEscape reports a Disengage or Hide that a Beast's shape takes as a Bonus
// Action.
func NimbleEscape(stats []byte, now int, intent ActionIntent) bool {
	form, err := WornShape(stats, now).Shape()
	return err == nil && form.NimbleEscape() && intent.EntryID == combat.CunningActionEntry && (intent.Kind == combat.EncounterDisengage || intent.Kind == combat.EncounterHide)
}

// CunningName is the feature that lets the character Disengage or Hide with a Bonus
// Action: a Beast's Nimble Escape or the Rogue's Cunning Action.
func CunningName(stats []byte, now int, intent ActionIntent) string {
	if NimbleEscape(stats, now, intent) {
		return "Nimble Escape"
	}
	return "Cunning Action"
}

// prepareFormAttack previews an action of the shape the player has, on its turn. Each part
// has the stat block's own attack bonus and damage.
func prepareFormAttack(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, now int, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Choose one of your form's actions.")
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("A Beast's attack needs your active encounter turn.")
		return
	}
	strike, err := FormAttack(pc.Stats, now, intent)
	if err != nil {
		unavailable(err.Error())
		return
	}
	form, action := strike.Form, strike.Action
	p.Modifier, p.CostStatus = nil, "encounter"
	p.SourceIDs = []string{strike.Shape.Source(), form.Monster.ID}
	p.Options = nil
	if len(action.Attacks) > 1 {
		p.Options = append(p.Options, fmt.Sprintf("Multiattack: %d attacks. One that doesn't reach the creature is not made.", len(action.Attacks)))
	}
	for i, id := range action.Attacks {
		if !slices.Contains(action.Attacks[:i], id) {
			p.Options = append(p.Options, form.FormAttackText(id))
		}
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		unavailable("Action previews are unavailable for this character build.")
		return
	}
	if weary, ok := srd521.ExhaustionTerm(sheet.Exhaustion); ok {
		p.Options = append(p.Options, fmt.Sprintf("%s: %d from each attack roll.", weary.Label, weary.Value))
		p.SourceIDs = append(p.SourceIDs, weary.SourceID)
	}
	if strike.Primal != "" {
		if !strike.Shape.WildShaped() || !srd521.HasFeature(sheet, srd521.FeaturePrimalStrike) {
			unavailable("Primal Strike needs a Druid of level 7 or higher that chose it for Elemental Fury, in a Wild Shape form.")
			return
		}
		p.Options = append(p.Options, fmt.Sprintf("Primal Strike: once on your turn, the first hit of this action deals an extra %dd8 %s damage, doubled on a Critical Hit.", srd521.PrimalStrikeDice(srd521.DruidLevel(sheet)), strike.Primal))
		p.SourceIDs = append(p.SourceIDs, "srd-5.2.1:content/druid/elemental-fury")
	}
	if strike.KnockOut {
		p.Options = append(p.Options, srd521.KnockOutPreview())
		p.SourceIDs = append(p.SourceIDs, srd521.KnockOutSources()...)
	}
	if p.Options, p.SourceIDs, err = withAttackConditions(encounter, p.Options, p.SourceIDs); err != nil {
		unavailable(err.Error())
		return
	}
	p.Costs = []ActionCost{{ResourceID: "attack-action", Amount: 1}}
}

// formReach is the farthest any attack of an action reaches.
func formReach(form srd521.CreatureForm, action srd521.FormAction) int {
	feet := 0
	for _, id := range action.Attacks {
		feet = max(feet, form.Reach(id))
	}
	return feet
}

// FormOpportunity is the melee attack a character in a Beast's shape answers a
// creature's departure with, or "": the first one of the form's with a reach of 5
// feet, because the creature's step takes it from 5 feet to 10.
func FormOpportunity(stats []byte, now int) string {
	form, err := WornShape(stats, now).Shape()
	if err != nil {
		return ""
	}
	for _, a := range form.Actions() {
		for _, id := range a.Attacks {
			if part, err := form.Part(id); err == nil && part.Attack != nil && part.Attack.Reach == 5 {
				return srd521.FormAttackPrefix + id
			}
		}
	}
	return ""
}
