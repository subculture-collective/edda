package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Shape is the Beast that a live Polymorph made of an actor (srd521/polymorph.go), or
// that a Druid is through Wild Shape.
// A creature's facts are then the Beast's, and Own is what comes back with its own
// shape. The player's come from its sheet, so nothing of its own is kept here.
type Shape struct {
	Cast string    `json:"cast"`
	Form string    `json:"form"`
	Own  *OwnFacts `json:"own,omitempty"`
	// Object says that True Polymorph made an object of the creature. It takes no part in
	// the fight (Away) and has no Form.
	Object bool `json:"object,omitempty"`
	// Wild says that it is a Druid's own Wild Shape form, which keeps its class features.
	Wild bool `json:"wild,omitempty"`
}

// IsObject reports a creature that is an object for now.
func (s *Shape) IsObject() bool { return s != nil && s.Object }

// OwnFacts are a creature's facts in its own shape.
type OwnFacts struct {
	Bandit *srd521.BanditProfile `json:"bandit,omitempty"`
	Beast  *srd521.BeastProfile  `json:"beast,omitempty"`
	Foe    *srd521.FoeStatBlock  `json:"foe,omitempty"`
	Tactic string                `json:"tactic,omitempty"`
	Speed  int                   `json:"speed,omitempty"`
	Size   string                `json:"size,omitempty"`
}

// ShapeFacts are what a creature is in a Beast's shape.
type ShapeFacts struct {
	Cast  string
	Foe   *srd521.FoeStatBlock
	Speed int
	Size  string
	// Initiative is the bonus it rolls with when it joins a fight.
	Initiative int
	// Object says that it is an object, with no stat block.
	Object bool
}

// ShapeOf is the Beast that a Polymorph made of creature id, or nil.
func (e *Encounter) ShapeOf(id uuid.UUID) *Shape {
	if a := e.actor(id); a != nil {
		return a.Shape
	}
	return nil
}

// BodyOf is the stat block that says what creature id does in a fight, or nil for one with
// rules of its own (srd521.FoeStatBlock.Body) and for a character in its own shape.
func (e *Encounter) BodyOf(id uuid.UUID) *srd521.CreatureForm {
	a := e.actor(id)
	if a == nil {
		return nil
	}
	if !a.Player {
		facts, _ := e.FactsOf(id)
		return facts.Foe.Body()
	}
	if a.Shape == nil {
		return nil
	}
	f, err := srd521.ShapeFormRecord(a.Shape.Form)
	if err != nil {
		return nil
	}
	return &f
}

// OwnBlocks are the stat block facts creature id has in its own shape.
func (e *Encounter) OwnBlocks(id uuid.UUID) (FoeFacts, bool) {
	facts, ok := e.FactsOf(id)
	if s := e.ShapeOf(id); ok && s != nil && s.Own != nil {
		facts.Bandit, facts.Beast, facts.Foe, facts.Tactic = s.Own.Bandit, s.Own.Beast, s.Own.Foe, s.Own.Tactic
	}
	return facts, ok
}

// TakeShape turns creature id into a Beast, another creature or an object. Any other
// shape ends first.
func (e *Encounter) TakeShape(id uuid.UUID, b ShapeFacts) {
	e.LoseShape(id)
	a := e.actor(id)
	facts, ok := e.FactsOf(id)
	if ok && b.Object {
		a.Shape = &Shape{Cast: b.Cast, Object: true}
		e.EndGrapples()
		return
	}
	if !ok || b.Foe == nil {
		return
	}
	a.Shape = &Shape{Cast: b.Cast, Form: b.Foe.Slug, Own: &OwnFacts{Bandit: facts.Bandit, Beast: facts.Beast, Foe: facts.Foe, Tactic: facts.Tactic, Speed: a.Speed, Size: a.Size}}
	e.setBlocks(a, OwnFacts{Foe: b.Foe, Speed: b.Speed, Size: b.Size})
}

