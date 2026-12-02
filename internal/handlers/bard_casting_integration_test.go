//go:build integration

package handlers_test

import (
	"context"
	"errors"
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
)

// bardOptions are the saved choices of a class feature Bard in a newBardEnv.
type bardOptions struct {
	level, charisma int
	// subclass is the College of Lore or "".
	subclass string
	// discoveries are the Magical Discoveries spells.
	discoveries []string
}

// newBardEnv is one campaign with an isolated class feature Bard casting with
// Charisma and the full caster slots from its class feature ledger. Bram, a
// level 1 fighter, stands 5 feet away as a willing ally.
func newBardEnv(t *testing.T, name string, o bardOptions, spells ...string) *circleEnv {
	t.Helper()
	ctx := context.Background()
	q := statedb.New(testPool)
	e := &circleEnv{t: t, dice: &cohortDice{face: 3}}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: name, RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	e.must(err)
	e.campaign = dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, e.campaign) })
	e.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Tavern','room') RETURNING id`, e.campaign).Scan(&e.location))
	features := map[string]any{"profile": srd521.FeatureFixtureProfile, "isolated_entitlement": true, "armor_class": 14}
	if o.subclass != "" {
		features["subclass"] = o.subclass
	}
	if len(o.discoveries) > 0 {
		features["discoveries"] = o.discoveries
	}
	stats := e.encode(map[string]any{"srd521": map[string]any{
		"class": "bard", "fighting_style": "", "skills": []string{"performance", "persuasion", "deception"}, "armor": "none", "shield": false, "second_wind": 0, "hit_dice": o.level,
		"abilities": map[string]int{"strength": 10, "dexterity": 12, "constitution": 14, "intelligence": 10, "wisdom": 10, "charisma": o.charisma},
		"features":  features,
		"casting": map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{
			"profile": srd521.BardCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}},
	}, "custom": map[string]int{"keep": 7}})
	fighter, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	e.must(err)
	e.bram = e.character("Bram", fighter, 1, 12, 0)
	e.mira = e.character("Mira", []byte(stats), o.level, 10+(o.level-1)*7, classLevelXP[o.level])
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))
	return e
}

// #502: a Bard casts through the same preview and confirmation path with
// Charisma and the full caster slots, and only what it prepared.
func TestIntegrationBardCastsWithCharismaThroughTheCohortPath(t *testing.T) {
	// Level 5, Charisma 16 (+3): slots 4, 3 and 2.
	e := newBardEnv(t, "Bard casting", bardOptions{level: 5, charisma: 16}, "cure-wounds", "detect-magic", "aid")
	sheet := e.sheetOf(e.mira)
	if sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "charisma" || len(sheet.Spellcasting.Spells) != 3 || sheet.Proficiency.Value != 3 || !srd521.HasFeature(sheet, srd521.FeatureBardSpellcasting) {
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
	e.unavailable("cure-wounds:"+srd521.CohortIntervention, 1, "isolated Cleric")
	e.unavailable("cure-wounds", 4, "level 4")
	e.unavailable("aid", 1, "needs a level 2 or higher slot")

	// 2d8 showing 3 and 3, plus Charisma +3 (not Wisdom or Intelligence).
	heal := e.cast("cure-wounds", 1, e.mira)
	if heal.SlotLevel != 1 || heal.SlotsBefore != 9 || heal.SlotsAfter != 8 || heal.Total != 3+3+3 || e.slotsSpent() != "[1]" || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira) != "19" {
		t.Fatalf("Cure Wounds: %+v spent %s", heal, e.slotsSpent())
	}
	e.cast("aid", 3, e.mira)
	if e.slotsSpent() != "[1, 0, 1]" {
		t.Fatalf("upcast: %s", e.slotsSpent())
	}
	// Any prepared spell with the Ritual tag casts as a Ritual.
	ritual := e.cast("detect-magic:"+srd521.CohortRitual, 0, e.mira)
	if ritual.SlotLevel != 0 || ritual.TimeAfter != ritual.TimeBefore+606 || e.slotsSpent() != "[1, 0, 1]" {
		t.Fatalf("ritual: %+v", ritual)
	}
}

