package combat

import (
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// EyebiteFlightRoute describes one explicit safest and shortest route, in
// order, with the facts at each five-foot step. It is not inferred from cover,
// sight or the distance between the two creatures.
type EyebiteFlightRoute struct {
	Safest   bool                `json:"safest"`
	Shortest bool                `json:"shortest"`
	Steps    []EyebiteFlightStep `json:"steps"`
}

type EyebiteFlightStep struct {
	DistanceFeet int    `json:"distance_feet"`
	LineOfSight  *bool  `json:"line_of_sight"`
	Cover        string `json:"cover"`
}

// clearEyebiteFlightRoutes drops the routes declared relative to the caster's
// former position. The next authoritative spatial ruling can declare new ones.
func (e *Encounter) clearEyebiteFlightRoutes() {
	if e.Space != nil && e.Space.EyebiteFlight != nil {
		s := *e.Space
		s.EyebiteFlight = nil
		e.Space = &s
	}
	for i := range e.Actors {
		a := &e.Actors[i]
		if a.Foe == nil || a.Foe.Space == nil || a.Foe.Space.EyebiteFlight == nil {
			continue
		}
		f, s := *a.Foe, *a.Foe.Space
		s.EyebiteFlight = nil
		f.Space = &s
		a.Foe = &f
	}
}

func (t TurnEffect) panickedCondition(c srd521.ConditionInstance) bool {
	instance, ok := srd521.EyebiteCondition(t.ID, t.TargetID.String(), srd521.EyebitePanicked)
	return ok && t.Spell == srd521.EyebiteSpell && t.Choice == instance.ID && c.ID == instance.ID &&
		c.Source == instance.Source && c.Condition == instance.Condition && c.Creator == t.CasterID.String()
}

// EyebitePanicked finds the live turn record for the active foe and the single
// spell instance responsible for its flight. The engine checks concentration.
func (e *Encounter) EyebitePanicked() (TurnEffect, bool) {
	if e.Status != "active" || !e.Living(e.Active().ID) {
		return TurnEffect{}, false
	}
	a := e.Active()
	for _, t := range e.TurnEffectsOn(a.ID) {
		if t.Kind == TurnEffectEyebitePanicked && t.Concentration && t.CasterID == e.player().ID && slices.ContainsFunc(a.Instances, t.panickedCondition) {
			return t, true
		}
	}
	return TurnEffect{}, false
}

func (s *Space) nextEyebiteFlightStep() (Space, bool) {
	if s == nil || s.Validate() != nil || s.Door != "" {
		return Space{}, false
	}
	route := s.EyebiteFlight
	if route == nil || !route.Safest || !route.Shortest || len(route.Steps) == 0 {
		return Space{}, false
	}
	distance := s.along()
	for _, step := range route.Steps {
		at := Space{DistanceFeet: &step.DistanceFeet, LineOfSight: step.LineOfSight, Cover: step.Cover}
		if step.DistanceFeet <= distance || step.DistanceFeet-distance != 5 || at.Validate() != nil {
			return Space{}, false
		}
		distance = step.DistanceFeet
	}
	step := route.Steps[0]
	next := *s
	next.put(step.DistanceFeet, next.Rise)
	next.LineOfSight, next.Cover = step.LineOfSight, step.Cover
	next.GroundPath, next.PackAlly, next.Near, next.Within30, next.Behind = nil, nil, nil, nil, nil
	rest := *route
	rest.Steps = route.Steps[1:]
	next.EyebiteFlight = &rest
	return next, true
}

// EyebiteFlightReady checks the route and the ordinary movement budget before
// offering a Reaction against a step that might not actually happen.
func (e *Encounter) EyebiteFlightReady() bool {
	if _, ok := e.EyebitePanicked(); !ok || e.IceTracked() || e.dragging() || e.Active().WalkBeforeFlight > 0 || e.Active().Height > 0 || e.Enclosing(e.Active().ID) != nil {
		return false
	}
	if _, ok := e.Space.nextEyebiteFlightStep(); !ok {
		return false
	}
	trial := *e
	trial.Actors = slices.Clone(e.Actors)
	return trial.Spend(trial.Active().ID, EncounterMove) == nil
}

// StepEyebiteFlight moves along the ruled route, spends ordinary movement,
// and ends the effect immediately if the exact destination qualifies.
func (e *Encounter) StepEyebiteFlight() (ended bool, err error) {
	t, ok := e.EyebitePanicked()
	if !ok || !e.EyebiteFlightReady() {
		return false, fmt.Errorf("no ruled Eyebite flight step available")
	}
	next, _ := e.Space.nextEyebiteFlightStep()
	if err := e.Spend(t.TargetID, EncounterMove); err != nil {
		return false, err
	}
	next = e.walled(t.TargetID, next)
	e.Space = &next
	// The committed destination reestablishes the player's distance to
	// this mover, but no other creature pair along that route.
	e.Space.StenchDistanceStale = false
	e.noteGhastStenchMove(t.TargetID, true)
	e.EndGrapples()
	seen, known := e.Sees(t.TargetID.String(), t.CasterID.String())
	const escapeDistance = 60 // SRD 5.2.1 PDF p. 129, Panicked's ending distance.
	return *next.DistanceFeet >= escapeDistance && known && !seen && e.EndTurnEffect(t.ID, t.TargetID), nil
}
