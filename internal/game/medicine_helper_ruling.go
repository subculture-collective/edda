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

type MedicineHelperDeclaration struct {
	ActorID    uuid.UUID `json:"actor_id"`
	NPCID      uuid.UUID `json:"npc_id"`
	LocationID uuid.UUID `json:"location_id"`
	Revision   string    `json:"revision"`
	Distance   *int      `json:"distance_feet"`
	Sight      *bool     `json:"line_of_sight"`
	Cover      string    `json:"cover"`
	Conscious  *bool     `json:"conscious"`
	Willing    *bool     `json:"willing"`
}

func (d MedicineHelperDeclaration) Valid() bool {
	yes := func(v *bool) bool { return v != nil && *v }
	return d.ActorID != uuid.Nil && d.NPCID != uuid.Nil && d.LocationID != uuid.Nil &&
		len(d.Revision) == len("medicine-helper-v1:")+64 && d.Distance != nil && *d.Distance >= 0 && *d.Distance <= 5 &&
		yes(d.Sight) && d.Cover == "none" && yes(d.Conscious) && yes(d.Willing)
}

type MedicineHelperChoice struct {
	ID       uuid.UUID     `json:"id"`
	Name     string        `json:"name"`
	Revision string        `json:"revision"`
	Target   HealingTarget `json:"-"`
}
type MedicineHelperScene struct {
	LocationID uuid.UUID              `json:"location_id"`
	Helpers    []MedicineHelperChoice `json:"helpers"`
}

func MedicineHelperSource() (int, string, error) {
	record, version, err := srd521.FoeRecord(srd521.FoePriestAcolyte)
	if err != nil {
		return 0, "", err
	}
	skill, ok := record.Skills["medicine"]
	if !ok || skill != 4 || version == "" {
		return 0, "", fmt.Errorf("unqualified Priest Acolyte Medicine source")
	}
	return skill, version, nil
}

func medicinePatient(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter) (bool, error) {
	if c.Status != domain.CampaignStatusActive || pc.UserID == uuid.Nil || pc.UserID != c.CreatedBy ||
		pc.Status != "active" || pc.Level != 1 || pc.HP != 0 || pc.CurrentLocationID == nil {
		return false, nil
	}
	var provenance struct {
		Origin struct {
			Origin     string `json:"origin"`
			Background string `json:"background"`
		} `json:"srd521_creation"`
		Build srd521.Build `json:"srd521"`
	}
	if json.Unmarshal(pc.Stats, &provenance) != nil || srd521.SpeciesID(provenance.Origin.Origin) == "" ||
		!(provenance.Build.Class == "cleric" && provenance.Origin.Background == "Acolyte" || provenance.Build.Class == "fighter" && provenance.Origin.Background == "Soldier") {
		return false, nil
	}
	_, saves, _, ok, err := prepareZeroHPAction(ctx, db, c, pc, ActionIntent{ActorID: pc.ID, Kind: srd521.AllyAid, EntryID: srd521.AllyAidMedicine}, false,
		zeroHPReasons{Unconscious: "An Unconscious patient at 0 Hit Points is required."})
	return ok && !saves.Stable && !saves.Dead, err
}

