package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	groundRulingKey     = "srd521_ground_ruling"
	groundRulingProfile = "holy-ground-v1"
)

// kindNames name creature types: "Fiends and Undead".
func kindNames(kinds []string) string {
	out := []string{}
	for _, kind := range kinds {
		out = append(out, creatureKinds(kind))
	}
	return joinNames(out)
}

// ground is what the caster of a live Forbiddance or Hallow decided, or nil.
func (m StoryMagic) ground() *srd521.HolyGround {
	if m.Ward == nil || !m.Contract().Ground {
		return nil
	}
	return m.Ward.Ground
}

// groundSays says what a casting of a ground spell with choice decided, with a space
// before it.
func groundSays(spell, choice string, g *srd521.HolyGround) string {
	if g == nil {
		return ""
	}
	out := fmt.Sprintf(" It reaches %d feet from its middle.", g.Feet)
	switch {
	case spell == srd521.ForbiddanceSpell:
		return out + " It hurts " + kindNames(g.Kinds) + "."
	case len(g.Kinds) > 0:
		out += " " + kindNames(g.Kinds) + " can't enter."
	}
	works := map[string]string{
		srd521.HallowCourage: "Courage works on ", srd521.HallowInterference: "It stops the teleportation of ", srd521.HallowFear: "Fear works on ",
		srd521.HallowResistance: "The Resistance to " + capitalized(g.Type) + " damage is for ", srd521.HallowTongues: "Tongues works on ",
		srd521.HallowVulnerability: "The Vulnerability to " + capitalized(g.Type) + " damage is for ",
	}[choice]
	if works != "" {
		out += " " + works + kindNames(g.Who) + "."
	}
	return out
}

// groundNote says for the player whom a live ground spell works against, or is "".
func (m StoryMagic) groundNote() string {
	g := m.ground()
	switch {
	case g == nil || len(g.Kinds) == 0:
		return ""
	case m.Spell == srd521.ForbiddanceSpell:
		return "hurts " + kindNames(g.Kinds)
	}
	return "keeps " + kindNames(g.Kinds) + " out"
}

// groundLine tells the storyteller how to play a live ground spell, or is "".
func (m StoryMagic) groundLine() string {
	if m.ground() == nil {
		return ""
	}
	out := groundSays(m.Spell, m.Choice, m.ground())
	if m.Spell == srd521.ForbiddanceSpell {
		return out + " Call " + domain.SpringWardTool + " for a creature of those types that enters without saying the password, and for one that is still there after 6 seconds."
	}
	return out + " Play that in the story: Edda rolls nothing for it outside a fight."
}

// groundFields are the questions of a Forbiddance or a Hallow beyond the player's words.
func groundFields(spell srd521.StorySpell, choice string, now *storyRuling) []SceneField {
	reach := srd521.GroundReach(spell.ID)
	kinds := SceneField{ID: "kinds", Player: true, Label: "The types of creatures that it hurts", Kind: SceneMany}
	if spell.ID == srd521.HallowSpell {
		kinds.Label, kinds.Optional = "The types of creatures that can't enter", true
	}
	feet := feetField("feet", "How far it reaches from its middle, in feet", srd521.GroundStep, reach, reach)
	who := SceneField{ID: "who", Player: true, Label: "The types of creatures that the extra effect works on", Kind: SceneMany}
	damage := SceneField{ID: "type", Player: true, Label: "The damage type", Kind: SceneOne}
	feet.Player = true
	for _, kind := range srd521.GroundTypes() {
		kinds.Options = append(kinds.Options, SceneOption{ID: kind, Label: creatureKinds(kind)})
	}
	for _, kind := range srd521.LocateCreatureKinds {
		who.Options = append(who.Options, SceneOption{ID: kind, Label: creatureKinds(kind)})
	}
	for _, kind := range srd521.GroundDamageTypes() {
		damage.Options = append(damage.Options, SceneOption{ID: kind, Label: capitalized(kind)})
	}
	if now != nil {
		g := now.Ward.Ground
		kinds.Value, who.Value, feet.Value = g.Kinds, g.Who, []string{fmt.Sprint(g.Feet)}
		if g.Type != "" {
			damage.Value = []string{g.Type}
		}
	}
	fields := []SceneField{kinds, feet}
	some, typed := srd521.GroundWants(spell.ID, choice)
	if some {
		fields = append(fields, who)
	}
	if typed {
		fields = append(fields, damage)
	}
	return fields
}

