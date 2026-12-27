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

// weaponBarbarian is a level 18 Berserker, Strength 20 (+5) and Proficiency
// Bonus 6, holding a Greataxe beside a Wolf with 300 Hit Points.
func weaponBarbarian(t *testing.T) (*featureTable, uuid.UUID) {
	t.Helper()
	f := newFeatureTable(t, "barbarian18")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"berserker"') WHERE id=$1`, f.actor)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=300 WHERE id=$1`, f.target)
	return f, f.equip("greataxe", "Greataxe")
}

// raging starts the fight, the Barbarian first, and its Rage.
func (f *featureTable) raging() {
	f.t.Helper()
	f.act(combat.EncounterStart, "", f.target, 18, 2, 2)
	f.act(combat.EncounterRage, "", uuid.Nil)
}

// weaponMonk is a level 5 Monk, Dexterity 16 (+3) and Strength 12 (+1), beside
// a Wolf with 100 Hit Points, its fight not started.
func weaponMonk(t *testing.T) *featureTable {
	t.Helper()
	f := newMonkTable(t, 5, 6500)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	return f
}

// Reckless Attack, Brutal Strike and Frenzy work with a weapon as with an
// Unarmed Strike.
func TestIntegrationBarbarianStrikesWithAGreataxe(t *testing.T) {
	f, axe := weaponBarbarian(t)
	f.refused(attackIntent(axe, "reckless"), "Reckless Attack needs your turn in an encounter")
	f.raging()
	f.refused(attackIntent(axe, "brutal-hamstring-blow"), "Reckless Attack this turn")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(attackIntent(axe, "reckless", "brutal-hamstring-blow"))
	options := strings.Join(p.Options, " ")
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	has(t, options, "Reckless Attack: until your next turn starts", "forgo Advantage", "extra 2d10", "Hamstring Blow", "Rage Damage adds 4", "Frenzy", "extra 4d6")
	request := f.request(p, f.target)
	// One d20, the Greataxe's d12, Brutal Strike's 2d10 and Frenzy's 4d6.
	faces := []int{15, 7, 6, 6, 1, 2, 3, 4}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	// 7 + Strength 5 + Rage 4, + 12 + 10.
	if len(hit.D20s) != 0 || len(hit.Advantage) != 0 || hit.Damage != 38 || hit.RageDamage != 4 || hit.BrutalStrike == nil || hit.BrutalStrike.Damage != 12 || hit.Frenzy == nil || hit.Frenzy.Damage != 10 || wolfHP(f) != 262 {
		t.Fatalf("hit: %+v", hit)
	}
	has(t, result.Narrative, "Brutal Strike adds 12", "Hamstring Blow", "Speed drops by 15 feet", "Frenzy adds 10", "You attack recklessly")
	f.replays(request, result)
	if f.foe().HamstrungBy != f.actor || !f.encounter().Budget.BrutalUsed {
		t.Fatalf("saved: %+v %+v", f.foe(), f.encounter().Budget)
	}

	// The second attack of the action: no second Brutal Strike, with the axe or
	// a fist, no second declaration, but Advantage. Frenzy was the first hit's.
	f.refused(attackIntent(axe, "brutal-sundering-blow"), "already used Brutal Strike this turn")
	f.refused(strike("damage+brutal-sundering-blow"), "already used Brutal Strike this turn")
	f.refused(attackIntent(axe, "reckless"), "first attack roll")
	second := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, axe.String(), f.target, 15, 3, 8))
	if len(second.D20s) != 2 || !slices.Contains(second.Advantage, srd521.RecklessAdvantage) || second.Damage != 17 || second.Frenzy != nil || second.BrutalStrike != nil {
		t.Fatalf("second: %+v", second)
	}

	// The Wolf bites the reckless Barbarian with Advantage and misses. The next
	// turn's first hit deals no Frenzy without a new Reckless Attack.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	plain := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, axe.String(), f.target, 15, 8))
	if len(plain.D20s) != 0 || plain.Frenzy != nil || plain.Damage != 17 {
		t.Fatalf("plain: %+v", plain)
	}
}

// Reckless Attack helps only attack rolls that use Strength, and so do Rage
// Damage, Frenzy and Brutal Strike.
func TestIntegrationRecklessAttackNeedsStrength(t *testing.T) {
	f, _ := weaponBarbarian(t)
	dagger := f.equip("dagger", "Dagger")
	f.raging()
	f.refused(attackIntent(dagger, "finesse-dexterity", "reckless", "brutal-hamstring-blow"), "uses Strength")
	p := f.previewIntent(attackIntent(dagger, "finesse-dexterity", "reckless"))
	options := strings.Join(p.Options, " ")
	has(t, options, "doesn't use Strength, so its own roll has none")
	if strings.Contains(options, "Frenzy") || strings.Contains(options, "Rage Damage") {
		t.Fatalf("preview: %s", options)
	}
	// Dexterity 14 (+2): one d20, 3 + 2.
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 15, 3))
	if len(hit.D20s) != 0 || hit.Damage != 5 || hit.RageDamage != 0 || hit.Frenzy != nil {
		t.Fatalf("by Dexterity: %+v", hit)
	}
	// The same turn's Strength attack has all of it: two d20s, then 3 + 5 + 4
	// and Frenzy's 4d6.
	hit = receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, attackIntent(dagger, "finesse-strength").EntryID, f.target, 2, 15, 3, 1, 1, 1, 1))
	if len(hit.D20s) != 2 || hit.Damage != 16 || hit.RageDamage != 4 || hit.Frenzy == nil {
		t.Fatalf("by Strength: %+v", hit)
	}
}

