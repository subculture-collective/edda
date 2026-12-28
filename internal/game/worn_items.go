package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// WornPlan is a previewed change of a worn magic item that is no armor: a
// ring, a cloak, a belt.
type WornPlan struct {
	Item srd521.MagicItem
	On   bool
}

// prepareWorn previews putting on a worn magic item or taking it off, outside
// encounters. It returns nil for an item that isn't one, which the armor rules
// then read. The source gives no time for it, so it takes none; what the item
// gives is in the sheet as long as its record is worn.
func prepareWorn(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, p *ActionPreview, id uuid.UUID, lock bool) (*StoredAction, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,name,properties,equipped,quantity,updated_at FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND item_type='misc' AND (id=$3 OR equipped) ORDER BY id`+locking, campaign.ID, pc.ID, id)
	if err != nil {
		return nil, err
	}
	type record struct {
		ID         uuid.UUID
		Name       string
		Properties []byte
		Equipped   bool
		Quantity   int
		Updated    time.Time
	}
	records, err := pgx.CollectRows(rows, pgx.RowToStructByPos[record])
	if err != nil {
		return nil, err
	}
	var selected *record
	for i := range records {
		if records[i].ID == id {
			selected = &records[i]
		}
	}
	if selected == nil {
		return nil, nil
	}
	item, ok := srd521.ReadMagicItem(selected.Properties)
	if !ok || !item.WornGear() || selected.Quantity != 1 {
		return nil, nil
	}
	on := intent.Kind == srd521.EquipmentEquip
	r := &StoredAction{Preview: p}
	refuse := func(reason string) (*StoredAction, error) { p.Reason = reason; return r, nil }
	if intent.Ability != "" || intent.Skill != "" || intent.SlotLevel != 0 {
		return refuse("Putting an item on or taking it off takes no other choices.")
	}
	switch {
	case on && selected.Equipped:
		return refuse(fmt.Sprintf("You are already wearing the %s.", item.Name))
	case !on && !selected.Equipped:
		return refuse(fmt.Sprintf("You aren't wearing the %s.", item.Name))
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
	if srd521.Shifted(&envelope.Build, now) {
		return refuse("In a Wild Shape form you can't change what you wear: leave the form first.")
	}
	power, _ := srd521.WornPowerOf(item.Family)
	live := srd521.LiveWornPower(pc.Stats, id.String(), now)
	if !on && live != nil && power.Spell == srd521.FlySpell && HasFlyLanding(pc.Stats) {
		return refuse(fmt.Sprintf("The %s holds you in the air: land before you take it off.", item.Name))
	}
	if on {
		stones := 0
		for _, other := range records {
			worn, ok := srd521.ReadMagicItem(other.Properties)
			if ok && other.Equipped && worn.Family == srd521.IounStoneID {
				stones++
			}
			if ok && other.Equipped && worn.WornGear() && item.Slot() != "" && worn.Slot() == item.Slot() {
				return refuse(fmt.Sprintf("Take off the %s first: you can wear only one %s.", worn.Name, item.Slot()))
			}
		}
		if item.Family == srd521.IounStoneID && stones >= srd521.MaxIounStones {
			return refuse(fmt.Sprintf("Take one down first: %d Ioun Stones can orbit your head at once.", srd521.MaxIounStones))
		}
		reason, err := stowedReason(ctx, database, campaign.ID, pc.ID, id, item.Name, lock)
		if err != nil {
			return nil, err
		}
		if reason != "" {
			return refuse(reason)
		}
	}
	before, after, err := wornArmorClass(pc, pc.Stats, id, selected.Properties, on)
	if err != nil {
		return refuse("This character's saved record can't be read with what it wears.")
	}
	if on && item.Family == srd521.IounStoneID && !item.Attuned {
		return refuse(fmt.Sprintf("The %s orbits only the head of whoever is attuned to it: spend a Short Rest attuning to it first.", item.Name))
	}
	r.Worn = &WornPlan{Item: item, On: on}
	r.Equipment = &srd521.EquipmentReceipt{RulesVersion: "srd-5.2.1", Kind: intent.Kind, ItemID: id.String(), Equipment: item.Slug(), Name: item.Name, EquippedBefore: selected.Equipped, EquippedAfter: on, ACBefore: before, ACAfter: after, TimeBefore: now, TimeAfter: now, SourceIDs: []string{item.Listing.Identity, srd521.WearingItemsSource}}
	encoded, err := json.Marshal([]any{p.ExpectedRevision, records, now, intent})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("worn-v1:%x", sha256.Sum256(encoded))
	p.Available, p.Reason = true, ""
	p.CostStatus, p.Costs = "fixture-only", []ActionCost{}
	p.SourceIDs = r.Equipment.SourceIDs
	p.Options = []string{fmt.Sprintf("%s the %s. AC %d to %d. It takes no time.", wearVerb(item, on), item.Name, before, after)}
	if stats, err := srd521.WithWorn(pc.Stats, id.String(), selected.Properties, on); err == nil {
		p.Options = append(p.Options, maximumNote(pc, stats, now)...)
	}
	if on {
		p.Options = append(p.Options, item.Name+": "+item.Gives()+".")
		if item.NeedsAttunement() && !item.Attuned {
			p.Options = append(p.Options, "You aren't attuned to it yet, so it gives you nothing until you are: spend a Short Rest attuning to it.")
		}
	} else if item.Attuned {
		if live != nil {
			p.Options = append(p.Options, "What it does now ends.")
		}
		p.Options = append(p.Options, "You stay attuned to it, but it gives you nothing while you don't wear it.")
	}
	return r, nil
}

func wearVerb(item srd521.MagicItem, on bool) string {
	switch stone, flies := item.Family == srd521.IounStoneID, item.HeavyLoad() > 0; {
	case stone && on:
		return "Toss up"
	case stone:
		return "Take down and stow"
	case flies && on:
		return "Take out"
	case flies:
		return "Put away"
	case on:
		return "Put on"
	}
	return "Take off"
}

// wornArmorClass is the character's Armor Class now and with stats once the
// item is worn or taken off.
func wornArmorClass(pc domain.PlayerCharacter, stats []byte, id uuid.UUID, properties []byte, on bool) (before, after int, err error) {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return 0, 0, err
	}
	if stats, err = srd521.WithWorn(stats, id.String(), properties, on); err != nil {
		return 0, 0, err
	}
	changed, err := srd521.Project(stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return 0, 0, err
	}
	return sheet.Defenses["armor-class"].Value, changed.Defenses["armor-class"].Value, nil
}

// wearable reads a suit of armor or a Shield the character can put on: its
// Equipment slug and its name, for ordinary gear and for magic armor Edda
// plays.
func wearable(rarity string, properties []byte) (slug, name string, ok bool) {
	if rarity == "common" {
		slug = equipmentActivationKey(properties)
		return slug, wearableName(slug), srd521.IsWearable(slug)
	}
	item, ok := srd521.ReadMagicItem(properties)
	if !ok || !item.Armor() {
		return "", "", false
	}
	return item.Slug(), "the " + item.Name, true
}

// stoneCost charges for an Ioun Stone in a fight: a Magic action tosses one up, and one
// Utilize action takes down any number of them.
func stoneCost(result *StoredAction, encounter *combat.Encounter) {
	p := result.Preview
	p.Options[0] = strings.TrimSuffix(p.Options[0], " It takes no time.")
	switch {
	case result.Worn.On:
		p.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}}
		p.Options = append(p.Options, "It takes a Magic action.")
	case encounter.Budget.StonesDown:
		p.Costs = []ActionCost{}
		p.Options = append(p.Options, "It comes down with the Utilize action you already took for your Ioun Stones this turn.")
	default:
		p.Costs = []ActionCost{{ResourceID: srd521.ActionUtilize + "-action", Amount: 1}}
		p.Options = append(p.Options, "It takes the Utilize action, with which you can take down your other Ioun Stones this turn too.")
	}
}
