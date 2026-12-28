package game

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"slices"
	"strings"
)

type BackpackPlan struct {
	BagID      uuid.UUID
	Properties []byte
	Contents   []uuid.UUID
	Receipt    srd521.BackpackReceipt
	// Spends is what reaching into the container takes in an encounter.
	Spends string
	// Rift is what happens when one extradimensional space goes into another.
	Rift *RiftPlan
}

// RiftPlan is a gate to the Astral Plane: what it destroys and whom it takes along.
type RiftPlan struct {
	Lost []uuid.UUID
	Who  []Traveller
}

// container is the kind of container the record is, whether or not things go in it.
func (g gearRecord) container() (srd521.Container, bool) {
	facts := readItemIdentity(g.Properties)
	if facts.Unreadable || facts.CoinRecord || facts.Base != "" || facts.Barding != "" {
		return srd521.Container{}, false
	}
	return srd521.ContainerOf(facts.Identity)
}

// backpack reports one container that things can be put into.
func (g gearRecord) backpack() bool {
	c, ok := g.container()
	return ok && c.Packs() && g.Quantity == 1
}
func (g gearRecord) packContents() ([]uuid.UUID, error) {
	var p map[string]json.RawMessage
	if err := json.Unmarshal(g.Properties, &p); err != nil {
		return nil, err
	}
	raw := p[srd521.BackpackContentsKey]
	if raw == nil {
		return nil, nil
	}
	var ids []uuid.UUID
	if !g.backpack() || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) || json.Unmarshal(raw, &ids) != nil || hasRepeat(ids) || len(ids) > srd521.MaxLoadEntries {
		return nil, fmt.Errorf("Invalid saved contents.")
	}
	return ids, nil
}
func packedOwner(gear []gearRecord, item uuid.UUID) (uuid.UUID, error) {
	var owner uuid.UUID
	for _, bag := range gear {
		if !bag.backpack() && !bytes.Contains(bag.Properties, []byte(srd521.BackpackContentsKey)) {
			continue
		}
		ids, err := bag.packContents()
		if err != nil {
			return uuid.Nil, err
		}
		if slices.Contains(ids, item) {
			if owner != uuid.Nil {
				return uuid.Nil, fmt.Errorf("An item is packed twice.")
			}
			owner = bag.ID
		}
	}
	return owner, nil
}

// packs measures a record that goes into a container: what it weighs, with nothing for gear
// whose row prints a dash and for magic items without a printed weight, and the room it
// takes, which is a rough figure until the GM measures it.
func (g gearRecord) packs(into srd521.Container) (srd521.BackpackContentMeasure, string, error) {
	var m srd521.BackpackContentMeasure
	identity := readItemIdentity(g.Properties)
	as, magic := srd521.PackedAs(g.Properties)
	if !magic {
		as = identity.Identity
	}
	weight, reason, err := g.weigh()
	if err != nil {
		return m, "", err
	}
	if reason != "" {
		if g.Equipped || identity.Unreadable || identity.CoinRecord || identity.Barding != "" || !magic && !srd521.NoListedWeight(as) {
			return m, reason, nil
		}
		weight = srd521.WholePounds(0)
	}
	if srd521.TooLong(as) && !into.Long {
		return m, "It is too long to pack.", nil
	}
	if g.Quantity > 1000000 || g.VolumeMilliCuFt < 0 || g.VolumeMilliCuFt > 1000000 {
		return m, "It takes too much room.", nil
	}
	m = srd521.BackpackContentMeasure{Weight: weight, VolumeMilliCuFt: g.VolumeMilliCuFt * int64(g.Quantity), Sheets: srd521.CaseSheets(identity.Identity, g.Quantity), Identity: as, Quantity: g.Quantity}
	if g.VolumeMilliCuFt == 0 {
		m.VolumeMilliCuFt = srd521.RoughVolume(as, weight, g.Quantity)
	}
	return m, "", nil
}

// filled reports a container with something in it.
func (g gearRecord) filled() bool {
	ids, err := g.packContents()
	return err != nil || len(ids) > 0 || readWater(g.Properties) > 0
}

