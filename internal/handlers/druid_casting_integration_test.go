//go:build integration

package handlers_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// druidOptions are the saved choices of a class feature Druid in a circleEnv.
type druidOptions struct {
	level, wisdom int
	// fury is the Elemental Fury option, land the Circle of the Land's.
	fury, land string
	forms      []string
}

// newDruidEnv is one campaign with a Druid casting
// with Wisdom and the full caster slots from its class feature ledger.
func newDruidEnv(t *testing.T, name string, o druidOptions, spells ...string) *circleEnv {
	t.Helper()
	ctx := context.Background()
	q := statedb.New(testPool)
	e := &circleEnv{t: t, dice: &cohortDice{face: 3}}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: name, RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	e.must(err)
	e.campaign = dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, e.campaign) })
	e.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Grove','room') RETURNING id`, e.campaign).Scan(&e.location))
	features := map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14}
	if o.land != "" {
		features["subclass"], features["land"] = srd521.CircleOfTheLand, o.land
	}
	if o.fury != "" {
		features["elemental_fury"] = o.fury
	}
	if len(o.forms) > 0 {
		features["known_forms"] = o.forms
	}
	stats := e.encode(map[string]any{"srd521": map[string]any{
		"class": "druid", "fighting_style": "", "skills": []string{"nature", "perception"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": o.level,
		"abilities": map[string]int{"strength": 10, "dexterity": 12, "constitution": 14, "intelligence": 10, "wisdom": o.wisdom, "charisma": 10},
		"features":  features,
		"casting": map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{
			"profile": srd521.DruidCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}},
	}, "custom": map[string]int{"keep": 7}})
	fighter, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	e.must(err)
	e.bram = e.character("Bram", fighter, 1, 12, 0)
	e.mira = e.character("Mira", []byte(stats), o.level, 10+(o.level-1)*7, classLevelXP[o.level])
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))
	return e
}

// slotsSpent is the Druid's saved spent slots.
func (e *circleEnv) slotsSpent() string {
	return e.scalar(`SELECT COALESCE(stats#>>'{srd521,features,slots_spent}','') FROM player_characters WHERE id=$1`, e.mira)
}

// #637: a Druid casts through the same preview and confirmation path with
// Wisdom and the full caster slots.
func TestIntegrationDruidCastsWithWisdomThroughTheCohortPath(t *testing.T) {
	// Level 5, Wisdom 16 (+3): slots 4, 3 and 2.
	e := newDruidEnv(t, "Druid casting", druidOptions{level: 5, wisdom: 16}, "cure-wounds", "detect-magic", "aid")
	sheet := e.sheetOf(e.mira)
	// The three entitled spells, Speak with Animals and Wild Companion's Find Familiar.
	if sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "wisdom" || len(sheet.Spellcasting.Spells) != 5 || sheet.Proficiency.Value != 3 || !srd521.HasFeature(sheet, srd521.FeatureDruidSpellcasting) {
		t.Fatalf("sheet: %+v", sheet.Spellcasting)
	}
	resources := map[string]string{}
	for _, r := range sheet.Resources {
		resources[r.ID] = fmt.Sprintf("%d/%d", r.Current, r.Maximum)
	}
	if resources["spell-slot-1"] != "4/4" || resources["spell-slot-3"] != "2/2" || resources["spell-slot-4"] != "" {
		t.Fatalf("slots %v", resources)
	}
	e.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, e.mira)

	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("cure-wounds", 1))
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-1", Amount: 1}) || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 {
		t.Fatalf("preview: %+v", p)
	}
	e.unavailable("revivify", 3, "not available")
	e.unavailable("cure-wounds:"+srd521.CohortSignature, 3, "no free casting")
	e.unavailable("cure-wounds", 4, "level 4")
	e.unavailable("aid", 1, "needs a level 2 or higher slot")

	// 2d8 showing 3 and 3, plus Wisdom +3 (not Charisma or Intelligence).
	heal := e.cast("cure-wounds", 1, e.mira)
	if heal.SlotLevel != 1 || heal.SlotsBefore != 9 || heal.SlotsAfter != 8 || heal.Total != 3+3+3 || e.slotsSpent() != "[1]" || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira) != "19" {
		t.Fatalf("Cure Wounds: %+v spent %s", heal, e.slotsSpent())
	}
	// An upcast spends the higher slot only, and a Ritual no slot.
	e.cast("aid", 3, e.mira)
	if e.slotsSpent() != "[1, 0, 1]" {
		t.Fatalf("upcast: %s", e.slotsSpent())
	}
	ritual := e.cast("detect-magic:"+srd521.CohortRitual, 0, e.mira)
	if ritual.SlotLevel != 0 || ritual.TimeAfter != ritual.TimeBefore+606 || e.slotsSpent() != "[1, 0, 1]" {
		t.Fatalf("ritual: %+v", ritual)
	}
}

