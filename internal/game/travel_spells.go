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
	"github.com/jackc/pgx/v5"
)

const (
	// RecallKey holds the sanctuary a character prepared for Word of Recall.
	RecallKey = "srd521_recall_sanctuary"

	TravelKey     = "srd521_travel_ruling"
	travelProfile = "travel-spell-v1"
	strideKey     = "srd521_tree_stride"
	doorKey       = "srd521_dimension_door"

	// travelOther is the option for a destination that isn't in the list.
	travelOther = "other"
	// travelPlaces is how many known places the form offers.
	travelPlaces = 100
	// travelNameMax is the longest name of a new place, and travelSeesMax the
	// longest account of it.
	travelNameMax = 80
	travelSeesMax = 400
)

// TripPlace is a location a trip can start from or end at.
type TripPlace struct {
	ID    uuid.UUID `json:"location_id"`
	Name  string    `json:"name"`
	Plane string    `json:"plane,omitempty"`
}

// Traveller is a creature that can go along with a caster.
type Traveller struct {
	ID   uuid.UUID
	Name string
	// Party marks another of the owner's characters.
	Party bool
	// Ready says nobody has to ask whether it is near enough and willing.
	Ready bool
	// Recorded says its Hit Points are on record.
	Recorded bool
}

// TripPlan is where a prepared travel spell goes, and who goes with the caster.
type TripPlan struct {
	Trip   srd521.Trip
	Ruling *travelRuling
	From   TripPlace
	// To is the destination, or nil for one that is new to the story or that a
	// live link holds.
	To *TripPlace
	// Who goes along, and Stay names who was to but can't.
	Who  []Traveller
	Stay []string
	// Fight says the caster leaves a fight.
	Fight bool
	// Here says that the trip ends in the place where it starts.
	Here bool
	// Attune is the forked rod this casting attunes to the plane it goes to.
	Attune uuid.UUID
	// Steps is how many feet of movement the way takes in a fight.
	Steps int
	// Caught are the creatures that a failed check with an Amulet of the Planes takes along,
	// willing or not.
	Caught []Traveller
	// Named is the creature that a Gate brings.
	Named *NamedCreature
}

// NamedCreature is a creature whose name opened a Gate beside it.
type NamedCreature struct {
	Traveller
	// Block and Version are the stat block of one that is new to the story.
	Block, Version string
	// Feet is how far from the caster it comes out.
	Feet int
}

// Familiarity is how well the caster knows the destination.
func (p *TripPlan) Familiarity() srd521.Familiarity {
	f, _ := srd521.FamiliarityByID(p.Ruling.Familiar)
	return f
}

// Fresh is the new place the storyteller named as the destination.
func (p *TripPlan) Fresh() (place TripPlace, sees string) {
	plane := p.From.Plane
	if p.Trip.Planes {
		plane = p.Ruling.Plane
	}
	return TripPlace{Name: p.Ruling.Place, Plane: plane}, p.Ruling.Sees
}

// SimilarName is the place a roll for a similar area ends at.
func (p *TripPlan) SimilarName(to string) string {
	if p.Ruling.Similar != "" {
		return p.Ruling.Similar
	}
	return "A place much like " + to
}

// toName names the destination in the preview.
func (p *TripPlan) toName() string {
	switch {
	case p.To != nil:
		return p.To.Name
	case p.Ruling != nil && p.Ruling.Place != "":
		return p.Ruling.Place
	case p.Ruling != nil:
		return p.Ruling.What
	}
	return ""
}

// travelRuling is where a travel spell goes and who goes, as the player said it
// and the storyteller ruled on it.
type travelRuling struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	// Fight is the fight it was made in, or uuid.Nil.
	Fight  uuid.UUID `json:"fight_id"`
	Spell  string    `json:"spell"`
	Choice string    `json:"choice"`
	// Who are the creatures the player takes along, and Near those of them the
	// storyteller says are near enough and willing.
	Who  []uuid.UUID `json:"who"`
	Near []uuid.UUID `json:"near"`
	// To is a known place, or uuid.Nil for the one What describes.
	To   uuid.UUID `json:"to_id"`
	What string    `json:"what"`
	// Thing is the object that is sent, or the plants that are linked.
	Thing    string `json:"thing"`
	Possible bool   `json:"possible"`
	Why      string `json:"why"`
	// Familiar is the row of the Teleportation Outcome table.
	Familiar string `json:"familiar"`
	// Place, Sees and Plane are a new place, and Similar one like it.
	Place   string `json:"place"`
	Sees    string `json:"sees"`
	Plane   string `json:"plane"`
	Similar string `json:"similar"`
	// Wide is how many feet a Gate is across, and Steps how many feet of movement it
	// takes to go through one in a fight.
	Wide  int `json:"wide,omitempty"`
	Steps int `json:"steps,omitempty"`
	// Blocked says that a spot where somebody would arrive is taken.
	Blocked bool `json:"blocked,omitempty"`
	// Creature is the one a Gate brings, when the story has it on record, and Block and
	// Version its stat block when it is new. It comes out Far feet from the caster.
	Creature uuid.UUID `json:"creature_id,omitzero"`
	Block    string    `json:"stat_block,omitempty"`
	Version  string    `json:"version,omitempty"`
	Far      int       `json:"distance_feet,omitempty"`
	// Caught are the creatures near an Amulet of the Planes whose check can fail.
	Caught []uuid.UUID `json:"caught,omitempty"`
}

// readTravelRuling reads the answer about this casting where the caster is, or
// nil. A fight that has begun or ended since makes it stale.
func (b *sceneBuilder) readTravelRuling(stats []byte, spell srd521.StorySpell, choice string, trip srd521.Trip) *travelRuling {
	var stored map[string]json.RawMessage
	var r travelRuling
	if json.Unmarshal(stats, &stored) != nil ||
		!exactFieldsWith(stored[TravelKey], []string{"profile", "location_id", "fight_id", "spell", "choice", "who", "near", "to_id", "what", "thing", "possible", "why", "familiar", "place", "sees", "plane", "similar"}, "wide", "steps", "blocked", "caught", "creature_id", "stat_block", "version", "distance_feet") || json.Unmarshal(stored[TravelKey], &r) != nil {
		return nil
	}
	if r.Profile != travelProfile || r.Location != *b.pc.CurrentLocationID || r.Fight != b.fightID() || r.Spell != spell.ID || r.Choice != choice || trip.Company > 0 && len(r.Who) > trip.Company || (trip.Thing() != "") != (r.Thing != "") {
		return nil
	}
	if trip.Portal && trip.Link && (r.Wide < srd521.GateMinFeet || r.Wide > srd521.GateMaxFeet) || trip.Portal && r.Possible && (trip.Chosen && r.Sees == "" || !trip.Chosen && b.fighting() && r.Steps < srd521.PlantStepMovement) {
		return nil
	}
	if !r.Possible || !trip.Chosen {
		return &r
	}
	if _, ok := srd521.FamiliarityByID(r.Familiar); trip.Familiar && !ok || trip.Exact && r.What == "" || r.To == uuid.Nil && (r.What == "" || !trip.Object && (r.Place == "" || r.Sees == "") || trip.Planes && r.Plane == "") {
		return nil
	}
	return &r
}

