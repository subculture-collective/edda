package game

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func init() {
	cohortRules[srd521.FlamingSphereSpell] = "A 5-foot-diameter sphere of fire appears in an unoccupied space on the ground within 60 feet while you concentrate, up to 1 minute. A creature that ends its turn within 5 feet of it makes a Dexterity saving throw, taking 2d6 Fire damage, or half on a success; +1d6 for each slot level above 2. A Bonus Action rolls the sphere up to 30 feet, over barriers up to 5 feet tall and pits up to 10 feet wide: flaming-sphere:sphere-roll. If it rolls into a creature's space, that creature saves at once and the sphere stops there. It sheds Bright Light for 20 feet and Dim Light for 20 feet more, and sets fire to flammable objects that nobody wears or carries when it touches them."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.FlamingSphereSpell)
}

const (
	// areaMoveKey, in the caster's stats, says who is in a live area once it has moved.
	areaMoveKey     = "srd521_area_move"
	areaMoveProfile = "srd521-area-move-v1"

	fieldRammed = "rammed"
	fieldBright = "bright"
	fieldDim    = "dim"
)

// movedArea is the ruled area of a live spell that is about to move. Rammed is the creature
// whose space a Flaming Sphere rolls into.
type movedArea struct {
	Profile  string     `json:"profile"`
	Location uuid.UUID  `json:"location_id"`
	Cast     string     `json:"cast_id"`
	Area     AreaRuling `json:"area"`
	Rammed   *uuid.UUID `json:"rammed_id,omitempty"`
}

// liveAreaCast is the caster's live area of a spell at now, or nil.
func liveAreaCast(casting *srd521.CastingBuild, spell string, now int) *srd521.AreaCast {
	if casting == nil || casting.SpellCohort == nil {
		return nil
	}
	c, a := casting.Concentration, casting.SpellCohort.Area
	if c == nil || c.Spell != spell || c.StartedAt > now || c.ExpiresAt <= now || a == nil || a.CastID != c.ID {
		return nil
	}
	return a
}

// readAreaMove is the ruled area that the live cast moves to, while everyone still stands
// where they stood.
func readAreaMove(stats []byte, location *uuid.UUID, enc *combat.Encounter, spell srd521.CohortSpell, cast *srd521.AreaCast) (movedArea, bool) {
	var stored struct {
		Moved *movedArea `json:"srd521_area_move"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil {
		return movedArea{}, false
	}
	m := stored.Moved
	if m == nil || m.Profile != areaMoveProfile || m.Location != *location || m.Cast != cast.CastID {
		return movedArea{}, false
	}
	after, err := movedStats(stats, spell.ID, m.Area)
	if err != nil {
		return movedArea{}, false
	}
	r, ok := ReadAreaRuling(after, location, spell, cast.SlotLevel)
	if m.Rammed != nil && !slices.Contains(r.Creatures, *m.Rammed) {
		return movedArea{}, false
	}
	m.Area = r
	return *m, ok && r.Stands(location, enc)
}

// movedStats are the caster's stats with another area for one of its spells.
func movedStats(stats []byte, spell string, r AreaRuling) ([]byte, error) {
	areas, err := withStored(stats, spellAreasKey, spell, r)
	if err != nil {
		return nil, err
	}
	return withFacts(stats, map[string]any{spellAreasKey: areas})
}

// MoveArea makes the ruled area the one that the caster's live spell fills now.
func MoveArea(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, spell string, r AreaRuling) error {
	areas, err := withStored(pc.Stats, spellAreasKey, spell, r)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(areas)
	if err != nil {
		return err
	}
	_, err = database.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats-'`+areaMoveKey+`','{`+spellAreasKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, pc.ID, campaign)
	return err
}

