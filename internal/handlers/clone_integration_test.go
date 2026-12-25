//go:build integration

package handlers_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/internal/tools"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	cloneYoung  = srd521.CloneSpell + ":" + srd521.CloneYounger
	cloneSame   = srd521.CloneSpell + ":" + srd521.CloneSameAge
	cloneWake   = srd521.CloneSpell + ":" + srd521.StoryWake
	cloneGather = srd521.CloneSpell + ":" + srd521.StoryGather

	day = 24 * 60 * 60
)

// cloneTable is a wizard with the components of two castings.
func cloneTable(t *testing.T) sceneTable {
	t.Helper()
	s := travelTable(t, "wizard", srd521.CloneSpell)
	s.exec(`UPDATE items SET quantity=2 WHERE id=ANY($1)`, []uuid.UUID{s.component(srd521.RevivifyDiamondID, srd521.CloneDiamondMinGP), s.component(srd521.SealableVesselID, srd521.CloneVesselMinGP)})
	return s
}

func cloneOf(name string) game.SceneAnswers {
	return game.SceneAnswers{"of": {name}, "what": {"A sealed urn in the crypt"}, "possible": {"yes"}}
}

// clones reads the caster's live clones.
func (s sceneTable) clones() (out []game.StoryMagic) {
	s.t.Helper()
	for _, m := range s.storyMagic() {
		if m.Clone != nil {
			out = append(out, m)
		}
	}
	return out
}

// lists reports a use that the sheet lists.
func (s sceneTable) lists(entry string) bool {
	s.t.Helper()
	id, choice, _ := strings.Cut(entry, ":")
	for _, spell := range s.sheet().Spellcasting.Spells {
		if spell.ID != id {
			continue
		}
		for _, c := range spell.Choices {
			if c.ID == choice {
				return true
			}
		}
	}
	return false
}

