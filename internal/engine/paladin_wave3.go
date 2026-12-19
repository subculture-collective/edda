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

// evilWardedAgainst reports whether the focus foe's attack on the player has
// Disadvantage from a live Protection from Evil and Good on the player or the
// player's own live Dispel Evil and Good. The foe's creature type comes from
// its pinned stat block; an unknown type is never warded against. The casters'
// saved Concentration is the authority, so the ward ends with it.
func evilWardedAgainst(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, player *combat.EncounterActor) (bool, error) {
	foe := encounter.FocusFoe()
	if foe == nil {
		return false, nil
	}
	attackerType, err := game.MagicCreatureType(ctx, tx, campaignID, foe.ID, game.ChannelCreatureType(encounter, foe.ID))
	if err != nil {
		return false, err
	}
	if attackerType == "" {
		return false, nil
	}
	now, err := damageClock(ctx, tx, campaignID, encounter)
	if err != nil {
		return false, err
	}
	if srd521.EvilWardApplies(srd521.ProtectionFromEvilAndGoodSpell, attackerType) {
		effects, err := game.ReadCohortEffects(ctx, tx, campaignID, player.ID, srd521.ProtectionFromEvilAndGoodSpell, now)
		if err != nil || len(effects) > 0 {
			return len(effects) > 0, err
		}
	}
	if !srd521.EvilWardApplies(srd521.DispelEvilAndGoodSpell, attackerType) {
		return false, nil
	}
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT COALESCE(stats#>'{srd521,casting,concentration}','null'::jsonb) FROM player_characters WHERE id=$1 AND campaign_id=$2`, player.ID, campaignID).Scan(&raw); err != nil {
		return false, err
	}
	var c *srd521.Concentration
	if json.Unmarshal(raw, &c) != nil || c == nil {
		return false, nil
	}
	return c.Spell == srd521.DispelEvilAndGoodSpell && c.StartedAt <= now && now < c.ExpiresAt, nil
}
