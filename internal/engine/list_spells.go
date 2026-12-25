package engine

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// guardiansOutcome words a class caster's Spirit Guardians. The next settling
// builds its zone, and appearing around a creature isn't entering it.
func guardiansOutcome(pc domain.PlayerCharacter, encounter *combat.Encounter) string {
	outcome := "spirits fill a 15-foot Emanation around you for up to 10 minutes and spare you and your allies; a creature's Speed is halved inside, and it saves when it enters or ends its turn there, once per turn, against " + srd521.SpiritGuardianDamage(pc.Stats) + " damage"
	if !activeEncounter(encounter) {
		outcome += "; nobody is fighting you yet"
	}
	return outcome
}

// listAreaOutcome words what a cloud, a wall or a bolt leaves in its ruled area.
func listAreaOutcome(encounter *combat.Encounter, plan *game.CohortPlan) string {
	ruling := plan.Area.Ruling
	in := "; ruled in it: " + plan.Area.Names()
	switch plan.Spell.ID {
	case srd521.CallLightningSpell:
		if plan.Storm {
			return "lightning from the storm around you strikes the ruled point and everything within 5 feet of it, with 1d10 more damage" + in
		}
		return "lightning strikes the ruled point and everything within 5 feet of it" + in
	case srd521.CloudkillSpell:
		return fmt.Sprintf("a %d-foot-radius Sphere of poisonous fog, Heavily Obscured, stays for up to 10 minutes and rolls %d feet away from you at the start of each of your turns", *ruling.Size, srd521.DriftFeet) + in
	case srd521.IncendiaryCloudSpell:
		return fmt.Sprintf("a %d-foot-radius Sphere of embers and smoke, Heavily Obscured, stays for up to 1 minute and rolls %d feet away from you at the start of each of your turns", *ruling.Size, srd521.DriftFeet) + in
	case srd521.WallOfFireSpell:
		near := ""
		if encounter != nil {
			for _, id := range ruledNear(encounter, ruling) {
				near += ", " + actorName(encounter, id)
			}
		}
		if near == "" {
			near = ", nobody"
		}
		return "an opaque wall of fire burns along the ruled path for up to 1 minute; it burns whoever enters it, or ends its turn in it or within 10 feet of its hot side" + in + "; ruled by its hot side: " + near[2:]
	case srd521.BladeBarrierSpell:
		return "a wall of whirling blades stands along the ruled path for up to 10 minutes: Difficult Terrain and Three-Quarters Cover" + in
	default:
		return "a wall of thorns stands along the ruled path for up to 10 minutes; each foot through it costs 4 feet of movement, and it blocks line of sight" + in
	}
}

// whispersFlight makes a creature that failed Dissonant Whispers' save spend
// its Reaction to move away from the caster. One that leaves the caster's reach
// waits for the caster's Opportunity Attack decision.
func whispersFlight(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, encounter *combat.Encounter, id uuid.UUID) (string, error) {
	if !activeEncounter(encounter) || encounterActor(encounter, id) == nil {
		return "; it uses its Reaction, if it has one, to move as far from you as it can (no positions are tracked for it here)", nil
	}
	if encounter.Living(id) && encounter.Aim(id) == nil && encounter.DistanceTo(id) == 5 && encounter.Space.Cover == "none" && encounter.WouldFlee() {
		waits, err := openOpportunity(ctx, tx, campaignID, encounter, nil, &combat.ReactionTrigger{TargetID: id, Whispers: true})
		if err != nil || waits {
			return "; it uses its Reaction to flee from you", err
		}
	}
	return "; it " + fleeWords(encounter, id), nil
}

// fleeWords has a creature flee from Dissonant Whispers and says how it went.
func fleeWords(encounter *combat.Encounter, id uuid.UUID) string {
	feet, reacts := encounter.FleeByReaction(id)
	switch {
	case !reacts:
		return "has no Reaction to flee with"
	case feet == 0:
		return "uses its Reaction to flee and finds no way to go"
	}
	return fmt.Sprintf("uses its Reaction to move %d feet away from you", feet)
}

// placeStriker saves where a Spiritual Weapon or a Fey spirit is after its attack:
// beside its target, or nowhere known when the target fell.
func placeStriker(ctx context.Context, tx pgx.Tx, campaignID uuid.UUID, pc domain.PlayerCharacter, t game.CohortTarget, encounter *combat.Encounter, r *srd521.CohortCastReceipt) error {
	if r.After == nil {
		return ErrActionRefresh
	}
	if encounter != nil && !encounter.Living(t.ID) {
		_, err := tx.Exec(ctx, `UPDATE player_characters SET stats=stats-'`+game.WeaponPlaceKey+`',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, pc.ID, campaignID)
		return err
	}
	place, err := json.Marshal(game.WeaponPlace{Cast: r.After.ID, Target: t.ID, Pose: game.ScenePose(pc.CurrentLocationID, encounter)})
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{`+game.WeaponPlaceKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, place, pc.ID, campaignID)
	return err
}
