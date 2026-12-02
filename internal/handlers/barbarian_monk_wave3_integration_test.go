//go:build integration

package handlers_test

import (
	"context"
	"errors"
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

func strike(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: entry}
}

func (f *featureTable) monkField(field string) int {
	return f.number(`SELECT COALESCE((stats->'srd521'->'monk'->>$2)::int,0) FROM player_characters WHERE id=$1`, f.actor, field)
}

func TestIntegrationMartialArtsBonusStrikeAndDexterity(t *testing.T) {
	// Level 5: Dexterity 16 (+3), Strength 12 (+1), Proficiency Bonus 3.
	f := newMonkTable(t, 5, 6500)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)

	// The preview names the Bonus Action, Dexterity and the die, and is inert.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(strike("martial-arts+dex+bonus"))
	options := strings.Join(p.Options, " ")
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) || !strings.Contains(options, "1d8 +3 (Dexterity)") || !strings.Contains(options, "Bonus Action, not your Attack action") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 4}, actionStages[1:]...)
	request, result := f.races(request, 15, 4)
	hit := receiptAs[srd521.UnarmedReceipt](t, result)
	// d20 15 + 6; d8 face 4 + Dexterity 3.
	if hit.Attack == nil || hit.Attack.Total != 21 || hit.Attack.Damage != 7 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-7 || !strings.Contains(hit.Effect, "Bonus Action") {
		t.Fatalf("strike: %+v %s", hit.Attack, hit.Effect)
	}
	f.replays(request, result)
	if e := f.encounter(); e.Budget.BonusAction || !e.Budget.Action {
		t.Fatalf("budget: %+v", e.Budget)
	}

	// A second Bonus Action is refused; the Attack action is still there and
	// keeps Extra Attack.
	f.refused(strike("damage+bonus"), "Bonus Action")
	f.act(combat.EncounterUnarmed, "damage", f.target, 2)
	if e := f.encounter(); e.Budget.Action || e.Budget.Attacks != 1 {
		t.Fatalf("attack action: %+v", e.Budget)
	}

	// Dexterity sets the Grapple and Shove DC: 8 + 3 + 3 = 14, not 12.
	if p := f.previewIntent(strike("shove-prone+dex")); !strings.Contains(strings.Join(p.Options, " "), "DC 14") {
		t.Fatalf("shove: %+v", p)
	}
	if p := f.previewIntent(strike("shove-prone")); !strings.Contains(strings.Join(p.Options, " "), "DC 12") {
		t.Fatalf("Strength shove: %+v", p)
	}

	// A Shield withholds both benefits; forged entries are refused.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','true') WHERE id=$1`, f.actor)
	f.refused(strike("damage+dex"), "no armor and no Shield")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','false') WHERE id=$1`, f.actor)
	f.refused(strike("damage+bonus+dex"), "Choose Unarmed Strike")
	f.refused(strike("damage-reckless+dex"), "Choose Unarmed Strike")

	// The Fighter has neither.
	fighter := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	fighter.openFoe()
	fighter.act(combat.EncounterStart, fighter.weapon.String(), fighter.target, 18, 2)
	fighter.refused(strike("damage+bonus"), "Martial Arts needs a Monk")
	fighter.refused(strike("damage+dex"), "Martial Arts needs a Monk")
}

