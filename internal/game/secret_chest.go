package game

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	// ChestRulingKey keeps what goes into a Secret Chest and whether it can.
	ChestRulingKey     = "srd521_chest_ruling"
	chestRulingProfile = "secret-chest-v1"
)

// ChestLoad is what a Secret Chest holds. Items are records of the caster's inventory:
// they belong to nobody while the chest is on the Ethereal Plane. Rest is what the player
// put in besides, in words.
type ChestLoad struct {
	Items []ChestItem `json:"items,omitempty"`
	Rest  string      `json:"rest,omitempty"`
}

// ChestItem is one record in the chest. Bag is the Backpack in the chest that it lies in.
type ChestItem struct {
	ID   uuid.UUID `json:"item_id"`
	Name string    `json:"name"`
	Bag  uuid.UUID `json:"bag_id,omitzero"`
}

func (l ChestLoad) ids() []uuid.UUID {
	out := make([]uuid.UUID, len(l.Items))
	for i, item := range l.Items {
		out[i] = item.ID
	}
	return out
}

// loose are the things that lie in the chest itself, not in a Backpack there.
func (l ChestLoad) loose() []uuid.UUID {
	out := []uuid.UUID{}
	for _, item := range l.Items {
		if item.Bag == uuid.Nil {
			out = append(out, item.ID)
		}
	}
	return out
}

func (l ChestLoad) names() []string {
	out := []string{}
	for _, item := range l.Items {
		if item.Bag != uuid.Nil {
			continue
		}
		var packed []string
		for _, in := range l.Items {
			if in.Bag == item.ID {
				packed = append(packed, in.Name)
			}
		}
		if len(packed) > 0 {
			item.Name += " (with " + joinNames(packed) + ")"
		}
		out = append(out, item.Name)
	}
	return out
}

// What says what the chest holds.
func (l ChestLoad) What() string {
	return strings.Join(slices.DeleteFunc([]string{strings.Join(l.names(), ", "), l.Rest}, func(s string) bool { return s == "" }), "; ")
}

// rules says what goes into the chest, for a preview.
func (l *ChestLoad) rules() string {
	switch {
	case l == nil:
		return ""
	case l.What() == "":
		return " Nothing is in it."
	case len(l.Items) == 0:
		return " In it: " + sentence(l.What())
	}
	return " In it: " + sentence(l.What()) + " What you put in from your inventory leaves it until you call the chest back."
}

// chestRuling is what the player puts into the chest and whether the storyteller says it
// can go in.
type chestRuling struct {
	Profile  string      `json:"profile"`
	Location uuid.UUID   `json:"location_id"`
	Choice   string      `json:"choice"`
	Items    []uuid.UUID `json:"items"`
	Rest     string      `json:"rest"`
	Possible bool        `json:"possible"`
	Why      string      `json:"why"`
}

func readChestRuling(stats []byte, location *uuid.UUID, choice string) *chestRuling {
	var r chestRuling
	if location == nil || !readContact(stats, ChestRulingKey, &r) || r.Profile != chestRulingProfile || r.Location != *location || r.Choice != storyChoice(choice) || hasRepeat(r.Items) || len(r.Items) == 0 && r.Rest == "" {
		return nil
	}
	return &r
}

// chestThing is one thing of the caster that can go into the chest, and then what is in it.
type chestThing []ChestItem

// chestThings are the caster's things that can go into the chest: nothing worn or held,
// loaded, packed or attuned, and not the coins, the chest itself or its replica.
func chestThings(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, lock bool) ([]chestThing, error) {
	gear, err := readGear(ctx, database, campaign, caster, lock)
	if err != nil {
		return nil, err
	}
	transports, err := ReadTransports(ctx, database, campaign, lock)
	if err != nil {
		return nil, err
	}
	holdings, err := readAmmoHoldings(ctx, database, campaign, caster)
	if err != nil {
		return nil, err
	}
	var out []chestThing
	for _, g := range gear {
		identity := readItemIdentity(g.Properties)
		var facts struct {
			ID      string `json:"srd521_id"`
			Attuned bool   `json:"srd521_attuned"`
		}
		_ = json.Unmarshal(g.Properties, &facts)
		if g.Equipped || identity.CoinRecord || facts.Attuned || facts.ID == srd521.RareChestID || facts.ID == srd521.ChestReplicaID || carrierOf(transports, g.ID) != nil || AmmoHoldingReason(g.Properties, g.ID, holdings) != "" {
			continue
		}
		if bag, err := packedOwner(gear, g.ID); err != nil {
			return nil, err
		} else if bag != uuid.Nil {
			continue
		}
		thing := chestThing{{ID: g.ID, Name: quantified(g)}}
		if g.backpack() {
			packed, err := g.packContents()
			if err != nil {
				return nil, err
			}
			for _, id := range packed {
				if i := slices.IndexFunc(gear, func(other gearRecord) bool { return other.ID == id }); i >= 0 {
					thing = append(thing, ChestItem{ID: id, Name: quantified(gear[i]), Bag: g.ID})
				}
			}
		}
		out = append(out, thing)
	}
	return out, nil
}

