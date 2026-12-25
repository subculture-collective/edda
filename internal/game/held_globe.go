package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const (
	// sceneGlobe describes who is near a globe that its caster doesn't hold.
	sceneGlobe = "globe"

	// globeNearKey, in the caster's stats, says who is within 60 feet of that globe.
	globeNearKey     = "srd521_globe_near"
	globeNearProfile = "srd521-globe-near-v1"

	noGlobe = "You have no live globe of Freezing Sphere."
)

// GlobePlan is a later use of a held Freezing Sphere.
type GlobePlan struct {
	Globe srd521.HeldGlobe
	// By is who has the globe, or nobody while it lies on the ground.
	By     uuid.UUID
	ByName string
	// Ordered says that By is an ally in a fight, which throws the globe on its own turn.
	Ordered bool
}

// liveGlobe is the globe that hasn't exploded yet, or nil.
func liveGlobe(casting *srd521.CastingBuild, now int) *srd521.HeldGlobe {
	if casting == nil || casting.SpellCohort == nil || !casting.SpellCohort.Globe.Live(now) {
		return nil
	}
	return casting.SpellCohort.Globe
}

// globeLine tells the storyteller of a live globe.
func globeLine(globe *srd521.HeldGlobe, caster uuid.UUID, now int) string {
	line := "has set a small frozen globe down"
	switch globe.Holder {
	case caster.String():
		line = "holds a small frozen globe"
	case "":
	default:
		line = "has given a small frozen globe to " + globe.Name
	}
	return fmt.Sprintf("%s (Freezing Sphere): in %d seconds at the latest it explodes, and Edda rolls for that. The player throws it from the sheet", line, globe.ExpiresAt-now)
}

// prepareHold says why a cast can't leave its globe in the caster's hand, or "".
func prepareHold(pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int) string {
	switch {
	case pc.CurrentLocationID == nil:
		return "You need to be somewhere to hold the globe."
	case liveGlobe(casting, now) != nil:
		return "You still have a globe of Freezing Sphere that hasn't exploded. Throw it first."
	case plan.Metamagic.Has("careful-spell") || plan.Metamagic.Has("heightened-spell") || plan.Metamagic.Has("empowered-spell") || plan.Metamagic.Has("distant-spell"):
		return "That Metamagic does nothing for a globe you hold back: it explodes later."
	}
	return ""
}

// carrier is who has the globe now, and how far from its caster that is, or -1 when nobody
// said. It is nobody when the globe lies on the ground or its holder is gone or down.
func (b *sceneBuilder) carrier(globe *srd521.HeldGlobe) (CohortTarget, int, error) {
	known, _, feet, err := b.creatures(anywhereFeet)
	if err != nil {
		return CohortTarget{}, -1, err
	}
	if b.fighting() {
		// No cast looks for a target among the caster's own allies.
		for _, a := range b.enc.Allies() {
			if a.ID.String() == globe.Holder && b.enc.IsAlly(a.ID) && !b.enc.Away(a.ID) {
				return CohortTarget{ID: a.ID, Kind: "creature", Name: a.Name, HP: a.HP}, b.enc.DistanceTo(a.ID), nil
			}
		}
	}
	i := slices.IndexFunc(known, func(t CohortTarget) bool { return t.ID.String() == globe.Holder })
	if i < 0 || b.fighting() && known[i].ID != b.pc.ID && !b.enc.Living(known[i].ID) {
		return CohortTarget{}, -1, nil
	}
	d, ok := feet[known[i].ID]
	if !ok {
		d = -1
	}
	return known[i], d, nil
}

// left reports a globe that its caster went away from.
func (b *sceneBuilder) left(globe *srd521.HeldGlobe) bool {
	return globe.Holder != b.pc.ID.String() && (b.pc.CurrentLocationID == nil || globe.Location != b.pc.CurrentLocationID.String())
}

// takers are the creatures beside the caster that would take the globe: in a fight, its
// allies.
func (b *sceneBuilder) takers(self CohortTarget) ([]CohortTarget, error) {
	if b.fighting() {
		return slices.DeleteFunc(fightSide(b.enc, self, srd521.GlobeReach), func(t CohortTarget) bool {
			return t.ID == self.ID || slices.ContainsFunc(b.enc.Actors, func(a combat.EncounterActor) bool { return a.ID == t.ID && a.IsIncapacitated() })
		}), nil
	}
	needs := cohortNeeds{rangeFeet: srd521.GlobeReach, willing: true}
	characters, err := readCohortCharacters(b.ctx, b.db, b.campaign, b.pc, needs, b.lock)
	if err != nil {
		return nil, err
	}
	creatures, err := readCohortCreatures(b.ctx, b.db, b.campaign, b.pc, needs, b.lock)
	return slices.Concat(living(characters), creatures), err
}