func TestIntegrationBardCannotCastWithoutTheEntitlement(t *testing.T) {
	e := newBardEnv(t, "Bard no entitlement", bardOptions{level: 5, charisma: 16}, "cure-wounds")
	e.exec(`UPDATE player_characters SET stats=stats #- '{srd521,casting}' WHERE id=$1`, e.mira)
	if sheet := e.sheetOf(e.mira); sheet.Spellcasting != nil {
		t.Fatalf("sheet: %+v", sheet.Spellcasting)
	}
	if p := e.prepare(e.spell("cure-wounds", 1)); p.Available {
		t.Fatalf("a Bard without the entitlement casts: %+v", p)
	}
	for _, profile := range []string{srd521.SpellCohortProfile, srd521.ClericCastProfile} {
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"verbal": true, "somatic": true, "focus": true, "spell_cohort": map[string]any{"profile": profile, "isolated_entitlement": true, "spells": []string{"cure-wounds"}, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}))
		pc, err := statedb.New(testPool).GetPlayerCharacterByID(context.Background(), dbutil.ToPgtype(e.mira))
		e.must(err)
		if _, err := game.ProjectCharacterSheet(context.Background(), testPool, pc); err == nil {
			t.Fatalf("the %s profile projected for the class feature Bard", profile)
		}
	}
}

// #523, #524: a Lore Bard casts its always-prepared Magical Discoveries spell
// and a Magical Secrets spell from another list through the same path.
func TestIntegrationBardCastsMagicalSecretsAndDiscoveries(t *testing.T) {
	e := newBardEnv(t, "Bard secrets", bardOptions{level: 10, charisma: 16, subclass: srd521.CollegeOfLore, discoveries: []string{"aid"}}, "cure-wounds", "fireball")
	sheet := e.sheetOf(e.mira)
	if s := spellByID(sheet, "aid"); s == nil || !s.Prepared || !s.Playable {
		t.Fatalf("Aid: %+v", s)
	}
	cast := e.cast("aid", 2, e.mira)
	if cast.SlotLevel != 2 || e.slotsSpent() != "[0, 1]" {
		t.Fatalf("Aid from Discoveries: %+v %s", cast, e.slotsSpent())
	}
	// A spell no feature gives the Bard is not available.
	e.unavailable("hold-person", 2, "not available")
}

func spellByID(sheet *srd521.CharacterSheet, id string) *srd521.Spell {
	if sheet.Spellcasting == nil {
		return nil
	}
	for i := range sheet.Spellcasting.Spells {
		if sheet.Spellcasting.Spells[i].ID == id {
			return &sheet.Spellcasting.Spells[i]
		}
	}
	return nil
}

// newBardCastTable is a class feature Bard of level with the cast entitlement for
// spells and these saved feature fields.
func newBardCastTable(t *testing.T, level int, features map[string]any, spells ...string) *featureTable {
	t.Helper()
	f := newResourceTable(t, "bard", level, 16)
	if features == nil {
		features = map[string]any{}
	}
	f.spend(features)
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.BardCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, casting))
	return f
}

func bardChoice(entry string) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.ChooseBard, EntryID: entry}
}

