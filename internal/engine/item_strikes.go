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

// spared reports a creature that an item can't affect yet, because it saved against it.
func spared(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID, strike string, now int) (bool, error) {
	var until int
	err := tx.QueryRow(ctx, `SELECT COALESCE((properties->'`+srd521.SparedKey+`'->>$3)::int,0) FROM npcs WHERE id=$1 AND campaign_id=$2`, creature, campaign, strike).Scan(&until)
	return until > now, err
}

// spare keeps the strike from a creature until that campaign second.
func spare(ctx context.Context, tx pgx.Tx, campaign, creature uuid.UUID, strike string, until int) error {
	return guarded(ctx, tx, `UPDATE npcs SET properties=jsonb_set(COALESCE(properties,'{}'::jsonb),'{`+srd521.SparedKey+`}',COALESCE(properties->'`+srd521.SparedKey+`','{}'::jsonb)||jsonb_build_object($3::text,$4::int)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, creature, campaign, strike, until)
}

// sparedLine is what a success against such an item adds.
func sparedLine(seconds int) string {
	return ", and it is immune to that for " + srd521.TimeLeft(seconds)
}

// otherKind says that an item does nothing to a creature of another type than kinds, or "".
func otherKind(encounter *combat.Encounter, t game.CohortTarget, kinds []string) string {
	if len(kinds) == 0 || slices.Contains(kinds, creatureKind(encounter, t)) {
		return ""
	}
	return "is no " + strings.ToUpper(kinds[0][:1]) + kinds[0][1:] + ": no effect"
}

// quietPower reports the use of an item's power that neither made an attack roll nor dealt
// damage. It isn't the casting of a spell either, so it ends no Invisibility on its user.
func quietPower(receipt any) bool {
	r, ok := receipt.(*srd521.CohortCastReceipt)
	if !ok || !srd521.IsItemPower(r.Spell) {
		return false
	}
	_, attacks := srd521.AttackSpellByID(r.Spell)
	return !attacks && !slices.ContainsFunc(r.Results, func(one srd521.CohortResult) bool {
		return one.HPBefore != nil && one.HPAfter != nil && *one.HPAfter < *one.HPBefore
	})
}

// falls knocks a creature Prone and says so.
func falls(encounter *combat.Encounter, id uuid.UUID) string {
	switch a := encounterActor(encounter, id); {
	case a == nil:
		return "; it falls Prone (no turn order is tracked for it here)"
	case a.IsProne():
		return "; it is Prone already"
	case !a.FallProne():
		return "; it is immune to the Prone condition"
	}
	return "; it falls Prone"
}

// strikeEnds is what an item's strike does to its user and to the item once it has struck.
func strikeEnds(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	say := func(outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: "You", Outcome: outcome})
	}
	after := srd521.StrikeAfter(plan.Spell.ID)
	if after.Shimmers && activeEncounter(encounter) {
		encounter.Shimmer(pc.ID)
	}
	if after.Explodes == 0 {
		return nil
	}
	_, face, err := srd521.RollCohortDice(1, 100, dice)
	if err != nil {
		return err
	}
	if face > after.Explodes {
		say(fmt.Sprintf("hold on to the %s (d100 %d: it explodes on %d or lower)", srd521.PowerItemName(plan.Spell.ID), face, after.Explodes))
		return nil
	}
	rolled, total, err := srd521.RollCohortDice(after.Harm.Count, after.Harm.Sides, dice)
	if err != nil {
		return err
	}
	h, err := damageAreaCharacter(ctx, tx, campaign, pc.ID, []srd521.DamagePart{{Type: after.Harm.Type, Amount: total}}, "strike-"+request.ActionID.String(), encounter, dice)
	if err != nil {
		return err
	}
	r.Dice = append(r.Dice, rolled...)
	say(fmt.Sprintf("see the %s explode (d100 %d) and take %d %s damage%s", srd521.PowerItemName(plan.Spell.ID), face, h.Taken, titled(after.Harm.Type), h.Note))
	return destroyItem(ctx, tx, campaign, pc.ID, plan.Item.ID)
}

// binds puts the item that strikes around a creature, which it holds until the creature gets
// out or its user releases it.
func binds(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, dice srd521.Dice) (string, error) {
	hold, ok := srd521.GearHoldOf(plan.Spell.ID)
	if !ok || plan.Item == nil || pc.CurrentLocationID == nil {
		return "", ErrActionRefresh
	}
	left := srd521.LeftGear{ID: request.ActionID.String(), ItemID: plan.Item.ID.String(), Slug: hold.Slug, Name: hold.Name, Properties: []byte("{}"), Location: pc.CurrentLocationID.String(), Holds: t.ID.String(), Holder: t.Name, Kept: true}
	if encounterActor(encounter, t.ID) != nil {
		applied, err := ApplyConditionInstance(ctx, tx, campaign, t.ID, encounter, hold.Instance(left.ID), dice)
		if err != nil {
			return "", err
		}
		if !applied.Applied {
			return ": nothing restrains it", nil
		}
	}
	if err := changeLeftGear(ctx, tx, campaign, pc.ID, func(all []srd521.LeftGear) []srd521.LeftGear { return append(all, left) }); err != nil {
		return "", err
	}
	return ": it has the Restrained condition until it gets out or you release it", nil
}

// confirmBinding is a binding item that its target makes a saving throw against.
func confirmBinding(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	area, _ := srd521.AreaSpellByID(plan.Spell.ID)
	saver, err := saverFor(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, t.ID, area.Ability, "none", dc, encounter)
	if err != nil || saver == nil || saver.Character || saver.Defense == nil {
		return cmpErr(err)
	}
	saver.notSpell()
	save, err := saver.Save.Roll(dice)
	if err != nil {
		return err
	}
	outcome := saveWord(save.Success, area.Ability) + saver.from()
	if save.Success {
		outcome += ": no effect"
	} else {
		caught, err := binds(ctx, tx, campaign, pc, plan, t, encounter, request, dice)
		if err != nil {
			return err
		}
		outcome += caught
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	return nil
}

// settleBindings lets go whatever a magic item holds whose user has no hold of it any more: the
// rope that it put away or dropped, or an item that is gone.
func settleBindings(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter) (string, error) {
	rows, err := tx.Query(ctx, `SELECT id,name,stats FROM player_characters WHERE campaign_id=$1 AND stats->'`+srd521.LeftGearKey+`' @> '[{"kept":true}]' ORDER BY id FOR UPDATE`, campaign)
	if err != nil {
		return "", err
	}
	type user struct {
		ID    uuid.UUID
		Name  string
		Stats []byte
	}
	users, err := pgx.CollectRows(rows, pgx.RowToStructByPos[user])
	if err != nil {
		return "", err
	}
	note := ""
	for _, u := range users {
		left, err := srd521.DecodeLeftGear(u.Stats)
		if err != nil {
			return "", err
		}
		var lost []string
		for _, g := range left {
			if !g.Kept {
				continue
			}
			var here, held bool
			if err := tx.QueryRow(ctx, `SELECT count(*)>0,COALESCE(bool_or(equipped),false) FROM items WHERE id::text=$1 AND campaign_id=$2 AND player_character_id=$3 AND quantity>0`, g.ItemID, campaign, u.ID).Scan(&here, &held); err != nil {
				return "", err
			}
			if a := encounterActor(encounter, u.ID); activeEncounter(encounter) && a != nil && a.IsUnconscious() {
				held = false
			}
			if here && (held || !g.Hold().Tied) {
				continue
			}
			lost = append(lost, g.ID)
			if creature, err := uuid.Parse(g.Holds); err == nil {
				if activeEncounter(encounter) {
					encounter.FreeOfGear(creature, g.ID)
				}
				note += fmt.Sprintf(" The %s lets go of %s.", g.Name, g.Holder)
			}
		}
		if len(lost) == 0 {
			continue
		}
		if err := changeLeftGear(ctx, tx, campaign, u.ID, func(all []srd521.LeftGear) []srd521.LeftGear {
			return slices.DeleteFunc(all, func(g srd521.LeftGear) bool { return slices.Contains(lost, g.ID) })
		}); err != nil {
			return "", err
		}
	}
	return note, nil
}
