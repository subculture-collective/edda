//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// answers is the storyteller's answer to a spell that only looks around.
func answers(what string) game.SceneAnswers { return game.SceneAnswers{"tells": {what}} }

// The mind that goes to another plane can break. The storyteller's answer stays a secret
// until the spell gets through.
func TestIntegrationToldContactOtherPlane(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.ContactOtherPlaneSpell)
	cast := castIntent(srd521.ContactOtherPlaneSpell, 5)
	ask := game.SceneAnswers{"what": {"The spirit of Ilse: who took the crown?"}, "tells": {"Brother"}}
	s.must(s.answer(s.shown(cast).SceneForm, ask))
	has(t, s.ruled(), "The GM ruled on your Contact Other Plane: “The spirit of Ilse: who took the crown?”.")
	if body := s.characterBody(); strings.Contains(body, "Brother") {
		t.Fatalf("the answer shows before the casting: %s", body)
	}
	form := s.shown(cast).SceneForm
	if form == nil || form.Needed || len(field(t, form, "tells").Value) != 0 {
		t.Fatalf("form: %+v", form)
	}

	p := s.previewIntent(cast)
	request := s.request(p, p.Targets[0].ID)
	s.rollsBack(request, []int{1, 1, 1, 1, 1, 1, 1}, actionStages...)
	hp := s.myHP()
	receipt := receiptAs[srd521.CohortCastReceipt](t, s.featureTable.roll(request, 1, 1, 1, 1, 1, 1, 1))
	said := outcomes(receipt)
	has(t, said, "fails on an Intelligence saving throw (", "against DC 15", "takes 6 Psychic damage", "You are Incapacitated until you finish a Long Rest or Greater Restoration ends it")
	if strings.Contains(said, "Brother") || s.myHP() != hp-6 || receipt.SlotsAfter != receipt.SlotsBefore-1 || receipt.TimeAfter-receipt.TimeBefore != 60 {
		t.Fatalf("Hit Points %d, before %d; receipt %+v", s.myHP(), hp, receipt)
	}
	s.refused(castIntent(srd521.ContactOtherPlaneSpell, 6), "Incapacitated")

	// A Warlock's own patron always answers, once between Long Rests.
	f := newWarlockTable(t, 9, map[string]any{}, "eldritch-blast")
	w := sceneTable{ruledTable: ruledTable{featureTable: f}, class: "warlock", names: map[string]uuid.UUID{"me": f.actor}}
	patron := srd521.ContactOtherPlaneSpell + ":" + srd521.ContactPatronChoice
	form = w.shown(castIntent(patron, 0)).SceneForm
	if form == nil || field(t, form, "what").Label != "Up to five questions for your patron" {
		t.Fatalf("form: %+v", form)
	}
	has(t, w.told(patron, 0, game.SceneAnswers{"what": {"Is the gate open?"}, "tells": {"Yes"}}, 1), "The answer: “Yes”")
	if w.ledger().ContactPatronSpent != 1 {
		t.Fatalf("%+v", w.ledger())
	}
	w.refused(castIntent(patron, 0), "Long Rest")
}

// Whom the caster wants to see can resist, and what the caster knows and has of them counts.
func TestIntegrationToldScrying(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.ScryingSpell)
	cast := castIntent(srd521.ScryingSpell, 5)
	see := func(who, known, tie, save string) game.SceneAnswers {
		return with(who, map[string]string{"known": known, "tie": tie, "save": save, "tells": "She sits by a fire."})
	}
	s.must(s.answer(s.shown(cast).SceneForm, see("Ilse", "extensive", "body-part", "3")))
	s.refused(cast, "1,000")
	s.component(srd521.ScryingFocusID, 1000)

	// 12 and 3 are too few with a lock of hair of an old friend.
	has(t, s.told(srd521.ScryingSpell, 5, nil, 12), "“Ilse”. The answer: “She sits by a fire.”")
	has(t, s.shownMagic(srd521.ScryingSpell), "10 minutes left")
	s.mustTell("Ilse")
	has(t, s.told(srd521.ScryingSpell+":"+srd521.ScryingObserve, 0, answers("She sleeps."), 3), "“Ilse”. The answer: “She sleeps.”")

	// 12 and 3 and 5 are enough for a stranger.
	s.refill()
	receipt := s.told(srd521.ScryingSpell, 5, see("Bram", "secondhand", "none", "3"), 12)
	has(t, receipt, "“Bram”. The creature succeeds on its Wisdom saving throw.", "you can't use this spell on it again for 24 hours")
	if strings.Contains(receipt, "fire") || s.shownMagic(srd521.ScryingSpell) != "" || s.concentrationOf() != nil {
		t.Fatalf("%s; sheet %q, concentrating on %+v", receipt, s.shownMagic(srd521.ScryingSpell), s.concentrationOf())
	}
	s.refill()
	has(t, s.shown(cast).SceneForm.Help, "Within the last 24 hours these resisted the spell: “Bram”.")
	s.must(s.answer(s.shown(cast).SceneForm, see("bram", "firsthand", "possession", "3")))
	s.refused(cast, "“Bram” resisted your Scrying. You can't use the spell on it for 24 hours more.")
	s.passes(day)
	s.refill()
	has(t, s.told(srd521.ScryingSpell, 5, see("bram", "firsthand", "possession", "3"), 12), "“bram”. The answer:")

	// Only casting it shows that nothing is there to see.
	s.refill()
	s.must(s.answer(s.shown(cast).SceneForm, game.SceneAnswers{"what": {"The dead king"}, "possible": {"no"}}))
	has(t, s.told(srd521.ScryingSpell, 5, nil, 12), "“The dead king”. No sensor appears, and the caster sees nothing")
	if s.shownMagic(srd521.ScryingSpell) != "" || s.concentrationOf() != nil {
		t.Fatalf("sheet %q, concentrating on %+v", s.shownMagic(srd521.ScryingSpell), s.concentrationOf())
	}
}

