package game

import (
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
	// Cast is the live Polymorph it is under already.
	Cast string
}

// CreatureShape is the live Polymorph written on a creature's properties, or nil.
func CreatureShape(properties []byte) *srd521.Polymorphed {
	var stored struct {
		Shape *srd521.Polymorphed `json:"srd521_polymorph"`
	}
	_ = json.Unmarshal(properties, &stored)
	return stored.Shape
}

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

// Shifted is a creature that Polymorph holds.
type Shifted struct {
	ID    uuid.UUID
	Name  string
	Shape srd521.Polymorphed
}

// ReadShifted lists the creatures of the campaign that Polymorph holds.
func ReadShifted(ctx context.Context, db statedb.DBTX, campaign uuid.UUID) ([]Shifted, error) {
	rows, err := db.Query(ctx, `SELECT id,name,stats#>'{srd521,polymorph}' FROM player_characters WHERE campaign_id=$1 AND stats#>'{srd521,polymorph}' IS NOT NULL
UNION ALL SELECT id,name,properties->'`+srd521.PolymorphKey+`' FROM npcs WHERE campaign_id=$1 AND properties ? '`+srd521.PolymorphKey+`' ORDER BY 2,1`, campaign)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Shifted, error) {
		var s Shifted
		var raw []byte
		if err := row.Scan(&s.ID, &s.Name, &raw); err != nil {
			return s, err
		}
		return s, json.Unmarshal(raw, &s.Shape)
	})
}

