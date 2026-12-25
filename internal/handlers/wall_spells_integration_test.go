//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// wallTable is a level 20 Wizard with these spells, enough dust, and Bram.
func wallTable(t *testing.T, spells ...string) sceneTable {
	t.Helper()
	s := travelTable(t, "wizard", spells...)
	s.component(srd521.RubyDustID, 1500)
	s.exec(`UPDATE items SET quantity=5 WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.RubyDustID)
	return s
}

// wall casts a wall that the storyteller finds possible, with these dice, and
// returns the outcomes.
func (s sceneTable) wall(entry string, slot int, values game.SceneAnswers, faces ...int) string {
	s.t.Helper()
	answers := game.SceneAnswers{"what": {"Across the corridor"}, "possible": {"yes"}}
	for id, v := range values {
		answers[id] = v
	}
	return outcomes(s.trip(entry, slot, answers, faces...))
}

// enlists has creatures the caster met join a fight as wights at these feet.
func (s sceneTable) enlists(feet int, names ...string) {
	s.t.Helper()
	ids := []uuid.UUID{}
	for _, name := range names {
		s.disclose(name)
		s.admit("wight", s.names[name], feet, "none")
		ids = append(ids, s.names[name])
	}
	s.fight(ids[0])
}

// near has the storyteller say that these creatures, all wights, are here at these
// feet.
func (s sceneTable) near(feet int, names ...string) {
	s.t.Helper()
	here := game.SceneAnswers{"here": names, "distance_feet": {strconv.Itoa(feet)}}
	for _, name := range names {
		if name != "Ash" {
			here[s.block(name)] = []string{"Wight"}
		}
	}
	s.must(s.answer(s.form(companySubject), here))
}

// walls are the walls of the fight.
func (s sceneTable) walls() []combat.Wall { return s.encounter().Walls }

// behind says which wall stands between the caster and a creature of the fight.
func (s sceneTable) behind(name string) string {
	s.t.Helper()
	if space := s.encounter().SpaceOf(s.names[name]); space.Behind != nil {
		return space.Behind.Label + ", " + space.Cover + " cover"
	}
	return ""
}

// harms has the story do something with a wall, with these dice.
func (s sceneTable) harms(plan tools.WallHarm, faces ...int) (string, error) {
	s.t.Helper()
	plan.Reason = "something happens"
	tx, err := testPool.Begin(s.t.Context())
	s.must(err)
	defer tx.Rollback(s.t.Context())
	dice := &fallFaces{faces: faces}
	out, err := engine.HarmWall(s.t.Context(), tx, s.campaign, s.actor, plan, dice)
	if err != nil {
		return "", err
	}
	if dice.calls != len(faces) {
		s.t.Fatalf("%d dice rolled, not %d: %v", dice.calls, len(faces), out)
	}
	s.must(tx.Commit(s.t.Context()))
	return strings.Join(out["results"].([]string), " "), nil
}

func (s sceneTable) harmed(plan tools.WallHarm, faces ...int) string {
	s.t.Helper()
	out, err := s.harms(plan, faces...)
	s.must(err)
	return out
}

func (s sceneTable) wontHarm(plan tools.WallHarm, want string) {
	s.t.Helper()
	if out, err := s.harms(plan); err == nil || !strings.Contains(err.Error(), want) {
		s.t.Fatalf("%q, %v; want %q", out, err, want)
	}
}

func (s sceneTable) warded(name string) []tools.WardedCreature {
	return []tools.WardedCreature{{NPCID: s.names[name], StatBlock: "Wight"}}
}

// shut names whom the caster's only wall keeps apart.
func (s sceneTable) shut() string {
	s.t.Helper()
	for _, m := range s.storyMagic() {
		if m.Wall != nil {
			out := []string{}
			for _, one := range m.Wall.Shut {
				out = append(out, one.Name)
			}
			return strings.Join(out, ", ")
		}
	}
	return "no wall"
}

// ends ends the caster's turn with these dice, and returns what is told.
func (s sceneTable) ends(faces ...int) string {
	s.t.Helper()
	return s.featureTable.act(combat.EncounterEndTurn, "", uuid.Nil, faces...).Narrative
}

// A Wall of Force keeps a foe off in a fight: nothing goes through it, and it can't
// be broken or dispelled. Disintegrate destroys it.
func TestIntegrationWallOfForce(t *testing.T) {
	s := wallTable(t, srd521.WallOfForceSpell, srd521.DisintegrateSpell, srd521.DispelMagicLow, srd521.FireBoltSpell)
	flat := srd521.WallOfForceSpell + ":" + srd521.WallFlat
	s.enlists(20, "Bram")
	s.refused(castIntent(flat, 5), "Say what you want to do with Wall of Force")
	form := s.shown(castIntent(flat, 5)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"what": {"Up in the sky"}, "possible": {"no"}, "why": {"The corridor is wider"}}))
	s.refused(castIntent(flat, 5), "The corridor is wider")
	has(t, s.wall(flat, 5, game.SceneAnswers{"who": {s.names["Bram"].String()}}), "Wall of Force", "Nothing physical passes through it")
	if got := s.walls(); len(got) != 1 || !slices.Equal(got[0].Shut, []uuid.UUID{s.names["Bram"]}) || s.behind("Bram") != "Wall of Force, total cover" {
		t.Fatalf("walls %+v, Bram behind %q", got, s.behind("Bram"))
	}
	has(t, s.ends(), "The Wall of Force keeps Bram from you.")
	s.refused(castIntent(srd521.FireBoltSpell, 0), "No eligible known target")
	s.featureTable.act(combat.EncounterRetreat, "", uuid.Nil)
	s.refused(game.ActionIntent{Kind: combat.EncounterApproach}, "The Wall of Force stands in the way.")
	if _, target := s.effect(9, "Wall of Force"); target != nil {
		t.Fatalf("Dispel Magic can end it: %+v", target)
	}
	// A ray of Disintegrate turns the whole wall to dust, and harms nobody.
	s.ends()
	hp := s.hp(s.names["Bram"])
	s.refill()
	p := s.previewIntent(castIntent(srd521.DisintegrateSpell, 6))
	i := slices.IndexFunc(p.Targets, func(o game.ActionTarget) bool { return strings.HasPrefix(o.Label, "Wall of Force") })
	if i < 0 || len(p.Targets) != 1 {
		t.Fatalf("targets of the ray: %+v", p.Targets)
	}
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[i].ID)))
	has(t, outcomes(r), "Wall of Force: it turns to dust")
	if len(s.walls()) != 0 || s.behind("Bram") != "" || s.shut() != "no wall" || s.concentrationOf() != nil || s.hp(s.names["Bram"]) != hp {
		t.Fatalf("something is left: %+v, %q, %q", s.walls(), s.behind("Bram"), s.shut())
	}
}

// A dome of force around the caster keeps the foe out, and a teleport leaves it. When
// its caster stops concentrating, it is gone.
func TestIntegrationDomeOfForce(t *testing.T) {
	s := wallTable(t, srd521.WallOfForceSpell, srd521.MistyStepSpell)
	dome := srd521.WallOfForceSpell + ":" + srd521.WallDome
	me := s.actor.String()
	if form := s.shown(castIntent(dome, 5)).SceneForm; form == nil || form.Title != "Who is with you" {
		t.Fatalf("nobody asks who is here: %+v", form)
	}
	s.near(20, "Bram")
	has(t, s.wall(dome, 5, game.SceneAnswers{"who": {me}}), "a dome or globe with a radius of up to 10 feet")
	s.mustTell("Inside it: ")
	s.mustTell("Call harm_wall when a creature teleports to its other side")
	s.enlists(20, "Bram")
	if s.behind("Bram") != "Wall of Force, total cover" {
		t.Fatalf("the wall isn't in the fight: %q", s.behind("Bram"))
	}
	s.refused(game.ActionIntent{Kind: combat.EncounterApproach}, "The Wall of Force holds you.")
	has(t, s.ends(), "The Wall of Force keeps Bram from you.")
	// The caster steps out of it, and the foe can reach them.
	step := castIntent(srd521.MistyStepSpell, 2)
	form := s.shown(step).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"distance_feet": {"30"}, "from:Bram": {"40"}, "crosses": {s.walls()[0].CastID.String()}}))
	p := s.previewIntent(step)
	has(t, s.roll(s.request(p, p.Targets[0].ID)).Narrative, "40 feet")
	if s.behind("Bram") != "" || s.shut() != "" {
		t.Fatalf("behind %q, inside %q", s.behind("Bram"), s.shut())
	}
}

// A Forcecage holds a creature until it gets out by magic, which takes a saving throw
// first.
func TestIntegrationForcecage(t *testing.T) {
	s := wallTable(t, srd521.ForcecageSpell, srd521.MistyStepSpell, srd521.DispelMagicLow)
	bars, box := srd521.ForcecageSpell+":"+srd521.CageBars, srd521.ForcecageSpell+":"+srd521.CageBox
	dust := func() int {
		return s.number(`SELECT COALESCE(sum(quantity),0) FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.RubyDustID)
	}
	s.near(20, "Bram")
	has(t, s.wall(bars, 7, game.SceneAnswers{"who": {"Bram"}}), "cage of magical force")
	if dust() != 4 || s.shut() != "Bram" {
		t.Fatalf("%d heaps of dust left, inside %q", dust(), s.shut())
	}
	s.mustTell("Inside it: Bram. Call harm_wall when a creature tries to leave it by teleportation or travel between planes. Nothing else gets one out")
	s.wontHarm(tools.WallHarm{Spell: "Forcecage", Damage: 200, DamageType: "force"}, "nothing damages the Forcecage")
	s.wontHarm(tools.WallHarm{Spell: "Forcecage", Creatures: s.warded("Bram")}, "only by teleportation")
	s.wontHarm(tools.WallHarm{Spell: "Wall of Force", Creatures: s.warded("Bram"), Teleports: true}, `no "Wall of Force" working; harm_wall can change Forcecage`)
	has(t, s.harmed(tools.WallHarm{Spell: "forcecage", Creatures: s.warded("Bram"), Teleports: true}, 1), "Bram fails the Charisma save", "the Forcecage holds it, and the magic is wasted.")
	if s.shut() != "Bram" {
		t.Fatalf("inside: %q", s.shut())
	}
	has(t, s.harmed(tools.WallHarm{Spell: "Forcecage", Creatures: s.warded("Bram"), Teleports: true}, 20), "Bram succeeds on the Charisma save", "gets to the other side.")
	if _, target := s.effect(9, "Forcecage"); target != nil || s.shut() != "" {
		t.Fatalf("Dispel Magic on %+v, inside %q", target, s.shut())
	}

	// In a fight the caster shoots and is shot at through the bars.
	s.wall(bars, 7, game.SceneAnswers{"who": {"me"}})
	s.enlists(20, "Bram")
	if s.behind("Bram") != "Forcecage, half cover" {
		t.Fatalf("Bram is behind %q", s.behind("Bram"))
	}
	if told := s.ends(1, 1); strings.Contains(told, "keeps Bram") {
		t.Fatalf("the bars stop an arrow: %s", told)
	}
	step := castIntent(srd521.MistyStepSpell, 2)
	leave := func(face int) string {
		t.Helper()
		s.refill()
		s.must(s.answer(s.shown(step).SceneForm, game.SceneAnswers{"distance_feet": {"15"}, "from:Bram": {"10"}, "crosses": {s.walls()[0].CastID.String()}}))
		p := s.previewIntent(step)
		has(t, strings.Join(p.Options, " "), "Charisma")
		return s.roll(s.request(p, p.Targets[0].ID), face).Narrative
	}
	has(t, leave(1), "the Forcecage holds you, and the magic is wasted")
	if s.shut() == "" || *s.encounter().SpaceOf(s.names["Bram"]).DistanceFeet != 20 {
		t.Fatalf("out of the cage: %+v", s.walls())
	}
	s.ends(1, 1)
	has(t, leave(20), "10 feet")
	if s.shut() != "" || s.behind("Bram") != "" {
		t.Fatalf("still in the cage: %q, %q", s.shut(), s.behind("Bram"))
	}
	s.ends(1, 1)
	has(t, s.wall(box, 7, game.SceneAnswers{"who": {"Bram"}}), "box of magical force")
	if s.behind("Bram") != "Forcecage, total cover" {
		t.Fatalf("Bram is behind %q", s.behind("Bram"))
	}
	has(t, s.ends(), "The Forcecage keeps Bram from you.")
}

