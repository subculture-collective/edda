//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// tempHP is a character's saved pool of Temporary Hit Points.
func (e *circleEnv) tempHP(id uuid.UUID) string {
	return e.scalar(`SELECT COALESCE(stats#>>'{srd521_temp_hp,amount}','0') FROM player_characters WHERE id=$1`, id)
}

func (e *circleEnv) pcHP(id uuid.UUID) string {
	return e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, id)
}

func TestIntegrationFalseLifeTemporaryHitPoints(t *testing.T) {
	e := newCircleEnv(t, "False Life")
	e.entitle("false-life")
	// Self only: Bram, in touch, is not offered.
	if p := e.prepare(e.spell("false-life", 1)); !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != e.mira {
		t.Fatalf("preview: %+v", p)
	}
	// 2d4 = 6, plus 4: 10. Receiving them is not healing: HP stays 80.
	first := e.cast("false-life", 1, e.mira)
	if first.Total != 10 || len(first.Dice) != 2 || e.tempHP(e.mira) != "10" || e.pcHP(e.mira) != "80" || !strings.Contains(first.Results[0].Outcome, "has 10 Temporary Hit Points") {
		t.Fatalf("False Life: %+v temp=%s", first, e.tempHP(e.mira))
	}
	if s := e.sheetOf(e.mira); s.TemporaryHP != 10 || s.HP.Value != 80 || s.MaxHP.Value != 80 {
		t.Fatalf("sheet: temp=%d hp=%d", s.TemporaryHP, s.HP.Value)
	}
	// With a pool, a new grant waits: Mira chooses which pool to keep. A level
	// 2 slot's 15 waits as an offer; a later 10 replaces the waiting offer.
	offer := func() string {
		return e.scalar(`SELECT COALESCE(stats#>>'{srd521_temp_hp_offer,amount}','0') FROM player_characters WHERE id=$1`, e.mira)
	}
	choose := func(entry string) srd521.TempHPChoiceReceipt {
		return receiptAs[srd521.TempHPChoiceReceipt](t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.TempHPChoice, EntryID: entry})))
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: srd521.TempHPChoice, EntryID: srd521.TempHPKeep}); p.Available {
		t.Fatal("a choice offered with nothing waiting")
	}
	if up := e.cast("false-life", 2, e.mira); up.Total != 15 || e.tempHP(e.mira) != "10" || offer() != "15" || !strings.Contains(up.Results[0].Outcome, "chooses whether to keep them or take the 15 new ones") {
		t.Fatalf("slot 2: %+v temp=%s", up, e.tempHP(e.mira))
	}
	if s := e.sheetOf(e.mira); s.TemporaryHP != 10 || s.TemporaryHPOffer != 15 {
		t.Fatalf("sheet offer: %d %d", s.TemporaryHP, s.TemporaryHPOffer)
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: srd521.TempHPChoice, EntryID: "add"}); p.Available {
		t.Fatal("adding the pools offered")
	}
	// Keeping the lower pool is Mira's choice; nothing adds together.
	if r := choose(srd521.TempHPKeep); r.Kept != srd521.KeptOld || r.Held != 10 || r.Offered != 15 || e.tempHP(e.mira) != "10" || offer() != "0" {
		t.Fatalf("keep: %+v temp=%s offer=%s", r, e.tempHP(e.mira), offer())
	}
	e.cast("false-life", 2, e.mira)
	if r := choose(srd521.TempHPReplace); r.Kept != srd521.KeptNew || r.After != 15 || e.tempHP(e.mira) != "15" || offer() != "0" {
		t.Fatalf("replace: %+v temp=%s", r, e.tempHP(e.mira))
	}

	// In an encounter each 1-point hit takes the pool first; HP is untouched
	// until the pool is spent, and then the key is gone.
	startWaveEncounter(t, e, false)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_temp_hp,amount}','1') WHERE id=$1`, e.mira)
	hit := e.endTurnWith(20)
	if len(hit.NPC) != 1 || hit.NPC[0].Damage != 1 || e.tempHP(e.mira) != "0" || e.pcHP(e.mira) != "80" || e.scalar(`SELECT (stats ? 'srd521_temp_hp')::text FROM player_characters WHERE id=$1`, e.mira) != "false" {
		t.Fatalf("absorbed: %+v temp=%s hp=%s", hit.NPC, e.tempHP(e.mira), e.pcHP(e.mira))
	}
	if e.endTurnWith(20); e.pcHP(e.mira) != "79" {
		t.Fatalf("after the pool: hp=%s", e.pcHP(e.mira))
	}
	// Healing never refills the pool.
	e.entitle("cure-wounds")
	e.cast("cure-wounds", 1, e.mira)
	if e.tempHP(e.mira) != "0" || e.pcHP(e.mira) == "79" {
		t.Fatalf("healing: temp=%s hp=%s", e.tempHP(e.mira), e.pcHP(e.mira))
	}
}

