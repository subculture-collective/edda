package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PurchasedHealersKitSuffix selects privately authorized aid without changing the legacy Kit contract.
const PurchasedHealersKitSuffix = ":purchased-healers-kit"

func purchasedHealersKitID(entry string) (uuid.UUID, bool) {
	raw, ok := strings.CutSuffix(entry, PurchasedHealersKitSuffix)
	id, err := uuid.Parse(raw)
	return id, ok && err == nil && id != uuid.Nil && id.String() == raw
}

const kitHelperRevision = "kit-helper-v1:"
const purchasedKitToken = "purchased-kit:"

type KitHelperDeclaration struct {
	ActorID      uuid.UUID `json:"actor_id"`
	NPCID        uuid.UUID `json:"npc_id"`
	LocationID   uuid.UUID `json:"location_id"`
	ItemID       uuid.UUID `json:"item_id"`
	Revision     string    `json:"revision"`
	Distance     *int      `json:"distance_feet"`
	Willing      *bool     `json:"willing"`
	Conscious    *bool     `json:"conscious"`
	ClearPath    *bool     `json:"clear_path"`
	AbleToUseKit *bool     `json:"able_to_use_kit"`
}

func (d KitHelperDeclaration) Valid() bool {
	yes := func(v *bool) bool { return v != nil && *v }
	return d.ActorID != uuid.Nil && d.NPCID != uuid.Nil && d.LocationID != uuid.Nil && d.ItemID != uuid.Nil &&
		strings.HasPrefix(d.Revision, kitHelperRevision) && len(d.Revision) == len(kitHelperRevision)+64 &&
		d.Distance != nil && *d.Distance >= 0 && *d.Distance <= 5 && yes(d.Willing) && yes(d.Conscious) && yes(d.ClearPath) && yes(d.AbleToUseKit)
}

type KitHelperChoice struct {
	ID     uuid.UUID     `json:"id"`
	Name   string        `json:"name"`
	Target HealingTarget `json:"-"`
}
type KitHelperItem struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	Revision string    `json:"revision"`
}
type KitHelperScene struct {
	ActorID    uuid.UUID         `json:"actor_id"`
	LocationID uuid.UUID         `json:"location_id"`
	Kits       []KitHelperItem   `json:"kits"`
	Helpers    []KitHelperChoice `json:"helpers"`
}

type kitPurchase struct {
	receipt uuid.UUID
	price   int64
}

func readKitPurchase(raw []byte) (kitPurchase, bool) {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || (len(fields) != 2 && !(len(fields) == 3 && fields[HealersKitUsesKey] != nil)) {
		return kitPurchase{}, false
	}
	var identity string
	var acquisition struct {
		Kind    string `json:"kind"`
		Receipt string `json:"receipt"`
		Price   int64  `json:"price_cp"`
	}
	var keys map[string]json.RawMessage
	if json.Unmarshal(fields["srd521_item"], &identity) != nil || identity != srd521.HealersKitSource ||
		json.Unmarshal(fields["srd521_acquisition"], &keys) != nil || len(keys) != 3 ||
		json.Unmarshal(fields["srd521_acquisition"], &acquisition) != nil || acquisition.Kind != "purchase" ||
		acquisition.Price != 500 {
		return kitPurchase{}, false
	}
	id, err := uuid.Parse(acquisition.Receipt)
	return kitPurchase{id, acquisition.Price}, err == nil && id != uuid.Nil && id.String() == acquisition.Receipt
}
func verifyKitTrade(ctx context.Context, db statedb.DBTX, campaign, actor, id uuid.UUID, raw []byte) (bool, error) {
	p, ok := readKitPurchase(raw)
	if !ok {
		return false, nil
	}
	var operands []byte
	err := db.QueryRow(ctx, `SELECT operands FROM srd521_coin_receipts WHERE action_id=$1 AND campaign_id=$2 AND character_id=$3 AND kind=$4`, p.receipt, campaign, actor, srd521.TradeBuy).Scan(&operands)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var receipt struct {
		Rules   string          `json:"rules_version"`
		Intent  ActionIntent    `json:"intent"`
		Granted uuid.UUID       `json:"granted_item_id"`
		Price   int64           `json:"price_cp"`
		Records []EconomyRecord `json:"records"`
	}
	if json.Unmarshal(operands, &receipt) != nil || receipt.Rules != "srd-5.2.1" || receipt.Intent.ActorID != actor ||
		receipt.Intent.Kind != srd521.TradeBuy || receipt.Granted != id || receipt.Price != p.price || len(receipt.Records) != 1 {
		return false, nil
	}
	offer := receipt.Records[0]
	var facts OfferFacts
	return offer.Kind == RecordOffer && offer.ID != uuid.Nil && offer.ID.String() == receipt.Intent.EntryID &&
		json.Unmarshal(offer.Facts, &facts) == nil && facts.LocationID != uuid.Nil && facts.Direction == srd521.OfferSells &&
		facts.Identity == srd521.HealersKitSource && facts.Base == "" && facts.PriceCP == 0, nil
}

