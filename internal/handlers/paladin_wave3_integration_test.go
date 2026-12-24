//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"git.subcult.tv/subculture-collective/edda/pkg/api"
	"github.com/google/uuid"
)

// #953: Flame Strike deals Fire and Radiant dice that both grow with the slot,
// half of each on a success, to creatures only.
func TestIntegrationFlameStrike(t *testing.T) {
	e := newCircleEnv(t, "Flame Strike")
	b := e.creature("Ghoul B", 200, 40, "none")
	e.area("flame-strike", areaOptions{distance: 60, size: 10, creatures: []uuid.UUID{b}})
	e.unavailable("flame-strike", 4, "level 5")
	// Not a Sphere larger or farther than the source allows.
	for name, o := range map[string]areaOptions{
		"too far":   {distance: 61, size: 10, creatures: []uuid.UUID{b}},
		"too big":   {distance: 60, size: 20, creatures: []uuid.UUID{b}},
		"too small": {distance: 60, size: 5, creatures: []uuid.UUID{b}},
	} {
		e.area("flame-strike", o)
		if p := e.prepare(e.spell("flame-strike", 5)); p.Available {
			t.Fatalf("%s: offered", name)
		}
	}
	e.area("flame-strike", areaOptions{distance: 60, size: 10, creatures: []uuid.UUID{b}})
	// d20 3 + Dexterity 1 fails DC 15: all of 5d6 Fire and 5d6 Radiant (3 each).
	cast := e.cast("flame-strike", 5, e.mira)
	if len(cast.Dice) != 10 || cast.Total != 30 || e.hp(b) != "170" || !strings.Contains(cast.Results[0].Outcome, "15 fire and 15 radiant") {
		t.Fatalf("Flame Strike: %+v hp=%s", cast, e.hp(b))
	}
	// A level 6 slot adds 1d6 to each type.
	if up := e.cast("flame-strike", 6, e.mira); len(up.Dice) != 12 || up.Total != 36 || e.hp(b) != "134" {
		t.Fatalf("slot 6: %+v hp=%s", up, e.hp(b))
	}
	// A success takes half of each type; the d20 showing 20 makes every d6 a 6.
	e.refill()
	e.dice.face = 20
	if half := e.cast("flame-strike", 5, e.mira); half.Total != 60 || !strings.Contains(half.Results[0].Outcome, "15 fire and 15 radiant") || e.hp(b) != "104" {
		t.Fatalf("save: %+v hp=%s", half, e.hp(b))
	}
}

