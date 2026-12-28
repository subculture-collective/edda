package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type ammoRow struct {
	ID                         uuid.UUID
	Name                       string
	Qty                        int
	Props                      json.RawMessage
	Updated                    time.Time
	Slug, Identity             string
	Store, Encounter, Location uuid.UUID
	Spent                      int
	Malformed                  bool
	Cargo                      bool
	MeasuredPieceVolume        int64
	// Shot is the magic ammunition the row is, or nil.
	Shot *srd521.MagicShot
}

func parseAmmoRow(raw []byte) (slug string, store, enc, loc uuid.UUID, spent int, malformed bool) {
	var p map[string]json.RawMessage
	if json.Unmarshal(raw, &p) != nil {
		return "", store, enc, loc, 0, true
	}
	var short, canonical, unit string
	_ = json.Unmarshal(p["srd521_id"], &short)
	_ = json.Unmarshal(p["srd521_item"], &canonical)
	_ = json.Unmarshal(p[AmmunitionUnitKey], &unit)
	if shot, ok := srd521.ReadShot(raw); ok {
		slug, canonical, short = shot.Slug, "", shot.Slug
	} else if _, shortPresent := p["srd521_id"]; shortPresent && p["srd521_item"] != nil {
		return "", store, enc, loc, 0, true
	}
	if canonical != "" {
		var acq struct {
			Kind string `json:"kind"`
		}
		_ = json.Unmarshal(p["srd521_acquisition"], &acq)
		if unit == "piece" && acq.Kind == "purchase" {
			slug, _ = srd521.AmmunitionBundle(canonical)
		}
	} else {
		short = strings.TrimPrefix(short, "ammunition/variant/")
		slug, _ = srd521.AmmunitionBundle(srd521.AmmunitionVariantPrefix + short)
	}
	for _, value := range []struct {
		key string
		out *uuid.UUID
	}{{srd521.AmmoStoreKey, &store}, {srd521.AmmoEncounterKey, &enc}, {srd521.AmmoLocationKey, &loc}} {
		if v, ok := p[value.key]; ok {
			if json.Unmarshal(v, value.out) != nil || *value.out == uuid.Nil {
				return slug, store, enc, loc, 0, true
			}
		}
	}
	if v, ok := p[ExpendedKey]; ok && (json.Unmarshal(v, &spent) != nil || spent < 0) {
		return slug, store, enc, loc, 0, true
	}
	if (enc == uuid.Nil) != (loc == uuid.Nil) || (enc != uuid.Nil && (slug == "" || spent == 0)) || (store != uuid.Nil && slug == "") {
		malformed = true
	}
	return
}

// AmmunitionKind is the kind of ammunition an item record is, or "".
func AmmunitionKind(properties []byte) string {
	slug, _, _, _, _, _ := parseAmmoRow(properties)
	return slug
}

