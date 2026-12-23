//go:build integration

package handlers_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// harm has Mira save against a declared effect of 2d6 damage of kind, half on a
// success, with the dice showing faces.
func (e *circleEnv) harm(kind string, faces ...int) srd521.SaveDamageReceipt {
	e.t.Helper()
	e.feature().declare(`{"id":"harm","ability":"strength","dc":20,"dc_known":true,"on_success":"half","damage_type":"` + kind + `","dice_count":2,"die_sides":6}`)
	e.dice.queue = faces
	defer func() { e.dice.queue = nil }()
	return receiptAs[srd521.SaveDamageReceipt](e.t, e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.SaveDamageResolve, EntryID: "harm"})))
}

// afflict tries to give a character a condition from a trusted source.
func (e *circleEnv) afflict(id uuid.UUID, condition string) bool {
	e.t.Helper()
	instance := srd521.ConditionInstance{ID: condition + "-1", Condition: condition, Source: "srd-5.2.1:content/test"}
	if condition != srd521.ConditionPoisoned {
		instance.Creator = uuid.NewString()
	}
	applied := false
	e.must(e.inTx(func(tx pgx.Tx) error {
		r, err := engine.ApplyConditionInstance(context.Background(), tx, e.campaign, id, nil, instance, e.dice)
		applied = err == nil && r.Applied
		return err
	}))
	return applied
}

func TestIntegrationForesight(t *testing.T) {
	e := newCircleEnv(t, "Foresight")
	e.entitle(srd521.ForesightSpell)
	e.promoteTo(17)
	e.unavailable(srd521.ForesightSpell, 8, "level 9")
	e.setClock(1000)
	cast := e.cast(srd521.ForesightSpell, 9, e.bram)
	if cast.TimeAfter != 1060 || cast.After != nil || !strings.Contains(cast.Results[0].Outcome, "Advantage on D20 Tests") {
		t.Fatalf("cast: %+v", cast)
	}
	if e.sheetOf(e.mira).Wards != (srd521.Wards{}) || e.sheetOf(e.bram).Wards.Foresight == "" || !e.capability(e.bram, srd521.ForesightSpell) {
		t.Fatal("not on exactly the target")
	}
	// Casting it again ends the first.
	e.refill()
	e.cast(srd521.ForesightSpell, 9, e.mira)
	if e.sheetOf(e.bram).Wards.Foresight != "" || e.sheetOf(e.mira).Wards.Foresight == "" {
		t.Fatal("the earlier Foresight did not end")
	}
	e.dice.queue = []int{4, 17}
	if check := e.checkOf(e.mira, srd521.AbilityCheck, "dexterity", "stealth"); check.Mode != "advantage" || !slices.Contains(check.SourceIDs, srd521.SourceID(srd521.ForesightSpell)) {
		t.Fatalf("check: %+v", check)
	}
	e.dice.queue = []int{4, 17}
	if save := e.save("dexterity"); save.Mode != "advantage" || !slices.Contains(save.AdvantageFrom, srd521.ForesightAdvantage) {
		t.Fatalf("save: %+v", save)
	}
	e.dice.queue = nil
	// In a fight: Mira's attack rolls have Advantage and the Rival's against her
	// have Disadvantage.
	rival := startWaveEncounter(t, e, false)
	e.dice.queue = []int{2, 15}
	if hit := e.cast("shocking-grasp", 0, rival); hit.Total == 0 {
		t.Fatalf("attack: %+v", hit)
	}
	e.dice.queue = nil
	p, _ := e.turnWith(3, 19, 4)
	if len(p.NPC) != 1 || p.NPC[0].Outcome != "miss" || !slices.Contains(p.NPC[0].Disadvantage, srd521.ForesightDisadvantage) || !slices.Contains(p.NPC[0].SourceIDs, srd521.SourceID(srd521.ForesightSpell)) {
		t.Fatalf("attack on Mira: %+v", p.NPC)
	}
}

