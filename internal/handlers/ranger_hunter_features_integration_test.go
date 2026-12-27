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

// setTactics saves the cohort Hunter's chosen Defensive Tactics option.
func setTactics(f *featureTable, option string) {
	f.t.Helper()
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,defensive_tactics}',to_jsonb($2::text)) WHERE id=$1`, f.actor, option)
}

// armorTable is a level 7 Hunter with the chosen Defensive Tactics option and a
// foe whose Multiattack is two Slams (+4, 1d6 + 2) at 5 feet, its encounter
// started (initiative: the Ranger 18, the Armor 1).
func armorTable(t *testing.T, option string) *featureTable {
	t.Helper()
	f := newHunterTable(t, 7, srd521.Hunter, "")
	if option != "" {
		setTactics(f, option)
	}
	f.rosterFoe(srd521.FoeAnimatedArmor)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	return f
}

// #1009: Escape the Horde gives Opportunity Attacks against the Ranger
// Disadvantage, and only while chosen and only those attacks.
func TestIntegrationEscapeTheHordeDisadvantagesOpportunityAttacksOnly(t *testing.T) {
	retreat := game.ActionIntent{Kind: combat.EncounterRetreat}
	f := wolfTable(t, 7, srd521.Hunter, "", 100)
	setTactics(f, srd521.FeatureEscapeTheHorde)
	// A preview rolls nothing and writes nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(retreat)
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("retreat preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	// The Wolf's Opportunity Attack rolls two d20s, 15 and 3: the lower, 3 + 4 =
	// 7, misses Armor Class 12. A failed write rolls it all back.
	f.rollsBack(request, []int{15, 3}, actionStages...)
	request, result := f.races(request, 15, 3)
	bites := opportunityReceipts(t, result)
	if len(bites) != 1 || bites[0].Outcome != "miss" || !slices.Contains(bites[0].Disadvantage, srd521.EscapeTheHordeDisadvantage) || !slices.Contains(bites[0].SourceIDs, combat.OpportunitySource) || len(srd521.DefensiveTacticsSources(srd521.EscapeTheHordeDisadvantage)) != 1 || !slices.Contains(bites[0].SourceIDs, srd521.DefensiveTacticsSources(srd521.EscapeTheHordeDisadvantage)[0]) {
		t.Fatalf("Opportunity Attack: %+v", bites)
	}
	f.replays(request, result)

	// The Wolf's own attack on its turn is an ordinary attack: one d20 (15 + 4
	// hits), no Disadvantage, and no Reaction refunded.
	g := wolfTable(t, 7, srd521.Hunter, "", 100)
	setTactics(g, srd521.FeatureEscapeTheHorde)
	turn := npcReceipts(t, g.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6))
	if len(turn) != 1 || turn[0].Outcome != "hit" || len(turn[0].Disadvantage) != 0 {
		t.Fatalf("an ordinary attack: %+v", turn)
	}

	// Without the option, or with Multiattack Defense instead, the Opportunity
	// Attack is rolled plainly: one d20 15 hits for 8.
	for name, option := range map[string]string{"unchosen": "", "the other option": srd521.FeatureMultiattackDefense} {
		h := wolfTable(t, 7, srd521.Hunter, "", 100)
		if option != "" {
			setTactics(h, option)
		}
		bites := opportunityReceipts(t, h.act(combat.EncounterRetreat, "", uuid.Nil, 15, 6))
		if len(bites) != 1 || bites[0].Outcome != "hit" || bites[0].Damage != 8 || len(bites[0].Disadvantage) != 0 {
			t.Fatalf("%s: %+v", name, bites)
		}
	}
}

