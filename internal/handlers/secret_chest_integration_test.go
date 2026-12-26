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

var chestCast, chestRecall, chestHide = castIntent(srd521.SecretChestSpell, 4), castIntent(srd521.SecretChestSpell+":"+srd521.StoryRecall, 0), castIntent(srd521.SecretChestSpell+":"+srd521.StoryHide, 0)

func itemIDs(items ...uuid.UUID) []string {
	out := make([]string, len(items))
	for i, id := range items {
		out[i] = id.String()
	}
	return out
}

// field is one question of a form.
func field(t *testing.T, form *game.SceneForm, id string) game.SceneField {
	t.Helper()
	for _, f := range form.Fields {
		if f.ID == id {
			return f
		}
	}
	t.Fatalf("no %s in %+v", id, form)
	return game.SceneField{}
}

// What the caster puts in the chest leaves the inventory with it, and comes back with it.
func TestIntegrationSecretChestHoldsItems(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.SecretChestSpell)
	me := s.name()
	rope, chain, torches, sword := s.owns("Silk Rope", "misc", "rope"), s.owns("Iron Chain", "misc", "chain"), s.owns("Torch", "misc", "torch"), s.owns("Old Sword", "weapon", "longsword")
	pack, ring := s.owns("Old Pack", "misc", "backpack"), s.owns("Ring", "misc", "signet-ring")
	s.exec(`UPDATE items SET quantity=10 WHERE id=$1`, torches)
	s.exec(`UPDATE items SET equipped=true WHERE id=$1`, sword)
	s.exec(`UPDATE items SET properties=properties||'{"srd521_attuned":true}' WHERE id=$1`, ring)
	s.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_backpack_contents}',jsonb_build_array($2::text)) WHERE id=$1`, pack, chain)
	who := func(want map[uuid.UUID]string) {
		t.Helper()
		for id, owner := range want {
			if got := s.lies(id); got != owner {
				t.Fatalf("%s has it, want %s", got, owner)
			}
		}
	}

	s.refill()
	s.refused(chestCast, "Choose what you put in the chest, and ask the storyteller whether it can be done.")
	form := s.shown(chestCast).SceneForm
	offered := s.encode(field(t, form, "items").Options)
	for name, id := range map[string]uuid.UUID{"rope": rope, "torches": torches, "pack": pack} {
		if !strings.Contains(offered, id.String()) {
			t.Errorf("%s isn't offered: %s", name, offered)
		}
	}
	for name, id := range map[string]uuid.UUID{"what is in the pack": chain, "a sword in hand": sword, "an attuned ring": ring} {
		if strings.Contains(offered, `"id":"`+id.String()) {
			t.Errorf("%s is offered", name)
		}
	}
	if !form.Needed || !strings.Contains(offered, "Torch ×10") || !strings.Contains(offered, "with Iron Chain in it") || strings.Contains(offered, "chest") || strings.Contains(offered, "Coin") {
		t.Fatalf("offered: %s", offered)
	}
	s.mustRefuse(form, game.SceneAnswers{"possible": {"yes"}}, "Choose at least one thing, or say what else goes into the chest.")
	s.must(s.answer(form, game.SceneAnswers{"items": itemIDs(rope), "what": {"a live hen"}, "possible": {"no"}, "why": {"The hen lives"}}))
	if said := s.ruled(); said != "The GM ruled that this can't go into the chest: “Silk Rope; a live hen”. The hen lives." {
		t.Fatalf("history: %s", said)
	}
	s.refused(chestCast, "The storyteller says that can't be done: The hen lives.")

	// What was chosen has to be there still.
	s.must(s.answer(s.shown(chestCast).SceneForm, game.SceneAnswers{"items": itemIDs(rope, pack, torches), "what": {"a letter"}, "possible": {"yes"}}))
	s.exec(`UPDATE items SET equipped=true WHERE id=$1`, rope)
	s.refused(chestCast, "Choose what you put in the chest")
	s.exec(`UPDATE items SET equipped=false WHERE id=$1`, rope)
	p := s.previewIntent(chestCast)
	has(t, strings.Join(p.Options, " "), "In it: ", "Silk Rope", "Old Pack (with Iron Chain)", "Torch ×10; a letter.", "leaves it until you call the chest back")
	request := s.request(p, s.actor)
	s.rollsBack(request, []int{1}, [2]string{"items", "UPDATE"}, [2]string{"player_characters", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	who(map[uuid.UUID]string{rope: me, chain: me})
	r := receiptAs[srd521.CohortCastReceipt](t, s.roll(request, 99, 99, 1))
	has(t, r.Results[0].Outcome, "Silk Rope", "Old Pack (with Iron Chain)", "go to the Ethereal Plane")
	gone := map[uuid.UUID]string{rope: "nobody", chain: "nobody", torches: "nobody", pack: "nobody", sword: me + ", in hand", ring: me}
	who(gone)
	has(t, s.tells(), "Silk Rope", "a letter", "The chest is on the Ethereal Plane now")

	// It all comes back, and the same things go again unless the player chooses anew.
	has(t, s.follow(srd521.SecretChestSpell+":"+srd521.StoryRecall), "the chest appears within 5 feet of you, with what is in it", "Back in your inventory: ", "Old Pack (with Iron Chain)")
	who(map[uuid.UUID]string{rope: me, chain: me, torches: me, pack: me})
	if in := s.word(`SELECT properties->>'srd521_backpack_contents' FROM items WHERE id=$1`, pack); in != `["`+chain.String()+`"]` {
		t.Fatalf("the pack: %s", in)
	}
	s.exec(`UPDATE items SET quantity=4 WHERE id=$1`, torches)
	s.exec(`UPDATE items SET equipped=true WHERE id=$1`, rope)
	p = s.shown(chestHide)
	if p.SceneForm == nil || p.SceneForm.Needed || !p.Available || len(field(t, p.SceneForm, "items").Value) != 2 {
		t.Fatalf("again: %+v", p)
	}
	has(t, s.follow(srd521.SecretChestSpell+":"+srd521.StoryHide), "goes back to the Ethereal Plane", "Torch ×4", "a letter")
	who(map[uuid.UUID]string{rope: me + ", in hand", chain: "nobody", torches: "nobody", pack: "nobody"})
	s.follow(srd521.SecretChestSpell + ":" + srd521.StoryRecall)
	s.must(s.answer(s.shown(chestHide).SceneForm, game.SceneAnswers{"items": itemIDs(torches), "what": {}, "possible": {"yes"}}))
	if said := s.follow(srd521.SecretChestSpell + ":" + srd521.StoryHide); !strings.Contains(said, "with what is in it: “Torch ×4”") {
		t.Fatalf("anew: %s", said)
	}
	who(map[uuid.UUID]string{chain: me, torches: "nobody", pack: me})

	// A chest that is lost takes its load along.
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_story_magic,0,until}','1') WHERE id=$1`, s.actor)
	has(t, s.follow(srd521.SecretChestSpell+":"+srd521.StoryRecall), "the spell has ended, and the chest stays on the Ethereal Plane with what is in it: “Torch ×4”")
	who(map[uuid.UUID]string{chain: me, torches: "nobody", pack: me})
}

