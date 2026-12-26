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
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// globe is a Freezing Sphere that explodes now.
type globe struct {
	cast     string
	caster   uuid.UUID
	dc       int
	swimming []uuid.UUID
}

// freezes turns the water that the globe strikes to ice, which holds whoever swims on the
// surface. Outside a fight nothing but the story keeps a creature there.
func (g globe) freezes(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) ([]srd521.CohortResult, error) {
	results := []srd521.CohortResult{{Target: "Freezing Sphere", Outcome: fmt.Sprintf("the water freezes 6 inches deep over a %d-foot square, for 1 minute", srd521.IceFeet)}}
	who := &quake{tx: tx, campaign: campaign, encounter: encounter}
	for _, id := range g.swimming {
		v, err := who.victim(ctx, id)
		if err != nil {
			return nil, err
		}
		if v == nil {
			continue
		}
		free := fmt.Sprintf("until it makes a DC %d Strength (Athletics) check as an action, or the ice is gone", g.dc)
		outcome := "is trapped in the ice " + free
		if activeEncounter(encounter) && encounterActor(encounter, id) != nil {
			ice := srd521.Iced(g.cast, g.dc)
			held, err := ApplyConditionInstance(ctx, tx, campaign, id, encounter, ice, dice)
			if err != nil {
				return nil, err
			}
			outcome = "gets clear of the ice: it can't be Restrained"
			if held.Applied {
				encounter.StartAffliction(combat.Affliction{CastID: g.cast, Spell: srd521.FreezingSphereSpell, CasterID: g.caster, TargetID: id, InstanceID: ice.ID, Source: ice.Source}, srd521.IceSeconds/6)
				if encounter.Active().ID == id {
					encounter.StopIfPinned()
				}
				outcome = "is trapped in the ice, Restrained " + free
			}
		}
		results = append(results, srd521.CohortResult{TargetID: id.String(), Target: v.name, Outcome: outcome})
	}
	return results, nil
}

// globeBurst is what a held globe did as it exploded.
type globeBurst struct {
	dice  int
	rolls []int
	total int
	hits  []beadHit
	ice   []srd521.CohortResult
}

func (b globeBurst) damage() string {
	return fmt.Sprintf("%dd6 cold damage, %d in all", b.dice, b.total)
}

// burstGlobe explodes a held globe around the creatures of a ruled area.
func burstGlobe(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, location *uuid.UUID, held srd521.HeldGlobe, where game.AreaRuling, encounter *combat.Encounter, dice srd521.Dice) (globeBurst, error) {
	out := globeBurst{dice: srd521.GlobeDice(held.SlotLevel)}
	blast := beadBlast{spell: srd521.FreezingSphereSpell, castID: held.CastID, caster: caster, location: location, dc: held.DC, dice: out.dice, damage: "cold"}
	var targets []beadTarget
	for _, id := range where.Creatures {
		targets = append(targets, beadTarget{id, "none"})
	}
	var err error
	if out.hits, out.rolls, out.total, err = blast.explode(ctx, tx, campaign, encounter, targets, dice); err != nil || !where.Water {
		return out, err
	}
	out.ice, err = globe{cast: held.CastID, caster: caster, dc: held.DC, swimming: where.Swimming}.freezes(ctx, tx, campaign, encounter, dice)
	return out, err
}

