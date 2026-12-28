//go:build integration

package handlers_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// pageTable is a level 20 Warlock with Gift of the Protectors and its Book of Shadows, and
// two people it has met.
func pageTable(t *testing.T, written ...string) sceneTable {
	t.Helper()
	s := storyMagicTable(t, "warlock")
	s.exec(`UPDATE player_characters SET hp=max_hp,stats=jsonb_set(stats,'{srd521,features,invocations}',
 (SELECT jsonb_agg(CASE WHEN i=n THEN to_jsonb($2::text) WHEN i=n-1 THEN to_jsonb($3::text) ELSE v END ORDER BY i) FROM
  (SELECT v,i,COUNT(*) OVER () AS n FROM jsonb_array_elements(stats#>'{srd521,features,invocations}') WITH ORDINALITY AS x(v,i)) y))
 WHERE id=$1`, s.actor, boonTome, srd521.FeatureGiftOfTheProtectors)
	s.meets("Bram", "Mara")
	if len(written) > 0 {
		ids := []string{}
		for _, name := range written {
			ids = append(ids, s.names[name].String())
		}
		s.spend(map[string]any{"book_names": ids})
	}
	return s
}

// pageLines are what the character's menus offer about the page.
func (s sceneTable) pageLines() (out []string) {
	s.t.Helper()
	for _, a := range (&featureTable{spatialFixture: s.spatialFixture, faces: s.faces}).sheet().ClassActions {
		if a.Kind == srd521.WarlockBookAction {
			out = append(out, a.EntryID+" "+a.Label)
		}
	}
	return out
}

// A companion beside the Warlock writes its own name in the Book of Shadows (#1544).
func TestIntegrationCompanionsWriteOnTheProtectorsPage(t *testing.T) {
	s := pageTable(t)
	write := game.ActionIntent{Kind: srd521.WarlockBookAction, EntryID: srd521.BookWrite}
	if lines := s.pageLines(); len(lines) != 1 || !strings.HasPrefix(lines[0], "write ") || !strings.Contains(lines[0], "0 of 3 names written") {
		t.Fatalf("menu: %q", lines)
	}

	// Until the storyteller says who is near, only the Warlock can write, and the owner sees
	// the question.
	if p := s.offered(write); !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != s.actor || p.SceneForm == nil || p.SceneForm.Spell != game.SceneCompany || p.TargetChoice != game.TargetRequired {
		t.Fatalf("alone: %+v", p)
	}
	s.near(30, "Mara")
	if p := s.offered(write); len(p.Targets) != 1 {
		t.Fatalf("across the room: %+v", p.Targets)
	}
	here := game.SceneAnswers{"here": {"Bram", "Mara"}, "distance_feet": {"5"}, s.block("Bram"): {"Wolf"}, s.block("Mara"): {"Wight"}}
	s.must(s.answer(s.form(companySubject), here))
	writers := func() (*game.ActionPreview, map[string]string) {
		p, labels := s.offered(write), map[string]string{}
		for _, target := range p.Targets {
			labels[target.Label] = target.UnavailableReason
		}
		return p, labels
	}
	if _, labels := writers(); !strings.Contains(labels["Mara"], "isn't willing") || !strings.Contains(labels["Bram"], "no language") {
		t.Fatalf("writers: %v", labels)
	}
	here["willing"] = []string{"Bram", "Mara"}
	s.must(s.answer(s.form(companySubject), here))
	p, labels := writers()
	if reason, ok := labels["Mara"]; !ok || reason != "" || !strings.Contains(labels["Bram"], "no language") {
		t.Fatalf("writers: %v", labels)
	}
	for _, id := range []uuid.UUID{uuid.Nil, s.names["Bram"], uuid.New()} {
		if _, err := s.engine().ConfirmAction(t.Context(), s.campaign, s.request(p, id)); !errors.Is(err, engine.ErrActionRefresh) {
			t.Fatalf("writer %s: %v", id, err)
		}
	}
	request := s.request(p, s.names["Mara"])
	s.rollsBack(request, nil, actionStages...)
	request, result := s.races(request)
	s.replays(request, result)
	has(t, result.Narrative, "with your permission Mara's name is written on the page of your Book of Shadows (1 of 3 names)")
	if got := s.savedNames(); !slices.Equal(got, []string{s.names["Mara"].String()}) {
		t.Fatalf("names: %v", got)
	}
	if lines := s.pageLines(); len(lines) != 2 || !strings.Contains(lines[0], "1 of 3") || !strings.Contains(lines[1], "erase Mara's name") {
		t.Fatalf("menu: %q", lines)
	}
	if p := s.offered(write); slices.ContainsFunc(p.Targets, func(target game.ActionTarget) bool { return target.ID == s.names["Mara"] }) {
		t.Fatalf("Mara writes twice: %+v", p.Targets)
	}
	has(t, s.featureTable.act(srd521.WarlockBookAction, srd521.BookWrite, s.actor).Narrative, "your name is written")

	// The Warlock can erase a name whoever and wherever its owner is.
	s.exec(`UPDATE npcs SET alive=false,hp=0,location_id=NULL WHERE id=$1`, s.names["Mara"])
	has(t, s.featureTable.act(srd521.WarlockBookAction, "erase/"+s.names["Mara"].String(), uuid.Nil).Narrative, "you touch Mara's name on the page and erase it (1 of 3 names left)")
}

