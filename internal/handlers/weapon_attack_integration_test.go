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
	f.refused(attackIntent(f.equip("light-crossbow", "Light Crossbow")), "Loading")
	// Shortbow at 30 feet: Dexterity +2 and Proficiency Bonus 3; d20 10 hits.
	bow := f.equip("shortbow", "Shortbow")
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
