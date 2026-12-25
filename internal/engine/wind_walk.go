package engine

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// takeToWind makes the caster of Wind Walk and their company clouds. A creature that an
// earlier Wind Walk holds leaves that one: live, the caster's other lasting spells, comes
// back without it. The text says who goes along.
func takeToWind(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, trip *game.TripPlan, live []game.StoryMagic, cast *game.StoryMagic) ([]game.StoryMagic, string, error) {
	cast.Wind = []game.EtherealOne{{ID: pc.ID, Name: pc.Name, Party: true, Recorded: true, Caster: true}}
	names := []string{}
	if trip != nil {
		for _, t := range trip.Who {
			cast.Wind, names = append(cast.Wind, game.EtherealOne{ID: t.ID, Name: t.Name, Party: t.Party, Recorded: t.Recorded}), append(names, t.Name)
		}
	}
	live = slices.Clone(live)
	for _, one := range cast.Wind {
		old, err := game.ReadWindWalk(ctx, tx, campaign, one.ID, cast.At)
		if err != nil {
			return nil, "", err
		}
		if old != nil && old.Caster != pc.ID.String() {
			caster, err := uuid.Parse(old.Caster)
			if err != nil {
				return nil, "", err
			}
			if err := game.LeaveWindWalk(ctx, tx, campaign, caster, old.Cast, one.ID, cast.At); err != nil {
				return nil, "", err
			}
		}
		for i := range live {
			live[i].Wind = slices.DeleteFunc(slices.Clone(live[i].Wind), func(o game.EtherealOne) bool { return o.ID == one.ID })
		}
		if err := game.SaveWindWalk(ctx, tx, campaign, one.ID, srd521.WindWalk{Cast: cast.Cast.String(), Caster: pc.ID.String(), Slot: cast.Slot, At: cast.At, Until: cast.Until, Cloud: true}); err != nil {
			return nil, "", err
		}
		if one.Party {
			if err := enterMist(ctx, tx, campaign, one.ID, nil); err != nil {
				return nil, "", err
			}
		}
	}
	if len(names) == 0 {
		return live, "", nil
	}
	return live, "With you: " + strings.Join(names, ", ") + ". ", nil
}

// turnWindWalk begins a walker's change of form. In a fight the change takes the next ten
// rounds, and settleWindWalk completes it. Outside one the minute passes at once, for the
// companions that change with the actor as well. A cloud that takes its own shape again is
// Stunned meanwhile, which ends its Concentration.
func turnWindWalk(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, dice srd521.Dice) (*srd521.OwnShapeReceipt, error) {
	plan, now := prepared.WindWalk, prepared.Clock
	if plan == nil || len(plan.Who) == 0 || plan.Who[0].ID != pc.ID {
		return nil, ErrActionRefresh
	}
	fight := activeEncounter(prepared.Encounter)
	names := []string{}
	for _, w := range plan.Who {
		names = append(names, w.Name)
		walk := w.Walk.Turn(now)
		if err := game.SaveWindWalk(ctx, tx, campaign, w.ID, walk); err != nil {
			return nil, err
		}
		switch {
		case !w.Party:
		case !plan.Cloud:
			if _, err := ApplyConditionInstance(ctx, tx, campaign, w.ID, prepared.Encounter, walk.Stun(), dice); err != nil {
				return nil, err
			}
		case !fight:
			if err := enterMist(ctx, tx, campaign, w.ID, nil); err != nil {
				return nil, err
			}
		}
	}
	r := &srd521.OwnShapeReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.WindWalkTurn, SourceIDs: prepared.Preview.SourceIDs}
	who, verb := strings.Join(names, ", "), "takes its"
	if len(names) > 1 {
		verb = "take their"
	}
	if fight {
		r.Reason = who + " begins to take its own shape again with a Magic action, and is Stunned until that is done, in 1 minute."
		if plan.Cloud {
			r.Reason = who + " begins to become a wisp of cloud with a Magic action. That is done in 1 minute."
		}
		return r, nil
	}
	if err := saveSpellClock(ctx, tx, campaign, now+srd521.WindWalkTurnSeconds); err != nil {
		return nil, err
	}
	if err := db.ExpireCastingEffects(ctx, tx, campaign); err != nil {
		return nil, err
	}
	r.Reason = fmt.Sprintf("%s %s own shape again. That takes 1 minute.", who, verb)
	if plan.Cloud {
		r.Reason = who + " becomes a wisp of cloud. That takes 1 minute."
		if len(names) > 1 {
			r.Reason = who + " become wisps of cloud. That takes 1 minute."
		}
	}
	return r, nil
}

// finishWindWalk lets the rest of the minute pass after a fight in which a character began
// to take its own shape again, because it is Stunned until that is done.
func finishWindWalk(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID) error {
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	walk, err := game.ReadWindWalk(ctx, tx, campaign, actor, now)
	if err != nil || !walk.Reverting(now) {
		return err
	}
	return saveSpellClock(ctx, tx, campaign, walk.Turning)
}

// settleWindWalk brings the acting character into step with its Wind Walk at the end of an
// action: a change of form that the clock completed, and a spell that ran out. before is
// the campaign second at which the action began.
func settleWindWalk(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, before int, encounter *combat.Encounter) (string, error) {
	was := srd521.WindWalkOn(pc.Stats, before)
	if was == nil {
		return "", nil
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return "", err
	}
	is, err := game.ReadWindWalk(ctx, tx, campaign, pc.ID, now)
	if err != nil {
		return "", err
	}
	if a := encounterActor(encounter, pc.ID); a != nil && !is.Reverting(now) {
		a.Conditions, _ = a.Conditions.Without(func(i srd521.ConditionInstance) bool { return srd521.IsWindWalkInstance(i.ID) })
	}
	switch {
	case is == nil && was.Until > now:
		// Whatever ended it says so.
		return "", nil
	case is == nil && was.IsCloud(before) && game.HasFlyLanding(pc.Stats):
		return " Wind Walk ends. You sink toward the ground, 60 feet a round for up to 1 minute.", nil
	case is == nil && was.IsCloud(before):
		return " Wind Walk ends, and you have your own shape again.", nil
	case is == nil:
		return " Wind Walk ends.", nil
	case was.Reverting(before) && !is.IsCloud(now):
		return " You have your own shape again.", nil
	case was.Changing(before) && !was.IsCloud(before) && is.IsCloud(now):
		return " You are a wisp of cloud again.", enterMist(ctx, tx, campaign, pc.ID, encounter)
	}
	return "", nil
}
