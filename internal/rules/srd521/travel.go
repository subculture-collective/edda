package srd521

import (
	"fmt"
	"slices"
)

// TravelHour is one explicitly confirmed travel segment of at most one hour
// along a known connected route with declared distance and terrain.
const TravelHour = "travel-hour"

// TravelRouteProfile marks server-owned route facts on a location connection.
const TravelRouteProfile = "travel-route-v1"

// Travel paces in step order, slowest first (SRD 5.2.1 p. 12).
const (
	PaceSlow   = "slow"
	PaceNormal = "normal"
	PaceFast   = "fast"
)

// TravelPaces lists the paces in step order, slowest first.
var TravelPaces = []string{PaceSlow, PaceNormal, PaceFast}

// travelMilesPerHour is the Hour column of the Travel Pace table (p. 12).
var travelMilesPerHour = map[string]int{PaceFast: 4, PaceNormal: 3, PaceSlow: 2}

// TravelScale records the printed distance columns independently. Do not
// multiply one column into another: 400 feet/minute is not 4 miles/hour.
const (
	TravelScaleMinute = "minute"
	TravelScaleHour   = "hour"
	TravelScaleDay    = "day"
)

var travelFeetPerMinute = map[string]int{PaceFast: 400, PaceNormal: 300, PaceSlow: 200}
var travelMilesPerDay = map[string]int{PaceFast: 30, PaceNormal: 24, PaceSlow: 18}

func TravelScaleDistance(pace, scale string) (feet, seconds int, ok bool) {
	if _, ok = travelMilesPerHour[pace]; !ok {
		return 0, 0, false
	}
	switch scale {
	case TravelScaleMinute:
		return travelFeetPerMinute[pace], 60, true
	case TravelScaleHour:
		return travelMilesPerHour[pace] * feetPerMile, 3600, true
	case TravelScaleDay:
		return travelMilesPerDay[pace] * feetPerMile, TravelDaySeconds, true
	default:
		return 0, 0, false
	}
}

type TravelPaceCheck struct {
	Skill string `json:"skill"`
	DC    int    `json:"dc"`
}

// travelPaceEffects is the game effect of each pace (p. 12).
var travelPaceEffects = map[string][]string{
	PaceFast:   {"Disadvantage on Wisdom (Perception or Survival) checks", "Disadvantage on Dexterity (Stealth) checks"},
	PaceNormal: {"Disadvantage on Dexterity (Stealth) checks"},
	PaceSlow:   {"Advantage on Wisdom (Perception or Survival) checks"},
}

// travelMaximumPace is the Maximum Pace column of the Travel Terrain table
// (p. 192). Waterborne travel uses a vehicle's speed and is not listed here.
var travelMaximumPace = map[string]string{
	"arctic": PaceFast, "coastal": PaceNormal, "desert": PaceNormal, "forest": PaceNormal,
	"grassland": PaceFast, "hill": PaceNormal, "mountain": PaceSlow, "swamp": PaceSlow,
	"underdark": PaceNormal, "urban": PaceNormal,
}

// TravelMilesPerHour returns the Hour column for a pace, or 0.
func TravelMilesPerHour(pace string) int { return travelMilesPerHour[pace] }

// TravelPaceEffects returns a copy of the game effects of a pace.
func TravelPaceEffects(pace string) []string { return slices.Clone(travelPaceEffects[pace]) }

// TravelDaySeconds is the 8 hours of travel per day before Extended Travel
// (p. 192) requires Constitution saves. Edda does not model Extended Travel.
const TravelDaySeconds = 8 * 3600

const feetPerMile = 5280

// TravelRoute is the declared fact set for one connection. Nothing is inferred
// from the connection's travel_time prose.
type TravelRoute struct {
	AltitudeFeet      *int             `json:"altitude_feet,omitempty"`
	SpecialHours      *int             `json:"special_hours,omitempty"`
	Scale             string           `json:"scale,omitempty"`
	PaceCheck         *TravelPaceCheck `json:"pace_check,omitempty"`
	ForestCheck       string           `json:"forest_check,omitempty"`
	TrackingDC        *int             `json:"tracking_dc,omitempty"`
	Profile           string           `json:"profile"`
	DistanceFeet      *int             `json:"distance_feet"`
	Terrain           string           `json:"terrain"`
	GoodRoad          *bool            `json:"good_road"`
	ForageRations     *int             `json:"forage_rations,omitempty"`
	ForageDeclaration string           `json:"forage_declaration,omitempty"`
}

