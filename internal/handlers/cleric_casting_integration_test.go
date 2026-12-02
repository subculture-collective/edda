//go:build integration

package handlers_test

import (
	"context"
	"errors"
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

// clericOptions are the saved choices of a class feature Cleric in a
// newClericEnv.
type clericOptions struct {
	level, wisdom int
	// subclass is the Life Domain or "", blessed the Blessed Strikes option.
	subclass, blessed string
}

// newClericEnv is one campaign with an isolated class feature Cleric casting
// with Wisdom and the full caster slots from its class feature ledger. Bram, a
// level 1 fighter, stands 5 feet away as a willing ally.
func newClericEnv(t *testing.T, name string, o clericOptions, spells ...string) *circleEnv {
	t.Helper()
	ctx := context.Background()
	q := statedb.New(testPool)
	e := &circleEnv{t: t, dice: &cohortDice{face: 3}}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: name, RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	e.must(err)
	e.campaign = dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, e.campaign) })
	e.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Chapel','room') RETURNING id`, e.campaign).Scan(&e.location))
	features := map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14}
	if o.subclass != "" {
		features["subclass"] = o.subclass
	}
	if o.blessed != "" {
		features["blessed_strikes"] = o.blessed
	}
	stats := e.encode(map[string]any{"srd521": map[string]any{
		"class": "cleric", "fighting_style": "", "skills": []string{"insight", "religion"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": o.level,
		"abilities": map[string]int{"strength": 10, "dexterity": 12, "constitution": 14, "intelligence": 10, "wisdom": o.wisdom, "charisma": 10},
		"features":  features,
		"casting": map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{
			"profile": srd521.ClericCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}},
	}, "custom": map[string]int{"keep": 7}})
	fighter, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	e.must(err)
	e.bram = e.character("Bram", fighter, 1, 12, 0)
	e.mira = e.character("Mira", []byte(stats), o.level, 10+(o.level-1)*7, classLevelXP[o.level])
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))
	return e
}

// #556: a Cleric casts through the same preview and confirmation path with
// Wisdom and the full caster slots, and only what it prepared.
func TestIntegrationClericCastsWithWisdomThroughTheCohortPath(t *testing.T) {
	// Level 5, Wisdom 16 (+3): slots 4, 3 and 2.
	e := newClericEnv(t, "Cleric casting", clericOptions{level: 5, wisdom: 16}, "cure-wounds", "detect-magic", "aid")
	sheet := e.sheetOf(e.mira)
	if sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "wisdom" || len(sheet.Spellcasting.Spells) != 3 || sheet.Proficiency.Value != 3 || !srd521.HasFeature(sheet, srd521.FeatureClericSpellcasting) {
		t.Fatalf("sheet: %+v", sheet.Spellcasting)
	}
	e.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, e.mira)

	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("cure-wounds", 1))
	if !p.Available || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 {
		t.Fatalf("preview: %+v", p)
	}
	e.unavailable("revivify", 3, "not available")
	e.unavailable("hold-person", 2, "not available")
	e.unavailable("cure-wounds:"+srd521.CohortSignature, 3, "no free casting")
	e.unavailable("cure-wounds", 4, "level 4")
	e.unavailable("aid", 1, "needs a level 2 or higher slot")
	e.unavailable("cure-wounds:"+srd521.CohortIntervention, 1, "level 10")

	// 2d8 showing 3 and 3, plus Wisdom +3 (not Charisma or Intelligence); no
	// Life Domain, so nothing is added.
	heal := e.cast("cure-wounds", 1, e.mira)
	if heal.SlotLevel != 1 || heal.SlotsBefore != 9 || heal.SlotsAfter != 8 || heal.Total != 3+3+3 || e.slotsSpent() != "[1]" || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira) != "19" {
		t.Fatalf("Cure Wounds: %+v spent %s", heal, e.slotsSpent())
	}
	e.cast("aid", 3, e.mira)
	if e.slotsSpent() != "[1, 0, 1]" {
		t.Fatalf("upcast: %s", e.slotsSpent())
	}
	ritual := e.cast("detect-magic:"+srd521.CohortRitual, 0, e.mira)
	if ritual.SlotLevel != 0 || ritual.TimeAfter != ritual.TimeBefore+606 || e.slotsSpent() != "[1, 0, 1]" {
		t.Fatalf("ritual: %+v", ritual)
	}
}

