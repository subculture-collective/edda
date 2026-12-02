//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// newHunterTable is the spatial campaign with its Fighter replaced by an
// isolated spell cohort Ranger of level that chose the subclass and Hunter's
// Prey (Strength 16, Dexterity 14), holding a Longsword. It has no foe yet.
func newHunterTable(t *testing.T, level int, subclass, prey string) *featureTable {
	t.Helper()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	slots := srd521.RangerSlots(level)
	slotJSON, err := json.Marshal(slots[:])
	f.must(err)
	stats := fmt.Sprintf(`{"srd521":{"class":"ranger","abilities":{"strength":16,"dexterity":14,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["survival","stealth","perception"],"armor":"none","hit_dice":%d,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"ranger-spell-cohort-isolated-v1","isolated_entitlement":true,"subclass":%q,"hunters_prey":%q,"spells":["hunters-mark"],"slots":%s}}},"custom":{"keep":7}}`, level, subclass, prey, slotJSON)
	hp := 12 + (level-1)*8
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=$3,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, stats, hp, level, classLevelXP[level])
	return f
}

// mark saves the Ranger's own live Hunter's Mark on creature.
func (f *featureTable) mark(creature uuid.UUID) {
	f.t.Helper()
	now := f.clock()
	concentration := fmt.Sprintf(`{"id":"%s","spell":"hunters-mark","started_at":%d,"expires_at":%d,"recipient_ids":["%s"]}`, uuid.New(), now, now+srd521.HuntersMarkSeconds(3), creature)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,concentration}',$2::jsonb) WHERE id=$1`, f.actor, concentration)
}

// knownMaxHP gives every foe in the encounter a trusted maximum of max Hit
// Points, which Colossus Slayer reads.
func (f *featureTable) knownMaxHP(max int) {
	f.t.Helper()
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			if !e.Actors[i].Player {
				e.Actors[i].MaxHP = max
			}
		}
		return nil
	})
}