// prepareGlobe reads what throwing, handing over, setting down or taking back the live
// globe does now.
func prepareGlobe(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int, lock bool) (string, error) {
	globe := liveGlobe(casting, now)
	if globe == nil {
		return noGlobe, nil
	}
	b, err := newSceneBuilder(ctx, database, campaign, pc, lock)
	if err != nil || b == nil {
		return noGlobe, err
	}
	if b.left(globe) {
		return "You left the globe behind.", nil
	}
	holder, feet, err := b.carrier(globe)
	if err != nil {
		return "", err
	}
	self := CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}
	mine := holder.ID == pc.ID
	plan.Globe, plan.RepeatSlot, plan.Targets = &GlobePlan{Globe: *globe, By: holder.ID, ByName: holder.Name}, globe.SlotLevel, []CohortTarget{self}
	switch plan.Choice {
	case srd521.GiveGlobe, srd521.DropGlobe:
		if !mine {
			return "You don't hold the globe.", nil
		}
		if plan.Choice == srd521.GiveGlobe {
			plan.Targets, err = b.takers(self)
		}
		return "", err
	case srd521.TakeGlobe:
		switch {
		case mine:
			return "You already hold the globe.", nil
		case feet > srd521.GlobeReach:
			return fmt.Sprintf("%s is %d feet from you. You can take the globe back within %d feet.", holder.Name, feet, srd521.GlobeReach), nil
		}
		return "", nil
	}
	if holder.ID == uuid.Nil {
		return "Nobody holds the globe. Pick it up first.", nil
	}
	if !mine && holder.Kind == "character" {
		if c, err := srd521.DecodeConditions(holder.Raw); err != nil || c.IsIncapacitated() || holder.HP <= 0 {
			return holder.Name + " can't throw the globe now.", nil
		}
	}
	if b.fighting() && !mine {
		if !b.enc.IsAlly(holder.ID) {
			return holder.Name + " doesn't fight on your side, so it doesn't throw the globe for you.", nil
		}
		plan.Globe.Ordered = true
	}
	moved, ok := readAreaMove(pc.Stats, pc.CurrentLocationID, b.enc, plan.Spell, &srd521.AreaCast{CastID: globe.CastID, SlotLevel: globe.SlotLevel})
	if !ok {
		return "The GM has to say who is within 60 feet of where the globe shatters.", nil
	}
	area, reason, err := resolveArea(ctx, database, campaign, pc, plan.Spell, moved.Area, b.enc, true, lock)
	if err != nil || area == nil {
		return reason, err
	}
	plan.Area = area
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "area", Name: "The globe: " + area.Names(), Raw: pc.Stats}}
	return "", nil
}

// globeBlast words the explosion of a globe with this save DC and slot level.
func globeBlast(dc, slot int) string {
	return fmt.Sprintf("each creature within 60 feet of it makes a DC %d Constitution saving throw: %dd6 Cold damage, or half as much on a success", dc, srd521.GlobeDice(slot))
}

// holdOption words what holding the globe back does, for the preview.
func holdOption(dc, slot int) string {
	return "The globe stays in your hand and hurts nobody yet. Within 1 minute you, or a creature you hand it to, can throw it up to 40 feet. It shatters where it lands, and " + globeBlast(dc, slot) + ". Unthrown, it explodes after 1 minute wherever it is."
}

