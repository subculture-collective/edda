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

// leaves takes a step out of the foe's reach with every die showing face.
func (e *circleEnv) leaves(face int) (circlePayload, string) {
	e.t.Helper()
	e.dice.face = face
	defer func() { e.dice.face = 3 }()
	result := e.action(combat.EncounterRetreat)
	return payloadOf(e.t, result), result.Narrative
}

// #2349 F04: a step out of a foe's reach provokes its Opportunity Attack, whose
// hit waits for Shield before its damage and before the step. Mira has Armor
// Class 11 and the foe's Unarmed Strike is +2, so a d20 of 12 hits her and
// misses Armor Class 16.
func TestIntegrationShieldAnswersAnOpportunityAttack(t *testing.T) {
	e := newCircleEnv(t, "Shield on leaving")
	e.entitle(srd521.ShieldSpell, "guiding-bolt")
	rival := startWaveEncounter(t, e, false)
	hp, movement := e.playerHP(), e.encounter().Budget.Movement

	// A miss is not answered: the step is taken.
	if turn, _ := e.leaves(3); len(turn.NPC) != 1 || turn.NPC[0].Outcome != "miss" || e.encounter().LeavingPending() || e.encounter().DistanceTo(rival) != 10 {
		t.Fatalf("miss: %+v", turn.NPC)
	}
	e.action(combat.EncounterApproach)
	e.endTurnWith(3)

	// A hit waits. The foe's Reaction is spent, the player's step is not taken.
	turn, narrative := e.leaves(12)
	enc := e.encounter()
	if len(turn.NPC) != 0 || !enc.ShieldPending() || !enc.LeavingPending() || !enc.Active().Player || enc.DistanceTo(rival) != 5 || enc.Budget.Movement != movement || e.playerHP() != hp || !e.actorOf(rival).ReactionSpent || !enc.Reaction.Available {
		t.Fatalf("window: %+v distance %d movement %d hp %d %s", enc.Reaction, enc.DistanceTo(rival), enc.Budget.Movement, e.playerHP(), narrative)
	}
	has(t, narrative, "Opportunity Attack", "You haven't moved yet", "Shield")
	// Only the answer is taken.
	for _, kind := range []string{combat.EncounterEndTurn, combat.EncounterRetreat, combat.EncounterMove} {
		if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: kind}); p.Available || !strings.Contains(p.Reason, "Choose or decline") {
			t.Fatalf("%s: %+v", kind, p)
		}
	}
	before, calls := campaignSnapshot(t, e.campaign), e.dice.calls
	p := e.prepare(e.shieldIntent(1))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "reaction", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "the hit becomes a miss") || campaignSnapshot(t, e.campaign) != before || e.dice.calls != calls {
		t.Fatalf("preview: %+v", p)
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDecline}); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "your turn goes on, before your step") {
		t.Fatalf("decline preview: %+v", p)
	}

	// Shield turns it into a miss, and the player's own turn goes on.
	result := e.confirmTwice(e.request(e.shieldIntent(1)))
	npc := payloadOf(t, result).NPC
	enc = e.encounter()
	if len(npc) != 1 || npc[0].Outcome != "miss" || npc[0].Shield == nil || npc[0].Damage != 0 || !slices.Contains(npc[0].SourceIDs, combat.OpportunitySource) || e.playerHP() != hp {
		t.Fatalf("receipts: %+v", npc)
	}
	if !enc.Active().Player || enc.Reaction.Pending != nil || enc.Reaction.Available || !enc.Shielded(e.mira) || !enc.Budget.Action || enc.Budget.Movement != movement || !enc.Budget.SpellSlotSpent {
		t.Fatalf("after: %+v %+v", enc.Reaction, enc.Budget)
	}
	has(t, result.Narrative, "The attack misses", "You haven't moved yet", "provokes nothing more")
	// The slot was this turn's one.
	e.unavailable("guiding-bolt", 1, "one spell slot")
	// The step provokes nothing more.
	if turn, _ := e.leaves(20); len(turn.NPC) != 0 || e.encounter().DistanceTo(rival) != 10 || e.playerHP() != hp {
		t.Fatalf("second step: %+v", turn.NPC)
	}
	e.action(combat.EncounterApproach)
	// Shield lasts through the foe's turn, which 14 misses too, and ends as the
	// player's next one starts.
	if turn := e.hitPlayer(12); len(turn.NPC) != 1 || turn.NPC[0].Outcome != "miss" || e.encounter().Shielded(e.mira) || !e.encounter().Reaction.Available {
		t.Fatalf("foe's turn: %+v %+v", turn.NPC, e.encounter().Reaction)
	}

	// Declined, the hit lands and the Reaction is kept.
	e.leaves(12)
	declined := e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDecline}))
	enc = e.encounter()
	if npc := payloadOf(t, declined).NPC; len(npc) != 1 || npc[0].Outcome != "hit" || e.playerHP() != hp-1 || !enc.Reaction.Available || !enc.Active().Player || enc.DistanceTo(rival) != 5 {
		t.Fatalf("declined: %+v hp %d %+v", npc, e.playerHP(), enc.Reaction)
	}
	e.leaves(12)
	if e.encounter().DistanceTo(rival) != 10 || e.playerHP() != hp-1 {
		t.Fatal("the step after declining")
	}
	e.action(combat.EncounterApproach)
	e.endTurnWith(3)

	// A turn's one spell slot spent, Shield can't answer: the hit lands and the
	// step goes on.
	e.cast("guiding-bolt", 1, rival)
	if turn, _ := e.leaves(12); len(turn.NPC) != 1 || turn.NPC[0].Outcome != "hit" || e.encounter().LeavingPending() || e.encounter().DistanceTo(rival) != 10 {
		t.Fatalf("slot spent: %+v %+v", turn.NPC, e.encounter().Reaction)
	}
}

