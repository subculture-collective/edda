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

// equip replaces the character's equipped items with one SRD weapon and
// returns its item ID.
func (f *featureTable) equip(id, name string) uuid.UUID {
	f.t.Helper()
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	var item uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,$3,'weapon','common',true,jsonb_build_object('srd521_id',$4::text))RETURNING id`, f.campaign, f.actor, name, id).Scan(&item))
	return item
}

// newMasteryTable is the original level 1 Fighter (Strength 16, Proficiency
// Bonus 2, no Shield) whose creation recorded choices as its Weapon Mastery
// weapons, against a Wolf with 100 Hit Points at 5 feet, in an encounter
// where the Fighter acts first.
func newMasteryTable(t *testing.T, choices ...string) *featureTable {
	t.Helper()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	record, err := json.Marshal(map[string]any{"weapon_mastery": choices})
	f.must(err)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,shield}','false'),'{srd521_creation}',$2::jsonb) WHERE id=$1`, f.actor, string(record))
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	return f
}

func (f *featureTable) wolf() combat.EncounterActor {
	f.t.Helper()
	for _, a := range f.encounter().Actors {
		if !a.Player {
			return a
		}
	}
	f.t.Fatal("no wolf")
	return combat.EncounterActor{}
}

func attackIntent(item uuid.UUID, options ...string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.MartialAttack, EntryID: strings.Join(append([]string{item.String()}, options...), "+")}
}

func TestIntegrationWeaponMasteryGraze(t *testing.T) {
	f := newMasteryTable(t, "Greatsword", "Longsword", "Javelin")
	greatsword := f.equip("greatsword", "Greatsword")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(attackIntent(greatsword))
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "2d6 + Strength slashing") || !strings.Contains(options, "Graze") || p.Modifier.Value != 5 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// d20 2 misses AC 12; Graze still deals the Strength modifier, 3.
	request := f.request(p, f.target)
	f.rollsBack(request, []int{2}, actionStages[1:]...)
	request, result := f.races(request, 2)
	r := receiptAs[srd521.AttackReceipt](t, result)
	if r.Outcome != "miss" || r.Mastery == nil || !r.Mastery.Applied || r.Mastery.Damage != 3 || r.Mastery.DamageType != "slashing" || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 97 || !strings.Contains(result.Narrative, "Graze") {
		t.Fatalf("graze: %+v %s", r.Mastery, result.Narrative)
	}
	f.replays(request, result)
	// Declined, a miss deals nothing.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	r = receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, greatsword.String()+"+no-mastery", f.target, 2))
	if r.Mastery != nil || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 97 {
		t.Fatalf("declined: %+v", r)
	}
	// A Shield fills the second hand the Greatsword needs.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','true') WHERE id=$1`, f.actor)
	f.refused(attackIntent(greatsword), "Two-Handed")
}

