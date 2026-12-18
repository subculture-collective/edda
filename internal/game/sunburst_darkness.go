package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"strings"
)

const SunburstOverlapKey = "srd521_sunburst_overlap"
const SunburstOverlapTool = "gm_declare_sunburst_overlap"

// SunburstOverlapDeclaration records the actual current center separation.
// The opaque revision binds both current source areas and the real cast.
type SunburstOverlapDeclaration struct {
	Actor    uuid.UUID `json:"actor_id"`
	Location uuid.UUID `json:"location_id"`
	Revision string    `json:"revision"`
	Centers  *int      `json:"center_distance_feet"`
}

func (d SunburstOverlapDeclaration) Valid() bool {
	return d.Actor != uuid.Nil && d.Location != uuid.Nil && d.Revision != "" && d.Centers != nil && *d.Centers >= 0
}

type SunburstOverlap struct {
	SunburstOverlapDeclaration
	ID         uuid.UUID `json:"id"`
	CastID     string    `json:"cast_id"`
	SourceSlot int       `json:"source_slot"`
}
type SunburstDarknessSource struct {
	Revision   string
	CastID     string
	Slot       int
	MinCenters int
	MaxCenters int
}

// SunburstCurrentDarkness binds only the actual sole supported encounter
// Darkness source, owned by its current first-PC caster. It never guesses
// geometry or exposes an unknown caster/area. Other magical darkness or
// mismatched persisted sources require separate adjudication.
func SunburstCurrentDarkness(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, e *combat.Encounter, now int) (*SunburstDarknessSource, string, error) {
	var env struct {
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &env) != nil {
		return nil, "A qualified current spell area is required.", nil
	}
	var conc *srd521.Concentration
	var area *srd521.AreaCast
	if env.Build.Casting != nil {
		conc = env.Build.Casting.Concentration
		if env.Build.Casting.SpellCohort != nil {
			area = env.Build.Casting.SpellCohort.Area
		}
	}
	live := conc != nil && conc.Spell == srd521.DarknessSpell && conc.StartedAt <= now && now < conc.ExpiresAt
	magical := e != nil && e.Status == "active" && e.Zone != nil && e.Zone.Rule().MagicalDarkness
	if !live && !magical {
		return nil, "", nil
	}
	if magical && e.Zone.CasterID != pc.ID {
		return nil, "The current area's spell interaction requires separate adjudication.", nil
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil || !srd521.CohortEntitledAt(&env.Build, srd521.CasterClassLevel(sheet), srd521.SunburstSpell) {
		return nil, "The current area's spell interaction requires separate adjudication.", nil
	}
	reason := "Sunburst needs an authenticated current spell-created Darkness overlap ruling."
	if !live || !magical || pc.CurrentLocationID == nil || e.Zone.Spell != srd521.DarknessSpell || e.Zone.CasterID != pc.ID || e.Zone.CastID != conc.ID || area == nil || area.CastID != conc.ID || area.SlotLevel != e.Zone.Slot || e.Zone.Slot < 2 || e.Zone.Slot > 9 {
		return nil, reason, nil
	}
	if e.Active().ID != pc.ID || !e.Active().Player || e.Active().HP <= 0 {
		return nil, reason, nil
	}
	dark, _ := srd521.CohortSpellByID(srd521.DarknessSpell)
	burst, _ := srd521.CohortSpellByID(srd521.SunburstSpell)
	dr, ok := ReadAreaRuling(pc.Stats, pc.CurrentLocationID, dark, e.Zone.Slot)
	if !ok || dr.Size == nil || *dr.Size != 15 {
		return nil, reason, nil
	}
	sr, ok := ReadAreaRuling(pc.Stats, pc.CurrentLocationID, burst, 8)
	if !ok || sr.Size == nil || *sr.Size != 60 {
		return nil, reason, nil
	}
	// The live zone must have a real completed Darkness casting, not a
	// fabricated saved cast ID or a different spell's concentration.
	cast, err := uuid.Parse(conc.ID)
	if err != nil || cast == uuid.Nil {
		return nil, reason, nil
	}
	var input string
	var raw []byte
	err = db.QueryRow(ctx, `SELECT player_input,final_result#>'{AppliedToolCalls,0,Result,receipt}' FROM turn_attempts WHERE campaign_id=$1 AND id=$2 AND status='completed'`, campaign, cast).Scan(&input, &raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, reason, nil
	}
	if err != nil {
		return nil, "", err
	}
	var req struct {
		ActionID uuid.UUID    `json:"action_id"`
		Intent   ActionIntent `json:"intent"`
	}
	var rec srd521.CohortCastReceipt
	code, ok := strings.CutPrefix(input, "Prepared action: ")
	if !ok || json.Unmarshal([]byte(code), &req) != nil || json.Unmarshal(raw, &rec) != nil || req.ActionID != cast || req.Intent.ActorID != pc.ID || req.Intent.Kind != srd521.SpellCast || req.Intent.SlotLevel != e.Zone.Slot || rec.RulesVersion != "srd-5.2.1" || rec.Spell != srd521.DarknessSpell || rec.SlotLevel != e.Zone.Slot || rec.After == nil || rec.After.ID != conc.ID || rec.After.Spell != conc.Spell || rec.After.StartedAt != conc.StartedAt || rec.After.ExpiresAt != conc.ExpiresAt || rec.SlowCast != nil && rec.SlowCast.Failed {
		return nil, reason, nil
	}
	spell, _, ok := srd521.ParseCohortEntry(req.Intent.EntryID)
	if !ok || spell.ID != srd521.DarknessSpell {
		return nil, reason, nil
	}
	encoded, err := json.Marshal([]any{pc.ID, *pc.CurrentLocationID, conc, area, e, dr, sr, now})
	if err != nil {
		return nil, "", err
	}
	from, to := *dr.Distance, *sr.Distance
	return &SunburstDarknessSource{Revision: fmt.Sprintf("sunburst-overlap-v1:%x", sha256.Sum256(encoded)), CastID: conc.ID, Slot: e.Zone.Slot, MinCenters: max(from-to, to-from), MaxCenters: from + to}, "", nil
}

func ReadSunburstOverlap(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, e *combat.Encounter, now int) (*SunburstOverlap, string, error) {
	source, reason, err := SunburstCurrentDarkness(ctx, db, campaign, pc, e, now)
	if source == nil || reason != "" || err != nil {
		return nil, reason, err
	}
	reason = "Sunburst needs an authenticated current spell-created Darkness overlap ruling."
	var env struct {
		Ruling *SunburstOverlap `json:"srd521_sunburst_overlap"`
	}
	if json.Unmarshal(pc.Stats, &env) != nil || env.Ruling == nil {
		return nil, reason, nil
	}
	r := env.Ruling
	if !r.Valid() || r.ID == uuid.Nil || r.Actor != pc.ID || r.Location != *pc.CurrentLocationID || r.Revision != source.Revision || r.CastID != source.CastID || r.SourceSlot != source.Slot || *r.Centers < source.MinCenters || *r.Centers > source.MaxCenters {
		return nil, reason, nil
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return nil, "", err
	}
	var verified bool
	if err = db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'=$2 AND tool_calls->0->'Arguments'=$3::jsonb)`, campaign, SunburstOverlapTool, raw).Scan(&verified); err != nil {
		return nil, "", err
	}
	if !verified {
		return nil, reason, nil
	}
	if srd521.SunburstDarknessRelation(*r.Centers) == "partial" {
		return nil, "Sunburst partially crosses this Darkness sphere. Clipped remaining darkness needs a separate area owner; no cast is offered.", nil
	}
	return r, "", nil
}
