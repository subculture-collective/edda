package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const FlamingSphereRulingKey = "srd521_flaming_sphere_ruling"

type SphereLightTarget struct {
	ID       uuid.UUID `json:"target_id"`
	Distance int       `json:"distance_feet"`
}
type FlamingSphereRuling struct {
	Actor        uuid.UUID           `json:"actor_id"`
	Location     uuid.UUID           `json:"location_id"`
	Revision     string              `json:"revision"`
	RulingID     uuid.UUID           `json:"ruling_id,omitempty"`
	Distance     *int                `json:"distance_feet"`
	Diameter     int                 `json:"diameter_feet"`
	Ground       *bool               `json:"ground"`
	Unoccupied   *bool               `json:"unoccupied"`
	ClearPath    *bool               `json:"clear_path"`
	Contacts     []uuid.UUID         `json:"contacts"`
	LightTargets []SphereLightTarget `json:"light_targets"`
}

func (r FlamingSphereRuling) Validate() error {
	if r.Actor == uuid.Nil || r.Location == uuid.Nil || r.Revision == "" || r.Distance == nil || *r.Distance < 0 || *r.Distance > srd521.FlamingSphereRange || r.Diameter != srd521.FlamingSphereDiameter || r.Ground == nil || !*r.Ground || r.Unoccupied == nil || !*r.Unoccupied || r.ClearPath == nil || !*r.ClearPath || r.Contacts == nil || r.LightTargets == nil {
		return fmt.Errorf("Rule an actual unoccupied ground space within 60 feet, 5-foot DIAMETER, and explicitly name touching objects and point-to-target light distances.")
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range r.Contacts {
		if id == uuid.Nil || seen[id] {
			return fmt.Errorf("Invalid or duplicate object contact.")
		}
		seen[id] = true
	}
	seen = map[uuid.UUID]bool{}
	for _, t := range r.LightTargets {
		if t.ID == uuid.Nil || seen[t.ID] || t.Distance < 0 || t.Distance > 10000 {
			return fmt.Errorf("Invalid or duplicate light target.")
		}
		seen[t.ID] = true
	}
	return nil
}

type FlamingSpherePlan struct {
	Ruling   FlamingSphereRuling
	Contacts []CohortTarget
	Lights   []SphereLiveLight
}
type SphereLiveLight struct {
	ID       uuid.UUID `json:"target_id"`
	Revision string    `json:"target_revision"`
	Distance int       `json:"distance_feet"`
}
type FlamingSphereMark struct {
	RulingID uuid.UUID         `json:"ruling_id"`
	Distance int               `json:"distance_feet"`
	Cast     uuid.UUID         `json:"cast_id"`
	Actor    uuid.UUID         `json:"actor_id"`
	Location uuid.UUID         `json:"location_id"`
	Start    int               `json:"start"`
	End      int               `json:"end"`
	Lights   []SphereLiveLight `json:"lights"`
}

func (m FlamingSphereMark) Digest() string { return sphereDigest(m) }
func sphereDigest(v any) string {
	b, e := json.Marshal(v)
	if e != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func ReadFlamingSphereRuling(stats []byte) (*FlamingSphereRuling, error) {
	var w struct {
		Rule *FlamingSphereRuling `json:"srd521_flaming_sphere_ruling"`
	}
	if err := json.Unmarshal(stats, &w); err != nil {
		return nil, err
	}
	if w.Rule != nil && (w.Rule.Validate() != nil || w.Rule.RulingID == uuid.Nil) {
		return nil, fmt.Errorf("Invalid Flaming Sphere ruling")
	}
	return w.Rule, nil
}
func FlamingSphereFingerprint(r FlamingSphereRuling) string { return sphereDigest(r) }
func FlamingSphereFacts(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]CohortTarget, []MartialTarget, error) {
	objects, err := readCohortObjects(ctx, db, c, pc, nil, cohortNeeds{rangeFeet: 65}, lock)
	if err != nil {
		return nil, nil, err
	}
	eligible := []CohortTarget{}
	for _, o := range objects {
		if o.Object.Ignites() && !o.Burning {
			eligible = append(eligible, o)
		}
	}
	targets, err := readMartialTargets(ctx, db, c, pc, lock)
	if err != nil {
		return nil, nil, err
	}
	visible := []MartialTarget{}
	for _, t := range targets {
		if t.Space.Validate() == nil && t.Space.Cover != "total" && t.Space.LineOfSight != nil && *t.Space.LineOfSight && t.Space.Revision != "" {
			visible = append(visible, t)
		}
	}
	return eligible, visible, nil
}
func FlamingSpherePose(pc domain.PlayerCharacter, e *combat.Encounter, objects []CohortTarget, targets []MartialTarget, now int) string {
	if pc.CurrentLocationID == nil || pc.HP <= 0 || pc.Status != "active" || e != nil && e.Status == "active" {
		return ""
	}
	return sphereDigest([]any{pc.ID, pc.CurrentLocationID, pc.HP, objects, targets, now})
}
func FlamingSphereRevision(pc domain.PlayerCharacter, pose string) string {
	if pose == "" {
		return ""
	}
	r, err := ReadFlamingSphereRuling(pc.Stats)
	if err != nil {
		return ""
	}
	return sphereDigest([]any{pose, r})
}
func MatchFlamingSphere(r FlamingSphereRuling, pc domain.PlayerCharacter, pose string, objects []CohortTarget, targets []MartialTarget) (*FlamingSpherePlan, error) {
	if r.Validate() != nil || r.Actor != pc.ID || pc.CurrentLocationID == nil || r.Location != *pc.CurrentLocationID || pose == "" || r.Revision != pose {
		return nil, fmt.Errorf("Refresh the actual ground placement.")
	}
	p := &FlamingSpherePlan{Ruling: r}
	for _, id := range r.Contacts {
		var found bool
		for _, o := range objects {
			if o.ID == id {
				p.Contacts = append(p.Contacts, o)
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("Every contacted object must be known, flammable, unworn and uncarried.")
		}
	}
	for _, v := range r.LightTargets {
		var found bool
		for _, t := range targets {
			if t.ID == v.ID {
				// Distances are explicit GM facts, not inferred geometry. Reject
				// a contradictory triangle rather than grant impossible light.
				if t.Space.DistanceFeet == nil {
					return nil, fmt.Errorf("Unresolved caster-to-target distance.")
				}
				a, b := *r.Distance, *t.Space.DistanceFeet
				lower := a - b
				if lower < 0 {
					lower = -lower
				}
				if v.Distance < lower || v.Distance > a+b {
					return nil, fmt.Errorf("Sphere-to-target distance contradicts known scene distances.")
				}
				p.Lights = append(p.Lights, SphereLiveLight{ID: v.ID, Revision: t.Space.Revision, Distance: v.Distance})
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("Light needs actual known target facts measured from the sphere point.")
		}
	}
	return p, nil
}
func verifySphereRuling(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, r FlamingSphereRuling) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'='gm_flaming_sphere' AND tool_calls->0->'Arguments'->>'receipt_id'=$2 AND tool_calls->0->'Arguments'->>'fingerprint'=$3)`, campaign, r.RulingID.String(), FlamingSphereFingerprint(r)).Scan(&ok)
	return ok, err
}
func prepareFlamingSphere(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan, now int, lock bool) (string, error) {
	r, err := ReadFlamingSphereRuling(pc.Stats)
	if err != nil {
		return "", err
	}
	if r == nil {
		return "Flaming Sphere needs an actual GM ground placement and point-based light facts.", nil
	}
	ok, err := verifySphereRuling(ctx, db, c.ID, *r)
	if err != nil {
		return "", err
	}
	if !ok {
		return "Flaming Sphere lacks a committed GM placement ruling.", nil
	}
	e, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return "", err
	}
	objects, targets, err := FlamingSphereFacts(ctx, db, c, pc, lock)
	if err != nil {
		return "", err
	}
	p.FlamingSphere, err = MatchFlamingSphere(*r, pc, FlamingSpherePose(pc, e, objects, targets, now), objects, targets)
	if err != nil {
		return err.Error(), nil
	}
	for _, o := range p.FlamingSphere.Contacts {
		known, _, _, err := RainIgnition(ctx, db, c.ID, o)
		if err != nil {
			return "", err
		}
		if !known {
			return "Refresh actual weather exposure of the contacted object.", nil
		}
	}
	p.Targets = []CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}
	return "", nil
}
func ReadFlamingSphereMark(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int) (*FlamingSphereMark, error) {
	var w struct {
		Mark  *FlamingSphereMark `json:"srd521_flaming_sphere"`
		Build srd521.Build       `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &w); err != nil {
		return nil, err
	}
	m := w.Mark
	if m == nil || w.Build.Casting == nil || w.Build.Casting.Concentration == nil || pc.CurrentLocationID == nil {
		return nil, nil
	}
	c := w.Build.Casting.Concentration
	if m.Cast == uuid.Nil || m.RulingID == uuid.Nil || m.Distance < 0 || m.Distance > srd521.FlamingSphereRange || m.Actor != pc.ID || m.Location != *pc.CurrentLocationID || m.Start > now || m.End <= now || m.End-m.Start != srd521.FlamingSphereSeconds || c.Spell != srd521.FlamingSphereSpell || c.ID != m.Cast.String() || c.StartedAt != m.Start || c.ExpiresAt != m.End {
		return nil, nil
	}
	var raw []byte
	err := db.QueryRow(ctx, `SELECT final_result#>'{AppliedToolCalls,0,Result,receipt,flaming_sphere}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, m.Cast).Scan(&raw)
	if err != nil {
		return nil, nil
	}
	var receipt srd521.FlamingSphereCastReceipt
	if json.Unmarshal(raw, &receipt) != nil || receipt.Cast != m.Cast || receipt.Digest != m.Digest() || receipt.Expires != m.End || receipt.Diameter != 5 || receipt.Bright != 20 || receipt.Dim != 20 {
		return nil, nil
	}
	return m, nil
}
func SphereLightAt(m *FlamingSphereMark, target MartialTarget, space combat.Space) (combat.Space, bool) {
	if m == nil {
		return space, false
	}
	for _, t := range m.Lights {
		if t.ID == target.ID && t.Revision == target.Space.Revision {
			before := space.DistanceFeet
			space.DistanceFeet = &t.Distance
			out, lit := space.Illuminated(srd521.FlamingSphereBright, srd521.FlamingSphereDim)
			out.DistanceFeet = before
			return out, lit
		}
	}
	return space, false
}

func HasLiveSphereConcentration(stats []byte, now int) bool {
	var w struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(stats, &w) != nil || w.Build.Casting == nil || w.Build.Casting.Concentration == nil {
		return false
	}
	c := w.Build.Casting.Concentration
	return c.Spell == srd521.FlamingSphereSpell && c.StartedAt <= now && c.ExpiresAt > now
}

// A stationary sphere has no qualified combat movement or turn damage yet.
// A different acting character cannot start an encounter in its same scene.
func SceneHasLiveSphere(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int) (bool, error) {
	if HasLiveSphereConcentration(pc.Stats, now) {
		return true, nil
	}
	if pc.CurrentLocationID == nil {
		return false, nil
	}
	rows, err := db.Query(ctx, `SELECT stats FROM player_characters WHERE campaign_id=$1 AND stats#>>'{srd521_flaming_sphere,location_id}'=$2::text AND status='active' AND id<>$3 AND stats#>>'{srd521,casting,concentration,spell}'=$4`, campaign, *pc.CurrentLocationID, pc.ID, srd521.FlamingSphereSpell)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return false, err
		}
		if HasLiveSphereConcentration(raw, now) {
			return true, nil
		}
	}
	return false, rows.Err()
}
