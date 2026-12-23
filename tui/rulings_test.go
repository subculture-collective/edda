package tui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

type rulingMock struct {
	explorationMock
	owner, actor, from, to uuid.UUID
	reads                  int
	hearingReads           int
	hearing                []game.HearingContact
	writes                 []string
	burning                bool
	air                    *game.SuffocationView
	flameMode, weatherMode string
	sunburstRevision       string
	stepOption             string
}

func (m *rulingMock) RulingScene(_ context.Context, _, owner, _ uuid.UUID) (*game.RulingScene, error) {
	if owner != m.owner {
		return nil, engine.ErrRulingNotFound
	}
	m.reads++
	return &game.RulingScene{Name: "Mira", Actor: m.actor, Location: &m.from, SunburstOverlapRevision: m.sunburstRevision, SunburstDarknessSlot: 8, MovementRevision: "current-step", BurningRevision: "current-fire", BurningObjects: []game.BurningObjectChoice{{ID: m.to, Name: "Known burning crate"}}, BurningActive: m.burning, BurningGroundAvailable: true, AirRevision: "current-air", AirActiveTurn: true, AirRecoveryAvailable: true, Air: m.air, IceRevision: "current-ice", WeatherRevision: "current-weather", GroundRevision: "current-ground", WeatherMode: m.weatherMode, WeatherFlames: []game.FlameChoice{{ID: m.to, Name: "Known burning crate", Mode: m.flameMode}}, RainReady: m.flameMode != "", SwimRevision: "current-swim", AltitudeRevision: "current-altitude", Exits: []game.RulingExit{{ID: m.to, Name: "Wood"}}}, nil
}
func (m *rulingMock) DeclareDoor(_ context.Context, _, owner uuid.UUID, d game.DoorDeclaration) (uuid.UUID, error) {
	if owner == m.owner && d.Actor == m.actor && d.Location == m.from && d.Name == "Oak gate" && *d.Distance == 5 && !*d.Hidden && !*d.Locked {
		m.writes = append(m.writes, "door")
	}
	return uuid.New(), nil
}
func (m *rulingMock) DeclareRoute(_ context.Context, _, owner, from, to uuid.UUID, raw []byte) (*engine.RouteRuling, error) {
	r, err := game.ParseTravelRoute(raw)
	if err == nil && owner == m.owner && from == m.from && to == m.to && *r.DistanceFeet == 5280 && r.Terrain == "forest" && !*r.GoodRoad && json.Valid(raw) {
		m.writes = append(m.writes, "route")
	}
	return nil, err
}
func (m *rulingMock) DeclareFall(_ context.Context, _, owner, actor uuid.UUID, d game.DeclaredFall) (*game.DeclaredFall, error) {
	if owner == m.owner && actor == m.actor && d.Flying != nil && *d.Flying && d.Landing == "water" && *d.HeightFeet == 20 && !*d.OntoCreature && !*d.FallPrevention {
		m.writes = append(m.writes, "fly-height")
	}
	if owner == m.owner && actor == m.actor && d.Validate() == nil && d.Landing == "solid" && *d.HeightFeet == 30 {
		m.writes = append(m.writes, "fall")
	}
	return &d, nil
}
func (m *rulingMock) DeclareMovementStep(_ context.Context, _, owner uuid.UUID, d game.MovementRuling) error {
	if owner == m.owner && d.Actor == m.actor && d.Location == m.from && d.Revision == "current-ice" && d.Ice == "enter" && d.IceStepKind == "combat-move" {
		m.writes = append(m.writes, "ice")
	}
	if owner == m.owner && d.Actor == m.actor && d.Location == m.from && d.Revision == "current-step" && (d.Mode == "swim" || d.Mode == "acrobatic-wall" || d.Mode == "acrobatic-liquid") && d.Check == "required-passed" {
		m.writes = append(m.writes, "movement")
	}
	return nil
}