func TestIntegrationDruidCannotCastWithoutTheEntitlement(t *testing.T) {
	e := newDruidEnv(t, "Druid no entitlement", druidOptions{level: 5, wisdom: 16}, "cure-wounds")
	e.exec(`UPDATE player_characters SET stats=stats #- '{srd521,casting}' WHERE id=$1`, e.mira)
	if sheet := e.sheetOf(e.mira); sheet.Spellcasting != nil {
		t.Fatalf("sheet: %+v", sheet.Spellcasting)
	}
	if p := e.prepare(e.spell("cure-wounds", 1)); p.Available {
		t.Fatalf("a Druid without the entitlement casts: %+v", p)
	}
	// Another class's profile gives a Druid nothing: the sheet doesn't project.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"verbal": true, "somatic": true, "focus": true, "spell_cohort": map[string]any{"profile": srd521.PaladinCastProfile, "isolated_entitlement": true, "spells": []string{"cure-wounds"}, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}))
	pc, err := statedb.New(testPool).GetPlayerCharacterByID(context.Background(), dbutil.ToPgtype(e.mira))
	e.must(err)
	if _, err := game.ProjectCharacterSheet(context.Background(), testPool, pc); err == nil {
		t.Fatal("the Paladin's profile projected for a Druid")
	}
}

// The land's spells are always prepared, outside the prepared count, and
// cast like any Druid spell.
func TestIntegrationCircleOfTheLandSpellsAreAlwaysPrepared(t *testing.T) {
	e := newDruidEnv(t, "Circle casting", druidOptions{level: 5, wisdom: 16, land: "arid"}, "cure-wounds")
	sheet := e.sheetOf(e.mira)
	var prepared []string
	for _, s := range sheet.Spellcasting.Spells {
		if s.Prepared {
			prepared = append(prepared, s.ID)
		}
	}
	if !slices.Equal(prepared, []string{"cure-wounds", "blur", "burning-hands", "fire-bolt", "fireball", "speak-with-animals", "find-familiar"}) {
		t.Fatalf("prepared: %v", prepared)
	}
	bolt := e.creature("Foe", 200, 120, "none")
	// d20 3 + Proficiency 3 + Wisdom 3 = 9 misses Armor Class 14; 8 hits.
	if miss := e.cast("fire-bolt", 0, bolt); !strings.HasPrefix(miss.Results[0].Outcome, "miss") || e.hp(bolt) != "200" || e.slotsSpent() != "" {
		t.Fatalf("miss: %+v", miss)
	}
	e.dice.face = 8
	if hit := e.cast("fire-bolt", 0, bolt); hit.Total != 16 || e.hp(bolt) != "184" || e.slotsSpent() != "" {
		t.Fatalf("hit: %+v hp %s", hit, e.hp(bolt))
	}
	// A land spell above the Druid's level, or from another land, isn't held.
	e.unavailable("blight", 4, "not available")
	e.unavailable("fog-cloud", 1, "not available")
	// A different land replaces the old one's spells.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,land}','"polar"') WHERE id=$1`, e.mira)
	e.unavailable("fire-bolt", 0, "not available")
	// Ray of Frost is held now; the only foe is beyond its 60 feet.
	if p := e.prepare(e.spell("ray-of-frost", 0)); strings.Contains(p.Reason, "not available") || len(p.Options) == 0 {
		t.Fatalf("Ray of Frost: %+v", p)
	}
}