func (e *circleEnv) rule(key string, value any) {
	e.t.Helper()
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY[$2::text],$3::jsonb) WHERE id=$1`, e.mira, key, e.encode(value))
}

// #959: Thaumaturgy's options, a cap of three one-minute effects, and a voice
// that gives Advantage on Charisma (Intimidation) checks only.
func TestIntegrationThaumaturgy(t *testing.T) {
	e := newCircleEnv(t, "Thaumaturgy")
	e.unavailable("thaumaturgy", 0, "Choose")
	e.unavailable("thaumaturgy:invisible-hand", 0, "Choose")
	e.unavailable("thaumaturgy:voice", 1, "no slot")
	if before := e.checkOf(e.mira, "ability-check", "charisma", "intimidation"); before.Mode != "ordinary" {
		t.Fatalf("before: %+v", before)
	}
	// An instant option keeps nothing and a locked door stays locked.
	hand := e.cast("thaumaturgy:hand", 0, e.mira)
	if !strings.Contains(hand.Results[0].Outcome, "a locked one does not budge") || hand.SlotLevel != 0 {
		t.Fatalf("hand: %+v", hand)
	}
	voice := e.cast("thaumaturgy:voice", 0, e.mira)
	if !strings.Contains(voice.Results[0].Outcome, "Advantage on Charisma (Intimidation)") {
		t.Fatalf("voice: %+v", voice)
	}
	boosted := e.checkOf(e.mira, "ability-check", "charisma", "intimidation")
	if boosted.Mode != "advantage" || !slices.Contains(boosted.AdvantageFrom, srd521.BoomingVoiceAdvantage) {
		t.Fatalf("intimidation: %+v", boosted)
	}
	// No other Charisma check gets it.
	if other := e.checkOf(e.mira, "ability-check", "charisma", "persuasion"); other.Mode != "ordinary" {
		t.Fatalf("persuasion: %+v", other)
	}
	e.cast("thaumaturgy:eyes", 0, e.mira)
	e.cast("thaumaturgy:tremors", 0, e.mira)
	// A fourth one-minute effect is refused; an instant one is not.
	e.unavailable("thaumaturgy:fire", 0, "three one-minute effects")
	e.cast("thaumaturgy:sound", 0, e.mira)
	if p := e.prepare(e.spell("thaumaturgy:fire", 0)); p.Available {
		t.Fatalf("fourth offered: %+v", p)
	}
	// A minute later the effects have ended.
	e.setClock(28800 + 61)
	if ok := e.prepare(e.spell("thaumaturgy:fire", 0)); !ok.Available {
		t.Fatalf("after a minute: %+v", ok)
	}
	if after := e.checkOf(e.mira, "ability-check", "charisma", "intimidation"); after.Mode != "ordinary" {
		t.Fatalf("expired: %+v", after)
	}
}

// #952: Commune answers a casting's questions from the GM's ruling, as a Ritual
// or in a minute, and each casting after the first since a Long Rest risks none.
func TestIntegrationCommune(t *testing.T) {
	e := newCircleEnv(t, "Commune")
	e.unavailable("commune", 5, "answers the GM has ruled")
	rule := func() {
		e.rule("srd521_commune", map[string]any{"profile": "commune-v1", "location_id": e.location, "answers": []string{"Yes", "No", "Unclear: the omen is mixed"}})
	}
	for name, answers := range map[string][]string{"none": {}, "four": {"Yes", "No", "Yes", "No"}, "long": {strings.Repeat("a", 81)}} {
		e.rule("srd521_commune", map[string]any{"profile": "commune-v1", "location_id": e.location, "answers": answers})
		if p := e.prepare(e.spell("commune", 5)); p.Available {
			t.Fatalf("%s: offered", name)
		}
	}
	rule()
	e.unavailable("commune", 4, "level 5")
	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("commune", 5)); !p.Available || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before || strings.Contains(e.encode(p), "Unclear") {
		t.Fatalf("preview: %+v", p)
	}
	first := e.cast("commune", 5, e.mira)
	if len(first.Results) != 3 || first.Results[0].Outcome != "Yes" || first.Results[2].Outcome != "Unclear: the omen is mixed" || len(first.Dice) != 0 {
		t.Fatalf("first: %+v", first)
	}
	// The second casting needs answers of its own. Since a Long Rest it has a 25
	// percent chance of none: the d100 shows 3, so no answer comes.
	e.unavailable("commune:ritual", 0, "answers the GM has ruled")
	rule()
	second := e.cast("commune:ritual", 0, e.mira)
	if len(second.Results) != 1 || !strings.Contains(second.Results[0].Outcome, "no answer comes") || !strings.Contains(second.Results[0].Outcome, "25 percent") {
		t.Fatalf("second: %+v", second)
	}
	e.dice.face = 90
	rule()
	third := e.cast("commune:ritual", 0, e.mira)
	if len(third.Results) != 3 || third.Results[0].Outcome != "Yes" {
		t.Fatalf("third: %+v", third)
	}
}

// #927: Protection from Poison ends the Poisoned condition from every source,
// leaves other conditions, and for an hour gives Poison Resistance.
func TestIntegrationProtectionFromPoison(t *testing.T) {
	e := newRangerEnv(t, "Protection from Poison", "protection-from-poison")
	e.unavailable("protection-from-poison", 1, "level 2")
	e.setClock(1000)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, e.bram, `{"instances":[{"id":"p1","condition":"poisoned","source":"srd-5.2.1:content/spells/ray-of-sickness"},{"id":"p2","condition":"poisoned","source":"srd-5.2.1:content/spells/stinking-cloud"},{"id":"b1","condition":"blinded","source":"srd-5.2.1:content/spells/color-spray"}]}`)
	warded := func(id uuid.UUID) bool {
		return slices.ContainsFunc(e.sheetOf(id).Resistances, func(s srd521.ResistanceSource) bool {
			return s.Name == "Protection from Poison" && s.DamageType == "poison"
		})
	}
	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("protection-from-poison", 2)); !p.Available || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	cast := e.cast("protection-from-poison", 2, e.bram)
	if !strings.Contains(cast.Results[0].Outcome, "no longer Poisoned") || cast.After != nil {
		t.Fatalf("cast: %+v", cast)
	}
	remaining := e.scalar(`SELECT string_agg(i->>'condition',',') FROM player_characters,jsonb_array_elements(stats#>'{srd521_conditions,instances}') i WHERE id=$1`, e.bram)
	if remaining != "blinded" {
		t.Fatalf("conditions left: %q", remaining)
	}
	if !warded(e.bram) || warded(e.mira) {
		t.Fatal("Poison Resistance not on exactly the target")
	}
	if !srd521.ProtectionFromPoisonSaveAdvantage(true, "poisoned") || srd521.ProtectionFromPoisonSaveAdvantage(true, "charmed") || srd521.ProtectionFromPoisonSaveAdvantage(false, "poisoned") {
		t.Fatal("save advantage")
	}
	e.setClock(1000 + 3600)
	if warded(e.bram) {
		t.Fatal("outlived its hour")
	}
	// Nothing to end still casts: the ward is the rest of the spell.
	e.refill()
	again := e.cast("protection-from-poison", 2, e.mira)
	if !strings.Contains(again.Results[0].Outcome, "no Poisoned condition to end") || !warded(e.mira) {
		t.Fatalf("again: %+v", again)
	}
}

