package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	headroomKey     = "srd521_headroom"
	headroomProfile = "headroom-v1"
	// headroomMax is the most open space above a fight that Edda asks about.
	headroomMax = 500

	// liftObject is the option of the form for an object, and liftNobody the one for a
	// target that nobody holds on to.
	liftObject = "object"
	liftNobody = "nobody"
)

// LiftRecord is what Levitate holds up in the air, and how high.
type LiftRecord struct {
	// On is the creature it holds, or nil for an object, and Self that it is the caster.
	On   uuid.UUID `json:"on,omitzero"`
	Self bool      `json:"self,omitempty"`
	Name string    `json:"name,omitempty"`
	Up   int       `json:"up_feet"`
}

// aloft says how high up something is.
func aloft(feet int) string {
	if feet == 0 {
		return "on the ground"
	}
	return fmt.Sprintf("%d feet up", feet)
}

func (m StoryMagic) liftNotes() []string {
	switch {
	case m.Lift == nil:
		return nil
	case m.Lift.Self:
		return []string{"you are " + aloft(m.Lift.Up)}
	case m.Lift.On != uuid.Nil:
		return []string{m.Lift.Name + " is " + aloft(m.Lift.Up)}
	}
	return []string{aloft(m.Lift.Up)}
}

func (m StoryMagic) liftLine() string {
	switch {
	case m.Lift == nil:
		return ""
	case m.Lift.Self:
		return " The character is " + aloft(m.Lift.Up) + "."
	case m.Lift.On != uuid.Nil:
		return " " + m.Lift.Name + " is " + aloft(m.Lift.Up) + "."
	}
	return " It is " + aloft(m.Lift.Up) + "."
}

// lifts reports a later use of a lift spell that fits what it holds.
func (m StoryMagic) lifts(choice string) bool {
	switch {
	case m.Lift == nil:
		return true
	case choice == srd521.FloatRise:
		return m.Lift.Self
	case choice == srd521.FloatShift:
		return !m.Lift.Self && m.Lift.On != uuid.Nil
	}
	return !m.Lift.Self
}

// liftPlays reports a later use of a lift spell that Edda offers now: in a fight it moves
// the creatures itself, and outside one the player says what happens.
func (m StoryMagic) liftPlays(choice string, fighting bool) bool {
	if srd521.LiftFights(choice) {
		return fighting
	}
	return !fighting || !srd521.LiftTells(choice) || m.Lift == nil || m.Lift.On == uuid.Nil
}

// headroomRuling is how much open space the storyteller says is above a fight.
type headroomRuling struct {
	Profile   string    `json:"profile"`
	Location  uuid.UUID `json:"location_id"`
	Encounter uuid.UUID `json:"encounter_id"`
	Feet      int       `json:"feet"`
}

// readHeadroom is the open space above the fight, or false when nobody ruled on it.
func readHeadroom(stats []byte, location *uuid.UUID, enc *combat.Encounter) (int, bool) {
	var stored struct {
		Ruling *headroomRuling `json:"srd521_headroom"`
	}
	if location == nil || enc == nil || json.Unmarshal(stats, &stored) != nil || stored.Ruling == nil {
		return 0, false
	}
	r := stored.Ruling
	return r.Feet, r.Profile == headroomProfile && r.Location == *location && r.Encounter == enc.ID && r.Feet >= 0 && r.Feet <= headroomMax
}