// prepareAreaMove resolves the area that a live spell moves to, and who saves at once
// because it moved onto them.
func prepareAreaMove(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int, lock bool) (string, error) {
	spell := plan.Spell
	move, _ := srd521.AreaMoveOf(spell.ID)
	cast := liveAreaCast(casting, spell.ID, now)
	if cast == nil {
		return "You have no live " + spell.Label + ".", nil
	}
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	var zone *combat.SpellZone
	if enc != nil && enc.Status == "active" && enc.Zone != nil && enc.Zone.CastID == cast.CastID {
		zone = enc.Zone
	}
	if move.Casting == "" && enc != nil && enc.Status == "active" {
		switch {
		case enc.Active().ID != pc.ID || enc.Budget.Moved == 0:
			return "You can " + move.Does + " when you move on your turn: move first.", nil
		case zone != nil && zone.PackMoved == enc.TurnKey():
			return "You can " + move.Does + " only once on each of your turns.", nil
		}
	}
	if move.Later && zone != nil && zone.Round == enc.Round && zone.Turn == enc.Turn {
		return "You can " + move.Does + " on your later turns, not on the turn you cast the spell.", nil
	}
	pack := spell.ID == srd521.ConjureAnimalsSpell
	if pack {
		conditions, err := casterConditions(ctx, database, campaign, pc)
		if err != nil {
			return "", err
		}
		if conditions.Has(srd521.ConditionBlinded) {
			return packUnseen, nil
		}
	}
	moved, ok := readAreaMove(pc.Stats, pc.CurrentLocationID, enc, spell, cast)
	if !ok {
		return moveUnruled(spell.ID), nil
	}
	area, reason, err := resolveArea(ctx, database, campaign, pc, spell, moved.Area, enc, false, lock)
	if err != nil || area == nil {
		return reason, err
	}
	plan.Area, plan.RepeatSlot = area, cast.SlotLevel
	before, _ := ReadAreaRuling(pc.Stats, pc.CurrentLocationID, spell, cast.SlotLevel)
	for _, t := range area.Creatures {
		// Whoever has made this save on this turn makes no other.
		caught := move.Catches && !slices.Contains(before.Creatures, t.ID) && (zone == nil || zone.Saved[t.ID.String()] != enc.TurnKey())
		if !caught && (moved.Rammed == nil || t.ID != *moved.Rammed) {
			continue
		}
		if pack && zone != nil && (slices.Contains(zone.Spared, t.ID) || enc.IsAlly(t.ID) || enc.Unseen(t.ID)) {
			continue
		}
		if t.Kind == "creature" {
			if ok, err := attachDefense(ctx, database, campaign.ID, &t, lock); err != nil {
				return "", err
			} else if !ok {
				return unresolvedArea, nil
			}
		}
		plan.Struck = append(plan.Struck, t)
	}
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "area", Name: moveTarget(spell.ID) + area.Names(), Raw: pc.Stats}}
	return "", nil
}

// moveUnruled says what a move still needs to know.
func moveUnruled(spell string) string {
	switch spell {
	case srd521.GustOfWindSpell:
		return "The GM has to say who stands in the Line once the wind has turned."
	case srd521.FlamingSphereSpell:
		return "The GM has to say who is near the sphere once it has rolled."
	case srd521.ConjureCelestialSpell:
		return "The GM has to say who stands in the pillar once it has moved."
	case srd521.ConjureAnimalsSpell:
		return "The GM has to say who is near the pack once it has moved."
	}
	return "The GM has to say who stands in the beam once it has moved."
}

// moveTarget names the area that moved, before the list of what is in it.
func moveTarget(spell string) string {
	switch spell {
	case srd521.GustOfWindSpell:
		return "The wind: "
	case srd521.FlamingSphereSpell:
		return "The sphere, near: "
	case srd521.ConjureCelestialSpell:
		return "The pillar: "
	case srd521.ConjureAnimalsSpell:
		return "The pack, near: "
	}
	return "The beam: "
}

