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

func (e *Engine) SetGazeRuling(ctx context.Context, campaign, owner, actor uuid.UUID, r game.GazeRuling) error {
	tx, done, err := e.beginRuling(ctx, campaign, owner)
	if err != nil {
		return err
	}
	defer done()
	_, pc, err := game.ReadActionSnapshot(ctx, tx, campaign, actor, owner, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRulingNotFound
	}
	if err != nil {
		return err
	}
	if pc.HP <= 0 || pc.Status != "active" || !game.GazeEntitled(pc) {
		return ErrRulingNotFound
	}
	_, ok, err := game.GazeRecipient(ctx, tx, campaign, owner, pc, r, true)
	if err != nil {
		return err
	}
	if !ok {
		return RulingRefusal{Reason: "Gaze of Two Minds requires current declared facts for a known creature."}
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2", actor, campaign, game.GazeRulingKey, raw); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (e *Engine) PreviewGaze(ctx context.Context, campaign, actor uuid.UUID, mode string) (*game.ActionPreview, error) {
	intent := game.ActionIntent{ActorID: actor, Kind: srd521.FeatureGazeTwoMinds, EntryID: mode}
	if actor == uuid.Nil {
		p, err := e.previewActorAction(ctx, campaign, intent)
		if err != nil {
			return nil, err
		}
		return p.Preview, nil
	}
	c, pc, err := game.ReadActionSnapshot(ctx, e.baseDB, campaign, actor, uuid.Nil, false)
	if err != nil {
		return nil, err
	}
	if c.CreatedBy != pc.UserID {
		return nil, ErrActionRefresh
	}
	p, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}
func confirmGaze(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, p *game.StoredAction, request PreparedAction) (*game.GazeReceipt, error) {
	a, e := p.Gaze, p.Encounter
	if a == nil || e == nil || e.Status != "active" || e.Active().ID != pc.ID || e.Budget.BonusAction || a.Mode != request.Intent.EntryID || request.Intent.ActorID != pc.ID || request.Intent.Kind != srd521.FeatureGazeTwoMinds || request.TargetID != uuid.Nil || len(request.TargetIDs) != 0 || !*a.Ruling.SamePlane {
		return nil, ErrActionRefresh
	}
	link := a.Link
	switch a.Mode {
	case game.GazeConnect:
		if !*a.Ruling.Willing || !*a.Ruling.Touch {
			return nil, ErrActionRefresh
		}
		link = game.GazeLink{ID: request.ActionID, Encounter: e.ID, Caster: pc.ID, Recipient: a.Ruling.Recipient}
	case game.GazeMaintain:
		if !link.Live(e, pc.ID) || link.EndRound != e.Round || link.EndTurn != e.Turn || link.Recipient != a.Ruling.Recipient {
			return nil, ErrActionRefresh
		}
	default:
		return nil, ErrActionRefresh
	}
	link.Latest, link.EndRound, link.EndTurn = request.ActionID, e.Round+1, e.Turn
	raw, err := json.Marshal(link)
	if err != nil {
		return nil, err
	}
	if err = guarded(ctx, tx, "UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$3::text],$4::jsonb),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2", pc.ID, campaign, game.GazeLinkKey, raw); err != nil {
		return nil, err
	}
	return &game.GazeReceipt{Link: link, Outcome: "The authorized connection lasts through the end of your next turn. Read the recipient's current senses privately; borrowed casting origin is unavailable.", Sources: []string{srd521.GazeTwoMindsSource}}, nil
}
