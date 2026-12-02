package game

import (
	"context"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// HeldItem is one equipped item record.
type HeldItem struct {
	ID     uuid.UUID
	Name   string
	Shield bool
}

// HeldObjects is what becoming Unconscious does to a character's equipped
// items (SRD 5.2.1 p. 191: an Unconscious creature drops whatever it is
// holding). Drop holds weapons and Shields. Unclassified holds equipped items
// that are neither weapons nor armor, such as a torch or an amulet: they may be
// held or worn, so they stay equipped for the GM to decide. Worn armor is in
// neither. BuildShield is the build's Shield, from which the sheet's AC comes.
type HeldObjects struct {
	Drop, Unclassified []HeldItem
	BuildShield        bool
}

// ReadHeldObjects reads the actor's equipped items, ordered by name, and
// classifies them. An armor record without srd521_id is a Shield when its
// name says so; other armor counts as worn.
func ReadHeldObjects(ctx context.Context, database statedb.DBTX, campaignID, actorID uuid.UUID, lock bool) (HeldObjects, error) {
	var h HeldObjects
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,name,item_type,COALESCE(properties->>'srd521_id','') FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND equipped AND COALESCE((properties->>'srd521_thrown')::int,0)<GREATEST(quantity,1) ORDER BY name,id`+locking, dbutil.ToPgtype(campaignID), dbutil.ToPgtype(actorID))
	if err != nil {
		return h, err
	}
	defer rows.Close()
	for rows.Next() {
		var item HeldItem
		var kind, key string
		if err := rows.Scan(&item.ID, &item.Name, &kind, &key); err != nil {
			return h, err
		}
		item.Shield = kind == "armor" && (key == "shield" || key == "" && strings.Contains(strings.ToLower(item.Name), "shield"))
		switch {
		case kind == "weapon", item.Shield:
			h.Drop = append(h.Drop, item)
		case kind != "armor":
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