// Forceful Blow pushes and lets the Barbarian follow; two effects share the
// dice; a miss that Heroic Inspiration turns into a hit keeps them.
func TestIntegrationBrutalStrikeEffectsWithAWeapon(t *testing.T) {
	f, axe := weaponBarbarian(t)
	f.raging()
	f.refused(attackIntent(axe, "reckless", "brutal-forceful-blow", "follow-20"), "half your Speed")
	result := f.act(srd521.MartialAttack, attackIntent(axe, "reckless", "brutal-forceful-blow", "follow-10").EntryID, f.target, 15, 7, 6, 6, 1, 1, 1, 1)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	if hit.BrutalStrike == nil || hit.BrutalStrike.FollowFeet != 10 || *f.encounter().Space.DistanceFeet != 10 || f.encounter().Budget.Movement != 30 {
		t.Fatalf("forceful: %+v at %d feet; %s", hit.BrutalStrike, *f.encounter().Space.DistanceFeet, result.Narrative)
	}

	g, axe := weaponBarbarian(t)
	g.heroic(true)
	g.raging()
	both := attackIntent(axe, "reckless", "brutal-hamstring-blow", "brutal-staggering-blow")
	missed := g.act(srd521.MartialAttack, both.EntryID, g.target, 1)
	if g.encounter().Active().Roll == nil || g.foe().HamstrungBy != uuid.Nil || !g.encounter().Budget.BrutalUsed {
		t.Fatalf("held miss: %s", missed.Narrative)
	}
	result = g.roll(g.request(g.previewIntent(rollChoice(srd521.RollHeroic)), uuid.Nil), 15, 7, 6, 6, 1, 1, 1, 1)
	hit = receiptAs[srd521.AttackReceipt](t, result)
	if hit.Outcome != "hit" || hit.Damage != 32 || g.foe().HamstrungBy != g.actor || g.foe().StaggeredBy != g.actor || !g.foe().StaggeredSave {
		t.Fatalf("after the reroll: %+v %+v; %s", hit, g.foe(), result.Narrative)
	}
	// A miss that stands has spent the turn's Brutal Strike.
	g.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	missed = g.act(srd521.MartialAttack, both.EntryID, g.target, 1)
	has(t, missed.Narrative, "Brutal Strike missed: no extra damage and no effect")
	g.refused(attackIntent(axe, "brutal-hamstring-blow"), "already used Brutal Strike this turn")
}

// With two wolves, Forceful Blow moves the one it hit.
func TestIntegrationForcefulBlowPushesTheCreatureItHit(t *testing.T) {
	f, second := newPackTable(t)
	other := newFeatureTable(t, "barbarian18")
	f.exec(`UPDATE player_characters p SET stats=o.stats,level=o.level,experience=o.experience,hp=o.hp,max_hp=o.max_hp FROM player_characters o WHERE p.id=$1 AND o.id=$2`, f.actor, other.actor)
	axe := f.equip("greataxe", "Greataxe")
	f.act(srd521.MartialAttack, attackIntent(axe, "reckless", "brutal-forceful-blow").EntryID, second, 15, 7, 6, 6)
	if e := f.encounter(); e.DistanceTo(second) != 20 || e.DistanceTo(f.target) != 5 {
		t.Fatalf("pushed: second at %d feet, first at %d", e.DistanceTo(second), e.DistanceTo(f.target))
	}
}

