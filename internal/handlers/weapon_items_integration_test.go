//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// hasBlade gives the actor a named magic weapon to hold as the only equipped
// item, attuned to it or not.
func (f *featureTable) hasBlade(family, base string, attuned bool) uuid.UUID {
	f.t.Helper()
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	record := map[string]any{"srd521_item": itemVariant(family, "standard"), "srd521_base": itemVariant(base, "standard"), srd521.ItemAttunedKey: attuned}
	raw, err := json.Marshal(record)
	f.must(err)
	item, ok := srd521.ReadMagicItem(raw)
	if !ok {
		f.t.Fatalf("no such weapon: %s", raw)
	}
	id := f.magic(item.Name, "weapon", "rare", string(raw))
	f.exec(`UPDATE items SET equipped=true WHERE id=$1`, id)
	return id
}

// newBladeTable is the original level 1 Fighter (Strength 16, Proficiency Bonus
// 2) attuned to a named magic weapon, on their first turn 5 feet from one roster
// foe, or the Wolf (AC 12, Constitution +1) when slug is "", with hp Hit Points.
func newBladeTable(t *testing.T, family, base, slug string, hp int) (*featureTable, uuid.UUID) {
	t.Helper()
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,shield}','false') WHERE id=$1`, f.actor)
	if slug == "" {
		f.monkWolfFoe(5)
	} else {
		f.rosterFoe(slug)
	}
	f.exec(`UPDATE npcs SET hp=$2 WHERE id=$1`, f.target, hp)
	blade := f.hasBlade(family, base, true)
	f.act(combat.EncounterStart, blade.String(), f.target, 18, 1)
	return f, blade
}

func (f *featureTable) tempHP() int {
	f.t.Helper()
	return f.number(`SELECT COALESCE((stats#>>'{srd521_temp_hp,amount}')::int,0) FROM player_characters WHERE id=$1`, f.actor)
}

// strikes attacks the target with the blade.
func (f *featureTable) strikes(blade uuid.UUID, faces ...int) (srd521.AttackReceipt, *engine.TurnResult) {
	f.t.Helper()
	result := f.roll(f.request(f.previewIntent(attackIntent(blade)), f.target), faces...)
	return receiptAs[srd521.AttackReceipt](f.t, result), result
}

// #2357 I20: a Vicious weapon's extra damage is its own part of the hit, is
// saved with it once, and needs no attunement.
func TestIntegrationViciousWeapon(t *testing.T) {
	f, blade := newBladeTable(t, srd521.ViciousWeaponID, "longsword", "", 100)
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(attackIntent(blade))
	if !p.Available || p.Modifier.Value != 5 || !strings.Contains(strings.Join(p.Options, " "), "Vicious Longsword: 2d6 extra damage on a hit.") || !slices.Contains(p.SourceIDs, "srd-5.2.1:content/items/vicious-weapon") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 4, 3, 5}, actionStages[1:]...)
	request, result := f.races(request, 15, 4, 3, 5)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	if w := hit.WeaponItem; hit.Damage != 7 || w == nil || w.Extra == nil || w.Extra.Taken != 8 || w.Extra.DamageType != "slashing" || w.Twenty != nil || wolfHP(f) != 85 || !strings.Contains(result.Narrative, "Vicious Longsword adds 8 (3 + 5) slashing damage; it takes 8.") {
		t.Fatalf("hit: %+v %+v hp %d %s", hit, w, wolfHP(f), result.Narrative)
	}
	f.replays(request, result)

	// A miss adds nothing.
	f.passTurn(1)
	if miss, _ := f.strikes(blade, 2); miss.Outcome != "miss" || miss.WeaponItem.Extra != nil || wolfHP(f) != 85 {
		t.Fatalf("miss: %+v", miss)
	}
}

