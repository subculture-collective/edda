package srd521

import (
	"encoding/json"
	"fmt"
	"slices"
)

// The special actions of the familiar creatures as roster foes: the Imp's,
// Quasit's and Sprite's Invisibility, the Quasit's Scare and Shape-Shift, the
// Sprite's Heart Sight and Enchanting Bow, and the Pseudodragon's Sting
// (docs/familiar-creature-actions.md).

// The declared tactics of a roster ruling that choose a special action.
// A Shape-Shift tactic is FoeShapeShiftPrefix and a form.
const (
	FoeTacticInvisibility = "invisibility"
	FoeTacticScare        = "scare"
	FoeTacticHeartSight   = "heart-sight"
	FoeShapeShiftPrefix   = "shape-shift-"

	// FoeShapeShift and FoeSting are the special actions with no tactic name.
	FoeShapeShift = "shape-shift"
	FoeSting      = "sting"

	QuasitTrueForm = "true"
)

const (
	PseudodragonStingSource = prefix + "monsters/pseudodragon/sting"
	QuasitScareSource       = prefix + "monsters/quasit/scare"
	QuasitShapeShiftSource  = prefix + "monsters/quasit/shape-shift"
	SpriteBowSource         = prefix + "monsters/sprite/enchanting-bow"
	SpriteHeartSightSource  = prefix + "monsters/sprite/heart-sight"

	// The outcomes of an Enchanting Bow hit on its attack receipt.
	SpriteBowCharmed = "sprite-bow-charmed"
	SpriteBowImmune  = "sprite-bow-immune"

	StingDC            = 12
	StingRangeFeet     = 5
	StingPoisonSeconds = 3600

	ScareDC        = 10
	ScareRangeFeet = 20

	HeartSightDC        = 10
	HeartSightRangeFeet = 5

	longRestSeconds = 8 * 3600
)

// HeartSightKey is the npcs.properties key that holds what a Sprite learned
// with Heart Sight. It is the Sprite's knowledge and is never sent to clients.
const HeartSightKey = "srd521_heart_sight"

// AlignmentUnknown is what Heart Sight learns where Edda records no alignment.
const AlignmentUnknown = "unknown"

// quasitForms are the walking Speeds and the printed other Speed of each form.
var quasitForms = map[string]struct {
	walk  int
	other string
}{
	"bat":          {10, "Fly 40 feet"},
	"centipede":    {40, "Climb 40 feet"},
	"toad":         {40, "Swim 40 feet"},
	QuasitTrueForm: {40, ""},
}

// QuasitFormSpeed is a form's walking Speed and its other printed Speed.
func QuasitFormSpeed(form string) (int, string, bool) {
	f, ok := quasitForms[form]
	return f.walk, f.other, ok
}

// ShapeShiftForm is the form a Shape-Shift tactic names, or "".
func ShapeShiftForm(tactic string) string {
	if len(tactic) <= len(FoeShapeShiftPrefix) || tactic[:len(FoeShapeShiftPrefix)] != FoeShapeShiftPrefix {
		return ""
	}
	form := tactic[len(FoeShapeShiftPrefix):]
	if _, ok := quasitForms[form]; !ok {
		return ""
	}
	return form
}

// FoeTacticPlays reports a tactic a roster foe's record supports.
func FoeTacticPlays(slug, tactic string) bool {
	switch tactic {
	case FoeTacticInvisibility:
		return slug == FoeImp || slug == FoeQuasit || slug == FoeSprite
	case FoeTacticScare:
		return slug == FoeQuasit
	case FoeTacticHeartSight:
		return slug == FoeSprite
	}
	return slug == FoeQuasit && ShapeShiftForm(tactic) != ""
}

// ShapeShift puts a Quasit in a form and returns the block with its walking
// Speed. Nothing else about its statistics or Hit Points changes, and it
// gains no attack of the form.
func (p FoeStatBlock) ShapeShift(form string) (FoeStatBlock, int, error) {
	walk, _, ok := QuasitFormSpeed(form)
	if p.Slug != FoeQuasit || !ok {
		return p, 0, fmt.Errorf("unsupported Shape-Shift form %q", form)
	}
	p.Form = form
	if form == QuasitTrueForm {
		p.Form = ""
	}
	return p, walk, nil
}

// FoeInvisibility is the Invisibility spell an Imp, Quasit or Sprite casts on
// itself: the spell's own duration and Concentration, with no components.
func FoeInvisibility(p FoeStatBlock, castID, casterID, targetID string, now int) (*Concentration, error) {
	m, err := p.Record()
	if err != nil {
		return nil, err
	}
	if !FoeTacticPlays(p.Slug, FoeTacticInvisibility) || !slices.ContainsFunc(m.Actions, func(a MonsterAction) bool { return a.ID == InvisibilitySpell }) {
		return nil, fmt.Errorf("%s can't cast Invisibility", m.Name)
	}
	if casterID == "" || targetID != casterID {
		return nil, fmt.Errorf("%s casts Invisibility only on itself", m.Name)
	}
	spell, ok := CohortSpellByID(InvisibilitySpell)
	if !ok || castID == "" || now < 0 {
		return nil, fmt.Errorf("the Invisibility spell is unavailable")
	}
	return &Concentration{ID: castID, Spell: spell.ID, RecipientIDs: []string{casterID}, StartedAt: now, ExpiresAt: now + spell.Concentration}, nil
}

