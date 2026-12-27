//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// newKnockOutTable is the level 1 Fighter (Strength 16, Proficiency Bonus 2)
// with a Longsword and Wisdom 14 against a Wolf with hp Hit Points at 5 feet,
// in an encounter where the Fighter acts first.
func newKnockOutTable(t *testing.T, hp int) *featureTable {
	t.Helper()
	f, _ := newKnockOutPack(t, hp)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	return f
}

// newKnockOutPack is the same scene before Initiative, with a second Wolf that
// pack brings into the fight.
func newKnockOutPack(t *testing.T, hp int) (f *featureTable, hound uuid.UUID) {
	t.Helper()
	f = &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,abilities,wisdom}','14') WHERE id=$1`, f.actor)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=$2 WHERE id=$1`, f.target, hp)
	return f, f.addNPC("Hound", 30)
}

// pack puts the target and the 30 Hit Point Hound in one encounter group,
// each within 5 feet of the other, and keeps what else the target holds.
func (f *featureTable) pack(hound uuid.UUID) {
	f.t.Helper()
	f.wolfFacts(hound, 30, 5, "foe", f.target)
	f.exec(`UPDATE npcs SET properties=jsonb_set(jsonb_set(properties,'{srd521_target,encounter_group}','"pack"'),'{srd521_target,within_5_feet}',to_jsonb(ARRAY[$2::text])) WHERE id=$1`, f.target, hound.String())
}

func (f *featureTable) knockOutAttack() game.ActionIntent {
	return attackIntent(f.weapon, srd521.KnockOutOption)
}

// setFoeHP leaves a foe of the running encounter at hp Hit Points.
func (f *featureTable) setFoeHP(id uuid.UUID, hp int) {
	f.t.Helper()
	f.exec(`UPDATE npcs SET hp=$2 WHERE id=$1`, id, hp)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(id, hp); return nil })
}

// knockedOut is creature id's Hit Points, saved conditions and knock-out record.
func (f *featureTable) knockedOut(id uuid.UUID) (hp int, conditions srd521.Conditions, record *srd521.KnockOutRecord) {
	f.t.Helper()
	var properties []byte
	f.must(testPool.QueryRow(context.Background(), `SELECT hp,properties FROM npcs WHERE id=$1`, id).Scan(&hp, &properties))
	conditions, err := srd521.DecodeConditions(properties)
	f.must(err)
	var saved map[string]json.RawMessage
	f.must(json.Unmarshal(properties, &saved))
	record, err = srd521.DecodeKnockOut(saved[srd521.KnockOutKey])
	f.must(err)
	return hp, conditions, record
}

// advance moves the campaign clock the way the trusted time tool does.
func (f *featureTable) advance(hours, minutes int) {
	f.t.Helper()
	tx, err := testPool.Begin(context.Background())
	f.must(err)
	_, _, _, err = db.AdvanceCampaignTime(context.Background(), tx, f.campaign, hours, minutes)
	f.must(err)
	f.must(tx.Commit(context.Background()))
}

// asleep requires one live knock-out on the creature: 1 Hit Point, Prone and
// Unconscious from one instance, with its rest in the given state.
func (f *featureTable) asleep(id uuid.UUID, rest string) *srd521.KnockOutRecord {
	f.t.Helper()
	hp, conditions, record := f.knockedOut(id)
	if hp != 1 || !conditions.Prone || len(conditions.Instances) != 1 || !conditions.KnockedOut() || !record.Live() || record.Rest != rest || conditions.Instances[0] != record.Instance() {
		f.t.Fatalf("not knocked out with a %s rest: hp=%d %+v %+v", rest, hp, conditions, record)
	}
	return record
}

// awake requires the ended knock-out: still Prone, no longer Unconscious.
func (f *featureTable) awake(id uuid.UUID, hp int, rest, ended string) {
	f.t.Helper()
	got, conditions, record := f.knockedOut(id)
	if got != hp || !conditions.Prone || conditions.IsUnconscious() || len(conditions.Instances) != 0 || record == nil || record.Rest != rest || record.Ended != ended {
		f.t.Fatalf("not awake with a %s rest ended by %s: hp=%d %+v %+v", rest, ended, got, conditions, record)
	}
}