// #1010: Multiattack Defense gives the creature that hit the Ranger Disadvantage
// on its other attack rolls against it this turn, not the first hit, not another
// creature and not the next turn.
func TestIntegrationMultiattackDefenseFollowsTheCreatureThatHit(t *testing.T) {
	f := armorTable(t, srd521.FeatureMultiattackDefense)
	// The first Slam hits (d20 15, d6 3: 5 damage). The second rolls two d20s
	// (15 and 3) and takes the lower: 3 + 4 = 7 misses Armor Class 12.
	turn := npcReceipts(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 3, 15, 3))
	if len(turn) != 2 || turn[0].Outcome != "hit" || len(turn[0].Disadvantage) != 0 || turn[1].Outcome != "miss" || !slices.Contains(turn[1].Disadvantage, srd521.MultiattackDefenseDisadvantage) {
		t.Fatalf("Multiattack: %+v", turn)
	}
	// It lasts the creature's turn only: the list is clear for the next one, and
	// the next turn's first Slam has no Disadvantage again.
	if len(f.encounter().HitYou) != 0 {
		t.Fatalf("hit list after the turn: %v", f.encounter().HitYou)
	}
	turn = npcReceipts(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 3, 15, 3))
	if len(turn) != 2 || len(turn[0].Disadvantage) != 0 || turn[0].Outcome != "hit" || turn[1].Outcome != "miss" || !slices.Contains(turn[1].Disadvantage, srd521.MultiattackDefenseDisadvantage) {
		t.Fatalf("next turn: %+v", turn)
	}

	// When the first Slam misses, the second has no Disadvantage: a creature
	// that has not hit the Ranger gets none.
	g := armorTable(t, srd521.FeatureMultiattackDefense)
	turn = npcReceipts(t, g.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 15, 4))
	if len(turn) != 2 || turn[0].Outcome != "miss" || len(turn[1].Disadvantage) != 0 || turn[1].Outcome != "hit" {
		t.Fatalf("a miss first: %+v", turn)
	}

	// Escape the Horde chosen instead, or no option, gives the second Slam none.
	for name, option := range map[string]string{"the other option": srd521.FeatureEscapeTheHorde, "unchosen": ""} {
		h := armorTable(t, option)
		turn = npcReceipts(t, h.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 3, 15, 4))
		if len(turn) != 2 || len(turn[1].Disadvantage) != 0 || turn[1].Outcome != "hit" {
			t.Fatalf("%s: %+v", name, turn)
		}
	}

	// The record is saved with the encounter: a failed write loses it, and a
	// committed turn commits it once.
	k := armorTable(t, srd521.FeatureMultiattackDefense)
	request := k.request(k.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil)
	k.rollsBack(request, []int{15, 3, 15, 3}, actionStages...)
	request, result := k.races(request, 15, 3, 15, 3)
	k.replays(request, result)
}

// #994: Relentless Hunter keeps damage from breaking the Ranger's own Hunter's
// Mark Concentration: no Constitution save is rolled for it, and the mark holds.
func TestIntegrationRelentlessHunterProtectsHuntersMarkFromDamage(t *testing.T) {
	concentrating := func(f *featureTable) bool {
		return f.number(`SELECT (jsonb_typeof(stats#>'{srd521,casting,concentration}')='object')::int FROM player_characters WHERE id=$1`, f.actor) == 1
	}
	// Level 13: the Wolf's bite hits for 8 (d20 15, d6 6); no save die is rolled
	// (exactly two dice are queued) and the mark stays.
	f := wolfTable(t, 13, srd521.Hunter, "", 100)
	f.mark(f.target)
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	if f.hp() != 12+12*8-8 || !concentrating(f) || !strings.Contains(result.Narrative, "Relentless Hunter") {
		t.Fatalf("level 13: hp %d concentrating %v: %s", f.hp(), concentrating(f), result.Narrative)
	}
	// Level 12 has no such feature: the same bite makes the save (DC 10), and a
	// natural 1 plus the modifiers fails it, ending the mark.
	g := wolfTable(t, 12, srd521.Hunter, "", 100)
	g.mark(g.target)
	lost := g.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6, 1)
	if concentrating(g) {
		t.Fatalf("level 12 kept its mark through a failed save: %s %s", lost.Narrative, string(lost.AppliedToolCalls[0].Result))
	}
}

// #997: Feral Senses' Blindsight sees an Invisible foe within 30 feet, so an
// attack on it has no Disadvantage; level 17 has no such sense.
func TestIntegrationFeralSensesSeesAnInvisibleFoeInRange(t *testing.T) {
	invisible := func(f *featureTable) {
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			for i := range e.Actors {
				if !e.Actors[i].Player {
					after, err := e.Actors[i].WithInstance(srd521.ConditionInstance{ID: "invisibility-test", Condition: srd521.ConditionInvisible, Source: unarmedTestSource})
					if err != nil {
						return err
					}
					e.Actors[i].Conditions = after
				}
			}
			return nil
		})
	}
	sheet := wolfTable(t, 18, srd521.Hunter, "", 100).sheet()
	if srd521.BlindsightFeet(sheet) != 30 {
		t.Fatalf("the level 18 sheet has %d feet of Blindsight", srd521.BlindsightFeet(sheet))
	}
	// Level 18: one d20 (15 hits) and the d8 (4): the Invisible Wolf is perceived.
	f := wolfTable(t, 18, srd521.Hunter, "", 100)
	invisible(f)
	attack := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, f.weapon.String(), f.target, 15, 4))
	if attack.Outcome != "hit" || len(attack.Disadvantage) != 0 {
		t.Fatalf("level 18: %+v", attack)
	}
	// Level 17 has no Blindsight: two d20s (15 and 2), the lower counts: 2 + 9 = 11 misses Armor Class 12.
	g := wolfTable(t, 17, srd521.Hunter, "", 100)
	invisible(g)
	attack = receiptAs[srd521.AttackReceipt](t, g.act(srd521.MartialAttack, g.weapon.String(), g.target, 15, 2))
	if attack.Outcome != "miss" || len(attack.Disadvantage) == 0 {
		t.Fatalf("level 17: %+v", attack)
	}
}