func TestIntegrationWeaponMasterySlowPushToppleVex(t *testing.T) {
	f := newMasteryTable(t, "Javelin", "Warhammer", "Maul", "Rapier")
	// Slow: a Javelin hit (d20 15, d6 4) takes 10 feet of the Wolf's Speed.
	javelin := f.equip("javelin", "Javelin")
	r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, javelin.String(), f.target, 15, 4))
	if r.Mastery == nil || !r.Mastery.Applied || r.Mastery.Property != srd521.MasterySlow || f.wolf().MasterySlowedBy != f.actor {
		t.Fatalf("slow: %+v", r.Mastery)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if f.wolf().MasterySlowedBy != uuid.Nil {
		t.Fatal("Slow outlasted the start of the Fighter's turn")
	}

	// Push: a Warhammer hit (d20 15, d8 4) pushes the Medium Wolf 10 feet.
	warhammer := f.equip("warhammer", "Warhammer")
	r = receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, warhammer.String(), f.target, 15, 4))
	if r.Weapon != "Warhammer (one hand)" || r.Mastery == nil || !r.Mastery.Applied || *f.encounter().Space.DistanceFeet != 15 {
		t.Fatalf("push: %+v", r.Mastery)
	}
	// The Wolf closes 10 feet and misses.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)

	// Topple: a Maul hit (d20 15, 2d6 3 and 3); the Wolf's Constitution save
	// (+1) of 2 fails DC 13 and it falls Prone.
	maul := f.equip("maul", "Maul")
	p := f.previewIntent(attackIntent(maul))
	if !strings.Contains(strings.Join(p.Options, " "), "Topple") {
		t.Fatalf("topple preview: %+v", p.Options)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 3, 3, 2}, actionStages[1:]...)
	request, result := f.races(request, 15, 3, 3, 2)
	r = receiptAs[srd521.AttackReceipt](t, result)
	if r.Mastery == nil || !r.Mastery.Applied || r.Mastery.DC != 13 || r.Mastery.Save == nil || r.Mastery.Save.Outcome != "failure" || !f.wolf().Prone {
		t.Fatalf("topple: %+v", r.Mastery)
	}
	f.replays(request, result)
	// The Wolf stands and misses.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)

	// Vex: a Rapier hit (d20 15, d8 4) gives the next attack Advantage.
	rapier := f.equip("rapier", "Rapier")
	r = receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, rapier.String(), f.target, 15, 4))
	if r.Mastery == nil || !r.Mastery.Applied || f.encounter().Vexed == nil {
		t.Fatalf("vex: %+v", r.Mastery)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	p = f.previewIntent(attackIntent(rapier))
	if !strings.Contains(strings.Join(p.Options, " "), srd521.VexAdvantage) {
		t.Fatalf("vex preview: %+v", p.Options)
	}
	// Two d20s (3 and 15), then the d8: the Advantage is spent and the hit
	// opens a new Vex.
	r = receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 3, 15, 4))
	if !slices.Contains(r.Advantage, srd521.VexAdvantage) || r.Die != 15 || f.encounter().Vexed == nil {
		t.Fatalf("vexed attack: %+v", r)
	}
	// An unchosen weapon has no mastery to decline.
	f.refused(attackIntent(f.equip("shortsword", "Shortsword"), "no-mastery"), "no mastery property")
}

func TestIntegrationWeaponRangeAndTraining(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	f.monkWolfFoe(30)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	mace := f.equip("mace", "Mace")
	f.refused(attackIntent(mace), "Out of reach")
	// A weapon with ammunition needs a stack of it.
	f.refused(attackIntent(f.equip("light-crossbow", "Light Crossbow")), "needs bolt ammunition")
	// Shortbow at 30 feet: Dexterity +2 and Proficiency Bonus 3; d20 10 hits.
	bow := f.equip("shortbow", "Shortbow")
	f.refused(attackIntent(bow), "needs arrow ammunition")
	f.ammunition("arrows", "Arrows", 20)
	p := f.previewIntent(attackIntent(bow))
	if !p.Available || p.Modifier.Value != 5 || !strings.Contains(strings.Join(p.Options, " "), "80/320") {
		t.Fatalf("bow preview: %+v", p)
	}
	r := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 10, 4))
	if r.Weapon != "Shortbow" || r.Total != 15 || r.Damage != 6 || len(r.Disadvantage) != 0 {
		t.Fatalf("bow: %+v", r)
	}
	// Extra Attack: the second shot, within 5 feet of the Wolf after it
	// closes, has Disadvantage.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		distance := 5
		e.Space.DistanceFeet = &distance
		return nil
	})
	r = receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, bow.String(), f.target, 10, 15, 4))
	if !slices.Contains(r.Disadvantage, srd521.CloseRangeDisadvantage) || r.Die != 10 {
		t.Fatalf("close shot: %+v", r)
	}
}