// headroom asks once in a fight how high a spell can lift somebody there.
func (b *sceneBuilder) headroom() *SceneForm {
	feet := SceneField{ID: "feet", Label: "How many feet of open space are above the creatures here (500 under the open sky)", Kind: SceneNumber, Max: headroomMax}
	if now, ok := readHeadroom(b.pc.Stats, b.pc.CurrentLocationID, b.enc); ok {
		feet.Value = []string{strconv.Itoa(now)}
	}
	form := &SceneForm{Title: "How high the space here is", Help: "A creature can't rise higher than the ceiling. The answer holds for this fight.", Fields: []SceneField{feet}}
	open := func(stats []byte) bool {
		_, ok := readHeadroom(stats, b.pc.CurrentLocationID, b.enc)
		return !ok
	}
	b.settle(form, headroomKey, "", open, func(v SceneAnswers) (any, error) {
		return b.fact(headroomProfile, map[string]any{"encounter_id": b.fightID(), "feet": v.number(feet.ID)}), nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err == nil {
			ruling.Text = fmt.Sprintf("The GM ruled that %d feet of open space are above the creatures here.", v.number(feet.ID))
		}
		return ruling, err
	}
	return form
}

// liftRuling is what a lift spell does to an object, or to a creature outside a fight.
type liftRuling struct {
	// On is the creature that it moves, or nil for an object.
	On uuid.UUID `json:"on,omitzero"`
	// Resists is who makes a saving throw against it, or nil for nobody.
	Resists uuid.UUID `json:"resists,omitzero"`
	// Up is how high Levitate takes it.
	Up   int    `json:"up_feet"`
	Pose string `json:"pose"`
}

// stands reports an answer about creatures that are still where they were.
func (r *liftRuling) stands(location *uuid.UUID, enc *combat.Encounter) bool {
	return r != nil && r.Pose == ScenePose(location, enc)
}

// liftFields are the questions about what a lift spell moves, beyond what the player
// says of it.
func (b *sceneBuilder) liftFields(spell srd521.StorySpell, choice string, now *storyRuling) ([]SceneField, error) {
	_, later, _ := srd521.LiftChoice(choice)
	known, options, _, err := b.creatures(spell.RangeFeet)
	if err != nil {
		return nil, err
	}
	floats := spell.ID == srd521.LevitateSpell
	on := SceneField{ID: "on", Player: true, Label: "What you move", Kind: SceneOne, Options: []SceneOption{{ID: liftObject, Label: "An object"}}, Value: []string{liftObject}}
	resists := SceneField{ID: "resists", about: "what", When: &SceneWhen{Field: "possible", Option: yes}, Kind: SceneOne, Options: []SceneOption{{ID: liftNobody, Label: "Nobody"}},
		Label: "Who resists it with a Strength saving throw: a creature that is moved and isn't willing, or whoever wears or carries the object"}
	if floats {
		resists.Label = "Who resists it with a Constitution saving throw: a creature that is lifted and isn't willing"
	}
	for i, t := range known {
		if t.Kind != "self" {
			on.Options, resists.Options = append(on.Options, options[i]), append(resists.Options, options[i])
		}
	}
	out := []SceneField{}
	// In a fight Edda moves the creatures itself, and Levitate lifts only loose objects.
	crowd, chooses := len(on.Options) > 1, !b.fighting() && !(floats && later)
	if crowd && chooses {
		out = append(out, on)
	}
	if floats {
		height := SceneField{ID: "height", Player: true, Label: "How high it is then, in feet", Kind: SceneNumber, Min: 1, Max: srd521.LevitateRiseFeet, Value: []string{strconv.Itoa(srd521.LevitateRiseFeet)}}
		if later {
			live := StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now)
			i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Spell == spell.ID && m.Lift != nil })
			if i < 0 {
				return nil, nil
			}
			up := live[i].Lift.Up
			height.Min, height.Max, height.Value = max(0, up-srd521.LevitateRiseFeet), up+srd521.LevitateRiseFeet, []string{strconv.Itoa(up)}
		}
		out = append(out, height)
	}
	if crowd && (chooses || !floats) {
		out = append(out, resists)
	}
	if now != nil {
		for i := range out {
			switch out[i].ID {
			case on.ID:
				out[i].Value = []string{orElse(now.Lift.On, liftObject)}
			case "height":
				out[i].Value = []string{strconv.Itoa(now.Lift.Up)}
			case resists.ID:
				out[i].Value = []string{orElse(now.Lift.Resists, liftNobody)}
			}
		}
	}
	return out, nil
}

