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

// #2357 I34: the Boots of Striding and Springing give one jump each turn with no
// Jump spell, and none once they are off.
func TestIntegrationStridingBootsJump(t *testing.T) {
	f := newThiefTable(t, 5, true)
	jump := game.ActionIntent{Kind: combat.EncounterJump, EntryID: "30"}
	boots := f.ring(srd521.BootsOfStridingID)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p := f.previewIntent(jump)
	if !p.Available || !slices.Contains(p.SourceIDs, "srd-5.2.1:content/items/"+srd521.BootsOfStridingID) || slices.Contains(p.SourceIDs, "srd-5.2.1:content/spells/jump") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages[1:]...)
	request, result := f.races(request)
	f.replays(request, result)
	if b := f.encounter().Budget; !b.JumpUsed || b.Movement != 20 || b.Moved != 30 {
		t.Fatalf("budget: %+v", b)
	}
	f.refused(jump, "already")
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 2)
	if p := f.previewIntent(jump); !p.Available {
		t.Fatalf("the next turn: %+v", p)
	}
	f.exec("UPDATE items SET equipped=false WHERE id=$1", boots)
	// Without the boots, 30 feet is a Long Jump, which this character can't make.
	f.refused(jump, "Your Long Jump covers up to 8 feet standing, or 16 after you move 10 feet on foot right before it.")
}

// #2357 I34, I36: the Climb and Swim Speeds of worn gloves and slippers and the
// senses of a Robe of Eyes come with the item and go with it.
func TestIntegrationWornSpeedsAndSenses(t *testing.T) {
	f := newThiefTable(t, 5, false)
	own := f.sheet()
	for _, family := range []string{srd521.GlovesOfSwimmingID, srd521.SpiderSlippersID, srd521.RobeOfEyesID} {
		item := f.ring(family)
		s := f.sheet()
		climbs, swims, sees := own.ClimbSpeed, own.SwimSpeed, map[string]int{}
		if family != srd521.RobeOfEyesID {
			climbs = own.SpeedFeet()
		}
		if family == srd521.GlovesOfSwimmingID {
			swims = own.SpeedFeet()
		}
		for _, sense := range s.Senses {
			sees[sense.ID] = sense.Feet
		}
		if s.ClimbSpeed != climbs || s.SwimSpeed != swims || (sees[srd521.TruesightSense] == 120 && sees["darkvision"] == 120) != (family == srd521.RobeOfEyesID) {
			t.Fatalf("%s: climb %d, swim %d, senses %+v", family, s.ClimbSpeed, s.SwimSpeed, s.Senses)
		}
		f.act(srd521.EquipmentRemove, item.String(), uuid.Nil)
		f.act(srd521.ItemUnattune, item.String(), uuid.Nil)
		if s := f.sheet(); s.ClimbSpeed != own.ClimbSpeed || s.SwimSpeed != own.SwimSpeed || len(s.Senses) != len(own.Senses) {
			t.Fatalf("%s came off: climb %d, swim %d, senses %+v", family, s.ClimbSpeed, s.SwimSpeed, s.Senses)
		}
	}
}

// #2357 I37: Bracers of Archery give a Rogue proficiency with a Longbow and +2 to
// its damage rolls, and change no other weapon.
func TestIntegrationBracersOfArchery(t *testing.T) {
	f := newThiefTable(t, 5, true)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	bow := f.item("Longbow", `{"srd521_id":"longbow"}`, true)
	f.exec(`UPDATE items SET item_type='weapon' WHERE id=$1`, bow)
	f.exec(`INSERT INTO items(id,campaign_id,player_character_id,name,item_type,rarity,quantity,equipped,properties) VALUES(gen_random_uuid(),$1,$2,'Arrows','misc','common',20,false,'{"srd521_id":"arrows"}')`, f.campaign, f.actor)
	attack := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: bow.String()}
	before := f.previewIntent(attack)
	f.ring(srd521.BracersOfArcheryID)
	p := f.previewIntent(attack)
	if !before.Available || !p.Available || p.Modifier.Value != before.Modifier.Value+3 || !strings.Contains(strings.Join(p.Options, " "), "Bracers of Archery: +2 to the damage roll.") {
		t.Fatalf("before %+v, with the bracers %+v", before, p)
	}
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	hit := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(f.previewIntent(attack), f.target), 15, 16, 4))
	dexterity := f.sheet().Abilities["dexterity"].Modifier.Value
	if hit.Outcome != "hit" || hit.Damage != 4+dexterity+2 || !slices.Contains(hit.SourceIDs, "srd-5.2.1:content/items/"+srd521.BracersOfArcheryID) {
		t.Fatalf("hit: %+v", hit)
	}
}