// KitHelperChoices identifies a paid, accessible standard Healer’s Kit and
// independently disclosed eligible helpers. It does not authorize aid.
func KitHelperChoices(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, only *uuid.UUID, lock bool) (*KitHelperScene, error) {
	if c.RulesVersion != domain.RulesVersionSRD521 || c.Status != domain.CampaignStatusActive || pc.UserID == uuid.Nil || pc.UserID != c.CreatedBy || pc.Status != "active" || pc.HP != 0 || pc.CurrentLocationID == nil {
		return nil, nil
	}
	_, saves, _, ok, err := prepareZeroHPAction(ctx, db, c, pc, ActionIntent{ActorID: pc.ID, Kind: srd521.AllyAid}, false, zeroHPReasons{Unconscious: "An Unconscious patient at 0 Hit Points is required."})
	if err != nil || !ok || saves.Dead || saves.Stable {
		return nil, err
	}
	out := &KitHelperScene{ActorID: pc.ID, LocationID: *pc.CurrentLocationID, Kits: []KitHelperItem{}, Helpers: []KitHelperChoice{}}
	locks := ""
	if lock {
		locks = " FOR UPDATE OF n,loc"
	}
	rows, err := db.Query(ctx, `SELECT n.id,n.name,n.hp,n.updated_at,n.properties,n.stats,loc.updated_at::text
 FROM npcs n JOIN locations loc ON loc.id=n.location_id AND loc.campaign_id=n.campaign_id
 WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND (n.hp IS NULL OR n.hp>0)
 AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved))
 ORDER BY n.id`+locks, c.ID, out.LocationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var bindings []any
	for rows.Next() {
		var t HealingTarget
		var props, stats []byte
		var sceneRev string
		var knownHP *int
		if err = rows.Scan(&t.ID, &t.Name, &knownHP, &t.UpdatedAt, &props, &stats, &sceneRev); err != nil {
			return nil, err
		}
		if strings.TrimSpace(t.Name) == "" || !faithDisclosedCreature(props) || !medicineHelperConscious(props) || !medicineHelperConscious(stats) {
			continue
		}
		// The runtime has no arbitrary NPC hand inventory. The signed GM
		// declaration must explicitly approve this creature handling this item.
		out.Helpers = append(out.Helpers, KitHelperChoice{t.ID, t.Name, t})
		bindings = append(bindings, []any{t.ID, knownHP, t.UpdatedAt, sceneRev})
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	// Resolve accessibility and the current use count through the same
	// native reader as confirmation. This also locks kit and custody facts.
	rows, err = db.Query(ctx, `SELECT id FROM items WHERE campaign_id=$1 AND player_character_id=$2
	AND item_type='misc' AND rarity='common' AND quantity=1 AND NOT equipped
	AND properties->>'srd521_item'=$3 AND ($4::uuid IS NULL OR id=$4) ORDER BY id`,
		c.ID, pc.ID, srd521.HealersKitSource, only)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		items = append(items, id)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	now, err := ReadSpellClock(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	for _, id := range items {
		kit, err := readHealersKit(ctx, db, c.ID, pc.ID, id, lock)
		if err != nil {
			return nil, err
		}
		if kit == nil {
			continue
		}
		bought, err := verifyKitTrade(ctx, db, c.ID, pc.ID, id, kit.Properties)
		if err != nil {
			return nil, err
		}
		if !bought {
			continue
		}
		// Monotonic native use count and last item update prohibit stale
		// reuse even if the patient later falls unconscious again.
		raw, err := json.Marshal([]any{c.ID, c.UpdatedAt, pc.ID, pc.UpdatedAt, out.LocationID,
			id, kit.Updated, kit.Uses, kit.Properties, bindings, now})
		if err != nil {
			return nil, err
		}
		out.Kits = append(out.Kits, KitHelperItem{id, "Healer’s Kit", fmt.Sprintf("%s%x", kitHelperRevision, sha256.Sum256(raw))})
	}
	return out, nil
}

func readPurchasedKitHelpers(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, id uuid.UUID, lock bool) ([]HealingTarget, error) {
	scene, err := KitHelperChoices(ctx, db, c, pc, &id, lock)
	if err != nil || scene == nil || len(scene.Kits) != 1 {
		return nil, err
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	rows, err := db.Query(ctx, `SELECT token,npc_id,revision,distance_feet FROM srd521_kit_helper_rulings WHERE campaign_id=$1 AND actor_id=$2 AND item_id=$3 AND location_id=$4 ORDER BY npc_id`+suffix, c.ID, pc.ID, id, scene.LocationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var targets []HealingTarget
	for rows.Next() {
		var token, npc uuid.UUID
		var revision string
		var distance int
		if err = rows.Scan(&token, &npc, &revision, &distance); err != nil {
			return nil, err
		}
		if revision != scene.Kits[0].Revision || token == uuid.Nil || distance < 0 || distance > 5 {
			continue
		}
		for _, choice := range scene.Helpers {
			if choice.ID != npc {
				continue
			}
			t := choice.Target
			sight := true
			t.Space = combat.Space{DistanceFeet: &distance, LineOfSight: &sight, Cover: "none", Revision: purchasedKitToken + fmt.Sprintf("%x", sha256.Sum256([]byte(token.String()+":"+revision)))}
			targets = append(targets, t)
		}
	}
	return targets, rows.Err()
}

// IsPurchasedKitHelper identifies the private, prepared Kit-helper branch.
// A fingerprint distinguishes its receipt shape; it does not authorize a cast.
func IsPurchasedKitHelper(t HealingTarget) bool {
	return strings.HasPrefix(t.Space.Revision, purchasedKitToken)
}
