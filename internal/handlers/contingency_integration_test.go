//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const setsOff = srd521.ContingencySpell + ":" + srd521.StorySpring

// contingencyTable is a caster who has a statuette and the other components, and has
// prepared Contingency and these spells.
func contingencyTable(t *testing.T, class string, spells ...string) sceneTable {
	t.Helper()
	s := travelTable(t, class, append([]string{srd521.ContingencySpell}, spells...)...)
	s.component(srd521.SelfStatuetteID, srd521.ContingencyStatuette)
	for _, id := range []string{srd521.RestorationDustID, srd521.HolyWaterID} {
		s.exec(`UPDATE items SET quantity=20 WHERE id=$1`, s.component(id, 500))
	}
	return s
}

// keeps casts Contingency with this spell in it.
func (s sceneTable) keeps(key string) string {
	s.t.Helper()
	return outcomes(s.trip(srd521.ContingencySpell, 6, game.SceneAnswers{"what": {"I fall into deep water"}, "possible": {"yes"}, "spell": {key}}))
}

// holdable are the spells that the form offers.
func (s sceneTable) holdable() (out []string) {
	s.t.Helper()
	form := s.shown(castIntent(srd521.ContingencySpell, 6)).SceneForm
	i := slices.IndexFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "spell" })
	for _, o := range form.Fields[i].Options {
		out = append(out, o.ID)
	}
	return out
}

func (s sceneTable) slotsSpent(level int) int {
	s.t.Helper()
	sheet := s.sheet()
	i := slices.IndexFunc(sheet.Resources, func(r srd521.Resource) bool {
		return r.ID == "spell-slot-"+string(rune('0'+level))
	})
	return sheet.Resources[i].Maximum - sheet.Resources[i].Current
}

// lets ends what the caster concentrates on.
func (s sceneTable) lets() {
	s.t.Helper()
	s.exec(`UPDATE player_characters SET stats=stats#-'{srd521,casting,concentration}' WHERE id=$1`, s.actor)
}

type lowDice struct{}

func (lowDice) Intn(int) int { return 0 }

// Every spell that Contingency offers takes effect when it goes off, and nothing is
// paid for then.
func TestIntegrationContingencyHoldsEachSpell(t *testing.T) {
	seen := map[string]bool{}
	for _, class := range []string{"wizard", "bard"} {
		spells := []string{}
		for _, listed := range srd521.ClassSpellList(class) {
			if srd521.ContingencyHolds(listed.ID) && !seen[listed.ID] {
				spells = append(spells, listed.ID)
			}
		}
		if class == "bard" {
			// Magical Secrets.
			for _, id := range []string{srd521.ProtectionFromEvilAndGoodSpell, srd521.BeaconOfHopeSpell, srd521.DeathWardSpell, srd521.PassWithoutTrace, srd521.WaterWalkSpell, srd521.ProtectionFromPoisonSpell} {
				if !seen[id] {
					spells = append(spells, id)
				}
			}
		}
		for len(spells) > 0 {
			// A character has room for only so many prepared spells.
			some := spells[:min(len(spells), 14)]
			spells = spells[len(some):]
			s := contingencyTable(t, class, some...)
			offered := s.holdable()
			for _, id := range some {
				seen[id] = true
				if !slices.ContainsFunc(offered, func(key string) bool { return strings.HasPrefix(key, id+":") }) {
					t.Errorf("a %s isn't offered %s", class, id)
				}
			}
			for _, key := range offered {
				held, ok := srd521.HeldSpellNamed(key)
				if !ok || !slices.Contains(some, held.ID) {
					continue
				}
				s.lets()
				s.exec(`UPDATE player_characters SET hp=30 WHERE id=$1`, s.actor)
				has(t, s.keeps(key), "It holds "+held.Name())
				want := 1
				if held.Slot == 6 {
					want = 2
				}
				if s.slotsSpent(held.Slot) != want || s.slotsSpent(6) != 1 {
					t.Errorf("%s: %d level %d slots spent", key, s.slotsSpent(held.Slot), held.Slot)
				}
				dust := s.number(`SELECT sum(quantity) FROM items WHERE player_character_id=$1`, s.actor)
				tx, err := testPool.Begin(t.Context())
				s.must(err)
				out, err := engine.SpringWard(t.Context(), tx, s.campaign, s.actor, tools.WardSpring{Spell: "Contingency", Character: true, Reason: "they fall in"}, lowDice{})
				if err != nil {
					_ = tx.Rollback(t.Context())
					if !held.OnlyInFights() || !strings.Contains(err.Error(), held.Name()+" can't take effect now: ") || !strings.Contains(err.Error(), "needs an active encounter") {
						t.Errorf("%s: %v", key, err)
					}
					continue
				}
				s.must(tx.Commit(t.Context()))
				has(t, strings.Join(out["results"].([]string), " "), "Contingency goes off: "+held.Name()+", cast with a level ")
				if s.slotsSpent(held.Slot) != want || s.number(`SELECT sum(quantity) FROM items WHERE player_character_id=$1`, s.actor) != dust {
					t.Errorf("%s costs something when it goes off", key)
				}
				for _, m := range s.storyMagic() {
					if m.Spell == srd521.ContingencySpell {
						t.Errorf("%s: Contingency stays", key)
					}
				}
			}
		}
	}
}

