package game

import (
	"context"
	"encoding/json"
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	circleProfile = "teleport-circle-v1"
	// circlePlane is how a circle's sigils name the Material Plane.
	circlePlane = "material"
	// circleHere is the option for a circle at the place where the character is.
	circleHere = "here"
)

// circle is what Teleportation Circle asks: first which two circles the character learned
// with it, and then which of the known ones a casting leads to, or what sigils the
// character studies. The spell and the studying take a minute without a fight.
func (b *sceneBuilder) circle(choice string) (*SceneForm, error) {
	var stored map[string]json.RawMessage
	state, learned := ReadCircleState(b.pc.Stats)
	if b.fighting() || json.Unmarshal(b.pc.Stats, &stored) != nil || !learned && stored[srd521.TeleportCircleKey] != nil {
		return nil, nil
	}
	here, err := b.place(*b.pc.CurrentLocationID)
	if err != nil || here == nil {
		return nil, err
	}
	if state.RulingAt != b.now {
		state.Ruling = srd521.CircleRuling{}
	}
	state.RulingAt = b.now
	switch {
	case !learned:
		return b.learnCircles(), nil
	case choice == srd521.TeleportCircleStudy:
		return b.studyCircle(state, *here)
	case choice == "":
		return b.drawCircle(state, *here)
	}
	return nil, nil
}

// learnCircles asks for the two circles that everyone who learns the spell knows.
func (b *sceneBuilder) learnCircles() *SceneForm {
	form := &SceneForm{Needed: true, Title: "The circles that the character knows",
		Help: "Whoever learns Teleportation Circle learns the sigils of two permanent teleportation circles on the Material Plane. Many major temples, guildhalls and other important places have one. The storyteller says which two they are."}
	for _, one := range []struct{ id, label string }{{"first", "first"}, {"second", "second"}} {
		form.Fields = append(form.Fields,
			SceneField{ID: one.id, Label: "The name of the place where the " + one.label + " circle is: one of the story or a new one", Kind: SceneText, Max: travelNameMax},
			SceneField{ID: one.id + "_sees", Label: "What is there. Leave it out if the story has the place already", Kind: SceneText, Max: travelSeesMax, Optional: true},
			SceneField{ID: one.id + "_sigils", Label: "The sequence of its sigils, in a few words", Kind: SceneText, Max: srd521.CircleSigilsMax})
	}
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		state := srd521.CircleState{Profile: circleProfile, RulingAt: b.now}
		out := &SceneRuling{}
		for _, id := range []string{"first", "second"} {
			place, err := b.named(v.one(id), srd521.MaterialPlane, v.one(id+"_sees"))
			if err != nil {
				return nil, err
			}
			out.Places = append(out.Places, place)
			state.Known = append(state.Known, srd521.CircleSigil{Location: place.ID, Sequence: v.one(id + "_sigils"), Permanent: true, Plane: circlePlane})
		}
		// Two new places of one name are one place.
		if !state.Valid() || domain.SameCanonicalLocationName(out.Places[0].Name, out.Places[1].Name) {
			return nil, errors.New("Name two different places, each with sigils of its own.")
		}
		out.Facts = map[string]any{srd521.TeleportCircleKey: state}
		out.Text = "The GM ruled which circles the character learned with Teleportation Circle: the ones at " + out.Places[0].Name + " and at " + out.Places[1].Name + "."
		return out, nil
	}
	return form
}

// named is a place that an answer names. One that is new needs to be described.
func (b *sceneBuilder) named(name, plane, sees string) (ScenePlace, error) {
	place, known, err := findPlace(b.ctx, b.db, b.campaign.ID, TripPlace{Name: name, Plane: plane})
	if err == nil && !known && sees == "" {
		err = errors.New("Say what is at " + name + ": the story doesn't have that place yet.")
	}
	return ScenePlace{TripPlace: place, Sees: sees}, err
}

// reachable are the known circles that a new one drawn here can lead to, by address: those
// that still stand on this plane, somewhere else.
func (b *sceneBuilder) reachable(state srd521.CircleState, here TripPlace) (options []SceneOption, places map[uuid.UUID]TripPlace, err error) {
	places = map[uuid.UUID]TripPlace{}
	for _, c := range state.Known {
		if c.Location == here.ID || !srd521.SamePlane(c.Plane, here.Plane) {
			continue
		}
		_, stands, err := circleStands(b.ctx, b.db, b.campaign.ID, c, false)
		if err != nil {
			return nil, nil, err
		}
		to, err := b.place(c.Location)
		if err != nil {
			return nil, nil, err
		}
		if !stands || to == nil {
			continue
		}
		places[c.Address()] = *to
		options = append(options, SceneOption{ID: c.Address().String(), Label: to.Name})
	}
	return options, places, nil
}

