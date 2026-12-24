package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// stepEthereal takes the caster of Etherealness and their company to the
// Ethereal Plane, out of any fight. It says who goes along.
func stepEthereal(pc domain.PlayerCharacter, trip *game.TripPlan, encounter *combat.Encounter) ([]game.EtherealOne, string) {
	gone, names := []game.EtherealOne{{ID: pc.ID, Name: pc.Name, Party: true, Recorded: true, Caster: true}}, []string{}
	if trip != nil {
		for _, t := range trip.Who {
			gone, names = append(gone, game.EtherealOne{ID: t.ID, Name: t.Name, Party: t.Party, Recorded: t.Recorded}), append(names, t.Name)
		}
	}
	said := []string{}
	if len(names) > 0 {
		said = append(said, "With you: "+strings.Join(names, ", ")+".")
	}
	if encounter != nil && encounter.Status == "active" {
		encounter.Depart()
		said = append(said, "You are out of the fight.")
	}
	return gone, strings.Join(said, " ")
}

// comeBack ends Etherealness. Whoever comes back in an occupied space is put into
// the nearest free one and hurt by the way.
func comeBack(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, plan *game.CohortPlan, cast game.StoryMagic, live []game.StoryMagic, encounter *combat.Encounter, action uuid.UUID, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	back := plan.Story.Return
	if back == nil || back.Cast != cast.Cast {
		return ErrActionRefresh
	}
	if err := game.SaveStoryMagic(ctx, tx, campaign, actor, live); err != nil {
		return err
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: plan.Spell.Label, Outcome: "is over. You come back here: “" + back.Where + "”"})
	if back.Free {
		return nil
	}
	damage := srd521.ShuntDamage(back.Feet)
	for _, one := range cast.Ethereal {
		if !slices.Contains(back.Who, one.ID) {
			continue
		}
		result := srd521.CohortResult{TargetID: one.ID.String(), Target: one.Name, Outcome: fmt.Sprintf("the space isn't free. Put %d feet away, takes %d Force damage", back.Feet, damage)}
		if one.Recorded {
			h, err := damageAreaTarget(ctx, tx, campaign, one.ID, one.Party, []srd521.DamagePart{{Type: "force", Amount: damage}}, "etherealness-"+action.String(), encounter, dice)
			if err != nil {
				return err
			}
			result.Outcome = fmt.Sprintf("the space isn't free. Put %d feet away, takes %d Force damage%s", back.Feet, h.Taken, h.Note)
			result.HPBefore, result.HPAfter = h.HPBefore, h.HPAfter
		}
		r.Results = append(r.Results, result)
	}
	return nil
}

// stopTime casts Time Stop. In a fight the caster's turns follow the one in
// progress. Outside one the storyteller gives them.
func stopTime(label string, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	turns, err := srd521.RollTimeStop(dice)
	if err != nil {
		return err
	}
	outcome := fmt.Sprintf("time stops for everyone but you. You take %d turns in a row", turns)
	if encounter != nil && encounter.Status == "active" {
		encounter.StopTime(turns)
		outcome += " after this one. It ends early if something you do in them affects somebody else, or if you go more than 1,000 feet from here"
	} else {
		outcome += fmt.Sprintf(", about %d seconds. Say in the story what you do", turns*6)
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: label, Outcome: outcome})
	return nil
}

// blink rolls whether a blinking player goes to the Ethereal Plane as their turn
// ends.
func (r *emanationRun) blink(ctx context.Context, encounter *combat.Encounter) error {
	if !activeEncounter(encounter) || !encounter.Active().Player {
		return nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return err
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(game.StoryMagicOn(caster.Stats, caster.Location, now), func(m game.StoryMagic) bool {
		return m.Spell == srd521.BlinkSpell && !m.Ended(now)
	}) {
		return nil
	}
	d6, away, err := srd521.RollBlink(r.dice)
	if err != nil {
		return err
	}
	if !away {
		r.areaNotes = append(r.areaNotes, fmt.Sprintf("Blink: d6 %d. You stay where you are.", d6))
		return nil
	}
	encounter.Blink()
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("Blink: d6 %d. You vanish onto the Ethereal Plane until your next turn starts.", d6))
	return nil
}

// turnStarts says that the player is back from the Ethereal Plane, or that a turn
// Time Stop gives has started.
func (r *emanationRun) turnStarts(encounter *combat.Encounter) {
	if !activeEncounter(encounter) || !encounter.Active().Player {
		return
	}
	if encounter.Budget.Returned {
		r.areaNotes = append(r.areaNotes, "You are back from the Ethereal Plane, in the space you left. You can come back in another space within 10 feet instead, before you do anything else.")
	}
	if !encounter.TimeStopped() {
		return
	}
	note := "Time stands still for the others, and you take another turn."
	switch left := encounter.TimeStop.Left; left {
	case 0:
		note += " It is the last one."
	case 1:
		note += " One more follows."
	default:
		note += fmt.Sprintf(" %d more follow.", left)
	}
	r.areaNotes = append(r.areaNotes, note)
}