func TestIntegrationMindBlank(t *testing.T) {
	e := newCircleEnv(t, "Mind Blank")
	e.entitle(srd521.MindBlankSpell)
	e.promoteTo(17)
	e.setClock(0)
	hurt := e.harm("psychic", 6, 4, 2)
	if hurt.Outcome != "failure" || e.casterHP() != "112" {
		t.Fatalf("before: %+v hp %s", hurt, e.casterHP())
	}
	e.cast(srd521.MindBlankSpell, 8, e.mira)
	if blank := e.harm("psychic", 6, 4, 2); e.casterHP() != "112" || blank.Resistance == nil || !strings.Contains(blank.Resistance.Reason, "Mind Blank") {
		t.Fatalf("Psychic damage: %+v hp %s", blank, e.casterHP())
	}
	if e.harm("fire", 6, 4, 2); e.casterHP() != "102" {
		t.Fatalf("Fire damage: hp %s", e.casterHP())
	}
	if e.afflict(e.mira, srd521.ConditionCharmed) || !e.afflict(e.bram, srd521.ConditionCharmed) || !e.afflict(e.mira, srd521.ConditionFrightened) {
		t.Fatal("Charmed immunity is not on exactly the target")
	}
	e.setClock(srd521.MindBlankSeconds)
	if !e.afflict(e.mira, srd521.ConditionCharmed) {
		t.Fatal("the immunity outlived its 24 hours")
	}
}

func TestIntegrationHeroesFeast(t *testing.T) {
	e := newCircleEnv(t, "Heroes' Feast")
	e.entitle(srd521.HeroesFeastSpell)
	e.setClock(0)
	e.unavailable(srd521.HeroesFeastSpell, 6, "gem-encrusted bowl")
	e.give(e.mira, "Bowl", 1, `{"srd521_id":"gem-encrusted-bowl","value_gp":1000}`)
	max := e.maxHP()
	bram := e.vitals(e.bram)
	if p := e.prepare(e.spell(srd521.HeroesFeastSpell, 6)); !p.Available || p.MaxTargets != 2 && p.MaxTargets != 12 || !strings.Contains(strings.Join(p.Options, " "), "the hour the guests eat") {
		t.Fatalf("preview: %+v", p)
	}
	e.dice.queue = []int{7, 4, 2, 1}
	cast := e.cast(srd521.HeroesFeastSpell, 6, e.mira, e.bram)
	e.dice.queue = nil
	if cast.TimeAfter != 600+3600 || len(cast.Results) != 2 || !strings.Contains(cast.Results[0].Outcome, "(7 + 4) = 11") || e.quantity("Bowl") != "0" || e.maxHP() != max+11 || e.vitals(e.bram) == bram {
		t.Fatalf("cast: %+v max %d", cast, e.maxHP())
	}
	sheet := e.sheetOf(e.mira)
	if sheet.Wards.Feast == "" || !slices.ContainsFunc(sheet.MaxHP.Derivation, func(term srd521.Term) bool { return term.Label == "Heroes' Feast" && term.Value == 11 }) {
		t.Fatalf("sheet: %+v", sheet.MaxHP)
	}
	hp := e.parseHP(e.casterHP())
	if e.harm("poison", 6, 4, 2); e.parseHP(e.casterHP()) != hp-5 {
		t.Fatalf("Poison damage: %d to %s", hp, e.casterHP())
	}
	if e.afflict(e.mira, srd521.ConditionPoisoned) || e.afflict(e.mira, srd521.ConditionFrightened) || !e.afflict(e.mira, srd521.ConditionCharmed) {
		t.Fatal("condition immunities")
	}
	// The day ends: the maximum drops back and current Hit Points with it.
	e.setClock(cast.TimeAfter + srd521.HeroesFeastSeconds - 60)
	e.refill()
	e.cast("prayer-of-healing", 2, e.mira)
	if e.maxHP() != max || e.sheetOf(e.mira).Wards.Feast != "" || e.vitals(e.bram) != bram {
		t.Fatalf("after 24 hours: max %d, Bram %s", e.maxHP(), e.vitals(e.bram))
	}
}