// A Contingency waits for up to 10 days. What the player named sets it off in the
// story, and its spell takes effect on the caster with the slot they paid.
func TestIntegrationContingencyInTheStory(t *testing.T) {
	s := travelTable(t, "wizard", srd521.ContingencySpell, srd521.FlySpell, srd521.InvisibilitySpell, srd521.StoneskinSpell, srd521.MageArmorSpell, srd521.DispelMagicLow)
	s.refused(castIntent(srd521.ContingencySpell, 6), "a statuette of yourself you own recorded at 1500 GP or more")
	statuette := s.component(srd521.SelfStatuetteID, srd521.ContingencyStatuette)
	form := s.shown(castIntent(srd521.ContingencySpell, 6)).SceneForm
	answers := game.SceneAnswers{"what": {"Somebody dislikes me"}, "possible": {"no"}, "why": {"You would never know when"}, "spell": {"fly::3"}}
	s.must(s.answer(form, answers))
	s.refused(castIntent(srd521.ContingencySpell, 6), "You would never know when")
	has(t, s.keeps("fly::3"), "“I fall into deep water”", "It holds Fly, cast with a level 3 slot.", "It lasts 10 days.")
	if s.slotsSpent(3) != 1 || s.slotsSpent(6) != 1 || s.concentrationOf() != nil {
		t.Fatalf("%d level 3 and %d level 6 slots, concentration %+v", s.slotsSpent(3), s.slotsSpent(6), s.concentrationOf())
	}
	s.mustTell("The moment that happens, and whether or not the player wants it, call spring_ward with character true and no creatures.")
	s.refused(castIntent(setsOff, 0), "Outside a fight the storyteller says when something sets off your Contingency.")

	// It goes where the caster goes.
	home := s.location()
	s.exec(`WITH l AS (INSERT INTO locations(campaign_id,name) VALUES($2,'The pier') RETURNING id) UPDATE player_characters SET current_location_id=l.id FROM l WHERE player_characters.id=$1`, s.actor, s.campaign)
	s.mustTell("It holds Fly")
	s.wontSpring(tools.WardSpring{Spell: "Contingency", Character: true, Creatures: s.warded("Bram")}, "Contingency works only on the character")
	out, err := s.springs(tools.WardSpring{Spell: "Contingency", Character: true})
	s.must(err)
	has(t, out, "Contingency goes off: Fly, cast with a level 3 slot, takes effect on its caster, and Contingency ends.")
	if c := s.concentrationOf(); c == nil || c.Spell != srd521.FlySpell || len(s.storyMagic()) != 0 || s.slotsSpent(3) != 1 {
		t.Fatalf("concentration %+v, live %+v, %d slots", c, s.storyMagic(), s.slotsSpent(3))
	}
	s.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, s.actor, home)
	s.wontSpring(tools.WardSpring{Spell: "Contingency", Character: true}, "no ward or Contingency that something can set off")

	// The spell's Concentration replaces what the caster concentrates on.
	s.keeps("invisibility::2")
	out, err = s.springs(tools.WardSpring{Spell: "Contingency", Character: true})
	s.must(err)
	has(t, out, "Invisibility, cast with a level 2 slot, takes effect")
	if c := s.concentrationOf(); c == nil || c.Spell != srd521.InvisibilitySpell {
		t.Fatalf("concentration %+v", c)
	}

	// There is only one at a time, and the second takes the diamond dust it needs.
	s.keeps("mage-armor::1")
	s.refill()
	s.must(s.answer(s.shown(castIntent(srd521.ContingencySpell, 6)).SceneForm, game.SceneAnswers{"what": {"I am hit"}, "possible": {"yes"}, "spell": {"stoneskin::4"}}))
	s.refused(castIntent(srd521.ContingencySpell, 6), "Stoneskin needs diamond dust you own recorded at 100 GP or more.")
	dust := s.component(srd521.RestorationDustID, 100)
	has(t, s.keeps("stoneskin::4"), "It holds Stoneskin")
	if live := s.storyMagic(); len(live) != 1 || live[0].Ward.Stored != srd521.StoneskinSpell || live[0].Ward.Statuette != statuette {
		t.Fatalf("live %+v", live)
	}
	if n := s.number(`SELECT COALESCE(sum(quantity),0) FROM items WHERE id=$1`, dust); n != 0 {
		t.Fatalf("%d heaps of dust left", n)
	}

	// Somebody can dispel it where the caster is.
	s.refill()
	p := s.previewIntent(castIntent(srd521.DispelMagicLow, 6))
	i := slices.IndexFunc(p.Targets, func(o game.ActionTarget) bool { return strings.Contains(o.Label, "Contingency") })
	if i < 0 {
		t.Fatalf("Dispel Magic reaches %+v", p)
	}
	s.roll(s.request(p, p.Targets[i].ID))
	if len(s.storyMagic()) != 0 {
		t.Fatalf("dispelled: %+v", s.storyMagic())
	}
	s.keeps("mage-armor::1")

	// It ends when it is over, dispelled, or without its statuette.
	s.passes(10 * 24 * 3600)
	if len(s.storyMagic()) != 0 {
		t.Fatalf("after 10 days: %+v", s.storyMagic())
	}
	s.keeps("mage-armor::1")
	s.exec(`UPDATE items SET player_character_id=NULL WHERE id=$1`, statuette)
	tx, err := testPool.Begin(t.Context())
	s.must(err)
	defer func() { _ = tx.Rollback(t.Context()) }()
	told, err := game.SettleContingency(t.Context(), tx, s.campaign)
	s.must(err)
	if !strings.Contains(told, "'s Contingency ends: its statuette is no longer on them.") {
		t.Fatalf("told %q", told)
	}
	s.must(tx.Commit(t.Context()))
	if len(s.storyMagic()) != 0 {
		t.Fatalf("without the statuette: %+v", s.storyMagic())
	}
}

