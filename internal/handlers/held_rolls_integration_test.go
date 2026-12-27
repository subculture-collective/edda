//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// #395: Peerless Aim answers a missed Unarmed Strike and a missed Opportunity
// Attack, which wait as a whole action does.
func TestIntegrationPeerlessAimBeyondWeaponAttacks(t *testing.T) {
	f := newBoonEncounter(t, srd521.FeatBoonOfCombatProwess, "strength", nil)
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,tactic}','"withdraw"') WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := wolfHP(f)

	request := f.request(f.previewIntent(strike(srd521.UnarmedDamage)), f.target)
	f.rollsBack(request, []int{1}, actionStages...)
	request, held := f.races(request, 1)
	f.replays(request, held)
	if e := f.encounter(); wolfHP(f) != hp || !e.Budget.Action || e.PeerlessSpent || f.heldSaves() != 1 {
		t.Fatalf("something of the strike applied: %s", held.Narrative)
	}
	w := f.waits("Your Unarmed Strike attack missed: total 12.", "Hit instead with Peerless Aim", "Accept the miss")
	f.refused(game.ActionIntent{Kind: combat.EncounterEndTurn}, game.HeldSaveReason)
	f.refused(saveAnswer(srd521.RollFate), "not available for this roll")
	p := f.previewIntent(saveAnswer(srd521.RollProwess))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.FeatBoonOfCombatProwess, Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	answer := f.request(p, uuid.Nil)
	f.rollsBack(answer, nil, actionStages...)
	answer, result := f.races(answer)
	f.replays(answer, result)
	u := receiptAs[srd521.UnarmedReceipt](t, result)
	if u.Attack == nil || u.Attack.Outcome != "hit" || u.Attack.Answered == nil || wolfHP(f) != hp-6 || !f.encounter().PeerlessSpent || f.encounter().Budget.Action || f.heldSaves() != 0 {
		t.Fatalf("Peerless Aim: %+v %s", u.Attack, result.Narrative)
	}
	if strings.Count(result.Narrative, "Peerless Aim turns the") != 1 {
		t.Fatalf("told: %s", result.Narrative)
	}
	f.waits("")

	// It is spent until the Fighter's next turn, so the Opportunity Attack that
	// follows misses.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if miss := receiptAs[srd521.AttackReceipt](t, f.act(combat.EncounterReact, f.weapon.String(), f.target, 1)); miss.Outcome != "miss" || f.heldSaves() != 0 || !f.encounter().Active().Player {
		t.Fatalf("while spent: %+v", miss)
	}

	// Unspent, it answers an Opportunity Attack.
	g := newBoonEncounter(t, srd521.FeatBoonOfCombatProwess, "strength", nil)
	g.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,tactic}','"withdraw"') WHERE id=$1`, g.target)
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	g.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	hp = wolfHP(g)
	g.act(combat.EncounterReact, g.weapon.String(), g.target, 1)
	w = g.waits("attack missed: total", "Hit instead with Peerless Aim", "Accept the miss")
	if e := g.encounter(); !e.Reaction.Available || wolfHP(g) != hp {
		t.Fatal("the Reaction was spent while its attack waits")
	}
	hit := receiptAs[srd521.AttackReceipt](t, g.answers(w, []int{1}, 4))
	// The Fighter's own turn starts right after the wolf's, which brings Peerless
	// Aim back.
	if hit.Outcome != "hit" || wolfHP(g) >= hp || g.encounter().PeerlessSpent {
		t.Fatalf("opportunity attack: %+v", hit)
	}
}

// spellWolf starts a fight with a Wolf (AC 13) that spells can aim at.
func (f *featureTable) spellWolf(feet int) {
	f.t.Helper()
	f.aimWolf(feet)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
}

// aimWolf makes the target a wolf that spells can aim at, before a fight.
func (f *featureTable) aimWolf(feet int) {
	f.t.Helper()
	f.monkWolfFoe(feet)
	f.exec(`UPDATE npcs SET properties=properties||jsonb_build_object(
 'srd521_spell_target',jsonb_build_object('profile','spell-target-v1','actor_ids',jsonb_build_array($2::text),'location_id',location_id,'hidden',false,'distance_feet',$3::int,'line_of_sight',true,'cover','none','willing',false,'max_hp',200,'dexterity_save_modifier',2),
 'srd521_spell_defense',jsonb_build_object('profile','spell-defense-v1','armor_class',13,'constitution_save_modifier',2,'wisdom_save_modifier',1,'plant',false,'sleeps',true,'exhaustion_immune',false)) WHERE id=$1`, f.target, f.actor.String(), feet)
}