// A weapon that needs attunement is an ordinary one for anyone else.
func TestIntegrationNamedWeaponNeedsAttunement(t *testing.T) {
	f, blade := newBladeTable(t, srd521.FrostBrandID, "longsword", "", 100)
	if r := f.sheet().Resistances; len(r) != 1 || r[0].DamageType != "fire" {
		t.Fatalf("held: %+v", r)
	}
	if hit, _ := f.strikes(blade, 15, 4, 6); hit.Damage != 7 || hit.WeaponItem == nil || hit.WeaponItem.Extra.DamageType != "cold" || wolfHP(f) != 87 {
		t.Fatalf("attuned: %+v hp %d", hit, wolfHP(f))
	}
	// Putting it away ends the Resistance.
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, blade)
	if r := f.sheet().Resistances; len(r) != 0 {
		t.Fatalf("stowed: %+v", r)
	}
	f.passTurn(1)
	loose := f.hasBlade(srd521.FrostBrandID, "longsword", false)
	p := f.previewIntent(attackIntent(loose))
	if !p.Available || p.Modifier.Value != 5 || !strings.Contains(strings.Join(p.Options, " "), "you aren't attuned to it") {
		t.Fatalf("preview: %+v", p)
	}
	if hit, _ := f.strikes(loose, 15, 4); hit.Damage != 7 || hit.WeaponItem != nil || wolfHP(f) != 80 {
		t.Fatalf("not attuned: %+v hp %d", hit, wolfHP(f))
	}
}

// #2357 I19: a Dragon Slayer against a Dragon, and a Giant Slayer against what
// Nystul's Magic Aura makes magic take for a Giant.
func TestIntegrationSlayers(t *testing.T) {
	f, blade := newBladeTable(t, srd521.DragonSlayerID, "longsword", srd521.FoePseudodragon, 60)
	hit, _ := f.strikes(blade, 15, 4, 1, 2, 3)
	if hit.Modifier.Value != 6 || hit.Damage != 8 || hit.WeaponItem.Extra == nil || hit.WeaponItem.Extra.Damage != 6 || wolfHP(f) != 60-14 {
		t.Fatalf("a Dragon: %+v %+v hp %d", hit, hit.WeaponItem, wolfHP(f))
	}

	f, blade = newBladeTable(t, srd521.GiantSlayerID, "longsword", "", 100)
	if hit, _ := f.strikes(blade, 15, 4); hit.WeaponItem.Extra != nil || wolfHP(f) != 92 || f.foe().Prone {
		t.Fatalf("a Beast: %+v hp %d", hit.WeaponItem, wolfHP(f))
	}
	f.passTurn(1)
	now := f.clock()
	f.exec(`UPDATE npcs SET properties=properties||jsonb_build_object($2::text,$3::jsonb) WHERE id=$1`, f.target, game.MagicAuraKey,
		encodeJSON(t, map[string]srd521.MagicAura{f.actor.String(): {MaskType: "giant", MaskOrder: 1, Cast: "mask", Mode: "mask", LastAt: now, Days: 1, ExpiresAt: now + srd521.MagicAuraSeconds}}))
	// 2d6 more, then the Wolf's Strength save (+2) of 3 fails against DC 15.
	hit, result := f.strikes(blade, 15, 4, 2, 2, 3)
	w := hit.WeaponItem
	if w.Extra == nil || w.Extra.Damage != 4 || w.Save == nil || w.Save.Success || w.Save.DC != 15 || w.Save.Total != 5 || !f.foe().Prone || wolfHP(f) != 92-12 || !strings.Contains(result.Narrative, "has the Prone condition") {
		t.Fatalf("a Giant: %+v %+v %s", w, w.Save, result.Narrative)
	}
	// A creature that already lies there makes no save.
	f.passTurn(1)
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			if e.Actors[i].ID == f.target {
				e.Actors[i].Prone = true
			}
		}
		return nil
	})
	if hit, _ := f.strikes(blade, 15, 14, 4, 2, 2); hit.WeaponItem.Save != nil {
		t.Fatalf("Prone already: %+v", hit.WeaponItem)
	}
}