// Detect Thoughts first senses or reads, and probes deeper the turn after that.
func TestIntegrationToldDetectThoughts(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.DetectThoughtsSpell)
	read, again, probe, sense := srd521.DetectThoughtsSpell+":"+srd521.CohortReadThoughts, srd521.DetectThoughtsSpell+":"+srd521.CohortReadThoughtsAgain, srd521.DetectThoughtsSpell+":"+srd521.CohortProbeThoughts, srd521.DetectThoughtsSpell+":"+srd521.CohortSense
	guard := with("The guard", map[string]string{"tells": "He wants to go home."})
	deeper := func(save string, more map[string]string) game.SceneAnswers {
		out := with("", more)
		delete(out, "what")
		delete(out, "possible")
		out["save"], out["tells"] = []string{save}, []string{"He stole the key."}
		if out["resists"] == nil {
			out["resists"] = []string{"no"}
		}
		return out
	}

	s.told(srd521.DetectThoughtsSpell, 2, answers("One mind."), 3)
	s.refused(castIntent(probe, 0), "Read a mind first.")
	if form := s.shown(castIntent(probe, 0)).SceneForm; form != nil {
		t.Fatalf("a probe of no mind is asked about: %+v", form)
	}
	has(t, s.told(again, 0, guard, 3), "He wants to go home.")
	form := s.shown(castIntent(probe, 0)).SceneForm
	has(t, form.Help, "Your character probes the mind of “The guard”.")
	has(t, s.told(probe, 0, deeper("-1", nil), 5), "“The guard”. The creature fails its Wisdom saving throw.", "He stole the key.", "It knows that you are in its mind")
	s.mustTell("That creature knows that somebody is in its mind")
	s.refused(castIntent(probe, 0), "Read a mind first.")
	has(t, s.told(sense, 0, answers("Two minds."), 3), "Two minds.")
	if said := s.tells(); strings.Contains(said, "somebody is in its mind") || strings.Contains(said, "The guard") {
		t.Fatalf("the caster still reads the guard: %s", said)
	}

	// It fights back, or it resists, and the spell is over.
	s.told(again, 0, guard, 3)
	has(t, s.told(probe, 0, deeper("-5", map[string]string{"resists": "yes", "arcana": "20"}), 5), "fails its Wisdom saving throw", "throws you out with an Intelligence (Arcana) check. The spell ends")
	if s.shownMagic(srd521.DetectThoughtsSpell) != "" || s.concentrationOf() != nil {
		t.Fatalf("sheet %q, concentrating on %+v", s.shownMagic(srd521.DetectThoughtsSpell), s.concentrationOf())
	}

	// In a fight every step takes a Magic action, and the probe comes on the next turn.
	s.meets("Bones")
	s.against(60, map[string]string{"Bones": "zombie"})
	s.healthy("Bones")
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)
	s.refill()
	has(t, s.told(read, 2, guard, 3), "He wants to go home.")
	if b := s.encounter().Budget; b.Action {
		t.Fatalf("the casting took no action: %+v", b)
	}
	s.refused(castIntent(probe, 0), "Read a mind first.")
	s.passesTurn()
	p := s.shown(castIntent(probe, 0))
	if !containsCost(p.Costs, "magic-action", 1) {
		t.Fatalf("costs: %+v", p.Costs)
	}
	has(t, s.told(probe, 0, deeper("20", nil), 10), "“The guard”. The creature succeeds on its Wisdom saving throw. It knows that you probed its mind, and the spell ends")
	if s.encounter().Budget.Action || s.shownMagic(srd521.DetectThoughtsSpell) != "" || s.concentrationOf() != nil {
		t.Fatalf("%+v; sheet %q, concentrating on %+v", s.encounter().Budget, s.shownMagic(srd521.DetectThoughtsSpell), s.concentrationOf())
	}
}

