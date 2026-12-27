//go:build integration

package handlers_test

import (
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

// entitlePaladinCasting gives the fixture the Paladin cast entitlement.
func (f *featureTable) entitlePaladinCasting(spells ...string) {
	f.t.Helper()
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "prepared": false, "shield_prepared": false, "slots": 0, "spell_cohort": map[string]any{"profile": srd521.PaladinCastProfile, "isolated_entitlement": true, "spells": spells, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(f.t, casting))
}

// #855: a Paladin casts through the same preview and confirmation path with
// Charisma and its half caster slots.
func TestIntegrationPaladinCastsThroughTheCohortPath(t *testing.T) {
	// Level 5, Charisma 16 (+3): slots 4 and 2. Find Steed is always
	// prepared beside the three chosen spells.
	f := newResourceTable(t, "paladin", 5, 16)
	f.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, f.actor)
	f.entitlePaladinCasting(srd521.CureWoundsSpell, srd521.DetectMagicID, srd521.AidSpell)
	sheet := f.sheet()
	if sheet.Spellcasting == nil || sheet.Spellcasting.Ability != "charisma" || len(sheet.Spellcasting.Spells) != 5 || sheet.Proficiency.Value != 3 { // three prepared, and the always-prepared Divine Smite and Find Steed
		t.Fatalf("sheet: %+v", sheet.Spellcasting)
	}
	if got := f.resources(sheet); got["spell-slot-1"] != "4/4" || got["spell-slot-2"] != "2/2" {
		t.Fatalf("slots %v", got)
	}

	before := campaignSnapshot(t, f.campaign)
	p := f.cast(srd521.CureWoundsSpell, 1)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-1", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.RevivifySpell, SlotLevel: 3}, "not available")
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.CureWoundsSpell + ":" + srd521.CohortSignature, SlotLevel: 3}, "no free casting")
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.AidSpell, SlotLevel: 3}, "slot")
	request := f.request(p, f.actor)
	f.rollsBack(request, []int{4, 4}, actionStages...)
	request, result := f.races(request, 4, 4)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	// 2d8 showing 4 and 4, plus the Charisma modifier 3 (Wisdom 12 would add 1).
	if receipt.SlotLevel != 1 || receipt.SlotsBefore != 6 || receipt.SlotsAfter != 5 || receipt.Total != 4+4+3 || !slices.Equal(f.ledger().SlotsSpent, []int{1}) {
		t.Fatalf("receipt: %+v ledger %+v", receipt, f.ledger())
	}
	f.replays(request, result)

	// A prepared Ritual spends no slot and takes 10 minutes longer.
	clock := f.clock()
	ritual := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.DetectMagicID+":"+srd521.CohortRitual, 0), f.actor)))
	if ritual.SlotLevel != 0 || ritual.TimeAfter != clock+606 || !slices.Equal(f.ledger().SlotsSpent, []int{1}) || f.sheet().Concentration == nil {
		t.Fatalf("ritual: %+v", ritual)
	}
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DetectMagicID + ":" + srd521.CohortRitual, SlotLevel: 1}, "spends no slot")

	// #906: with a class slot it is an ordinary Magic action cast. An unprepared
	// Ritual and a spell without the Ritual tag cannot be cast as a Ritual.
	slotted := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.DetectMagicID, 1), f.actor)))
	if slotted.SlotLevel != 1 || slotted.TimeAfter != slotted.TimeBefore || !slices.Equal(f.ledger().SlotsSpent, []int{2}) {
		t.Fatalf("class slot cast: %+v ledger %+v", slotted, f.ledger())
	}
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.CureWoundsSpell + ":" + srd521.CohortRitual}, "")
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DetectPoisonSpell + ":" + srd521.CohortRitual}, "not available")
}

func TestIntegrationPaladinCannotCastWithoutTheEntitlement(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.CureWoundsSpell, SlotLevel: 1}, "")
	// A Sorcerer's profile gives a Paladin nothing.
	casting := map[string]any{"verbal": true, "somatic": true, "focus": true, "spell_cohort": map[string]any{"profile": srd521.ArcaneCastProfile, "isolated_entitlement": true, "spells": []string{srd521.CureWoundsSpell}, "slots": []int{0, 0, 0, 0, 0, 0, 0, 0, 0}}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, casting))
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.CureWoundsSpell, SlotLevel: 1}, "")
}

