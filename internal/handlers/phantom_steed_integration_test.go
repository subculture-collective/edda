//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// saddles casts Phantom Steed, names the steed "steed" for the test and returns what was said.
func (s sceneTable) saddles() string {
	s.t.Helper()
	r := s.trip(srd521.PhantomSteedSpell, 3, nil)
	last := r.Results[len(r.Results)-1]
	id, err := uuid.Parse(last.TargetID)
	s.must(err)
	s.names["steed"] = id
	return outcomes(r)
}

// mounts confirms a mount choice.
func (s sceneTable) mounts(entry string) string {
	s.t.Helper()
	p := s.previewIntent(mountIntent(entry))
	if !p.Available {
		s.t.Fatalf("%s: %s", entry, p.Reason)
	}
	return s.confirm(s.request(p, uuid.Nil), 2).Narrative
}

// steed is the bond of a steed, or nil when it is gone.
func (s sceneTable) steed(name string) *srd521.Summon {
	s.t.Helper()
	raw := s.text(`SELECT COALESCE((CASE WHEN alive THEN properties->'srd521_summon' END)::text,'') FROM npcs WHERE id=$1`, s.names[name])
	bond, err := srd521.DecodeSummon([]byte(raw))
	s.must(err)
	return bond
}

// The steed carries its caster through a fight at its own Speed. Damage ends the spell: the
// steed fades for a minute, and then its rider is on foot (#1931).
func TestIntegrationPhantomSteedInAFight(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.PhantomSteedSpell)
	s.exec(`UPDATE player_characters SET stats=stats||'{"srd521_size":"medium"}' WHERE id=$1`, s.actor)
	has(t, s.saddles(), "Speed of 100 feet", s.name()+"'s phantom steed: appears beside you with AC 11, 13 Hit Points and a Speed of 100 feet")
	bond := s.steed("steed")
	if bond == nil || bond.Fading || bond.ControlledUntil != s.storyMagic()[0].Until+60 {
		t.Fatalf("bond: %+v", bond)
	}

	s.meets("Bones")
	s.admit("skeleton", s.names["Bones"], 60, "none")
	start := s.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	has(t, strings.Join(start.Options, " "), "phantom steed goes with you", "Speed of 100 feet")
	s.fight(s.names["Bones"])
	s.healthy("Bones")
	at := s.feet("Bones")
	has(t, s.mounts("ride"), "steed")
	enc := s.encounter()
	own := enc.Budget.Movement
	if mount := enc.Ridden(); mount == nil || mount.ID != s.names["steed"] || enc.Mount.Budget.Movement != 100 {
		t.Fatalf("rides %+v with %+v", mount, enc.Mount)
	}
	back := s.previewIntent(game.ActionIntent{Kind: combat.EncounterRetreat})
	has(t, strings.Join(back.Options, " "), "You ride "+s.name()+"'s phantom steed", "100 feet left")
	if s.costs(back) != "horse-movement-feet" {
		t.Fatalf("costs %s", s.costs(back))
	}
	has(t, s.steps(combat.EncounterRetreat, 8), "60 feet of movement left")
	if enc = s.encounter(); s.feet("Bones") != at+40 || enc.Budget.Movement != own || enc.Mount.Budget.Movement != 60 {
		t.Fatalf("%d feet away, with %+v and %+v", s.feet("Bones"), enc.Budget, enc.Mount.Budget)
	}

	// A scratch ends the spell. The rider stays on while the steed fades.
	s.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		s.exec(`UPDATE npcs SET hp=hp-1 WHERE id=$1`, s.names["steed"])
		e.SetHP(s.names["steed"], 12)
		return nil
	})
	has(t, s.steps(combat.EncounterRetreat, 1), "the steed starts to fade, and is gone in a minute")
	if s.shownMagic(srd521.PhantomSteedSpell) != "" {
		t.Fatal("the spell goes on")
	}
	bond, enc = s.steed("steed"), s.encounter()
	if bond == nil || !bond.Fading || bond.ControlledUntil > s.clock()+60 || enc.Ridden() == nil || !enc.Ridden().Foe.Summon.Fading {
		t.Fatalf("fading: %+v, ridden %+v", bond, enc.Ridden())
	}
	has(t, s.steps(combat.EncounterRetreat, 1), "50 feet of movement left")
	var told string
	for range 11 {
		s.healthy("Bones")
		s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
		if told = s.does(combat.EncounterEndTurn); strings.Contains(told, "is gone, and its gear with it") {
			break
		}
	}
	has(t, told, "phantom steed is gone, and its gear with it")
	if enc = s.encounter(); enc.RidingHorse(s.actor) || s.steed("steed") != nil {
		t.Fatalf("still there: %+v", enc.Mount)
	}
	s.refused(mountIntent("ride"), "No eligible Riding Horse")
	s.steps(combat.EncounterRetreat, 1)
}