// #2066: a Longsword hit that would drop the Wolf leaves it at 1 Hit Point,
// Unconscious and Prone, and starts its Short Rest. The encounter is won.
func TestIntegrationKnockOutWithAMeleeHit(t *testing.T) {
	f := newKnockOutTable(t, 5)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(f.knockOutAttack())
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Knock out: if this hit would reduce the creature to 0 Hit Points") || !slices.Contains(p.SourceIDs, srd521.KnockOutSource) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// Without the option the preview says nothing about it.
	if plain := f.previewIntent(attackIntent(f.weapon)); strings.Contains(strings.Join(plain.Options, " "), "Knock out") {
		t.Fatalf("plain preview: %+v", plain.Options)
	}

	// d20 15 hits AC 12; d8 6 + 3 deals 9 to the Wolf's 5.
	start, xp := f.clock(), f.number(`SELECT experience FROM player_characters WHERE id=$1`, f.actor)
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 6}, append(slices.Clone(actionStages), [2]string{"npcs", "UPDATE"})...)
	request, result := f.races(request, 15, 6)
	r := receiptAs[srd521.AttackReceipt](t, result)
	if r.KnockOut == nil || !r.KnockOut.Applied || r.KnockOut.Immune || r.KnockOut.StartedAt != start || !slices.Contains(r.SourceIDs, srd521.KnockOutSource) || !strings.Contains(result.Narrative, "Unconscious instead of dying") {
		t.Fatalf("knock-out: %+v %s", r.KnockOut, result.Narrative)
	}
	if record := f.asleep(f.target, srd521.KnockOutResting); record.StartedAt != start {
		t.Fatalf("rest started at %d, want %d", record.StartedAt, start)
	}
	if f.number(`SELECT alive::int FROM npcs WHERE id=$1`, f.target) != 1 || f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND properties ? 'srd521_death'`, f.target) != 0 {
		t.Fatal("the knocked-out Wolf was recorded as dead")
	}
	// It counts as defeated: the encounter ends and the Wolf's 50 XP are earned.
	if f.encounter().Status != "completed" || f.number(`SELECT experience FROM player_characters WHERE id=$1`, f.actor) != xp+50 {
		t.Fatalf("encounter %s, xp %d", f.encounter().Status, f.number(`SELECT experience FROM player_characters WHERE id=$1`, f.actor))
	}
	f.replays(request, result)
	f.asleep(f.target, srd521.KnockOutResting)

	// It can't fight alone, so no encounter starts with it.
	f.refused(game.ActionIntent{Kind: combat.EncounterStart, EntryID: f.weapon.String()}, "It is knocked out")

	// A minute short of the hour it still sleeps. The hour ends the rest and
	// the condition, and leaves it Prone.
	f.advance(0, 59)
	f.asleep(f.target, srd521.KnockOutResting)
	f.advance(0, 1)
	f.awake(f.target, 1, srd521.KnockOutRested, srd521.KnockOutEndedRest)
	// The same creature can be fought again, still Prone, and earns nothing
	// a second time.
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	if wolf := f.wolf(); !wolf.Prone || wolf.IsUnconscious() {
		t.Fatalf("second encounter: %+v", wolf.Conditions)
	}
	f.act(srd521.MartialAttack, f.knockOutAttack().EntryID, f.target, 15, 12, 6)
	f.asleep(f.target, srd521.KnockOutResting)
	if f.encounter().Status != "completed" || f.number(`SELECT experience FROM player_characters WHERE id=$1`, f.actor) != xp+50 {
		t.Fatal("the second knock-out earned XP or left the encounter open")
	}
}

// #2066: without the option the same hit kills, a hit that leaves the target
// above 0 Hit Points changes nothing special, and ranged attacks refuse it.
func TestIntegrationKnockOutNeedsAMeleeHitThatWouldDrop(t *testing.T) {
	t.Run("no option", func(t *testing.T) {
		f := newKnockOutTable(t, 5)
		r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, f.weapon.String(), f.target, 15, 6))
		hp, conditions, record := f.knockedOut(f.target)
		if r.KnockOut != nil || hp != 0 || !conditions.IsZero() || record != nil || f.number(`SELECT alive::int FROM npcs WHERE id=$1`, f.target) != 0 {
			t.Fatalf("ordinary kill: %+v hp=%d %+v %+v", r.KnockOut, hp, conditions, record)
		}
	})
	t.Run("above 0", func(t *testing.T) {
		f := newKnockOutTable(t, 10)
		result := f.act(srd521.MartialAttack, f.knockOutAttack().EntryID, f.target, 15, 6)
		hp, conditions, record := f.knockedOut(f.target)
		if r := receiptAs[srd521.AttackReceipt](t, result); r.KnockOut != nil || hp != 1 || !conditions.IsZero() || record != nil || f.encounter().Status != "active" || f.wolf().IsUnconscious() || strings.Contains(result.Narrative, "Knock out") {
			t.Fatalf("nonlethal hit: %+v hp=%d %+v %+v", r.KnockOut, hp, conditions, record)
		}
	})
	t.Run("miss", func(t *testing.T) {
		f := newKnockOutTable(t, 5)
		if r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, f.knockOutAttack().EntryID, f.target, 2)); r.Outcome != "miss" || r.KnockOut != nil || f.wolf().HP != 5 {
			t.Fatalf("miss: %+v", r)
		}
	})
	t.Run("ranged", func(t *testing.T) {
		f := newKnockOutTable(t, 5)
		bow := f.equip("shortbow", "Shortbow")
		f.ammunition("arrows", "Arrows", 5)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','false') WHERE id=$1`, f.actor)
		f.refused(attackIntent(bow, srd521.KnockOutOption), srd521.KnockOutMeleeReason)
		javelin := f.equip("javelin", "Javelin")
		f.refused(attackIntent(javelin, "throw", srd521.KnockOutOption), srd521.KnockOutMeleeReason)
		// The same Javelin swung in melee may: d20 15, d6 2 + 3.
		if r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, attackIntent(javelin, srd521.KnockOutOption).EntryID, f.target, 15, 2)); r.KnockOut == nil {
			t.Fatalf("melee javelin: %+v", r)
		}
		f.asleep(f.target, srd521.KnockOutResting)
	})
	// The rest of a hit's damage is discarded, whichever part would drop the
	// Wolf: here Sneak Attack does.
	t.Run("extra damage", func(t *testing.T) {
		f, _ := newRogueTable(t, 5)
		f.exec(`UPDATE npcs SET hp=10 WHERE id=$1`, f.target)
		rapier := f.equip("rapier", "Rapier")
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		f.act(combat.EncounterSteadyAim, "", uuid.Nil)
		// d20s 15 and 3, d8 2 + 2, then 3d6 of 6.
		r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, attackIntent(rapier, srd521.KnockOutOption).EntryID, f.target, 15, 3, 2, 6, 6, 6))
		if r.SneakAttack == nil || r.KnockOut == nil || !r.KnockOut.Applied {
			t.Fatalf("sneak attack: %+v", r)
		}
		f.asleep(f.target, srd521.KnockOutResting)
	})
	t.Run("unarmed strike", func(t *testing.T) {
		f := newKnockOutTable(t, 3)
		p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage + "+" + srd521.KnockOutOption})
		if !strings.Contains(strings.Join(p.Options, " "), "Knock out:") {
			t.Fatalf("unarmed preview: %+v", p)
		}
		// d20 15 hits; 1 + 3 Bludgeoning.
		if r := receiptAs[srd521.UnarmedReceipt](t, f.roll(f.request(p, f.target), 15)); r.Attack == nil || r.Attack.KnockOut == nil || !r.Attack.KnockOut.Applied {
			t.Fatalf("unarmed: %+v", r)
		}
		f.asleep(f.target, srd521.KnockOutResting)
		if f.encounter().Status != "completed" {
			t.Fatal("the encounter did not end")
		}
		f.refused(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedGrapple + "+" + srd521.KnockOutOption}, "")
	})
}