func TestIntegrationMageArmorAndDonningArmor(t *testing.T) {
	e := newCircleEnv(t, "Mage Armor")
	e.entitle("mage-armor")
	// Ulf is an unarmored Fighter with a Shield and Chain Mail in his pack.
	fighter, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	e.must(err)
	ulf := e.character("Ulf", []byte(strings.Replace(string(fighter), `"armor": "chain-mail"`, `"armor": "none"`, 1)), 1, 12, 0)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, ulf, e.encode(e.targetRuling(5, "none", true)))
	var mail uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,'Chain Mail','armor','common',false,1,'{"srd521_id":"chain-mail"}') RETURNING id`, e.campaign, ulf).Scan(&mail))
	e.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,equipped,quantity,properties) VALUES($1,$2,'Shield','armor','common',true,1,'{"srd521_id":"shield"}')`, e.campaign, ulf)

	// Bram wears Chain Mail, so he is not offered; Mira and Ulf are.
	p := e.prepare(e.spell("mage-armor", 1))
	offered := []uuid.UUID{}
	for _, target := range p.Targets {
		offered = append(offered, target.ID)
	}
	if !p.Available || slices.Contains(offered, e.bram) || !slices.Contains(offered, e.mira) || !slices.Contains(offered, ulf) {
		t.Fatalf("targets: %+v", p.Targets)
	}
	// Mira (Dexterity +1): 11 becomes 14, not 11 + 13.
	before := e.sheetOf(e.mira).Defenses["armor-class"].Value
	e.cast("mage-armor", 1, e.mira)
	if before != 11 || e.sheetOf(e.mira).Defenses["armor-class"].Value != 14 {
		t.Fatalf("Mira AC %d to %d", before, e.sheetOf(e.mira).Defenses["armor-class"].Value)
	}
	// A second cast doesn't add to the first.
	e.cast("mage-armor", 1, e.mira)
	if ac := e.sheetOf(e.mira).Defenses["armor-class"].Value; ac != 14 {
		t.Fatalf("recast AC %d", ac)
	}
	// Ulf: 10 + 1 + Shield 2 = 13, then 16.
	e.cast("mage-armor", 1, ulf)
	if ac := e.sheetOf(ulf).Defenses["armor-class"].Value; ac != 16 {
		t.Fatalf("Ulf AC %d", ac)
	}
	// Donning armor ends the spell; taking it off doesn't bring it back.
	don := e.prepare(game.ActionIntent{ActorID: ulf, Kind: srd521.EquipmentEquip, EntryID: mail.String()})
	if !don.Available {
		t.Fatalf("equip: %+v", don)
	}
	e.confirm(engineRequest(don))
	if ac := e.sheetOf(ulf).Defenses["armor-class"].Value; ac != 19 || strings.Contains(e.scalar(`SELECT stats->>'srd521_ranger_effects' FROM player_characters WHERE id=$1`, ulf), "mage-armor") {
		t.Fatalf("armored AC %d", ac)
	}
	doff := e.prepare(game.ActionIntent{ActorID: ulf, Kind: srd521.EquipmentRemove, EntryID: mail.String()})
	e.confirm(engineRequest(doff))
	if ac := e.sheetOf(ulf).Defenses["armor-class"].Value; ac != 13 {
		t.Fatalf("armor off AC %d", ac)
	}
	// Mira's own Mage Armor is untouched, and it ends after 8 hours.
	e.setClock(e.parseHP(e.scalar(`SELECT (stats#>>'{srd521_ranger_effects,0,expires_at}') FROM player_characters WHERE id=$1`, e.mira)))
	if ac := e.sheetOf(e.mira).Defenses["armor-class"].Value; ac != 11 {
		t.Fatalf("after 8 hours AC %d", ac)
	}
}