// #656, #658: Potent Spellcasting adds Wisdom to a Druid cantrip's damage;
// from level 15 it adds 300 feet to the cantrip's range.
func TestIntegrationPotentSpellcastingAddsWisdomAndRange(t *testing.T) {
	// Level 7, Wisdom 18 (+4), Proficiency +3: d20 8 + 7 = 15 hits Armor Class 14.
	e := newDruidEnv(t, "Potent", druidOptions{level: 7, wisdom: 18, fury: srd521.ElementalFuryPotent}, "poison-spray", "cure-wounds")
	near := e.creature("Near", 200, 30, "none")
	far := e.creature("Far", 200, 31, "none")
	e.dice.face = 8
	offered := func(p *game.ActionPreview) []uuid.UUID {
		var ids []uuid.UUID
		for _, t := range p.Targets {
			ids = append(ids, t.ID)
		}
		return ids
	}
	if got := offered(e.prepare(e.spell("poison-spray", 0))); !slices.Equal(got, []uuid.UUID{near}) || slices.Contains(got, far) {
		t.Fatalf("targets at level 7: %v", got)
	}
	// 2d12 showing 8 and 8, plus Wisdom +4 once; the slot untouched.
	hit := e.cast("poison-spray", 0, near)
	if hit.Total != 8+8+4 || e.hp(near) != "180" || !strings.Contains(hit.Results[0].Outcome, "Potent Spellcasting adds your Wisdom modifier, +4") {
		t.Fatalf("hit: %+v hp %s", hit, e.hp(near))
	}
	// A leveled spell gets nothing: Cure Wounds heals 2d8 + 4 without the
	// bonus counted twice.
	e.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, e.mira)
	if heal := e.cast("cure-wounds", 1, e.mira); heal.Total != 8+8+4 || strings.Contains(heal.Results[0].Outcome, "Potent") {
		t.Fatalf("Cure Wounds: %+v", heal)
	}

	// Primal Strike instead of Potent Spellcasting: no Wisdom damage.
	primal := newDruidEnv(t, "Primal cantrip", druidOptions{level: 7, wisdom: 18, fury: srd521.ElementalFuryPrimal}, "poison-spray")
	target := primal.creature("Near", 200, 30, "none")
	primal.dice.face = 8
	if hit := primal.cast("poison-spray", 0, target); hit.Total != 16 || primal.hp(target) != "184" {
		t.Fatalf("Primal Strike chosen: %+v", hit)
	}

	// Level 15: 30 feet becomes 330, and exactly 331 stays out of range.
	wide := newDruidEnv(t, "Improved Potent", druidOptions{level: 15, wisdom: 16, fury: srd521.ElementalFuryPotent}, "poison-spray")
	edge := wide.creature("Edge", 200, 330, "none")
	beyond := wide.creature("Beyond", 200, 331, "none")
	if got := offered(wide.prepare(wide.spell("poison-spray", 0))); !slices.Equal(got, []uuid.UUID{edge}) || slices.Contains(got, beyond) {
		t.Fatalf("targets at level 15: %v", got)
	}
	wide.dice.face = 8
	// 4d12 at level 15 showing 8 each (total level 15: three dice), plus +3 once.
	if hit := wide.cast("poison-spray", 0, edge); hit.Total != 8*3+3 || wide.hp(edge) != "173" {
		t.Fatalf("level 15 hit: %+v hp %s", hit, wide.hp(edge))
	}
}

