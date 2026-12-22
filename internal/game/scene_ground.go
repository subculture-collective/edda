package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// GroundTool names the owner's ruling on what a whole scene's ground is made
// of. The latest one for a location holds, like the weather ruling.
const GroundTool = "gm_scene_ground"

// SceneGround is that ruling: srd521.GroundStone or srd521.GroundOther.
type SceneGround struct {
	ID       uuid.UUID `json:"id"`
	Location uuid.UUID `json:"location_id"`
	Mode     string    `json:"mode"`
}

// ReadSceneGround is the ruling on a location's ground, or nil without one.
func ReadSceneGround(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, location *uuid.UUID) (*SceneGround, error) {
	if location == nil {
		return nil, nil
	}
	var raw []byte
	err := db.QueryRow(ctx, `SELECT tool_calls->0->'Arguments' FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'=$2 AND tool_calls->0->'Arguments'->>'location_id'=$3 ORDER BY turn_number DESC LIMIT 1`, campaign, GroundTool, location.String()).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var g SceneGround
	if !exactFields(raw, "id", "location_id", "mode") || json.Unmarshal(raw, &g) != nil || g.ID == uuid.Nil || g.Location != *location || !groundMode(g.Mode) {
		return nil, fmt.Errorf("unreadable whole-scene ground")
	}
	return &g, nil
}

func groundMode(mode string) bool { return mode == srd521.GroundStone || mode == srd521.GroundOther }

// Ground is the ruled material, or "" without a ruling.
func (g *SceneGround) Ground() string {
	if g == nil {
		return ""
	}
	return g.Mode
}

// GroundDeclaration is the owner's request to rule on the whole scene's ground.
type GroundDeclaration struct {
	Actor    uuid.UUID `json:"actor_id"`
	Location uuid.UUID `json:"location_id"`
	Revision string    `json:"revision"`
	Mode     string    `json:"mode"`
}

// Refusal is why the ruling can't be recorded as it is, or "".
func (d GroundDeclaration) Refusal() string {
	if d.Actor == uuid.Nil || d.Location == uuid.Nil || d.Revision == "" {
		return "Choose a current actor and scene."
	}
	if !groundMode(d.Mode) {
		return "Say whether the ground of the whole scene is stone or something else."
	}
	return ""
}

// GroundRevision is "" for a character the ruling makes no difference to: only
// a Dwarf's Stonecunning asks what the ground is made of.
func GroundRevision(pc domain.PlayerCharacter, g *SceneGround) string {
	if pc.CurrentLocationID == nil || srd521.SpeciesNamed(pc.Stats) != "dwarf" {
		return ""
	}
	raw, err := json.Marshal([]any{pc.ID, pc.CurrentLocationID, g})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("ground-ruling-v1:%x", sha256.Sum256(raw))
}