// #2357 I20: a Mace of Disruption destroys an Undead it leaves with 25 Hit Points
// or fewer, or frightens it when it saves.
func TestIntegrationMaceOfDisruption(t *testing.T) {
	f, mace := newBladeTable(t, srd521.MaceOfDisruptionID, "mace", srd521.FoeGhoul, 60)
	// d6 2 + 3, 2d6 of 1 each: 53 are left, too many.
	if hit, _ := f.strikes(mace, 15, 2, 1, 1); hit.WeaponItem.Extra.DamageType != "radiant" || hit.WeaponItem.Save != nil || wolfHP(f) != 53 {
		t.Fatalf("above 25: %+v hp %d", hit.WeaponItem, wolfHP(f))
	}
	f.setFoeHP(f.target, 30)
	f.endTurnAnyway()
	// 23 are left; the Ghoul's Wisdom save (+0) of 15 succeeds.
	hit, result := f.strikes(mace, 15, 2, 1, 1, 15)
	if hit.WeaponItem.Save == nil || !hit.WeaponItem.Save.Success || hit.WeaponItem.Slain || wolfHP(f) != 23 || !f.foe().Conditions.Has(srd521.ConditionFrightened) || !strings.Contains(result.Narrative, "until the end of your next turn") {
		t.Fatalf("saved: %+v hp %d %+v", hit.WeaponItem, wolfHP(f), f.foe())
	}
	f.endTurnAnyway()
	if !f.foe().Conditions.Has(srd521.ConditionFrightened) {
		t.Fatal("the fear ended a turn early")
	}
	request := f.request(f.previewIntent(attackIntent(mace)), f.target)
	f.rollsBack(request, []int{15, 2, 1, 1, 5}, actionStages[1:]...)
	request, result = f.races(request, 15, 2, 1, 1, 5)
	hit = receiptAs[srd521.AttackReceipt](t, result)
	if !hit.WeaponItem.Slain || wolfHP(f) != 0 || f.number(`SELECT CASE WHEN alive THEN 1 ELSE 0 END FROM npcs WHERE id=$1`, f.target) != 0 || !strings.Contains(result.Narrative, "is destroyed") {
		t.Fatalf("destroyed: %+v hp %d %s", hit.WeaponItem, wolfHP(f), result.Narrative)
	}
	f.replays(request, result)
}

// #2357 I20: a Mace of Smiting's bonus is +3 against a Construct, and its 20 ends
// one it leaves with 25 Hit Points or fewer.
func TestIntegrationMaceOfSmiting(t *testing.T) {
	f, mace := newBladeTable(t, srd521.MaceOfSmitingID, "mace", srd521.FoeAnimatedArmor, 80)
	if hit, _ := f.strikes(mace, 15, 1); hit.Modifier.Value != 8 || hit.Damage != 7 || wolfHP(f) != 73 {
		t.Fatalf("hit: %+v hp %d", hit, wolfHP(f))
	}
	f.endTurnAnyway()
	// 2d6 of 1 each + 6 and 14 more leave 51.
	if hit, _ := f.strikes(mace, 20, 1, 1); hit.Damage != 8 || hit.WeaponItem.Twenty == nil || hit.WeaponItem.Twenty.Taken != 14 || hit.WeaponItem.Slain || wolfHP(f) != 51 {
		t.Fatalf("a 20: %+v hp %d", hit.WeaponItem, wolfHP(f))
	}
	f.setFoeHP(f.target, 45)
	f.endTurnAnyway()
	if hit, result := f.strikes(mace, 20, 1, 1); !hit.WeaponItem.Slain || wolfHP(f) != 0 || !strings.Contains(result.Narrative, "Mace of Smiting destroys") {
		t.Fatalf("destroyed: %+v hp %d %s", hit.WeaponItem, wolfHP(f), result.Narrative)
	}
}

