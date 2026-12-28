package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Holding an object and putting it away (SRD 5.2.1 pp. 12 and 176: equipping
// and unequipping weapons, interacting with objects).
const (
	EquippingWeaponsSource    = "srd-5.2.1:content/actions/attack"
	InteractingObjectsSource  = "srd-5.2.1:content/actions/utilize"
	handsFullReason           = "Both of your hands are full with %s: put something away first."
	unclearHandsReason        = "Edda can't tell whether %s is in your hand or worn, so it can't tell whether a hand is free."
	handsNeedPlainOptionsText = "Holding an item or putting it away takes no other choices."
)

// HandsPlan is a previewed change of what a character holds.
type HandsPlan struct {
	Item   srd521.HandItem
	Name   string
	Weapon bool
	Hold   bool
	// EndsShillelagh says putting this weapon away lets go of it, which ends
	// the spell on it.
	EndsShillelagh bool
}

// spendKind is what the change spends in an encounter.
func (h *HandsPlan) spendKind() string {
	if h.Weapon {
		return combat.EncounterHandWeapon
	}
	return combat.EncounterHandObject
}

// handsReason says why the character has no hand for one more object, or "".
func handsReason(held HeldObjects, grapples int) string {
	names, shield := []string{}, false
	for _, item := range held.Drop {
		names = append(names, item.Name)
		shield = shield || item.Shield
	}
	if held.BuildShield && !shield {
		names = append(names, "a Shield")
	}
	for range grapples {
		names = append(names, "a grappled creature")
	}
	switch {
	case len(names) >= 2:
		return fmt.Sprintf(handsFullReason, joinNames(names))
	case len(names)+len(held.Unclassified) >= 2:
		unclear := make([]string, len(held.Unclassified))
		for i, item := range held.Unclassified {
			unclear[i] = item.Name
		}
		return fmt.Sprintf(unclearHandsReason, joinNames(unclear))
	}
	return ""
}

// stowedReason says why a carried item can't be taken in hand from where it
// is, or "". An Efficient Quiver gives its things up like a scabbard.
func stowedReason(ctx context.Context, database statedb.DBTX, campaignID, actorID, item uuid.UUID, name string, lock bool) (string, error) {
	gear, err := readGear(ctx, database, campaignID, actorID, lock)
	if err != nil {
		return "", err
	}
	packed, err := packedOwner(gear, item)
	if err != nil {
		return "", err
	}
	if packed != uuid.Nil {
		bag, _ := gear[slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == packed })].container()
		if !bag.Draws() {
			return fmt.Sprintf("Take the %s out of its container first.", name), nil
		}
		item = packed
	}
	carriers, err := ReadTransports(ctx, database, campaignID, lock)
	if err != nil {
		return "", err
	}
	if carrierOf(carriers, item) != nil {
		return fmt.Sprintf("Take the %s out of the cargo first.", name), nil
	}
	return "", nil
}