func (b *sceneBuilder) fightID() uuid.UUID {
	if b.fighting() {
		return b.enc.ID
	}
	return uuid.Nil
}

// place reads a location of the campaign, or nil.
func (b *sceneBuilder) place(id uuid.UUID) (*TripPlace, error) {
	p := &TripPlace{ID: id}
	err := b.db.QueryRow(b.ctx, `SELECT name,COALESCE(properties->>'`+srd521.PlaneKey+`','') FROM locations WHERE id=$1 AND campaign_id=$2`, id, b.campaign.ID).Scan(&p.Name, &p.Plane)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	p.Plane = srd521.PlaneName(p.Plane)
	return p, err
}

// places are the known places a trip can go to: on another plane for one between
// planes, and otherwise on the caster's. planes are all planes with a known
// place.
func (b *sceneBuilder) places(here *TripPlace, trip srd521.Trip) (options []SceneOption, planes []string, err error) {
	rows, err := b.db.Query(b.ctx, `SELECT id,name,COALESCE(properties->>'`+srd521.PlaneKey+`',''),player_visited FROM locations WHERE campaign_id=$1 AND (player_known OR player_visited) ORDER BY name,id`, b.campaign.ID)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	planes = []string{here.Plane}
	for rows.Next() {
		var p TripPlace
		var visited bool
		if err := rows.Scan(&p.ID, &p.Name, &p.Plane, &visited); err != nil {
			return nil, nil, err
		}
		p.Plane = srd521.PlaneName(p.Plane)
		if !slices.ContainsFunc(planes, func(plane string) bool { return srd521.SamePlane(plane, p.Plane) }) {
			planes = append(planes, p.Plane)
		}
		if p.ID == here.ID || !trip.Reaches(here.Plane, p.Plane) || len(options) == travelPlaces {
			continue
		}
		o := SceneOption{ID: p.ID.String(), Label: p.Name, Detail: "known, not visited"}
		if visited {
			o.Detail = "visited"
		}
		if trip.Planes {
			o.Detail += ", " + p.Plane
		}
		options = append(options, o)
	}
	return options, planes, rows.Err()
}

// travellers are the creatures here that can go along on a trip. The owner's
// other characters and their summoned creatures and mounts are ready outside a
// fight, and allies in a fight whose distance is known. The storyteller speaks
// for anyone else. Foes never go.
func (b *sceneBuilder) travellers(trip srd521.Trip) ([]Traveller, error) {
	if trip.Object || trip.Link || trip.Alone {
		return nil, nil
	}
	var out []Traveller
	stays := map[uuid.UUID]bool{b.pc.ID: true}
	add := func(t Traveller) {
		if !stays[t.ID] && !b.apart(t.ID) {
			stays[t.ID], out = true, append(out, t)
		}
	}
	peace := !b.fighting()
	if !peace {
		for _, a := range b.enc.Actors {
			feet := b.enc.DistanceTo(a.ID)
			if a.Ally && a.HP > 0 && !b.enc.Away(a.ID) && (trip.Feet == 0 || feet <= trip.Feet) {
				add(Traveller{ID: a.ID, Name: a.Name, Ready: trip.Feet == 0 || feet >= 0, Recorded: true})
			}
			stays[a.ID] = true
		}
	}
	party, err := b.partyHere(true)
	if err != nil {
		return nil, err
	}
	owners := []uuid.UUID{b.pc.ID}
	for _, c := range party {
		owners = append(owners, c.ID)
		if _, falling, _ := readDeclaredFall(c.Raw); !falling {
			add(Traveller{ID: c.ID, Name: c.Name, Party: true, Ready: peace, Recorded: true})
		}
	}
	bound, err := boundCreatures(b.ctx, b.db, b.campaign.ID, *b.pc.CurrentLocationID, owners, b.lock)
	if err != nil {
		return nil, err
	}
	for _, t := range bound {
		t.Ready = peace
		add(t)
	}
	known, err := b.knownHere(true)
	if err != nil {
		return nil, err
	}
	for _, c := range known {
		add(Traveller{ID: c.ID, Name: c.Name, Recorded: c.HP > 0})
	}
	return out, nil
}

