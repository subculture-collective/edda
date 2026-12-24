//go:build integration

package handlers_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// newPotionTable is the original level 1 Fighter (Strength 16) outside a fight.
func newPotionTable(t *testing.T) *featureTable {
	t.Helper()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,shield}','false'),'{srd521,species}','{"id":"human"}') WHERE id=$1`, f.actor)
	f.exec(`UPDATE player_characters SET stats=stats||'{"srd521_size":"medium"}' WHERE id=$1`, f.actor)
	return f
}

// newPotionFight is that Fighter on their first turn 5 feet from a Wolf (AC 12)
// with 100 Hit Points.
func newPotionFight(t *testing.T) *featureTable {
	t.Helper()
	f := newPotionTable(t)
	f.monkWolfFoe(5)
	f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	return f
}

// potion gives the actor one potion or oil.
func (f *featureTable) potion(family, variant string) uuid.UUID {
	f.t.Helper()
	properties := boughtMagic(family, variant, "")
	item, ok := srd521.ReadMagicItem([]byte(properties))
	if !ok {
		f.t.Fatalf("no such potion: %s", properties)
	}
	return f.magic(item.Name, "consumable", "uncommon", properties)
}

func (f *featureTable) drinks(potion uuid.UUID, faces ...int) srd521.ItemReceipt {
	f.t.Helper()
	return receiptAs[srd521.ItemReceipt](f.t, f.act(srd521.ItemUse, potion.String(), uuid.Nil, faces...))
}

func (f *featureTable) owned(item uuid.UUID) bool {
	f.t.Helper()
	return f.number(`SELECT COUNT(*) FROM items WHERE id=$1 AND quantity>0`, item) == 1
}

// livePotions is how many potion effects are saved on the actor.
func (f *featureTable) livePotions() int {
	f.t.Helper()
	return f.number(`SELECT COALESCE(jsonb_array_length(stats->'srd521_potions'),0) FROM player_characters WHERE id=$1`, f.actor)
}

func use(item uuid.UUID) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.ItemUse, EntryID: item.String()}
}

var potionStages = [][2]string{{"items", "UPDATE"}, {"player_characters", "UPDATE"}, {"turn_attempts", "INSERT"}, {"session_logs", "INSERT"}, {"campaigns", "UPDATE"}}

// #2357 I31: a Potion of Giant Strength is drunk with a Bonus Action, sets
// Strength for an hour of the campaign clock and is used up.
func TestIntegrationPotionOfGiantStrength(t *testing.T) {
	f := newPotionTable(t)
	own := f.sheet().Abilities["strength"].Score
	fire, hill := f.potion(srd521.PotionOfGiantStrengthID, "fire"), f.potion(srd521.PotionOfGiantStrengthID, "hill")
	p := f.previewIntent(use(fire))
	if len(p.Costs) != 2 || p.Costs[0].ResourceID != "bonus-action" || p.Options[0] != "Drink the Potion of Fire Giant Strength: you get a Strength of 25 for 1 hour, unless your own is as high. It is used up." {
		t.Fatalf("preview: %+v", p)
	}
	r := f.itemOnce(srd521.ItemUse, fire.String(), nil, potionStages...)
	if !strings.Contains(r.Reason, "drinks the Potion of Fire Giant Strength and gets a Strength of 25") || f.owned(fire) || f.sheet().Abilities["strength"].Score != 25 {
		t.Fatalf("drunk: %+v, Strength %d", r, f.sheet().Abilities["strength"].Score)
	}
	f.refused(use(hill), "Your Strength is already 25")
	f.advance(0, 59)
	if s := f.sheet(); s.Abilities["strength"].Score != 25 {
		t.Fatalf("after 59 minutes: %d", s.Abilities["strength"].Score)
	}
	f.advance(0, 1)
	if s := f.sheet(); s.Abilities["strength"].Score != own || f.livePotions() != 0 {
		t.Fatalf("after an hour: %d, %d live", s.Abilities["strength"].Score, f.livePotions())
	}
	if f.drinks(hill); f.sheet().Abilities["strength"].Score != 21 {
		t.Fatalf("the hill giant's: %d", f.sheet().Abilities["strength"].Score)
	}
}