// #2357 I21: a Nine Lives Stealer rolls its charges the first time they matter,
// spends one for each life it takes and takes none without one.
func TestIntegrationNineLivesStealer(t *testing.T) {
	f, blade := newBladeTable(t, srd521.NineLivesStealerID, "longsword", "", 120)
	// 120 Hit Points are too many.
	if hit, _ := f.strikes(blade, 20, 1, 1); hit.WeaponItem.Save != nil || f.itemHas(blade, srd521.ItemLivesKey) || wolfHP(f) != 113 {
		t.Fatalf("120 HP: %+v hp %d", hit.WeaponItem, wolfHP(f))
	}
	f.setFoeHP(f.target, 99)
	f.passTurn(1)
	// The charges are 1d8 + 1: 4 + 1. The Wolf's save of 14 + 1 succeeds.
	if hit, _ := f.strikes(blade, 20, 1, 1, 4, 14); hit.WeaponItem.Save == nil || !hit.WeaponItem.Save.Success || f.itemProperty(blade, srd521.ItemLivesKey) != "5" || wolfHP(f) != 92 {
		t.Fatalf("saved: %+v hp %d", hit.WeaponItem, wolfHP(f))
	}
	f.passTurn(1)
	request := f.request(f.previewIntent(attackIntent(blade)), f.target)
	f.rollsBack(request, []int{20, 1, 1, 13}, append(actionStages[1:], [2]string{"items", "UPDATE"})...)
	request, result := f.races(request, 20, 1, 1, 13)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	if !hit.WeaponItem.Slain || f.itemProperty(blade, srd521.ItemLivesKey) != "4" || wolfHP(f) != 0 || !strings.Contains(result.Narrative, "is slain. The weapon has 4 of its charges left.") {
		t.Fatalf("slain: %+v hp %d %s", hit.WeaponItem, wolfHP(f), result.Narrative)
	}
	f.replays(request, result)

	f, blade = newBladeTable(t, srd521.NineLivesStealerID, "longsword", "", 90)
	f.exec(`UPDATE items SET properties=properties||jsonb_build_object($2::text,0) WHERE id=$1`, blade, srd521.ItemLivesKey)
	if hit, result := f.strikes(blade, 20, 1, 1); hit.WeaponItem.Save != nil || wolfHP(f) != 83 || !strings.Contains(result.Narrative, "no charges left") {
		t.Fatalf("spent: %+v hp %d %s", hit.WeaponItem, wolfHP(f), result.Narrative)
	}
	// An Undead has no life to take.
	f, blade = newBladeTable(t, srd521.NineLivesStealerID, "longsword", srd521.FoeGhoul, 90)
	if hit, _ := f.strikes(blade, 20, 1, 1); hit.WeaponItem.Save != nil || f.itemHas(blade, srd521.ItemLivesKey) || wolfHP(f) != 83 {
		t.Fatalf("an Undead: %+v hp %d", hit.WeaponItem, wolfHP(f))
	}
}

// #2357 I22: a Sword of Life Stealing turns the damage taken into Temporary Hit
// Points.
func TestIntegrationSwordOfLifeStealing(t *testing.T) {
	f, blade := newBladeTable(t, srd521.SwordOfLifeStealing, "longsword", "", 100)
	hit, result := f.strikes(blade, 20, 1, 1)
	if hit.WeaponItem.Twenty == nil || hit.WeaponItem.Twenty.Taken != 15 || hit.WeaponItem.Twenty.DamageType != "necrotic" || wolfHP(f) != 100-5-15 || f.tempHP() != 15 {
		t.Fatalf("hit: %+v hp %d %s", hit.WeaponItem, wolfHP(f), result.Narrative)
	}
	f, blade = newBladeTable(t, srd521.SwordOfLifeStealing, "longsword", srd521.FoeGhoul, 100)
	if hit, _ := f.strikes(blade, 20, 1, 1); hit.WeaponItem.Twenty != nil || wolfHP(f) != 95 || f.tempHP() != 0 {
		t.Fatalf("an Undead: %+v", hit.WeaponItem)
	}
}

