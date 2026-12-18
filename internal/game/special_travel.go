package game

import (
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// prepareSpecialTravel resolves every member's actual sustained walking
// transformation and effect window. A declared route cannot assert Speed,
// movement immunity, flight, mount travel or a shared formation.
func prepareSpecialTravel(route srd521.TravelRoute, pace string, members []TravelPartyMember, now int) (*srd521.TravelPlan, error) {
	if err := srd521.ValidateSpecialRoute(route); err != nil {
		return nil, err
	}
	after := now + *route.SpecialHours*3600
	if len(members) == 0 {
		return nil, srd521.TravelUnresolved{Reason: "Special movement requires an explicitly enrolled walking party."}
	}
	speed := members[0].Current
	terrainException := true
	sustained := true
	for _, m := range members {
		// The printed Fast/Slow fractions round the day's distance once.
		// A later split special block would need the missing cumulative
		// mixed-pace special-day owner, so refuse rather than round again.
		if m.Day.TravelledOn(now) > 0 {
			return nil, srd521.TravelUnresolved{Reason: "A special movement block requires an unused daily travel ledger; splitting the daily rounded fractions is unsupported."}
		}
		if m.Special == nil || m.Current != speed || m.Current <= 30 {
			return nil, srd521.TravelUnresolved{Reason: "Every enrolled traveller needs the same supported, sustained high Speed."}
		}
		if m.Special.EndsAt < after {
			sustained = false
		}
		if m.Special.TerrainUntil < after {
			terrainException = false
		}
	}
	plan, err := srd521.PlanSpecialTravel(route, pace, speed, terrainException)
	if plan != nil && !sustained {
		return plan, fmt.Errorf("A sustained movement source would expire before the declared leg ends. Choose a shorter declared leg.")
	}
	if err == nil && now%srd521.TravelCalendarSeconds+plan.Seconds > srd521.TravelCalendarSeconds {
		return plan, fmt.Errorf("This special movement leg crosses a travel-day boundary; declare separate legs.")
	}
	return plan, err
}