// orElse is an ID as an option, or another option for nil.
func orElse(id uuid.UUID, other string) string {
	if id == uuid.Nil {
		return other
	}
	return id.String()
}

// liftAnswers reads the answers to liftFields.
func (b *sceneBuilder) liftAnswers(spell srd521.StorySpell, v SceneAnswers) (*liftRuling, error) {
	r := &liftRuling{Up: v.number("height"), Pose: ScenePose(b.pc.CurrentLocationID, b.enc)}
	if on := v.ids("on"); len(on) == 1 {
		r.On = on[0]
	}
	if who := v.ids("resists"); len(who) == 1 {
		r.Resists = who[0]
	}
	switch {
	case r.Resists == uuid.Nil || r.Resists == r.On:
		return r, nil
	case r.On != uuid.Nil:
		return nil, errors.New("Only the creature that the spell moves can resist it.")
	case spell.ID == srd521.LevitateSpell:
		return nil, errors.New("Levitate lifts only a loose object, which nobody wears or carries.")
	}
	return r, nil
}

// LiftHeight is a height that the player can choose for a creature. ID names both, as a
// target.
type LiftHeight struct {
	ID, On uuid.UUID
	Feet   int
}

// LiftPlan is what a prepared use of a lift spell reads.
type LiftPlan struct {
	Does  string
	Later bool
	// Live is the spell of a later use.
	Live *StoryMagic
	// Room is the open space above a fight.
	Room    int
	Heights []LiftHeight
	// Moves is the creature that it moves outside a fight, and Resists who makes the save
	// against what the player says it does.
	Moves, Resists *CohortTarget
	options        []string
}

// offers lists the heights that creature on can go to from one height, up to most feet
// away from it.
func (l *LiftPlan) offers(plan *CohortPlan, on uuid.UUID, from, most int, allowed func(feet int) bool) {
	for feet := max(0, from-most); feet <= from+most; feet += 5 {
		if feet == from || feet > l.Room || !allowed(feet) {
			continue
		}
		height := LiftHeight{ID: uuid.NewSHA1(on, []byte(fmt.Sprintf("height-%d", feet))), On: on, Feet: feet}
		l.Heights = append(l.Heights, height)
		plan.Targets = append(plan.Targets, CohortTarget{ID: height.ID, Kind: "effect", Name: capitalized(aloft(feet))})
	}
}

// prepareLift prepares a casting or a later use of a lift spell. It returns why that
// can't be done, or "".
func prepareLift(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, slot, now int, lock bool) (string, error) {
	story := plan.Story
	spell := story.Spell
	does, later, ok := srd521.LiftChoice(plan.Choice)
	if !ok {
		return "Choose what you do with " + spell.Label + ".", nil
	}
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	fighting := enc != nil && enc.Status == "active"
	lift := &LiftPlan{Does: does, Later: later, Room: headroomMax}
	story.Lift, plan.MaxTargets, plan.Targets = lift, 1, nil
	if later {
		i := slices.IndexFunc(story.Live, func(m StoryMagic) bool {
			return m.Spell == spell.ID && slices.ContainsFunc(m.uses(now), func(c srd521.SpellChoice) bool { return c.ID == plan.Choice })
		})
		if i < 0 {
			return "No " + spell.Label + " of yours is there for that.", nil
		}
		lift.Live = &story.Live[i]
		conditions, err := casterConditions(ctx, database, campaign, pc)
		if err != nil {
			return "", err
		}
		if conditions.IsIncapacitated() {
			return "You can't do that while Incapacitated.", nil
		}
	}
	if fighting && enc.Active().ID != pc.ID {
		return "You do that on your turn.", nil
	}
	if srd521.LiftTells(plan.Choice) {
		return prepareLiftStory(ctx, database, campaign, pc, plan, self, enc, slot, now, lock)
	}
	if !fighting && srd521.LiftFights(plan.Choice) {
		return "Edda moves creatures itself only in a fight. Outside one, choose the option for an object or a creature outside a fight, and say what you do.", nil
	}
	if fighting && srd521.LiftRaises(plan.Choice) {
		if lift.Room, ok = readHeadroom(pc.Stats, pc.CurrentLocationID, enc); !ok {
			return "Ask the storyteller first how much open space is above the creatures here.", nil
		}
	}
	switch does {
	case srd521.FloatSelf, srd521.FloatRise:
		return prepareFloat(plan, pc, enc, fighting), nil
	case srd521.FloatShift:
		on := lift.Live.Lift.On
		space := enc.SpaceOf(on)
		if !enc.Living(on) || space == nil || space.Validate() != nil {
			return lift.Live.Lift.Name + " isn't in this fight.", nil
		}
		ground, height := enc.GroundTo(on), enc.HeightOf(pc.ID)
		lift.offers(plan, on, enc.HeightOf(on), srd521.LevitateRiseFeet, func(feet int) bool {
			return max(ground, feet-height, height-feet) <= spell.RangeFeet
		})
		if len(plan.Targets) == 0 {
			return lift.Live.Lift.Name + " is out of range, or can't go any higher here.", nil
		}
		lift.options = append(lift.options, lift.Live.Lift.Name+" is "+aloft(enc.HeightOf(on))+" now.")
		return "", nil
	}
	return prepareGrip(ctx, database, campaign, pc, plan, enc, lock)
}