func TestIntegrationClericCannotCastWithoutTheEntitlement(t *testing.T) {
	e := newClericEnv(t, "Cleric no entitlement", clericOptions{level: 5, wisdom: 16}, "cure-wounds")
	e.exec(`UPDATE player_characters SET stats=stats #- '{srd521,casting}' WHERE id=$1`, e.mira)
	if sheet := e.sheetOf(e.mira); sheet.Spellcasting != nil {
		t.Fatalf("sheet: %+v", sheet.Spellcasting)
	}
	if p := e.prepare(e.spell("cure-wounds", 1)); p.Available {
		t.Fatalf("a Cleric without the entitlement casts: %+v", p)
	}
	// The cohort Cleric's and the Druid's profiles give this fixture nothing:
	// the sheet doesn't project.
	for _, profile := range []string{srd521.SpellCohortProfile, srd521.DruidCastProfile} {
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"verbal": true, "somatic": true, "focus": true, "spell_cohort": map[string]any{"profile": profile, "isolated_entitlement": true, "spells": []string{"cure-wounds"}, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}))
		pc, err := statedb.New(testPool).GetPlayerCharacterByID(context.Background(), dbutil.ToPgtype(e.mira))
		e.must(err)
		if _, err := game.ProjectCharacterSheet(context.Background(), testPool, pc); err == nil {
			t.Fatalf("the %s profile projected for the class feature Cleric", profile)
		}
	}
}

// #579, #581: Disciple of Life adds 2 plus the slot level to each creature a
// slot spell heals; Blessed Healer then heals the Cleric once for another
// creature's healing. Neither applies to a cast with no slot.
func TestIntegrationLifeDomainHealing(t *testing.T) {
	// Level 6, Wisdom 16 (+3). Cure Wounds 2d8 showing 3 each, plus 3 = 9.
	e := newClericEnv(t, "Life healing", clericOptions{level: 6, wisdom: 16, subclass: srd521.LifeDomain}, "detect-magic")
	e.exec(`UPDATE player_characters SET hp=2 WHERE id=$1`, e.bram)
	e.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, e.mira)
	hp := func(id fmt.Stringer) string {
		return e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, id)
	}

	// Cure Wounds is a Life Domain spell: always prepared, no prepared list.
	heal := e.cast("cure-wounds", 2, e.bram)
	// Slot 2: 4d8 = 12, +3 = 15, Disciple of Life +4 = 19, capped at Bram's 12;
	// Blessed Healer gives Mira 2+2 = 4.
	if heal.SlotLevel != 2 || heal.Total != 12+3 || hp(e.bram) != "12" || hp(e.mira) != "14" || len(heal.Results) != 2 || !strings.Contains(heal.Results[0].Outcome, "Disciple of Life adds 4") || !strings.HasPrefix(heal.Results[1].Outcome, "Blessed Healer:") {
		t.Fatalf("Cure Wounds on an ally: %+v bram %s mira %s", heal, hp(e.bram), hp(e.mira))
	}
	// The healed creature gets the bonus only when it actually regains
	// something, and healing yourself triggers Disciple but not Blessed Healer.
	e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.mira)
	self := e.cast("cure-wounds", 1, e.mira)
	// 2d8 = 6, +3 = 9, +3 Disciple = 12.
	if len(self.Results) != 1 || hp(e.mira) != "13" || self.Total != 9 {
		t.Fatalf("self heal: %+v mira %s", self, hp(e.mira))
	}
	// A foe at full health restores nothing, so no Blessed Healer.
	e.exec(`UPDATE player_characters SET hp=3 WHERE id=$1`, e.mira)
	full := e.cast("cure-wounds", 1, e.bram)
	if hp(e.mira) != "3" || len(full.Results) != 1 || strings.Contains(full.Results[0].Outcome, "Disciple") {
		t.Fatalf("full health ally: %+v mira %s", full, hp(e.mira))
	}
}