// In a fight it goes off on the caster's turn and takes no action. It works for a
// caster who can do nothing else.
func TestIntegrationContingencyInAFight(t *testing.T) {
	s := contingencyTable(t, "bard", srd521.CureWoundsSpell, srd521.FlySpell, srd521.HoldPersonSpell)
	s.keeps("cure-wounds::5")
	s.against(30, map[string]string{"Bram": "wight"})
	s.refused(castIntent(setsOff, 0), "Say what happens that sets off your Contingency, and ask the storyteller whether it does.")
	form := s.shown(castIntent(setsOff, 0)).SceneForm
	if form.Title != "What sets off your Contingency" || slices.ContainsFunc(form.Fields, func(f game.SceneField) bool { return f.ID == "who" }) {
		t.Fatalf("form %+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"what": {"A wave splashes me"}, "possible": {"no"}, "why": {"It isn't deep"}}))
	s.refused(castIntent(setsOff, 0), "it doesn't go off: It isn't deep.")

	// The caster drops to 0 Hit Points.
	s.exec(`UPDATE player_characters SET hp=0 WHERE id=$1`, s.actor)
	s.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
		e.SetHP(s.actor, 0)
		return nil
	})
	s.must(s.answer(s.shown(castIntent(setsOff, 0)).SceneForm, game.SceneAnswers{"what": {"I sink to the bottom"}, "possible": {"yes"}}))
	p := s.previewIntent(castIntent(setsOff, 0))
	if !p.Available || len(p.Targets) != 1 || !strings.Contains(strings.Join(p.Options, " "), "“I sink to the bottom”. Cure Wounds, which you cast with a level 5 slot, takes effect on you, and Contingency ends. It takes no action.") {
		t.Fatalf("preview %+v", p)
	}
	before := s.encounter().Budget
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID), 4, 4, 4, 4, 4, 4, 4, 4, 4, 4))
	has(t, outcomes(r), "Contingency: goes off: “I sink to the bottom”")
	if hp := s.characterHP("me"); hp < 40 {
		t.Fatalf("%d Hit Points: %s", hp, outcomes(r))
	}
	if got := s.encounter().Budget; got.Action != before.Action || got.BonusAction != before.BonusAction || len(s.storyMagic()) != 0 {
		t.Fatalf("budget %+v, then %+v; live %+v", before, got, s.storyMagic())
	}
	if a := s.actor2(s.actor); a.HP != s.characterHP("me") {
		t.Fatalf("%d Hit Points in the fight, %d outside", a.HP, s.characterHP("me"))
	}
}