// A chest whose spell ended while it was here just stays.
func TestIntegrationSecretChestEndsAtHand(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.SecretChestSpell)
	s.trip(srd521.SecretChestSpell, 4, words("The seal"), 1)
	s.follow(srd521.SecretChestSpell + ":" + srd521.StoryRecall)
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_story_magic,0,until}','1') WHERE id=$1`, s.actor)
	s.refused(chestHide, "No Secret Chest of yours is there for that.")
	if n := s.number(`SELECT quantity FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, srd521.RareChestID); n != 1 {
		t.Fatalf("%d chests", n)
	}
}

// Instant Summons takes an object out of a chest on the Ethereal Plane, and out of the pack
// that it lies in there.
func TestIntegrationInstantSummonsOutOfASecretChest(t *testing.T) {
	s := travelTable(t, "wizard", srd521.InstantSummonsSpell, srd521.SecretChestSpell)
	s.emptyHands()
	me := s.name()
	chain, rope, pack := s.owns("Iron Chain", "misc", "chain"), s.owns("Silk Rope", "misc", "rope"), s.owns("Old Pack", "misc", "backpack")
	gem := s.marks(chain, 60)
	s.exec(`UPDATE items SET properties=jsonb_set(properties,'{srd521_backpack_contents}',jsonb_build_array($2::text,$3::text)) WHERE id=$1`, pack, chain, rope)
	s.component(srd521.RareChestID, srd521.SecretChestMinGP)
	s.component(srd521.ChestReplicaID, srd521.SecretChestReplicaGP)
	s.trip(srd521.SecretChestSpell, 4, game.SceneAnswers{"items": itemIDs(pack), "possible": {"yes"}}, 1)
	if p := s.shown(crush(gem)); !p.Available || p.SceneForm != nil {
		t.Fatalf("%+v", p)
	}
	if got := s.crushes(gem); got != fmt.Sprintf(returned, "Iron Chain") || !strings.HasPrefix(s.lies(chain), me) {
		t.Fatalf("%s: %s", got, s.lies(chain))
	}
	if in := s.word(`SELECT properties->>'srd521_backpack_contents' FROM items WHERE id=$1`, pack); in != `["`+rope.String()+`"]` {
		t.Fatalf("the pack: %s", in)
	}
	// The story can take it away from there on, and the chest doesn't bring it back.
	_, err := game.NewStoryService(testPool).TakeItem(context.Background(), s.campaign, s.actor, tools.ItemLoss{Name: "Iron Chain", Quantity: 1, Reason: "Sold"})
	s.must(err)
	has(t, s.follow(srd521.SecretChestSpell+":"+srd521.StoryRecall), "Back in your inventory: Old Pack (with Silk Rope)")
	if s.lies(chain) != "nobody" || s.lies(rope) != me {
		t.Fatalf("chain: %s, rope: %s", s.lies(chain), s.lies(rope))
	}
}
