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

const TinderboxFireRulingKey = "srd521_tinderbox_fire"
const TinderboxFireSuffix = ":tinderbox-fire"

// A GM identifies actual ready fuel on an already known ordinary object.
// Exposed fuel is a Bonus Action. Other prepared fires need a full minute.
type TinderboxFireRuling struct {
	Actor    uuid.UUID `json:"actor_id"`
	Location uuid.UUID `json:"location_id"`
	Revision string    `json:"revision"`
	Target   uuid.UUID `json:"target_id"`
	Fuel     string    `json:"fuel"`
	RulingID uuid.UUID `json:"ruling_id,omitempty"`
}

func (r TinderboxFireRuling) Validate() error {
	if r.Actor == uuid.Nil || r.Location == uuid.Nil || r.Target == uuid.Nil || r.Revision == "" || (r.Fuel != "exposed" && r.Fuel != "prepared-unexposed") {
		return fmt.Errorf("Choose actual known ready exposed or prepared nonexposed fuel.")
	}
	return nil
}
func ReadTinderboxFireRuling(stats []byte) (*TinderboxFireRuling, error) {
	var w struct {
		R *TinderboxFireRuling `json:"srd521_tinderbox_fire"`
	}
	if err := json.Unmarshal(stats, &w); err != nil {
		return nil, err
	}
	if w.R != nil {
		if err := w.R.Validate(); err != nil || w.R.RulingID == uuid.Nil {
			return nil, fmt.Errorf("Invalid saved fire ruling")
		}
	}
	return w.R, nil
}
func TinderboxFireObjects(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]CohortTarget, error) {
	objects, err := readCohortObjects(ctx, db, c, pc, nil, cohortNeeds{rangeFeet: 5}, lock)
	if err != nil {
		return nil, err
	}
	out := []CohortTarget{}
	for _, o := range objects {
		if !o.Burning && o.Object.Ignites() && o.Object.Magical != nil && !*o.Object.Magical {
			out = append(out, o)
		}
	}
	return out, nil
}
func TinderboxFirePose(pc domain.PlayerCharacter, e *combat.Encounter, objects []CohortTarget, clock int, w *ScenePrecipitation) string {
	if pc.CurrentLocationID == nil || pc.Status != "active" || pc.HP <= 0 || len(objects) == 0 {
		return ""
	}
	if e != nil && e.Status == "active" {
		a := e.Active()
		if a == nil || !a.Player || a.ID != pc.ID || a.HP <= 0 || e.Reaction == nil || e.Reaction.Pending != nil || e.AlertSwap {
			return ""
		}
	}
	raw, err := json.Marshal([]any{pc.ID, pc.CurrentLocationID, pc.HP, e, objects, clock, w})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("tinderbox-fire-pose-v1:%x", sha256.Sum256(raw))
}
func TinderboxFireRevision(pc domain.PlayerCharacter, pose string) string {
	if pose == "" {
		return ""
	}
	old, err := ReadTinderboxFireRuling(pc.Stats)
	if err != nil {
		return ""
	}
	raw, err := json.Marshal([]any{pose, old})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("tinderbox-fire-ruling-v1:%x", sha256.Sum256(raw))
}
func TinderboxFireFingerprint(r *TinderboxFireRuling) string {
	b, err := json.Marshal(r)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}
func verifyTinderboxFireRuling(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, r *TinderboxFireRuling) (bool, error) {
	var exists bool
	err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'='gm_tinderbox_fire' AND tool_calls->0->'Arguments'->>'receipt_id'=$2 AND tool_calls->0->'Arguments'->>'fingerprint'=$3)`, campaign, r.RulingID.String(), TinderboxFireFingerprint(r)).Scan(&exists)
	return exists, err
}

type TinderboxFirePlan struct {
	Item    uuid.UUID
	Object  CohortTarget
	Ruling  TinderboxFireRuling
	Exposed bool
}

func prepareTinderboxFire(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, a *StoredAction, lock bool) (*StoredAction, error) {
	p := a.Preview
	p.Reason = "Lighting an actual fire requires a carried Tinderbox and a current GM ruling of known ready fuel."
	id, err := uuid.Parse(intent.EntryID[:len(intent.EntryID)-len(TinderboxFireSuffix)])
	if err != nil || id == uuid.Nil || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: intent.EntryID}) {
		return a, nil
	}
	inv, err := readLampInventory(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	found := false
	for _, i := range inv {
		if i.ID == id && i.Identity == srd521.EquipmentIdentityForSlug("tinderbox") && i.Quantity > 0 && !i.Equipped {
			found = true
		}
	}
	if !found {
		return a, nil
	}
	r, err := ReadTinderboxFireRuling(pc.Stats)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return a, nil
	}
	valid, err := verifyTinderboxFireRuling(ctx, db, c.ID, r)
	if err != nil {
		return nil, err
	}
	if !valid {
		return a, nil
	}
	e, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	objects, err := TinderboxFireObjects(ctx, db, c, pc, lock)
	if err != nil {
		return nil, err
	}
	now, err := ReadSpellClock(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	weather, err := ReadScenePrecipitation(ctx, db, c.ID, pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	if weather != nil && weather.Mode == srd521.HeavyRain {
		p.Reason = "Exposed ordinary fire cannot be lit in heavy rain."
		return a, nil
	}
	if r.Revision != TinderboxFirePose(pc, e, objects, now, weather) || r.Actor != pc.ID || pc.CurrentLocationID == nil || r.Location != *pc.CurrentLocationID {
		return a, nil
	}
	var target CohortTarget
	for _, o := range objects {
		if o.ID == r.Target {
			target = o
		}
	}
	if target.ID == uuid.Nil {
		return a, nil
	}
	exposed := r.Fuel == "exposed"
	if !exposed && e != nil && e.Status == "active" {
		p.Reason = "This other fire requires an entire uninterrupted minute outside an active encounter, never a Bonus Action."
		return a, nil
	}
	if exposed && e != nil && e.Status == "active" && !e.Budget.BonusAction {
		p.Reason = "The actual Bonus Action has already been spent."
		return a, nil
	}
	plan := &TinderboxFirePlan{Item: id, Object: target, Ruling: *r, Exposed: exposed}
	a.Clock = now
	b, err := json.Marshal([]any{p.ExpectedRevision, plan, inv, e, now, weather})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("tinderbox-fire-action-v1:%x", sha256.Sum256(b))
	p.Available, p.Reason, p.Targets, p.CostStatus = true, "", nil, "fixture-only"
	p.SourceIDs = []string{srd521.EquipmentIdentityForSlug("tinderbox")}
	p.Options = []string{fmt.Sprintf("Kindle the actual prepared fire at %s for one uninterrupted minute. No automatic damage.", target.Name)}
	p.Costs = []ActionCost{{ResourceID: "seconds", Amount: 60}}
	if exposed {
		p.Options = []string{fmt.Sprintf("Light the known exposed fuel at %s as a Bonus Action. No automatic damage.", target.Name)}
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
	}
	a.Encounter = e
	a.Item = &ItemPlan{ItemID: id, TinderboxFire: plan, Bonus: exposed, Encounter: exposed}
	return a, nil
}