const restoringConditions = `{"instances":[{"id":"b1","condition":"blinded","source":"srd-5.2.1:content/spells/color-spray"},{"id":"b2","condition":"blinded","source":"srd-5.2.1:content/spells/blindness-deafness"},{"id":"c1","condition":"charmed","source":"srd-5.2.1:content/spells/charm-person","creator":"00000000-0000-4000-8000-000000000001"},{"id":"r1","condition":"restrained","source":"srd-5.2.1:content/spells/web"},{"id":"p1","condition":"poisoned","source":"srd-5.2.1:content/spells/ray-of-sickness"}]}`

// #874: Restoring Touch ends two conditions for 5 pool points each, in one
// atomic receipt, and the points heal nothing.
func TestIntegrationRestoringTouchEndsNamedConditionsInOneReceipt(t *testing.T) {
	// Level 14: pool 70, 20 + 13 * 8 = 116 maximum Hit Points.
	f := newResourceTable(t, "paladin", 14, 10)
	f.exec(`UPDATE player_characters SET hp=100 WHERE id=$1`, f.actor)
	f.conditions(restoringConditions)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)

	f.refused(f.layOnHands("end:r1"), "only Blinded")
	f.refused(f.layOnHands("end:p1"), "only Blinded")
	f.refused(f.layOnHands("end:nope"), "only Blinded")
	f.refused(f.layOnHands("end:b1+end:b1"), "choose heal-N")
	f.refused(f.layOnHands("heal-17+end:b1"), "missing only")
	f.refused(f.layOnHands("restore:b1"), "choose heal-N")

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(f.layOnHands("heal-3+end:b1+end:c1"))
	options := strings.Join(p.Options, " ")
	if !p.Available || !strings.Contains(options, "spend 13 of 70 pool points (57 left), restoring 3 Hit Points (100 to 103)") || !strings.Contains(options, "Restoring Touch ends 2 chosen condition instance(s) for 5 points each") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	if !containsCost(p.Costs, srd521.FeatureLayOnHands, 13) {
		t.Fatalf("costs: %+v", p.Costs)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	laid := receiptAs[srd521.LayOnHandsReceipt](t, result)
	if laid.Healing != 3 || laid.Spent != 13 || laid.PoolAfter != 57 || laid.HPAfter != 103 || len(laid.RestoringEnded) != 2 || laid.RemovedPoison {
		t.Fatalf("receipt: %+v", laid)
	}
	ids := []string{}
	for _, i := range f.playerActor().Conditions.Instances {
		ids = append(ids, i.ID)
	}
	if f.hp() != 103 || f.poolSpent() != 13 || !slices.Equal(ids, []string{"b2", "r1", "p1"}) || !f.playerActor().Conditions.Has(srd521.ConditionBlinded) {
		t.Fatalf("saved state: hp %d spent %d conditions %v", f.hp(), f.poolSpent(), ids)
	}
	f.replays(request, result)
}

func TestIntegrationRestoringTouchNeedsPaladinLevelFourteen(t *testing.T) {
	f := newResourceTable(t, "paladin", 13, 10)
	f.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, f.actor)
	f.conditions(restoringConditions)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(f.layOnHands("end:b1"), "Restoring Touch needs Paladin level 14")
}

// #872: a Paladin of level 10 or more is immune to Frightened while not
// Incapacitated; an instance it already holds has no effect and is kept.
func TestIntegrationAuraOfCourageSuppressesFrightened(t *testing.T) {
	f := newResourceTable(t, "paladin", 10, 10)
	frightened := `{"instances":[{"id":"f1","condition":"frightened","source":"srd-5.2.1:content/spells/fear","creator":"00000000-0000-4000-8000-000000000001"}]}`
	f.conditions(frightened)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if !f.playerActor().Courage || !f.playerActor().Conditions.Has(srd521.ConditionFrightened) {
		t.Fatalf("actor: %+v", f.playerActor())
	}
	young := newResourceTable(t, "paladin", 9, 10)
	young.openFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	if young.playerActor().Courage {
		t.Fatal("level 9 has Aura of Courage")
	}
}

