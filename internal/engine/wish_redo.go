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

// wishRedo makes a roll of this fight's last round again, and takes back what it did if it
// turns out otherwise.
func wishRedo(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if plan.Redo == nil || plan.Redo.Roll == nil || !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	roll := encounter.RollToRedo(plan.Redo.Roll.ID)
	if roll == nil {
		return ErrActionRefresh
	}
	d20 := srd521.DicePool{Dice: []srd521.MonsterHP{{Dice: 1, Sides: 20}}, Modifier: roll.Total - roll.Die}
	again, err := d20.Again(roll.Total, roll.Save != "", dice)
	if err != nil {
		return err
	}
	out := []string{again.Text()}
	hit, critical := srd521.Hits(again.Die, again.Total, roll.Needs)
	switch {
	case roll.Save != "" && again.Total < roll.Needs:
		out = append(out, "The saving throw still fails")
	case roll.Save == "" && hit && (!roll.Critical || roll.Die != 20 || critical):
		out = append(out, "The attack still hits")
	case roll.Save == "" && hit:
		undone, err := soften(ctx, tx, campaign, encounter, *roll, *again)
		if err != nil {
			return err
		}
		out = append(out, "The attack still hits, but it is no longer a Critical Hit")
		out = append(out, undone...)
	default:
		word := "The attack misses"
		if roll.Save != "" {
			word = "The saving throw succeeds"
		}
		undone, err := undoRoll(ctx, tx, campaign, encounter, *roll)
		if err != nil {
			return err
		}
		out = append(append(out, word), undone...)
		if roll.Save != "" && roll.What == dreadfulGlare {
			now, err := damageClock(ctx, tx, campaign, encounter)
			if err == nil {
				err = immuneToGlare(ctx, tx, campaign, roll.By, roll.Of, now)
			}
			if err != nil {
				return err
			}
			out = append(out, "The Mummy’s Dreadful Glare has no hold on "+map[bool]string{true: "you", false: roll.OfName}[roll.Of == pc.ID]+" for 24 hours")
		}
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: roll.Of.String(), Target: plan.Redo.Label(pc.ID), Outcome: strings.Join(out, ". ")})
	return nil
}

// undoRoll takes back what a roll did to a creature on the player's side, and says so.
func undoRoll(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, roll combat.RecentRoll) ([]string, error) {
	a := encounterActor(encounter, roll.Of)
	if a == nil {
		return nil, ErrActionRefresh
	}
	who, is, has := a.Name, "is", "has"
	if a.Player {
		who, is, has = "You", "are", "have"
	}
	var out []string
	if roll.Lowered != "" {
		_, after, err := restoreHPMaximum(ctx, tx, campaign, a.ID, roll.Lowered)
		if err != nil {
			return nil, err
		}
		a.MaxHP = after
		out = append(out, fmt.Sprintf("Your Hit Point maximum is %d again", after))
	}
	note, err := giveBack(ctx, tx, campaign, encounter, a, roll.Lost)
	if err != nil {
		return nil, err
	}
	if note != "" {
		out = append(out, note)
	}
	for _, i := range encounter.DropInstances(a.ID, roll.Instances) {
		if !slices.ContainsFunc(a.Instances, func(o srd521.ConditionInstance) bool { return o.Condition == i.Condition }) {
			out = append(out, fmt.Sprintf("%s %s no longer %s", who, is, capitalWord(i.Condition)))
		}
	}
	if roll.Prone && a.Prone && !a.Unconscious && !slices.ContainsFunc(a.Instances, func(i srd521.ConditionInstance) bool { return i.Condition == srd521.ConditionUnconscious }) {
		a.Prone = false
		out = append(out, fmt.Sprintf("%s %s no longer Prone", who, is))
	}
	if roll.Curse != "" {
		var ended []srd521.Curse
		if a.Player {
			ended, err = endCurses(ctx, tx, campaign, a.ID, encounter, func(c srd521.Curse) bool { return c.ID == roll.Curse })
		} else {
			ended, err = endCreatureCurses(ctx, tx, campaign, a.ID, encounter, roll.Curse)
		}
		if err != nil {
			return nil, err
		}
		if len(ended) > 0 {
			out = append(out, fmt.Sprintf("%s %s no curse from it", who, has))
		}
	}
	encounter.ForgetRoll(roll.ID)
	return out, nil
}

