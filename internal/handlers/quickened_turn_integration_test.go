//go:build integration

package handlers_test

import (
	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"github.com/google/uuid"
	"testing"
)

func TestIntegrationQuickenedTurn(t *testing.T) {
	for _, first := range []string{"wand", "cantrip", "quickened"} {
		t.Run(first, func(t *testing.T) {
			f := newMetamagicTable(t, []string{"quickened-spell", "subtle-spell", "extended-spell", "distant-spell"}, "fire-bolt", "blur", "burning-hands")
			f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
			w := f.item("Wand of Magic Missiles", `{"srd521_id":"wand-of-magic-missiles","srd521_charges":7}`, true)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			const quick = "fire-bolt+quickened-spell"
			switch first {
			case "wand":
				req := f.request(f.previewIntent(wandIntent(w, 1)), uuid.Nil)
				req.TargetIDs = []uuid.UUID{f.target}
				req, r := f.races(req, 1, 1, 1)
				f.replays(req, r)
				if b := f.encounter().Budget; !b.LeveledCast || b.SpellSlotSpent || !b.BonusAction {
					t.Fatal(b)
				}
				f.refused(castIntent(quick, 0), "cast a level 1")
			case "cantrip":
				f.roll(f.request(f.cast("fire-bolt", 0), f.target), 15, 2)
				if f.encounter().Budget.LeveledCast {
					t.Fatal("cantrip")
				}
				p := f.cast("blur+quickened-spell", 2)
				term, err := f.engine().PreviewSpellCohort(engine.WithActor(t.Context(), f.actor), f.campaign, "blur+quickened-spell", 2)
				f.must(err)
				if !p.Available || term.ExpectedRevision != p.ExpectedRevision {
					t.Fatal(p.Reason)
				}
				req := f.request(p, f.actor)
				f.rollsBack(req, nil, actionStages...)
				req, r := f.races(req)
				f.replays(req, r)
				if b := f.encounter().Budget; !b.LeveledCast || !b.SpellSlotSpent || !b.Quickened || b.BonusAction || b.Action || f.sorceryPoints() != "8/10" {
					t.Fatal(b)
				}
			case "quickened":
				f.roll(f.request(f.cast(quick, 0), f.target), 15, 2)
				f.refused(wandIntent(w, 1), "Quickened Spell")
			}
		})
	}
}