// MedicineHelperChoices uses the campaign's shared encountered-NPC audience.
// Owner attestation cannot assert willingness for a hidden or dead creature or
// override a known incapacitating condition. It does not modify NPC stats or HP.
func MedicineHelperChoices(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, only *uuid.UUID, lock bool) (*MedicineHelperScene, error) {
	ok, err := medicinePatient(ctx, db, c, pc)
	if err != nil || !ok {
		return nil, err
	}
	modifier, source, err := MedicineHelperSource()
	if err != nil {
		return nil, err
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n,loc"
	}
	rows, err := db.Query(ctx, `SELECT n.id,n.name,n.updated_at,n.properties,n.stats,loc.updated_at::text
 FROM npcs n JOIN locations loc ON loc.id=n.location_id AND loc.campaign_id=n.campaign_id
 WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND (n.hp IS NULL OR n.hp>0)
 AND ($3::uuid IS NULL OR n.id=$3) AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved))
 ORDER BY n.id`+locking, c.ID, *pc.CurrentLocationID, only)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &MedicineHelperScene{LocationID: *pc.CurrentLocationID, Helpers: []MedicineHelperChoice{}}
	for rows.Next() {
		var target HealingTarget
		var props, stats []byte
		var sceneRev string
		if err := rows.Scan(&target.ID, &target.Name, &target.UpdatedAt, &props, &stats, &sceneRev); err != nil {
			return nil, err
		}
		if !faithDisclosedCreature(props) || !medicineHelperConscious(props) || !medicineHelperConscious(stats) {
			continue
		}
		binding, err := json.Marshal([]any{c.ID, c.UpdatedAt, pc.ID, pc.UpdatedAt, out.LocationID, sceneRev, target.ID, target.UpdatedAt, source})
		if err != nil {
			return nil, err
		}
		target.Medicine = modifier
		out.Helpers = append(out.Helpers, MedicineHelperChoice{ID: target.ID, Name: target.Name, Revision: fmt.Sprintf("medicine-helper-v1:%x", sha256.Sum256(binding)), Target: target})
	}
	return out, rows.Err()
}

func medicineHelperConscious(raw []byte) bool {
	var props map[string]json.RawMessage
	if json.Unmarshal(raw, &props) != nil {
		return false
	}
	if props["srd521_plant"] != nil || props[srd521.SummonKey] != nil || props[srd521.SummonDragonNPCKey] != nil {
		return false
	}
	if raw := props["srd521_target"]; raw != nil {
		var target struct {
			Profile string               `json:"profile"`
			Horse   json.RawMessage      `json:"riding_horse"`
			Foe     *srd521.FoeStatBlock `json:"foe"`
		}
		if json.Unmarshal(raw, &target) != nil || target.Horse != nil || target.Profile == "bandit-v1" || target.Profile == "wolf-v1" || target.Profile == "brown-bear-v1" {
			return false
		}
		if target.Profile == srd521.FoeProfile {
			if target.Foe == nil || target.Foe.Slug != srd521.FoePriestAcolyte {
				return false
			}
			if _, err := target.Foe.Record(); err != nil {
				return false
			}
		}
	}
	if item := props["srd521_ally"]; item != nil {
		var facts struct {
			Conscious  *bool  `json:"conscious"`
			Willing    *bool  `json:"willing"`
			Conditions string `json:"conditions"`
		}
		if json.Unmarshal(item, &facts) != nil || facts.Conscious != nil && !*facts.Conscious || facts.Willing != nil && !*facts.Willing ||
			facts.Conditions != "" && facts.Conditions != "ordinary" {
			return false
		}
	}
	conditions, err := srd521.DecodeConditions(raw)
	return err == nil && !conditions.Unconscious && !conditions.IsIncapacitated()
}

func readPublicMedicineHelpers(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]HealingTarget, error) {
	scene, err := MedicineHelperChoices(ctx, db, c, pc, nil, lock)
	if err != nil || scene == nil {
		return nil, err
	}
	_, source, err := MedicineHelperSource()
	if err != nil {
		return nil, err
	}
	q := `SELECT token,npc_id,revision,distance_feet FROM srd521_medicine_helper_rulings
 WHERE campaign_id=$1 AND actor_id=$2 AND location_id=$3 AND priest_version=$4 ORDER BY npc_id`
	if lock {
		q += " FOR UPDATE"
	}
	rows, err := db.Query(ctx, q, c.ID, pc.ID, scene.LocationID, source)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var targets []HealingTarget
	for rows.Next() {
		var token, id uuid.UUID
		var revision string
		var distance int
		if err := rows.Scan(&token, &id, &revision, &distance); err != nil {
			return nil, err
		}
		if distance < 0 || distance > 5 {
			continue
		}
		for _, helper := range scene.Helpers {
			if helper.ID != id || helper.Revision != revision {
				continue
			}
			// Explicit condition/path predicates were required by the typed stored
			// declaration; keep the public preview limited to known name and distance.
			sight := true
			helper.Target.Space = combat.Space{DistanceFeet: &distance, LineOfSight: &sight, Cover: "none", Revision: token.String()}
			targets = append(targets, helper.Target)
		}
	}
	return targets, rows.Err()
}
