package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Owned animals, drawn vehicles and vessels (#274). Each enters a campaign only
// as a GM declaration. None is an encounter participant, a creature or a
// purchase.

// CargoEntry is one loaded record as committed.
type CargoEntry struct {
	ItemID   uuid.UUID     `json:"item_id"`
	Name     string        `json:"name"`
	Quantity int           `json:"quantity"`
	Weight   srd521.Pounds `json:"weight"`
	Contents []uuid.UUID   `json:"contents,omitempty"`
}

// Arrangement is one committed pack load or hitch and its derived totals. Total
// includes a drawn vehicle's own weight.
type Arrangement struct {
	Animals     []uuid.UUID   `json:"animals,omitempty"`
	Cargo       []CargoEntry  `json:"cargo,omitempty"`
	Total       srd521.Pounds `json:"total"`
	LimitPounds int64         `json:"limit_pounds"`
}

// VesselBerth is the GM's fact about where a vessel is. Repairs need a berth,
// and Abundant marks supplies and skilled labor, as in a city shipyard.
type VesselBerth struct {
	Berthed  bool `json:"berthed"`
	Abundant bool `json:"abundant"`
}

// TransportState is what an instance holds. An absent berth is unknown.
type TransportState struct {
	Arrangement *Arrangement `json:"arrangement,omitempty"`
	HitPoints   *int         `json:"hit_points,omitempty"`
	Berth       *VesselBerth `json:"berth,omitempty"`
}

// Transport is one declared animal, drawn vehicle or vessel.
type Transport struct {
	ID   uuid.UUID `json:"id"`
	Kind string    `json:"kind"`
	// CharacterID is nil for a vessel the party owns.
	CharacterID *uuid.UUID     `json:"actor_id,omitempty"`
	Identity    string         `json:"name"`
	RowID       string         `json:"row"`
	Revision    int            `json:"revision"`
	State       TransportState `json:"state"`
}

// OwnedBy reports whether the character owns the instance.
func (t Transport) OwnedBy(characterID uuid.UUID) bool {
	return t.CharacterID != nil && *t.CharacterID == characterID
}

// RowName is the instance's table row name.
func (t Transport) RowName() string {
	_, name, err := srd521.TransportRow(t.Kind, t.RowID)
	if err != nil {
		return t.RowID
	}
	return name
}

// Title names an instance with its table row, such as "Brownie (Mule)".
func (t Transport) Title() string { return fmt.Sprintf("%s (%s)", t.Identity, t.RowName()) }

// ReadTransports reads the campaign's open instances in ID order.
func ReadTransports(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, lock bool) ([]Transport, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,kind,character_id,identity,row_id,revision,state FROM srd521_transports WHERE campaign_id=$1 AND status='open' ORDER BY id`+locking, campaignID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (Transport, error) {
		var t Transport
		var state []byte
		if err := row.Scan(&t.ID, &t.Kind, &t.CharacterID, &t.Identity, &t.RowID, &t.Revision, &state); err != nil {
			return t, err
		}
		return t, json.Unmarshal(state, &t.State)
	})
}

// TransportByID returns the instance with this ID, or nil.
func TransportByID(all []Transport, id uuid.UUID) *Transport {
	for i := range all {
		if all[i].ID == id {
			return &all[i]
		}
	}
	return nil
}

// hitchedTo returns the drawn vehicle the animal pulls, or nil.
func hitchedTo(all []Transport, animal uuid.UUID) *Transport {
	for i := range all {
		if a := all[i].State.Arrangement; all[i].Kind == srd521.TransportDrawnVehicle && a != nil && slices.Contains(a.Animals, animal) {
			return &all[i]
		}
	}
	return nil
}

// carrierOf returns the instance whose committed cargo holds the item, or nil.
func carrierOf(all []Transport, item uuid.UUID) *Transport {
	for i := range all {
		if a := all[i].State.Arrangement; a != nil && slices.ContainsFunc(a.Cargo, func(c CargoEntry) bool { return c.ItemID == item || slices.Contains(c.Contents, item) }) {
			return &all[i]
		}
	}
	return nil
}

// TransportInUse says why an instance cannot be withdrawn, or returns "".
func TransportInUse(all []Transport, t Transport) string {
	if a := t.State.Arrangement; a != nil && (len(a.Cargo) > 0 || len(a.Animals) > 0) {
		return "Its owner must unload and unhitch it first."
	}
	if vehicle := hitchedTo(all, t.ID); vehicle != nil {
		return "It is hitched to " + vehicle.Title() + "; its owner must unhitch it first."
	}
	return ""
}

// gearRecord is one owned inventory record as a possible load.
type gearRecord struct {
	ID              uuid.UUID
	Name            string
	Quantity        int
	Equipped        bool
	Properties      []byte
	VolumeMilliCuFt int64
}

func readGear(ctx context.Context, database statedb.DBTX, campaignID, characterID uuid.UUID, lock bool) ([]gearRecord, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE OF i"
	}
	rows, err := database.Query(ctx, `SELECT i.id,i.name,i.quantity,i.equipped,i.properties,COALESCE((p.stats->'srd521_backpack_volumes'->>i.id::text)::bigint,0) FROM items i JOIN player_characters p ON p.id=i.player_character_id AND p.campaign_id=i.campaign_id WHERE i.campaign_id=$1 AND i.player_character_id=$2 AND i.quantity>0 ORDER BY i.name,i.id`+locking, campaignID, characterID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (gearRecord, error) {
		var g gearRecord
		err := row.Scan(&g.ID, &g.Name, &g.Quantity, &g.Equipped, &g.Properties, &g.VolumeMilliCuFt)
		return g, err
	})
}

// weigh returns the record's authoritative weight, or why it cannot be loaded.
func (g gearRecord) weigh() (srd521.Pounds, string, error) {
	identity := readItemIdentity(g.Properties)
	switch {
	case identity.Unreadable:
		return srd521.Pounds{}, "Its record cannot be read.", nil
	case identity.CoinRecord:
		return srd521.Pounds{}, "The coin record cannot be loaded.", nil
	case g.Equipped:
		return srd521.Pounds{}, "Unequip it before loading it.", nil
	}
	if c, ok := g.container(); ok && c.Space {
		return srd521.WholePounds(c.Weighs).Times(int64(max(g.Quantity, 1))), "", nil
	}
	// A magic weapon, armor or staff weighs what the ordinary one does.
	if as, ok := srd521.PackedAs(g.Properties); ok {
		identity.Identity, identity.Bought = as, true
	}
	weight, err := srd521.CargoWeight(srd521.CargoRecord{Identity: identity.Identity, Barding: identity.Barding, ListedUnit: identity.Bought, Quantity: g.Quantity})
	if errors.Is(err, srd521.ErrUnknownWeight) || errors.Is(err, srd521.ErrNoBarding) {
		return srd521.Pounds{}, "Its weight is unknown: no catalogue row gives this record an exact weight.", nil
	}
	return weight, "", err
}

// outOfDate says why a committed arrangement no longer matches the owner's
// records, or returns "".
func outOfDate(all []Transport, t Transport, gear []gearRecord) (string, error) {
	a := t.State.Arrangement
	if a == nil {
		return "", nil
	}
	for _, entry := range a.Cargo {
		i := slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == entry.ItemID })
		if i < 0 {
			return entry.Name + " is no longer owned.", nil
		}
		weight, contents, reason, err := loadedGearWeight(gear, gear[i])
		if err != nil {
			return "", err
		}
		if reason != "" || gear[i].Quantity != entry.Quantity || weight != entry.Weight || !slices.Equal(contents, entry.Contents) {
			return entry.Name + " changed after it was loaded.", nil
		}
	}
	for _, id := range a.Animals {
		if animal := TransportByID(all, id); animal == nil || t.CharacterID == nil || !animal.OwnedBy(*t.CharacterID) {
			return "A hitched animal is no longer owned.", nil
		}
	}
	return "", nil
}

// LoadPlan is everything a load or hitch confirmation commits.
type LoadPlan struct {
	// Target is the changed instance as it was prepared, and After its new
	// arrangement; nil unloads or unhitches it.
	Target    Transport
	After     *Arrangement
	Receipt   srd521.TransportReceipt
	Narrative string
	// Basis lists everything else the totals came from.
	Basis []Transport
}

// prepareTransport previews one whole pack load or hitch. It never writes.
func prepareTransport(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	preview := &ActionPreview{Intent: intent, RulesVersion: campaign.RulesVersion, Targets: []ActionTarget{}, Options: []string{}, Costs: []ActionCost{}, SourceIDs: []string{srd521.CarryingSourceID}, CostStatus: srd521.LoadCostStatus}
	result := &StoredAction{Preview: preview}
	refuse := func(reason string) (*StoredAction, error) {
		preview.Reason = reason
		return result, nil
	}
	say := func(format string, args ...any) {
		preview.Options = append(preview.Options, fmt.Sprintf(format, args...))
	}
	switch {
	case pc.ID == uuid.Nil || intent.ActorID != pc.ID || pc.CampaignID != campaign.ID:
		return refuse("This character action is unavailable.")
	case campaign.RulesVersion != domain.RulesVersionSRD521:
		return refuse("Loads require an SRD 5.2.1 campaign.")
	case campaign.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.HP <= 0:
		return refuse("This character cannot prepare actions in its current state.")
	case intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil:
		return refuse("Choose a supported load or hitch.")
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if encounter != nil && encounter.Status == "active" {
		return refuse("Loading and hitching during an encounter are not supported.")
	}
	all, err := ReadTransports(ctx, database, campaign.ID, lock)
	if err != nil {
		return nil, err
	}
	hitch := intent.Kind == srd521.VehicleHitch
	wantKind := srd521.TransportAnimal
	if hitch {
		wantKind = srd521.TransportDrawnVehicle
		preview.SourceIDs = []string{srd521.PullSourceID}
	}
	var target *Transport
	if id, err := uuid.Parse(intent.EntryID); err == nil {
		target = TransportByID(all, id)
	}
	if target == nil || !target.OwnedBy(pc.ID) || target.Kind != wantKind {
		if hitch {
			return refuse("Choose a carriage, cart, chariot, sled or wagon you own.")
		}
		return refuse("Choose one of your own animals.")
	}
	preview.SourceIDs = append(preview.SourceIDs, target.RowID)
	if current := target.State.Arrangement; current == nil {
		say("%s has no committed %s.", target.Title(), map[bool]string{false: "load", true: "hitch"}[hitch])
	} else {
		say("%s has a committed total of %s.", target.Title(), current.Total)
	}
	if !hitch {
		if vehicle := hitchedTo(all, target.ID); vehicle != nil {
			return refuse(fmt.Sprintf("%s is hitched to %s. An animal either carries or pulls; unhitch it first.", target.Title(), vehicle.Title()))
		}
	}
	selection := intent.Load
	if selection == nil {
		if hitch {
			return refuse("Choose the whole team and any cargo. Choosing nothing unhitches the vehicle.")
		}
		return refuse("Choose the whole load. Choosing nothing unloads the animal.")
	}
	if len(selection.Items) > srd521.MaxLoadEntries || len(selection.Animals) > srd521.MaxLoadEntries || hasRepeat(selection.Items) || hasRepeat(selection.Animals) {
		return refuse(fmt.Sprintf("Name each item and animal once, at most %d of each.", srd521.MaxLoadEntries))
	}
	if !hitch && len(selection.Animals) > 0 {
		return refuse("A pack load names items only.")
	}
	items := slices.Clone(selection.Items)
	team := slices.Clone(selection.Animals)
	slices.SortFunc(items, compareUUID)
	slices.SortFunc(team, compareUUID)
	if hitch && len(team) == 0 && len(items) > 0 {
		return refuse("A drawn vehicle with cargo needs at least one hitched animal.")
	}

	animals, rows, basis := []srd521.AnimalRow{}, []string{}, []Transport{}
	for _, id := range team {
		animal := TransportByID(all, id)
		if animal == nil || !animal.OwnedBy(pc.ID) || animal.Kind != srd521.TransportAnimal {
			return refuse("Only your own animals from the Mounts and Other Animals table can be hitched.")
		}
		if other := hitchedTo(all, animal.ID); other != nil && other.ID != target.ID {
			return refuse(fmt.Sprintf("%s is already hitched to %s.", animal.Title(), other.Title()))
		}
		if a := animal.State.Arrangement; a != nil && len(a.Cargo) > 0 {
			return refuse(animal.Title() + " carries a pack load. The source does not say how a load combines with pulling; unload it first.")
		}
		row, ok := srd521.AnimalRowNamed(animal.RowID)
		if !ok {
			return refuse(animal.Title() + " has no table row.")
		}
		animals, rows, basis = append(animals, row), append(rows, row.Name), append(basis, *animal)
	}

	gear, err := readGear(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	holdings, err := readAmmoHoldings(ctx, database, campaign.ID, pc.ID)
	if err != nil {
		return nil, err
	}
	cargo, weights := []CargoEntry{}, []srd521.Pounds{}
	for _, id := range items {
		i := slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == id })
		if i < 0 {
			return refuse("Only items you own can be loaded.")
		}
		if other := carrierOf(all, id); other != nil && other.ID != target.ID {
			return refuse(fmt.Sprintf("%s is already loaded on %s.", gear[i].Name, other.Title()))
		}
		if reason := AmmoHoldingReason(gear[i].Properties, id, holdings); reason != "" {
			return refuse(reason)
		}
		packed, err := packedOwner(gear, id)
		if err != nil {
			return nil, err
		}
		if packed != uuid.Nil {
			return refuse(gear[i].Name + " is packed; load its container rather than the contents.")
		}
		weight, contents, reason, err := loadedGearWeight(gear, gear[i])
		if err != nil {
			return nil, err
		}
		if reason != "" {
			return refuse(gear[i].Name + ": " + reason)
		}
		cargo, weights = append(cargo, CargoEntry{ItemID: id, Name: gear[i].Name, Quantity: gear[i].Quantity, Weight: weight, Contents: contents}), append(weights, weight)
		say("%d × %s: %s.", gear[i].Quantity, gear[i].Name, weight)
	}

	var after *Arrangement
	if hitch {
		vehicle, ok := srd521.DrawnVehicleRowNamed(target.RowID)
		if !ok {
			return refuse(target.Title() + " has no table row.")
		}
		if len(team) > 0 {
			total, limit, err := srd521.HitchLoad(vehicle, animals, weights)
			say("The team pulls %s of %s, including the %s's own %s.", total, srd521.WholePounds(limit), vehicle.Name, srd521.WholePounds(vehicle.WeightPound))
			if err != nil {
				return refuse("Cannot hitch: " + err.Error() + ".")
			}
			after = &Arrangement{Animals: team, Cargo: cargo, Total: total, LimitPounds: limit}
		}
	} else if len(items) > 0 {
		row, ok := srd521.AnimalRowNamed(target.RowID)
		if !ok {
			return refuse(target.Title() + " has no table row.")
		}
		total, err := srd521.PackLoad(row, weights)
		say("%s would carry %s of its %s capacity.", target.Title(), total, srd521.WholePounds(row.CapacityPound))
		if err != nil {
			return refuse("Cannot load: " + err.Error() + ".")
		}
		after = &Arrangement{Cargo: cargo, Total: total, LimitPounds: row.CapacityPound}
	}
	if len(cargo) == 0 && after != nil {
		after.Cargo = nil
	}
	if reflect.DeepEqual(after, target.State.Arrangement) {
		return refuse("This changes nothing.")
	}
	row := target.RowName()
	plan := &LoadPlan{Target: *target, After: after, Basis: basis, Receipt: srd521.TransportReceipt{RulesVersion: "srd-5.2.1", Kind: intent.Kind, Row: row, SourceIDs: preview.SourceIDs}}
	switch {
	case hitch && after == nil:
		say("The vehicle will be unhitched and emptied.")
		plan.Receipt.Reason, plan.Narrative = "A drawn vehicle was unhitched.", fmt.Sprintf("%s unhitched a %s.", pc.Name, row)
	case hitch:
		plan.Receipt.Animals = rows
		plan.Receipt.Reason, plan.Narrative = "A team and cargo were hitched within the pull limit.", fmt.Sprintf("%s hitched %s to a %s.", pc.Name, strings.Join(rows, ", "), row)
	case after == nil:
		say("The animal will carry nothing.")
		plan.Receipt.Reason, plan.Narrative = "An animal was unloaded.", fmt.Sprintf("%s unloaded a %s.", pc.Name, row)
	default:
		plan.Receipt.Reason, plan.Narrative = "A pack load was committed within the table carrying capacity.", fmt.Sprintf("%s loaded a %s.", pc.Name, row)
	}
	// The revision binds the request to everything it was prepared from.
	encoded, err := json.Marshal([]any{campaign, pc, intent, plan, gear})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("load-v1:%x", sha256.Sum256(encoded))
	preview.Available = true
	result.Load = plan
	return result, nil
}

func compareUUID(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) }

func hasRepeat(ids []uuid.UUID) bool {
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		if seen[id] {
			return true
		}
		seen[id] = true
	}
	return false
}

// SaveTransport writes an instance's new state, only while it is still open at
// the revision that was read. It reports whether the row was written.
func SaveTransport(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, t Transport, state TransportState) (bool, error) {
	encoded, err := json.Marshal(state)
	if err != nil {
		return false, err
	}
	tag, err := database.Exec(ctx, `UPDATE srd521_transports SET state=$1,revision=revision+1,updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND status='open' AND revision=$4`, encoded, t.ID, campaignID, t.Revision)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// ReadSheetTransports is the owner-only state of the character's animals,
// drawn vehicles and vessels, with the party's vessels. It is nil when there
// are none.
func ReadSheetTransports(ctx context.Context, database statedb.DBTX, campaignID, characterID uuid.UUID) (*srd521.SheetTransports, error) {
	all, err := ReadTransports(ctx, database, campaignID, false)
	if err != nil {
		return nil, err
	}
	out := &srd521.SheetTransports{Animals: []srd521.SheetCarrier{}, Vehicles: []srd521.SheetCarrier{}, Vessels: []srd521.SheetVessel{}, Gear: []srd521.SheetGear{}}
	var gear []gearRecord
	if slices.ContainsFunc(all, func(t Transport) bool { return t.Kind != srd521.TransportVessel && t.OwnedBy(characterID) }) {
		if gear, err = readGear(ctx, database, campaignID, characterID, false); err != nil {
			return nil, err
		}
	}
	for _, t := range all {
		switch {
		case t.Kind == srd521.TransportVessel && (t.CharacterID == nil || t.OwnedBy(characterID)):
			row, ok := srd521.VesselRowNamed(t.RowID)
			if !ok || t.State.HitPoints == nil {
				continue
			}
			berth := "unknown"
			if b := t.State.Berth; b != nil {
				switch {
				case !b.Berthed:
					berth = "at-sea"
				case b.Abundant:
					berth = "berthed-abundant"
				default:
					berth = "berthed"
				}
			}
			out.Vessels = append(out.Vessels, srd521.SheetVessel{ID: t.ID.String(), Name: t.Identity, Row: row.Name, Party: t.CharacterID == nil, HP: *t.State.HitPoints, Maximum: row.HitPoints, DamageThreshold: row.DamageThreshold, Berth: berth})
		case t.Kind != srd521.TransportVessel && t.OwnedBy(characterID):
			carrier := srd521.SheetCarrier{ID: t.ID.String(), Name: t.Identity, Row: t.RowName(), Cargo: []srd521.SheetCargo{}, Animals: []string{}}
			if row, ok := srd521.AnimalRowNamed(t.RowID); ok && t.Kind == srd521.TransportAnimal {
				carrier.Capacity = srd521.WholePounds(row.CapacityPound).String()
			}
			if row, ok := srd521.DrawnVehicleRowNamed(t.RowID); ok && t.Kind == srd521.TransportDrawnVehicle {
				carrier.Weight = srd521.WholePounds(row.WeightPound).String()
			}
			if a := t.State.Arrangement; a != nil {
				carrier.Total, carrier.Limit = a.Total.String(), srd521.WholePounds(a.LimitPounds).String()
				for _, entry := range a.Cargo {
					carrier.Cargo = append(carrier.Cargo, srd521.SheetCargo{ItemID: entry.ItemID.String(), Name: entry.Name, Quantity: entry.Quantity, Weight: entry.Weight.String()})
				}
				for _, id := range a.Animals {
					carrier.Animals = append(carrier.Animals, id.String())
				}
			}
			if carrier.OutOfDate, err = outOfDate(all, t, gear); err != nil {
				return nil, err
			}
			if t.Kind == srd521.TransportAnimal {
				if vehicle := hitchedTo(all, t.ID); vehicle != nil {
					carrier.HitchedTo = vehicle.ID.String()
				}
				out.Animals = append(out.Animals, carrier)
			} else {
				out.Vehicles = append(out.Vehicles, carrier)
			}
		}
	}
	for _, g := range gear {
		weight, _, reason, err := loadedGearWeight(gear, g)
		packed, packErr := packedOwner(gear, g.ID)
		if packErr != nil {
			return nil, packErr
		}
		if packed != uuid.Nil {
			reason = "Packed; load its container instead."
		}
		if err != nil {
			return nil, err
		}
		entry := srd521.SheetGear{ItemID: g.ID.String(), Name: g.Name, Quantity: g.Quantity, Unavailable: reason}
		if reason == "" {
			entry.Weight = weight.String()
		}
		if carrier := carrierOf(all, g.ID); carrier != nil {
			entry.LoadedOn = carrier.ID.String()
		}
		out.Gear = append(out.Gear, entry)
	}
	if len(out.Animals)+len(out.Vehicles)+len(out.Vessels) == 0 {
		return nil, nil
	}
	return out, nil
}