// readWater is how many ounces of water a vessel holds.
func readWater(properties []byte) int {
	var held struct {
		Ounces int `json:"srd521_water_ounces"`
	}
	if json.Unmarshal(properties, &held) != nil {
		return 0
	}
	return held.Ounces
}
func backpackMeasures(gear []gearRecord, bag uuid.UUID, ids []uuid.UUID) (srd521.Pounds, int64, string, error) {
	var kind srd521.Container
	if i := slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == bag }); i >= 0 {
		kind, _ = gear[i].container()
	}
	measures := []srd521.BackpackContentMeasure{}
	for _, id := range ids {
		if id == bag {
			return srd521.Pounds{}, 0, "A container cannot hold itself.", nil
		}
		i := slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == id })
		if i < 0 {
			return srd521.Pounds{}, 0, "Only currently owned items can be packed.", nil
		}
		g := gear[i]
		if g.backpack() && g.filled() {
			return srd521.Pounds{}, 0, fmt.Sprintf("Empty the %s before you pack it.", g.Name), nil
		}
		owner, err := packedOwner(gear, id)
		if err != nil {
			return srd521.Pounds{}, 0, "", err
		}
		if owner != uuid.Nil && owner != bag {
			return srd521.Pounds{}, 0, g.Name + " is in another container. Take it out first.", nil
		}
		measure, reason, err := g.packs(kind)
		if err != nil {
			return srd521.Pounds{}, 0, "", err
		}
		if reason != "" {
			return srd521.Pounds{}, 0, g.Name + ": " + reason, nil
		}
		measures = append(measures, measure)
	}
	weight, volume, err := kind.Holds(measures)
	if err != nil {
		return weight, volume, err.Error(), nil
	}
	return weight, volume, "", nil
}

// LoadedGearWeight counts actual contained records plus the empty item's source
// weight. The capacity itself is never the bag's contents weight.
func loadedGearWeight(gear []gearRecord, g gearRecord) (srd521.Pounds, []uuid.UUID, string, error) {
	weight, reason, err := g.weigh()
	if err != nil || reason != "" {
		return weight, nil, reason, err
	}
	if !g.backpack() {
		if bytes.Contains(g.Properties, []byte(srd521.BackpackContentsKey)) {
			return weight, nil, "Invalid saved contents.", nil
		}
		return weight, nil, "", nil
	}
	ids, err := g.packContents()
	if err != nil {
		return weight, nil, "", err
	}
	contents, _, reason, err := backpackMeasures(gear, g.ID, ids)
	if err != nil || reason != "" {
		return weight, nil, reason, err
	}
	if c, _ := g.container(); c.Space {
		return weight, ids, "", nil
	}
	return weight.Add(contents), ids, "", nil
}

// backpackSelection checks the owner's inventory before deriving cargo details
// from campaign-wide arrangements. Missing and out-of-scope IDs are equivalent.
func backpackSelection(gear []gearRecord, all []Transport, bagID uuid.UUID, ids []uuid.UUID) (gearRecord, string) {
	var invalid gearRecord
	i := slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == bagID })
	if i < 0 || !gear[i].backpack() {
		return invalid, "Choose one container of your own, not a stack."
	}
	for _, id := range ids {
		if !slices.ContainsFunc(gear, func(g gearRecord) bool { return g.ID == id }) {
			return invalid, "Only currently owned items can be packed."
		}
	}
	if carrierOf(all, bagID) != nil {
		return invalid, fmt.Sprintf("Unload the %s before changing its contents.", gear[i].Name)
	}
	for _, id := range ids {
		if carrierOf(all, id) != nil {
			return invalid, "Unload the item from its animal or vehicle before packing."
		}
	}
	if owner, err := packedOwner(gear, bagID); err != nil || owner != uuid.Nil {
		return invalid, fmt.Sprintf("Take the %s out of the container it is in first.", gear[i].Name)
	}
	if readWater(gear[i].Properties) > 0 {
		return invalid, fmt.Sprintf("Pour the water out of the %s first.", gear[i].Name)
	}
	return gear[i], ""
}