// Magical travel out of a Forcecage takes the same saving throw, and Resilient
// Sphere stops it altogether.
func TestIntegrationWallsHoldATraveller(t *testing.T) {
	s := wallTable(t, srd521.ForcecageSpell, srd521.TeleportSpell, srd521.ResilientSphereSpell)
	s.names["mill"] = s.place("The mill", "building")
	s.near(20, "Bram")
	home := s.whereabouts()
	entry := srd521.TeleportSpell + ":" + srd521.TeleportCreatures
	mill := game.SceneAnswers{"to": {"mill"}, "possible": {"yes"}, "familiar": {srd521.FamiliarVery}}
	s.wall(srd521.ForcecageSpell+":"+srd521.CageBars, 7, game.SceneAnswers{"who": {s.actor.String()}})
	r := s.trip(entry, 7, mill, 1)
	has(t, outcomes(r), "fails the Charisma save", "the Forcecage holds you, and the magic is wasted")
	s.mustBe(home)
	if r.SlotLevel != 7 || s.shut() == "" {
		t.Fatalf("slot %d, inside %q", r.SlotLevel, s.shut())
	}
	has(t, outcomes(s.trip(entry, 7, mill, 20, 100)), "on target")
	s.mustBe("me at The mill")
	if s.shut() != "" {
		t.Fatalf("inside: %q", s.shut())
	}

	s.refill()
	p := s.previewIntent(castIntent(srd521.ResilientSphereSpell, 4))
	s.roll(s.request(p, s.actor))
	s.refill()
	s.mustTell("Inside it: ")
	s.refused(castIntent(entry, 7), "The Resilient Sphere lets nothing through, and no travel by magic either.")
	s.wontHarm(tools.WallHarm{Spell: "Resilient Sphere", Character: true, Teleports: true}, "nothing gets through the Resilient Sphere")
}