// #582: from level 17 each healing die of a spell is its largest face.
func TestIntegrationSupremeHealingMaximizesSpellHealingDice(t *testing.T) {
	e := newClericEnv(t, "Supreme healing", clericOptions{level: 17, wisdom: 16, subclass: srd521.LifeDomain}, "detect-magic")
	e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.mira)
	heal := e.cast("cure-wounds", 1, e.mira)
	// 2d8 at 8 each = 16, +3 = 19, Disciple +3 = 22, so 1 + 22 = 23 Hit
	// Points; the dice show 8, not the die the source rolled.
	if heal.Total != 16+3 || heal.Dice[0] != 8 || heal.Dice[1] != 8 || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira) != "23" {
		t.Fatalf("Cure Wounds at 17: %+v", heal)
	}
	// Level 16 rolls what the dice show.
	early := newClericEnv(t, "Not yet supreme", clericOptions{level: 16, wisdom: 16, subclass: srd521.LifeDomain}, "detect-magic")
	early.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, early.mira)
	if heal := early.cast("cure-wounds", 1, early.mira); heal.Total != 3+3+3 {
		t.Fatalf("Cure Wounds at 16: %+v", heal)
	}
}

// #571: Potent Spellcasting adds Wisdom to Sacred Flame, a Cleric cantrip, and
// to no leveled spell; Divine Strike chosen instead gives nothing.
func TestIntegrationPotentSpellcastingAddsWisdomToSacredFlame(t *testing.T) {
	// Level 7, Wisdom 18 (+4): DC 8+3+4 = 15 against the d20 showing 3 (+1).
	e := newClericEnv(t, "Cleric Potent", clericOptions{level: 7, wisdom: 18, blessed: "potent-spellcasting"}, "sacred-flame", "cure-wounds")
	foe := e.creature("Ghoul", 100, 30, "none")
	hit := e.cast("sacred-flame", 0, foe)
	// 2d8 at level 7 showing 3 each, plus Wisdom +4 once.
	if hit.Total != 3+3+4 || e.hp(foe) != "90" || !strings.Contains(hit.Results[0].Outcome, "Potent Spellcasting adds your Wisdom modifier, +4") {
		t.Fatalf("Sacred Flame: %+v hp %s", hit, e.hp(foe))
	}
	e.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, e.mira)
	if heal := e.cast("cure-wounds", 1, e.mira); heal.Total != 3+3+4 || strings.Contains(heal.Results[0].Outcome, "Potent") {
		t.Fatalf("Cure Wounds: %+v", heal)
	}
	strike := newClericEnv(t, "Cleric Divine Strike", clericOptions{level: 7, wisdom: 18, blessed: srd521.BlessedStrikesDivine}, "sacred-flame")
	target := strike.creature("Ghoul", 100, 30, "none")
	if hit := strike.cast("sacred-flame", 0, target); hit.Total != 3+3 || strike.hp(target) != "94" || strings.Contains(hit.Results[0].Outcome, "Potent") {
		t.Fatalf("Divine Strike chosen: %+v", hit)
	}
}

