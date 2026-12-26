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

// useJar resolves a later use of a live Magic Jar. For a possession target is the creature
// whose body the soul goes for.
func useJar(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, target game.CohortTarget, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	live := slices.Clone(plan.Story.Live)
	i := slices.IndexFunc(live, func(m game.StoryMagic) bool { return m.Jar != nil })
	if i < 0 || plan.Choice != srd521.StoryToJar && activeEncounter(encounter) {
		return ErrActionRefresh
	}
	m, now := &live[i], r.TimeAfter
	result := srd521.CohortResult{Target: plan.Spell.Label}
	switch plan.Choice {
	case srd521.StoryPossess:
		if target.Shape == nil {
			return ErrActionRefresh
		}
		result.TargetID, result.Target = target.ID.String(), target.Name
		if !target.Shape.Willing {
			saver, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, target.ID, "charisma", target.Cover, m.DC, encounter)
			if err != nil {
				return err
			}
			// The receipt says how it went, not the target's own numbers.
			roll, err := saver.Save.Roll(dice)
			if err != nil {
				return err
			}
			if roll.Success {
				result.Outcome = "succeeds on its Charisma saving throw and resists you. You can't try to possess it again for 24 hours"
				r.Results = append(r.Results, result)
				return guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.JarResistedKey+`}',COALESCE(properties->'`+srd521.JarResistedKey+`','{}'::jsonb)||jsonb_build_object($3::text,$4::int)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, target.ID, campaign, pc.ID.String(), now)
			}
			result.Outcome = "fails its Charisma saving throw. "
		}
		if err := game.Possess(ctx, tx, campaign, pc.ID, m, target); err != nil {
			return err
		}
		result.Outcome += "Your soul is in its body, and its own soul is trapped in the container"
	case srd521.StoryReturn:
		over := *m
		if err := game.SaveStoryMagic(ctx, tx, campaign, pc.ID, slices.Delete(live, i, i+1)); err != nil {
			return err
		}
		said, err := game.EndJar(ctx, tx, campaign, pc.ID, over, now, false)
		if err != nil {
			return err
		}
		result.Outcome = "is over, and the container is destroyed. " + strings.TrimSuffix(said, ".")
		r.Results = append(r.Results, result)
		return nil
	case srd521.StoryToJar:
		said, err := game.LeaveHost(ctx, tx, campaign, pc.ID, m, now, true)
		if err != nil {
			return err
		}
		result.Outcome = "your soul is in the container again. " + said
	case srd521.StoryTakeJar, srd521.StoryLeaveJar:
		if pc.CurrentLocationID == nil {
			return ErrActionRefresh
		}
		j := *m.Jar
		j.Carried, j.At, j.Where = plan.Choice == srd521.StoryTakeJar, *pc.CurrentLocationID, plan.Story.Place
		m.Jar, result.Outcome = &j, "you leave the container in "+j.Where
		if j.Carried {
			result.Outcome = "you take the container with you"
		}
	default:
		return ErrActionRefresh
	}
	r.Results = append(r.Results, result)
	return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, live)
}

// outOfHost takes the player out of a fight whose soul left its host during this action:
// what the encounter knew about the player was about that body. jars are the castings from
// before the action.
func outOfHost(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, jars []game.JarOf, encounter *combat.Encounter) error {
	for i := range encounter.Actors {
		a := &encounter.Actors[i]
		if !a.Player || !slices.ContainsFunc(jars, func(j game.JarOf) bool { return j.Caster == a.ID && j.Hosted() }) {
			continue
		}
		var stats []byte
		var hp, maxHP int
		if err := tx.QueryRow(ctx, `SELECT stats,hp,max_hp FROM player_characters WHERE id=$1 AND campaign_id=$2`, a.ID, campaign).Scan(&stats, &hp, &maxHP); err != nil {
			return fmt.Errorf("read the character that left a host: %w", err)
		}
		if srd521.HostOf(stats) != nil {
			return nil
		}
		conditions, err := srd521.DecodeConditions(stats)
		if err != nil {
			return err
		}
		a.HP, a.MaxHP, a.Conditions = hp, maxHP, conditions
		encounter.Depart()
		return nil
	}
	return nil
}

// settleHosts decides what becomes of every soul whose host's body died, and says so. The
// container has to be near, and a Charisma saving throw has to succeed, or the caster dies.
// It also tells of a casting in before that something else than its caster's own use ended.
// fought says that encounter was going on when the action began.
func settleHosts(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, before []game.JarOf, own uuid.UUID, encounter *combat.Encounter, fought bool, dice srd521.Dice) (string, error) {
	jars, err := game.ReadJars(ctx, tx, campaign)
	if err != nil {
		return "", err
	}
	told := ""
	for _, was := range before {
		if was.Caster == own || slices.ContainsFunc(jars, func(j game.JarOf) bool { return j.Magic.Cast == was.Magic.Cast }) {
			continue
		}
		over, err := game.JarOver(ctx, tx, campaign, was)
		if err != nil {
			return "", err
		}
		told += " " + over
	}
	for _, j := range jars {
		if !j.Hosted() || j.HP > 0 {
			continue
		}
		said, err := hostDied(ctx, tx, campaign, j, dice)
		if err != nil {
			return "", err
		}
		told += " " + said
		if fought && encounter != nil {
			if err := outOfHost(ctx, tx, campaign, []game.JarOf{j}, encounter); err != nil {
				return "", err
			}
		}
	}
	return told, nil
}

// hostDied ends the stay of a caster's soul in a body that died.
func hostDied(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, j game.JarOf, dice srd521.Dice) (string, error) {
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return "", err
	}
	m, said := j.Magic, ""
	if j.Near() {
		saver, err := saverFor(ctx, tx, campaign, j.Caster, j.At, j.Caster, "charisma", "none", m.DC, nil)
		if err != nil {
			return "", err
		}
		roll, err := saver.Save.Roll(dice)
		if err != nil {
			return "", err
		}
		said = fmt.Sprintf("%s's Charisma saving throw against Magic Jar: %d against DC %d %s.", j.Name, roll.Total, m.DC, map[bool]string{true: "succeeds", false: "fails"}[roll.Success])
		if roll.Success {
			left, err := game.LeaveHost(ctx, tx, campaign, j.Caster, &m, now, false)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("%s %s's soul is in the container again. %s.", said, j.Name, left), game.SaveJar(ctx, tx, campaign, j.Caster, m, now)
		}
	} else {
		said = "The container is more than 100 feet away."
	}
	over, err := game.LoseJar(ctx, tx, campaign, j.Caster, m, now)
	if err != nil {
		return "", err
	}
	return said + " " + over, recordDeath(ctx, tx, campaign, j.Caster, now, srd521.DeathByInstantEffect)
}
