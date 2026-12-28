package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// wildMagic is what the dice make of a Wand of Wonder, or of a spell that doesn't come out of
// a Hat of Many Spells.
type wildMagic struct {
	ctx       context.Context
	tx        pgx.Tx
	campaign  uuid.UUID
	pc        domain.PlayerCharacter
	encounter *combat.Encounter
	item      *game.ItemCast
	action    uuid.UUID
	now       int
	dice      srd521.Dice
}

// plays rolls the effect and applies it. It returns the effect and what to tell. last says
// that the item is gone after this.
func (w *wildMagic) plays(last bool) (*srd521.WildEffect, string, error) {
	name := w.item.Record.Name
	effect, err := srd521.RollWild(w.item.Record.ID, w.dice)
	if err != nil {
		return nil, "", err
	}
	text := effect.Rolled() + ". "
	if effect.Text != "" {
		text += effect.Text + " "
	}
	if effect.Spell != "" {
		spell, _ := srd521.CohortSpellByID(effect.Spell)
		pending := srd521.PendingSpell{Spell: effect.Spell, Choice: effect.Choice, Until: w.now + srd521.PendingSeconds, Count: effect.Count, Last: last}
		if err := setItemProperties(w.ctx, w.tx, w.campaign, w.pc.ID, w.item.ID, map[string]any{srd521.ItemPendingKey: pending}); err != nil {
			return nil, "", err
		}
		return effect, text + fmt.Sprintf("Out of the %s comes %s. Use the item again to aim it now, which takes no action. The magic is lost when your turn is over", name, spell.Label), nil
	}
	if last {
		if err := destroyItem(w.ctx, w.tx, w.campaign, w.pc.ID, w.item.ID); err != nil {
			return nil, "", err
		}
	}
	if effect.Condition != "" {
		told, err := w.condition(effect)
		if err != nil {
			return nil, "", err
		}
		text += told
	}
	if effect.Shrinks {
		if err := storePotion(w.ctx, w.tx, w.campaign, w.pc.ID, srd521.ShrunkByWonder(w.action.String(), w.now)); err != nil {
			return nil, "", err
		}
	}
	if effect.Harm.Count > 0 {
		_, total, err := srd521.RollCohortDice(effect.Harm.Count, effect.Harm.Sides, w.dice)
		if err != nil {
			return nil, "", err
		}
		damage, err := damagePlayer(w.ctx, w.tx, w.campaign, w.pc.ID, srd521.DamagePart{Type: effect.Harm.Type, Amount: total}, false, srd521.SourceID(w.item.Record.ID), w.encounter, w.dice)
		if err != nil {
			return nil, "", err
		}
		text += fmt.Sprintf("%s takes %d %s damage. ", w.pc.Name, damage.Taken, effect.Harm.Type)
		for _, c := range damage.Concentration {
			text += c.Reason + " "
		}
		if damage.ZeroHP != nil {
			text += damage.ZeroHP.Reason + " "
		}
	}
	gained, err := gain(w.ctx, w.tx, w.campaign, w.pc.ID, effect.Yields, nil, w.now)
	if err != nil {
		return nil, "", err
	}
	if gained != "" {
		text += strings.TrimSpace(gained) + " "
	}
	if effect.Rarity != "" {
		prize, err := srd521.WildPrize(effect.Rarity, w.now, w.dice)
		if err != nil {
			return nil, "", err
		}
		if err := gainItem(w.ctx, w.tx, w.campaign, w.pc.ID, prize.Item.Name, prize.Item.Listing.ItemType(), prize.Item.Listing.Rarity, "", 1, prize.Properties); err != nil {
			return nil, "", err
		}
		text += fmt.Sprintf("A magic item (%s) comes out: you have the %s for 1 hour, and then it disappears. ", effect.Rarity, prize.Item.Name)
	}
	return effect, strings.TrimSuffix(strings.TrimSpace(text), "."), nil
}

// condition gives the item's user the condition of the effect. In a fight it ends with their
// next turn, and otherwise after a few seconds.
func (w *wildMagic) condition(effect *srd521.WildEffect) (string, error) {
	fight := activeEncounter(w.encounter)
	instance := srd521.ConditionInstance{ID: w.item.Record.ID + ":" + w.action.String(), Condition: effect.Condition, Source: srd521.SourceID(w.item.Record.ID)}
	span := "until the end of their next turn"
	switch {
	case effect.Lasts > 0:
		instance.Until, span = w.now+effect.Lasts, "for "+srd521.TimeLeft(effect.Lasts)
	case !fight:
		instance.Until, span = w.now+srd521.SaveSeconds, "for a few seconds"
	case effect.AtStart:
		span = "until the start of their next turn"
	}
	applied, err := ApplyConditionInstance(w.ctx, w.tx, w.campaign, w.pc.ID, w.encounter, instance, w.dice)
	if err != nil {
		return "", err
	}
	if !applied.Applied {
		return fmt.Sprintf("%s is immune to the %s condition. ", w.pc.Name, abilityLabel(effect.Condition)), nil
	}
	if fight && effect.Lasts == 0 {
		w.encounter.AddTimed(combat.TimedCondition{HolderID: w.pc.ID, InstanceID: instance.ID, Source: instance.Source, EndsOn: w.pc.ID, AtStart: effect.AtStart, SkipApplied: !effect.AtStart})
	}
	return fmt.Sprintf("%s is %s %s. ", w.pc.Name, abilityLabel(effect.Condition), span), nil
}

