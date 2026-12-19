package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const DancingLightsRulingKey = "srd521_dancing_lights_ruling"
const DancingLightsOffsetKey = "srd521_dancing_lights_offset"

// DancingLightsOffset records the full movement interval since the last cast
// or light move. A light that crossed the 120-foot boundary stays gone even
// if the caster later returns.
type DancingLightsOffset struct {
	Current int `json:"current"`
	Min     int `json:"min"`
	Max     int `json:"max"`
}

type DancingLightTarget struct {
	ID       uuid.UUID `json:"target_id"`
	Position int       `json:"position_feet"`
	Revision string    `json:"revision"`
}

// Lights are ordered signed points along a declared axis from the caster.
// Form has one point. Targets are optional known scene facts for illumination.
type DancingLightsRuling struct {
	Actor     uuid.UUID            `json:"actor_id"`
	Location  uuid.UUID            `json:"location_id"`
	Revision  string               `json:"revision"`
	RulingID  uuid.UUID            `json:"ruling_id,omitempty"`
	Mode      string               `json:"mode"`
	Lights    []int                `json:"lights"`
	Targets   []DancingLightTarget `json:"targets,omitempty"`
	ClearPath *bool                `json:"clear_path"`
}

func (r DancingLightsRuling) Validate() error {
	if r.Actor == uuid.Nil || r.Location == uuid.Nil || r.Revision == "" || r.RulingID == uuid.Nil || r.ClearPath == nil || !*r.ClearPath || !slices.Contains([]string{"lights", "form"}, r.Mode) || len(r.Lights) == 0 || len(r.Lights) > 4 || r.Mode == "form" && len(r.Lights) != 1 {
		return fmt.Errorf("rule one to four light positions, or one humanlike form, with a clear path")
	}
	for i, point := range r.Lights {
		if point < -srd521.DancingLightsRange || point > srd521.DancingLightsRange || i > 0 && point <= r.Lights[i-1] {
			return fmt.Errorf("light positions must stay ordered and within 120 feet")
		}
		if len(r.Lights) > 1 && (i == 0 || point-r.Lights[i-1] > 20) && (i+1 == len(r.Lights) || r.Lights[i+1] > point+20) {
			return fmt.Errorf("each light needs a neighbor within 20 feet")
		}
	}
	seen := map[uuid.UUID]bool{}
	for _, target := range r.Targets {
		if target.ID == uuid.Nil || seen[target.ID] || target.Position < -srd521.DancingLightsRange || target.Position > srd521.DancingLightsRange || target.Revision == "" {
			return fmt.Errorf("each lit target needs one known current position")
		}
		seen[target.ID] = true
	}
	return nil
}

type DancingLightsPlan struct {
	Ruling DancingLightsRuling
	Prior  *DancingLightsMark
}
type DancingLightsMark struct {
	RulingID uuid.UUID            `json:"ruling_id"`
	Cast     uuid.UUID            `json:"cast_id"`
	Receipt  uuid.UUID            `json:"receipt_id"`
	Actor    uuid.UUID            `json:"actor_id"`
	Location uuid.UUID            `json:"location_id"`
	Mode     string               `json:"mode"`
	Start    int                  `json:"start"`
	End      int                  `json:"end"`
	Lights   []int                `json:"lights"`
	Targets  []DancingLightTarget `json:"targets,omitempty"`
}

func cantripDigest(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func (m DancingLightsMark) Digest() string { return cantripDigest(m) }

func (r DancingLightsRuling) Fingerprint() string { return cantripDigest(r) }

func ReadDancingLightsRuling(stats []byte) (*DancingLightsRuling, error) {
	var envelope struct {
		Rule *DancingLightsRuling `json:"srd521_dancing_lights_ruling"`
	}
	if err := json.Unmarshal(stats, &envelope); err != nil {
		return nil, err
	}
	if envelope.Rule != nil && envelope.Rule.Validate() != nil {
		return nil, fmt.Errorf("invalid Dancing Lights ruling")
	}
	return envelope.Rule, nil
}

func DancingLightsFacts(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]MartialTarget, error) {
	return readMartialTargets(ctx, db, c, pc, lock)
}