// boundCreatures are the living summoned creatures and bound mounts of owners at
// a location.
func boundCreatures(ctx context.Context, database statedb.DBTX, campaign, location uuid.UUID, owners []uuid.UUID, lock bool) ([]Traveller, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	rows, err := database.Query(ctx, `SELECT n.id,n.name FROM npcs n WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND n.hp>0
  AND (n.properties->'`+srd521.SummonKey+`'->>'caster_id'=ANY($3::uuid[]::text[])
   OR EXISTS(SELECT 1 FROM srd521_travel_mount_bindings b WHERE b.campaign_id=n.campaign_id AND b.horse_id=n.id AND b.actor_id=ANY($3)))
 ORDER BY n.name,n.id`+locking, campaign, location, owners)
	if err != nil {
		return nil, fmt.Errorf("read summoned creatures and mounts: %w", err)
	}
	defer rows.Close()
	var out []Traveller
	for rows.Next() {
		t := Traveller{Recorded: true}
		if err := rows.Scan(&t.ID, &t.Name); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// itemTravels reports a casting of a travel spell whose questions depend on the item that
// casts it.
func itemTravels(s SceneSubject) bool {
	spell, ok := srd521.LastingSpellByID(s.Spell)
	choice := storyChoice(s.Choice)
	_, goes := spell.Trip(choice, spell.Level)
	return ok && goes && !srd521.StoryUse(choice)
}

// trip is the form of a travel spell that asks where to or who comes along, or
// nil.
func (b *sceneBuilder) trip(s SceneSubject) (*SceneForm, error) {
	spell, ok := srd521.LastingSpellByID(s.Spell)
	choice := storyChoice(s.Choice)
	trip, goes := spell.Trip(choice, max(spell.Level, s.SlotLevel))
	if s.Item != uuid.Nil && itemTravels(s) {
		item, err := readOwnItem(b.ctx, b.db, b.campaign.ID, b.pc.ID, s.Item, b.lock)
		if err != nil {
			return nil, err
		}
		if item != nil {
			trip = trip.From(item.Record.ItemFacts, item.Record.Sides)
		}
	}
	if !ok || !goes || choice == srd521.RecallReturn && readSanctuary(b.pc.Stats) == nil || trip.Others && b.fighting() || srd521.StoryUse(choice) && !b.leads(spell.ID) {
		return nil, nil
	}
	company, err := b.travellers(trip)
	// In a fight the way to a portal costs movement.
	paced := trip.Portal && !trip.Chosen && !trip.Others && b.fighting()
	if err != nil || !trip.Chosen && len(company) == 0 && !paced {
		return nil, err
	}
	here, err := b.place(*b.pc.CurrentLocationID)
	if err != nil || here == nil || trip.Plane != "" && srd521.IsAstral(here.Plane) {
		return nil, err
	}
	var stay []string
	if trip.Plane != "" {
		if company, stay, err = b.projectable(company); err != nil {
			return nil, err
		}
	}
	read := func(stats []byte) *travelRuling { return b.readTravelRuling(stats, spell, choice, trip) }
	now, settled := travelRuling{Possible: true}, false
	if r := read(b.pc.Stats); r != nil {
		now, settled = *r, true
	}
	// A Dimension Door inside a fight also needs the distances from where it ends.
	measured := func(stats []byte) bool {
		r := read(stats)
		if r == nil || !trip.Exact || !b.fighting() || !r.Possible || r.To != here.ID {
			return r != nil
		}
		end, _ := readLanding(stats, b.pc.CurrentLocationID, doorKey, srd521.DimensionDoorRange)
		return end.FeetFrom(b.enc) != nil
	}
	form := &SceneForm{Title: "Where " + spell.Label + " goes", Help: storyEffect(spell, choice, spell.Level, "your character")}
	text := func(id, label, value string, most int) SceneField {
		f := SceneField{ID: id, Label: label, Kind: SceneText, Max: most}
		if settled && value != "" {
			f.Value = []string{value}
		}
		return f
	}
	ids := func(values []uuid.UUID) (out []string) {
		for _, id := range values {
			out = append(out, id.String())
		}
		return out
	}
	barred, err := b.barsTravel(trip.Planes)
	if err != nil {
		return nil, err
	}
	form.Help += barred
	other := &SceneWhen{Field: "to", Option: travelOther}
	names := map[uuid.UUID]string{}
	var mine, tellers []SceneField
	// fate is where the storyteller has a portal lead that nobody can aim.
	var fate *SceneField
	if label := trip.Thing(); label != "" {
		mine = append(mine, text("thing", label, now.Thing, storyTextMax))
	}
	if trip.Portal && trip.Link && !trip.Fated {
		mine = append(mine, feetField("wide", fmt.Sprintf("How wide the portal is, %d to %d feet", srd521.GateMinFeet, srd521.GateMaxFeet), srd521.GateMinFeet, srd521.GateMaxFeet, cmp.Or(now.Wide, 10)))
	}
	if trip.Named {
		_, planes, err := b.places(here, trip)
		if err != nil {
			return nil, err
		}
		mine = append(mine, text("what", "The creature's own name. A pseudonym, a title or a nickname doesn't work", now.What, travelNameMax))
		form.Title = "Whom " + spell.Label + " brings"
		form.Help += " Your character is at " + here.Name + ", " + srd521.InPlane(here.Plane) + ". Planes in this story so far: " + joinNames(planes) + "."
	} else if trip.Plane != "" {
		form.Title = "Who goes to the " + trip.Plane
		form.Help = strings.Join(append([]string{form.Help + " Your character is at " + here.Name + ", " + srd521.InPlane(here.Plane) + "."}, stay...), " ")
	} else if trip.Chosen {
		places, planes, err := b.places(here, trip)
		if err != nil {
			return nil, err
		}
		for _, o := range places {
			names[uuid.MustParse(o.ID)] = o.Label
		}
		if trip.Exact {
			places = append([]SceneOption{{ID: here.ID.String(), Label: "Another spot in this place"}}, places...)
		}
		to := SceneField{ID: "to", Label: "Where to", Kind: SceneOne, Options: append(places, SceneOption{ID: travelOther, Label: "Another place"})}
		if settled && now.To != uuid.Nil {
			to.Value = []string{now.To.String()}
		} else if settled || len(places) == 0 {
			to.Value = []string{travelOther}
		}
		if trip.Fated {
			// The player reads this form, so it doesn't say where the portal leads.
			to.Label, to.Value, to.When = "The place on another plane or world that the portal leads to, as you choose. The player isn't told before it opens", nil, &SceneWhen{Field: "possible", Option: yes}
			fate, form.Title = &to, "Where the portal leads"
		}
		what := text("what", "The place, in your own words", now.What, storyTextMax)
		if what.When = other; trip.Exact {
			what.Label, what.When = "The exact spot, in your own words: one you see, one you can picture, or a distance and a direction", nil
		}
		if !trip.Fated {
			mine = append(mine, to, what)
		}
		form.Help += " Your character is at " + here.Name + ", " + srd521.InPlane(here.Plane) + "."
		if trip.Planes {
			rods, err := b.rods()
			if err != nil {
				return nil, err
			}
			form.Help += " Planes in this story so far: " + joinNames(planes) + "."
			if trip.Rod {
				form.Help += " " + rodText(rods)
			}
			if len(trip.Keyed) > 0 {
				form.Help += " The sides of the Cubic Gate are keyed to " + srd521.SidesText(trip.Keyed) + ", and it goes nowhere else."
			}
		}
	} else if form.Title = "Who comes along with " + spell.Label; trip.Others {
		form.Title = "Who goes through"
	}
	if len(company) > 0 {
		who := SceneField{ID: "who", Label: "Who goes with you", Kind: SceneMany, Value: ids(now.Who)}
		if trip.Others {
			who.Label = "Who goes through while you stay"
		}
		if trip.Company > 0 {
			who.Label += fmt.Sprintf(", at most %d", trip.Company)
		}
		near := SceneField{ID: "near", Within: "who", Label: "Who of them is willing and close enough to come along", Kind: SceneMany, Value: ids(now.Near)}
		if trip.Plane != "" || trip.Exact {
			near.Label = fmt.Sprintf("Who of them is willing and within %d feet", trip.Feet)
		} else if trip.Feet > 0 {
			near.Label = fmt.Sprintf("Who of them is willing, in sight and within %d feet", trip.Feet)
		} else if trip.Others {
			near.Label = "Who of them goes through now"
		}
		for _, t := range company {
			names[t.ID] = t.Name
			o := SceneOption{ID: t.ID.String(), Label: t.Name}
			who.Options = append(who.Options, o)
			if !t.Ready {
				near.Options = append(near.Options, o)
			}
		}
		mine = append(mine, who)
		if len(near.Options) > 0 {
			tellers = append(tellers, near)
		}
	}
	if asks := trip.Asks(); asks != "" {
		possible := SceneField{ID: "possible", Label: asks, Kind: SceneOne, Options: yesNo()}
		if settled {
			possible.Value = []string{yesOr(now.Possible)}
		}
		why := text("why", "What stands in the way", now.Why, storyTextMax)
		why.When = &SceneWhen{Field: "possible", Option: no}
		tellers = append(tellers, possible, why)
	}
	if trip.Strays > 0 && !b.fighting() {
		// In a fight the distances are known.
		near, err := b.travellers(srd521.Trip{})
		if err != nil {
			return nil, err
		}
		if len(near) > 0 {
			caught := SceneField{ID: "caught", Label: fmt.Sprintf("Who is within %d feet of the character. If the check with the amulet fails, they are taken along, willing or not", trip.Strays), Kind: SceneMany}
			for _, t := range near {
				caught.Options = append(caught.Options, SceneOption{ID: t.ID.String(), Label: t.Name})
			}
			if settled {
				caught.Value = ids(now.Caught)
			}
			tellers = append(tellers, caught)
		}
	}
	if trip.Exact {
		// The player reads this form, so it doesn't say what the storyteller answered.
		tellers = append(tellers, SceneField{ID: "blocked", When: &SceneWhen{Field: "possible", Option: yes}, Kind: SceneOne, Options: yesNo(),
			Label: "Is a creature in that spot, or do objects fill it completely? For somebody who comes along, look at the space beside it too. The player isn't told"})
		if b.fighting() {
			for _, f := range b.landing(doorKey, srd521.DimensionDoorRange, "", "").Fields {
				f.When, f.Optional = &SceneWhen{Field: "to", Option: here.ID.String()}, true
				if slices.ContainsFunc(company, func(t Traveller) bool { return f.ID == landingFrom+t.ID.String() }) {
					f.Label += ". Leave it out if they come along, or if the trip can't be made"
				} else if f.Kind == SceneNumber {
					f.Label += ". Leave it out only if the trip can't be made"
				}
				tellers = append(tellers, f)
			}
			form.Help += " Distances are in steps of 5 feet."
		}
	}
	if trip.Familiar {
		f := SceneField{ID: "familiar", When: &SceneWhen{Field: "possible", Option: yes}, Label: "How well the character knows it", Kind: SceneOne}
		for _, row := range srd521.Familiarities() {
			f.Options = append(f.Options, SceneOption{ID: row.ID, Label: row.Label, Detail: row.Means})
		}
		// The player reads this form, so it never says that a place is false.
		if settled && now.Familiar != "" && now.Familiar != srd521.FamiliarFalse {
			f.Value = []string{now.Familiar}
		}
		tellers = append(tellers, f)
	}
	if trip.Plane != "" {
		where, err := b.arrival(here, trip, now, settled, names)
		if err != nil {
			return nil, err
		}
		tellers = append(tellers, where...)
	} else if trip.Chosen && !trip.Object {
		place := text("place", "The new place's name in the story. Leave it out only if the trip can't be made", now.Place, travelNameMax)
		sees := text("sees", "What the character finds there on arrival. Leave it out only if the trip can't be made", now.Sees, travelSeesMax)
		plane := text("plane", "The plane that place is on. Leave it out only if the trip can't be made", now.Plane, travelNameMax)
		place.When, place.Optional = other, true
		sees.When, sees.Optional = other, true
		plane.When, plane.Optional = other, true
		opens := &SceneWhen{Field: "possible", Option: yes}
		if trip.Portal {
			sees.Label, sees.When, sees.Optional = "What is seen through the portal: the place it leads to, around where it opens", opens, false
		}
		if fate != nil {
			for _, f := range []*SceneField{&place, &sees, &plane} {
				f.Value = nil
			}
			tellers = append(tellers, *fate)
		}
		if trip.Named {
			// The player reads this form, so it doesn't say what the storyteller answered.
			place = SceneField{ID: "place", Label: "Where the creature is: the place's name in the story. Leave it out if the story has the creature at a place already", Kind: SceneText, Max: travelNameMax, When: opens, Optional: true}
			plane = SceneField{ID: "plane", Label: "The plane that place is on. Leave it out if the story has the creature at a place already", Kind: SceneText, Max: travelNameMax, When: opens, Optional: true}
			sees.Value = nil
			block := SceneField{ID: "block", Label: "The creature's stat block. Leave it out if the story has the creature already", Kind: SceneText, Max: 60, StatBlock: true, When: opens, Optional: true}
			far := feetField("far", "How far from the character it comes out, in feet", touchFeet, srd521.GateFeet, cmp.Or(now.Far, 30))
			far.When = opens
			blocks, err := srd521.StatBlocks()
			if err != nil {
				return nil, err
			}
			for _, o := range blocks {
				form.StatBlocks = append(form.StatBlocks, o.Monster.Name)
			}
			tellers = append(tellers, block, far)
		}
		if tellers = append(tellers, place, sees); trip.Planes {
			tellers = append(tellers, plane)
		}
	}
	if paced {
		tellers = append(tellers, feetField("steps", "How many feet of movement it takes the character to go through the front of the portal, in steps of 5", srd521.PlantStepMovement, travelStepsMax, cmp.Or(now.Steps, 30)))
	}
	if trip.Familiar && !trip.Object {
		similar := text("similar", "The name of the closest place much like it, where a poor roll can take the character. It can be a place of the story or a new one", now.Similar, travelNameMax)
		similar.When, similar.Optional = &SceneWhen{Field: "possible", Option: yes}, true
		tellers = append(tellers, similar)
	}
	for i := range mine {
		mine[i].Player = true
	}
	form.Fields = slices.Concat(mine, tellers)
	form.own = func(v SceneAnswers) error {
		if trip.Company == 1 && len(v["who"]) > 1 {
			return errors.New("Only one other can come along.")
		}
		if trip.Company > 0 && len(v["who"]) > trip.Company {
			return fmt.Errorf("At most %d others can come along.", trip.Company)
		}
		if trip.Others && len(v["who"]) == 0 {
			return errors.New("Say who goes through.")
		}
		return nil
	}
	b.settle(form, TravelKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		if err := form.own(v); err != nil {
			return nil, err
		}
		r := travelRuling{Profile: travelProfile, Location: here.ID, Fight: b.fightID(), Spell: spell.ID, Choice: choice, Who: v.ids("who"),
			What: v.one("what"), Thing: v.one("thing"), Possible: trip.Asks() == "" || v.one("possible") == yes, Why: v.one("why"), Familiar: v.one("familiar"), Wide: v.number("wide"), Steps: v.number("steps")}
		r.Near = slices.DeleteFunc(v.ids("near"), func(id uuid.UUID) bool { return !slices.Contains(r.Who, id) })
		if to := v.one("to"); to != travelOther && to != "" {
			r.To = uuid.MustParse(to)
		}
		if !r.Possible {
			return r, nil
		}
		r.Place, r.Sees, r.Similar, r.Blocked = v.one("place"), v.one("sees"), v.one("similar"), v.one("blocked") == yes
		if plane := v.one("plane"); plane != "" {
			r.Plane = srd521.PlaneName(plane)
		}
		if reason := trip.Unkeyed(r.Plane); reason != "" {
			return nil, errors.New(reason)
		}
		if trip.Fated {
			r.What, r.Wide = "wherever it leads", srd521.WellFeet
		}
		r.Caught = v.ids("caught")
		if trip.Plane != "" {
			r.What, r.Plane = "the "+trip.Plane, trip.Plane
		}
		if r.Steps%5 != 0 {
			return nil, errors.New("Give the movement in steps of 5 feet.")
		}
		if trip.Named {
			r.Far = v.number("far")
			if err := b.nameCreature(&r, here, v.one("block")); err != nil {
				return nil, err
			}
		}
		switch {
		case r.To != uuid.Nil || !trip.Chosen || trip.Object:
		case r.Place == "" || r.Sees == "":
			return nil, errors.New("Name the new place, and say what the character finds there.")
		case trip.Planes && r.Plane == "":
			return nil, errors.New("Name the plane the new place is on.")
		case trip.Planes && srd521.SamePlane(r.Plane, here.Plane):
			return nil, errors.New("The character is " + srd521.InPlane(here.Plane) + " already.")
		}
		for _, name := range []string{r.Place, r.Similar} {
			if name != "" && domain.SameCanonicalLocationName(name, here.Name) {
				return nil, errors.New("The character is at " + here.Name + " already. Name another place.")
			}
		}
		return r, nil
	})
	fact := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := fact(v)
		if err != nil {
			return nil, err
		}
		r := ruling.Facts[TravelKey].(travelRuling)
		if trip.Exact && b.fighting() && r.Possible && r.To == here.ID {
			var beside []uuid.UUID
			for _, t := range company {
				if r.takes(t) {
					beside = append(beside, t.ID)
				}
			}
			if ruling.Facts[doorKey], err = b.landingFacts(v, beside); err != nil {
				return nil, err
			}
		}
		to := "“" + r.What + "”"
		if name := names[r.To]; name != "" && trip.Exact {
			to += ", at " + name
		} else if name != "" {
			to = name
		}
		with := []string{}
		for _, id := range r.Who {
			with = append(with, names[id])
		}
		switch {
		case trip.Fated && !r.Possible:
			ruling.Text = "The GM ruled that the cloth can't be laid there. " + sentence(r.Why)
		case trip.Fated:
			ruling.Text = "The GM has decided where the portal leads."
		case trip.Named && !r.Possible:
			ruling.Text = "The GM ruled that " + spell.Label + " doesn't open beside " + to + ". " + sentence(r.Why)
		case trip.Named:
			ruling.Text = "The GM ruled that " + spell.Label + " can open beside " + to + "."
		case trip.Plane != "" && !r.Possible:
			ruling.Text = "The GM ruled that " + spell.Label + " can't take anybody to the " + trip.Plane + " from here. " + sentence(r.Why)
		case trip.Plane != "":
			ruling.Text = "The GM ruled that " + spell.Label + " can take you to the " + trip.Plane + "."
		case !r.Possible:
			ruling.Text = "The GM ruled that " + spell.Label + " can't go to " + to + ". " + sentence(r.Why)
		case trip.Chosen:
			ruling.Text = "The GM ruled that " + spell.Label + " can go to " + to + "."
		case len(tellers) == 0:
			// The player decides it alone.
			ruling.Text = "You go alone with " + spell.Label + "."
			if trip.Others {
				ruling.Text = joinNames(with) + " will go through while you stay."
			} else if len(with) > 0 {
				ruling.Text = joinNames(with) + " will come along with " + spell.Label + "."
			}
			return ruling, nil
		case trip.Others:
			ruling.Text = "The GM ruled on who goes through. You want " + joinNames(with) + " to go."
			return ruling, nil
		default:
			ruling.Text = "The GM ruled on who comes along with " + spell.Label + "."
		}
		if len(with) > 0 {
			ruling.Text += " You want to take " + joinNames(with) + " along."
		}
		return ruling, nil
	}
	form.Needed = !measured(b.pc.Stats) || !now.Possible
	return form, nil
}