func TestTUIOwnerRulings(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(uuid.New())
	u.send("/gm")
	if m.reads != 0 {
		t.Fatal("foreign read")
	}
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.shows("1. Wood")
	for _, bad := range []string{"/gm route 2 1 forest road", "/gm route 1 5280 forest no-road track-known-trail", "/gm route 1 5280 forest no-road search-known-trail 15", "/gm movement swim arbitrary", "/gm swim-hour 101 required-passed", "/gm swim-hour 0 required-passed air", "/gm altitude 10000 guess", "/gm altitude -1 native", "/gm route-altitude 1 5280 forest no-road -1", "/gm fall 5 acid", "/gm door locked 5 Vault", "/gm door closed -1 Oak", "/gm burning 1 ground", "/gm burning 2 caught ground", "/gm burning-ground", "/gm air underwater", "/gm air airless-nonwater 30", "/gm air breathing", "/gm weather heavy-rain whole-scene", "/gm weather heavy-snow", "/gm ground stone", "/gm ground wood whole-scene", "/gm flame 2 open", "/gm flame 1 unknown", "/gm ice stay step", "/gm ice enter unknown"} {
		u.send(bad)
		u.send("/confirm-gm")
	}
	for i, cmd := range []string{"/gm door closed 5 Oak gate", "/gm route 1 5280 forest no-road", "/gm fall 30 solid", "/gm route 1 5280 forest no-road track-known-trail 13", "/gm movement swim required-passed", "/gm movement acrobatic-wall required-passed", "/gm movement acrobatic-liquid required-passed", "/gm swim-hour 101 required-passed air", "/gm altitude 10000 not-native", "/gm route-altitude 1 5280 forest no-road 10000", "/gm burning 1 caught no-ground", "/gm burning-ground", "/gm air airless-nonwater", "/gm air choking", "/gm air breathing", "/gm flame 1 open", "/gm weather heavy-snow whole-scene", "/gm weather heavy-rain whole-scene", "/gm ice enter step", "/gm fly-height 20 water", "/gm ground stone whole-scene", "/gm ground other whole-scene"} {
		u.send("/gm")
		u.send(cmd)
		u.shows("Tactical Mind")
		if strings.HasPrefix(cmd, "/gm movement acrobatic-") {
			u.shows("Next 10-foot")
			u.shows("safe ground")
		}
		if i == 3 {
			u.shows("DC 13")
		}
		u.send("/cancel-gm")
		u.send("/confirm-gm")
		u.send(cmd)
		if len(m.writes) != i {
			t.Fatal("preview or cancellation wrote")
		}
		u.send("/confirm-gm")
		u.send("/confirm-gm")
		if len(m.writes) != i+1 {
			t.Fatal(cmd, m.writes)
		}
	}
}

func (m *rulingMock) PreviewStep(context.Context, uuid.UUID) (*game.ActionPreview, error) {
	option := m.stepOption
	if option == "" {
		option = "GM-ruled swim: 5 feet costs 10 movement; matching Speed: false."
	}
	return &game.ActionPreview{Available: true, ExpectedRevision: "ruled-step", Intent: game.ActionIntent{Kind: "combat-move"}, Options: []string{option}}, nil
}

func (m *rulingMock) DeclareSpace(_ context.Context, _, owner uuid.UUID, r game.SpaceRuling) error {
	if owner == m.owner && r.Actor == m.actor && r.Location == m.from {
		raw, _ := json.Marshal(r)
		m.writes = append(m.writes, string(raw))
	}
	return nil
}