// globeOptions word a later use of the globe, for the preview.
func (p *CohortPlan) globeOptions(caster uuid.UUID, sheet *srd521.CharacterSheet) []string {
	g := p.Globe
	if g == nil {
		return nil
	}
	switch p.Choice {
	case srd521.GiveGlobe:
		return []string{"The creature you choose takes the globe. It can throw it when you say so: in a fight that is an ally's action on its own turn. Unthrown, the globe explodes when its minute is over."}
	case srd521.DropGlobe:
		return []string{"You set the globe down, and it doesn't shatter. It explodes where it lies when its minute is over."}
	case srd521.TakeGlobe:
		if g.By != uuid.Nil {
			return []string{"You take the globe back from " + g.ByName + "."}
		}
		return []string{"You pick the globe up."}
	}
	if p.Area == nil {
		return nil
	}
	who := "You throw the globe up to 40 feet"
	switch {
	case g.Ordered:
		who = g.ByName + " throws the globe up to 40 feet on its next turn, as its action"
	case g.By != caster:
		who = g.ByName + " throws the globe up to 40 feet"
	}
	out := []string{who + ". It shatters where it lands, and " + globeBlast(g.Globe.DC, g.Globe.SlotLevel) + ". Around that place: " + p.Area.Names() + "."}
	if water := p.Area.waterOption(); water != "" {
		out = append(out, water)
	}
	if bonus := srd521.EmpoweredEvocationBonus(sheet, p.Spell); bonus > 0 {
		out = append(out, fmt.Sprintf("Empowered Evocation: add %d to the damage roll.", bonus))
	}
	return out
}

// quietGlobe reports a use of the globe that asks nothing about the scene.
func quietGlobe(choice string) bool {
	return choice == srd521.HoldGlobe || choice == srd521.DropGlobe || choice == srd521.TakeGlobe
}

// globeThrow asks who is around the place the globe is thrown to. The answer changes
// nothing until somebody throws it.
func (b *sceneBuilder) globeThrow(spell srd521.CohortSpell) (*SceneForm, error) {
	globe := liveGlobe(b.build.Casting, b.now)
	if globe == nil || b.left(globe) {
		return nil, nil
	}
	holder, feet, err := b.carrier(globe)
	if err != nil || holder.ID == uuid.Nil {
		return nil, err
	}
	now, ok := readAreaMove(b.pc.Stats, b.pc.CurrentLocationID, b.enc, spell, &srd521.AreaCast{CastID: globe.CastID, SlotLevel: globe.SlotLevel})
	// The globe flies from its holder, and distances are measured from the caster.
	spell.RangeFeet = min(spell.RangeFeet, max(0, feet)+srd521.GlobeThrowFeet)
	form, err := b.area(spell, globe.SlotLevel)
	if err != nil || form == nil {
		return nil, err
	}
	who := "You throw"
	if holder.ID != b.pc.ID {
		who = holder.Name + " throws"
	}
	form.Needed, form.Title = !ok, "Where the globe shatters"
	form.Help = who + " the globe of your Freezing Sphere up to 40 feet. It explodes where it lands, on every creature within 60 feet of that place. Edda keeps no map, so say who is that near."
	var there []SceneOption
	for i, f := range form.Fields {
		switch f.ID {
		case fieldInside:
			there, form.Fields[i].Value = f.Options, idStrings(now.Area.Creatures)
		case fieldWater:
			form.Fields[i].Value = []string{yesOr(now.Area.Water)}
		case fieldSwimming:
			form.Fields[i].Value = idStrings(now.Area.Swimming)
		}
	}
	keepOffered(form.Fields)
	area := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		out, err := area(v)
		if err != nil {
			return nil, err
		}
		areas, ok := out.Facts[spellAreasKey].(map[string]json.RawMessage)
		if !ok {
			return nil, errors.New(unresolvedArea)
		}
		out.Facts = map[string]any{areaMoveKey: b.fact(areaMoveProfile, map[string]any{"cast_id": globe.CastID, "area": areas[spell.ID]})}
		out.Text = "The GM ruled on where the globe of your Freezing Sphere can shatter: " + areaNames(there, v.ids(fieldInside), "stand") + " within 60 feet of that place."
		if v.one(fieldWater) == yes {
			out.Text += waterText(there, AreaRuling{Swimming: slices.DeleteFunc(v.ids(fieldSwimming), func(id uuid.UUID) bool { return !slices.Contains(v.ids(fieldInside), id) })})
		}
		return out, nil
	}
	return form, nil
}