// #2357 I31, I32: the potions with an effect of their own on the sheet. Each
// ends with its time, and the same one drunk again starts over.
func TestIntegrationPotionsOnTheClock(t *testing.T) {
	f := newPotionTable(t)
	resists := func() (types []string) {
		for _, r := range f.sheet().Resistances {
			types = append(types, r.DamageType)
		}
		return types
	}
	// The d10 names the damage type.
	if r := f.drinks(f.potion(srd521.PotionOfResistanceID, "standard"), 3); !strings.Contains(r.Reason, "gets Resistance to Fire damage for 1 hour") || !slices.Equal(resists(), []string{"fire"}) {
		t.Fatalf("Resistance: %s %v", r.Reason, resists())
	}
	f.advance(0, 30)
	if f.drinks(f.potion(srd521.PotionOfResistanceID, "standard"), 3); f.livePotions() != 1 {
		t.Fatalf("drunk again: %d live", f.livePotions())
	}
	f.advance(0, 59)
	if !slices.Equal(resists(), []string{"fire"}) {
		t.Fatalf("the second potion: %v", resists())
	}
	if f.drinks(f.potion(srd521.PotionOfInvulnerabilityID, "standard")); len(f.sheet().Resistances) != 14 {
		t.Fatalf("Invulnerability: %v", resists())
	}
	if f.advance(0, 1); len(resists()) != 0 || f.livePotions() != 0 {
		t.Fatalf("a minute later: %v", resists())
	}

	if f.drinks(f.potion(srd521.PotionOfClimbingID, "standard")); !slices.ContainsFunc(f.sheet().Capabilities, func(c srd521.Capability) bool { return c.ID == "potion:potion-of-climbing" }) {
		t.Fatalf("Climbing: %+v", f.sheet().Capabilities)
	}
	if r := f.drinks(f.potion(srd521.PotionOfWaterBreathingID, "standard")); !strings.Contains(r.Reason, "can breathe underwater for 24 hours") || !strings.Contains(f.characterBody(), "Water Breathing") {
		t.Fatalf("Water Breathing: %s", r.Reason)
	}
	if r := f.drinks(f.potion(srd521.PotionOfDiminutionID, "standard"), 1); !strings.Contains(r.Reason, "Reduce for 1 hour, with no Concentration") || !strings.Contains(f.characterBody(), "Reduce") {
		t.Fatalf("Diminution: %s", r.Reason)
	}
}

// A Potion of Heroism's Temporary Hit Points and Bless both last an hour.
func TestIntegrationPotionOfHeroism(t *testing.T) {
	f := newPotionFight(t)
	r := f.drinks(f.potion(srd521.PotionOfHeroismID, "standard"))
	if f.tempHP() != 10 || !strings.Contains(r.Reason, "under the effect of Bless for 1 hour") {
		t.Fatalf("drunk: %s, %d Temporary Hit Points", r.Reason, f.tempHP())
	}
	if f.encounter().Budget.BonusAction {
		t.Fatalf("the Bonus Action is left: %+v", f.encounter().Budget)
	}
	// 8 on the d20 and 3 on Bless's d4 make 16 with the Fighter's +5.
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(attackIntent(f.weapon)), f.target), 6, 3, 4))
	if hit.Outcome != "hit" || hit.Total != 14 {
		t.Fatalf("blessed attack: %+v", hit)
	}
	f.advance(1, 0)
	if f.tempHP() != 0 || f.livePotions() != 0 {
		t.Fatalf("an hour later: %d Temporary Hit Points, %d live", f.tempHP(), f.livePotions())
	}
}

