package engine

import (
	"context"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// channelSense says what a Paladin's Divine Sense finds: in a fight each Celestial, Fiend and
// Undead that Edda knows there, and what the storyteller answered. It uses the answer up,
// since the next look may find something else.
func channelSense(ctx context.Context, tx pgx.Tx, campaignID, pc uuid.UUID, prepared *game.StoredAction, scene *combat.Encounter, entry string, r *srd521.ChannelReceipt) (string, error) {
	var known []string
	for _, a := range scene.Actors {
		if a.Player || a.HP <= 0 || scene.Gathered() {
			continue
		}
		creatureType, err := game.MagicCreatureType(ctx, tx, campaignID, a.ID, game.ChannelCreatureType(scene, a.ID))
		if err != nil {
			return "", err
		}
		if !srd521.IsDivineSenseType(creatureType) {
			continue
		}
		distance, reason := game.ChannelReach(scene, a.ID, srd521.DivineSenseFeet, false)
		if reason != "" {
			continue
		}
		r.Results = append(r.Results, srd521.ChannelResult{TargetID: a.ID.String(), Target: a.Name, Type: creatureType, DistanceFeet: &distance, Outcome: fmt.Sprintf("is a %s %d feet away", creatureType, distance)})
		known = append(known, fmt.Sprintf("%s (%s, %d feet)", a.Name, creatureType, distance))
	}
	r.Note = game.DivineSenseFinds(known, prepared.DivineSense)
	if prepared.DivineSense != nil {
		if err := guarded(ctx, tx, `UPDATE player_characters SET stats=stats-$3::text,updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc, campaignID, game.DivineSenseKey); err != nil {
			return "", err
		}
	}
	if entry == srd521.DivineSenseLook {
		return "You look again with your Divine Sense: " + r.Note, nil
	}
	return "Divine Sense with a Bonus Action, for 10 minutes: " + r.Note, nil
}

// channelSacredEnd ends the character's Sacred Weapon.
func channelSacredEnd(ctx context.Context, tx pgx.Tx, campaignID, pc uuid.UUID, now int, r *srd521.ChannelReceipt) (string, error) {
	weapon, err := game.ReadImbuedWeapon(ctx, tx, campaignID, pc, now)
	if err != nil {
		return "", err
	}
	if weapon == nil {
		return "", ErrActionRefresh
	}
	if err := endSacredWeapon(ctx, tx, campaignID, pc); err != nil {
		return "", err
	}
	r.Results = append(r.Results, srd521.ChannelResult{TargetID: weapon.ID.String(), Target: weapon.Name, Outcome: "is no longer a Sacred Weapon"})
	return "You end the Sacred Weapon on your " + weapon.Name + ". Its light goes out.", nil
}

// endSacredWeapon takes the character's Sacred Weapon off whatever carries it.
func endSacredWeapon(ctx context.Context, tx pgx.Tx, campaignID, pc uuid.UUID) error {
	_, err := tx.Exec(ctx, `UPDATE items SET properties=properties-$3,updated_at=clock_timestamp() WHERE campaign_id=$1 AND properties#>>'{`+srd521.SacredWeaponKey+`,caster_id}'=$2`, campaignID, pc.String(), srd521.SacredWeaponKey)
	return err
}

// endWhenIncapacitated ends what a character keeps up only until it is Incapacitated: its
// Draconic Flight and its Divine Sense. It says what ended.
func endWhenIncapacitated(ctx context.Context, tx pgx.Tx, campaignID, actorID uuid.UUID) (string, error) {
	ended, err := endDraconicFlight(ctx, tx, campaignID, actorID)
	if err != nil {
		return "", err
	}
	tag, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats #- '{srd521,features,divine_sense_until}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2
 AND (stats#>>'{srd521,features,divine_sense_until}')::bigint>COALESCE((SELECT (t.day-1)::bigint*86400+t.hour*3600+t.minute*60+t.second FROM campaign_time t WHERE t.campaign_id=$2),28800)`, db.ToPgUUID(actorID), db.ToPgUUID(campaignID))
	if err == nil && tag.RowsAffected() > 0 {
		ended += " Divine Sense ends."
	}
	return ended, err
}

// offersShare says that the preview offered this creature a share of Preserve Life.
func offersShare(prepared *game.StoredAction, id uuid.UUID) bool {
	return slices.ContainsFunc(prepared.Preview.Targets, func(t game.ActionTarget) bool { return t.ID == id && t.UnavailableReason == "" })
}
