package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// RegisterCircleFloor records the GM's privately attested, actual fixed floor.
// Only a separate, new survey can attest an already-existing world sigil.
func (e *Engine) RegisterCircleFloor(ctx context.Context, campaign, owner, actor uuid.UUID, revision time.Time, d srd521.CircleFloorDeclaration) (*srd521.CircleFloor, error) {
	if owner == uuid.Nil || actor == uuid.Nil || revision.IsZero() || !d.Valid() {
		return nil, RulingRefusal{Reason: "An exact current character revision and a solid ground survey are required."}
	}
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return nil, err
	}
	defer done()
	c, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CampaignStatusActive || !circleAuthorEligible(pc) ||
		*pc.CurrentLocationID != d.Scene || !pc.UpdatedAt.Equal(revision) {
		return nil, ErrRulingNotFound
	}
	name, _, err := game.CircleLocation(ctx, tx, campaign, d.Scene, true)
	if err != nil {
		return nil, err
	}
	if name == "" {
		return nil, ErrRulingNotFound
	}
	now, known, err := game.CircleClock(ctx, tx, campaign, true)
	if err != nil {
		return nil, err
	}
	if !known {
		return nil, RulingRefusal{Reason: "The actual campaign calendar must be established first."}
	}
	f := &srd521.CircleFloor{ID: uuid.New(), Scene: d.Scene, Plane: d.Plane, Center: [3]int{*d.Center[0], *d.Center[1], *d.Center[2]}, RecordedAt: now, Sigil: d.ExistingSigil}
	var seq, provenance, permanent any
	if d.ExistingSigil != "" {
		f.Provenance = "preexisting-gm-attested"
		seq, provenance, permanent = d.ExistingSigil, f.Provenance, now
	}
	tag, err := tx.Exec(ctx, `INSERT INTO srd521_circle_floors(id,campaign_id,scene_id,plane,east,north,elevation,author_id,recorded_at,sigil,permanent_at,provenance)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT DO NOTHING`, f.ID, campaign, f.Scene, f.Plane, f.Center[0], f.Center[1], f.Center[2], owner, now, seq, permanent, provenance)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, RulingRefusal{Reason: "The floor or sigil is already registered; its existing identity cannot be replaced.", Conflict: true}
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	return f, nil
}

func recordCirclePaidDay(ctx context.Context, tx pgx.Tx, campaign, actor, cast uuid.UUID, p *game.CircleTeleportPlan, completed int) (int, bool, error) {
	if p.Origin == nil || p.Origin.Provenance != "" {
		return 0, false, nil
	}
	day := completed / 86400
	prev := p.Progress
	if prev.LastCast != uuid.Nil && prev.Day == day {
		return prev.Streak, false, nil
	}
	if completed < 0 || prev.LastCast != uuid.Nil && prev.Day > day {
		return 0, false, ErrActionRefresh
	}
	count := 1
	if prev.LastCast != uuid.Nil && prev.Day == day-1 {
		count = prev.Streak + 1
	}
	if count > srd521.CirclePermanentDays {
		return 0, false, ErrActionRefresh
	}
	err := guarded(ctx, tx, `INSERT INTO srd521_circle_paid_days(campaign_id,floor_id,caster_id,cast_id,completed_at,streak)
 VALUES($1,$2,$3,$4,$5,$6)`, campaign, p.Origin.ID, actor, cast, completed, count)
	if err != nil {
		return 0, false, err
	}
	if count != srd521.CirclePermanentDays {
		return count, false, nil
	}
	// A world-issued address is independent from the region's display name or sigils.
	seq := fmt.Sprintf("Circle %s", uuid.New())
	err = guarded(ctx, tx, `UPDATE srd521_circle_floors SET sigil=$3,permanent_at=$4,provenance='consecutive-paid-casts'
 WHERE campaign_id=$1 AND id=$2 AND sigil IS NULL`, campaign, p.Origin.ID, seq, completed)
	return count, err == nil, err
}

// CircleAuthoring exposes only the authenticated GM's current actor and local
// floor registry. Unknown sequences belong to the spell's owned Study receipt.
func (e *Engine) CircleAuthoring(ctx context.Context, campaign, owner, actor uuid.UUID) (*game.CircleAuthoringView, error) {
	if e.baseDB == nil || owner == uuid.Nil || actor == uuid.Nil {
		return nil, ErrRulingNotFound
	}
	c, pc, err := game.ReadActionSnapshot(ctx, e.baseDB, campaign, actor, owner, false)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRulingNotFound
	}
	if err != nil {
		return nil, err
	}
	if c.Status != domain.CampaignStatusActive || !circleAuthorEligible(pc) {
		return nil, ErrRulingNotFound
	}
	view := &game.CircleAuthoringView{Actor: actor, Scene: *pc.CurrentLocationID, Revision: pc.UpdatedAt}
	_, view.CalendarKnown, err = game.CircleClock(ctx, e.baseDB, campaign, false)
	if err != nil {
		return nil, err
	}
	view.Floors, err = game.CircleAuthoringFloors(ctx, e.baseDB, campaign, view.Scene)
	if err != nil {
		return nil, err
	}
	view.Destinations, err = game.CircleAuthoringDestinations(ctx, e.baseDB, campaign, pc.Stats)
	return view, err
}
func circleAuthorEligible(pc domain.PlayerCharacter) bool {
	if pc.Status != "active" || pc.HP <= 0 || pc.CurrentLocationID == nil {
		return false
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	return err == nil && srd521.IsSpellCohortFixture(sheet) && json.Unmarshal(pc.Stats, &env) == nil &&
		srd521.CohortEntitledAt(&env.Build, srd521.CasterClassLevel(sheet), srd521.TeleportCircleSpell)
}
