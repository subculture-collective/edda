package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	DruidStaffHoldSuffix        = ":hold-druid-staff"
	DruidStaffStowSuffix        = ":stow-druid-staff"
	DruidStaffSource            = "srd-5.2.1:content/items/druidic-focus/variant/wooden-staff"
	DruidStaffInteractionSource = "srd-5.2.1:content/exploration/interacting-with-objects"
)

type DruidStaffPosition struct {
	ID     uuid.UUID
	Before bool
	After  bool
}

func newlyAdmittedDruid(b *srd521.Build) bool {
	return b != nil && b.Class == "druid" && b.Features != nil && b.Features.Entitled && b.Features.Profile == srd521.FeatureFixtureProfile &&
		b.Features.DruidUnarmored && b.Casting != nil && b.Casting.SpellCohort != nil && b.Casting.SpellCohort.Profile == srd521.DruidCastProfile && b.Casting.SpellCohort.Entitled
}

func prepareDruidStaffPosition(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, r *StoredAction, lock bool, item string, hold bool) (*StoredAction, error) {
	p := r.Preview
	p.Reason = "Choose the exact Druidic Focus quarterstaff from your Druid starting equipment."
	id, err := uuid.Parse(item)
	if err != nil || id == uuid.Nil || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: intent.EntryID}) {
		return r, nil
	}
	var e struct {
		Build *srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &e) != nil || !newlyAdmittedDruid(e.Build) {
		return r, nil
	}
	if _, err = srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience); err != nil {
		return r, nil
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || conditions.IsIncapacitated() || pc.HP < 1 {
		p.Reason = "You cannot change what you hold while Incapacitated."
		return r, nil
	}
	ens, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	if ens != nil && ens.Status == "active" {
		p.Reason = "Hold or stow your Druidic Focus quarterstaff outside an encounter."
		return r, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	var equipped bool
	var updated time.Time
	err = db.QueryRow(ctx, `SELECT equipped,updated_at FROM items
 WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND item_type='weapon' AND rarity='common' AND quantity=1
 AND properties='{"srd521_id":"druidic-focus-quarterstaff"}'::jsonb`+locking, id, c.ID, pc.ID).Scan(&equipped, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, nil
	}
	if err != nil {
		return nil, err
	}
	if equipped == hold {
		p.Reason = "That quarterstaff is already in the requested position."
		return r, nil
	}
	present, err := staffAccessible(ctx, db, c.ID, pc.ID, id, lock)
	if err != nil {
		return nil, err
	}
	if !present {
		p.Reason = "Retrieve your quarterstaff from its container or cargo first."
		return r, nil
	}
	hands, err := ReadHeldObjects(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	physicallyHeld := slices.ContainsFunc(hands.Drop, func(h HeldItem) bool { return h.ID == id && !h.Shield })
	if physicallyHeld != equipped {
		return r, nil
	}
	if hold {
		if _, err = FreeHand(hands, nil); err != nil {
			p.Reason = "Your quarterstaff needs a free hand."
			return r, nil
		}
	}
	r.Clock, err = ReadSpellClock(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	position := DruidStaffPosition{id, equipped, hold}
	raw, err := json.Marshal([]any{p.ExpectedRevision, intent, position, updated, hands, r.Clock})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("druid-staff-v1:%x", sha256.Sum256(raw))
	r.Item = &ItemPlan{ItemID: id, DruidStaff: &position}
	p.Available, p.Reason, p.CostStatus = true, "", "fixture-only"
	p.SourceIDs = []string{DruidStaffSource, DruidStaffInteractionSource}
	verb := "Stow"
	if hold {
		verb = "Hold"
	}
	p.Options = []string{verb + " your Druidic Focus quarterstaff as an object interaction outside an encounter. No spell is cast."}
	return r, nil
}

func staffAccessible(ctx context.Context, db statedb.DBTX, campaign, actor, id uuid.UUID, lock bool) (bool, error) {
	transports, err := ReadTransports(ctx, db, campaign, lock)
	if err != nil {
		return false, err
	}
	if carrierOf(transports, id) != nil {
		return false, nil
	}
	gear, err := readGear(ctx, db, campaign, actor, lock)
	if err != nil {
		return false, err
	}
	packed, err := packedOwner(gear, id)
	return packed == uuid.Nil && err == nil, err
}

func druidStaffCanSupply(b *srd521.Build, spell srd521.CohortSpell, choice string) bool {
	if !newlyAdmittedDruid(b) || !spell.NeedsComponents(choice) {
		return false
	}
	need := spell.ComponentNeed()
	if need.Material == "" || need.Costly || need.Consumed {
		return false
	}
	if _, fromFeat := srd521.InitiateFreeList(choice); fromFeat {
		return false
	}
	_, listed := srd521.DruidListSpell(spell.ID)
	return listed
}

func heldDruidStaff(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, lock bool) (uuid.UUID, error) {
	held, err := ReadHeldObjects(ctx, db, campaign, pc.ID, lock)
	if err != nil {
		return uuid.Nil, err
	}
	ens, err := ReadEncounter(ctx, db, campaign)
	if err != nil {
		return uuid.Nil, err
	}
	var grapples []string
	if ens != nil && ens.Status == "active" {
		grapples = GrapplingHands(ens, pc.ID)
	}
	for i, h := range held.Drop {
		if h.Shield {
			continue
		}
		var exact bool
		err = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM items WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3 AND equipped AND item_type='weapon' AND rarity='common' AND quantity=1 AND properties='{"srd521_id":"druidic-focus-quarterstaff"}'::jsonb)`, h.ID, campaign, pc.ID).Scan(&exact)
		if err != nil {
			return uuid.Nil, err
		}
		if !exact {
			continue
		}
		present, err := staffAccessible(ctx, db, campaign, pc.ID, h.ID, lock)
		if err != nil {
			return uuid.Nil, err
		}
		if !present {
			continue
		}
		other := held
		other.Drop = append(slices.Clone(held.Drop[:i]), held.Drop[i+1:]...)
		if _, err = FreeHand(other, grapples); err == nil {
			return h.ID, nil
		}
	}
	return uuid.Nil, nil
}