// diamond gives the caster a diamond of gp worth.
func (e *circleEnv) diamond(gp int) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Diamond','misc','common',1,$3::jsonb) RETURNING id`, e.campaign, e.mira, `{"srd521_id":"diamond","value_gp":`+strconv.Itoa(gp)+`}`).Scan(&id))
	return id
}

// kill records Bram's death at campaign second diedAt with the given ruling.
func (e *circleEnv) kill(diedAt int, ruling map[string]any) {
	e.t.Helper()
	e.exec(`UPDATE player_characters SET hp=0,stats=jsonb_set(jsonb_set(stats,'{srd521_death_saves}','{"failures":3,"dead":true}'::jsonb),'{srd521_death}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(map[string]any{"profile": "death-v1", "died_at": diedAt, "cause": "damage"}))
	if ruling != nil {
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_resurrection}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(ruling))
	}
}

func resurrection(undead, willing, vital bool) map[string]any {
	return map[string]any{"profile": "resurrection-v1", "undead_at_death": undead, "spirit_willing": willing, "vital_parts_intact": vital}
}

// #947, #948: Raise Dead returns a creature dead up to 10 days (Gentle Repose
// days do not count) and takes a -4 penalty that each Long Rest reduces by 1.
func TestIntegrationRaiseDead(t *testing.T) {
	e := newCircleEnv(t, "Raise Dead")
	const day = 86400
	e.setClock(20 * day)
	e.kill(20*day-9*day, resurrection(false, true, true))
	e.unavailable("raise-dead", 5, "diamond")
	e.diamond(499)
	e.unavailable("raise-dead", 5, "diamond")
	diamond := e.diamond(500)
	e.unavailable("raise-dead", 4, "level 5")
	if p := e.prepare(e.spell("raise-dead", 5)); !p.Available || len(p.Targets) != 1 || !strings.Contains(p.Targets[0].Label, "dead") {
		t.Fatalf("a 9 day old death: %+v", p)
	}
	// Every fact is required and independently refuses.
	for name, change := range map[string]func(){
		"11 days":    func() { e.kill(20*day-11*day, resurrection(false, true, true)) },
		"undead":     func() { e.kill(20*day-day, resurrection(true, true, true)) },
		"refuses":    func() { e.kill(20*day-day, resurrection(false, false, true)) },
		"no head":    func() { e.kill(20*day-day, resurrection(false, true, false)) },
		"no ruling":  func() { e.kill(20*day-day, nil) },
		"bad fields": func() { e.kill(20*day-day, map[string]any{"profile": "resurrection-v1", "undead_at_death": false}) },
	} {
		e.exec(`UPDATE player_characters SET stats=stats-'srd521_resurrection' WHERE id=$1`, e.bram)
		change()
		if p := e.prepare(e.spell("raise-dead", 5)); p.Available {
			t.Fatalf("%s: offered", name)
		}
	}
	// Days under Gentle Repose don't count: dead 15 days, 8 of them preserved.
	e.kill(20*day-15*day, resurrection(false, true, true))
	if p := e.prepare(e.spell("raise-dead", 5)); p.Available {
		t.Fatal("15 days offered")
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_gentle_repose}',$2::jsonb) WHERE id=$1`, e.bram, e.encode([]map[string]any{{"cast_id": uuid.NewString(), "started_at": 20*day - 14*day, "expires_at": 20*day - 6*day}}))
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_poisoned_note}','1'::jsonb) WHERE id=$1`, e.bram)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, e.bram, `{"instances":[{"id":"p1","condition":"poisoned","source":"srd-5.2.1:content/spells/ray-of-sickness"},{"id":"b1","condition":"blinded","source":"srd-5.2.1:content/spells/color-spray"}]}`)
	before := campaignSnapshot(t, e.campaign)
	preview := e.prepare(e.spell("raise-dead", 5))
	if !preview.Available || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview: %+v", preview)
	}
	if raw := e.encode(preview); strings.Contains(raw, "resurrection") || strings.Contains(raw, "died_at") {
		t.Fatalf("preview disclosed a fact: %s", raw)
	}
	cast := e.cast("raise-dead", 5, e.bram)
	if e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.bram) != "1" || e.scalar(`SELECT quantity::text FROM items WHERE id=$1`, diamond) != "0" || !strings.Contains(cast.Results[0].Outcome, "-4 penalty") {
		t.Fatalf("cast: %+v", cast)
	}
	if got := e.scalar(`SELECT string_agg(i->>'condition',',') FROM player_characters,jsonb_array_elements(stats#>'{srd521_conditions,instances}') i WHERE id=$1`, e.bram); got != "blinded" {
		t.Fatalf("poison not neutralized or blindness lost: %q", got)
	}
	if got := e.scalar(`SELECT concat_ws(' ',stats->>'srd521_death',stats->>'srd521_resurrection',stats->>'srd521_gentle_repose') FROM player_characters WHERE id=$1`, e.bram); got != "" {
		t.Fatalf("revival facts left: %q", got)
	}
	// The penalty takes 4 from every D20 Test, never as Disadvantage.
	if sheet := e.sheetOf(e.bram); sheet.RaiseDeadPenalty != 4 {
		t.Fatalf("sheet penalty: %d", sheet.RaiseDeadPenalty)
	}
	base := e.checkOf(e.mira, "ability-check", "strength", "athletics").Modifier.Value
	penalised := e.checkOf(e.bram, "ability-check", "strength", "athletics")
	if penalised.Mode != "ordinary" || !slices.Contains(penalised.SourceIDs, "srd-5.2.1:content/spells/raise-dead") || !slices.ContainsFunc(penalised.Modifier.Derivation, func(t srd521.Term) bool { return t.Value == -4 }) {
		t.Fatalf("check: %+v (Mira %d)", penalised, base)
	}
}

