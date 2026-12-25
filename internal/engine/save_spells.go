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

// Banishment, Maze, Divine Word, Contagion, Compulsion, Heat Metal and Calm
// Emotions (SRD 5.2.1 PDF pp. 112, 114, 117, 119, 125, 139 and 148; adapted,
// see Attribution).

// creatureKind is an encounter creature's type from its stat block.
func creatureKind(encounter *combat.Encounter, t game.CohortTarget) string {
	if t.Defense != nil && t.Defense.Type != "" {
		return t.Defense.Type
	}
	return game.ChannelCreatureType(encounter, t.ID)
}

// exile sends a creature to another plane: it leaves the location, and the encounter
// if there is one, alive. Nobody defeated it, so nobody earns experience for it.
func exile(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID, encounter *combat.Encounter) error {
	tag, err := tx.Exec(ctx, `UPDATE npcs SET location_id=NULL,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND alive`, id, campaignID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrActionRefresh
	}
	if encounter != nil {
		encounter.DepartPlane(id)
	}
	return nil
}

// exileBanished sends home an extraplanar creature that Banishment held for the
// whole minute.
func (r *emanationRun) exileBanished(ctx context.Context, encounter *combat.Encounter, id uuid.UUID) error {
	name := actorName(encounter, id)
	if err := exile(ctx, r.tx, r.campaignID, id, encounter); err != nil {
		return err
	}
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("Banishment lasted its whole minute: %s doesn't come back. It is on a plane of its own kind, which the GM chooses.", name))
	return nil
}

// mazeEscape is the turn of a creature lost in Maze: it takes a Study action to
// find the way out, a DC 20 Intelligence (Investigation) check. A success ends
// the spell, and the creature is back in the space it left. A creature that can
// take no action, or follows another spell's command, doesn't try.
func mazeEscape(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, emanation *emanationRun) error {
	foe := encounter.Active()
	i := slices.IndexFunc(encounter.Afflictions, func(a combat.Affliction) bool {
		return a.TargetID == foe.ID && a.Spell == srd521.MazeSpell
	})
	if i < 0 || !encounter.Budget.Action || encounter.Budget.Turned || encounter.Budget.Commanded != "" || foe.IsIncapacitated() || foe.CantTakeActions() {
		return nil
	}
	maze := encounter.Afflictions[i]
	modifier, ok := game.FoeCheckModifier(encounter, foe.ID, "investigation", "int")
	if !ok {
		return nil
	}
	rolled, err := foeStudies(ctx, tx, campaignID, encounter, modifier, srd521.MazeDC, emanation.dice)
	if err != nil {
		return err
	}
	receipt := &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: maze.CastID, Spell: maze.Spell, CreatureID: foe.ID.String(), Creature: foe.Name, Trigger: "action", Success: rolled.Success, SourceIDs: []string{maze.Source}}
	receipt.Reason = foe.Name + " takes a Study action to find the way out of the labyrinth, an Intelligence (Investigation) check, and fails."
	if rolled.Success {
		caster, err := emanation.readAreaCaster(ctx, encounter)
		if err != nil {
			return err
		}
		if c := caster.Build.Casting; c != nil && c.Concentration != nil && c.Concentration.ID == maze.CastID {
			c.Concentration = nil
			if err := saveCaster(ctx, tx, campaignID, caster.ID, &caster.Build, caster.HP); err != nil {
				return err
			}
		}
		encounter.EndAffliction(foe.ID, maze.CastID)
		receipt.Reason = foe.Name + " takes a Study action to find the way out of the labyrinth, an Intelligence (Investigation) check, and escapes. Maze ends, and it is back in the space it left."
	}
	emanation.areaSaves = append(emanation.areaSaves, receipt)
	return nil
}

