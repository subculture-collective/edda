package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// eyebiteFlight plays a Panicked foe's movement on its own turn. A Reaction
// interrupts before movement and resumes with the Dash already spent.
func (r *emanationRun) eyebiteFlight(ctx context.Context, e *combat.Encounter, resume bool) (bool, error) {
	t, ok := e.EyebitePanicked()
	if !ok {
		return resume, nil
	}
	caster, err := r.readAreaCaster(ctx, e)
	if err != nil {
		return false, err
	}
	now, err := r.now(ctx, e)
	if err != nil {
		return false, err
	}
	c := caster.Build.Casting
	if c == nil || c.SpellCohort == nil || !c.SpellCohort.Eyebite.Live(c.Concentration, now) || t.ID != c.Concentration.ID {
		e.EndTurnEffect(t.ID, t.TargetID)
		return resume, nil
	}
	if !resume {
		if err := e.Spend(t.TargetID, combat.EncounterDash); err != nil {
			return true, nil
		}
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s takes the Dash action under Eyebite.", e.Active().Name))
		if e.Reaction != nil && e.EyebiteFlightReady() {
			e.Budget.Commanded = combat.TurnEffectEyebitePanicked
			if offered, err := offerOpportunity(ctx, r.tx, r.campaignID, e, r, true); err != nil || offered {
				return true, err
			}
		}
	}
	r.noteSpeed(e)
	for activeEncounter(e) && e.EyebiteFlightReady() {
		name := e.Active().Name
		ended, err := e.StepEyebiteFlight()
		if err != nil {
			return false, ErrActionRefresh
		}
		if err := r.stepped(ctx, e, srd521.TriggerCreatureEnters); err != nil {
			return false, err
		}
		if ended {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("Eyebite's panic ends on %s as it moves out of sight.", name))
			break
		}
	}
	return true, nil
}