// A companion whose name is on the page stays at 1 Hit Point, once until the Warlock's Long
// Rest (#1545).
func TestIntegrationProtectorsPageSavesACompanion(t *testing.T) {
	fight := func(t *testing.T, written ...string) sceneTable {
		s := pageTable(t, written...)
		s.befriends(map[string]string{"Mara": "guard"})
		s.against(60, map[string]string{"Bram": "guard"})
		s.sturdy("Bram")
		s.moveTo("Mara", 60, "Bram")
		return s
	}
	falls := func(s sceneTable) string {
		s.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
			e.SetHP(s.names["Mara"], 2)
			_, err := tx.Exec(t.Context(), `UPDATE npcs SET hp=2 WHERE id=$1`, s.names["Mara"])
			return err
		})
		return s.round(15)
	}
	s := fight(t)
	if told := falls(s); s.hp(s.names["Mara"]) != 0 || strings.Contains(told, "Protectors") {
		t.Fatalf("an unnamed companion has %d Hit Points: %s", s.hp(s.names["Mara"]), told)
	}

	s = fight(t, "Mara")
	told := falls(s)
	has(t, told, "Gift of the Protectors: Mara's name is on the page, so it drops to 1 Hit Point instead of 0")
	if s.hp(s.names["Mara"]) != 1 || s.ledger().ProtectorsSpent != 1 {
		t.Fatalf("Mara has %d Hit Points, spent %d: %s", s.hp(s.names["Mara"]), s.ledger().ProtectorsSpent, told)
	}
	for _, a := range s.encounter().Actors {
		if a.ID == s.names["Mara"] && a.HP != 1 {
			t.Fatalf("the fight says %d", a.HP)
		}
	}
	if told := falls(s); s.hp(s.names["Mara"]) != 0 || strings.Contains(told, "Protectors") {
		t.Fatalf("the page worked twice: %d %s", s.hp(s.names["Mara"]), told)
	}
}

// The Warlock's own Fireball can drop a named companion too: what is left of the damage
// kills one outright when it reaches the Hit Point maximum, and otherwise the page is spent
// along with the slot.
func TestIntegrationProtectorsPageAndDamageThatKillsOutright(t *testing.T) {
	for _, tc := range []struct{ max, left int }{{11, 0}, {200, 1}} {
		s := pageTable(t, "Mara")
		s.hold("fireball")
		s.befriends(map[string]string{"Mara": "guard"})
		s.against(60, map[string]string{"Bram": "guard"})
		s.sturdy("Bram")
		s.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
			for i := range e.Actors {
				if e.Actors[i].ID == s.names["Mara"] {
					e.Actors[i].HP, e.Actors[i].MaxHP = 1, tc.max
				}
			}
			_, err := tx.Exec(t.Context(), `UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Mara"])
			return err
		})
		cast := castIntent("fireball", 5)
		s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"inside": {"Mara"}}))
		told := s.confirm(s.request(s.previewIntent(cast), s.actor), 3).Narrative
		if spent := s.ledger().ProtectorsSpent; s.hp(s.names["Mara"]) != tc.left || spent != tc.left || s.ledger().PactSlotsSpent != 1 {
			t.Fatalf("maximum %d: %d Hit Points, spent %d, slots %d: %s", tc.max, s.hp(s.names["Mara"]), spent, s.ledger().PactSlotsSpent, told)
		}
	}
}

// Dark One's Blessing answers an enemy that a companion drops within 10 feet of the Warlock
// (#1497).
func TestIntegrationDarkOnesBlessingFromACompanionsBlow(t *testing.T) {
	for feet, blessed := range map[int]bool{10: true, 15: false} {
		s := storyMagicTable(t, "warlock")
		s.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, s.actor)
		s.meets("Bram", "Cole", "Mara")
		s.befriends(map[string]string{"Mara": "guard"})
		s.against(60, map[string]string{"Bram": "guard", "Cole": "guard"})
		// Bram and Cole may both act before Mara.
		s.sturdy("Mara")
		s.moveTo("Mara", feet, "Bram")
		s.moveTo("Bram", feet, "Mara")
		s.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
			e.SetHP(s.names["Bram"], 1)
			_, err := tx.Exec(t.Context(), `UPDATE npcs SET hp=1 WHERE id=$1`, s.names["Bram"])
			return err
		})
		told := s.round(15)
		if s.hp(s.names["Bram"]) != 0 || strings.Contains(told, "Dark One's Blessing") != blessed {
			t.Fatalf("%d feet: Bram has %d Hit Points: %s", feet, s.hp(s.names["Bram"]), told)
		}
	}
}