// A Wall of Stone lets those it would surround get out, breaks in sections, and
// stands for good when its caster concentrates on it to the end.
func TestIntegrationWallOfStone(t *testing.T) {
	s := wallTable(t, srd521.WallOfStoneSpell, srd521.WallOfForceSpell, srd521.DisintegrateSpell, srd521.DispelMagicLow)
	thick, thin := srd521.WallOfStoneSpell+":"+srd521.StoneThick, srd521.WallOfStoneSpell+":"+srd521.StoneThin
	s.meets("Bones")
	s.near(20, "Bram", "Bones")
	both := game.SceneAnswers{"who": {"Bram", "Bones"}, "around": {"around"}}
	has(t, s.wall(thick, 5, both, 1, 20), "fails the Dexterity save: the wall closes around it", "succeeds on the Dexterity save and uses its Reaction to get out")
	inside := s.shut()
	if inside != "Bram" && inside != "Bones" {
		t.Fatalf("inside %q", inside)
	}
	s.wontHarm(tools.WallHarm{Spell: "Wall of Stone", Collapses: true}, "with a destroyed section")
	s.wontHarm(tools.WallHarm{Spell: "Wall of Stone", Creatures: s.warded(inside)}, "no section of the Wall of Stone is destroyed")
	has(t, s.harmed(tools.WallHarm{Spell: "Wall of Stone", Damage: 90, DamageType: "poison"}), "takes 0 damage and has 180 Hit Points left.")
	has(t, s.harmed(tools.WallHarm{Spell: "Wall of Stone", Damage: 100, DamageType: "bludgeoning"}), "takes 100 damage and has 80 Hit Points left.")
	s.mustTell("the section that is hit has AC 15 and 80 Hit Points")
	has(t, s.harmed(tools.WallHarm{Spell: "Wall of Stone", Damage: 80, DamageType: "force"}), "is destroyed. There is a way through now.")
	s.mustTell("A section of it is destroyed, and creatures can go through there. Call harm_wall when one does.")
	has(t, s.harmed(tools.WallHarm{Spell: "Wall of Stone", Creatures: s.warded(inside)}), inside+" gets to the other side.")
	has(t, s.harmed(tools.WallHarm{Spell: "Wall of Stone", Collapses: true}), "The rest of the wall falls down.")
	if s.shut() != "no wall" || s.concentrationOf() != nil {
		t.Fatalf("still there: %q", s.shut())
	}

	// Another concentration spell ends it.
	between := game.SceneAnswers{"who": {"Bram"}, "around": {"between"}}
	s.wall(thin, 5, between)
	s.passes(300)
	s.wall(srd521.WallOfForceSpell+":"+srd521.WallFlat, 5, game.SceneAnswers{"who": {"Bram"}})
	if got := s.lasting(); !slices.Equal(got, []string{srd521.WallOfForceSpell}) {
		t.Fatalf("standing: %v", got)
	}

	// Ten minutes of concentration make it permanent. Dispel Magic ends it before then.
	s.wall(thin, 5, between)
	has(t, s.dispels(5, "Wall of Stone", 1), "Wall of Stone: the spell ends")
	s.wall(thin, 5, between)
	s.passes(600)
	s.mustTell("so it stands for good, and nothing can dispel it")
	if got := s.storyMagic(); len(got) != 1 || !got[0].Wall.Stays || s.concentrationOf() != nil {
		t.Fatalf("after 10 minutes: %+v", got)
	}
	has(t, s.shownMagic(srd521.WallOfStoneSpell), "stands for good", "between Bram and the others")
	if _, target := s.effect(9, "Wall of Stone"); target != nil {
		t.Fatalf("Dispel Magic on a stone wall: %+v", target)
	}

	// It is in the way in a fight, until a ray of Disintegrate opens it.
	s.enlists(20, "Bram")
	if s.behind("Bram") != "Wall of Stone, total cover" || *s.encounter().SpaceOf(s.names["Bram"]).LineOfSight {
		t.Fatalf("Bram is behind %q", s.behind("Bram"))
	}
	p := s.previewIntent(castIntent(srd521.DisintegrateSpell, 6))
	i := slices.IndexFunc(p.Targets, func(o game.ActionTarget) bool { return strings.HasPrefix(o.Label, "Wall of Stone") })
	if i < 0 {
		t.Fatalf("targets of the ray: %+v", p.Targets)
	}
	s.refill()
	p = s.previewIntent(castIntent(srd521.DisintegrateSpell, 6))
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[i].ID)))), "Wall of Stone: ", "10-foot Cube")
	if s.behind("Bram") != "" || len(s.storyMagic()) != 1 {
		t.Fatalf("after the ray: %q, %+v", s.behind("Bram"), s.storyMagic())
	}
}

