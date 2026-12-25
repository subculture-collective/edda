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

const (
	enlarge       = srd521.EnlargeReduceSpell + ":" + srd521.EnlargeChoice
	reduce        = srd521.EnlargeReduceSpell + ":" + srd521.ReduceChoice
	enlargeObject = srd521.EnlargeReduceSpell + ":" + srd521.EnlargeObject
	reduceObject  = srd521.EnlargeReduceSpell + ":" + srd521.ReduceObject
)

// resizeTable is a level 20 Wizard of Medium size in a fight with a creature that has
// 200 Hit Points.
func resizeTable(t *testing.T, slug string, feet int) sceneTable {
	t.Helper()
	s := shapeTable(t, slug, feet, srd521.EnlargeReduceSpell)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_size}','"medium"') WHERE id=$1`, s.actor)
	s.sturdy("Foe")
	return s
}

// wields puts a new weapon in one hand of the caster, and its Staff in the other.
func (s sceneTable) wields(id, name string) uuid.UUID {
	s.t.Helper()
	item := s.equip(id, name)
	s.exec(`UPDATE items SET equipped=true WHERE player_character_id=$1 AND properties->>'srd521_id' LIKE 'arcane-focus%'`, s.actor)
	return item
}

// resized is how many pieces of an item have the size of its enlarged or reduced owner.
func (s sceneTable) resized(item uuid.UUID) int {
	s.t.Helper()
	return s.number(`SELECT COALESCE((stats#>>ARRAY['srd521_resized_gear','items',$2::text])::int,-1) FROM player_characters WHERE id=$1`, s.actor, item.String())
}

// An unwilling creature makes a Constitution save against Enlarge/Reduce. One that
// shrinks hits for a d4 less, and one that grows is too big to push (#1309).
func TestIntegrationEnlargeReduceOnAFoe(t *testing.T) {
	s := resizeTable(t, "brown-bear", 15)
	p := s.previewIntent(castIntent(reduce, 2))
	if !p.Available || !slices.ContainsFunc(p.Targets, func(o game.ActionTarget) bool { return o.ID == s.names["Foe"] }) {
		t.Fatalf("%+v", p)
	}
	has(t, s.takesHold(castIntent(reduce, 2), "Foe", 20), "Foe: succeeds on the Constitution save; Reduce has no effect")
	if s.concentrationOf() != nil || s.slotsSpent(2) != 1 {
		t.Fatalf("%+v, %d slots", s.concentrationOf(), s.slotsSpent(2))
	}
	s.misses()
	has(t, s.takesHold(castIntent(reduce, 2), "Foe", 1), "Foe: fails the Constitution save and shrinks to Medium, with everything it wears and carries")
	if c := s.concentrationOf(); c == nil || c.Choice != srd521.ReduceChoice || !slices.Equal(c.RecipientIDs, []string{s.names["Foe"].String()}) || c.ExpiresAt-c.StartedAt != 60 {
		t.Fatalf("%+v", c)
	}
	s.mustTell("creatures that Enlarge/Reduce has changed, with everything they wear and carry: Foe, reduced to half its height")
	hp := s.myHP()
	told := s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 15).Narrative
	has(t, told, "Reduce subtracts 4 (1d4) from the damage")
	if s.myHP() >= hp {
		t.Fatal(told)
	}
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if strings.Contains(s.tells(), "Enlarge/Reduce") {
		t.Fatal(s.tells())
	}

	push := game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedShovePush}
	if p := s.previewIntent(push); !p.Available {
		t.Fatalf("a Large bear can be pushed: %s", p.Reason)
	}
	has(t, s.takesHold(castIntent(enlarge, 2), "Foe", 1), "Foe: fails the Constitution save and grows to Huge")
	s.misses()
	s.refused(push, "more than one size larger than you")
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	has(t, s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 15).Narrative, "Enlarge adds 4 (1d4) to the damage")
}

