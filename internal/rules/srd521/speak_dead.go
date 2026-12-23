package srd521

import (
	"fmt"
	"github.com/google/uuid"
	"slices"
	"strings"
)

const SpeakDeadSpell = "speak-with-dead"
const SpeakDeadSource = prefix + "spells/speak-with-dead"
const SpeakDeadRulingsKey = "srd521_dead_rulings"
const SpeakDeadWindowsKey = "srd521_dead_windows"
const SpeakDeadTargetKey = "srd521_dead_target"
const SpeakDeadDismiss = "dead-dismiss"
const SpeakDeadDuration = 600
const SpeakDeadRangeFeet = 10
const SpeakDeadRepeat = 10 * 86400

type DeadQuestion struct {
	ID        uuid.UUID `json:"id"`
	Language  string    `json:"language"`
	Question  string    `json:"question"`
	Knowledge string    `json:"knowledge"`
	Answer    string    `json:"answer,omitempty"`
	// GM explicitly rules intelligibility, and may authorize an untruthful answer only for an enemy.
	Understood bool `json:"understood"`
	Untruthful bool `json:"untruthful,omitempty"`
}
type DeadRuling struct {
	CorpseID      uuid.UUID      `json:"corpse_id"`
	DiedAt        int            `json:"died_at"`
	Mouth         *bool          `json:"mouth"`
	UndeadAtDeath *bool          `json:"undead_at_death"`
	Enemy         bool           `json:"enemy"`
	Languages     []string       `json:"languages"`
	Questions     []DeadQuestion `json:"questions"`
}

func (r DeadRuling) Validate() error {
	if r.CorpseID == uuid.Nil || r.DiedAt < 0 || r.Mouth == nil || r.UndeadAtDeath == nil || r.Languages == nil || r.Questions == nil || len(r.Languages) > 30 || len(r.Questions) > 20 {
		return fmt.Errorf("invalid corpse ruling")
	}
	for i, l := range r.Languages {
		if strings.TrimSpace(l) != l || len(l) == 0 || len(l) > 60 || slices.Contains(r.Languages[:i], l) {
			return fmt.Errorf("invalid lifetime language")
		}
	}
	seen := map[uuid.UUID]bool{}
	for _, q := range r.Questions {
		if q.ID == uuid.Nil || seen[q.ID] || !DivinationAnswerValid(q.Question) || !slices.Contains(r.Languages, q.Language) || !q.Understood || q.Untruthful && !r.Enemy {
			return fmt.Errorf("invalid lifetime question")
		}
		switch q.Knowledge {
		case "life":
			if !DivinationAnswerValid(q.Answer) || len(strings.Fields(q.Answer)) > 35 {
				return fmt.Errorf("invalid lifetime answer")
			}
		case "unknown", "post-death", "future":
			if q.Answer != "" || q.Untruthful {
				return fmt.Errorf("cannot authorize new knowledge")
			}
		default:
			return fmt.Errorf("unknown knowledge boundary")
		}
		seen[q.ID] = true
	}
	return nil
}
func (q DeadQuestion) Outcome() string {
	if q.Knowledge != "life" {
		return "The corpse does not know."
	}
	return q.Answer
}
func (r DeadRuling) Select(id uuid.UUID) (DeadQuestion, bool) {
	for _, q := range r.Questions {
		if q.ID == id {
			return q, true
		}
	}
	return DeadQuestion{}, false
}
func DeadQuestionChoice(choice string) (uuid.UUID, bool) {
	s, ok := strings.CutPrefix(choice, "dead-ask-")
	id, err := uuid.Parse(s)
	return id, ok && err == nil && id != uuid.Nil && id.String() == s
}
func DeadFollowUp(choice string) bool {
	_, ask := DeadQuestionChoice(choice)
	return ask || choice == SpeakDeadDismiss
}
func SpeakDeadDeath(raw []byte, now int) (DeathRecord, bool) {
	var d DeathRecord
	found, err := strictKey(raw, DeathRecordKey, &d)
	return d, found && err == nil && d.Profile == deathRecordProfile && d.DiedAt >= 0 && d.DiedAt <= now && (slices.Contains(revivableCauses, d.Cause) || d.Cause == DeathByOldAge)
}

type DeadTargetStamp struct {
	ActionID     uuid.UUID  `json:"action_id"`
	WindowCastID *uuid.UUID `json:"window_cast_id,omitempty"`
	DiedAt       int        `json:"died_at"`
	At           int        `json:"at"`
}

func ReadDeadTargetStamp(raw []byte) (*DeadTargetStamp, error) {
	var s DeadTargetStamp
	found, err := strictKey(raw, SpeakDeadTargetKey, &s)
	if !found && err == nil {
		return nil, nil
	}
	if err != nil || s.ActionID == uuid.Nil || (s.WindowCastID != nil && *s.WindowCastID == uuid.Nil) || s.DiedAt < 0 || s.At < s.DiedAt {
		return nil, fmt.Errorf("invalid corpse target stamp")
	}
	return &s, nil
}

type DeadWindow struct {
	CorpseID  uuid.UUID `json:"corpse_id"`
	CastID    uuid.UUID `json:"cast_id"`
	DiedAt    int       `json:"died_at"`
	StartedAt int       `json:"started_at"`
	ExpiresAt int       `json:"expires_at"`
	Asked     int       `json:"asked"`
}

func (w DeadWindow) Active(now int) bool {
	return w.CorpseID != uuid.Nil && w.CastID != uuid.Nil && w.DiedAt >= 0 && w.StartedAt >= w.DiedAt && w.ExpiresAt-w.StartedAt == SpeakDeadDuration && w.StartedAt <= now && now < w.ExpiresAt && w.Asked >= 0 && w.Asked <= ContactMaxQuestions
}
func (w DeadWindow) Live(now int) bool { return w.Active(now) && w.Asked < ContactMaxQuestions }

type DeadReceipt struct {
	Window   *DeadWindow `json:"window,omitempty"`
	Question string      `json:"question,omitempty"`
	Language string      `json:"language,omitempty"`
	Answer   string      `json:"answer,omitempty"`
}