func TestTUISpaceRuling(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = db.ToPgUUID(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	for _, bad := range []string{"/gm teleport", "/gm teleport 35", "/gm teleport 12", "/gm teleport far", "/gm teleport 30 near", "/gm large-room", "/gm large-room maybe"} {
		u.send("/gm")
		u.send(bad)
		if u.send("/confirm-gm"); len(m.writes) != 0 {
			t.Fatalf("%s: %v", bad, m.writes)
		}
	}
	for command, want := range map[string]string{
		"/gm teleport 30":    `"teleport":{"distance_feet":30,"foe_distance_feet":null}`,
		"/gm teleport 20 25": `"teleport":{"distance_feet":20,"foe_distance_feet":25}`,
		"/gm large-room yes": `"large_room":true`,
		"/gm large-room no":  `"large_room":false`,
	} {
		m.writes = nil
		u.send("/gm")
		u.send(command)
		if len(m.writes) != 0 {
			t.Fatalf("%s wrote before it was confirmed", command)
		}
		if u.send("/confirm-gm"); len(m.writes) != 1 || !strings.Contains(m.writes[0], want) {
			t.Fatalf("%s: %v", command, m.writes)
		}
	}
}

func TestTUIRuledMovementReceipt(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.send("/step")
	u.shows("GM-ruled swim")
	u.send("/cancel-step")
	if len(m.requests) != 0 {
		t.Fatal("cancel spent movement")
	}
	u.send("/step")
	m.fail = true
	u.send("/confirm-step")
	m.fail = false
	u.send("/confirm-step")
	if len(m.requests) != 2 || m.requests[0].ActionID != m.requests[1].ActionID || m.requests[0].ExpectedRevision != "ruled-step" {
		t.Fatal("movement retry did not preserve the exact action")
	}
}

func TestTUIAcrobaticWallReceipt(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New(), stepOption: "GM-ruled Acrobatic Movement: cross 10 feet of vertical surface on your turn and end on safe ground; it costs 20 feet of movement."}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.send("/step")
	u.shows("cross 10 feet of vertical surface")
	u.shows("costs 20 feet of movement")
	u.send("/cancel-step")
	if len(m.requests) != 0 {
		t.Fatal("cancel spent acrobatic movement")
	}
	u.send("/step")
	m.fail = true
	u.send("/confirm-step")
	m.fail = false
	u.send("/confirm-step")
	if len(m.requests) != 2 || m.requests[0].ActionID != m.requests[1].ActionID || m.requests[0].ExpectedRevision != "ruled-step" {
		t.Fatal("acrobatic movement retry did not preserve the exact action")
	}
}

func (m *rulingMock) PreviewHearingContacts(_ context.Context, _ uuid.UUID) ([]game.HearingContact, error) {
	m.hearingReads++
	return m.hearing, nil
}
func TestTUIPrivateHearingProjection(t *testing.T) {
	token := uuid.New()
	m := &rulingMock{owner: uuid.New(), hearing: []game.HearingContact{{Token: token, Label: "Audible contact (15 ft)", DistanceFeet: 15}}}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(uuid.New())
	u.send("/gm hearing")
	if m.hearingReads != 0 {
		t.Fatal("foreign private projection")
	}
	u.a.enableRulings(m.owner)
	u.send("/gm hearing")
	u.shows("Audible contact (15 ft)")
	u.shows(token.String())
	if m.hearingReads != 1 || len(m.writes) != 0 {
		t.Fatal("private projection wrote or called twice")
	}
}

func (m *rulingMock) DeclareSwimHour(_ context.Context, _, owner uuid.UUID, d game.SwimHourDeclaration) (*game.SwimHourRuling, error) {
	if owner == m.owner && d.Actor == m.actor && d.Location == m.from && d.Revision == "current-swim" && d.Validate() == nil && *d.Depth == 101 && d.Check == "required-passed" {
		m.writes = append(m.writes, "swim-hour")
	}
	return &game.SwimHourRuling{SwimHourDeclaration: d}, nil
}

func (m *rulingMock) DeclareAltitude(_ context.Context, _, owner uuid.UUID, d game.AltitudeDeclaration) (*game.AltitudeResidence, error) {
	if owner == m.owner && d.Actor == m.actor && d.Location == m.from && d.Revision == "current-altitude" && d.Validate() == nil && *d.Feet == 10000 && !*d.Native {
		m.writes = append(m.writes, "altitude")
	}
	return &game.AltitudeResidence{}, nil
}

