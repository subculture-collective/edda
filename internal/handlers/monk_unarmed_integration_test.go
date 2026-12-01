//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (f *featureTable) encounter() *combat.Encounter {
	f.t.Helper()
	encounter, err := game.ReadEncounter(context.Background(), testPool, f.campaign)
	f.must(err)
	return encounter
}

func (f *featureTable) foe() combat.EncounterActor {
	f.t.Helper()
	for _, a := range f.encounter().Actors {
		if !a.Player {
			return a
		}
	}
	f.t.Fatal("no foe")
	return combat.EncounterActor{}
}

func (f *featureTable) act(kind, entry string, target uuid.UUID, faces ...int) *engine.TurnResult {
	f.t.Helper()
	return f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: kind, EntryID: entry}), target), faces...)
}

// refused requires an unavailable preview naming want.
func (f *featureTable) refused(intent game.ActionIntent, want string) {
	f.t.Helper()
	p := f.previewIntent(intent)
	reason := p.Reason
	for _, target := range p.Targets {
		reason += " " + target.UnavailableReason
	}
	if p.Available || !strings.Contains(reason, want) {
		f.t.Fatalf("%s %s: available=%t reason %q, want %q", intent.Kind, intent.EntryID+intent.Skill, p.Available, reason, want)
	}
}

// trusted runs a trusted condition source against the saved state and, in an
// encounter, saves the changed encounter as its own history entry.
func (f *featureTable) trusted(apply func(tx pgx.Tx, encounter *combat.Encounter) error) {
	f.t.Helper()
	ctx := context.Background()
	encounter := f.encounter()
	tx, err := testPool.Begin(ctx)
	f.must(err)
	defer func() { _ = tx.Rollback(ctx) }()
	f.must(apply(tx, encounter))
	if encounter != nil && encounter.Status == "active" {
		calls, err := json.Marshal([]map[string]any{{"Result": map[string]any{"encounter": encounter}}})
		f.must(err)
		_, err = tx.Exec(ctx, `INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,MAX(turn_number)+1,'Trusted condition','meta','',$2 FROM session_logs WHERE campaign_id=$1`, f.campaign, calls)
		f.must(err)
	}
	f.must(tx.Commit(ctx))
}

const unarmedTestSource = "srd-5.2.1:content/spells/test-source"