// In a fight, a foe that a Wall of Stone would surround uses its Reaction to get
// out, and one without a Reaction can't.
func TestIntegrationWallOfStoneInAFight(t *testing.T) {
	s := wallTable(t, srd521.WallOfStoneSpell)
	entry := srd521.WallOfStoneSpell + ":" + srd521.StoneThick
	around := game.SceneAnswers{"who": {"Bram"}, "around": {"around"}}
	s.enlists(20, "Bram")
	has(t, s.wall(entry, 5, around, 20), "Bram: succeeds on the Dexterity save and uses its Reaction to get out")
	if s.behind("Bram") != "" || !s.actor2(s.names["Bram"]).ReactionSpent {
		t.Fatalf("Bram is behind %q", s.behind("Bram"))
	}
	s.ends(1, 1)
	has(t, s.wall(entry, 5, around, 1), "Bram: fails the Dexterity save: the wall closes around it")
	if s.behind("Bram") != "Wall of Stone, total cover" {
		t.Fatalf("Bram is behind %q", s.behind("Bram"))
	}
	// It takes its blade to the wall: a section has 180 Hit Points.
	has(t, s.ends(20, 1, 1, 1, 1, 15, 1, 1), "Bram strikes the Wall of Stone: a section takes 6 damage and has 174 Hit Points left.", "a section takes 4 damage and has 170 Hit Points left.")
	if got := s.walls(); got[0].HP != 170 || got[0].Open {
		t.Fatalf("the wall: %+v", got)
	}
}