// A Barbarian's Unarmored Defense is a base formula: Mage Armor replaces it
// only when its own total is higher (#2349 F04).
func TestIntegrationMageArmorBesideUnarmoredDefense(t *testing.T) {
	e := newCircleEnv(t, "Mage Armor")
	e.entitle("mage-armor")
	raw, err := os.ReadFile("../rules/srd521/testdata/barbarian7_features.json")
	e.must(err)
	// Dexterity +2 and Constitution +2 give 10 + 2 + 2 = 14; Mage Armor 13 + 2.
	grog := e.character("Grog", raw, 7, 68, 23000)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, grog, e.encode(e.targetRuling(5, "none", true)))
	if ac := e.sheetOf(grog).Defenses["armor-class"].Value; ac != 14 {
		t.Fatalf("Unarmored Defense AC %d", ac)
	}
	e.cast("mage-armor", 1, grog)
	if ac := e.sheetOf(grog).Defenses["armor-class"]; ac.Value != 15 || ac.Derivation[0].Label != "Mage Armor base Armor Class" {
		t.Fatalf("Mage Armor AC %+v", ac)
	}
}

func TestIntegrationInvisibilityEndsAfterAttackOrSpell(t *testing.T) {
	e := newCircleEnv(t, "Invisibility")
	e.entitle("invisibility", "greater-invisibility")
	// Outside an encounter a level 3 slot touches two creatures.
	if p := e.prepare(e.spell("invisibility", 3)); !p.Available || p.MaxTargets != 2 {
		t.Fatalf("preview: %+v", p)
	}
	e.cast("invisibility", 3, e.mira, e.bram)
	if e.concentrating() != "invisibility" || !hasCapability(e.sheetOf(e.bram), "spell-invisible") || !hasCapability(e.sheetOf(e.mira), "spell-invisible") {
		t.Fatal("not Invisible")
	}
	// Mira casts a spell: it ends on her only. Bram stays Invisible and Mira
	// keeps concentrating.
	foe := e.creature("Ghoul", 200, 30, "none")
	e.cast("sacred-flame", 0, foe)
	if e.concentrating() != "invisibility" || hasCapability(e.sheetOf(e.mira), "spell-invisible") || !hasCapability(e.sheetOf(e.bram), "spell-invisible") {
		t.Fatal("ending on the caster")
	}

	// In the encounter the NPC's attack has Disadvantage while Mira is
	// Invisible, and her own spell ends it after it is cast.
	e.refill()
	rival := startWaveEncounter(t, e, false)
	e.cast("invisibility", 2, e.mira)
	if e.actorOf(e.mira).SpellInvisible != srd521.InvisibilitySource {
		t.Fatalf("actor: %+v", e.actorOf(e.mira))
	}
	if hit := e.endTurnWith(20); len(hit.NPC) != 1 || !slices.Contains(hit.NPC[0].Disadvantage, srd521.TargetInvisible) {
		t.Fatalf("NPC attack: %+v", hit.NPC)
	}
	e.cast("fire-bolt", 0, rival)
	if e.concentrating() != "" || e.actorOf(e.mira).SpellInvisible != "" {
		t.Fatalf("a spell did not end Invisibility: %s", e.concentrating())
	}
	if hit := e.endTurnWith(20); slices.Contains(hit.NPC[0].Disadvantage, srd521.TargetInvisible) {
		t.Fatalf("still Invisible: %+v", hit.NPC)
	}
	// Greater Invisibility survives a spell.
	e.cast("greater-invisibility", 4, e.mira)
	e.endTurnWith(20)
	e.cast("fire-bolt", 0, rival)
	if e.concentrating() != "greater-invisibility" || e.actorOf(e.mira).SpellInvisible != srd521.GreaterInvisibilitySource {
		t.Fatal("Greater Invisibility ended")
	}
	if hit := e.endTurnWith(20); !slices.Contains(hit.NPC[0].Disadvantage, srd521.TargetInvisible) {
		t.Fatalf("Greater Invisibility: %+v", hit.NPC)
	}
	// Ending Concentration ends the condition: nothing was saved on the actor.
	e.action(srd521.EndConcentration)
	if e.actorOf(e.mira).SpellInvisible != "" || e.actorOf(e.mira).Conditions.Has(srd521.ConditionInvisible) {
		t.Fatal("Invisible outlived Concentration")
	}
}

