package engine

import (
	"context"
	"encoding/json"
	"errors"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (e *Engine) DeclareFlamingSphere(ctx context.Context, campaign, owner uuid.UUID, r game.FlamingSphereRuling) error {
	if owner == uuid.Nil {
		return ErrRulingNotFound
	}
	if r.RulingID != uuid.Nil {
		return RulingRefusal{Reason: "Sphere ruling ID is server-owned."}
	}
	if err := r.Validate(); err != nil {
		return RulingRefusal{Reason: err.Error()}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, r.Actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	enc, err := game.ReadEncounter(ctx, tx, campaign)
	if err != nil {
		return err
	}
	objects, targets, err := game.FlamingSphereFacts(ctx, tx, c, pc, true)
	if err != nil {
		return err
	}
	now, err := game.ReadSpellClock(ctx, tx, campaign)
	if err != nil {
		return err
	}
	pose := game.FlamingSpherePose(pc, enc, objects, targets, now)
	if c.Status != domain.CampaignStatusActive || c.RulesVersion != domain.RulesVersionSRD521 || pose == "" || r.Revision != game.FlamingSphereRevision(pc, pose) {
		return RulingRefusal{Reason: "Refresh the actual stationary sphere placement.", Conflict: true}
	}
	r.Revision = pose
	if _, err := game.MatchFlamingSphere(r, pc, pose, objects, targets); err != nil {
		return RulingRefusal{Reason: err.Error()}
	}
	r.RulingID = uuid.New()
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_flaming_sphere_ruling}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, pc.ID, campaign)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrRulingNotFound
	}
	return recordRuling(ctx, tx, campaign, "gm_flaming_sphere", map[string]any{"receipt_id": r.RulingID, "fingerprint": game.FlamingSphereFingerprint(r)}, "GM confirmed a known unoccupied ground placement and point-relative light facts.")
}
func confirmFlamingSphere(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.CohortPlan, req PreparedAction, r *srd521.CohortCastReceipt) error {
	plan := p.FlamingSphere
	if plan == nil || r.After == nil || r.After.ID != req.ActionID.String() || r.After.Spell != srd521.FlamingSphereSpell || r.After.ExpiresAt-r.After.StartedAt != srd521.FlamingSphereSeconds || pc.CurrentLocationID == nil || plan.Ruling.Location != *pc.CurrentLocationID {
		return ErrActionRefresh
	}
	m := game.FlamingSphereMark{RulingID: plan.Ruling.RulingID, Distance: *plan.Ruling.Distance, Cast: req.ActionID, Actor: pc.ID, Location: plan.Ruling.Location, Start: r.After.StartedAt, End: r.After.ExpiresAt, Lights: plan.Lights}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if err := guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2", campaign, pc.ID, srd521.FlamingSphereKey, raw); err != nil {
		return err
	}
	r.FlamingSphere = &srd521.FlamingSphereCastReceipt{Cast: req.ActionID, Diameter: srd521.FlamingSphereDiameter, Bright: srd521.FlamingSphereBright, Dim: srd521.FlamingSphereDim, Expires: m.End, Digest: m.Digest()}
	r.Results = append(r.Results, srd521.CohortResult{Target: "Ruled unoccupied ground space", Outcome: "A five-foot-diameter sphere sheds Bright Light 20 feet and Dim Light 20 feet farther for up to one minute of Concentration. Placement causes no damage."})
	started, err := ignite(ctx, tx, campaign, req, plan.Contacts)
	if err != nil {
		return err
	}
	for _, o := range started {
		r.Results = append(r.Results, srd521.CohortResult{TargetID: o.ID.String(), Target: o.Name, Outcome: "starts burning"})
	}
	return nil
}