// #911: Divine Smite is a Bonus Action cast immediately after a hit the server
// saw. It reads the window the Unarmed Strike's hit opened, rolls 2d8 Radiant
// plus 1d8 for each slot level above 1, and closes the window.
func TestIntegrationDivineSmiteFollowsAHitImmediately(t *testing.T) {
	// Level 5, Charisma 16, Strength 16: slots 4 and 2, two attacks.
	f := newResourceTable(t, "paladin", 5, 16)
	f.entitlePaladinCasting(srd521.DivineSmiteSpell, srd521.DivineFavorSpell, srd521.CureWoundsSpell)
	f.wolfFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hp := func() int { return f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) }
	smite := func(slot int) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DivineSmiteSpell, SlotLevel: slot}
	}

	// No hit yet: nothing to smite.
	f.refused(smite(1), "needs a hit you made")
	if f.encounter().Actors[0].Smite != nil && f.playerActor().Smite != nil {
		t.Fatal("a window before any hit")
	}

	// A miss opens nothing.
	f.act(combat.EncounterUnarmed, "damage", f.target, 2)
	if f.playerActor().Smite != nil {
		t.Fatalf("a miss opened a window: %+v", f.playerActor().Smite)
	}
	f.refused(smite(1), "needs a hit you made")

	// The second attack of the action hits: the window opens on this creature.
	start := hp()
	hit := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage", f.target, 15))
	if hit.Attack.Outcome != "hit" || f.playerActor().Smite == nil || f.playerActor().Smite.TargetID != f.target {
		t.Fatalf("hit: %+v window %+v", hit.Attack, f.playerActor().Smite)
	}
	afterHit := hp()
	if afterHit != start-hit.Attack.Damage {
		t.Fatalf("hit damage: %d -> %d", start, afterHit)
	}

	before := campaignSnapshot(t, f.campaign)
	p := f.cast(srd521.DivineSmiteSpell, 2)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	f.refused(smite(3), "slot")
	request := f.request(p, f.target)
	f.rollsBack(request, []int{1, 1, 2}, actionStages[1:]...)
	request, result := f.races(request, 1, 1, 2)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	// A level 2 slot is 3d8 against a creature that is neither a Fiend nor an Undead.
	if receipt.SlotLevel != 2 || len(receipt.Dice) != 3 || receipt.Total != 4 || !slices.Equal(f.ledger().SlotsSpent, []int{0, 1}) {
		t.Fatalf("receipt: %+v ledger %+v", receipt, f.ledger())
	}
	if got := hp(); got != afterHit-4 || f.playerActor().Smite != nil || f.encounter().Budget.BonusAction {
		t.Fatalf("hp %d (was %d), window %+v, budget %+v", got, afterHit, f.playerActor().Smite, f.encounter().Budget)
	}
	f.replays(request, result)

	// The window is gone, and the Bonus Action is spent.
	f.refused(smite(1), "needs a hit you made")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.refused(smite(1), "needs a hit you made")
}

func TestIntegrationDivineSmiteWindowClosesOnAnythingElse(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.entitlePaladinCasting(srd521.DivineSmiteSpell, srd521.CureWoundsSpell)
	f.wolfFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	smite := game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DivineSmiteSpell, SlotLevel: 1}

	// A later attack ends the earlier window; its own miss opens none.
	f.act(combat.EncounterUnarmed, "damage", f.target, 15)
	f.act(combat.EncounterUnarmed, "damage", f.target, 2)
	f.refused(smite, "needs a hit you made")

	// A hit, then movement: the window is delayed and closes.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	f.act(combat.EncounterUnarmed, "damage", f.target, 15)
	if f.playerActor().Smite == nil {
		t.Fatal("no window after a hit")
	}
	// The step out of reach provokes the foe's Opportunity Attack (d20 1).
	f.act(combat.EncounterRetreat, "", uuid.Nil, 1)
	f.refused(smite, "needs a hit you made")
}

func TestIntegrationDivineSmiteNeedsItsOwnBonusAction(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.entitlePaladinCasting(srd521.DivineSmiteSpell, srd521.DivineFavorSpell)
	f.wolfFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterUnarmed, "damage", f.target, 15)
	// Divine Favor takes the Bonus Action and the turn's one slot, so the smite
	// has neither left.
	favor := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.cast(srd521.DivineFavorSpell, 1), f.actor)))
	if favor.SlotLevel != 1 {
		t.Fatalf("favor: %+v", favor)
	}
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DivineSmiteSpell, SlotLevel: 1}, "")
}

// Divine Smite is always prepared only from Paladin level 2, with Paladin's
// Smite.
func TestIntegrationDivineSmiteIsThePaladinsOnly(t *testing.T) {
	f := newResourceTable(t, "paladin", 1, 16)
	f.entitlePaladinCasting(srd521.CureWoundsSpell)
	f.wolfFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.act(combat.EncounterUnarmed, "damage", f.target, 15)
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DivineSmiteSpell, SlotLevel: 1}, "not available")
}

