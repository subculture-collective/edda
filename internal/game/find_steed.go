package game

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Find Steed (docs/summons.md). The caster's one steed is an NPC row with a
// summon bond (srd521.Summon, source find-steed) and an ally ruling. The
// spaces and creatures around the caster and the steed are the GM's trusted
// ruling in the caster's stats (srd521.SteedSceneKey).

type steedSceneRuling struct {
	Profile  string    `json:"profile"`
	Location uuid.UUID `json:"location_id"`
	Space    *struct {
		Distance   *int  `json:"distance_feet"`
		Sight      *bool `json:"line_of_sight"`
		Unoccupied *bool `json:"unoccupied"`
	} `json:"space,omitempty"`
	Step *struct {
		Distance   *int  `json:"distance_feet"`
		CasterFeet *int  `json:"caster_feet"`
		Unoccupied *bool `json:"unoccupied"`
	} `json:"step,omitempty"`
	Creatures []struct {
		ID       string `json:"target_id"`
		Distance *int   `json:"distance_feet"`
		Sight    *bool  `json:"line_of_sight"`
	} `json:"creatures,omitempty"`
}

// ReadSteedScene reads the ruling for the caster's current scene, and the
// stored bytes for the preparation's revision. It is empty when there is none
// or it names another scene; an incomplete part is unknown.
func ReadSteedScene(stats []byte, location *uuid.UUID) (srd521.SteedScene, []byte) {
	var stored map[string]json.RawMessage
	var r steedSceneRuling
	var scene srd521.SteedScene
	if location == nil || json.Unmarshal(stats, &stored) != nil || json.Unmarshal(stored[srd521.SteedSceneKey], &r) != nil || r.Profile != srd521.SteedSceneProfile || r.Location != *location {
		return scene, nil
	}
	if s := r.Space; s != nil && s.Distance != nil && s.Sight != nil && s.Unoccupied != nil {
		scene.Space = &srd521.FamiliarSpace{DistanceFeet: *s.Distance, Sight: *s.Sight, Unoccupied: *s.Unoccupied}
	}
	if s := r.Step; s != nil && s.Distance != nil && s.CasterFeet != nil && s.Unoccupied != nil {
		scene.Step = &srd521.SteedStep{Feet: *s.Distance, CasterFeet: *s.CasterFeet, Unoccupied: *s.Unoccupied}
	}
	for _, c := range r.Creatures {
		if c.Distance != nil && c.Sight != nil {
			scene.Creatures = append(scene.Creatures, srd521.SteedSighted{ID: c.ID, Feet: *c.Distance, Sight: *c.Sight})
		}
	}
	return scene, stored[srd521.SteedSceneKey]
}

// SteedRow is the caster's recorded steed.
type SteedRow struct {
	Target   CohortTarget
	Summon   srd521.Summon
	Alive    bool
	Location *uuid.UUID
	// Present reports a living steed at the caster's scene, with its distance.
	Present  bool
	Distance int
}