// circleAsk is what a casting that no answer allows yet waits for.
func circleAsk(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, state srd521.CircleState) (string, error) {
	b, err := newSceneBuilder(ctx, database, campaign, pc, false)
	if err != nil || b == nil {
		return "Teleportation Circle needs a current location.", err
	}
	here, err := b.place(*pc.CurrentLocationID)
	if err != nil || here == nil {
		return "Teleportation Circle needs a current location.", err
	}
	options, _, err := b.reachable(state, *here)
	if len(options) == 0 {
		return "Your character knows no other teleportation circle " + srd521.InPlane(here.Plane) + ".", err
	}
	return "Say which circle the new one leads to, and ask the storyteller whether it can be drawn here.", nil
}

// drawCircle asks where a new circle leads to, and whether it can be drawn here.
func (b *sceneBuilder) drawCircle(state srd521.CircleState, here TripPlace) (*SceneForm, error) {
	options, places, err := b.reachable(state, here)
	if err != nil || len(options) == 0 {
		return nil, err
	}
	barred, err := b.barsTravel(false)
	if err != nil {
		return nil, err
	}
	form := &SceneForm{Title: "Where the circle leads",
		Help: "The character draws a circle with a radius of 5 feet on the ground within 10 feet. It links this place to a permanent teleportation circle whose sigils the character knows, on the same plane. The character is at " + here.Name + ", " + srd521.InPlane(here.Plane) + "." + barred}
	to := SceneField{ID: "to", Player: true, Label: "The circle it leads to", Kind: SceneOne, Options: options}
	possible := SceneField{ID: "possible", Label: "Is there open ground here for a circle 10 feet across, within 10 feet of the character, and does the other circle still stand?", Kind: SceneOne, Options: yesNo()}
	why := SceneField{ID: "why", When: &SceneWhen{Field: "possible", Option: no}, Label: "What stands in the way", Kind: SceneText, Max: storyTextMax}
	now := state.Ruling
	switch {
	case now.Refused != "":
		possible.Value, why.Value = []string{no}, []string{now.Refused}
	case now.Placement != nil:
		to.Value, possible.Value = []string{now.Placement.Destination.String()}, []string{yes}
	case len(options) == 1:
		to.Value = []string{options[0].ID}
	}
	form.Fields = []SceneField{to, possible, why}
	b.settle(form, srd521.TeleportCircleKey, "", func(stats []byte) bool { return false }, func(v SceneAnswers) (any, error) {
		state := state
		state.RulingActorAt, state.Ruling.Placement, state.Ruling.Refused = nil, nil, v.one("why")
		if v.one("possible") == yes {
			address := uuid.MustParse(v.one("to"))
			state.Ruling.Placement = &srd521.CirclePlacement{Scene: here.ID, Plane: state.Find(address).Plane, Distance: 10, Radius: 5, Ground: true, Destination: address}
		}
		return state, nil
	})
	fact := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := fact(v)
		if err != nil {
			return nil, err
		}
		to := places[uuid.MustParse(v.one("to"))].Name
		if ruling.Text = "The GM ruled that the character can draw a circle here that leads to " + to + "."; v.one("possible") == no {
			ruling.Text = "The GM ruled that the character can't draw a circle here that leads to " + to + ". " + sentence(v.one("why"))
		}
		return ruling, nil
	}
	form.Needed = now.Placement == nil
	return form, nil
}