// #948: only the revived character's own completed Long Rest reduces the
// penalty, by one each, and it ends at 0.
func TestIntegrationRaiseDeadPenaltyEndsWithLongRests(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_raise_dead_penalty}',$2::jsonb) WHERE id=$1`, f.actor, `{"penalty":4,"cast_id":"c1"}`)
	if f.sheet().RaiseDeadPenalty != 4 {
		t.Fatalf("sheet: %d", f.sheet().RaiseDeadPenalty)
	}
	// A Short Rest changes nothing.
	f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if f.sheet().RaiseDeadPenalty != 4 {
		t.Fatal("a Short Rest changed it")
	}
	for want := 3; want >= 0; want-- {
		f.exec(`UPDATE player_characters SET stats=stats#-'{srd521,features,last_long_rest}' WHERE id=$1`, f.actor)
		rest := f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
		if rest.RaiseDead == nil || rest.RaiseDead.After != want || f.sheet().RaiseDeadPenalty != want {
			t.Fatalf("after a Long Rest: %+v sheet %d, want %d", rest.RaiseDead, f.sheet().RaiseDeadPenalty, want)
		}
	}
	if f.text(`SELECT (stats ? 'srd521_raise_dead_penalty')::text FROM player_characters WHERE id=$1`, f.actor) != "false" {
		t.Fatal("penalty kept at 0")
	}
	f.exec(`UPDATE player_characters SET stats=stats#-'{srd521,features,last_long_rest}' WHERE id=$1`, f.actor)
	if rest := f.restOnce(game.ActionIntent{Kind: srd521.LongRest}); rest.RaiseDead != nil {
		t.Fatalf("no penalty, yet: %+v", rest.RaiseDead)
	}
}