// takes reports that a creature the player named goes along.
func (r *travelRuling) takes(t Traveller) bool {
	return slices.Contains(r.Who, t.ID) && (t.Ready || slices.Contains(r.Near, t.ID))
}

// arrival asks the storyteller where on its plane a trip that always goes to the same one
// ends. names gets the places it can choose.
func (b *sceneBuilder) arrival(here *TripPlace, trip srd521.Trip, now travelRuling, settled bool, names map[uuid.UUID]string) ([]SceneField, error) {
	places, _, err := b.places(here, trip)
	if err != nil {
		return nil, err
	}
	opens := &SceneWhen{Field: "possible", Option: yes}
	var out []SceneField
	if len(places) > 0 {
		to := SceneField{ID: "to", Label: "Where on the " + trip.Plane + " the astral bodies appear", Kind: SceneOne, When: opens, Options: append(places, SceneOption{ID: travelOther, Label: "Another place"})}
		for _, o := range places {
			names[uuid.MustParse(o.ID)] = o.Label
		}
		if settled && now.To != uuid.Nil {
			to.Value = []string{now.To.String()}
		}
		out, opens = append(out, to), &SceneWhen{Field: "to", Option: travelOther}
	}
	place := SceneField{ID: "place", Label: "The name in the story of the place on the " + trip.Plane + " where the astral bodies appear", Kind: SceneText, Max: travelNameMax, When: opens}
	sees := SceneField{ID: "sees", Label: "What the character finds there on arrival", Kind: SceneText, Max: travelSeesMax, When: opens}
	if settled && now.Place != "" {
		place.Value, sees.Value = []string{now.Place}, []string{now.Sees}
	}
	return append(out, place, sees), nil
}