// left is how many of the component the caster has.
func (s sceneTable) left(component string) int {
	s.t.Helper()
	return s.number(`SELECT COALESCE(sum(quantity),0) FROM items WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, component)
}

// purse is how many Gold Pieces the caster's one coin record holds.
func (s sceneTable) purse() string {
	s.t.Helper()
	return s.text(`SELECT COALESCE(string_agg(properties->>'srd521_gold',' and '),'') FROM items WHERE player_character_id=$1 AND quantity>0 AND properties ? 'srd521_gold'`, s.actor)
}

// goesTo puts a character in another place.
func (s sceneTable) goesTo(who uuid.UUID, place string) {
	s.t.Helper()
	s.exec(`INSERT INTO locations(campaign_id,name) SELECT $1,$2 WHERE NOT EXISTS (SELECT 1 FROM locations WHERE campaign_id=$1 AND name=$2)`, s.campaign, place)
	s.exec(`UPDATE player_characters SET current_location_id=(SELECT id FROM locations WHERE campaign_id=$2 AND name=$3) WHERE id=$1`, who, s.campaign, place)
}

// dies kills the caster.
func (s sceneTable) dies(secondsAgo int) {
	s.t.Helper()
	s.died("me", "player_characters", "stats", secondsAgo)
}

// A clone of the caster takes 120 days, and their soul goes to it when they die: a
// whole body, with nothing that the old one carried or suffered from.
func TestIntegrationCloneOfTheCaster(t *testing.T) {
	s := cloneTable(t)
	home := s.whereabouts()
	name := s.text(`SELECT name FROM player_characters WHERE id=$1`, s.actor)
	told := outcomes(s.trip(cloneYoung, 8, cloneOf("me")))
	has(t, told, "a clone of "+name, "finished after 120 days", "younger than the creature")
	if s.left(srd521.RevivifyDiamondID) != 1 || s.left(srd521.SealableVesselID) != 1 || s.slotsSpent(8) != 1 {
		t.Fatalf("%d diamonds, %d vessels and %d slots", s.left(srd521.RevivifyDiamondID), s.left(srd521.SealableVesselID), s.slotsSpent(8))
	}
	has(t, s.shownMagic(srd521.CloneSpell), "A sealed urn in the crypt", "of "+name, "finished in 120 days")
	s.mustTell("It is a clone of the character. It is finished in 120 days")
	if s.lists(cloneWake) || s.lists(cloneGather) {
		t.Error("an unfinished clone offers a later use")
	}

	s.passes(120*day - 3600)
	if len(s.clones()) != 1 {
		t.Fatalf("clones %+v", s.clones())
	}
	s.passes(3600 + 60)
	has(t, s.shownMagic(srd521.CloneSpell), "; finished)")
	s.mustTell("It is finished. If somebody disturbs the vessel, call end_magic")
	if s.lists(cloneWake) {
		t.Error("a living caster can go to the clone")
	}

	// They die far away, their life drained, with their purse.
	s.goesTo(s.actor, "The moor")
	whole := s.number(`SELECT max_hp FROM player_characters WHERE id=$1`, s.actor)
	s.trusted(func(tx pgx.Tx, _ *combat.Encounter) error {
		_, err := engine.ReduceHitPointMaximum(t.Context(), tx, s.campaign, s.actor, nil, srd521.HPMaxReduction{ID: uuid.NewString(), Source: srd521.WightSource, Amount: 9})
		return err
	})
	s.exec(`UPDATE player_characters SET stats=stats||'{"srd521_conditions":{"unconscious":true,"prone":true}}'::jsonb WHERE id=$1`, s.actor)
	carried := s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND quantity>0`, s.actor)
	gold := s.purse()
	if gold == "0" || gold == "" {
		t.Fatalf("the purse is %q", gold)
	}
	s.dies(30)
	if !s.lists(cloneWake) || s.lists(cloneGather) {
		t.Error("a dead caster isn't offered their clone")
	}
	s.mustTell("The player lets the soul go to the clone on the character sheet")
	has(t, s.previewIntent(castIntent(srd521.FireBoltSpell, 0)).Reason, "their clone is finished", "/spell clone:wake")

	refuse := cloneOf(s.clones()[0].Cast.String())
	refuse["possible"], refuse["why"] = []string{"no"}, []string{"A demon holds the soul"}
	s.must(s.answer(s.shown(castIntent(cloneWake, 0)).SceneForm, refuse))
	if p := s.previewIntent(castIntent(cloneWake, 0)); p.Available || !strings.Contains(p.Reason, "A demon holds the soul") {
		t.Fatalf("after a no: %+v", p)
	}
	// The storyteller answers the dead as well.
	teller := &sceneTeller{replies: []map[string]any{{"possible": "yes"}}}
	s.must(s.asks(teller, s.shown(castIntent(cloneWake, 0)).SceneForm, game.SceneAnswers{"of": refuse["of"], "what": {"The demon is gone"}}, ""))
	has(t, teller.question(), "Is the soul free and willing to come", "The demon is gone")
	p := s.previewIntent(castIntent(cloneWake, 0))
	if !p.Available || len(p.Costs) != 0 || len(p.Targets) != 1 {
		t.Fatalf("the preview %+v", p)
	}
	has(t, p.Options[0], name+" wakes with all their Hit Points where the vessel stands", "It takes no action")
	told = outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID))))
	has(t, told, name+" wakes in the clone, in ", "none of their equipment", "It lies in The moor with what it carried: ")

	if at := s.whereabouts(); at != home {
		t.Errorf("%s, want %s", at, home)
	}
	if s.number(`SELECT hp FROM player_characters WHERE id=$1`, s.actor) != whole || s.number(`SELECT count(*) FROM player_characters WHERE id=$1 AND (stats ? 'srd521_death' OR stats#>'{srd521_death_saves,dead}'='true'::jsonb OR stats#>'{srd521_conditions,unconscious}'='true'::jsonb)`, s.actor) != 0 {
		t.Error("the new body isn't whole")
	}
	if n := s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND quantity>0 AND properties->>'srd521_id' IS DISTINCT FROM 'sealable-vessel'`, s.actor); n > 1 || s.purse() != "0" {
		t.Errorf("%d items and %s", n, s.purse())
	}
	s.mustTell("lives on in a clone after dying. The old body lies in The moor with what it carried")
	if s.lists(cloneWake) || s.lists(cloneGather) {
		t.Error("the belongings are far away")
	}

	// They walk back to the moor.
	s.goesTo(s.actor, "The moor")
	if !s.lists(cloneGather) {
		t.Fatal("the belongings can't be taken")
	}
	s.must(s.answer(s.shown(castIntent(cloneGather, 0)).SceneForm, game.SceneAnswers{"of": {s.clones()[0].Cast.String()}, "what": {"I dig up the grave"}, "possible": {"yes"}}))
	p = s.previewIntent(castIntent(cloneGather, 0))
	told = outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID))))
	has(t, told, name+" takes back what the old body carried: ")
	if n := s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND quantity>0`, s.actor); n < carried || s.purse() != gold {
		t.Errorf("%d items of %d, and %s of %s", n, carried, s.purse(), gold)
	}
	if len(s.clones()) != 0 {
		t.Errorf("clones %+v", s.clones())
	}
}