// #2066: the choice also rides an Opportunity Attack, skips the save of a
// creature that would otherwise rise again, and works outside an encounter.
func TestIntegrationKnockOutOnOtherMeleeHits(t *testing.T) {
	t.Run("opportunity attack", func(t *testing.T) {
		f, _ := newKnockOutPack(t, 5)
		f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,tactic}','"withdraw"') WHERE id=$1`, f.target)
		f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
		// The Wolf bites (d20 1) and then leaves the Fighter's reach.
		f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
		if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterReact, EntryID: f.knockOutAttack().EntryID}); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Knock out:") {
			t.Fatalf("opportunity attack preview: %+v", p)
		}
		r := receiptAs[srd521.AttackReceipt](t, f.act(combat.EncounterReact, f.knockOutAttack().EntryID, f.target, 15, 6))
		if r.KnockOut == nil || f.encounter().Status != "completed" {
			t.Fatalf("opportunity attack: %+v", r)
		}
		f.asleep(f.target, srd521.KnockOutResting)
	})
	t.Run("retaliation", func(t *testing.T) {
		f := newFeatureTable(t, "barbarian18")
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"berserker"') WHERE id=$1`, f.actor)
		f.openFoe()
		f.act(combat.EncounterStart, "", f.target, 18, 2, 2)
		f.act(combat.EncounterEndTurn, "", uuid.Nil, 20)
		f.exec(`UPDATE npcs SET hp=1 WHERE id=$1`, f.target)
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(f.target, 1); return nil })
		if p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterReact, EntryID: f.knockOutAttack().EntryID}); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Knock out:") {
			t.Fatalf("retaliation preview: %+v", p)
		}
		if r := receiptAs[srd521.AttackReceipt](t, f.act(combat.EncounterReact, f.knockOutAttack().EntryID, f.target, 15, 4)); r.KnockOut == nil || f.encounter().Status != "completed" {
			t.Fatalf("retaliation: %+v", r)
		}
		f.asleep(f.target, srd521.KnockOutResting)
	})
	t.Run("cleave", func(t *testing.T) {
		f, second := newPackTable(t)
		greataxe := f.equip("greataxe", "Greataxe")
		f.setFoeHP(f.target, 5)
		f.setFoeHP(second, 4)
		xp := f.number(`SELECT experience FROM player_characters WHERE id=$1`, f.actor)
		// One choice covers both attacks: 9 damage to the first Wolf's 5 Hit
		// Points and Cleave's 5 to the second's 4.
		result := f.act(srd521.MartialAttack, greataxe.String()+"+cleave-"+second.String()+"+knock-out", f.target, 15, 6, 14, 5)
		r := receiptAs[srd521.AttackReceipt](t, result)
		if r.KnockOut == nil || r.Mastery == nil || r.Mastery.Cleave == nil || r.Mastery.Cleave.KnockOut == nil || strings.Count(result.Narrative, "Unconscious instead of dying") != 2 {
			t.Fatalf("cleave: %+v %s", r, result.Narrative)
		}
		if first, other := f.asleep(f.target, srd521.KnockOutResting), f.asleep(second, srd521.KnockOutResting); first.InstanceID != other.InstanceID {
			t.Fatalf("one confirmation, two sources: %+v %+v", first, other)
		}
		if f.encounter().Status != "completed" || f.number(`SELECT experience FROM player_characters WHERE id=$1`, f.actor) != xp+100 {
			t.Fatalf("after cleave: %s", f.encounter().Status)
		}
	})
	t.Run("horde breaker", func(t *testing.T) {
		f, second := packHunterTable(t, srd521.FeatureHordeBreaker, true)
		f.setFoeHP(second, 4)
		// The first attack misses and the second (d20 14, d8 3 + 3) lands.
		r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, f.weapon.String()+"+horde-"+second.String()+"+knock-out", f.target, 2, 14, 3))
		if r.KnockOut != nil || r.HordeBreaker == nil || r.HordeBreaker.KnockOut == nil || f.encounter().Status != "active" {
			t.Fatalf("horde breaker: %+v", r)
		}
		f.asleep(second, srd521.KnockOutResting)
	})
	t.Run("wild shape", func(t *testing.T) {
		f := newDruidTable(t)
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		f.act(combat.EncounterWildShape, "wolf", uuid.Nil)
		f.setFoeHP(f.target, 3)
		bite := game.ActionIntent{Kind: combat.EncounterWildShape, EntryID: "form-attack:bite+knock-out"}
		if p := f.previewIntent(bite); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Knock out:") || !slices.Contains(p.SourceIDs, srd521.KnockOutSource) {
			t.Fatalf("preview: %+v", p)
		}
		f.refused(game.ActionIntent{Kind: combat.EncounterWildShape, EntryID: "form-attack:bite+knock-out+knock-out"}, "form's actions")
		result := f.act(bite.Kind, bite.EntryID, f.target, 15, 4)
		if r := receiptAs[srd521.FormActionReceipt](t, result); len(r.Attacks) != 1 || r.Attacks[0].KnockOut == nil || !strings.Contains(result.Narrative, "Unconscious instead of dying") || f.encounter().Status != "completed" {
			t.Fatalf("bite: %+v %s", r, result.Narrative)
		}
		f.asleep(f.target, srd521.KnockOutResting)
	})
	t.Run("wild shape multiattack", func(t *testing.T) {
		f := newResourceTable(t, "druid", 9, 10)
		f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
		f.openFoe()
		f.spend(map[string]any{"known_forms": []string{"brown-bear"}})
		f.act(combat.EncounterStart, "", f.target, 18, 1)
		f.act(combat.EncounterWildShape, "brown-bear", uuid.Nil)
		f.setFoeHP(f.target, 3)
		// The bite knocks the creature out, so the claw is not made.
		result := f.act(combat.EncounterWildShape, "form-attack:multiattack+knock-out", f.target, 15, 4)
		if r := receiptAs[srd521.FormActionReceipt](t, result); len(r.Attacks) != 1 || r.Attacks[0].KnockOut == nil || !strings.Contains(result.Narrative, "rest of its attacks are not made") {
			t.Fatalf("multiattack: %+v %s", r, result.Narrative)
		}
		f.asleep(f.target, srd521.KnockOutResting)
	})
	t.Run("undead fortitude", func(t *testing.T) {
		f, _ := newKnockOutPack(t, 5)
		f.exec(`UPDATE npcs SET properties=jsonb_build_object('srd521_target',$2::jsonb) WHERE id=$1`, f.target, rosterRuling(t, f.actor, srd521.FoeZombie, 5))
		f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
		if r := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, f.knockOutAttack().EntryID, f.target, 15, 6)); r.KnockOut == nil {
			t.Fatalf("zombie: %+v", r)
		}
		f.asleep(f.target, srd521.KnockOutResting)
		// Damage interrupts the rest. Undead Fortitude (d20 20) keeps the
		// Zombie at 1 Hit Point, and no later hour wakes it.
		f.act(srd521.MartialAttack, f.weapon.String(), f.target, 15, 6, 20)
		f.asleep(f.target, srd521.KnockOutInterrupted)
		f.advance(2, 0)
		f.asleep(f.target, srd521.KnockOutInterrupted)
	})
	t.Run("outside an encounter", func(t *testing.T) {
		f := newKnockOutTable(t, 5)
		f.act(srd521.MartialAttack, f.knockOutAttack().EntryID, f.target, 15, 6)
		first := f.asleep(f.target, srd521.KnockOutResting)
		f.advance(0, 20)
		// Knocking it out again starts the rest over: still one instance and
		// one record.
		f.act(srd521.MartialAttack, f.knockOutAttack().EntryID, f.target, 15, 6)
		if again := f.asleep(f.target, srd521.KnockOutResting); again.InstanceID == first.InstanceID || again.StartedAt != first.StartedAt+1200 {
			t.Fatalf("second knock-out: %+v after %+v", again, first)
		}
		// Without the choice the hit kills it, and the record goes with it.
		f.act(srd521.MartialAttack, f.weapon.String(), f.target, 15, 6)
		if hp, _, record := f.knockedOut(f.target); hp != 0 || record != nil || f.number(`SELECT alive::int FROM npcs WHERE id=$1`, f.target) != 0 {
			t.Fatalf("killed: hp=%d %+v", hp, record)
		}
		f.refused(game.ActionIntent{Kind: srd521.FirstAid}, "No creature here")
	})
}

