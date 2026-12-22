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

// #1501: any attack roll hit can hurl. An Eldritch Blast beam that hits sends
// the creature away, so the later beams of the cast find no one and roll
// nothing. A spell without an attack roll refuses the option.
func TestIntegrationHurlThroughHellOnASpellAttack(t *testing.T) {
	f, dagger := hurlTable(t)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	// The spell path reads the creature's own spell target and defense.
	f.exec(`UPDATE npcs SET properties=properties||jsonb_build_object(
 'srd521_spell_target',jsonb_build_object('profile','spell-target-v1','actor_ids',jsonb_build_array($2::text),'location_id',location_id,'hidden',false,'distance_feet',5,'line_of_sight',true,'cover','none','willing',false,'max_hp',100,'dexterity_save_modifier',1),
 'srd521_spell_defense',jsonb_build_object('profile','spell-defense-v1','armor_class',14,'constitution_save_modifier',2,'wisdom_save_modifier',1,'plant',false,'sleeps',true,'exhaustion_immune',false)) WHERE id=$1`, f.target, f.actor.String())
	f.act(combat.EncounterStart, dagger.String(), f.target, 18, 1)
	p := f.cast("eldritch-blast+hurl-through-hell", 0)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Charisma saving throw against DC 16") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	request.TargetID, request.TargetIDs = uuid.Nil, []uuid.UUID{f.target, f.target, f.target}
	// Beam 1: two d20s (Disadvantage beside the Wolf) and d10 5. The
	// Wolf's save d20 5 fails; 8d10 of 1 each.
	faces := []int{15, 5, 5, 5, 1, 1, 1, 1, 1, 1, 1, 1}
	f.rollsBack(request, faces, actionStages...)
	r := receiptAs[srd521.CohortCastReceipt](t, f.roll(request, faces...))
	if len(r.Results) != 3 || !strings.Contains(r.Results[0].Outcome, "Hurl Through Hell") || !strings.Contains(r.Results[1].Outcome, "Lower Planes") || !slices.Contains(r.SourceIDs, srd521.HurlThroughHellSource) {
		t.Fatalf("receipt: %+v", r)
	}
	if hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target); hp != 87 || f.ledger().HurlSpent != 1 || f.hurled().HurledBy != f.actor {
		t.Fatalf("hp %d, %+v, %+v", hp, f.ledger(), f.hurled())
	}
	// A spell on the Warlock's next turn can't be aimed at the away creature;
	// once it has returned, one can.
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	if p := f.cast("chill-touch", 0); p.Available || len(p.Targets) != 0 || !strings.Contains(p.Reason, "Lower Planes") {
		t.Fatalf("away target: %+v", p)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 3)
	if p := f.cast("chill-touch", 0); !p.Available || len(p.Targets) != 1 {
		t.Fatalf("returned target: %+v", p)
	}
}

// #1501: an Unarmed Strike's damage roll can hurl too; a Grapple cannot.
func TestIntegrationHurlThroughHellOnAnUnarmedStrike(t *testing.T) {
	f, dagger := hurlTable(t)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, dagger.String(), f.target, 18, 1)
	f.refused(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedGrapple + "+hurl-through-hell"}, "Choose Unarmed Strike")
	before := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	result := f.act(combat.EncounterUnarmed, srd521.UnarmedDamage+"+hurl-through-hell", f.target, 18, 5, 1, 1, 1, 1, 1, 1, 1, 1)
	hit := receiptAs[srd521.UnarmedReceipt](t, result).Attack
	if hit == nil {
		t.Fatalf("no attack: %s", result.Narrative)
	}
	h := hit.HurlThroughHell
	if h == nil || !h.Transported || h.Psychic == nil || h.Psychic.Taken != 8 || f.ledger().HurlSpent != 1 {
		t.Fatalf("hurl: %+v %+v", hit, h)
	}
	if after := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target); before-after != hit.Damage+8 {
		t.Fatalf("hp %d to %d, strike %d", before, after, hit.Damage)
	}
}
