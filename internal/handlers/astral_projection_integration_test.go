//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	astral     = srd521.AstralProjectionSpell
	astralHome = astral + ":" + srd521.StoryHome
	silverVoid = "The Silver Void"
)

// jewels gives the caster this many jacinths and silver bars.
func (s sceneTable) jewels(n int) {
	s.t.Helper()
	for id, gp := range map[string]int{srd521.JacinthID: srd521.JacinthMinGP, srd521.SilverBarID: srd521.SilverBarMinGP} {
		s.exec(`UPDATE items SET quantity=$2 WHERE id=$1`, s.component(id, gp), n)
	}
}

// toTheVoid are the answers that take these creatures along to the Astral Plane.
func toTheVoid(who ...string) game.SceneAnswers {
	near := slices.DeleteFunc(slices.Clone(who), func(name string) bool { return name == "Ash" })
	return game.SceneAnswers{"who": who, "near": near, "possible": {"yes"}, "place": {silverVoid}, "sees": {"A silver sky without a ground."}}
}

// astralTable is a caster of the class and Ash and Bram, whose astral forms are in the Silver
// Void. home is where their bodies lie.
func astralTable(t *testing.T, class string, spells ...string) (s sceneTable, home string) {
	t.Helper()
	s = travelTable(t, class, append(spells, astral)...)
	s.jewels(3)
	s.exec(`UPDATE npcs SET hp=27 WHERE id=$1`, s.names["Bram"])
	s.exec(`UPDATE player_characters SET hp=max_hp-3 WHERE id=ANY($1)`, []uuid.UUID{s.actor, s.names["Ash"]})
	home = strings.TrimPrefix(s.whereabouts(), "me at ")
	s.trip(astral, 9, toTheVoid("Ash", "Bram"))
	s.mustBe("me at "+silverVoid+", Ash at "+silverVoid+", Bram at "+silverVoid, "Ash", "Bram")
	return s, home
}

// astrals are the names of the creatures whose astral forms are out.
func (s sceneTable) astrals() string {
	s.t.Helper()
	return s.word(`SELECT COALESCE(string_agg(name,', ' ORDER BY name),'') FROM (SELECT CASE WHEN id=$2 THEN 'me' ELSE name END AS name FROM player_characters WHERE campaign_id=$1 AND stats ? 'srd521_astral_form' UNION ALL SELECT name FROM npcs WHERE campaign_id=$1 AND properties ? 'srd521_astral_form') c`, s.campaign, s.actor)
}

// woken checks that nobody is an astral form any more, and that the caster is as they were.
func (s sceneTable) woken() {
	s.t.Helper()
	if left := s.astrals(); left != "" || s.myHP() != s.maxHP()-3 || slices.ContainsFunc(s.storyMagic(), func(m game.StoryMagic) bool { return m.Spell == astral }) {
		s.t.Fatalf("astral forms: %q, %d of %d Hit Points, %+v", left, s.myHP(), s.maxHP(), s.storyMagic())
	}
}

// settles lets the story settle what happened in it: any confirmed action does.
func (s sceneTable) settles() string {
	s.t.Helper()
	return s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "wisdom"}), uuid.Nil), 10).Narrative
}

