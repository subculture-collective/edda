package game

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// HeldItem is one equipped item record.
type HeldItem struct {
	ID     uuid.UUID
	Name   string
	Shield bool
	// Focus is the kind of Spellcasting Focus the item is, if any.
	Focus      string `json:",omitempty"`
	properties []byte
}

// pactWeapon reports the weapon a Warlock's Pact of the Blade bonds.
func (h HeldItem) pactWeapon() bool {
	var record struct {
		Bonded bool `json:"srd521_pact_weapon"`
	}
	return json.Unmarshal(h.properties, &record) == nil && record.Bonded
}

// HeldObjects is what becoming Unconscious does to a character's equipped
// items (SRD 5.2.1 p. 191: an Unconscious creature drops whatever it is
// holding). Drop lists equipped weapons, Shields, Spellcasting Foci and
// spellbooks, plus known held magic items for Unconscious. Unclassified items stay equipped for adjudication.
// Worn items appear in neither list. BuildShield is the build's Shield, from which the sheet's AC comes.
type HeldObjects struct {
	Drop, Unclassified []HeldItem
	BuildShield        bool
}

// ReadHeldObjects reads the actor's equipped items, ordered by name, and
// classifies them. An armor record without srd521_id is a Shield when its
// name says so; other armor counts as worn.
func ReadHeldObjects(ctx context.Context, database statedb.DBTX, campaignID, actorID uuid.UUID, lock bool) (HeldObjects, error) {
	return readHeldObjects(ctx, database, campaignID, actorID, lock, false)
}

// ReadUnconsciousObjects includes the equipment positions established by
// magic item rules. Attack and grapple admission keep their separate scope.
func ReadUnconsciousObjects(ctx context.Context, database statedb.DBTX, campaignID, actorID uuid.UUID, lock bool) (HeldObjects, error) {
	return readHeldObjects(ctx, database, campaignID, actorID, lock, true)
}

func readHeldObjects(ctx context.Context, database statedb.DBTX, campaignID, actorID uuid.UUID, lock, unconscious bool) (HeldObjects, error) {
	var h HeldObjects
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,name,item_type,COALESCE(properties->>'srd521_id',''),quantity,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND equipped AND COALESCE((properties->>'srd521_thrown')::int,0)<GREATEST(quantity,1) ORDER BY name,id`+locking, dbutil.ToPgtype(campaignID), dbutil.ToPgtype(actorID))
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var item HeldItem
		var kind, key string
		var quantity int
		var properties []byte
		if err := rows.Scan(&item.ID, &item.Name, &kind, &key, &quantity, &properties); err != nil {
			return h, err
		}
		item.Shield = kind == "armor" && (key == "shield" || key == "" && strings.Contains(strings.ToLower(item.Name), "shield"))
		known, isHandItem := srd521.ReadHandItem(properties)
		item.Focus, item.properties = known.Focus, properties
		switch {
		case kind == "weapon", item.Shield, kind == "misc" && isHandItem && quantity == 1:
			h.Drop = append(h.Drop, item)
		case kind != "armor":
			// Never infer a position from a label, arbitrary flags or a stack.
			if unconscious && kind == "misc" && quantity == 1 {
				if record, ok := srd521.DecodeItemRecord(item.ID.String(), properties, true, true); ok && record.ID == key {
					if record.Held {
						h.Drop = append(h.Drop, item)
						continue
					}
					if record.Worn {
						continue
					}
				}
			}
			h.Unclassified = append(h.Unclassified, item)
		}
	}
	if err := rows.Err(); err != nil {
		return h, err
	}
	rows.Close()
	err = database.QueryRow(ctx, `SELECT COALESCE(stats#>'{srd521,shield}'='true'::jsonb,false) FROM player_characters WHERE id=$1 AND campaign_id=$2`, dbutil.ToPgtype(actorID), dbutil.ToPgtype(campaignID)).Scan(&h.BuildShield)
	return h, err
}

// Dropped names what drops, with "a Shield" for a build Shield that no item
// record holds. It is empty when nothing drops.
func (h HeldObjects) Dropped() string {
	names, shield := []string{}, false
	for _, item := range h.Drop {
		names = append(names, item.Name)
		shield = shield || item.Shield
	}
	if h.BuildShield && !shield {
		names = append(names, "a Shield")
	}
	return joinNames(names)
}

// Note tells the GM which equipped items stay equipped unclassified. It is
// empty when there are none.
func (h HeldObjects) Note() string {
	if len(h.Unclassified) == 0 {
		return ""
	}
	names := make([]string, len(h.Unclassified))
	for i, item := range h.Unclassified {
		names[i] = item.Name
	}
	verb, pronoun := "stays", "it is"
	if len(names) > 1 {
		verb, pronoun = "stay", "they are"
	}
	return fmt.Sprintf("%s %s equipped: Edda cannot tell whether %s held or worn, so that needs adjudication.", joinNames(names), verb, pronoun)
}

func joinNames(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}
