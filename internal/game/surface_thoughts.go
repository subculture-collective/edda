package game

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	SurfaceThoughtKey   = "srd521_surface_thought"
	ThoughtContactsKey  = "srd521_thought_contacts"
	ThoughtAttentionKey = "srd521_thought_attention"
)

type SurfaceThoughtRuling struct {
	Target        uuid.UUID `json:"target_id"`
	Text          string    `json:"text"`
	DeepText      string    `json:"deep_text,omitempty"`
	AttemptArcana bool      `json:"attempt_arcana,omitempty"`
}

func (r SurfaceThoughtRuling) Valid() bool {
	return r.Target != uuid.Nil && r.Text == strings.TrimSpace(r.Text) && r.Text != "" && len([]rune(r.Text)) <= 500 && !strings.ContainsFunc(r.Text, unicode.IsControl) && (r.DeepText == "" || (r.DeepText == strings.TrimSpace(r.DeepText) && len([]rune(r.DeepText)) <= 500 && !strings.ContainsFunc(r.DeepText, unicode.IsControl))) && (!r.AttemptArcana || r.DeepText != "")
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

// ThoughtAttention is private, caster-owned current attention. The awareness
// fact survives a successful Wisdom save; only a live matching concentration
// enables the target's optional Arcana action.
type ThoughtAttention struct {
	Cast      string           `json:"cast"`
	Target    uuid.UUID        `json:"target"`
	Scene     uuid.UUID        `json:"scene"`
	Encounter uuid.UUID        `json:"encounter"`
	Round     int              `json:"round"`
	Aware     bool             `json:"aware"`
	TryArcana bool             `json:"try_arcana"`
	Save      *srd521.SaveRoll `json:"save,omitempty"`
	Arcana    *srd521.SaveRoll `json:"arcana,omitempty"`
}

func ReadThoughtAttention(raw []byte) ThoughtAttention {
	var r struct {
		Attention ThoughtAttention `json:"srd521_thought_attention"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return ThoughtAttention{}
	}
	return r.Attention
}

// ProbeAttention validates only a genuine next player turn of the same
// encounter, same known creature and same live Detect Thoughts source.
func ProbeAttention(e *combat.Encounter, actor uuid.UUID, a ThoughtAttention, r *SurfaceThought, c *srd521.Concentration) bool {
	if e == nil || e.Status != "active" || e.Active().ID != actor || !e.Active().Player || !e.Budget.Action || r == nil || r.DeepText == "" || c == nil || c.Spell != srd521.DetectThoughtsSpell || a.Cast != c.ID || a.Target != r.Target || a.Scene != r.Scene || a.Encounter != e.ID || e.Round != a.Round+1 || !e.Living(a.Target) || e.Away(a.Target) {
		return false
	}
	if r.AttemptArcana {
		_, ok := ThoughtArcanaCheck(e, a.Target)
		if !ok {
			return false
		}
	}
	return true
}

// ThoughtArcanaCheck is the check that ends Detect Thoughts.
func ThoughtArcanaCheck(e *combat.Encounter, id uuid.UUID) (CreatureCheck, bool) {
	return FoeCheck(e, id, "arcana", "int")
}

// CreatureCheck is what a creature's stat block gives its check with a skill.
type CreatureCheck struct {
	Modifier int
	// Advantage is a Commoner's for the skill it is trained in, and Disadvantage what
	// the thing it checks for gives it.
	Advantage, Disadvantage bool
}

// blockCheck is a stat block's check with skill: the skill it lists, or the modifier of
// ability. trained is the skill of a Commoner's Training, or "".
func blockCheck(m srd521.Monster, trained, skill, ability string) (CreatureCheck, bool) {
	if modifier, ok := m.Skills[skill]; ok {
		return CreatureCheck{Modifier: modifier, Advantage: skill == trained}, true
	}
	a, ok := m.Abilities[ability]
	return CreatureCheck{Modifier: a.Modifier}, ok
}

// FoeCheck is what a creature of the fight brings to a check with skill, by its stat
// block.
func FoeCheck(e *combat.Encounter, id uuid.UUID, skill, ability string) (CreatureCheck, bool) {
	f, ok := e.FactsOf(id)
	if !ok {
		return CreatureCheck{}, false
	}
	trained := ""
	var m srd521.Monster
	var err error
	switch {
	case f.Foe != nil:
		trained = f.Foe.Training
		m, err = f.Foe.Record()
	case f.Bandit != nil:
		m, _, err = f.Bandit.Record()
	case f.Beast != nil:
		m, _, err = f.Beast.Record()
	default:
		return CreatureCheck{}, false
	}
	if err != nil {
		return CreatureCheck{}, false
	}
	return blockCheck(m, trained, skill, ability)
}
