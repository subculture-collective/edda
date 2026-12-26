package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const InstantSummonsCrushSuffix = ":" + srd521.SummonsCrush

// HeldSummonsPlan is what crushing a sapphire of Instant Summons does. The object comes
// back to the caster's hand, or another creature holds or carries it and the caster learns
// who and where.
type HeldSummonsPlan struct {
	Mark srd521.InstantSummonsMark
	// Owner is the character whose inventory has the object, or uuid.Nil when none has.
	Owner uuid.UUID
	// CarrierName and LocationName are who has the object and where, when it stays there.
	CarrierName, LocationName string
	Remaining                 []srd521.InstantSummonsMark
	// Holds says that the object is a weapon or another thing that counts as held.
	Holds bool
	// Bag is the Backpack that the object comes out of, with what stays in it.
	Bag    uuid.UUID
	Packed []uuid.UUID
	// Load is the vehicle or vessel that the object comes off, with its remaining load.
	Load *Transport
	Left TransportState
	// Chest is the character whose Secret Chest on the Ethereal Plane the object is in.
	Chest uuid.UUID
}

// Returns says that the object comes back.
func (p *HeldSummonsPlan) Returns() bool { return p.CarrierName == "" }

func MarkedSummonsSapphire(raw []byte, id, actor uuid.UUID) (srd521.InstantSummonsMark, bool) {
	var envelope struct {
		Type string                    `json:"srd521_id"`
		GP   int                       `json:"value_gp"`
		Mark srd521.InstantSummonsMark `json:"srd521_instant_summons_sapphire"`
	}
	ok := json.Unmarshal(raw, &envelope) == nil && envelope.Type == srd521.InstantSummonsSapphireID &&
		envelope.Mark.Valid() && envelope.Mark.Sapphire == id && envelope.Mark.Caster == actor &&
		envelope.GP >= srd521.InstantSummonsMinGP && envelope.GP == envelope.Mark.SapphireGP
	return envelope.Mark, ok
}

// markedObject is an object that Instant Summons linked to a sapphire of the caster.
type markedObject struct {
	Mark       srd521.InstantSummonsMark
	Owner      uuid.UUID
	Kind       string
	Equipped   bool
	Properties []byte
	Updated    time.Time
	Marks      []srd521.InstantSummonsMark
	// Gem is the sapphire's own record, and GemHeld says that it counts as equipped.
	Gem     []byte
	GemAt   time.Time
	GemHeld bool
}

// readMarkedObject reads what the caster's sapphire is linked to. It is nil for an item
// that isn't a linked sapphire of the caster, and the reason says why nothing answers it.
func readMarkedObject(ctx context.Context, db statedb.DBTX, campaign, caster, gem uuid.UUID, lock bool) (*markedObject, string, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	o := &markedObject{}
	err := db.QueryRow(ctx, `SELECT properties,updated_at,equipped FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND id=$3 AND item_type='misc' AND quantity=1`+locking, campaign, caster, gem).Scan(&o.Gem, &o.GemAt, &o.GemHeld)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, notLinked, nil
	}
	if err != nil {
		return nil, "", err
	}
	mark, ok := MarkedSummonsSapphire(o.Gem, gem, caster)
	if !ok {
		return nil, notLinked, nil
	}
	o.Mark = mark
	gone := fmt.Sprintf("Nothing answers to the name of the %s any more.", mark.Name)
	var owner *uuid.UUID
	err = db.QueryRow(ctx, `SELECT player_character_id,item_type,equipped,properties,updated_at FROM items WHERE campaign_id=$1 AND id=$2 AND quantity=1`+locking, campaign, mark.Object).Scan(&owner, &o.Kind, &o.Equipped, &o.Properties, &o.Updated)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, gone, nil
	}
	if err != nil {
		return nil, "", err
	}
	if owner != nil {
		o.Owner = *owner
	}
	if o.Marks, err = srd521.DecodeSummonsMarks(o.Properties); err != nil || !slices.Contains(o.Marks, mark) {
		return nil, gone, nil
	}
	return o, "", nil
}

