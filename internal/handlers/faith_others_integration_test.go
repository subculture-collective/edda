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
	"github.com/jackc/pgx/v5"
)

// Shield of Faith surrounds the caster, another character or a creature within 60 feet
// that no wall hides (#2349 F03). Dispel Magic on that creature ends it.
func TestIntegrationShieldOfFaithOnOthers(t *testing.T) {
	e := newCircleEnv(t, "Shield of Faith")
	e.entitle(srd521.ShieldOfFaithSpell, srd521.DispelMagicLow)
	e.setClock(0)
	near, far, hidden := e.creature("Near", 30, 60, "none"), e.creature("Far", 30, 65, "none"), e.creature("Hidden", 30, 10, "total")
	if p := e.prepare(e.spell(srd521.ShieldOfFaithSpell, 1)); !p.Available || len(p.Targets) != 3 || slices.ContainsFunc(p.Targets, func(target game.ActionTarget) bool { return target.ID == far || target.ID == hidden }) {
		t.Fatalf("offered: %+v", p)
	}
	ac := func(id uuid.UUID) int { return e.sheetOf(id).Defenses["armor-class"].Value }
	mine, brams := ac(e.mira), ac(e.bram)
	surrounded := func(id uuid.UUID) bool {
		effect, err := game.ReadFaithEffect(t.Context(), testPool, e.campaign, id, e.now())
		e.must(err)
		return effect != nil
	}

	if cast := e.cast(srd521.ShieldOfFaithSpell, 1, e.bram); len(cast.Results) != 1 || cast.Results[0].Target != "Bram" || !strings.Contains(cast.Results[0].Outcome, "+2 Armor Class") {
		t.Fatalf("cast: %+v", cast.Results)
	}
	if ac(e.bram) != brams+2 || ac(e.mira) != mine || e.concentrating() != srd521.ShieldOfFaithSpell {
		t.Fatalf("Bram %d, was %d; Mira %d, was %d; concentrating on %q", ac(e.bram), brams, ac(e.mira), mine, e.concentrating())
	}

	// A new cast leaves Bram for the creature, and Dispel Magic ends it there.
	e.cast(srd521.ShieldOfFaithSpell, 1, near)
	if ac(e.bram) != brams || !surrounded(near) {
		t.Fatalf("Bram %d, was %d; the creature is surrounded: %v", ac(e.bram), brams, surrounded(near))
	}
	e.refill()
	if gone := e.cast(srd521.DispelMagicLow, 3, near); len(gone.Dispelled) != 1 || gone.Dispelled[0].Spell != srd521.ShieldOfFaithSpell {
		t.Fatalf("dispelled: %+v %+v", gone.Dispelled, gone.Results)
	}
	if surrounded(near) || e.concentrating() != "" {
		t.Fatalf("still there: %v, concentrating on %q", surrounded(near), e.concentrating())
	}

	// On herself, and until her Concentration ends.
	e.cast(srd521.ShieldOfFaithSpell, 1, e.mira)
	if ac(e.mira) != mine+2 {
		t.Fatalf("Mira %d, was %d", ac(e.mira), mine)
	}
	e.endConcentration()
	if ac(e.mira) != mine {
		t.Fatalf("Mira %d, was %d", ac(e.mira), mine)
	}
}

// In a fight Shield of Faith can surround an ally, and a foe's attack on it meets the
// higher Armor Class; Slow on the ally takes that away again.
func TestIntegrationShieldOfFaithOnAnAlly(t *testing.T) {
	f := newResourceTable(t, "paladin", 17, 16)
	f.spend(map[string]any{"subclass": srd521.OathOfDevotion})
	f.entitlePaladinCasting(srd521.DetectMagicID)
	ally := f.addNPC("Hound", 60)
	f.wolfFacts(f.target, 60, 5, "foe", ally)
	f.wolfFacts(ally, 60, 10, "ally")
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	f.roll(f.request(start, f.target), 18, 1, 1)
	// The foe stays 30 feet from the Paladin, beside the Hound.
	away := func() {
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			d := 30
			e.Space.DistanceFeet = &d
			for i := range e.Actors {
				e.Actors[i].Prone = false
			}
			return nil
		})
	}
	// A bite adds 4: a 9 totals 13, against the Hound's Armor Class 12.
	bite := func(faces ...int) srd521.AttackReceipt {
		away()
		got := npcReceipts(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, faces...))
		if len(got) != 2 || got[0].TargetID != ally.String() {
			t.Fatalf("turns: %+v", got)
		}
		return got[0]
	}
	if hit := bite(9, 1, 1); hit.Total != 13 || hit.Outcome != "hit" {
		t.Fatalf("no shield: %+v", hit)
	}
	p := f.cast(srd521.ShieldOfFaithSpell, 1)
	if len(p.Targets) != 2 || !slices.ContainsFunc(p.Targets, func(target game.ActionTarget) bool { return target.ID == ally }) {
		t.Fatalf("offered: %+v", p.Targets)
	}
	f.roll(f.request(p, ally))
	if miss := bite(9, 1); miss.Total != 13 || miss.Outcome != "miss" {
		t.Fatalf("with the shield: %+v", miss)
	}
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.AddTurnEffect(combat.TurnEffect{ID: "slowed-ally", Kind: combat.TurnEffectSlow, Spell: srd521.SlowSpell, CasterID: f.target, TargetID: ally}, srd521.EncounterRoundsPerMinute)
		return nil
	})
	if hit := bite(9, 1, 1); hit.Total != 13 || hit.Outcome != "hit" {
		t.Fatalf("slowed: %+v", hit)
	}
}