// #660: a level 18 Druid casts in a Wild Shape form, except a spell whose
// Material component has a cost or is consumed; below 18 a form casts nothing.
func TestIntegrationBeastSpellsCastInWildShape(t *testing.T) {
	in := func(e *circleEnv) {
		beast, err := srd521.BeastFormRecord("wolf")
		e.must(err)
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,wild_shape}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"form": "wolf", "revision": beast.Revision, "started_at": 0, "until": 1000000, "equipment": srd521.EquipmentMerge}))
	}
	spells := []string{"cure-wounds", "detect-magic", "greater-restoration", "stoneskin"}
	low := newDruidEnv(t, "Wild Shape below 18", druidOptions{level: 17, wisdom: 16, forms: []string{"wolf"}}, spells...)
	in(low)
	low.unavailable("cure-wounds", 1, "can't cast spells while in a Wild Shape form")

	e := newDruidEnv(t, "Beast Spells", druidOptions{level: 18, wisdom: 16, forms: []string{"wolf"}}, spells...)
	in(e)
	if !srd521.HasFeature(e.sheetOf(e.mira), srd521.FeatureBeastSpells) {
		t.Fatal("no Beast Spells row")
	}
	e.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, e.mira)
	// The slot, dice and effect are the ordinary ones.
	heal := e.cast("cure-wounds", 1, e.mira)
	if heal.SlotLevel != 1 || heal.Total != 3+3+3 || e.slotsSpent() != "[1]" {
		t.Fatalf("Cure Wounds in the form: %+v spent %s", heal, e.slotsSpent())
	}
	// A priced or consumed Material component is out, with no cast spent.
	e.unavailable("greater-restoration", 5, "Beast Spells can't cast Greater Restoration")
	e.unavailable("stoneskin", 4, "Beast Spells can't cast Stoneskin")
	if e.slotsSpent() != "[1]" {
		t.Fatalf("a refused cast spent a slot: %s", e.slotsSpent())
	}
	// Out of the form the same spell needs no exception, as before.
	e.exec(`UPDATE player_characters SET stats=stats #- '{srd521,features,wild_shape}' WHERE id=$1`, e.mira)
	if p := e.prepare(e.spell("greater-restoration", 5)); strings.Contains(p.Reason, "Beast Spells") {
		t.Fatalf("outside the form: %+v", p)
	}
}