// veilTable is a level of class feature Ranger (Wisdom 12, so one use) facing a
// Wolf at 5 feet with its encounter started (initiative: the Ranger 18, the Wolf 1).
func veilTable(t *testing.T, level int) *featureTable {
	t.Helper()
	f := newResourceTable(t, "ranger", level, 10)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	return f
}

// #995: Nature's Veil spends a use and a Bonus Action for Invisible until the
// end of the Ranger's next turn, and hides nothing else.
func TestIntegrationNaturesVeilIsInvisibleUntilTheEndOfTheNextTurn(t *testing.T) {
	f := veilTable(t, 14)
	veil := game.ActionIntent{Kind: combat.EncounterNaturesVeil}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(veil)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.FeatureNaturesVeil, Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// Anything with a field of its own is refused.
	for _, forged := range []game.ActionIntent{{Kind: combat.EncounterNaturesVeil, EntryID: "x"}, {Kind: combat.EncounterNaturesVeil, Ability: "dexterity"}, {Kind: combat.EncounterNaturesVeil, SlotLevel: 1}} {
		if q := f.previewIntent(forged); q.Available {
			t.Fatalf("a forged intent was available: %+v", forged)
		}
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	r := receiptAs[srd521.NaturesVeilReceipt](t, result)
	if r.UsesBefore != 1 || r.UsesAfter != 0 || r.StartRound != 1 || r.EndsRound != 2 || f.ledger().NaturesVeilSpent != 1 || !strings.Contains(result.Narrative, "Invisible") {
		t.Fatalf("Veil: %+v spent %d: %s", r, f.ledger().NaturesVeilSpent, result.Narrative)
	}
	f.replays(request, result)
	e := f.encounter()
	if e.VeilOf(f.actor) == nil || e.Budget.BonusAction || !e.Active().Player {
		t.Fatalf("encounter after the Veil: %+v", e.Budget)
	}
	// The Wolf can't see the Invisible Ranger: its attack rolls two d20s (15 and
	// 3), and the lower misses. It hides nothing else: no Hide check, no location.
	turn := npcReceipts(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 3))
	if len(turn) != 1 || turn[0].Outcome != "miss" || len(turn[0].Disadvantage) == 0 {
		t.Fatalf("the Wolf's attack: %+v", turn)
	}
	// Still Invisible on the Ranger's next turn: a second use is refused (none
	// left, and it is already active), and the Veil holds until that turn ends.
	if f.encounter().VeilOf(f.actor) == nil {
		t.Fatal("the Veil ended before the next turn did")
	}
	f.refused(veil, "No Nature's Veil use remains")
	turn = npcReceipts(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 3))
	if f.encounter().VeilOf(f.actor) != nil {
		t.Fatal("the Veil outlasted the end of the Ranger's next turn")
	}
	// The Wolf's attack after that turn ended was rolled plainly (d20 15, d6 3,
	// no Disadvantage): the Ranger was visible again.
	if len(turn) != 1 || turn[0].Outcome != "hit" || len(turn[0].Disadvantage) != 0 {
		t.Fatalf("after the Veil: %+v", turn)
	}
}

func TestIntegrationNaturesVeilRefusesWhatItCannotDo(t *testing.T) {
	// Level 13 has none, and a Ranger without a use or a Bonus Action is refused.
	veil := game.ActionIntent{Kind: combat.EncounterNaturesVeil}
	veilTable(t, 13).refused(veil, "level 14")
	f := veilTable(t, 14)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,natures_veil_spent}','1') WHERE id=$1`, f.actor)
	f.refused(veil, "No Nature's Veil use remains")
	g := veilTable(t, 14)
	g.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.Budget.BonusAction = false
		return nil
	})
	g.refused(veil, "Bonus Action is already spent")
	// Outside an encounter there are no turns, so it is not played.
	h := newResourceTable(t, "ranger", 14, 10)
	h.refused(veil, "works only in a fight")
}

