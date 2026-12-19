package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	// MageHandRulingKey holds the owner-authored, server-validated operation.
	MageHandRulingKey = "srd521_mage_hand_ruling"
	mageHandObjectKey = "srd521_mage_hand"
	mageHandProfile   = "mage-hand-object-v1"
	// MageHandOpenDoor is an unlocked ordinary door operation.
	MageHandOpenDoor = "open-door"
	// MageHandOpenContainer opens a known unlocked container.
	MageHandOpenContainer = "open-container"
	// MageHandStow places an item in an already open container.
	MageHandStow = "stow"
	// MageHandRetrieve takes an item from an already open container.
	MageHandRetrieve = "retrieve"
	// MageHandPour pours a known vial's contents.
	MageHandPour = "pour"
)

// MageHandRuling is the owner-authored, server-validated world binding for
// one Mage Hand point or manipulation. Player input can only select a stored
// ruling through the spell entry.
type MageHandRuling struct {
	Actor         uuid.UUID `json:"actor_id"`
	Location      uuid.UUID `json:"location_id"`
	Revision      string    `json:"revision"`
	PointDistance int       `json:"point_distance_feet"`
	ClearPath     bool      `json:"clear_path"`
	Object        uuid.UUID `json:"object_id,omitempty"`
	Operation     string    `json:"operation,omitempty"`
	MoveFeet      int       `json:"move_feet,omitempty"`
}

func (r MageHandRuling) Fingerprint() string { return cantripDigest(r) }

// Validate checks the closed set of Mage Hand operations. It deliberately
// carries no player-provided lock, contents, or magic-item claims.
func (r MageHandRuling) Validate() error {
	if r.Actor == uuid.Nil || r.Location == uuid.Nil || r.Revision == "" || !r.ClearPath || r.PointDistance < 0 || r.PointDistance > srd521.MageHandRange || r.MoveFeet < 0 || r.MoveFeet > srd521.MageHandMoveFeet {
		return fmt.Errorf("choose a clear point within 30 feet for Mage Hand")
	}
	if r.Operation == "" {
		if r.Object != uuid.Nil {
			return fmt.Errorf("a Mage Hand point cannot name an object")
		}
		return nil
	}
	if r.Object == uuid.Nil || !slices.Contains([]string{MageHandOpenDoor, MageHandOpenContainer, MageHandStow, MageHandRetrieve, MageHandPour}, r.Operation) {
		return fmt.Errorf("choose one supported Mage Hand operation on a known object")
	}
	return nil
}

// MageHandObject is a server-owned property of an already known world object.
// It records only the operation and state the hand may change. Lock state and
// item identity are checked separately against their current records.
type MageHandObject struct {
	Profile      string    `json:"profile"`
	Operation    string    `json:"operation"`
	WeightPounds int       `json:"weight_pounds"`
	Locked       *bool     `json:"locked,omitempty"`
	Open         *bool     `json:"open,omitempty"`
	Stored       *bool     `json:"stored,omitempty"`
	Poured       *bool     `json:"poured,omitempty"`
	Item         uuid.UUID `json:"item_id,omitempty"`
}

func (o MageHandObject) validFor(operation string) bool {
	if o.Profile != mageHandProfile || o.Operation != operation || o.WeightPounds < 0 || o.WeightPounds > srd521.MageHandWeightPounds {
		return false
	}
	switch operation {
	case MageHandOpenContainer:
		return o.Locked != nil && !*o.Locked && o.Open != nil && !*o.Open && o.Stored == nil && o.Poured == nil && o.Item == uuid.Nil
	case MageHandStow:
		return o.Locked == nil && o.Open != nil && *o.Open && o.Stored != nil && !*o.Stored && o.Poured == nil && o.Item != uuid.Nil
	case MageHandRetrieve:
		return o.Locked == nil && o.Open != nil && *o.Open && o.Stored != nil && *o.Stored && o.Poured == nil && o.Item != uuid.Nil
	case MageHandPour:
		return o.Locked == nil && o.Open == nil && o.Stored == nil && o.Poured != nil && !*o.Poured && o.Item != uuid.Nil
	default:
		return false
	}
}