// barsTravel says which places keep out who comes by teleportation, or between planes.
// Each has a space before it.
func (b *sceneBuilder) barsTravel(planes bool) (string, error) {
	way := srd521.SanctumTeleport
	if planes {
		way = srd521.SanctumPlanar
	}
	sanctums, err := liveSanctums(b.ctx, b.db, b.campaign.ID, b.now, false, way)
	if err != nil {
		return "", err
	}
	out := ""
	for _, m := range sanctums {
		out += " At " + m.Place + " a Private Sanctum secures “" + m.What + "”." + m.secured()
	}
	closed, err := b.closedGround(nil)
	return out + closed, err
}

// travelStepsMax is the most movement the storyteller can ask for the way through a
// portal: more than anybody has in one turn is still an answer.
const travelStepsMax = 300

// leads reports a live way of a spell that whoever is here can go through.
func (b *sceneBuilder) leads(spell string) bool {
	return slices.ContainsFunc(StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now), func(m StoryMagic) bool { return m.Spell == spell && m.exit != nil })
}

// nameCreature finds the creature that a Gate is opened beside. One that the story has
// comes from where it is. A new one needs a stat block and a place on another plane.
func (b *sceneBuilder) nameCreature(r *travelRuling, here *TripPlace, block string) error {
	rows, err := b.db.Query(b.ctx, `SELECT id,name,alive AND COALESCE(hp,1)>0,location_id FROM npcs WHERE campaign_id=$1 AND lower(btrim(name))=lower(btrim($2))
 UNION ALL SELECT id,name,true,current_location_id FROM player_characters WHERE campaign_id=$1 AND lower(btrim(name))=lower(btrim($2)) AND status='active' ORDER BY 1`, b.campaign.ID, r.What)
	if err != nil {
		return fmt.Errorf("read who has the name: %w", err)
	}
	defer rows.Close()
	type one struct {
		id    uuid.UUID
		name  string
		alive bool
		at    *uuid.UUID
	}
	var known []one
	for rows.Next() {
		var k one
		if err := rows.Scan(&k.id, &k.name, &k.alive, &k.at); err != nil {
			return err
		}
		known = append(known, k)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	rows.Close()
	no := ""
	for _, k := range known {
		if !k.alive {
			no = cmp.Or(no, k.name+" is dead in this story.")
			continue
		}
		if k.at != nil {
			at, err := b.place(*k.at)
			if err != nil {
				return err
			}
			if at != nil && srd521.SamePlane(at.Plane, here.Plane) {
				no = k.name + " is " + srd521.InPlane(here.Plane) + " too, and the spell brings only a creature from another plane."
				continue
			}
			if at != nil {
				r.To, r.Place, r.Plane = at.ID, "", ""
			}
		}
		r.Creature, r.Block, r.Version = k.id, "", ""
		return nil
	}
	if no != "" {
		return errors.New(no + " Answer no, and say why.")
	}
	if block == "" {
		return errors.New("Say which stat block the creature has.")
	}
	slug, ruled, err := statBlockNamed(block)
	if err != nil {
		return err
	}
	r.Block, r.Version = slug, ruled.version
	return nil
}

// brings is the creature that a ruling on a Gate names, or nil when it isn't there to be
// brought any more.
func (b *sceneBuilder) brings(r *travelRuling) (*NamedCreature, error) {
	if r.Creature == uuid.Nil {
		if blockRuled(r.Block, r.Version) == nil {
			return nil, nil
		}
		return &NamedCreature{Traveller: Traveller{Name: r.What}, Block: r.Block, Version: r.Version, Feet: r.Far}, nil
	}
	n := &NamedCreature{Traveller: Traveller{ID: r.Creature, Recorded: true}, Feet: r.Far}
	err := b.db.QueryRow(b.ctx, `SELECT name,false FROM npcs WHERE campaign_id=$1 AND id=$2 AND alive AND COALESCE(hp,1)>0 AND location_id IS NOT DISTINCT FROM $3
 UNION ALL SELECT name,true FROM player_characters WHERE campaign_id=$1 AND id=$2 AND status='active' AND current_location_id IS NOT DISTINCT FROM $3`, b.campaign.ID, r.Creature, uuid.NullUUID{UUID: r.To, Valid: r.To != uuid.Nil}).Scan(&n.Name, &n.Party)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return n, err
}

// stride is the form of a Tree Stride's use: the trees and, in a fight, how far
// everyone is from the one the caster comes out of.
func (b *sceneBuilder) stride(s SceneSubject) (*SceneForm, error) {
	form, err := b.story(s)
	if form == nil || err != nil || !b.fighting() {
		return form, err
	}
	end := b.landing(strideKey, strideFeet, "", "")
	for _, f := range end.Fields {
		f.When = &SceneWhen{Field: "possible", Option: yes}
		form.Fields = append(form.Fields, f)
	}
	form.Help += " Distances are in steps of 5 feet."
	form.Needed = form.Needed || end.Needed
	trees := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := trees(v)
		if err != nil || v.one("possible") != yes {
			return ruling, err
		}
		space, err := end.answer(v)
		if err != nil {
			return nil, err
		}
		ruling.Facts[strideKey] = space.Facts[strideKey]
		return ruling, nil
	}
	return form, nil
}

