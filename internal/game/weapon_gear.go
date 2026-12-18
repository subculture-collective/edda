package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The gear a weapon attack uses (SRD 5.2.1 PDF pp. 91 and 94: Ammunition,
// Loading and Thrown; adapted, see Attribution). A thrown weapon is out of the
// hand and a spent piece of ammunition is gone until the encounter ends, when
// the thrown weapon is picked up and half the pieces are found again.
const (
	// ThrownKey counts the weapons of a stack thrown in the current encounter.
	ThrownKey = "srd521_thrown"
	// ExpendedKey counts the pieces of ammunition spent in the current
	// encounter; the stack's quantity has already dropped by them.
	ExpendedKey = "srd521_expended"
)

// ThrownAway is how many weapons of a row's stack are out of the hand, thrown
// in the current encounter.
func ThrownAway(properties []byte) int {
	var p struct {
		Thrown int `json:"srd521_thrown"`
	}
	_ = json.Unmarshal(properties, &p)
	return max(p.Thrown, 0)
}

// AmmunitionUnitKey distinguishes exact purchased pieces from old bundle rows.
const AmmunitionUnitKey = "srd521_ammunition_unit"

// AmmoPlan is the stack of ammunition an attack draws a piece from.
type AmmoPlan struct {
	ItemID   uuid.UUID
	Name     string
	Quantity int
}

// readAmmunition finds the stack of w's ammunition the attacker carries. The
// reason is "" for a weapon without ammunition or with a stack to draw from.
func readAmmunition(ctx context.Context, database statedb.DBTX, campaignID, actorID uuid.UUID, w srd521.Weapon, lock bool) (*AmmoPlan, string, error) {
	ids := srd521.AmmunitionIDs(w)
	if ids == nil {
		return nil, "", nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	// Starting equipment uses the short slug. Background packages save the
	// exact variant. Both count pieces. Historical purchases count bundles;
	// only new purchases with an explicit unit count pieces.
	purchased := make([]string, 0, len(ids))
	for _, slug := range ids {
		ids = append(ids, "ammunition/variant/"+slug)
		purchased = append(purchased, srd521.AmmunitionVariantPrefix+slug)
	}
	var plan AmmoPlan
	err := database.QueryRow(ctx, `SELECT id,name,quantity FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND ((properties->>'srd521_id'=ANY($3) AND NOT (properties ? 'srd521_item')) OR (properties->>'srd521_item'=ANY($4) AND properties->>'`+AmmunitionUnitKey+`'='piece' AND properties#>>'{srd521_acquisition,kind}'='purchase')) AND item_type='misc' AND rarity='common' AND quantity>0 ORDER BY quantity DESC,id LIMIT 1`+locking, dbutil.ToPgtype(campaignID), dbutil.ToPgtype(actorID), ids, purchased).Scan(&plan.ItemID, &plan.Name, &plan.Quantity)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Sprintf("The %s needs %s ammunition, and you have none.", w.Name, w.Ammunition), nil
		}
		return nil, "", err
	}
	return &plan, "", nil
}

// weaponGearNotes says what the attack's gear choices do, for the preview.
func weaponGearNotes(w srd521.Weapon, ammo *AmmoPlan) []string {
	var notes []string
	if w.BothHands {
		notes = append(notes, fmt.Sprintf("Two hands: the Versatile %s deals %dd%d %s instead of %dd%d. It needs both hands, so no Shield and no other weapon.", w.Name, w.Damage.Dice, w.Damage.Sides, w.Damage.Type, w.Damage.Dice, w.Damage.Sides))
	}
	if w.Thrown {
		notes = append(notes, fmt.Sprintf("Thrown: a ranged attack at %d/%d feet with the %s's usual ability. In an encounter it stays out of your hand until the encounter ends; outside one you pick it up at once.", w.Range.NormalFeet, w.Range.LongFeet, w.Name))
	}
	if ammo != nil {
		notes = append(notes, fmt.Sprintf("Ammunition: one piece of your %s is spent (you have %d). After an encounter you find half the pieces spent in it again.", ammo.Name, ammo.Quantity))
	}
	if w.Has("loading") {
		notes = append(notes, fmt.Sprintf("Loading: the %s fires one shot per action, Bonus Action or Reaction, whatever the number of attacks.", w.Name))
	}
	return notes
}

// attackWeapon is the weapon an attack entry rolls: the item's table row with
// the entry's grip or throw applied. It is false for an unknown weapon.
func attackWeapon(id, entry string) (srd521.Weapon, bool) {
	weapon, ok := srd521.LookupWeapon(id)
	if !ok {
		return weapon, false
	}
	_, options, _ := srd521.ParseWeaponEntry(entry)
	return srd521.AttackWeapon(weapon, options), true
}