// keeps records an effect that the storyteller keeps in mind for a time.
func (w *wildMagic) keeps(effect *srd521.WildEffect, what string) error {
	if effect.Seconds == 0 {
		return nil
	}
	return game.AddStoryMagic(w.ctx, w.tx, w.campaign, w.pc.ID, w.now, game.StoryMagic{Cast: w.action, Spell: w.item.Record.ID, Location: *w.pc.CurrentLocationID, What: what,
		At: w.now, Until: w.now + effect.Seconds, Told: &game.ToldRecord{Note: effect.Text}})
}

// releasesWonder is one use of a Wand of Wonder at a point.
func releasesWonder(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if plan.Item == nil || r.Charges == nil || pc.CurrentLocationID == nil {
		return ErrActionRefresh
	}
	w := &wildMagic{ctx, tx, campaign, pc, encounter, plan.Item, request.ActionID, r.TimeAfter, dice}
	effect, text, err := w.plays(r.Charges.Destroyed())
	if err != nil {
		return err
	}
	point := plan.Story.Ruling.What
	r.Results = append(r.Results, srd521.CohortResult{Target: plan.Spell.Label, Outcome: "“" + point + "”. " + text})
	return w.keeps(effect, point)
}

// pullsWild is a spell that doesn't come out of a Hat of Many Spells: its slot is spent, and
// something else comes out.
func pullsWild(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, sheet *srd521.CharacterSheet, plan *game.CohortPlan, encounter *combat.Encounter, request PreparedAction, use *srd521.SpellItemUse, now int, dice srd521.Dice) (*srd521.CohortCastReceipt, error) {
	r, err := srd521.FailedPull(build, sheet, request.Intent.EntryID, use, plan.Item.Casting.PaidSlot, now)
	if err != nil || pc.CurrentLocationID == nil {
		return nil, ErrActionRefresh
	}
	if err := saveCaster(ctx, tx, campaign, pc.ID, build, pc.HP); err != nil {
		return nil, err
	}
	w := &wildMagic{ctx, tx, campaign, pc, encounter, plan.Item, request.ActionID, now, dice}
	effect, text, err := w.plays(false)
	if err != nil {
		return nil, err
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: plan.Item.Record.Name, Outcome: text})
	return r, w.keeps(effect, "")
}

// gemStream divides the damage of a Wand of Wonder's gems among the creatures in their way.
func gemStream(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, plan *game.CohortPlan, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if plan.Item == nil || plan.Item.Casting.Pending == nil {
		return ErrActionRefresh
	}
	gems, hit := plan.Item.Casting.Pending.Count, plan.Area.Creatures
	harm := srd521.GemHarm(gems, len(hit))
	r.Reason += fmt.Sprintf(" %d gems worth 1 GP each fly out of the wand, and lie there afterwards.", gems)
	for _, t := range hit {
		h, err := damageAreaTarget(ctx, tx, campaign, t.ID, t.Kind != "creature", []srd521.DamagePart{{Type: "bludgeoning", Amount: harm}}, "gems-"+request.ActionID.String(), encounter, dice)
		if err != nil {
			return err
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: fmt.Sprintf("takes %d Bludgeoning damage%s", harm, h.Note)})
	}
	return nil
}

// settleWildMagic ends the magic that nobody aimed in time, and takes back what a Hat of Many
// Spells gave for an hour.
func settleWildMagic(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter) (string, error) {
	rows, err := tx.Query(ctx, `SELECT id,player_character_id,name,properties->'`+srd521.ItemPendingKey+`',properties->'`+srd521.ItemFadesKey+`' FROM items
		WHERE campaign_id=$1 AND quantity>0 AND (jsonb_typeof(properties->'`+srd521.ItemPendingKey+`')='object' OR properties ? '`+srd521.ItemFadesKey+`') ORDER BY id FOR UPDATE`, campaign)
	if err != nil {
		return "", err
	}
	type record struct {
		ID, Owner      uuid.UUID
		Name           string
		Pending, Fades []byte
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[record])
	if err != nil || len(items) == 0 {
		return "", err
	}
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil {
		return "", err
	}
	note := ""
	for _, item := range items {
		var pending *srd521.PendingSpell
		var fades *int
		if item.Pending != nil && json.Unmarshal(item.Pending, &pending) != nil || item.Fades != nil && json.Unmarshal(item.Fades, &fades) != nil {
			return "", fmt.Errorf("unreadable wild magic on item %s", item.ID)
		}
		over := pending != nil && now > pending.Until
		switch {
		case fades != nil && now >= *fades:
			note += fmt.Sprintf(" The %s from the hat disappears.", item.Name)
		case over && pending.Last:
			note += fmt.Sprintf(" The magic that came out of the %s is lost, and it crumbles into dust.", item.Name)
		case over:
			note += fmt.Sprintf(" The magic that came out of the %s is lost.", item.Name)
			if err := setItemProperties(ctx, tx, campaign, item.Owner, item.ID, map[string]any{srd521.ItemPendingKey: nil}); err != nil {
				return "", err
			}
			continue
		default:
			continue
		}
		if _, err := tx.Exec(ctx, `DELETE FROM items WHERE id=$1 AND campaign_id=$2`, item.ID, campaign); err != nil {
			return "", err
		}
	}
	return note, nil
}