// #2357 I22: a Sword of Wounding's wound stops healing until the creature's save
// at the end of one of its turns.
func TestIntegrationSwordOfWounding(t *testing.T) {
	f, blade := newBladeTable(t, srd521.SwordOfWoundingID, "longsword", "", 100)
	// Weapon 7, 2d6 2 and 3, and the Constitution save (+1) of 5 fails.
	hit, _ := f.strikes(blade, 15, 4, 2, 3, 5)
	wounds := f.encounter().TurnEffectsOn(f.target)
	if hit.WeaponItem.Extra.DamageType != "necrotic" || hit.WeaponItem.Save == nil || hit.WeaponItem.Save.Success || wolfHP(f) != 88 || len(wounds) != 1 || wounds[0].Kind != combat.TurnEffectWound || !f.encounter().HealingBlocked(f.target) {
		t.Fatalf("wounded: %+v %+v", hit.WeaponItem, wounds)
	}
	// The Wolf misses (1), then repeats the save: 5 fails, and next turn 14
	// succeeds.
	turn := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 5)
	if !f.encounter().HealingBlocked(f.target) || !strings.Contains(turn.Narrative, "still can't regain Hit Points") {
		t.Fatalf("repeat: %s", turn.Narrative)
	}
	turn = f.act(combat.EncounterEndTurn, "", uuid.Nil, 1, 14)
	if f.encounter().HealingBlocked(f.target) || len(f.encounter().TurnEffectsOn(f.target)) != 0 || !strings.Contains(turn.Narrative, "can regain Hit Points again") {
		t.Fatalf("saved: %s", turn.Narrative)
	}
}

// #2357 I22: a Vorpal Sword's 20 kills what has a head to lose, and deals 30 more
// Slashing damage to an Undead.
func TestIntegrationVorpalSword(t *testing.T) {
	f, blade := newBladeTable(t, srd521.VorpalSwordID, "longsword", "", 100)
	if hit, _ := f.strikes(blade, 19, 4); hit.Modifier.Value != 8 || hit.Damage != 10 || hit.WeaponItem.Slain || wolfHP(f) != 90 {
		t.Fatalf("hit: %+v", hit)
	}
	f.passTurn(1)
	if hit, result := f.strikes(blade, 20, 1, 1); !hit.WeaponItem.Slain || wolfHP(f) != 0 || !strings.Contains(result.Narrative, "cuts off") {
		t.Fatalf("severed: %+v hp %d %s", hit.WeaponItem, wolfHP(f), result.Narrative)
	}
	f, blade = newBladeTable(t, srd521.VorpalSwordID, "longsword", srd521.FoeGhoul, 100)
	if hit, _ := f.strikes(blade, 20, 1, 1); hit.WeaponItem.Slain || hit.WeaponItem.Twenty == nil || hit.WeaponItem.Twenty.Taken != 30 || wolfHP(f) != 100-8-30 {
		t.Fatalf("an Undead: %+v hp %d", hit.WeaponItem, wolfHP(f))
	}
}

// #2357 I20: a Scimitar of Speed attacks once more with the Bonus Action, with
// its full damage, whether or not the Attack action was taken.
func TestIntegrationScimitarOfSpeed(t *testing.T) {
	f, blade := newBladeTable(t, srd521.ScimitarOfSpeedID, "scimitar", "", 100)
	p := f.previewIntent(attackIntent(blade, srd521.SpeedOption))
	if !p.Available || p.Modifier.Value != 7 || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "bonus-action", Amount: 1}}) || !strings.Contains(strings.Join(p.Options, " "), "one attack with your Bonus Action") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, f.target)
	f.rollsBack(request, []int{15, 2}, actionStages[1:]...)
	request, result := f.races(request, 15, 2)
	// d6 2 + Strength 3 + 2.
	if hit := receiptAs[srd521.AttackReceipt](t, result); hit.Damage != 7 || wolfHP(f) != 93 || f.encounter().Budget.BonusAction || !f.encounter().Budget.Action || f.encounter().Budget.LightWeapon != "" || !strings.HasPrefix(result.Narrative, "Scimitar of Speed:") {
		t.Fatalf("bonus attack: %+v hp %d %+v %s", hit, wolfHP(f), f.encounter().Budget, result.Narrative)
	}
	f.replays(request, result)
	f.refused(attackIntent(blade, srd521.SpeedOption), "bonus action already spent")
	if hit, _ := f.strikes(blade, 15, 2); hit.Damage != 7 || wolfHP(f) != 86 {
		t.Fatalf("the Attack action: %+v", hit)
	}
	f.passTurn(1)
	f.refused(attackIntent(f.equip("scimitar", "Scimitar"), srd521.SpeedOption), "needs a Scimitar of Speed")
	f.refused(attackIntent(f.hasBlade(srd521.ScimitarOfSpeedID, "scimitar", false), srd521.SpeedOption), "attuned to")
}