// #657, #659: Primal Strike adds 1d8 of a chosen type to a hit once on the
// Druid's turn, with a weapon or a Wild Shape Beast form's attack, never on a
// miss or an Unarmed Strike, and 2d8 from level 15.
func TestIntegrationPrimalStrikeOnAWeaponAndABeastHit(t *testing.T) {
	f := newResourceTable(t, "druid", 7, 10)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.spend(map[string]any{"known_forms": []string{"wolf"}})
	staff := f.equip("quarterstaff", "Quarterstaff")
	f.refused(attackIntent(staff, "primal-fire"), "Primal Strike needs")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,elemental_fury}','"primal-strike"') WHERE id=$1`, f.actor)
	f.refused(attackIntent(staff, "primal-acid"), "")
	f.refused(attackIntent(staff, "primal-fire", "divine-radiant"), "")
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	// Strength +3: d20 15 hits; d6 3 and +3; d8 5 Fire.
	p := f.previewIntent(attackIntent(staff, "primal-fire"))
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Primal Strike: once on your turn in an encounter, a hit deals an extra 1d8 fire damage") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 3, 5}, actionStages[1:]...)
	request, result := f.races(request, 15, 3, 5)
	r := receiptAs[srd521.AttackReceipt](t, result)
	if r.Damage != 6 || r.PrimalStrike == nil || r.PrimalStrike.Taken != 5 || r.PrimalStrike.DamageType != "fire" || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 89 || !f.encounter().Budget.PrimalStrikeUsed {
		t.Fatalf("primal strike: %+v %s", r.PrimalStrike, result.Narrative)
	}
	f.replays(request, result)
	// The next turn starts with the use back; a miss gets none and keeps it.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if f.encounter().Budget.PrimalStrikeUsed {
		t.Fatal("the use carried into the next turn")
	}
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	missed := f.act(srd521.MartialAttack, staff.String()+"+primal-lightning", f.target, 2)
	if got := receiptAs[srd521.AttackReceipt](t, missed); got.Outcome != "miss" || got.PrimalStrike != nil || f.encounter().Budget.PrimalStrikeUsed || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 100 {
		t.Fatalf("miss: %+v", got)
	}

	// The Wolf form's Bite hit takes it too: d20 15, bite d4... , d8 6 Thunder.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.act(combat.EncounterWildShape, "wolf", uuid.Nil)
	f.refused(game.ActionIntent{Kind: combat.EncounterWildShape, EntryID: "form-attack:bite+primal-acid"}, "")
	bite := f.act(combat.EncounterWildShape, "form-attack:bite+primal-thunder", f.target, 15, 4, 6)
	attacks := receiptAs[srd521.FormActionReceipt](t, bite)
	if len(attacks.Attacks) != 1 || attacks.Attacks[0].Outcome != "hit" || attacks.Attacks[0].PrimalStrike == nil || attacks.Attacks[0].PrimalStrike.Taken != 6 || attacks.Attacks[0].PrimalStrike.DamageType != "thunder" || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 100-attacks.Attacks[0].Damage-6 || !f.encounter().Budget.PrimalStrikeUsed {
		t.Fatalf("bite: %+v %s", attacks, bite.Narrative)
	}
}

// #673: a level 10 Circle of the Land Druid is immune to the Poisoned
// condition and resists its current land's damage type; the two are separate.
func TestIntegrationNaturesWardImmunityAndLandResistance(t *testing.T) {
	f := newResourceTable(t, "druid", 10, 10)
	f.openFoe()
	f.spend(map[string]any{"subclass": srd521.CircleOfTheLand, "land": "arid"})
	sheet := f.sheet()
	if !srd521.HasFeature(sheet, srd521.FeatureNaturesWard) || len(sheet.Resistances) != 1 || sheet.Resistances[0].DamageType != "fire" {
		t.Fatalf("sheet: %+v %+v", sheet.Capabilities, sheet.Resistances)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	apply := func(condition, source string) *srd521.ConditionInstanceReceipt {
		var receipt *srd521.ConditionInstanceReceipt
		f.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
			var err error
			receipt, err = engine.ApplyConditionInstance(context.Background(), tx, f.campaign, f.actor, encounter, srd521.ConditionInstance{ID: condition + "-test", Condition: condition, Source: source}, nil)
			return err
		})
		return receipt
	}
	if r := apply(srd521.ConditionPoisoned, srd521.RayOfSicknessSource); r.Applied || f.encounter().Active().Conditions.Has(srd521.ConditionPoisoned) {
		t.Fatalf("Poisoned applied: %+v", r)
	}
	if f.suffers(srd521.ConditionPoisoned, srd521.RayOfSicknessSource) {
		t.Fatal("Poisoned outside a fight")
	}
	// Another condition still applies: the immunity is to Poisoned only.
	if r := apply(srd521.ConditionBlinded, srd521.BlindnessDeafnessSource); !r.Applied {
		t.Fatalf("Blinded refused: %+v", r)
	}
	// A level 9 Druid has neither, and another land names another type.
	for land, want := range map[string]string{"polar": "cold", "temperate": "lightning", "tropical": "poison"} {
		f.spend(map[string]any{"land": land})
		if got := f.sheet().Resistances; len(got) != 1 || got[0].DamageType != want {
			t.Errorf("%s: %+v", land, got)
		}
	}
	f.spend(map[string]any{"land": ""})
	if got := f.sheet(); len(got.Resistances) != 0 || !srd521.HasFeature(got, srd521.FeatureNaturesWard) {
		t.Fatalf("no land: %+v", got.Resistances)
	}
	low := newResourceTable(t, "druid", 9, 10)
	low.spend(map[string]any{"subclass": srd521.CircleOfTheLand, "land": "arid"})
	if got := low.sheet(); srd521.HasFeature(got, srd521.FeatureNaturesWard) || len(got.Resistances) != 0 {
		t.Fatalf("level 9: %+v", got.Resistances)
	}
	if !low.suffers(srd521.ConditionPoisoned, srd521.RayOfSicknessSource) {
		t.Fatal("level 9 is immune to Poisoned")
	}
}