// The class features that answer a missed weapon attack answer a missed Unarmed
// Strike and a missed spell attack too.
func TestIntegrationFeaturesAnswerOtherMissedAttacks(t *testing.T) {
	// Stroke of Luck and a held Bardic Inspiration die on a level 20 Rogue's
	// Unarmed Strike: 2 + Strength 3 + Proficiency 6 = 11 against AC 13.
	f, _ := newRogueTable(t, 20)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.holdDie()
	f.act(combat.EncounterUnarmed, srd521.UnarmedDamage, f.target, 2)
	w := f.waits("Your Unarmed Strike attack missed: total 11.", "Add your Bardic Inspiration die", "Turn its d20 into a 20 with Stroke of Luck", "Accept the miss")
	result := f.answers(w, []int{1}, 5)
	if u := receiptAs[srd521.UnarmedReceipt](t, result); u.Attack.Outcome != "hit" || u.Attack.Total != 16 || wolfHP(f) != 36 || f.holdsDie() || f.ledger().LuckSpent != 0 {
		t.Fatalf("Bardic Inspiration: %+v %s", u.Attack, result.Narrative)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.act(combat.EncounterUnarmed, srd521.UnarmedDamage, f.target, 2)
	result = f.answers(f.waits("missed: total 11", "Turn its d20 into a 20 with Stroke of Luck", "Accept the miss"), []int{1})
	if u := receiptAs[srd521.UnarmedReceipt](t, result); u.Attack.Outcome != "critical-hit" || u.Attack.Die != 20 || wolfHP(f) != 32 || f.ledger().LuckSpent != 1 {
		t.Fatalf("Stroke of Luck: %+v %s", u.Attack, result.Narrative)
	}

	// Outside a fight a missed weapon attack waits too.
	o, dagger := newRogueTable(t, 20)
	o.act(srd521.MartialAttack, dagger.String(), o.target, 2)
	result = o.answers(o.waits("Your Dagger attack missed: total 11.", "Turn its d20 into a 20 with Stroke of Luck", "Accept the miss"), []int{1}, 3, 4)
	if hit := receiptAs[srd521.AttackReceipt](t, result); hit.Outcome != "critical-hit" || wolfHP(o) != 30 || o.ledger().LuckSpent != 1 {
		t.Fatalf("outside a fight: %+v %s", hit, result.Narrative)
	}

	// Heroic Inspiration on a level 1 Warlock's Eldritch Blast: the new number
	// counts. The cast itself is untouched by the wait.
	b := newWarlockTable(t, 1, map[string]any{}, "eldritch-blast")
	b.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, b.actor)
	b.spellWolf(30)
	b.heroic(true)
	hp := wolfHP(b)
	b.roll(b.request(b.cast("eldritch-blast", 0), b.target), 3)
	w = b.waits("Your Eldritch Blast attack missed: total 8.", "Reroll its d20 with Heroic Inspiration", "Accept the miss")
	if !b.encounter().Budget.Action || !b.holdsHeroic() {
		t.Fatal("the cast was spent while its attack waits")
	}
	result = b.answers(w, []int{1}, 16, 7)
	if wolfHP(b) != hp-7 || b.holdsHeroic() || b.encounter().Budget.Action {
		t.Fatalf("Heroic Inspiration: %s", result.Narrative)
	}
	has(t, result.Narrative, "Heroic Inspiration")
}

// #398: Overwhelming Strike adds the ability score to a natural 20 of a spell
// attack, of the spell's own damage type.
func TestIntegrationOverwhelmingStrikeOnASpellAttack(t *testing.T) {
	f := newWarlockTable(t, 19, map[string]any{"feats": []map[string]any{{"grant": "level-19", "feat": srd521.FeatBoonOfIrresistibleOffense, "increases": map[string]int{"strength": 1}}}}, "chill-touch")
	f.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, f.actor)
	f.spellWolf(5)
	f.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, f.target)
	score := f.sheet().Abilities["strength"].Score
	// A Critical Hit doubles the level 19 cantrip's 4d10.
	result := f.roll(f.request(f.cast("chill-touch", 0), f.target), 20, 1, 1, 1, 1, 1, 1, 1, 1)
	if wolfHP(f) != 200-8-score {
		t.Fatalf("%d left with Strength %d: %s", wolfHP(f), score, result.Narrative)
	}
	has(t, result.Narrative, "Overwhelming Strike")
}

// fateTable is the level 19 Fighter with Boon of Fate, a friendly Wolf called
// Hound and the Wolf it fights, which stands feet away from the Fighter.
func fateTable(t *testing.T, feet int, more ...string) (*featureTable, []uuid.UUID) {
	t.Helper()
	f := newBoonEncounter(t, srd521.FeatBoonOfFate, "strength", nil)
	var allies []uuid.UUID
	for _, name := range append([]string{"Hound"}, more...) {
		allies = append(allies, f.addNPC(name, 200))
	}
	f.wolfFacts(f.target, 200, feet, "foe", allies...)
	for _, ally := range allies {
		f.wolfFacts(ally, 200, feet, "ally")
	}
	f.act(combat.EncounterStart, "", f.target, append([]int{18, 10}, slices.Repeat([]int{1}, len(allies))...)...)
	return f, allies
}

