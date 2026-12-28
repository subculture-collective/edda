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

// #2357 I17: a Critical Hit against a character in Adamantine Armor is a normal
// hit, and Mithral Armor is quiet.
func TestIntegrationAdamantineAndMithralArmor(t *testing.T) {
	bitten := func(family string) (*featureTable, srd521.AttackReceipt, string) {
		t.Helper()
		f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
		f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,armor}','"none"'),'{srd521,shield}','false') WHERE id=$1`, f.actor)
		mail := f.magic("Mail", "armor", "uncommon", boughtMagic(family, "standard", "chain-mail"))
		f.act(srd521.EquipmentEquip, mail.String(), uuid.Nil)
		stealth := f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Ability: "dexterity", Skill: "stealth"})
		if loud := strings.Contains(strings.Join(stealth.Options, " "), "isadvantage"); loud != (family == srd521.AdamantineArmorID) {
			t.Fatalf("%s and Stealth: %+v", family, stealth)
		}
		f.monkWolfFoe(5)
		f.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, f.target)
		f.act(combat.EncounterStart, f.weapon.String(), f.target, 18, 1)
		dice := []int{20, 3, 4}
		if family == srd521.AdamantineArmorID {
			dice = dice[:2]
		}
		result := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: combat.EncounterEndTurn}), uuid.Nil), dice...)
		receipts := payloadOf(t, result).NPC
		if len(receipts) != 1 {
			t.Fatalf("%s: %+v", family, receipts)
		}
		return f, receipts[0], result.Narrative
	}
	_, soft, story := bitten(srd521.AdamantineArmorID)
	if soft.Outcome != "hit" || soft.Softened != "Adamantine Chain Mail" || len(soft.DamageDice) != 1 || !strings.Contains(story, "Adamantine Chain Mail turns the Critical Hit into a normal hit") {
		t.Fatalf("in Adamantine: %+v; %s", soft, story)
	}
	if _, hard, _ := bitten(srd521.MithralArmorID); hard.Outcome != "critical-hit" || hard.Softened != "" || len(hard.DamageDice) != 2 {
		t.Fatalf("in Mithral: %+v", hard)
	}
}

// #2357 I18: a Periapt of Proof against Poison takes the Poison damage out of an
// Imp's Sting and keeps the Poisoned condition away.
func TestIntegrationPeriaptAgainstPoison(t *testing.T) {
	for _, attuned := range []bool{false, true} {
		e := newCircleEnv(t, "Periapt")
		e.startRoster("Imp", srd521.FoeImp, 21, 5)
		e.wears(srd521.PeriaptAgainstPoison, attuned)
		hp, want := e.playerHP(), 15
		if attuned {
			want = 6
		}
		turn, story := e.turnWith(3, 15, 3, 4, 5)
		if len(turn.NPC) != 1 || e.playerHP() != hp-want || strings.Contains(story, "Immunity to Poison damage (Periapt of Proof against Poison): 9 becomes 0.") != attuned {
			t.Fatalf("attuned %v: %d Hit Points lost; %s", attuned, hp-e.playerHP(), story)
		}

		e = newCircleEnv(t, "Periapt and stench")
		e.wears(srd521.PeriaptAgainstPoison, attuned)
		ghast := e.placeStenchGhast("Ghast", 5, "")
		e.dice.queue, e.dice.face = []int{18, 1, 2}, 2
		e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, ghast))
		if e.mira2().Conditions.Has(srd521.ConditionPoisoned) == attuned {
			t.Fatalf("attuned %v: %+v", attuned, e.mira2().Conditions)
		}
	}
}

// wears puts a magic item on Mira.
func (e *circleEnv) wears(family string, attuned bool) {
	e.t.Helper()
	id := uuid.New()
	e.exec(`INSERT INTO items(id,campaign_id,player_character_id,name,item_type,rarity,equipped,properties) VALUES($1,$2,$3,$4,'misc','rare',true,jsonb_build_object('srd521_id',$4::text,'srd521_attuned',$5::boolean))`, id, e.campaign, e.mira, family, attuned)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_worn}',jsonb_build_array(jsonb_build_object('id',$2::text,'srd521_id',$3::text,'srd521_attuned',$4::boolean))) WHERE id=$1`, e.mira, id.String(), family, attuned)
}