// Other Temporary Hit Points stay when the potion ends.
func TestIntegrationPotionOfHeroismKeepsOtherTemporaryHitPoints(t *testing.T) {
	f := newPotionTable(t)
	f.exec(`UPDATE player_characters SET stats=stats||'{"srd521_temp_hp":{"amount":12,"source":"srd-5.2.1:content/test/aid"}}' WHERE id=$1`, f.actor)
	if r := f.drinks(f.potion(srd521.PotionOfHeroismID, "standard")); f.tempHP() != 12 {
		t.Fatalf("drunk: %s, %d", r.Reason, f.tempHP())
	}
	if f.advance(1, 0); f.tempHP() != 12 || f.number(`SELECT (stats ? 'srd521_temp_hp_offer')::int FROM player_characters WHERE id=$1`, f.actor) != 0 {
		t.Fatalf("an hour later: %d", f.tempHP())
	}
}

// #2357 I31: a Potion of Speed hastes for a minute in a fight and leaves no
// lethargy.
func TestIntegrationPotionOfSpeed(t *testing.T) {
	f := newPotionTable(t)
	potion := f.potion(srd521.PotionOfSpeedID, "standard")
	f.refused(use(potion), "during one")

	f = newPotionFight(t)
	ac := f.armorClass()
	potion, second := f.potion(srd521.PotionOfSpeedID, "standard"), f.potion(srd521.PotionOfSpeedID, "standard")
	r := f.itemOnce(srd521.ItemUse, potion.String(), nil, itemStages...)
	e := f.encounter()
	if !strings.Contains(r.Reason, "no lethargy afterwards") || !e.Hasted(f.actor) || e.Budget.Movement != 60 || f.owned(potion) {
		t.Fatalf("hasted: %s %+v", r.Reason, e.Budget)
	}
	// The Wolf's bite (+4) hits the Fighter's own Armor Class and misses 2 more.
	bite := payloadOf(t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), ac-3))
	if len(bite.NPC) != 1 || bite.NPC[0].Total != ac+1 || bite.NPC[0].Outcome != "miss" {
		t.Fatalf("the bite against %d: %+v", ac+2, bite.NPC)
	}
	f.refused(use(second), "already hasted")
	for range 9 {
		f.passTurn(1)
	}
	e = f.encounter()
	if e.Hasted(f.actor) || e.Lethargic(f.actor) || e.Budget.Movement != 30 {
		t.Fatalf("a minute later: hasted %v, lethargic %v, %+v", e.Hasted(f.actor), e.Lethargic(f.actor), e.Budget)
	}
}

// #2357 I32: a Potion of Invisibility hides its drinker until they attack.
func TestIntegrationPotionOfInvisibility(t *testing.T) {
	f := newPotionFight(t)
	f.drinks(f.potion(srd521.PotionOfInvisibilityID, "standard"))
	bite := payloadOf(t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 1, 1))
	if len(bite.NPC) != 1 || !slices.Contains(bite.NPC[0].Disadvantage, srd521.TargetInvisible) {
		t.Fatalf("the Wolf's bite: %+v", bite.NPC)
	}
	// The attack has Advantage and ends it.
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(attackIntent(f.weapon)), f.target), 2, 15, 4))
	if hit.Outcome != "hit" || f.livePotions() != 0 {
		t.Fatalf("the attack: %+v, %d live", hit, f.livePotions())
	}
	bite = payloadOf(t, f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), 1))
	if slices.Contains(bite.NPC[0].Disadvantage, srd521.TargetInvisible) {
		t.Fatalf("still hidden: %+v", bite.NPC)
	}
}

// #2357 I32: Growth adds 1d4 to the drinker's weapon hits.
func TestIntegrationPotionOfGrowth(t *testing.T) {
	f := newPotionFight(t)
	if r := f.drinks(f.potion(srd521.PotionOfGrowthID, "standard")); !strings.Contains(r.Reason, "Enlarge for 10 minutes") {
		t.Fatalf("drunk: %s", r.Reason)
	}
	f.roll(f.request(f.previewIntent(attackIntent(f.weapon)), f.target), 15, 4, 2)
	if wolfHP(f) != 100-4-3-2 {
		t.Fatalf("an enlarged hit leaves %d", wolfHP(f))
	}
}