// ReadSteed reads the caster's steed, or nil. A second steed is an error: the
// spell allows one.
func ReadSteed(ctx context.Context, database statedb.DBTX, campaignID uuid.UUID, pc domain.PlayerCharacter, lock bool) (*SteedRow, error) {
	locking := ""
	if lock {
		locking = " FOR UPDATE"
	}
	rows, err := database.Query(ctx, `SELECT id,name,alive,COALESCE(hp,0),location_id,updated_at,properties FROM npcs WHERE campaign_id=$1 AND properties->'`+srd521.SummonKey+`'->>'source'=$2 AND properties->'`+srd521.SummonKey+`'->>'caster_id'=$3 ORDER BY id`+locking, campaignID, srd521.FindSteedSpell, pc.ID.String())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*SteedRow
	for rows.Next() {
		s := &SteedRow{Target: CohortTarget{Kind: "steed"}}
		if err := rows.Scan(&s.Target.ID, &s.Target.Name, &s.Alive, &s.Target.HP, &s.Location, &s.Target.UpdatedAt, &s.Target.Raw); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	switch len(out) {
	case 0:
		return nil, nil
	case 1:
	default:
		return nil, fmt.Errorf("more than one steed is recorded")
	}
	s := out[0]
	var stored map[string]json.RawMessage
	if json.Unmarshal(s.Target.Raw, &stored) != nil {
		return nil, fmt.Errorf("unreadable steed")
	}
	summon, err := srd521.DecodeSummon(stored[srd521.SummonKey])
	if err != nil || summon == nil || !summon.Steed() {
		return nil, fmt.Errorf("unreadable steed")
	}
	s.Summon = *summon
	record, err := summon.Record()
	if err != nil {
		return nil, err
	}
	s.Target.MaxHP = record.HP.Average
	space := fixtureSpace(stored["srd521_target"])
	s.Present = s.Alive && s.Target.HP > 0 && s.Location != nil && pc.CurrentLocationID != nil && *s.Location == *pc.CurrentLocationID && space.DistanceFeet != nil
	if s.Present {
		s.Distance = *space.DistanceFeet
		s.Target.Distance = s.Distance
	}
	return s, nil
}

// prepareSteed offers a casting at the ruled space, or the steed's one Bonus
// Action. It returns what blocks the choice.
func prepareSteed(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, lock bool) (string, error) {
	steed, err := ReadSteed(ctx, database, campaign.ID, pc, lock)
	if err != nil {
		return "Your steed is not recorded unambiguously; ask the GM.", nil
	}
	scene, ruling := ReadSteedScene(pc.Stats, pc.CurrentLocationID)
	revision := map[string]any{"scene": ruling}
	if steed != nil {
		revision["steed"], revision["updated_at"] = steed.Target.Raw, steed.Target.UpdatedAt
	}
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	active := encounter != nil && encounter.Status == "active"
	if active && steed != nil && steed.Present {
		if space := encounter.SpaceOf(steed.Target.ID); space != nil && space.DistanceFeet != nil {
			steed.Distance = *space.DistanceFeet
		}
		revision["encounter"] = []any{encounter.Round, encounter.Turn}
	}
	raw, err := json.Marshal(revision)
	if err != nil {
		return "", err
	}
	if plan.Choice == srd521.CohortSteedBonus {
		return prepareSteedBonus(ctx, database, campaign, pc, plan, steed, scene, encounter, raw, lock)
	}
	if scene.Space == nil || !scene.Space.CanAppear(srd521.SteedRangeFeet) {
		return "Find Steed needs a Large unoccupied space within 30 feet that you can see, ruled by the GM.", nil
	}
	plan.Targets = []CohortTarget{{ID: pc.ID, Kind: "space", Name: "an unoccupied space", Distance: scene.Space.DistanceFeet, Raw: raw}}
	_, different, _, _ := srd521.ParseSteedCast(plan.Choice)
	switch {
	case steed != nil && different:
		plan.Targets[0].Detail = " (a different steed replaces yours)"
	case steed != nil && steed.Alive:
		plan.Targets[0].Detail = " (your steed is summoned again here)"
	case steed != nil:
		plan.Targets[0].Detail = " (the steed that disappeared returns)"
	}
	return "", nil
}

// prepareSteedBonus offers the targets of the one Bonus Action the steed's
// creature type has.
func prepareSteedBonus(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, steed *SteedRow, scene srd521.SteedScene, encounter *combat.Encounter, raw []byte, lock bool) (string, error) {
	if steed == nil || !steed.Present {
		return "You have no steed at your scene.", nil
	}
	ability := steed.Summon.SteedBonusAction()
	if steed.Summon.BonusSpent {
		return "Your steed has used " + ability.Name + " since your last Long Rest.", nil
	}
	active := encounter != nil && encounter.Status == "active"
	if active {
		if steed.Target.HP <= 0 {
			return "Your steed can't act.", nil
		}
		for _, a := range encounter.Actors {
			if a.ID == steed.Target.ID && (a.HP <= 0 || a.IsIncapacitated() || a.CantTakeActions()) {
				return "Your steed can't take a Bonus Action.", nil
			}
		}
	}
	creatures := func(feet int) ([]CohortTarget, error) {
		var out []CohortTarget
		for _, c := range scene.Creatures {
			id, err := uuid.Parse(c.ID)
			if err != nil || id == steed.Target.ID || !scene.Sighted(c.ID, feet) {
				continue
			}
			t := CohortTarget{ID: id, Kind: "creature", Distance: c.Feet, Raw: raw}
			locking := ""
			if lock {
				locking = " FOR UPDATE"
			}
			rows, err := database.Query(ctx, `SELECT name,COALESCE(hp,0),updated_at FROM npcs WHERE id=$1 AND campaign_id=$2 AND location_id=$3 AND alive AND COALESCE(hp,0)>0`+locking, id, campaign.ID, pc.CurrentLocationID)
			if err != nil {
				return nil, err
			}
			found := rows.Next()
			if found {
				err = rows.Scan(&t.Name, &t.HP, &t.UpdatedAt)
			}
			rows.Close()
			if err == nil {
				err = rows.Err()
			}
			if err != nil {
				return nil, err
			}
			if found {
				out = append(out, t)
			}
		}
		return out, nil
	}
	var targets []CohortTarget
	var err error
	switch steed.Summon.Type {
	case "fiend":
		if !active {
			return "Fell Glare lasts until the end of your next turn, which only an encounter tracks.", nil
		}
		if targets, err = creatures(ability.RangeFeet); err != nil {
			return "", err
		}
		var saving []CohortTarget
		for _, t := range targets {
			if !slices.ContainsFunc(encounter.Actors, func(a combat.EncounterActor) bool { return a.ID == t.ID && !a.Player && a.HP > 0 }) {
				continue
			}
			facts, err := ReadCreatureFacts(ctx, database, campaign.ID, t.ID, pc.ID, pc.CurrentLocationID, lock)
			if err != nil {
				return "", err
			}
			if facts != nil && facts.Defense != nil {
				saving = append(saving, t)
			}
		}
		if targets = saving; len(targets) == 0 {
			return "Fell Glare needs a creature your steed can see within 60 feet, with its save ruled by the GM.", nil
		}
	case "celestial":
		if steed.Distance <= ability.RangeFeet {
			targets = append(targets, CohortTarget{ID: pc.ID, Kind: "self", Name: pc.Name, HP: pc.HP, MaxHP: pc.MaxHP, Raw: raw})
		}
		found, err := creatures(ability.RangeFeet)
		if err != nil {
			return "", err
		}
		targets = append(targets, found...)
		if len(targets) == 0 {
			return "Healing Touch reaches a creature within 5 feet of your steed, and none is ruled there.", nil
		}
	default:
		if !scene.Step.Legal() {
			return "Fey Step needs an unoccupied space within 60 feet of your steed, ruled by the GM.", nil
		}
		targets = []CohortTarget{{ID: steed.Target.ID, Kind: "space", Name: "an unoccupied space", Distance: scene.Step.Feet, Raw: raw}}
	}
	plan.Targets = targets
	return "", nil
}