// #573: Improved Blessed Strikes (level 14, Potent Spellcasting) lets Sacred
// Flame also give the Cleric or one of its characters Temporary Hit Points of
// twice the Wisdom modifier, once, and only when a creature took damage.
func TestIntegrationImprovedPotentSpellcastingGivesTemporaryHitPoints(t *testing.T) {
	// Level 14, Wisdom 18 (+4): 3d8 at 3 each plus 4, and 2*4 Temporary Hit Points.
	e := newClericEnv(t, "Cleric Improved Potent", clericOptions{level: 14, wisdom: 18, blessed: "potent-spellcasting"}, "sacred-flame")
	foe := e.creature("Ghoul", 100, 30, "none")
	sheet := e.sheetOf(e.mira)
	if !srd521.HasFeature(sheet, srd521.FeatureClericImprovedPotent) {
		t.Fatal("no Improved Blessed Strikes row")
	}
	var offered []string
	for _, spell := range sheet.Spellcasting.Spells {
		for _, c := range spell.Choices {
			offered = append(offered, c.ID)
		}
	}
	if !slices.Equal(offered, []string{"potent-self", "potent-ally"}) {
		t.Fatalf("choices: %v", offered)
	}

	// A preview is inert and states what it will do.
	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("sacred-flame:potent-self", 0)); !p.Available || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 {
		t.Fatalf("preview: %+v", p)
	}

	// Self: the damage, then 8 Temporary Hit Points for the Cleric.
	request := e.request(e.spell("sacred-flame:potent-self", 0), foe)
	first := e.confirm(request)
	hit := receiptAs[srd521.CohortCastReceipt](t, first)
	if hit.Total != 3+3+3+4 || e.hp(foe) != "87" || e.tempHP(e.mira) != "8" || len(hit.Results) != 2 || hit.Results[1].TargetID != e.mira.String() || !strings.Contains(hit.Results[1].Outcome, "8 Temporary Hit Points") || !slices.Contains(hit.SourceIDs, srd521.ImprovedPotentSource) {
		t.Fatalf("self: %+v hp %s temp %s", hit, e.hp(foe), e.tempHP(e.mira))
	}
	// A retry returns the saved result and gives nothing again.
	calls := e.dice.calls
	if again := e.confirm(request); !sameTurnResult(first, again) || e.dice.calls != calls || e.tempHP(e.mira) != "8" || e.hp(foe) != "87" {
		t.Fatalf("replay: temp %s hp %s", e.tempHP(e.mira), e.hp(foe))
	}

	// Another character: the creature first, then the recipient.
	ally := e.request(e.spell("sacred-flame:potent-ally", 0), foe, e.bram)
	if got := e.prepare(e.spell("sacred-flame:potent-ally", 0)); !got.Available || got.MaxTargets != 2 || len(got.Targets) != 2 {
		t.Fatalf("ally preview: %+v", got)
	}
	for name, ids := range map[string][]uuid.UUID{"recipient first": {e.bram, foe}, "no recipient": {foe}, "two creatures": {foe, foe}, "only the character": {e.bram}} {
		bad := ally
		bad.ActionID, bad.TargetIDs = uuid.New(), ids
		if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, bad); !errors.Is(err, engine.ErrActionRefresh) {
			t.Fatalf("%s confirmed: %v", name, err)
		}
	}
	if e.tempHP(e.bram) != "0" || e.hp(foe) != "87" {
		t.Fatalf("a refused cast changed state: temp %s hp %s", e.tempHP(e.bram), e.hp(foe))
	}
	given := receiptAs[srd521.CohortCastReceipt](t, e.confirm(ally))
	if e.tempHP(e.bram) != "8" || e.hp(foe) != "74" || given.Results[1].TargetID != e.bram.String() {
		t.Fatalf("ally: %+v temp %s", given, e.tempHP(e.bram))
	}
	// Pools never add together: a second grant waits as an offer for the choice.
	e.cast("sacred-flame:potent-ally", 0, foe, e.bram)
	if e.tempHP(e.bram) != "8" || e.scalar(`SELECT stats#>>'{srd521_temp_hp_offer,amount}' FROM player_characters WHERE id=$1`, e.bram) != "8" {
		t.Fatalf("second grant: pool %s", e.tempHP(e.bram))
	}

	// A save that stops the damage gives nothing.
	e.exec(`UPDATE player_characters SET stats=stats-'srd521_temp_hp'-'srd521_temp_hp_offer' WHERE id=$1`, e.mira)
	e.dice.face = 20
	missed := e.cast("sacred-flame:potent-self", 0, foe)
	e.dice.face = 3
	if e.tempHP(e.mira) != "0" || len(missed.Results) != 1 || missed.Total != 0 {
		t.Fatalf("saved: %+v temp %s", missed, e.tempHP(e.mira))
	}

	// Nobody else is offered the options, and the plain cantrip is unchanged.
	if p := e.prepare(e.spell("sacred-flame", 0)); !p.Available {
		t.Fatalf("plain: %+v", p)
	}
	for name, o := range map[string]clericOptions{
		"level 7":         {level: 7, wisdom: 18, blessed: "potent-spellcasting"},
		"Divine Strike":   {level: 14, wisdom: 18, blessed: srd521.BlessedStrikesDivine},
		"Wisdom modifier": {level: 14, wisdom: 10, blessed: "potent-spellcasting"},
	} {
		other := newClericEnv(t, "Cleric "+name, o, "sacred-flame")
		other.creature("Ghoul", 100, 30, "none")
		if p := other.prepare(other.spell("sacred-flame:potent-self", 0)); p.Available {
			t.Errorf("%s: %+v", name, p)
		}
	}
}