// A grown creature has Advantage on the Strength save against a push (#1309).
func TestIntegrationEnlargedFoeStandsFirm(t *testing.T) {
	s := resizeTable(t, "skeleton", 5)
	has(t, s.takesHold(castIntent(enlarge, 2), "Foe", 1), "Foe: fails the Constitution save and grows to Large")
	s.misses()
	push := func(faces ...int) *srd521.UnarmedReceipt {
		r := receiptAs[srd521.UnarmedReceipt](t, s.featureTable.act(combat.EncounterUnarmed, srd521.UnarmedShovePush, s.names["Foe"], faces...))
		return &r
	}
	r := push(2, 19)
	if r.Save == nil || r.Save.Ability != "strength" || r.Save.Mode != "advantage" || !slices.Equal(r.Save.AdvantageFrom, []string{"Enlarge"}) || !slices.Equal(r.Save.Dice, []int{2, 19}) || s.feet("Foe") != 5 {
		t.Fatalf("%+v, %d feet", r.Save, s.feet("Foe"))
	}
}

// A Shove and a Grapple need both sizes: the character's is on its record, and a creature
// that its stat block lets be Medium or Small counts as Medium.
func TestIntegrationShoveAndGrappleARuledFoe(t *testing.T) {
	s := resizeTable(t, "bandit", 5)
	unarmed := func(entry string, faces ...int) srd521.UnarmedReceipt {
		return receiptAs[srd521.UnarmedReceipt](t, s.featureTable.act(combat.EncounterUnarmed, entry, s.names["Foe"], faces...))
	}
	if r := unarmed(srd521.UnarmedGrapple, 2); !r.Applied || !s.actor2(s.names["Foe"]).Has(srd521.ConditionGrappled) {
		t.Fatalf("%+v", r)
	}
	s.misses()
	if r := unarmed(srd521.UnarmedShoveProne, 2); !r.Applied || !s.actor2(s.names["Foe"]).IsProne() {
		t.Fatalf("%+v", r)
	}
}

// What the caster carries grows with it. A weapon it throws, and one it finds later,
// has its own size (#1309).
func TestIntegrationEnlargeAndTheCastersGear(t *testing.T) {
	s := resizeTable(t, "brown-bear", 15)
	dagger := s.wields("dagger", "Dagger")
	s.exec(`UPDATE items SET quantity=2 WHERE id=$1`, dagger)
	has(t, s.takesHold(castIntent(enlarge, 2), "New Wizard (self)"), "New Wizard: grows to Large, with everything it wears and carries")
	if s.sheet().Size != "large" || s.resized(dagger) != 2 {
		t.Fatalf("%s, %d daggers", s.sheet().Size, s.resized(dagger))
	}
	s.misses()
	p := s.previewIntent(attackIntent(dagger, "throw"))
	has(t, strings.Join(p.Options, " "), "Enlarge: a weapon or Unarmed Strike hit deals an extra 1d4 damage.")
	hit := receiptAs[srd521.AttackReceipt](t, s.roll(s.request(p, s.names["Foe"]), 15, 15, 3, 2))
	if hit.Outcome != "hit" || hit.Enlarge == nil || hit.Enlarge.Damage != 2 {
		t.Fatalf("%+v, extra %+v", hit, hit.Enlarge)
	}
	s.misses()

	mace := s.wields("mace", "Mace")
	p = s.previewIntent(attackIntent(mace))
	has(t, strings.Join(p.Options, " "), "This weapon didn't change size with you, so Enlarge/Reduce leaves its damage alone.")
	hit = receiptAs[srd521.AttackReceipt](t, s.roll(s.request(p, s.names["Foe"]), 15, 3))
	if hit.Outcome != "hit" || hit.Enlarge != nil {
		t.Fatalf("%+v, extra %+v", hit, hit.Enlarge)
	}
	s.misses()

	// The fight ends, and the thrown Dagger comes back with its own size.
	s.exec(`UPDATE items SET equipped=(id=$2) WHERE player_character_id=$1`, s.actor, dagger)
	s.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Foe"])
	r := s.confirm(s.request(s.previewIntent(attackIntent(dagger)), s.names["Foe"]), 19)
	has(t, r.Narrative, "You pick up your thrown weapons")
	if s.encounter().Status == "active" || s.resized(dagger) != 1 {
		t.Fatalf("%d of 2 daggers are large", s.resized(dagger))
	}
}

