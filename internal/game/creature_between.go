package game

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// CreatureBetweenKey holds the owner's ruling on the character's stats.
const CreatureBetweenKey = "srd521_creature_between"

// CreatureBetweenTool names the ruling in the session log.
const CreatureBetweenTool = "gm_creature_between"

// CreatureBetween is the campaign owner's ruling, on a Halfling's turn, that
// one creature of the encounter stands between the Halfling and some foes, and
// that nothing else does. It lasts until a creature moves, a creature falls or
// the round ends. Naturally Stealthy and Halfling Nimbleness read it.
type CreatureBetween struct {
	Actor    uuid.UUID `json:"actor_id"`
	Location uuid.UUID `json:"location_id"`
	Revision string    `json:"revision"`
	// Creature is nil when nothing stands there: the ruling is withdrawn.
	Creature *uuid.UUID `json:"creature_id"`
	// Size is needed only for a creature whose stat block names no one size.
	Size string      `json:"size,omitempty"`
	Foes []uuid.UUID `json:"foe_ids"`
	// RulingID is set by the server.
	RulingID uuid.UUID `json:"ruling_id,omitzero"`
}

func (r CreatureBetween) Validate() error {
	if r.Actor == uuid.Nil || r.Location == uuid.Nil || r.Revision == "" {
		return errors.New("choose the current character, scene and turn")
	}
	if r.Creature == nil {
		if len(r.Foes) > 0 || r.Size != "" {
			return errors.New("choose the creature that stands between them")
		}
		return nil
	}
	if *r.Creature == uuid.Nil || len(r.Foes) == 0 {
		return errors.New("choose the creature and at least one foe behind it")
	}
	seen := map[uuid.UUID]bool{*r.Creature: true}
	for _, id := range r.Foes {
		if id == uuid.Nil || seen[id] {
			return errors.New("choose each foe once; a creature can't stand in front of itself")
		}
		seen[id] = true
	}
	return nil
}

// ReadCreatureBetween reads the ruling, or nil.
func ReadCreatureBetween(stats []byte) (*CreatureBetween, error) {
	var env struct {
		Rule *CreatureBetween `json:"srd521_creature_between"`
	}
	if err := json.Unmarshal(stats, &env); err != nil {
		return nil, err
	}
	if env.Rule == nil || env.Rule.Creature == nil {
		return nil, nil
	}
	return env.Rule, env.Rule.Validate()
}

// betweenTraits reports the two Halfling traits that read the ruling.
func betweenTraits(pc domain.PlayerCharacter) (nimble, stealthy bool) {
	sheet, err := srd521.Project(pc.Stats, pc.Level, pc.HP, pc.MaxHP, pc.Experience)
	if err != nil {
		return false, false
	}
	return srd521.HasSpeciesTrait(sheet, srd521.TraitHalflingNimbleness), srd521.HasSpeciesTrait(sheet, srd521.TraitNaturallyStealthy)
}

// CreatureBetweenPose names the positions the ruling was made for: the round,
// how far the character has moved, and who is up and where. An attack or a
// spell leaves them alone. It is empty unless it is the character's own turn.
func CreatureBetweenPose(pc domain.PlayerCharacter, e *combat.Encounter) string {
	if pc.CurrentLocationID == nil || e == nil || e.Status != "active" || !e.Active().Player || e.Active().ID != pc.ID {
		return ""
	}
	pose := []any{pc.ID, *pc.CurrentLocationID, e.ID, e.Round, e.Budget.Moved}
	for _, a := range e.Actors {
		pose = append(pose, a.ID, a.HP > 0)
		if !a.Player {
			pose = append(pose, e.SpaceOf(a.ID))
		}
	}
	raw, err := json.Marshal(pose)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("creature-between-v1:%x", sha256.Sum256(raw))
}

// CreatureBetweenRevision is what a new ruling must name: the positions and
// the ruling it replaces. It is empty for a character without the traits and
// in a fight with no third creature.
func CreatureBetweenRevision(pc domain.PlayerCharacter, e *combat.Encounter) string {
	pose := CreatureBetweenPose(pc, e)
	if pose == "" || !e.Multi() {
		return ""
	}
	if nimble, stealthy := betweenTraits(pc); !nimble && !stealthy {
		return ""
	}
	current, err := ReadCreatureBetween(pc.Stats)
	if err != nil {
		return ""
	}
	raw, err := json.Marshal([]any{pose, current})
	if err != nil {
		return ""
	}
	return fmt.Sprintf("creature-between-ruling-v1:%x", sha256.Sum256(raw))
}

// BetweenChoice is one creature the owner may rule on.
type BetweenChoice struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Foe  bool      `json:"foe"`
	// Sizes has one entry when the size is known. Otherwise the owner chooses.
	Sizes []string `json:"sizes"`
}

