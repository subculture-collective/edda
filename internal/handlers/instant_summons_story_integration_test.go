//go:build integration

package handlers_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
)

// owns gives the caster one item of the equipment table.
func (s sceneTable) owns(name, kind, slug string) uuid.UUID {
	s.t.Helper()
	var id uuid.UUID
	s.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,$3,$4,'common',1,jsonb_build_object('srd521_id',$5::text)) RETURNING id`, s.campaign, s.actor, name, kind, slug).Scan(&id))
	return id
}

// marks casts Instant Summons on an object with a new sapphire, and returns the sapphire.
func (s sceneTable) marks(object uuid.UUID, inches int) uuid.UUID {
	s.t.Helper()
	s.component(srd521.InstantSummonsSapphireID, 1000)
	s.must(s.answer(s.shown(castIntent(srd521.InstantSummonsSpell, 6)).SceneForm, game.SceneAnswers{"object": {object.String()}, "inches": {fmt.Sprint(inches)}}))
	s.trip(srd521.InstantSummonsSpell, 6, nil)
	return uuid.MustParse(s.word(`SELECT id::text FROM items WHERE campaign_id=$1 AND properties#>>'{srd521_instant_summons_sapphire,object_id}'=$2 LIMIT 1`, s.campaign, object.String()))
}

func crush(gem uuid.UUID) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.ItemUse, EntryID: gem.String() + game.InstantSummonsCrushSuffix}
}

// crushes breaks a sapphire and says what came of it.
func (s sceneTable) crushes(gem uuid.UUID) string {
	s.t.Helper()
	r := receiptAs[srd521.ItemReceipt](s.t, s.roll(s.request(s.shown(crush(gem)), uuid.Nil)))
	if n := s.number(`SELECT count(*)::int FROM items WHERE campaign_id=$1 AND id=$2`, s.campaign, gem); n != 0 {
		s.t.Fatal("the sapphire is whole")
	}
	return r.Reason
}

// lies says who has an object and whether it is in hand.
func (s sceneTable) lies(object uuid.UUID) string {
	return s.word(`SELECT COALESCE(p.name,'nobody')||CASE WHEN i.equipped THEN ', in hand' ELSE '' END||CASE WHEN i.properties ? 'srd521_instant_summons_marks' THEN ', marked' ELSE '' END FROM items i LEFT JOIN player_characters p ON p.id=i.player_character_id WHERE i.campaign_id=$1 AND i.id=$2`, s.campaign, object)
}

func summonsTable(t *testing.T) sceneTable {
	s := travelTable(t, "wizard", srd521.InstantSummonsSpell)
	s.emptyHands()
	return s
}

const returned = "You speak the name of the %[1]s and crush the sapphire. The %[1]s appears in your hand, and the spell ends."

// The casting asks which object it marks, and the storyteller says how long that is.
func TestIntegrationInstantSummonsMarksInTheStory(t *testing.T) {
	s := summonsTable(t)
	cast := castIntent(srd521.InstantSummonsSpell, 6)
	dagger, ladder := s.owns("Moon Dagger", "weapon", "dagger"), s.owns("Tall Pole", "misc", "pole")
	s.refused(cast, "Instant Summons needs a sapphire worth 1,000+ GP that isn't linked to an object yet.")
	s.component(srd521.InstantSummonsSapphireID, 1000)
	s.refused(cast, "Choose which object of yours to mark, at most 10 pounds, and ask the storyteller how long it is.")
	form := s.shown(cast).SceneForm
	if !form.Needed || !form.Fields[0].Player || len(form.Fields) != 2 {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"object": {ladder.String()}, "inches": {"120"}}))
	if said := s.ruled(); said != "The GM ruled that the longest dimension of the Tall Pole is 120 inches." {
		t.Fatalf("history: %s", said)
	}
	s.refused(cast, "The Tall Pole is 120 inches long. Instant Summons marks only an object whose longest dimension is 6 feet or less.")
	s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"object": {dagger.String()}, "inches": {"12"}}))
	p := s.previewIntent(cast)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != dagger {
		t.Fatalf("%+v", p)
	}
	before := s.clock()
	has(t, outcomes(s.trip(srd521.InstantSummonsSpell, 6, nil)), "carries an Invisible mark now", "crush the sapphire")
	if s.clock()-before != 60 || s.lies(dagger) != s.name()+", marked" {
		t.Fatalf("%d seconds, %s", s.clock()-before, s.lies(dagger))
	}
	// Each casting asks again, and needs a sapphire of its own.
	s.refused(cast, "isn't linked to an object yet")
}