func DancingLightsPose(pc domain.PlayerCharacter, targets []MartialTarget, now int) string {
	if pc.CurrentLocationID == nil || pc.HP <= 0 || pc.Status != "active" {
		return ""
	}
	return cantripDigest([]any{pc.ID, pc.CurrentLocationID, pc.HP, targets, now})
}

func DancingLightsRevision(pc domain.PlayerCharacter, pose string) string {
	if pose == "" {
		return ""
	}
	return cantripDigest([]any{pc.ID, pose})
}

func MatchDancingLights(r DancingLightsRuling, pc domain.PlayerCharacter, pose string, targets []MartialTarget, prior *DancingLightsMark) (*DancingLightsPlan, error) {
	if err := r.Validate(); err != nil || r.Actor != pc.ID || pc.CurrentLocationID == nil || r.Location != *pc.CurrentLocationID || pose == "" || r.Revision != DancingLightsRevision(pc, pose) {
		return nil, fmt.Errorf("refresh the actual Dancing Lights placement")
	}
	for _, declared := range r.Targets {
		target, ok := dancingLightTarget(targets, declared.ID)
		if !ok || target.Space.DistanceFeet == nil || target.Space.Revision != declared.Revision || *target.Space.DistanceFeet != absDancingLight(declared.Position) {
			return nil, fmt.Errorf("each lit target needs current known distance facts")
		}
	}
	if prior != nil {
		if prior.Mode != r.Mode || len(prior.Lights) != len(r.Lights) {
			return nil, fmt.Errorf("moving Dancing Lights retains its form and number of lights")
		}
		for i, point := range r.Lights {
			if absDancingLight(point-prior.Lights[i]) > 60 {
				return nil, fmt.Errorf("each Dancing Light moves at most 60 feet")
			}
		}
	}
	return &DancingLightsPlan{Ruling: r, Prior: prior}, nil
}

func dancingLightTarget(targets []MartialTarget, id uuid.UUID) (MartialTarget, bool) {
	for _, target := range targets {
		if target.ID == id {
			return target, true
		}
	}
	return MartialTarget{}, false
}