// soften takes back what the extra dice of a Critical Hit did, once it is a normal hit.
func soften(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, roll combat.RecentRoll, again srd521.Reroll) ([]string, error) {
	a := encounterActor(encounter, roll.Of)
	if a == nil {
		return nil, ErrActionRefresh
	}
	var out []string
	extra := roll.Lost - roll.Normal
	if roll.Lowered != "" && extra > 0 {
		after, lowered, err := easeHPMaximum(ctx, tx, campaign, encounter, a.ID, roll.Lowered, extra)
		if err != nil {
			return nil, err
		}
		a.MaxHP, roll.Lowered = after, lowered
		out = append(out, fmt.Sprintf("Your Hit Point maximum is %d now", after))
	}
	note, err := giveBack(ctx, tx, campaign, encounter, a, extra)
	if err != nil {
		return nil, err
	}
	if note != "" {
		out = append(out, note)
		roll.Felled = false
	}
	roll.Die, roll.Total, roll.Critical, roll.Lost = again.Die, again.Total, false, roll.Normal
	encounter.ChangeRoll(roll)
	return out, nil
}

// easeHPMaximum lowers a character's Hit Point maximum by less than a reduction does. It
// returns the maximum, and the reduction that is left of it.
func easeHPMaximum(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, id uuid.UUID, reduction string, less int) (int, string, error) {
	_, _, stats, _, err := lockedCharacter(ctx, tx, campaign, id)
	if err != nil {
		return 0, "", err
	}
	stored, err := srd521.DecodeHPMaxReductions(stats)
	if err != nil {
		return 0, "", err
	}
	i := slices.IndexFunc(stored, func(l srd521.HPMaxReduction) bool { return l.ID == reduction })
	if i < 0 {
		return 0, "", ErrActionRefresh
	}
	_, after, err := restoreHPMaximum(ctx, tx, campaign, id, reduction)
	left := srd521.HPMaxReduction{ID: uuid.NewString(), Source: stored[i].Source, Amount: stored[i].Amount - less}
	if err != nil || left.Amount < 1 {
		return after, "", err
	}
	lowered, err := ReduceHitPointMaximum(ctx, tx, campaign, id, encounter, left)
	if err != nil {
		return 0, "", err
	}
	if lowered.Prevented {
		return after, "", nil
	}
	return lowered.MaxHPAfter, left.ID, nil
}

// giveBack returns Hit Points that a creature of this fight never lost, and says so. That
// isn't healing, so nothing that stops healing stops it. How many another creature has
// stays private.
func giveBack(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, a *combat.EncounterActor, lost int) (string, error) {
	before, hp := a.HP, min(a.MaxHP, a.HP+lost)
	if lost < 1 || hp <= before {
		return "", nil
	}
	if a.Player {
		if err := guarded(ctx, tx, `UPDATE player_characters SET hp=$3,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, a.ID, campaign, hp); err != nil {
			return "", err
		}
		encounter.SetHP(a.ID, hp)
		return fmt.Sprintf("You have %d Hit Points back (%d to %d)", hp-before, before, hp), nil
	}
	if before <= 0 {
		if err := guarded(ctx, tx, `UPDATE npcs SET alive=true,hp=$3,properties=properties`+clearedDeath+`-'srd521_remains'-'`+srd521.AnimateRemainsKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND NOT alive`, a.ID, campaign, hp); err != nil {
			return "", err
		}
		encounter.SetHP(a.ID, hp)
		return a.Name + " never died", nil
	}
	if err := guarded(ctx, tx, `UPDATE npcs SET hp=$3,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive`, a.ID, campaign, hp); err != nil {
		return "", err
	}
	encounter.SetHP(a.ID, hp)
	return a.Name + " has those Hit Points back", nil
}