// TravelPlan is the derived, inspectable result of one route at one pace.
type TravelPlan struct {
	Mounted          bool     `json:"mounted,omitempty"`
	AltitudeFeet     *int     `json:"altitude_feet,omitempty"`
	SpecialHours     int      `json:"special_hours,omitempty"`
	SpecialSpeed     int      `json:"special_speed,omitempty"`
	SpecialMPH       float64  `json:"special_mph,omitempty"`
	TerrainException bool     `json:"terrain_exception,omitempty"`
	Scale            string   `json:"scale,omitempty"`
	CheckAbility     string   `json:"check_ability,omitempty"`
	CheckLabel       string   `json:"check_label,omitempty"`
	CheckDC          int      `json:"check_dc,omitempty"`
	CheckSkill       string   `json:"check_skill,omitempty"`
	Pace             string   `json:"pace"`
	MaximumPace      string   `json:"maximum_pace"`
	DistanceFeet     int      `json:"distance_feet"`
	Terrain          string   `json:"terrain"`
	GoodRoad         bool     `json:"good_road"`
	MilesPerHour     int      `json:"miles_per_hour,omitempty"`
	Seconds          int      `json:"seconds"`
	Effects          []string `json:"effects"`
}

// TravelUnresolved is returned when a route's facts are missing or unknown.
type TravelUnresolved struct{ Reason string }

func (e TravelUnresolved) Error() string { return e.Reason }

