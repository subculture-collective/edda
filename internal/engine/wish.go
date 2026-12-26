package engine

import (
	"context"
	"encoding/json"
	"errors"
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

// wishStress is what a receipt and the history call what Wish does to its caster.
const wishStress = "The stress of Wish"

// confirmWish carries out a use of Wish that duplicates no spell and puts its caster under
// the stress of it, or passes the day of rest that helps against that.
func confirmWish(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, casting *srd521.CastingBuild, action uuid.UUID, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	earlier, err := srd521.DecodeWishStress(pc.Stats)
	if err != nil {
		return err
	}
	if plan.Choice == srd521.WishRestDay {
		if earlier == nil || !earlier.Weakened() {
			return ErrActionRefresh
		}
		after := earlier.AfterLightRest(r.TimeBefore)
		outcome := "your Strength is back"
		if after.Weakened() {
			outcome = "2 days are off the time that your Strength stays lowered. " + after.Text(r.TimeAfter)
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: "A day of rest", Outcome: outcome})
		return saveWishStress(ctx, tx, campaign, pc.ID, after.Kept())
	}
	if earlier != nil && earlier.Lost {
		return ErrActionRefresh
	}
	damageType, resists := srd521.WishedResistance(plan.Choice)
	switch {
	case plan.Choice == srd521.WishObject:
		err = wishObject(ctx, tx, campaign, pc, plan.Story, r)
	case plan.Choice == srd521.WishReality:
		if plan.Story == nil || plan.Story.Ruling == nil || !plan.Story.Ruling.Possible {
			return ErrActionRefresh
		}
		outcome, tells := plan.Story.WishTurnsOut()
		r.Results = append(r.Results, srd521.CohortResult{Target: "“" + plan.Story.Ruling.What + "”", Outcome: lowerFirst(outcome) + ". " + tells})
	case plan.Choice == srd521.WishHealth:
		err = wishHealth(ctx, tx, campaign, pc, plan, targets, encounter, casting, r, dice)
	case plan.Choice == srd521.WishImmunity:
		err = wishImmunity(ctx, tx, campaign, pc, plan, targets, action, r)
	case plan.Choice == srd521.WishLearning:
		err = wishLearning(ctx, tx, campaign, pc, plan, encounter, r)
	case plan.Choice == srd521.WishRedo:
		err = wishRedo(ctx, tx, campaign, pc, plan, encounter, r, dice)
	case plan.Choice == srd521.WishRedoOther:
		err = wishRedoTold(ctx, tx, campaign, pc, plan, encounter, action, r, dice)
	case resists && game.WishReaches(pc.ID, plan.Choice, targets):
		for _, t := range targets {
			source := srd521.ResistanceSource{ID: "wish:" + action.String() + ":" + damageType, DamageType: damageType, Name: "Wish", Origin: srd521.SourceID(srd521.WishSpell), Ends: "never"}
			if _, err := ApplyResistanceChange(ctx, tx, campaign, t.ID, srd521.ResistanceChange{Source: source}); err != nil {
				return err
			}
			r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: "has Resistance to " + damageType + " damage from now on"})
		}
	default:
		return ErrActionRefresh
	}
	if err != nil {
		return err
	}
	rolled, err := srd521.RollWishStress(action.String(), r.TimeAfter, dice)
	if err != nil {
		return err
	}
	stress := rolled.On(earlier)
	r.WishStress = &stress
	days := make([]string, len(stress.StrengthRolls))
	for i, die := range stress.StrengthRolls {
		days[i] = fmt.Sprint(die)
	}
	lost := "you can cast Wish again"
	if stress.Lost {
		lost = "you can never cast Wish again"
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: pc.ID.String(), Target: wishStress,
		Outcome: fmt.Sprintf("2d4 (%s): your Strength is at most 3 for %d days; d100 %d: %s. Until you finish a Long Rest, each spell you cast deals you 1d10 Necrotic damage for each of its levels", strings.Join(days, ", "), stress.StrengthDays, stress.LossRoll, lost)})
	return saveWishStress(ctx, tx, campaign, pc.ID, &stress)
}