// strideFeet is the farthest space a Tree Stride ends at: within 5 feet of a
// tree that is 500 feet from one within 5 feet of the caster.
const strideFeet = srd521.TreeStrideFeet + 10

// prepareTrip prepares a travel spell's journey. It returns why the caster can't
// make it, or "".
func prepareTrip(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, trip srd521.Trip, lock bool) (string, error) {
	spell := plan.Story.Spell
	b, err := newSceneBuilder(ctx, database, campaign, pc, lock)
	if err != nil || b == nil || pc.CurrentLocationID == nil {
		return spell.Label + " needs a current location.", err
	}
	here, err := b.place(*pc.CurrentLocationID)
	if err != nil || here == nil {
		return spell.Label + " needs a current location.", err
	}
	if _, falling, _ := readDeclaredFall(pc.Stats); falling {
		return "Resolve the declared fall before travelling.", nil
	}
	if trip.Others && b.fighting() {
		return "That waits until the fight is over.", nil
	}
	if !trip.Stay && !trip.Link && !trip.Others {
		wall, err := Enclosed(ctx, database, campaign.ID, pc.ID, b.now)
		if err != nil {
			return "", err
		}
		if wall != nil && wall.WallFacts().Rolls {
			return "The " + wall.Contract().Label + " lets nothing through, and no travel by magic either.", nil
		}
	}
	p := &TripPlan{Trip: trip, From: *here, Fight: b.fighting() && !trip.Object && !trip.Link}
	plan.Story.Trip = p
	if plan.Choice == srd521.RecallReturn {
		switch p.To = readSanctuary(pc.Stats); {
		case p.To == nil:
			return "Prepare a sanctuary first: cast Word of Recall in the place itself.", nil
		case p.To.ID == here.ID:
			return "You are in your sanctuary already.", nil
		}
		if p.To, err = b.place(p.To.ID); err != nil || p.To == nil {
			return "Your sanctuary is gone. Prepare another one.", err
		}
	}
	if plan.Item != nil {
		trip = trip.From(plan.Item.Record.ItemFacts, plan.Item.Record.Sides)
		p.Trip = trip
	}
	var rods []forkedRod
	if trip.Rod {
		if rods, err = b.rods(); err != nil {
			return "", err
		}
		if len(rods) == 0 {
			return fmt.Sprintf("Plane Shift needs a forked metal rod you own recorded at %d GP or more.", srd521.ForkedRodMinGP), nil
		}
	}
	company, err := b.travellers(trip)
	if err != nil {
		return "", err
	}
	var stay []string
	if trip.Plane != "" {
		if company, stay, err = b.projectable(company); err != nil {
			return "", err
		}
	}
	paced := trip.Portal && !trip.Chosen && !trip.Others && b.fighting()
	switch {
	case trip.Chosen || len(company) > 0 || paced:
	case trip.Others:
		return "Nobody else is here to go through.", nil
	default:
		return "", nil
	}
	r := b.readTravelRuling(pc.Stats, spell, storyChoice(plan.Choice), trip)
	p.Ruling = r
	switch {
	case r == nil && trip.Plane != "":
		return "Say who goes along with you, and ask the storyteller whether " + spell.Label + " works here.", nil
	case r == nil && trip.Fated:
		return "Say where you lay the cloth, and have the storyteller decide where the portal leads.", nil
	case r == nil && trip.Chosen:
		return "Say where " + spell.Label + " goes, and ask the storyteller whether it can.", nil
	case r == nil && trip.Others:
		return "Say who goes through first.", nil
	case r == nil && paced && len(company) == 0:
		return "Ask the storyteller how much movement it takes to go through the portal.", nil
	case r == nil:
		return "Say who comes along with " + spell.Label + " first.", nil
	case !r.Possible:
		return "The storyteller says that can't be done: " + sentence(r.Why), nil
	}
	p.Steps = r.Steps
	if trip.Exact && r.To == here.ID {
		p.Here, p.Fight = true, false
	}
	for _, t := range company {
		switch {
		case r.takes(t):
			p.Who = append(p.Who, t)
		case slices.Contains(r.Who, t.ID):
			p.Stay = append(p.Stay, t.Name)
		}
	}
	if trip.Plane != "" && slices.ContainsFunc(r.Who, func(id uuid.UUID) bool {
		return !slices.ContainsFunc(company, func(t Traveller) bool { return t.ID == id })
	}) {
		return strings.Join(append(stay, "Say again who goes along with you."), " "), nil
	}
	if trip.Others && len(p.Who) == 0 {
		return "Nobody you named goes through now. Say again who does.", nil
	}
	if r.To != uuid.Nil {
		if p.To, err = b.place(r.To); err != nil {
			return "", err
		}
		if p.To == nil || !trip.Reaches(here.Plane, p.To.Plane) {
			return "Say again where " + spell.Label + " goes: that place is out of its reach now.", nil
		}
	}
	plane := r.Plane
	if p.To != nil {
		plane = p.To.Plane
	}
	if reason := trip.Unkeyed(plane); reason != "" {
		return reason, nil
	}
	if trip.Strays > 0 {
		if err := b.catch(p, r.Caught); err != nil {
			return "", err
		}
	}
	if p.Here && b.fighting() {
		if plan.Story.Landing, _ = readLanding(pc.Stats, pc.CurrentLocationID, doorKey, srd521.DimensionDoorRange); plan.Story.Landing.FeetFrom(b.enc) == nil {
			return "The storyteller has to say how far that spot is from each creature in the fight.", nil
		}
	}
	if trip.Named {
		if p.Named, err = b.brings(r); err != nil {
			return "", err
		}
		if p.Named == nil {
			return "Say the name again: things have changed since the storyteller answered.", nil
		}
	}
	if trip.Rod {
		return p.attuned(rods), nil
	}
	return "", nil
}

