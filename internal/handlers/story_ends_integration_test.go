//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// ending has the storyteller end a spell, and returns what it says ended, or the refusal.
func (s sceneTable) ending(spell, which string) (string, error) {
	s.t.Helper()
	out, err := game.NewStoryService(testPool).EndMagic(s.t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: spell, Which: which, Reason: "the story"})
	if err != nil {
		return "", err
	}
	what, _ := out["what"].(string)
	return strings.TrimSpace(out["name"].(string) + " " + what), nil
}

func (s sceneTable) ended(spell, which, want string) {
	s.t.Helper()
	got, err := s.ending(spell, which)
	s.must(err)
	if got != want {
		s.t.Fatalf("%q, want %q", got, want)
	}
}

func (s sceneTable) cannotEnd(spell, which, want string) {
	s.t.Helper()
	if got, err := s.ending(spell, which); err == nil || !strings.Contains(err.Error(), want) {
		s.t.Fatalf("%q, %v, want %q", got, err, want)
	}
}

// The storyteller reads which plants are thick and what an enriched crop yields, and says
// when somebody cuts a patch down (#1073, #1074).
func TestIntegrationPlantGrowthInTheStory(t *testing.T) {
	const spell = srd521.PlantGrowthSpell
	s := heldTable(t, "druid", "Bandit", []string{spell}, []string{"Bram"})
	s.cannotEnd("Plant Growth", "", "has thickened no plants here")
	s.refill()
	s.must(s.answer(s.form(game.SceneFormSubject(s.previewIntent(castIntent(spell, 3)).Intent)), game.SceneAnswers{"name_1": {"The hedge"}, "inside_1": {"Bram"}, "name_2": {"The meadow"}, "inside_2": {}, "name_3": {"The orchard"}, "inside_3": {}}))
	p := s.previewIntent(castIntent(spell, 3))
	if !p.Available || len(p.Targets) != 3 {
		t.Fatalf("%+v", p)
	}
	request := s.request(p, uuid.Nil)
	for _, target := range p.Targets {
		if target.Label != "The orchard" {
			request.TargetIDs = append(request.TargetIDs, target.ID)
		}
	}
	s.confirm(request, 3)
	tells := s.tells()
	has(t, tells, "has made these plants here thick and overgrown (Plant Growth): ", "The hedge", "The meadow", "spends 4 feet of movement for every foot", "call end_magic with the spell Plant Growth and the name of the patch")
	if strings.Contains(tells, "orchard") {
		t.Fatalf("the caster left the orchard out: %q", tells)
	}

	s.cannotEnd("Plant Growth", "", "say in which one of the overgrown patches is gone")
	s.cannotEnd("Plant Growth", "The orchard", "say in which one of the overgrown patches is gone")
	s.ended("plant growth", "the hedge", "Plant Growth the hedge")
	if tells = s.tells(); strings.Contains(tells, "hedge") || !strings.Contains(tells, "The meadow") {
		t.Fatalf("%q", tells)
	}
	s.ended("Plant Growth", "", "Plant Growth The meadow")
	if strings.Contains(s.tells(), "Plant Growth") {
		t.Fatalf("%q", s.tells())
	}

	s.cast(spell+":"+srd521.PlantEnrichment, 3, game.SceneAnswers{"name_1": {"The barley"}, "pounds_1": {"4000"}}, false)
	s.mustTell("has enriched the crop “The barley” near here (Plant Growth, 365 days): a harvest gives 8000 pounds of food in place of 4000")
	s.passes(365 * day)
	if strings.Contains(s.tells(), "barley") {
		t.Fatalf("after a year: %q", s.tells())
	}
}

