package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type LampPlan struct {
	Lamp, Oil, Tinderbox uuid.UUID
	OilQuantity          int
	Slug                 string
	Ignite               bool
	Hood                 string
	Before, After        srd521.LampFuel
	// Stack is how many Candles or Torches the row holds when one of them is
	// taken out to be lit, else 0.
	Stack int
}

func lampEntry(entry string) (uuid.UUID, string, bool) {
	raw, mode, ok := strings.Cut(entry, ":lamp-")
	id, err := uuid.Parse(raw)
	return id, mode, ok && err == nil && id != uuid.Nil && (mode == "ignite" || mode == "extinguish" || mode == "lower" || mode == "raise")
}

type carriedFlame struct {
	Slug, Label string
	Bright, Dim int
}

var carriedFlames = []carriedFlame{
	{"lamp", "Lamp", srd521.LampBrightFeet, srd521.LampDimFeet},
	{srd521.HoodedLantern, "Hooded Lantern", 30, 30},
	{srd521.BullseyeLantern, "Bullseye Lantern", 60, 60},
	{srd521.LanternOfRevealingID, "Lantern of Revealing", srd521.LanternRevealsFeet, 30},
	{"candle", "Candle", 5, 5},
	{"torch", "Torch", 20, 20},
}

func oilFuel(slug string) bool {
	return slug == "lamp" || slug == srd521.BullseyeLantern || hooded(slug)
}

// hooded reports a lantern whose hood can be lowered.
func hooded(slug string) bool {
	return slug == srd521.HoodedLantern || slug == srd521.LanternOfRevealingID
}

func carriedFlameFor(identity string) (carriedFlame, bool) {
	for _, source := range carriedFlames {
		if srd521.EquipmentIdentityForSlug(source.Slug) == identity {
			return source, true
		}
	}
	return carriedFlame{}, false
}

