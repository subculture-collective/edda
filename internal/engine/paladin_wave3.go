package engine

import (
	"context"
	"encoding/json"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// evilWardSources reports which live sources give the focus foe's attack
// Disadvantage: a live Protection from Evil and Good on the player or the
// player's own live Dispel Evil and Good. The foe's creature type comes from
// its pinned stat block; an unknown type is never warded against. The casters'
// saved Concentration is the authority, so the ward ends with it.
func evilWardSources(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, player *combat.EncounterActor) ([]string, error) {
	foe := encounter.FocusFoe()
	if foe == nil {
		return nil, nil
	}
	attackerType, err := game.MagicCreatureType(ctx, tx, campaignID, foe.ID, game.ChannelCreatureType(encounter, foe.ID))
	if err != nil {
		return nil, err
	}
	if attackerType == "" {
		return nil, nil
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return nil, err
	}
	var sources []string
	if srd521.EvilWardApplies(srd521.ProtectionFromEvilAndGoodSpell, attackerType) {
		effects, err := game.ReadCohortEffects(ctx, tx, campaignID, player.ID, srd521.ProtectionFromEvilAndGoodSpell, now)
		if err != nil {
			return nil, err
		}
		if len(effects) > 0 {
			sources = append(sources, srd521.SourceID(srd521.ProtectionFromEvilAndGoodSpell))
		}
	}
	if !srd521.EvilWardApplies(srd521.DispelEvilAndGoodSpell, attackerType) {
		return sources, nil
	}
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT COALESCE(stats#>'{srd521,casting,concentration}','null'::jsonb) FROM player_characters WHERE id=$1 AND campaign_id=$2`, player.ID, campaignID).Scan(&raw); err != nil {
		return nil, err
	}
	var c *srd521.Concentration
	if json.Unmarshal(raw, &c) == nil && c != nil && c.Spell == srd521.DispelEvilAndGoodSpell && c.StartedAt <= now && now < c.ExpiresAt {
		sources = append(sources, srd521.SourceID(srd521.DispelEvilAndGoodSpell))
	}
	return sources, nil
}