// #513: a Bard choice saves once under failures, races and replays; a cantrip
// and a prepared spell are each replaced once for each Bard level, and the
// whole list is never rewritten.
func TestIntegrationBardChoicesSaveOnceAndFollowTheTable(t *testing.T) {
	f := newBardCastTable(t, 4, nil, "mending", "prestidigitation", "cure-wounds", "detect-magic", "sleep")
	for _, refused := range []struct{ entry, want string }{
		{"learn-bard-spell/fireball", "not a Bard spell"},
		{"learn-bard-spell/hold-monster", "no spell slot of level 5"},
		{"learn-bard-spell/mending", "is a cantrip"},
		{"learn-bard-cantrip/prestidigitation", "already know"},
		{"swap-bard-cantrip/mending/mending", "different spell"},
		{"prepare-spells/cure-wounds", "A Bard choice is"},
	} {
		f.refused(bardChoice(refused.entry), refused.want)
	}

	// Replacing a spell: the preview writes nothing; each write rolls back;
	// racing confirmations commit once; a replay changes nothing.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(bardChoice("swap-bard-spell/sleep/heroism"))
	if !p.Available || campaignSnapshot(t, f.campaign) != before || !strings.Contains(strings.Join(p.Options, " "), "adds heroism and removes sleep") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, choiceStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CreationChoiceReceipt](t, result)
	if receipt.Bard == nil || len(receipt.Bard.Added) != 1 || receipt.Bard.Added[0] != "heroism" || receipt.Bard.Removed[0] != "sleep" || receipt.Kind != srd521.ChooseBard {
		t.Fatalf("receipt: %+v", receipt.Bard)
	}
	f.replays(request, result)
	saved := f.savedBuild()
	if got := saved.Casting.SpellCohort.Spells; !slices.Equal(got, []string{"mending", "prestidigitation", "cure-wounds", "detect-magic", "heroism"}) || saved.Features.BardSpellReplacedAt != 4 || saved.Features.BardCantripReplacedAt != 0 {
		t.Fatalf("saved %v %+v", got, saved.Features)
	}
	f.refused(bardChoice("swap-bard-spell/heroism/sleep"), "already replaced a prepared spell at Bard level 4")

	// The cantrip replacement is separate, and learning a spell under the
	// count needs no rest.
	f.roll(f.request(f.previewIntent(bardChoice("swap-bard-cantrip/mending/vicious-mockery")), uuid.Nil))
	f.refused(bardChoice("swap-bard-cantrip/vicious-mockery/mending"), "already replaced a cantrip at Bard level 4")
	f.roll(f.request(f.previewIntent(bardChoice("learn-bard-spell/hold-person")), uuid.Nil))
	saved = f.savedBuild()
	if got := saved.Casting.SpellCohort.Spells; !slices.Equal(got, []string{"vicious-mockery", "prestidigitation", "cure-wounds", "detect-magic", "heroism", "hold-person"}) {
		t.Fatalf("learned: %v", got)
	}
	// A stale preview is refused after another choice changed the build.
	stale := f.request(f.previewIntent(bardChoice("learn-bard-spell/longstrider")), uuid.Nil)
	f.roll(f.request(f.previewIntent(bardChoice("learn-bard-spell/aid")), uuid.Nil))
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, stale); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("stale confirmation: %v", err)
	}
}

// #524: Magical Discoveries are chosen once the College of Lore Bard reaches
// level 6 and are saved apart from the prepared spells.
func TestIntegrationBardMagicalDiscoveriesChoice(t *testing.T) {
	f := newBardCastTable(t, 6, map[string]any{"subclass": srd521.CollegeOfLore}, "cure-wounds")
	f.refused(bardChoice("learn-discovery/heroism"), "not a Cleric, Druid or Wizard spell")
	f.roll(f.request(f.previewIntent(bardChoice("learn-discovery/aid")), uuid.Nil))
	saved := f.savedBuild()
	if !slices.Equal(saved.Features.Discoveries, []string{"aid"}) || !slices.Equal(saved.Casting.SpellCohort.Spells, []string{"cure-wounds"}) || saved.Features.Subclass != srd521.CollegeOfLore {
		t.Fatalf("saved %+v %v", saved.Features, saved.Casting.SpellCohort.Spells)
	}
	f.roll(f.request(f.previewIntent(bardChoice("swap-discovery/aid/lesser-restoration")), uuid.Nil))
	saved = f.savedBuild()
	if !slices.Equal(saved.Features.Discoveries, []string{"lesser-restoration"}) || saved.Features.BardDiscoveryReplacedAt != 6 {
		t.Fatalf("swapped %+v", saved.Features)
	}
	f.refused(bardChoice("swap-discovery/lesser-restoration/aid"), "already replaced")
}