// Whoever dies before the clone is finished stays dead.
func TestIntegrationCloneUnfinished(t *testing.T) {
	s := cloneTable(t)
	s.trip(cloneSame, 8, cloneOf("me"))
	s.passes(119 * day)
	s.dies(0)
	s.passes(2 * day)
	if s.lists(cloneWake) {
		t.Error("the clone was finished after the death")
	}
	if why := s.previewIntent(castIntent(srd521.FireBoltSpell, 0)).Reason; strings.Contains(why, "clone") {
		t.Errorf("reason %q", why)
	}
}

// The casting needs both components, and a scroll neither.
func TestIntegrationCloneComponents(t *testing.T) {
	s := cloneTable(t)
	for component, want := range map[string]string{srd521.RevivifyDiamondID: "a diamond you own", srd521.SealableVesselID: "a sealable vessel you own"} {
		s.exec(`UPDATE items SET quantity=0 WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, component)
		if p := s.previewIntent(castIntent(cloneSame, 8)); p.Available || !strings.Contains(p.Reason, want) {
			t.Errorf("without %s: %q", component, p.Reason)
		}
		s.exec(`UPDATE items SET quantity=2 WHERE player_character_id=$1 AND properties->>'srd521_id'=$2`, s.actor, component)
	}
	s.exec(`UPDATE items SET quantity=0 WHERE player_character_id=$1 AND properties->>'srd521_id'=ANY($2)`, s.actor, []string{srd521.RevivifyDiamondID, srd521.SealableVesselID})
	scroll := scrollIntent(cloneSame, s.scrollOf(srd521.CloneSpell, 8))
	s.must(s.answer(s.shown(scroll).SceneForm, cloneOf("Bram")))
	p := s.previewIntent(scroll)
	if !p.Available {
		t.Fatalf("the scroll %+v", p)
	}
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID)))), "a clone of Bram")
	if c := s.clones(); len(c) != 1 || c[0].Clone.Vessel != uuid.Nil || c[0].Clone.Own || c[0].Clone.Character {
		t.Errorf("clones %+v", c)
	}
}

// A creature that the story knows wakes where the vessel stands, and a friend's
// character takes its belongings back.
func TestIntegrationCloneOfOthers(t *testing.T) {
	s := cloneTable(t)
	s.trip(cloneSame, 8, cloneOf("Ash"))
	s.goesTo(s.names["Ash"], "The pier")
	s.exec(`UPDATE npcs SET location_id=(SELECT id FROM locations WHERE campaign_id=$2 AND name='The pier') WHERE id=$1`, s.names["Bram"], s.campaign)
	form := s.shown(castIntent(cloneSame, 8)).SceneForm
	flesh := []string{}
	for _, o := range form.Fields[0].Options {
		if strings.Contains(o.Detail, "1 cubic inch of its flesh") {
			flesh = append(flesh, o.Label)
		}
	}
	if !slices.Equal(flesh, []string{"Bram"}) {
		t.Errorf("elsewhere: %q", flesh)
	}
	s.trip(cloneSame, 8, cloneOf("Bram"))
	if s.left(srd521.RevivifyDiamondID) != 0 || s.left(srd521.SealableVesselID) != 0 {
		t.Error("two castings leave components")
	}
	s.passes(121 * day)
	home := s.whereabouts()
	lamp := s.number(`WITH new AS (INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Ash''s lucky coin','misc','common',1,'{}') RETURNING 1) SELECT count(*) FROM new`, s.campaign, s.names["Ash"])
	if lamp != 1 {
		t.Fatal("no item")
	}

	s.died("Bram", "npcs", "properties", 60)
	s.died("Ash", "player_characters", "stats", 60)
	form = s.shown(castIntent(cloneWake, 0)).SceneForm
	if len(form.Fields[0].Options) != 2 {
		t.Fatalf("the dead: %+v", form.Fields[0].Options)
	}
	for _, name := range []string{"Bram", "Ash"} {
		form = s.shown(castIntent(cloneWake, 0)).SceneForm
		of := ""
		for _, o := range form.Fields[0].Options {
			if o.Label == name {
				of = o.ID
			}
		}
		s.must(s.answer(form, game.SceneAnswers{"of": {of}, "what": {"An arrow"}, "possible": {"yes"}}))
		p := s.previewIntent(castIntent(cloneWake, 0))
		if !p.Available || len(p.Targets) != 1 {
			t.Fatalf("%s: %+v", name, p)
		}
		told := outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID))))
		has(t, told, name+" wakes in the clone, in ", "The empty vessel is yours again")
	}
	if got := s.whereabouts("Bram", "Ash"); got != fmt.Sprintf("%s, Bram%s, Ash%s", home, strings.TrimPrefix(home, "me"), strings.TrimPrefix(home, "me")) {
		t.Errorf("they are %s", got)
	}
	if s.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive AND NOT properties ? 'srd521_death'`, s.names["Bram"]) != 1 || s.characterHP("Ash") != s.number(`SELECT max_hp FROM player_characters WHERE id=$1`, s.names["Ash"]) {
		t.Error("they aren't alive")
	}
	if s.left(srd521.SealableVesselID) != 2 {
		t.Errorf("%d vessels", s.left(srd521.SealableVesselID))
	}
	c := s.clones()
	if len(c) != 1 || c[0].Clone.Left == nil || c[0].Clone.Name != "Ash" {
		t.Fatalf("clones %+v", c)
	}
	s.mustTell("Ash lives on in a clone after dying. The old body lies in The pier")

	// Both of them have to be there.
	s.goesTo(s.actor, "The pier")
	if s.lists(cloneGather) {
		t.Error("Ash isn't here")
	}
	s.goesTo(s.names["Ash"], "The pier")
	s.must(s.answer(s.shown(castIntent(cloneGather, 0)).SceneForm, game.SceneAnswers{"of": {s.clones()[0].Cast.String()}, "what": {"Ash bends down"}, "possible": {"yes"}}))
	p := s.previewIntent(castIntent(cloneGather, 0))
	has(t, outcomes(receiptAs[srd521.CohortCastReceipt](t, s.roll(s.request(p, p.Targets[0].ID)))), "Ash takes back what the old body carried: Ash's lucky coin")
	if s.number(`SELECT count(*) FROM items WHERE player_character_id=$1 AND name='Ash''s lucky coin'`, s.names["Ash"]) != 1 {
		t.Error("the coin is lost")
	}
}

// The clone waits for the end of a fight, and Dispel Magic can't reach it. The
// storyteller ends it when somebody disturbs the vessel.
func TestIntegrationCloneInAFightAndDisturbed(t *testing.T) {
	s := cloneTable(t)
	s.hold(srd521.DispelMagicLow)
	s.trip(cloneSame, 8, cloneOf("Bram"))
	s.passes(121 * day)
	if _, target := s.effect(5, "Clone"); target != nil {
		t.Errorf("Dispel Magic offers %+v", target)
	}
	s.died("Bram", "npcs", "properties", 60)
	form := s.shown(castIntent(cloneWake, 0)).SceneForm
	s.must(s.answer(form, game.SceneAnswers{"of": form.Fields[0].Value, "what": {"An arrow"}, "possible": {"yes"}}))
	s.ambush()
	if s.lists(cloneWake) {
		t.Error("the sheet lists it in a fight")
	}
	if p := s.previewIntent(castIntent(cloneWake, 0)); p.Available {
		t.Errorf("in a fight: %+v", p)
	}
	enc := s.encounter()
	enc.Status = "ended"
	s.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,MAX(turn_number)+1,'Trusted state','meta','',$2 FROM session_logs WHERE campaign_id=$1`,
		s.campaign, []byte(s.encode([]map[string]any{{"Result": map[string]any{"encounter": enc}}})))
	if !s.lists(cloneWake) {
		t.Error("the fight is over")
	}
	if _, err := game.NewStoryService(testPool).EndMagic(t.Context(), s.campaign, s.actor, tools.MagicEnd{Spell: "Clone", Which: "Bram", Reason: "thieves break the urn"}); err != nil {
		t.Fatal(err)
	}
	if len(s.clones()) != 0 || s.lists(cloneWake) {
		t.Errorf("clones %+v", s.clones())
	}
}
