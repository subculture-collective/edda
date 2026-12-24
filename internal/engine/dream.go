package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// confirmDream casts Dream. The messenger falls into the trance, unless a
// nightmare finds the creature asleep: that says what it has to say, and is over.
func confirmDream(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, encounter *combat.Encounter, action uuid.UUID, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	story := plan.Story
	if story.Dream == nil || story.Said == "" || pc.CurrentLocationID == nil {
		return ErrActionRefresh
	}
	spell := story.Spell
	extended := plan.Metamagic != nil && plan.Metamagic.Plan.ExtendsSpell(spell.ID)
	choice := plan.Choice
	if srd521.FreeCast(choice) {
		choice = ""
	}
	cast := game.StoryMagic{Cast: action, Spell: spell.ID, Choice: choice, Slot: max(spell.Level, r.SlotLevel), Location: *pc.CurrentLocationID, Place: story.Place, At: r.TimeAfter,
		Until: r.TimeAfter + spell.Span(choice, spell.Level, extended), What: story.Said, DC: dc, Dream: story.Dream}
	over, err := enterDream(ctx, tx, campaign, pc.ID, cast, r, dice)
	if err != nil || over {
		return err
	}
	instance := srd521.ConditionInstance{ID: game.TranceID(cast.Cast), Condition: srd521.ConditionIncapacitated, Source: srd521.DreamSource, Until: cast.Until}
	if _, err := ApplyConditionInstance(ctx, tx, campaign, cast.Dream.Messenger, encounter, instance, dice); err != nil {
		return err
	}
	return game.SaveStoryMagic(ctx, tx, campaign, pc.ID, append(slices.Clone(story.Live), cast))
}

// enterDream says what the messenger of m finds, and has a nightmare do its
// work. It reports a spell that is over.
func enterDream(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, m game.StoryMagic, r *srd521.CohortCastReceipt, dice srd521.Dice) (bool, error) {
	d, now := m.Dream, r.TimeAfter
	result := srd521.CohortResult{TargetID: d.Dreamer.String(), Target: d.Name}
	over := false
	switch {
	case !d.Asleep(now):
		result.Outcome = "is awake, and " + d.MessengerName + " knows it. They can wait in the trance for it to sleep, or leave it, which ends the spell"
	case m.Choice == srd521.DreamNightmare:
		outcome, err := giveNightmare(ctx, tx, campaign, caster, m, now, dice)
		if err != nil {
			return false, err
		}
		result.Outcome, over = outcome, true
	default:
		result.Outcome = "sleeps for " + srd521.TimeLeft(d.Wakes-now) + " more, and " + d.MessengerName + " is in its dreams: “" + m.What + "”"
	}
	r.Results = append(r.Results, result)
	return over, nil
}

// giveNightmare has a sleeping creature save against a terrifying message. What a
// failure costs it waits on the creature until it wakes.
func giveNightmare(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, m game.StoryMagic, now int, dice srd521.Dice) (string, error) {
	d, block := m.Dream, m.Dream.Block()
	if block == nil {
		return "", ErrActionRefresh
	}
	said := "hears “" + m.What + "” in its dream and "
	saved, err := srd521.AreaSave{DC: m.DC, Modifier: block.Abilities["wis"].Save, Advantage: srd521.MagicResistant(*block)}.Resolve(dice)
	if err != nil {
		return "", err
	}
	if saved {
		return said + saveWord(true, "wisdom") + ": the nightmare does nothing to it", nil
	}
	_, damage, err := srd521.RollNightmare(*block, dice)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(srd521.Nightmare{CastID: m.Cast.String(), CasterID: caster.String(), Message: m.What, Damage: damage, Wakes: d.Wakes})
	if err != nil {
		return "", err
	}
	if err := guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive`, d.Dreamer, campaign, srd521.NightmareKey, raw); err != nil {
		return "", err
	}
	return said + saveWord(false, "wisdom") + fmt.Sprintf(": it gains no benefit from its rest, and takes %d psychic damage when it wakes in %s", damage, srd521.TimeLeft(d.Wakes-now)), nil
}

// wakeSleepers wakes the creatures of a new fight that a nightmare still holds
// asleep, with the damage that waits for them.
func wakeSleepers(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter) error {
	ids := []uuid.UUID{}
	for _, a := range encounter.Actors {
		if !a.Player {
			ids = append(ids, a.ID)
		}
	}
	woke, err := db.SettleNightmares(ctx, tx, campaign, ids)
	if err != nil {
		return err
	}
	for id, hp := range woke {
		encounter.SetHP(id, hp)
	}
	return nil
}