func TestIntegrationFlySpeed(t *testing.T) {
	e := newCircleEnv(t, "Fly")
	e.entitle("fly")
	if p := e.prepare(e.spell("fly", 4)); !p.Available || p.MaxTargets != 2 {
		t.Fatalf("preview: %+v", p)
	}
	e.cast("fly", 3, e.mira)
	if s := e.sheetOf(e.mira); s.FlySpeed != srd521.FlySpeedFeet {
		t.Fatalf("fly speed %d", s.FlySpeed)
	}
	e.action(srd521.EndConcentration)
	if s := e.sheetOf(e.mira); s.FlySpeed != 0 {
		t.Fatalf("after concentration: %d", s.FlySpeed)
	}
}

func TestIntegrationTirelessTemporaryHitPoints(t *testing.T) {
	f := newResourceTable(t, "ranger", 10, 8)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(jsonb_set(stats,'{srd521,abilities,wisdom}','16'),'{srd521,skills}','["athletics","perception","stealth","survival"]') WHERE id=$1`, f.actor)
	tireless := game.ActionIntent{Kind: srd521.TirelessKind}
	temp := func() int {
		return f.number(`SELECT COALESCE((stats#>>'{srd521_temp_hp,amount}')::int,0) FROM player_characters WHERE id=$1`, f.actor)
	}
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(tireless)
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: srd521.FeatureTireless, Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "magic-action", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	if p := f.previewIntent(game.ActionIntent{Kind: srd521.TirelessKind, EntryID: "forged"}); p.Available {
		t.Fatal("forged entry offered")
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{4}, actionStages...)
	request, result := f.races(request, 4)
	// d8 4 + Wisdom 3 = 7, HP unchanged.
	r := receiptAs[srd521.TirelessReceipt](t, result)
	hp := f.hp()
	if r.Die != 4 || r.TempHP.After != 7 || temp() != 7 || r.UsesAfter != 2 || f.ledger().TirelessSpent != 1 {
		t.Fatalf("Tireless: %+v temp=%d", r, temp())
	}
	f.replays(request, result)
	// A second use with a pool waits for the Ranger's choice: d8 1 + 3 = 4.
	offer := func() int {
		return f.number(`SELECT COALESCE((stats#>>'{srd521_temp_hp_offer,amount}')::int,0) FROM player_characters WHERE id=$1`, f.actor)
	}
	if r := receiptAs[srd521.TirelessReceipt](t, f.roll(f.request(f.previewIntent(tireless), uuid.Nil), 1)); r.TempHP.Kept != srd521.KeptPending || temp() != 7 || offer() != 4 || f.hp() != hp {
		t.Fatalf("pending: %+v", r)
	}
	keep := game.ActionIntent{Kind: srd521.TempHPChoice, EntryID: srd521.TempHPKeep}
	before = campaignSnapshot(t, f.campaign)
	if p := f.previewIntent(keep); !p.Available || len(p.Costs) != 0 || !strings.Contains(p.Options[0], "Keep your 7") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("choice preview: %+v", p)
	}
	choice := f.request(f.previewIntent(keep), uuid.Nil)
	f.rollsBack(choice, nil, actionStages...)
	choice, chosen := f.races(choice)
	if r := receiptAs[srd521.TempHPChoiceReceipt](t, chosen); r.Kept != srd521.KeptOld || temp() != 7 || offer() != 0 {
		t.Fatalf("keep: %+v", r)
	}
	f.replays(choice, chosen)
	if p := f.previewIntent(keep); p.Available {
		t.Fatal("a settled choice offered again")
	}
	// A waiting offer ends with a completed Long Rest too.
	f.roll(f.request(f.previewIntent(tireless), uuid.Nil), 1)
	if offer() != 4 {
		t.Fatalf("second offer: %d", offer())
	}
	// A Short Rest and a stopped Long Rest keep the pool; a completed Long
	// Rest ends it and restores every use. Tireless takes one Exhaustion level
	// on each Short Rest (#1001), and a completed Long Rest takes one too.
	tired := srd521.Exhaustion{Levels: []srd521.ExhaustionLevel{{ID: "a", Source: "srd-5.2.1:content/test/heat"}, {ID: "b", Source: "srd-5.2.1:content/test/heat"}, {ID: "c", Source: "srd-5.2.1:content/test/heat"}}}
	raw, err := json.Marshal(tired)
	if err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_exhaustion}',$2::jsonb) WHERE id=$1`, f.actor, raw)
	exhaustion := func() int {
		return f.number(`SELECT COALESCE(jsonb_array_length(stats#>'{srd521_exhaustion,levels}'),0) FROM player_characters WHERE id=$1`, f.actor)
	}
	short := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest}), uuid.Nil))
	if exhaustion() != 2 || !strings.Contains(short.Narrative, "Exhaustion level 3 to 2") {
		t.Fatalf("Short Rest with Tireless: %d %s", exhaustion(), short.Narrative)
	}
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest, EntryID: "stopped-after-3"}), uuid.Nil))
	if temp() != 7 || f.ledger().TirelessSpent != 3 || exhaustion() != 1 {
		t.Fatalf("after rests: temp=%d spent=%d exhaustion=%d", temp(), f.ledger().TirelessSpent, exhaustion())
	}
	f.exec(`UPDATE campaign_time SET day=day+1 WHERE campaign_id=$1`, f.campaign)
	rest := f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.LongRest}), uuid.Nil))
	if temp() != 0 || offer() != 0 || f.ledger().TirelessSpent != 0 || receiptAs[srd521.EffectReceipt](t, rest).TempHPRemoved != 7 || !strings.Contains(rest.Narrative, "7 Temporary Hit Points ended") {
		t.Fatalf("Long Rest: temp=%d %s", temp(), rest.Narrative)
	}
	if exhaustion() != 0 || f.number(`SELECT (stats ? 'srd521_exhaustion')::int FROM player_characters WHERE id=$1`, f.actor) != 0 || !strings.Contains(rest.Narrative, "Exhaustion level 1 to 0") {
		t.Fatalf("Long Rest Exhaustion: %d %s", exhaustion(), rest.Narrative)
	}
	// A level 9 Ranger has no Tireless.
	nine := newResourceTable(t, "ranger", 9, 8)
	nine.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,skills}','["athletics","perception","stealth","survival"]') WHERE id=$1`, nine.actor)
	if p := nine.previewIntent(tireless); p.Available || !strings.Contains(p.Reason, "level 10") {
		t.Fatalf("level 9: %+v", p)
	}
}

