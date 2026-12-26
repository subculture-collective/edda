package game

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// Mirage Arcane (SRD 5.2.1 PDF p. 149; adapted, see Attribution) is a story spell whose
// terrain feels real. In a fight the storyteller says whom it slows and whom it cuts off,
// as with the ground of a Hallow (holy_ground.go).
const (
	mirageRulingKey     = "srd521_mirage_ruling"
	mirageRulingProfile = "mirage-terrain-v1"
)

// mirageRuling is the storyteller's answer about the terrain in a fight. It holds for the
// turn it was given on.
type mirageRuling struct {
	Profile   string        `json:"profile"`
	Location  uuid.UUID     `json:"location_id"`
	Encounter uuid.UUID     `json:"encounter_id"`
	Round     int           `json:"round"`
	Turn      int           `json:"turn"`
	Terrain   combat.Mirage `json:"terrain"`
}

// miragesAt reports a Mirage Arcane that was cast at a location.
func (m StoryMagic) miragesAt(location *uuid.UUID) bool {
	return m.Spell == srd521.MirageArcaneSpell && location != nil && m.Location == *location
}

// MirageAt reports a live Mirage Arcane of a character at a location.
func MirageAt(stats []byte, location *uuid.UUID, now int) bool {
	return slices.ContainsFunc(StoryMagicOn(stats, location, now), func(m StoryMagic) bool { return m.miragesAt(location) })
}

// readMirage reads what the storyteller said of the terrain in this turn of the fight, or
// nil.
func readMirage(stats []byte, location *uuid.UUID, encounter *combat.Encounter) *combat.Mirage {
	var stored map[string]json.RawMessage
	var r mirageRuling
	if location == nil || encounter == nil || encounter.Status != "active" || json.Unmarshal(stats, &stored) != nil ||
		!exactFields(stored[mirageRulingKey], "profile", "location_id", "encounter_id", "round", "turn", "terrain") || json.Unmarshal(stored[mirageRulingKey], &r) != nil {
		return nil
	}
	if r.Profile != mirageRulingProfile || r.Location != *location || r.Encounter != encounter.ID || r.Round != encounter.Round || r.Turn != encounter.Turn {
		return nil
	}
	return &r.Terrain
}

// mirageSays tells what the terrain does to the creatures of a fight.
func mirageSays(m *combat.Mirage, names func([]uuid.UUID) string) string {
	var out []string
	if on := names(m.Rough); on != "" {
		out = append(out, "Difficult Terrain slows "+on+".")
	}
	if on := names(m.Even); on != "" {
		out = append(out, "The Difficult Terrain here doesn't slow "+on+".")
	}
	if on := names(m.Beyond); on != "" {
		out = append(out, "Something that nobody can cross on foot is between "+on+" and everybody else.")
	}
	if len(out) == 0 {
		return "The illusion slows and stops nobody here."
	}
	return strings.Join(out, " ")
}