func quantified(g gearRecord) string {
	if g.Quantity > 1 {
		return fmt.Sprintf("%s ×%d", g.Name, g.Quantity)
	}
	return g.Name
}

// chestLoad is the load of these things, or false when one of them can't go in any more.
func chestLoad(free []chestThing, items []uuid.UUID, rest string) (ChestLoad, bool) {
	load, all := ChestLoad{Rest: rest}, true
	for _, id := range items {
		if i := slices.IndexFunc(free, func(t chestThing) bool { return t[0].ID == id }); i >= 0 {
			load.Items = append(load.Items, free[i]...)
		} else {
			all = false
		}
	}
	return load, all
}

// chestHere is the caster's chest that is in this world with a spell on it, or nil.
func chestHere(live []StoryMagic) *StoryMagic {
	i := slices.IndexFunc(live, func(m StoryMagic) bool { return m.Spell == srd521.SecretChestSpell && !m.Hidden })
	if i < 0 {
		return nil
	}
	return &live[i]
}

// sameAgain is the load of the last time, without what the caster no longer has at hand.
func (m StoryMagic) sameAgain(free []chestThing) ChestLoad {
	if m.Load == nil {
		return ChestLoad{Rest: m.What}
	}
	load, _ := chestLoad(free, m.Load.loose(), m.Load.Rest)
	return load
}

// prepareChest works out what goes into the chest: at a casting what the player chose, and
// later the same again unless they choose anew.
func prepareChest(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	free, err := chestThings(ctx, database, campaign.ID, pc.ID, lock)
	if err != nil {
		return "", err
	}
	load, chosen := ChestLoad{}, false
	if ruling := readChestRuling(pc.Stats, pc.CurrentLocationID, plan.Choice); ruling != nil {
		if load, chosen = chestLoad(free, ruling.Items, ruling.Rest); chosen && !ruling.Possible {
			return "The storyteller says that can't be done: " + sentence(ruling.Why), nil
		}
	}
	if !chosen {
		here := chestHere(plan.Story.Live)
		if plan.Choice != srd521.StoryHide || here == nil {
			return "Choose what you put in the chest, and ask the storyteller whether it can be done.", nil
		}
		load = here.sameAgain(free)
	}
	plan.Story.Load = &load
	return "", nil
}

// chest asks what goes into a Secret Chest and whether it can. To send the chest away
// again with the same things, nobody has to answer.
func (b *sceneBuilder) chest(choice string) (*SceneForm, error) {
	choice = storyChoice(choice)
	spell, _ := srd521.StorySpellByID(srd521.SecretChestSpell)
	here := chestHere(StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now))
	if choice != "" && (choice != srd521.StoryHide || here == nil) {
		return nil, nil
	}
	free, err := chestThings(b.ctx, b.db, b.campaign.ID, b.pc.ID, b.lock)
	if err != nil {
		return nil, err
	}
	read := func(stats []byte) *chestRuling {
		r := readChestRuling(stats, b.pc.CurrentLocationID, choice)
		if r == nil {
			return nil
		}
		if _, all := chestLoad(free, r.Items, r.Rest); !all {
			return nil
		}
		return r
	}
	things := SceneField{ID: "items", Player: true, Label: "What you put in the chest from your inventory", Kind: SceneMany, Optional: true}
	for _, t := range free {
		option := SceneOption{ID: t[0].ID.String(), Label: t[0].Name}
		if len(t) > 1 {
			option.Detail = strings.TrimPrefix(ChestLoad{Items: t}.names()[0], t[0].Name+" ")
			option.Detail = strings.Trim(option.Detail, "()") + " in it"
		}
		things.Options = append(things.Options, option)
	}
	rest := SceneField{ID: "what", Player: true, Label: "What else you put in, which your inventory doesn't list", Kind: SceneText, Max: storyTextMax, Optional: true}
	possible := SceneField{ID: "possible", Label: spell.Check, Kind: SceneOne, Options: yesNo()}
	why := SceneField{ID: "why", When: &SceneWhen{Field: "possible", Option: no}, Label: "What stands in the way", Kind: SceneText, Max: storyTextMax}
	now := read(b.pc.Stats)
	was := func(load ChestLoad) {
		for _, id := range load.loose() {
			things.Value = append(things.Value, id.String())
		}
		if load.Rest != "" {
			rest.Value = []string{load.Rest}
		}
	}
	switch {
	case now != nil:
		load, _ := chestLoad(free, now.Items, now.Rest)
		was(load)
		if possible.Value = []string{yesOr(now.Possible)}; now.Why != "" {
			why.Value = []string{now.Why}
		}
	case here != nil && choice == srd521.StoryHide:
		was(here.sameAgain(free))
	}
	form := &SceneForm{Title: "What goes into the chest", Help: "The chest holds up to 12 cubic feet (3 by 2 by 2 feet) of nonliving things. They leave your character's inventory while the chest is on the Ethereal Plane, and come back when it is called back. Coins stay in the purse. What your character wears, holds, has packed or is attuned to isn't listed.",
		Fields: []SceneField{things, rest, possible, why}}
	form.own = func(v SceneAnswers) error {
		if len(v["items"]) == 0 && v.one("what") == "" {
			return errors.New("Choose at least one thing, or say what else goes into the chest.")
		}
		return nil
	}
	b.settle(form, ChestRulingKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		if err := form.own(v); err != nil {
			return nil, err
		}
		return chestRuling{Profile: chestRulingProfile, Location: *b.pc.CurrentLocationID, Choice: choice, Items: v.ids("items"), Rest: v.one("what"), Possible: v.one("possible") == yes, Why: v.one("why")}, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		load, _ := chestLoad(free, v.ids("items"), v.one("what"))
		ruling.Text = "The GM ruled that this can go into the chest: “" + load.What() + "”."
		if v.one("possible") == no {
			ruling.Text = "The GM ruled that this can't go into the chest: “" + load.What() + "”. " + sentence(v.one("why"))
		}
		return ruling, nil
	}
	// Without an answer the same things go back, and a no is an answer.
	form.Needed = now != nil && !now.Possible || now == nil && choice == ""
	return form, nil
}

