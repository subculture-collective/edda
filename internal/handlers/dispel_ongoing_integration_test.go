//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// puts casts spells on the caster or on one of its objects.
func (s sceneTable) puts(entry string, slot int, on uuid.UUID) {
	s.t.Helper()
	id, _, _ := strings.Cut(entry, ":")
	s.refill()
	s.hold(id)
	p := s.previewIntent(castIntent(entry, slot))
	if !p.Available || !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == on }) {
		s.t.Fatalf("%s: %+v", entry, p)
	}
	request := s.request(p, on)
	if p.MaxTargets > 1 {
		request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{on}
	}
	s.confirm(request, 3)
}

// stat reports whether the caster's stats hold something under these keys.
func (s sceneTable) stat(path string) bool {
	s.t.Helper()
	return s.number(`SELECT count(*)::int FROM player_characters WHERE id=$1 AND stats #> string_to_array($2,',') IS NOT NULL`, s.actor, path) == 1
}

// Every ongoing spell on a creature ends at once, wherever Edda keeps it.
func TestIntegrationDispelMagicEndsEverySpellOnACreature(t *testing.T) {
	t.Run("the caster", func(t *testing.T) {
		s := heldTable(t, "bard", "Bandit", []string{srd521.DispelMagicLow}, []string{"Bram"})
		s.holdsFocus()
		maximum := func() int { return s.number(`SELECT max_hp FROM player_characters WHERE id=$1`, s.actor) }
		plain := maximum()
		s.puts(srd521.AidSpell, 2, s.actor)
		s.puts(srd521.GlibnessSpell, 8, s.actor)
		s.puts(srd521.AlterSelfSpell+":"+srd521.AlterSelfAquatic, 2, s.actor)
		if maximum() != plain+5 || s.concentrationOf() == nil || !s.stat(srd521.GlibnessStateKey) {
			t.Fatalf("setup: %d, %+v", maximum(), s.concentrationOf())
		}
		s.mustTell("speaks under Glibness (1 hour): magic that tells whether they speak the truth")
		// Glibness takes a check at DC 18, and fails it. Peerless Skill could
		// still change that, so nothing ends until the Bard has decided.
		if held := s.dispels(3, s.name(), 1); held != "" || maximum() == plain {
			t.Fatalf("the failed check didn't wait: %q", held)
		}
		w := s.featureTable.waits("Your Charisma check failed", "Add your Bardic Inspiration die with Peerless Skill", "Accept the failure")
		got := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.answers(w, []int{2})))
		has(t, got, "Glibness: Charisma check total", "Aid: ends on "+s.name(), "Alter Self: ends on "+s.name())
		if maximum() != plain || s.concentrationOf() != nil || !s.stat(srd521.GlibnessStateKey) || strings.Contains(got, "Glibness: ends") {
			t.Fatalf("%s, maximum %d, %+v", got, maximum(), s.concentrationOf())
		}
		has(t, s.dispels(8, s.name(), 1), "Glibness: ends on "+s.name())
		if s.stat(srd521.GlibnessStateKey) {
			t.Fatal("Glibness goes on")
		}
		if strings.Contains(s.tells(), "Glibness") {
			t.Fatalf("the storyteller still reads %q", s.tells())
		}
		has(t, s.dispels(3, s.name(), 1), "no eligible linked spell ended")
	})
	t.Run("a wizard", func(t *testing.T) {
		s := heldTable(t, "wizard", "Bandit", []string{srd521.DispelMagicLow}, []string{"Bram"})
		s.holdsFocus()
		s.puts("mage-armor", 1, s.actor)
		s.puts("longstrider", 1, s.actor)
		if s.number(`SELECT jsonb_array_length(stats->$2::text) FROM player_characters WHERE id=$1`, s.actor, srd521.RangerEffectsKey) != 2 {
			t.Fatal("setup")
		}
		has(t, s.dispels(3, s.name(), 1), "Mage Armor: ends on "+s.name(), "Longstrider: ends on "+s.name())
		if s.stat(srd521.RangerEffectsKey) {
			t.Fatal("a spell goes on")
		}
	})
	t.Run("Geas", func(t *testing.T) {
		s := heldTable(t, "wizard", "Bandit", []string{srd521.DispelMagicLow, srd521.GeasSpell}, []string{"Bram"})
		s.holdsFocus()
		s.cast(srd521.GeasSpell, 5, game.SceneAnswers{"target": {"Bram"}, "command": {"Guard the bridge."}, "understands": {"yes"}, "suicidal": {"no"}}, true)
		geas := func() int {
			return s.number(`SELECT count(*)::int FROM npcs WHERE id=$1 AND properties ? 'srd521_geas'`, s.names["Bram"])
		}
		if geas() != 1 {
			t.Fatal("setup")
		}
		s.refill()
		if got := s.dispels(3, "Bram", 1); strings.Contains(got, "ends on") || geas() != 1 {
			t.Fatalf("a failed check: %s", got)
		}
		has(t, s.dispels(5, "Bram", 1), "Geas: ends on Bram")
		if geas() != 0 {
			t.Fatal("the Geas goes on")
		}
	})
}

