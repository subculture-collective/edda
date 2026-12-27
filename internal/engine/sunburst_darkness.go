package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// DeclareSunburstOverlap is owner authority for current exact source centers,
// not a client-selected spell ending. It consumes no time, slots or dice.
func (e *Engine) DeclareSunburstOverlap(ctx context.Context, campaign, owner uuid.UUID, d game.SunburstOverlapDeclaration) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if !d.Valid() {
		return RulingRefusal{Reason: "Choose actual actor, scene, current source revision and measured center separation."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, d.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if c.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.CurrentLocationID == nil || *pc.CurrentLocationID != d.Location {
		return ErrRulingNotFound
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	source, _, err := game.SunburstCurrentDarkness(ctx, tx, campaign, pc, enc, now)
	if err != nil {
		return err
	}
	if source == nil || source.Revision != d.Revision {
		return RulingRefusal{Reason: "Refresh the exact current Sunburst and Darkness source areas before ruling.", Conflict: true}
	}
	if *d.Centers < source.MinCenters || *d.Centers > source.MaxCenters {
		return RulingRefusal{Reason: "Measured center separation conflicts with the current two source distances."}
	}
	r := game.SunburstOverlap{SunburstOverlapDeclaration: d, ID: uuid.New(), CastID: source.CastID, SourceSlot: source.Slot}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, `UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2`, campaign, pc.ID, game.SunburstOverlapKey, raw); err != nil {
		return err
	}
	return recordRuling(ctx, tx, campaign, game.SunburstOverlapTool, r, fmt.Sprintf("GM ruling: the current Sunburst and own spell-created Darkness centers are %d feet apart. No spell cast or removed.", *d.Centers))
}

// endSunburstDarkness consumes only the exact fully contained source. The
// cast itself already spent the Sunburst slot. It does not call general
// concentration-ending effects or remove nonspell light/other zones.
func endSunburstDarkness(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, plan *game.CohortPlan, e *combat.Encounter, r *srd521.CohortCastReceipt) error {
	overlap := plan.SunburstOverlap
	if overlap == nil {
		return nil
	}
	if overlap.Centers == nil || !activeEncounter(e) || e.Zone == nil || e.Zone.Spell != srd521.DarknessSpell || e.Zone.CasterID != pc.ID || e.Zone.CastID != overlap.CastID || e.Zone.Slot != overlap.SourceSlot || r.After == nil || r.After.Spell != srd521.DarknessSpell || r.After.ID != overlap.CastID {
		return ErrActionRefresh
	}
	switch srd521.SunburstDarknessRelation(*overlap.Centers) {
	case "disjoint":
		r.Results = append(r.Results, srd521.CohortResult{Target: "Sunburst", Outcome: "The measured Darkness sphere is outside the burst; that spell remains."})
		return nil
	case "contained":
	default:
		return ErrActionRefresh
	}
	if err := removeOwnDarkness(ctx, tx, campaign, pc.ID, overlap.CastID, game.SunburstOverlapKey); err != nil {
		return err
	}
	endZone(e)
	r.After = nil
	r.SourceIDs = append(r.SourceIDs, srd521.SourceID(srd521.DarknessSpell))
	r.Results = append(r.Results, srd521.CohortResult{Target: "Sunburst", Outcome: fmt.Sprintf("The fully contained spell-created Darkness ends (original slot %d, no spell-level cap). Nonspell darkness and unrelated effects are unchanged.", overlap.SourceSlot)})
	return nil
}

// removeOwnDarkness drops the caster's saved Darkness concentration and its
// area, and any ruling under drop. Guard both against the exact cast; the
// casting saved its costs first, so unrelated fields and condition instances
// are preserved.
func removeOwnDarkness(ctx context.Context, tx pgx.Tx, campaign, caster uuid.UUID, cast, drop string) error {
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=((stats #- ARRAY['srd521','casting','concentration']::text[]) #- ARRAY['srd521','casting','spell_cohort','area']::text[]) - $4::text,updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3 AND stats#>>'{srd521,casting,concentration,spell}'='darkness' AND stats#>>'{srd521,casting,spell_cohort,area,cast_id}'=$3`, campaign, caster, cast, drop); err != nil {
		return fmt.Errorf("end current source Darkness: %w", err)
	}
	return nil
}