// A Monk weapon attack uses the Martial Arts die and Dexterity; the Bonus
// Unarmed Strike needs no empty hand. Any other weapon withholds both.
func TestIntegrationMonkAttacksWithMonkWeapons(t *testing.T) {
	f := weaponMonk(t)
	staff := f.equip("quarterstaff", "Quarterstaff")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p := f.previewIntent(attackIntent(staff))
	has(t, strings.Join(p.Options, " "), "Martial Arts", "1d8")
	if p.Modifier == nil || p.Modifier.Value != 6 {
		t.Fatalf("preview: %+v", p.Modifier)
	}
	// d20 15 + Dexterity 3 + Proficiency 3; a d8's 7 + 3.
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 15, 7))
	if hit.Total != 21 || hit.Damage != 10 || hit.DamageType != "bludgeoning" || wolfHP(f) != 90 {
		t.Fatalf("staff: %+v", hit)
	}
	fist := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "martial-arts+dex+bonus", f.target, 15, 7))
	if fist.Attack == nil || fist.Attack.Damage != 10 || f.encounter().Budget.BonusAction {
		t.Fatalf("bonus strike: %+v", fist.Attack)
	}

	// Beside a Longsword the same staff is an ordinary weapon, and the
	// Longsword is never a Monk's.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	sword := f.equip("longsword", "Longsword")
	f.exec(`UPDATE items SET equipped=true WHERE id=$1`, staff)
	f.refused(strike("martial-arts+dex+bonus"), "put away the Longsword first")
	for _, id := range []uuid.UUID{sword, staff} {
		p := f.previewIntent(attackIntent(id))
		if options := strings.Join(p.Options, " "); !p.Available || strings.Contains(options, "Martial Arts:") {
			t.Fatalf("beside a Longsword: %+v", p)
		}
	}
	f.refused(attackIntent(sword, "stun"), "Stunning Strike needs an Unarmed Strike or a Monk weapon")
	// Strength 12 (+1), and the quarterstaff's own d6.
	hit = receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, staff.String(), f.target, 15, 6))
	if hit.Total != 19 || hit.Damage != 7 {
		t.Fatalf("staff beside a Longsword: %+v", hit)
	}
}

func TestIntegrationStunningStrikeWithAWeapon(t *testing.T) {
	f := weaponMonk(t)
	spear := f.equip("spear", "Spear")
	f.refused(attackIntent(spear, "stun"), "Stunning Strike needs your turn in an encounter")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(attackIntent(spear, "stun"))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "monks-focus", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	has(t, strings.Join(p.Options, " "), "Stunning Strike", "DC 13")
	// A miss spends nothing.
	miss := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, attackIntent(spear, "stun").EntryID, f.target, 2))
	if miss.Stun != nil || f.focusLeft() != 5 || f.encounter().Budget.StunUsed {
		t.Fatalf("miss: %+v", miss)
	}
	// The hit's Constitution save, a 5, fails.
	request := f.request(f.previewIntent(attackIntent(spear, "stun")), f.target)
	faces := []int{15, 4, 5}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	if hit.Damage != 7 || hit.Stun == nil || !hit.Stun.Stunned || hit.Stun.DC != 13 || hit.Focus == nil || *hit.Focus != (srd521.FocusSpend{Before: 5, After: 4}) || f.focusLeft() != 4 || !f.foe().Has(srd521.ConditionStunned) {
		t.Fatalf("stun: %+v; %s", hit, result.Narrative)
	}
	f.replays(request, result)
	f.refused(strike("martial-arts+bonus+stun"), "already used Stunning Strike")
}

// A hit that waits for Savage Attacker's choice, and a miss that waits for
// Heroic Inspiration's, are still attacks with Martial Arts.
func TestIntegrationMartialArtsSurviveAWaitingRoll(t *testing.T) {
	f := weaponMonk(t)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,monk,feats}','[{"grant":"level-4","feat":"savage-attacker"}]') WHERE id=$1`, f.actor)
	f.heroic(true)
	staff := f.equip("quarterstaff", "Quarterstaff")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(srd521.MartialAttack, attackIntent(staff, "stun").EntryID, f.target, 2)
	// The reroll hits: d8s of 2 and 8 for Savage Attacker, and then its choice.
	f.roll(f.request(f.previewIntent(rollChoice(srd521.RollHeroic)), uuid.Nil), 15, 2, 8)
	if f.encounter().Active().Savage == nil || f.focusLeft() != 5 {
		t.Fatalf("held: %+v", f.encounter().Active())
	}
	// The second roll's 8 + 3, and the save fails.
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(choice(srd521.SavageSecond)), uuid.Nil), 5))
	if hit.Damage != 11 || wolfHP(f) != 89 || hit.Stun == nil || !hit.Stun.Stunned || f.focusLeft() != 4 {
		t.Fatalf("chosen: %+v", hit)
	}
}

// #1526: a hit with the pact weapon that waits for Savage Attacker's choice
// still opens Thirsting Blade's second attack.
func TestIntegrationThirstingBladeAfterSavageAttacker(t *testing.T) {
	f := newWarlockTable(t, 5, map[string]any{"invocations": []string{srd521.FeaturePactOfTheBlade, "thirsting-blade"}, "feats": []srd521.SelectedFeat{{Grant: "level-4", Feat: srd521.FeatSavageAttacker}}}, "eldritch-blast", "chill-touch")
	item := f.pactBonded()
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, item.String(), f.target, 18, 1)
	f.act(srd521.MartialAttack, item.String(), f.target, 15, 2, 8)
	if f.encounter().Active().Savage == nil {
		t.Fatal("no choice")
	}
	f.roll(f.request(f.previewIntent(choice(srd521.SavageSecond)), uuid.Nil))
	if b := f.encounter().Budget; b.Attacks != 1 || !b.PactExtra {
		t.Fatalf("after the first attack: %+v", b)
	}
	second := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, item.String(), f.target, 15, 4))
	if second.Outcome != "hit" || f.encounter().Budget.Attacks != 0 {
		t.Fatalf("second attack: %+v %+v", second, f.encounter().Budget)
	}
}
