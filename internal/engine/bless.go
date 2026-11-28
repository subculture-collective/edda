package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// rollBlessCast names the Bless cast whose d4 a roll by actor adds now, or
// nothing. Inside a resolving encounter the time includes the rounds this
// confirmation has already advanced, so an effect never outlives its expiry.
func rollBlessCast(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, encounter *combat.Encounter) (string, error) {
	now, ok := encounter.RollClock()
	if !ok {
		var err error
		if now, err = game.ReadSpellClock(ctx, tx, campaignID); err != nil {
			return "", err
		}
	}
	return game.BlessCastID(ctx, tx, campaignID, actorID, now)
}

// PreviewBless prepares the campaign owner's one explicitly entitled Bless
// caster for the TUI. Recipients stay a separate explicit selection. With no
// or several entitled characters it refuses rather than choosing one.
func (e *Engine) PreviewBless(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	if e.baseDB == nil {
		return nil, ErrActionRefresh
	}
	var casters []uuid.UUID
	if err := e.baseDB.QueryRow(ctx, `SELECT ARRAY(SELECT p.id FROM player_characters p JOIN campaigns c ON c.id=p.campaign_id WHERE c.id=$1 AND p.user_id=c.created_by AND p.status='active' AND p.stats#>'{srd521,casting,isolated_bless}'='true'::jsonb ORDER BY p.id)`, campaignID).Scan(&casters); err != nil {
		return nil, err
	}
	if len(casters) != 1 {
		return &game.ActionPreview{Reason: "Bless is not available: this campaign needs exactly one explicitly entitled caster."}, nil
	}
	c, pc, err := game.ReadActionSnapshot(ctx, e.baseDB, campaignID, casters[0], uuid.Nil, false)
	if err != nil {
		return nil, err
	}
	prepared, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, game.ActionIntent{ActorID: pc.ID, Kind: srd521.SpellCast, EntryID: srd521.BlessSpell, SlotLevel: 1}, false)
	if err != nil {
		return nil, err
	}
	return prepared.Preview, nil
}