// #2349 F04: Uncanny Dodge halves an Opportunity Attack, and the Rogue crawls
// or stands and steps away afterward.
func TestIntegrationUncannyDodgeAnswersAnOpportunityAttack(t *testing.T) {
	f, _ := newRogueTable(t, 5)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := f.hp()
	retreat := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterRetreat}), uuid.Nil)
	f.rollsBack(retreat, []int{15, 6}, actionStages[1:]...)
	retreat, result := f.races(retreat, 15, 6)
	f.replays(retreat, result)
	enc := f.encounter()
	if !enc.UncannyDodgePending() || !enc.LeavingPending() || f.hp() != hp || *enc.Space.DistanceFeet != 5 || !f.foe().ReactionSpent {
		t.Fatalf("window: %+v hp %d", enc.Reaction, f.hp())
	}
	has(t, result.Narrative, "Use Uncanny Dodge", "You haven't moved yet")
	request := f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterUncannyDodge}), uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result = f.races(request)
	halved := receiptAs[srd521.HalvedDamage](t, result)
	if halved.Before != 8 || halved.After != 4 || f.hp() != hp-4 || !f.encounter().Active().Player || f.encounter().Reaction.Available {
		t.Fatalf("halved: %+v hp %d %+v", halved, f.hp(), f.encounter().Reaction)
	}
	f.replays(request, result)
	if bites := opportunityReceipts(t, result); len(bites) != 1 || bites[0].Damage != 4 {
		t.Fatalf("receipts: %+v", bites)
	}
	f.act(combat.EncounterRetreat, "", uuid.Nil)
	if *f.encounter().Space.DistanceFeet != 10 || f.hp() != hp-4 {
		t.Fatalf("step: %d feet, hp %d", *f.encounter().Space.DistanceFeet, f.hp())
	}
	// On its turn the Wolf bites the Prone Rogue with Advantage, and the Reaction
	// is already spent.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 10, 6)
	if f.encounter().Reaction.Pending != nil || f.hp() != hp-12 {
		t.Fatalf("a second Reaction: %+v hp %d", f.encounter().Reaction, f.hp())
	}
}

