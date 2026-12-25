package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	heatRulingKey     = "srd521_heat_ruling"
	heatRulingProfile = "srd521-heat-ruling-v1"

	fieldTouching = "touching"
	fieldHeld     = "held"
	fieldWorn     = "worn"

	// heatContactFeet is how far from the caster somebody can be who touches an object
	// within the range of Heat Metal.
	heatContactFeet = 65
)

// heatRuling is the metal object a player heats with Heat Metal and who is in contact with
// it, while everyone stands where they stood.
type heatRuling struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Pose     string    `json:"pose"`
	// Cast is the live spell that keeps the object red-hot, or "" before the cast.
	Cast string `json:"cast_id"`
	What string `json:"what"`
	// Possible says that the spell can heat the object, or that the object is still in range.
	Possible bool   `json:"possible"`
	Why      string `json:"why"`
	// Held are those of the touching creatures that can drop the object, Worn those that
	// hold or wear it and can't.
	Touching []uuid.UUID `json:"touching"`
	Held     []uuid.UUID `json:"held"`
	Worn     []uuid.UUID `json:"worn"`
}

// HeatPlan is the object that a Heat Metal heats now, with the creatures that are in contact
// with it.
type HeatPlan struct {
	Object srd521.HeatedObject
	Near   []CohortTarget
}

// Holds reports whether the creature holds the object and can drop it, and Wears whether it
// holds or wears it and can't.
func (p *HeatPlan) Holds(id uuid.UUID) bool { return slices.Contains(p.Object.Held, id.String()) }
func (p *HeatPlan) Wears(id uuid.UUID) bool { return slices.Contains(p.Object.Worn, id.String()) }

// Drops takes the creature off the object.
func (p *HeatPlan) Drops(id uuid.UUID) {
	off := func(ids []string) []string {
		return slices.DeleteFunc(slices.Clone(ids), func(one string) bool { return one == id.String() })
	}
	p.Object.Held, p.Object.Touching = off(p.Object.Held), off(p.Object.Touching)
}

// object is what the ruling says of the object.
func (r *heatRuling) object() srd521.HeatedObject {
	return srd521.HeatedObject{What: r.What, Touching: idStrings(r.Touching), Held: idStrings(r.Held), Worn: idStrings(r.Worn)}
}

// readHeatRuling reads the answer about the object of the live spell cast, or of the next
// casting when cast is "". It returns nil when nothing current was said.
func readHeatRuling(stats []byte, location *uuid.UUID, enc *combat.Encounter, cast string) *heatRuling {
	var stored map[string]json.RawMessage
	var r heatRuling
	if location == nil || json.Unmarshal(stats, &stored) != nil ||
		!exactFields(stored[heatRulingKey], "profile", "location_id", "pose", "cast_id", "what", "possible", "why", "touching", "held", "worn") || json.Unmarshal(stored[heatRulingKey], &r) != nil {
		return nil
	}
	if r.Profile != heatRulingProfile || r.Location != *location || r.Pose != ScenePose(location, enc) || r.Cast != cast || r.What == "" ||
		repeats(r.Touching) || repeats(slices.Concat(r.Held, r.Worn)) ||
		slices.ContainsFunc(slices.Concat(r.Held, r.Worn), func(id uuid.UUID) bool { return !slices.Contains(r.Touching, id) }) {
		return nil
	}
	return &r
}

// heated is the object that the caster's live Heat Metal keeps red-hot, with its cast, or
// nil.
func (b *sceneBuilder) heated() (*srd521.HeatedObject, string) {
	live := liveAreaCast(b.build.Casting, srd521.HeatMetalSpell, b.now)
	if live == nil || live.Heat == nil {
		return nil, ""
	}
	return live.Heat, live.CastID
}

