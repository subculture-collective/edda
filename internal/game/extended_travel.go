package game

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

type PreparedTravelSave struct {
	Boundary srd521.TravelBoundary
	Check    srd521.Check
	Sheet    *srd521.CharacterSheet
	Modifier srd521.Value
}
type TravelAdvance struct {
	Actor      uuid.UUID
	Altitude   *AltitudeResidence
	Multiplier int
	Next       *srd521.TravelDay
	Saves      []PreparedTravelSave
}

func prepareTravelAdvances(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, members []TravelPartyMember, now int, plan *srd521.TravelPlan, extended bool) ([]TravelAdvance, []byte, string, error) {
	after := now + plan.Seconds
	startDay, endDay := now/srd521.TravelCalendarSeconds+1, (after-1)/srd521.TravelCalendarSeconds+1
	var advances []TravelAdvance
	var fingerprints []any
	for _, m := range members {
		mult, residence, reason, err := travelAltitude(ctx, db, campaign.ID, m.Character, plan, now)
		if err != nil {
			return nil, nil, "", err
		}
		if reason != "" {
			return nil, nil, reason, nil
		}
		next, boundaries, err := srd521.AdvanceAltitudeTravel(m.Day, now, plan.Seconds, mult)
		if err != nil {
			return nil, nil, "An enrolled traveller has an inconsistent travel record.", nil
		}
		if !extended {
			over := next.Day >= startDay && next.Day <= endDay && next.Seconds+next.AltitudeSeconds > srd521.TravelDaySeconds
			for _, old := range next.Previous {
				if old.Day >= startDay && old.Day <= endDay && old.Seconds+old.AltitudeSeconds > srd521.TravelDaySeconds {
					over = true
				}
			}
			if over {
				reason := "An enrolled traveller would exceed the supported eight-hour travel limit."
				if plan.Scale == "" {
					reason = "This route needs the separate Extended Travel confirmation and individual Constitution saves beyond eight hours."
				}
				return nil, nil, reason, nil
			}
		}
		advance := TravelAdvance{Actor: m.Character.ID, Next: next, Altitude: residence, Multiplier: mult}
		for _, boundary := range boundaries {
			// For a <=1h segment at most one extended hour can finish. A
			// potential speed-zero/death or mid-route pace switch needs a
			// different real interruption/landing owner, not invented movement.
			if len(boundaries) > 1 || m.Current <= 5 || (boundary.At < after && (m.Current-5)*2 <= m.Normal && plan.Pace != srd521.PaceSlow) {
				return nil, nil, "An enrolled traveller could need a mid-route stop or pace change; split the route or resolve that ruling first.", nil
			}
			p := m.Character
			sheet, err := srd521.Project(p.Stats, p.Level, p.HP, p.MaxHP, p.Experience)
			if err != nil {
				return nil, nil, "An enrolled traveller has no supported Constitution save.", nil
			}
			if err := ApplyWards(ctx, db, campaign.ID, p.ID, boundary.At, sheet); err != nil {
				return nil, nil, "", err
			}
			conditions, err := srd521.DecodeConditions(p.Stats)
			if err != nil {
				return nil, nil, "An enrolled traveller has unreadable conditions.", nil
			}
			check := srd521.Check{Kind: srd521.SavingThrow, Ability: "constitution", Roller: p.ID.String(), Conditions: &conditions}
			check.Bless, err = BlessCastID(ctx, db, campaign.ID, p.ID, boundary.At)
			if err != nil {
				return nil, nil, "", err
			}
			modifier, _, err := srd521.CheckModifier(sheet, check)
			if err != nil || sheet.UntrainedArmorBlocks(check.Ability) != "" {
				return nil, nil, "An enrolled traveller has no supported Constitution save.", nil
			}
			advance.Saves = append(advance.Saves, PreparedTravelSave{Boundary: boundary, Check: check, Sheet: sheet, Modifier: modifier})
			fingerprints = append(fingerprints, []any{p.ID, boundary, check.Bless, modifier, sheet.Wards})
		}
		advances = append(advances, advance)
		if plan.AltitudeFeet != nil {
			fingerprints = append(fingerprints, []any{m.Character.ID, residence, mult, next})
		}
	}
	raw, err := json.Marshal(fingerprints)
	if err != nil {
		return nil, nil, "", err
	}
	return advances, raw, "", nil
}

func (option TravelOption) extendedLabel(actor uuid.UUID) string {
	if !option.Extended || option.Reason != "" {
		return ""
	}
	for _, a := range option.Advances {
		if a.Actor == actor && len(a.Saves) > 0 {
			b := a.Saves[0].Boundary
			return fmt.Sprintf("; your completed travel hour %d requires a Constitution save against DC %d, failure adds one Exhaustion level", b.Hour, b.DC)
		}
	}
	return "; your next completed travel hour does not require an Extended Travel save"
}

func (option TravelOption) altitudeLabel(actor uuid.UUID) string {
	if option.Plan == nil || option.Plan.AltitudeFeet == nil || option.Reason != "" {
		return ""
	}
	for _, a := range option.Advances {
		if a.Actor == actor {
			return fmt.Sprintf("; your altitude travel burden %d× actual time (%s charged)", a.Multiplier, travelDuration(option.Plan.Seconds*a.Multiplier))
		}
	}
	return ""
}
