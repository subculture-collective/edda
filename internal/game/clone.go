package game

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CloneRecord is what a Clone keeps: whom it duplicates, and once their soul has come
// to it, what the old body still carries.
type CloneRecord struct {
	Of   uuid.UUID `json:"of"`
	Name string    `json:"name"`
	// Character marks one of the owner's characters, and Own the caster.
	Character bool `json:"character,omitempty"`
	Own       bool `json:"own,omitempty"`
	// HP is what a creature that is no character wakes with, or 0 when unknown.
	HP int `json:"hp,omitempty"`
	// Grown is the campaign second at which the clone is finished.
	Grown int `json:"grown_at"`
	// Vessel is the item it grows in. It stays where the spell was cast.
	Vessel uuid.UUID `json:"vessel_id,omitzero"`
	// Left are the belongings that stayed with the old body.
	Left *LeftBehind `json:"left,omitempty"`

	// ready says that the soul can come to the clone now, or that the belongings are
	// in reach (settleClones).
	ready bool
}

// LeftBehind is what an old body carries, and where it lies.
type LeftBehind struct {
	Location uuid.UUID   `json:"location_id"`
	Place    string      `json:"place"`
	Items    []uuid.UUID `json:"items"`
}

// cloneRuling is whom a casting of Clone duplicates, or which clone a later use is
// about.
type cloneRuling struct {
	Of uuid.UUID `json:"of"`
}

// wakesClone is the entry that lets a soul go to its clone. It needs no action, and
// the caster can be the one who died.
const wakesClone = srd521.CloneSpell + ":" + srd521.StoryWake

// ofItself reports a casting entry that is no act of the caster's body: whether that can
// act does not matter.
func ofItself(entry string) bool {
	return entry == setsOffHeld || entry == wakesClone || ofSoul(entry)
}

// clonedElsewhere is the detail of a creature that a piece of its flesh stands for.
const clonedElsewhere = "Not here: you need at least 1 cubic inch of its flesh."

// settleClones works out what each clone among live can do now. The caster is pc.
func settleClones(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, live []StoryMagic, now int) error {
	for _, m := range live {
		c := m.Clone
		if c == nil || c.Left == nil && now < c.Grown {
			continue
		}
		var data []byte
		var location *uuid.UUID
		var dead bool
		var err error
		if c.Character {
			err = database.QueryRow(ctx, `SELECT stats,current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`, c.Of, campaign).Scan(&data, &location)
		} else {
			err = database.QueryRow(ctx, `SELECT COALESCE(properties,'{}'::jsonb),NOT alive FROM npcs WHERE id=$1 AND campaign_id=$2`, c.Of, campaign).Scan(&data, &dead)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			// A summoned creature can be gone without a trace.
			continue
		}
		if err != nil {
			return fmt.Errorf("read the cloned creature: %w", err)
		}
		if c.Character {
			saves, err := srd521.DecodeDeathSaves(data)
			if err != nil {
				return err
			}
			dead = saves.Dead
		}
		if c.Left != nil {
			here := func(at *uuid.UUID) bool { return at != nil && *at == c.Left.Location }
			c.ready = !dead && here(location) && here(pc.CurrentLocationID)
			continue
		}
		// Only a death after the clone was finished sends the soul to it.
		ago, recorded := srd521.DeadSeconds(data, now)
		c.ready = dead && (!recorded || now-ago >= c.Grown)
	}
	return nil
}

// use is the later use the clone has now, or "".
func (c *CloneRecord) use() string {
	switch {
	case c == nil || !c.ready:
		return ""
	case c.Left != nil:
		return srd521.StoryGather
	}
	return srd521.StoryWake
}

// cloneNotes say for the player how a clone is.
func (m StoryMagic) cloneNotes(now int) []string {
	if m.Clone == nil || m.Clone.Left != nil {
		return nil
	}
	grown := "finished"
	if now < m.Clone.Grown {
		grown = "finished in " + srd521.TimeLeft(m.Clone.Grown-now)
	}
	return []string{"of " + m.Clone.Name + ", in " + m.Place, grown}
}

// cloneLine tells the storyteller how a clone is.
func (m StoryMagic) cloneLine(now int) string {
	c := m.Clone
	if c == nil {
		return ""
	}
	name := c.Name
	if c.Own {
		name = "the character"
	}
	out := " It is a clone of " + name + "."
	switch {
	case now < c.Grown:
		return out + " It is finished in " + srd521.TimeLeft(c.Grown-now) + ", and is of no use to anyone who dies before that."
	case c.ready:
		return out + " It is finished, and the creature has died. The player lets the soul go to the clone on the character sheet: don't bring the creature back in the story yourself."
	}
	return out + " It is finished. If somebody disturbs the vessel, call end_magic."
}

// oldBody tells the storyteller about the body that a cloned creature left behind.
func (m StoryMagic) oldBody() string {
	who := m.Clone.Name + " lives"
	if m.Clone.Own {
		who = "lives"
	}
	return who + " on in a clone after dying. The old body lies in " + m.Clone.Left.Place + " with what it carried, and nothing brings it back to life. The player takes the belongings back on the character sheet, once they are there. If somebody else takes all of them, call end_magic"
}