func prepareBackpack(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	p := &ActionPreview{Intent: intent, RulesVersion: campaign.RulesVersion, CostStatus: "none", SourceIDs: []string{srd521.BackpackIdentity}, Costs: []ActionCost{}, Targets: []ActionTarget{}, Options: []string{}}
	a := &StoredAction{Preview: p}
	refuse := func(reason string) (*StoredAction, error) { p.Reason = reason; return a, nil }
	if pc.ID == uuid.Nil || pc.ID != intent.ActorID || pc.CampaignID != campaign.ID || campaign.RulesVersion != domain.RulesVersionSRD521 || campaign.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.HP <= 0 {
		return refuse("This character cannot pack now.")
	}
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 || intent.Quantity != 0 || intent.Coins != nil || intent.Craft != nil || intent.Load == nil || len(intent.Load.Animals) != 0 || len(intent.Load.Items) > srd521.MaxLoadEntries || hasRepeat(intent.Load.Items) {
		return refuse("Choose the whole set of owned items once; an empty selection unpacks the container.")
	}
	bagID, err := uuid.Parse(intent.EntryID)
	if err != nil || bagID == uuid.Nil {
		return refuse("Choose one container of your own.")
	}
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	var fight *combat.Encounter
	if enc != nil && enc.Status == "active" {
		fight, a.Encounter = enc, enc
	}
	all, err := ReadTransports(ctx, db, campaign.ID, lock)
	if err != nil {
		return nil, err
	}
	gear, err := readGear(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	ids := slices.Clone(intent.Load.Items)
	slices.SortFunc(ids, compareUUID)
	bag, reason := backpackSelection(gear, all, bagID, ids)
	if reason != "" {
		return refuse(reason)
	}
	held, err := bag.packContents()
	if err != nil {
		return nil, err
	}
	holdings, err := readAmmoHoldings(ctx, db, campaign.ID, pc.ID)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		if g := slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == id }); g >= 0 {
			if reason := AmmoHoldingReason(gear[g].Properties, id, holdings); reason != "" {
				return refuse(reason)
			}
		}
	}
	if slices.Equal(held, ids) {
		return refuse("This changes nothing.")
	}
	kind, _ := bag.container()
	p.SourceIDs = []string{srd521.EquipmentIdentityForSlug(kind.Slug)}
	plan := &BackpackPlan{BagID: bagID, Properties: bag.Properties, Contents: ids}
	if fight != nil {
		if a.Clock, err = ReadSpellClock(ctx, db, campaign.ID); err != nil {
			return nil, err
		}
		if plan.Spends, reason, err = reachIn(fight, pc, a.Clock, kind, held, ids); err != nil {
			return nil, err
		}
		if reason != "" {
			return refuse(reason)
		}
	}
	if plan.Rift, err = openRift(ctx, db, campaign, pc, gear, bag, ids, lock); err != nil {
		return nil, err
	}
	var weight srd521.Pounds
	var volume int64
	if plan.Rift == nil {
		if weight, volume, reason, err = backpackMeasures(gear, bagID, ids); err != nil {
			return nil, err
		}
		if reason != "" {
			return refuse(reason)
		}
	}
	p.Available, p.Reason = true, ""
	r := srd521.BackpackReceipt{RulesVersion: "srd-5.2.1", Kind: srd521.BackpackStore, Reason: fmt.Sprintf("You pack the %s: %s.", kind.Name, strings.Join(packedNames(gear, ids), ", ")), Count: len(ids), SourceIDs: p.SourceIDs}
	switch taken := slices.DeleteFunc(slices.Clone(held), func(id uuid.UUID) bool { return slices.Contains(ids, id) }); {
	case plan.Rift != nil:
		p.Options = append(p.Options, plan.Rift.warning(gear))
		r.Reason = fmt.Sprintf("You put the %s into the %s.", strings.Join(packedNames(gear, tornBy(gear, ids)), " and the "), kind.Name)
	case fight != nil:
		r.Reason = fmt.Sprintf("You take the %s out of the %s.", strings.Join(packedNames(gear, taken), ", "), kind.Name)
		cost, takes := combat.EncounterUtilize, "a Utilize action"
		if plan.Spends == srd521.ItemUseBonus {
			cost, takes = "bonus-action", "your Bonus Action"
		}
		p.Options = append(p.Options, fmt.Sprintf("Take the %s out of the %s. It takes %s.", strings.Join(packedNames(gear, taken), ", "), kind.Name, takes))
		p.CostStatus = "fixture-only"
		p.Costs = append(p.Costs, ActionCost{ResourceID: cost, Amount: 1})
	default:
		p.Options = append(p.Options, fmt.Sprintf("%s contents: %d records, %s, %d thousandths of a cubic foot. It holds %s.", kind.Name, len(ids), weight, volume, kind.Limits()))
		if len(ids) == 0 {
			r.Reason = fmt.Sprintf("You empty the %s.", kind.Name)
		}
	}
	plan.Receipt = r
	a.Backpack = plan
	raw, err := json.Marshal([]any{pc.UpdatedAt, intent, gear, all, weight, volume, plan, fight})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("backpack-v1:%x", sha256.Sum256(raw))
	return a, nil
}