// shapeLines tell the storyteller who is in a Beast's shape.
func shapeLines(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, now int) ([]string, error) {
	all, err := ReadShifted(ctx, db, campaign)
	if err != nil {
		return nil, err
	}
	const lasts = "keeps its personality and has the beast's body, senses and wits, can't speak or cast spells, and its gear is part of the shape"
	var out, others []string
	for _, s := range all {
		form, err := s.Shape.Shape()
		if err != nil || s.Shape.Until <= now {
			continue
		}
		what := strings.ToLower(form.WithArticle())
		if s.ID == actor {
			out = append(out, fmt.Sprintf("is %s (Polymorph, for another %s at most): it %s", what, srd521.TimeLeft(s.Shape.Until-now), lasts))
			continue
		}
		others = append(others, fmt.Sprintf("%s, now %s, for another %s at most", s.Name, what, srd521.TimeLeft(s.Shape.Until-now)))
	}
	if len(others) > 0 {
		out = append(out, "creatures that Polymorph has turned into beasts: "+strings.Join(others, "; ")+". Each "+lasts)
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
	self.Shape = &ShapeTarget{Willing: true, Limit: srd521.PolymorphLimit(pc.Level)}
	all := []CohortTarget{self}
	needs := cohortNeeds{rangeFeet: rangeFeet, visible: true}
	party, err := readCohortCharacters(ctx, db, c, pc, needs, lock)
	if err != nil {
		return "", err
	}
	for _, t := range party {
		var stored map[string]json.RawMessage
		if t.HP <= 0 || json.Unmarshal(t.Raw, &stored) != nil {
			continue
		}
		var level int
		if err := db.QueryRow(ctx, `SELECT level FROM player_characters WHERE id=$1 AND campaign_id=$2`, t.ID, c.ID).Scan(&level); err != nil {
			return "", err
		}
		f, ok := parseSpellTarget(stored[spellTargetKey], pc.ID, pc.CurrentLocationID, false)
		if !ok {
			continue
		}
		t.Shape = &ShapeTarget{Willing: *f.Willing, Limit: srd521.PolymorphLimit(level)}
		if live := CharacterShape(t.Raw); live != nil {
			t.Shape.Cast = live.Cast
		}
		all = append(all, t)
	}
	creatures, err := readCohortCreatures(ctx, db, c, pc, needs, lock)
	if err != nil {
		return "", err
	}
	ruled, err := readRuledSpellFacts(ctx, db, c.ID, pc.ID)
	if err != nil {
		return "", err
	}
	form, err := srd521.BeastFormRecord(plan.Choice)
	if err != nil {
		return "Choose the Beast that the creature becomes.", nil
	}
	var refused []string
	for _, t := range creatures {
		facts, known := ruled[t.ID]
		f, ok := parseSpellTarget(t.Raw, pc.ID, pc.CurrentLocationID, true)
		if !ok {
			continue
		}
		if !known {
			refused = append(refused, fmt.Sprintf("Edda has no stat block to give %s back.", t.Name))
			continue
		}
		t.Shape = &ShapeTarget{Willing: *f.Willing, Limit: facts.own.CR, Own: &facts.own, Cast: facts.shape}
		all = append(all, t)
	}
	own := ""
	if held != nil {
		own = held.ID
	}
	plan.MaxTargets = 1
	for _, t := range all {
		reason := srd521.PolymorphReason(plan.Choice, t.Name, t.Shape.Limit)
		if reason == "" && t.Shape.Cast != "" && t.Shape.Cast != own {
			reason = fmt.Sprintf("%s is already in the shape of another caster's Polymorph.", t.Name)
		}
		if reason != "" {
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

// isFormAttack reports an intent that takes an action of the Beast's shape a
// Polymorph gave the character: on its turn, or as an Opportunity Attack.
func isFormAttack(intent ActionIntent) bool {
	return (intent.Kind == combat.EncounterWildShape || intent.Kind == combat.EncounterReact) && strings.HasPrefix(intent.EntryID, srd521.FormAttackPrefix)
}

// shapeKinds are what a character can still do in a Beast's shape besides the
// Beast's own actions: move, take the common actions, roll what is asked of it and
// answer what waits.
var shapeKinds = []string{
	combat.EncounterStart, combat.EncounterEndTurn, combat.EncounterMove, combat.EncounterJump, combat.EncounterApproach, combat.EncounterRetreat,
	combat.EncounterDropProne, combat.EncounterStand, combat.EncounterExtinguish, combat.EncounterDash, combat.EncounterDodge, combat.EncounterDisengage,
	combat.EncounterHide, combat.EncounterEscape, combat.EncounterStandDown, combat.EncounterDecline, combat.EncounterRollChoice, combat.EncounterDamageChoice, combat.EncounterAlertSwap,
	srd521.AbilityCheck, srd521.SavingThrow, srd521.SaveDamageResolve, srd521.FailedSaveChoice, srd521.FallResolve, srd521.DeathSave, srd521.TempHPChoice, srd521.EndConcentration,
}

// shapeReason names why a character in a Beast's shape can't take intent, or "".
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
	name := form.WithArticle()
	switch {
	case intent.Kind == srd521.ShortRest || intent.Kind == srd521.LongRest || intent.Kind == srd521.TravelHour:
		return fmt.Sprintf("You are %s until the Polymorph ends, within the hour. Wait for your own shape first.", name)
	case intent.Kind == srd521.SpellCast:
		return fmt.Sprintf("You are %s: you can't speak or cast spells until the Polymorph ends.", name)
	case !slices.Contains(shapeKinds, intent.Kind) || intent.ItemID != uuid.Nil:
		return fmt.Sprintf("You are %s until the Polymorph ends: your gear and your own abilities wait, and you act as the Beast can.", name)
	}
	_, sight := SightPerceptionTarget(intent.EntryID)
	nimble := intent.EntryID == combat.CunningActionEntry && form.NimbleEscape() && (intent.Kind == combat.EncounterDisengage || intent.Kind == combat.EncounterHide)
	plain := intent.EntryID == "" || slices.Contains([]string{combat.EncounterMove, combat.EncounterJump, combat.EncounterRollChoice, combat.EncounterDamageChoice, combat.EncounterAlertSwap, srd521.SavingThrow, srd521.SaveDamageResolve, srd521.FailedSaveChoice, srd521.FallResolve, srd521.TempHPChoice, srd521.EndConcentration, combat.EncounterEscape}, intent.Kind)
	if !plain && !nimble && !(sight && intent.Kind == srd521.AbilityCheck) {
		return fmt.Sprintf("You are %s, which can't do that.", name)
	}
	return ""
}

// formAttacks are the attacks one action of the character's Beast shape makes.
func formAttacks(stats []byte, entry string) (srd521.CreatureForm, srd521.FormAction, bool, error) {
	form, err := CharacterShape(stats).Shape()
	if err != nil {
		return form, srd521.FormAction{}, false, fmt.Errorf("You are not in a Beast's shape.")
	}
	id, knockOut, ok := srd521.ParseFormAttack(strings.TrimPrefix(entry, srd521.FormAttackPrefix))
	if !ok {
		return form, srd521.FormAction{}, false, fmt.Errorf("Choose one of your form's actions.")
	}
	action, err := form.Action(id)
	return form, action, knockOut, err
}

// formReaction is the one attack a form's Opportunity Attack makes.
func formReaction(stats []byte, entry string) (srd521.CreatureForm, srd521.FormAction, bool, error) {
	form, err := CharacterShape(stats).Shape()
	if err != nil {
		return form, srd521.FormAction{}, false, fmt.Errorf("You are not in a Beast's shape.")
	}
	id, knockOut, ok := srd521.ParseFormAttack(strings.TrimPrefix(entry, srd521.FormAttackPrefix))
	part, err := form.Part(id)
	if !ok || err != nil || part.Attack == nil {
		return form, srd521.FormAction{}, false, fmt.Errorf("Choose one of your form's melee attacks.")
	}
	return form, srd521.FormAction{ID: id, Name: part.Name, Attacks: []string{id}}, knockOut, nil
}

// FormAttack reads what a form attack's intent makes: the form, the action with its
// attacks in order, and whether it means to knock out.
func FormAttack(stats []byte, intent ActionIntent) (srd521.CreatureForm, srd521.FormAction, bool, error) {
	if intent.Kind == combat.EncounterReact {
		return formReaction(stats, intent.EntryID)
	}
	return formAttacks(stats, intent.EntryID)
}

// IsFormAttack is isFormAttack for the engine.
func IsFormAttack(intent ActionIntent) bool { return isFormAttack(intent) }

// NimbleEscape reports a Disengage or Hide that a Beast's shape takes as a Bonus
// Action.
func NimbleEscape(stats []byte, intent ActionIntent) bool {
	form, err := CharacterShape(stats).Shape()
	return err == nil && form.NimbleEscape() && intent.EntryID == combat.CunningActionEntry && (intent.Kind == combat.EncounterDisengage || intent.Kind == combat.EncounterHide)
}

// CunningName is the feature that lets the character Disengage or Hide with a Bonus
// Action: a Beast's Nimble Escape or the Rogue's Cunning Action.
func CunningName(stats []byte, intent ActionIntent) string {
	if NimbleEscape(stats, intent) {
		return "Nimble Escape"
	}
	return "Cunning Action"
}

// prepareFormAttack previews an action of the Beast's shape a Polymorph gave the
// player, on its turn. Each part has the stat block's own attack bonus and damage.
func prepareFormAttack(pc domain.PlayerCharacter, intent ActionIntent, encounter *combat.Encounter, p *ActionPreview) {
	unavailable := func(reason string) { p.Available, p.Reason = false, reason }
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		unavailable("Choose one of your form's actions.")
		return
	}
	if encounter == nil || encounter.Status != "active" || !encounter.Active().Player {
		unavailable("A Beast's attack needs your active encounter turn.")
		return
	}
	form, action, knockOut, err := FormAttack(pc.Stats, intent)
	if err != nil {
		unavailable(err.Error())
		return
	}
	p.Modifier, p.CostStatus = nil, "encounter"
	p.SourceIDs = []string{srd521.PolymorphSource, form.Monster.ID}
	p.Options = nil
	if len(action.Attacks) > 1 {
		p.Options = append(p.Options, fmt.Sprintf("Multiattack: %d attacks. One that doesn't reach the creature is not made.", len(action.Attacks)))
	}
	for i, id := range action.Attacks {
		if !slices.Contains(action.Attacks[:i], id) {
			p.Options = append(p.Options, form.FormAttackText(id))
		}
	}
	if knockOut {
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
func FormOpportunity(stats []byte) string {
	form, err := CharacterShape(stats).Shape()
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
