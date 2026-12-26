package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// An Antimagic Field suppresses what spells and magic items do for its caster
// (srd521.Quell). db.SettleQuelled gives it back once the field is over.

// quell sets the caster's own magic aside as its Antimagic Field cast goes up, and returns
// the caster's story spells that go on.
func quell(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, build *srd521.Build, cast game.StoryMagic, encounter *combat.Encounter) ([]game.StoryMagic, error) {
	var stats []byte
	var hp, maxHP int
	if err := tx.QueryRow(ctx, `SELECT stats,hp,max_hp FROM player_characters WHERE id=$1 AND campaign_id=$2 FOR UPDATE`, pc.ID, campaign).Scan(&stats, &hp, &maxHP); err != nil {
		return nil, err
	}
	stats, quelled, err := srd521.Quell(stats, build, cast.Cast.String(), game.StoryMagicKey)
	if err != nil {
		return nil, err
	}
	if err := guarded(ctx, tx, `UPDATE player_characters SET stats=$3::jsonb #- '{srd521,casting,light}' #- '{srd521,casting,spell_cohort,flame}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaign, stats); err != nil {
		return nil, err
	}
	if quelled.Bonus > 0 {
		if err := moveHPMaximum(ctx, tx, campaign, pc.ID, encounter, min(hp, maxHP-quelled.Bonus), maxHP-quelled.Bonus); err != nil {
			return nil, err
		}
	}
	return game.StoryMagicOn(stats, pc.CurrentLocationID, cast.At), nil
}

// settleQuelled gives the casters whose Antimagic Field is over their magic back, and says
// so. In a fight it also brings the player's Hit Point maximum into step with the saved one,
// which a spell that ran out may have lowered.
func settleQuelled(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, encounter *combat.Encounter) (string, error) {
	freed, err := db.SettleQuelled(ctx, tx, campaign)
	if err != nil {
		return "", err
	}
	if activeEncounter(encounter) {
		for _, a := range encounter.Actors {
			if !a.Player {
				continue
			}
			var hp, maxHP int
			if err := tx.QueryRow(ctx, `SELECT hp,max_hp FROM player_characters WHERE id=$1 AND campaign_id=$2`, a.ID, campaign).Scan(&hp, &maxHP); err != nil {
				return "", err
			}
			if a.MaxHP != maxHP {
				encounterActor(encounter, a.ID).MaxHP = maxHP
				encounter.SetHP(a.ID, min(a.HP, hp))
			}
		}
	}
	if len(freed) == 0 {
		return "", nil
	}
	return " The Antimagic Field is over, and magic works there again.", nil
}
