//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// #1103, #1105, #1106: a created Rogue has Expertise in the two skills it picked,
// Thieves' Cant and the language it picked, and its two weapon masteries. Level 6
// doubles two more skills.
func TestIntegrationRogueStartingChoices(t *testing.T) {
	table, _, choices := newSpeciesTable(t, "rogue", "human", "")
	p := &playthrough{classTable: table}
	p.openChoices()
	doubled := func(sheet *srd521.CharacterSheet) (skills []string) {
		for id, v := range sheet.Skills {
			if slices.ContainsFunc(v.Derivation, func(term srd521.Term) bool { return strings.HasSuffix(term.SourceID, "character/expertise") }) {
				skills = append(skills, id)
			}
		}
		slices.Sort(skills)
		return skills
	}
	want := slices.Sorted(slices.Values(choices.Expertise))
	sheet := p.sheet()
	if got := doubled(sheet); len(want) != 2 || !slices.Equal(got, want) {
		t.Fatalf("Expertise in %v, picked %v", got, want)
	}
	shown, err := json.Marshal(sheet)
	table.must(err)
	if choices.Language == "" || len(choices.Masteries) != 2 {
		t.Fatalf("picks: %+v", choices)
	}
	for _, want := range append([]string{srd521.ThievesCant, choices.Language}, choices.Masteries...) {
		if !strings.Contains(string(shown), want) {
			t.Errorf("the sheet doesn't show %s", want)
		}
	}
	p.toLevel(6, "rogue", 8)
	if got := doubled(p.sheet()); len(got) != 4 || !slices.Contains(got, want[0]) || !slices.Contains(got, want[1]) {
		t.Fatalf("level 6 Expertise: %v", got)
	}
}

// #1116: a level 7 Rogue's Evasion takes none of a Dexterity save's damage on a
// success and half on a failure.
func TestIntegrationRogueEvasion(t *testing.T) {
	for _, tc := range []struct{ level, face, damage int }{{7, 20, 0}, {7, 2, 5}, {6, 20, 5}, {6, 2, 11}} {
		f, _ := newRogueTable(t, tc.level)
		f.declare(saveEffect("flames", "dexterity", 14, true))
		hp := f.hp()
		r := receiptAs[srd521.SaveDamageReceipt](t, f.act(srd521.SaveDamageResolve, "flames", uuid.Nil, 6, 5, tc.face))
		if r.Evasion != (tc.level >= 7) || f.hp() != hp-tc.damage {
			t.Errorf("level %d, d20 %d: %+v, HP %d to %d", tc.level, tc.face, r, hp, f.hp())
		}
	}
}

// #1123: nothing gives an attack Advantage against a level 18 Rogue who can act.
func TestIntegrationElusive(t *testing.T) {
	for level, faces := range map[int][]int{17: {1, 1}, 18: {1}} {
		f, _ := newRogueTable(t, level)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			for i := range e.Actors {
				e.Actors[i].Prone = e.Actors[i].Player
			}
			return nil
		})
		if end := f.act(combat.EncounterEndTurn, "", uuid.Nil, faces...); !strings.Contains(end.Narrative, "miss") {
			t.Errorf("level %d: %s", level, end.Narrative)
		}
	}
}

// #1128: Second-Story Work gives a Thief a Climb Speed, so a climbed foot costs a
// foot of movement and not two.
func TestIntegrationThiefClimbs(t *testing.T) {
	for thief, cost := range map[bool]int{true: 5, false: 10} {
		f := newThiefTable(t, 3, thief)
		sheet := f.sheet()
		if thief != (sheet.ClimbSpeed == 30) || !thief && sheet.ClimbSpeed != 0 {
			t.Fatalf("thief %t: Climb Speed %d", thief, sheet.ClimbSpeed)
		}
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		eng := f.featureEngine()
		scene, err := eng.RulingScene(t.Context(), f.campaign, testUserID, f.actor)
		f.must(err)
		f.must(eng.DeclareMovementStep(t.Context(), f.campaign, testUserID, game.MovementRuling{Actor: f.actor, Location: *scene.Location, Revision: scene.MovementRevision, Mode: "climb", Check: "not-required"}))
		left := f.encounter().Budget.Movement
		f.act(combat.EncounterMove, "", uuid.Nil)
		if got := left - f.encounter().Budget.Movement; got != cost {
			t.Errorf("thief %t: 5 feet of wall cost %d feet", thief, got)
		}
	}
}

