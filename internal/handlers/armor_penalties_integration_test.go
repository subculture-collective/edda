//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
)

// armoredWizard is newWizardCastTable's Wizard, trained in no armor, with a
// suit of Plate Armor (Strength 15) in the pack.
func armoredWizard(t *testing.T, strength string, spells ...string) (*featureTable, uuid.UUID) {
	t.Helper()
	f := newWizardCastTable(t, spells...)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats #- '{srd521,features,armor_class}','{srd521,abilities,strength}',$2::jsonb),'{srd521,species}','{"id":"human"}') WHERE id=$1`, f.actor, strength)
	return f, f.magic("Plate Armor", "armor", "common", `{"srd521_id":"plate-armor"}`)
}

// Anyone can put on any armor. The preview names what it costs, the checks and
// casts that follow play it, and all of it ends with the armor.
func TestIntegrationArmorPenalties(t *testing.T) {
	f, plate := armoredWizard(t, "12", srd521.MageArmorSpell)
	skill := func(name string) game.ActionIntent {
		ability, _ := srd521.AbilityForSkill(name)
		return game.ActionIntent{Kind: srd521.AbilityCheck, Ability: ability, Skill: name}
	}
	check := func(name, note string, faces ...int) {
		t.Helper()
		p := f.previewIntent(skill(name))
		if !p.Available || note != "" && !slices.Contains(p.Options, note) || note == "" && strings.Contains(strings.Join(p.Options, " "), "Disadvantage") {
			t.Fatalf("%s preview: %+v", name, p)
		}
		mode := "ordinary"
		if note != "" {
			mode = "disadvantage"
		}
		if r := receiptAs[srd521.CheckReceipt](t, f.roll(f.request(p, uuid.Nil), faces...)); r.Mode != mode || len(r.Dice) != len(faces) {
			t.Fatalf("%s: %+v", name, r)
		}
	}
	check("stealth", "", 9)
	if s := f.sheet(); len(s.ArmorPenalties) != 0 || !f.previewIntent(castIntent(srd521.MageArmorSpell, 1)).Available {
		t.Fatalf("no armor yet: %v", s.ArmorPenalties)
	}

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(f.wear(plate))
	if !p.Available || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, want := range []string{
		"Plate Armor takes 10 feet from your Speed: your Strength is under 15.",
		"Plate Armor gives you Disadvantage on Dexterity (Stealth) checks.",
		"You have no training with Plate Armor: you have Disadvantage on every D20 Test that uses Strength or Dexterity, and you can't cast spells.",
		"Speed 30 to 20 feet.",
	} {
		if !slices.Contains(p.Options, want) {
			t.Fatalf("preview is missing %q: %v", want, p.Options)
		}
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, itemStages...)
	request, result := f.races(request)
	f.replays(request, result)
	if s := f.sheet(); s.Defenses["armor-class"].Value != 18 || s.WalkingSpeed() != 20 || len(s.ArmorPenalties) != 3 {
		t.Fatalf("armored: AC %d Speed %d %v", s.Defenses["armor-class"].Value, s.WalkingSpeed(), s.ArmorPenalties)
	}

	check("stealth", "Disadvantage on this roll (Plate Armor; no training with Plate Armor): roll two d20s and keep the lower.", 15, 4)
	check("athletics", "Disadvantage on this roll (no training with Plate Armor): roll two d20s and keep the lower.", 15, 4)
	check("arcana", "", 9)
	const cast = "You can't cast spells while you wear Plate Armor: you have no training with it."
	f.refused(castIntent(srd521.MageArmorSpell, 1), cast)
	// Casting from a scroll is casting.
	scroll := f.item("Spell Scroll (Detect Magic)", `{"srd521_id":"spell-scroll","srd521_scroll":{"spell":"detect-magic","level":1}}`, false)
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: scroll.String()}, cast)

	f.act(srd521.EquipmentRemove, plate.String(), uuid.Nil)
	if s := f.sheet(); s.WalkingSpeed() != 30 || len(s.ArmorPenalties) != 0 {
		t.Fatalf("taken off: Speed %d %v", s.WalkingSpeed(), s.ArmorPenalties)
	}
	check("stealth", "", 9)
	if p := f.previewIntent(castIntent(srd521.MageArmorSpell, 1)); !p.Available {
		t.Fatalf("cast without armor: %+v", p)
	}
}