// lowerFirst is a sentence as the rest of another one.
func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// saveWishStress stores what a caster still suffers from Wish, or removes it when that is
// nothing.
func saveWishStress(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, stress *srd521.WishStress) error {
	if stress == nil {
		return guarded(ctx, tx, `UPDATE player_characters SET stats=stats-$3::text,updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, actor, srd521.WishStressKey)
	}
	return saveSpellEnvelope(ctx, tx, campaign, actor, srd521.WishStressKey, stress)
}

// wishObject puts the wished object into the caster's inventory, if it is one to carry.
func wishObject(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, story *game.StoryPlan, r *srd521.CohortCastReceipt) error {
	if story == nil || story.Ruling == nil || !story.Ruling.Possible {
		return ErrActionRefresh
	}
	outcome := "appears. " + story.Ruling.Tells
	if name := story.WishedItem(); name != "" {
		object, err := game.NewWishedObject(name, story.Ruling.Tells)
		if err != nil {
			return ErrActionRefresh
		}
		properties, err := json.Marshal(object.Properties)
		if err != nil {
			return err
		}
		if err := guarded(ctx, tx, `INSERT INTO items(campaign_id,player_character_id,name,description,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,$3,$4,$5,'common',false,1,$6)`,
			campaign, pc.ID, object.Name, object.Description, object.Type, properties); err != nil {
			return err
		}
		outcome = strings.TrimSuffix(strings.TrimSpace(outcome), ".") + ". You take it with you: " + object.Name
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: "“" + story.Ruling.What + "”", Outcome: outcome})
	return nil
}

// wishHealth heals the caster and the chosen creatures completely and ends everything on
// them that Greater Restoration ends. How hurt another creature was stays private.
func wishHealth(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, casting *srd521.CastingBuild, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	if !game.WishReaches(pc.ID, plan.Choice, targets) {
		return ErrActionRefresh
	}
	if !slices.ContainsFunc(targets, func(t game.CohortTarget) bool { return t.ID == pc.ID }) {
		targets = append([]game.CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name}}, targets...)
	}
	for _, t := range targets {
		var ended []string
		var err error
		if t.Kind == "creature" {
			var raised int
			ended, raised, err = restoreCreature(ctx, tx, campaign, plan, t, encounter, casting, r)
			t.MaxHP += raised
		} else {
			ended, err = restoreCharacter(ctx, tx, campaign, t.ID, encounter)
		}
		if err != nil {
			return err
		}
		hp, maximum := t.HP, t.MaxHP
		if t.Kind != "creature" {
			if err := tx.QueryRow(ctx, `SELECT hp,max_hp FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, t.ID, campaign).Scan(&hp, &maximum); err != nil {
				return err
			}
		} else if a := encounterActor(encounter, t.ID); a != nil {
			hp, maximum = a.HP, a.MaxHP
			t.HP, t.MaxHP = hp, maximum
		}
		entry, err := healCohortTarget(ctx, tx, campaign, t, max(0, maximum-hp), encounter, dice)
		if err != nil {
			return err
		}
		switch {
		case entry.Outcome == onlyRepaired || entry.Outcome == stillHurt:
		case t.Kind == "creature":
			entry.Outcome = "has all its Hit Points"
		case hp >= maximum:
			entry.Outcome = "is missing no Hit Points"
		}
		entry.Outcome = strings.Join(append([]string{entry.Outcome}, ended...), "; ")
		r.Results = append(r.Results, entry)
	}
	return nil
}

// restoration ends the conditions that Greater Restoration ends.
var restoration = srd521.ConditionEndEvent{Source: srd521.SourceID(srd521.GreaterRestoration), Conditions: []string{srd521.ConditionCharmed, srd521.ConditionPetrified}}