func TestIntegrationHolyAura(t *testing.T) {
	e := newCircleEnv(t, "Holy Aura")
	e.entitle(srd521.HolyAuraSpell)
	e.promoteTo(17)
	e.unavailable(srd521.HolyAuraSpell, 8, "reliquary")
	e.give(e.mira, "Reliquary", 1, `{"srd521_id":"reliquary","value_gp":1000}`)
	zombie := e.startRoster("Zombie", srd521.FoeZombie, 200, 5)
	cast := e.cast(srd521.HolyAuraSpell, 8, e.mira)
	if cast.After == nil || e.concentrating() != srd521.HolyAuraSpell || e.quantity("Reliquary") != "1" {
		t.Fatalf("cast: %+v", cast)
	}
	// Both d20s count now: the lower one misses.
	p, _ := e.turnWith(3, 19, 2)
	if len(p.NPC) != 1 || p.NPC[0].Outcome != "miss" || p.NPC[0].HolyAura != nil || !slices.Contains(p.NPC[0].Disadvantage, srd521.HolyAuraDisadvantage) {
		t.Fatalf("miss: %+v", p.NPC)
	}
	// 19 and 18 hit for 1d8. Mira's Concentration save has Advantage: 1 and 15.
	// The Zombie then fails its Constitution save and is Blinded.
	p, narrative := e.turnWith(3, 19, 18, 3, 1, 15, 2)
	rebuke := p.NPC[0].HolyAura
	if rebuke == nil || rebuke.Outcome != "failure" || rebuke.DC != 16 && rebuke.DC != 17 || !e.actorOf(zombie).Has(srd521.ConditionBlinded) || !strings.Contains(narrative, "Holy Aura: the attacker fails") || e.concentrating() != srd521.HolyAuraSpell {
		t.Fatalf("hit: %+v rebuke %+v %s", p.NPC, rebuke, narrative)
	}
	// It is Blinded through its next turn, then no longer.
	e.turnWith(1)
	if e.actorOf(zombie).Has(srd521.ConditionBlinded) {
		t.Fatal("Blinded outlived the end of its next turn")
	}
}

func TestIntegrationHolyAuraSparesOtherCreatures(t *testing.T) {
	e := newCircleEnv(t, "Holy Aura and a Rival")
	e.entitle(srd521.HolyAuraSpell)
	e.promoteTo(17)
	e.give(e.mira, "Reliquary", 1, `{"srd521_id":"reliquary","value_gp":1000}`)
	rival := startWaveEncounter(t, e, false)
	e.cast(srd521.HolyAuraSpell, 8, e.mira)
	p, _ := e.turnWith(20)
	if len(p.NPC) != 1 || p.NPC[0].Outcome == "miss" || p.NPC[0].HolyAura != nil || e.actorOf(rival).Has(srd521.ConditionBlinded) {
		t.Fatalf("hit: %+v", p.NPC)
	}
}

func TestIntegrationSpiderClimb(t *testing.T) {
	e := newCircleEnv(t, "Spider Climb")
	e.entitle(srd521.SpiderClimbSpell)
	if p := e.prepare(e.spell(srd521.SpiderClimbSpell, 3)); p.MaxTargets != 2 {
		t.Fatalf("level 3: %+v", p)
	}
	startWaveEncounter(t, e, false)
	cast := e.cast(srd521.SpiderClimbSpell, 2, e.mira)
	if e.encounter().Budget.Action || cast.After == nil || !e.capability(e.mira, srd521.SpiderClimbSpell) {
		t.Fatalf("cast in a fight: %+v", cast)
	}
}

// A created Sorcerer's Climb Speed becomes its Speed while the spell lasts.
func TestIntegrationSpiderClimbSpeed(t *testing.T) {
	e := createdSpecies(t, "sorcerer", "sage", "a", "dwarf", "")
	e.levelled(3, "sorcerer", 6)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,spells,-1}','"spider-climb"') WHERE id=$1`, e.mira)
	e.cast(srd521.SpiderClimbSpell, 2, e.mira)
	if sheet := e.sheetOf(e.mira); sheet.ClimbSpeed != 30 || sheet.WalkingSpeed() != 30 {
		t.Fatalf("Climb Speed %d", sheet.ClimbSpeed)
	}
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: srd521.EndConcentration}))
	if e.sheetOf(e.mira).ClimbSpeed != 0 {
		t.Fatal("the Climb Speed outlived Concentration")
	}
}

// Protection from Poison halves Poison damage, not only on the sheet.
func TestIntegrationProtectionFromPoisonDamage(t *testing.T) {
	e := newCircleEnv(t, "Protection from Poison damage")
	e.entitle(srd521.ProtectionFromPoisonSpell)
	hp := e.parseHP(e.casterHP())
	e.harm("poison", 6, 4, 2)
	if got := e.parseHP(e.casterHP()); got != hp-10 {
		t.Fatalf("unprotected: %d to %d", hp, got)
	}
	e.cast(srd521.ProtectionFromPoisonSpell, 2, e.mira)
	e.harm("poison", 6, 4, 2)
	if got := e.parseHP(e.casterHP()); got != hp-15 {
		t.Fatalf("protected: %d to %d", hp-10, got)
	}
}