// reachIn is what it spends to take one thing out of a container in a fight, or why that
// can't be done.
func reachIn(fight *combat.Encounter, pc domain.PlayerCharacter, now int, kind srd521.Container, held, ids []uuid.UUID) (string, string, error) {
	if len(ids) != len(held)-1 || slices.ContainsFunc(ids, func(id uuid.UUID) bool { return !slices.Contains(held, id) }) {
		return "", "In a fight you can only take one thing out of a container at a time.", nil
	}
	if fight.Reaction != nil && fight.Reaction.Pending != nil || fight.AlertSwap {
		return "", "Resolve the pending encounter choice first.", nil
	}
	if kind.Unfolds && !slices.ContainsFunc(StoryMagicOn(pc.Stats, pc.CurrentLocationID, now), func(m StoryMagic) bool { return m.Spell == srd521.PortableHoleID }) {
		return "", fmt.Sprintf("Unfold the %s first.", kind.Name), nil
	}
	// The Handy Haversack leaves the choice between a Bonus Action and the Utilize action.
	if kind.AtHand && tries(fight, pc.ID, srd521.ItemUseBonus) == nil {
		return srd521.ItemUseBonus, "", nil
	}
	if err := tries(fight, pc.ID, combat.EncounterUtilize); err != nil {
		return "", err.Error(), nil
	}
	return combat.EncounterUtilize, "", nil
}

// tornBy are the extradimensional spaces among what goes into a container.
func tornBy(gear []gearRecord, ids []uuid.UUID) []uuid.UUID {
	var out []uuid.UUID
	for _, g := range gear {
		if slices.Contains(ids, g.ID) && srd521.TearsOpen(readItemIdentity(g.Properties).Identity) {
			out = append(out, g.ID)
		}
	}
	return out
}

// openRift is the gate that putting one extradimensional space into another opens, or nil
// (SRD 5.2.1 p. 212): both items are gone with all that is in them, and everybody close by
// is drawn to a random place on the Astral Plane.
func openRift(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, gear []gearRecord, bag gearRecord, ids []uuid.UUID, lock bool) (*RiftPlan, error) {
	kind, _ := bag.container()
	torn := tornBy(gear, ids)
	if !kind.Rift || len(torn) == 0 {
		return nil, nil
	}
	rift := &RiftPlan{Lost: append([]uuid.UUID{bag.ID}, ids...)}
	for _, g := range gear {
		if g.ID != bag.ID && !slices.Contains(torn, g.ID) {
			continue
		}
		inside, err := g.packContents()
		if err != nil {
			return nil, err
		}
		for _, id := range inside {
			if !slices.Contains(rift.Lost, id) {
				rift.Lost = append(rift.Lost, id)
			}
		}
	}
	if pc.CurrentLocationID == nil {
		return rift, nil
	}
	b := &sceneBuilder{ctx: ctx, db: db, campaign: campaign, pc: pc, lock: lock}
	var err error
	rift.Who, err = b.travellers(srd521.Trip{})
	return rift, err
}

// warning tells the player what is about to happen.
func (r *RiftPlan) warning(gear []gearRecord) string {
	with := "you"
	if len(r.Who) > 0 {
		var names []string
		for _, t := range r.Who {
			names = append(names, t.Name)
		}
		with = joinNames(append(names, "you"))
	}
	return fmt.Sprintf("Careful: one extradimensional space inside another tears both open. %s would be destroyed, and a gate would draw %s, everybody within %d feet, to a random place on the Astral Plane. There is no way back through it.",
		capitalized(joinNames(packedNames(gear, r.Lost))), with, srd521.RiftFeet)
}

// packedNames names what goes into a container.
func packedNames(gear []gearRecord, ids []uuid.UUID) []string {
	var names []string
	for _, g := range gear {
		if !slices.Contains(ids, g.ID) {
			continue
		}
		name := g.Name
		if g.Quantity > 1 {
			name = fmt.Sprintf("%d x %s", g.Quantity, name)
		}
		names = append(names, name)
	}
	return names
}

// BackpackMeasureReason validates an actual known-weight owned item before
// accepting a GM measurement. Contents and loaded gear must be unloaded first.
func BackpackMeasureReason(ctx context.Context, db statedb.DBTX, campaign, actor, item uuid.UUID) (string, error) {
	all, err := ReadTransports(ctx, db, campaign, true)
	if err != nil {
		return "", err
	}
	if carrierOf(all, item) != nil {
		return "Unload the item before measuring it.", nil
	}
	gear, err := readGear(ctx, db, campaign, actor, true)
	if err != nil {
		return "", err
	}
	i := slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == item })
	if i < 0 {
		return "Only an item you own that fits can be measured.", nil
	}
	if gear[i].backpack() {
		return "A container is as large as what it holds.", nil
	}
	packed, err := packedOwner(gear, item)
	if err != nil {
		return "", err
	}
	if packed != uuid.Nil {
		return "Take the item out of its container before measuring it.", nil
	}
	// A typed ammo piece can use the normal GM measurement owner without
	// treating its bought bundle weight as the weight of one piece.
	if slug, store, enc, _, _, malformed := parseAmmoRow(gear[i].Properties); !malformed && srd521.PouchAmmunition(slug) && readItemIdentity(gear[i].Properties).Identity == srd521.AmmunitionVariantPrefix+slug {
		if gear[i].Equipped || store != uuid.Nil || enc != uuid.Nil {
			return "Unequip and remove the ammunition from its store or pending search before measuring a piece.", nil
		}
		if _, exact := srd521.AmmunitionPieceWeight(slug); exact {
			return "", nil
		}
	}
	_, reason, err := gear[i].weigh()
	return reason, err
}