// moveOption is the preview's line about a move.
func (p *CohortPlan) moveOption() string {
	out := "In the beam then: "
	switch p.Spell.ID {
	case srd521.GustOfWindSpell:
		return "In the Line: " + p.Area.Names() + "."
	case srd521.FlamingSphereSpell:
		out = "Within 5 feet of the sphere then: "
	case srd521.ConjureCelestialSpell:
		out = "In the pillar then: "
	case srd521.ConjureAnimalsSpell:
		out = "Within 10 feet of the pack then: "
	}
	out += p.Area.Names() + "."
	if len(p.Struck) == 0 {
		return out
	}
	var names []string
	for _, t := range p.Struck {
		names = append(names, t.Name)
	}
	if p.Spell.ID == srd521.FlamingSphereSpell {
		return out + " It rolls into " + names[0] + ", who saves at once, and stops there."
	}
	if p.Spell.ID == srd521.ConjureCelestialSpell {
		return out + " It moves onto " + joinNames(names) + ". " + lightsText(p.Area.Ruling, p.Struck)
	}
	if p.Spell.ID == srd521.ConjureAnimalsSpell {
		return out + " It comes near " + joinNames(names) + ", and each saves at once."
	}
	return out + " It moves onto " + joinNames(names) + ", and each saves at once."
}

// areaMove asks who is in a live area once it has moved. The answer changes nothing until
// the caster moves it.
func (b *sceneBuilder) areaMove(spell srd521.CohortSpell) (*SceneForm, error) {
	cast := liveAreaCast(b.build.Casting, spell.ID, b.now)
	if cast == nil {
		return nil, nil
	}
	now, ok := readAreaMove(b.pc.Stats, b.pc.CurrentLocationID, b.enc, spell, cast)
	form, err := b.area(spell, cast.SlotLevel)
	if err != nil || form == nil {
		return form, err
	}
	form.Needed = !ok
	said := ""
	switch spell.ID {
	case srd521.GustOfWindSpell:
		line, _ := spell.Area()
		form.Title = "Who is in the Line once the wind turns"
		form.Help = "Your Gust of Wind turns in another direction and blows along " + areaText(spell, line, srd521.GustFeet) + ". Edda keeps no map, so say who stands in the Line then."
		said = "The GM ruled on the Line that your Gust of Wind can turn to: "
		gustFlames(form, now.Area)
	case srd521.FlamingSphereSpell:
		form.Title = "Where the Flaming Sphere rolls"
		form.Help = "The sphere rolls up to 30 feet along the ground, over barriers up to 5 feet tall and pits up to 10 feet wide. It stops at the first creature whose space it enters. Edda keeps no map, so say who is near the sphere then."
		said = "The GM ruled on where your Flaming Sphere can roll to: "
	case srd521.ConjureCelestialSpell:
		form.Title = "Who is in the pillar once it moves"
		form.Help = "When you move on your turn, your pillar of light moves up to 30 feet, and a light shines at once on each creature that it moves onto. The pillar is a Cylinder with a 10-foot radius. Edda keeps no map, so say who stands in it then. The lights shine only on creatures that you can see, so leave out the others."
		said = "The GM ruled on where your pillar of light can move to: "
	case srd521.ConjureAnimalsSpell:
		form.Title = "Who is near the spectral pack once it moves"
		form.Help = "When you move on your turn, your spectral pack moves up to 30 feet to an unoccupied space that you can see. A creature that it comes within 10 feet of saves at once. Edda keeps no map, so say who is that near it then."
		said = "The GM ruled on where your spectral pack can move to: "
	default:
		form.Title = "Who is in the beam once it moves"
		form.Help = "Your Moonbeam moves up to 60 feet, and a creature that it moves onto saves at once. The beam is a Cylinder with a 5-foot radius. Edda keeps no map, so say who stands in it then."
		said = "The GM ruled on where your Moonbeam can move to: "
	}
	var there []SceneOption
	for i, f := range form.Fields {
		switch f.ID {
		case fieldInside:
			there, form.Fields[i].Value = f.Options, idStrings(now.Area.Creatures)
		case fieldObjects:
			form.Fields[i].Value = idStrings(now.Area.Objects)
		case fieldBright:
			form.Fields[i].Value = idStrings(now.Area.Bright)
		case fieldDim:
			form.Fields[i].Value = idStrings(now.Area.Dim)
		case fieldBeside:
			form.Fields[i].Value = []string{yesOr(now.Area.Beside)}
		case fieldHealed:
			if ok {
				form.Fields[i].Value = idStrings(now.Area.Healed)
			}
		}
	}
	move, _ := srd521.AreaMoveOf(spell.ID)
	if move.Rams {
		f := SceneField{ID: fieldRammed, Label: "The creature whose space it rolls into, if any (it saves at once)", Kind: SceneOne, Optional: true}
		f.Options = slices.DeleteFunc(slices.Clone(there), func(o SceneOption) bool { return o.ID == b.pc.ID.String() })
		if now.Rammed != nil {
			f.Value = []string{now.Rammed.String()}
		}
		if len(f.Options) > 0 {
			form.Fields = append([]SceneField{f}, form.Fields...)
		}
	}
	keepOffered(form.Fields)
	area := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		var rammed *uuid.UUID
		if id, err := uuid.Parse(v.one(fieldRammed)); err == nil {
			rammed = &id
			// Whoever it rolls into is beside it.
			if !slices.Contains(v[fieldInside], id.String()) {
				v[fieldInside] = append(slices.Clone(v[fieldInside]), id.String())
			}
		}
		out, err := area(v)
		if err != nil {
			return nil, err
		}
		areas, ok := out.Facts[spellAreasKey].(map[string]json.RawMessage)
		if !ok {
			return nil, errors.New(unresolvedArea)
		}
		fact := map[string]any{"cast_id": cast.CastID, "area": areas[spell.ID]}
		where := "in it"
		if move.Rams {
			where = "within 5 feet of it"
		} else if spell.ID == srd521.ConjureAnimalsSpell {
			where = "within 10 feet of it" + besideText(v.one(fieldBeside) == yes)
		}
		text := said + areaNames(there, v.ids(fieldInside), "stand") + " " + where + "."
		if rammed != nil {
			fact["rammed_id"] = rammed
			text = strings.TrimSuffix(text, ".") + ", and it rolls into " + labelOf(there, *rammed) + "."
		}
		out.Facts, out.Text = map[string]any{areaMoveKey: b.fact(areaMoveProfile, fact)}, text
		return out, nil
	}
	return form, nil
}