// #574, #575: Divine Intervention casts one Cleric spell with no slot or
// Material component, once until a Long Rest.
func TestIntegrationDivineInterventionCastsWithNoSlot(t *testing.T) {
	e := newClericEnv(t, "Divine Intervention", clericOptions{level: 10, wisdom: 16}, "cure-wounds")
	foe := e.creature("Ghoul", 100, 30, "none")
	_ = foe
	before := e.slotsSpent()
	e.unavailable("fireball:"+srd521.CohortIntervention, 3, "isn't one")
	e.unavailable("hold-person:"+srd521.CohortIntervention, 3, "level 2 only")
	p := e.prepare(e.spell("mass-healing-word:"+srd521.CohortIntervention, 3))
	if !p.Available {
		t.Fatalf("preview: %+v", p)
	}
	found := false
	for _, c := range p.Costs {
		found = found || c.ResourceID == srd521.ResourceDivineIntervention
		if strings.HasPrefix(c.ResourceID, "spell-slot-") {
			t.Fatalf("a slot cost: %+v", p.Costs)
		}
	}
	if !found {
		t.Fatalf("costs: %+v", p.Costs)
	}
	e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.mira)
	cast := e.cast("mass-healing-word:"+srd521.CohortIntervention, 3, e.mira)
	if cast.SlotLevel != 3 || cast.SlotsAfter != cast.SlotsBefore || e.slotsSpent() != before || e.featureCounter("divine_intervention_spent") != "1" || !strings.Contains(strings.Join(cast.SourceIDs, " "), "divine-intervention") {
		t.Fatalf("Mass Healing Word: %+v spent %s", cast, e.slotsSpent())
	}
	// Spent until a Long Rest: even a spell it prepared can't use it again.
	e.unavailable("mass-healing-word:"+srd521.CohortIntervention, 3, "since your last Long Rest")
	e.unavailable("cure-wounds:"+srd521.CohortIntervention, 1, "since your last Long Rest")
	// The ordinary slot cast still works, and a Long Rest restores the use.
	e.cast("cure-wounds", 1, e.mira)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,features,divine_intervention_spent}','0'::jsonb) WHERE id=$1`, e.mira)
	if p := e.prepare(e.spell("mass-healing-word:"+srd521.CohortIntervention, 3)); !p.Available {
		t.Fatalf("after the rest: %+v", p)
	}
}

func (e *circleEnv) featureCounter(key string) string {
	return e.scalar(`SELECT COALESCE(stats#>>'{srd521,features,`+key+`}','0') FROM player_characters WHERE id=$1`, e.mira)
}

// newClericTable is a class feature Cleric of level with the cast entitlement
// for spells and these saved feature fields.
func newClericTable(t *testing.T, level int, features map[string]any, spells ...string) *featureTable {
	t.Helper()
	f := newResourceTable(t, "cleric", level, 10)
	f.spend(features)
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.ClericCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, casting))
	return f
}

func clericChoice(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.ChooseCleric, EntryID: entry}
}

