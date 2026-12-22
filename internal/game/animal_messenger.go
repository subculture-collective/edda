package game

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The rulings below are trusted statements the model can't write: the message
// and visited destination in the caster's stats, the Beast's facts in its own,
// and later who at the destination matches the description.
const (
	messengerKey      = "srd521_messenger"
	messengerProfile  = "animal-messenger-v1"
	messengerBeastKey = "srd521_messenger_beast"
)

// MessengerBeast is one offered Beast's ruled facts.
type MessengerBeast struct {
	ID              uuid.UUID
	ChallengeRating float64
	Save            int
	Flies           bool
}

// MessengerPlan is the ruled errand of one cast, or the journeys to settle.
type MessengerPlan struct {
	Errand  srd521.Messenger
	Beasts  []MessengerBeast
	Settled []MessengerSettled
}

// MessengerSettled is one journey that has ended and who heard it.
type MessengerSettled struct {
	Journey   srd521.Messenger
	Status    string
	Recipient uuid.UUID
}

// ReadMessengers reads the caster's journeys.
func ReadMessengers(stats []byte) []srd521.Messenger {
	var stored struct {
		Journeys []srd521.Messenger `json:"srd521_messengers"`
	}
	if json.Unmarshal(stats, &stored) != nil {
		return nil
	}
	return stored.Journeys
}

// readErrand reads the ruled message and destination. The destination must be a
// visited place of this campaign and the message at most 25 words.
func readErrand(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter) (*srd521.Messenger, error) {
	var stored map[string]json.RawMessage
	var r struct {
		Profile     string    `json:"profile"`
		Location    uuid.UUID `json:"location_id"`
		Destination uuid.UUID `json:"destination_id"`
		Visited     bool      `json:"destination_visited"`
		Miles       int       `json:"distance_miles"`
		Recipient   string    `json:"recipient"`
		Message     string    `json:"message"`
	}
	if pc.CurrentLocationID == nil || json.Unmarshal(pc.Stats, &stored) != nil || !exactFields(stored[messengerKey], "profile", "location_id", "destination_id", "destination_visited", "distance_miles", "recipient", "message") || json.Unmarshal(stored[messengerKey], &r) != nil {
		return nil, nil
	}
	words := len(strings.Fields(r.Message))
	if r.Profile != messengerProfile || r.Location != *pc.CurrentLocationID || !r.Visited || r.Miles < 0 || r.Miles > 100000 || strings.TrimSpace(r.Recipient) == "" || len(r.Recipient) > 200 || words == 0 || words > srd521.MessengerWords || len(r.Message) > 500 {
		return nil, nil
	}
	m := &srd521.Messenger{OriginID: r.Location.String(), DestinationID: r.Destination.String(), Miles: r.Miles, Recipient: r.Recipient, Message: r.Message, Status: srd521.MessengerTravelling}
	err := database.QueryRow(ctx, `SELECT name FROM locations WHERE id=$1 AND campaign_id=$2`, r.Destination, campaign).Scan(&m.Destination)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return m, err
}

// prepareMessenger offers the visible Tiny Beasts within 30 feet for an errand,
// or settles the journeys that have ended.
func prepareMessenger(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget, now int, lock bool) (string, error) {
	plan.Messenger = &MessengerPlan{}
	if plan.Choice == srd521.MessengerJourney {
		plan.Targets = []CohortTarget{self}
		for _, j := range ReadMessengers(pc.Stats) {
			recipient, err := messengerRecipient(ctx, database, campaign.ID, pc.Stats, j)
			if err != nil {
				return "", err
			}
			if status := j.Settle(now, recipient != uuid.Nil); status != "" {
				plan.Messenger.Settled = append(plan.Messenger.Settled, MessengerSettled{Journey: j, Status: status, Recipient: recipient})
			}
		}
		if len(plan.Messenger.Settled) == 0 {
			return "No messenger's journey has ended.", nil
		}
		return "", nil
	}
	errand, err := readErrand(ctx, database, campaign.ID, pc)
	if err != nil {
		return "", err
	}
	if errand == nil {
		return "Animal Messenger needs a ruled message of up to 25 words, a recipient's description and a destination you have visited.", nil
	}
	plan.Messenger.Errand = *errand
	creatures, err := readCohortCreatures(ctx, database, campaign, pc, cohortNeeds{rangeFeet: srd521.MessengerRangeFeet, visible: true}, lock)
	if err != nil {
		return "", err
	}
	for _, t := range creatures {
		var raw []byte
		if err := database.QueryRow(ctx, `SELECT COALESCE(properties->$2,'null'::jsonb) FROM npcs WHERE id=$1`, t.ID, messengerBeastKey).Scan(&raw); err != nil {
			return "", err
		}
		var f struct {
			Size   string  `json:"size"`
			Beast  bool    `json:"beast"`
			Rating float64 `json:"challenge_rating"`
			Save   int     `json:"charisma_save_modifier"`
			Flies  bool    `json:"flies"`
		}
		if !exactFields(raw, "size", "beast", "challenge_rating", "charisma_save_modifier", "flies") || json.Unmarshal(raw, &f) != nil || f.Size != "tiny" || !f.Beast || f.Rating < 0 {
			continue
		}
		t.Raw = append(t.Raw, raw...)
		plan.Targets = append(plan.Targets, t)
		plan.Messenger.Beasts = append(plan.Messenger.Beasts, MessengerBeast{ID: t.ID, ChallengeRating: f.Rating, Save: f.Save, Flies: f.Flies})
	}
	return "", nil
}

// messengerRecipient is the creature ruled to match the description at the
// journey's destination, or nil.
func messengerRecipient(ctx context.Context, database statedb.DBTX, campaign uuid.UUID, stats []byte, j srd521.Messenger) (uuid.UUID, error) {
	var stored struct {
		Arrivals []struct {
			CastID    string    `json:"cast_id"`
			Recipient uuid.UUID `json:"recipient_id"`
		} `json:"srd521_messenger_arrival"`
	}
	if json.Unmarshal(stats, &stored) != nil {
		return uuid.Nil, nil
	}
	for _, a := range stored.Arrivals {
		if a.CastID != j.CastID {
			continue
		}
		var there bool
		if err := database.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM npcs WHERE id=$1 AND campaign_id=$2 AND location_id::text=$3 AND alive)`, a.Recipient, campaign, j.DestinationID).Scan(&there); err != nil || !there {
			return uuid.Nil, err
		}
		return a.Recipient, nil
	}
	return uuid.Nil, nil
}
