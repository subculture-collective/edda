package game

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const BurningHazardKey = "srd521_burning_hazard"

type BurningContactDeclaration struct {
	Actor    uuid.UUID `json:"actor_id"`
	Location uuid.UUID `json:"location_id"`
	Revision string    `json:"revision"`
	Object   uuid.UUID `json:"object_id"`
	Contact  *bool     `json:"contact"`
	Ground   *bool     `json:"ground"`
}

func (d BurningContactDeclaration) Validate() error {
	if d.Actor == uuid.Nil || d.Location == uuid.Nil || d.Revision == "" || d.Ground == nil {
		return fmt.Errorf("A current actor, scene, and explicit ground ruling are required.")
	}
	if d.Object == uuid.Nil {
		if d.Contact != nil || !*d.Ground {
			return fmt.Errorf("The ground ruling must confirm safe ground and cannot create fire.")
		}
	} else if d.Contact == nil || !*d.Contact {
		return fmt.Errorf("Rule that the creature caught fire from this object.")
	}
	return nil
}

type BurningHazard struct {
	ID             uuid.UUID            `json:"id"`
	OriginObject   uuid.UUID            `json:"origin_object"`
	OriginCast     uuid.UUID            `json:"origin_cast"`
	Started        srd521.TurnIdentity  `json:"started"`
	LastTick       *srd521.TurnIdentity `json:"last_tick,omitempty"`
	GroundRevision string               `json:"ground_revision,omitempty"`
}

func ReadBurningHazard(stats []byte) (*BurningHazard, error) {
	var env struct {
		Hazard *BurningHazard `json:"srd521_burning_hazard"`
	}
	if err := json.Unmarshal(stats, &env); err != nil {
		return nil, err
	}
	r := env.Hazard
	if r != nil && (r.ID == uuid.Nil || r.OriginObject == uuid.Nil || r.OriginCast == uuid.Nil || !r.Started.Valid() || r.LastTick != nil && !r.LastTick.Valid()) {
		return nil, fmt.Errorf("invalid burning hazard")
	}
	return r, nil
}

type BurningObjectChoice struct {
	ID      uuid.UUID `json:"id"`
	Name    string    `json:"name"`
	Cast    uuid.UUID `json:"-"`
	Stamp   string    `json:"-"`
	Profile string    `json:"-"`
}

func BurningOwnTurn(pc domain.PlayerCharacter, enc *combat.Encounter) bool {
	return pc.CurrentLocationID != nil && pc.Status == "active" && pc.HP > 0 && enc != nil && enc.Status == "active" && !enc.AlertSwap && enc.Active() != nil && enc.Active().Player && enc.Active().ID == pc.ID && enc.Reaction != nil && enc.Reaction.Pending == nil
}
func BurningGroundRevision(enc *combat.Encounter) string {
	if enc == nil || enc.Status != "active" || enc.Active() == nil || enc.Space == nil || enc.Space.Validate() != nil || enc.Mount != nil || enc.Active().WalkBeforeFlight > 0 || enc.Budget.SpecialMovement {
		return ""
	}
	raw, err := json.Marshal([]any{enc.TurnIdentity(), enc.Space, enc.Budget, enc.Active().ID, enc.Active().HP, enc.Active().Conditions})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("burning-ground-v1:%x", sha256.Sum256(raw))
}
func BurningRulingRevision(pc domain.PlayerCharacter, enc *combat.Encounter, objects []BurningObjectChoice) string {
	if !BurningOwnTurn(pc, enc) {
		return ""
	}
	facts := []any{pc, enc}
	for _, o := range objects {
		facts = append(facts, []any{o.ID, o.Cast, o.Stamp})
	}
	raw, err := json.Marshal(facts)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("burning-ruling-v1:%x", sha256.Sum256(raw))
}