// #985: Favored Enemy casts Hunter's Mark at level 1 with no spell slot, a use
// at a time, and a cast with a slot spends the slot and no use.
func TestIntegrationFavoredEnemyCastsHuntersMarkWithoutASlot(t *testing.T) {
	free := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.HuntersMarkSpell + ":" + srd521.CohortFavoredEnemy, SlotLevel: 1}
	f := wolfTable(t, 5, "", "", 100)
	f.spellRuled(f.target)
	spent := func() int {
		return f.number(`SELECT COALESCE((stats#>>'{srd521,casting,spell_cohort,favored_enemy_spent}')::int,0) FROM player_characters WHERE id=$1`, f.actor)
	}
	slots := func() string {
		var raw string
		f.must(testPool.QueryRow(t.Context(), `SELECT (stats#>'{srd521,casting,spell_cohort,slots}')::text FROM player_characters WHERE id=$1`, f.actor).Scan(&raw))
		return raw
	}
	sheet := f.sheet()
	if got := f.resources(sheet)["favored-enemy"]; got != "3/3" {
		t.Fatalf("resources: %v", f.resources(sheet))
	}
	slotsBefore := slots()
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(free)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.FeatureFavoredEnemy, Amount: 1}) || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	cast := receiptAs[srd521.CohortCastReceipt](t, result)
	if spent() != 1 || slots() != slotsBefore || cast.SlotLevel != 1 || cast.SlotsAfter != cast.SlotsBefore || !strings.Contains(cast.Reason, "Favored Enemy") {
		t.Fatalf("cast: %+v spent %d slots %s", cast, spent(), slots())
	}
	f.replays(request, result)
	if spent() != 1 {
		t.Fatalf("a replay spent again: %d", spent())
	}
	// The mark is on the Wolf for the base hour, never a higher slot's duration.
	var c struct{ StartedAt, ExpiresAt int }
	f.must(testPool.QueryRow(t.Context(), `SELECT (stats#>>'{srd521,casting,concentration,started_at}')::int,(stats#>>'{srd521,casting,concentration,expires_at}')::int FROM player_characters WHERE id=$1`, f.actor).Scan(&c.StartedAt, &c.ExpiresAt))
	if c.ExpiresAt-c.StartedAt != srd521.HuntersMarkSeconds(1) {
		t.Fatalf("duration %d", c.ExpiresAt-c.StartedAt)
	}
	// Never upcast: a higher slot level is refused as a Favored Enemy cast.
	for slot, want := range map[int]string{0: "needs a level 1 or higher slot", 2: "level 1 only", 3: "level 1 only"} {
		bad := free
		bad.SlotLevel = slot
		f.refused(bad, want)
	}
	// The other uses go, then it is refused, and a slot cast still works (the
	// Bonus Action returns each turn).
	for range 2 {
		f.passTurn(1)
		f.roll(f.request(f.previewIntent(free), f.target))
	}
	if spent() != 3 {
		t.Fatalf("spent %d", spent())
	}
	f.passTurn(1)
	f.refused(free, "No Favored Enemy use remains")
	slotCast := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.HuntersMarkSpell, SlotLevel: 1}
	if q := f.previewIntent(slotCast); !q.Available || !slices.Contains(q.Costs, game.ActionCost{ResourceID: "spell-slot-1", Amount: 1}) {
		t.Fatalf("slot cast: %+v", q)
	}
	f.roll(f.request(f.previewIntent(slotCast), f.target))
	if spent() != 3 || slots() == slotsBefore {
		t.Fatalf("slot cast spent a use or no slot: %d %s", spent(), slots())
	}
}

// Favored Enemy is a Ranger's: a Cleric and a Ranger fixture that holds another
// spell are not offered it.
func TestIntegrationFavoredEnemyIsOnlyHuntersMarkOfARanger(t *testing.T) {
	f := wolfTable(t, 5, "", "", 100)
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: "cure-wounds:" + srd521.CohortFavoredEnemy, SlotLevel: 1}, "")
}

// slamTable is a Hunter of level (Ranger HP: 12 + 8 for each later level) of
// the chosen subclass facing the Animated Armor, whose Multiattack is two Slams
// (+4, 1d6 + 2 Bludgeoning) at Armor Class 12, with its encounter started.
func slamTable(t *testing.T, level int, subclass string) *featureTable {
	t.Helper()
	f := newHunterTable(t, level, subclass, "")
	f.rosterFoe(srd521.FoeAnimatedArmor)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	return f
}