// #2066: Initiative interrupts the rest. The Wolf joins its pack's fight
// asleep, and no later hour wakes it.
func TestIntegrationKnockOutRestInterruptedByInitiative(t *testing.T) {
	f, hound := newKnockOutPack(t, 5)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	f.act(srd521.MartialAttack, f.knockOutAttack().EntryID, f.target, 15, 6)
	f.advance(0, 20)
	f.pack(hound)
	f.asleep(f.target, srd521.KnockOutResting)

	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart, EntryID: f.weapon.String()})
	request := f.request(start, hound)
	// The Wolf is Incapacitated, so it keeps the lower of d20 20 and 4 (+2).
	f.rollsBack(request, []int{18, 1, 20, 4}, [2]string{"npcs", "UPDATE"}, [2]string{"session_logs", "INSERT"})
	f.roll(request, 18, 1, 20, 4)
	f.asleep(f.target, srd521.KnockOutInterrupted)
	if wolf := f.actor2(f.target); wolf.InitiativeDie != 4 || wolf.Initiative != 6 {
		t.Fatalf("Initiative while Incapacitated: %+v", wolf)
	}
	if wolf := f.actor2(f.target); !wolf.KnockedOut() || !wolf.Prone || f.encounter().Status != "active" || f.encounter().Focus != hound {
		t.Fatalf("joined: %+v focus %s", wolf, f.encounter().Focus)
	}
	// It takes no turn of its own: only the Hound bites (d20 1).
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)

	// Knocking out the last foe still standing ends the encounter.
	f.exec(`UPDATE npcs SET hp=5 WHERE id=$1`, hound)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { e.SetHP(hound, 5); return nil })
	f.act(srd521.MartialAttack, f.knockOutAttack().EntryID, hound, 15, 6)
	if f.encounter().Status != "completed" {
		t.Fatal("every foe is knocked out, but the encounter is still active")
	}
	f.asleep(hound, srd521.KnockOutResting)
	// The Hound's uninterrupted hour wakes it, and not the Wolf.
	f.advance(1, 0)
	f.awake(hound, 1, srd521.KnockOutRested, srd521.KnockOutEndedRest)
	f.asleep(f.target, srd521.KnockOutInterrupted)
	f.advance(8, 0)
	f.asleep(f.target, srd521.KnockOutInterrupted)
}