// conditionsEnded says which of a creature's conditions ended, one entry each.
func conditionsEnded(ended []srd521.ConditionInstance) []string {
	var out []string
	for _, i := range ended {
		if line := "is no longer " + capitalWord(i.Condition); !slices.Contains(out, line) {
			out = append(out, line)
		}
	}
	return out
}

// restoreCharacter ends everything on a character that Greater Restoration ends, and says
// what that was.
func restoreCharacter(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, encounter *combat.Encounter) ([]string, error) {
	if !activeEncounter(encounter) || encounterActor(encounter, id) == nil {
		encounter = nil
	}
	receipt, err := EndConditionsByEffect(ctx, tx, campaign, id, encounter, restoration)
	if err != nil {
		return nil, err
	}
	out := conditionsEnded(receipt.Ended)
	from, to := 0, 0
	for i := 0; ; i++ {
		exhaustion, removed, err := ReduceExhaustion(ctx, tx, campaign, id, encounter, srd521.GreaterRestorationExhaustionSource)
		if err != nil {
			return nil, err
		}
		if !removed {
			break
		}
		if to = exhaustion.After; i == 0 {
			from = exhaustion.Before
		}
	}
	if from > to {
		out = append(out, fmt.Sprintf("Exhaustion level %d to %d", from, to))
	}
	_, _, stats, _, err := lockedCharacter(ctx, tx, campaign, id)
	if err != nil {
		return nil, err
	}
	reductions, err := srd521.DecodeHPMaxReductions(stats)
	if err != nil {
		return nil, err
	}
	first, last := 0, 0
	for _, lowered := range reductions {
		before, after, err := restoreHPMaximum(ctx, tx, campaign, id, lowered.ID)
		if err != nil {
			return nil, err
		}
		if last = after; first == 0 {
			first = before
		}
		if a := encounterActor(encounter, id); a != nil {
			a.MaxHP = after
		}
	}
	if last > first {
		out = append(out, fmt.Sprintf("Hit Point maximum %d to %d", first, last))
	}
	abilities, err := srd521.DecodeAbilityReductions(stats)
	if err != nil {
		return nil, err
	}
	var scores []string
	for _, lowered := range abilities {
		if slices.Contains(scores, lowered.Ability) {
			continue
		}
		scores = append(scores, lowered.Ability)
		restored, err := restoreAbilityScore(ctx, tx, campaign, id, encounter, lowered.Ability)
		if err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("regains %d %s", restored, srd521.AbilityLabel(lowered.Ability)))
	}
	curses, err := endCurses(ctx, tx, campaign, id, func(srd521.Curse) bool { return true })
	if err != nil {
		return nil, err
	}
	if len(curses) > 0 {
		out = append(out, "is freed from every curse: "+curseWords(curses))
	}
	items, err := tx.Query(ctx, `UPDATE items SET properties=properties-$1::text,updated_at=clock_timestamp() WHERE campaign_id=$2 AND player_character_id=$3 AND properties->$1::text='true'::jsonb AND properties->$4::text='true'::jsonb RETURNING name`, srd521.ItemAttunedKey, campaign, id, srd521.ItemCursedKey)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(items, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	for _, name := range names {
		out = append(out, "is no longer attuned to "+name+", which keeps its curse")
	}
	ended, err := endContactIncapacitation(ctx, tx, campaign, id, encounter)
	if err != nil {
		return nil, err
	}
	if ended {
		out = append(out, "the Contact Other Plane incapacitation ends")
	}
	return out, nil
}