func (m *rulingMock) DeclareBurningContact(_ context.Context, _, owner uuid.UUID, d game.BurningContactDeclaration) (*game.BurningHazard, error) {
	if owner == m.owner && d.Actor == m.actor && d.Location == m.from && d.Revision == "current-fire" && d.Validate() == nil {
		if !m.burning && d.Object == m.to && !*d.Ground {
			m.writes = append(m.writes, "burning")
			m.burning = true
		}
		if m.burning && d.Object == uuid.Nil && *d.Ground {
			m.writes = append(m.writes, "ground")
		}
	}
	return &game.BurningHazard{}, nil
}

func (m *rulingMock) DeclareAir(_ context.Context, _, owner uuid.UUID, d game.AirDeclaration) (*srd521.SuffocationReceipt, error) {
	if owner == m.owner && d.Actor == m.actor && d.Location == m.from && d.Revision == "current-air" && d.Validate() == nil {
		m.writes = append(m.writes, d.Mode)
		if d.Mode == srd521.BreathingMode {
			m.air = nil
		} else {
			m.air = &game.SuffocationView{Mode: d.Mode, BreathSeconds: 30, Remaining: 30}
			if d.Mode == srd521.ChokingMode {
				m.air.Remaining = 0
			}
		}
	}
	return &srd521.SuffocationReceipt{Reason: "Source-bound breathing ruling saved."}, nil
}

func (m *rulingMock) DeclareWeather(_ context.Context, _, owner uuid.UUID, d game.WeatherDeclaration) (*engine.WeatherRulingReceipt, error) {
	if owner == m.owner && d.Actor == m.actor && d.Location == m.from && d.Revision == "current-weather" && d.Validate() == nil {
		if d.Object == m.to {
			m.flameMode = d.Mode
			m.writes = append(m.writes, "flame")
		}
		if d.Object == uuid.Nil {
			m.weatherMode = d.Mode
			m.writes = append(m.writes, d.Mode)
		}
	}
	return &engine.WeatherRulingReceipt{Reason: "Known weather recorded."}, nil
}

func (m *rulingMock) DeclareBackpackVolume(_ context.Context, _, owner, actor, item uuid.UUID, volume int64) error {
	if owner == m.owner && actor == m.actor && item == m.to && volume == 1000 {
		m.writes = append(m.writes, "volume")
	}
	return nil
}
func TestTUIBackpackMeasurement(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.send("/gm backpack-volume " + m.to.String() + " 1000")
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if len(m.writes) != 0 {
		t.Fatal(m.writes)
	}
	u.send("/gm backpack-volume " + m.to.String() + " 1000")
	u.send("/confirm-gm")
	u.send("/confirm-gm")
	if len(m.writes) != 1 {
		t.Fatal(m.writes)
	}
}

func (m *rulingMock) SetMinorIllusionRuling(_ context.Context, _, owner, actor uuid.UUID, d srd521.MinorIllusionRuling) error {
	if owner == m.owner && actor == m.actor && d.Scene == m.from && d.Valid() {
		m.writes = append(m.writes, "minor-illusion")
	}
	return nil
}
func TestTUIMinorIllusionRuling(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	n := 30
	yes := true
	d := srd521.MinorIllusionRuling{Scene: m.from, Point: "Bell", Sound: "Ring", Volume: "loud", Distance: &n, ClearPath: &yes, Pattern: "discrete", Offsets: []int{0, 30}, Observers: []uuid.UUID{m.to}}
	raw, _ := json.Marshal(d)
	u.send("/gm illusion " + string(raw))
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel authored")
	}
	u.send("/gm illusion " + string(raw))
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "minor-illusion" {
		t.Fatalf("ruling %+v", m.writes)
	}
}