// #557: a Cleric choice saves once under failures, races and replays; a
// cantrip is replaced once for each Cleric level, and the prepared spells only
// after a completed Long Rest.
func TestIntegrationClericChoicesSaveOnceAndFollowTheRest(t *testing.T) {
	f := newClericTable(t, 3, map[string]any{"subclass": srd521.LifeDomain}, "guidance", "sacred-flame", "mending", "command", "detect-magic")
	for _, refused := range []struct{ entry, want string }{
		{"learn-spell/fireball", "not a Cleric spell"},
		{"learn-spell/cure-wounds", "always prepared"},
		{"learn-spell/revivify", "no spell slot of level 3"},
		{"learn-cantrip/thaumaturgy", "most your level allows"},
		{"prepare-spells/aid", "Long Rest"},
		{"swap-cantrip/guidance/guidance", "different cantrip"},
	} {
		f.refused(clericChoice(refused.entry), refused.want)
	}

	// Replacing a cantrip: the preview writes nothing; each write rolls back;
	// racing confirmations commit once; a replay changes nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(clericChoice("swap-cantrip/guidance/resistance"))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "adds resistance and removes guidance") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CreationChoiceReceipt](t, result)
	if receipt.Cleric == nil || len(receipt.Cleric.Added) != 1 || receipt.Cleric.Added[0] != "resistance" || receipt.Cleric.Removed[0] != "guidance" {
		t.Fatalf("receipt: %+v", receipt.Cleric)
	}
	f.replays(request, result)
	saved := f.savedBuild()
	if got := saved.Casting.SpellCohort.Spells; !slices.Equal(got, []string{"resistance", "sacred-flame", "mending", "command", "detect-magic"}) || saved.Features.ClericCantripReplacedAt != 3 || saved.Features.Subclass != srd521.LifeDomain {
		t.Fatalf("saved %v %+v", got, saved.Features)
	}
	f.refused(clericChoice("swap-cantrip/resistance/guidance"), "already replaced a cantrip at Cleric level 3")

	// Learning a spell while under the count needs no rest.
	f.roll(f.request(f.previewIntent(clericChoice("learn-spell/detect-evil-and-good")), uuid.Nil))
	if got := f.savedBuild().Casting.SpellCohort.Spells; !slices.Equal(got, []string{"resistance", "sacred-flame", "mending", "command", "detect-magic", "detect-evil-and-good"}) {
		t.Fatalf("learned: %v", got)
	}

	// Replacing prepared spells waits for a completed Long Rest, and a stale
	// preview is refused after another choice changed the build.
	f.spend(map[string]any{"last_long_rest": 500})
	stale := f.request(f.previewIntent(clericChoice("prepare-spells/command,detect-evil-and-good")), uuid.Nil)
	f.roll(f.request(f.previewIntent(clericChoice("prepare-spells/detect-magic,augury")), uuid.Nil))
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale confirmation: %v", err)
	}
	saved = f.savedBuild()
	if got := saved.Casting.SpellCohort.Spells; !slices.Equal(got, []string{"resistance", "sacred-flame", "mending", "detect-magic", "augury"}) || saved.Features.SpellsPreparedRest == nil || *saved.Features.SpellsPreparedRest != 500 {
		t.Fatalf("prepared: %v %+v", got, saved.Features.SpellsPreparedRest)
	}
	f.refused(clericChoice("prepare-spells/command"), "Long Rest")
}

