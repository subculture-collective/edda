package engine

import (
	"context"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// readTrueStrikeScroll reads the scroll True Strike is cast from and binds its
// casting to the sheet. A cantrip's scroll needs no check.
func readTrueStrikeScroll(ctx context.Context, tx pgx.Tx, campaign uuid.UUID, pc domain.PlayerCharacter, sheet *srd521.CharacterSheet, encounter *combat.Encounter, item *game.ItemCast, dice srd521.Dice) (*srd521.ScrollReceipt, error) {
	build, err := bardBuild(pc)
	if err != nil {
		return nil, err
	}
	srd521.BindClassCasting(build, sheet, srd521.TrueStrikeSpell)
	scroll, err := readCastScroll(ctx, tx, campaign, pc, sheet, encounter, item, dice)
	if err != nil {
		return nil, err
	}
	if !scroll.Cast {
		return nil, ErrActionRefresh
	}
	srd521.BindItemCasting(build, sheet, srd521.TrueStrikeSpell, item.Casting)
	return scroll, nil
}

// damageTrueStrike applies one weapon hit with typed parts. Same-type dice
// combine before Resistance; dissimilar types use their own mitigation.
func damageTrueStrike(ctx context.Context, tx pgx.Tx, campaign, target uuid.UUID, attack *srd521.AttackReceipt, encounter *combat.Encounter) (int, error) {
	ctx = withCriticalHit(ctx, attack.Outcome == "critical-hit")
	victim, err := readCreatureDamageTarget(ctx, tx, campaign, target, encounter)
	if err != nil {
		return 0, err
	}
	extra := attack.TrueStrike
	base, baseResistance, err := victim.mitigate(ctx, tx, campaign, target, srd521.DamagePart{Type: attack.DamageType, Amount: attack.Damage}, encounter)
	if err != nil {
		return 0, err
	}
	radiant := 0
	if attack.DamageType == extra.DamageType {
		total, r, err := victim.mitigate(ctx, tx, campaign, target, srd521.DamagePart{Type: extra.DamageType, Amount: attack.Damage + extra.Damage}, encounter)
		if err != nil {
			return 0, err
		}
		extra.Resistance = r // One combined mitigation, not two rounds.
		baseResistance = nil
		radiant = max(0, total-base)
	} else {
		radiant, extra.Resistance, err = victim.mitigate(ctx, tx, campaign, target, srd521.DamagePart{Type: extra.DamageType, Amount: extra.Damage}, encounter)
		if err != nil {
			return 0, err
		}
	}
	kind := attack.DamageType
	if radiant > 0 {
		kind = extra.DamageType
	}
	hp, taken, err := victim.commit(ctx, tx, campaign, target, kind, base+radiant, encounter)
	if err != nil {
		return 0, err
	}
	attack.Damage, attack.Resistance = min(base, taken), baseResistance
	extra.Taken = max(0, taken-attack.Damage)
	return hp, nil
}
