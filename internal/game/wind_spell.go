package game

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

func init() {
	cohortRules[srd521.GustOfWindSpell] = "A Line of strong wind 60 feet long and 10 feet wide blasts from you while you concentrate, up to 1 minute. Each creature in it makes a Strength saving throw or is pushed 15 feet away from you. A creature that ends its turn in the Line saves again, and moving closer to you there costs 2 feet of movement for every foot. The wind disperses gas and vapor and puts out candles and other unprotected flames; a protected flame, such as a lantern's, has a 50 percent chance to go out. On your later turns a Bonus Action turns the wind in another direction: gust-of-wind:turn-gust."
	cohortEncounterSpells = append(cohortEncounterSpells, srd521.GustOfWindSpell)
}

const (
	// gustTurnKey, in the caster's stats, says who is in the Line once the wind turns.
	gustTurnKey     = "srd521_gust_turn"
	gustTurnProfile = "srd521-gust-turn-v1"

	fieldFlames = "protected_flames"
	// mostFlames is the largest number of protected flames that a ruling can state.
	mostFlames = 20
)

// gustTurned is the ruled Line of a Gust of Wind that is about to turn.
type gustTurned struct {
	Profile  string     `json:"profile"`
	Location uuid.UUID  `json:"location_id"`
	Cast     string     `json:"cast_id"`
	Area     AreaRuling `json:"area"`
}

// liveGust is the caster's Gust of Wind that blows at now, or nil.
func liveGust(casting *srd521.CastingBuild, now int) *srd521.AreaCast {
	if casting == nil || casting.SpellCohort == nil {
		return nil
	}
	c, a := casting.Concentration, casting.SpellCohort.Area
	if c == nil || c.Spell != srd521.GustOfWindSpell || c.StartedAt > now || c.ExpiresAt <= now || a == nil || a.CastID != c.ID {
		return nil
	}
	return a
}

// readGustTurn is the ruled Line that the wind of cast turns to, while everyone still
// stands where they stood.
func readGustTurn(stats []byte, location *uuid.UUID, enc *combat.Encounter, cast *srd521.AreaCast) (AreaRuling, bool) {
	var stored struct {
		Turned *gustTurned `json:"srd521_gust_turn"`
	}
	if location == nil || json.Unmarshal(stats, &stored) != nil {
		return AreaRuling{}, false
	}
	t := stored.Turned
	if t == nil || t.Profile != gustTurnProfile || t.Location != *location || t.Cast != cast.CastID {
		return AreaRuling{}, false
	}
	after, err := turnedStats(stats, t.Area)
	if err != nil {
		return AreaRuling{}, false
	}
	spell, _ := srd521.CohortSpellByID(srd521.GustOfWindSpell)
	r, ok := ReadAreaRuling(after, location, spell, cast.SlotLevel)
	return r, ok && r.Stands(location, enc)
}

// turnedStats are the caster's stats with another Line for its Gust of Wind.
func turnedStats(stats []byte, r AreaRuling) ([]byte, error) {
	areas, err := withStored(stats, spellAreasKey, srd521.GustOfWindSpell, r)
	if err != nil {
		return nil, err
	}
	return withFacts(stats, map[string]any{spellAreasKey: areas})
}

// TurnGust makes the ruled Line the one that the caster's Gust of Wind blows along now.
func TurnGust(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, r AreaRuling) error {
	areas, err := withStored(pc.Stats, spellAreasKey, srd521.GustOfWindSpell, r)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(areas)
	if err != nil {
		return err
	}
	_, err = database.Exec(ctx, `UPDATE player_characters SET stats=jsonb_set(stats-'`+gustTurnKey+`','{`+spellAreasKey+`}',$1::jsonb),updated_at=clock_timestamp() WHERE id=$2 AND campaign_id=$3`, raw, pc.ID, campaign)
	return err
}

// prepareGustTurn resolves the Line that a live Gust of Wind turns to.
func prepareGustTurn(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, casting *srd521.CastingBuild, now int, lock bool) (string, error) {
	cast := liveGust(casting, now)
	if cast == nil {
		return "You have no live Gust of Wind.", nil
	}
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	if enc != nil && enc.Status == "active" && enc.Zone != nil && enc.Zone.CastID == cast.CastID && enc.Zone.Round == enc.Round && enc.Zone.Turn == enc.Turn {
		return "You can turn the wind on your later turns, not on the turn you cast the spell.", nil
	}
	ruling, ok := readGustTurn(pc.Stats, pc.CurrentLocationID, enc, cast)
	if !ok {
		return "The GM has to say who stands in the Line once the wind has turned.", nil
	}
	area, reason, err := resolveArea(ctx, database, campaign, pc, plan.Spell, ruling, enc, false, lock)
	if err != nil || area == nil {
		return reason, err
	}
	plan.Area = area
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "area", Name: "The wind: " + area.Names(), Raw: pc.Stats}}
	return "", nil
}

// gustFlames adds the question about the protected flames in the Line.
func gustFlames(form *SceneForm, r AreaRuling) {
	f := SceneField{ID: fieldFlames, Label: "Lanterns and other protected flames in the Line (each has a 50 percent chance to go out)", Kind: SceneNumber, Max: mostFlames, Value: []string{"0"}}
	if r.Flames != nil {
		f.Value = []string{strconv.Itoa(*r.Flames)}
	}
	form.Fields = append(form.Fields, f)
}

// gustTurn asks who stands in the Line of a live Gust of Wind once it blows in another
// direction. The answer changes nothing until the caster turns the wind.
func (b *sceneBuilder) gustTurn(spell srd521.CohortSpell) (*SceneForm, error) {
	cast := liveGust(b.build.Casting, b.now)
	if cast == nil {
		return nil, nil
	}
	now, ok := readGustTurn(b.pc.Stats, b.pc.CurrentLocationID, b.enc, cast)
	form, err := b.area(spell, cast.SlotLevel)
	if err != nil || form == nil {
		return form, err
	}
	line, _ := spell.Area()
	form.Needed, form.Title = !ok, "Who is in the Line once the wind turns"
	form.Help = "Your Gust of Wind turns in another direction and blows along " + areaText(spell, line, srd521.GustFeet) + ". Edda keeps no map, so say who stands in the Line then."
	gustFlames(form, now)
	var there []SceneOption
	for i, f := range form.Fields {
		if f.ID == fieldInside {
			there, form.Fields[i].Value = f.Options, idStrings(now.Creatures)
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
		out.Facts = map[string]any{gustTurnKey: b.fact(gustTurnProfile, map[string]any{"cast_id": cast.CastID, "area": areas[spell.ID]})}
		out.Text = "The GM ruled on the Line that your Gust of Wind can turn to: " + areaNames(there, v.ids(fieldInside), "stand") + " in it."
		return out, nil
	}
	return form, nil
}