func TestIntegrationUnarmedStrike(t *testing.T) {
	ctx := context.Background()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	foeFacts := func(facts, saves string) {
		props := fmt.Sprintf(`{"srd521_target":{"profile":"ordinary-spatial-fixture-v1","actor_id":"%s","distance_feet":5,"line_of_sight":true,"cover":"none"%s}%s}`, f.actor, facts, saves)
		f.exec(`UPDATE npcs SET properties=$2 WHERE id=$1`, f.target, props)
	}
	const sizes = `,"size":"medium","actor_size":"medium"`
	const saves = `,"srd521_physical_saves":{"profile":"physical-saves-v1","strength":0,"dexterity":0}`
	strike := func(option string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: option}
	}
	foeFacts(sizes, saves)
	f.refused(strike(srd521.UnarmedDamage), "No supported encounter")
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 2)

	// A longsword and a Shield fill both hands. Damage needs neither.
	f.refused(strike(srd521.UnarmedGrapple), "free hand")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','false') WHERE id=$1`, f.actor)
	f.refused(strike("trip"), "Choose Unarmed Strike")

	// Preview rolls and writes nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(strike(srd521.UnarmedDamage))
	if !p.Available || p.Modifier == nil || p.Modifier.Value != 5 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("damage preview: %+v", p)
	}
	if _, err := f.featureEngine().ConfirmAction(ctx, f.campaign, f.request(p, uuid.New())); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("guessed target: %v", err)
	}
	result := f.act(combat.EncounterUnarmed, srd521.UnarmedDamage, f.target, 15)
	hit := receiptAs[srd521.UnarmedReceipt](t, result)
	if hit.Attack == nil || hit.Attack.Damage != 4 || !hit.Applied || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 96 {
		t.Fatalf("damage: %+v", hit)
	}
	// A Fighter has one attack per Attack action.
	f.refused(strike(srd521.UnarmedDamage), "no eligible action")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)

	// Facts the choice needs are checked before any roll.
	foeFacts(`,"size":"huge","actor_size":"medium"`, saves)
	f.refused(strike(srd521.UnarmedGrapple), "more than one size larger")
	f.refused(strike(srd521.UnarmedShovePush), "more than one size larger")
	foeFacts(`,"size":"medium"`, saves)
	f.refused(strike(srd521.UnarmedGrapple), "Clarify both creatures' sizes")
	foeFacts(sizes, "")
	f.refused(strike(srd521.UnarmedShoveProne), "saving throws")
	foeFacts(sizes, saves)

	// A failed save starts a grapple through the encounter, once.
	grapple := f.request(f.previewIntent(strike(srd521.UnarmedGrapple)), f.target)
	f.rollsBack(grapple, []int{5}, actionStages[1:]...)
	grapple, result = f.races(grapple, 5)
	held := receiptAs[srd521.UnarmedReceipt](t, result)
	if held.Save == nil || held.Save.Ability != "strength" || held.DC != 13 || !held.Applied || held.Hand != srd521.GrappleHandOff {
		t.Fatalf("grapple: %+v", held)
	}
	if strings.Contains(string(result.AppliedToolCalls[0].Result), `"modifier":0,"total"`) {
		t.Fatal("receipt discloses the target's saving throw modifier")
	}
	f.replays(grapple, result)
	foe := f.foe()
	if len(foe.Instances) != 1 || foe.Instances[0].Condition != srd521.ConditionGrappled || foe.Instances[0].EscapeDC != 13 || foe.Instances[0].Creator != f.actor.String() {
		t.Fatalf("saved grapple: %+v", foe.Instances)
	}
	// Dragging a same-size creature costs 1 extra foot per foot.
	if move := f.previewIntent(game.ActionIntent{Kind: combat.EncounterMove}); !move.Available || move.Costs[0].Amount != 10 {
		t.Fatalf("drag: %+v", move)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.refused(strike(srd521.UnarmedGrapple), "Both of your hands are occupied")

	// A successful save changes nothing.
	result = f.act(combat.EncounterUnarmed, srd521.UnarmedShovePush, f.target, 20)
	if kept := receiptAs[srd521.UnarmedReceipt](t, result); kept.Applied || *f.encounter().Space.DistanceFeet != 5 {
		t.Fatalf("successful save: %+v", kept)
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)

	// A failed save pushes it 5 feet, which breaks the grapple.
	result = f.act(combat.EncounterUnarmed, srd521.UnarmedShovePush, f.target, 3)
	if pushed := receiptAs[srd521.UnarmedReceipt](t, result); !pushed.Applied || *f.encounter().Space.DistanceFeet != 10 || len(f.foe().Instances) != 0 {
		t.Fatalf("push: %+v %+v", pushed, f.foe())
	}
	f.act(combat.EncounterEndTurn, "", uuid.Nil)
	f.refused(strike(srd521.UnarmedShoveProne), "Out of reach")
	f.act(combat.EncounterApproach, "", uuid.Nil)

	// Shove to Prone; the foe stands as its turn starts, then attacks.
	f.act(combat.EncounterUnarmed, srd521.UnarmedShoveProne, f.target, 4)
	if !f.foe().Prone {
		t.Fatal("shove left the foe standing")
	}
	f.refused(strike(srd521.UnarmedShoveProne), "already Prone")
	f.refused(strike(srd521.UnarmedDamage), "no eligible action")
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if f.foe().Prone || !strings.Contains(result.Narrative, "Practice foe stands up from Prone.") {
		t.Fatalf("stand: %+v %s", f.foe(), result.Narrative)
	}

	// Stunned (#777): the Strength save fails without a die, and an
	// Incapacitated creature takes no action on its turn.
	f.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
		_, err := engine.ApplyConditionInstance(ctx, tx, f.campaign, f.target, e, srd521.ConditionInstance{ID: "stun", Condition: srd521.ConditionStunned, Source: unarmedTestSource}, f.faces)
		return err
	})
	result = f.act(combat.EncounterUnarmed, srd521.UnarmedShoveProne, f.target)
	if stunned := receiptAs[srd521.UnarmedReceipt](t, result); stunned.Save.AutomaticFailure != "the target is Stunned" || len(stunned.Save.Dice) != 0 || !stunned.Applied {
		t.Fatalf("stunned save: %+v", stunned.Save)
	}
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil)
	if strings.Contains(result.Narrative, "bludgeoning damage") {
		t.Fatalf("a Stunned foe attacked: %s", result.Narrative)
	}
	// Only the applying source expires its instance, and only that one.
	f.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
		if _, err := engine.ExpireConditionInstance(ctx, tx, f.campaign, f.target, e, "stun", srd521.UnarmedSource); err == nil {
			t.Fatal("another source expired the instance")
		}
		if _, err := engine.ApplyConditionInstance(ctx, tx, f.campaign, uuid.New(), e, srd521.ConditionInstance{ID: "x", Condition: srd521.ConditionStunned, Source: unarmedTestSource}, f.faces); !errors.Is(err, engine.ErrConditionActor) {
			t.Fatalf("foreign creature: %v", err)
		}
		_, err := engine.ExpireConditionInstance(ctx, tx, f.campaign, f.target, e, "stun", unarmedTestSource)
		return err
	})
	// Stunned doesn't set Speed to 0, so it stood up as its turn started.
	if foe := f.foe(); foe.IsIncapacitated() || foe.Prone {
		t.Fatalf("expiry: %+v", foe)
	}
}