// The spell uses up a jacinth and a silver bar for everybody who goes, and the bodies stay
// behind (#1578).
func TestIntegrationAstralProjectionLeavesTheBodies(t *testing.T) {
	s := travelTable(t, "wizard", astral, magicJar, srd521.FireballSpell)
	cast := castIntent(astral, 9)
	home := strings.TrimPrefix(s.whereabouts(), "me at ")
	const needs = "Astral Projection uses up a jacinth worth 1000+ GP and a silver bar worth 100+ GP for you and for each creature that goes along. For "
	s.refused(cast, needs+"1 target you need as many of each. You own 0 jacinths and 0 silver bars recorded at that worth.")
	s.component(srd521.JacinthID, srd521.JacinthMinGP-1)
	s.component(srd521.SilverBarID, srd521.SilverBarMinGP)
	s.refused(cast, "You own 0 jacinths and 1 silver bar recorded at that worth.")
	s.jewels(1)
	s.refused(cast, "Say who goes along with you, and ask the storyteller whether Astral Projection works here.")

	form := s.shown(cast).SceneForm
	has(t, form.Title+" "+form.Help, "Who goes to the Astral Plane", "Your character is at "+home+", on the Material Plane.", "Hound is there by a spell, and Edda can't give it an astral form.")
	if who := field(t, form, "who"); len(who.Options) != 2 || field(t, form, "place").When == nil || slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "to" || f.ID == "plane" }) {
		t.Fatalf("%+v", form.Fields)
	}
	s.must(s.answer(form, game.SceneAnswers{"who": {}, "near": {}, "possible": {"no"}, "why": {"The stars are wrong"}}))
	s.refused(cast, "The stars are wrong")
	s.must(s.answer(s.shown(cast).SceneForm, toTheVoid("Ash", "Bram")))
	s.refused(cast, needs+"3 targets you need as many of each. You own 1 jacinth and 2 silver bars recorded at that worth.")
	s.jewels(4)
	s.exec(`UPDATE player_characters SET hp=max_hp-3 WHERE id=$1`, s.actor)
	s.exec(`UPDATE npcs SET hp=27 WHERE id=$1`, s.names["Bram"])

	p := s.previewIntent(cast)
	if !p.Available || !containsCost(p.Costs, srd521.JacinthID, 3) || !containsCost(p.Costs, srd521.SilverBarID, 3) {
		t.Fatalf("%+v", p)
	}
	has(t, strings.Join(p.Options, " "), "It uses up 3 jacinths and 3 silver bars.")
	before, jacinths, bars := s.clock(), s.left(srd521.JacinthID), s.left(srd521.SilverBarID)
	things, worn, sheet := s.carries(false), s.carries(true), s.sheet()
	r := s.trip(astral, 9, nil)
	if got, want := outcomes(r), "Astral Projection: your body stays behind in "+home+", in suspended animation. Your astral form is on the Astral Plane now, in or near The Silver Void with Ash, Bram"; got != want {
		t.Fatalf("%s\nwant %s", got, want)
	}
	s.mustBe("me at "+silverVoid+", Ash at "+silverVoid+", Bram at "+silverVoid+", Hound at "+home, "Ash", "Bram", "Hound")
	if s.left(srd521.JacinthID) != jacinths-3 || s.left(srd521.SilverBarID) != bars-3 || s.slotsSpent(9) != 1 || s.clock() != before+3600 || s.astrals() != "Ash, Bram, me" {
		t.Fatalf("%d jacinths, %d bars, %d slots, %d seconds, %s", s.left(srd521.JacinthID), s.left(srd521.SilverBarID), s.slotsSpent(9), s.clock()-before, s.astrals())
	}
	// The form has the statistics and the possessions of the body.
	in := s.sheet()
	if in.HP.Value != sheet.HP.Value || in.MaxHP.Value != sheet.MaxHP.Value || in.Abilities["strength"].Score != sheet.Abilities["strength"].Score || in.Defenses["armor-class"].Value != sheet.Defenses["armor-class"].Value || !slices.Equal(s.carries(true), worn) {
		t.Fatalf("%+v", in)
	}
	i := slices.IndexFunc(in.Capabilities, func(c srd521.Capability) bool { return c.ID == srd521.AstralFormKey })
	if i < 0 {
		t.Fatalf("%+v", in.Capabilities)
	}
	has(t, in.Capabilities[i].Label, "Astral form: your body lies Unconscious in "+home)
	s.mustTell("is an astral form on the Astral Plane (Astral Projection). Their own body lies in " + home)
	s.mustTell("In astral forms by the same spell: Ash and Bram (npc_id " + s.names["Bram"].String() + ")")
	s.mustTell("Call end_magic for Astral Projection with which")
	if !s.lists(astralHome) || strings.Contains(s.word(`SELECT stats::text FROM player_characters WHERE id=$1`, s.actor), `"srd521_story_travel"`) {
		t.Fatalf("%+v", in.Spellcasting.Spells)
	}

	// From here nobody's soul or body goes anywhere else.
	s.jewels(4)
	s.component(srd521.SoulGemID, srd521.SoulGemMinGP)
	s.refill()
	s.refused(cast, "You are on the Astral Plane already. Cast here, the spell would end at once.")
	s.refused(castIntent(magicJar, 6), "This is your astral form.")
	s.refused(game.ActionIntent{Kind: srd521.AdvanceLevel}, "This is your astral form. That waits until you are back in your own body.")
	s.previewIntent(castIntent(srd521.FireballSpell, 3))
	if kinds := s.word(`SELECT count(*)::text FROM items WHERE player_character_id=$1`, s.actor); kinds == "" || len(things) == 0 {
		t.Fatal(kinds)
	}
}

