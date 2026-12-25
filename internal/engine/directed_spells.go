package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// houndPost is where the player sends a Faithful Hound in a fight, by its target.
func houndPost(plan *game.CohortPlan, target uuid.UUID) (game.HoundPost, bool) {
	i := slices.IndexFunc(plan.Story.Posts, func(p game.HoundPost) bool { return p.ID == target })
	if i < 0 {
		return game.HoundPost{}, false
	}
	return plan.Story.Posts[i], true
}

// postHound puts the hound of a casting in the fight and says where, or is "".
func postHound(plan *game.CohortPlan, cast game.StoryMagic, encounter *combat.Encounter) (string, error) {
	if cast.Spell != srd521.FaithfulHoundSpell || !activeEncounter(encounter) {
		return "", nil
	}
	beside := plan.Story.HoundBeside()
	if err := encounter.PostHound(cast.Cast, beside); err != nil {
		return "", ErrActionRefresh
	}
	if encounterActor(encounter, beside).Player {
		return " It stands beside you.", nil
	}
	return " It stands beside " + actorName(encounter, beside) + ".", nil
}

// directs says what the player has the hound or the image do.
func directs(plan *game.CohortPlan, target game.CohortTarget, encounter *combat.Encounter) string {
	if plan.Choice == srd521.StoryImage {
		return "moves up to 60 feet, and gestures, speaks and behaves as you like"
	}
	if post, ok := houndPost(plan, target.ID); ok {
		return "goes to stand beside " + post.Name
	}
	return "goes where you send it, up to 30 feet"
}

// directedTurn has the player's hounds bite as the player's turn starts, and says that
// the wave of Control Water comes again. Time Stop holds both back.
func (r *emanationRun) directedTurn(ctx context.Context, encounter *combat.Encounter) error {
	if !activeEncounter(encounter) || !encounter.Active().Player || encounter.TimeStopped() {
		return nil
	}
	for _, bite := range encounter.HoundBites() {
		w, err := r.spellSpring(ctx, encounter, func(m game.StoryMagic) bool { return m.Cast == bite.Cast })
		if err != nil {
			return err
		}
		if w == nil {
			continue
		}
		name := actorName(encounter, bite.Foe)
		facts, err := game.FightFacts(ctx, r.tx, r.campaignID, bite.Foe, w.caster, &w.location, true, encounter)
		if err != nil {
			return err
		}
		if facts == nil {
			r.areaNotes = append(r.areaNotes, fmt.Sprintf("Your hound can't bite %s before the storyteller says how well it saves with Dexterity.", name))
			continue
		}
		results, err := w.on([]wardCreature{{ID: bite.Foe, Name: name}})
		if err != nil {
			return err
		}
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("Your hound bites %s, which %s.", name, results[0].Outcome))
		if !activeEncounter(encounter) {
			return nil
		}
	}
	wave, err := r.spellSpring(ctx, encounter, func(m game.StoryMagic) bool {
		return m.Spell == srd521.ControlWaterSpell && m.Choice == srd521.WaterWave
	})
	if err == nil && wave != nil {
		r.areaNotes = append(r.areaNotes, "The wave of Control Water comes again.")
	}
	return err
}