// MageHandPlan is server-only state revalidated during confirmation.
type MageHandPlan struct {
	Ruling    MageHandRuling
	Object    *MageHandObject
	ObjectID  uuid.UUID
	ObjectRaw []byte
	Mark      *srd521.MageHandMark
	Encounter *combat.Encounter
}

func readMageHandRuling(stats []byte) (*MageHandRuling, bool) {
	var r MageHandRuling
	if !readContact(stats, MageHandRulingKey, &r) || r.Validate() != nil {
		return nil, false
	}
	return &r, true
}

func readMageHandObject(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, r MageHandRuling, lock bool) (*MageHandObject, []byte, error) {
	if r.Operation == MageHandOpenDoor {
		return nil, nil, nil
	}
	objects, err := readCohortObjects(ctx, db, c, pc, []uuid.UUID{r.Object}, cohortNeeds{rangeFeet: srd521.MageHandRange}, lock)
	if err != nil || len(objects) != 1 || objects[0].ID != r.Object || objects[0].Distance != r.PointDistance || *objects[0].Object.Attended || objects[0].Object.Magical == nil || *objects[0].Object.Magical {
		return nil, nil, err
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT properties->'`+mageHandObjectKey+`' FROM npcs WHERE id=$1 AND campaign_id=$2 AND location_id=$3`+locking, r.Object, c.ID, *pc.CurrentLocationID).Scan(&raw); err != nil {
		return nil, nil, err
	}
	var o MageHandObject
	if !exactFieldsWith(raw, []string{"profile", "operation", "weight_pounds"}, "locked", "open", "stored", "poured", "item_id") || json.Unmarshal(raw, &o) != nil || !o.validFor(r.Operation) {
		return nil, nil, nil
	}
	if o.Item != uuid.Nil {
		var itemRaw []byte
		if err := db.QueryRow(ctx, `SELECT i.properties
FROM items i JOIN player_characters h ON h.id=i.player_character_id AND h.campaign_id=i.campaign_id
WHERE i.id=$1 AND i.campaign_id=$2 AND i.quantity>0 AND i.properties->'srd521_mage_hand'=jsonb_build_object('object_id',$4::uuid,'weight_pounds',$5::int)
  AND i.player_character_id=$6 AND NOT i.equipped
  AND h.current_location_id=$3 AND h.status='active'`+locking, o.Item, c.ID, *pc.CurrentLocationID, r.Object, o.WeightPounds, pc.ID).Scan(&itemRaw); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, nil, nil
			}
			return nil, nil, err
		}
	}
	return &o, raw, nil
}

func mageHandDoor(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, id uuid.UUID, lock bool) (*KnownDoor, error) {
	doors, err := readKnownDoors(ctx, db, c, pc, lock)
	if err != nil {
		return nil, err
	}
	for i := range doors {
		if doors[i].ID == id && doors[i].Err == nil {
			return &doors[i], nil
		}
	}
	return nil, nil
}

// prepareMageHand reads only a current owner-authored ruling and world facts.
// Confirmation repeats every check under the action lock.
func prepareMageHand(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, now int, lock bool) (string, error) {
	r, ok := readMageHandRuling(pc.Stats)
	if !ok || pc.CurrentLocationID == nil || r.Actor != pc.ID || r.Location != *pc.CurrentLocationID {
		return "Mage Hand needs a current GM-authored point or object ruling within 30 feet.", nil
	}
	verified, err := hasCantripRuling(ctx, db, c.ID, "gm_mage_hand", r.Revision, r.Fingerprint())
	if err != nil {
		return "", err
	}
	if !verified {
		return "Mage Hand needs a confirmed placement.", nil
	}
	if p.Choice != srd521.MageHandManifest && p.Choice != srd521.MageHandUse && p.Choice != srd521.MageHandControl {
		return "Choose a qualified Mage Hand manifest, use, or Magic control.", nil
	}
	if p.Choice == srd521.MageHandManifest && r.Operation != "" {
		return "The ruled Mage Hand operation needs the use option.", nil
	}
	if p.Choice == srd521.MageHandUse && r.Operation == "" {
		return "Mage Hand use needs a ruled manipulation.", nil
	}
	if p.Choice != srd521.MageHandControl && r.MoveFeet != 0 {
		return "Mage Hand moves only with a later Magic action.", nil
	}
	encounter, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return "", err
	}
	p.MageHand = &MageHandPlan{Ruling: *r, Encounter: encounter}
	if p.Choice == srd521.MageHandControl {
		var stored struct {
			Mark *srd521.MageHandMark `json:"srd521_mage_hand"`
		}
		if json.Unmarshal(pc.Stats, &stored) != nil || stored.Mark == nil || !stored.Mark.Live(pc.ID, pc.CurrentLocationID, now, stored.Mark.Distance) {
			return "Magic control needs your live Mage Hand within 30 feet.", nil
		}
		var confirmed bool
		err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM turn_attempts
   WHERE campaign_id=$1 AND id=$2 AND status='completed'
   AND final_result#>>'{AppliedToolCalls,0,Result,receipt,mage_hand,cast}'=$3
   AND final_result#>>'{AppliedToolCalls,0,Result,receipt,mage_hand,end}'=$4)`,
			c.ID, stored.Mark.Cast, stored.Mark.Cast.String(), strconv.Itoa(stored.Mark.End)).Scan(&confirmed)
		if err != nil {
			return "", err
		}
		if !confirmed {
			return "Magic control needs your confirmed Mage Hand cast.", nil
		}
		if r.MoveFeet != mageHandDistance(stored.Mark.Distance, r.PointDistance) {
			return "Mage Hand movement must match the ruled change in distance.", nil
		}
		if encounter != nil && encounter.Status == "active" {
			if stored.Mark.Encounter != encounter.ID || stored.Mark.Round >= encounter.Round || encounter.Active().ID != pc.ID {
				return "Magic control needs your next turn in the same encounter.", nil
			}
		} else if stored.Mark.Clock >= now {
			return "Magic control needs a later authoritative spell clock.", nil
		}
		p.MageHand.Mark = stored.Mark
	}
	if r.Operation == "" {
		p.Targets = []CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}
		return "", nil
	}
	if r.Operation == MageHandOpenDoor {
		door, err := mageHandDoor(ctx, db, c, pc, r.Object, lock)
		if err != nil {
			return "", err
		}
		if door == nil {
			return "Mage Hand needs a known ordinary unlocked door.", nil
		}
		if door.Facts.Locked == nil || *door.Facts.Locked || door.Facts.State != srd521.DoorClosed {
			return "Mage Hand can open only a known ordinary unlocked closed door.", nil
		}
		if door.Facts.DistanceFeet == nil || *door.Facts.DistanceFeet != r.PointDistance {
			return "Mage Hand needs a current exact door distance.", nil
		}
		p.MageHand.ObjectID = door.ID
		p.MageHand.ObjectRaw = door.Raw
	} else {
		o, raw, err := readMageHandObject(ctx, db, c, pc, *r, lock)
		if err != nil {
			return "", err
		}
		if o == nil {
			return "Mage Hand needs a known eligible nonmagical object and existing item facts.", nil
		}
		p.MageHand.Object, p.MageHand.ObjectID, p.MageHand.ObjectRaw = o, r.Object, raw
	}
	p.Targets = []CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}
	return "", nil
}

func mageHandDistance(from, to int) int {
	if from < to {
		return to - from
	}
	return from - to
}
