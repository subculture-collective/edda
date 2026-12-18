package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const WeatherTool = "gm_scene_precipitation"
const FlameExposureKey = "srd521_flame_exposure"

type ScenePrecipitation struct {
	ID       uuid.UUID `json:"id"`
	Location uuid.UUID `json:"location_id"`
	Mode     string    `json:"mode"`
}

func ReadScenePrecipitation(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, location *uuid.UUID) (*ScenePrecipitation, error) {
	if location == nil {
		return nil, nil
	}
	var raw []byte
	err := db.QueryRow(ctx, `SELECT tool_calls->0->'Arguments' FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'=$2 AND tool_calls->0->'Arguments'->>'location_id'=$3 ORDER BY turn_number DESC LIMIT 1`, campaign, WeatherTool, location.String()).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var w ScenePrecipitation
	if !exactFields(raw, "id", "location_id", "mode") || json.Unmarshal(raw, &w) != nil || w.ID == uuid.Nil || w.Location != *location || !srd521.HeavyPrecipitation(w.Mode) && w.Mode != srd521.ClearPrecipitation {
		return nil, fmt.Errorf("unreadable whole-scene precipitation")
	}
	return &w, nil
}
func (w *ScenePrecipitation) Heavy() bool { return w != nil && srd521.HeavyPrecipitation(w.Mode) }

type FlameExposure struct {
	ID         uuid.UUID `json:"id"`
	Object     uuid.UUID `json:"object_id"`
	Location   uuid.UUID `json:"location_id"`
	OriginCast uuid.UUID `json:"origin_cast"`
	Profile    string    `json:"profile_revision"`
	Mode       string    `json:"mode"`
}

func FlameProfile(o *ObjectFacts) string {
	if o == nil {
		return ""
	}
	raw, err := json.Marshal(o)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("flame-profile-v1:%x", sha256.Sum256(raw))
}
func ReadFlameExposure(raw []byte, id, location uuid.UUID, profile string) (*FlameExposure, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var r FlameExposure
	if !exactFields(raw, "id", "object_id", "location_id", "origin_cast", "profile_revision", "mode") || json.Unmarshal(raw, &r) != nil || r.ID == uuid.Nil || r.OriginCast == uuid.Nil || r.Object != id || r.Location != location || r.Profile == "" || (r.Mode != "open" && r.Mode != "protected") {
		return nil, fmt.Errorf("unreadable flame exposure")
	}
	if r.Profile != profile {
		return nil, nil
	}
	return &r, nil
}

type FlameChoice struct {
	ID       uuid.UUID      `json:"id"`
	Name     string         `json:"name"`
	Mode     string         `json:"mode,omitempty"`
	Cast     uuid.UUID      `json:"-"`
	Profile  string         `json:"-"`
	Stamp    string         `json:"-"`
	Exposure *FlameExposure `json:"-"`
}

// ReadFlameChoices uses the actual completed target-specific ignition owner.
func ReadFlameChoices(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]FlameChoice, error) {
	objects, err := ReadBurningObjects(ctx, db, c, pc, lock)
	if err != nil {
		return nil, err
	}
	out := []FlameChoice{}
	for _, o := range objects {
		var raw []byte
		if err := db.QueryRow(ctx, `SELECT properties->'srd521_flame_exposure' FROM npcs WHERE id=$1 AND campaign_id=$2`, o.ID, c.ID).Scan(&raw); err != nil {
			return nil, err
		}
		r, err := ReadFlameExposure(raw, o.ID, *pc.CurrentLocationID, o.Profile)
		if err != nil {
			return nil, err
		}
		if r != nil {
			valid, err := ValidIgnitionSource(ctx, db, c.ID, o.ID, r.OriginCast)
			if err != nil {
				return nil, err
			}
			if !valid {
				r = nil
			}
		}
		f := FlameChoice{ID: o.ID, Name: o.Name, Cast: o.Cast, Profile: o.Profile, Stamp: o.Stamp, Exposure: r}
		if r != nil {
			f.Mode = r.Mode
		}
		out = append(out, f)
	}
	return out, nil
}