// LoseShape gives creature id its own shape back.
func (e *Encounter) LoseShape(id uuid.UUID) {
	a := e.actor(id)
	if a != nil && a.Shape.IsObject() {
		a.Shape = nil
	}
	if a == nil || a.Shape == nil || a.Shape.Own == nil {
		return
	}
	own := *a.Shape.Own
	a.Shape = nil
	e.setBlocks(a, own)
}

func (e *Encounter) setBlocks(a *EncounterActor, f OwnFacts) {
	if a.Foe != nil {
		facts := *a.Foe
		facts.Bandit, facts.Beast, facts.Foe, facts.Tactic = f.Bandit, f.Beast, f.Foe, f.Tactic
		a.Foe = &facts
	} else {
		e.Bandit, e.Beast, e.Foe, e.NPCTactic = f.Bandit, f.Beast, f.Foe, f.Tactic
	}
	a.Size = f.Size
	e.changeSpeed(a.ID, func(a *EncounterActor) { a.Speed, a.WalkBeforeFlight = f.Speed, 0 })
	if e.Active().ID == a.ID {
		e.Budget.FoeAttack, e.Budget.Follow = "", ""
		// What is left of an action belonged to the body that took it.
		e.Budget.Reshaped = !e.Budget.Action
	}
}

// StartShape is TakeShape for a creature that joins a fight as a Beast. Its
// Initiative bonus is the Beast's.
func (f *FoeStart) StartShape(b ShapeFacts) {
	own := OwnFacts{Bandit: f.Facts.Bandit, Beast: f.Facts.Beast, Foe: f.Facts.Foe, Tactic: f.Facts.Tactic, Speed: f.Actor.Speed, Size: f.Actor.Size}
	f.Actor.Shape = &Shape{Cast: b.Cast, Form: b.Foe.Slug, Own: &own}
	f.Facts.Bandit, f.Facts.Beast, f.Facts.Foe, f.Facts.Tactic = nil, nil, b.Foe, ""
	f.Actor.Speed, f.Actor.Size, f.Actor.Initiative = b.Speed, b.Size, b.Initiative
}

// Refit gives the player what its sheet says now that it became a Beast, or that this
// ended (no Shape). A Rage ends with the features that sustain it, and what was left of
// an Attack action with the hands that took it.
func (e *Encounter) Refit(sheet EncounterActor) {
	a := e.actor(sheet.ID)
	if a == nil || !a.Player {
		return
	}
	a.Shape = sheet.Shape
	a.AttacksPerAction, a.Elusive, a.Courage, a.Devotion, a.Aura = sheet.AttacksPerAction, sheet.Elusive, sheet.Courage, sheet.Devotion, sheet.Aura
	a.PoisonImmune, a.Grappler, a.LargeForm, a.Size = sheet.PoisonImmune, sheet.Grappler, sheet.LargeForm, sheet.Size
	e.changeSpeed(a.ID, func(a *EncounterActor) { a.Speed, a.WalkBeforeFlight = sheet.Speed, sheet.WalkBeforeFlight })
	if a.Shape != nil && !a.Shape.Wild {
		e.EndRage("you became another creature")
	}
	if e.Active().ID == a.ID {
		e.Budget.Attacks, e.Budget.WeaponSwap, e.Budget.Run = 0, false, 0
	}
}

// Slips ends what creature id holds in its grip and a ride that it is part of: its body
// is another one now.
func (e *Encounter) Slips(id uuid.UUID) {
	for i := range e.Actors {
		e.loosens(&e.Actors[i], func(c srd521.ConditionInstance) bool {
			return c.Condition == srd521.ConditionGrappled && c.Creator == id.String()
		})
	}
	if e.Mount != nil && (e.Mount.Rider == id || e.Mount.Horse == id) {
		e.Mount = nil
	}
}