// PlanTravel derives one segment, failing closed on undeclared or unknown
// facts and on routes that one hour at the chosen pace cannot cover.
func PlanTravel(route TravelRoute, pace string) (*TravelPlan, error) {
	if (route.ForageRations != nil || route.ForageDeclaration != "") && route.ForestCheck != "foraging" {
		return nil, TravelUnresolved{"A foraging yield belongs only to a declared Forest Foraging check."}
	}
	if route.SpecialHours != nil {
		return nil, TravelUnresolved{"This route needs a special way of moving, such as a Fly Speed."}
	}
	if route.Profile != TravelRouteProfile || route.DistanceFeet == nil || route.GoodRoad == nil || route.Terrain == "" {
		return nil, TravelUnresolved{"Route distance, terrain and road are not declared; travel time prose is not an SRD distance."}
	}
	if *route.DistanceFeet <= 0 {
		return nil, TravelUnresolved{"Route distance must be a positive number of feet."}
	}
	if route.Terrain == "waterborne" {
		return nil, TravelUnresolved{"Waterborne travel depends on a vehicle; vehicles are not supported."}
	}
	maximum, ok := travelMaximumPace[route.Terrain]
	if !ok {
		return nil, TravelUnresolved{fmt.Sprintf("Terrain %q is not a Travel Terrain entry.", route.Terrain)}
	}
	mph, ok := travelMilesPerHour[pace]
	if !ok {
		return nil, fmt.Errorf("choose a fast, normal or slow pace")
	}
	step := slices.Index(TravelPaces, maximum)
	if *route.GoodRoad && step < len(TravelPaces)-1 {
		step++
	}
	maximum = TravelPaces[step]
	plan := &TravelPlan{Scale: route.Scale, Pace: pace, MaximumPace: maximum, DistanceFeet: *route.DistanceFeet, Terrain: route.Terrain, GoodRoad: *route.GoodRoad, MilesPerHour: mph, Effects: TravelPaceEffects(pace)}
	// Explicit scale is a full single printed unit, never an inferred
	// conversion from another column or an extrapolated partial day.
	if route.Scale != "" {
		if _, _, ok := TravelScaleDistance(pace, route.Scale); !ok {
			return nil, TravelUnresolved{"Choose a minute, hour or day scale."}
		}
		if !slices.ContainsFunc(TravelPaces, func(other string) bool {
			feet, _, _ := TravelScaleDistance(other, route.Scale)
			return feet == plan.DistanceFeet
		}) {
			return nil, TravelUnresolved{"A scaled route needs one exact printed distance for its scale."}
		}
	}
	if c := route.PaceCheck; c != nil {
		if route.Scale == "" || route.ForestCheck != "" || route.TrackingDC != nil || c.DC < 1 || c.DC > 30 || !slices.Contains([]string{"perception", "survival", "stealth"}, c.Skill) {
			return nil, TravelUnresolved{"An explicit scaled route may declare one public Perception, Survival or Stealth check (DC 1–30), not a second forest check."}
		}
		plan.CheckLabel, plan.CheckSkill, plan.CheckDC = "Travel pace check", c.Skill, c.DC
		plan.CheckAbility, _ = AbilityForSkill(c.Skill)
	}
	// The route owner declares a public check along an already known route.
	// The Travel Terrain table gives Navigation and Search DCs, but no
	// universal tracking DC. A separate ruling must name that check and DC.
	if route.ForestCheck != "" || route.TrackingDC != nil {
		if route.Terrain != "forest" || (route.TrackingDC != nil && route.ForestCheck != "track-known-trail") {
			return nil, TravelUnresolved{"Unsupported forest check declaration."}
		}
		switch route.ForestCheck {
		case "foraging":
			if route.ForageRations == nil || *route.ForageRations < 1 || *route.ForageRations > 2147483647 || route.Scale != "" || route.PaceCheck != nil || route.TrackingDC != nil {
				return nil, TravelUnresolved{"Foraging requires an explicit positive number of ration units on an ordinary forest route."}
			}
			plan.CheckLabel, plan.CheckSkill, plan.CheckDC = "Foraging", "survival", 10
		case "navigation":
			plan.CheckLabel, plan.CheckSkill, plan.CheckDC = "Navigation", "survival", 15
		case "search-known-trail":
			plan.CheckLabel, plan.CheckSkill, plan.CheckDC = "Search known trail", "perception", 15
		case "track-known-trail":
			if route.TrackingDC == nil || *route.TrackingDC <= 0 || *route.TrackingDC > 30 {
				return nil, TravelUnresolved{"Tracking requires an explicit public DC from 1 to 30."}
			}
			plan.CheckLabel, plan.CheckSkill, plan.CheckDC = "Track known trail (GM ruling)", "survival", *route.TrackingDC
		default:
			return nil, TravelUnresolved{"Unknown forest check."}
		}
	}
	if slices.Index(TravelPaces, pace) > step {
		return plan, fmt.Errorf("%s terrain allows at most a %s pace", route.Terrain, maximum)
	}
	if route.Terrain == "arctic" && pace == PaceFast {
		return plan, fmt.Errorf("a fast pace in arctic terrain needs equipment such as skis, which is not modelled")
	}
	if route.Scale != "" {
		feet, seconds, _ := TravelScaleDistance(pace, route.Scale)
		if plan.DistanceFeet != feet {
			return plan, fmt.Errorf("A %s pace covers exactly %d feet per declared %s; this route has a different distance.", pace, feet, route.Scale)
		}
		plan.Seconds = seconds
		return plan, nil
	}
	if plan.DistanceFeet > mph*feetPerMile {
		return plan, fmt.Errorf("the route is longer than %d miles, one hour at a %s pace", mph, pace)
	}
	// Ceiling of distance / (mph miles per hour), in whole campaign seconds.
	plan.Seconds = (plan.DistanceFeet*3600 + mph*feetPerMile - 1) / (mph * feetPerMile)
	return plan, nil
}

// PlanMountedHour is the distinct one whole hour of increased riding pace
// (SRD p. 12). Actual mount and rest ownership is prepared by game; only the
// selected terrain's ordinary cap and one exact doubled printed distance apply.
func PlanMountedHour(route TravelRoute, pace string) (*TravelPlan, error) {
	if route.Scale != "" || route.SpecialHours != nil || route.AltitudeFeet != nil || route.PaceCheck != nil || route.ForestCheck != "" || route.TrackingDC != nil || route.ForageRations != nil || route.ForageDeclaration != "" {
		return nil, TravelUnresolved{"Mounted hour requires an ordinary declared route without unresolved altitude, forest or scaled effects."}
	}
	ordinary, secs, ok := TravelScaleDistance(pace, TravelScaleHour)
	if !ok || secs != 3600 || route.DistanceFeet == nil {
		return nil, TravelUnresolved{"Choose a known ordinary route and printed pace."}
	}
	actual := *route.DistanceFeet
	if actual != 2*ordinary {
		return nil, fmt.Errorf("Mounted %s pace covers exactly %d feet in one hour; this declared route has a different distance.", pace, 2*ordinary)
	}
	// Check actual declared terrain/road against its normal pace ceiling; the
	// source doubles distance, not the allowed pace category.
	route.DistanceFeet = &ordinary
	plan, err := PlanTravel(route, pace)
	if plan == nil {
		return nil, err
	}
	plan.DistanceFeet = actual
	plan.MilesPerHour *= 2
	plan.Mounted = true
	if err != nil {
		return plan, err
	}
	if plan.Seconds != 3600 {
		return nil, TravelUnresolved{"Mounted increased pace requires one whole hour."}
	}
	return plan, nil
}