func TestIntegrationMonkFocusRestsAndWholeness(t *testing.T) {
	ctx := context.Background()
	// Level 6 Open Hand, Wisdom 16 (+3), Proficiency Bonus 3.
	f := newMonkTable(t, 6, 14000)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,abilities,wisdom}','16'),'{srd521,monk}',stats->'srd521'->'monk'||'{"subclass":"warrior-of-the-open-hand","focus_spent":4,"wholeness_spent":1}'),hp=30 WHERE id=$1`, f.actor)
	sheet := f.sheet()
	if sheet.FocusSaveDC == nil || sheet.FocusSaveDC.Value != 14 || !slices.Contains(sheet.Resources, srd521.Resource{ID: srd521.FeatureMonksFocus, Label: "Focus Points", Current: 2, Maximum: 6, SourceID: "srd-5.2.1:content/monk/monks-focus"}) {
		t.Fatalf("sheet: %+v %+v", sheet.FocusSaveDC, sheet.Resources)
	}
	wholeness := game.ActionIntent{Kind: combat.EncounterWholeness}
	f.refused(wholeness, "No supported encounter is active")

	// A Short Rest restores Focus but not Wholeness of Body.
	rest := f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest})
	if !rest.Available || !strings.Contains(strings.Join(rest.Options, " "), "Wholeness of Body recovers only on a Long Rest") {
		t.Fatalf("short rest preview: %+v", rest)
	}
	effect := receiptAs[srd521.EffectReceipt](t, f.roll(f.request(rest, uuid.Nil)))
	if effect.Focus == nil || *effect.Focus != (srd521.UsesChange{Before: 2, After: 6}) || effect.Wholeness != nil || f.monkField("focus_spent") != 0 || f.monkField("wholeness_spent") != 1 {
		t.Fatalf("short rest: %+v", effect)
	}
	// A Long Rest restores Wholeness of Body and keeps the build.
	effect = receiptAs[srd521.EffectReceipt](t, f.act(srd521.LongRest, "", uuid.Nil))
	if effect.Wholeness == nil || *effect.Wholeness != (srd521.UsesChange{Before: 2, After: 3}) || f.monkField("wholeness_spent") != 0 || f.monkField("last_long_rest") != effect.TimeAfter || f.hp() != 45 {
		t.Fatalf("long rest: %+v", effect)
	}
	if f.number(`SELECT (stats->'srd521'->>'hit_dice')::int FROM player_characters WHERE id=$1`, f.actor) != 6 || f.sheet().MonkLevel != 6 {
		t.Fatal("long rest lost the build")
	}

	f.exec(`UPDATE player_characters SET hp=30 WHERE id=$1`, f.actor)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(wholeness)
	if !p.Available || len(p.Targets) != 0 || !strings.Contains(strings.Join(p.Options, " "), "1d8") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// It heals only the Monk: naming an ally refreshes.
	ally := f.request(p, f.target)
	if _, err := f.featureEngine().ConfirmAction(ctx, f.campaign, ally); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("ally target: %v", err)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{2}, actionStages[:1]...)
	request, result := f.races(request, 2)
	healed := receiptAs[srd521.WholenessReceipt](t, result)
	// d8 face 2 + Wisdom 3 = 5.
	if healed.Healing != 5 || healed.HPAfter != 35 || f.hp() != 35 || f.monkField("wholeness_spent") != 1 || healed.UsesAfter != 2 {
		t.Fatalf("heal: %+v", healed)
	}
	f.replays(request, result)
	if e := f.encounter(); e.Budget.BonusAction || e.Actors[0].HP != 35 && e.Actors[1].HP != 35 {
		t.Fatalf("encounter: %+v", e)
	}
	f.refused(wholeness, "Bonus Action is already spent")
	// The bonus strike shares that Bonus Action.
	f.refused(strike("damage+bonus"), "Bonus Action")

	// A level 6 Monk without the subclass has no Wholeness of Body.
	plain := newMonkTable(t, 6, 14000)
	plain.openFoe()
	plain.act(combat.EncounterStart, "", plain.target, 18, 1)
	plain.refused(wholeness, "Warrior of the Open Hand")
}

func TestIntegrationBrutalStrikeAndFrenzy(t *testing.T) {
	f := newFeatureTable(t, "barbarian18")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"berserker"') WHERE id=$1`, f.actor)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 2, 2)
	f.act(combat.EncounterRage, "", uuid.Nil)
	f.refused(strike("damage+brutal-forceful-blow"), "Reckless Attack this turn")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(strike("damage-reckless+brutal-hamstring-blow"))
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "forgo Advantage") || !strings.Contains(options, "Frenzy") || !strings.Contains(options, "4d6") || strings.Contains(options, "two d20s") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	hp := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	request := f.request(p, f.target)
	faces := []int{15, 6, 6, 1, 2, 3, 4}
	f.rollsBack(request, faces, actionStages[1:]...)
	request, result := f.races(request, faces...)
	hit := receiptAs[srd521.UnarmedReceipt](t, result)
	// One d20 (Advantage forgone). 1 + Strength 5 + Rage Damage 4, Brutal
	// Strike 2d10 (level 17) 6 + 6, Frenzy 1 + 2 + 3 + 4.
	a := hit.Attack
	if a == nil || len(a.D20s) != 0 || len(a.Advantage) != 0 || a.Damage != 32 || a.BrutalStrike == nil || a.BrutalStrike.Damage != 12 || a.BrutalStrike.Effect != srd521.BrutalHamstringBlow || a.Frenzy == nil || a.Frenzy.Damage != 10 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-32 {
		t.Fatalf("strike: %+v %s", a, hit.Effect)
	}
	f.replays(request, result)
	if e := f.encounter(); !e.Budget.FrenzyDealt || !e.Actors[0].Reckless && !e.Actors[1].Reckless {
		t.Fatalf("saved: %+v", e.Budget)
	}

	// The foe attacks the reckless player with Advantage. On the next turn
	// Reckless Attack has ended, so neither applies to a plain hit.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1)
	hp = f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	plain := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage", f.target, 15))
	if plain.Attack.Frenzy != nil || plain.Attack.BrutalStrike != nil || plain.Attack.Damage != 10 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != hp-10 {
		t.Fatalf("plain: %+v", plain.Attack)
	}
}