// #397: Improve Fate raises an ally's missed attack within 60 feet.
func TestIntegrationImproveFateOnAnAllysMiss(t *testing.T) {
	const add, leave, never = "Add 2d4 with Improve Fate", "Leave it as it is", "Leave it and every later roll of others as it is"
	f, _ := fateTable(t, 30)
	// The foe bites Hound and misses for good; Hound's 6 + 4 misses AC 13.
	turn := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	f.rollsBack(turn, []int{1, 6}, actionStages...)
	turn, held := f.races(turn, 1, 6)
	f.replays(turn, held)
	f.waits("Hound’s attack misses Practice foe.", add, leave, never)
	if e := f.encounter(); !e.Active().Player || e.Round != 1 || f.fateSpent() {
		t.Fatalf("something of the turn applied: %s", held.Narrative)
	}
	if shown := encodeJSON(t, f.sheet().FailedSave) + held.Narrative; strings.Contains(shown, "total") && !strings.Contains(shown, `"total":0`) {
		t.Fatalf("Hound's total is shown: %s", shown)
	}
	answer := f.request(f.previewIntent(saveAnswer(srd521.RollFate)), uuid.Nil)
	f.rollsBack(answer, []int{2, 1, 4}, actionStages...)
	answer, result := f.races(answer, 2, 1, 4)
	f.replays(answer, result)
	if e := f.encounter(); !e.Active().Player || e.Round != 2 || !f.fateSpent() || wolfHP(f) >= 200 || f.heldSaves() != 0 {
		t.Fatalf("raised: %s", result.Narrative)
	}
	has(t, result.Narrative, "Improve Fate adds 2 + 1 (2d4): Hound’s attack roll now hits.")

	// It is spent, so the next miss stands. The bite left the foe Prone; it stands.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			e.Actors[i].Prone = false
		}
		return nil
	})
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 6)
	f.waits("")

	// Left as it is, nothing is spent and the same turn goes on; leaving every
	// later roll too asks once for two allies, which hunt as a pack (two d20s).
	g, _ := fateTable(t, 30, "Bram")
	hp := wolfHP(g)
	g.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 6, 6)
	first := g.waits("attack misses Practice foe.", add, leave, never)
	g.answers(first, []int{2}, 6, 6)
	second := g.waits("attack misses Practice foe.", add, leave, never)
	if first.Text == second.Text {
		t.Fatalf("asked twice about one roll: %s", second.Text)
	}
	g.answers(second, []int{2})
	if g.fateSpent() || wolfHP(g) != hp || g.encounter().Round != 2 {
		t.Fatal("leaving it did something")
	}
	g.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 6, 6)
	g.answers(g.waits("attack misses Practice foe.", add, leave, never), []int{3}, 6, 6)
	g.waits("")
	if g.fateSpent() || wolfHP(g) != hp || g.encounter().Round != 3 {
		t.Fatal("leaving them all did something")
	}

	// 61 feet away is out of reach, and 2d4 can't lift 1 + 4 to 13.
	h, _ := fateTable(t, 61)
	h.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 6)
	h.waits("")
	n, _ := fateTable(t, 60)
	n.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	n.waits("")
	n.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 6)
	n.waits("Hound’s attack misses Practice foe.", add, leave, never)
}

// #397: Improve Fate lowers a foe's successful saving throw.
func TestIntegrationImproveFateOnAFoesSave(t *testing.T) {
	f := newBoonEncounter(t, srd521.FeatBoonOfFate, "strength", nil)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	// The Fighter's grapple has DC 19; the Wolf saves with 19 and its Strength +2.
	grapple := strike(srd521.UnarmedGrapple)
	f.roll(f.request(f.previewIntent(grapple), f.target), 19)
	w := f.waits("succeeds on its", "Subtract 2d4 with Improve Fate", "Leave it as it is", "Leave it and every later roll of others as it is")
	if f.encounter().Budget.Action != true || f.fateSpent() {
		t.Fatal("the grapple applied while its save waits")
	}
	result := f.answers(w, []int{1}, 2, 2)
	has(t, result.Narrative, "Improve Fate subtracts 2 + 2 (2d4):", "now fails.")
	if !f.fateSpent() || !strings.Contains(result.Narrative, "Grappled") {
		t.Fatalf("lowered: %s", result.Narrative)
	}

	// A foe's failure is never offered.
	g := newBoonEncounter(t, srd521.FeatBoonOfFate, "strength", nil)
	g.act(combat.EncounterStart, "", g.target, 18, 1)
	g.roll(g.request(g.previewIntent(grapple), g.target), 5)
	g.waits("")
}

// What a feature did is told although an earlier choice of the same action was
// to accept a failure.
func TestIntegrationAcceptedSaveKeepsTheNextNote(t *testing.T) {
	f := newResourceTable(t, "fighter", 13, 10)
	f.exec(`UPDATE player_characters SET hp=max_hp WHERE id=$1`, f.actor)
	f.facesFoe("ghast", "", 36, 30)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 2, 3, 2)
	const reroll, accept = "Reroll it with Indomitable", "Accept the failure"
	f.answers(f.waits("Constitution saving throw", reroll, accept), []int{2}, 1)
	last := f.answers(f.waits("Constitution saving throw", reroll, accept), []int{1}, 15)
	if strings.Count(last.Narrative, "Indomitable: ") != 1 || f.ledger().IndomitableSpent != 1 {
		t.Fatalf("the reroll isn't told: %s", last.Narrative)
	}
}
