package combat

import (
	"errors"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Mirage is what the terrain of the player's Mirage Arcane does to the creatures of the
// fight, as the storyteller says. It feels real, so Truesight changes none of it.
type Mirage struct {
	// Rough are the creatures on clear ground that is Difficult Terrain now, and Even
	// those on Difficult Terrain of the place that is clear ground now.
	Rough []uuid.UUID `json:"rough,omitempty"`
	Even  []uuid.UUID `json:"even,omitempty"`
	// Beyond are the creatures on one side of something that nobody can cross on foot.
	Beyond []uuid.UUID `json:"beyond,omitempty"`
}

func (m *Mirage) rough(id uuid.UUID) bool { return m != nil && slices.Contains(m.Rough, id) }
func (m *Mirage) even(id uuid.UUID) bool  { return m != nil && slices.Contains(m.Even, id) }

// parts reports two creatures that can't walk to each other.
func (m *Mirage) parts(a, b uuid.UUID) bool {
	return m != nil && slices.Contains(m.Beyond, a) != slices.Contains(m.Beyond, b)
}

// mirageBars is why the player and foe can't get nearer to each other on foot, or nil.
func (e *Encounter) mirageBars(foe uuid.UUID, kind string) error {
	if kind == EncounterApproach && e.Mirage.parts(e.player().ID, foe) {
		return errors.New("The terrain of the " + mirageLabel + " stands in the way.")
	}
	return nil
}

var mirageLabel = func() string { s, _ := srd521.StorySpellByID(srd521.MirageArcaneSpell); return s.Label }()