// catch finds who is near enough to an Amulet of the Planes to go along when its check
// fails: in a fight everybody within its reach, friend or foe, and otherwise whom the
// storyteller named.
func (b *sceneBuilder) catch(p *TripPlan, named []uuid.UUID) error {
	near, err := b.travellers(srd521.Trip{})
	if err != nil {
		return err
	}
	if !b.fighting() {
		for _, t := range near {
			if slices.Contains(named, t.ID) {
				p.Caught = append(p.Caught, t)
			}
		}
		return nil
	}
	for _, a := range b.enc.Actors {
		if feet := b.enc.DistanceTo(a.ID); !a.Player && feet >= 0 && feet <= p.Trip.Strays && !b.enc.Away(a.ID) {
			p.Caught = append(p.Caught, Traveller{ID: a.ID, Name: a.Name, Recorded: true})
		}
	}
	return nil
}

// attuned finds the rod for the plane the trip goes to: one attuned to it, or
// one nobody has said a plane of, which the storyteller's yes attunes.
func (p *TripPlan) attuned(rods []forkedRod) string {
	plane := p.Ruling.Plane
	if p.To != nil {
		plane = p.To.Plane
	}
	if slices.ContainsFunc(rods, func(r forkedRod) bool { return r.Plane != "" && srd521.SamePlane(r.Plane, plane) }) {
		return ""
	}
	if i := slices.IndexFunc(rods, func(r forkedRod) bool { return r.Plane == "" }); i >= 0 {
		p.Attune = rods[i].ID
		return ""
	}
	return "You need a forked metal rod attuned to the " + plane + ". " + rodText(rods)
}

// forkedRod is a component of Plane Shift, with the plane it is attuned to or "".
type forkedRod struct {
	ID    uuid.UUID
	Plane string
}