// prepareFloat offers the heights that Levitate can take the caster to.
func prepareFloat(plan *CohortPlan, pc domain.PlayerCharacter, enc *combat.Encounter, fighting bool) string {
	lift := plan.Story.Lift
	from, most := 0, srd521.LevitateRiseFeet
	if lift.Later {
		from = lift.Live.Lift.Up
	}
	if fighting {
		if enc.Mount != nil {
			return "You can't rise into the air while you ride."
		}
		if enc.Enclosing(pc.ID) != nil {
			return "What is around you keeps you where you are."
		}
		if lift.Later {
			from, most = enc.HeightOf(pc.ID), enc.FloatLeft()
		}
	}
	lift.offers(plan, pc.ID, from, most, func(int) bool { return true })
	switch {
	case len(plan.Targets) > 0:
	case lift.Later && most < 5:
		return "You can't go up or down any more on this turn."
	default:
		return "There is no room to rise here."
	}
	if lift.Later {
		lift.options = append(lift.options, "You are "+aloft(from)+" now. Going up or down costs that much movement.")
	}
	return ""
}

// prepareGrip offers the creatures of the fight that a lift spell can take hold of.
func prepareGrip(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, enc *combat.Encounter, lock bool) (string, error) {
	spell, lift := plan.Story.Spell, plan.Story.Lift
	if enc.Enclosing(pc.ID) != nil {
		return "What is around you keeps your spell in.", nil
	}
	found, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: spell.RangeFeet, visible: true}, lock)
	if err != nil {
		return "", err
	}
	reason := "You see no creature within 60 feet that the spell can take hold of."
	for _, t := range found {
		space := enc.SpaceOf(t.ID)
		if !enc.IsFoe(t.ID) || !enc.Living(t.ID) || space == nil || space.Validate() != nil || space.Behind != nil || !enc.PlayerSees(t.ID) || enc.Enclosing(t.ID) != nil {
			continue
		}
		if why, err := liftFits(ctx, database, campaign.ID, pc, spell.ID, t.ID, t.Name, lock); err != nil {
			return "", err
		} else if why != "" {
			reason = why
			continue
		}
		height, ground := enc.HeightOf(t.ID), enc.GroundTo(t.ID)
		switch lift.Does {
		case srd521.GripLift, srd521.FloatCreature:
			if liftTo(enc, lift, pc.ID, t.ID) <= height {
				reason = "There is no room above " + t.Name + " to lift it."
				continue
			}
		case srd521.GripPush:
			if srd521.TelekinesisPush(ground) < 5 {
				reason = t.Name + " is as far away as your spell reaches."
				continue
			}
		case srd521.GripPull:
			if ground <= 5 {
				reason = t.Name + " is beside you already."
				continue
			}
		case srd521.GripWrest:
			weapon := enc.Wields(t.ID)
			if weapon == nil {
				reason = t.Name + " holds no weapon that you could pull away."
				continue
			}
			lift.options = append(lift.options, t.Name+" holds a "+weapon.Label+".")
		}
		plan.Targets = append(plan.Targets, t)
	}
	if len(plan.Targets) == 0 {
		return reason, nil
	}
	plan.Targets, err = withDefense(ctx, database, campaign.ID, plan.Targets, lock)
	return "", err
}