// #566: Sear Undead adds one shared Radiant roll to Turn Undead, dealt to each
// Undead that fails the save and to no other, with no extra action or use; its
// damage does not end the Turn Undead effect.
func TestIntegrationSearUndeadDamagesEachUndeadThatFailsOnce(t *testing.T) {
	// Level 4 is too low.
	young, _ := channelTable(t, "cleric", 4, 10, "")
	young.refused(channel("turn-undead:sear"), "Sear Undead needs Cleric level 5")
	young.refused(channel("turn-undead:sooner"), "Choose turn-undead or turn-undead:sear")

	// Level 7, Wisdom +1: one d8. DC 12 against the Skeleton's save of -1.
	f, skeleton := channelTable(t, "cleric", 7, 10, "")
	p := f.previewIntent(channel("turn-undead:sear"))
	if !p.Available || !containsCost(p.Costs, "magic-action", 1) || !strings.Contains(strings.Join(p.Options, " "), "Sear Undead: roll 1d8 Radiant once") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	request.TargetIDs = []uuid.UUID{f.target, skeleton}
	// The save d20 shows 2 (fails), then the one d8 shows 4.
	result := f.roll(request, 2, 4)
	turn := receiptAs[srd521.ChannelReceipt](t, result)
	if len(turn.Results) != 2 || !slices.Equal(turn.Dice, []int{4}) || turn.Total != 4 || turn.Results[1].Damage != 4 || turn.Results[0].Damage != 0 || !strings.Contains(turn.Results[1].Outcome, "takes 4 radiant damage from Sear Undead") || f.channelSpent() != 1 {
		t.Fatalf("receipt: %+v", turn)
	}
	// The Skeleton had 5 Hit Points and still holds both conditions: Sear's
	// damage did not end the effect.
	held := f.actor2(skeleton)
	if held.HP != 1 || !held.Conditions.HasFromSource(srd521.ConditionIncapacitated, srd521.TurnUndeadConditionSource) || len(f.encounter().Afflictions) != 2 {
		t.Fatalf("skeleton: hp %d %+v afflictions %+v", held.HP, held.Conditions, f.encounter().Afflictions)
	}
	if wolf := f.actor2(f.target); wolf.HP != 100-0 && wolf.HP <= 0 {
		t.Fatalf("wolf: %d", wolf.HP)
	}

	// A save that succeeds takes no damage and gets no condition.
	g, skeleton2 := channelTable(t, "cleric", 7, 10, "")
	request = g.request(g.previewIntent(channel("turn-undead:sear")), uuid.Nil)
	request.TargetIDs = []uuid.UUID{skeleton2}
	turn = receiptAs[srd521.ChannelReceipt](t, g.roll(request, 20))
	if turn.Results[0].Damage != 0 || len(turn.Dice) != 0 || g.actor2(skeleton2).HP != 5 || len(g.encounter().Afflictions) != 0 {
		t.Fatalf("saved: %+v", turn)
	}
	// Ordinary Turn Undead rolls no Sear dice.
	h, skeleton3 := channelTable(t, "cleric", 7, 10, "")
	request = h.request(h.previewIntent(channel("turn-undead")), uuid.Nil)
	request.TargetIDs = []uuid.UUID{skeleton3}
	turn = receiptAs[srd521.ChannelReceipt](t, h.roll(request, 2))
	if turn.Results[0].Damage != 0 || len(turn.Dice) != 0 || h.actor2(skeleton3).HP != 5 {
		t.Fatalf("plain: %+v", turn)
	}
}

// #565: an Undead still turned moves as far from the Cleric as it can on its
// turn and takes no action; the effect ends when the Cleric is Incapacitated
// or dies, and later damage ends it as before.
func TestIntegrationTurnedCreatureMovesAwayUntilTheEffectEnds(t *testing.T) {
	turned := func(f *featureTable) {
		f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
			for i := range e.Actors {
				if e.Actors[i].ID == f.target {
					e.Actors[i].Conditions.Instances = append(e.Actors[i].Conditions.Instances, srd521.ConditionInstance{ID: "turn-undead:x:incapacitated", Condition: srd521.ConditionIncapacitated, Source: srd521.TurnUndeadConditionSource})
				}
			}
			e.StartAffliction(combat.Affliction{CastID: "x:incapacitated", Spell: srd521.TurnUndeadSpell, CasterID: f.actor, TargetID: f.target, InstanceID: "turn-undead:x:incapacitated", Source: srd521.TurnUndeadConditionSource, DamageEnds: true}, srd521.ChannelFearRounds)
			return nil
		})
	}
	f, _ := channelTable(t, "cleric", 7, 10, "")
	turned(f)
	// The turned creature starts to flee from 5 feet: the player's Opportunity
	// Attack decision comes first, as for Command's Flee. It makes no attack.
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil)
	pending := f.encounter().Reaction.Pending
	if !strings.Contains(turn.Narrative, "is turned: on this turn it moves as far from the Cleric as it can") || len(payloadOf(t, turn).NPC) != 0 || pending == nil || !pending.Flee || pending.TargetID != f.target {
		t.Fatalf("turn: %s npc %+v pending %+v", turn.Narrative, payloadOf(t, turn).NPC, pending)
	}

	// The Cleric Incapacitated ends the effect on its next turn start; the
	// creature then does what it would: it is not turned.
	g, _ := channelTable(t, "cleric", 7, 10, "")
	turned(g)
	g.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			if e.Actors[i].Player {
				e.Actors[i].Conditions.Instances = append(e.Actors[i].Conditions.Instances, srd521.ConditionInstance{ID: "stunned", Condition: srd521.ConditionIncapacitated, Source: "srd-5.2.1:content/test"})
			}
		}
		return nil
	})
	turn = g.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if strings.Contains(turn.Narrative, "is turned:") || !strings.Contains(turn.Narrative, "Turn Undead ends on") || len(g.encounter().Afflictions) != 0 || g.actor2(g.target).Conditions.HasFromSource(srd521.ConditionIncapacitated, srd521.TurnUndeadConditionSource) {
		t.Fatalf("incapacitated Cleric: %s afflictions %+v", turn.Narrative, g.encounter().Afflictions)
	}
}

