//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// companionTable is a level 18 Draconic Sorcerer, whose Dragon Companion waives the Material
// component, lets it cast Summon Dragon once without a slot, and lets any casting last a
// minute without Concentration.
func companionTable(t *testing.T) sceneTable {
	t.Helper()
	f := newSorcererChoiceTable(t, 18, map[string]any{"subclass": srd521.DraconicSorcery})
	return sceneTable{ruledTable: ruledTable{featureTable: f}, class: "sorcerer", names: map[string]uuid.UUID{"me": f.actor}, kept: map[string]bool{}}
}

// resists are the damage types that live castings of Summon Dragon let their caster resist.
func (s sceneTable) resists() string {
	s.t.Helper()
	found, err := srd521.DragonResistances([]byte(s.word(`SELECT stats::text FROM player_characters WHERE id=$1`, s.actor)), s.clock())
	s.must(err)
	var out []string
	for _, r := range found {
		out = append(out, r.DamageType)
	}
	return strings.Join(out, " ")
}

// A casting may use a slot or the free use, and may take Concentration or last a minute,
// in any mix.
func TestIntegrationDragonCompanion(t *testing.T) {
	for _, mode := range []string{"", "free-", "brief-", "free-brief-"} {
		t.Run(mode+"cold-fire", func(t *testing.T) {
			s := companionTable(t)
			s.dragonSpace(10)
			free, brief := strings.HasPrefix(mode, "free-"), strings.Contains(mode, "brief-")
			slot, level, spent, resource, lasts := 6, 6, 1, "spell-slot-6", "1 hour"
			if free {
				slot, level, spent, resource = 0, 5, 0, srd521.FeatureDragonCompanion
			}
			if brief {
				lasts = "1 minute"
			}
			before := campaignSnapshot(t, s.campaign)
			p := s.featureTable.cast(srd521.SummonDragonSpell+":"+mode+"cold-fire", slot)
			if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: resource, Amount: 1}) || campaignSnapshot(t, s.campaign) != before || !slices.Contains(p.SourceIDs, srd521.DragonCompanionSource()) || strings.Contains(strings.Join(p.Options, " "), "Replaces your current concentration") == brief {
				t.Fatalf("%+v", p)
			}
			has(t, strings.Join(p.Options, " "), "Dragon Companion waives the Material component.")
			request := s.request(p, p.Targets[0].ID)
			s.rollsBack(request, nil, append(actionStages, [2]string{"npcs", "INSERT"})...)
			request, done := s.races(request)
			s.replays(request, done)
			r := receiptAs[srd521.CohortCastReceipt](t, done)
			if r.SlotsBefore-r.SlotsAfter != spent || r.SlotLevel != level || (r.After == nil) != brief || s.ledger().DragonCompanionSpent != 1-spent || !slices.Contains(r.SourceIDs, srd521.DragonCompanionSource()) {
				t.Fatalf("%+v", r)
			}
			s.names["spirit"] = uuid.MustParse(r.Results[0].TargetID)
			if got := s.resists(); got != "cold" {
				t.Fatalf("resists %q", got)
			}
			if got := s.undead(); !strings.HasSuffix(got, "'s Draconic Spirit ("+lasts+" left)") {
				t.Fatal(got)
			}
		})
	}
}

// Only a Long Rest gives the free casting back, and a brief casting leaves the caster's
// Concentration alone. Two castings may be live at once, each with its own Resistance.
func TestIntegrationDragonCompanionRestAndConcentration(t *testing.T) {
	s := companionTable(t)
	const free = srd521.SummonDragonSpell + ":free-brief-cold-fire"
	s.dragonSpace(10)
	s.refused(castIntent(free, 5), "no spell slot")
	long := s.calls("fire-fire", 6, 10)
	first := s.names["spirit"]
	short := s.calls("free-brief-cold-fire", 0, 10)
	if long.After == nil || short.After == nil || short.After.ID != long.After.ID || short.After.ExpiresAt != long.After.ExpiresAt {
		t.Fatal("the brief casting took the caster's Concentration")
	}
	s.names["first"] = first
	if a, b, r := s.object("first"), s.object("spirit"), s.resists(); a != "t 60 here animated" || b != "t 50 here animated" || r != "fire cold" {
		t.Fatalf("%s; %s; %s", a, b, r)
	}
	s.dragonSpace(10)
	s.refused(castIntent(free, 0), "Long Rest")
	// The brief spirit leaves after a minute, and its record goes with it.
	s.passes(60)
	if a, b, r := s.object("first"), s.object("spirit"), s.resists(); a != "t 60 here animated" || b != "f 0 gone" || r != "fire" {
		t.Fatalf("%s; %s; %s", a, b, r)
	}
	if s.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND stats ? 'srd521_dragon_companions'`, s.actor) != 0 {
		t.Fatal("an expired companion's record stays")
	}
	s.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	s.dragonSpace(10)
	s.refused(castIntent(free, 0), "Long Rest")
	if got := s.object("first"); got != "f 0 gone" || s.resists() != "" {
		t.Fatalf("after an hour: %s, resists %q", got, s.resists())
	}
	rest := s.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if !slices.Contains(rest.Recovered, srd521.ResourceChange{ID: srd521.FeatureDragonCompanion, Label: "Dragon Companion", Before: 0, After: 1}) || s.ledger().DragonCompanionSpent != 0 {
		t.Fatalf("%+v", rest.Recovered)
	}
	s.dragonSpace(10)
	if p := s.featureTable.cast(free, 0); !p.Available {
		t.Fatal(p.Reason)
	}
}

// Metamagic works on the spell: Distant Spell sets the spirit down 120 feet away, Extended
// Spell doubles the hour, and a brief casting has no Concentration to extend.
func TestIntegrationSummonDragonMetamagic(t *testing.T) {
	s := companionTable(t)
	s.spend(map[string]any{"metamagic": []string{"careful-spell", "distant-spell", "extended-spell", "heightened-spell", "quickened-spell", "subtle-spell"}})
	cast := func(choice string, slot int, options ...string) game.ActionIntent {
		return castIntent(strings.Join(append([]string{srd521.SummonDragonSpell + ":" + choice}, options...), "+"), slot)
	}
	form := s.form(game.SceneFormSubject(cast("cold-fire", 5)))
	s.mustRefuse(form, game.SceneAnswers{"distance_feet": {"121"}}, "120")
	s.must(s.answer(form, game.SceneAnswers{"distance_feet": {"120"}}))
	s.refused(cast("cold-fire", 5), "within 60 feet")
	p := s.previewIntent(cast("cold-fire", 5, "distant-spell"))
	if !p.Available {
		t.Fatal(p.Reason)
	}
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(p, p.Targets[0].ID), 3))), "appears 120 feet from you")
	s.dragonSpace(10)
	s.refused(cast("brief-cold-fire", 5, "extended-spell"), "")
	p = s.previewIntent(cast("cold-fire", 5, "extended-spell"))
	if !p.Available {
		t.Fatal(p.Reason)
	}
	r := receiptAs[srd521.CohortCastReceipt](t, s.confirm(s.request(p, p.Targets[0].ID), 3))
	if r.After == nil || r.After.ExpiresAt-r.After.StartedAt != 7200 {
		t.Fatalf("%+v", r.After)
	}
	if got := s.undead(); !strings.HasSuffix(got, "(2 hours left)") {
		t.Fatal(got)
	}
	s.besets("skeleton", 60, 20, 1)
	s.dragonSpace(10)
	p = s.previewIntent(cast("cold-fire", 5, "quickened-spell"))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) {
		t.Fatalf("%+v", p)
	}
}
