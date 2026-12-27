package engine

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// catches has the spell take hold of a creature or a character outside a fight, until
// the campaign second until at the latest. It returns false for one that is immune to
// the condition.
func (g *grip) catches(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, one game.HeldOne, until int, dice srd521.Dice) (bool, error) {
	if instance, gives := srd521.HeldInstance(g.Spell, g.Choice, g.Cast.String(), g.caster.String()); gives {
		if one.Character {
			instance.Until = until
			applied, err := ApplyConditionInstance(ctx, tx, campaign, one.ID, nil, instance, dice)
			if err != nil || !applied.Applied {
				return false, err
			}
		} else if immune, err := game.ConditionImmune(ctx, tx, campaign, one.ID, instance.Condition); err != nil || immune {
			return false, err
		}
	}
	g.Held = append(g.Held, one)
	return true, nil
}

// leaves records outside a fight what a spell without a duration leaves on a creature
// that it hit (srd521.AfterEffectOf). It returns what became of it.
func leaves(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, spell string, t game.CohortTarget, r *srd521.CohortCastReceipt, cast uuid.UUID, dc int, dice srd521.Dice) (string, error) {
	a, ok := srd521.AfterEffectOf(spell)
	if !ok {
		return "", ErrActionRefresh
	}
	g := &grip{caster: pc.ID, StoryMagic: game.StoryMagic{Cast: cast, Spell: spell, Slot: r.SlotLevel, At: r.TimeAfter, DC: dc, Until: r.TimeAfter + a.Seconds}}
	one := game.HeldOne{ID: t.ID, Name: t.Name, Character: t.Kind != "creature"}
	if t.Defense != nil {
		one.Save = repeatModifier(t.Defense, a.Ability)
	}
	if a.Ability != "" {
		var err error
		if one.Until, err = g.repeats(ctx, tx, campaign, pc.CurrentLocationID, one, a.Ability, a.Seconds, dice); err != nil {
			return "", err
		}
	}
	if took, err := g.catches(ctx, tx, campaign, one, g.Until, dice); err != nil {
		return "", err
	} else if !took {
		return fmt.Sprintf("it is immune to the %s condition", abilityLabel(a.Condition)), nil
	}
	return a.Words, g.keep(ctx, tx, campaign)
}

// hails records outside a fight the ground that an Ice Storm covers with hailstones.
func hails(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, cast uuid.UUID, r *srd521.CohortCastReceipt) error {
	h, location, place, err := game.ReadCasterMagic(ctx, tx, campaign, pc.ID)
	if err != nil {
		return err
	}
	h.Magic = slices.DeleteFunc(h.Magic, func(m game.StoryMagic) bool { return m.Spell == srd521.IceStormSpell })
	h.Magic = append(h.Magic, game.StoryMagic{Cast: cast, Spell: srd521.IceStormSpell, Slot: r.SlotLevel, Location: location, Place: place, At: r.TimeAfter, Until: r.TimeAfter + srd521.SaveSeconds})
	return game.SaveHeldMagic(ctx, tx, campaign, h)
}

// materializeHail brings the hailstones of an Ice Storm into the encounter that has just
// started. They melt as the first turn of its caster ends.
func materializeHail(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter) error {
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil {
		return err
	}
	for _, actor := range encounter.Actors {
		if !actor.Player {
			continue
		}
		h, location, _, err := game.ReadCasterMagic(ctx, tx, campaign, actor.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			// A character who is nowhere has no spell on any ground.
			continue
		}
		if err != nil {
			return err
		}
		i := slices.IndexFunc(h.Magic, func(m game.StoryMagic) bool { return m.Spell == srd521.IceStormSpell })
		if i < 0 {
			continue
		}
		if m := h.Magic[i]; m.Location == location && m.Live(nil, now) {
			encounter.Hail = &combat.SpellHail{CasterID: actor.ID}
		}
		h.Magic = slices.Delete(h.Magic, i, i+1)
		if err := game.SaveHeldMagic(ctx, tx, campaign, h); err != nil {
			return err
		}
	}
	return nil
}

// bringAfterEffect puts what a spell left on a creature into the encounter that has just
// started. It reports false for Sunburst, whose saves the encounter keeps as an
// affliction. An effect that ends as somebody's turn starts is over when that turn is
// the first one.
func bringAfterEffect(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, m game.StoryMagic, caster, on uuid.UUID, dice srd521.Dice) (bool, error) {
	first := encounter.Active().ID
	switch m.Spell {
	case srd521.RayOfFrostSpell:
		if first != caster {
			encounter.Slow(on, caster, srd521.RayOfFrostSlowFeet)
		}
	case srd521.ShockingGraspSpell:
		if first != on {
			encounter.DenyOpportunity(on)
		}
	case srd521.ChillTouchSpell:
		encounter.BlockHealing(on, caster, false)
	case srd521.RayOfSicknessSpell:
		instance, _ := srd521.HeldInstance(m.Spell, "", m.Cast.String(), "")
		applied, err := ApplyConditionInstance(ctx, tx, campaign, on, encounter, instance, dice)
		if err != nil {
			return false, err
		}
		if applied.Applied {
			encounter.AddTimed(combat.TimedCondition{HolderID: on, InstanceID: instance.ID, Source: instance.Source, EndsOn: caster})
		}
	default:
		return false, nil
	}
	return true, nil
}

// stillHurt is what healing does to a creature that can't regain Hit Points.
const stillHurt = "can't regain Hit Points until the end of the caster's next turn"

// unhealed reports an outcome that healing had no effect on.
func unhealed(outcome string) bool {
	return outcome == onlyRepaired || outcome == stillHurt || outcome == srd521.RottingFistUnhealed
}

// cannotHeal says why a creature or character can't regain Hit Points now, or "": the
// curse of a Rotting Fist, what the encounter keeps on it, or outside a fight a Chill
// Touch.
func cannotHeal(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, encounter *combat.Encounter) (string, error) {
	var cursed bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE id=$1 AND campaign_id=$2 AND stats @> $3::jsonb)
		OR EXISTS(SELECT 1 FROM npcs WHERE id=$1 AND campaign_id=$2 AND properties @> $3::jsonb)`, id, campaign, srd521.RottingFistHolders).Scan(&cursed); err != nil {
		return "", err
	}
	if cursed {
		return srd521.RottingFistUnhealed, nil
	}
	if activeEncounter(encounter) {
		if encounter.HealingBlocked(id) {
			return stillHurt, nil
		}
		return "", nil
	}
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil {
		return "", err
	}
	casters, err := game.ReadHeldMagic(ctx, tx, campaign)
	if slices.ContainsFunc(casters, func(h game.HeldMagic) bool {
		return slices.ContainsFunc(h.Magic, func(m game.StoryMagic) bool {
			return m.Spell == srd521.ChillTouchSpell && m.Live(h.Concentration, now) && slices.ContainsFunc(m.Held, func(one game.HeldOne) bool { return one.ID == id })
		})
	}) {
		return stillHurt, err
	}
	return "", err
}