func readAmmoRows(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool) ([]ammoRow, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF i"
	}
	rows, err := db.Query(ctx, `SELECT i.id,i.name,i.quantity,i.properties,i.updated_at,COALESCE((p.stats->'srd521_backpack_volumes'->>i.id::text)::bigint,0) FROM items i JOIN player_characters p ON p.id=i.player_character_id AND p.campaign_id=i.campaign_id WHERE i.campaign_id=$1 AND i.player_character_id=$2 AND i.item_type='misc' AND (i.rarity='common' OR i.properties->>'srd521_item' LIKE '%/ammunition-%' OR i.properties->>'srd521_item' LIKE '%/efficient-quiver/%') AND i.quantity>=0 ORDER BY i.id`+suffix, campaign, actor)
	if err != nil {
		return nil, err
	}
	var out []ammoRow
	for rows.Next() {
		var r ammoRow
		if err = rows.Scan(&r.ID, &r.Name, &r.Qty, &r.Props, &r.Updated, &r.MeasuredPieceVolume); err != nil {
			rows.Close()
			return nil, err
		}
		r.Slug, r.Store, r.Encounter, r.Location, r.Spent, r.Malformed = parseAmmoRow(r.Props)
		if shot, ok := srd521.ReadShot(r.Props); ok {
			shot.ItemID = r.ID.String()
			r.Shot = &shot
		}
		if i := ReadItemIdentity(r.Props); !i.Unreadable && !i.CoinRecord && i.Base == "" && i.Barding == "" {
			r.Identity = i.Identity
		}
		if r.Slug != "" || srd521.MixesAmmunition(r.Identity) || r.Identity == srd521.EquipmentIdentityForSlug("quiver") || r.Identity == srd521.EquipmentIdentityForSlug("case-crossbow-bolt") || r.Identity == srd521.PouchIdentity || r.Store != uuid.Nil || r.Encounter != uuid.Nil {
			out = append(out, r)
		}
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	transports, err := ReadTransports(ctx, db, campaign, lock)
	if err != nil {
		return nil, err
	}
	var gear []gearRecord
	hasPouch := slices.ContainsFunc(out, func(r ammoRow) bool { return r.Identity == srd521.PouchIdentity })
	if hasPouch {
		gear, err = readGear(ctx, db, campaign, actor, false)
		if err != nil {
			return nil, err
		}
	}
	for i := range out {
		out[i].Cargo = carrierOf(transports, out[i].ID) != nil
		if hasPouch && (out[i].Identity == srd521.PouchIdentity || srd521.PouchAmmunition(out[i].Slug)) {
			packed, err := packedOwner(gear, out[i].ID)
			if err != nil {
				return nil, err
			}
			out[i].Cargo = out[i].Cargo || packed != uuid.Nil
		}
	}
	return out, nil
}
func ammoRowByID(rows []ammoRow, id uuid.UUID) *ammoRow {
	for i := range rows {
		if rows[i].ID == id {
			return &rows[i]
		}
	}
	return nil
}
func ammoStoreFits(rows []ammoRow, ammo ammoRow, store uuid.UUID) bool {
	if store == uuid.Nil {
		return true
	}
	s := ammoRowByID(rows, store)
	if s == nil || s.Malformed || s.Cargo || s.Qty != 1 || s.Slug != "" {
		return false
	}
	if s.Identity == srd521.PouchIdentity {
		return pouchAmmunitionFits(rows, ammo, store)
	}
	limit := srd521.AmmunitionCapacity(s.Identity, ammo.Slug)
	if limit <= 0 {
		return false
	}
	total := ammo.Qty
	for _, r := range rows {
		if r.Store != store || r.ID == ammo.ID {
			continue
		}
		if r.Slug != ammo.Slug && !srd521.MixesAmmunition(s.Identity) || r.Malformed || r.Cargo {
			return false
		}
		total += r.Qty
	}
	return total <= limit
}

// Measured volume is a previously authorized measurement of the actual
// owned piece, never an inference from weight, shape, or a player request.
func pouchAmmunitionFits(rows []ammoRow, ammo ammoRow, store uuid.UUID) bool {
	maxWeight, maxVolume, ok := srd521.PouchAmmunitionLimits()
	if !ok {
		return false
	}
	weight := srd521.WholePounds(0)
	var volume int64
	add := func(r ammoRow) bool {
		unit, exact := srd521.AmmunitionPieceWeight(r.Slug)
		if !srd521.PouchAmmunition(r.Slug) || r.Identity != srd521.AmmunitionVariantPrefix+r.Slug || !exact || r.Malformed || r.Cargo || r.Qty < 0 || r.MeasuredPieceVolume <= 0 || int64(r.Qty) > (maxVolume-volume)/r.MeasuredPieceVolume {
			return false
		}
		volume += int64(r.Qty) * r.MeasuredPieceVolume
		weight = weight.Add(unit.Times(int64(r.Qty)))
		return !weight.Over(maxWeight)
	}
	if !add(ammo) {
		return false
	}
	for _, r := range rows {
		if r.Store == store && r.ID != ammo.ID && !add(r) {
			return false
		}
	}
	return true
}

