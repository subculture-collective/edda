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
	"slices"
	"strings"
)

const OilSquareRulingKey = "srd521_oil_square_ruling"

type OilSquareRuling struct {
	Actor    uuid.UUID   `json:"actor_id"`
	Location uuid.UUID   `json:"location_id"`
	Revision string      `json:"revision"`
	RulingID uuid.UUID   `json:"ruling_id,omitempty"`
	Square   *uuid.UUID  `json:"square_id,omitempty"`
	Distance *int        `json:"distance_feet"`
	Size     int         `json:"size_feet"`
	Level    *bool       `json:"level"`
	Members  []uuid.UUID `json:"members"`
	// Step states that Members describe the result of the confirmed next
	// ordinary paid 5-foot player step, not an assumed positional change.
	Step bool `json:"next_step"`
}

func (r OilSquareRuling) Validate() error {
	if r.Actor == uuid.Nil || r.Location == uuid.Nil || r.Revision == "" || r.Distance == nil || *r.Distance < 0 || r.Size != 5 || r.Level == nil || !*r.Level || r.Members == nil {
		return fmt.Errorf("Declare one actual level 5-foot square, its known distance and complete membership.")
	}
	if r.Square == nil && (r.Step || *r.Distance > 5) {
		return fmt.Errorf("A new Oil square must be level ground within 5 feet.")
	}
	if r.Square != nil && *r.Square == uuid.Nil {
		return fmt.Errorf("Choose the actual Oil square.")
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range r.Members {
		if id == uuid.Nil || seen[id] {
			return fmt.Errorf("Choose unique known encounter creatures.")
		}
		seen[id] = true
	}
	return nil
}
func ReadOilSquareRuling(stats []byte) (*OilSquareRuling, error) {
	var env struct {
		Rule *OilSquareRuling `json:"srd521_oil_square_ruling"`
	}
	if err := json.Unmarshal(stats, &env); err != nil {
		return nil, err
	}
	if env.Rule != nil {
		if err := env.Rule.Validate(); err != nil || env.Rule.RulingID == uuid.Nil {
			return nil, fmt.Errorf("Invalid saved Oil square ruling")
		}
	}
	return env.Rule, nil
}
func OilSquarePose(pc domain.PlayerCharacter, e *combat.Encounter) string {
	if pc.CurrentLocationID == nil || !e.OilSquareFixture() || !e.Active().Player || e.Active().ID != pc.ID || e.Active().HP <= 0 || e.Reaction == nil || e.Reaction.Pending != nil {
		return ""
	}
	raw, err := json.Marshal([]any{pc.ID, *pc.CurrentLocationID, e})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("oil-square-pose-v1:%x", sha256.Sum256(raw))
}
func OilSquareRevision(pc domain.PlayerCharacter, e *combat.Encounter) string {
	pose := OilSquarePose(pc, e)
	if pose == "" {
		return ""
	}
	r, err := ReadOilSquareRuling(pc.Stats)
	if err != nil {
		return ""
	}
	raw, err := json.Marshal([]any{pose, r})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("oil-square-ruling-v1:%x", sha256.Sum256(raw))
}
func (r OilSquareRuling) Matches(pc domain.PlayerCharacter, e *combat.Encounter) bool {
	if r.Actor != pc.ID || pc.CurrentLocationID == nil || r.Location != *pc.CurrentLocationID || r.Revision != OilSquarePose(pc, e) {
		return false
	}
	if e.OilSquare == nil && r.Square != nil || e.OilSquare != nil && (r.Square == nil || *r.Square != e.OilSquare.ID) {
		return false
	}
	for _, id := range r.Members {
		if !slices.ContainsFunc(e.Actors, func(a combat.EncounterActor) bool { return a.ID == id && (a.Player || !e.Unseen(a.ID)) }) {
			return false
		}
	}
	if r.Step && e.OilSquare != nil {
		for _, a := range e.Actors {
			if !a.Player && slices.Contains(r.Members, a.ID) != slices.Contains(e.OilSquare.Members, a.ID) {
				return false
			}
		}
	}

	return true
}

func OilSquareRulingFingerprint(r *OilSquareRuling) string {
	raw, err := json.Marshal(r)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}
func VerifyOilSquareRuling(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, r *OilSquareRuling) (bool, error) {
	if r == nil || r.RulingID == uuid.Nil {
		return false, nil
	}
	var exists bool
	err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'='gm_oil_square' AND tool_calls->0->'Arguments'->>'receipt_id'=$2 AND tool_calls->0->'Arguments'->>'fingerprint'=$3)`, campaign, r.RulingID.String(), OilSquareRulingFingerprint(r)).Scan(&exists)
	return exists, err
}

type OilSquarePlan struct {
	Ruling     OilSquareRuling
	Item       uuid.UUID
	Properties []byte
	Quantity   int
	Ignite     bool
}

func prepareOilSquare(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, result *StoredAction, lock bool) (*StoredAction, error) {
	p := result.Preview
	p.Reason = "Oil space needs a current GM-confirmed level 5-foot square and actual encounter turn."
	ignite := strings.HasSuffix(intent.EntryID, srd521.OilSquareIgnite)
	suffix := srd521.OilSquarePour
	if ignite {
		suffix = srd521.OilSquareIgnite
	}
	id, err := uuid.Parse(strings.TrimSuffix(intent.EntryID, suffix))
	if err != nil || id == uuid.Nil || intent.EntryID != id.String()+suffix || intent != (ActionIntent{ActorID: pc.ID, Kind: srd521.ItemUse, EntryID: intent.EntryID}) || pc.UserID != c.CreatedBy {
		return result, nil
	}
	e, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	r, err := ReadOilSquareRuling(pc.Stats)
	if err != nil {
		return nil, err
	}
	if r == nil || r.Step || !r.Matches(pc, e) || *r.Distance > 5 {
		return result, nil
	}
	valid, err := VerifyOilSquareRuling(ctx, db, c.ID, r)
	if err != nil {
		return nil, err
	}
	if !valid {
		p.Reason = "Oil square lacks an actual GM ruling receipt."
		return result, nil
	}
	if ignite {
		if e.OilSquare == nil || e.OilSquare.Ignited || e.OilSquare.LastRuling == r.RulingID {
			p.Reason = "Choose the currently ruled unlit Oil square within 5 feet."
			return result, nil
		}
	} else if e.OilSquare != nil {
		p.Reason = "An actual Oil square already exists."
		return result, nil
	}
	w, err := ReadScenePrecipitation(ctx, db, c.ID, pc.CurrentLocationID)
	if err != nil {
		return nil, err
	}
	if ignite && w != nil && w.Mode == srd521.HeavyRain {
		p.Reason = "Heavy rain extinguishes exposed flame."
		return result, nil
	}
	rows, err := readLampInventory(ctx, db, c.ID, pc.ID, lock)
	if err != nil {
		return nil, err
	}
	plan := &OilSquarePlan{Ruling: *r, Item: id, Ignite: ignite}
	want := srd521.EquipmentIdentityForSlug("oil")
	if ignite {
		want = srd521.EquipmentIdentityForSlug("tinderbox")
	}
	for _, row := range rows {
		if row.ID == id && row.Identity == want && row.Quantity > 0 && (ignite || !row.Equipped) {
			plan.Properties, plan.Quantity = row.Properties, row.Quantity
		}
	}
	if plan.Quantity == 0 {
		p.Reason = "Choose the carried Oil flask or a genuine Tinderbox for this operation."
		return result, nil
	}
	if !ignite {
		gear, err := readGear(ctx, db, c.ID, pc.ID, lock)
		if err != nil {
			return nil, err
		}
		packed, err := packedOwner(gear, id)
		if err != nil {
			return nil, err
		}
		if packed != uuid.Nil {
			p.Reason = "Take the Oil out of its container before pouring it."
			return result, nil
		}
	}
	now, err := ReadSpellClock(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	result.Clock = now
	raw, err := json.Marshal([]any{p.ExpectedRevision, intent, e, r, plan, w, now})
	if err != nil {
		return nil, err
	}
	p.ExpectedRevision = fmt.Sprintf("oil-square-action-v1:%x", sha256.Sum256(raw))
	p.Available = true
	p.Reason = ""
	p.Targets = nil
	p.CostStatus = "fixture-only"
	p.SourceIDs = []string{srd521.OilSquareSource}
	if ignite {
		p.Options = []string{"Light the exposed Oil square with the carried Tinderbox as a Bonus Action. It burns through the end of this turn two rounds later; actual entry or turn end causes 5 Fire once per creature per turn."}
		p.Costs = []ActionCost{{ResourceID: "bonus-action", Amount: 1}}
		p.SourceIDs = append(p.SourceIDs, srd521.EquipmentIdentityForSlug("tinderbox"))
	} else {
		p.Options = []string{"Pour one Oil flask onto the actual ruled level 5-foot square within 5 feet as a Utilize action. It remains unlit; ignition is separate."}
		p.Costs = []ActionCost{{ResourceID: "action", Amount: 1}, {ResourceID: "item:" + id.String(), Amount: 1}}
	}
	result.Encounter = e
	result.Item = &ItemPlan{ItemID: id, OilSquare: plan, Encounter: true, Bonus: ignite}
	return result, nil
}

// bindOilSquare consumes only a current source ruling, before the encounter
// spends movement. During a live square every actual ordinary step must have
// a fresh and exact GM membership declaration.
func bindOilSquare(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, e *combat.Encounter, a *StoredAction, intent ActionIntent) error {
	if e == nil || e.OilSquare == nil || e.Status != "active" {
		return nil
	}
	p := a.Preview
	if !e.OilSquareFixture() {
		p.Available = false
		p.Reason = "Pouring oil on a square needs a fight on open ground with one known creature."
		return nil
	}
	r, err := ReadOilSquareRuling(pc.Stats)
	if err != nil {
		return err
	}
	fresh := r != nil && r.RulingID != e.OilSquare.LastRuling
	step := intent.Kind == combat.EncounterMove
	if intent.Kind == combat.EncounterApproach || intent.Kind == combat.EncounterRetreat || intent.Kind == combat.EncounterBlinkSteps || intent.Kind == combat.EncounterMount || intent.Kind == combat.EncounterDragonWings || intent.Kind == combat.EncounterDraconicFlight || intent.Kind == combat.EncounterCloudsJaunt || a.Cohort != nil && (a.Cohort.Teleport != nil || a.Cohort.Area != nil) {
		p.Available = false
		p.Reason = "Oil square membership needs a separately ruled ordinary 5-foot step."
		return nil
	}
	if step && !fresh {
		p.Available = false
		p.Reason = "Ask the GM for the actual next Oil square occupancy before moving."
		return nil
	}
	if fresh {
		valid, err := VerifyOilSquareRuling(ctx, db, campaign, r)
		if err != nil {
			return err
		}
		if !valid {
			p.Available = false
			p.Reason = "Oil square lacks an actual GM ruling receipt."
			return nil
		}
		if e.OilSquare.Ignited && !r.Step && !slices.Equal(r.Members, e.OilSquare.Members) && intent.Kind != combat.EncounterEndTurn {
			p.Available = false
			p.Reason = "Settle an explicitly observed Oil square membership change with the next turn end."
			return nil
		}
		if !r.Matches(pc, e) || r.Step != step {
			p.Available = false
			p.Reason = "Refresh the exact current Oil square membership for this action."
			return nil
		}
		a.OilMembership = r
		b, err := json.Marshal([]any{p.ExpectedRevision, r})
		if err != nil {
			return err
		}
		p.ExpectedRevision = fmt.Sprintf("oil-square-members-v1:%x", sha256.Sum256(b))
	}
	return nil
}