// Grip has a Beast's attack take hold of creature target, and restrain it for as long
// when the attack says so (srd521.HeldSuffix).
func (e *Encounter) Grip(target uuid.UUID, grip srd521.ConditionInstance, restrains bool) error {
	t := e.actor(target)
	if t == nil || grip.Condition != srd521.ConditionGrappled {
		return fmt.Errorf("only a creature in this encounter can be held")
	}
	after, err := t.WithInstance(grip)
	if err == nil && restrains {
		after, err = after.WithInstance(srd521.ConditionInstance{ID: grip.ID + srd521.HeldSuffix, Condition: srd521.ConditionRestrained, Source: grip.Source})
	}
	if err != nil {
		return err
	}
	t.Conditions = after
	if target == e.Active().ID {
		e.Budget.Movement = 0
	}
	return nil
}

// Grips reports that attacker has a hold on target.
func (e *Encounter) Grips(attacker, target uuid.UUID) bool {
	t := e.actor(target)
	return t != nil && t.HasFrom(srd521.ConditionGrappled, attacker.String())
}

// ran records a step of feet straight toward the other actor, for a charge: a Beast's
// attack that needs a straight run right before it. A step that isn't one starts the
// run anew, and so does another target.
func (e *Encounter) ran(kind string, feet int) {
	switch {
	case kind == EncounterApproach && feet > 0:
		if at := e.other().ID; e.Budget.RunAt != at {
			e.Budget.Run, e.Budget.RunAt = 0, at
		}
		e.Budget.Run += feet
	case slices.Contains([]string{EncounterMove, EncounterJump, EncounterApproach, EncounterRetreat, EncounterStand, EncounterDropProne}, kind):
		e.Budget.Run, e.Budget.RunAt = 0, uuid.Nil
	}
}

// RunAgainst is how many feet the active actor moved straight toward creature id right
// before this attack.
func (e *Encounter) RunAgainst(id uuid.UUID) int {
	if e.Budget.RunAt != id {
		return 0
	}
	return e.Budget.Run
}

// WithFollow adds the attack that a charge gave the active actor to its attacks. A
// charge is one straight run, so there is never a second one.
func (e *Encounter) WithFollow(attacks []string) []string {
	if e.Budget.Follow == "" {
		return attacks
	}
	return append(slices.Clone(attacks), e.Budget.Follow)
}

// EndRun ends the run once an attack roll used it.
func (e *Encounter) EndRun() { e.Budget.Run, e.Budget.RunAt = 0, uuid.Nil }

// Beset reports a creature within 5 feet of target that fights on the attacker's side
// and isn't Incapacitated: Pack Tactics.
func (e *Encounter) Beset(attacker, target uuid.UUID) bool {
	if a := e.actor(attacker); a != nil && !a.Player {
		if !a.Ally {
			return e.PackAllyOf(attacker, target)
		}
		if p, feet := e.player(), e.DistanceTo(target); p.HP > 0 && !p.IsIncapacitated() && !e.Away(p.ID) && !e.Parted(p.ID, target) && feet >= 0 && feet <= 5 {
			return true
		}
	}
	return slices.ContainsFunc(e.Actors, func(a EncounterActor) bool {
		return a.Ally && a.ID != attacker && a.HP > 0 && !a.IsIncapacitated() && !e.Away(a.ID) && e.within5(a.ID, target)
	})
}

// meleeReach is how far a foe's Opportunity Attack reaches: 5 feet, or its stat block's
// first melee attack.
func (e *Encounter) meleeReach() int {
	if e.Foe != nil {
		if _, a, err := e.Foe.FoeAttack(MeleeAttack(e.Foe)); err == nil {
			return a.Attack.Reach
		}
	}
	return opportunityReach
}

// agile reports a Beast's shape whose movement provokes no Opportunity Attack.
func (a *EncounterActor) agile() bool {
	if a.Shape == nil {
		return false
	}
	f, err := srd521.ShapeFormRecord(a.Shape.Form)
	return err == nil && f.Elusive(a.WalkBeforeFlight > 0)
}