// Crushing the sapphire brings the object back from a pack, from the ground of a fight and
// from wherever the story left it.
func TestIntegrationInstantSummonsRecall(t *testing.T) {
	s := summonsTable(t)
	me := s.name()
	dagger, chain := s.owns("Moon Dagger", "weapon", "dagger"), s.owns("Iron Chain", "misc", "chain")
	pack := s.owns("Old Pack", "misc", "backpack")
	gem := s.marks(dagger, 12)
	s.refused(crush(uuid.New()), "Choose a sapphire of yours that Instant Summons linked to an object.")
	s.exec(`UPDATE items SET equipped=true WHERE id=$1`, dagger)
	s.refused(crush(gem), "You hold or wear the Moon Dagger already.")

	// In a pack.
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, dagger)
	s.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_backpack_contents}',jsonb_build_array($2::text,$3::text)) WHERE id=$1`, pack, dagger, chain)
	if p := s.shown(crush(gem)); !p.Available || p.SceneForm != nil {
		t.Fatalf("%+v", p)
	}
	if got := s.crushes(gem); got != fmt.Sprintf(returned, "Moon Dagger") || s.lies(dagger) != me+", in hand" {
		t.Fatalf("%s: %s", got, s.lies(dagger))
	}
	if left := s.word(`SELECT properties->>'srd521_backpack_contents' FROM items WHERE id=$1`, pack); left != `["`+chain.String()+`"]` {
		t.Fatalf("still in the pack: %s", left)
	}
	if said := s.word(`SELECT llm_response FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, s.campaign); !strings.Contains(said, "The Moon Dagger appears in your hand") {
		t.Fatalf("the story doesn't know: %s", said)
	}

	// Taken away in the story, and lying around somewhere.
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, dagger)
	s.exec(`UPDATE items SET properties=properties-'srd521_backpack_contents' WHERE id=$1`, pack)
	gem = s.marks(dagger, 12)
	take := func(name string) {
		t.Helper()
		_, err := game.NewStoryService(testPool).TakeItem(context.Background(), s.campaign, s.actor, tools.ItemLoss{Name: name, Quantity: 1, Reason: "Dropped in the river"})
		s.must(err)
	}
	take("Moon Dagger")
	if s.lies(dagger) != "nobody, marked" {
		t.Fatal(s.lies(dagger))
	}
	s.refused(crush(gem), "The Moon Dagger isn't among your things. Ask the storyteller whether another creature has it.")
	form := s.shown(crush(gem)).SceneForm
	if !form.Needed || form.Item != gem || len(form.Fields) != 3 {
		t.Fatalf("%+v", form)
	}
	s.must(s.answer(form, game.SceneAnswers{"held": {"no"}}))
	if said := s.ruled(); said != "The GM ruled on who has the Moon Dagger." {
		t.Fatalf("history: %s", said)
	}
	if got := s.crushes(gem); got != fmt.Sprintf(returned, "Moon Dagger") || s.lies(dagger) != me+", in hand" {
		t.Fatalf("%s: %s", got, s.lies(dagger))
	}

	// Two sapphires can name one object. Each has its own mark.
	first, second := s.marks(chain, 60), s.marks(chain, 60)
	if first == second {
		second = uuid.MustParse(s.word(`SELECT id::text FROM items WHERE campaign_id=$1 AND properties ? 'srd521_instant_summons_sapphire' AND id<>$2`, s.campaign, first))
	}
	take("Iron Chain")
	answer := game.SceneAnswers{"held": {"yes"}, "who": {"The ferryman"}, "where": {"His hut by the river"}}
	s.must(s.answer(s.shown(crush(first)).SceneForm, answer))
	p := s.shown(crush(first))
	if shown := s.encode(p); !p.Available || strings.Contains(shown, "ferryman") || strings.Contains(shown, "hut") {
		t.Fatalf("the preview tells: %s", shown)
	}
	if got := s.crushes(first); got != "You speak the name of the Iron Chain and crush the sapphire. It doesn't come: The ferryman has it, at His hut by the river. The spell ends." || s.lies(chain) != "nobody, marked" {
		t.Fatalf("%s: %s", got, s.lies(chain))
	}
	if said := s.word(`SELECT llm_response FROM session_logs WHERE campaign_id=$1 ORDER BY turn_number DESC LIMIT 1`, s.campaign); strings.Contains(said, "ferryman") {
		t.Fatalf("history: %s", said)
	}
	// The next sapphire asks anew.
	s.refused(crush(second), "Ask the storyteller")
	s.must(s.answer(s.shown(crush(second)).SceneForm, game.SceneAnswers{"held": {"no"}}))
	s.later(3600)
	s.refused(crush(second), "Ask the storyteller")
}

// An animal carries its load, and a cart doesn't.
func TestIntegrationInstantSummonsFromCargo(t *testing.T) {
	s := summonsTable(t)
	chain := s.owns("Iron Chain", "misc", "chain")
	load := func(kind, name, row string) {
		t.Helper()
		s.exec(`DELETE FROM srd521_transports WHERE campaign_id=$1`, s.campaign)
		s.exec(`INSERT INTO srd521_transports(campaign_id,character_id,kind,identity,row_id,state) VALUES($1,$2,$3,$4,$5,jsonb_build_object('arrangement',jsonb_build_object('cargo',jsonb_build_array(jsonb_build_object('item_id',$6::text,'name','Iron Chain','quantity',1,'weight',jsonb_build_object('numerator',10,'denominator',1))),'total',jsonb_build_object('numerator',210,'denominator',1),'limit_pounds',500)))`, s.campaign, s.actor, kind, name, row, chain)
	}
	gem := s.marks(chain, 60)
	load(srd521.TransportAnimal, "Brownie", "mule")
	if got := s.crushes(gem); !strings.Contains(got, "It doesn't come: Brownie (Mule) has it, at ") {
		t.Fatal(got)
	}
	gem = s.marks(chain, 60)
	load(srd521.TransportDrawnVehicle, "Old cart", "cart")
	if got := s.crushes(gem); got != fmt.Sprintf(returned, "Iron Chain") {
		t.Fatal(got)
	}
	if left := s.word(`SELECT state::text FROM srd521_transports WHERE campaign_id=$1`, s.campaign); strings.Contains(left, "Chain") {
		t.Fatalf("still loaded: %s", left)
	}
}

// In a fight crushing the sapphire takes the Magic action, and a free hand.
func TestIntegrationInstantSummonsInAFight(t *testing.T) {
	s := summonsTable(t)
	me := s.name()
	dagger := s.owns("Moon Dagger", "weapon", "dagger")
	gem := s.marks(dagger, 12)
	other := s.owns("Dagger", "weapon", "dagger")
	s.exec(`UPDATE items SET equipped=true,properties=properties||'{"srd521_thrown":1}' WHERE id=$1`, dagger)
	s.ambush()
	third := s.owns("Third Dagger", "weapon", "dagger")
	s.exec(`UPDATE items SET equipped=true WHERE id=ANY($1)`, []uuid.UUID{other, third})
	s.refused(crush(gem), "A free hand is required to crush the sapphire.")
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, third)
	if got := s.crushes(gem); got != fmt.Sprintf(returned, "Moon Dagger") || s.lies(dagger) != me+", in hand" {
		t.Fatalf("%s: %s", got, s.lies(dagger))
	}
	if n := s.number(`SELECT COALESCE((properties->>'srd521_thrown')::int,0) FROM items WHERE id=$1`, dagger); n != 0 || s.encounter().Budget.Action {
		t.Fatalf("%d thrown, action %v", n, s.encounter().Budget.Action)
	}
}

// The storyteller answers for itself who has the object.
func TestIntegrationInstantSummonsAskedOfTheStoryteller(t *testing.T) {
	s := summonsTable(t)
	chain := s.owns("Iron Chain", "misc", "chain")
	gem := s.marks(chain, 60)
	s.exec(`UPDATE items SET player_character_id=NULL WHERE id=$1`, chain)
	teller := &sceneTeller{replies: []map[string]any{{"held": "yes", "who": "Vess the fence", "where": "The Salt Market"}}}
	s.must(s.asks(teller, s.shown(crush(gem)).SceneForm, game.SceneAnswers{}, ""))
	has(t, teller.question(), "Does another creature hold or carry the Iron Chain now?", "even from another plane")
	if said := s.ruled(); said != "The storyteller ruled on who has the Iron Chain." {
		t.Fatalf("history: %s", said)
	}
	has(t, s.crushes(gem), "Vess the fence has it, at The Salt Market.")
}