// #910: Divine Favor is a Bonus Action cast with no Concentration whose effect
// lasts one minute. It stays saved with the caster; weapon hits read it.
func TestIntegrationDivineFavorLastsAMinuteWithoutConcentration(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.entitlePaladinCasting(srd521.DivineFavorSpell, srd521.DetectMagicID)
	// Detect Magic's Concentration stays: Divine Favor needs none and takes none.
	f.roll(f.request(f.cast(srd521.DetectMagicID, 1), f.actor))
	if f.sheet().Concentration == nil {
		t.Fatal("no Concentration from Detect Magic")
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(srd521.DivineFavorSpell, 1)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.actor)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if receipt.SlotLevel != 1 || receipt.After == nil || receipt.After.Spell != srd521.DetectMagicID || len(receipt.Results) != 1 {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)
	var stored []byte
	f.must(testPool.QueryRow(f.t.Context(), `SELECT stats FROM player_characters WHERE id=$1`, f.actor).Scan(&stored))
	effect, err := srd521.DecodeDivineFavor(stored)
	now := f.clock()
	if err != nil || effect == nil || !effect.Live(now) || effect.ExpiresAt-effect.StartedAt != 60 {
		t.Fatalf("saved effect: %+v %v (now %d)", effect, err, now)
	}
	if f.sheet().Concentration == nil || f.sheet().Concentration.Spell != srd521.DetectMagicID {
		t.Fatal("Divine Favor changed the Concentration")
	}
	// A weapon hit gets the extra damage; an Unarmed Strike does not.
	if !srd521.DivineFavorApplies(effect, now, srd521.StrikeMeleeWeapon, "hit") || srd521.DivineFavorApplies(effect, now, srd521.StrikeUnarmed, "hit") || srd521.DivineFavorApplies(effect, effect.ExpiresAt, srd521.StrikeMeleeWeapon, "hit") {
		t.Fatal("Divine Favor applies to the wrong hits")
	}
}

// #872: a character Paladin of level 10 or more is immune to a new Frightened
// instance in an encounter while it is not Incapacitated.
func TestIntegrationAuraOfCourageRefusesNewFrightened(t *testing.T) {
	apply := func(f *featureTable, instance srd521.ConditionInstance) *srd521.ConditionInstanceReceipt {
		var receipt *srd521.ConditionInstanceReceipt
		f.trusted(func(tx pgx.Tx, encounter *combat.Encounter) error {
			var err error
			receipt, err = engine.ApplyConditionInstance(t.Context(), tx, f.campaign, f.actor, encounter, instance, f.faces)
			return err
		})
		return receipt
	}
	fear := srd521.ConditionInstance{ID: "fear", Condition: srd521.ConditionFrightened, Source: "srd-5.2.1:content/spells/fear", Creator: "00000000-0000-4000-8000-000000000001"}
	f := newResourceTable(t, "paladin", 10, 10)
	f.openFoe()
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if r := apply(f, fear); r.Applied || f.playerActor().Conditions.Has(srd521.ConditionFrightened) {
		t.Fatalf("a Paladin in its aura was Frightened: %+v", r)
	}
	// Another condition is not blocked, and an Incapacitated Paladin's aura is inactive.
	if r := apply(f, srd521.ConditionInstance{ID: "poison", Condition: srd521.ConditionPoisoned, Source: "srd-5.2.1:content/spells/ray-of-sickness"}); !r.Applied {
		t.Fatalf("Poisoned refused: %+v", r)
	}
	young := newResourceTable(t, "paladin", 9, 10)
	young.openFoe()
	young.act(combat.EncounterStart, "", young.target, 18, 1)
	if r := apply(young, fear); !r.Applied {
		t.Fatalf("level 9 was immune: %+v", r)
	}
	if f.suffers(fear.Condition, fear.Source) || !f.suffers(srd521.ConditionCharmed, fear.Source) || !young.suffers(fear.Condition, fear.Source) {
		t.Fatal("Aura of Courage outside a fight")
	}
}

// #911: a melee weapon hit on the Paladin's own turn opens the same Divine
// Smite window as an Unarmed Strike hit.
func TestIntegrationDivineSmiteFollowsAMeleeWeaponHit(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.entitlePaladinCasting(srd521.DivineSmiteSpell)
	f.wolfFoe()
	longsword := f.equip("longsword", "Longsword")
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.DivineSmiteSpell, SlotLevel: 1}, "needs a hit you made")
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, longsword.String(), f.target, 15, 4))
	if hit.Outcome != "hit" || f.playerActor().Smite == nil || f.playerActor().Smite.Kind != srd521.StrikeMeleeWeapon || f.playerActor().Smite.TargetID != f.target {
		t.Fatalf("hit %+v window %+v", hit, f.playerActor().Smite)
	}
	if p := f.cast(srd521.DivineSmiteSpell, 1); !p.Available {
		t.Fatalf("smite after a weapon hit: %+v", p)
	}
}
