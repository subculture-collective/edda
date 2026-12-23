package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// prepareResourceful reuses the ordinary rest preview. Only the campaign
// owner's explicitly declared other character may receive an overflow gain.
// Neither the declaration nor a roster is accepted from the client.
func prepareResourceful(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, intent ActionIntent, lock bool) (*StoredAction, error) {
	share := intent.EntryID == srd521.ResourcefulShare
	alias := share || intent.EntryID == srd521.ResourcefulRest
	rest := intent
	if alias {
		rest.EntryID = ""
	}
	result, err := prepareLifecycle(ctx, campaign, pc, rest)
	if err != nil {
		return nil, err
	}
	p := result.Preview
	p.Intent = intent
	if !p.Available {
		return result, nil
	}
	var env struct {
		Build     srd521.Build    `json:"srd521"`
		Recipient json.RawMessage `json:"srd521_resourceful_recipient"`
	}
	if err := json.Unmarshal(pc.Stats, &env); err != nil {
		return nil, err
	}
	refuse := func() (*StoredAction, error) {
		p.Available = false
		p.Reason = "This Resourceful choice is unavailable."
		p.Options = nil
		return result, nil
	}
	if !srd521.HasResourceful(pc.Stats) {
		if alias {
			return refuse()
		}
		return result, nil
	}
	if pc.UserID == uuid.Nil || pc.UserID != campaign.CreatedBy || intent.Quantity != 0 || intent.Coins != nil || intent.Craft != nil || intent.Load != nil {
		return refuse()
	}
	if f := env.Build.FeatSelection; f != nil && f.LastLongRest != nil {
		now, err := ReadSpellClock(ctx, db, campaign.ID)
		if err != nil {
			return nil, err
		}
		if reason := srd521.LongRestWait(f.LastLongRest, now); reason != "" {
			p.Available = false
			p.Reason = reason
			return result, nil
		}
	}
	if _, stopped, _ := srd521.ParseLongRestEntry(rest.EntryID); stopped > 0 {
		return result, nil
	}
	held, err := srd521.DecodeHeroicInspiration(pc.Stats)
	if err != nil {
		return refuse()
	}
	note := "Resourceful grants Heroic Inspiration when the Long Rest finishes."
	if held {
		note = "You already hold Heroic Inspiration. The new gain will be lost."
	}
	if share {
		var id uuid.UUID
		if !held || json.Unmarshal(env.Recipient, &id) != nil || id == uuid.Nil || id == pc.ID {
			return refuse()
		}
		_, other, err := ReadActionSnapshot(ctx, db, campaign.ID, id, pc.UserID, lock)
		if errors.Is(err, pgx.ErrNoRows) {
			return refuse()
		}
		if err != nil {
			return nil, err
		}
		has, err := srd521.DecodeHeroicInspiration(other.Stats)
		if err != nil || has || other.Status != "active" || other.HP < 1 {
			return refuse()
		}
		result.ResourcefulRecipient = id
		p.ExpectedRevision = fmt.Sprintf("resourceful:%x", sha256.Sum256([]byte(p.ExpectedRevision+id.String()+other.UpdatedAt.String())))
		note = "Keep your Heroic Inspiration and give the new gain to " + other.Name + " when the Long Rest finishes."
	}
	p.Options = append(p.Options, note)
	p.SourceIDs = append(p.SourceIDs, srd521.ResourcefulSource)
	return result, nil
}