// Healing Word: a Bonus Action heal with Charisma through the cohort path.
func TestIntegrationBardHealingWord(t *testing.T) {
	// Level 5, Charisma 16 (+3): 2d4 showing 3 and 3, plus 3.
	e := newBardEnv(t, "Healing Word", bardOptions{level: 5, charisma: 16}, "healing-word")
	e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.bram)
	e.unavailable("healing-word", 0, "level")
	heal := e.cast("healing-word", 1, e.bram)
	if heal.Total != 3+3+3 || heal.SlotLevel != 1 || e.slotsSpent() != "[1]" || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.bram) != "10" {
		t.Fatalf("Healing Word: %+v spent %s", heal, e.slotsSpent())
	}
	// A slot above the first adds a d4 for each level.
	e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.bram)
	up := e.cast("healing-word", 3, e.bram)
	if len(up.Dice) != 4 || up.Total != 4*3+3 {
		t.Fatalf("upcast: %+v", up)
	}
}

// #505, #528: Power Word Heal restores every Hit Point and ends the five
// conditions from every source; other conditions stay. Words of Creation
// prepares it from Bard level 20.
func TestIntegrationBardPowerWordHeal(t *testing.T) {
	e := newBardEnv(t, "Power Word Heal", bardOptions{level: 20, charisma: 20}, "cure-wounds")
	if s := spellByID(e.sheetOf(e.mira), "power-word-heal"); s == nil || !s.Prepared || !s.Playable {
		t.Fatalf("Power Word Heal: %+v", s)
	}
	e.exec(`UPDATE player_characters SET hp=1,stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(map[string]any{"instances": []map[string]any{
		{"id": "p", "condition": "poisoned", "source": conditionTestSource},
		{"id": "s", "condition": "stunned", "source": "srd-5.2.1:content/spells/hold-person"},
		{"id": "b", "condition": "blinded", "source": conditionTestSource},
	}}))
	e.unavailable("power-word-heal", 8, "level 9")
	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("power-word-heal", 9)); !p.Available || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 {
		t.Fatalf("preview: %+v", p)
	}
	cast := e.cast("power-word-heal", 9, e.bram)
	if cast.SlotLevel != 9 || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.bram) != "12" || !strings.Contains(cast.Results[0].Outcome, "no longer poisoned, stunned") || e.dice.calls != 0 {
		t.Fatalf("Power Word Heal: %+v", cast)
	}
	left := e.scalar(`SELECT stats->'srd521_conditions'->>'instances' FROM player_characters WHERE id=$1`, e.bram)
	if strings.Contains(left, "poisoned") || strings.Contains(left, "stunned") || !strings.Contains(left, "blinded") {
		t.Fatalf("conditions left: %s", left)
	}
	// A dying character is a valid target: it is back on its feet.
	e.longRest()
	e.exec(`UPDATE player_characters SET hp=0 WHERE id=$1`, e.bram)
	if got := e.cast("power-word-heal", 9, e.bram); got.SlotsAfter >= got.SlotsBefore || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.bram) != "12" {
		t.Fatalf("a second cast: %+v", got)
	}
}

// #505: Power Word Heal frees a Prone target only when it is told to stand with
// the target's own Reaction, in an encounter; it never stands on its own.
func TestIntegrationBardPowerWordHealStandsWithTheReaction(t *testing.T) {
	e := newBardEnv(t, "Power Word Heal stand", bardOptions{level: 20, charisma: 20}, "cure-wounds")
	// Outside an encounter no Reaction is tracked.
	e.unavailable("power-word-heal:stand", 9, "active encounter")

	startWaveEncounter(t, e, false)
	prone := func(on bool) {
		e.mutateEncounter(func(enc *combat.Encounter) {
			for i := range enc.Actors {
				if enc.Actors[i].Player {
					enc.Actors[i].Prone = on
				}
			}
		})
		if on {
			e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}','{"prone":true}'::jsonb) WHERE id=$1`, e.mira)
		} else {
			e.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, e.mira)
		}
	}
	isProne := func() bool { return e.actorOf(e.mira).Prone }
	reaction := func() bool { return e.encounter().Reaction.Available }

	// Standing up needs a Prone target.
	e.unavailable("power-word-heal:stand", 9, "Prone target")
	prone(true)
	p := e.prepare(e.spell("power-word-heal:stand", 9))
	if !p.Available || !slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return c.ResourceID == "reaction" && c.Amount == 1 }) {
		t.Fatalf("stand preview: %+v", p)
	}

	// Without the option the target stays Prone, and its Reaction is kept.
	e.cast("power-word-heal", 9, e.mira)
	if !isProne() || !reaction() {
		t.Fatalf("automatic standing: prone %v reaction %v", isProne(), reaction())
	}
	e.endTurnWith(3)
	e.longRest()
	// With it the target stands and spends the Reaction, once.
	request := e.request(e.spell("power-word-heal:stand", 9), e.mira)
	cast := receiptAs[srd521.CohortCastReceipt](t, e.confirm(request))
	if isProne() || reaction() || !strings.Contains(cast.Results[0].Outcome, "spends its Reaction to stand up") || e.scalar(`SELECT COALESCE(stats->'srd521_conditions'->>'prone','') FROM player_characters WHERE id=$1`, e.mira) != "" {
		t.Fatalf("stand: %+v prone %v reaction %v", cast, isProne(), reaction())
	}
	if again := receiptAs[srd521.CohortCastReceipt](t, e.confirm(request)); again.Results[0].Outcome != cast.Results[0].Outcome {
		t.Fatalf("replay: %+v", again)
	}
	// With the Reaction spent it is refused.
	e.endTurnWith(3)
	e.longRest()
	prone(true)
	e.mutateEncounter(func(enc *combat.Encounter) { enc.Reaction.Available = false })
	e.unavailable("power-word-heal:stand", 9, "Reaction available")
}