// cloneWaits reports the stats of a dead character whose own clone was finished before
// it died.
func cloneWaits(stats []byte) bool {
	var stored struct {
		Magic []StoryMagic       `json:"srd521_story_magic"`
		Death srd521.DeathRecord `json:"srd521_death"`
	}
	if json.Unmarshal(stats, &stored) != nil {
		return false
	}
	return slices.ContainsFunc(stored.Magic, func(m StoryMagic) bool {
		return m.Clone != nil && m.Clone.Own && m.Clone.Left == nil && stored.Death.DiedAt >= m.Clone.Grown
	})
}

// cloneable are the creatures Clone can duplicate: those here, and those the story has
// shown the caster elsewhere, for a piece of their flesh.
func (b *sceneBuilder) cloneable() (here, away []sceneCreature, err error) {
	here = []sceneCreature{{ID: b.pc.ID, Name: b.pc.Name, party: true}}
	for _, read := range []func(bool) ([]sceneCreature, error){b.partyHere, b.knownHere} {
		found, err := read(true)
		if err != nil {
			return nil, nil, err
		}
		here = append(here, found...)
	}
	known, err := b.dreamers()
	if err != nil {
		return nil, nil, err
	}
	for _, c := range known {
		if !hasOwnFacts(c.Raw) && !slices.ContainsFunc(here, func(h sceneCreature) bool { return h.ID == c.ID }) {
			away = append(away, c)
		}
	}
	return here, away, nil
}

// cloneField asks whom a casting of Clone duplicates, or which clone a later use is
// about.
func (b *sceneBuilder) cloneField(choice string) (SceneField, error) {
	field := SceneField{ID: "of", Player: true, Label: "Whom you clone", Kind: SceneOne}
	if !srd521.StoryUse(choice) {
		here, away, err := b.cloneable()
		if err != nil {
			return field, err
		}
		for _, c := range here {
			field.Options = append(field.Options, c.option())
		}
		for _, c := range away {
			o := c.option()
			o.Detail = clonedElsewhere
			field.Options = append(field.Options, o)
		}
	} else {
		field.Label = "Whose soul goes to its clone"
		if choice == srd521.StoryGather {
			field.Label = "Whose old body lies here"
		}
		live := StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now)
		if err := settleClones(b.ctx, b.db, b.campaign.ID, b.pc, live, b.now); err != nil {
			return field, err
		}
		for _, m := range live {
			if m.Clone.use() == choice {
				field.Options = append(field.Options, SceneOption{ID: m.Cast.String(), Label: m.Clone.Name, Detail: m.What})
			}
		}
	}
	if len(field.Options) > 0 {
		field.Value = []string{field.Options[0].ID}
	}
	return field, nil
}

// prepareClone checks whom a casting of Clone duplicates, or finds the clone of a
// later use. It returns why neither can be done, or "".
func prepareClone(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	story := plan.Story
	if srd521.StoryUse(plan.Choice) {
		enc, err := ReadEncounter(ctx, database, campaign.ID)
		if err != nil {
			return "", err
		}
		if enc != nil && enc.Status == "active" {
			return "That waits until the fight is over.", nil
		}
		if story.Ruling == nil {
			return "", nil
		}
		plan.Targets = slices.DeleteFunc(plan.Targets, func(t CohortTarget) bool { return t.ID != story.Ruling.Clone.Of })
		i := slices.IndexFunc(story.Live, func(m StoryMagic) bool { return m.Cast == story.Ruling.Clone.Of })
		if len(plan.Targets) == 0 || i < 0 {
			story.Ruling = nil
			return "", nil
		}
		story.Clone = story.Live[i].Clone
		return "", nil
	}
	if story.Ruling == nil {
		return "", nil
	}
	b, err := newSceneBuilder(ctx, database, campaign, pc, lock)
	if err != nil || b == nil {
		return "", err
	}
	here, away, err := b.cloneable()
	if err != nil {
		return "", err
	}
	all := slices.Concat(here, away)
	i := slices.IndexFunc(all, func(c sceneCreature) bool { return c.ID == story.Ruling.Clone.Of })
	if i < 0 {
		story.Ruling = nil
		return "", nil
	}
	c := all[i]
	story.Clone = &CloneRecord{Of: c.ID, Name: c.Name, Character: c.party, Own: c.ID == pc.ID}
	if !c.party {
		story.Clone.HP = c.HP
		if c.block != nil {
			story.Clone.HP = max(c.HP, c.block.monster.HP.Average)
		}
	}
	return "", nil
}

// cloneRules say in a preview whom the spell is about.
func (p *StoryPlan) cloneRules(choice string) string {
	if p.Clone == nil {
		return ""
	}
	switch choice {
	case srd521.StoryWake:
		return " " + p.Clone.Name + " wakes with all their Hit Points where the vessel stands."
	case srd521.StoryGather:
		return " " + p.Clone.Name + " takes it back."
	}
	return " You clone " + p.Clone.Name + "."
}

