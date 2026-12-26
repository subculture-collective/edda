package game

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
)

// glibnessLine tells the storyteller what a live Glibness does to the character's
// words.
func glibnessLine(stats []byte, now int) string {
	state := ReadGlibness(stats, now)
	if state == nil {
		return ""
	}
	return "speaks under Glibness (" + srd521.TimeLeft(state.ExpiresAt-now) + "): magic that tells whether they speak the truth, such as Zone of Truth or Detect Thoughts, shows that they do, whatever they say. People without such magic judge their words as usual"
}

// standingLines tell the storyteller what the areas of the character's own spells do
// to the scene: the one Concentration holds, and a Daylight.
func standingLines(casting *srd521.CastingBuild, stats []byte, location *uuid.UUID, now int) []string {
	if casting == nil {
		return nil
	}
	out := []string{}
	add := func(id string, ends int) {
		spell, _ := srd521.CohortSpellByID(id)
		if scene := srd521.StandingScene(id); scene != "" && ends > now {
			out = append(out, "keeps "+spell.Label+" going where they cast it ("+srd521.TimeLeft(ends-now)+"). "+scene)
		}
	}
	if c := casting.Concentration; c != nil && c.StartedAt <= now {
		add(c.Spell, c.ExpiresAt)
	}
	if _, shines := liveDaylight(stats, location, now); shines {
		add(srd521.DaylightSpell, casting.SpellCohort.Daylight.ExpiresAt)
	}
	return out
}

// endStanding ends an area of the character's own spells that the story broke, such as a
// Fog Cloud in a strong wind. It returns nothing when end means another spell. An area that
// holds somebody is one of live, and ends as such.
func (s *StoryService) endStanding(ctx context.Context, campaign, actor uuid.UUID, end tools.MagicEnd, location *uuid.UUID, live []StoryMagic, now int) (map[string]any, error) {
	var stats []byte
	if err := s.db.QueryRow(ctx, `SELECT stats FROM player_characters WHERE id=$1 AND campaign_id=$2`, actor, campaign).Scan(&stats); err != nil {
		return nil, err
	}
	var stored struct {
		Build *srd521.Build `json:"srd521"`
	}
	if err := json.Unmarshal(stats, &stored); err != nil {
		return nil, err
	}
	if stored.Build == nil || stored.Build.Casting == nil {
		return nil, nil
	}
	named := func(id string) bool {
		spell, _ := srd521.CohortSpellByID(id)
		return srd521.StandingScene(id) != "" && strings.EqualFold(end.Spell, spell.Label) && !slices.ContainsFunc(live, func(m StoryMagic) bool { return m.Spell == id })
	}
	held := stored.Build.Casting.Concentration
	if held != nil && (held.StartedAt > now || now >= held.ExpiresAt || !named(held.Spell)) {
		held = nil
	}
	_, shines := liveDaylight(stats, location, now)
	if held == nil && (!shines || !named(srd521.DaylightSpell)) {
		return nil, nil
	}
	if err := s.noFight(ctx, campaign, end.Spell); err != nil {
		return nil, err
	}
	out := map[string]any{"reason": end.Reason}
	if held == nil {
		out["name"] = srd521.ConcentrationLabel(srd521.DaylightSpell)
		_, err := s.db.Exec(ctx, `UPDATE player_characters SET stats=stats#-'{srd521,casting,spell_cohort,daylight}',updated_at=clock_timestamp() WHERE id=$1 AND campaign_id=$2`, actor, campaign)
		return out, err
	}
	cast, err := uuid.Parse(held.ID)
	if err != nil {
		return nil, fmt.Errorf("read the casting: %w", err)
	}
	out["name"] = srd521.ConcentrationLabel(held.Spell)
	return out, EndCast(ctx, s.db, campaign, actor, cast)
}

// noFight refuses to end a spell by the story while a fight goes on.
func (s *StoryService) noFight(ctx context.Context, campaign uuid.UUID, spell string) error {
	encounter, err := ReadEncounter(ctx, s.db, campaign)
	if err != nil {
		return err
	}
	if encounter != nil && encounter.Status == "active" {
		return errors.New("the fight's own rules decide when " + spell + " ends")
	}
	return nil
}