// #1135, #1143: a Thief of level 13 reads a scroll of any class. One of level 1
// always works; a higher one needs an Intelligence (Arcana) check against 10 + its
// level, and disintegrates on a failure.
func TestIntegrationThiefReadsDetectMagicAndAid(t *testing.T) {
	f := newThiefTable(t, 13, true)
	detect := f.scrollOf(srd521.DetectMagicID, 1)
	if s := f.sheet(); s.Spellcasting != nil {
		t.Fatalf("the Thief already casts: %+v", s.Spellcasting)
	}
	cast := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(scrollIntent(srd521.DetectMagicID, detect)), f.actor)))
	if held := f.concentrationOf(); held == nil || held.Spell != srd521.DetectMagicID || cast.Scroll == nil || cast.Scroll.Outcome != srd521.ScrollCast || f.number(`SELECT count(*) FROM items WHERE id=$1 AND quantity>0`, detect) != 0 {
		t.Fatalf("Detect Magic: %+v, %+v", cast, held)
	}

	// Aid is level 2: DC 12. With Intelligence 1 and Reliable Talent a 1 counts as
	// 10 and makes 10, and a 13 makes 13.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,intelligence}','1') WHERE id=$1`, f.actor)
	most := func() int { return f.number(`SELECT max_hp FROM player_characters WHERE id=$1`, f.actor) }
	before := most()
	for _, tc := range [][2]int{{1, 0}, {13, 5}} {
		face, gains := tc[0], tc[1]
		scroll := f.scrollOf(srd521.AidSpell, 2)
		p := f.previewIntent(scrollIntent(srd521.AidSpell, scroll))
		if !strings.Contains(strings.Join(p.Options, " "), "Intelligence (Arcana) check, DC 12") {
			t.Fatalf("the preview: %+v", p)
		}
		read := f.request(p, uuid.Nil)
		read.TargetIDs = []uuid.UUID{f.actor}
		receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(read, face))
		if most()-before != gains || (receipt.Scroll.Outcome == srd521.ScrollDisintegrate) != (gains == 0) || f.number(`SELECT count(*) FROM items WHERE id=$1 AND quantity>0`, scroll) != 0 {
			t.Errorf("a d20 of %d: %+v, maximum %d after %d", face, receipt.Scroll, most(), before)
		}
	}
}

// TestIntegrationRogueLevelSixExpertise takes the two further Expertise skills
// once, whole or not at all (#1103).
func TestIntegrationRogueLevelSixExpertise(t *testing.T) {
	skills := `UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,skills}','["acrobatics","perception","stealth","insight"]'),'{srd521,expertise}','["stealth","insight"]') WHERE id=$1`
	early, _ := newRogueTable(t, 5)
	early.exec(skills, early.actor)
	entry := game.ActionIntent{Kind: srd521.ChooseRogueExpert, EntryID: "rogue-expertise/acrobatics/perception"}
	open := func(f *featureTable) []srd521.CreationChoice {
		return slices.DeleteFunc(slices.Clone(f.sheet().CreationChoices), func(c srd521.CreationChoice) bool { return c.Kind != srd521.ChooseRogueExpert })
	}
	if c := open(early); len(c) != 0 {
		t.Fatalf("offered at level 5: %+v", c)
	}
	early.refused(entry, "No Rogue Expertise choice is open.")

	f, _ := newRogueTable(t, 6)
	f.exec(skills, f.actor)
	sheet := f.sheet()
	if c := open(f); len(c) != 1 || c[0].EntryID != entry.EntryID || c[0].Label != "Expertise in Acrobatics and Perception" {
		t.Fatalf("offered: %+v", c)
	}
	for _, id := range []string{"rogue-expertise/acrobatics/acrobatics", "rogue-expertise/stealth/perception", "rogue-expertise/acrobatics/athletics", "rogue-expertise/perception"} {
		f.refused(game.ActionIntent{Kind: entry.Kind, EntryID: id}, "Choose two different skills")
	}
	before := sheet.Skills["perception"].Value
	request := f.request(f.previewIntent(entry), uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if after := f.sheet(); after.Skills["perception"].Value != before+3 || len(open(f)) != 0 || !slices.ContainsFunc(after.Capabilities, func(c srd521.Capability) bool {
		return c.Label == "Expertise (Stealth, Insight, Acrobatics, Perception)"
	}) {
		t.Fatalf("after: %d from %d, %+v", after.Skills["perception"].Value, before, after.CreationChoices)
	}
	f.refused(entry, "No Rogue Expertise choice is open.")
}
