package srd521

import (
	"fmt"
	"slices"
)

const SpecialTravelSource = prefix + "gameplay-toolbox/special-movement"

// ValidateSpecialRoute accepts only a declared whole-hour high-Speed leg.
// The route owner sets its known length and duration, never the Speed or
// terrain exception. The latter come from independently qualified effects.
func ValidateSpecialRoute(route TravelRoute) error {
	if route.Profile != TravelRouteProfile || route.DistanceFeet == nil || *route.DistanceFeet <= 0 || route.GoodRoad == nil ||
		route.SpecialHours == nil || *route.SpecialHours < 1 || *route.SpecialHours > 8 ||
		route.Scale != "" || route.PaceCheck != nil || route.ForestCheck != "" || route.TrackingDC != nil || route.ForageRations != nil || route.ForageDeclaration != "" {
		return TravelUnresolved{"Special movement route needs an exact positive distance, ordinary terrain, good-road fact and one to eight whole travel hours, with no other route scale/check."}
	}
	if _, ok := travelMaximumPace[route.Terrain]; !ok {
		return TravelUnresolved{"Special movement route needs supported land terrain."}
	}
	return nil
}

// SpecialTravelDistance adapts p.192: Speed/10 is the normal hourly rate
// in miles. The explicitly declared travel hours multiply that normal
// value. Round down only the Fast and Slow daily fractions, in miles.
// Returning feet retains fractional Normal miles without truncation.
func SpecialTravelDistance(speed, hours int, pace string) (feet int, ok bool) {
	if speed <= 30 || speed > 60 || hours < 1 || hours > 8 {
		return 0, false
	}
	switch pace {
	case PaceNormal:
		return speed * hours * 528, true
	case PaceFast:
		return speed * hours * 4 / 30 * feetPerMile, true
	case PaceSlow:
		return speed * hours * 2 / 30 * feetPerMile, true
	default:
		return 0, false
	}
}

// PlanSpecialTravel requires the current sustained Speed and full-interval
// terrain immunity already established by the caller; neither is a route fact.
func PlanSpecialTravel(route TravelRoute, pace string, speed int, terrainException bool) (*TravelPlan, error) {
	if err := ValidateSpecialRoute(route); err != nil {
		return nil, err
	}
	hours := *route.SpecialHours
	feet, ok := SpecialTravelDistance(speed, hours, pace)
	if !ok {
		return nil, TravelUnresolved{"No supported sustained high Speed or pace."}
	}
	maximum := travelMaximumPace[route.Terrain]
	step := slices.Index(TravelPaces, maximum)
	if *route.GoodRoad && step < len(TravelPaces)-1 {
		step++
	}
	if terrainException {
		step = len(TravelPaces) - 1
	}
	maximum = TravelPaces[step]
	plan := &TravelPlan{SpecialHours: hours, SpecialSpeed: speed, SpecialMPH: float64(speed) / 10, TerrainException: terrainException,
		Pace: pace, MaximumPace: maximum, DistanceFeet: *route.DistanceFeet, Terrain: route.Terrain, GoodRoad: *route.GoodRoad, Effects: TravelPaceEffects(pace)}
	if speed%10 == 0 {
		plan.MilesPerHour = speed / 10
	}
	if slices.Index(TravelPaces, pace) > step {
		return plan, fmt.Errorf("Without a full-interval special movement exception, %s terrain allows at most a %s pace.", route.Terrain, maximum)
	}
	// Arctic equipment and environmental hazards are not established by this
	// fixture; do not infer they are supplied by an unrelated immunity.
	if route.Terrain == "arctic" && pace == PaceFast && !terrainException {
		return plan, fmt.Errorf("Fast arctic travel requires supported equipment or qualifying special movement.")
	}
	if feet != *route.DistanceFeet {
		return plan, fmt.Errorf("The exact %d-hour %s leg at this Speed covers %d feet, not the declared distance.", hours, pace, feet)
	}
	plan.Seconds = hours * 3600
	return plan, nil
}
