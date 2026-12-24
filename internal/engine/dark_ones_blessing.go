package engine

import (
	"context"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// killsKey holds the creatures one confirmed action reduced to 0 Hit Points.
type killsKey struct{}

// actionKills lists the creatures damageCreature reduced to 0 Hit Points
// during one confirmation.
type actionKills struct{ ids []uuid.UUID }

// withKillTracking returns a context whose damage records each creature it
// reduces to 0 Hit Points.
func withKillTracking(ctx context.Context) (context.Context, *actionKills) {
	kills := &actionKills{}
	return context.WithValue(ctx, killsKey{}, kills), kills
}

// withoutKillTracking returns a context whose damage records no kill: another
// creature's blow, such as an ally's.
func withoutKillTracking(ctx context.Context) context.Context {
	return context.WithValue(context.WithValue(context.WithValue(ctx, killsKey{}, (*actionKills)(nil)), physicalKey{}, false), slashingKey{}, false)
}

// physicalKey marks a confirmation whose damage to creatures ignores
// Resistance to Bludgeoning, Piercing and Slashing: the Boon of Irresistible
// Offense's own damage (boon_offense.go). Another creature's blow clears it.
type physicalKey struct{}

// slashingKey marks the damage of an attack made with a Vorpal Sword, which
// ignores Resistance to Slashing damage.
type slashingKey struct{}

// withPhysicalPenetration marks the confirmation of a character whose sheet
// has the boon.
func withPhysicalPenetration(ctx context.Context, sheet *srd521.CharacterSheet) context.Context {
	if srd521.IgnoresPhysicalResistance(sheet) {
		return context.WithValue(ctx, physicalKey{}, true)
	}
	return ctx
}

// penetratesPhysical reports whether damage of this type ignores Resistance.
func penetratesPhysical(ctx context.Context, damageType string) bool {
	on, _ := ctx.Value(physicalKey{}).(bool)
	slashing, _ := ctx.Value(slashingKey{}).(bool)
	return on && srd521.IsPhysicalDamage(damageType) || slashing && damageType == "slashing"
}

// recordKill notes a creature the action reduced to 0 Hit Points.
func recordKill(ctx context.Context, id uuid.UUID) {
	if kills, ok := ctx.Value(killsKey{}).(*actionKills); ok && kills != nil && !slices.Contains(kills.ids, id) {
		kills.ids = append(kills.ids, id)
	}
}

// DarkOnesBlessingReceipt records the Temporary Hit Points Dark One's Blessing
// granted after the Warlock reduced an enemy to 0 Hit Points.
type DarkOnesBlessingReceipt struct {
	CreatureID string               `json:"creature_id"`
	TempHP     srd521.TempHPReceipt `json:"temp_hp"`
	SourceIDs  []string             `json:"source_ids"`
}

// applyDarkOnesBlessing grants a Fiend Patron Warlock its Temporary Hit Points
// once when its own action reduced an enemy, a creature of the encounter that
// is not an ally, to 0 Hit Points; the blow may have ended the encounter. The grant follows the
// shared keep-or-replace rule: pools never add together.
func applyDarkOnesBlessing(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID, sheet *srd521.CharacterSheet, encounter *combat.Encounter, kills *actionKills, now int) (*DarkOnesBlessingReceipt, error) {
	amount := srd521.DarkOnesBlessingTempHP(sheet)
	if amount == 0 || kills == nil || encounter == nil {
		return nil, nil
	}
	for _, id := range kills.ids {
		i := slices.IndexFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == id })
		if i < 0 || encounter.Actors[i].Player || encounter.Actors[i].Ally {
			continue
		}
		r, err := grantTempHP(ctx, tx, campaignID, actorID, amount, srd521.DarkOnesBlessingSource, now)
		if err != nil {
			return nil, err
		}
		return &DarkOnesBlessingReceipt{CreatureID: id.String(), TempHP: r, SourceIDs: []string{srd521.DarkOnesBlessingSource}}, nil
	}
	return nil, nil
}
