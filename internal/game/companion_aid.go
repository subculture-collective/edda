package game

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// What companions do for the wounded (docs/help-in-fights.md): those who fight at the
// player's side tend it at 0 Hit Points, on their turns and in the rounds after the fight.

// ItemHolderKey is the companion that carries an item no character owns.
const ItemHolderKey = "srd521_holder"

// TendingCompanion reports a companion that tends the wounded: a Humanoid that no spell
// summoned, raised or animated.
func TendingCompanion(e *combat.Encounter, id uuid.UUID) bool {
	i := slices.IndexFunc(e.Allies(), func(a combat.EncounterActor) bool { return a.ID == id })
	facts, ok := e.FactsOf(id)
	return i >= 0 && ok && facts.Summon == nil && !e.Allies()[i].IsSteed() && ChannelCreatureType(e, id) == "humanoid"
}

// tendingNames names the companions who can still act and tend the player.
func tendingNames(e *combat.Encounter) []string {
	var out []string
	for _, a := range e.Allies() {
		if a.HP > 0 && !a.IsIncapacitated() && !e.Away(a.ID) && TendingCompanion(e, a.ID) {
			out = append(out, a.Name)
		}
	}
	return out
}

// CarriedPotion is a Potion of Healing that somebody can reach.
type CarriedPotion struct {
	ID       uuid.UUID
	Potion   srd521.HealingPotion
	Quantity int
}

// PotionAtHand is the weakest Potion of Healing that a companion carries or, with no holder,
// the one the character has on it, neither packed away nor loaded on an animal or a vehicle.
// It returns nil when there is none.
func PotionAtHand(ctx context.Context, database statedb.DBTX, campaign, pc, holder uuid.UUID, lock bool) (*CarriedPotion, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	carried := `player_character_id=$2`
	args := []any{db.ToPgUUID(campaign), pc}
	if holder != uuid.Nil {
		carried = `player_character_id IS NULL AND properties->>'` + ItemHolderKey + `'=$2`
		args[1] = holder.String()
	}
	rows, err := database.Query(ctx, `SELECT id,quantity,properties FROM items WHERE campaign_id=$1 AND `+carried+` AND item_type='consumable' AND quantity>0 ORDER BY created_at,id`+locking, args...)
	if err != nil {
		return nil, err
	}
	type stock struct {
		CarriedPotion
		properties []byte
	}
	all, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (stock, error) {
		var s stock
		return s, errors.Join(row.Scan(&s.ID, &s.Quantity, &s.properties))
	})
	if err != nil || len(all) == 0 {
		return nil, err
	}
	var gear []gearRecord
	var transports []Transport
	if holder == uuid.Nil {
		if gear, err = readGear(ctx, database, campaign, pc, lock); err != nil {
			return nil, err
		}
		if transports, err = ReadTransports(ctx, database, campaign, lock); err != nil {
			return nil, err
		}
	}
	average := func(p srd521.HealingPotion) int { return p.Count*(p.Sides+1) + 2*p.Bonus }
	var best *CarriedPotion
	for _, s := range all {
		known := false
		if s.Potion, known = srd521.ReadHealingPotion(s.properties); !known {
			if known, err = verifyPotionTrade(ctx, database, campaign, pc, s.ID, s.properties); err != nil {
				return nil, err
			}
			if known {
				if s.Potion, err = srd521.HealingPotionFor(srd521.HealingPotionIdentity); err != nil {
					return nil, err
				}
			}
		}
		packed, err := BackpackItemReason(gear, s.ID)
		if err != nil {
			return nil, err
		}
		if known && packed == "" && carrierOf(transports, s.ID) == nil && (best == nil || average(s.Potion) < average(best.Potion)) {
			best = &s.CarriedPotion
		}
	}
	return best, nil
}

// readFightHelpers are the companions of the last fight who can still help the character
// that it left at 0 Hit Points, where it ended. They come to it.
func readFightHelpers(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]HealingTarget, error) {
	e, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil || e == nil || e.Status == "active" || pc.CurrentLocationID == nil || !slices.ContainsFunc(e.Actors, func(a combat.EncounterActor) bool { return a.Player && a.ID == pc.ID && a.HP == 0 }) {
		return nil, err
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	var out []HealingTarget
	for _, a := range e.Allies() {
		if !TendingCompanion(e, a.ID) || e.Away(a.ID) {
			continue
		}
		medicine, ok := FoeCheck(e, a.ID, "medicine", "wis")
		if !ok {
			continue
		}
		near := 5
		sight := true
		t := HealingTarget{ID: a.ID, Name: a.Name, MaxHP: a.MaxHP, Medicine: medicine.Modifier, Trained: medicine.Advantage, Fought: true}
		var properties []byte
		err := database.QueryRow(ctx, `SELECT hp,updated_at,properties FROM npcs WHERE id=$1 AND campaign_id=$2 AND location_id=$3 AND alive AND hp>0`+locking, a.ID, db.ToPgUUID(campaign.ID), *pc.CurrentLocationID).Scan(&t.HP, &t.UpdatedAt, &properties)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if held, err := srd521.DecodeConditions(properties); err != nil || held.IsIncapacitated() {
			continue
		}
		t.Space = combat.Space{DistanceFeet: &near, LineOfSight: &sight, Cover: "none", Revision: fmt.Sprintf("fight:%s", e.ID)}
		out = append(out, t)
	}
	return out, nil
}