// prepareHands previews holding a weapon, a Spellcasting Focus or the
// character's own spellbook, or putting it away. It returns nil for an item
// that isn't one of those, which the armor rules then read. Outside an
// encounter it costs nothing; in one, handCost says what it takes.
func prepareHands(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, p *ActionPreview, id uuid.UUID, lock bool) (*StoredAction, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	var kind string
	var properties []byte
	var equipped bool
	var quantity int
	var updated time.Time
	err := database.QueryRow(ctx, `SELECT item_type,properties,equipped,quantity,updated_at FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND id=$3`+locking, campaign.ID, pc.ID, id).Scan(&kind, &properties, &equipped, &quantity, &updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	item, ok := srd521.ReadHandItem(properties)
	if !ok || kind == "armor" || (item.Weapon != "") != (kind == "weapon") {
		return nil, nil
	}
	hold := intent.Kind == srd521.EquipmentEquip
	r := &StoredAction{Preview: p}
	refuse := func(reason string) (*StoredAction, error) { p.Reason = reason; return r, nil }
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return refuse(handsNeedPlainOptionsText)
	}
	switch {
	case hold && equipped:
		return refuse(fmt.Sprintf("You are already holding the %s.", item.Name))
	case !hold && !equipped:
		return refuse(fmt.Sprintf("You aren't holding the %s.", item.Name))
	case quantity-ThrownAway(properties) < 1:
		return refuse(fmt.Sprintf("Every %s you carry is thrown: you can pick it up when the fight ends.", item.Name))
	}
	now, err := ReadSpellClock(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	if srd521.GearAway(&envelope.Build, now) {
		return refuse("In your form you have no hands for this: leave the form first.")
	}
	held, err := ReadHeldObjects(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	grapples, err := grapplingHands(ctx, database, campaign.ID, pc.ID)
	if err != nil {
		return nil, err
	}
	if hold {
		if live := srd521.LiveWornPower(pc.Stats, id.String(), now); live != nil && live.Planted() {
			return refuse(fmt.Sprintf("The %s stands in the ground: use it to pull it out first.", item.Name))
		}
		if item.Focus == srd521.FocusBook && item.Owner != pc.ID.String() {
			return refuse("Only your own spellbook can be held as a Spellcasting Focus.")
		}
		if reason := handsReason(held, len(grapples)); reason != "" {
			return refuse(reason)
		}
		reason, err := stowedReason(ctx, database, campaign.ID, pc.ID, id, item.Name, lock)
		if err != nil {
			return nil, err
		}
		if reason != "" {
			return refuse(reason)
		}
	}
	r.Hands = &HandsPlan{Item: item, Name: item.Name, Weapon: item.Weapon != "", Hold: hold, EndsShillelagh: !hold && ShillelaghLive(properties, item.Weapon, pc.ID, now)}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return r, nil
	}
	armorClass := sheet.Defenses["armor-class"].Value
	r.Equipment = &srd521.EquipmentReceipt{RulesVersion: "srd-5.2.1", Kind: intent.Kind, ItemID: id.String(), Equipment: item.Slug, Held: item.Name, EquippedBefore: equipped, EquippedAfter: hold, ACBefore: armorClass, ACAfter: armorClass, TimeBefore: now, TimeAfter: now, SourceIDs: []string{item.SourceID, EquippingWeaponsSource}}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, id, properties, equipped, quantity, updated, held, grapples, now, intent})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("hands-v1:%x", sha256.Sum256(encoded))
	p.Available, p.Reason = true, ""
	p.CostStatus, p.Costs = "fixture-only", []ActionCost{}
	p.SourceIDs = r.Equipment.SourceIDs
	p.Options = []string{r.Hands.describe()}
	if note := focusUse(&envelope.Build, item); hold && note != "" {
		p.Options = append(p.Options, note)
	}
	if r.Hands.EndsShillelagh {
		p.Options = append(p.Options, "Shillelagh ends: the spell ends when you let go of the weapon.")
	}
	return r, nil
}

func (h *HandsPlan) describe() string {
	if h.Hold {
		return fmt.Sprintf("Take the %s in one hand.", h.Name)
	}
	return fmt.Sprintf("Put the %s away. That frees one hand.", h.Name)
}

// focusUse says what holding item does for a class's spells, or "".
func focusUse(b *srd521.Build, item srd521.HandItem) string {
	class := b.Class
	for _, s := range b.Classes {
		if !srd521.CastsThrough(class, item.Focus) {
			class = s.Class
		}
	}
	if !srd521.CastsThrough(class, item.Focus) {
		return ""
	}
	return "While you hold it, it is your Spellcasting Focus: it replaces unpriced Material components, and the hand that holds it also makes Somatic gestures."
}

// handCost previews what the change takes on the character's encounter turn.
func handCost(result *StoredAction, encounter *combat.Encounter) {
	p := result.Preview
	switch encounter.HandCost(result.Hands.Weapon) {
	case combat.HandCostAttack:
		p.Costs = []ActionCost{}
		p.Options = append(p.Options, "Part of the attack you just made with the Attack action: no separate cost.")
	case combat.HandCostInteraction:
		p.Costs = []ActionCost{{ResourceID: "object-interaction", Amount: 1}}
		p.Options = append(p.Options, "It uses this turn's one free object interaction.")
		p.SourceIDs = append(p.SourceIDs, InteractingObjectsSource)
	default:
		p.Costs = []ActionCost{{ResourceID: srd521.ActionUtilize + "-action", Amount: 1}}
		p.Options = append(p.Options, "You already handled one object this turn, so it takes the Utilize action.")
		p.SourceIDs = append(p.SourceIDs, InteractingObjectsSource)
	}
}