// #925: Prayer of Healing heals up to five of the owner's characters from one
// roll, and each is locked out until its own Long Rest completes.
func TestIntegrationPrayerOfHealing(t *testing.T) {
	e := newCircleEnv(t, "Prayer of Healing")
	e.exec(`UPDATE player_characters SET hp=3 WHERE id=$1`, e.bram)
	e.exec(`UPDATE player_characters SET hp=50 WHERE id=$1`, e.mira)
	e.unavailable("prayer-of-healing", 1, "level 2")
	before := campaignSnapshot(t, e.campaign)
	p := e.prepare(e.spell("prayer-of-healing", 3))
	if !p.Available || p.MaxTargets != 5 || len(p.Targets) != 2 || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before || !containsCost(p.Costs, "campaign-minute", 10) {
		t.Fatalf("preview: %+v", p)
	}
	// A level 3 slot rolls 3d8 (3 each) plus Wisdom +3 for every recipient.
	cast := e.cast("prayer-of-healing", 3, e.mira, e.bram)
	if cast.Total != 12 || len(cast.Dice) != 3 || cast.TimeAfter-cast.TimeBefore != 600 || len(cast.Results) != 2 {
		t.Fatalf("cast: %+v", cast)
	}
	if e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.bram) != "12" || e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira) != "62" {
		t.Fatal("Hit Points")
	}
	// Both are locked out now; a refusal doesn't say which.
	e.unavailable("prayer-of-healing", 2, "No eligible known target")
	// A Long Rest of its own opens the lock again: Bram's lock is cleared here,
	// as that rest does, and only Bram is offered.
	e.exec(`UPDATE player_characters SET stats=stats-'srd521_prayer_lock' WHERE id=$1`, e.bram)
	if p := e.prepare(e.spell("prayer-of-healing", 2)); !p.Available || len(p.Targets) != 1 {
		t.Fatalf("after Bram's rest: %+v", p)
	}
	// A dead character is never offered.
	e.kill(0, resurrection(false, true, true))
	e.unavailable("prayer-of-healing", 2, "No eligible known target")
}

// A Long Rest of the character's own ends the lockout.
func TestIntegrationPrayerLockEndsWithTheCharactersLongRest(t *testing.T) {
	f := newResourceTable(t, "paladin", 5, 16)
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_prayer_lock}',$2::jsonb) WHERE id=$1`, f.actor, `{"cast_id":"c1"}`)
	f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if f.text(`SELECT (stats ? 'srd521_prayer_lock')::text FROM player_characters WHERE id=$1`, f.actor) != "true" {
		t.Fatal("a Short Rest ended the lockout")
	}
	f.exec(`UPDATE player_characters SET stats=stats#-'{srd521,features,last_long_rest}' WHERE id=$1`, f.actor)
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if f.text(`SELECT (stats ? 'srd521_prayer_lock')::text FROM player_characters WHERE id=$1`, f.actor) != "false" {
		t.Fatal("a Long Rest kept the lockout")
	}
}

// holyWater gives the caster a flask of Holy Water of gp worth.
func (e *circleEnv) holyWater(gp int) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Holy Water','misc','common',1,$3::jsonb) RETURNING id`, e.campaign, e.mira, `{"srd521_id":"holy-water","value_gp":`+strconv.Itoa(gp)+`}`).Scan(&id))
	return id
}