// TravelDay is the server-owned record of travel time on one campaign day,
// stored at stats.srd521_travel.
type TravelDay struct {
	AltitudeSeconds int                  `json:"altitude_seconds,omitempty"`
	Previous        []TravelPastDay      `json:"previous,omitempty"`
	Saves           []ExtendedTravelSave `json:"saves,omitempty"`
	Day             int                  `json:"day"`
	Seconds         int                  `json:"seconds"`
}

// TravelledOn returns the travel seconds already recorded on the day of now.
func (d *TravelDay) TravelledOn(now int) int {
	if d == nil || d.Day != now/86400+1 {
		return 0
	}
	return d.Seconds
}

// BurdenOn is the travel duration charged to the daily limit; Seconds retains
// the actual movement duration independently of environmental strain.
func (d *TravelDay) BurdenOn(now int) int {
	if d == nil || d.Day != now/86400+1 {
		return 0
	}
	return d.Seconds + d.AltitudeSeconds
}

// TravelReceipt is the public, saved account of one travel segment.
type TravelReceipt struct {
	MountedMountCount  int                  `json:"mounted_mount_count,omitempty"`
	DayBurdenBefore    int                  `json:"day_burden_before,omitempty"`
	DayBurdenAfter     int                  `json:"day_burden_after,omitempty"`
	AltitudeMultiplier int                  `json:"altitude_multiplier,omitempty"`
	Check              *CheckReceipt        `json:"check,omitempty"`
	ExtendedSaves      []ExtendedTravelSave `json:"extended_saves,omitempty"`
	ExtendedTravel     bool                 `json:"extended_travel,omitempty"`
	RulesVersion       string               `json:"rules_version"`
	Kind               string               `json:"kind"`
	Reason             string               `json:"reason"`
	RouteID            string               `json:"route_id"`
	FromID             string               `json:"from_id"`
	From               string               `json:"from"`
	ToID               string               `json:"to_id"`
	To                 string               `json:"to"`
	Plan               TravelPlan           `json:"plan"`
	TimeBefore         int                  `json:"time_before"`
	TimeAfter          int                  `json:"time_after"`
	DayTravelBefore    int                  `json:"day_travel_before"`
	DayTravelAfter     int                  `json:"day_travel_after"`
	Expired            *Concentration       `json:"expired,omitempty"`
	SourceIDs          []string             `json:"source_ids"`
	Foraging           *ForageReceipt       `json:"foraging,omitempty"`
}

// TravelSourceIDs are the pinned sections used by a travel segment.
func TravelSourceIDs() []string {
	return []string{prefix + "playing-the-game/travel-pace", prefix + "gameplay-toolbox/travel-pace", prefix + "gameplay-toolbox/travel-terrain"}
}

// ForestRoll uses the pace at departure (SRD 5.2.1 pp. 12, 192).
func (p TravelPlan) ForestRoll() Check {
	return p.TravelRoll()
}

// TravelRoll applies only the named skill inside this declared travel window.
func (p TravelPlan) TravelRoll() Check {
	ability := p.CheckAbility
	if ability == "" {
		ability = "wisdom"
	}
	check := Check{Kind: AbilityCheck, Ability: ability, Skill: p.CheckSkill}
	switch p.CheckSkill {
	case "perception", "survival":
		check.Advantage = p.Pace == PaceSlow
		check.Disadvantage = p.Pace == PaceFast
	case "stealth":
		check.Disadvantage = p.Pace == PaceFast || p.Pace == PaceNormal
	}
	return check
}