// notLinked refuses a sapphire that Instant Summons didn't link to an object of the caster.
const notLinked = "Choose a sapphire of yours that Instant Summons linked to an object."

// prepareHeldSummons previews crushing a linked sapphire. The preview is the same whether
// the object comes back or another creature has it: only the confirmation tells.
func prepareHeldSummons(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, rawGem string, lock bool) (*StoredAction, error) {
	preview := result.Preview
	preview.Reason = notLinked
	gem, err := uuid.Parse(rawGem)
	if err != nil || gem == uuid.Nil || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: gem.String() + InstantSummonsCrushSuffix}) || pc.CurrentLocationID == nil {
		return result, nil
	}
	refuse := func(reason string, err error) (*StoredAction, error) {
		preview.Reason = reason
		return result, err
	}
	var build struct {
		Data srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &build) != nil || build.Data.Casting != nil && !build.Data.Casting.Verbal {
		return refuse("You must be able to speak the marked object's name.", nil)
	}
	silent, err := InSilence(ctx, db, campaign.ID, pc.ID)
	if err != nil || silent {
		return refuse("You are inside a Silence: nobody can speak the marked object's name there.", err)
	}
	now, err := ReadSpellClock(ctx, db, campaign.ID)
	if err != nil {
		return nil, err
	}
	if srd521.GearAway(&build.Data, now) {
		return refuse("In your form you have no hands for this: leave the form first.", nil)
	}
	object, reason, err := readMarkedObject(ctx, db, campaign.ID, pc.ID, gem, lock)
	if err != nil || object == nil {
		return refuse(reason, err)
	}
	mark := object.Mark
	hands, err := ReadHeldObjects(ctx, db, campaign.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	if object.GemHeld {
		if !slices.ContainsFunc(hands.Unclassified, func(h HeldItem) bool { return h.ID == gem }) {
			return result, nil
		}
		hands.Unclassified = slices.DeleteFunc(hands.Unclassified, func(h HeldItem) bool { return h.ID == gem })
	}
	grapples, err := grapplingHands(ctx, db, campaign.ID, pc.ID)
	if err != nil {
		return nil, err
	}
	if _, err := FreeHand(hands, grapples); err != nil {
		return refuse("A free hand is required to crush the sapphire.", nil)
	}
	if object.Owner == pc.ID && object.Equipped && ThrownAway(object.Properties) == 0 {
		return refuse(fmt.Sprintf("You hold or wear the %s already.", mark.Name), nil)
	}
	transports, err := ReadTransports(ctx, db, campaign.ID, lock)
	if err != nil {
		return nil, err
	}
	if carrierOf(transports, gem) != nil {
		return refuse("Take the sapphire out of the cargo first.", nil)
	}
	plan := &HeldSummonsPlan{Mark: mark, Owner: object.Owner, Remaining: slices.DeleteFunc(slices.Clone(object.Marks), func(m srd521.InstantSummonsMark) bool { return m == mark })}
	if item, ok := srd521.ReadHandItem(object.Properties); ok && object.Kind != "armor" && (item.Weapon != "") == (object.Kind == "weapon") {
		plan.Holds = item.Focus != srd521.FocusBook || item.Owner == pc.ID.String()
	}
	if reason, err = plan.find(ctx, db, campaign, pc, now, transports, lock); err != nil || reason != "" {
		return refuse(reason, err)
	}
	encoded, err := json.Marshal([]any{preview.ExpectedRevision, intent, plan, object, hands, grapples, now})
	if err != nil {
		return nil, err
	}
	preview.ExpectedRevision = fmt.Sprintf("instant-summons-held-v2:%x", sha256.Sum256(encoded))
	preview.Available, preview.Reason = true, ""
	preview.Options = []string{fmt.Sprintf("Speak the name of the %s and crush the sapphire as a Magic action. It appears in your hand, however far away it is, even from another plane. If another creature holds or carries it, it stays where it is, and you learn who that is and where they are. Either way the spell ends.", mark.Name)}
	preview.Costs = []ActionCost{{ResourceID: "magic-action", Amount: 1}, {ResourceID: "marked-sapphire", Amount: 1}}
	preview.SourceIDs = []string{srd521.InstantSummonsSource}
	preview.CostStatus = "fixture-only"
	result.Clock = now
	result.Item = &ItemPlan{ItemID: gem, Quantity: 1, HeldSummons: plan, Encounter: true}
	return result, nil
}