// monk replaces the spatial campaign's Fighter with the isolated Monk.
func newMonkTable(t *testing.T, level, xp int) *featureTable {
	t.Helper()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	hp := 10 + (level-1)*7
	stats := fmt.Sprintf(`{"srd521":{"class":"monk","fighting_style":"","abilities":{"strength":12,"dexterity":16,"constitution":14,"intelligence":10,"wisdom":14,"charisma":8},"skills":["acrobatics","stealth"],"armor":"none","shield":false,"second_wind":0,"hit_dice":%d,"monk":{"profile":"monk-features-isolated-v1","isolated_entitlement":true}}}`, level)
	f.exec(`UPDATE player_characters SET stats=$2::jsonb,hp=$3,max_hp=$3,level=$4,experience=$5 WHERE id=$1`, f.actor, stats, hp, level, xp)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	return f
}

func TestIntegrationMonkExtraAttackAndDeflect(t *testing.T) {
	ctx := context.Background()
	f := newMonkTable(t, 5, 6500)
	_, version, err := srd521.BeastRecord("wolf-v1")
	f.must(err)
	f.exec(`UPDATE npcs SET properties=$2 WHERE id=$1`, f.target, fmt.Sprintf(`{"srd521_target":{"profile":"wolf-v1","actor_id":"%s","distance_feet":5,"line_of_sight":true,"cover":"none","pack_ally":{"present":false},"beast":{"version":"%s","action_id":"bite","target_size":"medium"}}}`, f.actor, version))
	sheet := f.sheet()
	if sheet.Defenses["armor-class"].Value != 15 || sheet.WalkingSpeed() != 40 {
		t.Fatalf("sheet: %+v %+v", sheet.Defenses["armor-class"], sheet.Speed)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	player := f.encounter().Actors[0]
	if !player.Player || player.Speed != 40 || player.AttacksPerAction != 2 || f.encounter().Budget.Movement != 40 {
		t.Fatalf("start: %+v %+v", player, f.encounter().Budget)
	}

	// One Attack action makes two Unarmed Strikes and no third.
	f.act(combat.EncounterUnarmed, srd521.UnarmedDamage, f.target, 2)
	if b := f.encounter().Budget; b.Action || b.Attacks != 1 {
		t.Fatalf("first strike: %+v", b)
	}
	second := f.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage})
	if !second.Available || second.Costs[0].ResourceID != "extra-attack" {
		t.Fatalf("second strike: %+v", second)
	}
	f.roll(f.request(second, f.target), 2)
	f.refused(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage}, "no eligible action")

	// The wolf's hit waits before any damage.
	hp := f.hp()
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	e := f.encounter()
	if !e.DeflectPending() || f.hp() != hp || e.Active().Player || !strings.Contains(result.Narrative, "damage is waiting") {
		t.Fatalf("pending: %+v hp=%d %s", e.Reaction, f.hp(), result.Narrative)
	}
	waiting := e.Reaction.Pending.Deflect.Attack.Damage
	f.refused(game.ActionIntent{Kind: combat.EncounterEndTurn}, "pending reaction")
	f.refused(game.ActionIntent{Kind: combat.EncounterReact, EntryID: f.weapon.String()}, "")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterDeflect})
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != "reaction" || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("deflect preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{1}, actionStages[1:]...)
	request, result = f.races(request, 1)
	deflect := receiptAs[srd521.DeflectReceipt](t, result)
	// 1d10 (1) + Dexterity 3 + Monk level 5 = 9 against 1d6 (6) + 2 = 8.
	if deflect.Reduction != 9 || deflect.DamageBefore != waiting || waiting != 8 || deflect.DamageAfter != 0 || f.hp() != hp {
		t.Fatalf("deflect: %+v waiting=%d hp=%d", deflect, waiting, f.hp())
	}
	f.replays(request, result)
	e = f.encounter()
	if !e.Active().Player || e.Reaction.Pending != nil || !e.Reaction.Available || !e.Active().Prone {
		t.Fatalf("resumed: %+v %+v", e.Reaction, e.Active())
	}

	// Declining takes the hit and spends no Reaction. The Prone Monk gives the
	// wolf Advantage.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 10, 4)
	result = f.act(combat.EncounterDecline, "", uuid.Nil)
	if f.hp() != hp-6 || !f.encounter().Active().Player || !strings.Contains(result.Narrative, "declined") {
		t.Fatalf("decline: hp=%d %s", f.hp(), result.Narrative)
	}

	// A Restrained Monk (#727) has Speed 0 and Disadvantage on its attacks.
	f.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
		_, err := engine.ApplyConditionInstance(ctx, tx, f.campaign, f.actor, encounter, srd521.ConditionInstance{ID: "net", Condition: srd521.ConditionRestrained, Source: unarmedTestSource}, f.faces)
		return err
	})
	attack := f.previewIntent(game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: srd521.UnarmedDamage})
	if !attack.Available || !strings.Contains(strings.Join(attack.Options, " "), srd521.AttackerRestrained) {
		t.Fatalf("restrained attack: %+v", attack)
	}
}