// suffers reports whether a condition would reach the character outside a fight. It
// saves nothing.
func (f *featureTable) suffers(condition, source string) bool {
	f.t.Helper()
	tx, err := testPool.Begin(f.t.Context())
	f.must(err)
	defer func() { _ = tx.Rollback(f.t.Context()) }()
	instance := srd521.ConditionInstance{ID: "outside", Condition: condition, Source: source, Creator: "00000000-0000-4000-8000-000000000001"}
	if condition == srd521.ConditionPoisoned {
		instance.Creator = ""
	}
	receipt, err := engine.ApplyConditionInstance(f.t.Context(), tx, f.campaign, f.actor, nil, instance, f.faces)
	f.must(err)
	return receipt.Applied
}

// #671: Natural Recovery casts one prepared Circle spell with no slot, once
// until a Long Rest, at the spell's own level.
func TestIntegrationNaturalRecoveryFreeCast(t *testing.T) {
	e := newDruidEnv(t, "Natural Recovery", druidOptions{level: 6, wisdom: 16, land: "arid"}, "cure-wounds")
	resource := func() string {
		for _, r := range e.sheetOf(e.mira).Resources {
			if r.ID == srd521.ResourceNaturalRecovery {
				return fmt.Sprintf("%d/%d", r.Current, r.Maximum)
			}
		}
		return ""
	}
	if resource() != "1/1" {
		t.Fatalf("resource %q", resource())
	}
	e.unavailable("blur:natural", 3, "level 2 only")
	e.unavailable("cure-wounds:natural", 1, "not one of your prepared Circle spells")
	e.unavailable("fire-bolt:natural", 0, "Choose one of your spells")
	p := e.prepare(e.spell("blur:natural", 2))
	if !p.Available || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.ResourceNaturalRecovery, Amount: 1}) {
		t.Fatalf("preview: %+v", p)
	}
	free := e.cast("blur:natural", 2, e.mira)
	if free.SlotLevel != 2 || free.SlotsAfter != free.SlotsBefore || e.slotsSpent() != "" || resource() != "0/1" || !strings.Contains(free.Reason, "Natural Recovery at level 2, no spell slot") {
		t.Fatalf("free cast: %+v spent %q resource %s", free, e.slotsSpent(), resource())
	}
	e.unavailable("blur:natural", 2, "since your last Long Rest")
	// An ordinary cast with a slot is unaffected.
	if paid := e.cast("blur", 2, e.mira); paid.SlotLevel != 2 || paid.SlotsAfter != paid.SlotsBefore-1 || e.slotsSpent() != "[0, 1]" {
		t.Fatalf("paid cast: %+v spent %s", paid, e.slotsSpent())
	}
}

// #642 (#2157): a Magician Druid prepares one cantrip beyond the table's count,
// saved once under failures, races and replays, and no second extra one. A
// Druid with no order or the Warden's stays at the table's count.
func TestIntegrationMagicianExtraCantrip(t *testing.T) {
	learn := druidChoice("learn-druid-cantrip/produce-flame")
	for _, order := range []map[string]any{{}, {"primal_order": srd521.PrimalOrderWarden}} {
		f := newDruidChoiceTable(t, 3, order, "guidance", "resistance")
		f.refused(learn, "most your level allows")
	}

	f := newDruidChoiceTable(t, 3, map[string]any{"primal_order": srd521.PrimalOrderMagician}, "guidance", "resistance")
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(learn)
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if got := f.savedBuild().Casting.SpellCohort.Spells; !slices.Equal(got, []string{"guidance", "resistance", "produce-flame"}) {
		t.Fatalf("saved %v", got)
	}
	f.refused(druidChoice("learn-druid-cantrip/thorn-whip"), "most your level allows")
}

