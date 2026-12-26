package engine

import (
	"context"
	"errors"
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

// confirmAreaMove moves a live area to where it was ruled to go. Whoever it moves onto
// saves at once; the others there save when they end a turn in it.
func confirmAreaMove(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, plan *game.CohortPlan, encounter *combat.Encounter, request PreparedAction, r *srd521.CohortCastReceipt, dice srd521.Dice) error {
	area, ok := srd521.AreaSpellByID(plan.Spell.ID)
	if !ok || plan.Area == nil || r.Before == nil {
		return ErrActionRefresh
	}
	if err := game.MoveArea(ctx, tx, campaign, pc, plan.Spell.ID, plan.Area.Ruling); err != nil {
		return err
	}
	var zone *combat.SpellZone
	if activeEncounter(encounter) && encounter.Zone != nil && encounter.Zone.CastID == r.Before.ID {
		zone = encounter.Zone
		zone.Members = ruledMembers(encounter, plan.Spell.ID, plan.Area.Ruling)
	}
	move, _ := srd521.AreaMoveOf(plan.Spell.ID)
	if zone != nil && move.Casting == "" {
		zone.PackMoved = turnKey(encounter)
	}
	outcome := "the beam moves up to 60 feet; in it now: "
	switch plan.Spell.ID {
	case srd521.GustOfWindSpell:
		return blowsAlong(ctx, tx, campaign, "the wind turns and blows along another Line from you", plan.Area, r, dice)
	case srd521.ConjureCelestialSpell:
		outcome = "the pillar of light moves up to 30 feet; in it now: "
	case srd521.ConjureAnimalsSpell:
		outcome = "the pack moves up to 30 feet; within 10 feet of it now: "
	case srd521.FlamingSphereSpell:
		outcome = "the sphere rolls up to 30 feet; within 5 feet of it now: "
		if len(plan.Struck) > 0 {
			outcome = "the sphere rolls into " + plan.Struck[0].Name + " and stops there; within 5 feet of it now: "
		}
	}
	r.Results = append(r.Results, srd521.CohortResult{Target: plan.Spell.Label, Outcome: outcome + plan.Area.Names()})
	if zone != nil && move.Catches {
		if zone.Saved == nil {
			zone.Saved = map[string]string{}
		}
		// A creature saves against the beam once a turn. The sphere's ram is a save of its own.
		for _, t := range plan.Struck {
			zone.Saved[t.ID.String()] = turnKey(encounter)
			zone.Bound = slices.DeleteFunc(zone.Bound, func(id uuid.UUID) bool { return id == t.ID })
		}
	}
	// The area strikes whoever it moved onto as any other area spell does.
	struck, ruled := *plan, *plan.Area
	ruled.Creatures, struck.Area, area.Waits = plan.Struck, &ruled, false
	if plan.Spell.ID == srd521.ConjureCelestialSpell {
		return shineLights(ctx, tx, campaign, pc, sheet, &struck, area, encounter, request, r, dice)
	}
	if len(plan.Struck) == 0 {
		area.Damage = nil
	}
	return confirmArea(ctx, tx, campaign, pc, &struck, area, encounter, request, r, srd521.SpellSaveDC(sheet), 0, dice)
}

// trueForm gives a creature that has shape-shifted its true form back, as a failed save
// against Moonbeam does. It reports whether the creature had shape-shifted.
func trueForm(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, encounter *combat.Encounter) (bool, error) {
	saved, err := game.ReadShifted(ctx, tx, campaign)
	if err != nil {
		return false, err
	}
	was := slices.ContainsFunc(saved, func(s game.Shifted) bool { return s.ID == id })
	if was {
		if err := db.ReleasePolymorph(ctx, tx, campaign, id); err != nil {
			return false, err
		}
		if err := settleShapes(ctx, tx, campaign, encounter); err != nil {
			return false, err
		}
	}
	own, err := ownForm(ctx, tx, campaign, id)
	if err != nil {
		return false, err
	}
	var actor *combat.EncounterActor
	if activeEncounter(encounter) {
		own = encounter.Unshift(id) || own
		actor = encounterActor(encounter, id)
	}
	was = was || own
	var stats []byte
	err = tx.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, id, campaign).Scan(&stats)
	if errors.Is(err, pgx.ErrNoRows) {
		return was, nil
	}
	if err != nil {
		return false, err
	}
	beast, err := endWildShapeOnIncapacitated(ctx, tx, campaign, id, stats, actor)
	if err != nil {
		return false, err
	}
	now, err := damageClock(ctx, tx, campaign, encounter)
	if err != nil {
		return false, err
	}
	mist, err := endMist(ctx, tx, campaign, id, now, encounter)
	return was || beast != "" || mist, err
}

// sphereOutcome tells of a new Flaming Sphere.
func sphereOutcome(plan *game.CohortPlan) string {
	return fmt.Sprintf("a 5-foot-diameter sphere of fire appears in the ruled unoccupied space for up to 1 minute, with Bright Light for %d feet and Dim Light for %d feet more. A creature that ends its turn within %d feet of it makes a Dexterity save; ruled that near: %s",
		srd521.FlamingSphereBright, srd521.FlamingSphereBright, srd521.FlamingSphereReach, plan.Area.Names())
}