func TestIntegrationMonkSlowFall(t *testing.T) {
	f := newMonkTable(t, 4, 2700)
	declare := func(id string, height int) {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_fall}',$2::jsonb) WHERE id=$1`, f.actor, fmt.Sprintf(`{"id":"%s","height_feet":%d,"landing":"solid","flying":false,"onto_creature":false,"fall_prevention":false}`, id, height))
	}
	slow := func(id string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.FallResolve, EntryID: id, Skill: srd521.SlowFallChoice}
	}
	declare("short", 5)
	f.refused(slow("short"), "no damage")
	declare("long", 40)
	f.conditions(`{"incapacitated":true}`)
	f.refused(slow("long"), "Incapacitated")
	f.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, f.actor)
	hp := f.hp()
	p := f.previewIntent(slow("long"))
	if !p.Available || len(p.Costs) != 1 || !strings.Contains(strings.Join(p.Options, " "), "Slow Fall reduces the falling damage by 20") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	faces := []int{6, 6, 5, 5}
	f.rollsBack(request, faces, actionStages...)
	request, result := f.races(request, faces...)
	fall := receiptAs[srd521.FallReceipt](t, result)
	if fall.SlowFall != 20 || fall.Damage != 2 || f.hp() != hp-2 || !fall.ProneAfter || !strings.Contains(result.Narrative, "Slow Fall") {
		t.Fatalf("slow fall: %+v %s", fall, result.Narrative)
	}
	f.replays(request, result)

	// No damage, no Prone.
	f.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, f.actor)
	declare("soft", 30)
	fall = receiptAs[srd521.FallReceipt](t, f.roll(f.request(f.previewIntent(slow("soft")), uuid.Nil), 1, 2, 3))
	if fall.Damage != 0 || fall.ProneAfter {
		t.Fatalf("soft fall: %+v", fall)
	}

	young := newMonkTable(t, 3, 900)
	young.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_fall}','{"id":"f","height_feet":30,"landing":"solid","flying":false,"onto_creature":false,"fall_prevention":false}') WHERE id=$1`, young.actor)
	young.refused(slow("f"), "level 4")
}