func TestIntegrationRogueCunningStrike(t *testing.T) {
	f, _ := newRogueTable(t, 5)
	rapier := f.equip("rapier", "Rapier")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(attackIntent(rapier, "cunning-poison"), "")
	f.act(combat.EncounterSteadyAim, "", uuid.Nil)
	// Trip: d20s 15 and 3, d8 2, then 2d6 (one die forgone) 3 and 4; the
	// Wolf's Dexterity save (+2) of 2 fails DC 13 (8 + Dexterity 2 + PB 3).
	p := f.previewIntent(attackIntent(rapier, "cunning-trip"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "2d6") {
		t.Fatalf("trip preview: %+v", p)
	}
	if terminal, err := f.featureEngine().PreviewWeaponAttack(t.Context(), f.campaign, rapier, "cunning-trip"); err != nil || terminal.ExpectedRevision != p.ExpectedRevision {
		t.Fatalf("the terminal's trip: %+v %v", terminal, err)
	}
	request := f.request(p, f.target)
	faces := []int{15, 3, 2, 3, 4, 2}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	r := receiptAs[srd521.AttackReceipt](t, result)
	c := r.CunningStrike
	if r.SneakAttack == nil || len(r.SneakAttack.Dice) != 2 || c == nil || c.Forgone != 1 || c.DC != 13 || !c.Applied || !f.wolf().Prone {
		t.Fatalf("trip: %+v %+v", r.SneakAttack, c)
	}
	f.replays(request, result)

	// Withdraw without Sneak Attack (no Advantage next turn): no die is
	// forgone and nothing moves.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	r = receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, rapier.String()+"+cunning-withdraw", f.target, 15, 2))
	if r.SneakAttack != nil || r.CunningStrike == nil || r.CunningStrike.Forgone != 0 || *f.encounter().Space.DistanceFeet != 5 {
		t.Fatalf("no sneak: %+v", r.CunningStrike)
	}
	// After Steady Aim the Speed is 0, so Withdraw can't move. With
	// Advantage against a Prone Wolf instead, it moves half the Speed, 15 feet.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			if !e.Actors[i].Player {
				e.Actors[i].Prone = true
			}
		}
		return nil
	})
	r = receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, rapier.String()+"+cunning-withdraw", f.target, 15, 3, 2, 3, 4))
	if r.CunningStrike == nil || !r.CunningStrike.Applied || r.CunningStrike.MovedFeet != 15 || *f.encounter().Space.DistanceFeet != 20 {
		t.Fatalf("withdraw: %+v", r.CunningStrike)
	}
}

func TestIntegrationClericDivineStrike(t *testing.T) {
	f := newResourceTable(t, "cleric", 7, 10)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	mace := f.equip("mace", "Mace")
	f.refused(attackIntent(mace, "divine-radiant"), "Divine Strike needs")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,blessed_strikes}','"divine-strike"') WHERE id=$1`, f.actor)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	// Strength +3 and simple weapon training +3; d20 15, d6 3, d8 5 Radiant.
	p := f.previewIntent(attackIntent(mace, "divine-radiant"))
	if !p.Available || p.Modifier.Value != 6 || !strings.Contains(strings.Join(p.Options, " "), "1d8 radiant") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 3, 5}, actionStages[1:]...)
	request, result := f.races(request, 15, 3, 5)
	r := receiptAs[srd521.AttackReceipt](t, result)
	if r.Damage != 6 || r.DivineStrike == nil || r.DivineStrike.Taken != 5 || r.DivineStrike.DamageType != "radiant" || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 89 || !f.encounter().Budget.DivineStrikeUsed {
		t.Fatalf("divine strike: %+v %s", r.DivineStrike, result.Narrative)
	}
	f.replays(request, result)
}

func TestIntegrationPaladinRadiantStrikesWithAWeapon(t *testing.T) {
	f := newResourceTable(t, "paladin", 11, 10)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	// Extra Attack: two Longsword hits, each with 1d8 Radiant.
	for range 2 {
		r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, f.weapon.String(), f.target, 15, 4, 6))
		if r.Damage != 7 || r.RadiantStrikes == nil || r.RadiantStrikes.Taken != 6 {
			t.Fatalf("radiant: %+v", r)
		}
	}
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 74 {
		t.Fatal("two hits not dealt")
	}
}