// #506, #528: Power Word Kill kills a creature of 100 Hit Points or fewer
// outright, whatever its Resistances; a stronger one takes 12d12 Psychic
// damage after them. The receipt never states its Hit Points.
func TestIntegrationBardPowerWordKill(t *testing.T) {
	e := newBardEnv(t, "Power Word Kill", bardOptions{level: 20, charisma: 20}, "cure-wounds")
	weak := e.creature("Bandit", 100, 40, "none")
	strong := e.creature("Ogre", 101, 40, "none")
	resistant := e.creature("Wraith", 100, 40, "none")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_resistances}',$2::jsonb) WHERE id=$1`, resistant, e.encode([]map[string]any{{"damage_type": "psychic", "kind": "immunity", "source": "srd-5.2.1:content/test"}}))
	e.unavailable("power-word-kill", 8, "level 9")

	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("power-word-kill", 9)); !p.Available || campaignSnapshot(t, e.campaign) != before || e.dice.calls != 0 {
		t.Fatalf("preview: %+v", p)
	}
	kill := e.cast("power-word-kill", 9, weak)
	if kill.Results[0].Outcome != "dies" || e.hp(weak) != "0" || e.scalar(`SELECT alive::text FROM npcs WHERE id=$1`, weak) != "false" || e.dice.calls != 0 || strings.Contains(uuidPattern.ReplaceAllString(e.encode(kill), ""), "100") {
		t.Fatalf("100 Hit Points: %+v", kill)
	}
	// 12d12 showing 3 each: 36 damage.
	e.longRest()
	hurt := e.cast("power-word-kill", 9, strong)
	if hurt.Total != 36 || len(hurt.Dice) != 12 || e.hp(strong) != "65" || !strings.Contains(hurt.Results[0].Outcome, "takes 36 psychic damage") || strings.Contains(hurt.Results[0].Outcome, "dies") {
		t.Fatalf("101 Hit Points: %+v hp=%s", hurt, e.hp(strong))
	}
	// A creature that is immune to Psychic damage still dies at 100.
	e.longRest()
	dead := e.cast("power-word-kill", 9, resistant)
	if dead.Results[0].Outcome != "dies" || e.scalar(`SELECT alive::text FROM npcs WHERE id=$1`, resistant) != "false" {
		t.Fatalf("Psychic immunity: %+v", dead)
	}
}

