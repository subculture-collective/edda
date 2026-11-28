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

// PreviewBless prepares Bless for the acting character for the TUI.
// Recipients stay a separate explicit selection.
func (e *Engine) PreviewBless(ctx context.Context, campaignID uuid.UUID) (*game.ActionPreview, error) {
	return e.previewSpellFixture(ctx, campaignID, game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.BlessSpell, SlotLevel: 1},
		`p.stats#>'{srd521,casting,isolated_bless}'='true'::jsonb`, "/bless")
}

// previewSpellFixture prepares a spell that only some characters have. A
// refusal names another character who has it, as holds says.
func (e *Engine) previewSpellFixture(ctx context.Context, campaignID uuid.UUID, intent game.ActionIntent, holds, command string) (*game.ActionPreview, error) {
	prepared, err := e.previewActorAction(ctx, campaignID, intent)
	if err != nil {
		return nil, err
	}
	preview := prepared.Preview
	if !preview.Available {
		hint, err := e.otherActorHint(ctx, campaignID, preview.Intent.ActorID, holds, command)
		if err != nil {
			return nil, err
		}
		preview.Reason += hint
	}
	return preview, nil
}