// CreatureBetweenChoices lists the creatures still up that the player can see.
func CreatureBetweenChoices(e *combat.Encounter) []BetweenChoice {
	out := []BetweenChoice{}
	for _, a := range e.Actors {
		if !a.Player && a.HP > 0 && !e.Unseen(a.ID) {
			out = append(out, BetweenChoice{ID: a.ID, Name: a.Name, Foe: !a.Ally, Sizes: betweenSizes(e, a)})
		}
	}
	return out
}

// betweenSizes are the sizes a creature may have: its recorded one, or those
// of its stat block, or all six when nothing says.
func betweenSizes(e *combat.Encounter, a combat.EncounterActor) []string {
	if a.Size != "" {
		return []string{a.Size}
	}
	facts, _ := e.FactsOf(a.ID)
	var m srd521.Monster
	var err error
	switch {
	case facts.Bandit != nil:
		m, _, err = facts.Bandit.Record()
	case facts.Beast != nil:
		m, err = facts.Beast.Pinned()
	case facts.Foe != nil:
		m, err = facts.Foe.Record()
	case facts.Summon != nil:
		m, err = facts.Summon.Record()
	}
	if err != nil || len(m.Sizes) == 0 {
		return []string{"tiny", "small", "medium", "large", "huge", "gargantuan"}
	}
	return m.Sizes
}

// Matches reports that the ruling names creatures still up in the encounter,
// and the creature's size where its stat block leaves it open.
func (r CreatureBetween) Matches(e *combat.Encounter) bool {
	choices := CreatureBetweenChoices(e)
	found := func(id uuid.UUID, foe bool) *BetweenChoice {
		i := slices.IndexFunc(choices, func(c BetweenChoice) bool { return c.ID == id && (!foe || c.Foe) })
		if i < 0 {
			return nil
		}
		return &choices[i]
	}
	if r.Creature == nil {
		return true
	}
	c := found(*r.Creature, false)
	if c == nil || r.Size == "" && len(c.Sizes) != 1 || r.Size != "" && !slices.Contains(c.Sizes, r.Size) {
		return false
	}
	return !slices.ContainsFunc(r.Foes, func(id uuid.UUID) bool { return found(id, true) == nil })
}

// Text is the ruling as the history shows it.
func (r CreatureBetween) Text(player string, e *combat.Encounter) string {
	if r.Creature == nil {
		return "The GM ruled that no creature stands between " + player + " and its foes."
	}
	creature, foes := "", []string{}
	for _, a := range e.Actors {
		if a.ID == *r.Creature {
			creature = a.Name
		} else if slices.Contains(r.Foes, a.ID) {
			foes = append(foes, a.Name)
		}
	}
	return "The GM ruled that " + creature + ", and nothing else, stands between " + player + " and " + joinNames(foes) + "."
}

// applyCreatureBetween puts the current ruling on the encounter for a Hide or
// a step toward a foe, and reports whether the character has a trait that
// could read one. A ruling for earlier positions is ignored.
func applyCreatureBetween(ctx context.Context, db statedb.DBTX, campaign uuid.UUID, pc domain.PlayerCharacter, e *combat.Encounter, now int) (bool, error) {
	nimble, stealthy := betweenTraits(pc)
	if !nimble && !stealthy {
		return false, nil
	}
	r, err := ReadCreatureBetween(pc.Stats)
	if err != nil {
		return false, err
	}
	if r == nil || r.Actor != pc.ID || r.Revision != CreatureBetweenPose(pc, e) || !r.Matches(e) {
		return true, nil
	}
	var ruled bool
	if err := db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM session_logs WHERE campaign_id=$1 AND input_type='meta' AND tool_calls->0->>'Tool'=$3 AND tool_calls->0->'Arguments'->>'ruling_id'=$2)`, campaign, r.RulingID.String(), CreatureBetweenTool).Scan(&ruled); err != nil {
		return true, err
	}
	if !ruled {
		return true, nil
	}
	b := &combat.Between{Creature: *r.Creature, Foes: r.Foes, OwnSize: srd521.CharacterSize(pc.Stats), Size: r.Size, Nimble: nimble, Stealthy: stealthy}
	if b.Size == "" {
		for _, c := range CreatureBetweenChoices(e) {
			if c.ID == b.Creature {
				b.Size = c.Sizes[0]
			}
		}
	}
	// A live Enlarge/Reduce changes either size.
	for id, size := range map[uuid.UUID]*string{pc.ID: &b.OwnSize, b.Creature: &b.Size} {
		var err error
		if *size, err = resizedNow(ctx, db, campaign, id, *size, now); err != nil {
			return true, err
		}
	}
	e.SetBetween(b)
	return true, nil
}

// resizedNow is a creature's size with the live Enlarge or Reduce on it.
func resizedNow(ctx context.Context, db statedb.DBTX, campaign, id uuid.UUID, size string, now int) (string, error) {
	effects, err := ReadCohortEffects(ctx, db, campaign, id, srd521.EnlargeReduceSpell, now)
	if err != nil || len(effects) == 0 {
		return size, err
	}
	if resized, ok := srd521.ResizedCreature(size, effects[0].Concentration.Choice); ok {
		return resized, nil
	}
	return size, nil
}