// #2357 I37: a Periapt of Health gives back 2d4 + 2 Hit Points for a Magic
// action, once until the next dawn, also in a fight and with Fast Hands.
func TestIntegrationPeriaptOfHealth(t *testing.T) {
	f := newThiefTable(t, 5, true)
	periapt := f.magic("Periapt", "misc", "uncommon", boughtMagic(srd521.PeriaptOfHealthID, "standard", ""))
	use := game.ActionIntent{Kind: srd521.ItemUse, EntryID: periapt.String()}
	f.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, f.actor)
	f.refused(use, "")
	f.act(srd521.EquipmentEquip, periapt.String(), uuid.Nil)
	f.act(srd521.ItemAttune, periapt.String(), uuid.Nil)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p := f.previewIntent(use)
	if !p.Available || !slices.Equal(p.Costs, []game.ActionCost{{ResourceID: "magic-action", Amount: 1}, {ResourceID: "item-charge:" + periapt.String(), Amount: 1}}) {
		t.Fatalf("preview: %+v", p)
	}
	r := f.itemOnce(srd521.ItemUse, periapt.String()+":fast-hands", []int{3, 2}, append([][2]string{{"items", "UPDATE"}, {"player_characters", "UPDATE"}}, actionStages...)...)
	if r.Healed == nil || r.Healed.Total != 7 || r.Healed.HPBefore != 5 || r.Healed.HPAfter != 12 || f.hp() != 12 || f.itemProperty(periapt, srd521.ItemChargesKey) != "0" {
		t.Fatalf("receipt: %+v hp %d", r, f.hp())
	}
	if b := f.encounter().Budget; !b.Action || b.BonusAction || f.playerActor().HP != 12 {
		t.Fatalf("budget: %+v, HP %d", b, f.playerActor().HP)
	}
	f.refused(use, "until the next dawn")
}

// #2357 I44: a Pearl of Power gives a spellcaster back the highest expended slot
// of level 3 or lower, and nobody else can attune to it.
func TestIntegrationPearlOfPower(t *testing.T) {
	f := newWizardCastTable(t)
	pearl := f.magic("Pearl", "misc", "uncommon", boughtMagic(srd521.PearlOfPowerID, "standard", ""))
	use := game.ActionIntent{Kind: srd521.ItemUse, EntryID: pearl.String()}
	f.refused(use, "")
	f.act(srd521.ItemAttune, pearl.String(), uuid.Nil)
	f.refused(use, "")
	f.spend(map[string]any{"slots_spent": []int{1, 2, 0, 1}})
	r := f.itemOnce(srd521.ItemUse, pearl.String(), nil, append([][2]string{{"items", "UPDATE"}, {"player_characters", "UPDATE"}}, actionStages...)...)
	if r.SlotRegained != 2 || !slices.Equal(f.ledger().SlotsSpent, []int{1, 1, 0, 1}) || f.itemProperty(pearl, srd521.ItemChargesKey) != "0" || !strings.Contains(r.Reason, "regains an expended level 2 spell slot") {
		t.Fatalf("receipt: %+v, ledger %v", r, f.ledger().SlotsSpent)
	}
	f.refused(use, "")
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute,second) VALUES($1,3,22,0,0) ON CONFLICT(campaign_id) DO UPDATE SET day=3,hour=22,minute=0,second=0`, f.campaign)
	f.act(srd521.LongRest, "", uuid.Nil)
	if got := f.itemProperty(pearl, srd521.ItemChargesKey); got != "1" {
		t.Fatalf("after the dawn: %s", got)
	}

	thief := newThiefTable(t, 5, false)
	other := thief.magic("Pearl", "misc", "uncommon", boughtMagic(srd521.PearlOfPowerID, "standard", ""))
	thief.refused(game.ActionIntent{Kind: srd521.ItemAttune, EntryID: other.String()}, "")
}

// #2357 I37: with a Periapt of Wound Closure a low Death Saving Throw succeeds,
// and a Hit Point Die spent on a Short Rest gives back twice as much.
func TestIntegrationPeriaptOfWoundClosure(t *testing.T) {
	f := newThiefTable(t, 5, false)
	f.ring(srd521.PeriaptOfWoundsID)
	f.exec(`UPDATE player_characters SET hp=5 WHERE id=$1`, f.actor)
	constitution := f.sheet().Abilities["constitution"].Modifier.Value
	f.act(srd521.ShortRest, "hit-dice-1", uuid.Nil, 3)
	if want := 5 + 2*(3+constitution); f.hp() != want {
		t.Fatalf("a Hit Die: %d Hit Points, want %d", f.hp(), want)
	}
	f.exec(`UPDATE player_characters SET hp=0,stats=jsonb_set(stats,'{srd521_conditions}','{"unconscious":true,"prone":true}') WHERE id=$1`, f.actor)
	result := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.DeathSave}), uuid.Nil), 1)
	save := receiptAs[srd521.ZeroHPReceipt](t, result)
	if save.Die != 1 || save.Raised != 10 || save.After.Successes != 1 || save.After.Failures != 0 || !strings.Contains(result.Narrative, "d20 1 counts as 10 with the Periapt of Wound Closure") {
		t.Fatalf("death save: %+v; %s", save, result.Narrative)
	}
}