func hasCapability(sheet *srd521.CharacterSheet, id string) bool {
	return slices.ContainsFunc(sheet.Capabilities, func(c srd521.Capability) bool { return c.ID == id })
}

// engineRequest confirms an available preview as it is.
func engineRequest(p *game.ActionPreview) engine.PreparedAction {
	return engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
}

func TestIntegrationTirelessShortRestExhaustion(t *testing.T) {
	for _, level := range []int{9, 10} {
		t.Run(fmt.Sprint(level), func(t *testing.T) {
			f := newResourceTable(t, "ranger", level, 8)
			f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,skills}','["athletics","perception","stealth","survival"]') || '{"srd521_exhaustion":{"levels":[{"id":"heat","source":"srd-5.2.1:content/test/heat"}]}}' WHERE id=$1`, f.actor)
			rest := game.ActionIntent{Kind: srd521.ShortRest}
			before := campaignSnapshot(t, f.campaign)
			p := f.previewIntent(rest)
			if !p.Available || campaignSnapshot(t, f.campaign) != before {
				t.Fatalf("not an inert Short Rest preview: %+v", p)
			}
			req := f.request(p, uuid.Nil)
			f.rollsBack(req, nil, actionStages...)
			req, result := f.races(req)
			r := receiptAs[srd521.EffectReceipt](t, result)
			remaining := f.number(`SELECT COALESCE(jsonb_array_length(stats#>'{srd521_exhaustion,levels}'),0) FROM player_characters WHERE id=$1`, f.actor)
			if level == 9 {
				if r.Exhaustion != nil || remaining != 1 {
					t.Fatalf("level 9 received Tireless: %+v", r.Exhaustion)
				}
			} else {
				if r.Exhaustion == nil || r.Exhaustion.Source != srd521.TirelessExhaustionSource || r.Exhaustion.Before != 1 || r.Exhaustion.After != 0 || remaining != 0 {
					t.Fatalf("level 10 did not remove one level: %+v", r.Exhaustion)
				}
			}
			f.replays(req, result)
			if level == 10 {
				next := receiptAs[srd521.EffectReceipt](t, f.roll(f.request(f.previewIntent(rest), uuid.Nil)))
				if next.Exhaustion != nil {
					t.Fatalf("zero floor: %+v", next.Exhaustion)
				}
			}
		})
	}
}