// ammunition gives the character a stack of ammunition and returns its ID.
func (f *featureTable) ammunition(id, name string, quantity int) uuid.UUID {
	f.t.Helper()
	var item uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties)VALUES($1,$2,$3,'misc','common',$4,jsonb_build_object('srd521_id',$5::text))RETURNING id`, f.campaign, f.actor, name, quantity, id).Scan(&item))
	return item
}

func (f *featureTable) itemState(item uuid.UUID) (quantity, thrown, expended int) {
	f.t.Helper()
	f.must(testPool.QueryRow(f.t.Context(), `SELECT quantity,COALESCE((properties->>'srd521_thrown')::int,0),COALESCE((properties->>'srd521_expended')::int,0) FROM items WHERE id=$1`, item).Scan(&quantity, &thrown, &expended))
	return
}

func TestIntegrationVersatileWeaponInTwoHands(t *testing.T) {
	f := newMasteryTable(t, "Longsword")
	longsword := f.equip("longsword", "Longsword")
	p := f.previewIntent(attackIntent(longsword, "two-hands"))
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "1d10 + Strength slashing") || !strings.Contains(options, "Two hands") {
		t.Fatalf("preview: %+v", p)
	}
	// d20 15 hits; the d10 rolls 7 and Strength adds 3.
	r := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 15, 7))
	if r.Weapon != "Longsword (two hands)" || !slices.Equal(r.DamageDice, []int{7}) || r.Damage != 10 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 90 {
		t.Fatalf("two hands: %+v", r)
	}
	// In one hand the same Longsword rolls its d8. The Wolf attacks with
	// Disadvantage from the Longsword's Sap.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	r = receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, longsword.String(), f.target, 15, 6))
	if r.Weapon != "Longsword (one hand)" || r.Damage != 9 {
		t.Fatalf("one hand: %+v", r)
	}
	// Two hands means no Shield and no second weapon; a weapon that is not
	// Versatile can't be gripped that way.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','true') WHERE id=$1`, f.actor)
	f.refused(attackIntent(longsword, "two-hands"), "Two-Handed")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','false') WHERE id=$1`, f.actor)
	f.refused(attackIntent(f.equip("mace", "Mace"), "two-hands"), "not Versatile")
}

func TestIntegrationThrownWeaponLeavesTheHandUntilTheEncounterEnds(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	f.monkWolfFoe(20)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	javelin := f.equip("javelin", "Javelin")
	f.exec(`UPDATE items SET quantity=2 WHERE id=$1`, javelin)
	// In the hand a Javelin reaches 5 feet; thrown it reaches 30/120.
	f.refused(attackIntent(javelin), "Out of reach")
	f.refused(attackIntent(javelin, "throw+two-hands"), "not both")
	f.refused(attackIntent(f.equip("longsword", "Longsword"), "throw"), "doesn't have the Thrown property")
	javelin = f.equip("javelin", "Javelin")
	f.exec(`UPDATE items SET quantity=2 WHERE id=$1`, javelin)
	p := f.previewIntent(attackIntent(javelin, "throw"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "30/120") {
		t.Fatalf("preview: %+v", p)
	}
	// Strength +3 and simple weapon training +3; d20 15 hits, d6 4.
	r := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 15, 4))
	if r.Weapon != "Javelin (thrown)" || r.Total != 21 || r.Damage != 7 || len(r.Disadvantage) != 0 {
		t.Fatalf("thrown: %+v", r)
	}
	if quantity, thrown, _ := f.itemState(javelin); quantity != 2 || thrown != 1 {
		t.Fatalf("after one throw: quantity %d thrown %d", quantity, thrown)
	}
	// Extra Attack: the second Javelin kills the Wolf, which ends the
	// encounter and brings both Javelins back to the hand.
	f.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, f.target)
	result := f.act(srd521.MartialAttack, javelin.String()+"+throw", f.target, 15, 4)
	if !strings.Contains(result.Narrative, "pick up your thrown weapons") {
		t.Fatalf("narrative: %s", result.Narrative)
	}
	if f.encounter().Status == "active" {
		t.Fatal("the Wolf is still fighting")
	}
	if quantity, thrown, _ := f.itemState(javelin); quantity != 2 || thrown != 0 {
		t.Fatalf("after the encounter: quantity %d thrown %d", quantity, thrown)
	}
}

func TestIntegrationThrownStackRunsOutInTheEncounter(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	f.monkWolfFoe(20)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	spear := f.equip("spear", "Spear")
	// The Spear is Thrown and Versatile; the one in the stack leaves the hand.
	f.act(srd521.MartialAttack, spear.String()+"+throw", f.target, 15, 4)
	if _, thrown, _ := f.itemState(spear); thrown != 1 {
		t.Fatalf("thrown %d", thrown)
	}
	f.refused(attackIntent(spear, "throw"), "Every Spear you carry is thrown")
	f.refused(attackIntent(spear), "Every Spear you carry is thrown")
}