// #2357 I19: a Bonus Action lights a Flame Tongue or puts it out, and putting the
// weapon away does too.
func TestIntegrationFlameTongue(t *testing.T) {
	f, blade := newBladeTable(t, srd521.FlameTongueID, "longsword", "", 100)
	flames := game.ActionIntent{Kind: srd521.ItemUse, EntryID: blade.String()}
	if hit, _ := f.strikes(blade, 15, 4); hit.WeaponItem != nil || wolfHP(f) != 93 {
		t.Fatalf("not burning: %+v hp %d", hit, wolfHP(f))
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(flames)
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "bonus-action", Amount: 1}}) || !strings.Contains(strings.Join(p.Options, " "), "flames engulf it") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, itemStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if r := receiptAs[srd521.ItemReceipt](t, result); r.Action != "bonus" || r.Lit == nil || !*r.Lit || r.TimeAfter != r.TimeBefore || f.encounter().Budget.BonusAction || f.itemProperty(blade, srd521.ItemLitKey) != "true" {
		t.Fatalf("lit: %+v", r)
	}
	f.shines(40)
	f.refused(flames, "bonus action already spent")
	f.passTurn(1)
	if hit, _ := f.strikes(blade, 15, 4, 3, 5); hit.WeaponItem == nil || hit.WeaponItem.Extra.Taken != 8 || hit.WeaponItem.Extra.DamageType != "fire" || wolfHP(f) != 93-15 {
		t.Fatalf("burning: %+v hp %d", hit, wolfHP(f))
	}
	if r := receiptAs[srd521.ItemReceipt](t, f.roll(f.request(f.previewIntent(flames), uuid.Nil))); r.Lit == nil || *r.Lit || f.itemProperty(blade, srd521.ItemLitKey) != "false" {
		t.Fatalf("out: %+v", r)
	}
	f.shines(0)

	// Outside the hand it goes out, and can't be lit there.
	f.exec(`UPDATE items SET properties=properties||'{"srd521_lit":true}' WHERE id=$1`, blade)
	f.exec(`UPDATE items SET equipped=false WHERE id=$1`, blade)
	if f.itemHas(blade, srd521.ItemLitKey) {
		t.Fatal("it burns in its scabbard")
	}
	f.passTurn(1)
	f.refused(flames, "hold the weapon")
	loose := f.hasBlade(srd521.FlameTongueID, "longsword", false)
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: loose.String()}, "attuned to it")
}

// A named weapon's magic is in a Cleave's second hit too.
func TestIntegrationNamedWeaponCleaves(t *testing.T) {
	f, second := newPackTable(t)
	greataxe := f.hasBlade(srd521.ViciousWeaponID, "greataxe", false)
	result := f.act(srd521.MartialAttack, greataxe.String()+"+cleave-"+second.String(), f.target, 15, 6, 1, 2, 14, 5, 3, 4)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	if hit.WeaponItem == nil || hit.WeaponItem.Taken() != 3 || hit.Mastery == nil || hit.Mastery.Cleave == nil || hit.Mastery.Cleave.WeaponItem == nil || hit.Mastery.Cleave.WeaponItem.Taken() != 7 ||
		f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 100-9-3 || f.number(`SELECT hp FROM npcs WHERE id=$1`, second) != 100-5-7 || strings.Count(result.Narrative, "Vicious Greataxe adds") != 2 {
		t.Fatalf("cleave: %+v %s", hit, result.Narrative)
	}
}