// studyCircle asks what sigils the character has before them, and where their circle is.
func (b *sceneBuilder) studyCircle(state srd521.CircleState, here TripPlace) (*SceneForm, error) {
	form := &SceneForm{Title: "The sigils that the character studies",
		Help: "A character who studies the sigils of a permanent teleportation circle for 1 minute knows them from then on. They can be on the circle itself, or on a copy. The character is at " + here.Name + ", " + srd521.InPlane(here.Plane) + "."}
	where := SceneField{ID: "where", When: &SceneWhen{Field: "possible", Option: yes}, Label: "Where the circle is that they belong to", Kind: SceneOne, Options: []SceneOption{
		{ID: circleHere, Label: "Here, at " + here.Name}, {ID: travelOther, Label: "Somewhere else. The character sees a copy of its sigils"}}}
	floors, err := CircleAuthoringFloors(b.ctx, b.db, b.campaign.ID, here.ID)
	if err != nil {
		return nil, err
	}
	for _, f := range floors {
		if f.Permanent && state.Find(f.ID) == nil {
			where.Options = append(where.Options, SceneOption{ID: f.ID.String(), Label: "Here: the circle that was made permanent by drawing it every day for a year"})
		}
	}
	possible := SceneField{ID: "possible", Label: "Does the character have the sigils of a permanent teleportation circle before them that they don't know yet?", Kind: SceneOne, Options: yesNo()}
	why := SceneField{ID: "why", When: &SceneWhen{Field: "possible", Option: no}, Label: "Why there is nothing to learn", Kind: SceneText, Max: storyTextMax}
	other := &SceneWhen{Field: "where", Option: travelOther}
	now := state.Ruling
	if now.Unseen != "" {
		possible.Value, why.Value = []string{no}, []string{now.Unseen}
	}
	form.Fields = []SceneField{
		{ID: "what", Player: true, Label: "What your character studies, in your own words", Kind: SceneText, Max: storyTextMax},
		possible, why, where,
		{ID: "sigils", When: where.When, Label: "The sequence of the sigils, in a few words. Leave it out for a circle that was made permanent here", Kind: SceneText, Max: srd521.CircleSigilsMax, Optional: true},
		{ID: "place", When: other, Label: "The name of the place where the circle is: one of the story or a new one", Kind: SceneText, Max: travelNameMax},
		{ID: "sees", When: other, Label: "What is there. Leave it out if the story has the place already", Kind: SceneText, Max: travelSeesMax, Optional: true},
		{ID: "plane", When: other, Label: "The plane that place is on", Kind: SceneText, Max: travelNameMax},
	}
	form.Needed = now.Observed == nil
	keepOffered(form.Fields)
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		state, out, what := state, &SceneRuling{}, "“"+v.one("what")+"”"
		state.Ruling.Observed, state.Ruling.Scene, state.Ruling.Unseen = nil, uuid.Nil, v.one("why")
		out.Text = "The GM ruled that " + what + " shows no sigils that the character can learn. " + sentence(state.Ruling.Unseen)
		if v.one("possible") == yes {
			c := &srd521.CircleSigil{Location: here.ID, Sequence: v.one("sigils"), Permanent: true, Plane: here.Plane}
			switch where := v.one("where"); where {
			case circleHere:
			case travelOther:
				place, err := b.named(v.one("place"), srd521.PlaneName(v.one("plane")), v.one("sees"))
				if err != nil {
					return nil, err
				}
				out.Places = append(out.Places, place)
				c.Location, c.Plane = place.ID, place.Plane
			default:
				floor, err := ReadCircleFloor(b.ctx, b.db, b.campaign.ID, uuid.MustParse(where), b.lock)
				if err != nil {
					return nil, err
				}
				c = &srd521.CircleSigil{WorldID: floor.ID, Location: floor.Scene, Plane: floor.Plane, Sequence: floor.Sigil, Permanent: true}
			}
			if srd521.SamePlane(c.Plane, srd521.MaterialPlane) && c.WorldID == uuid.Nil {
				c.Plane = circlePlane
			}
			switch {
			case c.Sequence == "":
				return nil, errors.New("Say what the sequence of the sigils is.")
			case state.Find(c.Address()) != nil:
				return nil, errors.New("The character knows the circle at that place already. Name another place.")
			case slices.ContainsFunc(state.Known, func(k srd521.CircleSigil) bool { return k.Sequence == c.Sequence }):
				return nil, errors.New("The character knows a circle with those sigils already. Every circle has its own.")
			}
			state.Ruling.Observed, state.Ruling.Scene = c, here.ID
			out.Text = "The GM ruled that " + what + " shows the sigils of a circle that the character doesn't know yet."
		}
		state.RulingActorAt = nil
		out.Facts = map[string]any{srd521.TeleportCircleKey: state}
		return out, nil
	}
	return form, nil
}