func TestIntegrationPrimalKnowledgeEscape(t *testing.T) {
	f := newFeatureTable(t, "barbarian7")
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 2, 2)
	f.grappledBy()
	escape := game.ActionIntent{Kind: combat.EncounterEscape, Skill: "acrobatics", Ability: "strength"}
	// Not raging: Primal Knowledge is unavailable.
	f.refused(escape, "raging Barbarian")
	f.act(combat.EncounterRage, "", uuid.Nil)
	f.refused(game.ActionIntent{Kind: combat.EncounterEscape, Skill: "athletics", Ability: "dexterity"}, "Athletics or Acrobatics")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(escape)
	options := strings.Join(p.Options, " ")
	// Strength 16 (+3); Acrobatics is not proficient.
	if !p.Available || p.Modifier == nil || p.Modifier.Value != 3 || !strings.Contains(options, "Primal Knowledge") || !strings.Contains(options, "Advantage") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request, result := f.races(f.request(p, uuid.Nil), 4, 12)
	got := receiptAs[engine.EscapeReceipt](t, result)
	// Rage's Advantage keeps 12; 12 + 3 = 15 escapes DC 14.
	if !got.Escaped || got.Check.Ability != "strength" || got.Check.Skill != "acrobatics" || got.Check.Mode != "advantage" || got.Check.Total != 15 {
		t.Fatalf("escape: %+v", got)
	}
	f.replays(request, result)

	// A level 2 Barbarian has no Primal Knowledge.
	young := newFeatureTable(t, "barbarian2")
	young.openFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 2)
	young.act(combat.EncounterRage, "", uuid.Nil)
	young.grappledBy()
	young.refused(escape, "raging Barbarian")
}

// grappledBy has the foe grapple the player in the saved encounter.
func (f *featureTable) grappledBy() {
	f.t.Helper()
	f.trusted(func(tx pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			if e.Actors[i].Player {
				e.Actors[i].Instances = []srd521.ConditionInstance{{ID: "grip", Condition: srd521.ConditionGrappled, Source: unarmedTestSource, Creator: f.target.String(), Hand: srd521.GrappleHandMain, ReachFeet: 5, EscapeDC: 14}}
			}
		}
		return nil
	})
}