// #1012: Superior Hunter's Defense answers a hit that damaged the Hunter with
// its Reaction: Resistance to that damage type until the end of the turn, the
// trigger damage halved, and the foe's next Slam of the same type halved too.
func TestIntegrationSuperiorHuntersDefenseGivesResistanceUntilTheEndOfTheTurn(t *testing.T) {
	f := slamTable(t, 15, srd521.Hunter)
	max := 12 + 14*8
	// The first Slam hits (d20 15, d6 3: 5 damage) and opens the Reaction window
	// before the second Slam is rolled.
	first := npcReceipts(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 3))
	e := f.encounter()
	if len(first) != 1 || first[0].Damage != 5 || !e.DamagedPending() || !e.Reaction.Pending.Damaged.Defense || e.Reaction.Pending.Damaged.HPLost != 5 || f.hp() != max-5 {
		t.Fatalf("first Slam: %+v hp %d pending %+v", first, f.hp(), e.Reaction)
	}
	defense := game.ActionIntent{Kind: combat.EncounterHuntersDefense}
	// A preview rolls and writes nothing, and it names the halving.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(defense)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "reaction", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "halved to 2") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, forged := range []game.ActionIntent{{Kind: combat.EncounterHuntersDefense, EntryID: "x"}, {Kind: combat.EncounterHuntersDefense, SlotLevel: 1}} {
		if q := f.previewIntent(forged); q.Available {
			t.Fatalf("a forged intent was available: %+v", forged)
		}
	}
	request := f.request(p, uuid.Nil)
	// The resumed second Slam (d20 15, d6 5: 7 Bludgeoning) is halved to 3. A
	// failed write rolls all of it back.
	f.rollsBack(request, []int{15, 5}, actionStages...)
	request, result := f.races(request, 15, 5)
	r := receiptAs[srd521.HuntersDefenseReceipt](t, result)
	if r.DamageType != "bludgeoning" || r.Taken != 5 || r.After != 2 || r.Restored != 3 || !strings.Contains(result.Narrative, "Resistance to bludgeoning") {
		t.Fatalf("receipt: %+v: %s", r, result.Narrative)
	}
	f.replays(request, result)
	second := npcReceipts(t, result)
	if len(second) == 0 || second[len(second)-1].Damage != 3 || second[len(second)-1].Resistance == nil {
		t.Fatalf("second Slam: %+v", second)
	}
	// 5 taken, 3 given back, then the second Slam's 7 halved to 3.
	if f.hp() != max-5+3-3 || !strings.Contains(result.Narrative, "One reaction spent") || f.encounter().Defense != nil {
		t.Fatalf("hp %d defense %+v: %s", f.hp(), f.encounter().Defense, result.Narrative)
	}
	// It ends with the turn: the next turn's first Slam is whole again (the
	// Reaction returned and opens the window anew).
	next := npcReceipts(t, f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 4))
	if len(next) != 1 || next[0].Damage != 6 || next[0].Resistance != nil {
		t.Fatalf("the next turn's Slam: %+v", next)
	}
}

func TestIntegrationSuperiorHuntersDefenseRefusesWhatItCannotAnswer(t *testing.T) {
	// Declining spends nothing, and the creature's turn resumes: the second Slam
	// is whole (d20 15, d6 5: 7 damage).
	f := slamTable(t, 15, srd521.Hunter)
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 3)
	before := f.hp()
	result := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterDecline}), uuid.Nil), 15, 5)
	if f.hp() != before-7 || !f.encounter().Reaction.Available || strings.Contains(result.Narrative, "Superior Hunter") && !strings.Contains(result.Narrative, "declined") {
		t.Fatalf("decline: hp %d: %s", f.hp(), result.Narrative)
	}
	// With the reaction spent, with no Hunter, and below level 15 there is no
	// window and nothing to answer.
	for name, g := range map[string]*featureTable{"level 14": slamTable(t, 14, srd521.Hunter), "no subclass": slamTable(t, 15, "")} {
		g.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 3, 15, 3)
		if g.encounter().DamagedPending() {
			t.Fatalf("%s opened a window", name)
		}
		g.refused(game.ActionIntent{Kind: combat.EncounterHuntersDefense}, "No eligible reaction")
	}
	// A hit that took no Hit Points from a Hunter already Resistant gives nothing
	// to halve: the rules refuse it.
	sheet := slamTable(t, 15, srd521.Hunter).sheet()
	resisted := &srd521.AttackReceipt{Outcome: "hit", DamageType: "bludgeoning", Resistance: &srd521.ResistanceReceipt{}}
	if reason := srd521.HuntersDefenseReason(sheet, resisted, 4); !strings.Contains(reason, "already have Resistance") {
		t.Fatalf("a resisted hit: %q", reason)
	}
}