// #672 (#2157): a Circle of the Land Druid of level 6 that finishes a Short
// Rest recovers chosen expended slots of combined level at most half its level
// rounded up, none of level 6 or higher, once until a Long Rest. It is apart
// from the free cast, and the rest creates no slot that is not expended.
func TestIntegrationNaturalRecoverySlotsOnAShortRest(t *testing.T) {
	f := newResourceTable(t, "druid", 6, 10)
	f.spend(map[string]any{"subclass": srd521.CircleOfTheLand, "land": "arid", "slots_spent": []int{4, 3, 1}, "natural_recovery_spent": 1})
	rest := func(levels ...int) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.ShortRest, EntryID: srd521.ShortRestNaturalRecoveryEntry("", levels)}
	}
	// The sheet offers it, and the terminal's rest names it beside the Hit Dice.
	if !srd521.HasFeature(f.sheet(), srd521.FeatureNaturalRecovery) {
		t.Fatal("the sheet does not offer Natural Recovery")
	}
	terminal, err := f.featureEngine().PreviewRest(t.Context(), f.campaign, "rest-short+natural-recovery=1,2+dice=1")
	f.must(err)
	if !terminal.Available || terminal.Intent.EntryID != srd521.ShortRestNaturalRecoveryEntry("hit-dice-1", []int{1, 2}) {
		t.Fatalf("terminal rest: %+v", terminal)
	}
	// Level 6 allows a combined level of 3.
	for _, refused := range []struct {
		levels []int
		want   string
	}{
		{[]int{1, 3}, "combined level of at most 3"},
		{[]int{1, 1, 1, 1}, "combined level of at most 3"},
		{[]int{3, 3}, "combined level of at most 3"},
		{[]int{3, 1}, "combined level of at most 3"},
		{[]int{1, 1, 1, 1, 1}, "combined level of at most 3"},
	} {
		f.refused(rest(refused.levels...), refused.want)
	}
	// A slot level of 6 or more, an unordered or empty list and a zero are not
	// entries at all.
	for entry, want := range map[string]string{
		"+natural-recovery=6":           "Choose how many Hit Dice",
		"+natural-recovery=2,1":         "Choose how many Hit Dice",
		"+natural-recovery=":            "Choose how many Hit Dice",
		"+natural-recovery=1,,2":        "Choose how many Hit Dice",
		"hit-dice-1+natural-recovery=0": "Choose how many Hit Dice",
	} {
		f.refused(game.ActionIntent{Kind: srd521.ShortRest, EntryID: entry}, want)
	}
	// Only expended slots come back: no level 2 slot is expended here.
	f.spend(map[string]any{"slots_spent": []int{4, 0, 1}})
	f.refused(rest(2), "Only 0 of your level 2 spell slots are expended")
	f.spend(map[string]any{"slots_spent": []int{4, 3, 1}})

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(rest(1, 2))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "Natural Recovery: when the rest finishes, recover expended spell slots of levels 1, 2") {
		t.Fatalf("preview: %+v", p)
	}
	done := f.restOnce(rest(1, 2))
	want := []srd521.ResourceChange{{ID: "spell-slot-1", Label: "Level 1 spell slots", Before: 0, After: 1}, {ID: "spell-slot-2", Label: "Level 2 spell slots", Before: 0, After: 1}}
	if !slices.Equal(done.Recovered, want) || !slices.Contains(done.SourceIDs, "srd-5.2.1:content/druid/circle-of-the-land/natural-recovery") {
		t.Fatalf("recovered: %+v", done)
	}
	got := f.ledger()
	if !slices.Equal(got.SlotsSpent, []int{3, 2, 1}) || got.NaturalRecoverySlotsSpent != 1 || got.NaturalRecoverySpent != 1 {
		t.Fatalf("ledger: %+v", got)
	}
	// Not again before a Long Rest.
	f.refused(rest(1), "already recovered spell slots")
	// A plain Short Rest after it recovers no slot.
	f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if got := f.ledger(); !slices.Equal(got.SlotsSpent, []int{3, 2, 1}) {
		t.Fatalf("plain rest: %+v", got)
	}
	// A Long Rest restores the slots and this use, and the free cast too.
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if got := f.ledger(); len(got.SlotsSpent) != 0 || got.NaturalRecoverySlotsSpent != 0 || got.NaturalRecoverySpent != 0 {
		t.Fatalf("long rest: %+v", got)
	}
	// With nothing expended, nothing is recovered.
	f.refused(rest(1), "Only 0 of your level 1 spell slots are expended")

	// The recovery is the Circle of the Land's, from level 6.
	g := newResourceTable(t, "druid", 5, 10)
	g.spend(map[string]any{"subclass": srd521.CircleOfTheLand, "land": "arid", "slots_spent": []int{4}})
	g.refused(rest(1), "level 6 or higher")
	h := newResourceTable(t, "druid", 6, 10)
	h.spend(map[string]any{"slots_spent": []int{4}})
	h.refused(rest(1), "Circle of the Land")
}