type BackpackSummary struct {
	ID          uuid.UUID   `json:"id"`
	Name        string      `json:"name"`
	Contents    []uuid.UUID `json:"contents"`
	Weight      string      `json:"weight,omitempty"`
	Volume      int64       `json:"volume_milli_cuft"`
	Unavailable string      `json:"unavailable,omitempty"`
	// Limits is what the container holds.
	Limits string `json:"limits"`
}
type BackpackCandidate struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Quantity    int        `json:"quantity"`
	Weight      string     `json:"weight,omitempty"`
	Volume      int64      `json:"volume_milli_cuft"`
	PackedIn    *uuid.UUID `json:"packed_in,omitempty"`
	Unavailable string     `json:"unavailable,omitempty"`
}
type BackpackState struct {
	Bags []BackpackSummary   `json:"bags"`
	Gear []BackpackCandidate `json:"gear"`
}

// ReadBackpackState is owner-only through the authenticated actor snapshot.
// Committed contents are remeasured from the actual inventory on every read.
func ReadBackpackState(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID) (*BackpackState, error) {
	all, err := ReadTransports(ctx, db, campaign, false)
	if err != nil {
		return nil, err
	}
	gear, err := readGear(ctx, db, campaign, actor, false)
	if err != nil {
		return nil, err
	}
	out := &BackpackState{Bags: []BackpackSummary{}, Gear: []BackpackCandidate{}}
	// Long gear can be chosen as soon as one of the containers takes it.
	var roomy srd521.Container
	for _, g := range gear {
		if c, ok := g.container(); ok && g.backpack() && c.Long {
			roomy = c
		}
	}
	for _, g := range gear {
		if g.backpack() {
			ids, err := g.packContents()
			if err != nil {
				return nil, err
			}
			if ids == nil {
				ids = []uuid.UUID{}
			}
			weight, vol, reason, err := backpackMeasures(gear, g.ID, ids)
			if err != nil {
				return nil, err
			}
			kind, _ := g.container()
			bag := BackpackSummary{ID: g.ID, Name: g.Name, Contents: ids, Volume: vol, Unavailable: reason, Limits: kind.Limits()}
			if reason == "" {
				bag.Weight = weight.String()
			}
			if carrierOf(all, g.ID) != nil {
				bag.Unavailable = fmt.Sprintf("Unload the %s from its animal or vehicle before changing contents.", g.Name)
			}
			out.Bags = append(out.Bags, bag)
		}
		candidate := BackpackCandidate{ID: g.ID, Name: g.Name, Quantity: g.Quantity}
		if g.backpack() && g.filled() && !srd521.TearsOpen(readItemIdentity(g.Properties).Identity) {
			candidate.Unavailable = "Empty it before you pack it."
		} else {
			measure, reason, err := g.packs(roomy)
			if err != nil {
				return nil, err
			}
			if candidate.Unavailable = reason; reason == "" {
				candidate.Weight, candidate.Volume = measure.Weight.String(), measure.VolumeMilliCuFt
			}
		}
		if carrierOf(all, g.ID) != nil {
			candidate.Unavailable = "Unload from its animal or vehicle first."
		}
		packed, err := packedOwner(gear, g.ID)
		if err != nil {
			return nil, err
		}
		if packed != uuid.Nil {
			candidate.PackedIn = &packed
		}
		out.Gear = append(out.Gear, candidate)
	}
	return out, nil
}

// BackpackItemReason keeps inventory transfers from orphaning a committed
// contents relation. An emptied bag or a removed item can move normally.
func BackpackItemReason(gear []gearRecord, item uuid.UUID) (string, error) {
	owner, err := packedOwner(gear, item)
	if err != nil {
		return "", err
	}
	if owner != uuid.Nil {
		return "Take it out of its container first.", nil
	}
	for _, g := range gear {
		if g.ID == item && g.backpack() {
			ids, err := g.packContents()
			if err != nil {
				return "", err
			}
			if len(ids) > 0 {
				return fmt.Sprintf("Empty the %s first.", g.Name), nil
			}
		}
	}
	return "", nil
}
