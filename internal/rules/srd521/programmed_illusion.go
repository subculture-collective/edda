package srd521

import (
	"fmt"
	"maps"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

const ProgrammedIllusionSpell = "programmed-illusion"
const ProgrammedIllusionTrigger = "observe-illusion-trigger"
const ProgrammedIllusionStatus = "illusion-status"
const ProgrammedIllusionRange = 120
const ProgrammedIllusionMaxSide = 30
const ProgrammedIllusionMaxSeconds = 300
const ProgrammedIllusionResetSeconds = 600
const ProgrammedIllusionTriggerRange = 30
const ProgrammedIllusionJadeGP = 25
const ProgrammedIllusionDraftKey = "srd521_programmed_illusion_declaration"
const ProgrammedIllusionMarksKey = "srd521_programmed_illusion_marks"
const ProgrammedIllusionEventKey = "srd521_programmed_illusion_event"

type IllusionSite struct {
	Scene  uuid.UUID `json:"location_id"`
	Point  uuid.UUID `json:"point_id"`
	Corner []int     `json:"minimum_corner_feet"`
	Side   int       `json:"side_feet"`
}

func (s IllusionSite) Valid() bool {
	if s.Scene == uuid.Nil || s.Point == uuid.Nil || len(s.Corner) != 3 || s.Side < 1 || s.Side > ProgrammedIllusionMaxSide {
		return false
	}
	for _, v := range s.Corner {
		if v < -1000000 || v > 1000000-s.Side {
			return false
		}
	}
	return true
}

type ProgrammedDeclaration struct {
	Site       IllusionSite `json:"site"`
	Known      *bool        `json:"known_point"`
	ClearPath  *bool        `json:"clear_path"`
	Distance   *int         `json:"distance_feet"`
	Phenomenon string       `json:"phenomenon"`
	Appearance string       `json:"appearance"`
	Behavior   string       `json:"behavior"`
	Sounds     *string      `json:"sounds"`
	Seconds    int          `json:"performance_seconds"`
	Sense      string       `json:"trigger_sense"`
	Trigger    string       `json:"trigger_description"`
}

func validIllusionText(s string, empty bool) bool {
	return (s != "" || empty) && len(s) <= 1200 && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}
func (p ProgrammedDeclaration) Valid() bool {
	if !p.Site.Valid() || p.Known == nil || !*p.Known || p.ClearPath == nil || !*p.ClearPath ||
		p.Distance == nil || *p.Distance < 0 || *p.Distance > ProgrammedIllusionRange ||
		p.Sounds == nil || !validIllusionText(*p.Sounds, true) || !validIllusionText(p.Appearance, false) ||
		!validIllusionText(p.Behavior, false) || !validIllusionText(p.Trigger, false) ||
		p.Seconds < 1 || p.Seconds > ProgrammedIllusionMaxSeconds || !illusionSense(p.Sense) {
		return false
	}
	return p.Phenomenon == "object" || p.Phenomenon == "creature" || p.Phenomenon == "other-visible-phenomenon"
}
func illusionSense(s string) bool { return s == "visual" || s == "audible" }

type ProgrammedMark struct {
	Cast        uuid.UUID             `json:"cast_id"`
	Caster      uuid.UUID             `json:"caster_id"`
	Since       int                   `json:"started_at"`
	Declaration ProgrammedDeclaration `json:"declaration"`
	Events      map[uuid.UUID]int     `json:"events,omitempty"`
	Last        *int                  `json:"last_triggered_at,omitempty"`
}

func (m ProgrammedMark) Valid() bool {
	if m.Cast == uuid.Nil || m.Caster == uuid.Nil || m.Since < 0 || !m.Declaration.Valid() {
		return false
	}
	if m.Last == nil {
		return len(m.Events) == 0
	}
	latest := -1
	for id, at := range m.Events {
		if id == uuid.Nil || at < m.Since {
			return false
		}
		latest = max(latest, at)
	}
	return *m.Last >= m.Since && latest == *m.Last
}
func (m ProgrammedMark) Phase(now int) string {
	if !m.Valid() || now < m.Since || m.Last != nil && now < *m.Last {
		return "unavailable"
	}
	if m.Last == nil {
		return "armed"
	}
	elapsed := now - *m.Last
	if elapsed < m.Declaration.Seconds {
		return "performing"
	}
	if elapsed < m.Declaration.Seconds+ProgrammedIllusionResetSeconds {
		return "cooling-down"
	}
	return "armed"
}

type ProgrammedObservation struct {
	Event        uuid.UUID `json:"event_id"`
	Cast         uuid.UUID `json:"cast_id"`
	Point        uuid.UUID `json:"point_id"`
	Sense        string    `json:"sense"`
	Distance     *int      `json:"distance_from_area_feet"`
	Perceptible  *bool     `json:"perceptible_from_area"`
	Matches      *bool     `json:"matches_trigger"`
	WitnessSees  *bool     `json:"witness_sees_performance"`
	WitnessHears *bool     `json:"witness_hears_performance"`
}

func (o ProgrammedObservation) Valid() bool {
	return o.Event != uuid.Nil && o.Cast != uuid.Nil && o.Point != uuid.Nil && illusionSense(o.Sense) &&
		o.Distance != nil && *o.Distance >= 0 && o.Perceptible != nil && o.Matches != nil && o.WitnessSees != nil && o.WitnessHears != nil
}
func (o ProgrammedObservation) Triggers(m ProgrammedMark, now int) bool {
	_, replayed := m.Events[o.Event]
	return !replayed && m.Phase(now) == "armed" && o.Valid() && o.Cast == m.Cast && o.Point == m.Declaration.Site.Point &&
		o.Sense == m.Declaration.Sense && *o.Distance <= ProgrammedIllusionTriggerRange && *o.Perceptible && *o.Matches
}

type ProgrammedPlayback struct {
	Cast       uuid.UUID `json:"cast_id"`
	State      string    `json:"state"`
	EndsAt     int       `json:"performance_ends_at,omitempty"`
	ReadyAt    int       `json:"next_activation_at,omitempty"`
	Appearance string    `json:"appearance,omitempty"`
	Behavior   string    `json:"behavior,omitempty"`
	Sound      string    `json:"sounds,omitempty"`
}

func (m ProgrammedMark) Playback(o ProgrammedObservation, now int) (ProgrammedMark, ProgrammedPlayback, error) {
	if !o.Triggers(m, now) {
		return m, ProgrammedPlayback{}, fmt.Errorf("no authorized Programmed Illusion trigger")
	}
	m.Events = maps.Clone(m.Events)
	if m.Events == nil {
		m.Events = map[uuid.UUID]int{}
	}
	m.Events[o.Event] = now
	m.Last = &now
	p := ProgrammedPlayback{Cast: m.Cast, State: "performing", EndsAt: now + m.Declaration.Seconds, ReadyAt: now + m.Declaration.Seconds + ProgrammedIllusionResetSeconds}
	if *o.WitnessSees {
		p.Appearance, p.Behavior = m.Declaration.Appearance, m.Declaration.Behavior
	}
	if *o.WitnessHears {
		p.Sound = *m.Declaration.Sounds
	}
	return m, p, nil
}