// #913, #942: both wards are concentration spells. Protection from Evil and
// Good consumes priced Holy Water and names a recipient.
func TestIntegrationEvilWards(t *testing.T) {
	e := newCircleEnv(t, "Evil wards")
	e.unavailable("protection-from-evil-and-good", 1, "Holy Water")
	e.holyWater(24)
	e.unavailable("protection-from-evil-and-good", 1, "Holy Water")
	flask := e.holyWater(25)
	p := e.prepare(e.spell("protection-from-evil-and-good", 1))
	if !p.Available || len(p.Targets) != 2 || !containsCost(p.Costs, "holy-water", 1) {
		t.Fatalf("preview: %+v", p)
	}
	cast := e.cast("protection-from-evil-and-good", 1, e.bram)
	if cast.After == nil || cast.After.Spell != "protection-from-evil-and-good" || len(cast.After.RecipientIDs) != 1 || cast.After.RecipientIDs[0] != e.bram.String() || cast.After.ExpiresAt-cast.After.StartedAt != 600 || e.scalar(`SELECT quantity::text FROM items WHERE id=$1`, flask) != "0" {
		t.Fatalf("Protection: %+v", cast)
	}
	// Holy Water from the equipment list has its listed price, 25 GP.
	e.give(e.mira, "Bought Holy Water", 1, `{"srd521_item":"srd-5.2.1:content/items/holy-water/variant/standard","srd521_acquisition":{"kind":"purchase"}}`)
	e.cast("protection-from-evil-and-good", 1, e.bram)
	if left := e.quantity("Bought Holy Water"); left != "0" {
		t.Fatalf("bought Holy Water left: %s", left)
	}
	// Dispel Evil and Good is the caster's own, for a minute, with no priced
	// component; it replaces the earlier concentration.
	e.unavailable("dispel-evil-and-good", 4, "level 5")
	dispel := e.cast("dispel-evil-and-good", 5, e.mira)
	if dispel.After == nil || dispel.After.Spell != "dispel-evil-and-good" || dispel.After.ExpiresAt-dispel.After.StartedAt != 60 || len(dispel.After.RecipientIDs) != 0 || dispel.Before == nil {
		t.Fatalf("Dispel: %+v", dispel)
	}
}

// ring gives owner a platinum ring of gp worth.
func (e *circleEnv) ring(owner uuid.UUID, gp int) {
	e.t.Helper()
	e.give(owner, "Platinum ring", 1, `{"srd521_id":"platinum-ring","value_gp":`+strconv.Itoa(gp)+`}`)
}

// The caster of a Warding Bond can put the second ring of a pair on the target.
func TestIntegrationWardingBondFromAPair(t *testing.T) {
	e := newCircleEnv(t, "Warding Bond pair")
	e.unavailable("warding-bond", 2, "platinum ring")
	e.ring(e.mira, 50)
	if p := e.prepare(e.spell("warding-bond", 2)); len(p.Targets) != 0 {
		t.Fatalf("one ring for two: %+v", p.Targets)
	}
	e.exec(`UPDATE items SET quantity=2 WHERE player_character_id=$1 AND name='Platinum ring'`, e.mira)
	e.cast("warding-bond", 2, e.bram)
	if !slices.ContainsFunc(e.sheetOf(e.bram).Resistances, func(s srd521.ResistanceSource) bool { return s.Name == "Warding Bond" }) {
		t.Fatal("no bond")
	}
}

// fall makes actor fall feet and returns its receipt.
func (e *circleEnv) fall(actor uuid.UUID, feet int) srd521.FallReceipt {
	e.t.Helper()
	id := uuid.NewString()
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_fall}',$2::jsonb) WHERE id=$1`, actor, e.encode(map[string]any{"id": id, "height_feet": feet, "landing": "solid", "flying": false, "onto_creature": false, "fall_prevention": false}))
	return receiptAs[srd521.FallReceipt](e.t, e.confirm(e.request(game.ActionIntent{ActorID: actor, Kind: srd521.FallResolve, EntryID: id})))
}