// Paralyzed, Poisoned, Restrained and Stunned on a character outside
// encounters (#727, #777).
func TestIntegrationConditionAdmissionSaves(t *testing.T) {
	ctx := context.Background()
	f := newFeatureTable(t, "barbarian2")
	instance := func(id, condition string) srd521.ConditionInstance {
		return srd521.ConditionInstance{ID: id, Condition: condition, Source: unarmedTestSource}
	}
	apply := func(id, condition string) {
		f.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
			r, err := engine.ApplyConditionInstance(ctx, tx, f.campaign, f.actor, e, instance(id, condition), f.faces)
			if err == nil && !r.Applied {
				t.Fatalf("%s not applied: %+v", condition, r)
			}
			return err
		})
	}
	save := func(ability string) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.SavingThrow, Ability: ability}
	}
	apply("stun", srd521.ConditionStunned)
	f.refused(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "strength"}, "Incapacitated")
	p := f.previewIntent(save("strength"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "You are Stunned") {
		t.Fatalf("stunned preview: %+v", p)
	}
	check := receiptAs[srd521.CheckReceipt](t, f.roll(f.request(p, f.actor)))
	if check.Outcome != "failure" || len(check.Dice) != 0 || check.AutomaticFailure == "" {
		t.Fatalf("stunned Strength save: %+v", check)
	}
	// A Constitution save still rolls.
	check = receiptAs[srd521.CheckReceipt](t, f.roll(f.request(f.previewIntent(save("constitution")), f.actor), 11))
	if len(check.Dice) != 1 || check.AutomaticFailure != "" {
		t.Fatalf("stunned Constitution save: %+v", check)
	}
	// Expiry removes only its own contribution.
	apply("hold", srd521.ConditionParalyzed)
	f.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
		_, err := engine.ExpireConditionInstance(ctx, tx, f.campaign, f.actor, e, "stun", unarmedTestSource)
		return err
	})
	f.refused(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "strength"}, "Incapacitated")
	f.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
		_, err := engine.ExpireConditionInstance(ctx, tx, f.campaign, f.actor, e, "hold", unarmedTestSource)
		return err
	})
	apply("web", srd521.ConditionRestrained)
	check = receiptAs[srd521.CheckReceipt](t, f.roll(f.request(f.previewIntent(save("constitution")), f.actor), 11))
	if check.Mode != "ordinary" {
		t.Fatalf("restrained Constitution save: %+v", check)
	}
	// Danger Sense's Advantage and Restrained's Disadvantage cancel.
	check = receiptAs[srd521.CheckReceipt](t, f.roll(f.request(f.previewIntent(save("dexterity")), f.actor), 11))
	if check.Mode != "ordinary" || !slices.Equal(check.DisadvantageFrom, []string{srd521.RestrainedSave}) {
		t.Fatalf("restrained Dexterity save: %+v", check)
	}
	apply("sick", srd521.ConditionPoisoned)
	check = receiptAs[srd521.CheckReceipt](t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "strength"}), uuid.Nil), 11, 3))
	if check.Mode != "disadvantage" {
		t.Fatalf("poisoned check: %+v", check)
	}
}