// confirmGlobe leaves the globe of a new cast in its caster's hand, or plays what the
// caster does with it then.
func confirmGlobe(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, plan *game.CohortPlan, first game.CohortTarget, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	result := func(id uuid.UUID, name, outcome string) {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: id.String(), Target: name, Outcome: outcome})
	}
	held := srd521.HeldGlobeOf(build)
	if held == nil || pc.CurrentLocationID == nil {
		return ErrActionRefresh
	}
	if plan.Choice == srd521.HoldGlobe {
		result(pc.ID, pc.Name, "holds the globe back. Unthrown, it explodes in 1 minute, wherever it is then")
		return nil
	}
	if plan.Globe == nil || plan.Globe.Globe.CastID != held.CastID {
		return ErrActionRefresh
	}
	place := pc.CurrentLocationID.String()
	switch plan.Choice {
	case srd521.GiveGlobe:
		held.PassTo(first.ID.String(), first.Name, place)
		result(first.ID, first.Name, "takes the globe")
	case srd521.DropGlobe:
		held.PassTo("", "", place)
		result(pc.ID, pc.Name, "sets the globe down, and it doesn't shatter")
	case srd521.TakeGlobe:
		held.PassTo(pc.ID.String(), pc.Name, place)
		result(pc.ID, pc.Name, "has the globe again")
	case srd521.ThrowGlobe:
		if plan.Area == nil {
			return ErrActionRefresh
		}
		if plan.Globe.Ordered {
			order, err := json.Marshal(plan.Area.Ruling)
			if err != nil || !activeEncounter(encounter) {
				return ErrActionRefresh
			}
			held.Order, held.OrderedIn = order, encounter.ID.String()
			result(plan.Globe.By, plan.Globe.ByName, "throws the globe on its next turn")
			return saveCaster(ctx, tx, campaign, pc.ID, build, pc.HP)
		}
		thrown := *held
		if err := loseGlobe(ctx, tx, campaign, pc.ID); err != nil {
			return err
		}
		burst, err := burstGlobe(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, thrown, plan.Area.Ruling, encounter, dice)
		if err != nil {
			return err
		}
		r.Dice, r.Total = append(r.Dice, burst.rolls...), r.Total+burst.total
		result(uuid.Nil, plan.Spell.Label, "the globe shatters: "+burst.damage())
		for _, h := range burst.hits {
			r.Results = append(r.Results, srd521.CohortResult{TargetID: h.id.String(), Target: h.name, Outcome: h.outcome, HPBefore: h.hurt.HPBefore, HPAfter: h.hurt.HPAfter})
		}
		r.Results = append(r.Results, burst.ice...)
		return nil
	default:
		return ErrActionRefresh
	}
	if err := saveCaster(ctx, tx, campaign, pc.ID, build, pc.HP); err != nil {
		return err
	}
	return game.ForgetGlobeRulings(ctx, tx, campaign, pc.ID)
}

// loseGlobe takes an exploding globe from its caster's stats.
func loseGlobe(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID) error {
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=stats #- '{srd521,casting,spell_cohort,globe}',updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, caster); err != nil {
		return err
	}
	return game.ForgetGlobeRulings(ctx, tx, campaign, caster)
}

// empowered adds what the caster's features add to a damage roll made after the cast.
func (c *areaCaster) empowered(spell string, dice srd521.Dice) (srd521.Dice, error) {
	sheet, err := srd521.Project(c.Stats, c.Level, c.HP, c.MaxHP, c.XP)
	if err != nil {
		return nil, ErrActionRefresh
	}
	contract, _ := srd521.CohortSpellByID(spell)
	return srd521.PowerSpell(&c.Build, sheet, contract, nil, false, dice), nil
}

// allyThrows has the active ally throw the globe where the caster told it to, as its
// action. The creatures around that place are the ones the GM named at the order.
func (r *emanationRun) allyThrows(ctx context.Context, encounter *combat.Encounter) (bool, error) {
	ally := encounter.Active()
	if !encounter.Budget.Action {
		return false, nil
	}
	caster, err := r.readAreaCaster(ctx, encounter)
	if err != nil {
		return false, err
	}
	now, err := r.now(ctx, encounter)
	if err != nil {
		return false, err
	}
	held := srd521.HeldGlobeOf(&caster.Build)
	if !held.Live(now) || held.Holder != ally.ID.String() || held.OrderedIn != encounter.ID.String() {
		return false, nil
	}
	var where game.AreaRuling
	if json.Unmarshal(held.Order, &where) != nil || caster.Location == nil || where.Location != *caster.Location {
		return false, nil
	}
	encounter.Budget.Action = false
	return true, r.burst(ctx, encounter, caster, *held, where, ally.Name+" throws the globe of Freezing Sphere, and it shatters")
}

// globeTimesOut explodes a globe that nobody threw within its minute.
func (r *emanationRun) globeTimesOut(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, held srd521.HeldGlobe) error {
	ids, here, err := game.GlobeVictims(ctx, r.tx, r.campaignID, caster.ID, held, encounter)
	if err != nil {
		return err
	}
	if !here {
		r.areaNotes = append(r.areaNotes, "The globe of Freezing Sphere explodes where you left it.")
		return loseGlobe(ctx, r.tx, r.campaignID, caster.ID)
	}
	return r.burst(ctx, encounter, caster, held, game.AreaRuling{Creatures: ids}, "The globe of Freezing Sphere explodes: its minute is over")
}

