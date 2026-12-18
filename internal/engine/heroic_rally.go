package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// heroicRallyOnTurnStart keeps the campaign row, character, encounter and
// action receipt under the caller's existing confirmation transaction.
func heroicRallyOnTurnStart(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, e *combat.Encounter) (*srd521.HeroicRallyReceipt, error) {
	a := e.Active()
	if !a.Player || a.HP <= 0 || a.HP > a.MaxHP/2 {
		return nil, nil
	}
	sheet, err := playerSheet(ctx, tx, campaignID, a.ID)
	if err != nil {
		return nil, err
	}
	r := srd521.ResolveHeroicRally(sheet, e.TurnIdentity())
	if r == nil {
		return nil, nil
	}
	if r.HPBefore != a.HP || r.MaxHP != a.MaxHP {
		return nil, ErrActionRefresh
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET hp=$1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND hp=$4 AND max_hp=$5`, r.HPAfter, a.ID, campaignID, r.HPBefore, r.MaxHP); err != nil {
		return nil, err
	}
	e.SetHP(a.ID, r.HPAfter)
	return r, nil
}

// PreviewChampionEndTurn gives the trusted terminal the exact existing owner
// turn action for Rally or Heroic Warrior fixtures. It doesn't make Rally a separate action.
func (e *Engine) PreviewChampionEndTurn(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	c, pc, err := e.actingSnapshot(ctx, campaignID)
	if err != nil {
		return nil, err
	}
	intent := game.ActionIntent{ActorID: pc.ID, Kind: combat.EncounterEndTurn}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || (!srd521.HasHeroicRally(sheet) && !srd521.HasHeroicWarrior(sheet)) {
		return &game.ActionPreview{Intent: intent, Reason: "Champion end turn is unavailable: no qualified Champion with Heroic Rally or Heroic Warrior is acting."}, nil
	}
	p, err := game.PrepareStoredAction(ctx, e.baseDB, c, pc, intent, false)
	if err != nil {
		return nil, err
	}
	return p.Preview, nil
}