// wolfTable is a Hunter facing a Wolf of hp Hit Points at 5 feet with its
// encounter started (initiative: the Ranger 18, the Wolf 1).
func wolfTable(t *testing.T, level int, subclass, prey string, hp int) *featureTable {
	t.Helper()
	f := newHunterTable(t, level, subclass, prey)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=$2 WHERE id=$1`, f.target, hp)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	return f
}

// passTurn ends the Ranger's turn; each Wolf in the fight attacks and misses (a
// natural 1).
func (f *featureTable) passTurn(wolves int) {
	f.t.Helper()
	faces := make([]int, wolves)
	for i := range faces {
		faces[i] = 1
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), faces...)
}

// Hunter is chosen at Ranger level 3 only, and a Hunter below it, another
// subclass and a total level that is not the Ranger's own grant nothing.
func TestIntegrationHunterIsChosenAtRangerLevelThree(t *testing.T) {
	c := newChoiceTable(t, "ranger", 3, 28, 900)
	for _, entry := range []string{"", "champion", "berserker", "hunter,beast-master"} {
		if preview := c.prepare(game.ActionIntent{Kind: srd521.ChooseSubclass, EntryID: entry}); preview.Available {
			t.Fatalf("a Ranger was offered %q: %+v", entry, preview)
		}
	}
	receipt := confirmChoiceOnce(t, c, game.ActionIntent{Kind: srd521.ChooseSubclass, EntryID: "hunter"})
	want := []string{"srd-5.2.1:character/feature/ranger/hunter/hunters-lore", "srd-5.2.1:character/feature/ranger/hunter/hunters-prey"}
	if !slices.Equal(receipt.GrantIDs, want) {
		t.Fatalf("Hunter grants at Ranger level 3: %+v", receipt)
	}
	// Level 2 has no subclass choice at all.
	if preview := newChoiceTable(t, "ranger", 2, 20, 300).prepare(game.ActionIntent{Kind: srd521.ChooseSubclass, EntryID: "hunter"}); preview.Available {
		t.Fatalf("Hunter at Ranger level 2: %+v", preview)
	}
	// Each chosen Hunter feature follows the Ranger's own level: Defensive
	// Tactics from 7, never from total character level.
	for level, features := range map[int][]string{3: {"hunters-lore", "hunters-prey"}, 7: {"hunters-lore", "hunters-prey", "defensive-tactics"}} {
		sheet := newHunterTable(t, level, srd521.Hunter, srd521.FeatureColossusSlayer).sheet()
		var ids []string
		for _, capability := range sheet.Capabilities {
			ids = append(ids, capability.ID)
		}
		for _, id := range features {
			if !slices.Contains(ids, id) {
				t.Fatalf("level %d lacks %s: %v", level, id, ids)
			}
		}
		if slices.Contains(ids, "defensive-tactics") != (level >= 7) || slices.Contains(ids, srd521.FeatureHordeBreaker) {
			t.Fatalf("level %d: %v", level, ids)
		}
	}
}

// Colossus Slayer adds 1d8 of the weapon's type to a hit on a creature missing
// Hit Points, once per turn, and says nothing of a full-Hit-Point creature.
func TestIntegrationColossusSlayer(t *testing.T) {
	f := wolfTable(t, 3, srd521.Hunter, srd521.FeatureColossusSlayer, 60)
	f.knownMaxHP(100)
	sword := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: f.weapon.String()}
	p := f.previewIntent(sword)
	if !strings.Contains(strings.Join(p.Options, " "), "Colossus Slayer") {
		t.Fatalf("preview: %v", p.Options)
	}
	// A preview rolls nothing and writes nothing.
	before := campaignSnapshot(t, f.campaign)
	f.previewIntent(sword)
	if campaignSnapshot(t, f.campaign) != before {
		t.Fatal("the preview wrote")
	}
	request := f.request(p, f.target)
	// d20 15 hits the Wolf (Armor Class 12); the Longsword's d8 rolls 4, +3
	// Strength; Colossus Slayer's d8 is 5.
	result := f.roll(request, 15, 4, 5)
	attack := receiptAs[srd521.AttackReceipt](t, result)
	if attack.Outcome != "hit" || attack.Damage != 7 || attack.ColossusSlayer == nil || attack.ColossusSlayer.Damage != 5 || !slices.Equal(attack.ColossusSlayer.Dice, []int{5}) || attack.ColossusSlayer.DamageType != "slashing" || attack.ColossusSlayer.Taken != 5 {
		t.Fatalf("hit: %+v %+v", attack, attack.ColossusSlayer)
	}
	if got := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target); got != 48 || !f.encounter().Budget.ColossusSlayerUsed || !strings.Contains(result.Narrative, "Colossus Slayer adds 5") {
		t.Fatalf("hp %d: %s", got, result.Narrative)
	}
	// Replay returns the same result without rolling again or charging again.
	f.replays(request, result)
	// The next turn it works again: once per turn, not once per fight.
	f.passTurn(1)
	if f.encounter().Budget.ColossusSlayerUsed {
		t.Fatal("the use carried to the next turn")
	}
	again := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, f.weapon.String(), f.target, 15, 4, 2))
	if again.ColossusSlayer == nil || again.ColossusSlayer.Damage != 2 {
		t.Fatalf("next turn: %+v", again)
	}
	// A miss adds nothing and spends nothing.
	f.passTurn(1)
	miss := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, f.weapon.String(), f.target, 2))
	if miss.Outcome != "miss" || miss.ColossusSlayer != nil || f.encounter().Budget.ColossusSlayerUsed {
		t.Fatalf("miss: %+v", miss)
	}
}

func TestIntegrationColossusSlayerNeedsAMissingHitPointAndTheChosenOption(t *testing.T) {
	full := wolfTable(t, 3, srd521.Hunter, srd521.FeatureColossusSlayer, 100)
	full.knownMaxHP(100)
	result := full.act(srd521.MartialAttack, full.weapon.String(), full.target, 15, 4)
	attack := receiptAs[srd521.AttackReceipt](t, result)
	if attack.Outcome != "hit" || attack.ColossusSlayer != nil || full.encounter().Budget.ColossusSlayerUsed {
		t.Fatalf("a full-HP creature: %+v", attack)
	}
	// Nothing about its Hit Points reaches the narrative or the receipt.
	raw, err := json.Marshal(result.AppliedToolCalls)
	full.must(err)
	for _, text := range []string{result.Narrative, string(raw)} {
		for _, leak := range []string{"Colossus", "missing", "maximum", "full"} {
			if strings.Contains(strings.ToLower(text), strings.ToLower(leak)) {
				t.Fatalf("%q reached the player: %s", leak, text)
			}
		}
	}
	// A creature whose maximum is not a trusted fact is never "missing" any.
	unknown := wolfTable(t, 3, srd521.Hunter, srd521.FeatureColossusSlayer, 60)
	if attack := receiptAs[srd521.AttackReceipt](t, unknown.act(srd521.MartialAttack, unknown.weapon.String(), unknown.target, 15, 4)); attack.ColossusSlayer != nil {
		t.Fatalf("an unknown maximum: %+v", attack)
	}
	// Horde Breaker's Hunter, an unchosen Hunter and a plain Ranger have none.
	for name, c := range map[string][2]string{"horde breaker": {srd521.Hunter, srd521.FeatureHordeBreaker}, "no prey": {srd521.Hunter, ""}, "no subclass": {"", ""}} {
		f := wolfTable(t, 5, c[0], c[1], 60)
		f.knownMaxHP(100)
		if attack := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, f.weapon.String(), f.target, 15, 4)); attack.ColossusSlayer != nil {
			t.Fatalf("%s: %+v", name, attack)
		}
	}
}

// Precise Hunter gives Advantage against the Ranger's own current mark, and
// Foe Slayer makes that mark's damage die a d10.
func TestIntegrationPreciseHunterAndForeSlayer(t *testing.T) {
	f := wolfTable(t, 20, srd521.Hunter, srd521.FeatureColossusSlayer, 100)
	f.mark(f.target)
	sword := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: f.weapon.String()}
	if p := f.previewIntent(sword); !p.Available {
		t.Fatalf("preview: %+v", p)
	}
	// Advantage rolls two d20s (3 and 15: the 15 counts), then the Longsword's
	// d8 and Foe Slayer's d10 (9); the creature is at full Hit Points, so Colossus
	// Slayer rolls nothing.
	result := f.act(srd521.MartialAttack, f.weapon.String(), f.target, 3, 15, 4, 9)
	attack := receiptAs[srd521.AttackReceipt](t, result)
	if attack.Outcome != "hit" || !slices.Contains(attack.Advantage, srd521.PreciseHunterAdvantage) || attack.Die != 15 {
		t.Fatalf("advantage: %+v", attack)
	}
	if mark := attack.HuntersMark; mark == nil || mark.Damage != 9 || !slices.Equal(mark.Dice, []int{9}) {
		t.Fatalf("Foe Slayer: %+v", attack.HuntersMark)
	}
	if got := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target); got != 100-7-9 {
		t.Fatalf("hp %d", got)
	}
}

func TestIntegrationPreciseHunterNeedsTheOwnCurrentMark(t *testing.T) {
	roll := func(f *featureTable) *srd521.AttackReceipt {
		attack := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, f.weapon.String(), f.target, 15, 4))
		return &attack
	}
	// A mark on nothing in the fight, on another creature, or none at all.
	f := wolfTable(t, 17, srd521.Hunter, srd521.FeatureHordeBreaker, 100)
	f.mark(uuid.New())
	if a := roll(f); slices.Contains(a.Advantage, srd521.PreciseHunterAdvantage) || a.HuntersMark != nil {
		t.Fatalf("a mark on another creature: %+v", a)
	}
	f = wolfTable(t, 17, srd521.Hunter, srd521.FeatureHordeBreaker, 100)
	if a := roll(f); slices.Contains(a.Advantage, srd521.PreciseHunterAdvantage) {
		t.Fatalf("no mark: %+v", a)
	}
	// An expired mark: the campaign clock is past it.
	f = wolfTable(t, 17, srd521.Hunter, srd521.FeatureHordeBreaker, 100)
	f.mark(f.target)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,casting,concentration,started_at}','0'),'{srd521,casting,concentration,expires_at}',to_jsonb($2::int)) WHERE id=$1`, f.actor, srd521.HuntersMarkSeconds(3))
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,5,8,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=5`, f.campaign)
	if a := roll(f); slices.Contains(a.Advantage, srd521.PreciseHunterAdvantage) || a.HuntersMark != nil {
		t.Fatalf("an expired mark: %+v", a)
	}
	// Level 16 has no Precise Hunter, and its mark is still a d6.
	f = wolfTable(t, 16, srd521.Hunter, srd521.FeatureHordeBreaker, 100)
	f.mark(f.target)
	a := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, f.weapon.String(), f.target, 15, 4, 6))
	if slices.Contains(a.Advantage, srd521.PreciseHunterAdvantage) || a.HuntersMark == nil || a.HuntersMark.Damage != 6 {
		t.Fatalf("level 16: %+v", a)
	}
}

// Hunter's Lore names the defenses of the creature the Ranger's own mark is on,
// and only those.
func TestIntegrationHuntersLoreDisclosesTheMarkedCreaturesDefenses(t *testing.T) {
	f := newHunterTable(t, 3, srd521.Hunter, srd521.FeatureColossusSlayer)
	f.rosterFoe(srd521.FoeZombie)
	f.exec(`UPDATE npcs SET hp=22 WHERE id=$1`, f.target)
	sword := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: f.weapon.String()}
	lore := func() string {
		p := f.previewIntent(sword)
		if !p.Available {
			t.Fatalf("preview: %+v", p)
		}
		return strings.Join(p.Options, " ")
	}
	if strings.Contains(lore(), "Hunter's Lore") {
		t.Fatal("lore without a mark")
	}
	f.mark(f.target)
	got := lore()
	if !strings.Contains(got, "Hunter's Lore: Practice foe has damage Immunities: poison;") || !strings.Contains(got, "condition Immunities: exhaustion, poisoned") {
		t.Fatalf("lore: %s", got)
	}
	// No Hit Points and no stat block beyond the defenses.
	_, sentence, _ := strings.Cut(got, "Hunter's Lore:")
	for _, leak := range []string{"22", "Hit Points", "HP", "Armor Class", "Constitution", "Speed"} {
		if strings.Contains(sentence, leak) {
			t.Fatalf("lore discloses %q: %s", leak, sentence)
		}
	}
	// The mark moved to another creature takes the lore away.
	f.mark(uuid.New())
	if strings.Contains(lore(), "Hunter's Lore") {
		t.Fatal("lore after the mark moved")
	}
	// A Ranger that did not choose Hunter has none, with its mark on the foe.
	plain := newHunterTable(t, 5, "", "")
	plain.rosterFoe(srd521.FoeZombie)
	plain.mark(plain.target)
	if p := plain.previewIntent(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: plain.weapon.String()}); !p.Available || strings.Contains(strings.Join(p.Options, " "), "Hunter's Lore") {
		t.Fatalf("no Hunter: %+v", p)
	}
}

// packHunterTable is a Hunter facing two Wolves of one group, each 5 feet away
// and, when near, ruled within 5 feet of the other, with its encounter started.
func packHunterTable(t *testing.T, prey string, near bool) (*featureTable, uuid.UUID) {
	t.Helper()
	f := newHunterTable(t, 3, srd521.Hunter, prey)
	var second uuid.UUID
	f.must(testPool.QueryRow(t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id) SELECT campaign_id,'Second wolf',100,location_id FROM npcs WHERE id=$1 RETURNING id`, f.target).Scan(&second))
	f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved)VALUES($1,2,'Howl','game_action','A second wolf joins.',ARRAY[$2]::uuid[])`, f.campaign, second)
	if near {
		f.packFacts(f.target, 5, second)
	} else {
		f.packFacts(f.target, 5, uuid.New())
	}
	f.packFacts(second, 5)
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart, EntryID: f.weapon.String()})
	f.roll(f.request(start, f.target), 18, 1, 1)
	return f, second
}

func TestIntegrationHordeBreakerSecondAttack(t *testing.T) {
	f, second := packHunterTable(t, srd521.FeatureHordeBreaker, true)
	horde := attackIntent(f.weapon, "horde-"+second.String())
	p := f.previewIntent(horde)
	if !p.Available || len(p.Targets) != 2 || !strings.Contains(strings.Join(p.Options, " "), "Horde Breaker") || len(p.Costs) != 1 || p.Costs[0].ResourceID != "attack-action" {
		t.Fatalf("preview: %+v", p)
	}
	f.refused(attackIntent(f.weapon, "horde-"+uuid.NewString()), "Horde Breaker target")
	// The first attack misses (d20 2) and the second hits (d20 14, d8 3): no hit
	// is needed, and no second action is spent.
	request := f.request(p, f.target)
	result := f.roll(request, 2, 14, 3)
	first := receiptAs[srd521.AttackReceipt](t, result)
	again := first.HordeBreaker
	if first.Outcome != "miss" || again == nil || again.Outcome != "hit" || again.Damage != 6 || again.TargetID != second.String() || again.Target != "Second wolf" {
		t.Fatalf("horde: %+v %+v", first, again)
	}
	if hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target); hp != 100 {
		t.Fatalf("first hp %d", hp)
	}
	if hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, second); hp != 94 || !strings.Contains(result.Narrative, "Horde Breaker:") {
		t.Fatalf("second hp %d: %s", hp, result.Narrative)
	}
	e := f.encounter()
	if !e.Budget.HordeBreakerUsed || !e.AttackedThisTurn(f.target) || !e.AttackedThisTurn(second) || e.Focus != f.target || e.Budget.Action {
		t.Fatalf("after Horde Breaker: %+v focus %s", e.Budget, e.Focus)
	}
	f.replays(request, result)
	// Once on each of the Hunter's turns: the next turn has it again.
	// Pack Tactics: each Wolf next to another rolls two d20s.
	f.passTurn(4)
	if used := f.encounter().Budget; used.HordeBreakerUsed || used.Attacked != "" {
		t.Fatalf("the next turn: %+v", used)
	}
	if p := f.previewIntent(attackIntent(f.weapon, "horde-"+second.String())); !p.Available {
		t.Fatalf("next turn: %+v", p)
	}
}

func TestIntegrationHordeBreakerRefusesWhatItCannotDo(t *testing.T) {
	// Only a Hunter that chose it.
	f, second := packHunterTable(t, srd521.FeatureColossusSlayer, true)
	f.refused(attackIntent(f.weapon, "horde-"+second.String()), "Horde Breaker needs a Hunter")
	// A creature not within 5 feet of the first target is not attacked, and the
	// first attack still resolves.
	f, second = packHunterTable(t, srd521.FeatureHordeBreaker, false)
	result := f.roll(f.request(f.previewIntent(attackIntent(f.weapon, "horde-"+second.String())), f.target), 15, 4)
	first := receiptAs[srd521.AttackReceipt](t, result)
	if first.Outcome != "hit" || first.HordeBreaker != nil || !strings.Contains(result.Narrative, "Horde Breaker has no effect") || f.number(`SELECT hp FROM npcs WHERE id=$1`, second) != 100 || f.encounter().Budget.HordeBreakerUsed {
		t.Fatalf("far creature: %+v %s", first, result.Narrative)
	}
	// A creature already attacked this turn is not a legal choice.
	f, second = packHunterTable(t, srd521.FeatureHordeBreaker, true)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		e.NoteAttacked(second)
		return nil
	})
	f.refused(attackIntent(f.weapon, "horde-"+second.String()), "already attacked that creature")
}

// A failed write rolls the whole attack back, Horde Breaker's second attack and
// the Colossus Slayer damage included, and two racing confirmations commit once.
func TestIntegrationHunterAttacksRollBackAndCommitOnce(t *testing.T) {
	f, second := packHunterTable(t, srd521.FeatureHordeBreaker, true)
	request := f.request(f.previewIntent(attackIntent(f.weapon, "horde-"+second.String())), f.target)
	f.rollsBack(request, []int{15, 4, 14, 3}, [2]string{"npcs", "UPDATE"}, [2]string{"turn_attempts", "INSERT"})
	winner, result := f.races(request, 15, 4, 14, 3)
	if first := receiptAs[srd521.AttackReceipt](t, result); first.HordeBreaker == nil || winner.ActionID == uuid.Nil {
		t.Fatalf("race winner: %+v", first)
	}
	if f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1 AND hp<100`, f.campaign) != 2 {
		t.Fatal("the committed attack did not damage both creatures once")
	}

	g := wolfTable(t, 3, srd521.Hunter, srd521.FeatureColossusSlayer, 60)
	g.knownMaxHP(100)
	colossus := g.request(g.previewIntent(game.ActionIntent{Kind: srd521.MartialAttack, EntryID: g.weapon.String()}), g.target)
	g.rollsBack(colossus, []int{15, 4, 5}, [2]string{"npcs", "UPDATE"}, [2]string{"turn_attempts", "INSERT"})
	g.races(colossus, 15, 4, 5)
	if hp := g.number(`SELECT hp FROM npcs WHERE id=$1`, g.target); hp != 48 {
		t.Fatalf("hp %d", hp)
	}
}