func absDancingLight(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// The owner records a digest in the campaign history. A detached or
// edited sheet alone cannot supply a placement.
func hasCantripRuling(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, tool, id, fingerprint string) (bool, error) {
	var ok bool
	err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs
 WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'=$2
 AND tool_calls->0->'Arguments'->>'receipt_id'=$3
 AND tool_calls->0->'Arguments'->>'fingerprint'=$4)`, campaign, tool, id, fingerprint).Scan(&ok)
	return ok, err
}

func prepareDancingLights(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, now int, lock bool) (string, error) {
	r, err := ReadDancingLightsRuling(pc.Stats)
	if err != nil {
		return "", err
	}
	if r == nil {
		return "Dancing Lights needs actual GM light-placement facts.", nil
	}
	ok, err := hasCantripRuling(ctx, db, c.ID, "gm_dancing_lights", r.RulingID.String(), r.Fingerprint())
	if err != nil {
		return "", err
	}
	if !ok {
		return "Dancing Lights lacks a committed GM placement ruling.", nil
	}
	targets, err := DancingLightsFacts(ctx, db, c, pc, lock)
	if err != nil {
		return "", err
	}
	var prior *DancingLightsMark
	if plan.Choice == srd521.DancingLightsMove {
		prior, err = ReadLiveDancingLightsMark(ctx, db, c.ID, pc, now)
		if err != nil {
			return "", err
		}
		if prior == nil {
			return "Dancing Lights needs its current concentration and existing light form.", nil
		}
	} else if plan.Choice != r.Mode {
		return "Choose the declared Dancing Lights form.", nil
	}
	matched, err := MatchDancingLights(*r, pc, DancingLightsPose(pc, targets, now), targets, prior)
	if err != nil {
		return err.Error(), nil
	}
	plan.DancingLights = matched
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: pc.Stats}}
	return "", nil
}

func ReadDancingLightsMark(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int) (*DancingLightsMark, error) {
	var envelope struct {
		Mark  *DancingLightsMark `json:"srd521_dancing_lights"`
		Build srd521.Build       `json:"srd521"`
	}
	if err := json.Unmarshal(pc.Stats, &envelope); err != nil {
		return nil, err
	}
	m := envelope.Mark
	if m == nil || envelope.Build.Casting == nil || envelope.Build.Casting.Concentration == nil || pc.CurrentLocationID == nil {
		return nil, nil
	}
	c := envelope.Build.Casting.Concentration
	if m.Cast == uuid.Nil || m.Receipt == uuid.Nil || m.RulingID == uuid.Nil || m.Actor != pc.ID || m.Location != *pc.CurrentLocationID || m.Start > now || m.End <= now || m.End-m.Start != srd521.DancingLightsSeconds || c.Spell != srd521.DancingLightsSpell || c.ID != m.Cast.String() || c.StartedAt != m.Start || c.ExpiresAt != m.End {
		return nil, nil
	}
	var raw []byte
	if err := db.QueryRow(ctx, `SELECT final_result#>'{AppliedToolCalls,0,Result,receipt,dancing_lights}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, m.Receipt).Scan(&raw); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	var receipt srd521.DancingLightsReceipt
	if json.Unmarshal(raw, &receipt) != nil || receipt.Cast != m.Cast || receipt.Digest != m.Digest() || receipt.Expires != m.End || receipt.Dim != 10 || receipt.Points != len(m.Lights) {
		return nil, nil
	}
	return m, nil
}

// ApplyDancingLightsOffset keeps the receipt-backed mark immutable. Lights
// that leave the spell's 120-foot range vanish independently.
func ApplyDancingLightsOffset(mark *DancingLightsMark, offset DancingLightsOffset) *DancingLightsMark {
	if mark == nil {
		return nil
	}
	live := *mark
	live.Lights = nil
	for _, point := range mark.Lights {
		// The whole interval is checked. A departed light cannot reappear.
		if absDancingLight(point+offset.Min) <= srd521.DancingLightsRange && absDancingLight(point+offset.Max) <= srd521.DancingLightsRange {
			live.Lights = append(live.Lights, point+offset.Current)
		}
	}
	if len(live.Lights) == 0 {
		return nil
	}
	live.Targets = slices.Clone(mark.Targets)
	for i := range live.Targets {
		live.Targets[i].Position += offset.Current
	}
	return &live
}

func ReadLiveDancingLightsMark(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int) (*DancingLightsMark, error) {
	mark, err := ReadDancingLightsMark(ctx, db, campaign, pc, now)
	if err != nil || mark == nil {
		return mark, err
	}
	var envelope struct {
		Offset DancingLightsOffset `json:"srd521_dancing_lights_offset"`
	}
	if json.Unmarshal(pc.Stats, &envelope) != nil || envelope.Offset.Min > envelope.Offset.Current || envelope.Offset.Current > envelope.Offset.Max {
		return nil, nil
	}
	return ApplyDancingLightsOffset(mark, envelope.Offset), nil
}

func DancingLightsAt(mark *DancingLightsMark, target MartialTarget, space combat.Space) (combat.Space, bool) {
	if mark == nil {
		return space, false
	}
	for _, declared := range mark.Targets {
		if declared.ID == target.ID && declared.Revision == target.Space.Revision {
			for _, point := range mark.Lights {
				if absDancingLight(point-declared.Position) <= 10 && space.Light == combat.LightDark {
					out := space
					out.Light = combat.LightDim
					return out, true
				}
			}
		}
	}
	return space, false
}
