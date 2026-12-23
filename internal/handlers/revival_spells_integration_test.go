//go:build integration

package handlers_test

import (
	"context"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	dbutil "git.subcult.tv/subculture-collective/edda/internal/db"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// Mass Heal, Regenerate, Resurrection and True Resurrection. Mira is made
// level 17, which has a slot of every level. Every die shows 3.

const restorationSlots = `[4,3,3,3,2,1,1,1,1]`

func newRestorationEnv(t *testing.T, name string, spells ...string) *circleEnv {
	t.Helper()
	e := newCircleEnv(t, name)
	e.entitle(spells...)
	e.exec(`UPDATE player_characters SET level=17,hp=122,max_hp=122,experience=225000,stats=jsonb_set(jsonb_set(stats,'{srd521,hit_dice}','17'),'{srd521,casting,spell_cohort,slots}',$2::jsonb) WHERE id=$1`, e.mira, restorationSlots)
	return e
}

func (e *circleEnv) conditionsOf(table string, id uuid.UUID) string {
	column := map[string]string{"player_characters": "stats", "npcs": "properties"}[table]
	return e.scalar(`SELECT COALESCE(string_agg(i->>'condition',',' ORDER BY i->>'condition'),'') FROM `+table+`,jsonb_array_elements(COALESCE(`+column+`#>'{srd521_conditions,instances}','[]')) i WHERE id=$1`, id)
}

const threeConditions = `{"instances":[{"id":"p1","condition":"poisoned","source":"srd-5.2.1:content/spells/ray-of-sickness"},{"id":"b1","condition":"blinded","source":"srd-5.2.1:content/spells/color-spray"},{"id":"r1","condition":"restrained","source":"srd-5.2.1:content/spells/web"}]}`

func TestIntegrationMassHeal(t *testing.T) {
	e := newRestorationEnv(t, "Mass Heal", srd521.MassHealSpell)
	ogre := e.creature("Ogre", 1, 30, "none")
	imp := e.creature("Imp", 200, 30, "none")
	e.exec(`UPDATE player_characters SET hp=1,max_hp=500 WHERE id=$1`, e.bram)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, e.bram, threeConditions)
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, ogre, threeConditions)
	e.exec(`UPDATE player_characters SET hp=50 WHERE id=$1`, e.mira)

	if p := e.prepare(e.spell(srd521.MassHealSpell, 9)); !p.Available || p.MaxTargets != 4 || len(p.Targets) != 4 {
		t.Fatalf("preview: %+v", p)
	}
	// The Ogre takes 199, Bram 499 and Mira the 2 that are left.
	cast := e.cast(srd521.MassHealSpell, 9, ogre, e.bram, e.mira, imp)
	if cast.Total != 700 || len(cast.Results) != 4 {
		t.Fatalf("cast: %+v", cast)
	}
	e.wantHP(ogre, "200")
	if e.pcHP(e.bram) != "500" || e.pcHP(e.mira) != "52" {
		t.Fatalf("Bram %s, Mira %s", e.pcHP(e.bram), e.pcHP(e.mira))
	}
	if got := e.conditionsOf("player_characters", e.bram); got != "restrained" {
		t.Fatalf("Bram keeps %q", got)
	}
	if got := e.conditionsOf("npcs", ogre); got != "restrained" {
		t.Fatalf("the Ogre keeps %q", got)
	}
	if raw := e.encode(cast.Results[0]); strings.Contains(raw, "199") || strings.Contains(raw, "hp_after") || !strings.Contains(raw, "shared in the order you chose") {
		t.Fatalf("creature result: %s", raw)
	}
	if !strings.Contains(cast.Results[3].Outcome, "700 Hit Points are spent") && !strings.Contains(cast.Results[3].Outcome, "is missing no") {
		t.Fatalf("Imp: %+v", cast.Results[3])
	}
}

// In an encounter Mass Heal reaches only the caster.
func TestIntegrationMassHealInAFight(t *testing.T) {
	e := newRestorationEnv(t, "Mass Heal in a fight", srd521.MassHealSpell)
	startWaveEncounter(t, e, false)
	e.exec(`UPDATE player_characters SET hp=2 WHERE id=$1`, e.mira)
	e.mutateEncounter(func(enc *combat.Encounter) { enc.SetHP(e.mira, 2) })
	p := e.prepare(e.spell(srd521.MassHealSpell, 9))
	if !p.Available || len(p.Targets) != 1 {
		t.Fatalf("preview: %+v", p)
	}
	e.cast(srd521.MassHealSpell, 9, e.mira)
	if e.pcHP(e.mira) != "122" || e.actorOf(e.mira).HP != 122 {
		t.Fatalf("Mira %s, actor %d", e.pcHP(e.mira), e.actorOf(e.mira).HP)
	}
}

