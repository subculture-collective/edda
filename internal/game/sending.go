package game

import (
	"context"
	"encoding/json"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const SendingStateKey = "srd521_sending"

type SendingContact struct {
	Recipient  uuid.UUID `json:"recipient_id"`
	Met        *bool     `json:"met"`
	Witness    uuid.UUID `json:"firsthand_witness_id,omitempty"`
	WitnessMet *bool     `json:"witness_met,omitempty"`
	Described  *bool     `json:"witness_described,omitempty"`
	SamePlane  *bool     `json:"same_plane"`
	Recognizes *bool     `json:"recognizes_sender"`
}

func (c SendingContact) Valid() bool {
	return c.Recipient != uuid.Nil && c.Met != nil && c.SamePlane != nil && c.Recognizes != nil &&
		(*c.Met && c.Witness == uuid.Nil && c.WitnessMet == nil && c.Described == nil ||
			!*c.Met && c.Witness != uuid.Nil && c.Witness != c.Recipient && c.WitnessMet != nil && *c.WitnessMet && c.Described != nil && *c.Described)
}

type SendingRuling struct {
	SendingContact
	Scene uuid.UUID `json:"sender_scene"`
	To    uuid.UUID `json:"recipient_scene"`
	At    int       `json:"campaign_second"`
}

type SendingReceipt struct {
	Whisper         string `json:"whisper"`
	Reply           string `json:"reply,omitempty"`
	PerceivedSender string `json:"perceived_sender,omitempty"`
}

type SendingDelivery struct {
	Turn int `json:"sent_turn"`
	MessageDelivery
	To              uuid.UUID `json:"recipient_scene"`
	PerceivedSender string    `json:"perceived_sender,omitempty"`
}

type SendingBlock struct {
	Cast      uuid.UUID `json:"cast_id"`
	StartsAt  int       `json:"starts_at"`
	ExpiresAt int       `json:"expires_at"`
}

func (b SendingBlock) Active(now int) bool {
	return b.Cast != uuid.Nil && b.StartsAt >= 0 && b.ExpiresAt-b.StartsAt == srd521.SendingBlockSeconds && b.StartsAt <= now && now < b.ExpiresAt
}

type SendingState struct {
	Blocks  map[uuid.UUID]SendingBlock `json:"blocks,omitempty"`
	Contact *SendingRuling             `json:"contact,omitempty"`
	Draft   string                     `json:"draft,omitempty"`
	Last    *SendingDelivery           `json:"delivery,omitempty"`
}

func ReadSending(stats []byte) SendingState {
	var d struct {
		State SendingState `json:"srd521_sending"`
	}
	if json.Unmarshal(stats, &d) != nil {
		return SendingState{}
	}
	return d.State
}

func ValidSending(s string) bool {
	return ValidWhisper(s) && len(strings.Fields(s)) <= srd521.SendingWords
}

// SendingKnownCreature uses the existing trusted, actor-specific spell-target
// identity plus campaign history. Sending does not require shared location,
// sight, path or distance. Only the known label and presence enter the cast.
func SendingKnownCreature(ctx context.Context, db statedb.DBTX, campaign, actor, target uuid.UUID, lock bool) (*CohortTarget, uuid.UUID, error) {
	var t CohortTarget
	var scene uuid.UUID
	locking := ""
	if lock {
		locking = " FOR UPDATE OF n"
	}
	err := db.QueryRow(ctx, `SELECT n.id,n.name,n.location_id,n.updated_at
 FROM npcs n WHERE n.campaign_id=$1 AND n.id=$2 AND n.alive AND n.hp>0 AND n.location_id IS NOT NULL
 AND NOT n.properties ? 'srd521_object' AND NOT n.properties ? 'srd521_door'
 AND n.properties#>>'{srd521_magic,bearer}' IS DISTINCT FROM 'object'
 AND n.properties#>>'{srd521_spell_target,profile}'='spell-target-v1'
 AND n.properties#>'{srd521_spell_target,hidden}'='false'::jsonb
 AND n.properties#>>'{srd521_spell_target,location_id}'=n.location_id::text
 AND (n.properties#>'{srd521_spell_target,actor_ids}') ? $3::text
 AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved))`+locking, campaign, target, actor.String()).Scan(&t.ID, &t.Name, &scene, &t.UpdatedAt)
	if err == pgx.ErrNoRows {
		return nil, uuid.Nil, nil
	}
	if err != nil {
		return nil, uuid.Nil, err
	}
	t.Kind = "sending"
	return &t, scene, nil
}