// A Wall of Ice cuts whom it goes through, breaks under a foe's blows, and its cold
// air harms who goes through the gap.
func TestIntegrationWallOfIce(t *testing.T) {
	s := wallTable(t, srd521.WallOfIceSpell)
	entry := srd521.WallOfIceSpell + ":" + srd521.WallFlat
	s.enlists(20, "Bram")
	hp := s.hp(s.names["Bram"])
	has(t, s.wall(entry, 7, game.SceneAnswers{"who": {"Bram"}, "cuts": {"Bram"}}, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1), "takes 12d6 Cold damage", "Bram: fails the Dexterity save", "takes 12 Cold damage")
	if got := s.hp(s.names["Bram"]); got != hp-12 || s.behind("Bram") != "Wall of Ice, total cover" {
		t.Fatalf("%d of %d Hit Points, behind %q", got, hp, s.behind("Bram"))
	}
	has(t, s.ends(19, 8, 8, 19, 8, 8), "a section takes 18 damage and has 12 Hit Points left.", "a section takes 18 damage and is destroyed. Frigid air hangs where it stood.")
	if s.behind("Bram") != "" || !s.walls()[0].Open {
		t.Fatalf("Bram is behind %q", s.behind("Bram"))
	}
	// The caster goes through the gap, and is on Bram's side of the wall then.
	mine := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor)
	has(t, s.featureTable.act(combat.EncounterApproach, "", uuid.Nil, 1, 1, 1, 1, 1, 1, 20, 20).Narrative, "goes through the frigid air, succeeds on the Constitution save", "takes 3 Cold damage")
	if got := s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor); got != mine-3 || len(s.walls()[0].Shut) != 2 {
		t.Fatalf("%d of %d Hit Points, %+v", got, mine, s.walls())
	}
}