// longRest gives the Bard its slots back.
func (e *circleEnv) longRest() {
	e.exec(`UPDATE player_characters SET stats=stats #- '{srd521,features,slots_spent}' WHERE id=$1`, e.mira)
}

// #1645: Vicious Mockery saves Wisdom, deals Psychic damage that grows with the
// caster's level, and gives the creature that fails Disadvantage on its next
// attack roll, ending with its next turn. A success takes nothing.
func TestIntegrationBardViciousMockery(t *testing.T) {
	// Level 5, Charisma 16: DC 14; the creature's Wisdom save is +1.
	e := newBardEnv(t, "Vicious Mockery", bardOptions{level: 5, charisma: 16}, "vicious-mockery", "cure-wounds")
	ogre := e.creature("Ogre", 50, 40, "none")
	far := e.creature("Distant", 50, 61, "none")
	p := e.prepare(e.spell("vicious-mockery", 0))
	if !p.Available || slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == far }) || !slices.ContainsFunc(p.Targets, func(t game.ActionTarget) bool { return t.ID == ogre }) {
		t.Fatalf("preview: %+v", p)
	}
	e.unavailable("vicious-mockery", 1, "spends no slot")
	// A failed save (3 + 1 < 14) takes 2d6 (one more die at level 5).
	hit := e.cast("vicious-mockery", 0, ogre)
	if hit.Total != 6 || len(hit.Dice) != 2 || hit.SlotLevel != 0 || e.slotsSpent() != "" || e.hp(ogre) != "44" || !strings.Contains(hit.Results[0].Outcome, "fails the Wisdom save") || !strings.Contains(hit.Results[0].Outcome, "6 psychic") || !strings.Contains(hit.Results[0].Outcome, "Disadvantage") {
		t.Fatalf("Vicious Mockery: %+v hp=%s spent=%q", hit, e.hp(ogre), e.slotsSpent())
	}
	// A success takes nothing and has no Disadvantage.
	e.dice.face = 20
	ok := e.cast("vicious-mockery", 0, ogre)
	if e.hp(ogre) != "44" || !strings.Contains(ok.Results[0].Outcome, "succeeds on the Wisdom save") || strings.Contains(ok.Results[0].Outcome, "Disadvantage") {
		t.Fatalf("success: %+v hp=%s", ok, e.hp(ogre))
	}
}

func TestIntegrationBardViciousMockeryGivesDisadvantageUntilItsTurnEnds(t *testing.T) {
	e := newBardEnv(t, "Vicious Mockery encounter", bardOptions{level: 5, charisma: 16}, "vicious-mockery")
	rival := startWaveEncounter(t, e, false)
	e.cast("vicious-mockery", 0, rival)
	if got := e.encounter().Mocked; len(got) != 1 || got[0] != rival {
		t.Fatalf("mocked: %v", e.encounter().Mocked)
	}
	// The rival's turn follows: its attack roll has Disadvantage, and the
	// Disadvantage is gone with it.
	turn := e.endTurnWith(3)
	if got := e.encounter().Mocked; len(got) != 0 {
		t.Fatalf("still mocked: %v", got)
	}
	if !strings.Contains(e.encode(turn), "Vicious Mockery") {
		t.Fatalf("the rival's attack didn't show the Disadvantage: %s", e.encode(turn))
	}
}