func TestIntegrationLoadingWeaponSpendsAmmunitionAndFindsHalfAfterTheFight(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	f.monkWolfFoe(30)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	crossbow := f.equip("light-crossbow", "Light Crossbow")
	f.refused(attackIntent(crossbow), "needs bolt ammunition")
	bolts := f.ammunition("bolts", "Crossbow bolts", 4)
	// Quivers and bolts for another weapon are not bolts.
	f.ammunition("arrows", "Arrows", 20)
	p := f.previewIntent(attackIntent(crossbow))
	notes := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(notes, "Ammunition: one piece of your Crossbow bolts") || !strings.Contains(notes, "Loading") {
		t.Fatalf("preview: %+v", p)
	}
	// Dexterity +2 and simple weapon training +3; d20 10 hits, d8 4.
	r := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 10, 4))
	if r.Weapon != "Light Crossbow" || r.Total != 15 || r.Damage != 6 {
		t.Fatalf("shot: %+v", r)
	}
	if quantity, _, expended := f.itemState(bolts); quantity != 3 || expended != 1 {
		t.Fatalf("after one shot: quantity %d expended %d", quantity, expended)
	}
	// Extra Attack gives a second attack, but the Loading weapon fires one shot
	// per action.
	f.refused(attackIntent(crossbow), "one shot per action")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.act(srd521.MartialAttack, crossbow.String(), f.target, 10, 4)
	if quantity, _, expended := f.itemState(bolts); quantity != 2 || expended != 2 {
		t.Fatalf("after two shots: quantity %d expended %d", quantity, expended)
	}
	// With none left the weapon can't be fired.
	f.exec(`UPDATE items SET quantity=0 WHERE id=$1`, bolts)
	f.refused(attackIntent(crossbow), "needs bolt ammunition")
	f.exec(`UPDATE items SET quantity=2 WHERE id=$1`, bolts)
	// The third shot kills the Wolf. Three bolts are spent; one (half, rounded
	// down) is found, so two remain.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.exec(`UPDATE npcs SET hp=3 WHERE id=$1`, f.target)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		distance := 30
		e.Space.DistanceFeet = &distance
		return nil
	})
	result := f.act(srd521.MartialAttack, crossbow.String(), f.target, 10, 4)
	if f.encounter().Status == "active" {
		t.Fatalf("the fight goes on: %s", result.Narrative)
	}
	if quantity, _, expended := f.itemState(bolts); quantity != 1 || expended != 3 {
		t.Fatalf("premature recovery: %d %d", quantity, expended)
	}
	p = f.previewIntent(game.ActionIntent{Kind: srd521.AmmoRecoverAction})
	if !p.Available {
		t.Fatal(p.Reason)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, nil, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	winner, recovered := f.races(req)
	recovery := receiptAs[srd521.AmmoRecoveryReceipt](t, recovered)
	if recovery.TimeAfter-recovery.TimeBefore != 60 || len(recovery.Lines) != 1 || recovery.Lines[0].Spent != 3 || recovery.Lines[0].Recovered != 1 {
		t.Fatalf("recovery %+v", recovery)
	}
	f.replays(winner, recovered)
	f.refused(game.ActionIntent{Kind: srd521.AmmoRecoverAction}, "No spent ammunition")
	if quantity, _, expended := f.itemState(bolts); quantity != 2 || expended != 0 {
		t.Fatalf("after the fight: quantity %d expended %d", quantity, expended)
	}
}