// #463: a Berserker's Mindless Rage ends Charmed and Frightened as the Rage
// begins, makes it immune to both while it lasts, and restores nothing when it
// ends; other conditions are unaffected, and a plain Barbarian has none of it.
func TestIntegrationMindlessRage(t *testing.T) {
	ctx := context.Background()
	f := newFeatureTable(t, "barbarian7")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,subclass}','"berserker"') WHERE id=$1`, f.actor)
	if !srd521.HasFeature(f.sheet(), srd521.FeatureMindlessRage) {
		t.Fatal("a level 7 Berserker has Mindless Rage")
	}
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 2, 1)
	// Charmed and Frightened name the creature that caused them.
	creator := func(condition string) string {
		if condition == srd521.ConditionCharmed || condition == srd521.ConditionFrightened {
			return f.target.String()
		}
		return ""
	}
	apply := func(id, condition string) *srd521.ConditionInstanceReceipt {
		var receipt *srd521.ConditionInstanceReceipt
		f.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
			var err error
			receipt, err = engine.ApplyConditionInstance(ctx, tx, f.campaign, f.actor, encounter, srd521.ConditionInstance{ID: id, Condition: condition, Source: unarmedTestSource, Creator: creator(condition)}, nil)
			return err
		})
		return receipt
	}
	for id, condition := range map[string]string{"charm": srd521.ConditionCharmed, "fear": srd521.ConditionFrightened, "blind": srd521.ConditionBlinded} {
		if r := apply(id, condition); !r.Applied {
			t.Fatalf("%s: %+v", condition, r)
		}
	}
	// The preview rolls and writes nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterRage})
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	rage := receiptAs[srd521.RageReceipt](t, result)
	f.replays(request, result)
	if len(rage.ConditionsEnded) != 2 || !slices.Contains(rage.SourceIDs, srd521.MindlessRageSource) {
		t.Fatalf("receipt: %+v", rage)
	}
	// Charmed and Frightened are gone; Blinded stays.
	c := f.encounter().Active().Conditions
	if c.Has(srd521.ConditionCharmed) || c.Has(srd521.ConditionFrightened) || !c.Has(srd521.ConditionBlinded) {
		t.Fatalf("conditions after the Rage began: %+v", c)
	}
	// While the Rage lasts neither can be applied again; another condition can.
	for id, condition := range map[string]string{"charm2": srd521.ConditionCharmed, "fear2": srd521.ConditionFrightened} {
		if r := apply(id, condition); r.Applied {
			t.Fatalf("%s applied during the Rage", condition)
		}
	}
	if r := apply("poison", srd521.ConditionPoisoned); !r.Applied {
		t.Fatalf("Poisoned refused: %+v", r)
	}
	// Ending the Rage restores nothing, and the conditions can apply again.
	f.trusted(func(_ pgx.Tx, encounter *combat.Encounter) error { encounter.EndRage("test"); return nil })
	c = f.encounter().Active().Conditions
	if c.Has(srd521.ConditionCharmed) || c.Has(srd521.ConditionFrightened) {
		t.Fatalf("a condition came back: %+v", c)
	}
	if r := apply("fear3", srd521.ConditionFrightened); !r.Applied {
		t.Fatalf("Frightened after the Rage: %+v", r)
	}

	// Without the Path of the Berserker there is no Mindless Rage: the
	// conditions are neither ended nor refused.
	plain := newFeatureTable(t, "barbarian7")
	plain.openFoe()
	plain.act(combat.EncounterStart, "", plain.target, 18, 2, 1)
	if srd521.HasFeature(plain.sheet(), srd521.FeatureMindlessRage) {
		t.Fatal("a plain Barbarian has Mindless Rage")
	}
	plain.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
		_, err := engine.ApplyConditionInstance(ctx, tx, plain.campaign, plain.actor, encounter, srd521.ConditionInstance{ID: "fear", Condition: srd521.ConditionFrightened, Source: unarmedTestSource, Creator: plain.target.String()}, nil)
		return err
	})
	plain.act(combat.EncounterRage, "", uuid.Nil)
	if !plain.encounter().Active().Conditions.Has(srd521.ConditionFrightened) {
		t.Fatal("a plain Barbarian's Rage ended Frightened")
	}
}

// #465: a level 14 Berserker's Intimidating Presence makes each chosen creature
// within 30 feet save (DC 8 + Strength + Proficiency, 19 here) or be Frightened
// for 1 minute, once until a Long Rest or a Rage use restores it.
func TestIntegrationIntimidatingPresence(t *testing.T) {
	f := newFeatureTable(t, "barbarian18")
	f.spend(map[string]any{"subclass": srd521.Berserker})
	f.wolfFoe()
	f.spellRuled(f.target)
	sheet := f.sheet()
	if !srd521.HasFeature(sheet, srd521.FeatureIntimidatingPresence) || f.resources(sheet)[srd521.ResourceIntimidatingPresence] != "1/1" || srd521.IntimidatingPresenceDC(sheet) != 19 {
		t.Fatalf("sheet: %+v %v", sheet.Capabilities, f.resources(sheet))
	}
	presence := game.ActionIntent{Kind: combat.EncounterPresence}
	restore := game.ActionIntent{Kind: combat.EncounterPresence, EntryID: srd521.PresenceRestoreEntry}
	f.refused(presence, "No supported encounter")
	f.act(combat.EncounterStart, "", f.target, 18, 2, 1)

	// The preview offers the Wolf with no reason, rolls nothing and writes
	// nothing; the DC is the Barbarian's own.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(presence)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != f.target || p.Targets[0].UnavailableReason != "" || !strings.Contains(strings.Join(p.Options, " "), "DC 19") || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	// It names a creature that was not offered: refused.
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, f.request(p, uuid.New())); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("a stranger: %v", err)
	}
	// The Wolf's Wisdom save of 3 (d20 2, +1) fails against DC 19.
	request := f.request(p, f.target)
	f.rollsBack(request, []int{2}, actionStages[1:]...)
	request, result := f.races(request, 2)
	receipt := receiptAs[srd521.PresenceReceipt](t, result)
	f.replays(request, result)
	if receipt.DC != 19 || len(receipt.Results) != 1 || receipt.Results[0].Saved == nil || *receipt.Results[0].Saved || receipt.UsesAfter != 0 || f.featureField("intimidating_presence_spent") != 1 || f.encounter().Budget.BonusAction || !f.foe().Conditions.Has(srd521.ConditionFrightened) || len(f.encounter().Afflictions) != 1 {
		t.Fatalf("use: %+v spent %d foe %+v", receipt, f.featureField("intimidating_presence_spent"), f.foe().Conditions)
	}
	// The use is spent: it can't be used again, and a restore needs a spent use
	// and a Rage use.
	f.refused(presence, "No Intimidating Presence use remains")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 1, 20)

	// A repeated save at the end of the Wolf's turn (d20 20) ended the effect.
	if f.foe().Conditions.Has(srd521.ConditionFrightened) || len(f.encounter().Afflictions) != 0 {
		t.Fatalf("the repeated save did not end it: %+v %+v", f.foe().Conditions, f.encounter().Afflictions)
	}

	// Restoring it expends one Rage use, takes no action and needs a spent use.
	rage := f.featureField("rage_spent")
	p = f.previewIntent(restore)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0].ResourceID != srd521.FeatureRage || campaignSnapshot(t, f.campaign) == "" {
		t.Fatalf("restore preview: %+v", p)
	}
	f.roll(f.request(p, uuid.Nil))
	if f.featureField("intimidating_presence_spent") != 0 || f.featureField("rage_spent") != rage+1 || !f.encounter().Budget.BonusAction {
		t.Fatalf("restore: presence %d rage %d", f.featureField("intimidating_presence_spent"), f.featureField("rage_spent"))
	}
	f.refused(restore, "already")
}