func (m *rulingMock) SetMajorImageRuling(_ context.Context, _, owner, actor uuid.UUID, d srd521.MajorImageRuling) error {
	if owner == m.owner && actor == m.actor && d.Scene == m.from && d.Valid() {
		m.writes = append(m.writes, "major-image")
	}
	return nil
}
func TestTUIMajorImageRuling(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	n := 120
	yes := true
	d := srd521.MajorImageRuling{Scene: m.from, Point: "Arch", Distance: &n, ClearPath: &yes, Visible: &yes, Kind: "phenomenon", Dimensions: []int{20, 20, 20}, Appearance: "Golden blaze", Sound: "Crackle", Smell: "Cedar smoke", Temperature: "warm", Observers: []uuid.UUID{m.to}}
	raw, _ := json.Marshal(d)
	u.send("/gm major-image " + string(raw))
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/gm major-image " + string(raw))
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "major-image" {
		t.Fatalf("ruling %+v", m.writes)
	}
}

func (m *rulingMock) SetMajorImageMoveRuling(_ context.Context, _, owner, actor uuid.UUID, d srd521.MajorImageMoveRuling) error {
	if owner == m.owner && actor == m.actor && d.Destination.Scene == m.from && d.Destination.ValidMove() {
		m.writes = append(m.writes, "major-image-move")
	}
	return nil
}
func TestTUIMajorImageMoveRuling(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	n := 120
	no := false
	cast := uuid.New()
	d := srd521.MajorImageMoveRuling{Cast: cast, FromAction: cast, PriorPoint: "Old point", CurrentDistance: &n, Destination: srd521.MajorImageRuling{Scene: m.from, Point: "New point", Distance: &n, ClearPath: &no, Visible: &no, Kind: "creature", Dimensions: []int{6, 4, 3}, Appearance: "Walking figure", Sound: "Good evening", Smell: "Cedar", Temperature: "neutral", Observers: []uuid.UUID{m.to}}}
	raw, _ := json.Marshal(d)
	u.send("/gm major-image-move " + string(raw))
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/gm major-image-move " + string(raw))
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "major-image-move" {
		t.Fatalf("ruling %+v", m.writes)
	}
}

func (m *rulingMock) SetSilentImageRuling(_ context.Context, _, owner, actor uuid.UUID, d srd521.MajorImageRuling) error {
	if owner == m.owner && actor == m.actor && d.Scene == m.from && d.Valid() {
		m.writes = append(m.writes, "silent-image")
	}
	return nil
}
func TestTUISilentImageRuling(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	n := 60
	yes := true
	d := srd521.MajorImageRuling{Spell: srd521.SilentImageSpell, Scene: m.from, Point: "Arch", Distance: &n, ClearPath: &yes, Visible: &yes, Kind: "phenomenon", Dimensions: []int{15, 15, 15}, Appearance: "Golden blaze", Observers: []uuid.UUID{m.to}}
	raw, _ := json.Marshal(d)
	u.send("/gm silent-image " + string(raw))
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/gm silent-image " + string(raw))
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "silent-image" {
		t.Fatalf("ruling %+v", m.writes)
	}
}

func (m *rulingMock) SetSilentImageMoveRuling(_ context.Context, _, owner, actor uuid.UUID, d srd521.MajorImageMoveRuling) error {
	if owner == m.owner && actor == m.actor && d.Destination.Scene == m.from && d.Destination.ValidMove() {
		m.writes = append(m.writes, "silent-image-move")
	}
	return nil
}
func TestTUISilentImageMoveRuling(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	n := 60
	no := false
	cast := uuid.New()
	d := srd521.MajorImageMoveRuling{Cast: cast, FromAction: cast, PriorPoint: "Old point", CurrentDistance: &n, Destination: srd521.MajorImageRuling{Spell: srd521.SilentImageSpell, Scene: m.from, Point: "New point", Distance: &n, ClearPath: &no, Visible: &no, Kind: "creature", Dimensions: []int{6, 4, 3}, Appearance: "Walking figure", Observers: []uuid.UUID{m.to}}}
	raw, _ := json.Marshal(d)
	u.send("/gm silent-image-move " + string(raw))
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/gm silent-image-move " + string(raw))
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "silent-image-move" {
		t.Fatalf("ruling %+v", m.writes)
	}
}