// Enlarge's d4 is in a Cleave's second hit too.
func TestIntegrationEnlargedCleave(t *testing.T) {
	f, second := newPackTable(t)
	f.exec(`UPDATE player_characters SET stats=stats||'{"srd521_size":"medium"}' WHERE id=$1`, f.actor)
	greataxe := f.equip("greataxe", "Greataxe") // in hand first, so that it grows too
	f.drinks(f.potion(srd521.PotionOfGrowthID, "standard"))
	result := f.act(srd521.MartialAttack, greataxe.String()+"+cleave-"+second.String(), f.target, 15, 6, 2, 14, 5, 3)
	hit := receiptAs[srd521.AttackReceipt](t, result)
	if hit.Enlarge == nil || hit.Enlarge.Taken != 2 || hit.Mastery == nil || hit.Mastery.Cleave == nil || hit.Mastery.Cleave.Damage != 5+3 ||
		f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 100-9-2 || f.number(`SELECT hp FROM npcs WHERE id=$1`, second) != 100-5-3 || !strings.Contains(result.Narrative, "Enlarge adds 3 (1d4) to the damage: 5 to 8.") {
		t.Fatalf("cleave: %+v %s", hit, result.Narrative)
	}
}

// A hit that waits for Savage Attacker's choice gets the weapon's magic when it
// is made, and a miss that a roll choice turns into a hit gets it then: with the
// die of the grip the attack was made with.
func TestIntegrationNamedWeaponResumes(t *testing.T) {
	f, _ := newSavageTable(t)
	greatsword := f.hasBlade(srd521.ViciousWeaponID, "greatsword", false)
	f.roll(f.request(f.previewIntent(attackIntent(greatsword)), f.target), 15, 3, 4, 6, 4)
	if wolfHP(f) != 100 {
		t.Fatalf("held: hp %d", wolfHP(f))
	}
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(choice(srd521.SavageSecond)), uuid.Nil), 2, 5))
	if hit.Damage != 13 || hit.WeaponItem == nil || hit.WeaponItem.Taken() != 7 || wolfHP(f) != 80 {
		t.Fatalf("Savage Attacker: %+v %+v hp %d", hit, hit.WeaponItem, wolfHP(f))
	}

	f, blade := newBladeTable(t, srd521.ViciousWeaponID, "longsword", "", 100)
	f.heroic(true)
	missed := f.roll(f.request(f.previewIntent(attackIntent(blade, "two-hands")), f.target), 2)
	if f.encounter().Active().Roll == nil {
		t.Fatalf("no choice: %s", missed.Narrative)
	}
	// Heroic Inspiration rerolls a 15; the two-handed die is a d10.
	faces := &sizedFaces{t: t, dice: [][2]int{{20, 15}, {10, 9}, {6, 1}, {6, 2}}}
	request := f.request(f.previewIntent(rollChoice(srd521.RollHeroic)), uuid.Nil)
	table, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(faces))
	f.must(err)
	result, err := table.ConfirmAction(t.Context(), f.campaign, request)
	f.must(err)
	if hit := receiptAs[srd521.AttackReceipt](t, result); hit.Damage != 12 || hit.WeaponItem.Taken() != 3 || wolfHP(f) != 85 || len(faces.dice) != 0 {
		t.Fatalf("two hands: %+v hp %d", hit, wolfHP(f))
	}
}

// sizedFaces checks the size of each die it rolls.
type sizedFaces struct {
	t    *testing.T
	dice [][2]int
}

func (d *sizedFaces) Intn(sides int) int {
	d.t.Helper()
	if len(d.dice) == 0 || d.dice[0][0] != sides {
		d.t.Fatalf("a d%d, not %v", sides, d.dice)
	}
	face := d.dice[0][1]
	d.dice = d.dice[1:]
	return face - 1
}