// #2349 F04: with several foes, the answer goes to the one whose Opportunity
// Attack hit, not to the last one listed.
func TestIntegrationDeflectAnswersTheFoeThatStruck(t *testing.T) {
	f := monkFocusTable(t, 5)
	second := f.addNPC("Second wolf", 100)
	f.packFacts(f.target, 5, second)
	f.packFacts(second, 5)
	f.act(combat.EncounterStart, "", f.target, 18, 1, 1)
	hp, focus := f.hp(), f.focusLeft()
	f.act(combat.EncounterRetreat, "", f.target, 15, 10, 6)
	enc := f.encounter()
	if !enc.DeflectPending() || !enc.LeavingPending() || enc.Striker() == nil || enc.Striker().ID != f.target || f.hp() != hp || f.actor2(second).ReactionSpent {
		t.Fatalf("window: %+v", enc.Reaction)
	}
	// 1d10 of 1 and 8 more stop the 8 damage; the bite thrown back deals two d8
	// and 3, and the Wolf's Dexterity save fails.
	result := f.act(combat.EncounterDeflect, srd521.RedirectEntry, uuid.Nil, 1, 3, 4, 5)
	deflect := receiptAs[srd521.DeflectReceipt](t, result)
	if f.hp() != hp || deflect.Redirect == nil || f.actor2(second).HP != 100 || f.actor2(f.target).HP >= 100 || f.focusLeft() != focus-1 || !f.encounter().Active().Player {
		t.Fatalf("redirect: %+v first %d second %d focus %d", deflect, f.actor2(f.target).HP, f.actor2(second).HP, f.focusLeft())
	}
	// The other Wolf still has its Reaction.
	f.act(combat.EncounterRetreat, "", f.target)
	f.act(combat.EncounterRetreat, "", second, 15, 10, 6)
	if f.hp() != hp-8 || !f.actor2(second).ReactionSpent || f.encounter().Reaction.Pending != nil {
		t.Fatalf("second Wolf: hp %d %+v", f.hp(), f.encounter().Reaction)
	}
}

// #2349 F04: Cutting Words and Stone's Endurance answer it too.
func TestIntegrationCuttingWordsAnswersAnOpportunityAttack(t *testing.T) {
	f := newLoreTable(t, true)
	hp := f.hp()
	f.act(combat.EncounterRetreat, "", uuid.Nil, 15, 6)
	if enc := f.encounter(); !enc.CuttingWordsPending() || !enc.LeavingPending() || f.hp() != hp {
		t.Fatalf("window: %+v", enc.Reaction)
	}
	result := f.act(combat.EncounterCuttingWords, srd521.CuttingWordsAttack, uuid.Nil, 6)
	words := receiptAs[srd521.CuttingWordsReceipt](t, result)
	if words.OutcomeAfter != "miss" || f.hp() != hp || !f.encounter().Active().Player || f.ledger().InspirationSpent != 1 {
		t.Fatalf("words: %+v hp %d", words, f.hp())
	}
	f.act(combat.EncounterRetreat, "", uuid.Nil)
	if *f.encounter().Space.DistanceFeet != 10 {
		t.Fatal("no step")
	}
}