// RainFlames returns the explicitly classified currently burning open objects.
// Whole-scene rain refuses if *any* actual flame is not known/classified,
// without disclosing its identity. Creature fire needs its own future exposure
// owner, so it too prevents an overbroad claim.
func RainFlames(ctx context.Context, db statedb.DBTX, campaign, location uuid.UUID, known []FlameChoice, lock bool) ([]FlameChoice, bool, error) {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE"
	}
	rows, err := db.Query(ctx, `SELECT id FROM npcs WHERE campaign_id=$1 AND location_id=$2 AND properties ? 'srd521_burning' ORDER BY id`+suffix, campaign, location)
	if err != nil {
		return nil, false, err
	}
	var open []FlameChoice
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, false, err
		}
		found := false
		for _, k := range known {
			if k.ID == id && k.Exposure != nil {
				found = true
				if k.Mode == "open" {
					open = append(open, k)
				}
				break
			}
		}
		if !found {
			rows.Close()
			return nil, false, nil
		}
	}
	e := rows.Err()
	rows.Close()
	if e != nil {
		return nil, false, e
	}
	var creatureFire bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM player_characters WHERE campaign_id=$1 AND current_location_id=$2 AND stats ? 'srd521_burning_hazard')`, campaign, location).Scan(&creatureFire); err != nil {
		return nil, false, err
	}
	return open, !creatureFire, nil
}

// RainIgnition checks the same physical classification when a later spell
// would ignite an object. The source was established by its prior actual
// ignition, and the current profile/location must still match.
func RainIgnition(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, target CohortTarget) (known, open bool, revision any, err error) {
	if target.Object == nil || !target.Object.Ignites() {
		return true, false, nil, nil
	}
	w, err := ReadScenePrecipitation(ctx, db, campaign, &target.Object.Location)
	if err != nil {
		return false, false, nil, err
	}
	if w == nil || w.Mode != srd521.HeavyRain {
		return true, false, w, nil
	}
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT properties->'srd521_flame_exposure' FROM npcs WHERE id=$1 AND campaign_id=$2 AND location_id=$3`, target.ID, campaign, target.Object.Location).Scan(&raw); err != nil {
		return false, false, nil, err
	}
	r, err := ReadFlameExposure(raw, target.ID, target.Object.Location, FlameProfile(target.Object))
	if err != nil {
		return false, false, nil, err
	}
	if r == nil {
		return false, false, w, nil
	}
	valid, err := ValidIgnitionSource(ctx, db, campaign, target.ID, r.OriginCast)
	if err != nil {
		return false, false, nil, err
	}
	if !valid {
		return false, false, w, nil
	}
	return true, r.Mode == "open", []any{w, r}, nil
}

type WeatherDeclaration struct {
	Actor      uuid.UUID `json:"actor_id"`
	Location   uuid.UUID `json:"location_id"`
	Revision   string    `json:"revision"`
	Mode       string    `json:"mode"`
	WholeScene *bool     `json:"whole_scene"`
	Object     uuid.UUID `json:"object_id,omitempty"`
}

func (d WeatherDeclaration) Validate() error {
	if d.Actor == uuid.Nil || d.Location == uuid.Nil || d.Revision == "" {
		return fmt.Errorf("Choose a current actor and scene.")
	}
	if d.Object != uuid.Nil {
		if d.WholeScene != nil || (d.Mode != "open" && d.Mode != "protected") {
			return fmt.Errorf("Declare the known flame's actual open or protected state.")
		}
	} else if d.WholeScene == nil || !*d.WholeScene || (!srd521.HeavyPrecipitation(d.Mode) && d.Mode != srd521.ClearPrecipitation) {
		return fmt.Errorf("Explicitly adjudicate known precipitation for the whole scene.")
	}
	return nil
}
func WeatherRevision(pc domain.PlayerCharacter, enc *combat.Encounter, w *ScenePrecipitation, flames []FlameChoice, rainReady bool) string {
	if pc.CurrentLocationID == nil || pc.Status != "active" || pc.HP <= 0 {
		return ""
	}
	if enc != nil && enc.Status == "active" && (!enc.Active().Player || enc.Active().ID != pc.ID || enc.AlertSwap || enc.Reaction == nil || enc.Reaction.Pending != nil) {
		return ""
	}
	facts := []any{pc, enc, w, rainReady}
	for _, f := range flames {
		facts = append(facts, []any{f.ID, f.Cast, f.Profile, f.Stamp, f.Exposure})
	}
	raw, err := json.Marshal(facts)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("weather-ruling-v1:%x", sha256.Sum256(raw))
}

func (w *ScenePrecipitation) CheckMode() string {
	if w.Heavy() {
		return w.Mode
	}
	return ""
}
func BindEncounterWeather(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, enc *combat.Encounter) error {
	if enc == nil || enc.Status != "active" {
		return nil
	}
	for _, a := range enc.Actors {
		if !a.Player {
			continue
		}
		var location *uuid.UUID
		if err := db.QueryRow(ctx, `SELECT current_location_id FROM player_characters WHERE id=$1 AND campaign_id=$2`, a.ID, campaign).Scan(&location); err != nil {
			return err
		}
		w, err := ReadScenePrecipitation(ctx, db, campaign, location)
		if err != nil {
			return err
		}
		enc.SceneWeather = w.CheckMode()
		break
	}
	return nil
}