// A carried object with a spell on it is a target of its own, and so is a spell that works
// at the caster's place.
func TestIntegrationDispelMagicEndsSpellsOnObjectsAndPlaces(t *testing.T) {
	s := heldTable(t, "wizard", "Bandit", []string{srd521.DispelMagicLow}, []string{"Bram"})
	s.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, s.actor)
	s.component(srd521.RubyDustID, srd521.RubyDustMinGP)
	lantern := s.item("Brass lantern", `{"srd521_id":"lantern-hooded"}`, false)
	sword := s.item("Longsword", `{"srd521_id":"longsword","srd521_magical":false}`, false)
	s.exec(`UPDATE items SET item_type='weapon',rarity='common' WHERE id=$1`, sword)
	holds := func(item uuid.UUID, key string) bool {
		return s.number(`SELECT count(*)::int FROM items WHERE id=$1 AND properties ? $2::text`, item, key) == 1
	}
	s.puts(srd521.ContinualFlameSpell, 2, lantern)
	s.puts(srd521.MagicWeaponSpell, 3, sword)
	if !holds(lantern, srd521.ContinualFlameKey) || !holds(sword, "srd521_magic_weapon") {
		t.Fatal("setup")
	}
	has(t, s.dispels(3, "Brass lantern (Continual Flame)", 1), "Continual Flame: ends on Brass lantern")
	has(t, s.dispels(3, "Longsword (Magic Weapon)", 1), "Magic Weapon: ends on Longsword")
	if holds(lantern, srd521.ContinualFlameKey) || holds(sword, "srd521_magic_weapon") {
		t.Fatal("a spell stays on an object")
	}
	for _, name := range []string{"Brass lantern", "Longsword"} {
		if _, target := s.effect(3, name); target != nil {
			t.Fatalf("nothing is on it: %+v", target)
		}
	}

	// The area that the caster concentrates on is where it is.
	s.hold(srd521.FogCloudSpell)
	s.lays(srd521.FogCloudSpell, 1, game.SceneAnswers{"inside": {}})
	if s.concentrationOf() == nil {
		t.Fatal("setup")
	}
	s.mustTell("keeps Fog Cloud going where they cast it (1 hour). Thick fog fills a 20-foot-radius Sphere")
	has(t, s.dispels(3, "Fog Cloud (", 1), "Fog Cloud: the spell ends")
	if s.concentrationOf() != nil || strings.Contains(s.tells(), "Fog Cloud") {
		t.Fatalf("%+v, %q", s.concentrationOf(), s.tells())
	}
}

// Daylight and a Guardian of Faith stay where they were cast, without Concentration.
func TestIntegrationDispelMagicEndsWhatStandsHere(t *testing.T) {
	s := heldTable(t, "cleric", "Bandit", []string{srd521.DispelMagicLow}, []string{"Bram"})
	s.holdsFocus()
	s.cast(srd521.DaylightSpell, 3, game.SceneAnswers{"distance_feet": {"30"}, "bright": {"me"}}, false)
	s.cast(srd521.GuardianOfFaithSpell, 4, game.SceneAnswers{"distance_feet": {"15"}, "near": {"Bram"}}, false)
	s.mustTell("keeps Daylight going where they cast it (1 hour). Sunlight fills a 60-foot-radius Sphere")
	has(t, s.dispels(3, "Daylight (", 1), "Daylight: the spell ends")
	has(t, s.dispels(4, "Guardian of Faith (", 1), "Guardian of Faith: the spell ends")
	if s.stat("srd521,casting,spell_cohort,daylight") || s.stat(srd521.GuardianKey) {
		t.Fatal("a spell goes on")
	}
}