// The storyteller has a foe break the ice outside a fight. A foe that comes through
// the gap in the next fight takes the cold.
func TestIntegrationWallOfIceGap(t *testing.T) {
	s := wallTable(t, srd521.WallOfIceSpell, srd521.DispelMagicLow)
	entry := srd521.WallOfIceSpell + ":" + srd521.WallDome
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bram"}, "distance_feet": {"20"}, s.block("Bram"): {"Brown Bear"}}))
	bear := []tools.WardedCreature{{NPCID: s.names["Bram"], StatBlock: "Brown Bear"}}
	s.wall(entry, 6, game.SceneAnswers{"who": {s.actor.String()}})
	has(t, s.harmed(tools.WallHarm{Spell: "Wall of Ice", Damage: 15, DamageType: "fire"}), "takes 30 damage and is destroyed. Frigid air hangs where it stood.")
	s.mustTell("A section of it is destroyed, and frigid air hangs there. Call harm_wall when a creature goes through that air")
	hp := s.hp(s.names["Bram"])
	has(t, s.harmed(tools.WallHarm{Spell: "Wall of Ice", Creatures: bear}, 1, 1, 1, 1, 1, 1), "Bram goes through the frigid air, fails the Constitution save", "takes 5 Cold damage")
	if got := s.hp(s.names["Bram"]); got != hp-5 {
		t.Fatalf("%d of %d Hit Points", got, hp)
	}
	s.harmed(tools.WallHarm{Spell: "Wall of Ice", Creatures: bear}, 1, 1, 1, 1, 1, 1)
	s.disclose("Bram")
	s.admit("brown-bear", s.names["Bram"], 20, "none")
	s.fight(s.names["Bram"])
	has(t, s.ends(1, 1, 1, 1, 1, 1, 1, 1), "Bram moved 15 feet closer", "Bram goes through the frigid air, fails the Constitution save and takes 5 Cold damage.")
	if got := s.shut(); !strings.Contains(got, "Bram") {
		t.Fatalf("inside: %q", got)
	}
}

// A Resilient Sphere shuts out everything. The caster inside takes an action to roll
// it, and a ray of Disintegrate destroys it.
func TestIntegrationResilientSphereInAFight(t *testing.T) {
	s := wallTable(t, srd521.ResilientSphereSpell, srd521.DisintegrateSpell, srd521.MistyStepSpell)
	s.enlists(20, "Bram")
	has(t, s.held(srd521.ResilientSphereSpell, 4, 1, "Bram"), "Bram: enclosed in the sphere")
	if s.behind("Bram") != "Resilient Sphere, total cover" || s.shut() != "Bram" {
		t.Fatalf("Bram is behind %q", s.behind("Bram"))
	}
	has(t, s.ends(), "The Resilient Sphere keeps Bram from you.")
	s.refill()
	p, target := s.previewIntent(castIntent(srd521.DisintegrateSpell, 6)), -1
	for i, o := range p.Targets {
		if strings.HasPrefix(o.Label, "Resilient Sphere") {
			target = i
		}
	}
	if target < 0 {
		t.Fatalf("targets of the ray: %+v", p.Targets)
	}
	s.roll(s.request(p, p.Targets[target].ID))
	if s.shut() != "no wall" || s.behind("Bram") != "" || s.concentrationOf() != nil {
		t.Fatalf("still there: %q", s.shut())
	}
	s.ends(1, 1)

	s.refill()
	p = s.previewIntent(castIntent(srd521.ResilientSphereSpell, 4))
	s.roll(s.request(p, s.actor))
	s.ends()
	s.refused(game.ActionIntent{Kind: combat.EncounterRetreat}, "The Resilient Sphere holds you. Take an action to roll it.")
	roll := castIntent(srd521.ResilientSphereSpell+":"+srd521.StoryRoll, 0)
	s.follow(srd521.ResilientSphereSpell + ":" + srd521.StoryRoll)
	if b := s.encounter().Budget; b.Action || !b.Rolled {
		t.Fatalf("after the roll: %+v", b)
	}
	s.featureTable.act(combat.EncounterRetreat, "", uuid.Nil)
	if feet := *s.encounter().SpaceOf(s.names["Bram"]).DistanceFeet; feet != 25 {
		t.Fatalf("%d feet away", feet)
	}
	s.refused(roll, "ction")
}

