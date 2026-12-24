package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmStory casts a prepared story spell, or uses a live one. It pays the
// consumed material, keeps what lasts and says what happens. The storyteller
// plays the rest.
func confirmStory(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, first game.CohortTarget, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	story := plan.Story
	if story == nil || pc.CurrentLocationID == nil || story.Spell.StoryAsks(plan.Choice) && (story.Ruling == nil || !story.Ruling.Possible) {
		return ErrActionRefresh
	}
	if srd521.StoryUse(plan.Choice) {
		return useStory(ctx, tx, campaign, pc, plan, first, r, dice)
	}
	spell, live := story.Spell, story.Live
	if plan.Material != nil && plan.Spell.ComponentNeed().Consumed {
		if err := consumeMaterial(ctx, tx, campaign, pc.ID, plan.Material); err != nil {
			return err
		}
	}
	slot := max(spell.Level, request.Intent.SlotLevel)
	cast := game.StoryMagic{Cast: request.ActionID, Spell: spell.ID, Slot: slot, Location: *pc.CurrentLocationID, Place: story.Place, At: r.TimeAfter}
	if spell.ChoiceRequired() {
		cast.Choice = plan.Choice
	}
	if story.Ruling != nil {
		cast.What, cast.Tells = story.Ruling.What, story.Ruling.Tells
	}
	if spell.Room {
		if n := story.Ruling.Room; n > 0 {
			cast.Room = n
			cast.What += fmt.Sprintf(" (to room %d, made with “%s”)", n, story.Rooms[n-1])
		} else {
			cast.Room = len(story.Rooms) + 1
			if err := saveSpellEnvelope(ctx, tx, campaign, pc.ID, game.StoryRoomsKey, append(slices.Clone(story.Rooms), cast.What)); err != nil {
				return err
			}
		}
	}
	extended := plan.Metamagic != nil && plan.Metamagic.Plan.ExtendsSpell(spell.ID)
	span := spell.Span(cast.Choice, extended)
	if span > 0 {
		cast.Until = r.TimeAfter + span
	}
	switch spell.ID {
	case srd521.ControlWeatherSpell, srd521.MoveEarthSpell:
		delay, err := storyDelay(spell.ID, dice)
		if err != nil {
			return err
		}
		cast.Ready = r.TimeAfter + delay
	case srd521.SecretChestSpell:
		ends, err := srd521.SecretChestEnds(dice)
		if err != nil {
			return err
		}
		cast.Hidden, cast.Until = true, r.TimeAfter+ends
		if plan.Material != nil {
			cast.Chest = plan.Material.ID
		}
	}
	outcome := storySaid(cast) + spell.EffectFor(cast.Choice, slot)
	switch {
	case cast.Ready > 0:
		outcome += fmt.Sprintf(" The change is complete in %s.", srd521.TimeLeft(cast.Ready-r.TimeAfter))
	case spell.ID == srd521.AwakenSpell || spell.ID == srd521.SecretChestSpell:
	case span > 0 && spell.Concentration == 0:
		outcome += " It lasts " + srd521.TimeLeft(span) + "."
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: spell.Label, Outcome: outcome})
	if !spell.Lasts() {
		return nil
	}
	if spell.Once {
		live = slices.DeleteFunc(slices.Clone(live), func(m game.StoryMagic) bool { return m.Spell == spell.ID })
	}
	return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, append(slices.Clone(live), cast))
}

// storySaid is what the player said and the storyteller answered, as the start
// of a result.
func storySaid(m game.StoryMagic) string {
	out := ""
	if m.What != "" {
		out = "“" + m.What + "”. "
	}
	if m.Tells != "" {
		out += m.Contract().Tells + ": “" + m.Tells + "”. "
	}
	return out
}

// storyDelay is how long a change of the weather or the ground takes.
func storyDelay(spell string, dice srd521.Dice) (int, error) {
	if spell == srd521.MoveEarthSpell {
		return srd521.MoveEarthDelay, nil
	}
	return srd521.WeatherDelay(dice)
}

// useStory ends, commands or changes the live story spell the target names.
func useStory(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, target game.CohortTarget, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	live := slices.Clone(plan.Story.Live)
	i := slices.IndexFunc(live, func(m game.StoryMagic) bool { return m.Cast == target.ID && m.Spell == plan.Spell.ID })
	if i < 0 {
		return ErrActionRefresh
	}
	m, outcome := &live[i], ""
	about := ""
	if m.What != "" {
		about = ": “" + m.What + "”"
	}
	switch plan.Choice {
	case srd521.StoryEnd:
		outcome = "is over" + about
		live = slices.Delete(live, i, i+1)
	case srd521.StoryCommand:
		outcome = "takes your command. It moves up to 15 feet and interacts with an object"
	case srd521.StoryWeather, srd521.StoryArea:
		delay, err := storyDelay(m.Spell, dice)
		if err != nil {
			return err
		}
		m.What, m.Tells, m.Ready = plan.Story.Ruling.What, plan.Story.Ruling.Tells, r.TimeAfter+delay
		m.Location, m.Place = *pc.CurrentLocationID, plan.Story.Place
		outcome = storySaid(*m) + "The change is complete in " + srd521.TimeLeft(delay)
	case srd521.StoryRecall, srd521.StoryHide:
		var err error
		if outcome, live, err = moveChest(ctx, tx, campaign, pc.ID, live, i, plan.Choice == srd521.StoryRecall, r.TimeAfter); err != nil {
			return err
		}
	default:
		return ErrActionRefresh
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: plan.Spell.Label, Outcome: strings.TrimSuffix(outcome, ".")})
	return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, live)
}

// moveChest calls a Secret Chest back or sends it away. A spell that ended
// unseen shows only now: a chest that was away then is lost.
func moveChest(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, live []game.StoryMagic, i int, recall bool, now int) (string, []game.StoryMagic, error) {
	m := &live[i]
	if m.Ended(now) {
		lost := *m
		if err := game.LoseChest(ctx, tx, campaign, actor, lost); err != nil {
			return "", nil, err
		}
		return "the spell has ended, and the chest stays on the Ethereal Plane with what is in it: “" + lost.What + "”", slices.Delete(live, i, i+1), nil
	}
	m.Hidden = !recall
	if recall {
		return "the chest appears within 5 feet of you, with what is in it: “" + m.What + "”", live, nil
	}
	return "the chest goes back to the Ethereal Plane with what is in it: “" + m.What + "”", live, nil
}