// In a fight Dispel Magic ends areas, what turns repeat, and spells on the caster.
func TestIntegrationDispelMagicInAFight(t *testing.T) {
	table := func(t *testing.T, spells ...string) sceneTable {
		s := travelTable(t, "wizard", append(spells, srd521.DispelMagicLow)...)
		s.meets("Rex")
		s.against(60, map[string]string{"Bram": "brown-bear", "Rex": "brown-bear"})
		return s
	}
	t.Run("a web", func(t *testing.T) {
		s := table(t, srd521.WebSpell)
		has(t, s.lands(srd521.WebSpell, 2, game.SceneAnswers{"inside": {"Bram"}, "anchor": {srd521.WebAnchored}}), "")
		s.ends(1, 1)
		if !s.actor2(s.names["Bram"]).Has(srd521.ConditionRestrained) {
			t.Fatalf("setup: %+v", s.actor2(s.names["Bram"]).Instances)
		}
		s.refill()
		// The webs aren't on Bram.
		p, _ := s.effect(3, "Bram")
		if i := slices.IndexFunc(p.Targets, func(x game.ActionTarget) bool { return strings.HasPrefix(x.Label, "Web (") }); i < 0 {
			t.Fatalf("no web among %+v", p.Targets)
		}
		has(t, s.dispels(3, "Web (", 1), "Web: the spell ends")
		if e := s.encounter(); e.Zone != nil || s.concentrationOf() != nil || s.actor2(s.names["Bram"]).Has(srd521.ConditionRestrained) {
			t.Fatalf("zone %+v, %+v", e.Zone, s.actor2(s.names["Bram"]).Instances)
		}
	})
	t.Run("Grease", func(t *testing.T) {
		s := table(t, srd521.GreaseSpell)
		s.lands(srd521.GreaseSpell, 1, game.SceneAnswers{"inside": {"Bram"}}, 1)
		if len(s.encounter().Ground) != 1 {
			t.Fatal("setup")
		}
		s.endTurnAnyway()
		has(t, s.dispels(3, "Grease", 1), "Grease: the spell ends")
		if len(s.encounter().Ground) != 0 {
			t.Fatalf("%+v", s.encounter().Ground)
		}
	})
	t.Run("a wall", func(t *testing.T) {
		s := table(t, srd521.WallOfIceSpell)
		s.wall(srd521.WallOfIceSpell+":"+srd521.WallFlat, 6, game.SceneAnswers{"who": {s.names["Bram"].String()}})
		if s.behind("Bram") == "" {
			t.Fatal("setup")
		}
		s.endTurnAnyway()
		has(t, s.dispels(6, "Wall of Ice", 1), "Wall of Ice: the spell ends")
		if s.behind("Bram") != "" || len(s.walls()) != 0 || s.concentrationOf() != nil {
			t.Fatalf("behind %q, %+v", s.behind("Bram"), s.walls())
		}
	})
	t.Run("a summoned ally", func(t *testing.T) {
		s := table(t, srd521.SummonDragonSpell)
		s.emptyHands()
		s.component(srd521.SummonDragonComponentID, srd521.SummonDragonComponentGP)
		s.calls("cold-fire", 5, 5)
		s.endTurnAnyway()
		has(t, s.dispels(5, "Summon Dragon (", 1), "Summon Dragon: the spell ends")
		if s.concentrationOf() != nil || s.encounter().IsAlly(s.names["spirit"]) {
			t.Fatalf("the spirit is still here, %+v", s.concentrationOf())
		}
	})
	t.Run("a curse without Concentration", func(t *testing.T) {
		s := table(t, srd521.BestowCurseSpell)
		s.moves("Bram", 5, "none")
		s.emptyHands()
		s.at(srd521.BestowCurseSpell+":"+srd521.BestowCurseAttack, 5, "Bram", 1)
		if s.encounter().Cursed(s.names["Bram"]) == "" || s.concentrationOf() != nil {
			t.Fatalf("setup: %+v", s.encounter().TurnEffects)
		}
		s.endTurnAnyway()
		has(t, s.dispels(5, "Bram", 1), "Bestow Curse: ends on Bram")
		if s.encounter().Cursed(s.names["Bram"]) != "" {
			t.Fatalf("%+v", s.encounter().TurnEffects)
		}
	})
	t.Run("Irresistible Dance", func(t *testing.T) {
		s := table(t, srd521.IrresistibleDanceSpell)
		s.moves("Bram", 20, "none")
		s.at(srd521.IrresistibleDanceSpell, 6, "Bram", 1)
		if !s.encounter().Dancing(s.names["Bram"]) || s.concentrationOf() == nil {
			t.Fatalf("setup: %+v", s.encounter().TurnEffects)
		}
		s.refill()
		s.endTurnAnyway()
		has(t, s.dispels(6, "Bram", 1), "Irresistible Dance: ends on Bram")
		if s.encounter().Dancing(s.names["Bram"]) || s.concentrationOf() != nil || s.actor2(s.names["Bram"]).Has(srd521.ConditionCharmed) {
			t.Fatalf("%+v, %+v", s.encounter().TurnEffects, s.actor2(s.names["Bram"]).Instances)
		}
	})
	t.Run("Haste", func(t *testing.T) {
		s := table(t, srd521.HasteSpell)
		s.puts(srd521.HasteSpell, 3, s.actor)
		s.endTurnAnyway()
		has(t, s.dispels(3, s.name(), 1), "Haste: ends on "+s.name())
		if s.concentrationOf() != nil || slices.ContainsFunc(s.encounter().TurnEffects, func(e combat.TurnEffect) bool { return e.Kind == combat.TurnEffectHaste }) {
			t.Fatalf("%+v", s.encounter().TurnEffects)
		}
	})
}