// #2357 I32: a Potion of Flying gives a Fly Speed equal to the drinker's Speed.
// Its end drops a creature ruled to be in the air.
func TestIntegrationPotionOfFlying(t *testing.T) {
	f := newPotionTable(t)
	f.drinks(f.potion(srd521.PotionOfFlyingID, "standard"))
	if s := f.sheet(); s.FlySpeed != 30 {
		t.Fatalf("Fly Speed %d", s.FlySpeed)
	}
	no, yes, height := false, true, 30
	landing, err := f.featureEngine().DeclareFall(t.Context(), f.campaign, testUserID, f.actor, game.DeclaredFall{Landing: srd521.FallSolid, Flying: &yes, OntoCreature: &no, FallPrevention: &no, HeightFeet: &height})
	f.must(err)
	falling := func() int {
		return f.number(`SELECT (stats#>>'{srd521_fall,id}'=$2)::int FROM (SELECT COALESCE(stats,'{}')||CASE WHEN stats ? 'srd521_fall' THEN '{}' ELSE '{"srd521_fall":{"id":""}}'::jsonb END AS stats FROM player_characters WHERE id=$1) s`, f.actor, landing.ID)
	}
	if f.advance(0, 59); falling() != 0 {
		t.Fatal("fell while the potion worked")
	}
	if f.advance(0, 1); falling() != 1 || f.sheet().FlySpeed != 0 {
		t.Fatalf("the potion's end: falling %d, Fly Speed %d", falling(), f.sheet().FlySpeed)
	}
}

// #2357 I31: a Potion of Vitality and an Elixir of Health end conditions, and
// each Hit Point Die spent within a day of the first gives its maximum.
func TestIntegrationPotionsThatCure(t *testing.T) {
	f := newPotionTable(t)
	ill := func() {
		t.Helper()
		f.exec(`UPDATE player_characters SET hp=1,stats=stats||$2::jsonb WHERE id=$1`, f.actor, encodeJSON(t, map[string]any{
			"srd521_conditions": map[string]any{"instances": []srd521.ConditionInstance{
				{ID: "a", Condition: srd521.ConditionPoisoned, Source: "srd-5.2.1:content/test/fumes"},
				{ID: "b", Condition: srd521.ConditionBlinded, Source: "srd-5.2.1:content/test/fumes"},
			}},
			"srd521_exhaustion": srd521.Exhaustion{Levels: []srd521.ExhaustionLevel{{ID: "x", Source: "srd-5.2.1:content/test/heat"}, {ID: "y", Source: "srd-5.2.1:content/test/heat"}}},
		}))
	}
	ill()
	r := f.itemOnce(srd521.ItemUse, f.potion(srd521.PotionOfVitalityID, "standard").String(), nil, potionStages...)
	s := f.sheet()
	if !strings.Contains(r.Reason, "is cured of 2 Exhaustion, Poisoned") || s.Exhaustion != 0 || f.sheetHas(srd521.ConditionPoisoned) || !f.sheetHas(srd521.ConditionBlinded) {
		t.Fatalf("Vitality: %s, Exhaustion %d", r.Reason, s.Exhaustion)
	}

	ill()
	r = f.itemOnce(srd521.ItemUse, f.potion(srd521.ElixirOfHealthID, "standard").String(), nil, potionStages...)
	if !strings.Contains(r.Reason, "is cured of ") || f.sheetHas(srd521.ConditionPoisoned) || f.sheetHas(srd521.ConditionBlinded) || f.sheet().Exhaustion != 2 {
		t.Fatalf("the Elixir: %s", r.Reason)
	}
	if r := f.drinks(f.potion(srd521.ElixirOfHealthID, "standard")); !strings.Contains(r.Reason, "had nothing for it to cure") {
		t.Fatalf("nothing to cure: %s", r.Reason)
	}
}