// A Magic action ends the spell for everybody. What happened to the forms didn't happen to
// the bodies (#1580).
func TestIntegrationAstralProjectionIsDismissed(t *testing.T) {
	s, home := astralTable(t, "wizard")
	things, worn := s.carries(false), s.carries(true)
	s.exec(`UPDATE player_characters SET hp=4,stats=jsonb_set(stats,'{srd521_exhaustion}','{"levels":[{"id":"a","source":"srd-5.2.1:test/source"}]}') WHERE id=$1`, s.actor)
	s.exec(`UPDATE player_characters SET hp=2 WHERE id=$1`, s.names["Ash"])
	s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Bram"])
	s.exec(`UPDATE items SET quantity=0,equipped=false WHERE player_character_id=$1`, s.actor)
	s.item("Star Shard", `{}`, false)
	p := s.previewIntent(castIntent(astralHome, 0))
	if !p.Available || !containsCost(p.Costs, "magic-action", 1) {
		t.Fatalf("%+v", p)
	}
	told := s.confirm(s.request(p, p.Targets[0].ID), 10).Narrative
	has(t, told, "On the Astral Plane stays what "+s.name()+" picked up there: Star Shard.", "Back in their own body in "+home+": ", "Ash", "Bram")
	s.mustBe("me at "+home+", Ash at "+home+", Bram at "+home, "Ash", "Bram")
	s.woken()
	if s.hp(s.names["Bram"]) != 27 || s.number(`SELECT max_hp-hp FROM player_characters WHERE id=$1`, s.names["Ash"]) != 3 || s.sheet().Exhaustion != 0 || !slices.Equal(s.carries(false), things) || !slices.Equal(s.carries(true), worn) {
		t.Fatalf("Bram has %d, carries %v and wears %v, had %v and %v", s.hp(s.names["Bram"]), s.carries(false), s.carries(true), things, worn)
	}
	if n := s.number(`SELECT count(*)::int FROM items WHERE campaign_id=$1 AND name='Star Shard' AND player_character_id IS NULL`, s.campaign); n != 1 {
		t.Fatalf("%d shards stay", n)
	}
	s.refused(castIntent(astralHome, 0), "")
}

// Whoever leaves the Astral Plane pulls the body along the cord, and has both what it had
// and what the form found (#1579).
func TestIntegrationTheBodyFollowsTheCord(t *testing.T) {
	s, home := astralTable(t, "cleric", srd521.PlaneShiftSpell)
	things := s.carries(false)
	s.item("Star Shard", `{}`, false)
	s.exec(`UPDATE player_characters SET hp=4 WHERE id=$1`, s.actor)
	s.component(srd521.ForkedRodID, 250)
	// Another place on the plane is still on it.
	void := s.place("The Drowned God", "wilds")
	s.exec(`UPDATE locations SET properties='{"srd521_plane":"Astral Plane"}' WHERE id=$1`, void)
	s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, s.actor, void)
	if told := s.settles(); strings.Contains(told, "body") || s.astrals() != "Ash, Bram, me" {
		t.Fatalf("%s: %s", s.astrals(), told)
	}
	s.exec(`UPDATE player_characters SET current_location_id=(SELECT current_location_id FROM player_characters WHERE id=$2) WHERE id=$1`, s.actor, s.names["Ash"])

	s.refill()
	cast := castIntent(srd521.PlaneShiftSpell, 7)
	s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"to": {"other"}, "what": {"The queen's court"}, "who": {"Ash"}, "possible": {"yes"}, "place": {"The Summer Court"}, "sees": {"Lanterns in the trees."}, "plane": {"Feywild"}}))
	p := s.previewIntent(cast)
	told := s.confirm(s.request(p, p.Targets[0].ID), 10).Narrative
	has(t, told, "Off the Astral Plane, the body follows the silver cord. In their own body again, in The Summer Court: ", "Ash")
	s.mustBe("me at The Summer Court, Ash at The Summer Court, Bram at "+silverVoid, "Ash", "Bram")
	if s.astrals() != "Bram" || s.myHP() != s.maxHP()-3 || len(s.carries(false)) != len(things)+2 || !slices.Contains(s.carries(false), "Star Shard") {
		t.Fatalf("%s; %d of %d; %v", s.astrals(), s.myHP(), s.maxHP(), s.carries(false))
	}
	s.mustTell("has cast Astral Projection, which still has these creatures on the Astral Plane while their own bodies lie in " + home + ": Bram")
	if !s.lists(astralHome) {
		t.Fatal("the spell still holds Bram")
	}

	// The storyteller takes Bram off the plane.
	s.exec(`UPDATE npcs SET location_id=(SELECT current_location_id FROM player_characters WHERE id=$2) WHERE id=$1`, s.names["Bram"], s.actor)
	has(t, s.settles(), "In their own body again, in The Summer Court: Bram.")
	s.woken()
}

