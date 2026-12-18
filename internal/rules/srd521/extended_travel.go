package srd521

import (
	"fmt"
	"slices"
)

const (
	TravelCalendarSeconds = 86400
	ExtendedTravelSource  = prefix + "gameplay-toolbox/extended-travel"
)

// TravelBoundary is one actually completed extra travel hour, not a clock
// hour or a departure estimate. At midnight the boundary belongs to the day
// whose travel hour just completed.
type TravelBoundary struct {
	Day  int `json:"day"`
	Hour int `json:"hour"`
	At   int `json:"at"`
	DC   int `json:"dc"`
}

type ExtendedTravelSave struct {
	TravelBoundary
	Check      CheckReceipt       `json:"check"`
	Exhaustion *ExhaustionReceipt `json:"exhaustion,omitempty"`
}

// TravelPastDay keeps each prior day's total and individual source receipts.
type TravelPastDay struct {
	AltitudeSeconds int                  `json:"altitude_seconds,omitempty"`
	Day             int                  `json:"day"`
	Seconds         int                  `json:"seconds"`
	Saves           []ExtendedTravelSave `json:"saves,omitempty"`
}

func validTravelDay(d TravelPastDay) bool {
	if d.Day < 1 || d.Seconds < 0 || d.Seconds > TravelCalendarSeconds || d.AltitudeSeconds < 0 || d.AltitudeSeconds > d.Seconds ||
		len(d.Saves) != max(0, (d.Seconds+d.AltitudeSeconds)/3600-8) {
		return false
	}
	previous := 0
	for i, s := range d.Saves {
		hour := 9 + i
		if s.Day != d.Day || s.Hour != hour || s.DC != 10+hour-8 || s.At < (d.Day-1)*TravelCalendarSeconds+max(s.Hour*1800, s.Hour*3600-d.AltitudeSeconds) || s.At > d.Day*TravelCalendarSeconds || (i > 0 && s.At <= previous) ||
			s.Check.RulesVersion != "srd-5.2.1" || s.Check.Kind != SavingThrow || s.Check.Ability != "constitution" || s.Check.DC == nil || *s.Check.DC != s.DC {
			return false
		}
		if s.Check.Outcome == "failure" {
			if s.Check.Total >= s.DC {
				return false
			}
			e := s.Exhaustion
			if e == nil || e.Source != ExtendedTravelSource || e.Gained == nil || e.Gained.Source != ExtendedTravelSource || e.After != e.Before+1 || e.Replay {
				return false
			}
		} else if s.Check.Outcome != "success" || s.Exhaustion != nil || s.Check.Total < s.DC {
			return false
		}
		previous = s.At
	}
	return true
}

// Validate verifies persisted receipts and refuses excess travel without an
// authoritative save for every completed extra hour.
func (d *TravelDay) Validate() error {
	if d == nil {
		return nil
	}
	last := 0
	for _, old := range d.Previous {
		if old.Day <= last || old.Day >= d.Day || !validTravelDay(old) {
			return fmt.Errorf("invalid prior travel record")
		}
		last = old.Day
	}
	if !validTravelDay(TravelPastDay{Day: d.Day, Seconds: d.Seconds, AltitudeSeconds: d.AltitudeSeconds, Saves: d.Saves}) {
		return fmt.Errorf("invalid travel record")
	}
	return nil
}

func (d TravelDay) archive() TravelPastDay {
	return TravelPastDay{Day: d.Day, Seconds: d.Seconds, AltitudeSeconds: d.AltitudeSeconds, Saves: slices.Clone(d.Saves)}
}

// AdvanceTravel splits an actual segment by calendar day, retaining the
// travelled duration and scheduling exactly one boundary for each completed
// hour after eight. This prepares a new ledger; its future save receipts must
// be attached and validated before persistence. It never mutates the input.
func AdvanceTravel(d *TravelDay, now, seconds int) (*TravelDay, []TravelBoundary, error) {
	return AdvanceAltitudeTravel(d, now, seconds, 1)
}

// AdvanceAltitudeTravel charges an actual high-altitude interval at the
// source multiplier, retaining separate real time and effective burden.
func AdvanceAltitudeTravel(d *TravelDay, now, seconds, multiplier int) (*TravelDay, []TravelBoundary, error) {
	if now < 0 || seconds <= 0 || seconds > TravelDaySeconds || (multiplier != 1 && multiplier != 2) || d.Validate() != nil {
		return nil, nil, fmt.Errorf("invalid travel interval")
	}
	day := now/TravelCalendarSeconds + 1
	next := &TravelDay{Day: day}
	if d != nil {
		if d.Day > day {
			return nil, nil, fmt.Errorf("travel ledger is ahead of campaign time")
		}
		*next = *d
		next.Saves = slices.Clone(d.Saves)
		next.Previous = slices.Clone(d.Previous)
		if d.Day != day {
			next.Previous = append(next.Previous, next.archive())
			next.Day = day
			next.Seconds = 0
			next.AltitudeSeconds = 0
			next.Saves = nil
		}
	}
	var boundaries []TravelBoundary
	for seconds > 0 {
		chunk := min(seconds, TravelCalendarSeconds-now%TravelCalendarSeconds)
		before := next.Seconds
		after := before + chunk
		burdenBefore := before + next.AltitudeSeconds
		burdenAfter := burdenBefore + chunk*multiplier
		if after > TravelCalendarSeconds || after > now%TravelCalendarSeconds+chunk {
			return nil, nil, fmt.Errorf("travel ledger exceeds possible elapsed day time")
		}
		for hour := max(9, burdenBefore/3600+1); hour <= burdenAfter/3600; hour++ {
			boundaries = append(boundaries, TravelBoundary{Day: next.Day, Hour: hour, At: now + (hour*3600-burdenBefore+multiplier-1)/multiplier, DC: 10 + hour - 8})
		}
		next.Seconds = after
		if multiplier == 2 {
			next.AltitudeSeconds += chunk
		}
		now += chunk
		seconds -= chunk
		if now%TravelCalendarSeconds == 0 {
			next.Previous = append(next.Previous, next.archive())
			next.Day++
			next.Seconds = 0
			next.AltitudeSeconds = 0
			next.Saves = nil
		}
	}
	return next, boundaries, nil
}

// AttachTravelSave adds the resolved individual receipt to the correct day.
// A caller cannot duplicate a boundary or write an arbitrary future hour.
func (d *TravelDay) AttachTravelSave(save ExtendedTravelSave) error {
	if d == nil {
		return fmt.Errorf("travel ledger required")
	}
	attach := func(seconds int, saves *[]ExtendedTravelSave) error {
		if save.Hour != 9+len(*saves) || save.Hour > seconds/3600 {
			return fmt.Errorf("unexpected extended hour receipt")
		}
		*saves = append(*saves, save)
		return nil
	}
	if d.Day == save.Day {
		return attach(d.Seconds+d.AltitudeSeconds, &d.Saves)
	}
	for i := range d.Previous {
		if d.Previous[i].Day == save.Day {
			return attach(d.Previous[i].Seconds+d.Previous[i].AltitudeSeconds, &d.Previous[i].Saves)
		}
	}
	return fmt.Errorf("travel receipt day unavailable")
}