// LeaveBelongings takes from a character everything it carries, which stays with its
// old body, and gives it an empty coin record. What is loaded on an animal, a vehicle
// or a vessel is not on it, and neither is a chest on the Ethereal Plane. The result is
// nil for a body that carried nothing.
func LeaveBelongings(ctx context.Context, database statedb.DBTX, campaign, character uuid.UUID) (*LeftBehind, []string, error) {
	left := &LeftBehind{Items: []uuid.UUID{}}
	var stats []byte
	if err := database.QueryRow(ctx, `SELECT p.stats,p.current_location_id,l.name FROM player_characters p JOIN locations l ON l.id=p.current_location_id AND l.campaign_id=p.campaign_id WHERE p.id=$1 AND p.campaign_id=$2 FOR UPDATE OF p`, character, campaign).Scan(&stats, &left.Location, &left.Place); err != nil {
		return nil, nil, fmt.Errorf("read where the body lies: %w", err)
	}
	transports, err := ReadTransports(ctx, database, campaign, true)
	if err != nil {
		return nil, nil, err
	}
	elsewhere := []uuid.UUID{}
	for _, t := range transports {
		if t.State.Arrangement == nil {
			continue
		}
		for _, c := range t.State.Arrangement.Cargo {
			elsewhere = append(append(elsewhere, c.ItemID), c.Contents...)
		}
	}
	var stored struct {
		Magic []StoryMagic `json:"srd521_story_magic"`
	}
	if err := json.Unmarshal(stats, &stored); err != nil {
		return nil, nil, err
	}
	for _, m := range stored.Magic {
		if m.Hidden && m.Chest != uuid.Nil {
			elsewhere = append(elsewhere, m.Chest)
		}
	}
	coins, _, err := ReadCoinHolding(ctx, database, campaign, character, true)
	if err != nil {
		return nil, nil, err
	}
	if coins != nil && coins.Coins.IsZero() {
		elsewhere = append(elsewhere, coins.ItemID)
	}
	items, names, err := handOver(ctx, database, `UPDATE items SET player_character_id=NULL,equipped=false,properties=properties-'`+srd521.ItemAttunedKey+`',updated_at=clock_timestamp() WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND NOT id=ANY($3) RETURNING id,name`, campaign, character, elsewhere)
	if err != nil {
		return nil, nil, fmt.Errorf("leave the belongings: %w", err)
	}
	if slices.ContainsFunc(items, func(id uuid.UUID) bool { return coins != nil && id == coins.ItemID }) {
		if _, err := database.Exec(ctx, `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Coin Pouch','misc','common',1,'{"srd521_gold":0}')`, campaign, character); err != nil {
			return nil, nil, fmt.Errorf("start a coin record: %w", err)
		}
	}
	if left.Items = items; len(items) == 0 {
		return nil, nil, nil
	}
	return left, names, nil
}

// GatherBelongings gives a character back what its old body carried. The coins go to
// the record it has now. It returns the names of what came back.
func GatherBelongings(ctx context.Context, database statedb.DBTX, campaign, character uuid.UUID, left LeftBehind) ([]string, error) {
	held, _, err := ReadCoinHolding(ctx, database, campaign, character, true)
	if err != nil {
		return nil, err
	}
	names := []string{}
	if held != nil {
		var old uuid.UUID
		var properties []byte
		err := database.QueryRow(ctx, `UPDATE items SET quantity=0,updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=ANY($2) AND player_character_id IS NULL AND quantity=1 AND jsonb_exists(properties,'srd521_gold') RETURNING id,properties`, campaign, left.Items).Scan(&old, &properties)
		if err != nil && err != pgx.ErrNoRows {
			return nil, fmt.Errorf("read the coins left behind: %w", err)
		}
		if err == nil {
			coins, err := parseCoinRecord(properties)
			if err != nil {
				return nil, err
			}
			after, err := held.Coins.Credit(coins)
			if err != nil {
				return nil, err
			}
			if written, err := WriteCoinHolding(ctx, database, campaign, character, held, after); err != nil || !written {
				return nil, cmp.Or(err, fmt.Errorf("the character's coins changed"))
			}
			names = append(names, coins.String())
		}
	}
	_, items, err := handOver(ctx, database, `UPDATE items SET player_character_id=$2,updated_at=clock_timestamp() WHERE campaign_id=$1 AND id=ANY($3) AND player_character_id IS NULL AND quantity>0 RETURNING id,name`, campaign, character, left.Items)
	if err != nil {
		return nil, fmt.Errorf("take the belongings back: %w", err)
	}
	return append(items, names...), nil
}

// handOver changes who has items and returns them by name.
func handOver(ctx context.Context, database statedb.DBTX, query string, args ...any) ([]uuid.UUID, []string, error) {
	rows, err := database.Query(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	type item struct {
		ID   uuid.UUID
		Name string
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[item])
	if err != nil {
		return nil, nil, err
	}
	slices.SortFunc(items, func(a, b item) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID.String(), b.ID.String()))
	})
	ids, names := make([]uuid.UUID, len(items)), make([]string, len(items))
	for i, one := range items {
		ids[i], names[i] = one.ID, one.Name
	}
	return ids, names, nil
}