// sphereLight adds the questions about a Flaming Sphere's light, which matters only where
// the scene isn't bright anyway.
func (b *sceneBuilder) sphereLight(form *SceneForm, creatures []SceneOption, r AreaRuling) {
	levels, _ := ReadSceneLight(b.pc.Stats, b.pc.CurrentLocationID)
	dark := false
	for _, level := range levels {
		dark = dark || level != combat.LightBright
	}
	if !dark {
		return
	}
	form.Fields = append(form.Fields,
		SceneField{ID: fieldBright, Label: "Creatures 5 to 20 feet from the sphere (its Bright Light)", Kind: SceneMany, Options: creatures, Value: idStrings(r.Bright)},
		SceneField{ID: fieldDim, Label: "Creatures 20 to 40 feet from the sphere (its Dim Light)", Kind: SceneMany, Options: creatures, Value: idStrings(r.Dim)})
}

// AreaLight is the light that the caster's own live area sheds on one creature's space, and
// the spell it comes from, or "".
func AreaLight(stats []byte, location *uuid.UUID, now int, id uuid.UUID) (level, spell string) {
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &env) != nil {
		return "", ""
	}
	for _, spell := range []string{srd521.FlamingSphereSpell, srd521.MoonbeamSpell, srd521.ConjureCelestialSpell} {
		cast := liveAreaCast(env.Build.Casting, spell, now)
		if cast == nil {
			continue
		}
		contract, _ := srd521.CohortSpellByID(spell)
		r, ok := ReadAreaRuling(stats, location, contract, cast.SlotLevel)
		inside := slices.Contains(r.Creatures, id)
		switch {
		case !ok:
		case spell == srd521.FlamingSphereSpell && (inside || slices.Contains(r.Bright, id)), spell == srd521.ConjureCelestialSpell && inside:
			return combat.LightBright, contract.Label
		case spell == srd521.FlamingSphereSpell && slices.Contains(r.Dim, id), spell == srd521.MoonbeamSpell && inside:
			return combat.LightDim, contract.Label
		}
	}
	return "", ""
}