// Every spell that Contingency can hold takes effect in a fight too. One that needs
// Concentration is over at once for a caster who is Incapacitated.
func TestIntegrationContingencyHoldsEachSpellInAFight(t *testing.T) {
	s := contingencyTable(t, "wizard", srd521.MageArmorSpell)
	s.keeps("mage-armor::1")
	var live []map[string]any
	var raw []byte
	s.must(testPool.QueryRow(t.Context(), `SELECT stats->'srd521_story_magic' FROM player_characters WHERE id=$1`, s.actor).Scan(&raw))
	s.must(json.Unmarshal(raw, &live))
	stores := func(held srd521.HeldSpell) {
		ward := live[0]["ward"].(map[string]any)
		ward["stored"], ward["stored_choice"], ward["stored_slot"] = held.ID, held.Choice, held.Slot
		s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_story_magic}',$2::jsonb) WHERE id=$1`, s.actor, s.encode(live))
	}
	s.against(80, map[string]string{"Bram": "zombie"})
	goesOff := func(held srd521.HeldSpell) string {
		t.Helper()
		s.lets()
		stores(held)
		s.must(s.answer(s.shown(castIntent(setsOff, 0)).SceneForm, game.SceneAnswers{"what": {"I fall in"}, "possible": {"yes"}}))
		p := s.previewIntent(castIntent(setsOff, 0))
		if !p.Available {
			t.Errorf("%s: %s", held.Key(), p.Reason)
			return ""
		}
		e, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(lowDice{}))
		s.must(err)
		r, err := e.ConfirmAction(t.Context(), s.campaign, s.request(p, p.Targets[0].ID))
		if err != nil {
			t.Errorf("%s: %v", held.Key(), err)
			return ""
		}
		return outcomes(receiptAs[srd521.CohortCastReceipt](t, r))
	}
	// The end of Haste would leave the caster Incapacitated.
	seen := map[string]bool{srd521.HasteSpell: true}
	for _, class := range []string{"wizard", "cleric", "druid", "bard"} {
		for _, listed := range srd521.ClassSpellList(class) {
			if seen[listed.ID] || !srd521.ContingencyHolds(listed.ID) {
				continue
			}
			seen[listed.ID] = true
			spell, _ := srd521.CohortSpellByID(listed.ID)
			choices := []string{""}
			for _, c := range srd521.ItemCastChoices(listed.ID) {
				choices = append(choices, c.ID)
			}
			for _, choice := range choices {
				held := srd521.HeldSpell{ID: listed.ID, Choice: choice, Slot: spell.Level}
				if !held.Valid() {
					continue
				}
				has(t, goesOff(held), "Contingency: goes off: “I fall in”. "+held.Name()+", cast with a level ")
				c := s.concentrationOf()
				if spell.Concentrates(held.Slot) != (c != nil) || c != nil && c.Spell != held.ID {
					t.Errorf("%s: concentration %+v", held.Key(), c)
				}
				if slices.ContainsFunc(s.storyMagic(), func(m game.StoryMagic) bool { return m.Spell == srd521.ContingencySpell }) {
					t.Errorf("%s: Contingency stays", held.Key())
				}
			}
		}
	}
	has(t, goesOff(srd521.HeldSpell{ID: srd521.HasteSpell, Slot: 3}), "is hasted while you concentrate")
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if a := s.actor2(s.actor); !a.Conditions.IsIncapacitated() {
		t.Fatalf("after Haste: %+v", a.Conditions)
	}
	has(t, goesOff(srd521.HeldSpell{ID: srd521.BlurSpell, Slot: 2}), "Blur: ends at once, because you can't concentrate while Incapacitated")
	has(t, goesOff(srd521.HeldSpell{ID: srd521.FalseLifeSpell, Slot: 1}), "Temporary Hit Points")
	if s.concentrationOf() != nil {
		t.Fatalf("concentration %+v", s.concentrationOf())
	}
}