func lampIdentity(props []byte, kind, rarity string) (string, srd521.LampFuel, bool) {
	var fuel srd521.LampFuel
	id := ReadItemIdentity(props)
	// The Lantern of Revealing is the one magic item among them, whose record names it
	// twice.
	magic := id.Identity == srd521.EquipmentIdentityForSlug(srd521.LanternOfRevealingID)
	// A lit Torch is also a weapon.
	if kind != "misc" && !(kind == "weapon" && id.Identity == srd521.EquipmentIdentityForSlug(srd521.Torch)) || rarity != "common" && !magic {
		return "", fuel, false
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(props, &fields) != nil || id.Unreadable || !magic && fields["srd521_id"] != nil && fields["srd521_item"] != nil {
		return "", fuel, false
	}
	for k, v := range fields {
		switch k {
		case "srd521_id", "srd521_item", "srd521_acquisition":
		case srd521.LampFuelKey:
			flame, known := carriedFlameFor(id.Identity)
			if !known || !decodeLampFuel(v, &fuel) || (fuel.HoodLowered && !hooded(flame.Slug)) || (!oilFuel(flame.Slug) && (fuel.Remaining < 1 || fuel.Remaining > srd521.FlameSeconds)) {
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
	if json.Unmarshal(raw, &fields) != nil || (len(fields) != 2 && !(len(fields) == 3 && string(fields["hood_lowered"]) == "true")) || fields["remaining_seconds"] == nil || string(fields["remaining_seconds"]) == "null" || fields["lit_at"] == nil {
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
	rows, err := db.Query(ctx, `SELECT id,properties,item_type,rarity,quantity,equipped FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND (properties->>'srd521_id' IN ('lamp','oil','tinderbox','candle','torch','`+srd521.HoodedLantern+`','`+srd521.BullseyeLantern+`') OR properties->>'srd521_item' IN ($3,$4,$5,$6,$7,$8,$9,$10)) ORDER BY id`+suffix, campaign, actor, srd521.EquipmentIdentityForSlug("lamp"), srd521.EquipmentIdentityForSlug("oil"), srd521.EquipmentIdentityForSlug("tinderbox"), srd521.EquipmentIdentityForSlug("candle"), srd521.EquipmentIdentityForSlug("torch"), srd521.EquipmentIdentityForSlug(srd521.HoodedLantern), srd521.EquipmentIdentityForSlug(srd521.BullseyeLantern), srd521.EquipmentIdentityForSlug(srd521.LanternOfRevealingID))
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
		_, flame := carriedFlameFor(i.Identity)
		if ok && (flame || i.Identity == srd521.EquipmentIdentityForSlug("oil") || i.Identity == srd521.EquipmentIdentityForSlug("tinderbox")) {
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
	p.Reason = "Choose one source-identified carried Lamp, Lantern, Candle, or Torch and a supported fuel action."
	id, mode, ok := lampEntry(intent.EntryID)
	ignite := mode == "ignite"
	hood := mode == "lower" || mode == "raise"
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
	// Ownership and outer cargo are not enough to expose a flame, fuel,
	// or ignition tool. Read the real Backpack placement under the same
	// locks as the selected Lamp plan. Passive illumination is unchanged.
	gear, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	plan := &LampPlan{Lamp: id, Ignite: ignite}
	spellLight := readLightEffect(pc.Stats)
	var selected carriedFlame
	for _, i := range inv {
		packed, err := packedOwner(gear, i.ID)
		if err != nil {
			return nil, err
		}
		if packed != uuid.Nil {
			if i.ID == id {
				p.Reason = "Take the light source out of its container first."
				return a, nil
			}
			// Do not select a packed tool or fuel in place of an accessible
			// one, even when the packed row sorts first.
			continue
		}
		if flame, ok := carriedFlameFor(i.Identity); ok && i.ID == id && (i.Quantity == 1 || i.Fuel == (srd521.LampFuel{}) && ignite) {
			selected, plan.Slug, plan.Before = flame, flame.Slug, i.Fuel
			if i.Quantity > 1 {
				plan.Stack = i.Quantity
			}
		}
		switch i.Identity {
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
	if selected.Slug == "" {
		return a, nil
	}
	remaining, burning, err := plan.Before.At(now)
	if err != nil {
		p.Reason = err.Error()
		return a, nil
	}
	if hood {
		if !hooded(selected.Slug) || plan.Before.HoodLowered == (mode == "lower") {
			p.Reason = "Choose a Hooded Lantern whose hood is in the opposite position."
			return a, nil
		}
		plan.Hood, plan.After = mode, plan.Before
		plan.After.HoodLowered = mode == "lower"
	}
	if ignite && plan.Tinderbox == uuid.Nil {
		p.Reason = "Ignition needs a carried Tinderbox."
		return a, nil
	}
	needOil := oilFuel(selected.Slug) && ignite && !burning && remaining == 0
	if needOil && plan.Oil == uuid.Nil {
		p.Reason = "The selected Lamp or Lantern needs one flask of Oil."
		return a, nil
	}
	if !needOil {
		plan.Oil, plan.OilQuantity = uuid.Nil, 0
	}
	if hood {
		// Moving the hood never pauses, consumes, or resets the saved fuel.
	} else if oilFuel(selected.Slug) {
		plan.After, err = srd521.ChangeLampFuel(plan.Before, now, ignite, needOil)
	} else {
		plan.After, err = srd521.ChangeFlame(plan.Before, now, ignite)
	}
	if err != nil {
		p.Reason = err.Error()
		return a, nil
	}
	p.SourceIDs = []string{srd521.EquipmentIdentityForSlug(selected.Slug)}
	if oilFuel(selected.Slug) {
		p.SourceIDs = append(p.SourceIDs, srd521.EquipmentIdentityForSlug("oil"))
	}
	action := "utilize-action"
	text := fmt.Sprintf("Put out the %s with the Utilize action. It can burn for %s more.", selected.Label, srd521.TimeLeft(plan.After.Remaining))
	if ignite {
		action = "bonus-action"
		p.SourceIDs = append(p.SourceIDs, srd521.EquipmentIdentityForSlug("tinderbox"))
		text = fmt.Sprintf("Light the %s with the Tinderbox as a Bonus Action: Bright Light for %d feet and Dim Light for %d feet more. It burns for %s.", selected.Label, selected.Bright, selected.Dim, srd521.TimeLeft(plan.After.Remaining))
		if selected.Slug == srd521.Torch {
			text += " While it burns you can attack with it: 1 Fire damage on a hit."
		}
		if plan.Stack > 0 {
			text += fmt.Sprintf(" The other %d stay unlit.", plan.Stack-1)
		}
	}
	if hood {
		how := "as a Bonus Action"
		action = "bonus-action"
		if selected.Slug == srd521.LanternOfRevealingID {
			how, action = "with the Utilize action", "utilize-action"
		}
		text = fmt.Sprintf("Raise the %s hood %s: Bright 30 feet, Dim 30 feet farther while lit.", selected.Label, how)
		if plan.After.HoodLowered {
			text = fmt.Sprintf("Lower the %s hood %s: only Dim Light within 5 feet while lit.", selected.Label, how)
		}
	}
	if hooded(selected.Slug) && ignite && plan.After.HoodLowered {
		text = fmt.Sprintf("Light the %s with the lowered hood as a Bonus Action: only Dim Light within 5 feet.", selected.Label)
	}
	if selected.Slug == srd521.LanternOfRevealingID && !plan.After.HoodLowered && (ignite || hood) {
		text += " Invisible creatures and objects in its Bright Light are visible."
	}
	if selected.Slug == srd521.BullseyeLantern && ignite {
		text = fmt.Sprintf("Light the Bullseye Lantern with the Tinderbox as a Bonus Action: Bright Light in a 60-foot cone where you turn it, and Dim Light for 60 feet more. It burns for %s.", srd521.TimeLeft(plan.After.Remaining))
	}
	p.Options = []string{text}
	p.Costs = []ActionCost{{ResourceID: action, Amount: 1}}
	if needOil {
		p.Costs = append(p.Costs, ActionCost{ResourceID: "oil-flask", Amount: 1})
	}
	if plan.Stack > 0 {
		p.Costs = append(p.Costs, ActionCost{ResourceID: selected.Slug, Amount: 1})
	}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, now, inv, plan})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("lamp-fuel-v1:%x", sha256.Sum256(encoded))
	p.Available, p.Reason, p.CostStatus, p.Targets = true, "", "fixture-only", nil
	a.Item = &ItemPlan{ItemID: id, Lamp: plan, Bonus: action == "bonus-action", Encounter: true}
	return a, nil
}

// torchBurns reports whether a Torch's record says that it is lit now.
func torchBurns(properties []byte, now int) bool {
	_, fuel, ok := lampIdentity(properties, "weapon", "common")
	_, burning, err := fuel.At(now)
	return ok && err == nil && burning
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
	// A lit Bullseye Lantern is turned to what its bearer looks at, unless the
	// GM ruled here who is in its cone.
	beam, err := ReadBullseyeRuling(pc.Stats)
	if err != nil {
		return nil, err
	}
	ruled := beam != nil && (pc.CurrentLocationID == nil || beam.Ruling.Location == *pc.CurrentLocationID)
	for _, item := range inv {
		source, ok := carriedFlameFor(item.Identity)
		if !ok || item.Quantity != 1 || source.Slug == srd521.BullseyeLantern && ruled {
			continue
		}
		_, burning, err := item.Fuel.At(now)
		if err != nil || !burning {
			continue
		}
		if item.Fuel.HoodLowered {
			source.Bright, source.Dim = 0, 5
		}
		lamp := &LightEmitter{EffectID: fmt.Sprintf("lamp:%s:%d", item.ID, *item.Fuel.LitAt), ItemID: item.ID.String(), Item: source.Label, BrightFeet: source.Bright, DimFeet: source.Dim, Lamp: true, CarriedSources: []string{item.Identity}, Beam: source.Slug == srd521.BullseyeLantern}
		if source.Slug == srd521.LanternOfRevealingID {
			lamp.RevealFeet = source.Bright
		}
		emitter = emitter.with(lamp)
	}
	for _, l := range srd521.HeldLights(pc.Stats, now) {
		emitter = emitter.with(&LightEmitter{EffectID: "held-item:" + l.Item, ItemID: l.Item, Item: l.Name, BrightFeet: l.Bright, DimFeet: l.Dim, Lamp: true, CarriedSources: []string{l.Source}})
	}
	weapon, err := ReadImbuedWeapon(ctx, db, campaign, pc.ID, now)
	if err != nil {
		return nil, err
	}
	if weapon != nil && weapon.Held {
		emitter = emitter.with(&LightEmitter{EffectID: "sacred-weapon:" + weapon.Effect.CastID, ItemID: weapon.ID.String(), Item: weapon.Name, BrightFeet: srd521.SacredBrightFeet, DimFeet: srd521.SacredDimFeet, Lamp: true, CarriedSources: []string{"srd-5.2.1:character/feature/paladin/oath-of-devotion/sacred-weapon"}})
	}
	nimbus, err := NimbusFeet(ctx, db, campaign, pc.ID, nil, now)
	if err != nil {
		return nil, err
	}
	if nimbus > 0 {
		emitter = emitter.with(&LightEmitter{EffectID: "holy-nimbus", ItemID: pc.ID.String(), Item: "Holy Nimbus", BrightFeet: nimbus, CarriedSources: []string{"srd-5.2.1:character/feature/paladin/oath-of-devotion/holy-nimbus"}})
	}
	return emitter, nil
}

// OnBearer raises the light at the bearer's own space with what it carries. A
// Bullseye Lantern's cone points away from it.
func (e *LightEmitter) OnBearer(level string) string { return brighter(e.shedsOnBearer(), level) }

func (e *LightEmitter) shedsOnBearer() string {
	switch {
	case e == nil || e.Beam:
		return ""
	case e.own != "":
		return e.own
	case e.BrightFeet > 0:
		return combat.LightBright
	case e.DimFeet > 0:
		return combat.LightDim
	}
	return ""
}

// with adds another carried source at the same place: each distance has the brighter light.
func (e *LightEmitter) with(o *LightEmitter) *LightEmitter {
	if e == nil {
		return o
	}
	e.own, e.Beam = brighter(e.shedsOnBearer(), o.shedsOnBearer()), e.Beam && o.Beam
	outer := max(e.BrightFeet+e.DimFeet, o.BrightFeet+o.DimFeet)
	e.BrightFeet = max(e.BrightFeet, o.BrightFeet)
	e.DimFeet = outer - e.BrightFeet
	e.EffectID += "+" + o.EffectID
	e.ItemID += "+" + o.ItemID
	e.Item += " and " + o.Item
	e.CarriedSources = append(e.CarriedSources, o.CarriedSources...)
	e.Lamp, e.Spell, e.RevealFeet = e.Lamp || o.Lamp, e.Spell || o.Spell, max(e.RevealFeet, o.RevealFeet)
	return e
}