// liftTo is how high a lift spell takes creature id.
func liftTo(enc *combat.Encounter, lift *LiftPlan, caster, id uuid.UUID) int {
	height := enc.HeightOf(id)
	if lift.Does == srd521.GripLift {
		return srd521.TelekinesisLift(height, enc.HeightOf(caster), lift.Room)
	}
	return max(height, min(height+srd521.LevitateRiseFeet, enc.HeightOf(caster)+srd521.LevitateRangeFeet, lift.Room))
}

// To is how high the spell takes creature id of a fight.
func (l *LiftPlan) To(enc *combat.Encounter, caster, id uuid.UUID) int {
	return liftTo(enc, l, caster, id)
}

// Height is the height that a target stands for.
func (l *LiftPlan) Height(id uuid.UUID) (LiftHeight, bool) {
	i := slices.IndexFunc(l.Heights, func(h LiftHeight) bool { return h.ID == id })
	if i < 0 {
		return LiftHeight{}, false
	}
	return l.Heights[i], true
}

// liftFits is why a lift spell can't take hold of a creature, or "".
func liftFits(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, spell string, id uuid.UUID, name string, lock bool) (string, error) {
	facts, err := ReadCreatureFacts(ctx, database, campaign, id, pc.ID, pc.CurrentLocationID, lock)
	if err != nil {
		return "", err
	}
	if facts == nil || facts.Defense == nil || spell == srd521.TelekinesisSpell && facts.Defense.Strength == nil {
		return "Edda doesn't know the saving throw of " + name + ".", nil
	}
	if spell != srd521.TelekinesisSpell {
		return "", nil
	}
	size, err := creatureSizeNow(ctx, database, campaign, id, facts.Properties)
	if err != nil {
		return "Edda doesn't know the size of " + name + ".", nil
	}
	if srd521.TelekinesisTooBig(size) {
		return name + " is Gargantuan, too big for Telekinesis.", nil
	}
	return "", nil
}