// Outside a fight the steed is there for as long as the spell, and a minute longer.
func TestIntegrationPhantomSteedFades(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.PhantomSteedSpell)
	s.hold(srd521.DispelMagicLow)

	// Time ends it.
	s.saddles()
	s.passes(3600 - 60)
	if bond := s.steed("steed"); bond == nil || bond.Fading {
		t.Fatalf("a minute before the end: %+v", bond)
	}
	s.passes(60)
	if bond := s.steed("steed"); bond == nil || !bond.Fading || bond.ControlledUntil != s.clock()+60 {
		t.Fatalf("the hour is over: %+v at %d", bond, s.clock())
	}
	s.mustTell("a steed that fades")
	s.passes(60)
	if s.steed("steed") != nil {
		t.Fatal("still there")
	}
	if s.number(`SELECT alive::int FROM npcs WHERE id=$1`, s.names["steed"]) != 0 {
		t.Fatal("it lives on")
	}

	// So does its caster's word.
	s.saddles()
	s.follow(srd521.PhantomSteedSpell + ":" + srd521.StoryEnd)
	if bond := s.steed("steed"); bond == nil || !bond.Fading {
		t.Fatalf("dismissed: %+v", bond)
	}
	s.passes(60)
	if s.steed("steed") != nil {
		t.Fatal("dismissed, and still there")
	}

	// And Dispel Magic.
	s.saddles()
	has(t, s.dispels(3, "Phantom Steed", 1), "the spell ends")
	if bond := s.steed("steed"); bond == nil || !bond.Fading {
		t.Fatalf("dispelled: %+v", bond)
	}
	s.passes(120)

	// The storyteller can end it, but not in a fight.
	s.saddles()
	s.storyEnds("Phantom Steed", "", "The mist takes it.")
	if bond := s.steed("steed"); bond == nil || !bond.Fading {
		t.Fatalf("ended by the story: %+v", bond)
	}
	s.passes(120)

	// A spell cast before steeds were creatures goes on without one.
	s.saddles()
	s.exec(`DELETE FROM npcs WHERE id=$1`, s.names["steed"])
	s.passes(600)
	if left := s.shownMagic(srd521.PhantomSteedSpell); !strings.Contains(left, "50 minutes left") {
		t.Fatalf("on the sheet: %q", left)
	}
}

// A blow that hits the steed outside a fight ends the spell too.
func TestIntegrationPhantomSteedIsHurt(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.PhantomSteedSpell)
	s.saddles()
	first := s.names["steed"]
	s.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, first)
	s.passes(60)
	if s.shownMagic(srd521.PhantomSteedSpell) != "" || s.number(`SELECT alive::int FROM npcs WHERE id=$1`, first) != 1 {
		t.Fatal("the spell goes on, or the steed is gone at once")
	}
	// Another casting makes another steed. The first is gone after its minute.
	s.saddles()
	s.passes(60)
	if s.number(`SELECT alive::int FROM npcs WHERE id=$1`, first) != 0 || s.steed("steed") == nil || s.steed("steed").Fading {
		t.Fatalf("two steeds: %+v", s.steed("steed"))
	}
}
