package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CarriedWeight is a closed-world authority used only by a confirmed yield.
// Unknown inventory/identity, species, size or conflicting cargo is a refusal,
// not an estimate. This does not impose a general inventory pickup policy.
type CarriedWeight struct {
	Current, Capacity srd521.Pounds
	Strength          int
	Size              string
	Basis             []carriedRow
	Transports        []Transport
}

type carriedRow struct {
	ID           uuid.UUID
	Kind, Rarity string
	Quantity     int
	Equipped     bool
	Properties   json.RawMessage
}

func ReadPCCarry(ctx context.Context, db statedb.DBTX, pc domain.PlayerCharacter, at int, lock bool) (*CarriedWeight, string, error) {
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &env) != nil {
		return nil, "The character's carrying facts are unreadable.", nil
	}
	b := env.Build
	// A species can change carrying capacity. Do not guess it from a descriptive
	// name.
	known := srd521.OriginSpecies(pc.Stats) != ""
	if b.FeatSelection != nil && b.FeatSelection.Species != "" {
		known = b.FeatSelection.Resourceful()
	}
	if !known || b.Multiclass != nil {
		return nil, "No carrying capacity is recorded for this character.", nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return nil, "The character's carrying ability cannot be derived.", nil
	}
	if err = ApplyRangerSpellEffects(ctx, db, pc.CampaignID, pc.ID, at, sheet); err != nil {
		return nil, "", err
	}
	// A source-owned size modifier is read at arrival, not assumed to persist.
	if sheet.Size == "" {
		return nil, "A trusted creature size is required to determine carrying capacity.", nil
	}
	ability := sheet.Abilities["strength"]
	size := srd521.CarryingSize(sheet)
	cap, err := srd521.CreatureCarryCapacity(ability.Score, size)
	if err != nil {
		return nil, "The character's carrying capacity is unknown.", nil
	}
	out := &CarriedWeight{Current: srd521.WholePounds(0), Capacity: cap, Strength: ability.Score, Size: size}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	rows, err := db.Query(ctx, `SELECT id,item_type,rarity,quantity,equipped,properties FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 ORDER BY id`+suffix, pc.CampaignID, pc.ID)
	if err != nil {
		return nil, "", err
	}
	out.Basis, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (carriedRow, error) {
		var r carriedRow
		err := row.Scan(&r.ID, &r.Kind, &r.Rarity, &r.Quantity, &r.Equipped, &r.Properties)
		return r, err
	})
	if err != nil {
		return nil, "", err
	}
	out.Transports, err = ReadTransports(ctx, db, pc.CampaignID, lock)
	if err != nil {
		return nil, "", err
	}
	wornArmor, wornShield := b.Armor, b.Shield
	if b.FeatSelection != nil {
		wornArmor, wornShield = b.FeatSelection.Armor, b.FeatSelection.Shield
	}
	armor, shield := wornArmor == "none" || wornArmor == "", !wornShield
	coinsSeen := false
	gear := make([]gearRecord, 0, len(out.Basis))
	for _, row := range out.Basis {
		gear = append(gear, gearRecord{ID: row.ID, Quantity: row.Quantity, Equipped: row.Equipped, Properties: row.Properties})
	}
	checkedCarriers := map[uuid.UUID]bool{}
	for _, r := range out.Basis {
		identity := ReadItemIdentity(r.Properties)
		magic, isMagic := srd521.ReadMagicItem(r.Properties)
		isMagic = isMagic && magic.Playable()
		if identity.Unreadable || r.Rarity != "common" && !isMagic || r.Quantity < 1 {
			return nil, "A carried item's exact weight or properties are unknown.", nil
		}
		var keys map[string]json.RawMessage
		if json.Unmarshal(r.Properties, &keys) != nil {
			return nil, "A carried item's exact identity is unknown.", nil
		}
		weight := srd521.WholePounds(0)
		switch {
		case len(keys) == 1 && string(keys[StoryItemKey]) == "true":
			// An object that matters only to the story weighs nothing.
		case identity.CoinRecord:
			if coinsSeen || r.Quantity != 1 || identity.Equipment {
				return nil, "The coin holding is ambiguous.", nil
			}
			for key := range keys {
				if !slices.ContainsFunc(coinFields, func(field struct{ denomination, field string }) bool { return field.field == key }) {
					return nil, "The coin holding includes unqualified properties.", nil
				}
			}
			coins, err := parseCoinRecord(r.Properties)
			if err != nil {
				return nil, "The coin holding is unreadable.", nil
			}
			coinsSeen = true
			weight = srd521.CoinWeight(coins)
		case isMagic:
			var known bool
			if weight, known = magic.Weight(r.Quantity); !known {
				return nil, "A carried magic item's weight is unknown.", nil
			}
			if r.Equipped && r.Quantity == 1 && magic.Base != "" {
				armor = armor || magic.Base == wornArmor
				shield = shield || magic.Base == "shield"
			}
		default:
			// Restrict weight authority to canonical mundane rows with no unknown
			// modifiers or untracked contents; never use display names.
			for key := range keys {
				if !slices.Contains([]string{"srd521_id", "srd521_item", "srd521_acquisition", "value_gp"}, key) {
					return nil, "A carried item includes unqualified weight or contents.", nil
				}
			}
			if keys["srd521_id"] != nil && keys["srd521_item"] != nil {
				return nil, "A carried item has conflicting identities.", nil
			}
			listing, e := srd521.EquipmentListingFor(identity.Identity)
			if e != nil || listing.Identity == "" || identity.Base != "" || identity.Barding != "" || identity.Crafted {
				return nil, "A carried item's exact mundane weight is unknown.", nil
			}
			weight, e = srd521.CargoWeight(srd521.CargoRecord{Identity: identity.Identity, ListedUnit: identity.Bought, Quantity: r.Quantity})
			if e != nil {
				return nil, "A carried item's exact weight or contents are unknown.", nil
			}
			if r.Equipped && r.Quantity == 1 {
				armor = armor || identity.Identity == srd521.EquipmentIdentityForSlug(wornArmor)
				shield = shield || identity.Identity == srd521.EquipmentIdentityForSlug("shield")
			}
		}
		// Every candidate must be owned and weighed even when it is cargo. An
		// ambiguous or stale carrier never makes weight silently disappear.
		var seen int
		for _, tr := range out.Transports {
			if tr.State.Arrangement == nil {
				continue
			}
			for _, entry := range tr.State.Arrangement.Cargo {
				if entry.ItemID != r.ID {
					continue
				}
				seen++
				if !checkedCarriers[tr.ID] {
					reason, e := outOfDate(out.Transports, tr, gear)
					if e != nil {
						return nil, "", e
					}
					if reason != "" {
						return nil, "A cargo arrangement is out of date.", nil
					}
					checkedCarriers[tr.ID] = true
				}
				if !tr.OwnedBy(pc.ID) || r.Equipped || identity.CoinRecord || entry.Quantity != r.Quantity || entry.Weight != weight {
					return nil, "A cargo assignment is ambiguous or out of date.", nil
				}
			}
		}
		if seen > 1 {
			return nil, "A cargo item is assigned to multiple carriers.", nil
		}
		if seen == 0 {
			out.Current = out.Current.Add(weight)
		}
	}
	if !armor || !shield {
		return nil, "Worn armor or Shield is not reconciled with carried inventory.", nil
	}
	if out.Current.GreaterThan(out.Capacity) {
		return nil, fmt.Sprintf("The known carried load %s already exceeds capacity %s.", out.Current, out.Capacity), nil
	}
	return out, "", nil
}

type ForagePlan struct {
	Declaration uuid.UUID
	Rations     int
	Load        *CarriedWeight
}

func prepareForage(ctx context.Context, db statedb.DBTX, pc domain.PlayerCharacter, route srd521.TravelRoute, at int, lock bool) (*ForagePlan, string, error) {
	id, err := uuid.Parse(route.ForageDeclaration)
	if err != nil || id == uuid.Nil || route.ForageRations == nil {
		return nil, "This forest yield has no authorized declaration.", nil
	}
	load, reason, err := ReadPCCarry(ctx, db, pc, at, lock)
	if err != nil || load == nil {
		return nil, reason, err
	}
	qty := *route.ForageRations
	yield, err := srd521.CargoWeight(srd521.CargoRecord{Identity: srd521.EquipmentIdentityForSlug("rations"), Quantity: qty})
	if err != nil {
		return nil, "The declared yield has no exact source weight.", nil
	}
	if load.Current.Add(yield).GreaterThan(load.Capacity) {
		return nil, "The declared yield exceeds the character's known carrying capacity.", nil
	}
	return &ForagePlan{Declaration: id, Rations: qty, Load: load}, "", nil
}