// A Wish that duplicates Remove Curse or Greater Restoration ends a Geas, and so does the
// storyteller when somebody else's magic does (#945, #946).
func TestIntegrationGeasEndsByWishAndStory(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.GeasSpell, wish}, []string{"Bram", "Tam"})
	s.emptyHands()
	bound := func(name string) bool {
		return s.number(`SELECT count(*)::int FROM npcs WHERE id=$1 AND properties ? 'srd521_geas'`, s.names[name]) == 1
	}
	binds := func(name string) {
		t.Helper()
		s.refill()
		s.cast(srd521.GeasSpell, 5, game.SceneAnswers{"target": {name}, "command": {"Guard the bridge."}, "understands": {"yes"}, "suicidal": {"no"}}, true)
		if !bound(name) {
			t.Fatalf("no Geas on %s", name)
		}
	}
	for _, entry := range []string{srd521.RemoveCurseSpell, srd521.GreaterRestoration + ":" + srd521.ConditionCharmed} {
		binds("Bram")
		s.refill()
		s.near(5, "Bram", "Tam")
		p := s.previewIntent(wished(entry))
		if !p.Available || !slices.ContainsFunc(p.Targets, func(x game.ActionTarget) bool { return x.ID == s.names["Bram"] }) {
			t.Fatalf("%s: %+v", entry, p)
		}
		request := s.request(p, s.names["Bram"])
		if p.MaxTargets > 1 {
			request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{s.names["Bram"]}
		}
		s.confirm(request, 3)
		if bound("Bram") || !containsCost(p.Costs, "spell-slot-9", 1) {
			t.Fatalf("%s: the Geas goes on, %+v", entry, p.Costs)
		}
	}

	s.cannotEnd("Geas", "", "nobody is under a Geas of the character")
	binds("Bram")
	binds("Tam")
	s.cannotEnd("Geas", "", "Bram, Tam")
	s.ended("Geas", "tam", "Geas its hold on Tam")
	if bound("Tam") || !bound("Bram") {
		t.Fatal("it ended on the wrong one")
	}
	s.joins("Bram", "brown-bear")
	s.fight(s.names["Bram"])
	s.cannotEnd("Geas", "Bram", "the fight's own rules decide")
	if !bound("Bram") || !s.actor2(s.names["Bram"]).HasFrom(srd521.ConditionCharmed, s.actor.String()) {
		t.Fatalf("%+v", s.actor2(s.names["Bram"]).Instances)
	}
}

// A strong wind blows a Fog Cloud away, magical Darkness puts a Daylight out, and somebody
// dispels a Silence.
func TestIntegrationStoryEndsAStandingArea(t *testing.T) {
	s := heldTable(t, "cleric", "Bandit", []string{srd521.DaylightSpell}, []string{"Bram"})
	s.cast(srd521.DaylightSpell, 3, game.SceneAnswers{"distance_feet": {"30"}, "bright": {"me"}}, false)
	s.mustTell("keeps Daylight going")
	s.ended("daylight", "", "Daylight")
	if strings.Contains(s.tells(), "Daylight") || s.stat("srd521,casting,spell_cohort,daylight") {
		t.Fatalf("%q", s.tells())
	}
	s.hold(srd521.SilenceSpell)
	s.lays(srd521.SilenceSpell, 2, game.SceneAnswers{"inside": {}})
	s.mustTell("No sound is made in or passes through a 20-foot-radius Sphere, and creatures inside are Deafened.")
	s.ended("Silence", "", "Silence")
	if s.concentrationOf() != nil || strings.Contains(s.tells(), "Silence") {
		t.Fatalf("%+v, %q", s.concentrationOf(), s.tells())
	}

	s = heldTable(t, "wizard", "Bandit", []string{srd521.FogCloudSpell, srd521.WebSpell}, []string{"Bram"})
	s.emptyHands()
	s.lays(srd521.FogCloudSpell, 1, game.SceneAnswers{"inside": {}})
	s.mustTell("keeps Fog Cloud going")
	s.cannotEnd("Web", "", "")
	s.ended("Fog Cloud", "", "Fog Cloud")
	if s.concentrationOf() != nil || strings.Contains(s.tells(), "Fog Cloud") {
		t.Fatalf("%+v, %q", s.concentrationOf(), s.tells())
	}
	// In a fight its own rules end it.
	s.refill()
	s.lays(srd521.FogCloudSpell, 1, game.SceneAnswers{"inside": {}})
	s.joins("Bram", "brown-bear")
	s.fight(s.names["Bram"])
	s.cannotEnd("Fog Cloud", "", "the fight's own rules decide")
	if s.encounter().Status != "active" || s.concentrationOf() == nil {
		t.Fatalf("%+v", s.concentrationOf())
	}
}