// In a fight, armor without training gives a Rogue Disadvantage on Initiative,
// on the attack roll, which then has no Sneak Attack, and on hiding.
func TestIntegrationUntrainedArmorInAFight(t *testing.T) {
	f, dagger := newRogueTable(t, 5)
	f.exec(`UPDATE player_characters SET stats=stats #- '{srd521,features,armor_class}' WHERE id=$1`, f.actor)
	f.act(srd521.EquipmentEquip, f.magic("Plate Armor", "armor", "common", `{"srd521_id":"plate-armor"}`).String(), uuid.Nil)
	const source, untrained = "srd-5.2.1:content/armor/plate-armor", "no training with Plate Armor"

	p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	if !p.Available || !slices.Contains(p.Options, "Disadvantage on your Initiative roll ("+untrained+"): roll two d20s and keep the lower.") {
		t.Fatalf("start: %+v", p)
	}
	f.roll(f.request(p, f.target), 19, 17, 1)
	if roll := f.playerActor().InitiativeRoll; roll == nil || roll.Mode != "disadvantage" || !slices.Equal(roll.Disadvantage, []string{untrained}) || !slices.Contains(roll.SourceIDs, source) {
		t.Fatalf("Initiative: %+v", roll)
	}

	p = f.previewIntent(attackIntent(dagger))
	if options := strings.Join(p.Options, " "); !p.Available || strings.Count(options, untrained) != 1 {
		t.Fatalf("attack: %+v", p)
	}
	// The lower of 19 and 15 hits, without Sneak Attack: one damage die.
	if r := receiptAs[srd521.AttackReceipt](t, f.roll(f.request(p, f.target), 19, 15, 3)); r.Die != 15 || r.Outcome != "hit" || r.SneakAttack != nil || !slices.Contains(r.SourceIDs, source) {
		t.Fatalf("attack roll: %+v", r)
	}

	f.wolfSpace(10, false, "three-quarters")
	p = f.previewIntent(game.ActionIntent{Kind: combat.EncounterHide, EntryID: combat.CunningActionEntry})
	if !p.Available || !slices.Contains(p.Options, "Disadvantage on this roll (Plate Armor; "+untrained+"): roll two d20s and keep the lower.") {
		t.Fatalf("hide: %+v", p)
	}
	if f.roll(f.request(p, uuid.Nil), 18, 2); f.playerActor().Hidden != nil {
		t.Fatal("the lower die should fail to hide")
	}
}

// No spell can be cast in the armor in a fight either, cantrips included.
func TestIntegrationUntrainedArmorStopsCastingInAFight(t *testing.T) {
	f, plate := armoredWizard(t, "16")
	f.act(srd521.EquipmentEquip, plate.String(), uuid.Nil)
	if s := f.sheet(); s.WalkingSpeed() != 30 {
		t.Fatalf("Strength 16 meets Plate Armor's 15: Speed %d", s.WalkingSpeed())
	}
	f.act(combat.EncounterStart, "", f.target, 19, 17, 1)
	const cast = "You can't cast spells while you wear Plate Armor: you have no training with it."
	f.refused(castIntent("magic-missile", 1), cast)
	f.refused(castIntent("fire-bolt", 0), cast)
	// Taking it off has to wait until the fight is over.
	f.refused(f.takeOff(plate), "changed outside encounters")
}

// Party travel uses each member's walking Speed as the sheet derives it: a
// Ranger's Roving counts, Heavy armor ends it, and armor that is too heavy slows
// its wearer.
func TestIntegrationPartyTravelSpeeds(t *testing.T) {
	ctx := context.Background()
	f := newResourceTable(t, "ranger", 6, 14)
	f.exec(`UPDATE player_characters SET stats=stats #- '{srd521,features,armor_class}' WHERE id=$1`, f.actor)
	for _, want := range []struct {
		armor           string
		strength, speed int
	}{{"none", 15, 40}, {"half-plate-armor", 8, 40}, {"plate-armor", 15, 30}, {"plate-armor", 14, 20}} {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,armor}',to_jsonb($2::text)),'{srd521,abilities,strength}',to_jsonb($3::int)) WHERE id=$1`, f.actor, want.armor, want.strength)
		campaign, pc, err := game.ReadActionSnapshot(ctx, testPool, f.campaign, f.actor, testUserID, false)
		f.must(err)
		members, reason, err := game.ReadPartyMembers(ctx, testPool, campaign, &game.TravelParty{Location: *pc.CurrentLocationID, Members: []uuid.UUID{f.actor}}, 0, false)
		f.must(err)
		if reason != "" || len(members) != 1 || members[0].Normal != want.speed || members[0].Current != want.speed {
			t.Fatalf("%s with Strength %d: %q %+v, want %d feet", want.armor, want.strength, reason, members, want.speed)
		}
	}
}