// drawReason says why an attack can't draw weapon, which no hand holds, or "".
// Each attack of the Attack action on the character's own turn may draw one
// weapon first, and a Thrown weapon is drawn as part of its throw. It adds the
// hands it read to the preview's revision.
func drawReason(ctx context.Context, database statedb.DBTX, campaignID, actorID, item uuid.UUID, weapon srd521.Weapon, options srd521.WeaponOptions, held HeldObjects, preview *ActionPreview, lock bool) (string, error) {
	first := fmt.Sprintf("Hold the %s first", weapon.Name)
	encounter, err := ReadEncounter(ctx, database, campaignID)
	if err != nil {
		return "", err
	}
	if encounter == nil || encounter.Status != "active" || encounter.Active().ID != actorID {
		return first + ": an attack draws a weapon only on your own turn in an encounter.", nil
	}
	if options.Light && !options.Throw {
		return first + ": the Light property's Bonus Action attack doesn't draw a weapon unless you throw it.", nil
	}
	if options.Speed {
		return first + ": its Bonus Action attack doesn't draw it.", nil
	}
	grapples := GrapplingHands(encounter, actorID)
	if reason := handsReason(held, len(grapples)); reason != "" {
		return reason, nil
	}
	reason, err := stowedReason(ctx, database, campaignID, actorID, item, weapon.Name, lock)
	if err != nil || reason != "" {
		return reason, err
	}
	data, err := json.Marshal([]any{preview.ExpectedRevision, held, grapples})
	if err != nil {
		return "", err
	}
	preview.ExpectedRevision = fmt.Sprintf("draw-weapon-v1:%x", sha256.Sum256(data))
	return "", nil
}

// grapplingHands reads the hands the character's grapples fill in its active
// encounter.
func grapplingHands(ctx context.Context, database statedb.DBTX, campaignID, actorID uuid.UUID) ([]string, error) {
	encounter, err := ReadEncounter(ctx, database, campaignID)
	if err != nil || encounter == nil || encounter.Status != "active" {
		return nil, err
	}
	return GrapplingHands(encounter, actorID), nil
}

// castHands says why a spell cast can't be made with what the character holds,
// or "" (SRD 5.2.1 pp. 105-106). A Somatic component needs a free hand, or the
// hand that holds the spell's Material components or Spellcasting Focus; a
// Cleric's or Paladin's Holy Symbol can be on its Shield. A scroll waives the
// Material component, and Edda rules that the same hand still makes the
// gestures: a scroll is never harder to cast than the spell. It reads records of
// real characters only: the older fixtures state their own components.
func castHands(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction) (string, error) {
	var envelope struct {
		Build srd521.Build `json:"srd521"`
	}
	if !result.Preview.Available || json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Build.Features == nil {
		return "", nil
	}
	somatic, material := false, false
	switch {
	case intent.Kind == srd521.ItemUse:
		return "", nil
	case result.IsCohortCast():
		c := result.Cohort
		if !c.Spell.NeedsComponents(c.Choice) || c.Metamagic.Has("subtle-spell") {
			return "", nil
		}
		somatic, material = c.Spell.Somatic, c.Spell.MaterialText != ""
		if c.Item != nil {
			printed, _ := srd521.CohortSpellByID(c.Spell.ID)
			material = printed.MaterialText != ""
		}
		if c.Focus.ID != uuid.Nil && !c.Focus.Carried {
			return "", nil
		}
	case intent.Kind == combat.EncounterShield, intent.Kind == combat.EncounterHellishRebuke, intent.Kind == combat.EncounterCounterspell:
		// A spell from any item but a scroll needs no component.
		somatic = !result.Scroll.Charged()
	}
	if !somatic {
		return "", nil
	}
	now, err := ReadSpellClock(ctx, database, campaignID)
	if err != nil {
		return "", err
	}
	if srd521.GearAway(&envelope.Build, now) {
		return "", nil
	}
	if envelope.Build.Multi() {
		// Only the focus of the class that casts it makes the gestures.
		sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
		if err != nil {
			return "", err
		}
		entry := intent.EntryID
		if spell, reacts := reactionSpells[intent.Kind]; reacts {
			entry = spell
		}
		srd521.BindClassCasting(&envelope.Build, sheet, entry)
	}
	held, err := ReadHeldObjects(ctx, database, campaignID, pc.ID, false)
	if err != nil {
		return "", err
	}
	grapples, err := grapplingHands(ctx, database, campaignID, pc.ID)
	if err != nil {
		return "", err
	}
	// What can't be told apart from a worn item doesn't stop the cast.
	held.Unclassified = nil
	reason := handsReason(held, len(grapples))
	if reason == "" {
		return "", nil
	}
	if material {
		pactFocus := srd521.WarlockFocus(&envelope.Build) != ""
		if held.BuildShield && srd521.EmblemOnShield(envelope.Build.Class) || slices.ContainsFunc(held.Drop, func(h HeldItem) bool {
			return srd521.CastsThrough(envelope.Build.Class, h.Focus) || pactFocus && h.pactWeapon()
		}) {
			return "", nil
		}
	}
	return "This spell needs a free hand for its Somatic component. " + reason, nil
}