// #931: a Warding Bond ends for good when its caster drops to 0 Hit Points or
// when the two come apart, and never resumes.
func TestIntegrationWardingBondEndsForGood(t *testing.T) {
	e := newCircleEnv(t, "Warding Bond ends")
	e.ring(e.mira, 50)
	e.ring(e.bram, 50)
	bonded := func() bool {
		return e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,warding_bond,target_id}' FROM player_characters WHERE id=$1`, e.mira) != ""
	}
	warded := func() bool {
		return slices.ContainsFunc(e.sheetOf(e.bram).Resistances, func(s srd521.ResistanceSource) bool { return s.Name == "Warding Bond" })
	}
	e.cast("warding-bond", 2, e.bram)
	if !bonded() || !warded() {
		t.Fatal("no bond")
	}
	// Beyond 60 feet the bond protects nothing, and the next damage to Bram ends
	// it for good: within 60 feet again it does not resume.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(61, "none", true)))
	if warded() {
		t.Fatal("bond at 61 feet")
	}
	e.fall(e.bram, 10)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))
	if bonded() || warded() {
		t.Fatal("the bond resumed after the two came together again")
	}
	// A bond that holds shares damage; the caster falling to 0 Hit Points ends it,
	// and healing her does not bring it back.
	e.exec(`UPDATE player_characters SET hp=12,stats=stats-'srd521_conditions' WHERE id=$1`, e.bram)
	e.refill()
	e.cast("warding-bond", 2, e.bram)
	e.exec(`UPDATE player_characters SET hp=1 WHERE id=$1`, e.mira)
	e.fall(e.mira, 20)
	if e.scalar(`SELECT hp::text FROM player_characters WHERE id=$1`, e.mira) != "0" || bonded() {
		t.Fatalf("caster at 0 HP: bonded=%v", bonded())
	}
	e.exec(`UPDATE player_characters SET hp=40,stats=(stats-'srd521_death_saves')-'srd521_conditions' WHERE id=$1`, e.mira)
	if bonded() || warded() {
		t.Fatal("the bond came back when the caster was healed")
	}
	// A new cast on either creature replaces the older bond: only one remains.
	e.refill()
	e.cast("warding-bond", 2, e.bram)
	if !bonded() || !warded() {
		t.Fatal("recast")
	}
}

func (e *circleEnv) placement(distance int, unoccupied bool) {
	e.t.Helper()
	e.rule("srd521_placement", map[string]any{"profile": "placement-v1", "location_id": e.location, "hidden": false, "distance_feet": distance, "line_of_sight": true, "unoccupied": unoccupied})
}

// #933: Create Food and Water makes exact quantities in a ruled open space
// within 30 feet.
func TestIntegrationCreateFoodAndWater(t *testing.T) {
	e := newCircleEnv(t, "Create Food and Water")
	e.unavailable("create-food-and-water", 3, "ruled by the GM")
	e.placement(31, true)
	e.unavailable("create-food-and-water", 3, "ruled by the GM")
	e.placement(30, false)
	e.unavailable("create-food-and-water", 3, "ruled by the GM")
	e.rule("srd521_placement", map[string]any{"profile": "placement-v1", "location_id": uuid.New(), "hidden": false, "distance_feet": 5, "line_of_sight": true, "unoccupied": true})
	e.unavailable("create-food-and-water", 3, "ruled by the GM")
	e.placement(30, true)
	e.unavailable("create-food-and-water", 2, "level 3")
	before := campaignSnapshot(t, e.campaign)
	if p := e.prepare(e.spell("create-food-and-water", 3)); !p.Available || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	cast := e.cast("create-food-and-water", 3, e.mira)
	out := cast.Results[0].Outcome
	if !strings.Contains(out, "45 pounds") || !strings.Contains(out, "30 gallons") || !strings.Contains(out, "spoils after 24 hours") || !strings.Contains(out, "worth money") || cast.SlotLevel != 3 {
		t.Fatalf("cast: %+v", cast)
	}
	if cast.Dice != nil {
		t.Fatalf("rolled: %v", cast.Dice)
	}
}