// #2066: any regained Hit Point ends the condition at once and does not stop
// the rest. No player action heals such a creature, so the committed healing is
// injected.
func TestIntegrationKnockOutEndsWithHealing(t *testing.T) {
	f := newKnockOutTable(t, 5)
	f.act(srd521.MartialAttack, f.knockOutAttack().EntryID, f.target, 15, 6)
	f.advance(0, 10)
	heal := func(id uuid.UUID, encounter *combat.Encounter) (woke []string) {
		t.Helper()
		f.trusted(func(tx pgx.Tx, current *combat.Encounter) error {
			if _, err := tx.Exec(context.Background(), `UPDATE npcs SET hp=2 WHERE id=$1`, id); err != nil {
				return err
			}
			if encounter != nil {
				current.SetHP(id, 2)
			}
			var err error
			woke, err = engine.SettleKnockOuts(context.Background(), tx, f.campaign, current)
			return err
		})
		return woke
	}
	heal(f.target, nil)
	f.awake(f.target, 2, srd521.KnockOutResting, srd521.KnockOutEndedHealing)
	f.advance(0, 50)
	f.awake(f.target, 2, srd521.KnockOutRested, srd521.KnockOutEndedHealing)

	// In an encounter the creature wakes there.
	g, hound := newKnockOutPack(t, 5)
	g.act(combat.EncounterStart, g.weapon.String(), g.target, 18, 1)
	g.act(srd521.MartialAttack, g.knockOutAttack().EntryID, g.target, 15, 6)
	g.pack(hound)
	g.act(combat.EncounterStart, g.weapon.String(), hound, 18, 1, 1, 1)
	f = g
	if woke := heal(g.target, g.encounter()); !slices.Equal(woke, []string{"Practice foe"}) {
		t.Fatalf("woke: %v", woke)
	}
	if wolf := g.actor2(g.target); wolf.IsUnconscious() || !wolf.Prone || wolf.HP != 2 {
		t.Fatalf("healed wolf: %+v", wolf)
	}
	if hp, conditions, record := g.knockedOut(g.target); hp != 2 || conditions.IsUnconscious() || record.Ended != srd521.KnockOutEndedHealing || record.Rest != srd521.KnockOutInterrupted {
		t.Fatalf("healed: %d %+v %+v", hp, conditions, record)
	}
}