// rods are the caster's forked metal rods worth enough for Plane Shift.
func (b *sceneBuilder) rods() ([]forkedRod, error) {
	locking := ""
	if b.lock {
		locking = " FOR UPDATE"
	}
	rows, err := b.db.Query(b.ctx, `SELECT id,COALESCE(properties->>'`+srd521.PlaneKey+`','') FROM items WHERE campaign_id=$1 AND player_character_id=$2 AND quantity>0 AND properties->>'srd521_id'=$3 AND jsonb_typeof(properties->'value_gp')='number' AND (properties->>'value_gp')::numeric>=$4 ORDER BY id`+locking, b.campaign.ID, b.pc.ID, srd521.ForkedRodID, srd521.ForkedRodMinGP)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []forkedRod
	for rows.Next() {
		var r forkedRod
		if err := rows.Scan(&r.ID, &r.Plane); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// rodText says what the caster's rods are attuned to.
func rodText(rods []forkedRod) string {
	planes, unset := []string{}, false
	for _, r := range rods {
		if r.Plane == "" {
			unset = true
		} else if !slices.Contains(planes, "the "+r.Plane) {
			planes = append(planes, "the "+r.Plane)
		}
	}
	switch {
	case len(rods) == 0:
		return "The character has no forked metal rod."
	case len(planes) == 0:
		return "The story hasn't said yet which plane the character's forked metal rod is attuned to."
	case unset:
		return "The character has forked metal rods attuned to " + joinNames(planes) + ", and one of which the story hasn't said the plane yet."
	}
	return "The character's forked metal rods are attuned to " + joinNames(planes) + "."
}

// readSanctuary is the sanctuary the character prepared for Word of Recall, or
// nil.
func readSanctuary(stats []byte) *TripPlace {
	var stored struct {
		Place *TripPlace `json:"srd521_recall_sanctuary"`
	}
	if json.Unmarshal(stats, &stored) != nil || stored.Place == nil || stored.Place.ID == uuid.Nil {
		return nil
	}
	return stored.Place
}

// rules says in the preview where the trip goes and who makes it.
func (p *TripPlan) rules() string {
	out := ""
	if p.Ruling != nil && p.Ruling.Thing != "" {
		out += " You said: “" + p.Ruling.Thing + "”."
	}
	if p.Ruling != nil && p.Ruling.Wide > 0 {
		out += fmt.Sprintf(" It is %d feet across.", p.Ruling.Wide)
	}
	if p.Trip.Fated {
		return out + " The storyteller has decided where it leads. You find out when it opens."
	}
	if p.Named != nil {
		out += " It opens beside “" + p.Ruling.What + "”."
	} else if p.Trip.Exact && p.Ruling != nil && p.Ruling.What != "" {
		if out += " It goes to “" + p.Ruling.What + "”"; !p.Here {
			out += ", at " + p.toName()
		}
		out += "."
	} else if to := p.toName(); to != "" {
		out += " It goes to " + to + "."
	}
	if p.Trip.Familiar && p.Ruling != nil {
		out += " " + p.Familiarity().Odds()
	}
	if len(p.Who) > 0 {
		names := []string{}
		for _, t := range p.Who {
			names = append(names, t.Name)
		}
		if out += " With you: "; p.Trip.Others {
			out = strings.TrimSuffix(out, "With you: ") + "Going through: "
		}
		out += joinNames(names) + "."
	}
	if len(p.Stay) > 0 && p.Trip.Others {
		out += " Staying here: " + joinNames(p.Stay) + "."
	} else if len(p.Stay) > 0 {
		out += " Not close enough or not willing, so staying behind: " + joinNames(p.Stay) + "."
	}
	return out
}

// MakePlace finds a place of the campaign by its name on a plane, or adds it.
// The character knows of it from now on.
func MakePlace(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, place TripPlace, sees string) (TripPlace, error) {
	place, _, err := findPlace(ctx, database, campaign, place)
	if err != nil {
		return place, err
	}
	return place, KeepPlace(ctx, database, campaign, ScenePlace{TripPlace: place, Sees: sees})
}

// UnknownPlace adds a random place on a plane, which nobody in the story knows yet.
func UnknownPlace(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, plane string) (TripPlace, error) {
	where := srd521.InPlane(plane)
	place := TripPlace{Name: "Somewhere " + where, Plane: srd521.PlaneName(plane)}
	for n := 2; ; n++ {
		_, known, err := findPlace(ctx, database, campaign, place)
		if err != nil {
			return TripPlace{}, err
		}
		if !known {
			return MakePlace(ctx, database, campaign, place, "A random place "+where+". The story hasn't said yet what it is like.")
		}
		place.Name = fmt.Sprintf("Somewhere %s (%d)", where, n)
	}
}

// findPlace is the place of the campaign with that name on that plane. One that isn't
// there gets the ID it will have.
func findPlace(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, place TripPlace) (found TripPlace, known bool, err error) {
	if place.ID != uuid.Nil {
		return place, true, nil
	}
	rows, err := database.Query(ctx, `SELECT id,name,COALESCE(properties->>'`+srd521.PlaneKey+`','') FROM locations WHERE campaign_id=$1 ORDER BY created_at,id`, campaign)
	if err != nil {
		return place, false, fmt.Errorf("read places: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p TripPlace
		if err := rows.Scan(&p.ID, &p.Name, &p.Plane); err != nil {
			return place, false, err
		}
		if !known && domain.SameCanonicalLocationName(p.Name, place.Name) && srd521.SamePlane(p.Plane, place.Plane) {
			place.ID, place.Name, known = p.ID, p.Name, true
		}
	}
	if !known {
		place.ID = uuid.New()
	}
	return place, known, rows.Err()
}

// KeepPlace adds a place under its ID. One that the campaign has already stays as it is.
// The character knows of it from now on.
func KeepPlace(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, place ScenePlace) error {
	properties := map[string]string{}
	if !srd521.SamePlane(place.Plane, srd521.MaterialPlane) {
		properties[srd521.PlaneKey] = place.Plane
	}
	raw, err := json.Marshal(properties)
	if err != nil {
		return err
	}
	if _, err := database.Exec(ctx, `INSERT INTO locations(id,campaign_id,name,description,region,location_type,properties,player_known) VALUES($1,$2,$3,$4,'','',$5,true)
 ON CONFLICT (id) DO UPDATE SET player_known=true,updated_at=clock_timestamp() WHERE locations.campaign_id=EXCLUDED.campaign_id AND NOT locations.player_known`, place.ID, campaign, place.Name, place.Sees, raw); err != nil {
		return fmt.Errorf("add a place: %w", err)
	}
	return nil
}

// PlaceNear adds a place at some distance from another, with a way between them.
func PlaceNear(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, to TripPlace, miles int, direction string) (TripPlace, error) {
	away := fmt.Sprintf("%d miles %s of %s", miles, direction, to.Name)
	near, err := MakePlace(ctx, database, campaign, TripPlace{Name: capitalized(away), Plane: to.Plane}, "Open country "+away+".")
	if err != nil {
		return near, err
	}
	if _, err := database.Exec(ctx, `INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,description,bidirectional,travel_time) VALUES($1,$2,$3,$4,true,NULL) ON CONFLICT DO NOTHING`, campaign, near.ID, to.ID, away); err != nil {
		return near, fmt.Errorf("connect a place: %w", err)
	}
	return near, nil
}

// MakeTrip puts a caster and their company at another place at once, without
// any travel between. No Etherealness holds them there. With uuid.Nil for the
// caster, only the company goes.
func MakeTrip(ctx context.Context, database statedb.DBTX, campaign, actor, to uuid.UUID, company []Traveller) error {
	characters, creatures := []uuid.UUID{}, []uuid.UUID{}
	if actor != uuid.Nil {
		characters = append(characters, actor)
	}
	for _, t := range company {
		if t.Party {
			characters = append(characters, t.ID)
		} else {
			creatures = append(creatures, t.ID)
		}
	}
	if len(characters) > 0 {
		if err := moveCharacters(ctx, database, campaign, to, characters); err != nil {
			return err
		}
	}
	if _, err := database.Exec(ctx, `UPDATE npcs SET location_id=$1,updated_at=clock_timestamp() WHERE campaign_id=$2 AND id=ANY($3)`, to, campaign, creatures); err != nil {
		return fmt.Errorf("move companions: %w", err)
	}
	if err := LeaveWalls(ctx, database, campaign, creatures...); err != nil {
		return err
	}
	return leaveEthereal(ctx, database, campaign, append(characters, creatures...))
}

// AttuneRod records the plane of a forked metal rod.
func AttuneRod(ctx context.Context, database statedb.DBTX, campaign, actor, rod uuid.UUID, plane string) error {
	if _, err := database.Exec(ctx, `UPDATE items SET properties=jsonb_set(properties,'{`+srd521.PlaneKey+`}',to_jsonb($4::text)),updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2 AND player_character_id=$3`, rod, campaign, actor, plane); err != nil {
		return fmt.Errorf("attune the forked rod: %w", err)
	}
	return nil
}