// prepareLiftStory prepares what the player says a lift spell does to an object, or to a
// creature outside a fight, as the storyteller ruled on it.
func prepareLiftStory(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, enc *combat.Encounter, slot, now int, lock bool) (string, error) {
	story, lift := plan.Story, plan.Story.Lift
	spell := story.Spell
	if lift.Live != nil {
		if lift.Live.Lift != nil && lift.Live.Location != *pc.CurrentLocationID {
			return "What you lifted is at " + lift.Live.Place + ", out of range.", nil
		}
		if lift.Live.Lift != nil && lift.Live.Lift.On != uuid.Nil && enc != nil && enc.Status == "active" {
			return "A fight is on. Choose the option that moves the creature you lifted up or down.", nil
		}
		plan.Targets = []CohortTarget{{ID: lift.Live.Cast, Kind: "effect", Name: lift.Live.label(now)}}
	} else {
		plan.Targets = []CohortTarget{self}
	}
	// Its form asks who holds on to the object.
	looksForCreatures(ctx)
	if enc != nil && enc.Status == "active" {
		lift.options = append(lift.options, "The fight's own rules don't use what you do to an object. The storyteller takes it up in the story.")
	}
	story.Ruling = readStoryRuling(pc.Stats, pc.CurrentLocationID, spell, plan.Choice, slot)
	if story.Ruling == nil || !story.Ruling.Lift.stands(pc.CurrentLocationID, enc) {
		story.Ruling = nil
		return "Say what you do with " + spell.Label + ", and ask the storyteller whether it can be done.", nil
	}
	ruling := story.Ruling
	if !ruling.Possible {
		return "The storyteller says that can't be done: " + sentence(ruling.Why), nil
	}
	for _, id := range []uuid.UUID{ruling.Lift.On, ruling.Lift.Resists} {
		if id == uuid.Nil {
			continue
		}
		here, err := areaCreatures(ctx, database, campaign, pc, lock)
		if err != nil {
			return "", err
		}
		i := slices.IndexFunc(here, func(t CohortTarget) bool { return t.ID == id })
		if i < 0 {
			return "Somebody you named is no longer here. Say again what you do, and ask the storyteller whether it can be done.", nil
		}
		if here[i].Kind == "creature" {
			// Whoever holds on to the object can be of any size.
			kind := spell.ID
			if id != ruling.Lift.On {
				kind = ""
			}
			if why, err := liftFits(ctx, database, campaign.ID, pc, kind, id, here[i].Name, lock); why != "" || err != nil {
				return why, err
			}
		}
		if id == ruling.Lift.On {
			lift.Moves = &here[i]
		}
		if id == ruling.Lift.Resists {
			lift.Resists = &here[i]
		}
	}
	if lift.Resists != nil {
		lift.options = append(lift.options, lift.Resists.Name+" makes a "+capitalized(srd521.LiftSave(spell.ID))+" saving throw. On a success nothing moves.")
	}
	return "", nil
}

// liftRules say what a use of a lift spell does, for its preview.
func (p *StoryPlan) liftRules(extended bool) string {
	out := ""
	switch p.Lift.Does {
	case srd521.GripLift:
		out = "The creature makes a Strength saving throw. On a failure you lift it up to 30 feet into the air, where it hangs Restrained until the end of your next turn. Then it falls, unless you lift it again and it fails the save."
	case srd521.GripPush:
		out = "The creature makes a Strength saving throw. On a failure you move it up to 30 feet away from you, as far as 60 feet, and it is Restrained until the end of your next turn."
	case srd521.GripPull:
		out = "The creature makes a Strength saving throw. On a failure you move it up to 30 feet toward you, and it is Restrained until the end of your next turn."
	case srd521.GripWrest:
		out = "The creature makes a Strength saving throw. On a failure you pull the weapon out of its hands and move it up to 30 feet beyond the creature, which has to fetch it."
	case srd521.FloatCreature:
		out = "The creature makes a Constitution saving throw. On a failure it rises up to 20 feet and hangs in the air. It moves only by pushing or pulling against something fixed in its reach. When the spell ends, it floats gently to the ground."
	case srd521.FloatSelf:
		out = "You rise into the air and stay there. You move only by pushing or pulling against something fixed in your reach, and on your turns you can go up or down by up to 20 feet as part of your move. When the spell ends, you float gently to the ground."
	case srd521.FloatRise:
		return "Choose how high up you are then."
	case srd521.FloatShift:
		return "As a Magic action you take " + p.Lift.Live.Lift.Name + " up or down by up to 20 feet."
	default:
		out = p.Spell.EffectFor("", p.Spell.Level)
		if p.Lift.Later {
			out = "As a Magic action you use your " + p.Spell.Label + " again."
		}
		if p.Ruling != nil && p.Ruling.Possible {
			out += " You said: “" + p.Ruling.What + "”."
			if p.Spell.ID == srd521.LevitateSpell {
				out += " It is " + aloft(p.Ruling.Lift.Up) + " then."
			}
		}
	}
	if !p.Lift.Later {
		out += " It lasts up to " + srd521.TimeLeft(p.Spell.Span("", p.Spell.Level, extended)) + " while you concentrate."
		if p.Spell.ID == srd521.TelekinesisSpell && !srd521.LiftTells(p.Lift.Does) {
			out += " On your later turns a Magic action moves the same creature or another one."
		}
	}
	return out
}