// readGlobeNear is the ruling on who is near the globe of cast.
func readGlobeNear(stats []byte, location *uuid.UUID, cast string) ([]uuid.UUID, bool) {
	var stored struct {
		Near *struct {
			Profile   string      `json:"profile"`
			Location  uuid.UUID   `json:"location_id"`
			Cast      string      `json:"cast_id"`
			Creatures []uuid.UUID `json:"creature_ids"`
		} `json:"srd521_globe_near"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil {
		return nil, false
	}
	n := stored.Near
	if n == nil || n.Profile != globeNearProfile || n.Location != *location || n.Cast != cast {
		return nil, false
	}
	return n.Creatures, true
}

// strayGlobe is the live globe in this place that its caster doesn't hold, or nil.
func (b *sceneBuilder) strayGlobe() *srd521.HeldGlobe {
	globe := liveGlobe(b.build.Casting, b.now)
	if globe == nil || globe.Holder == b.pc.ID.String() || b.left(globe) {
		return nil
	}
	return globe
}

// globeNear asks who is near a globe that its caster gave away or set down.
func (b *sceneBuilder) globeNear() (*SceneForm, error) {
	globe := b.strayGlobe()
	if globe == nil {
		return nil, nil
	}
	_, options, _, err := b.creatures(anywhereFeet)
	if err != nil {
		return nil, err
	}
	near, _ := readGlobeNear(b.pc.Stats, b.pc.CurrentLocationID, globe.CastID)
	where := "It lies where you set it down."
	if globe.Holder != "" {
		where = globe.Name + " has it."
	}
	form := &SceneForm{Title: "Who is near the globe now",
		Help:   "The globe of your Freezing Sphere explodes when its minute is over, on every creature within 60 feet of it. " + where + " Edda keeps no map, so say who is that near.",
		Fields: []SceneField{{ID: fieldInside, Label: "Creatures within 60 feet of the globe", Kind: SceneMany, Options: options, Value: idStrings(near)}}}
	return b.settle(form, globeNearKey, "The GM ruled on who is near the globe of your Freezing Sphere.", func(stats []byte) bool {
		_, ok := readGlobeNear(stats, b.pc.CurrentLocationID, globe.CastID)
		return !ok
	}, func(v SceneAnswers) (any, error) {
		return b.fact(globeNearProfile, map[string]any{"cast_id": globe.CastID, "creature_ids": v.ids(fieldInside)}), nil
	}), nil
}

// GlobeVictims are the creatures within 60 feet of a globe whose minute is over. They are
// the ones the GM named, or else the ones known to be that near its caster. A creature
// without a stat block is left to the storyteller. here is false when the caster went away
// from the globe.
func GlobeVictims(ctx context.Context, database statedb.DBTX, campaignID, caster uuid.UUID, globe srd521.HeldGlobe, enc *combat.Encounter) (ids []uuid.UUID, here bool, err error) {
	queries := statedb.New(database)
	campaign, err := queries.GetCampaignByID(ctx, db.ToPgUUID(campaignID))
	if err != nil {
		return nil, false, err
	}
	row, err := queries.GetPlayerCharacterByID(ctx, db.ToPgUUID(caster))
	if err != nil {
		return nil, false, err
	}
	pc := playerCharacterToDomain(row)
	b, err := newSceneBuilder(ctx, database, campaignToDomain(campaign), pc, true)
	if err != nil || b == nil {
		return nil, false, err
	}
	b.enc = enc
	if b.left(&globe) {
		return nil, false, nil
	}
	known, _, feet, err := b.creatures(anywhereFeet)
	if err != nil {
		return nil, false, err
	}
	near, ruled := readGlobeNear(pc.Stats, pc.CurrentLocationID, globe.CastID)
	ruled = ruled && globe.Holder != pc.ID.String()
	for _, t := range known {
		d, ok := feet[t.ID]
		inside := ok && d <= 60
		if ruled {
			inside = slices.Contains(near, t.ID) || t.ID.String() == globe.Holder
		}
		if !inside {
			continue
		}
		if t.Kind == "creature" {
			if ok, err := attachDefense(ctx, database, campaignID, &t, true); err != nil {
				return nil, false, err
			} else if !ok {
				continue
			}
		}
		ids = append(ids, t.ID)
	}
	return ids, true, nil
}

// ForgetGlobeRulings takes what was ruled about a globe out of its caster's stats, once
// somebody else has it or it is gone.
func ForgetGlobeRulings(ctx context.Context, database statedb.DBTX, campaign, caster uuid.UUID) error {
	_, err := database.Exec(ctx, `UPDATE player_characters SET stats=stats-'`+areaMoveKey+`'-'`+globeNearKey+`' WHERE campaign_id=$1 AND id=$2`, campaign, caster)
	return err
}