// restoreCreature ends everything on a creature that isn't a character that Greater
// Restoration and Remove Curse end, and says what that was and by how much its Hit Point
// maximum rises.
func restoreCreature(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter, casting *srd521.CastingBuild, r *srd521.CohortCastReceipt) (out []string, raised int, err error) {
	if plan.Curses[t.ID].Any() {
		freed := &srd521.CohortCastReceipt{}
		if err := confirmRemoveCurse(ctx, tx, campaign, plan, t, encounter, casting, freed); err != nil {
			return nil, 0, err
		}
		for _, one := range freed.Results {
			out = append(out, strings.TrimSuffix(one.Outcome, "."))
		}
		for _, source := range freed.SourceIDs {
			if !slices.Contains(r.SourceIDs, source) {
				r.SourceIDs = append(r.SourceIDs, source)
			}
		}
	}
	mind, err := clearMind(ctx, tx, campaign, t.ID, r.TimeAfter)
	if err != nil {
		return nil, 0, err
	}
	if mind != "" {
		out = append(out, strings.TrimPrefix(mind, "; "))
	}
	if a := encounterActor(encounter, t.ID); a != nil {
		current, err := srd521.ResolveConditionEnd(a.Conditions, restoration)
		if err != nil {
			return nil, 0, err
		}
		a.Conditions = current.After
		out = append(out, conditionsEnded(current.Ended)...)
	}
	var lowered []byte
	if err := tx.QueryRow(ctx, `UPDATE npcs n SET properties=n.properties-$3::text,updated_at=clock_timestamp() FROM npcs old WHERE n.id=$1 AND n.campaign_id=$2 AND old.id=n.id AND n.properties ? $3::text RETURNING jsonb_build_object($3::text,old.properties->$3::text)`, t.ID, campaign, srd521.HPMaxReductionsKey).Scan(&lowered); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, 0, err
	}
	if len(lowered) > 0 {
		reductions, err := srd521.DecodeHPMaxReductions(lowered)
		if err != nil {
			return nil, 0, err
		}
		for _, one := range reductions {
			raised += one.Amount
		}
		if a := encounterActor(encounter, t.ID); a != nil {
			a.MaxHP += raised
		}
		out = append(out, "its Hit Point maximum is restored")
	}
	saved, err := endCreatureConditions(ctx, tx, campaign, t.ID, restoration)
	if err != nil {
		return nil, 0, err
	}
	if saved && !slices.ContainsFunc(out, func(s string) bool { return strings.HasPrefix(s, "is no longer ") }) {
		out = append(out, "is no longer Charmed or Petrified")
	}
	return out, raised, nil
}

// strain deals a caster whom Wish put under stress what casting spells of these levels costs
// them, and says so. It returns nil for anybody else, and without a level.
func strain(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, encounter *combat.Encounter, action uuid.UUID, levels []int, dice srd521.Dice) (*srd521.StressDamage, string, error) {
	// The stress as it was before this action: the Wish that caused it isn't charged.
	stress, err := srd521.DecodeWishStress(pc.Stats)
	if err != nil || stress == nil || !stress.Strained {
		return nil, "", err
	}
	cost, err := srd521.WishStressDamage(levels, dice)
	if err != nil || cost == nil {
		return nil, "", err
	}
	h, err := damageAreaCharacter(ctx, tx, campaign, pc.ID, []srd521.DamagePart{{Type: "necrotic", Amount: cost.Total}}, srd521.WishStressPrefix+action.String(), encounter, dice)
	if err != nil {
		return nil, "", err
	}
	return cost, strings.TrimSpace(fmt.Sprintf("deals you %d Necrotic damage (%dd10), past Resistance and Immunity.%s", h.Taken, cost.Level, h.Note)), nil
}

// recoverWishStress ends the strain of Wish when its caster's Long Rest completes. The
// weakness lasts for days, and a Wish lost stays lost.
func recoverWishStress(ctx context.Context, tx pgx.Tx, campaign, actor uuid.UUID, stats []byte) error {
	stress, err := srd521.DecodeWishStress(stats)
	if err != nil || stress == nil || !stress.Strained {
		return err
	}
	return saveWishStress(ctx, tx, campaign, actor, stress.AfterLongRest())
}