func TestIntegrationRegenerate(t *testing.T) {
	e := newRestorationEnv(t, "Regenerate", srd521.RegenerateSpell)
	e.exec(`UPDATE player_characters SET hp=0,max_hp=300 WHERE id=$1`, e.bram)
	cast := e.cast(srd521.RegenerateSpell, 7, e.bram)
	// 4d8 (3 each) + 15.
	if cast.Total != 27 || len(cast.Dice) != 4 || cast.TimeAfter-cast.TimeBefore != 60 || e.pcHP(e.bram) != "27" {
		t.Fatalf("cast: %+v, Bram %s", cast, e.pcHP(e.bram))
	}
	record := func() string {
		return e.scalar(`SELECT stats#>>'{srd521_regenerate,paid_at}' FROM player_characters WHERE id=$1`, e.bram)
	}
	advance := func(now int) {
		e.setClock(now)
		e.must(dbutil.ExpireTimedConditions(context.Background(), testPool, e.campaign))
	}
	start := cast.TimeAfter
	advance(start + 63)
	if e.pcHP(e.bram) != "37" {
		t.Fatalf("after 63 seconds: %s", e.pcHP(e.bram))
	}
	// The odd seconds carry over.
	advance(start + 66)
	if e.pcHP(e.bram) != "38" {
		t.Fatalf("after 66 seconds: %s", e.pcHP(e.bram))
	}
	// Another casting that takes campaign time pays it too.
	e.cast("prayer-of-healing", 2, e.mira)
	if e.pcHP(e.bram) != "138" {
		t.Fatalf("after 10 more minutes: %s", e.pcHP(e.bram))
	}
	// It never passes the maximum, and ends at the hour.
	advance(start + 7200)
	if e.pcHP(e.bram) != "300" || record() != "" {
		t.Fatalf("after the hour: %s, paid_at %q", e.pcHP(e.bram), record())
	}
}

func TestIntegrationRegenerateInAFight(t *testing.T) {
	e := newRestorationEnv(t, "Regenerate in a fight", srd521.RegenerateSpell)
	rival := e.creature("Rival", 200, 5, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, rival, e.mira.String())
	e.exec(`UPDATE player_characters SET hp=10 WHERE id=$1`, e.mira)
	e.cast(srd521.RegenerateSpell, 7, e.mira)
	e.refill()
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,slots}',$2::jsonb) WHERE id=$1`, e.mira, restorationSlots)
	e.cast(srd521.RegenerateSpell, 7, rival)
	e.exec(`UPDATE npcs SET hp=100 WHERE id=$1`, rival)
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, rival))
	if !e.encounter().Active().Player {
		e.action(combat.EncounterEndTurn)
	}
	mira, foe := e.actorOf(e.mira).HP, e.actorOf(rival).HP
	// A natural 1 misses. One round: the Rival's turn, then Mira's.
	e.endTurnWith(1)
	if got := e.actorOf(e.mira).HP; got != mira+1 {
		t.Fatalf("Mira %d, was %d", got, mira)
	}
	if got := e.actorOf(rival).HP; got != foe+1 {
		t.Fatalf("Rival %d, was %d", got, foe)
	}
}

// restorationRemains is a dead creature whose remains the party holds.
func (e *circleEnv) restorationRemains(name string, diedAt int, cause string, ruling map[string]any) uuid.UUID {
	properties := map[string]any{
		"srd521_remains":      map[string]any{"profile": "remains-v1", "actor_ids": []uuid.UUID{e.mira}, "location_id": e.location, "hidden": false, "distance_feet": 5, "line_of_sight": true, "cover": "none"},
		"srd521_death":        map[string]any{"profile": "death-v1", "died_at": diedAt, "cause": cause},
		"srd521_resurrection": ruling,
	}
	target := e.targetRuling(5, "none", false)
	target["max_hp"] = 45
	properties["srd521_spell_target"] = target
	return e.npc(name, false, 0, properties)
}