// newDruidChoiceTable is a class feature Druid of level with the cast
// entitlement for spells and these saved feature fields.
func newDruidChoiceTable(t *testing.T, level int, features map[string]any, spells ...string) *featureTable {
	t.Helper()
	f := newResourceTable(t, "druid", level, 10)
	f.spend(features)
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.DruidCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, casting))
	return f
}

func druidChoice(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.ChooseDruid, EntryID: entry}
}

// #638: a Druid choice saves once under failures, races and replays; a cantrip
// is replaced once for each Druid level, and the prepared spells only after a
// completed Long Rest.
func TestIntegrationDruidChoicesSaveOnceAndFollowTheRest(t *testing.T) {
	f := newDruidChoiceTable(t, 3, map[string]any{}, "guidance", "resistance", "cure-wounds", "detect-magic")
	for _, refused := range []struct{ entry, want string }{
		{"learn-druid-spell/fireball", "not a Druid spell"},
		{"learn-druid-spell/cure-wounds", "already prepare"},
		{"learn-druid-spell/revivify", "no spell slot of level 3"},
		{"learn-druid-cantrip/produce-flame", "most your level allows"},
		{"prepare-druid-spells/aid", "Long Rest"},
		{"swap-druid-cantrip/guidance/guidance", "different cantrip"},
	} {
		f.refused(druidChoice(refused.entry), refused.want)
	}

	// Replacing a cantrip: the preview writes nothing; each write rolls back;
	// racing confirmations commit once; a replay changes nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(druidChoice("swap-druid-cantrip/guidance/produce-flame"))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "adds produce-flame and removes guidance") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CreationChoiceReceipt](t, result)
	if receipt.Druid == nil || len(receipt.Druid.Added) != 1 || receipt.Druid.Added[0] != "produce-flame" || receipt.Druid.Removed[0] != "guidance" {
		t.Fatalf("receipt: %+v", receipt.Druid)
	}
	f.replays(request, result)
	saved := f.savedBuild()
	if got := saved.Casting.SpellCohort.Spells; !slices.Equal(got, []string{"produce-flame", "resistance", "cure-wounds", "detect-magic"}) || saved.Features.DruidCantripReplacedAt != 3 {
		t.Fatalf("saved %v %+v", got, saved.Features)
	}
	f.refused(druidChoice("swap-druid-cantrip/resistance/guidance"), "already replaced a cantrip at Druid level 3")

	// Learning a spell while under the count needs no rest.
	f.roll(f.request(f.previewIntent(druidChoice("learn-druid-spell/aid")), uuid.Nil))
	if got := f.savedBuild().Casting.SpellCohort.Spells; !slices.Equal(got, []string{"produce-flame", "resistance", "cure-wounds", "detect-magic", "aid"}) {
		t.Fatalf("learned: %v", got)
	}

	// Replacing prepared spells waits for a completed Long Rest, and a stale
	// preview is refused after another choice changed the build.
	f.spend(map[string]any{"last_long_rest": 500})
	stale := f.request(f.previewIntent(druidChoice("prepare-druid-spells/cure-wounds,healing-word")), uuid.Nil)
	f.roll(f.request(f.previewIntent(druidChoice("prepare-druid-spells/detect-magic,goodberry")), uuid.Nil))
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale confirmation: %v", err)
	}
	saved = f.savedBuild()
	if got := saved.Casting.SpellCohort.Spells; !slices.Equal(got, []string{"produce-flame", "resistance", "detect-magic", "goodberry"}) || saved.Features.DruidPreparedRest == nil || *saved.Features.DruidPreparedRest != 500 {
		t.Fatalf("prepared: %v %+v", got, saved.Features.DruidPreparedRest)
	}
	f.refused(druidChoice("prepare-druid-spells/cure-wounds"), "Long Rest")
}
