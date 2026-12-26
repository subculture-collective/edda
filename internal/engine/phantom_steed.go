package engine

import (
	"context"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// summonPhantomSteed puts the steed of a cast of Phantom Steed beside its caster
// (docs/summons.md). It joins the caster's fights as a mount, and settleFleeting has it fade
// when the spell is over.
func summonPhantomSteed(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, cast game.StoryMagic) (srd521.CohortResult, error) {
	summon, m, err := srd521.NewPhantomSteed(pc.ID.String(), cast.Cast.String(), cast.Until)
	if err != nil {
		return srd521.CohortResult{}, ErrActionRefresh
	}
	name, hp := pc.Name+"'s phantom steed", m.HP.Average
	id, err := placeSummon(ctx, tx, campaign, pc, name, hp, srd521.PhantomSteedNear, summon)
	if err != nil {
		return srd521.CohortResult{}, err
	}
	if err := logSummoned(ctx, tx, campaign, "Phantom Steed", "A half-real horse appears, saddled and bridled.", id); err != nil {
		return srd521.CohortResult{}, err
	}
	return srd521.CohortResult{TargetID: id.String(), Target: name, HPAfter: &hp,
		Outcome: fmt.Sprintf("appears beside you with AC %d, %d Hit Points and a Speed of %d feet. It joins your fights, where you can ride it", m.AC, hp, m.Speeds["walk"])}, nil
}