// ReadBurningObjects admits only verified, visible objects known to the
// actor and currently ignited by a committed cast. It does not infer contact
// or fire on creatures from an attack or damage type.
func ReadBurningObjects(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]BurningObjectChoice, error) {
	objects, err := readCohortObjects(ctx, db, c, pc, nil, cohortNeeds{anywhere: true}, lock)
	if err != nil {
		return nil, err
	}
	out := []BurningObjectChoice{}
	for _, o := range objects {
		if !o.Burning || !o.Object.Ignites() || !*o.Object.Sight || o.Object.Cover == "total" {
			continue
		}
		var raw []byte
		err := db.QueryRow(ctx, `SELECT properties->'srd521_burning' FROM npcs WHERE id=$1 AND campaign_id=$2 AND location_id=$3`, o.ID, c.ID, *pc.CurrentLocationID).Scan(&raw)
		if err != nil {
			return nil, err
		}
		var source struct {
			Cast uuid.UUID `json:"cast_id"`
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if dec.Decode(&source) != nil || source.Cast == uuid.Nil {
			continue
		}
		committed, err := ValidIgnitionSource(ctx, db, c.ID, o.ID, source.Cast)
		if err != nil {
			return nil, err
		}
		if !committed {
			continue
		}
		data, _ := json.Marshal([]any{o.Raw, o.UpdatedAt, raw})
		out = append(out, BurningObjectChoice{ID: o.ID, Name: o.Name, Cast: source.Cast, Profile: FlameProfile(o.Object), Stamp: fmt.Sprintf("%x", sha256.Sum256(data))})
	}
	return out, nil
}

// ValidIgnitionSource checks an actual completed target-specific ignition, including after the flame is extinguished.
func ValidIgnitionSource(ctx context.Context, db statedb.DBTX, campaign, object, cast uuid.UUID) (bool, error) {
	var calls []byte
	if err := db.QueryRow(ctx, `SELECT calls FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, cast).Scan(&calls); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	// Verify the actual completed cast's target-specific ignition
	// receipt, not merely the existence of an arbitrary action UUID.
	var applied []struct{ Result json.RawMessage }
	if json.Unmarshal(calls, &applied) != nil {
		return false, nil
	}
	committed := false
	for _, call := range applied {
		var item struct {
			Receipt *srd521.ItemReceipt `json:"receipt"`
		}
		if json.Unmarshal(call.Result, &item) == nil && item.Receipt != nil {
			r := item.Receipt
			f := r.TinderboxFire
			if r.RulesVersion == "srd-5.2.1" && r.Kind == srd521.ItemUse && r.Item == "Tinderbox" && f != nil && f.Ignited && f.TargetID == object.String() && slices.Contains(r.SourceIDs, srd521.EquipmentIdentityForSlug("tinderbox")) && ((f.Fuel == "exposed" && f.Seconds == 0 && r.Action == "bonus" && r.TimeAfter == r.TimeBefore) || (f.Fuel == "prepared-unexposed" && f.Seconds == 60 && r.Action == "one-minute" && r.TimeAfter-r.TimeBefore == 60)) {
				committed = true
			}
		}
		var payload struct {
			Receipt *srd521.CohortCastReceipt `json:"receipt"`
		}
		// A bead that exploded as its spell ended has no cast of its own.
		var areas struct {
			Saves []srd521.AreaSaveReceipt `json:"spell_area_saves"`
		}
		if json.Unmarshal(call.Result, &areas) == nil && slices.ContainsFunc(areas.Saves, func(s srd521.AreaSaveReceipt) bool {
			return s.RulesVersion == "srd-5.2.1" && s.Trigger == srd521.BeadIgnites && s.CreatureID == object.String() && slices.Contains(s.SourceIDs, srd521.SourceID(srd521.DelayedBlastSpell))
		}) {
			committed = true
		}
		if json.Unmarshal(call.Result, &payload) != nil || payload.Receipt == nil {
			continue
		}
		receipt := payload.Receipt
		if receipt.RulesVersion != "srd-5.2.1" || receipt.Kind != srd521.SpellCast || receipt.Spell == "" || !slices.Contains(receipt.SourceIDs, srd521.SourceID(receipt.Spell)) {
			continue
		}
		for _, target := range receipt.Results {
			if target.TargetID == object.String() && (target.Outcome == "starts burning" || strings.HasSuffix(target.Outcome, "; it starts burning")) {
				committed = true
			}
		}
	}
	return committed, nil
}
