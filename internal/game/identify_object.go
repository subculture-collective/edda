package game

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"io"
	"slices"
)

func readIdentifyRuling(stats []byte, location *uuid.UUID) *srd521.IdentifyRuling {
	if location == nil {
		return nil
	}
	var outer map[string]json.RawMessage
	if json.Unmarshal(stats, &outer) != nil {
		return nil
	}
	var r srd521.IdentifyRuling
	d := json.NewDecoder(bytes.NewReader(outer[srd521.IdentifyTouchKey]))
	d.DisallowUnknownFields()
	if d.Decode(&r) != nil || d.Decode(new(any)) != io.EOF || r.Validate(location.String()) != nil {
		return nil
	}
	return &r
}

type IdentifyFinding struct {
	Item uuid.UUID
	Info srd521.IdentifiedObject
	Raw  []byte
}

func ReadIdentifyFinding(ctx context.Context, db statedb.DBTX, campaign, actor, item uuid.UUID, now int, lock bool) (*IdentifyFinding, error) {
	var raw []byte
	var name string
	var equipped bool
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	if err := db.QueryRow(ctx, `SELECT name,properties,equipped FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND id=$3 AND quantity=1`+suffix, campaign, actor, item).Scan(&name, &raw, &equipped); err != nil {
		return nil, err
	}
	record, valid := srd521.DecodeItemRecord(item.String(), raw, true, equipped)
	if !valid {
		return nil, nil
	}
	var properties map[string]json.RawMessage
	if json.Unmarshal(raw, &properties) != nil {
		return nil, nil
	}
	// A class-feature-bound object is outside these named item/spell owners;
	// never describe it as an ordinary nonmagical object.
	if properties[srd521.SacredWeaponKey] != nil || properties[srd521.PactWeaponKey] != nil {
		return nil, nil
	}
	// Missing charge storage is the source owner's printed starting state;
	// an explicitly unknown/null count is not that default.
	if charge := properties[srd521.ItemChargesKey]; charge != nil && string(charge) == "null" {
		return nil, nil
	}
	r, pinned := srd521.IdentifyPinnedItem(record.ID, record)
	if !pinned && record.ID != srd521.MissileWandID && record.ID != srd521.WandOfMagicDetectionID {
		if magic, ok := srd521.IdentifyMagicItem(raw); ok {
			r, pinned = magic, true
		}
	}
	known := pinned
	if !known {
		// A source-linked ordinary object is not an unknown magic item.
		if id := srd521.EquipmentIdentityForSlug(record.ID); id != "" {
			if _, err := srd521.EquipmentListingFor(id); err == nil {
				known = true
				r.Name = name
				r.Ongoing = []string{}
				r.Properties = []string{}
			}
		}
	}
	if record.ID == srd521.GoodberrySpell {
		if !srd521.GoodberryLive(raw, now) {
			return nil, nil
		}
		known = true
		r.Name = "Goodberry"
		r.Ongoing = []string{"Goodberry"}
		r.Properties = []string{"A spell-infused berry lasts one day; eating one with a Bonus Action provides nourishment for one day and restores one Hit Point."}
		r.CreatedBy = "Goodberry"
	}
	if !known {
		return nil, nil
	}
	// These are the live object spell owners, not an inferred catalogue list.
	if v := properties[srd521.ContinualFlameKey]; len(v) > 0 {
		var effect srd521.ContinualFlameEffect
		if json.Unmarshal(v, &effect) != nil || effect.CastID == "" || effect.CasterID == "" || effect.StartedAt < 0 || effect.StartedAt > now {
			return nil, nil
		}
		r.Ongoing = append(r.Ongoing, "Continual Flame")
		r.Properties = append(r.Properties, srd521.ContinualFlameLight)
	}
	if v := properties["srd521_magic_weapon"]; len(v) > 0 {
		var effect MagicWeaponEffect
		if json.Unmarshal(v, &effect) != nil || effect.CastID == "" || effect.CasterID == uuid.Nil || effect.StartedAt < 0 || effect.ExpiresAt-effect.StartedAt != srd521.MagicWeaponDurationSeconds || effect.Bonus < 1 || effect.Bonus > 3 {
			return nil, nil
		}
		if bonus := MagicWeaponBonus(raw, now); bonus > 0 {
			r.Ongoing = append(r.Ongoing, "Magic Weapon")
			r.Properties = append(r.Properties, fmt.Sprintf("Magic Weapon grants +%d to attack and damage rolls while live.", bonus))
		}
	}
	if v := properties[srd521.ShillelaghKey]; len(v) > 0 {
		var effect srd521.ShillelaghEffect
		if json.Unmarshal(v, &effect) != nil || effect.CastID == "" || effect.CasterID == "" || effect.StartedAt < 0 || effect.ExpiresAt-effect.StartedAt != srd521.ShillelaghSeconds {
			return nil, nil
		}
		if weapon, ok := srd521.HandWeapon(raw); ok && equipped && effect.Live(now) && srd521.ShillelaghWeapon(weapon.ID) {
			r.Ongoing = append(r.Ongoing, "Shillelagh")
		}
	}
	if marks, e := srd521.DecodeSummonsMarks(raw); e != nil {
		return nil, nil
	} else if len(marks) > 0 {
		for _, m := range marks {
			if m.Object != item || m.StartedAt > now {
				return nil, nil
			}
		}
		r.Ongoing = append(r.Ongoing, "Instant Summons")
	}
	if marks, e := srd521.DecodeMagicMouthMarks(raw); e != nil {
		return nil, nil
	} else if len(marks) > 0 {
		for _, m := range marks {
			if m.Declaration.Object != item || m.StartedAt > now {
				return nil, nil
			}
		}
		r.Ongoing = append(r.Ongoing, "Magic Mouth")
	}
	// Read only the item-bound Light records, never other characters' stats.
	lights, err := db.Query(ctx, `SELECT stats#>'{srd521,casting,light}' FROM player_characters WHERE campaign_id=$1 AND stats#>>'{srd521,casting,light,item_id}'=$2 ORDER BY id`+suffix, campaign, item.String())
	if err != nil {
		return nil, err
	}
	defer lights.Close()
	for lights.Next() {
		var data []byte
		var light srd521.LightEffect
		if err := lights.Scan(&data); err != nil {
			return nil, err
		}
		if json.Unmarshal(data, &light) != nil || light.Validate() != nil {
			return nil, nil
		}
		if light.Active(now) && !slices.Contains(r.Ongoing, "Light") {
			r.Ongoing = append(r.Ongoing, "Light")
			r.Properties = append(r.Properties, "Light makes the object shed bright light in 20 feet and dim light 20 feet farther; an opaque covering blocks the light.")
		}
	}
	if err := lights.Err(); err != nil {
		return nil, err
	}
	if !pinned && r.CreatedBy == "" && len(r.Ongoing) == 0 {
		r.Properties = append(r.Properties, "This source-linked ordinary object has no magic properties.")
	} else if !pinned {
		no := false
		r.AttunementRequired = &no
	}
	return &IdentifyFinding{Item: item, Info: r, Raw: raw}, nil
}
func prepareIdentify(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	const reason = "Identify needs one supported known object that you can touch throughout the entire casting, ruled by the GM."
	r := readIdentifyRuling(pc.Stats, pc.CurrentLocationID)
	if r == nil {
		return reason, nil
	}
	seconds := 60
	if srd521.IsRitualChoice(plan.Choice) {
		seconds += 600
	}
	plan.Targets = nil
	for _, touch := range r.Items {
		if !r.CanTouch(touch.ItemID, seconds) {
			continue
		}
		// The ruling's item is owned and known, revalidated at both boundaries.
		var name string
		if err := db.QueryRow(ctx, `SELECT name FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND id=$3 AND quantity=1`, campaign.ID, pc.ID, touch.ItemID).Scan(&name); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return "", err
		}
		f, err := ReadIdentifyFinding(ctx, db, campaign.ID, pc.ID, touch.ItemID, now+seconds, lock)
		if err != nil {
			return "", err
		}
		if f == nil {
			continue
		}
		plan.Identify = append(plan.Identify, *f)
		plan.Targets = append(plan.Targets, CohortTarget{ID: touch.ItemID, Name: name, Kind: "item", Raw: f.Raw})
	}
	if len(plan.Targets) == 0 {
		return reason, nil
	}
	pearl, err := readCostlyItem(ctx, db, campaign.ID, pc.ID, srd521.IdentifyPearlID, srd521.IdentifyPearlGP, lock)
	if err != nil {
		return "", err
	}
	if pearl == nil {
		return "Identify requires a pearl you own worth 100 GP or more; it is not consumed.", nil
	}
	plan.Material = pearl
	return "", nil
}
