package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// The gear a weapon attack uses (SRD 5.2.1 PDF pp. 91 and 94: Ammunition,
// Loading and Thrown; adapted, see Attribution). A thrown weapon is out of the
// hand and a spent piece of ammunition is gone until the encounter ends, when
// the thrown weapon is picked up; new ammunition requires a one-minute battlefield search.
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
	StoreID  uuid.UUID
	Revision string
	// Magic is the magic ammunition of the stack, or nil.
	Magic *srd521.MagicShot
	// Others are the stacks of magic ammunition that the attack could shoot instead of
	// Usual, the one it takes unless told otherwise.
	Usual  AmmoStack
	Others []AmmoStack
}

// AmmoStack is a stack of ammunition an attack can choose.
type AmmoStack struct {
	ItemID uuid.UUID
	Label  string
}

// shotChoices are the entries that shoot each stack the attack can take, or nil when there is
// only one.
func (a *AmmoPlan) shotChoices(kind, entry string) []srd521.CreationChoice {
	if a == nil || len(a.Others) == 0 {
		return nil
	}
	var kept []string
	for _, part := range strings.Split(entry, "+") {
		if !strings.HasPrefix(part, srd521.ShotOption) {
			kept = append(kept, part)
		}
	}
	base := strings.Join(kept, "+")
	choices := []srd521.CreationChoice{{Kind: kind, EntryID: base, Label: a.Usual.Label}}
	for _, other := range a.Others {
		choices = append(choices, srd521.CreationChoice{Kind: kind, EntryID: base + "+" + srd521.ShotOption + other.ItemID.String(), Label: other.Label})
	}
	return choices
}

// Shot is the magic ammunition the attack shoots, or nil.
func (a *AmmoPlan) Shot() *srd521.MagicShot {
	if a == nil {
		return nil
	}
	return a.Magic
}

// poisoned reports pieces with Basic Poison on them, which are shot first.
func (r *ammoRow) poisoned() bool {
	p, err := srd521.DecodeWeaponPoison(r.Props)
	return err == nil && p != nil && p.Left > 0
}

// better reports a stack that is shot before another: an ordinary one before a magic one,
// then a poisoned one, then the larger.
func (r *ammoRow) better(than *ammoRow) bool {
	switch {
	case than == nil:
		return true
	case (r.Shot == nil) != (than.Shot == nil):
		return r.Shot == nil
	case r.poisoned() != than.poisoned():
		return r.poisoned()
	}
	return r.Qty > than.Qty
}

// ReadAmmunition finds the stack of w's ammunition the attacker carries, or the one with the
// item ID shot when that isn't "". The reason is "" for a weapon without ammunition or with
// a stack to draw from.
func ReadAmmunition(ctx context.Context, database statedb.DBTX, campaignID, actorID uuid.UUID, w srd521.Weapon, shot string, lock bool) (*AmmoPlan, string, error) {
	ids := srd521.AmmunitionIDs(w)
	if ids == nil {
		if shot != "" {
			return nil, fmt.Sprintf("The %s shoots no ammunition.", w.Name), nil
		}
		return nil, "", nil
	}
	rows, err := readAmmoRows(ctx, database, campaignID, actorID, lock)
	if err != nil {
		return nil, "", err
	}
	var best, chosen *ammoRow
	var candidates []ammoRow
	for i := range rows {
		r := &rows[i]
		if r.Qty <= 0 || r.Malformed || r.Cargo || !slices.Contains(ids, r.Slug) || !ammoStoreFits(rows, *r, r.Store) {
			continue
		}
		candidates = append(candidates, *r)
		if r.better(best) {
			best = r
		}
		if r.ID.String() == shot {
			chosen = r
		}
	}
	if best == nil {
		return nil, fmt.Sprintf("The %s needs %s ammunition, and you have none.", w.Name, w.Ammunition), nil
	}
	plan := &AmmoPlan{Usual: best.stack()}
	for i := range candidates {
		if r := &candidates[i]; r.Shot != nil && r.ID != best.ID {
			plan.Others = append(plan.Others, r.stack())
		}
	}
	if shot != "" {
		if chosen == nil {
			return nil, "You have none of that ammunition left for this weapon.", nil
		}
		best = chosen
	}
	// Bind all eligible stacks: a rider can spend a second piece from a
	// different row, but confirmation must not substitute a changed plan.
	pouches := map[uuid.UUID]bool{}
	for _, row := range candidates {
		if store := ammoRowByID(rows, row.Store); store != nil && store.Identity == srd521.PouchIdentity {
			pouches[store.ID] = true
		}
	}
	var facts any = candidates
	if len(pouches) > 0 {
		storeFacts := []ammoRow{}
		for _, row := range rows {
			if pouches[row.ID] || pouches[row.Store] {
				storeFacts = append(storeFacts, row)
			}
		}
		facts = []any{candidates, storeFacts}
	}
	snap, err := json.Marshal(facts)
	if err != nil {
		return nil, "", err
	}
	plan.ItemID, plan.Name, plan.Quantity, plan.StoreID, plan.Magic = best.ID, best.Name, best.Qty, best.Store, best.Shot
	plan.Revision = fmt.Sprintf("%x", sha256.Sum256(snap))
	return plan, "", nil
}

// stack is the row as a choice of ammunition.
func (r *ammoRow) stack() AmmoStack {
	return AmmoStack{ItemID: r.ID, Label: fmt.Sprintf("%s (you have %d)", r.Name, r.Qty)}
}

// OrdinaryAmmunition finds a loose stack of ordinary ammunition of one kind that can count one
// more piece spent in this fight, or the zero ID.
func OrdinaryAmmunition(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, slug string, encounter, location uuid.UUID) (uuid.UUID, error) {
	rows, err := readAmmoRows(ctx, db, campaign, actor, true)
	if err != nil {
		return uuid.Nil, err
	}
	for i := range rows {
		r := &rows[i]
		if r.Slug != slug || r.Shot != nil || r.Malformed || r.Cargo || r.Store != uuid.Nil || r.poisoned() {
			continue
		}
		here := r.Encounter == encounter && r.Location == location
		if here || r.Encounter != encounter && (r.Encounter != uuid.Nil || r.Spent == 0) {
			return r.ID, nil
		}
	}
	return uuid.Nil, nil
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
		notes = append(notes, fmt.Sprintf("Ammunition: one piece of your %s is spent (you have %d). After the encounter, one minute of battlefield search can recover half of your spent pieces.", ammo.Name, ammo.Quantity))
		if ammo.Magic != nil {
			notes = append(notes, fmt.Sprintf("%s: %s.", ammo.Name, ammo.Magic.Gives()))
		}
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