// A Hit Point Die spent under a Potion of Vitality isn't rolled: a Rogue's d8
// gives 8, and Constitution.
func TestIntegrationPotionOfVitalityHitDice(t *testing.T) {
	f := newThiefTable(t, 5, false)
	f.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, f.actor)
	constitution := f.sheet().Abilities["constitution"].Modifier.Value
	f.drinks(f.potion(srd521.PotionOfVitalityID, "standard"))
	f.act(srd521.ShortRest, srd521.HitDiceEntry(2), uuid.Nil)
	if got := f.number(`SELECT hp FROM player_characters WHERE id=$1`, f.actor); got != 1+2*(8+constitution) {
		t.Fatalf("%d Hit Points after two dice", got)
	}
}

func (f *featureTable) sheetHas(condition string) bool {
	f.t.Helper()
	var stats []byte
	f.must(testPool.QueryRow(f.t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
	conditions, err := srd521.DecodeConditions(stats)
	f.must(err)
	return conditions.Has(condition)
}

// #2357 I33: an Oil of Sharpness takes a minute and turns one nonmagical weapon
// that cuts or pierces into a +3 weapon for good.
func TestIntegrationOilOfSharpness(t *testing.T) {
	f := newPotionTable(t)
	oil := f.potion(srd521.OilOfSharpnessID, "standard")
	f.item("Grandfather's Mace", `{"srd521_id":"mace"}`, false)
	spear := f.item("Spear", `{"srd521_id":"spear"}`, false)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(use(oil))
	if !p.Available || len(p.Targets) != 2 || !slices.ContainsFunc(p.Targets, func(o game.ActionTarget) bool { return o.ID == spear }) || p.Costs[0].ResourceID != "campaign-minute" || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	start, was := f.clock(), f.previewIntent(attackIntent(f.weapon))
	if _, err := f.featureEngine().ConfirmAction(t.Context(), f.campaign, f.request(p, uuid.Nil)); err == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("no weapon chosen: %v", err)
	}
	request := f.request(p, f.weapon)
	f.rollsBack(request, nil, [2]string{"items", "UPDATE"}, [2]string{"items", "UPDATE"}, [2]string{"campaign_time", "INSERT"}, [2]string{"session_logs", "INSERT"})
	request, result := f.races(request)
	f.replays(request, result)
	r := receiptAs[srd521.ItemReceipt](t, result)
	if !strings.Contains(r.Reason, "it is now a +3 weapon") || f.clock() != start+60 || f.owned(oil) {
		t.Fatalf("coated: %+v at %d", r, f.clock())
	}
	if n := f.number(`SELECT COUNT(*) FROM items WHERE id=$1 AND name LIKE '+3 %' AND equipped`, f.weapon); n != 1 {
		t.Fatal("the weapon keeps its old name")
	}
	f.monkWolfFoe(5)
	f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
	if now := f.previewIntent(attackIntent(f.weapon)); now.Modifier.Value != was.Modifier.Value+3 {
		t.Fatalf("attack %+v, was %+v", now.Modifier, was.Modifier)
	}
	f.refused(use(f.potion(srd521.OilOfSharpnessID, "standard")), "encounter")
}

// #2357 I33: an Oil of Slipperiness takes 10 minutes and gives Freedom of
// Movement for 8 hours, with no Concentration.
func TestIntegrationOilOfSlipperiness(t *testing.T) {
	f := newPotionTable(t)
	start := f.clock()
	r := f.itemOnce(srd521.ItemUse, f.potion(srd521.OilOfSlipperinessID, "standard").String(), nil, potionStages...)
	free := func() bool {
		var stats []byte
		f.must(testPool.QueryRow(t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stats))
		effect, err := srd521.DecodeFreedomOfMovement(stats)
		f.must(err)
		return effect != nil && effect.StartedAt <= f.clock() && f.clock() < effect.ExpiresAt
	}
	if !strings.Contains(r.Reason, "Freedom of Movement for 8 hours") || f.clock() != start+600 || !free() {
		t.Fatalf("applied: %+v at %d", r, f.clock())
	}
	if f.advance(7, 59); !free() {
		t.Fatal("it ended early")
	}
	if f.advance(0, 1); free() {
		t.Fatal("it lasts too long")
	}
}