// groundAnswers reads the player's answers to groundFields.
func groundAnswers(v SceneAnswers) *srd521.HolyGround {
	return &srd521.HolyGround{Kinds: append([]string{}, v["kinds"]...), Feet: v.number("feet"), Who: v["who"], Type: v.one("type")}
}

// GroundStand is who stands on the ground of one live spell in a fight, and which of them
// said the password of a Forbiddance.
type GroundStand struct {
	Cast uuid.UUID   `json:"cast_id"`
	Who  []uuid.UUID `json:"who"`
	Free []uuid.UUID `json:"free,omitempty"`
}

// groundRuling is the storyteller's answer about who is on a caster's holy ground in a
// fight. It holds for the turn it was given on.
type groundRuling struct {
	Profile   string        `json:"profile"`
	Location  uuid.UUID     `json:"location_id"`
	Encounter uuid.UUID     `json:"encounter_id"`
	Round     int           `json:"round"`
	Turn      int           `json:"turn"`
	Spell     string        `json:"spell"`
	There     []GroundStand `json:"there"`
}

// groundsHere are the live castings of spell, or of both ground spells when it is "",
// at a location.
func groundsHere(live []StoryMagic, spell string, location *uuid.UUID) []StoryMagic {
	return slices.DeleteFunc(slices.Clone(live), func(m StoryMagic) bool {
		return m.ground() == nil || spell != "" && m.Spell != spell || location == nil || m.Location != *location
	})
}

// readGround reads who the storyteller said is on each of grounds in this turn of the
// fight, or nil.
func readGround(stats []byte, location *uuid.UUID, encounter *combat.Encounter, grounds []StoryMagic) *groundRuling {
	var stored map[string]json.RawMessage
	var r groundRuling
	if location == nil || encounter == nil || encounter.Status != "active" || len(grounds) == 0 || json.Unmarshal(stats, &stored) != nil ||
		!exactFields(stored[groundRulingKey], "profile", "location_id", "encounter_id", "round", "turn", "spell", "there") || json.Unmarshal(stored[groundRulingKey], &r) != nil {
		return nil
	}
	if r.Profile != groundRulingProfile || r.Location != *location || r.Encounter != encounter.ID || r.Round != encounter.Round || r.Turn != encounter.Turn ||
		r.Spell != grounds[0].Spell || len(r.There) != len(grounds) {
		return nil
	}
	for i, one := range r.There {
		if one.Cast != grounds[i].Cast {
			return nil
		}
	}
	return &r
}