// DamageConcentrationDC is the Constitution save DC one instance of damage
// forces on a concentrating creature.
func DamageConcentrationDC(damage int) int { return min(30, max(10, damage/2)) }

// StingOutcome reads the Sting's Constitution save: a failure gives the
// Poisoned condition, and a failure by 5 or more also Unconscious.
func StingOutcome(save SaveRoll) (poisoned, unconscious bool) {
	if save.Success {
		return false, false
	}
	return true, save.DC-save.Total >= 5
}

// StingInstances are the two conditions one Sting can give, both ending with
// its hour.
func StingInstances(id string, until int) (poisoned, unconscious ConditionInstance) {
	return ConditionInstance{ID: "sting:" + id + ":poisoned", Condition: ConditionPoisoned, Source: PseudodragonStingSource, Until: until},
		ConditionInstance{ID: "sting:" + id + ":unconscious", Condition: ConditionUnconscious, Source: PseudodragonStingSource, Until: until}
}

// WakeStung ends the Unconscious condition of a Sting or a Symbol, as damage or a
// creature's action to wake does. Poisoned and every other condition stay.
func WakeStung(c Conditions) (Conditions, bool) {
	after, ended := c.Without(func(i ConditionInstance) bool {
		return i.Condition == ConditionUnconscious && (i.Source == PseudodragonStingSource || IsWardInstance(i.ID))
	})
	return after, len(ended) > 0
}

// StungUnconscious reports a creature a Sting or a Symbol holds Unconscious.
func StungUnconscious(c Conditions) bool {
	_, ok := WakeStung(c)
	return ok
}

// StingDamage rolls the Sting's printed Poison damage.
func StingDamage(p FoeStatBlock, dice Dice) (int, []int, error) {
	m, err := p.Record()
	if err != nil {
		return 0, nil, err
	}
	for _, a := range m.Actions {
		// An Imp's Sting is an attack, not this saving throw.
		if p.Slug != FoePseudodragon || a.ID != FoeSting {
			continue
		}
		for _, e := range a.Effects {
			if e.Key != "effect/poison-damage" || e.Dice == nil {
				continue
			}
			total, rolled := e.Dice.Modifier, make([]int, e.Dice.Dice)
			for i := range rolled {
				rolled[i] = dice.Intn(e.Dice.Sides) + 1
				total += rolled[i]
			}
			return total, rolled, nil
		}
	}
	return 0, nil, fmt.Errorf("%s has no Sting", m.Name)
}

// HeartSightKnowledge is what a Sprite learned from one creature.
type HeartSightKnowledge struct {
	TargetID  string `json:"target_id"`
	Alignment string `json:"alignment"`
	Emotion   string `json:"emotion"`
}

// HeartSightSave is Heart Sight's save for a creature of the type.
func HeartSightSave(save AreaSave, creatureType string) AreaSave {
	save.AutoFail = save.AutoFail || HeartSightAutoFails(creatureType)
	return save
}

// HeartSightAutoFails reports the creature types that fail Heart Sight's save
// without rolling.
func HeartSightAutoFails(creatureType string) bool {
	return creatureType == "celestial" || creatureType == "fiend" || creatureType == "undead"
}

// KnownAlignment is the alignment a character's own record holds, or
// AlignmentUnknown. It is never guessed from class, species or conduct.
func KnownAlignment(stats []byte) string {
	var envelope struct {
		Build *Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &envelope) == nil && envelope.Build != nil {
		if c := envelope.Build.CreationChoices; c != nil {
			if c.Origin != nil && c.Origin.Alignment != "" {
				return c.Origin.Alignment
			}
			if c.WarlockAdmission != nil && c.WarlockAdmission.Alignment != "" {
				return c.WarlockAdmission.Alignment
			}
		}
	}
	return AlignmentUnknown
}

// The NPC ruling keys behind a creature's 1/Day use: when it was spent, and
// when the creature last completed a Long Rest.
const (
	ScareKey            = "srd521_scare"
	CreatureLongRestKey = "srd521_long_rest"
)

// CreatureUseSpent reads those two records and reports a use that has not yet
// come back. A record it cannot read leaves the use spent.
func CreatureUseSpent(spent, rest []byte, now int) bool {
	if len(spent) == 0 {
		return false
	}
	var use struct {
		SpentAt int `json:"spent_at"`
	}
	if json.Unmarshal(spent, &use) != nil {
		return true
	}
	var long struct {
		CompletedAt int `json:"completed_at"`
	}
	if len(rest) > 0 && json.Unmarshal(rest, &long) != nil {
		return true
	}
	return !CreatureDailyRecovered(use.SpentAt, long.CompletedAt, now)
}

// CreatureDailyRecovered reports that a creature's 1/Day use, spent at
// spentAt, came back: the creature itself completed a Long Rest after it. No
// dawn, calendar day or another creature's rest returns it.
func CreatureDailyRecovered(spentAt, restCompletedAt, now int) bool {
	return restCompletedAt >= spentAt+longRestSeconds && restCompletedAt <= now
}