// #466: restoring Intimidating Presence is its own confirmation. It expends
// exactly one Rage use and no action, saves once under failures, races and
// replays, and is refused with no Rage use left, at full capacity and for any
// other entry, with nothing spent.
func TestIntegrationIntimidatingPresenceRestoreIsOneConfirmedRageSpend(t *testing.T) {
	f := newFeatureTable(t, "barbarian18")
	f.spend(map[string]any{"subclass": srd521.Berserker, "intimidating_presence_spent": 1})
	f.wolfFoe()
	f.spellRuled(f.target)
	restore := game.ActionIntent{Kind: combat.EncounterPresence, EntryID: srd521.PresenceRestoreEntry}
	f.act(combat.EncounterStart, "", f.target, 18, 2, 1)

	// No Rage use left: refused, nothing spent, the use stays spent.
	f.spend(map[string]any{"rage_spent": 6})
	f.refused(restore, "none is left")
	if f.featureField("intimidating_presence_spent") != 1 || f.featureField("rage_spent") != 6 {
		t.Fatalf("a refused restore changed presence %d rage %d", f.featureField("intimidating_presence_spent"), f.featureField("rage_spent"))
	}
	f.spend(map[string]any{"rage_spent": 2})
	f.refused(game.ActionIntent{Kind: combat.EncounterPresence, EntryID: "restore-all"}, "Choose Intimidating Presence")

	// The preview prices one Rage use and nothing else, and writes nothing.
	budget := f.encounter().Budget
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(restore)
	if !p.Available || len(p.Costs) != 1 || p.Costs[0] != (game.ActionCost{ResourceID: srd521.FeatureRage, Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	if f.featureField("intimidating_presence_spent") != 1 || f.featureField("rage_spent") != 2 {
		t.Fatalf("a rolled-back restore changed presence %d rage %d", f.featureField("intimidating_presence_spent"), f.featureField("rage_spent"))
	}
	request, result := f.races(request)
	receipt := receiptAs[srd521.PresenceReceipt](t, result)
	if receipt.Mode != "restore" || receipt.RageBefore != 4 || receipt.RageAfter != 3 || receipt.UsesBefore != 0 || receipt.UsesAfter != 1 {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)
	if f.featureField("intimidating_presence_spent") != 0 || f.featureField("rage_spent") != 3 || f.encounter().Budget != budget {
		t.Fatalf("saved presence %d rage %d budget %+v (was %+v)", f.featureField("intimidating_presence_spent"), f.featureField("rage_spent"), f.encounter().Budget, budget)
	}
	// At full capacity a second restore spends no Rage.
	f.refused(restore, "already")
	if f.featureField("rage_spent") != 3 {
		t.Fatalf("a refused restore spent Rage: %d", f.featureField("rage_spent"))
	}
}
