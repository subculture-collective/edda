package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// packMeasureFeet bounds a measured distance to the pack.
const packMeasureFeet = 10000

const (
	PackMoveKey      = "srd521_spectral_pack_move"
	PackPlacementKey = "srd521_spectral_pack_placement"
	PackRangeKey     = "srd521_spectral_pack_range"
	PackMarkKey      = "srd521_spectral_pack"
)

type PackRuling struct {
	Actor      uuid.UUID  `json:"actor_id"`
	Scene      uuid.UUID  `json:"location_id"`
	Revision   string     `json:"revision"`
	Cast       *uuid.UUID `json:"cast_id,omitempty"`
	Distance   *int       `json:"distance_feet"`
	Unoccupied *bool      `json:"unoccupied,omitempty"`
	Visible    *bool      `json:"visible,omitempty"`
	Clear      *bool      `json:"clear_path,omitempty"`
	Form       string     `json:"form,omitempty"`
	// Travel is a pack move's length, and Creatures the creatures within 10
	// feet of its destination that the caster can see.
	Travel    *int        `json:"travel_feet,omitempty"`
	Creatures []uuid.UUID `json:"creature_ids"`
}

func (r PackRuling) Valid() bool {
	if r.Actor == uuid.Nil || r.Scene == uuid.Nil || r.Revision == "" || r.Distance == nil || *r.Distance < 0 {
		return false
	}
	destination := r.Unoccupied != nil && *r.Unoccupied && r.Visible != nil && *r.Visible && r.Clear != nil && *r.Clear
	switch {
	case r.Travel != nil:
		seen := map[uuid.UUID]bool{}
		for _, id := range r.Creatures {
			if id == uuid.Nil || seen[id] {
				return false
			}
			seen[id] = true
		}
		return r.Cast != nil && *r.Cast != uuid.Nil && *r.Travel >= 1 && *r.Travel <= srd521.ConjurePackMoveFeet &&
			*r.Distance <= packMeasureFeet && destination && r.Form == "" && r.Creatures != nil
	case r.Creatures != nil:
		return false
	case r.Cast != nil:
		return *r.Cast != uuid.Nil && *r.Distance <= packMeasureFeet && r.Unoccupied == nil && r.Visible == nil && r.Clear == nil && r.Form == ""
	}
	return *r.Distance <= srd521.ConjureAnimalsRange && destination && slices.Contains([]string{"wolves", "serpents", "birds"}, r.Form)
}

type PackMark struct {
	Actor uuid.UUID `json:"actor_id"`
	Cast  uuid.UUID `json:"cast_id"`
	Scene uuid.UUID `json:"location_id"`
	Form  string    `json:"form"`
	Start int       `json:"start"`
	End   int       `json:"end"`
}

func (m PackMark) Digest() string { return packHash(m) }

type PackRange struct {
	Cast     uuid.UUID `json:"cast_id"`
	Distance int       `json:"distance_feet"`
	Revision string    `json:"revision"`
}
type PackPlacement struct {
	Ruling   PackRuling `json:"ruling"`
	Revision string     `json:"revision"`
}

func packHash(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func PackPose(pc domain.PlayerCharacter, e *combat.Encounter) string {
	if pc.CurrentLocationID == nil || pc.Status != "active" || pc.HP <= 0 {
		return ""
	}
	if e != nil && e.Status != "active" {
		e = nil
	}
	return packHash([]any{pc.ID, pc.CurrentLocationID, pc.UpdatedAt, e})
}
func ProposedPackPose(pc domain.PlayerCharacter, e *combat.Encounter, stamp time.Time) string {
	pc.UpdatedAt = stamp
	return PackPose(pc, e)
}
func ReadLivePack(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int) *PackMark {
	var m PackMark
	var outer struct {
		Build srd521.Build `json:"srd521"`
	}
	if pc.CurrentLocationID == nil || !readContact(pc.Stats, PackMarkKey, &m) || m.Actor != pc.ID || m.Scene != *pc.CurrentLocationID ||
		m.Cast == uuid.Nil || now < m.Start || now >= m.End || m.End-m.Start != srd521.ConjureAnimalsSeconds || json.Unmarshal(pc.Stats, &outer) != nil ||
		outer.Build.Casting == nil {
		return nil
	}
	c := outer.Build.Casting.Concentration
	if c == nil || c.ID != m.Cast.String() || c.Spell != srd521.ConjureAnimalsSpell || c.StartedAt != m.Start || c.ExpiresAt != m.End {
		return nil
	}
	var input, digest string
	if db.QueryRow(ctx, `SELECT player_input,final_result#>>'{AppliedToolCalls,0,Result,receipt,conjure_animals,digest}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, m.Cast).Scan(&input, &digest) != nil || digest != m.Digest() {
		return nil
	}
	var req struct {
		ActionID uuid.UUID    `json:"action_id"`
		Intent   ActionIntent `json:"intent"`
	}
	raw, ok := strings.CutPrefix(input, "Prepared action: ")
	if !ok || json.Unmarshal([]byte(raw), &req) != nil || req.ActionID != m.Cast || req.Intent.ActorID != pc.ID || req.Intent.EntryID != srd521.ConjureAnimalsSpell || req.Intent.Kind != srd521.SpellCast || req.Intent.SlotLevel < 3 {
		return nil
	}
	return &m
}
func PackStrengthCast(ctx context.Context, db statedb.DBTX, campaign, actor uuid.UUID, now int, enc *combat.Encounter) (string, error) {
	_, pc, err := ReadActionSnapshot(ctx, db, campaign, actor, uuid.Nil, false)
	if err != nil {
		return "", err
	}
	m := ReadLivePack(ctx, db, campaign, pc, now)
	if m == nil {
		return "", nil
	}
	if enc == nil {
		enc, err = ReadEncounter(ctx, db, campaign)
		if err != nil {
			return "", err
		}
	}
	var r PackRange
	if m == nil || !readContact(pc.Stats, PackRangeKey, &r) || r.Cast != m.Cast || r.Distance < 0 || r.Distance > srd521.ConjureAnimalsSaveRange || r.Revision == "" || r.Revision != PackPose(pc, enc) {
		return "", nil
	}
	return m.Cast.String(), nil
}
func PackAuthor(pc domain.PlayerCharacter) bool {
	var raw struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &raw) != nil || raw.Build.Class != "ranger" {
		return false
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	return err == nil && srd521.CohortEntitledAt(&raw.Build, srd521.CasterClassLevel(sheet), srd521.ConjureAnimalsSpell)
}
func prepareConjureAnimals(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, p *CohortPlan) (string, error) {
	var r PackPlacement
	enc, err := ReadEncounter(ctx, db, campaign.ID)
	if err != nil {
		return "", err
	}
	c, err := srd521.DecodeConditions(pc.Stats)
	if err != nil || c.IsIncapacitated() || c.Has(srd521.ConditionBlinded) || !readContact(pc.Stats, PackPlacementKey, &r) ||
		!r.Ruling.Valid() || r.Ruling.Cast != nil || r.Ruling.Actor != pc.ID || pc.CurrentLocationID == nil || r.Ruling.Scene != *pc.CurrentLocationID || r.Revision == "" || r.Revision != PackPose(pc, enc) {
		return "Conjure Animals needs the current visible unoccupied clear-path placement within 60 feet.", nil
	}
	p.Pack = &r
	p.Targets = []CohortTarget{{ID: pc.ID, Kind: "self", Name: "Ruled spectral pack placement", Raw: pc.Stats}}
	return "", nil
}
