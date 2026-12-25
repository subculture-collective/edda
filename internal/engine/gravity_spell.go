package engine

import (
	"context"
	"encoding/json"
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

// applyReverse turns gravity around as Reverse Gravity is cast: whoever can grab something
// fixed makes a saving throw to hold on, and everyone else in the area falls up to its top.
// It returns the creatures that hold on.
func applyReverse(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, area srd521.AreaSpell, ruled *game.CohortArea, encounter *combat.Encounter, r *srd521.CohortCastReceipt, dc int, dice srd521.Dice) ([]uuid.UUID, error) {
	if ruled.Ruling.Top == nil {
		return nil, ErrActionRefresh
	}
	top := *ruled.Ruling.Top
	r.Results = append(r.Results, srd521.CohortResult{Target: "Reverse Gravity", Outcome: fmt.Sprintf("gravity turns around in the ruled 50-foot-radius, 100-foot-high Cylinder while you concentrate; loose objects fall up there too, and everything falls back down when the spell ends; ruled in it: %s", ruled.Names())})
	if activeEncounter(encounter) {
		// Whoever an earlier spell of yours held up comes down first.
		freed, err := letGo(ctx, tx, campaign, encounter, dice)
		if err != nil {
			return nil, err
		}
		falls, err := settleFalls(ctx, tx, campaign, encounter, dice)
		if err != nil {
			return nil, err
		}
		r.Results = append(append(r.Results, freed...), falls...)
	}
	holding := []uuid.UUID{}
	for _, t := range ruled.Creatures {
		character := t.Kind != "creature"
		if a := encounterActor(encounter, t.ID); a != nil && a.HP <= 0 && !character {
			continue
		}
		outcome := ""
		if slices.Contains(ruled.Ruling.Near, t.ID) {
			saved, says, err := savesWith(ctx, tx, campaign, pc.ID, pc.CurrentLocationID, t.ID, area.Ability, dc, encounter, dice)
			if err != nil {
				return nil, err
			}
			if saved {
				holding = append(holding, t.ID)
				r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: says + " and holds on to something fixed"})
				continue
			}
			outcome = says + " and "
		}
		falls, err := fallsUp(ctx, tx, campaign, t.ID, character, top, encounter, dice)
		if err != nil {
			return nil, err
		}
		r.Results = append(r.Results, srd521.CohortResult{TargetID: t.ID.String(), Target: t.Name, Outcome: outcome + falls})
	}
	return holding, nil
}

// fallsUp has creature id fall up to the top of Reverse Gravity, where it strikes a ceiling
// or hangs in the air.
func fallsUp(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, player bool, top int, encounter *combat.Encounter, dice srd521.Dice) (string, error) {
	feet := top
	if activeEncounter(encounter) {
		if feet = top - encounter.HeightOf(id); feet <= 0 {
			return "is at the top already", nil
		}
		encounter.Raise(id, top)
	}
	if top >= srd521.ReverseGravityHeight {
		return fmt.Sprintf("falls %d feet up and hangs there in the air", feet), nil
	}
	hurt, err := landsHard(ctx, tx, campaign, id, player, feet, "rise-", encounter, dice)
	return fmt.Sprintf("falls %d feet up to the ceiling", feet) + hurt, err
}

// entersReversal has a creature that comes into Reverse Gravity try to hold on to something
// fixed, when it can reach one.
func (r *emanationRun) entersReversal(ctx context.Context, encounter *combat.Encounter, caster *areaCaster, zone *combat.SpellZone, actor *combat.EncounterActor) error {
	if !slices.Contains(zone.Near, actor.ID) || slices.Contains(zone.Spared, actor.ID) {
		return nil
	}
	dc, err := caster.zoneDC(zone)
	if err != nil {
		return err
	}
	saved, says, err := savesWith(ctx, r.tx, r.campaignID, caster.ID, caster.Location, actor.ID, "dexterity", dc, encounter, r.dice)
	if err != nil {
		return err
	}
	note := actor.Name + " comes into your Reverse Gravity, " + says
	if saved {
		note += " and holds on to something fixed"
		zone.Spared = append(slices.Clone(zone.Spared), actor.ID)
		if err := game.SaveGravityHolds(ctx, r.tx, r.campaignID, caster.ID, zone.CastID, zone.Spared); err != nil {
			return err
		}
	}
	r.areaNotes = append(r.areaNotes, note+".")
	return nil
}

// leaveReversal forgets that those who left Reverse Gravity held on to something in it.
func (r *emanationRun) leaveReversal(ctx context.Context, caster *areaCaster, zone *combat.SpellZone, left []uuid.UUID) error {
	gone := func(id uuid.UUID) bool { return slices.Contains(left, id) }
	if !slices.ContainsFunc(zone.Spared, gone) {
		return nil
	}
	zone.Spared = slices.DeleteFunc(slices.Clone(zone.Spared), gone)
	return game.SaveGravityHolds(ctx, r.tx, r.campaignID, caster.ID, zone.CastID, zone.Spared)
}

// gravityReturns has whoever the caster's Reverse Gravity held up outside a fight fall back
// down when they end it. It returns what to tell and the caster's Hit Points.
func gravityReturns(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, cast *srd521.AreaCast, now int, dice srd521.Dice) (string, int, error) {
	told := ""
	ids, feet := game.GravityFalls(pc.Stats, pc.CurrentLocationID, cast)
	for _, id := range ids {
		name, player, falls, err := fallsFreely(ctx, tx, campaign, id, now)
		if err != nil {
			return "", 0, err
		}
		if !falls {
			continue
		}
		hurt, err := landsHard(ctx, tx, campaign, id, player, feet, "fall-"+cast.CastID+"-", nil, dice)
		if err != nil {
			return "", 0, err
		}
		told += fmt.Sprintf(" %s falls %d feet%s.", name, feet, strings.TrimSuffix(hurt, "."))
	}
	var hp int
	err := tx.QueryRow(ctx, `SELECT hp FROM player_characters WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign).Scan(&hp)
	return told, hp, err
}

// fallsFreely reads creature id outside a fight: it falls when it is alive and doesn't fly.
func fallsFreely(ctx context.Context, tx pgx.Tx, campaign, id uuid.UUID, now int) (name string, player, falls bool, err error) {
	var stats []byte
	err = tx.QueryRow(ctx, `SELECT name,stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, id, campaign).Scan(&name, &stats)
	if err == nil {
		sheet, err := playerSheet(ctx, tx, campaign, id)
		if err != nil {
			return "", true, false, err
		}
		flight, _, err := flightFeet(ctx, tx, campaign, id, sheet, stats, now)
		return name, true, flight == 0, err
	}
	if err != pgx.ErrNoRows {
		return "", false, false, err
	}
	var hp int
	var target json.RawMessage
	if err = tx.QueryRow(ctx, `SELECT name,COALESCE(hp,0),properties->'srd521_target' FROM npcs WHERE id=$1 AND campaign_id=$2 AND alive`, id, campaign).Scan(&name, &hp, &target); err != nil {
		if err == pgx.ErrNoRows {
			err = nil
		}
		return "", false, false, err
	}
	block, err := game.RosterBlock(target)
	if err != nil {
		return "", false, false, err
	}
	return name, false, hp > 0 && (block == nil || block.Speeds["fly"] == 0), nil
}