// Outside a fight the spell takes hold of whoever the storyteller says is near. A
// willing creature doesn't save (#1309).
func TestIntegrationEnlargeReduceOutsideAFight(t *testing.T) {
	s := travelTable(t, "wizard", srd521.EnlargeReduceSpell)
	s.meets("Rex")
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bram", "Rex"}, "willing": {"Bram"}, "distance_feet": {"20"}, s.block("Bram"): {"Wight"}, s.block("Rex"): {"Wolf"}}))
	has(t, s.takesHold(castIntent(enlarge, 2), "Bram"), "Bram: grows to Large, with everything it wears and carries, for up to 1 minute while you concentrate")
	s.mustTell("Bram, enlarged to twice its height")
	has(t, s.takesHold(castIntent(reduce, 2), "Rex", 1), "Rex: fails the Constitution save and shrinks to ")
	s.mustTell("Rex, reduced to half its height")
	if strings.Contains(s.tells(), "Bram, enlarged") {
		t.Fatal(s.tells())
	}
	s.must(s.answer(s.form(companySubject), game.SceneAnswers{"here": {"Bram"}, "willing": {"Bram"}, "distance_feet": {"35"}, s.block("Bram"): {"Wight"}}))
	if s.offers(enlarge, 2, "Bram") {
		t.Fatal("35 feet is too far")
	}
}

// The storyteller says whether an object can change size, in a fight and outside one,
// and plays what it does (#1309).
func TestIntegrationEnlargeReduceOnAnObject(t *testing.T) {
	s := travelTable(t, "wizard", srd521.EnlargeReduceSpell)
	s.refused(castIntent(enlargeObject, 2), "")
	has(t, s.wall(enlargeObject, 2, game.SceneAnswers{"what": {"The stone door"}, "tells": {"It fills the whole arch"}}), "The stone door")
	if c := s.concentrationOf(); c == nil || c.Choice != srd521.EnlargeObject || len(c.RecipientIDs) != 0 {
		t.Fatalf("%+v", c)
	}
	s.mustTell("The stone door")
	s.enlists(30, "Bram")
	has(t, s.wall(reduceObject, 2, game.SceneAnswers{"what": {"The rope bridge"}, "tells": {"It no longer reaches the other side"}}), "The rope bridge")
	s.mustTell("one size smaller")
	if strings.Contains(s.tells(), "The stone door") {
		t.Fatal(s.tells())
	}
	s.featureTable.act(srd521.EndConcentration, "", uuid.Nil)
	if strings.Contains(s.tells(), "The rope bridge") {
		t.Fatal(s.tells())
	}
}

// A Zombie that Finger of Death raised is a creature on the caster's side: it grows
// without a save, and its Slam deals a d4 more (#1309).
func TestIntegrationEnlargeOnAnAlly(t *testing.T) {
	s := travelTable(t, "wizard", srd521.EnlargeReduceSpell, fingerOfDeath)
	s.meets("Rex")
	s.against(20, map[string]string{"Bram": srd521.FoePriestAcolyte, "Rex": "brown-bear"})
	s.sturdy("Rex")
	s.takesHold(castIntent(fingerOfDeath, 7), "Bram", 1, 1, 1, 1, 1, 1, 1, 1)
	s.passesTurn()
	s.named("Bram (Zombie)")
	s.featureTable.act(combat.EncounterCommandUndead, fingerOfDeath+":attack", uuid.Nil)
	has(t, s.takesHold(castIntent(enlarge, 2), "Bram (Zombie)"), "Bram (Zombie): grows to Large")
	s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
	has(t, s.confirm(s.request(s.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 15).Narrative, "Bram (Zombie) attacks Rex: Slam: hit", "Enlarge adds 4 (1d4) to the damage")
}
