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

// hurlTable is a Fiend Patron Warlock 14 (Charisma 16, Proficiency Bonus 5:
// spell save DC 16) with a Dagger, in an encounter with the table's target at
// 5 feet and 100 Hit Points.
func hurlTable(t *testing.T) (*featureTable, uuid.UUID) {
	f := newWarlockTable(t, srd521.HurlThroughHellLevel, map[string]any{"subclass": srd521.FiendPatron}, "eldritch-blast", "chill-touch")
	dagger := f.equip("dagger", "Dagger")
	return f, dagger
}

// hurled is the target's encounter actor.
func (f *featureTable) hurled() combat.EncounterActor {
	f.t.Helper()
	for _, a := range f.encounter().Actors {
		if a.ID == f.target {
			return a
		}
	}
	f.t.Fatal("no target actor")
	return combat.EncounterActor{}
}

// #1551, #1553, #1552: a hit spends Hurl Through Hell's use; the Wolf
// (Charisma save -2) fails DC 16, takes 8d10 Psychic damage (eight 10s: 80),
// is Incapacitated and away, can't be attacked, and returns at the end of the
// Warlock's next turn. The spent use refuses a second hurl until a Pact Magic
// slot restores it; a failure after any write commits nothing.
func TestIntegrationHurlThroughHell(t *testing.T) {
	f, dagger := hurlTable(t)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, dagger.String(), f.target, 18, 1)
	hurl := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: dagger.String() + "+hurl-through-hell"}
	p := f.previewIntent(hurl)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Charisma saving throw against DC 16") {
		t.Fatalf("preview: %+v", p)
	}
	// d20 15 hits; the Dagger's d4 shows 3; the Wolf's save d20 shows 5
	// (3 against DC 16); the 8d10 show 10 each.
	faces := []int{15, 3, 5, 10, 10, 10, 10, 10, 10, 10, 10}
	request := f.request(p, f.target)
	f.rollsBack(request, faces, actionStages...)
	before := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	result := f.roll(request, faces...)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	h := hit.HurlThroughHell
	if hit.Outcome != "hit" || h == nil || !h.Transported || h.Fiend || h.Psychic == nil || h.Psychic.Damage != 80 || h.Psychic.Taken != 80 || h.DC != 16 || !h.Incapacitated || h.Restored {
		t.Fatalf("hurl: %+v %+v", hit, h)
	}
	if after := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target); before-after != hit.Damage+80 {
		t.Fatalf("hp %d to %d, weapon %d", before, after, hit.Damage)
	}
	if a := f.hurled(); a.HurledBy != f.actor || !a.IsIncapacitated() || f.ledger().HurlSpent != 1 {
		t.Fatalf("after the hurl: %+v %+v", a, f.ledger())
	}
	// It is away: the Warlock can't attack it, on this turn or the next.
	attack := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: dagger.String()}
	f.refused(attack, "")
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	if a := f.hurled(); a.HurledBy != f.actor || !a.IsIncapacitated() {
		t.Fatalf("it came back after its own turn: %+v", a)
	}
	if p := f.previewIntent(attack); p.Available || !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool {
		return t.ID == f.target && strings.Contains(t.UnavailableReason, "Lower Planes")
	}) {
		t.Fatalf("attack on the away creature: %+v", p)
	}
	// It returns at the end of the Warlock's next turn, to the space it left.
	// The Wolf is back and bites on its own turn (d20 3 misses).
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 3)
	if a := f.hurled(); a.HurledBy != uuid.Nil || a.IsIncapacitated() || *f.encounter().SpaceOf(f.target).DistanceFeet != 5 {
		t.Fatalf("after the Warlock's next turn: %+v", a)
	}
}

// #1551: once spent, a hit only says so and spends nothing; +hurl-through-hell-slot
// expends a Pact Magic slot to restore the use and uses it. A success
// transports nothing and deals no damage. An unspent use can't be restored.
func TestIntegrationHurlThroughHellRestoredWithAPactSlot(t *testing.T) {
	f, dagger := hurlTable(t)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, dagger.String(), f.target, 18, 1)
	f.refused(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: dagger.String() + "+hurl-through-hell-slot"}, "not expended")
	f.spend(map[string]any{"hurl_spent": 1})
	spent := f.act(srd521.MartialAttack, dagger.String()+"+hurl-through-hell", f.target, 15, 3)
	if r := receiptAs[srd521.AttackReceipt](t, spent); r.HurlThroughHell != nil || !strings.Contains(spent.Narrative, "expended until you finish a Long Rest") || f.ledger().PactSlotsSpent != 0 {
		t.Fatalf("spent use: %+v %s", r, spent.Narrative)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 3)
	// The save d20 20 succeeds: no damage, no transport.
	restored := f.act(srd521.MartialAttack, dagger.String()+"+hurl-through-hell-slot", f.target, 15, 3, 20)
	r := receiptAs[srd521.AttackReceipt](t, restored).HurlThroughHell
	if r == nil || !r.Restored || r.SlotLevel != 5 || r.Transported || r.Psychic != nil || f.ledger().PactSlotsSpent != 1 || f.ledger().HurlSpent != 1 || f.hurled().HurledBy != uuid.Nil {
		t.Fatalf("restored: %+v %+v", r, f.ledger())
	}
}

// #1553: a Fiend (a Lemure) that fails is still transported but takes no
// Psychic damage.
func TestIntegrationHurlThroughHellSparesAFiend(t *testing.T) {
	f, dagger := hurlTable(t)
	f.rosterFoe(srd521.FoeLemure)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, dagger.String(), f.target, 18, 1)
	before := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	result := f.act(srd521.MartialAttack, dagger.String()+"+hurl-through-hell", f.target, 15, 3, 1)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	h := hit.HurlThroughHell
	if h == nil || !h.Transported || !h.Fiend || h.Psychic != nil || f.hurled().HurledBy != f.actor {
		t.Fatalf("fiend: %+v", h)
	}
	if after := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target); before-after != hit.Damage {
		t.Fatalf("hp %d to %d, weapon %d", before, after, hit.Damage)
	}
}