// #2357 I16, I28, I48: worn and carried items change checks, saving throws,
// Initiative and senses, and boots and goggles have their own place.
func TestIntegrationWornCheckItems(t *testing.T) {
	f := newThiefTable(t, 5, false)
	plain := f.sheet()
	wear := func(family, variant string, attune bool) uuid.UUID {
		t.Helper()
		id := f.magic(family, "misc", "uncommon", boughtMagic(family, variant, ""))
		if family == srd521.IounStoneID {
			// A stone orbits only the head of whoever is attuned to it.
			f.act(srd521.ItemAttune, id.String(), uuid.Nil)
			f.act(srd521.EquipmentEquip, id.String(), uuid.Nil)
			return id
		}
		f.act(srd521.EquipmentEquip, id.String(), uuid.Nil)
		if attune {
			f.act(srd521.ItemAttune, id.String(), uuid.Nil)
		}
		return id
	}
	check := func(skill string, faces ...int) *srd521.CheckReceipt {
		t.Helper()
		result := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Skill: skill}), uuid.Nil), faces...)
		r := receiptAs[srd521.CheckReceipt](t, result)
		return &r
	}
	before := check("stealth", 11)
	wear(srd521.BootsOfElvenkindID, "standard", false)
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.AbilityCheck, Skill: "stealth"}); !slices.Contains(p.Options, "Advantage on this roll (Boots of Elvenkind): roll two d20s and keep the higher.") {
		t.Fatalf("preview: %+v", p.Options)
	}
	if r := check("stealth", 11, 12); r.Mode != "advantage" || r.Total != before.Total+1 {
		t.Fatalf("boots: %+v, before %+v", r, before)
	}
	luck := wear(srd521.LuckstoneID, "standard", true)
	if r := check("athletics", 11); r.Total != 11+plain.Skills["athletics"].Value+1 {
		t.Fatalf("Luckstone: %+v", r)
	}
	stone := wear(srd521.IounStoneID, "strength", true)
	if s := f.sheet(); s.Abilities["strength"].Score != min(20, plain.Abilities["strength"].Score+2) || s.Saves["wisdom"].Value != plain.Saves["wisdom"].Value+1 {
		t.Fatalf("stone: %+v", s.Abilities["strength"])
	}
	f.act(srd521.ItemUnattune, luck.String(), uuid.Nil)
	for _, variant := range []string{"agility", "insight"} {
		wear(srd521.IounStoneID, variant, true)
	}
	fourth := f.magic("Stone", "misc", "rare", boughtMagic(srd521.IounStoneID, "protection", ""))
	f.refused(f.wear(fourth), "3 Ioun Stones can orbit your head at once")
	f.act(srd521.EquipmentRemove, stone.String(), uuid.Nil)
	if s := f.sheet(); s.Abilities["strength"].Score != plain.Abilities["strength"].Score {
		t.Fatalf("stone put away: %+v", s.Abilities["strength"])
	}
	wear(srd521.GogglesOfNightID, "standard", false)
	eyes := f.magic("Eyes", "misc", "uncommon", boughtMagic(srd521.EyesOfTheEagleID, "standard", ""))
	f.refused(f.wear(eyes), "Take off the Goggles of Night first")
	winter := f.magic("Boots", "misc", "uncommon", boughtMagic(srd521.BootsOfWinterlandsID, "standard", ""))
	f.refused(f.wear(winter), "Take off the Boots of Elvenkind first")
	if !slices.ContainsFunc(f.sheet().Senses, func(s srd521.SheetSense) bool { return s.ID == "darkvision" && s.Feet >= 60 }) {
		t.Fatalf("goggles: %+v", f.sheet().Senses)
	}
}

// #2357 I17, I48: a Sentinel Shield and a stone of Awareness give Advantage on
// Initiative and Perception, and heavy rain cancels it for Passive Perception.
func TestIntegrationSentinelShieldInitiative(t *testing.T) {
	f := &featureTable{spatialFixture: newSpatialFixture(t), faces: &fallFaces{}}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,armor}','"none"'),'{srd521,shield}','false') WHERE id=$1`, f.actor)
	passive := f.sheet().PassivePerception.Value.Value
	shield := f.magic("Shield", "armor", "uncommon", boughtMagic(srd521.SentinelShieldID, "standard", "shield"))
	ac := f.armorClass()
	f.act(srd521.EquipmentEquip, shield.String(), uuid.Nil)
	if f.armorClass() != ac+2 || f.sheet().PassivePerception.Value.Value != passive+5 {
		t.Fatalf("AC %d from %d, passive %+v from %d", f.armorClass(), ac, f.sheet().PassivePerception.Value, passive)
	}
	f.monkWolfFoe(5)
	start := game.ActionIntent{Kind: combat.EncounterStart, EntryID: f.weapon.String()}
	p := f.previewIntent(start)
	if !slices.Contains(p.Options, "Advantage on your Initiative roll (Sentinel Shield): roll two d20s and keep the higher.") {
		t.Fatalf("preview: %+v", p.Options)
	}
	f.roll(f.request(p, f.target), 3, 18, 2)
	enc := f.encounter()
	at := slices.IndexFunc(enc.Actors, func(a combat.EncounterActor) bool { return a.Player })
	if r := enc.Actors[at].InitiativeRoll; r == nil || r.Mode != "advantage" || len(r.Dice) != 2 || !slices.Contains(r.Advantage, "Sentinel Shield") || !slices.Contains(r.SourceIDs, "srd-5.2.1:content/items/"+srd521.SentinelShieldID) {
		t.Fatalf("Initiative: %+v", r)
	}
}