// burst explodes a held globe in a fight and tells what it did.
func (r *emanationRun) burst(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, held srd521.HeldGlobe, where game.AreaRuling, opening string) error {
	dice, err := caster.empowered(srd521.FreezingSphereSpell, r.dice)
	if err != nil {
		return err
	}
	if err := loseGlobe(ctx, r.tx, r.campaignID, caster.ID); err != nil {
		return err
	}
	burst, err := burstGlobe(ctx, r.tx, r.campaignID, caster.ID, caster.Location, held, where, encounter, dice)
	if err != nil {
		return err
	}
	note := opening + ". It deals " + burst.damage() + "."
	if len(burst.hits) == 0 {
		note += " Nobody in this fight is within 60 feet of it."
	}
	r.areaNotes = append(r.areaNotes, note)
	for _, h := range burst.hits {
		r.areaSaves = append(r.areaSaves, &srd521.AreaSaveReceipt{RulesVersion: "srd-5.2.1", CastID: held.CastID, Spell: srd521.FreezingSphereSpell, CreatureID: h.id.String(), Creature: h.name, Trigger: srd521.GlobeExplodes,
			Success: h.ok, Dice: burst.rolls, Damage: h.hurt.Taken, Reason: h.name + " " + h.outcome + ".", SourceIDs: []string{srd521.SourceID(srd521.FreezingSphereSpell)}})
	}
	for _, i := range burst.ice {
		r.areaNotes = append(r.areaNotes, i.Target+": "+i.Outcome+".")
	}
	return nil
}

// settleGlobes explodes, outside a fight, each globe that nobody threw within its minute.
// Whom it reaches is known only as far as the GM said how far everyone is.
func settleGlobes(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, dice srd521.Dice) (string, error) {
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return "", err
	}
	rows, err := tx.Query(ctx, `SELECT id FROM player_characters WHERE campaign_id=$1 AND (stats#>>'{srd521,casting,spell_cohort,globe,expires_at}')::int<=$2 ORDER BY id`, campaign, now)
	if err != nil {
		return "", fmt.Errorf("read the held globes: %w", err)
	}
	casters, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return "", err
	}
	told := ""
	for _, id := range casters {
		caster, err := loadAreaCaster(ctx, tx, campaign, id)
		if err != nil {
			return "", err
		}
		held := srd521.HeldGlobeOf(&caster.Build)
		if held == nil {
			return "", ErrActionRefresh
		}
		ids, here, err := game.GlobeVictims(ctx, tx, campaign, id, *held, nil)
		if err != nil {
			return "", err
		}
		powered, err := caster.empowered(srd521.FreezingSphereSpell, dice)
		if err != nil {
			return "", err
		}
		if err := loseGlobe(ctx, tx, campaign, id); err != nil {
			return "", err
		}
		if !here {
			told += " The globe of Freezing Sphere explodes where its caster left it."
			continue
		}
		burst, err := burstGlobe(ctx, tx, campaign, id, caster.Location, *held, game.AreaRuling{Creatures: ids}, nil, powered)
		if err != nil {
			return "", err
		}
		told += " The globe of Freezing Sphere explodes: its minute is over. It deals " + burst.damage() + "."
		for _, h := range burst.hits {
			told += " " + h.name + " " + h.outcome + "."
		}
	}
	return told, nil
}

// explodeGlobes is settleGlobes after a story tool, which can let time pass. The note goes
// to the storyteller with the tool's result.
func (e *Engine) explodeGlobes(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, result *tools.ToolResult) error {
	encounter, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil || activeEncounter(encounter) {
		return err
	}
	var dice srd521.Dice = actionDice{}
	if e.actionDice != nil {
		dice = e.actionDice
	}
	told, err := settleGlobes(ctx, tx, campaign, dice)
	if err != nil || told == "" {
		return err
	}
	souls, err := settleHosts(ctx, tx, campaign, nil, uuid.Nil, nil, false, dice)
	if err != nil {
		return err
	}
	told += souls
	if result.Data == nil {
		result.Data = map[string]any{}
	}
	result.Data["freezing_sphere"] = strings.TrimSpace(told)
	return nil
}
