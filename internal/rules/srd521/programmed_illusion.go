package srd521

import (
	"crypto/sha256"
	"encoding/json"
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

const ProgrammedDiscoveryAudienceKey = "srd521_programmed_discovery_audience"
const ProgrammedDiscernedKey = "srd521_programmed_discerned"
const ProgrammedObserve = "observe-programmed-illusion"
const ProgrammedStudy = "study-programmed-illusion"
const ProgrammedTouch = "touch-programmed-illusion"

type ProgrammedMark struct {
	DiscoveryDC   int                   `json:"discovery_dc,omitempty"`
	DiscoverySlot int                   `json:"discovery_slot,omitempty"`
	LastAction    *uuid.UUID            `json:"last_action_id,omitempty"`
	Cast          uuid.UUID             `json:"cast_id"`
	Caster        uuid.UUID             `json:"caster_id"`
	Since         int                   `json:"started_at"`
	Declaration   ProgrammedDeclaration `json:"declaration"`
	Events        map[uuid.UUID]int     `json:"events,omitempty"`
	Last          *int                  `json:"last_triggered_at,omitempty"`
}

func (m ProgrammedMark) Valid() bool {
	if m.Cast == uuid.Nil || m.Caster == uuid.Nil || m.Since < 0 || !m.Declaration.Valid() {
		return false
	}
	if m.DiscoveryDC == 0 {
		if m.DiscoverySlot != 0 || m.LastAction != nil {
			return false
		}
	} else if !m.DiscoveryReady() || m.Last != nil && (m.LastAction == nil || *m.LastAction == uuid.Nil) {
		return false
	}
	if m.Last == nil {
		return len(m.Events) == 0 && m.LastAction == nil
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
	OriginProof   string    `json:"origin_proof,omitempty"`
	PlaybackProof string    `json:"playback_proof,omitempty"`
	Cast          uuid.UUID `json:"cast_id"`
	State         string    `json:"state"`
	EndsAt        int       `json:"performance_ends_at,omitempty"`
	ReadyAt       int       `json:"next_activation_at,omitempty"`
	Appearance    string    `json:"appearance,omitempty"`
	Behavior      string    `json:"behavior,omitempty"`
	Sound         string    `json:"sounds,omitempty"`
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

func (m ProgrammedMark) DiscoveryReady() bool {
	return m.DiscoveryDC >= 1 && m.DiscoveryDC <= 40 && m.DiscoverySlot >= 6 && m.DiscoverySlot <= 9
}
func (m ProgrammedMark) DiscoveryDigest() string {
	raw, _ := json.Marshal(m)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func (m ProgrammedMark) OriginDigest() string {
	m.Events = nil
	m.Last = nil
	m.LastAction = nil
	return m.DiscoveryDigest()
}

type ProgrammedWitness struct {
	Actor     uuid.UUID `json:"actor_id"`
	Sees      *bool     `json:"sees"`
	Hears     *bool     `json:"hears"`
	Reachable *bool     `json:"reachable"`
}
type ProgrammedAudience struct {
	Cast      uuid.UUID           `json:"cast_id"`
	Point     uuid.UUID           `json:"point_id"`
	Playback  uuid.UUID           `json:"playback_action_id"`
	Scene     uuid.UUID           `json:"location_id"`
	Witnesses []ProgrammedWitness `json:"witnesses"`
}

func (a ProgrammedAudience) Valid() bool {
	if a.Cast == uuid.Nil || a.Point == uuid.Nil || a.Playback == uuid.Nil || a.Scene == uuid.Nil || len(a.Witnesses) > 16 {
		return false
	}
	seen := map[uuid.UUID]bool{}
	for _, w := range a.Witnesses {
		if w.Actor == uuid.Nil || seen[w.Actor] || w.Sees == nil || w.Hears == nil || w.Reachable == nil {
			return false
		}
		seen[w.Actor] = true
	}
	return true
}
func (a ProgrammedAudience) For(m ProgrammedMark, now int) bool {
	return a.Valid() && m.DiscoveryReady() && m.Phase(now) == "performing" && m.LastAction != nil && *m.LastAction == a.Playback && m.Cast == a.Cast && m.Declaration.Site.Point == a.Point && m.Declaration.Site.Scene == a.Scene
}
func (a ProgrammedAudience) Witness(actor uuid.UUID) (ProgrammedWitness, bool) {
	for _, w := range a.Witnesses {
		if w.Actor == actor {
			return w, true
		}
	}
	return ProgrammedWitness{}, false
}

type ProgrammedDiscerned struct {
	Cast   uuid.UUID `json:"cast_id"`
	Point  uuid.UUID `json:"point_id"`
	Action uuid.UUID `json:"action_id"`
}
type ProgrammedDiscoveryReceipt struct {
	Cast        uuid.UUID     `json:"cast_id"`
	Point       uuid.UUID     `json:"point_id"`
	Discerned   bool          `json:"discerned"`
	OutcomeText string        `json:"outcome_text"`
	Check       *CheckReceipt `json:"check,omitempty"`
}

func ProgrammedStudyEntry(point uuid.UUID) string { return ProgrammedStudy + ":" + point.String() }
func ProgrammedInspectionTarget(kind, entry string) (uuid.UUID, bool, bool) {
	if kind == AbilityCheck {
		v, ok := strings.CutPrefix(entry, ProgrammedStudy+":")
		id, e := uuid.Parse(v)
		return id, ok && e == nil && id != uuid.Nil, false
	}
	if kind == ProgrammedTouch {
		id, e := uuid.Parse(entry)
		return id, e == nil && id != uuid.Nil, true
	}
	return uuid.Nil, false, false
}