func TestIntegrationGoliathAnswersAnOpportunityAttack(t *testing.T) {
	e := createdSpecies(t, "monk", "criminal", "a", "goliath", "stone")
	foe := e.startRoster("Bones", "skeleton", 50, 5)
	con := e.sheetOf(e.mira).Abilities["constitution"].Modifier.Value
	hp := e.playerHP()
	leaves := func(faces ...int) {
		t.Helper()
		e.dice.queue = faces
		e.action(combat.EncounterRetreat)
		e.dice.queue = nil
	}
	leaves(19, 6)
	if enc := e.encounter(); !enc.StonesEndurancePending() || !enc.LeavingPending() || e.playerHP() != hp {
		t.Fatalf("window: %+v", enc.Reaction)
	}
	e.dice.queue = []int{9 - con}
	r := receiptAs[srd521.StonesEnduranceReceipt](t, e.confirmTwice(e.request(e.giant(combat.EncounterStonesEndurance))))
	e.dice.queue = nil
	if r.DamageAfter != 0 || e.playerHP() != hp || !e.encounter().Active().Player || e.encounter().DistanceTo(foe) != 5 {
		t.Fatalf("endurance: %+v hp %d", r, e.playerHP())
	}

	// Storm's Thunder answers the damage once it is taken.
	e = createdSpecies(t, "monk", "criminal", "a", "goliath", "storm")
	foe = e.startRoster("Bones", "skeleton", 50, 5)
	hp = e.playerHP()
	leaves(19, 1)
	enc := e.encounter()
	if !enc.DamagedPending() || !enc.LeavingPending() || !enc.Reaction.Pending.Damaged.Thunder || e.playerHP() >= hp || enc.DistanceTo(foe) != 5 {
		t.Fatalf("thunder window: %+v hp %d", enc.Reaction, e.playerHP())
	}
	e.dice.queue = []int{5}
	thunder := e.confirmTwice(e.request(e.giant(combat.EncounterStormsThunder)))
	e.dice.queue = nil
	if e.npcHP(foe) != 45 || !e.encounter().Active().Player || e.encounter().Reaction.Pending != nil || !strings.Contains(thunder.Narrative, "You haven't moved yet") {
		t.Fatalf("thunder: foe %d %s", e.npcHP(foe), thunder.Narrative)
	}
	leaves()
	if e.encounter().DistanceTo(foe) != 10 {
		t.Fatal("no step after Storm's Thunder")
	}
}

// #2349 F04: Improve Fate answers the roll, then a Reaction may answer the hit
// that is left.
func TestIntegrationImproveFateAnswersAnOpportunityAttack(t *testing.T) {
	f := newBoonEncounter(t, srd521.FeatBoonOfFate, "strength", nil)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := f.hp()
	f.act(combat.EncounterRetreat, "", uuid.Nil, 10, 3)
	if enc := f.encounter(); !enc.FatePending() || !enc.LeavingPending() || f.hp() != hp || f.fateSpent() {
		t.Fatalf("window: %+v", enc.Reaction)
	}
	// 14 less 2 still hits Armor Class 11; nothing else can answer.
	result := f.act(combat.EncounterFate, srd521.FatePenalty, uuid.Nil, 1, 1)
	if bites := opportunityReceipts(t, result); len(bites) != 1 || bites[0].Outcome != "hit" || !f.fateSpent() || f.hp() == hp || !f.encounter().Active().Player || !f.encounter().Reaction.Available {
		t.Fatalf("improved: %+v hp %d of %d", bites, f.hp(), hp)
	}
	if *f.encounter().Space.DistanceFeet != 5 {
		t.Fatal("moved before the player's next step")
	}
}

