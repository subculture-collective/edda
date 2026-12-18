package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type LampPlan struct {
	Lamp, Oil, Tinderbox uuid.UUID
	OilQuantity          int
	Ignite               bool
	Before, After        srd521.LampFuel
}

func lampEntry(entry string) (uuid.UUID, bool, bool) {
	raw, mode, ok := strings.Cut(entry, ":lamp-")
	id, err := uuid.Parse(raw)
	return id, mode == "ignite", ok && err == nil && id != uuid.Nil && (mode == "ignite" || mode == "extinguish")
}
func lampIdentity(props []byte, kind, rarity string) (string, srd521.LampFuel, bool) {
	var fuel srd521.LampFuel
	if kind != "misc" || rarity != "common" {
		return "", fuel, false
	}
	id := ReadItemIdentity(props)
	var fields map[string]json.RawMessage
	if json.Unmarshal(props, &fields) != nil || id.Unreadable || fields["srd521_id"] != nil && fields["srd521_item"] != nil {
		return "", fuel, false
	}
	for k, v := range fields {
		switch k {
		case "srd521_id", "srd521_item", "srd521_acquisition":
		case srd521.LampFuelKey:
			if id.Identity != srd521.EquipmentIdentityForSlug("lamp") || !decodeLampFuel(v, &fuel) {
				return "", fuel, false
			}
		default:
			return "", fuel, false
		}
	}
	return id.Identity, fuel, true
}

func decodeLampFuel(raw []byte, fuel *srd521.LampFuel) bool {
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) != 2 || fields["remaining_seconds"] == nil || string(fields["remaining_seconds"]) == "null" || fields["lit_at"] == nil {
		return false
	}
	return json.Unmarshal(raw, fuel) == nil
}

type lampInventoryRow struct {
	ID         uuid.UUID
	Identity   string
	Fuel       srd521.LampFuel
	Quantity   int
	Equipped   bool
	Properties json.RawMessage
}