// find says where the object is: with another character, on an animal, in the caster's own
// gear, or wherever the storyteller says it is.
func (p *HeldSummonsPlan) find(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, now int, transports []Transport, lock bool) (string, error) {
	const lost = "Edda doesn't know where the marked object is."
	if p.Owner == uuid.Nil {
		var err error
		if p.Chest, err = chestWith(ctx, db, campaign.ID, p.Mark.Object); err != nil || p.Chest != uuid.Nil {
			return "", err
		}
		var where summonsWhere
		if !readContact(pc.Stats, srd521.SummonsWhereKey, &where) || !where.holds(p.Mark, pc.CurrentLocationID, now) {
			return fmt.Sprintf("The %s isn't among your things. Ask the storyteller whether another creature has it.", p.Mark.Name), nil
		}
		p.CarrierName, p.LocationName = where.Who, where.Where
		return "", nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF p FOR SHARE OF l"
	}
	var name, place string
	var stats []byte
	err := db.QueryRow(ctx, `SELECT p.name,p.stats,l.name FROM player_characters p JOIN locations l ON l.id=p.current_location_id AND l.campaign_id=p.campaign_id WHERE p.campaign_id=$1 AND p.id=$2`+locking, campaign.ID, p.Owner).Scan(&name, &stats, &place)
	if errors.Is(err, pgx.ErrNoRows) {
		return lost, nil
	}
	if err != nil {
		return "", err
	}
	if on := carrierOf(transports, p.Mark.Object); on != nil {
		if on.Kind == srd521.TransportAnimal {
			p.CarrierName, p.LocationName = on.Title(), place
			return "", nil
		}
		p.Load, p.Left = on, on.State
		p.Left.Arrangement = on.State.Arrangement.without(p.Mark.Object, p.Mark.Weight)
	}
	saves, err := srd521.DecodeDeathSaves(stats)
	if err != nil {
		return "", err
	}
	// The dead carry nothing, and neither does whoever left it on a vehicle.
	if p.Owner != pc.ID && !saves.Dead && p.Load == nil {
		if strings.TrimSpace(name) == "" || strings.TrimSpace(place) == "" {
			return lost, nil
		}
		p.CarrierName, p.LocationName = name, place
		return "", nil
	}
	gear, err := readGear(ctx, db, campaign.ID, p.Owner, lock)
	if err != nil {
		return "", err
	}
	if p.Bag, err = packedOwner(gear, p.Mark.Object); err != nil || p.Bag == uuid.Nil {
		return "", err
	}
	bag := gear[slices.IndexFunc(gear, func(g gearRecord) bool { return g.ID == p.Bag })]
	if p.Packed, err = bag.packContents(); err != nil {
		return "", err
	}
	p.Packed = slices.DeleteFunc(p.Packed, func(id uuid.UUID) bool { return id == p.Mark.Object })
	return "", nil
}

// without is the load once an item is gone from it, whether it lay on the vehicle or in a
// loaded Backpack.
func (a *Arrangement) without(item uuid.UUID, weight srd521.Pounds) *Arrangement {
	left := *a
	left.Cargo, left.Total = nil, a.Total.Less(weight)
	for _, entry := range a.Cargo {
		if entry.ItemID == item {
			continue
		}
		if slices.Contains(entry.Contents, item) {
			entry.Contents = slices.DeleteFunc(slices.Clone(entry.Contents), func(id uuid.UUID) bool { return id == item })
			entry.Weight = entry.Weight.Less(weight)
		}
		left.Cargo = append(left.Cargo, entry)
	}
	if len(left.Cargo) == 0 && len(left.Animals) == 0 {
		return nil
	}
	return &left
}