// onGround asks who is on the ground of a Forbiddance or a Hallow in a fight.
func (b *sceneBuilder) onGround(s SceneSubject) (*SceneForm, error) {
	grounds := groundsHere(StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now), s.Spell, b.pc.CurrentLocationID)
	if !b.fighting() || len(grounds) == 0 {
		return nil, nil
	}
	read := func(stats []byte) *groundRuling { return readGround(stats, b.pc.CurrentLocationID, b.enc, grounds) }
	now, label := read(b.pc.Stats), grounds[0].Contract().Label
	form := &SceneForm{Title: "Who is on the ground of your " + label}
	options := []SceneOption{}
	for _, a := range b.enc.Actors {
		if a.HP > 0 || a.Player {
			o := SceneOption{ID: a.ID.String(), Label: a.Name}
			if a.Player {
				o.Label += " (you)"
			}
			options = append(options, o)
		}
	}
	fields := func(i int) (who, free string) { return fmt.Sprintf("who-%d", i+1), fmt.Sprintf("password-%d", i+1) }
	for i, m := range grounds {
		whoID, freeID := fields(i)
		form.Help += " You said: “" + m.What + "”. " + storyEffect(m.Contract(), m.Choice, m.Slot, "your character") + groundSays(m.Spell, m.Choice, m.ground())
		who := SceneField{ID: whoID, Label: fmt.Sprintf("Who is in the area now, up to %d feet from its middle", m.ground().Feet), Kind: SceneMany, Options: options, Optional: true}
		free := SceneField{ID: freeID, Label: "Who of them said the password as they came in", Kind: SceneMany, Options: options, Optional: true}
		if len(grounds) > 1 {
			who.Label += " (“" + m.What + "”)"
			free.Label += " (“" + m.What + "”)"
		}
		if now != nil {
			who.Value, free.Value = idStrings(now.There[i].Who), idStrings(now.There[i].Free)
		} else if j := slices.IndexFunc(b.enc.Barriers, func(x combat.Barrier) bool { return x.CastID == m.Cast }); j >= 0 {
			who.Value, free.Value = idStrings(b.enc.Barriers[j].Inside), idStrings(b.enc.Barriers[j].Free)
		}
		form.Fields = append(form.Fields, who)
		if m.Spell == srd521.ForbiddanceSpell {
			form.Fields = append(form.Fields, free)
		}
	}
	form.Help = strings.TrimSpace(form.Help)
	b.settle(form, groundRulingKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		r := groundRuling{Profile: groundRulingProfile, Location: *b.pc.CurrentLocationID, Encounter: b.enc.ID, Round: b.enc.Round, Turn: b.enc.Turn, Spell: s.Spell, There: []GroundStand{}}
		for i, m := range grounds {
			whoID, freeID := fields(i)
			one := GroundStand{Cast: m.Cast, Who: append([]uuid.UUID{}, v.ids(whoID)...), Free: v.ids(freeID)}
			if slices.ContainsFunc(one.Free, func(id uuid.UUID) bool { return !slices.Contains(one.Who, id) }) {
				return nil, errors.New("Only a creature in the area can have said the password as it came in.")
			}
			r.There = append(r.There, one)
		}
		return r, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		for i := range grounds {
			whoID, freeID := fields(i)
			names := namesOf(options, v.ids(whoID))
			if names == "" {
				names = "nobody"
			}
			ruling.Text = strings.TrimSpace(ruling.Text + " The GM ruled who is on the ground of " + label + ": " + names + ".")
			if free := namesOf(options, v.ids(freeID)); free != "" {
				ruling.Text += " These said the password: " + free + "."
			}
		}
		return ruling, nil
	}
	return form, nil
}

// prepareGround prepares saying who is on the ground of a Forbiddance or a Hallow in a
// fight. It returns why that can't be done, or "".
func prepareGround(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget) (string, error) {
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	label := plan.Spell.Label
	if encounter == nil || encounter.Status != "active" {
		return "Outside a fight the storyteller says who comes onto the ground of your " + label + ".", nil
	}
	grounds := groundsHere(plan.Story.Live, plan.Spell.ID, pc.CurrentLocationID)
	if len(grounds) == 0 {
		return "No " + label + " of yours is here.", nil
	}
	r := readGround(pc.Stats, pc.CurrentLocationID, encounter, grounds)
	if r == nil {
		return "Ask the storyteller who is on the ground of your " + label + ".", nil
	}
	plan.Story.There, plan.Targets = r.There, []CohortTarget{self}
	for _, one := range r.There {
		names := []string{}
		for _, a := range encounter.Actors {
			if slices.Contains(one.Who, a.ID) {
				names = append(names, a.Name)
			}
		}
		plan.Story.on = append(plan.Story.on, joinNames(names))
	}
	return "", nil
}

// groundRules say who stands on the ground, for the preview.
func (p *StoryPlan) groundRules() string {
	if len(p.on) == 0 {
		return "The storyteller says who is on the ground of your " + p.Spell.Label + ". From then on Edda follows who enters it and leaves it in this fight. It takes no action."
	}
	out := ""
	for _, names := range p.on {
		if names == "" {
			names = "nobody"
		}
		out += "On the ground of your " + p.Spell.Label + ": " + names + ". "
	}
	return out + "It takes no action."
}

