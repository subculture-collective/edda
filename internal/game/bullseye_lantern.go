package game

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

const BullseyeKey = "srd521_bullseye_beam"

type BullseyeRuling struct {
	Actor    uuid.UUID `json:"actor_id"`
	Location uuid.UUID `json:"location_id"`
	Revision string    `json:"revision"`
	RulingID uuid.UUID `json:"ruling_id,omitempty"`
	Lantern  uuid.UUID `json:"lantern_id"`
	// Explicitly adjudicated targets inside this particular actual cone, not
	// a guessed omnidirectional radius.
	Inside []uuid.UUID `json:"inside"`
}

// BullseyeTarget is one creature or object in the lantern's cone, where it was ruled to be.
type BullseyeTarget struct {
	ID       uuid.UUID `json:"target_id"`
	Revision string    `json:"target_revision"`
	Distance int       `json:"distance_feet"`
}
type BullseyeMark struct {
	Ruling  BullseyeRuling   `json:"ruling"`
	Targets []BullseyeTarget `json:"targets"`
}
type BullseyeFacts struct {
	Lanterns []RulingExit
	Targets  []MartialTarget
}

func (r BullseyeRuling) Validate() error {
	if r.Actor == uuid.Nil || r.Location == uuid.Nil || r.Revision == "" || r.Lantern == uuid.Nil || r.Inside == nil {
		return fmt.Errorf("Choose one actual carried Bullseye Lantern and explicitly known cone membership.")
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range r.Inside {
		if id == uuid.Nil || seen[id] {
			return fmt.Errorf("Invalid member.")
		}
		seen[id] = true
	}
	return nil
}
func ReadBullseyeRuling(stats []byte) (*BullseyeMark, error) {
	var env struct {
		Mark *BullseyeMark `json:"srd521_bullseye_beam"`
	}
	if err := json.Unmarshal(stats, &env); err != nil {
		return nil, err
	}
	if env.Mark != nil && (env.Mark.Ruling.Validate() != nil || env.Mark.Ruling.RulingID == uuid.Nil) {
		return nil, fmt.Errorf("Invalid saved Bullseye cone")
	}
	return env.Mark, nil
}
func BullseyeFingerprint(m BullseyeMark) string { return cantripDigest(m) }
func ReadBullseyeFacts(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, lock bool) (*BullseyeFacts, error) {
	inv, err := readLampInventory(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	f := &BullseyeFacts{}
	for _, i := range inv {
		if i.Identity == srd521.EquipmentIdentityForSlug(srd521.BullseyeLantern) && i.Quantity == 1 {
			f.Lanterns = append(f.Lanterns, RulingExit{ID: i.ID, Name: "Bullseye Lantern"})
		}
	}
	if len(f.Lanterns) == 0 {
		return f, nil
	}
	ts, err := readMartialTargets(ctx, db, c, pc, lock)
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		if t.Space.Validate() == nil && t.Space.Revision != "" && t.Space.DistanceFeet != nil && *t.Space.DistanceFeet <= 120 && t.Space.Cover != "total" && t.Space.LineOfSight != nil && *t.Space.LineOfSight {
			f.Targets = append(f.Targets, t)
		}
	}
	return f, nil
}
func BullseyeRevision(pc domain.PlayerCharacter, f *BullseyeFacts, e *combat.Encounter) string {
	if pc.CurrentLocationID == nil || pc.HP <= 0 || pc.Status != "active" || len(f.Lanterns) == 0 || e != nil && e.Status == "active" {
		return ""
	}
	old, err := ReadBullseyeRuling(pc.Stats)
	if err != nil {
		return ""
	}
	return cantripDigest([]any{pc.ID, pc.CurrentLocationID, f, old})
}
func BindBullseye(r BullseyeRuling, pc domain.PlayerCharacter, f *BullseyeFacts, e *combat.Encounter) (*BullseyeMark, error) {
	if r.Validate() != nil || r.Actor != pc.ID || pc.CurrentLocationID == nil || r.Location != *pc.CurrentLocationID || r.Revision != BullseyeRevision(pc, f, e) || r.Revision == "" {
		return nil, fmt.Errorf("Refresh the actual Bullseye Lantern scene.")
	}
	found := false
	for _, l := range f.Lanterns {
		if l.ID == r.Lantern {
			found = true
		}
	}
	if !found {
		return nil, fmt.Errorf("Choose your actual carried lantern.")
	}
	m := &BullseyeMark{Ruling: r, Targets: []BullseyeTarget{}}
	for _, id := range r.Inside {
		found = false
		for _, t := range f.Targets {
			if t.ID == id {
				m.Targets = append(m.Targets, BullseyeTarget{ID: id, Revision: t.Space.Revision, Distance: *t.Space.DistanceFeet})
				found = true
			}
		}
		if !found {
			return nil, fmt.Errorf("Only explicitly known current cone targets can be selected.")
		}
	}
	return m, nil
}
func VerifyBullseye(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, m *BullseyeMark) (bool, error) {
	var yes bool
	err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'='gm_bullseye_lantern' AND tool_calls->0->'Arguments'->>'receipt_id'=$2 AND tool_calls->0->'Arguments'->>'fingerprint'=$3)`, campaign, m.Ruling.RulingID.String(), BullseyeFingerprint(*m)).Scan(&yes)
	return yes, err
}
func ReadLiveBullseye(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, now int, lock bool) (*BullseyeMark, error) {
	m, err := ReadBullseyeRuling(pc.Stats)
	if err != nil || m == nil {
		return nil, err
	}
	if m.Ruling.Actor != pc.ID || pc.CurrentLocationID == nil || m.Ruling.Location != *pc.CurrentLocationID {
		return nil, nil
	}
	valid, err := VerifyBullseye(ctx, db, campaign, m)
	if err != nil || !valid {
		return nil, err
	}
	inv, err := readLampInventory(ctx, db, campaign, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	for _, i := range inv {
		if i.ID == m.Ruling.Lantern && i.Identity == srd521.EquipmentIdentityForSlug(srd521.BullseyeLantern) && i.Quantity == 1 {
			_, burning, err := i.Fuel.At(now)
			if err == nil && burning {
				return m, nil
			}
		}
	}
	return nil, nil
}
func BullseyeAt(m *BullseyeMark, target MartialTarget, space combat.Space) (combat.Space, bool) {
	if m == nil {
		return space, false
	}
	for _, t := range m.Targets {
		if t.ID == target.ID && t.Revision == target.Space.Revision && target.Space.DistanceFeet != nil && *target.Space.DistanceFeet == t.Distance {
			return space.Illuminated(60, 60)
		}
	}
	return space, false
}