// summonsWhere is the storyteller's word on who has a marked object that no character has.
// Who and Where are empty when nobody holds or carries it. It counts for an hour.
type summonsWhere struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Cast     uuid.UUID `json:"cast_id"`
	At       int       `json:"at"`
	Who      string    `json:"who,omitempty"`
	Where    string    `json:"where,omitempty"`
}

const summonsWhereProfile = "instant-summons-where-v1"

func (w summonsWhere) holds(mark srd521.InstantSummonsMark, location *uuid.UUID, now int) bool {
	return w.Profile == summonsWhereProfile && location != nil && w.Location == *location && w.Cast == mark.CastID && w.At <= now && now < w.At+3600 && (w.Who == "") == (w.Where == "")
}

// whoHas asks who has a marked object that isn't in any character's inventory. The answer
// stays hidden from the player until the sapphire is crushed.
func (b *sceneBuilder) whoHas(gem uuid.UUID) (*SceneForm, error) {
	object, _, err := readMarkedObject(b.ctx, b.db, b.campaign.ID, b.pc.ID, gem, b.lock)
	if err != nil || object == nil || object.Owner != uuid.Nil {
		return nil, err
	}
	if chest, err := chestWith(b.ctx, b.db, b.campaign.ID, object.Mark.Object); err != nil || chest != uuid.Nil {
		return nil, err
	}
	name := object.Mark.Name
	taken := &SceneWhen{Field: "held", Option: yes}
	form := &SceneForm{Title: "Who has the " + name,
		Help: "The character crushes the sapphire that is linked to the " + name + ", which isn't among their things. If nobody holds or carries it, it appears in the character's hand, however far away it is, even from another plane. Otherwise it stays where it is, and the character learns who has it and where. The player reads the answer only after crushing the sapphire.",
		Fields: []SceneField{
			{ID: "held", Label: "Does another creature hold or carry the " + name + " now?", Kind: SceneOne, Options: yesNo()},
			{ID: "who", When: taken, Label: "Who that creature is", Kind: SceneText, Max: 120},
			{ID: "where", When: taken, Label: "Where that creature is now", Kind: SceneText, Max: 200},
		}}
	return b.settle(form, srd521.SummonsWhereKey, "The GM ruled on who has the "+name+".", func(stats []byte) bool {
		var w summonsWhere
		return !readContact(stats, srd521.SummonsWhereKey, &w) || !w.holds(object.Mark, b.pc.CurrentLocationID, b.now)
	}, func(v SceneAnswers) (any, error) {
		return summonsWhere{Profile: summonsWhereProfile, Location: *b.pc.CurrentLocationID, Cast: object.Mark.CastID, At: b.now, Who: v.one("who"), Where: v.one("where")}, nil
	}), nil
}

// SummonsHandoff declares one real, accepted handoff at both actors' saved
// scene. It never identifies or edits the invisible inscription.
type SummonsHandoff struct {
	From     uuid.UUID `json:"from_actor_id"`
	To       uuid.UUID `json:"to_actor_id"`
	Object   uuid.UUID `json:"object_id"`
	Location uuid.UUID `json:"location_id"`
	Accepted bool      `json:"accepted"`
}

func (d SummonsHandoff) Valid() bool {
	return d.From != uuid.Nil && d.To != uuid.Nil && d.From != d.To && d.Object != uuid.Nil && d.Location != uuid.Nil && d.Accepted
}
func SummonsHandoffGearClear(ctx context.Context, db statedb.DBTX, campaign, object uuid.UUID) (bool, error) {
	rows, err := ReadTransports(ctx, db, campaign, true)
	return err == nil && carrierOf(rows, object) == nil, err
}