// confirmDivineWord rolls each chosen creature's Charisma save and applies the
// row of the table its current Hit Points name.
func confirmDivineWord(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	for _, t := range targets {
		actor := encounterActor(encounter, t.ID)
		if t.Kind != "creature" || actor == nil {
			return ErrActionRefresh
		}
		saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "charisma", "none", dc, encounter)
		if err != nil {
			return err
		}
		saved, err := saver.Save.Resolve(dice)
		if err != nil {
			return err
		}
		outcome := saveWord(saved, "charisma") + ": "
		effect := srd521.DivineWordAt(actor.HP)
		switch {
		case saved:
			outcome += "no effect"
		case effect.Dies:
			if err := killCreatureOutright(ctx, tx, campaignID, t.ID, encounter); err != nil {
				return err
			}
			outcome += "it dies"
		case srd521.ForcedHome(creatureKind(encounter, t)):
			if err := exile(ctx, tx, campaignID, t.ID, encounter); err != nil {
				return err
			}
			outcome += "it is forced back to its plane of origin and can't return for 24 hours, short of a Wish"
		default:
			got, err := divineWordConditions(ctx, tx, campaignID, pc.ID, t.ID, encounter, request.ActionID.String(), effect, dice)
			if err != nil {
				return err
			}
			outcome += got
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}

// divineWordConditions gives the creature the conditions of its row, each with
// its own record, and words them.
func divineWordConditions(ctx context.Context, tx pgx.Tx, campaignID, caster, target uuid.UUID, encounter *combat.Encounter, cast string, effect srd521.DivineWordEffect, dice srd521.Dice) (string, error) {
	if len(effect.Conditions) == 0 {
		return "it has more than 50 Hit Points, so the word does nothing to it", nil
	}
	source := srd521.SourceID(srd521.DivineWordSpell)
	var got []string
	for _, condition := range effect.Conditions {
		id := cast + ":" + condition
		instance := srd521.ConditionInstance{ID: srd521.DivineWordSpell + ":" + id, Condition: condition, Source: source}
		applied, err := ApplyConditionInstance(ctx, tx, campaignID, target, encounter, instance, dice)
		if err != nil {
			return "", err
		}
		if !applied.Applied {
			continue
		}
		encounter.StartAffliction(combat.Affliction{CastID: id, Spell: srd521.DivineWordSpell, CasterID: caster, TargetID: target, InstanceID: instance.ID, Source: source}, effect.Seconds/6)
		got = append(got, strings.ToUpper(condition[:1])+condition[1:])
	}
	if len(got) == 0 {
		return "it is immune to what the word does", nil
	}
	return fmt.Sprintf("it is %s for %s", strings.Join(got, ", "), effect.Span), nil
}

// contagionStrikes deals Contagion's damage to a creature that failed its save.
func contagionStrikes(ctx context.Context, tx pgx.Tx, campaignID, target uuid.UUID, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) (*hurt, error) {
	rolls, total, err := srd521.RollContagion(dice)
	if err != nil {
		return nil, err
	}
	r.Dice, r.Total = rolls, total
	return damageAreaTarget(ctx, tx, campaignID, target, false, []srd521.DamagePart{{Type: "necrotic", Amount: total}}, "contagion-"+request.ActionID.String(), encounter, dice)
}

// contagionRepeat counts one repeated save: three successes end the spell,
// three failures hold it for the rest of its 7 days.
func (r *emanationRun) contagionRepeat(encounter *combat.Encounter, a combat.Affliction, receipt *srd521.AreaSaveReceipt, saver *areaSaver, ok bool) {
	record, outcome := encounter.TallyStone(a.TargetID, a.CastID, ok)
	if record == nil {
		return
	}
	word := "fails"
	if ok {
		word = "succeeds on"
	}
	receipt.Reason = fmt.Sprintf("%s %s the repeated Constitution save%s (%d successes, %d failures).", receipt.Creature, word, saver.from(), record.Successes, record.Failures)
	switch outcome {
	case srd521.StoneEnds:
		encounter.EndAffliction(a.TargetID, a.CastID)
		receipt.Reason += " Contagion ends on it."
	case srd521.StonePetrifies:
		encounter.Settle(a.TargetID, a.CastID)
		receipt.Reason += " Contagion now lasts its whole 7 days."
	}
	r.areaSaves = append(r.areaSaves, receipt)
}

// confirmCompulsion names the direction every creature the live cast charms
// moves in on its next turn.
func confirmCompulsion(encounter *combat.Encounter, caster uuid.UUID, choice, cast string, r *srd521.CohortCastReceipt) error {
	where := map[string]string{srd521.CompelAway: "away from you", srd521.CompelToward: "toward you", srd521.CompelAside: "to one side of you"}[choice]
	for i := range encounter.Afflictions {
		a := &encounter.Afflictions[i]
		if a.CastID != cast || a.CasterID != caster || !encounter.Living(a.TargetID) {
			continue
		}
		a.Order = choice
		r.Results = append(r.Results, srd521.CohortResult{TargetID: a.TargetID.String(), Target: actorName(encounter, a.TargetID), Outcome: "must move as far as it can " + where + " on its next turn, then saves again"})
	}
	if len(r.Results) == 0 {
		return ErrActionRefresh
	}
	return nil
}

// aside moves the active creature to one side of the player as far as its
// movement and the declared path allow. The distance between them grows as the
// way across makes it. The step that takes it out of the player's reach waits
// for the player's Opportunity Attack decision; resumed says it was made.
func (r *emanationRun) aside(ctx context.Context, tx pgx.Tx, encounter *combat.Encounter, resumed bool) error {
	npc := encounter.Active().ID
	r.noteSpeed(encounter)
	// Up to the decision the creature is still where its way across began, to the
	// nearest 5 feet, so the way can be taken up from the feet moved.
	from := encounter.GroundTo(npc)
	for activeEncounter(encounter) && encounter.Active().ID == npc {
		kind := combat.EncounterMove
		if srd521.AsideFeet(from, encounter.Budget.Moved+5) > encounter.GroundTo(npc) {
			kind = combat.EncounterRetreat
			if !resumed {
				if offered, err := offerOpportunity(ctx, tx, r.campaignID, encounter, r, true); err != nil || offered {
					return err
				}
			}
		}
		if encounter.Spend(npc, kind) != nil {
			break
		}
		if err := r.stepped(ctx, encounter, srd521.TriggerCreatureEnters); err != nil {
			return err
		}
	}
	return nil
}

// compulsionRepeat is the save a creature repeats once Compulsion has moved it.
// The rest of its turn is its own.
func (r *emanationRun) compulsionRepeat(ctx context.Context, encounter *combat.Encounter) error {
	encounter.Budget.Commanded = ""
	if !activeEncounter(encounter) {
		return nil
	}
	id := encounter.Active().ID
	for _, a := range encounter.Afflictions {
		if a.TargetID == id && a.Spell == srd521.CompulsionSpell {
			a.Ability = "wisdom"
			return r.afflictionRepeat(ctx, encounter, a, false)
		}
	}
	return nil
}

// confirmHeatMetal heats the metal a creature holds or wears, or heats it again:
// the Fire damage first, then the save to let go of a weapon.
func confirmHeatMetal(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, t game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if !activeEncounter(encounter) || encounterActor(encounter, t.ID) == nil {
		return ErrActionRefresh
	}
	effect := combat.TurnEffect{ID: request.ActionID.String(), Kind: combat.TurnEffectHeatMetal, Spell: srd521.HeatMetalSpell, CasterID: pc.ID, TargetID: t.ID, At: combat.TurnStart, Dice: srd521.HeatMetalDice(r.SlotLevel), Choice: plan.Choice, Concentration: true}
	if plan.Choice == srd521.CohortRepeat {
		heated := encounter.HeatedOn(t.ID)
		if heated == nil || encounter.Dropped(t.ID) {
			return ErrActionRefresh
		}
		effect = *heated
	} else {
		encounter.AddTurnEffect(effect, srd521.EncounterRoundsPerMinute)
	}
	metal := strings.TrimSuffix(strings.TrimPrefix(t.Detail, " ("), ")")
	rolls, total, err := srd521.RollCohortDice(effect.Dice, 8, dice)
	if err != nil {
		return err
	}
	r.Dice, r.Total = rolls, total
	h, err := damageAreaTarget(ctx, tx, campaignID, t.ID, false, []srd521.DamagePart{{Type: "fire", Amount: total}}, "heat-metal-"+request.ActionID.String(), encounter, dice)
	if err != nil {
		return err
	}
	outcome := fmt.Sprintf("its %s glows red-hot: it takes %d fire damage%s", metal, h.Taken, h.Note)
	switch {
	case h.Killed:
		encounter.EndTurnEffect(effect.ID, t.ID)
		outcome += " and falls"
	case h.Taken == 0 || !activeEncounter(encounter):
	default:
		dropped, kept := false, "; it can't drop its armor"
		if effect.Choice == srd521.HeatWeapon {
			saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "constitution", "none", dc, encounter)
			if err != nil {
				return err
			}
			held, err := saver.Save.Resolve(dice)
			if err != nil {
				return err
			}
			dropped = !held
			outcome += "; it " + saveWord(held, "constitution")
			kept = " and keeps hold"
		}
		if dropped {
			encounter.Drop(t.ID, true)
			outcome += " and drops the weapon until its turn starts"
		} else {
			encounter.AddTurnEffect(combat.TurnEffect{ID: effect.ID + ":seared", Kind: combat.TurnEffectSeared, Spell: srd521.HeatMetalSpell, CasterID: pc.ID, TargetID: t.ID}, 1)
			outcome += kept + ": Disadvantage on its attack rolls and ability checks until the start of your next turn"
		}
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome, HPBefore: h.HPBefore, HPAfter: h.HPAfter})
	return nil
}