// mirage asks whom the terrain of a Mirage Arcane slows and stops in a fight.
func (b *sceneBuilder) mirage() *SceneForm {
	live := slices.DeleteFunc(StoryMagicOn(b.pc.Stats, b.pc.CurrentLocationID, b.now), func(m StoryMagic) bool { return !m.miragesAt(b.pc.CurrentLocationID) })
	if !b.fighting() || len(live) == 0 {
		return nil
	}
	form := &SceneForm{Title: "The terrain of your " + live[0].Contract().Label}
	for _, m := range live {
		form.Help += "You said: “" + m.What + "”. "
	}
	form.Help += live[0].Contract().Effect
	options := []SceneOption{}
	for _, a := range b.enc.Actors {
		if a.HP > 0 || a.Player {
			o := SceneOption{ID: a.ID.String(), Label: a.Name}
			if a.Player {
				o.Label += " (you)"
			}
			options = append(options, o)
		}
	}
	now := readMirage(b.pc.Stats, b.pc.CurrentLocationID, b.enc)
	stands := now
	if stands == nil {
		stands = b.enc.Mirage
	}
	if stands == nil {
		stands = &combat.Mirage{}
	}
	who := func(id, label string, ids []uuid.UUID) SceneField {
		return SceneField{ID: id, Label: label, Kind: SceneMany, Options: options, Optional: true, Value: idStrings(ids)}
	}
	form.Fields = []SceneField{
		who("rough", "Who is on ground that is Difficult Terrain in the illusion", stands.Rough),
		who("even", "Who is on ground that is really Difficult Terrain, and is clear in the illusion", stands.Even),
		who("beyond", "Who is on the other side of something in the illusion that nobody can cross on foot, such as a wall or a crevasse", stands.Beyond),
	}
	read := func(v SceneAnswers) (combat.Mirage, error) {
		m := combat.Mirage{Rough: v.ids("rough"), Even: v.ids("even"), Beyond: v.ids("beyond")}
		if slices.ContainsFunc(m.Rough, func(id uuid.UUID) bool { return slices.Contains(m.Even, id) }) {
			return m, errors.New("The ground under a creature is Difficult Terrain in the illusion, or clear, but not both.")
		}
		if len(m.Beyond) == len(options) {
			return m, errors.New("Name only the creatures on one side of what is in the way.")
		}
		return m, nil
	}
	b.settle(form, mirageRulingKey, "", func(stats []byte) bool { return readMirage(stats, b.pc.CurrentLocationID, b.enc) == nil }, func(v SceneAnswers) (any, error) {
		terrain, err := read(v)
		return mirageRuling{Profile: mirageRulingProfile, Location: *b.pc.CurrentLocationID, Encounter: b.enc.ID, Round: b.enc.Round, Turn: b.enc.Turn, Terrain: terrain}, err
	})
	settled := form.answer
	form.answer = func(v SceneAnswers) (*SceneRuling, error) {
		ruling, err := settled(v)
		if err != nil {
			return nil, err
		}
		terrain, err := read(v)
		ruling.Text = "The GM ruled on the terrain of your " + live[0].Contract().Label + ". " + mirageSays(&terrain, func(ids []uuid.UUID) string { return namesOf(options, ids) })
		return ruling, err
	}
	return form
}

// prepareMirage prepares saying whom the terrain of a Mirage Arcane slows and stops in a
// fight. It returns why that can't be done, or "".
func prepareMirage(ctx context.Context, database statedb.DBTX, campaign domain.Campaign, pc domain.PlayerCharacter, plan *CohortPlan, self CohortTarget) (string, error) {
	encounter, err := ReadEncounter(ctx, database, campaign.ID)
	if err != nil {
		return "", err
	}
	label := plan.Spell.Label
	if encounter == nil || encounter.Status != "active" {
		return "Outside a fight the storyteller says how the terrain of your " + label + " slows and stops creatures.", nil
	}
	if !slices.ContainsFunc(plan.Story.Live, func(m StoryMagic) bool { return m.miragesAt(pc.CurrentLocationID) }) {
		return "No " + label + " of yours is here.", nil
	}
	terrain := readMirage(pc.Stats, pc.CurrentLocationID, encounter)
	if terrain == nil {
		return "Ask the storyteller whom the terrain of your " + label + " slows or stops.", nil
	}
	plan.Story.Terrain, plan.Targets = terrain, []CohortTarget{self}
	plan.Story.walks = mirageSays(terrain, func(ids []uuid.UUID) string {
		names := []string{}
		for _, a := range encounter.Actors {
			if slices.Contains(ids, a.ID) {
				names = append(names, a.Name)
			}
		}
		return joinNames(names)
	})
	return "", nil
}

// Walks says whom the terrain of a Mirage Arcane slows and stops.
func (p *StoryPlan) Walks() string { return p.walks }

// mirageRules say it for the preview.
func (p *StoryPlan) mirageRules() string {
	if p.walks == "" {
		return "The storyteller says whom the terrain of your " + p.Spell.Label + " slows, and whom it cuts off from the others. Truesight changes nothing about that. It takes no action."
	}
	return p.walks + " That holds for this fight, until the storyteller says otherwise. It takes no action."
}