// Cast on the same target every day for 30 days, Arcanist's Magic Aura stays.
func TestIntegrationToldMagicAura(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.MagicAuraSpell)
	entry := srd521.MagicAuraSpell + ":" + srd521.FalseAuraNonmagical
	s.refused(castIntent(srd521.MagicAuraSpell, 2), "Choose what the creature or the object that you touch should seem to be.")
	s.told(entry, 2, words("The amulet"), 3)
	form := s.shown(castIntent(entry, 2)).SceneForm
	same := field(t, form, "area")
	if !same.Player || len(same.Options) != 2 || same.Value[0] != "new" {
		t.Fatalf("which target: %+v", same)
	}
	has(t, same.Options[1].Detail, "1 of 30 days in a row: The amulet")
	on := func(what string, target int) game.SceneAnswers {
		out := words(what)
		out["area"] = []string{field(t, s.shown(castIntent(entry, 2)).SceneForm, "area").Options[target].ID}
		return out
	}

	s.passes(day - 600)
	s.refill()
	has(t, s.told(entry, 2, on("The same amulet", 1), 3), "“The same amulet”.", "That is day 2 in a row of 30")
	if live := s.storyMagic(); len(live) != 1 {
		t.Fatalf("live: %+v", live)
	}
	has(t, s.shownMagic(srd521.MagicAuraSpell), "day 2 of 30 in a row")
	s.refill()
	s.told(entry, 2, on("A ring", 0), 3)
	if live := s.storyMagic(); len(live) != 2 {
		t.Fatalf("live: %+v", live)
	}

	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_ward_days,0,days}','29') WHERE id=$1`, s.actor)
	s.passes(day - 600)
	s.refill()
	has(t, s.told(entry, 2, on("The amulet", 1), 3), "for 30 days in a row, so it lasts until dispelled")
	s.passes(2 * day)
	has(t, s.shownMagic(srd521.MagicAuraSpell), "The amulet", "until dispelled")
	if live := s.storyMagic(); len(live) != 1 {
		t.Fatalf("live: %+v", live)
	}
	has(t, s.dispels(3, "Arcanist’s Magic Aura", 3), "the spell ends")
}

// Mislead hides its caster and leaves a double that enemies can take for the caster.
func TestIntegrationToldMislead(t *testing.T) {
	s := storyMagicTable(t, "wizard")
	s.hold(srd521.MisleadSpell)
	s.hold(srd521.FireBoltSpell)
	s.meets("Bones")
	s.against(60, map[string]string{"Bones": "zombie"})
	s.healthy("Bones")
	s.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,fate_spent}','true') WHERE id=$1`, s.actor)
	hidden := func() bool {
		source, err := game.SpellInvisibility(t.Context(), testPool, s.campaign, s.actor, s.clock())
		s.must(err)
		return source == srd521.SourceID(srd521.MisleadSpell)
	}
	form := s.shown(castIntent(srd521.MisleadSpell, 5)).SceneForm
	if form != nil {
		t.Fatalf("form: %+v", form)
	}
	has(t, s.told(srd521.MisleadSpell, 5, nil, 3), "A double of the caster appears where they stand")
	if !hidden() {
		t.Fatal("the caster can be seen")
	}
	s.passesTurn()
	move := srd521.MisleadSpell + ":" + srd521.MisleadMove
	form = s.shown(castIntent(move, 0)).SceneForm
	has(t, form.Help, "Twice your character's Speed is 7")
	run := words("It runs to the gate and laughs")
	run[s.notice("Bones")] = []string{srd521.NoticeHeeds}
	has(t, s.told(move, 0, run, 3), "“It runs to the gate and laughs”")
	if s.encounter().Budget.Action {
		t.Fatal("moving the double took no action")
	}
	has(t, s.told(srd521.MisleadSpell+":"+srd521.MisleadSense, 0, answers("The gate is barred."), 3), "The gate is barred.")
	has(t, s.passesTurn(), "Bones takes your Mislead for real and spends its turn on it.")
	if !hidden() {
		t.Fatal("the caster can be seen")
	}
	bolt := s.previewIntent(castIntent(srd521.FireBoltSpell, 0))
	s.confirm(s.request(bolt, s.names["Bones"]), 2)
	if hidden() || s.shownMagic(srd521.MisleadSpell) == "" {
		t.Fatalf("after an attack: invisible %t, double %q", hidden(), s.shownMagic(srd521.MisleadSpell))
	}
}
