package game

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	SurfaceThoughtKey  = "srd521_surface_thought"
	ThoughtContactsKey = "srd521_thought_contacts"
)

type SurfaceThoughtRuling struct {
	Target uuid.UUID `json:"target_id"`
	Text   string    `json:"text"`
}

func (r SurfaceThoughtRuling) Valid() bool {
	return r.Target != uuid.Nil && r.Text == strings.TrimSpace(r.Text) && r.Text != "" && len([]rune(r.Text)) <= 500 && !strings.ContainsFunc(r.Text, unicode.IsControl)
}

// A GM authorizes one current surface thought for one listener in a scene.
// Server-assigned scene, clock and alias are never accepted from the client.
type SurfaceThought struct {
	SurfaceThoughtRuling
	Scene    uuid.UUID `json:"scene"`
	At       int       `json:"at"`
	Alias    uuid.UUID `json:"alias"`
	Detected bool      `json:"-"`
}

type ThoughtContacts struct {
	Cast    string      `json:"cast"`
	Scene   uuid.UUID   `json:"scene"`
	Targets []uuid.UUID `json:"targets"`
}

// ReadSurfaceThought revalidates the live known creature and private ruling.
// A hidden/covered target is named only by an opaque alias and only if this
// caster's current casting actually sensed it. Text never goes in a preview.
func ReadSurfaceThought(ctx context.Context, db statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, c *srd521.Concentration, follow bool, now int, lock bool) (*SurfaceThought, *CohortTarget, error) {
	if pc.CurrentLocationID == nil {
		return nil, nil, nil
	}
	var detached struct {
		Ruling   SurfaceThought  `json:"srd521_surface_thought"`
		Contacts ThoughtContacts `json:"srd521_thought_contacts"`
	}
	if json.Unmarshal(pc.Stats, &detached) != nil {
		return nil, nil, nil
	}
	r := detached.Ruling
	if !r.Valid() || r.Alias == uuid.Nil || r.Scene != *pc.CurrentLocationID || r.At != now {
		return nil, nil, nil
	}
	query := `SELECT n.name,n.updated_at,n.properties->'srd521_spell_target',n.properties->'srd521_sense' FROM npcs n WHERE n.id=$1 AND n.campaign_id=$2 AND n.location_id=$3 AND n.alive AND n.hp>0 AND EXISTS(SELECT 1 FROM session_logs l WHERE l.campaign_id=n.campaign_id AND n.id=ANY(l.npcs_involved))`
	if lock {
		query += " FOR UPDATE OF n"
	}
	var t CohortTarget
	var senseRaw []byte
	err := db.QueryRow(ctx, query, r.Target, campaign.ID, r.Scene).Scan(&t.Name, &t.UpdatedAt, &t.Raw, &senseRaw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var facts SenseFacts
	if !exactFields(senseRaw, "profile", "actor_ids", "location_id", "hidden", "distance_feet", "direction", "barrier", "sense", "kind") ||
		json.Unmarshal(senseRaw, &facts) != nil || facts.Profile != senseProfile || facts.Location != r.Scene || facts.Hidden == nil ||
		!slices.Contains(facts.Actors, pc.ID) || facts.Sense != srd521.ThoughtsSense || facts.Distance == nil ||
		!srd521.ThoughtsSensed(facts.Subject, *facts.Distance, "none") {
		return nil, nil, nil
	}
	t.Kind, t.ID = "thought", r.Alias
	visible, ok := parseSpellTarget(t.Raw, pc.ID, pc.CurrentLocationID, true)
	if ok && !*facts.Hidden && *visible.Sight && *visible.Distance <= 30 && visible.Cover != "total" {
		return &r, &t, nil
	}
	live := c != nil && c.Spell == srd521.DetectThoughtsSpell && c.StartedAt <= now && now < c.ExpiresAt
	if follow && live && detached.Contacts.Cast == c.ID && detached.Contacts.Scene == r.Scene && slices.Contains(detached.Contacts.Targets, r.Target) && !*facts.Hidden && SenseAllows(srd521.DetectThoughtsSpell, facts) {
		r.Detected = true
		t.Name = "Previously sensed thoughts"
		return &r, &t, nil
	}
	return nil, nil, nil
}