// heatObject asks which metal object the player heats and who is in contact with it. For an
// object that glows already it asks who is in contact with it now.
func (b *sceneBuilder) heatObject(again bool) (*SceneForm, error) {
	was, cast := &srd521.HeatedObject{}, ""
	if again {
		if was, cast = b.heated(); was == nil {
			return nil, nil
		}
	}
	known, options, _, err := b.creatures(heatContactFeet)
	if err != nil {
		return nil, err
	}
	read := func(stats []byte) *heatRuling { return readHeatRuling(stats, b.pc.CurrentLocationID, b.enc, cast) }
	now := read(b.pc.Stats)
	touching, held, worn := slices.Clone(was.Touching), slices.Clone(was.Held), slices.Clone(was.Worn)
	if now != nil {
		touching, held, worn = idStrings(now.Touching), idStrings(now.Held), idStrings(now.Worn)
	}
	can := &SceneWhen{Field: "possible", Option: yes}
	contact := []SceneField{
		{ID: fieldTouching, When: can, Label: "Everyone who touches it, holds it or wears it", Kind: SceneMany, Options: options, Value: touching, Optional: true},
		{ID: fieldHeld, When: can, Within: fieldTouching, Label: "Which of them hold it and can let go of it", Kind: SceneMany, Options: options, Value: held, Optional: true},
		{ID: fieldWorn, When: can, Within: fieldTouching, Label: "Which of them hold it or wear it and can't get rid of it at once, such as someone in armor", Kind: SceneMany, Options: options, Value: worn, Optional: true},
	}
	possible := SceneField{ID: "possible", Kind: SceneOne, Options: yesNo()}
	if now != nil {
		possible.Value = []string{yesOr(now.Possible)}
	}
	form := &SceneForm{}
	if again {
		form.Title = "Who touches the red-hot metal"
		form.Help = "“" + was.What + "” still glows red-hot. Whoever touches it as you use the spell again takes the damage."
		possible.Label = "Is the object within 60 feet of the character?"
		if now == nil {
			possible.Value = []string{yes}
		}
		form.Fields = append([]SceneField{possible}, contact...)
	} else {
		form.Title = "The metal object you heat"
		form.Help = "Name one manufactured object of metal that you can see, such as “the iron gate” or “Bram's shield”. Whoever is in contact with it burns."
		what := SceneField{ID: "what", Player: true, Label: "The metal object you heat", Kind: SceneText, Max: storyTextMax}
		possible.about, possible.Label = "what", "Is this one manufactured object of metal that the character can see within 60 feet?"
		why := SceneField{ID: "why", about: "what", When: &SceneWhen{Field: "possible", Option: no}, Label: "What stands in the way", Kind: SceneText, Max: storyTextMax}
		for i := range contact {
			contact[i].about = "what"
		}
		if now != nil {
			what.Value = []string{now.What}
			if now.Why != "" {
				why.Value = []string{now.Why}
			}
		}
		form.Fields = append([]SceneField{what, possible, why}, contact...)
	}
	b.settle(form, heatRulingKey, "", func(stats []byte) bool { return read(stats) == nil }, func(v SceneAnswers) (any, error) {
		r := heatRuling{Profile: heatRulingProfile, Location: *b.pc.CurrentLocationID, Pose: ScenePose(b.pc.CurrentLocationID, b.enc), Cast: cast, What: was.What, Possible: v.one("possible") == yes, Why: v.one("why"),
			Touching: append([]uuid.UUID{}, v.ids(fieldTouching)...), Held: append([]uuid.UUID{}, v.ids(fieldHeld)...), Worn: append([]uuid.UUID{}, v.ids(fieldWorn)...)}
		if !again {
			r.What = v.one("what")
		}
		if repeats(slices.Concat(r.Held, r.Worn)) {
			return nil, errors.New("A creature either can let go of the object or it can't.")
		}
		return r, nil
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		what := was.What
		if !again {
			what = v.one("what")
		}
		switch {
		case again && v.one("possible") == no:
			ruling.Text = "The GM ruled that “" + what + "” is more than 60 feet away from the caster."
		case v.one("possible") == no:
			ruling.Text = "The GM ruled that Heat Metal can't heat “" + what + "”. " + sentence(v.one("why"))
		default:
			ruling.Text = "The GM ruled who is in contact with “" + what + "”: "
			names := namesOf(options, v.ids(fieldTouching))
			if names == "" {
				names = "nobody"
			}
			ruling.Text += names + "."
			if holds := namesOf(options, v.ids(fieldHeld)); holds != "" {
				ruling.Text += " Able to drop it: " + holds + "."
			}
			if wears := namesOf(options, v.ids(fieldWorn)); wears != "" {
				ruling.Text += " Unable to get rid of it: " + wears + "."
			}
		}
		return ruling, nil
	}
	if again {
		// What was said last stands until somebody says otherwise.
		form.Needed = now == nil && !slices.ContainsFunc(known, func(t CohortTarget) bool { return slices.Contains(was.Touching, t.ID.String()) })
	} else {
		// A no is an answer, and the player can ask again with something else.
		form.Needed = now == nil || !now.Possible
	}
	return form, nil
}

// prepareHeatObject offers the object that the player heats, or the one that glows already.
func prepareHeatObject(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int, sees, lock bool) (string, error) {
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	cast, heat := "", &HeatPlan{}
	again := plan.Choice == srd521.CohortRepeat
	if again {
		live := liveAreaCast(casting, plan.Spell.ID, now)
		if live == nil || live.Heat == nil {
			return "You have no live " + plan.Spell.Label + ".", nil
		}
		if reason := usedLater(enc, pc.ID, plan.Spell); reason != "" {
			return reason, nil
		}
		if (enc == nil || enc.Status != "active") && now+srd521.NextTurnSeconds >= casting.Concentration.ExpiresAt {
			return plan.Spell.Label + " has no turn left.", nil
		}
		cast, heat.Object = live.CastID, *live.Heat
	} else if !sees {
		return "You can't see the object while you have the Blinded condition.", nil
	}
	ruling := readHeatRuling(pc.Stats, pc.CurrentLocationID, enc, cast)
	switch {
	case ruling != nil && !ruling.Possible && again:
		return "“" + ruling.What + "” is more than 60 feet away from you.", nil
	case ruling != nil && !ruling.Possible:
		return "The storyteller says that can't be done: " + sentence(ruling.Why), nil
	case ruling != nil:
		heat.Object = ruling.object()
	case !again:
		return "Say which metal object you heat, and ask the storyteller who is in contact with it.", nil
	}
	known, err := areaCreatures(ctx, database, campaign, pc, lock)
	if err != nil {
		return "", err
	}
	for _, t := range known {
		if !slices.Contains(heat.Object.Touching, t.ID.String()) || enc != nil && enc.Status == "active" && enc.Away(t.ID) {
			continue
		}
		if t.Kind == "creature" {
			if ok, err := attachDefense(ctx, database, campaign.ID, &t, lock); err != nil {
				return "", err
			} else if !ok {
				return unresolvedArea, nil
			}
		}
		heat.Near = append(heat.Near, t)
	}
	if again && len(heat.Near) == 0 {
		return "Nobody touches “" + heat.Object.What + "” now, as far as the storyteller has said.", nil
	}
	plan.Heat = heat
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "area", Name: "“" + heat.Object.What + "”: " + (&CohortArea{Creatures: heat.Near}).Names(), Raw: pc.Stats}}
	return "", nil
}

