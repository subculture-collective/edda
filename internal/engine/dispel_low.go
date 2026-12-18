package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func confirmDispelLow(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, target game.CohortTarget, links []game.DispelLink, r *srd521.CohortCastReceipt) error {
	if !game.DispelLinksSupported(links) || target.Kind == "object" {
		return ErrActionRefresh
	}
	for _, link := range links {
		c := link.Effect
		tag, err := tx.Exec(ctx, `DELETE FROM concentration_recipients WHERE cast_id=$1 AND recipient_id=$2`, c.ID, target.ID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
		// Both the normalized link and the caster's saved list must lose the
		// recipient. Otherwise the next normal saveCaster would resurrect it.
		remaining := slices.DeleteFunc(slices.Clone(c.RecipientIDs), func(id string) bool { return id == target.ID.String() })
		if c.Spell == srd521.BlessSpell && len(remaining) > 0 {
			tag, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration,recipient_ids}',to_jsonb($4::text[])),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3`, campaign, link.Caster, c.ID, remaining)
		} else {
			tag, err = tx.Exec(ctx, `UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}',updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=$2 AND stats#>>'{srd521,casting,concentration,id}'=$3`, campaign, link.Caster, c.ID)
		}
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return ErrActionRefresh
		}
		r.SourceIDs = append(r.SourceIDs, srd521.SourceID(c.Spell))
		r.Dispelled = append(r.Dispelled, srd521.DispelledLink{CastID: c.ID, Spell: c.Spell, RecipientID: target.ID.String()})
	}
	word := "no eligible linked spell ended"
	if len(r.Dispelled) > 0 {
		word = fmt.Sprintf("%d spell effects ended on this target", len(r.Dispelled))
	}
	r.Results = append(r.Results, srd521.CohortResult{TargetID: target.ID.String(), Target: target.Name, Outcome: word})
	return nil
}