func TestIntegrationDruidicAlwaysPreparesSpeakWithAnimals(t *testing.T) {
	e := newDruidEnv(t, "Druidic", druidOptions{level: 1, wisdom: 16}, "cure-wounds", "detect-magic", "entangle", "fog-cloud")
	sheet := e.sheetOf(e.mira)
	if n := len(sheet.Spellcasting.Spells); n != srd521.DruidPreparedCount(1)+1 {
		t.Fatalf("full prepared list plus Druidic: %d", n)
	}
	n := 0
	for _, s := range sheet.Spellcasting.Spells {
		if s.ID != srd521.SpeakWithAnimalsSpell {
			continue
		}
		n++
		if !s.Prepared || !s.Playable || s.SourceID != srd521.DruidicSource {
			t.Fatalf("spell: %+v", s)
		}
	}
	if n != 1 {
		t.Fatal("expected one source grant")
	}
	e.setClock(1200)
	p := e.prepare(e.spell(srd521.SpeakWithAnimalsSpell+":ritual", 0))
	if !p.Available || !slices.Contains(p.SourceIDs, srd521.DruidicSource) {
		t.Fatalf("ritual preview: %+v", p)
	}
	r := e.cast(srd521.SpeakWithAnimalsSpell, 1, e.mira)
	if r.SlotsBefore-r.SlotsAfter != 1 || !slices.Contains(r.SourceIDs, srd521.DruidicSource) || !e.capability(e.mira, srd521.SpeakWithAnimalsSpell) {
		t.Fatalf("slot cast: %+v", r)
	}
	e.setClock(r.TimeAfter + 600)
	if e.capability(e.mira, srd521.SpeakWithAnimalsSpell) {
		t.Fatal("ability beyond duration")
	}
	r = e.cast(srd521.SpeakWithAnimalsSpell+":ritual", 0, e.mira)
	if r.SlotsBefore != r.SlotsAfter || r.TimeAfter-r.TimeBefore != 606 || !slices.Contains(r.SourceIDs, srd521.DruidicSource) {
		t.Fatalf("ritual cast: %+v", r)
	}
	e.exec(`UPDATE player_characters SET stats=stats #- '{srd521,casting}' WHERE id=$1`, e.mira)
	e.unavailable(srd521.SpeakWithAnimalsSpell, 1, "")
}