// pickUp gives a creature that dropped the red-hot weapon its weapon back as
// its turn starts.
func (r *emanationRun) pickUp(encounter *combat.Encounter, id uuid.UUID) {
	if !encounter.Dropped(id) || encounter.Away(id) || encounter.Active().IsIncapacitated() {
		return
	}
	encounter.Drop(id, false)
	r.areaNotes = append(r.areaNotes, fmt.Sprintf("%s picks its red-hot weapon up again.", actorName(encounter, id)))
}

// confirmCalm resolves Calm Emotions. A creature on the caster's side chooses to
// fail, and each Humanoid foe in the ruled sphere saves. The caster chose for
// each creature whether it is immune to Charmed and Frightened or stands down.
func confirmCalm(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, targets []game.CohortTarget, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) error {
	if !activeEncounter(encounter) {
		return ErrActionRefresh
	}
	cast, ruling := request.ActionID.String(), game.AreaRuling{}
	if plan.Choice != srd521.CalmWard {
		if plan.Area == nil {
			return ErrActionRefresh
		}
		targets, ruling = plan.Area.Creatures, plan.Area.Ruling
	}
	calm := func(t game.CohortTarget, ours bool) string {
		if ruling.Calms(t.ID, ours) {
			encounter.AddTurnEffect(combat.TurnEffect{ID: cast, Kind: combat.TurnEffectCalm, Spell: srd521.CalmEmotionsSpell, CasterID: pc.ID, TargetID: t.ID, Concentration: true}, srd521.EncounterRoundsPerMinute)
			return "immune to the Charmed and Frightened conditions while you concentrate, for up to 1 minute; ones already held are suppressed"
		}
		if t.ID == pc.ID {
			return "Indifferent while you concentrate, for up to 1 minute: how you show it is yours to decide"
		}
		encounter.StartAffliction(combat.Affliction{CastID: cast, Spell: srd521.CalmEmotionsSpell, CasterID: pc.ID, TargetID: t.ID, Source: srd521.SourceID(srd521.CalmEmotionsSpell), DC: dc, DamageEnds: true, Concentration: true, Order: srd521.CalmIndifferent}, srd521.EncounterRoundsPerMinute)
		return "Indifferent and stands down while you concentrate, for up to 1 minute, until it takes damage or sees an ally take damage"
	}
	for _, t := range targets {
		actor := encounterActor(encounter, t.ID)
		if actor == nil {
			return ErrActionRefresh
		}
		outcome := ""
		switch {
		case actor.Ally && creatureKind(encounter, t) != "humanoid":
			outcome = "is not a Humanoid: the spell doesn't reach it"
		case actor.Player || actor.Ally:
			outcome = "chooses to fail the Charisma save: " + calm(t, true)
		case t.Defense == nil || t.Defense.Humanoid == nil:
			return ErrActionRefresh
		case !*t.Defense.Humanoid:
			outcome = srd521.InvalidTargetOutcome(saveWord(true, "charisma")+": the spell has no effect on it", true)
		default:
			saver, err := saverFor(ctx, tx, campaignID, pc.ID, pc.CurrentLocationID, t.ID, "charisma", "none", dc, encounter)
			if err != nil {
				return err
			}
			saved, err := saver.Save.Resolve(dice)
			if err != nil {
				return err
			}
			outcome = saveWord(saved, "charisma") + ": no effect"
			if !saved {
				outcome = saveWord(false, "charisma") + ": it is " + calm(t, false)
			}
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome})
	}
	return nil
}
