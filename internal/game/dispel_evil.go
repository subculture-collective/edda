package game

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Dispel Evil and Good's special functions (SRD 5.2.1 PDF p. 124; adapted, see
// Attribution). Edda finds the conditions that a listed creature gave by itself. Whom such
// a creature possesses, and who is at home on another plane, the storyteller says.
const (
	evilHoldKey     = "srd521_evil_hold"
	evilHoldProfile = "evil-hold-v1"
	nativesKey      = "srd521_natives"
	nativesProfile  = "natives-v1"
)

// evilHold is the storyteller's answer about who, within reach, is in the power of a
// creature that the spell lists. It holds for the moment it was given at.
type evilHold struct {
	Profile  string      `json:"profile"`
	Location uuid.UUID   `json:"location_id"`
	At       int         `json:"at"`
	Pose     string      `json:"pose"`
	Round    int         `json:"round"`
	Held     []uuid.UUID `json:"held"`
}

// natives is the storyteller's answer about who is at home on a plane.
type natives struct {
	Profile  string      `json:"profile"`
	Location uuid.UUID   `json:"location_id"`
	Asked    []uuid.UUID `json:"asked"`
	Home     []uuid.UUID `json:"home"`
}

// DispelEvilPlan is one use of a special function.
type DispelEvilPlan struct {
	// Held are the targets that the storyteller says are in a listed creature's power.
	Held []uuid.UUID
	// Plane is where the caster is, and Home the targets that the storyteller says are at
	// home there.
	Plane string
	Home  []uuid.UUID
}

func roundOf(enc *combat.Encounter) int {
	if enc == nil || enc.Status != "active" {
		return 0
	}
	return enc.Round
}

func readEvilHold(stats []byte, location *uuid.UUID, now int, enc *combat.Encounter) *evilHold {
	var r evilHold
	if location == nil || !readContact(stats, evilHoldKey, &r) || r.Profile != evilHoldProfile || r.Location != *location ||
		r.At != now || r.Pose != ScenePose(location, enc) || r.Round != roundOf(enc) {
		return nil
	}
	return &r
}

func readNatives(stats []byte, location *uuid.UUID) *natives {
	var r natives
	if location == nil || !readContact(stats, nativesKey, &r) || r.Profile != nativesProfile || r.Location != *location {
		return nil
	}
	return &r
}