// #2066: first aid is a confirmed action with a DC 10 Wisdom (Medicine) check.
// A failure spends it and changes nothing; a success wakes the creature.
func TestIntegrationKnockOutFirstAid(t *testing.T) {
	aid := game.ActionIntent{Kind: srd521.FirstAid}
	f := newKnockOutTable(t, 5)
	f.refused(aid, "No creature here is Unconscious from being knocked out.")
	f.act(srd521.MartialAttack, f.knockOutAttack().EntryID, f.target, 15, 6)

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(aid)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || p.Modifier == nil || p.Modifier.Value != 2 || !strings.Contains(strings.Join(p.Options, " "), "DC 10 Wisdom (Medicine)") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	stray := aid
	stray.EntryID = "x"
	f.refused(stray, "no other choice")
	// Only a knocked-out creature within reach is a target.
	refused := f.request(p, uuid.New())
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, refused); err == nil {
		t.Fatal("first aid on an unknown creature")
	}

	// Wisdom (Medicine) +2: d20 7 totals 9 and fails. Outside an encounter the
	// action takes 6 seconds.
	clock := f.clock()
	request := f.request(p, f.target)
	result := f.roll(request, 7)
	r := receiptAs[srd521.FirstAidReceipt](t, result)
	if r.Woke || r.Check.Total != 9 || r.Check.Outcome != "failure" || r.TimeAfter != clock+6 || f.clock() != clock+6 {
		t.Fatalf("failure: %+v", r)
	}
	f.asleep(f.target, srd521.KnockOutResting)
	f.replays(request, result)

	// d20 8 totals 10 and succeeds.
	request = f.request(f.previewIntent(aid), f.target)
	f.rollsBack(request, []int{8}, [2]string{"npcs", "UPDATE"}, [2]string{"campaign_time", "UPDATE"}, [2]string{"turn_attempts", "INSERT"}, [2]string{"session_logs", "INSERT"}, [2]string{"campaigns", "UPDATE"})
	request, result = f.races(request, 8)
	if r = receiptAs[srd521.FirstAidReceipt](t, result); !r.Woke || r.Check.Total != 10 || r.Target != "Practice foe" || !strings.Contains(result.Narrative, "stays Prone") {
		t.Fatalf("success: %+v %s", r, result.Narrative)
	}
	f.awake(f.target, 1, srd521.KnockOutResting, srd521.KnockOutEndedFirstAid)
	f.replays(request, result)
	f.refused(aid, "No creature here is Unconscious from being knocked out.")
}