// option tells the player what heating the object does now, with the slot and save DC.
func (p *HeatPlan) option(slot, dc int) string {
	holds, wears := []string{}, []string{}
	for _, t := range p.Near {
		switch {
		case p.Holds(t.ID):
			holds = append(holds, t.Name)
		case p.Wears(t.ID):
			wears = append(wears, t.Name)
		}
	}
	out := fmt.Sprintf("“%s” glows red-hot: %dd8 Fire damage to whoever is in contact with it.", p.Object.What, srd521.HeatMetalDice(slot))
	if len(p.Near) == 0 {
		out = "“" + p.Object.What + "” glows red-hot. Nobody is in contact with it."
	}
	if len(holds) > 0 {
		out += fmt.Sprintf(" Who drops it on a failed Constitution saving throw (DC %d): %s.", dc, joinNames(holds))
	}
	if len(wears) > 0 {
		out += " Who can't get rid of it: " + joinNames(wears) + "."
	}
	if len(holds)+len(wears) > 0 {
		out += " Whoever keeps it has Disadvantage on attack rolls and ability checks until the start of your next turn."
	}
	return out
}

// SaveHeated stores who is in contact with the object of a live Heat Metal.
func SaveHeated(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID, cast string, object srd521.HeatedObject) error {
	raw, err := json.Marshal(object)
	if err != nil {
		return err
	}
	if _, err := database.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,area,heat}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3 AND stats#>>'{srd521,casting,spell_cohort,area,cast_id}'=$4`, raw, caster, campaign, cast); err != nil {
		return fmt.Errorf("save the red-hot object: %w", err)
	}
	return nil
}