func (m *rulingMock) SetScriptRead(_ context.Context, _, owner, actor uuid.UUID, r srd521.ScriptReadRuling) error {
	if owner == m.owner && actor == m.actor && r.Item == m.to && r.Valid(m.from) && r.ClearReadWithin(120) && *r.Distance == 120 && r.EffectKnown != nil && *r.EffectKnown {
		m.writes = append(m.writes, "script-read")
	}
	return nil
}
func TestTUIScriptReadRuling(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	cmd := "/gm script-read " + m.to.String() + " 120 readable clear known-effect"
	u.send(cmd)
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if len(m.writes) != 0 {
		t.Fatal("inert cancellation wrote")
	}
	u.send("/gm script-read " + m.to.String() + " -1 readable clear known-effect")
	u.send("/confirm-gm")
	if len(m.writes) != 0 {
		t.Fatal("invalid measurement wrote")
	}
	u.send(cmd)
	u.shows("120 feet")
	u.send("/confirm-gm")
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "script-read" {
		t.Fatal(m.writes)
	}
}

func (m *rulingMock) SetDisguiseSelfRuling(_ context.Context, _, owner, actor uuid.UUID, d srd521.DisguiseRuling) error {
	if owner == m.owner && actor == m.actor && d.Scene == m.from && d.Valid() {
		m.writes = append(m.writes, "disguise-self")
	}
	return nil
}
func TestTUIDisguiseSelfRuling(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	d := srd521.DisguiseRuling{Scene: m.from, Actual: srd521.DisguiseBody{HeightInches: 66, Arrangement: "two-arms-two-legs"}, Apparent: srd521.DisguiseBody{HeightInches: 78, Arrangement: "two-arms-two-legs"}, Appearance: "A merchant", Build: "heavier", Observers: []uuid.UUID{m.to}}
	raw, _ := json.Marshal(d)
	u.send("/gm disguise-self " + string(raw))
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/gm disguise-self " + string(raw))
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "disguise-self" {
		t.Fatalf("ruling %+v", m.writes)
	}
}

func (m *rulingMock) SetDisguiseAudience(_ context.Context, _, owner, actor uuid.UUID, d srd521.DisguiseAudience) error {
	if owner == m.owner && actor == m.actor && d.Scene == m.from && d.Valid() {
		m.writes = append(m.writes, "disguise-audience")
	}
	return nil
}
func TestTUIDisguiseAudienceRuling(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	d := srd521.DisguiseAudience{Cast: uuid.New(), Scene: m.from, Observers: []uuid.UUID{m.to}}

	raw, _ := json.Marshal(d)
	u.send("/gm disguise-audience " + string(raw))
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/gm disguise-audience " + string(raw))
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "disguise-audience" {
		t.Fatalf("ruling %+v", m.writes)
	}
}

func (m *rulingMock) SetSeemingRuling(_ context.Context, _, owner, actor uuid.UUID, d srd521.SeemingRuling) error {
	if owner == m.owner && actor == m.actor && d.Scene == m.from && d.Valid() {
		m.writes = append(m.writes, "seeming")
	}
	return nil
}
func TestTUISeemingRuling(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	d := srd521.SeemingRuling{Scene: m.from, Recipients: []srd521.SeemingRecipient{{Recipient: m.to, Disguise: srd521.DisguiseRuling{Scene: m.from, Actual: srd521.DisguiseBody{HeightInches: 66, Arrangement: "two-arms-two-legs"}, Apparent: srd521.DisguiseBody{HeightInches: 78, Arrangement: "two-arms-two-legs"}, Appearance: "Merchant", Build: "same"}}}}
	raw, _ := json.Marshal(d)
	u.send("/gm seeming " + string(raw))
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/gm seeming " + string(raw))
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "seeming" {
		t.Fatalf("writes %+v", m.writes)
	}
}