func TestIntegrationResurrection(t *testing.T) {
	e := newRestorationEnv(t, "Resurrection", srd521.ResurrectionSpell)
	const day, year = 86400, 365 * 86400
	const now = 3 * year
	e.setClock(now)
	e.kill(now-200*day, resurrection(false, true, false))
	e.unavailable(srd521.ResurrectionSpell, 7, "diamond")
	e.diamond(999)
	e.unavailable(srd521.ResurrectionSpell, 7, "1,000")
	diamond := e.diamond(1000)
	for name, change := range map[string]func(){
		"a year":    func() { e.kill(now-year, resurrection(false, true, true)) },
		"undead":    func() { e.kill(now-day, resurrection(true, true, true)) },
		"refuses":   func() { e.kill(now-day, resurrection(false, false, true)) },
		"no ruling": func() { e.kill(now-day, nil) },
	} {
		e.exec(`UPDATE player_characters SET stats=stats-'srd521_resurrection' WHERE id=$1`, e.bram)
		change()
		p := e.prepare(e.spell(srd521.ResurrectionSpell, 7))
		if p.Available || (name == "a year" && !strings.Contains(p.Reason, "a year or more")) {
			t.Fatalf("%s: %+v", name, p)
		}
	}
	e.kill(now-200*day, resurrection(false, true, false))
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, e.bram, threeConditions)
	cast := e.cast(srd521.ResurrectionSpell, 7, e.bram)
	if e.pcHP(e.bram) != "12" || cast.TimeAfter-cast.TimeBefore != 3600 || e.scalar(`SELECT quantity::text FROM items WHERE id=$1`, diamond) != "0" || !strings.Contains(cast.Results[0].Outcome, "-4 penalty") {
		t.Fatalf("cast: %+v, Bram %s", cast, e.pcHP(e.bram))
	}
	if got := e.conditionsOf("player_characters", e.bram); got != "blinded,restrained" {
		t.Fatalf("conditions %q", got)
	}
	if sheet := e.sheetOf(e.bram); sheet.RaiseDeadPenalty != 4 {
		t.Fatalf("sheet penalty: %d", sheet.RaiseDeadPenalty)
	}

	// Remains come back with their ruled maximum, which stays private.
	ogre := e.restorationRemains("Ogre", now-day, "damage", resurrection(false, true, false))
	e.diamond(1000)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,slots}',$2::jsonb) WHERE id=$1`, e.mira, restorationSlots)
	cast = e.cast(srd521.ResurrectionSpell, 7, ogre)
	e.wantHP(ogre, "45")
	if e.scalar(`SELECT concat_ws(' ',alive::text,properties->>'srd521_remains',properties->>'srd521_death') FROM npcs WHERE id=$1`, ogre) != "true" || cast.Results[0].HPAfter != nil {
		t.Fatalf("remains: %+v", cast)
	}
}

func TestIntegrationTrueResurrection(t *testing.T) {
	e := newRestorationEnv(t, "True Resurrection", srd521.TrueResurrectionSpell)
	const day, year = 86400, 365 * 86400
	const now = 60 * year
	e.setClock(now)
	e.kill(now-50*year, resurrection(true, true, false))
	e.diamond(24999)
	e.unavailable(srd521.TrueResurrectionSpell, 9, "25,000")
	e.diamond(25000)
	e.kill(now-day, resurrection(false, true, true))
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_death,cause}','"old-age"') WHERE id=$1`, e.bram)
	if p := e.prepare(e.spell(srd521.TrueResurrectionSpell, 9)); p.Available {
		t.Fatal("old age offered")
	}
	// Dead 50 years, Undead at death and with no body left whole.
	e.kill(now-50*year, resurrection(true, true, false))
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_curses}',$2::jsonb) WHERE id=$1`, e.bram, e.encode([]srd521.Curse{{ID: "curse-1", Source: srd521.SourceID(srd521.BestowCurseSpell), StartedAt: 1}}))
	cast := e.cast(srd521.TrueResurrectionSpell, 9, e.bram)
	if e.pcHP(e.bram) != "12" || !strings.Contains(cast.Results[0].Outcome, "curses end") || strings.Contains(cast.Results[0].Outcome, "-4") {
		t.Fatalf("cast: %+v, Bram %s", cast, e.pcHP(e.bram))
	}
	if got := e.scalar(`SELECT concat_ws(' ',stats->>'srd521_death',stats->>'srd521_resurrection',stats->>'srd521_raise_dead_penalty') FROM player_characters WHERE id=$1`, e.bram); got != "" {
		t.Fatalf("left: %q", got)
	}
}
