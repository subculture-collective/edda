package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// HearingDeclaration is a trusted, listener-specific GM statement, not a
// claim provided with a spell intent. ClearSoundPath is explicit: distance
// alone or being invisible cannot establish that one creature hears another.
type HearingDeclaration struct {
	ListenerID     uuid.UUID `json:"listener_id"`
	LocationID     uuid.UUID `json:"location_id"`
	NPCID          uuid.UUID `json:"npc_id"`
	DistanceFeet   *int      `json:"distance_feet"`
	ClearSoundPath *bool     `json:"clear_sound_path"`
}

func (d HearingDeclaration) Valid() bool {
	return d.ListenerID != uuid.Nil && d.LocationID != uuid.Nil && d.NPCID != uuid.Nil && d.DistanceFeet != nil && *d.DistanceFeet >= 0 && *d.DistanceFeet <= 60 && d.ClearSoundPath != nil && *d.ClearSoundPath
}

// HearingContact is the entire listener-safe projection. The random token has
// no NPC identity encoded in it and is not accepted by generic target APIs.
type HearingContact struct {
	Token        uuid.UUID `json:"token"`
	Label        string    `json:"label"`
	DistanceFeet int       `json:"distance_feet"`
}

// PrivateHearingTarget is the private engine binding: never serialize or put
// the underlying NPC in shared history. A future specific spell consumer must
// bind the token again inside its confirmation transaction.
type PrivateHearingTarget struct {
	Contact HearingContact
	NPCID   uuid.UUID `json:"-"`
}

// HearingSceneRevision binds a contact to the actual encounter snapshot, if
// present. No contact can outlive a change of the active encounter, distance,
// path or turn; an unrelated listener cannot use its private geometry.
func HearingSceneRevision(enc *combat.Encounter, listener, npc uuid.UUID, distance int) (string, bool) {
	if enc == nil || enc.Status != "active" {
		return "", true
	}
	if !slices.ContainsFunc(enc.Actors, func(a combat.EncounterActor) bool { return a.Player && a.ID == listener }) || !slices.ContainsFunc(enc.Actors, func(a combat.EncounterActor) bool { return !a.Player && a.ID == npc && a.HP > 0 }) {
		return "", false
	}
	space := enc.SpaceOf(npc)
	if space == nil || space.Validate() != nil || space.Cover == "total" || *space.DistanceFeet != distance {
		return "", false
	}
	raw, err := json.Marshal(enc)
	if err != nil {
		return "", false
	}
	return fmt.Sprintf("%x", sha256.Sum256(raw)), true
}

// ReadPrivateHearingTargets revalidates listener/campaign/scene, row
// revisions, living target and Deafened condition. No history or generic NPC
// lookup participates. The caller must have already authorized the listener.
func ReadPrivateHearingTargets(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, lock bool) ([]PrivateHearingTarget, error) {
	out := []PrivateHearingTarget{}
	if campaign.ID == uuid.Nil || pc.CampaignID != campaign.ID || pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || campaign.RulesVersion != domain.RulesVersionSRD521 || campaign.Status != domain.CampaignStatusActive || pc.Status != "active" || pc.CurrentLocationID == nil {
		return out, nil
	}
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	conditions, err := srd521.DecodeConditions(pc.Stats)
	if enc != nil && enc.Status == "active" {
		found := false
		for _, a := range enc.Actors {
			if a.Player && a.ID == pc.ID {
				conditions, err = a.Conditions, nil
				found = true
				break
			}
		}
		if !found {
			return out, nil
		}
	}
	if err != nil {
		return nil, err
	}
	if conditions, err = WithSilence(ctx, database, campaign.ID, pc.ID, conditions); err != nil {
		return nil, err
	}
	if conditions.Has(srd521.ConditionDeafened) || conditions.IsUnconscious() {
		return out, nil
	}
	locking := ""
	if lock {
		locking = " FOR UPDATE OF h,n"
	}
	rows, err := database.Query(ctx, `SELECT h.token,h.npc_id,h.distance_feet,n.properties,h.encounter_revision FROM srd521_hearing_contacts h
 JOIN campaigns c ON c.id=h.campaign_id
 JOIN player_characters p ON p.id=h.listener_id AND p.campaign_id=h.campaign_id
 JOIN npcs n ON n.id=h.npc_id AND n.campaign_id=h.campaign_id
 WHERE h.campaign_id=$1 AND h.listener_id=$2 AND h.location_id=$3 AND h.source_version='5.2.1'
 AND c.created_by=$4 AND p.user_id=$4
 AND c.status='active' AND c.rules_version='srd-5.2.1' AND c.updated_at=h.campaign_revision
 AND p.status='active' AND p.hp>0 AND p.current_location_id=h.location_id AND p.updated_at=h.listener_revision
 AND n.alive AND n.hp>0 AND n.location_id=h.location_id AND n.updated_at=h.npc_revision ORDER BY h.token`+locking, campaign.ID, pc.ID, *pc.CurrentLocationID, pc.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t PrivateHearingTarget
		var props []byte
		var revision string
		if err := rows.Scan(&t.Contact.Token, &t.NPCID, &t.Contact.DistanceFeet, &props, &revision); err != nil {
			return nil, err
		}
		current, ok := HearingSceneRevision(enc, pc.ID, t.NPCID, t.Contact.DistanceFeet)
		if !ok || current != revision {
			continue
		}
		var object map[string]json.RawMessage
		if json.Unmarshal(props, &object) != nil || statedb.IsSceneObject(props) {
			continue
		}
		t.Contact.Label = fmt.Sprintf("Audible contact (%d ft)", t.Contact.DistanceFeet)
		out = append(out, t)
	}
	return out, rows.Err()
}

// HearingContactChoices projects only opaque tokens, never raw NPCs.
func HearingContactChoices(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter) ([]HearingContact, error) {
	targets, err := ReadPrivateHearingTargets(ctx, database, campaign, pc, false)
	if err != nil {
		return nil, err
	}
	out := make([]HearingContact, 0, len(targets))
	for _, t := range targets {
		out = append(out, t.Contact)
	}
	return out, nil
}

// privateMockeryTargets offers only current unheard-by-sight encounter foes.
// The token is the public ID; the actual NPC ID and save facts remain inside
// the locked preparation. A non-encounter target has no tracked next turn.
func privateMockeryTargets(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, rangeFeet int, lock bool) ([]CohortTarget, error) {
	enc, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return nil, err
	}
	if enc == nil || enc.Status != "active" {
		return nil, nil
	}
	contacts, err := ReadPrivateHearingTargets(ctx, database, campaign, pc, lock)
	if err != nil {
		return nil, err
	}
	var out []CohortTarget
	for _, c := range contacts {
		if !enc.Living(c.NPCID) || enc.PlayerSees(c.NPCID) || c.Contact.DistanceFeet > rangeFeet {
			continue
		}
		// Current encounter attacks can reveal ordinary known opponents, not
		// introduce a private-contact NPC into shared encounter history.
		var known bool
		if err := database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND $2=ANY(npcs_involved))`, campaign.ID, c.NPCID).Scan(&known); err != nil {
			return nil, err
		}
		if !known {
			continue
		}
		private := CohortTarget{ID: c.NPCID, Kind: "creature", Name: c.Contact.Label, Distance: c.Contact.DistanceFeet}
		valid, err := attachDefense(ctx, database, campaign.ID, &private, lock)
		if err != nil {
			return nil, err
		}
		if !valid {
			continue
		}
		private.ID, private.HearingNPC, private.Kind = c.Contact.Token, c.NPCID, "audible"
		out = append(out, private)
	}
	return out, nil
}