// Disintegrate also hits an object that the player names, when the storyteller says
// that it can.
func TestIntegrationDisintegrateObject(t *testing.T) {
	s := wallTable(t, srd521.DisintegrateSpell)
	entry := srd521.DisintegrateSpell + ":" + srd521.DisintegrateObject
	s.refused(castIntent(entry, 6), "Say what you want to do with Disintegrate")
	s.must(s.answer(s.shown(castIntent(entry, 6)).SceneForm, game.SceneAnswers{"what": {"The enchanted gate"}, "possible": {"no"}, "why": {"The gate is magical"}}))
	s.refused(castIntent(entry, 6), "The gate is magical")
	r := s.trip(entry, 6, game.SceneAnswers{"what": {"The iron gate"}, "possible": {"yes"}, "tells": {"The whole gate is dust"}})
	has(t, outcomes(r), "“The iron gate”", "The whole gate is dust")
	if len(s.storyMagic()) != 0 || r.SlotLevel != 6 {
		t.Fatalf("left behind: %+v", s.storyMagic())
	}
}

// The storyteller can't walk the character out of a wall that closes around them. It
// has something break the wall first.
func TestIntegrationStoryHarmsAWall(t *testing.T) {
	f := newStoryFixture(t)
	_, pc, err := game.ReadActionSnapshot(t.Context(), testPool, f.campaign, f.actor, testUserID, false)
	f.must(err)
	now, err := game.ReadSpellClock(t.Context(), testPool, f.campaign)
	f.must(err)
	var garden uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO locations(campaign_id,name)VALUES($1,'Garden')RETURNING id`, f.campaign).Scan(&garden))
	_, err = testPool.Exec(t.Context(), `INSERT INTO location_connections(campaign_id,from_location_id,to_location_id,description,bidirectional,travel_time)VALUES($1,$2,$3,'A gate',true,'10 minutes')`, f.campaign, *pc.CurrentLocationID, garden)
	f.must(err)
	strikes := uses(domain.HarmWallTool, map[string]any{"spell": "wall of stone", "damage": 200, "damage_type": "bludgeoning", "reason": "The giant's boulder hits it"})
	f.refused(strikes)
	f.must(game.SaveStoryMagic(t.Context(), testPool, f.campaign, f.actor, []game.StoryMagic{{Cast: uuid.New(), Spell: srd521.WallOfStoneSpell, Choice: srd521.StoneThick, Slot: 5, What: "A ring of stone", Location: *pc.CurrentLocationID, Place: "The hall", At: now, DC: 15,
		Wall: &game.WallRecord{Shut: []game.WallOne{{ID: f.actor, Name: pc.Name, Character: true, Caster: true}}, Around: true, Stays: true}}}))
	leaves := uses("move_player", map[string]any{"location_id": garden.String()})
	turn := f.say("I walk to the garden.", tells("You go through the gate.", leaves), tells("", leaves), tells("The stone is in your way."))
	if slices.Contains(applied(turn), "move_player") {
		t.Fatalf("the character walked through the stone: %v", applied(turn))
	}
	turn = f.say("I shout to the giant to throw the boulder.", tells("The boulder hits the ring.", strikes))
	raw, err := json.Marshal(resultOf(t, turn, domain.HarmWallTool))
	f.must(err)
	has(t, string(raw), `"name":"Wall of Stone"`, "takes 200 damage and is destroyed. There is a way through now.")
	if system := f.model.systems[0]; !strings.Contains(system, "Call harm_wall when something damages it") {
		t.Fatalf("the storyteller read:\n%s", system)
	}
	if turn = f.say("I walk to the garden.", tells("You go through the gate.", leaves)); !slices.Contains(applied(turn), "move_player") {
		t.Fatalf("the character is still held: %v", applied(turn))
	}
}
