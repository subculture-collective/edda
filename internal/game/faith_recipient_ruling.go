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

type FaithRecipientDeclaration struct {
	ActorID    uuid.UUID `json:"actor_id"`
	NPCID      uuid.UUID `json:"npc_id"`
	LocationID uuid.UUID `json:"location_id"`
	Revision   string    `json:"revision"`
	Distance   *int      `json:"distance_feet"`
	Sight      *bool     `json:"line_of_sight"`
	Cover      string    `json:"cover"`
}

func (d FaithRecipientDeclaration) Valid() bool {
	return d.ActorID != uuid.Nil && d.NPCID != uuid.Nil && d.LocationID != uuid.Nil &&
		len(d.Revision) == len("faith-recipient-v1:")+64 && d.Distance != nil && *d.Distance >= 0 && *d.Distance <= 60 &&
		d.Sight != nil && *d.Sight && validFaithCover(d.Cover)
}

func validFaithCover(cover string) bool {
	return cover == "none" || cover == "half" || cover == "three-quarters"
}

type FaithRecipientChoice struct {
	ID       uuid.UUID     `json:"id"`
	Name     string        `json:"name"`
	Revision string        `json:"revision"`
	Target   HealingTarget `json:"-"`
}

type FaithRecipientScene struct {
	LocationID uuid.UUID              `json:"location_id"`
	Recipients []FaithRecipientChoice `json:"recipients"`
}

func PublicFaithCaster(c domain.Campaign, pc domain.PlayerCharacter) bool {
	if c.Status != domain.CampaignStatusActive || pc.UserID == uuid.Nil || pc.UserID != c.CreatedBy ||
		pc.Status != "active" || pc.Level != 1 || pc.HP <= 0 || pc.CurrentLocationID == nil {
		return false
	}
	var stored struct {
		Build  srd521.Build `json:"srd521"`
		Origin struct {
			Origin     string `json:"origin"`
			Background string `json:"background"`
		} `json:"srd521_creation"`
	}
	if json.Unmarshal(pc.Stats, &stored) != nil || stored.Build.Class != "cleric" ||
		stored.Origin.Origin != "Human" || stored.Origin.Background != "Acolyte" {
		return false
	}
	cast := stored.Build.Casting
	if cast == nil || cast.Choices == nil || cast.IsolatedRecipientEffects || !cast.ShieldPrepared || !cast.Focus || !cast.Verbal || !cast.Somatic {
		return false
	}
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	return err == nil && !srd521.IsSpellCohortFixture(sheet)
}

// FaithRecipientChoices lists actual disclosed creature rows only. No raw
// positioning, HP or NPC properties leave the owner-facing boundary.
func FaithRecipientChoices(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, only *uuid.UUID, lock bool) (*FaithRecipientScene, error) {
	if !PublicFaithCaster(c, pc) {
		return nil, nil
	}
	enc, err := ReadEncounter(ctx, db, c.ID)
	if err != nil {
		return nil, err
	}
	// The legacy cast targets this scene outside encounters. Do not let a
	// fresh owner certification override authoritative live combat geometry.
	if enc != nil && enc.Status == "active" {
		return nil, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n, loc"
	}
	rows, err := db.Query(ctx, `SELECT n.id,n.name,n.hp,n.updated_at,n.properties,loc.updated_at::text
  FROM npcs n JOIN locations loc ON loc.id=n.location_id AND loc.campaign_id=n.campaign_id
  WHERE n.campaign_id=$1 AND n.location_id=$2 AND n.alive AND n.hp>0 AND ($3::uuid IS NULL OR n.id=$3)
   AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved))
   ORDER BY n.id`+locking, c.ID, *pc.CurrentLocationID, only)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := &FaithRecipientScene{LocationID: *pc.CurrentLocationID, Recipients: []FaithRecipientChoice{}}
	for rows.Next() {
		var target HealingTarget
		var props []byte
		var locRevision string
		if err := rows.Scan(&target.ID, &target.Name, &target.HP, &target.UpdatedAt, &props, &locRevision); err != nil {
			return nil, err
		}
		if !faithDisclosedCreature(props) {
			continue
		}
		raw, err := json.Marshal([]any{c.ID, c.UpdatedAt, pc.ID, pc.UpdatedAt, out.LocationID, locRevision, target.ID, target.UpdatedAt, enc})
		if err != nil {
			return nil, err
		}
		out.Recipients = append(out.Recipients, FaithRecipientChoice{ID: target.ID, Name: target.Name, Revision: fmt.Sprintf("faith-recipient-v1:%x", sha256.Sum256(raw)), Target: target})
	}
	return out, rows.Err()
}

func faithDisclosedCreature(raw []byte) bool {
	var props map[string]json.RawMessage
	if json.Unmarshal(raw, &props) != nil || statedb.IsSceneObject(raw) || props["srd521_object"] != nil || props[plantKey] != nil {
		return false
	}
	for _, key := range []string{"hidden", "srd521_spell_target", "srd521_target", "srd521_faith", "srd521_ally"} {
		if props[key] == nil {
			continue
		}
		if key == "hidden" {
			var hidden *bool
			if json.Unmarshal(props[key], &hidden) != nil || hidden == nil || *hidden {
				return false
			}
			continue
		}
		var f struct {
			Hidden *bool `json:"hidden"`
		}
		if json.Unmarshal(props[key], &f) != nil {
			return false
		}
		// A hidden ruling is never overcome by the mere existence of an old log.
		if f.Hidden != nil && *f.Hidden {
			return false
		}
	}
	return true
}

func preparePublicFaithTargets(ctx context.Context, db statedb.DBTX, c domain.Campaign, pc domain.PlayerCharacter, result *StoredAction, lock bool) (*StoredAction, error) {
	scene, err := FaithRecipientChoices(ctx, db, c, pc, nil, lock)
	if err != nil || scene == nil {
		return result, err
	}
	rows, err := db.Query(ctx, `SELECT token,npc_id,revision,distance_feet,cover FROM srd521_faith_recipient_rulings WHERE campaign_id=$1 AND actor_id=$2 AND location_id=$3 ORDER BY npc_id`, c.ID, pc.ID, scene.LocationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	tokens := []uuid.UUID{}
	for rows.Next() {
		var token, id uuid.UUID
		var revision, cover string
		var distance int
		if err := rows.Scan(&token, &id, &revision, &distance, &cover); err != nil {
			return nil, err
		}
		for _, candidate := range scene.Recipients {
			if candidate.ID != id || candidate.Revision != revision || distance < 0 || distance > 60 || !validFaithCover(cover) {
				continue
			}
			sight := true
			candidate.Target.Space = combat.Space{DistanceFeet: &distance, LineOfSight: &sight, Cover: cover}
			result.HealingTargets = append(result.HealingTargets, candidate.Target)
			result.Preview.Targets = append(result.Preview.Targets, ActionTarget{ID: id, Label: candidate.Name + " (Shield of Faith; known creature)", DistanceFeet: &distance, ReachFeet: 60})
			tokens = append(tokens, token)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(tokens) == 0 {
		return result, nil
	}
	raw, err := json.Marshal([]any{result.Preview.ExpectedRevision, tokens, result.HealingTargets})
	if err != nil {
		return nil, err
	}
	result.Preview.ExpectedRevision = fmt.Sprintf("public-faith-v1:%x", sha256.Sum256(raw))
	result.Preview.Options = []string{"Shield of Faith; self or one owner-certified known creature within 60 feet and clear path; Bonus Action; verbal, somatic and Holy Symbol; one level 1 slot; concentration up to 10 minutes; +2 AC once."}
	return result, nil
}