// GroundBarrier is the ground of a live Forbiddance or Hallow for a fight, with nobody on it
// yet.
func (m StoryMagic) GroundBarrier() combat.Barrier {
	g := m.ground()
	return combat.Barrier{CastID: m.Cast, Spell: m.Spell, Label: m.Contract().Label, Slot: m.Slot, Reach: g.Feet, Type: g.Type, Effect: m.Choice}
}

// GroundStops says whether a creature of a type can't enter a Hallow, and whether the
// spell works on it otherwise: a Forbiddance hurts it, or a Hallow's extra effect holds
// for it.
func (m StoryMagic) GroundStops(creatureType string) (stops, affects bool) {
	g := m.ground()
	if g == nil {
		return false, false
	}
	if m.Spell == srd521.ForbiddanceSpell {
		return false, slices.Contains(g.Kinds, creatureType)
	}
	return slices.Contains(g.Kinds, creatureType), slices.Contains(g.Who, creatureType)
}

// liveWards are the wards on places of the campaign's characters that keep reports.
func liveWards(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, now int, lock bool, keep func(StoryMagic) bool) ([]StoryMagic, error) {
	query := `SELECT stats FROM player_characters WHERE campaign_id=$1 AND stats ? $2 ORDER BY id`
	if lock {
		query += ` FOR UPDATE`
	}
	rows, err := database.Query(ctx, query, campaign, StoryMagicKey)
	if err != nil {
		return nil, fmt.Errorf("read the wards on places: %w", err)
	}
	defer rows.Close()
	var out []StoryMagic
	for rows.Next() {
		var stats []byte
		if err := rows.Scan(&stats); err != nil {
			return nil, err
		}
		for _, m := range StoryMagicOn(stats, nil, now) {
			if m.Ward != nil && keep(m) {
				out = append(out, m)
			}
		}
	}
	return out, rows.Err()
}

// closedGround says where a Forbiddance or a Hallow stops teleportation and travel
// between planes, at one location or anywhere. Each has a space before it.
func (b *sceneBuilder) closedGround(location *uuid.UUID) (string, error) {
	grounds, err := liveWards(b.ctx, b.db, b.campaign.ID, b.now, false, func(m StoryMagic) bool {
		return m.ground() != nil && (location == nil || m.Location == *location) && (m.Spell == srd521.ForbiddanceSpell || m.Choice == srd521.HallowInterference)
	})
	if err != nil {
		return "", err
	}
	out := ""
	for _, m := range grounds {
		if m.Spell == srd521.ForbiddanceSpell {
			out += " At " + m.Place + " a Forbiddance wards “" + m.What + "”: nobody gets in there by teleportation or from another plane."
			continue
		}
		out += " At " + m.Place + " a Hallow covers “" + m.What + "”: " + kindNames(m.ground().Who) + " can't get in or out by teleportation or travel between planes."
	}
	return out, nil
}

// overlaps names the ground that a new casting of spell here can't touch, with a space
// before it.
func (b *sceneBuilder) overlaps(spell srd521.StorySpell) (string, error) {
	grounds, err := liveWards(b.ctx, b.db, b.campaign.ID, b.now, false, func(m StoryMagic) bool {
		return m.ground() != nil && m.Spell == spell.ID && m.Location == *b.pc.CurrentLocationID
	})
	if err != nil {
		return "", err
	}
	out := ""
	for _, m := range grounds {
		out += fmt.Sprintf(" There is a %s here already: “%s”, %d feet around its middle.", spell.Label, m.What, m.ground().Feet)
	}
	if out != "" && spell.Renews {
		out += " A casting on the same area takes the place of the earlier one."
	}
	return out, nil
}

// checkGround refuses what a caster can't decide about a Forbiddance or a Hallow.
func checkGround(spell srd521.StorySpell, choice string, g *srd521.HolyGround) error {
	if problem := g.Problem(spell.ID, choice); problem != "" {
		return errors.New(problem)
	}
	return nil
}