// #914: Purify Food and Drink removes poison and rot from nonmagical entries of
// a ruled 5-foot Sphere, and cures no creature.
func TestIntegrationPurifyFoodAndDrink(t *testing.T) {
	e := newCircleEnv(t, "Purify Food and Drink")
	entries := []map[string]any{
		{"kind": "drink", "taint": "poison", "magical": false},
		{"kind": "food", "taint": "rot", "magical": false},
		{"kind": "drink", "taint": "poison", "magical": true},
		{"kind": "food", "taint": "none", "magical": false},
	}
	sphere := func(distance, size int, rows []map[string]any) {
		e.rule("srd521_provisions", map[string]any{"profile": "provisions-v1", "location_id": e.location, "hidden": false, "distance_feet": distance, "sphere_feet": size, "entries": rows})
	}
	e.unavailable("purify-food-and-drink", 1, "ruled by the GM")
	sphere(11, 5, entries)
	e.unavailable("purify-food-and-drink", 1, "ruled by the GM")
	sphere(10, 6, entries)
	e.unavailable("purify-food-and-drink", 1, "ruled by the GM")
	sphere(10, 5, nil)
	e.unavailable("purify-food-and-drink", 1, "ruled by the GM")
	sphere(10, 5, []map[string]any{{"kind": "drink", "taint": "poison", "magical": false, "extra": true}})
	e.unavailable("purify-food-and-drink", 1, "ruled by the GM")
	sphere(10, 5, []map[string]any{{"kind": "drink", "taint": "poison"}})
	e.unavailable("purify-food-and-drink", 1, "ruled by the GM")
	sphere(10, 5, entries)
	cast := e.cast("purify-food-and-drink", 1, e.mira)
	out := cast.Results[0].Outcome
	if !strings.Contains(out, "poison leaves 1 and rot leaves 1") || !strings.Contains(out, "1 magical ones are unaffected") || !strings.Contains(out, "Poisoned condition is not cured") {
		t.Fatalf("cast: %+v", cast)
	}
	// The cleaned entries stay clean: a Ritual casting finds only the magical one.
	e.refill()
	ritual := e.cast("purify-food-and-drink:ritual", 0, e.mira)
	if ritual.SlotLevel != 0 || ritual.TimeAfter-ritual.TimeBefore != 606 || !strings.Contains(ritual.Results[0].Outcome, "poison leaves 0 and rot leaves 0") {
		t.Fatalf("ritual: %+v", ritual)
	}
}

// #864: Channel Divinity is one shared pool: two uses at Paladin levels 3 to 10,
// three from 11; a Short Rest regains one expended use and a Long Rest all.
func TestIntegrationPaladinChannelDivinityPool(t *testing.T) {
	f := newResourceTable(t, "paladin", 3, 14)
	if got := f.resources(f.sheet())[srd521.FeatureChannelDivinity]; got != "2/2" {
		t.Fatalf("level 3 pool: %q", got)
	}
	f.spend(map[string]any{"channel_divinity_spent": 2})
	if got := f.resources(f.sheet())[srd521.FeatureChannelDivinity]; got != "0/2" {
		t.Fatalf("spent: %q", got)
	}
	short := f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if got := f.resources(f.sheet())[srd521.FeatureChannelDivinity]; got != "1/2" || f.ledger().ChannelDivinitySpent != 1 || !slices.ContainsFunc(short.Recovered, func(c srd521.ResourceChange) bool {
		return c.ID == srd521.FeatureChannelDivinity && c.Before == 0 && c.After == 1
	}) {
		t.Fatalf("Short Rest: %q %+v", got, short.Recovered)
	}
	// A second Short Rest regains the other one, never more than one per rest.
	f.restOnce(game.ActionIntent{Kind: srd521.ShortRest})
	if got := f.resources(f.sheet())[srd521.FeatureChannelDivinity]; got != "2/2" {
		t.Fatalf("second Short Rest: %q", got)
	}
	f.spend(map[string]any{"channel_divinity_spent": 2})
	f.restOnce(game.ActionIntent{Kind: srd521.LongRest})
	if got := f.resources(f.sheet())[srd521.FeatureChannelDivinity]; got != "2/2" || f.ledger().ChannelDivinitySpent != 0 {
		t.Fatalf("Long Rest: %q", got)
	}
	// Three uses from level 11, none before level 3, and a spent use before 3 or a
	// third use at level 10 makes the build unreadable.
	if got := f.resources(newResourceTable(t, "paladin", 11, 14).sheet())[srd521.FeatureChannelDivinity]; got != "3/3" {
		t.Fatalf("level 11 pool: %q", got)
	}
	if got, ok := f.resources(newResourceTable(t, "paladin", 2, 14).sheet())[srd521.FeatureChannelDivinity]; ok {
		t.Fatalf("level 2 has a pool: %q", got)
	}
	for level, spent := range map[int]int{2: 1, 10: 3} {
		g := newResourceTable(t, "paladin", level, 14)
		g.spend(map[string]any{"channel_divinity_spent": spent})
		var response api.CharacterResponse
		if err := json.Unmarshal([]byte(g.characterBody()), &response); err != nil || response.Sheet != nil {
			t.Fatalf("level %d accepted %d spent: %v", level, spent, err)
		}
	}
	// A Fighter has no such pool.
	if _, ok := f.resources(newResourceTable(t, "fighter", 3, 14).sheet())[srd521.FeatureChannelDivinity]; ok {
		t.Fatal("a Fighter has Channel Divinity")
	}
}