func TestIntegrationWeaponBackgroundArrows(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	f.monkWolfFoe(30)
	f.exec("UPDATE npcs SET hp=100 WHERE id=$1", f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	bow := f.equip("shortbow", "Shortbow")
	f.ammunition("ammunition/variant/bolts", "Arrows", 20)
	f.refused(attackIntent(bow), "needs arrow ammunition")
	arrows := f.ammunition("ammunition/variant/arrows", "Arrows", 20)
	p := f.previewIntent(attackIntent(bow))
	if !p.Available {
		t.Fatal(p.Reason)
	}
	req := f.request(p, f.target)
	f.rollsBack(req, []int{10, 4}, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	winner, result := f.races(req, 10, 4)
	f.replays(winner, result)
	if n, _, spent := f.itemState(arrows); n != 19 || spent != 1 {
		t.Fatal(n, spent)
	}
}

func TestIntegrationAmmoStoreAndPooledRecovery(t *testing.T) {
	f := newResourceTable(t, "fighter", 5, 10)
	quiver := f.ammunition("quiver", "Quiver", 1)
	boltsCase := f.ammunition("case-crossbow-bolt", "Crossbow Bolt Case", 1)
	arrows := f.ammunition("arrows", "First arrows", 19)
	second := f.ammunition("arrows", "Second arrows", 1)
	extra := f.ammunition("arrows", "Extra arrows", 1)
	bolts := f.ammunition("bolts", "Crossbow bolts", 20)
	intent := func(ammo, store uuid.UUID) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.AmmoStoreAction, EntryID: ammo.String() + ":" + store.String()}
	}
	f.refused(intent(arrows, boltsCase), "20-piece")
	f.refused(intent(arrows, uuid.New()), "20-piece")
	p := f.previewIntent(intent(arrows, quiver))
	if !p.Available {
		t.Fatal(p.Reason)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, nil, [2]string{"items", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	winner, result := f.races(req)
	r := receiptAs[srd521.AmmoStoreReceipt](t, result)
	if !r.Stored || r.Quantity != 19 || r.StoreID != quiver.String() {
		t.Fatalf("store %+v", r)
	}
	f.replays(winner, result)
	f.act(srd521.AmmoStoreAction, intent(second, quiver).EntryID, uuid.Nil)
	f.refused(intent(extra, quiver), "20-piece")
	f.act(srd521.AmmoStoreAction, intent(bolts, boltsCase).EntryID, uuid.Nil)
	f.act(srd521.AmmoStoreAction, arrows.String()+":remove", uuid.Nil)
	f.act(srd521.AmmoStoreAction, intent(extra, quiver).EntryID, uuid.Nil)
	// Two real spent pieces from independently identified stacks share one search.
	// Keep only the two single-piece stored stacks available to the bow.
	f.exec(`UPDATE items SET quantity=0 WHERE id=$1`, arrows)
	bow := f.equip("shortbow", "Shortbow")
	f.monkWolfFoe(30)
	f.exec(`UPDATE npcs SET hp=9 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(srd521.MartialAttack, bow.String(), f.target, 15, 4)
	f.refused(game.ActionIntent{Kind: srd521.AmmoRecoverAction}, "outside encounters")
	f.act(srd521.MartialAttack, bow.String(), f.target, 15, 4)
	if f.encounter().Status == "active" {
		t.Fatal("fight not over")
	}
	for _, id := range []uuid.UUID{second, extra} {
		if qty, _, spent := f.itemState(id); qty != 0 || spent != 1 {
			t.Fatalf("spent stack %s: %d/%d", id, qty, spent)
		}
	}
	search := f.request(f.previewIntent(game.ActionIntent{Kind: srd521.AmmoRecoverAction}), uuid.Nil)
	f.rollsBack(search, nil, [2]string{"items", "UPDATE"}, [2]string{"campaign_time", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	search, result = f.races(search)
	f.replays(search, result)
	f.refused(game.ActionIntent{Kind: srd521.AmmoRecoverAction}, "No spent ammunition")
	recovery := receiptAs[srd521.AmmoRecoveryReceipt](t, result)
	if len(recovery.Lines) != 1 || recovery.Lines[0].Spent != 2 || recovery.Lines[0].Recovered != 1 || recovery.TimeAfter-recovery.TimeBefore != 60 {
		t.Fatalf("pooled recovery %+v", recovery)
	}
	a, _, spentA := f.itemState(second)
	b, _, spentB := f.itemState(extra)
	if a+b != 1 || spentA+spentB != 0 {
		t.Fatal("wrong pooled total")
	}
	if a == 0 {
		f.act(srd521.AmmoStoreAction, second.String()+":remove", uuid.Nil)
	} else {
		f.act(srd521.AmmoStoreAction, extra.String()+":remove", uuid.Nil)
	}
}

// Every I03 projectile identity passes through the actual weapon attack,
// including ammunition spent on a miss and a stale equivalent-stack swap.
func TestIntegrationI03RangedPieceSources(t *testing.T) {
	for _, tc := range []struct{ weapon, ammo, wrong string }{{"shortbow", "arrows", "bolts"}, {"longbow", "arrows", "bolts"}, {"sling", "bullets-sling", "bullets-firearm"}, {"light-crossbow", "bolts", "arrows"}, {"musket", "bullets-firearm", "bullets-sling"}, {"blowgun", "needles", "arrows"}} {
		t.Run(tc.weapon, func(t *testing.T) {
			f := newResourceTable(t, "fighter", 5, 10)
			f.monkWolfFoe(20)
			f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
			weapon := f.equip(tc.weapon, tc.weapon)
			wrong := f.ammunition(tc.wrong, "Wrong ammunition", 10)
			first := f.ammunition(tc.ammo, "Original stack", 2)
			alt := f.ammunition(tc.ammo, "Alternate stack", 1)
			f.act(combat.EncounterStart, "", f.target, 18, 1)
			if tc.weapon == "sling" {
				var shield uuid.UUID
				f.must(testPool.QueryRow(t.Context(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,properties)VALUES($1,$2,'Shield','armor','common',true,'{"srd521_id":"shield"}')RETURNING id`, f.campaign, f.actor).Scan(&shield))
				f.refused(attackIntent(weapon), "another known free hand")
				f.exec(`UPDATE items SET equipped=false WHERE id=$1`, shield)
			}
			p := f.previewIntent(attackIntent(weapon))
			if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Original stack") {
				t.Fatal(p)
			}
			req := f.request(p, f.target)
			f.exec(`UPDATE items SET quantity=CASE WHEN id=$1 THEN 1 ELSE 2 END WHERE id IN($1,$2)`, first, alt)
			before := campaignSnapshot(t, f.campaign)
			if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, req); err == nil || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("changed ammunition accepted: %v", err)
			}
			p = f.previewIntent(attackIntent(weapon))
			terminal, err := f.featureEngine().PreviewWeaponAttack(t.Context(), f.campaign, weapon, "")
			f.must(err)
			if !terminal.Available || terminal.ExpectedRevision != p.ExpectedRevision {
				t.Fatal(terminal, p)
			}
			q := f.request(p, f.target)
			result := f.roll(q, 1)
			r := receiptAs[srd521.AttackReceipt](t, result)
			if r.Outcome != "miss" {
				t.Fatal(r)
			}
			if qty, _, spent := f.itemState(alt); qty != 1 || spent != 1 {
				t.Fatal(qty, spent)
			}
			if qty, _, spent := f.itemState(wrong); qty != 10 || spent != 0 {
				t.Fatal(qty, spent)
			}
			if qty, _, spent := f.itemState(first); qty != 1 || spent != 0 {
				t.Fatal(qty, spent)
			}
			f.replays(q, result)
		})
	}
}

func TestIntegrationI03HordeBreakerSeparateStacks(t *testing.T) {
	f, second := packHunterTable(t, srd521.FeatureHordeBreaker, true)
	bow := f.equip("shortbow", "Shortbow")
	one := f.ammunition("arrows", "One", 1)
	two := f.ammunition("arrows", "Two", 1)
	p := f.previewIntent(attackIntent(bow, "horde-"+second.String()))
	if !p.Available {
		t.Fatal(p)
	}
	q := f.request(p, f.target)
	result := f.roll(q, 1, 1, 1, 1) // ranged against adjacent enemies: Disadvantage
	r := receiptAs[srd521.AttackReceipt](t, result)
	if r.Outcome != "miss" || r.HordeBreaker == nil || r.HordeBreaker.Outcome != "miss" {
		t.Fatal(r)
	}
	for _, id := range []uuid.UUID{one, two} {
		if qty, _, spent := f.itemState(id); qty != 0 || spent != 1 {
			t.Fatal(id, qty, spent)
		}
	}
	f.replays(q, result)
}