// wishRedoTold makes a roll again that the storyteller described, and changes what it did
// to somebody's Hit Points.
func wishRedoTold(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, encounter *combat.Encounter, action uuid.UUID, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if plan.Story == nil || plan.Story.Ruling == nil || !plan.Story.Ruling.Possible || plan.Redo == nil || plan.Redo.Told == nil {
		return ErrActionRefresh
	}
	told := plan.Redo.Told
	redone, err := told.Redo(dice)
	if err != nil {
		return ErrActionRefresh
	}
	out := []string{redone.Text()}
	test := told.Kind == srd521.RedoAttack || told.Kind == srd521.RedoTest
	word := "succeeds"
	switch {
	case told.Kind == srd521.RedoAttack && !redone.Succeeds:
		word = "misses"
	case told.Kind == srd521.RedoAttack && redone.Critical:
		word = "is a Critical Hit"
	case told.Kind == srd521.RedoAttack:
		word = "hits"
	case !redone.Succeeds:
		word = "fails"
	}
	switch {
	case test && (redone.Turned || redone.Critical):
		out = append(out, "It "+word+" now")
	case test:
		out = append(out, "It still "+word)
	}
	if redone.Total != redone.Was && (!test || redone.Turned) {
		out = append(out, strings.TrimSuffix(plan.Story.Ruling.Tells, "."))
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "“" + plan.Story.Ruling.What + "”", Outcome: strings.Join(out, ". ")})
	if redone.Harm+redone.Back+redone.Heal+redone.Lose == 0 {
		return nil
	}
	t := plan.Redo.Who
	if t == nil {
		return ErrActionRefresh
	}
	creature := t.Kind == "creature"
	entry := srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name}
	switch {
	case redone.Harm > 0:
		h, err := damageAreaTarget(ctx, tx, campaign, t.ID, !creature, []srd521.DamagePart{{Type: told.Type, Amount: redone.Harm}}, "wish:"+action.String(), encounter, dice)
		if err != nil {
			return err
		}
		entry.Outcome = strings.TrimSpace(fmt.Sprintf("takes %d %s damage.%s", h.Taken, capitalWord(told.Type), h.Note))
		entry.HPBefore, entry.HPAfter = h.HPBefore, h.HPAfter
		if creature && h.Killed {
			entry.Outcome += " It dies"
		}
	case redone.Lose > 0:
		if entry.Outcome, err = takeBack(ctx, tx, campaign, encounter, *t, redone.Lose); err != nil {
			return err
		}
	case creature && redone.Back > 0:
		if err := guarded(ctx, tx, `UPDATE npcs SET hp=LEAST($3,hp+$4),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive`, t.ID, campaign, t.MaxHP, redone.Back); err != nil {
			return err
		}
		if activeEncounter(encounter) {
			encounter.SetHP(t.ID, min(t.MaxHP, t.HP+redone.Back))
		}
		entry.Outcome = fmt.Sprintf("has %d Hit Points back", redone.Back)
	case redone.Back > 0: // It never lost them, so this isn't healing.
		if entry, err = raiseCohortTarget(ctx, tx, campaign, *t, redone.Back+redone.Heal, encounter, dice); err != nil {
			return err
		}
		entry.Outcome = strings.Replace(entry.Outcome, "regains", "gets back", 1)
	default:
		if entry, err = healCohortTarget(ctx, tx, campaign, *t, redone.Heal, encounter, dice); err != nil {
			return err
		}
	}
	r.Results = append(r.Results, entry)
	return nil
}

// takeBack takes Hit Points from a creature that it never regained. That isn't damage, and
// it keeps at least 1.
func takeBack(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, t game.CohortTarget, amount int) (string, error) {
	table := "player_characters"
	if t.Kind == "creature" {
		table = "npcs"
	}
	var hp int
	if err := tx.QueryRow(ctx, `UPDATE `+table+` SET hp=GREATEST(LEAST(hp,1),hp-$3),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 RETURNING hp`, t.ID, campaign, amount).Scan(&hp); err != nil {
		return "", err
	}
	if activeEncounter(encounter) {
		encounter.SetHP(t.ID, hp)
	}
	return fmt.Sprintf("loses up to %d Hit Points that it never regained", amount), nil
}