// StowInChest takes what goes into a Secret Chest out of the caster's inventory. It reports
// false when the caster no longer has all of it at hand.
func StowInChest(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, load ChestLoad) (bool, error) {
	if len(load.Items) == 0 {
		return true, nil
	}
	tag, err := database.Exec(ctx, `UPDATE items SET player_character_id=NULL,updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND id=ANY($3) AND quantity>0 AND NOT equipped`, campaign, caster, load.ids())
	if err != nil {
		return false, fmt.Errorf("fill the chest: %w", err)
	}
	return int(tag.RowsAffected()) == len(load.Items), nil
}

// OpenChest gives the caster back what was in their Secret Chest, and returns its names.
func OpenChest(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, load *ChestLoad) ([]string, error) {
	if load == nil || len(load.Items) == 0 {
		return nil, nil
	}
	if _, err := database.Exec(ctx, `UPDATE items SET player_character_id=$2,updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id IS NULL AND id=ANY($3)`, campaign, caster, load.ids()); err != nil {
		return nil, fmt.Errorf("empty the chest: %w", err)
	}
	return load.names(), nil
}

// chestWith is the character in whose Secret Chest on the Ethereal Plane an item is, or
// uuid.Nil.
func chestWith(ctx context.Context, database statedb.DBTX, campaign, item uuid.UUID) (uuid.UUID, error) {
	inside, err := json.Marshal([]any{map[string]any{"spell": srd521.SecretChestSpell, "hidden": true, "load": map[string]any{"items": []any{map[string]any{"item_id": item}}}}})
	if err != nil {
		return uuid.Nil, err
	}
	var caster *uuid.UUID
	if err := database.QueryRow(ctx, `SELECT (SELECT id FROM player_characters WHERE campaign_id=$1 AND stats->$2::text @> $3::jsonb ORDER BY id LIMIT 1)`, campaign, StoryMagicKey, inside).Scan(&caster); err != nil {
		return uuid.Nil, fmt.Errorf("look into the chests: %w", err)
	}
	if caster == nil {
		return uuid.Nil, nil
	}
	return *caster, nil
}

// TakeFromChest takes one item out of a character's Secret Chest that is on the Ethereal
// Plane, also out of a Backpack in it.
func TakeFromChest(ctx context.Context, database statedb.DBTX, campaign, caster, item uuid.UUID, now int) error {
	live, _, _, err := readStoryMagic(ctx, database, campaign, caster, now, true)
	if err != nil {
		return err
	}
	for i, m := range live {
		if m.Load == nil || !m.Hidden || !slices.Contains(m.Load.ids(), item) {
			continue
		}
		left := *m.Load
		left.Items = slices.DeleteFunc(slices.Clone(left.Items), func(c ChestItem) bool { return c.ID == item })
		if _, err := database.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,ARRAY[$3::text],(properties->$3::text)-$4::text),updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=ANY($2) AND jsonb_typeof(properties->$3::text)='array' AND jsonb_exists(properties->$3::text,$4::text)`, campaign, left.ids(), srd521.BackpackContentsKey, item.String()); err != nil {
			return fmt.Errorf("take the item out of its pack: %w", err)
		}
		live[i].Load, live[i].What = &left, cmp.Or(left.What(), "nothing")
		return SaveStoryMagic(ctx, database, campaign, caster, live)
	}
	return nil
}
