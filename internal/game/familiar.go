package game

import (
	"context"
	"encoding/json"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Find Familiar (docs/summons.md). The caster's one familiar is an NPC row with
// a summon bond (srd521.Summon, source find-familiar) and an ally ruling.
// Where a familiar appears is the GM's trusted ruling in the caster's stats
// (srd521.FamiliarSpaceKey): an unoccupied space the caster can see, at a
// distance. It stays a standing ruling, as the other scene rulings do.

// familiarSpaceRuling is the stored ruling of where a familiar can appear.
type familiarSpaceRuling struct {
	Profile    string    `json:"profile"`
	Location   uuid.UUID `json:"location_id"`
	Distance   *int      `json:"distance_feet"`
	Sight      *bool     `json:"line_of_sight"`
	Unoccupied *bool     `json:"unoccupied"`
}

// ReadFamiliarSpace reads the ruling for the caster's current scene, and the
// stored bytes for the preparation's revision. It is nil when there is none or
// it names another scene.
func ReadFamiliarSpace(stats []byte, location *uuid.UUID) (*srd521.FamiliarSpace, []byte) {
	var stored map[string]json.RawMessage
	var r familiarSpaceRuling
	if location == nil || json.Unmarshal(stats, &stored) != nil || !exactFields(stored[srd521.FamiliarSpaceKey], "profile", "location_id", "distance_feet", "line_of_sight", "unoccupied") || json.Unmarshal(stored[srd521.FamiliarSpaceKey], &r) != nil {
		return nil, nil
	}
	if r.Profile != srd521.FamiliarSpaceProfile || r.Location != *location || r.Distance == nil || r.Sight == nil || r.Unoccupied == nil {
		return nil, nil
	}
	return &srd521.FamiliarSpace{DistanceFeet: *r.Distance, Sight: *r.Sight, Unoccupied: *r.Unoccupied}, stored[srd521.FamiliarSpaceKey]
}

// FamiliarRow is the caster's recorded familiar.
type FamiliarRow struct {
	Target   CohortTarget
	Summon   srd521.Summon
	Alive    bool
	Location *uuid.UUID
	// Present reports a living, undismissed familiar at the caster's scene,
	// with its ruled distance.
	Present  bool
	Distance int
}

// ReadFamiliar reads the caster's familiar, or nil. A second familiar is an
// error: the spell allows one.
func ReadFamiliar(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter, lock bool) (*FamiliarRow, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,name,alive,COALESCE(hp,0),location_id,updated_at,properties FROM npcs WHERE campaign_id=$1 AND properties->'`+srd521.SummonKey+`'->>'source'=$2 AND properties->'`+srd521.SummonKey+`'->>'caster_id'=$3 ORDER BY id`+locking, campaignID, srd521.FindFamiliarSpell, pc.ID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*FamiliarRow
	for rows.Next() {
		f := &FamiliarRow{Target: CohortTarget{Kind: "familiar"}}
		if err := rows.Scan(&f.Target.ID, &f.Target.Name, &f.Alive, &f.Target.HP, &f.Location, &f.Target.UpdatedAt, &f.Target.Raw); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	switch len(out) {
	case 0:
		return nil, nil
	case 1:
	default:
		return nil, fmt.Errorf("more than one familiar is recorded")
	}
	f := out[0]
	var stored map[string]json.RawMessage
	if json.Unmarshal(f.Target.Raw, &stored) != nil {
		return nil, fmt.Errorf("unreadable familiar")
	}
	summon, err := srd521.DecodeSummon(stored[srd521.SummonKey])
	if err != nil || summon == nil || !summon.Familiar() {
		return nil, fmt.Errorf("unreadable familiar")
	}
	f.Summon = *summon
	space := fixtureSpace(stored["srd521_target"])
	f.Present = f.Alive && f.Target.HP > 0 && !summon.Dismissed && f.Location != nil && pc.CurrentLocationID != nil && *f.Location == *pc.CurrentLocationID && space.DistanceFeet != nil
	if f.Present {
		f.Distance = *space.DistanceFeet
	}
	f.Target.Distance = f.Distance
	return f, nil
}

// prepareFamiliar offers the Find Familiar choices: a casting at the ruled
// space (the one familiar adopts the new form when it already exists), or one
// of the follow-ups on the living familiar. It returns what blocks the choice.
func prepareFamiliar(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	f, err := ReadFamiliar(ctx, database, campaign.ID, pc, lock)
	if err != nil {
		return "Your familiar is not recorded unambiguously; ask the GM.", nil
	}
	choice := plan.Choice
	space, ruling := ReadFamiliarSpace(pc.Stats, pc.CurrentLocationID)
	known := func(t CohortTarget) {
		t.Detail = ""
		plan.Targets = []CohortTarget{t}
	}
	switch choice {
	case srd521.CohortFamiliarSenses, srd521.CohortFamiliarDismiss, srd521.CohortFamiliarDismissForever:
		// Seeing through it needs the familiar near; so does sending it away.
		if f == nil || !f.Alive || f.Summon.Dismissed {
			return "You have no familiar to use this on.", nil
		}
		known(f.Target)
		if choice != srd521.CohortFamiliarSenses && !f.Present {
			return "Your familiar is not at your scene.", nil
		}
		return "", nil
	case srd521.CohortFamiliarReappear:
		if f == nil || !f.Summon.Dismissed {
			return "Your familiar is not in its pocket dimension.", nil
		}
		known(f.Target)
		if space == nil || !space.CanAppear(srd521.FamiliarRecallFeet) {
			return "Your familiar needs an unoccupied space within 30 feet that the GM has ruled for you.", nil
		}
		plan.Targets[0].Distance = space.DistanceFeet
		return "", nil
	}
	// A casting: the ruled space is the one target. The existing familiar, in
	// any state, and the ruling are in the revision.
	if space == nil || !space.CanAppear(srd521.FamiliarRangeFeet) {
		return "Find Familiar needs an unoccupied space within 10 feet that you can see, ruled by the GM.", nil
	}
	revision := map[string]any{"space": ruling}
	if f != nil {
		revision["familiar"], revision["updated_at"] = f.Target.Raw, f.Target.UpdatedAt
	}
	raw, err := json.Marshal(revision)
	if err != nil {
		return "", err
	}
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "space", Name: "an unoccupied space", Distance: space.DistanceFeet, Raw: raw}}
	if f != nil {
		plan.Targets[0].Detail = " (your familiar adopts the new form)"
	}
	// Wild Companion has no Material component.
	if srd521.WildCompanionCast(choice) {
		return "", nil
	}
	var material error
	if plan.Material, material = readCostlyItem(ctx, database, campaign.ID, pc.ID, srd521.IncenseID, srd521.FamiliarIncenseGP, lock); material != nil {
		return "", material
	}
	if plan.Material == nil {
		return fmt.Sprintf("Find Familiar needs burning incense you own recorded at %d GP or more.", srd521.FamiliarIncenseGP), nil
	}
	return "", nil
}
