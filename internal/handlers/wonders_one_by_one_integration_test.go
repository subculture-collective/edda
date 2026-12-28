//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"github.com/google/uuid"
)

// Every wonder that nothing else here uses: what it does, what the storyteller knows of it
// from then on, and how it ends.
func TestIntegrationWondersOneByOne(t *testing.T) {
	tell := func(what, happens string) game.SceneAnswers {
		answers := said(what)
		answers["tells"] = []string{happens}
		return answers
	}
	type use struct {
		id      string
		answers game.SceneAnswers
		want    string
	}
	for _, c := range []struct {
		item, power string
		answers     game.SceneAnswers
		want        string
		live        string // what the storyteller is told while it lasts
		uses        []use
		gone        bool // the one item is used up
	}{
		{"apparatus-of-the-crab", "", said("Lever 1 up"), "Lever 1 up", "Apparatus of the Crab", []use{{"power-levers", said("Lever 4 down"), "Lever 4 down"}, {"power-leave", nil, ""}}, false},
		{"bag-of-devouring", "", tell("A loaf of bread", "The loaf is gone"), "The loaf is gone", "", nil, false},
		{"eversmoking-bottle", "", said("At the gate"), "smoke", "smoke", []use{{"power-close", nil, ""}}, false},
		{"feather-token/bird", "feather-token-bird", said("The guard, to the tower"), "", "The guard, to the tower", []use{{"power-command", said("Back to the gate"), "Back to the gate"}, {"power-dismiss", nil, "disappears"}}, true},
		{"feather-token/fan", "feather-token-fan", said("The Gull"), "", "The Gull", []use{{"power-dismiss", nil, "disappears"}}, true},
		{"feather-token/swan-boat", "feather-token-swan-boat", said("The lake, all of us, north"), "", "The lake", []use{{"power-command", said("South"), "South"}, {"power-dismiss", nil, "disappears"}}, true},
		{"feather-token/tree", "feather-token-tree", said("In the yard"), "an ordinary oak stands there", "", nil, true},
		{"folding-boat", "", said("A Rowboat, on the shore"), "unfolds into the vessel", "A Rowboat, on the shore", []use{{"power-fold", nil, ""}}, false},
		{"horseshoes-of-a-zephyr", "", said("Rosinante"), "Rosinante", "Rosinante", []use{{"power-unshoe", nil, ""}}, false},
		{"marvelous-pigments", "", said("A door, in the wall"), "A door, in the wall", "", nil, false},
		{"universal-solvent", "", said("On the glued lid"), "On the glued lid", "", nil, false},
	} {
		t.Run(c.item, func(t *testing.T) {
			s := storyMagicTable(t, "fighter")
			item := s.holdsWonder(c.item, 0, true)
			power := c.power
			if power == "" {
				power = c.item
			}
			has(t, s.plays(power, item, c.answers), c.want)
			if c.live != "" {
				has(t, s.tells(), c.live)
			}
			for _, u := range c.uses {
				has(t, s.plays(power+":"+u.id, uuid.Nil, u.answers), u.want)
			}
			if live := s.tells(); c.live != "" && strings.Contains(live, c.live) {
				t.Fatal("it lasts: ", live)
			}
			if left := s.number(`SELECT coalesce(sum(quantity),0) FROM items WHERE id=$1`, item); c.gone != (left == 0) {
				t.Fatalf("%d left", left)
			}
		})
	}
}

// The other patches of the robe, one after the other.
func TestIntegrationRobePatchesOneByOne(t *testing.T) {
	s := travelTable(t, "fighter")
	robe := s.holdsWonder("robe-of-useful-items", 0, true)
	s.exec(`UPDATE items SET properties=properties||'{"srd521_parts":{"Mirror patch":1,"Pole patch":1,"Rope patch":1,"Sack patch":1}}' WHERE id=$1`, robe)
	for id, thing := range map[string]string{"mirror": "Mirror", "pole": "Pole", "rope": "Rope", "sack": "Sack"} {
		has(t, s.plays("robe-patch-"+id, robe, nil), "The patch comes off the robe", thing)
		if s.number(`SELECT coalesce(sum(quantity),0) FROM items WHERE player_character_id=$1 AND name=$2`, s.actor, thing) != 1 {
			t.Errorf("no %s", thing)
		}
	}
}