// CreatureTypeSeen names the creature type of id as spells see it, or "" when nothing
// states it: from the fight, or else from what the storyteller said of the creature.
func CreatureTypeSeen(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, enc *combat.Encounter, id uuid.UUID) (string, error) {
	if enc != nil {
		if kind := ChannelCreatureType(enc, id); kind != "" {
			return MagicCreatureType(ctx, db, campaign, id, kind)
		}
	}
	var known bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM npcs WHERE id=$1 AND campaign_id=$2)`, id, campaign).Scan(&known); err != nil || !known {
		return "", err
	}
	t := CohortTarget{ID: id, Kind: "creature"}
	if ok, err := attachDefense(ctx, db, campaign, &t, false); err != nil || !ok || t.Defense == nil {
		return "", err
	}
	return t.Defense.Type, nil
}

// EvilConditions are the Charmed and Frightened conditions on conditions that Break
// Enchantment ends.
func EvilConditions(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, enc *combat.Encounter, conditions srd521.Conditions) ([]srd521.ConditionInstance, error) {
	types := map[string]string{}
	for _, i := range conditions.Instances {
		id, err := uuid.Parse(i.Creator)
		if err != nil {
			continue
		}
		if types[i.Creator], err = CreatureTypeSeen(ctx, db, campaign, enc, id); err != nil {
			return nil, err
		}
	}
	return srd521.DispelBreakInstances(conditions, func(id string) string { return types[id] }), nil
}

// HeldConditions are the conditions of a target: its actor's in a fight, or else those on
// a character's sheet. A creature keeps none outside fights.
func HeldConditions(enc *combat.Encounter, t CohortTarget) (srd521.Conditions, error) {
	if enc != nil && enc.Status == "active" {
		for _, a := range enc.Actors {
			if a.ID == t.ID {
				return a.Conditions, nil
			}
		}
	}
	if t.Kind == "creature" {
		return srd521.Conditions{}, nil
	}
	return srd521.DecodeConditions(t.Raw)
}

func prepareDispelEvil(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, now int, lock bool) (string, error) {
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	plan.DispelEvil = &DispelEvilPlan{}
	plan.Targets = nil
	if plan.Choice == srd521.CohortDismiss {
		return prepareDismissal(ctx, database, campaign, pc, plan, lock)
	}
	holders, err := evilReach(ctx, database, campaign, pc, self, lock)
	if err != nil {
		return "", err
	}
	ruled := readEvilHold(pc.Stats, pc.CurrentLocationID, now, enc)
	for _, h := range holders {
		conditions, err := HeldConditions(enc, h)
		if err != nil {
			continue
		}
		ended, err := EvilConditions(ctx, database, campaign.ID, enc, conditions)
		if err != nil {
			return "", err
		}
		held := ruled != nil && slices.Contains(ruled.Held, h.ID)
		if len(ended) == 0 && !held {
			continue
		}
		if held {
			plan.DispelEvil.Held = append(plan.DispelEvil.Held, h.ID)
		}
		// The conditions it would end are part of the revision; they are never shown.
		ids := make([]string, 0, len(ended))
		for _, c := range ended {
			ids = append(ids, c.ID)
		}
		h.Instance = strings.Join(ids, ",")
		plan.Targets = append(plan.Targets, h)
	}
	switch {
	case len(plan.Targets) > 0:
		return "", nil
	case ruled == nil:
		return "No creature within reach has a Charmed or Frightened condition from a Celestial, Elemental, Fey, Fiend or Undead that Edda knows of. The GM says whether such a creature has anyone here in its power.", nil
	}
	return "No creature within reach is possessed, Charmed or Frightened by a Celestial, Elemental, Fey, Fiend or Undead.", nil
}

// evilReach is everyone the caster can touch, the caster first.
func evilReach(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, self CohortTarget, lock bool) ([]CohortTarget, error) {
	needs := cohortNeeds{rangeFeet: srd521.DispelEvilFeet}
	out := []CohortTarget{self}
	characters, err := readCohortCharacters(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, needs, lock)
	if err != nil {
		return nil, err
	}
	for _, t := range append(characters, creatures...) {
		if t.HP > 0 {
			out = append(out, t)
		}
	}
	return out, nil
}

func prepareDismissal(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	conditions, err := casterConditions(ctx, database, campaign, pc)
	if err != nil {
		return "Your conditions are unreadable.", nil
	}
	if conditions.Has(srd521.ConditionBlinded) {
		return "Dismissal needs a creature that you can see.", nil
	}
	near, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: srd521.DispelEvilFeet, visible: true}, lock)
	if err != nil {
		return "", err
	}
	if near, err = withDefense(ctx, database, campaign.ID, near, lock); err != nil {
		return "", err
	}
	if plan.DispelEvil.Plane, err = planeHere(ctx, database, campaign.ID, pc.CurrentLocationID); err != nil {
		return "", err
	}
	ruled := readNatives(pc.Stats, pc.CurrentLocationID)
	// Whoever's type is unstated isn't offered. One of another type is offered alike, so the
	// offer never discloses it.
	for _, t := range near {
		if t.Defense == nil || t.Defense.Charisma == nil || t.Defense.Type == "" {
			continue
		}
		if _, known := srd521.AtHome(t.Defense.Type, plan.DispelEvil.Plane); !known {
			if ruled == nil || !slices.Contains(ruled.Asked, t.ID) {
				return "The GM says who here is at home on this plane first.", nil
			}
			if slices.Contains(ruled.Home, t.ID) {
				plan.DispelEvil.Home = append(plan.DispelEvil.Home, t.ID)
			}
		}
		plan.Targets = append(plan.Targets, t)
	}
	if len(plan.Targets) == 0 {
		return "Dismissal needs a creature that you can see within 5 feet of you.", nil
	}
	return "", nil
}

// AtHome says whether a target of kind is on its home plane already.
func (p *DispelEvilPlan) AtHome(id uuid.UUID, kind string) bool {
	if home, known := srd521.AtHome(kind, p.Plane); known {
		return home
	}
	return slices.Contains(p.Home, id)
}

// planeHere is the plane that a location is on, or "" for the Material Plane.
func planeHere(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, location *uuid.UUID) (string, error) {
	if location == nil {
		return "", nil
	}
	var plane string
	err := database.QueryRow(ctx, `SELECT COALESCE(properties->>'`+srd521.PlaneKey+`','') FROM locations WHERE id=$1 AND campaign_id=$2`, *location, campaign).Scan(&plane)
	return plane, err
}

// dispelEvil asks what only the storyteller knows about the spell's special functions.
func (b *sceneBuilder) dispelEvil(choice string) (*SceneForm, error) {
	if form, err := b.companyFirst(); form != nil || err != nil {
		return form, err
	}
	if choice == srd521.CohortDismiss {
		return b.natives()
	}
	self := CohortTarget{ID: b.pc.ID, Name: b.pc.Name, Kind: "self", HP: b.pc.HP, MaxHP: b.pc.MaxHP, Raw: b.pc.Stats}
	reach, err := evilReach(b.ctx, b.db, b.campaign, b.pc, self, b.lock)
	if err != nil {
		return nil, err
	}
	options, known := []SceneOption{}, false
	for _, t := range reach {
		if b.apart(t.ID) {
			continue
		}
		o := SceneOption{ID: t.ID.String(), Label: t.Name}
		if t.ID == b.pc.ID {
			o.Label += " (you)"
		}
		options = append(options, o)
		if conditions, err := HeldConditions(b.enc, t); err == nil {
			ended, err := EvilConditions(b.ctx, b.db, b.campaign.ID, b.enc, conditions)
			if err != nil {
				return nil, err
			}
			known = known || len(ended) > 0
		}
	}
	form := &SceneForm{Title: "Who is in such a creature's power", Help: "Break Enchantment frees somebody you touch whom a Celestial, an Elemental, a Fey, a Fiend or an Undead possesses, or has Charmed or Frightened.",
		Fields: []SceneField{{ID: "held", Label: "Whom such a creature possesses, or has Charmed or Frightened", Kind: SceneMany, Options: options, Optional: true}}}
	b.settle(form, evilHoldKey, "The GM ruled on who is in the power of a creature that Dispel Evil and Good wards against.",
		func(stats []byte) bool {
			return readEvilHold(stats, b.pc.CurrentLocationID, b.now, b.enc) == nil
		},
		func(v SceneAnswers) (any, error) {
			return evilHold{Profile: evilHoldProfile, Location: *b.pc.CurrentLocationID, At: b.now, Pose: ScenePose(b.pc.CurrentLocationID, b.enc), Round: roundOf(b.enc), Held: v.ids("held")}, nil
		})
	// Edda knows whom it can free without asking.
	form.Needed = form.Needed && !known
	return form, nil
}

// natives asks who is at home on a plane where Edda can't tell.
func (b *sceneBuilder) natives() (*SceneForm, error) {
	plane, err := planeHere(b.ctx, b.db, b.campaign.ID, b.pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	if _, known := srd521.AtHome("fiend", plane); known {
		return nil, nil
	}
	near, err := readCohortCreatures(b.ctx, b.db, b.campaign, b.pc, cohortNeeds{rangeFeet: srd521.DispelEvilFeet, visible: true}, b.lock)
	if err != nil || len(near) == 0 {
		return nil, err
	}
	options, all := []SceneOption{}, []uuid.UUID{}
	for _, t := range near {
		options, all = append(options, SceneOption{ID: t.ID.String(), Label: t.Name}), append(all, t.ID)
	}
	name := srd521.PlaneName(plane)
	form := &SceneForm{Title: "Who is at home on this plane", Help: fmt.Sprintf("You are on this plane: %s. Dismissal does nothing to a creature that is on its home plane already.", name),
		Fields: []SceneField{{ID: "home", Label: "Whose home plane this is", Kind: SceneMany, Options: options, Optional: true}}}
	return b.settle(form, nativesKey, "The GM ruled on who is at home on this plane.",
		func(stats []byte) bool {
			r := readNatives(stats, b.pc.CurrentLocationID)
			return r == nil || slices.ContainsFunc(all, func(id uuid.UUID) bool { return !slices.Contains(r.Asked, id) })
		},
		func(v SceneAnswers) (any, error) {
			return natives{Profile: nativesProfile, Location: *b.pc.CurrentLocationID, Asked: all, Home: v.ids("home")}, nil
		}), nil
}
