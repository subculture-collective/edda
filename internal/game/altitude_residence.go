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

const AltitudeResidenceKey = "srd521_altitude_residence"

type AltitudeDeclaration struct {
	Actor    uuid.UUID `json:"actor_id"`
	Location uuid.UUID `json:"location_id"`
	Revision string    `json:"revision"`
	Feet     *int      `json:"feet"`
	Native   *bool     `json:"native"`
}

func (d AltitudeDeclaration) Validate() error {
	if d.Actor == uuid.Nil || d.Location == uuid.Nil || d.Revision == "" || d.Feet == nil || *d.Feet < 0 || d.Native == nil {
		return fmt.Errorf("Declare known current elevation and whether the actor is native to this elevation.")
	}
	return nil
}

type AltitudeResidence struct {
	ID       uuid.UUID `json:"id"`
	Location uuid.UUID `json:"location_id"`
	Feet     int       `json:"feet"`
	Native   bool      `json:"native"`
	Since    int       `json:"since"`
}

func (r *AltitudeResidence) Acclimated(now int) bool {
	return r != nil && srd521.AltitudeAcclimated(r.Feet, now-r.Since, r.Native)
}
func AltitudeRevision(pc domain.PlayerCharacter, now int, encounter *combat.Encounter) string {
	if pc.CurrentLocationID == nil || pc.Status != "active" || pc.HP <= 0 || now < 0 || (encounter != nil && encounter.Status == "active") {
		return ""
	}
	raw, err := json.Marshal([]any{pc, now})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("altitude-v1:%x", sha256.Sum256(raw))
}
func ReadAltitudeResidence(stats []byte) (*AltitudeResidence, error) {
	var env struct {
		Residence *AltitudeResidence `json:"srd521_altitude_residence"`
	}
	if err := json.Unmarshal(stats, &env); err != nil {
		return nil, err
	}
	r := env.Residence
	if r != nil && (r.ID == uuid.Nil || r.Location == uuid.Nil || r.Feet < 0 || r.Since < 0) {
		return nil, fmt.Errorf("invalid altitude residence")
	}
	return r, nil
}

// A route's explicit altitude describes the entire leg including its two
// endpoints. Require a matching actual continuous residence declaration for
// every enrolled traveller. Unknown or mismatched elevations cannot bypass
// a known exposure. An acclamation boundary inside a leg must be split.
func travelAltitude(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, plan *srd521.TravelPlan, now int) (int, *AltitudeResidence, string, error) {
	r, err := ReadAltitudeResidence(pc.Stats)
	if err != nil {
		return 0, nil, "An enrolled traveller's altitude record is unreadable.", nil
	}
	if r != nil && (pc.CurrentLocationID == nil || r.Location != *pc.CurrentLocationID || r.Since > now) {
		return 0, nil, "An enrolled traveller's altitude record is stale.", nil
	}
	if plan.AltitudeFeet == nil {
		if r != nil && r.Feet >= srd521.HighAltitudeFeet {
			return 0, nil, "Declare the route's actual elevation before travel from high altitude.", nil
		}
		return 1, nil, "", nil
	}
	if *plan.AltitudeFeet < 0 {
		return 0, nil, "The route elevation is invalid.", nil
	}
	if r == nil || r.Feet != *plan.AltitudeFeet {
		return 0, nil, "Every enrolled traveller needs a matching current altitude declaration.", nil
	}
	var present bool
	if err := db.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM locations WHERE campaign_id=$1 AND id=$2)", campaign, r.Location).Scan(&present); err != nil {
		return 0, nil, "", err
	}
	if !present {
		return 0, nil, "Altitude location unavailable.", nil
	}
	mult := srd521.AltitudeTravelMultiplier(r.Feet, now-r.Since, r.Native)
	if mult == 2 && r.Acclimated(now+plan.Seconds-1) {
		return 0, nil, "Acclimation would begin during the route; split at that boundary.", nil
	}
	result := *r
	return mult, &result, "", nil
}