// #2349 F04: Hellish Rebuke answers the damage of an Opportunity Attack.
func TestIntegrationHellishRebukeAnswersAnOpportunityAttack(t *testing.T) {
	e := newWarlockEnv(t, "Rebuke on leaving", warlockOptions{level: 5, charisma: 16}, "hellish-rebuke")
	rival := startWaveEncounter(t, e, false)
	hp := e.playerHP()
	turn, narrative := e.leaves(15)
	enc := e.encounter()
	if len(turn.NPC) != 1 || turn.NPC[0].Outcome != "hit" || e.playerHP() != hp-1 || !enc.DamagedPending() || !enc.LeavingPending() || !enc.Reaction.Pending.Damaged.Rebuke || enc.DistanceTo(rival) != 5 {
		t.Fatalf("window: %+v %+v", turn.NPC, enc.Reaction)
	}
	has(t, narrative, "You haven't moved yet", "Answer it with Hellish Rebuke")
	e.dice.face = 10
	cast := e.confirmTwice(e.request(e.rebuke(3)))
	e.dice.face = 3
	enc = e.encounter()
	if receiptAs[srd521.CohortCastReceipt](t, cast).Total != 40 || e.hp(rival) != "160" || !enc.Active().Player || enc.Reaction.Pending != nil || !enc.Budget.SpellSlotSpent || e.warlockLedger().PactSlotsSpent != 1 {
		t.Fatalf("rebuke: %s hp %s %+v", cast.Narrative, e.hp(rival), enc.Budget)
	}
	has(t, cast.Narrative, "You haven't moved yet")
	if turn, _ := e.leaves(15); len(turn.NPC) != 0 || e.encounter().DistanceTo(rival) != 10 {
		t.Fatalf("step: %+v", turn.NPC)
	}

	// Declined, the player's turn goes on as well.
	e.action(combat.EncounterApproach)
	e.hitPlayer(3)
	e.leaves(15)
	if declined := e.action(combat.EncounterDecline); !e.encounter().Active().Player || e.encounter().Reaction.Pending != nil || e.playerHP() != hp-2 {
		t.Fatalf("declined: %s hp %d", declined.Narrative, e.playerHP())
	}
}

// #2349 F04: a Berserker's Retaliation answers it with a melee attack.
func TestIntegrationRetaliationAnswersAnOpportunityAttack(t *testing.T) {
	f := newFeatureTable(t, "barbarian18")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"berserker"') WHERE id=$1`, f.actor)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 2, 2)
	hp, foe := f.hp(), f.foeHP()
	f.act(combat.EncounterRetreat, "", uuid.Nil, 20)
	if enc := f.encounter(); !enc.DamagedPending() || !enc.LeavingPending() || !enc.Reaction.Pending.Damaged.Retaliate || f.hp() != hp-1 {
		t.Fatalf("window: %+v hp %d", enc.Reaction, f.hp())
	}
	result := f.act(combat.EncounterReact, f.weapon.String(), f.target, 15, 4)
	attack, enc := receiptAs[srd521.AttackReceipt](t, result), f.encounter()
	if attack.Outcome != "hit" || f.foeHP() != foe-attack.Damage || !enc.Active().Player || enc.Reaction.Pending != nil || !enc.Budget.Action || enc.Reaction.Available {
		t.Fatalf("retaliation: %+v %+v", attack, enc.Budget)
	}
	f.act(combat.EncounterRetreat, "", uuid.Nil)
	if *f.encounter().Space.DistanceFeet != 10 {
		t.Fatal("no step")
	}

	// An Unarmed Strike answers it too, after the turn's action is gone.
	g := newFeatureTable(t, "barbarian18")
	g.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"berserker"') WHERE id=$1`, g.actor)
	g.openFoe()
	g.act(combat.EncounterStart, "", g.target, 18, 2, 2)
	g.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.Budget.Action = false; return nil })
	foe = g.foeHP()
	g.act(combat.EncounterRetreat, "", uuid.Nil, 20)
	p := g.previewIntent(game.ActionIntent{Kind: combat.EncounterReact, EntryID: srd521.UnarmedDamage})
	if text := strings.Join(p.Options, " "); !p.Available || !strings.Contains(text, "Retaliation") || strings.Contains(text, "Attack action") {
		t.Fatalf("unarmed: %q %+v", text, p)
	}
	strike := receiptAs[srd521.UnarmedReceipt](t, g.act(combat.EncounterReact, srd521.UnarmedDamage, g.target, 15))
	if enc := g.encounter(); strike.Attack == nil || g.foeHP() != foe-strike.Attack.Damage || !enc.Active().Player || enc.Reaction.Available || enc.Budget.Attacks != 0 {
		t.Fatalf("unarmed: %+v %+v", strike, enc.Budget)
	}
}