// #2066: in an encounter first aid spends the action of the player's own turn.
func TestIntegrationKnockOutFirstAidInAnEncounter(t *testing.T) {
	aid := game.ActionIntent{Kind: srd521.FirstAid}
	f, hound := newKnockOutPack(t, 5)
	f.pack(hound)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1, 1)
	f.act(srd521.MartialAttack, f.knockOutAttack().EntryID, f.target, 15, 6)
	if f.encounter().Status != "active" || !f.actor2(f.target).KnockedOut() || f.encounter().Focus != hound {
		t.Fatalf("after the knock-out: %+v", f.encounter())
	}
	f.refused(aid, "no eligible action remains")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)

	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		d := 10
		e.SpaceOf(f.target).DistanceFeet = &d
		return nil
	})
	f.refused(aid, "within 5 feet")
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		d := 5
		e.SpaceOf(f.target).DistanceFeet = &d
		return nil
	})
	clock := f.clock()
	p := f.previewIntent(aid)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target {
		t.Fatalf("preview: %+v", p)
	}
	r := receiptAs[srd521.FirstAidReceipt](t, f.roll(f.request(p, f.target), 1))
	if r.Woke || !f.actor2(f.target).KnockedOut() || f.encounter().Budget.Action || f.clock() != clock {
		t.Fatalf("failure: %+v %+v", r, f.encounter().Budget)
	}
	f.refused(aid, "no eligible action remains")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	r = receiptAs[srd521.FirstAidReceipt](t, f.act(srd521.FirstAid, "", f.target, 19))
	if wolf := f.actor2(f.target); !r.Woke || wolf.IsUnconscious() || !wolf.Prone || wolf.HP != 1 || f.encounter().Status != "active" {
		t.Fatalf("success: %+v %+v", r, wolf)
	}
	// Awake, it fights again: both Wolves bite, with Pack Tactics.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1, 1, 1)
}