type AmmoStorePlan struct {
	Receipt     srd521.AmmoStoreReceipt
	Ammo, Store uuid.UUID
}
type AmmoRecoveryRow struct {
	ID                       uuid.UUID
	Before, Spent, Recovered int
}
type AmmoRecoveryPlan struct {
	Receipt srd521.AmmoRecoveryReceipt
	Rows    []AmmoRecoveryRow
}

func prepareAmmoAction(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p, err := PrepareCharacterAction(ctx, campaign, pc, ActionIntent{ActorID: intent.ActorID, Kind: srd521.AbilityCheck, Ability: "wisdom"})
	if err != nil {
		return nil, err
	}
	p.Intent = intent
	a := &StoredAction{Preview: p}
	if !p.Available {
		return a, nil
	}
	p.Available, p.Modifier = false, nil
	p.Reason = "Ammunition storage and recovery require a known carried stack."
	if intent != (ActionIntent{Kind: intent.Kind, ActorID: pc.ID, EntryID: intent.EntryID}) {
		return a, nil
	}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	if enc != nil && enc.Status == "active" {
		p.Reason = "Manage or recover ammunition outside encounters."
		return a, nil
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	a.Clock = now
	rows, err := readAmmoRows(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	if intent.Kind == srd521.AmmoStoreAction {
		raw, choice, ok := strings.Cut(intent.EntryID, ":")
		id, e := uuid.Parse(raw)
		if !ok || e != nil {
			return a, nil
		}
		ammo := ammoRowByID(rows, id)
		if ammo == nil || ammo.Slug == "" || ammo.Malformed || ammo.Cargo || (ammo.Qty < 1 && choice != "remove") {
			return a, nil
		}
		// Do not change store capacity while a previous battlefield search is
		// pending; all spent pieces reserve their prior stack until search or a
		// new encounter abandons the opportunity.
		if slices.ContainsFunc(rows, func(r ammoRow) bool { return r.Encounter != uuid.Nil }) {
			p.Reason = "Recover or leave the previous battlefield before changing ammunition stores."
			return a, nil
		}
		var store uuid.UUID
		if choice != "remove" {
			store, e = uuid.Parse(choice)
			if e != nil || store == uuid.Nil || ammo.Store != uuid.Nil || !ammoStoreFits(rows, *ammo, store) {
				if srd521.PouchAmmunition(ammo.Slug) {
					p.Reason = "That owned Pouch cannot hold this whole stack within 6 lb. and one fifth cubic foot; each verified piece needs measured volume."
				} else if s := ammoRowByID(rows, store); s != nil && srd521.MixesAmmunition(s.Identity) {
					p.Reason = fmt.Sprintf("The %s holds %d Arrows, Bolts and things like them in all.", s.Name, srd521.AmmunitionCapacity(s.Identity, "arrows"))
				} else {
					p.Reason = "That known quiver or bolt case cannot hold this whole stack within its 20-piece limit."
				}
				return a, nil
			}
		} else if ammo.Store == uuid.Nil {
			p.Reason = "That ammunition stack is not stored."
			return a, nil
		}
		a.AmmoStore = &AmmoStorePlan{Ammo: id, Store: store, Receipt: srd521.AmmoStoreReceipt{RulesVersion: "srd-5.2.1", Kind: intent.Kind, AmmoID: id.String(), Quantity: ammo.Qty, Stored: store != uuid.Nil}}
		if store != uuid.Nil {
			a.AmmoStore.Receipt.StoreID = store.String()
		}
		p.Options = []string{fmt.Sprintf("Move this entire stack of %d pieces %s an owned matching ammunition store. A Pouch uses actual measured volume and exact piece weight.", ammo.Qty, map[bool]string{true: "into", false: "out of"}[store != uuid.Nil])}
	} else {
		if intent.EntryID != "" || enc == nil || enc.ID == uuid.Nil || pc.CurrentLocationID == nil {
			return a, nil
		}
		participant := slices.ContainsFunc(enc.Actors, func(actor combat.EncounterActor) bool { return actor.ID == pc.ID && actor.Player })
		if !participant {
			p.Reason = "Only a participant in the last completed encounter can search its battlefield."
			return a, nil
		}
		plan := &AmmoRecoveryPlan{Receipt: srd521.AmmoRecoveryReceipt{RulesVersion: "srd-5.2.1", Kind: intent.Kind, EncounterID: enc.ID.String(), TimeBefore: now, TimeAfter: now + srd521.AmmoRecoverySeconds}}
		grouped := map[string][]ammoRow{}
		for _, r := range rows {
			if r.Encounter != enc.ID {
				continue
			}
			if r.Malformed || r.Location != *pc.CurrentLocationID || r.Cargo || r.Slug == "" || !ammoStoreFits(rows, r, r.Store) {
				p.Reason = "The spent ammunition or battlefield is no longer available."
				return a, nil
			}
			// Each kind of magic ammunition is a type of its own.
			kind := r.Slug
			if r.Shot != nil {
				kind = r.Shot.Item
			}
			grouped[kind] = append(grouped[kind], r)
		}
		slugs := []string{}
		for slug := range grouped {
			slugs = append(slugs, slug)
		}
		slices.Sort(slugs)
		for _, slug := range slugs {
			group := grouped[slug]
			total := 0
			for _, r := range group {
				total += r.Spent
			}
			recover := total / 2
			plan.Receipt.Lines = append(plan.Receipt.Lines, srd521.AmmoRecoveryLine{Slug: slug, Spent: total, Recovered: recover})
			remain := recover
			for _, r := range group {
				n := min(r.Spent, remain)
				remain -= n
				plan.Rows = append(plan.Rows, AmmoRecoveryRow{ID: r.ID, Before: r.Qty, Spent: r.Spent, Recovered: n})
			}
		}
		projected := slices.Clone(rows)
		for _, update := range plan.Rows {
			row := ammoRowByID(projected, update.ID)
			row.Qty += update.Recovered
		}
		for _, row := range projected {
			if row.Encounter == enc.ID && !ammoStoreFits(projected, row, row.Store) {
				p.Reason = "Recovered pieces no longer fit their known ammunition store."
				return a, nil
			}
		}
		if len(plan.Rows) == 0 {
			p.Reason = "No spent ammunition from your last encounter can be recovered."
			return a, nil
		}
		a.AmmoRecovery = plan
		p.Options = []string{"Spend one minute searching this battlefield. Recover half of your expended pieces for each ammunition type, rounded down, once."}
		for _, line := range plan.Receipt.Lines {
			p.Options = append(p.Options, fmt.Sprintf("%s: spent %d; recover %d.", line.Slug, line.Spent, line.Recovered))
		}
		p.Costs = []ActionCost{{ResourceID: "campaign-seconds", Amount: srd521.AmmoRecoverySeconds}}
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, now, rows, enc, a.AmmoStore, a.AmmoRecovery})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("ammo-v1:%x", sha256.Sum256(encoded))
	p.SourceIDs = []string{"srd-5.2.1:content/items/ammunition"}
	p.Available, p.Reason, p.CostStatus = true, "", "fixture-only"
	return a, nil
}

// AmmoHoldingReason is shared by the sale/load owners: a stored stack or
// filled quiver/case must be emptied before moving the independent item row.
type AmmoHoldingRow struct {
	ID         uuid.UUID
	Properties []byte
}

func AmmoHoldingReason(raw []byte, item uuid.UUID, all []AmmoHoldingRow) string {
	_, store, enc, _, _, _ := parseAmmoRow(raw)
	if store != uuid.Nil {
		return "Remove this ammunition from its store first."
	}
	if enc != uuid.Nil {
		return "Recover or leave the last battlefield first."
	}
	for _, r := range all {
		_, held, _, _, _, _ := parseAmmoRow(r.Properties)
		if held == item {
			return "Empty this ammunition store first."
		}
	}
	return ""
}

func readAmmoHoldings(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID) ([]AmmoHoldingRow, error) {
	rows, err := db.Query(ctx, `SELECT id,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND properties ? 'srd521_ammo_store' ORDER BY id`, campaign, actor)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AmmoHoldingRow{}
	for rows.Next() {
		var r AmmoHoldingRow
		if err = rows.Scan(&r.ID, &r.Properties); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
