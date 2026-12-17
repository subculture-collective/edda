package game

import (
	"context"
	"encoding/json"
	"fmt"
	"math"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// WritingPlan binds one common pen and one single-bottle ink row to the
// selected parchment. The locked inventory order breaks ties deterministically.
type WritingPlan struct {
	Ink, Pen    uuid.UUID
	Pages, Used int
	paper       bool
}

// SheetCount describes one of the two supported batches (SRD 5.2.1,
// pp. 95, 98–99). Word and ink yields are estimates.
func (w WritingPlan) SheetCount() string {
	if w.Pages == 1 {
		return "1 parchment sheet"
	}
	return "10 parchment sheets"
}

func (w WritingPlan) Sources() []string {
	return []string{srd521.EquipmentIdentityForSlug("parchment"), srd521.EquipmentIdentityForSlug("ink-pen"), srd521.EquipmentIdentityForSlug("ink")}
}

const InkUsageKey = "srd521_ink_pages"

func writingSupply(raw []byte, kind, rarity string, equipped bool) (string, int) {
	if equipped || kind != "misc" || rarity != "common" {
		return "", 0
	}
	id := ReadItemIdentity(raw)
	if id.Unreadable {
		return "", 0
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields["srd521_id"] != nil && fields["srd521_item"] != nil {
		return "", 0
	}
	used := 0
	for k, v := range fields {
		switch k {
		case "srd521_id", "srd521_item", "srd521_acquisition":
		case InkUsageKey:
			if id.Identity != srd521.EquipmentIdentityForSlug("ink") || string(v) == "null" || json.Unmarshal(v, &used) != nil || used < 0 || used > math.MaxInt-10 {
				return "", 0
			}
		default:
			return "", 0
		}
	}
	return id.Identity, used
}

type writingItem struct {
	id             uuid.UUID
	identity       string
	quantity, used int
}

func (w *WritingPlan) consider(i writingItem, selected uuid.UUID, carriers []Transport, lit string) {
	if carrierOf(carriers, i.id) != nil || lit == i.id.String() {
		return
	}
	switch i.identity {
	case srd521.EquipmentIdentityForSlug("ink"):
		if w.Ink == uuid.Nil && i.quantity == 1 {
			w.Ink, w.Used = i.id, i.used
		}
	case srd521.EquipmentIdentityForSlug("ink-pen"):
		if w.Pen == uuid.Nil {
			w.Pen = i.id
		}
	case srd521.EquipmentIdentityForSlug("parchment"):
		if i.id == selected && i.quantity >= w.Pages {
			w.paper = true
		}
	}
}

func (w *WritingPlan) preview(p *ActionPreview) {
	p.Reason = "Writing needs carried parchment, an Ink Pen and a separate bottle of Ink outside combat."
	if !w.paper || w.Ink == uuid.Nil || w.Pen == uuid.Nil {
		return
	}
	p.Available, p.Reason, p.Targets, p.CostStatus = true, "", nil, "fixture-only"
	p.Options = []string{fmt.Sprintf("Use %s for about %d handwritten words. This bottle has supplied %d pages. An ounce of ink typically covers about 500 pages.", w.SheetCount(), 250*w.Pages, w.Used)}
	p.Costs = []ActionCost{{ResourceID: "parchment", Amount: w.Pages}}
	p.SourceIDs = w.Sources()
}

func WritingHint(ctx context.Context, db statedb.DBTX, c statedb.Campaign, pc statedb.PlayerCharacter, item statedb.Item) bool {
	if db == nil || c.RulesVersion != "srd-5.2.1" || item.CampaignID != c.ID || item.PlayerCharacterID != pc.ID || item.Quantity < 1 {
		return false
	}
	identity, _ := writingSupply(item.Properties, item.ItemType, item.Rarity, item.Equipped)
	if identity != srd521.EquipmentIdentityForSlug("parchment") {
		return false
	}
	a, err := PrepareStoredAction(ctx, db, campaignToDomain(c), playerCharacterToDomain(pc), ActionIntent{ActorID: dbutil.FromPgtype(pc.ID), Kind: srd521.ItemUse, EntryID: dbutil.FromPgtype(item.ID).String() + ":write-1"}, false)
	return err == nil && a != nil && a.Preview != nil && a.Preview.Available
}
