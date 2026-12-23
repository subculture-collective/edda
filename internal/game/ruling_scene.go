package game

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// RulingScene contains only the actor's scene and unambiguous known exits.
// No undeclared route facts or hidden destination names are returned.
type RulingScene struct {
	BullseyeRevision      string         `json:"bullseye_revision,omitempty"`
	BullseyeLanterns      []RulingExit   `json:"bullseye_lanterns,omitempty"`
	BullseyeTargets       []RulingExit   `json:"bullseye_targets,omitempty"`
	TinderboxFireRevision string         `json:"tinderbox_fire_revision,omitempty"`
	TinderboxFireChoices  []RulingExit   `json:"tinderbox_fire_choices,omitempty"`
	DimensionDoor         *DoorSceneView `json:"dimension_door,omitempty"`
	TravelMount           *MountPlan     `json:"travel_mount,omitempty"`
	OilSquareRevision     string         `json:"oil_square_revision,omitempty"`
	OilSquareID           *uuid.UUID     `json:"oil_square_id,omitempty"`
	OilSquareLit          bool           `json:"oil_square_lit,omitempty"`
	OilSquareChoices      []RulingExit   `json:"oil_square_choices,omitempty"`
	// LiveAreas are the caster's own lasting areas, for the owner to say who
	// stands in them now.
	LiveAreas               []SceneForm               `json:"live_areas,omitempty"`
	BetweenRevision         string                    `json:"between_revision,omitempty"`
	BetweenCreatures        []BetweenChoice           `json:"between_creatures,omitempty"`
	AltitudeRevision        string                    `json:"altitude_revision,omitempty"`
	Altitude                *AltitudeResidence        `json:"altitude_residence,omitempty"`
	AltitudeAcclimated      bool                      `json:"altitude_acclimated,omitempty"`
	AltitudeResidenceDays   int                       `json:"altitude_residence_days,omitempty"`
	SwimRevision            string                    `json:"swim_revision,omitempty"`
	SwimHistory             []srd521.DeepWaterReceipt `json:"swim_history,omitempty"`
	TravelRecord            *srd521.TravelDay         `json:"travel_record,omitempty"`
	Actor                   uuid.UUID                 `json:"actor_id"`
	Name                    string                    `json:"name"`
	Location                *uuid.UUID                `json:"location_id"`
	Party                   *TravelParty              `json:"travel_party,omitempty"`
	PartyChoices            []TravelPartyChoice       `json:"travel_party_choices,omitempty"`
	Exits                   []RulingExit              `json:"exits"`
	MovementRevision        string                    `json:"movement_revision,omitempty"`
	AirRevision             string                    `json:"air_revision,omitempty"`
	AirActiveTurn           bool                      `json:"air_active_turn,omitempty"`
	AirRecoveryAvailable    bool                      `json:"air_recovery_available,omitempty"`
	Air                     *SuffocationView          `json:"air,omitempty"`
	BurningRevision         string                    `json:"burning_revision,omitempty"`
	BurningObjects          []BurningObjectChoice     `json:"burning_objects,omitempty"`
	BurningActive           bool                      `json:"burning_active,omitempty"`
	BurningGroundAvailable  bool                      `json:"burning_ground_available,omitempty"`
	WeatherRevision         string                    `json:"weather_revision,omitempty"`
	WeatherMode             string                    `json:"weather_mode,omitempty"`
	WeatherFlames           []FlameChoice             `json:"weather_flames,omitempty"`
	RainReady               bool                      `json:"rain_ready,omitempty"`
	GroundRevision          string                    `json:"ground_revision,omitempty"`
	GroundMode              string                    `json:"ground_mode,omitempty"`
	IceRevision             string                    `json:"ice_revision,omitempty"`
	IceTracked              bool                      `json:"ice_tracked,omitempty"`
	IceOccupied             bool                      `json:"ice_occupied,omitempty"`
	Nutrition               *NutritionPlan            `json:"nutrition,omitempty"`
	SunburstOverlapRevision string                    `json:"sunburst_overlap_revision,omitempty"`
	SunburstDarknessSlot    int                       `json:"sunburst_darkness_slot,omitempty"`
	SpectralPackRevision    string                    `json:"spectral_pack_revision,omitempty"`
	SpectralPackCast        *uuid.UUID                `json:"spectral_pack_cast,omitempty"`
	SpectralPackCreatures   []RulingExit              `json:"spectral_pack_creatures,omitempty"`
	FlamingSphereRevision   string                    `json:"flaming_sphere_revision,omitempty"`
	FlamingSphereObjects    []RulingExit              `json:"flaming_sphere_objects,omitempty"`
	FlamingSphereTargets    []RulingExit              `json:"flaming_sphere_targets,omitempty"`
}
type RulingExit struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

func (s *RulingScene) LoadExits(ctx context.Context, db statedb.DBTX, campaign uuid.UUID) error {
	s.Exits = []RulingExit{}
	if s.Location == nil {
		return nil
	}
	rows, err := readTravelRoutes(ctx, db, campaign, *s.Location, false)
	if err != nil {
		return err
	}
	for i, r := range rows {
		if i > 0 && rows[i-1].ToID == r.ToID || i+1 < len(rows) && rows[i+1].ToID == r.ToID {
			continue
		}
		s.Exits = append(s.Exits, RulingExit{ID: r.ToID, Name: r.To})
	}
	return nil
}

type DoorDeclaration struct {
	Actor    uuid.UUID `json:"actor_id"`
	Location uuid.UUID `json:"location_id"`
	Name     string    `json:"name"`
	State    string    `json:"state"`
	Distance *int      `json:"distance_feet"`
	Hidden   *bool     `json:"hidden"`
	Locked   *bool     `json:"locked"`
}

func (d DoorDeclaration) Facts() (srd521.DoorFacts, error) {
	if d.Actor == uuid.Nil || d.Location == uuid.Nil || d.Name == "" || strings.TrimSpace(d.Name) != d.Name || utf8.RuneCountInString(d.Name) > 80 || strings.IndexFunc(d.Name, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return srd521.DoorFacts{}, errors.New("Choose an actor, scene and printable door name of 1–80 characters.")
	}
	raw, err := json.Marshal(srd521.DoorFacts{Profile: srd521.DoorFactsProfile, ActorID: d.Actor.String(), Hidden: d.Hidden, Locked: d.Locked, State: d.State, DistanceFeet: d.Distance})
	if err != nil {
		return srd521.DoorFacts{}, err
	}
	return srd521.ParseDoorFacts(raw)
}