// A story tool that takes the character off the plane settles it at once, and tells the
// storyteller (#1579).
func TestIntegrationTheStoryLeavesTheAstralPlane(t *testing.T) {
	for _, c := range []struct{ name, which, told, at string }{
		{"moves away", "", "Off the Astral Plane, the body follows the silver cord. In their own body again, in The Shore: ", "The Shore"},
		{"wakes", "name", "Back in their own body in ", ""},
		{"is cut off", "cord", "'s silver cord is cut. Body and astral form are both dead", ""},
		{"is stabbed", "body", "'s own body dropped to 0 Hit Points. Astral Projection ends for ", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newStoryFixture(t)
			f.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, f.actor)
			_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
			f.must(err)
			now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
			f.must(err)
			home := *pc.CurrentLocationID
			cast := game.StoryMagic{Cast: uuid.New(), Spell: astral, Slot: 9, Location: home, Place: "the hall", At: now, Astral: game.AstralCompany(pc, nil)}
			f.must(game.ProjectAstral(t.Context(), testPool, f.campaign, f.actor, cast, cast.Astral[0]))
			void, err := game.MakePlace(t.Context(), testPool, f.campaign, game.TripPlace{Name: silverVoid, Plane: srd521.AstralPlane}, "A silver sky.")
			f.must(err)
			shore, err := game.MakePlace(t.Context(), testPool, f.campaign, game.TripPlace{Name: "The Shore", Plane: srd521.MaterialPlane}, "Grey sand.")
			f.must(err)
			f.must(game.MakeTrip(t.Context(), testPool, f.campaign, f.actor, void.ID, nil))
			f.must(game.AddStoryMagic(t.Context(), testPool, f.campaign, f.actor, now, cast))
			f.exec(`UPDATE player_characters SET hp=2 WHERE id=$1`, f.actor)
			f.exec(`INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,description,bidirectional,travel_time) VALUES($1,$2,$3,'A color pool',true,'10 minutes')`, f.campaign, void.ID, shore.ID)

			call, tool, at := uses("move_player", map[string]any{"location_id": shore.ID.String()}), "move_player", shore.ID
			if c.which != "" {
				which := pc.Name
				if c.which != "name" {
					which += "'s " + c.which
				}
				call, tool, at = ends("Astral Projection", which), "end_magic", home
			}
			turn := f.say("I look for a way out.", tells("The silver parts.", call))
			data := resultOf(t, turn, tool)
			has(t, fmt.Sprint(data["astral_projection"]), c.told)
			if data["woke_at_location_id"] != at.String() {
				t.Fatalf("woke at %v, not %s", data["woke_at_location_id"], at)
			}
			has(t, f.model.systems[0], "is an astral form on the Astral Plane (Astral Projection)")
			_, pc, err = game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
			f.must(err)
			saves, err := srd521.DecodeDeathSaves(pc.Stats)
			f.must(err)
			conditions, err := srd521.DecodeConditions(pc.Stats)
			f.must(err)
			if *pc.CurrentLocationID != at || srd521.AstralOf(pc.Stats) != nil || len(game.StoryMagicOn(pc.Stats, pc.CurrentLocationID, now)) != 0 {
				t.Fatalf("at %s: %s", pc.CurrentLocationID, pc.Stats)
			}
			if down, dead := c.which == "body" || c.which == "cord", c.which == "cord"; saves.Dead != dead || conditions.Unconscious != (c.which == "body") || pc.HP != map[bool]int{true: 0, false: 5}[down] {
				t.Fatalf("%d Hit Points, %+v, %+v", pc.HP, saves, conditions)
			}
		})
	}
}