// A story in which the statuette is lost ends Contingency, and says so.
func TestIntegrationContingencyEndsWithItsStatuette(t *testing.T) {
	f := newStoryFixture(t)
	var statuette uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Statuette','misc','common',1,$3) RETURNING id`, f.campaign, f.actor, `{"srd521_id":"`+srd521.SelfStatuetteID+`","value_gp":1500}`).Scan(&statuette))
	_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
	f.must(err)
	f.must(game.SaveStoryMagic(t.Context(), testPool, f.campaign, f.actor, []game.StoryMagic{{Cast: uuid.New(), Spell: srd521.ContingencySpell, What: "I fall into deep water", Slot: 6, Location: *pc.CurrentLocationID, Place: "The hall", At: now, Until: now + 86400,
		Ward: &game.WardRecord{Stored: srd521.FlySpell, StoredSlot: 3, Statuette: statuette}}}))
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Torch','misc','common',5,'{"srd521_id":"torch"}')`, f.campaign, f.actor)
	turn := f.say("I leave him a torch.", tells("He nods.", takes("Torch", 1)))
	if data := resultOf(t, turn, domain.TakeItemTool); data["contingency"] != nil {
		t.Fatalf("taken: %v", data)
	}
	if system := f.model.systems[0]; !strings.Contains(system, "has cast Contingency, which lasts 24 hours more: “I fall into deep water”") || !strings.Contains(system, "It holds Fly, cast with a level 3 slot.") {
		t.Fatalf("the storyteller reads:\n%s", system)
	}
	turn = f.say("I leave him the statuette.", tells("He pockets it.", takes("Statuette", 1)))
	if data := resultOf(t, turn, domain.TakeItemTool); !strings.Contains(fmt.Sprint(data["contingency"]), "Contingency ends: its statuette is no longer on them.") {
		t.Fatalf("taken: %v", data)
	}
	_, pc, err = game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	if live := game.StoryMagicOn(pc.Stats, pc.CurrentLocationID, now); len(live) != 0 {
		t.Fatalf("live: %+v", live)
	}
}
