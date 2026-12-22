package engine

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// spellPreyFollow is a spell cast that named a second creature for Superior
// Hunter's Prey: the marked creature and its Hit Points before the cast.
type spellPreyFollow struct {
	sheet  *srd521.CharacterSheet
	marked uuid.UUID
	hp     int
	chosen string
	now    int
}

func creatureHP(ctx context.Context, tx pgx.Tx, campaignID, id uuid.UUID) (hp int, err error) {
	err = tx.QueryRow(ctx, `SELECT COALESCE(hp,0) FROM npcs WHERE id=$1 AND campaign_id=$2`, id, campaignID).Scan(&hp)
	return hp, err
}

// beforeSpellPrey reads the marked creature before the cast, or returns nil
// when no second creature was named. The preview has already checked it.
func beforeSpellPrey(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, prepared *game.StoredAction, chosen string) (*spellPreyFollow, error) {
	if chosen == "" {
		return nil, nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || prepared.Encounter == nil {
		return nil, ErrActionRefresh
	}
	i := slices.IndexFunc(prepared.Encounter.Actors, func(a combat.EncounterActor) bool {
		return srd521.SuperiorHuntersPreyReason(sheet, a.ID.String(), prepared.Clock, false) == ""
	})
	if i < 0 {
		return nil, ErrActionRefresh
	}
	follow := &spellPreyFollow{sheet: sheet, marked: prepared.Encounter.Actors[i].ID, chosen: chosen, now: prepared.Clock}
	follow.hp, err = creatureHP(ctx, tx, campaignID, follow.marked)
	return follow, err
}

// follow deals the second creature its damage if the cast damaged the marked
// one.
func (f *spellPreyFollow) follow(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, dice srd521.Dice) (string, *srd521.SuperiorPrey, error) {
	if encounter == nil || encounter.Status != "active" {
		return "", nil, nil
	}
	after, err := creatureHP(ctx, tx, campaignID, f.marked)
	if err != nil || after >= f.hp {
		return "", nil, err
	}
	var used srd521.AttackReceipt
	note, err := superiorHuntersPrey(ctx, tx, campaignID, f.sheet, encounter, f.marked, f.chosen, f.now, &used, dice)
	return note, used.SuperiorPrey, err
}