func readLampInventory(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, lock bool) ([]lampInventoryRow, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	rows, err := db.Query(ctx, `SELECT id,properties,item_type,rarity,quantity,equipped FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND (properties->>'srd521_id' IN ('lamp','oil','tinderbox') OR properties->>'srd521_item' IN ($3,$4,$5)) ORDER BY id`+suffix, campaign, actor, srd521.EquipmentIdentityForSlug("lamp"), srd521.EquipmentIdentityForSlug("oil"), srd521.EquipmentIdentityForSlug("tinderbox"))
	if err != nil {
		return nil, err
	}
	var out []lampInventoryRow
	for rows.Next() {
		var i lampInventoryRow
		var kind, rarity string
		if err := rows.Scan(&i.ID, &i.Properties, &kind, &rarity, &i.Quantity, &i.Equipped); err != nil {
			rows.Close()
			return nil, err
		}
		var ok bool
		i.Identity, i.Fuel, ok = lampIdentity(i.Properties, kind, rarity)
		if ok && (i.Identity == srd521.EquipmentIdentityForSlug("lamp") || i.Identity == srd521.EquipmentIdentityForSlug("oil") || i.Identity == srd521.EquipmentIdentityForSlug("tinderbox")) {
			out = append(out, i)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}
	transports, err := ReadTransports(ctx, db, campaign, lock)
	if err != nil {
		return nil, err
	}
	filtered := out[:0]
	for _, i := range out {
		if carrierOf(transports, i.ID) == nil {
			filtered = append(filtered, i)
		}
	}
	return filtered, nil
}
func prepareLamp(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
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
	p.Reason = "Choose one carried Lamp and a valid fuel action."
	id, ignite, ok := lampEntry(intent.EntryID)
	if !ok || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: intent.EntryID}) {
		return a, nil
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	a.Clock = now
	inv, err := readLampInventory(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	plan := &LampPlan{Lamp: id, Ignite: ignite}
	spellLight := readLightEffect(pc.Stats)
	found := false
	for _, i := range inv {
		switch i.Identity {
		case srd521.EquipmentIdentityForSlug("lamp"):
			if i.ID == id && i.Quantity == 1 {
				found = true
				plan.Before = i.Fuel
			}
		case srd521.EquipmentIdentityForSlug("oil"):
			if plan.Oil == uuid.Nil && !i.Equipped && !(spellLight.Active(now) && spellLight.ItemID == i.ID.String()) {
				plan.Oil, plan.OilQuantity = i.ID, i.Quantity
			}
		case srd521.EquipmentIdentityForSlug("tinderbox"):
			if plan.Tinderbox == uuid.Nil {
				plan.Tinderbox = i.ID
			}
		}
	}
	if !found {
		return a, nil
	}
	remaining, burning, err := plan.Before.At(now)
	if err != nil {
		p.Reason = err.Error()
		return a, nil
	}
	if ignite && plan.Tinderbox == uuid.Nil {
		p.Reason = "Ignition needs a carried Tinderbox."
		return a, nil
	}
	needOil := ignite && !burning && remaining == 0
	if needOil && plan.Oil == uuid.Nil {
		p.Reason = "The lamp needs one flask of Oil."
		return a, nil
	}
	if !needOil {
		plan.Oil, plan.OilQuantity = uuid.Nil, 0
	}
	plan.After, err = srd521.ChangeLampFuel(plan.Before, now, ignite, needOil)
	if err != nil {
		p.Reason = err.Error()
		return a, nil
	}
	p.SourceIDs = []string{srd521.EquipmentIdentityForSlug("lamp"), srd521.EquipmentIdentityForSlug("oil")}
	action := "utilize-action"
	text := fmt.Sprintf("Extinguish the Lamp with the Utilize action. It retains %d seconds of fuel.", plan.After.Remaining)
	if ignite {
		action = "bonus-action"
		p.SourceIDs = append(p.SourceIDs, srd521.EquipmentIdentityForSlug("tinderbox"))
		text = fmt.Sprintf("Light the exposed Lamp fuel with the Tinderbox as a Bonus Action. Bright 15 feet, Dim 30 more; %d seconds of fuel remain.", plan.After.Remaining)
	}
	p.Options = []string{text}
	p.Costs = []ActionCost{{ResourceID: action, Amount: 1}}
	if needOil {
		p.Costs = append(p.Costs, ActionCost{ResourceID: "oil-flask", Amount: 1})
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, now, inv, plan})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("lamp-fuel-v1:%x", sha256.Sum256(encoded))
	p.Available, p.Reason, p.CostStatus, p.Targets = true, "", "fixture-only", nil
	a.Item = &ItemPlan{ItemID: id, Lamp: plan, Bonus: ignite, Encounter: true}
	return a, nil
}

// ReadCarriedIllumination combines independent carried sources spatially, not
// their lifecycles. No light is inferred from catalogue metadata or a fuel row.
func ReadCarriedIllumination(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int, lock bool) (*LightEmitter, error) {
	emitter, err := ReadLightEmitter(ctx, db, campaign, pc, now, lock)
	if err != nil {
		return nil, err
	}
	inv, err := readLampInventory(ctx, db, campaign, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	for _, item := range inv {
		if item.Identity != srd521.EquipmentIdentityForSlug("lamp") || item.Quantity != 1 {
			continue
		}
		_, burning, err := item.Fuel.At(now)
		if err != nil || !burning {
			continue
		}
		lamp := &LightEmitter{EffectID: fmt.Sprintf("lamp:%s:%d", item.ID, *item.Fuel.LitAt), ItemID: item.ID.String(), Item: "Lamp", BrightFeet: srd521.LampBrightFeet, DimFeet: srd521.LampDimFeet, Lamp: true}
		if emitter == nil {
			emitter = lamp
			continue
		}
		outer := max(emitter.BrightFeet+emitter.DimFeet, lamp.BrightFeet+lamp.DimFeet)
		emitter.BrightFeet = max(emitter.BrightFeet, lamp.BrightFeet)
		emitter.DimFeet = outer - emitter.BrightFeet
		emitter.EffectID += "+" + lamp.EffectID
		emitter.ItemID += "+" + lamp.ItemID
		emitter.Item += " and Lamp"
		emitter.Lamp = true
	}
	return emitter, nil
}