// An astral form at 0 Hit Points is gone, and its creature wakes in its body (#1580).
func TestIntegrationAnAstralFormDropsInAFight(t *testing.T) {
	s, home := astralTable(t, "wizard")
	s.meets("Tam")
	s.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, s.actor)
	s.against(5, map[string]string{"Tam": "bandit"})
	told := ""
	for range 6 {
		if s.encounter().Status != "active" {
			break
		}
		told = s.all(20)
	}
	has(t, told, "the astral form is gone", s.name()+"'s astral form is gone. Astral Projection ends for "+s.name()+", who is back in their own body in "+home+".")
	if e := s.encounter(); e.Status == "active" || !e.Departed {
		t.Fatalf("%s", e.Status)
	}
	s.mustBe("me at "+home+", Ash at "+silverVoid+", Bram at "+silverVoid, "Ash", "Bram")
	if s.dead("me") || s.myHP() != s.maxHP()-3 || s.actor2(s.actor).Conditions.Unconscious || s.astrals() != "Ash, Bram" {
		t.Fatalf("%d of %d Hit Points, %s", s.myHP(), s.maxHP(), s.astrals())
	}
	// The others are still there, and the caster can bring them home.
	s.refill()
	has(t, s.follow(astralHome), "is over for everybody")
	s.mustBe("me at "+home+", Ash at "+home+", Bram at "+home, "Ash", "Bram")
	s.woken()
}

// In a fight the caster's Magic action takes them out of it.
func TestIntegrationAstralProjectionIsDismissedInAFight(t *testing.T) {
	s, home := astralTable(t, "wizard")
	s.meets("Tam")
	s.against(60, map[string]string{"Tam": "bandit"})
	s.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, s.actor)
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(s.actor, 5); return nil })
	has(t, s.follow(astralHome), "is over for everybody. You are out of the fight")
	if e := s.encounter(); e.Status == "active" || !e.Departed {
		t.Fatalf("%s", e.Status)
	}
	s.mustBe("me at "+home+", Tam at "+silverVoid, "Tam")
	s.woken()
}

// What the storyteller says of a body or a cord decides about that creature alone (#1579,
// #1580).
func TestIntegrationABodyOrACordComesToHarm(t *testing.T) {
	s, home := astralTable(t, "cleric")
	end := func(which string) string {
		t.Helper()
		out, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Astral Projection", Which: which, Reason: "The story says so"})
		s.must(err)
		return fmt.Sprint(out["what"])
	}
	if _, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Astral Projection", Which: "Nobody's body"}); err == nil || !strings.Contains(err.Error(), "say in which whom you mean") {
		t.Fatalf("nobody: %v", err)
	}
	has(t, end("Bram's body"), "the life of the own body of Bram")
	has(t, s.settles(), "Bram's own body dropped to 0 Hit Points. Astral Projection ends for Bram, who is dead, in "+home+".")
	if !s.dead("Bram") || s.astrals() != "Ash, me" {
		t.Fatal(s.astrals())
	}
	has(t, end("Ash's silver cord"), "the silver cord of Ash")
	has(t, s.settles(), "Ash's silver cord is cut. Body and astral form are both dead, and the body lies in "+home+".")
	if !s.dead("Ash") || s.astrals() != "me" || s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.names["Ash"]) != 0 {
		t.Fatal(s.astrals())
	}
	s.mustBe("me at "+silverVoid+", Ash at "+home+", Bram at "+home, "Ash", "Bram")
	end("")
	has(t, s.settles(), "Back in their own body in "+home+": "+s.name()+".")
	s.mustBe("me at " + home)
	s.woken()
}

// Dispel Magic ends it, and so does a drop of a creature's form.
func TestIntegrationAstralProjectionIsDispelled(t *testing.T) {
	s, home := astralTable(t, "wizard", srd521.DispelMagicLow)
	s.exec(`UPDATE npcs SET hp=0,alive=false WHERE id=$1`, s.names["Bram"])
	has(t, s.settles(), "Bram's astral form is gone. Astral Projection ends for Bram, who is back in their own body in "+home+".")
	if s.dead("Bram") || s.hp(s.names["Bram"]) != 27 || s.whereabouts("Bram") != "me at "+silverVoid+", Bram at "+home {
		t.Fatalf("%d, %s", s.hp(s.names["Bram"]), s.whereabouts("Bram"))
	}
	has(t, s.dispels(9, srd521.AstralProjectionLabel, 20), "ends")
	s.mustBe("me at "+home+", Ash at "+home, "Ash")
	s.woken()
}