func (m *rulingMock) DeclareSunburstOverlap(_ context.Context, _, owner uuid.UUID, d game.SunburstOverlapDeclaration) error {
	if owner == m.owner && d.Actor == m.actor && d.Location == m.from && d.Revision == m.sunburstRevision && d.Valid() && *d.Centers == 45 {
		m.writes = append(m.writes, "sunburst")
	}
	return nil
}
func TestTUISunburstOverlapCancelAndConfirm(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New(), sunburstRevision: "own-darkness8"}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	u.shows("Darkness slot 8")
	u.send("/gm sunburst-overlap -1")
	u.send("/confirm-gm")
	u.send("/gm sunburst-overlap 45")
	u.shows("contained")
	u.send("/cancel-gm")
	u.send("/confirm-gm")
	if len(m.writes) != 0 {
		t.Fatal("canceled ruling wrote")
	}
	u.send("/gm sunburst-overlap 45")
	u.send("/confirm-gm")
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "sunburst" {
		t.Fatal(m.writes)
	}
}

func (m *rulingMock) SetSeemingAudience(_ context.Context, _, owner, actor uuid.UUID, d srd521.DisguiseAudience) error {
	if owner == m.owner && actor == m.actor && d.Scene == m.from && d.Valid() {
		m.writes = append(m.writes, "seeming-audience")
	}
	return nil
}
func TestTUISeemingAudienceRuling(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	d := srd521.DisguiseAudience{Cast: uuid.New(), Scene: m.from, Observers: []uuid.UUID{m.to}, TouchObservers: []uuid.UUID{m.to}}
	raw, _ := json.Marshal(d)
	u.send("/gm seeming-audience " + string(raw))
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel wrote")
	}
	u.send("/gm seeming-audience " + string(raw))
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "seeming-audience" {
		t.Fatalf("writes %+v", m.writes)
	}
}

func (m *rulingMock) SetProgrammedDiscoveryAudience(_ context.Context, _, owner, actor uuid.UUID, d srd521.ProgrammedAudience) error {
	if owner == m.owner && actor == m.actor && d.Scene == m.from && d.Valid() {
		m.writes = append(m.writes, "programmed-audience")
	}
	return nil
}
func TestTUIProgrammedDiscoveryAudience(t *testing.T) {
	m := &rulingMock{owner: uuid.New(), actor: uuid.New(), from: uuid.New(), to: uuid.New()}
	u := newExplorationTUI(t, &m.explorationMock)
	u.a.engine = m
	u.a.campaign.CreatedBy = dbutil.ToPgtype(m.owner)
	u.a.campaign.Status = "active"
	u.a.campaign.RulesVersion = "srd-5.2.1"
	u.a.enableRulings(m.owner)
	u.send("/gm")
	yes := true
	d := srd521.ProgrammedAudience{Cast: uuid.New(), Point: uuid.New(), Playback: uuid.New(), Scene: m.from, Witnesses: []srd521.ProgrammedWitness{{Actor: m.to, Sees: &yes, Hears: &yes, Reachable: &yes}}}
	raw, _ := json.Marshal(d)
	u.send("/gm programmed-discovery " + string(raw))
	u.send("/cancel-gm")
	if len(m.writes) != 0 {
		t.Fatal("cancel")
	}
	u.send("/gm programmed-discovery " + string(raw))
	u.send("/confirm-gm")
	if len(m.writes) != 1 || m.writes[0] != "programmed-audience" {
		t.Fatalf("writes %+v", m.writes)
	}
}

func (m *rulingMock) DeclareGround(_ context.Context, _, owner uuid.UUID, d game.GroundDeclaration) (*engine.GroundRulingReceipt, error) {
	if owner == m.owner && d.Actor == m.actor && d.Location == m.from && d.Revision == "current-ground" && d.Refusal() == "" {
		m.writes = append(m.writes, "ground "+d.Mode)
	}
	return &engine.GroundRulingReceipt{}, nil
}
