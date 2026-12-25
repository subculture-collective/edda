//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/config"
	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
	"github.com/google/uuid"
)

// circleEnv is one campaign with an isolated total level 11 Cleric (Wisdom
// +3, proficiency +4: spell save DC 15, spell attack +7) who has every Circle
// spell, an ally Fighter and helpers for the rulings the spells read.
type circleEnv struct {
	t        *testing.T
	campaign uuid.UUID
	location uuid.UUID
	mira     uuid.UUID
	bram     uuid.UUID
	dice     *cohortDice
	known    []uuid.UUID
	// slots is the caster's full slot array, written by refill.
	slots string
}

func newCircleEnv(t *testing.T, name string) *circleEnv {
	t.Helper()
	ctx := context.Background()
	q := statedb.New(testPool)
	e := &circleEnv{t: t, dice: &cohortDice{face: 3}, slots: "[4,3,3,3,2,1,0,0,0]"}
	c, err := q.CreateCampaign(ctx, statedb.CreateCampaignParams{Name: name, RulesVersion: "srd-5.2.1", Status: "active", CreatedBy: dbutil.ToPgtype(testUserID)})
	e.must(err)
	e.campaign = dbutil.FromPgtype(c.ID)
	t.Cleanup(func() { _, _ = testPool.Exec(ctx, `DELETE FROM campaigns WHERE id=$1`, e.campaign) })
	e.must(testPool.QueryRow(ctx, `INSERT INTO locations(campaign_id,name,location_type) VALUES($1,'Grove','room') RETURNING id`, e.campaign).Scan(&e.location))
	spells := []string{"sacred-flame", "acid-splash", "blight", "blur", "burning-hands", "cone-of-cold", "fire-bolt", "fireball", "fog-cloud", "ice-storm", "insect-plague", "lesser-restoration", "lightning-bolt", "misty-step", "ray-of-frost", "shocking-grasp", "sleep", "sleet-storm", "hold-person", "freedom-of-movement", "ray-of-sickness", "web", "stinking-cloud", "flame-strike", "thaumaturgy", "commune", "raise-dead", "prayer-of-healing", "protection-from-evil-and-good", "dispel-evil-and-good", "warding-bond", "create-food-and-water", "purify-food-and-drink"}
	stats := []byte(`{"srd521":{"class":"cleric","abilities":{"strength":10,"dexterity":12,"constitution":14,"intelligence":10,"wisdom":16,"charisma":10},"skills":["insight","religion"],"armor":"none","hit_dice":11,"casting":{"verbal":true,"somatic":true,"focus":true,"prepared":false,"shield_prepared":false,"slots":0,"spell_cohort":{"profile":"cleric-spell-cohort-isolated-v1","isolated_entitlement":true,"spells":` + e.encode(spells) + `,"slots":[4,3,3,3,2,1,0,0,0]}}},"custom":{"keep":7}}`)
	fighter, err := os.ReadFile("../rules/srd521/testdata/fighter1.json")
	e.must(err)
	e.bram = e.character("Bram", fighter, 1, 12, 0)
	e.mira = e.character("Mira", stats, 11, 80, 85000)
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_target}',$2::jsonb) WHERE id=$1`, e.bram, e.encode(e.targetRuling(5, "none", true)))
	return e
}

func (e *circleEnv) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *circleEnv) encode(v any) string {
	e.t.Helper()
	raw, err := json.Marshal(v)
	e.must(err)
	return string(raw)
}

func (e *circleEnv) exec(sql string, args ...any) {
	e.t.Helper()
	_, err := testPool.Exec(context.Background(), sql, args...)
	e.must(err)
}

func (e *circleEnv) scalar(sql string, args ...any) string {
	e.t.Helper()
	var v *string
	e.must(testPool.QueryRow(context.Background(), sql, args...).Scan(&v))
	if v == nil {
		return ""
	}
	return *v
}

func (e *circleEnv) character(name string, stats []byte, level, hp, xp int) uuid.UUID {
	e.t.Helper()
	pc, err := statedb.New(testPool).CreatePlayerCharacter(context.Background(), statedb.CreatePlayerCharacterParams{CampaignID: dbutil.ToPgtype(e.campaign), UserID: dbutil.ToPgtype(testUserID), Name: name, Stats: stats, Hp: int32(hp), MaxHp: int32(hp), Experience: int32(xp), Level: int32(level), Status: "active", Abilities: []byte(`[]`)})
	e.must(err)
	id := dbutil.FromPgtype(pc.ID)
	e.exec(`UPDATE player_characters SET current_location_id=$2 WHERE id=$1`, id, e.location)
	return id
}

func (e *circleEnv) targetRuling(distance int, cover string, willing bool) map[string]any {
	return map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{e.mira}, "location_id": e.location, "hidden": false, "distance_feet": distance, "line_of_sight": true, "cover": cover, "willing": willing}
}

// creature adds a known creature with its spell target and defense rulings.
func (e *circleEnv) creature(name string, hp, distance int, cover string) uuid.UUID {
	e.t.Helper()
	r := e.targetRuling(distance, cover, false)
	r["max_hp"], r["dexterity_save_modifier"] = 200, 1
	defense := map[string]any{"profile": "spell-defense-v1", "armor_class": 14, "constitution_save_modifier": 2, "wisdom_save_modifier": 1, "plant": false, "sleeps": true, "exhaustion_immune": false}
	return e.npc(name, true, hp, map[string]any{"srd521_spell_target": r, "srd521_spell_defense": defense})
}

func (e *circleEnv) npc(name string, alive bool, hp int, properties map[string]any) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	e.must(testPool.QueryRow(context.Background(), `INSERT INTO npcs(campaign_id,name,hp,alive,location_id,properties) VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, e.campaign, name, hp, alive, e.location, e.encode(properties)).Scan(&id))
	e.known = append(e.known, id)
	e.exec(`DELETE FROM session_logs WHERE campaign_id=$1 AND turn_number=1`, e.campaign)
	e.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) VALUES($1,1,'Arrive','game_action','Known creatures.',$2)`, e.campaign, e.known)
	return id
}

func (e *circleEnv) object(name string, distance int, flammable, attended bool) uuid.UUID {
	return e.npc(name, true, 1, map[string]any{"srd521_object": map[string]any{"profile": "object-v1", "actor_ids": []uuid.UUID{e.mira}, "location_id": e.location, "hidden": false, "distance_feet": distance, "line_of_sight": true, "cover": "none", "armor_class": 10, "flammable": flammable, "attended": attended}})
}

type areaOptions struct {
	distance, size                     int
	creatures, half, quarters, objects []uuid.UUID
	clear                              bool
	// anchor is a Web's ruled anchoring; no other spell states it.
	anchor string
	// near lists who stands by a Wall of Fire's hot side.
	near []uuid.UUID
	// calmed lists whom Calm Emotions keeps from being Charmed or Frightened.
	calmed []uuid.UUID
}

// area rules the caster's area for spell.
func (e *circleEnv) area(spell string, o areaOptions) {
	e.t.Helper()
	list := func(ids []uuid.UUID) []uuid.UUID {
		if ids == nil {
			return []uuid.UUID{}
		}
		return ids
	}
	ruling := map[string]any{"profile": "spell-area-v1", "location_id": e.location, "hidden": false, "distance_feet": o.distance, "clear_path": !o.clear, "size_feet": o.size, "creature_ids": list(o.creatures), "half_cover_ids": list(o.half), "three_quarters_cover_ids": list(o.quarters), "object_ids": list(o.objects)}
	if o.anchor != "" {
		ruling["anchor"] = o.anchor
	}
	if o.near != nil {
		ruling["near_ids"] = o.near
	}
	if o.calmed != nil {
		ruling["calmed_ids"] = o.calmed
	}
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_spell_areas}',COALESCE(stats->'srd521_spell_areas','{}'::jsonb)||jsonb_build_object($2::text,$3::jsonb)) WHERE id=$1`, e.mira, spell, e.encode(ruling))
}

func (e *circleEnv) refill() {
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521,casting,spell_cohort,slots}',$2::jsonb) WHERE id=$1`, e.mira, e.slots)
}

func (e *circleEnv) engine() *engine.Engine {
	en, err := engine.New(testPool, nil, config.LLMConfig{}, engine.WithActionDice(e.dice))
	e.must(err)
	return en
}

func (e *circleEnv) prepare(intent game.ActionIntent) *game.ActionPreview {
	e.t.Helper()
	ctx := context.Background()
	campaign, pc, err := game.ReadActionSnapshot(ctx, testPool, e.campaign, intent.ActorID, testUserID, false)
	e.must(err)
	a, err := game.PrepareStoredAction(ctx, testPool, campaign, pc, intent, false)
	e.must(err)
	return a.Preview
}

func (e *circleEnv) spell(entry string, slot int) game.ActionIntent {
	return game.ActionIntent{ActorID: e.mira, Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot}
}

func (e *circleEnv) request(intent game.ActionIntent, targets ...uuid.UUID) engine.PreparedAction {
	e.t.Helper()
	p := e.prepare(intent)
	if !p.Available {
		e.t.Fatalf("%s %s unavailable: %s", intent.Kind, intent.EntryID, p.Reason)
	}
	r := engine.PreparedAction{ActionID: uuid.New(), ExpectedRevision: p.ExpectedRevision, Intent: p.Intent}
	if p.MaxTargets > 1 {
		r.TargetIDs = targets
	} else if len(targets) == 1 {
		r.TargetID = targets[0]
	}
	return r
}

func (e *circleEnv) confirm(r engine.PreparedAction) *engine.TurnResult {
	e.t.Helper()
	v, err := e.engine().ConfirmAction(context.Background(), e.campaign, r)
	e.must(err)
	return v
}

// cast prepares and confirms a spell. A spell with an area takes its caster as
// the one target.
func (e *circleEnv) cast(entry string, slot int, targets ...uuid.UUID) srd521.CohortCastReceipt {
	e.t.Helper()
	return receiptAs[srd521.CohortCastReceipt](e.t, e.confirm(e.request(e.spell(entry, slot), targets...)))
}

func (e *circleEnv) unavailable(entry string, slot int, contains string) {
	e.t.Helper()
	if p := e.prepare(e.spell(entry, slot)); p.Available || !strings.Contains(p.Reason, contains) {
		e.t.Fatalf("%s at %d: %+v", entry, slot, p)
	}
}

func (e *circleEnv) hp(id uuid.UUID) string {
	return e.scalar(`SELECT hp::text FROM npcs WHERE id=$1`, id)
}

func (e *circleEnv) encounter() *combat.Encounter {
	e.t.Helper()
	enc, err := game.ReadEncounter(context.Background(), testPool, e.campaign)
	e.must(err)
	return enc
}

func (e *circleEnv) action(kind string) *engine.TurnResult {
	e.t.Helper()
	return e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: kind}))
}

// turnPayloadOf decodes the saves, concentration and NPC attacks of a turn.
type circlePayload struct {
	Saves         []srd521.AreaSaveReceipt `json:"spell_area_saves"`
	Concentration []srd521.EffectReceipt   `json:"concentration_receipts"`
	NPC           []srd521.AttackReceipt   `json:"npc_receipts"`
	Encounter     *combat.Encounter        `json:"encounter"`
}

func payloadOf(t *testing.T, r *engine.TurnResult) circlePayload {
	t.Helper()
	var p circlePayload
	if err := json.Unmarshal(r.AppliedToolCalls[0].Result, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func (e *circleEnv) isBurning(id uuid.UUID) bool {
	return e.scalar(`SELECT (properties ? 'srd521_burning')::text FROM npcs WHERE id=$1`, id) == "true"
}

func TestIntegrationCircleAreaDamage(t *testing.T) {
	e := newCircleEnv(t, "Circle area damage")
	a := e.creature("Ghoul A", 200, 40, "none")
	b := e.creature("Ghoul B", 200, 40, "none")
	crate := e.object("Dry crate", 40, true, false)
	torch := e.object("Carried torch", 40, true, true)
	damp := e.object("Wet rug", 40, false, false)

	// Fireball: a ruled 20-foot sphere within 150 feet, one slot of level 3+.
	e.area("fireball", areaOptions{distance: 150, size: 20, creatures: []uuid.UUID{a}, half: []uuid.UUID{a}, objects: []uuid.UUID{crate, torch, damp}})
	e.unavailable("fireball", 2, "level 3")
	for name, o := range map[string]areaOptions{
		"too far":   {distance: 151, size: 20, creatures: []uuid.UUID{a}},
		"too small": {distance: 100, size: 15, creatures: []uuid.UUID{a}},
		"too big":   {distance: 100, size: 25, creatures: []uuid.UUID{a}},
		"no path":   {distance: 100, size: 20, creatures: []uuid.UUID{a}, clear: true},
		"unknown":   {distance: 100, size: 20, creatures: []uuid.UUID{a, uuid.New()}},
		"object":    {distance: 100, size: 20, objects: []uuid.UUID{uuid.New()}},
	} {
		e.area("fireball", o)
		if p := e.prepare(e.spell("fireball", 3)); p.Available {
			t.Fatalf("%s: offered", name)
		}
	}
	// A creature the fixture can't resolve gets one generic reason, and nothing
	// says why: a hidden creature isn't named.
	e.area("fireball", areaOptions{distance: 100, size: 20, creatures: []uuid.UUID{a, uuid.New()}})
	if p := e.prepare(e.spell("fireball", 3)); !strings.Contains(p.Reason, "can't resolve") {
		t.Fatalf("reason: %+v", p)
	}
	e.area("fireball", areaOptions{distance: 150, size: 20, creatures: []uuid.UUID{a}, half: []uuid.UUID{a}, objects: []uuid.UUID{crate, torch, damp}})
	before := campaignSnapshot(t, e.campaign)
	preview := e.prepare(e.spell("fireball", 3))
	if !preview.Available || len(preview.Targets) != 1 || !strings.Contains(preview.Targets[0].Label, "Ruled area: Ghoul A") || e.dice.calls != 0 || campaignSnapshot(t, e.campaign) != before {
		t.Fatalf("preview: %+v", preview)
	}
	if raw, _ := json.Marshal(preview); strings.Contains(string(raw), "Ghoul B") || strings.Contains(string(raw), `"hp"`) || strings.Contains(string(raw), "armor") {
		t.Fatalf("preview disclosed: %s", raw)
	}
	// d20 3 + Dexterity 1 + half cover 2 = 6 fails DC 15: all of 8d6 (3 each).
	fireball := e.cast("fireball", 3, e.mira)
	if fireball.Total != 24 || len(fireball.Dice) != 8 || e.hp(a) != "176" || e.hp(b) != "200" || !e.isBurning(crate) || e.isBurning(torch) || e.isBurning(damp) {
		t.Fatalf("Fireball: %+v a=%s b=%s", fireball, e.hp(a), e.hp(b))
	}
	if strings.Contains(e.encode(fireball), "dexterity_save") || strings.Contains(e.encode(fireball), "armor") {
		t.Fatalf("receipt disclosed a modifier: %+v", fireball)
	}
	// Slot 4 adds one die; a success takes half of the maximum roll (6s).
	if up := e.cast("fireball", 4, e.mira); up.Total != 27 || len(up.Dice) != 9 || e.hp(a) != "149" {
		t.Fatalf("upcast: %+v", up)
	}
	e.dice.face = 20
	if saved := e.cast("fireball", 3, e.mira); saved.Total != 48 || e.hp(a) != "125" || !strings.Contains(saved.Results[0].Outcome, "succeeds") {
		t.Fatalf("saved: %+v hp=%s", saved, e.hp(a))
	}
	e.dice.face = 3
	e.refill()

	// Preview, bad selection, replay and a failed history write.
	e.area("fireball", areaOptions{distance: 100, size: 20, creatures: []uuid.UUID{b}})
	req := e.request(e.spell("fireball", 3), e.mira)
	bad := req
	bad.ActionID, bad.TargetID = uuid.New(), a
	if _, err := e.engine().ConfirmAction(context.Background(), e.campaign, bad); !errors.Is(err, engine.ErrActionRefresh) {
		t.Fatalf("a creature chosen from an area: %v", err)
	}
	snapshot := campaignSnapshot(t, e.campaign)
	restore := rejectHistory(t, "Fireball (Magic action")
	_, failure := e.engine().ConfirmAction(context.Background(), e.campaign, req)
	restore()
	if failure == nil || campaignSnapshot(t, e.campaign) != snapshot {
		t.Fatalf("history failure partially committed: %v", failure)
	}
	first := e.confirm(req)
	if !sameTurnResult(first, e.confirm(req)) || e.hp(b) != "176" {
		t.Fatalf("replay applied twice: %s", e.hp(b))
	}
	e.refill()

	// Burning Hands starts at the caster: no distance, never the caster, 3d6
	// and one more per slot level.
	e.area("burning-hands", areaOptions{distance: 0, size: 15, creatures: []uuid.UUID{a}, objects: []uuid.UUID{crate}})
	e.exec(`UPDATE npcs SET properties=properties-'srd521_burning' WHERE id=$1`, crate)
	if hands := e.cast("burning-hands", 1, e.mira); hands.Total != 9 || len(hands.Dice) != 3 || !e.isBurning(crate) {
		t.Fatalf("Burning Hands: %+v", hands)
	}
	if up := e.cast("burning-hands", 2, e.mira); up.Total != 12 || len(up.Dice) != 4 {
		t.Fatalf("Burning Hands slot 2: %+v", up)
	}
	e.area("burning-hands", areaOptions{distance: 0, size: 15, creatures: []uuid.UUID{e.mira}})
	e.unavailable("burning-hands", 1, "can't resolve")
	e.area("burning-hands", areaOptions{distance: 5, size: 15, creatures: []uuid.UUID{a}})
	e.unavailable("burning-hands", 1, "ruled cone")
	e.refill()

	// Lightning Bolt is a Line: Lightning damage, no fire.
	e.exec(`UPDATE npcs SET properties=properties-'srd521_burning' WHERE id=$1`, crate)
	e.area("lightning-bolt", areaOptions{distance: 0, size: 100, creatures: []uuid.UUID{a}, objects: []uuid.UUID{crate}})
	if bolt := e.cast("lightning-bolt", 3, e.mira); bolt.Total != 24 || e.isBurning(crate) || !strings.Contains(bolt.Results[0].Outcome, "lightning") {
		t.Fatalf("Lightning Bolt: %+v", bolt)
	}
	if up := e.cast("lightning-bolt", 4, e.mira); len(up.Dice) != 9 {
		t.Fatalf("Lightning Bolt slot 4: %+v", up)
	}
	e.refill()

	// Cone of Cold uses Constitution, and a creature it kills is a statue.
	fragile := e.creature("Fragile ghoul", 20, 40, "none")
	e.area("cone-of-cold", areaOptions{distance: 0, size: 60, creatures: []uuid.UUID{fragile, b}})
	cone := e.cast("cone-of-cold", 5, e.mira)
	if cone.Total != 24 || len(cone.Dice) != 8 || e.hp(fragile) != "0" || e.scalar(`SELECT (properties ? 'srd521_frozen_statue')::text FROM npcs WHERE id=$1`, fragile) != "true" || e.scalar(`SELECT (properties ? 'srd521_frozen_statue')::text FROM npcs WHERE id=$1`, b) != "false" {
		t.Fatalf("Cone of Cold: %+v", cone)
	}
	if up := e.cast("cone-of-cold", 6, e.mira); len(up.Dice) != 9 || strings.Contains(e.encode(up), "frozen") {
		t.Fatalf("Cone of Cold slot 6: %+v", up)
	}
	e.refill()

	// Ice Storm: two damage types; only the Bludgeoning dice grow; half of
	// each on a success.
	e.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, b)
	e.area("ice-storm", areaOptions{distance: 300, size: 20, creatures: []uuid.UUID{b}})
	if storm := e.cast("ice-storm", 4, e.mira); len(storm.Dice) != 6 || storm.Total != 18 || e.hp(b) != "182" || !strings.Contains(storm.Results[0].Outcome, "6 bludgeoning and 12 cold") {
		t.Fatalf("Ice Storm: %+v", storm)
	}
	if up := e.cast("ice-storm", 5, e.mira); len(up.Dice) != 7 || up.Total != 21 {
		t.Fatalf("Ice Storm slot 5: %+v", up)
	}
	e.dice.face = 20
	if half := e.cast("ice-storm", 4, e.mira); half.Total != 44 || !strings.Contains(half.Results[0].Outcome, "10 bludgeoning and 12 cold") {
		t.Fatalf("Ice Storm save: %+v", half)
	}
	e.dice.face = 3
	e.refill()

	// Acid Splash: 3d6 at total level 11, nothing on a success.
	e.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, b)
	e.area("acid-splash", areaOptions{distance: 60, size: 5, creatures: []uuid.UUID{b}})
	if splash := e.cast("acid-splash", 0, e.mira); splash.Total != 9 || e.hp(b) != "191" {
		t.Fatalf("Acid Splash: %+v", splash)
	}
	e.dice.face = 20
	if splash := e.cast("acid-splash", 0, e.mira); e.hp(b) != "191" || !strings.Contains(splash.Results[0].Outcome, "no damage") {
		t.Fatalf("Acid Splash save: %+v", splash)
	}
	e.dice.face = 3
	e.area("acid-splash", areaOptions{distance: 61, size: 5, creatures: []uuid.UUID{b}})
	e.unavailable("acid-splash", 0, "ruled sphere")

	// A ruled area also reaches the caster and her own characters, through the
	// character damage path: Bram (12 Hit Points) takes 9, Mira 9 of 80.
	vitals := func(id uuid.UUID) string {
		return e.scalar(`SELECT hp||'/'||max_hp FROM player_characters WHERE id=$1`, id)
	}
	e.exec(`UPDATE npcs SET hp=200 WHERE id=$1`, b)
	e.area("acid-splash", areaOptions{distance: 60, size: 5, creatures: []uuid.UUID{b, e.bram, e.mira}})
	allies := e.cast("acid-splash", 0, e.mira)
	if len(allies.Results) != 3 || e.hp(b) != "191" || vitals(e.bram) != "3/12" || vitals(e.mira) != "71/80" || allies.Results[1].HPAfter == nil || *allies.Results[1].HPAfter != 3 || allies.Results[0].HPAfter != nil {
		t.Fatalf("characters in the area: %+v bram=%s mira=%s", allies, vitals(e.bram), vitals(e.mira))
	}
	e.exec(`UPDATE player_characters SET hp=max_hp WHERE id IN ($1,$2)`, e.bram, e.mira)

	// A creature the spell's own ruling is missing is not spared silently.
	bare := e.npc("Bare ghoul", true, 50, map[string]any{"srd521_spell_target": map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{e.mira}, "location_id": e.location, "hidden": false, "distance_feet": 10, "line_of_sight": true, "cover": "none", "willing": false, "max_hp": 50, "dexterity_save_modifier": 0}})
	e.area("cone-of-cold", areaOptions{distance: 0, size: 60, creatures: []uuid.UUID{bare}})
	e.unavailable("cone-of-cold", 5, "can't resolve")
	e.area("fireball", areaOptions{distance: 100, size: 20, creatures: []uuid.UUID{bare}})
	if !e.prepare(e.spell("fireball", 3)).Available {
		t.Fatal("Fireball needs only the Dexterity modifier")
	}
	if e.scalar(`SELECT stats->'custom'->>'keep' FROM player_characters WHERE id=$1`, e.mira) != "7" {
		t.Fatal("unrelated stats lost")
	}
}

func TestIntegrationCircleSingleTargets(t *testing.T) {
	e := newCircleEnv(t, "Circle single targets")
	near := e.creature("Near ghoul", 200, 30, "none")
	far := e.creature("Far ghoul", 200, 31, "none")
	hiddenGhoul := e.creature("Hidden ghoul", 200, 10, "none")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,hidden}','true') WHERE id=$1`, hiddenGhoul)
	thornweed := e.creature("Thornweed", 200, 20, "none")
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,plant}','true') WHERE id=$1`, thornweed)

	// Blight: a visible creature within 30 feet, 8d8 Necrotic, half on a save,
	// one more die per slot level above 4; a Plant creature fails outright.
	got := func(p *game.ActionPreview) []uuid.UUID {
		out := []uuid.UUID{}
		for _, target := range p.Targets {
			out = append(out, target.ID)
		}
		return out
	}
	if offered := got(e.prepare(e.spell("blight", 4))); !slices.Contains(offered, near) || slices.Contains(offered, far) || slices.Contains(offered, hiddenGhoul) {
		t.Fatalf("Blight targets: %v", offered)
	}
	if blight := e.cast("blight", 4, near); blight.Total != 24 || len(blight.Dice) != 8 || e.hp(near) != "176" {
		t.Fatalf("Blight: %+v", blight)
	}
	if up := e.cast("blight", 5, near); up.Total != 27 || len(up.Dice) != 9 {
		t.Fatalf("Blight slot 5: %+v", up)
	}
	e.dice.face = 20
	if saved := e.cast("blight", 4, near); saved.Total != 64 || e.hp(near) != "117" || !strings.Contains(saved.Results[0].Outcome, "succeeds") {
		t.Fatalf("Blight save: %+v hp=%s", saved, e.hp(near))
	}
	calls := e.dice.calls
	if plant := e.cast("blight", 4, thornweed); plant.Total != 64 || e.hp(thornweed) != "136" || !strings.Contains(plant.Results[0].Outcome, "Plant creature") {
		t.Fatalf("Plant creature: %+v hp=%s", plant, e.hp(thornweed))
	} else if e.dice.calls-calls != 8 {
		t.Fatalf("a Plant creature rolled its save: %d dice", e.dice.calls-calls)
	}
	e.dice.face = 3
	e.refill()

	// The plant alternative: nonmagical, not a creature, no save.
	plantRuling := func(distance int, magical bool) map[string]any {
		return map[string]any{"srd521_plant": map[string]any{"profile": "plant-v1", "actor_ids": []uuid.UUID{e.mira}, "location_id": e.location, "hidden": false, "distance_feet": distance, "line_of_sight": true, "cover": "none", "magical": magical}}
	}
	oak := e.npc("Old oak", true, 1, plantRuling(25, false))
	e.npc("Moon vine", true, 1, plantRuling(25, true))
	e.npc("Distant elm", true, 1, plantRuling(31, false))
	if offered := got(e.prepare(e.spell("blight:plant", 4))); !slices.Equal(offered, []uuid.UUID{oak}) {
		t.Fatalf("plants: %v", offered)
	}
	calls = e.dice.calls
	if wither := e.cast("blight:plant", 4, oak); !strings.Contains(wither.Results[0].Outcome, "withers") || e.dice.calls != calls || e.scalar(`SELECT (properties ? 'srd521_withered')::text FROM npcs WHERE id=$1`, oak) != "true" {
		t.Fatalf("withered: %+v", wither)
	}
	if offered := got(e.prepare(e.spell("blight:plant", 4))); len(offered) != 0 {
		t.Fatalf("a withered plant offered again: %v", offered)
	}
	e.refill()

	// Fire Bolt: an attack roll against Armor Class 14 (+2 half cover), 3d10 at
	// total level 11; carried objects never ignite.
	e.exec(`UPDATE npcs SET hp=200,properties=jsonb_set(properties,'{srd521_spell_target,cover}','"half"') WHERE id=$1`, near)
	crate := e.object("Dry crate", 100, true, false)
	torch := e.object("Carried torch", 100, true, true)
	farCrate := e.object("Far crate", 121, true, false)
	if offered := got(e.prepare(e.spell("fire-bolt", 0))); !slices.Contains(offered, crate) || !slices.Contains(offered, torch) || slices.Contains(offered, farCrate) {
		t.Fatalf("Fire Bolt targets: %v", offered)
	}
	// d20 8 + 7 = 15 misses AC 16 behind half cover.
	e.dice.face = 8
	if miss := e.cast("fire-bolt", 0, near); e.hp(near) != "200" || !strings.HasPrefix(miss.Results[0].Outcome, "miss") {
		t.Fatalf("missed: %+v", miss)
	}
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,cover}','"none"') WHERE id=$1`, near)
	if hit := e.cast("fire-bolt", 0, near); hit.Total != 24 || len(hit.Dice) != 3 || e.hp(near) != "176" {
		t.Fatalf("hit: %+v", hit)
	}
	if ignited := e.cast("fire-bolt", 0, crate); !strings.Contains(ignited.Results[0].Outcome, "starts burning") || !e.isBurning(crate) {
		t.Fatalf("crate: %+v", ignited)
	}
	if carried := e.cast("fire-bolt", 0, torch); !strings.Contains(carried.Results[0].Outcome, "does not start burning") || e.isBurning(torch) {
		t.Fatalf("torch: %+v", carried)
	}
	e.dice.face = 3
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}','121') WHERE id=$1`, near)
	if offered := got(e.prepare(e.spell("fire-bolt", 0))); slices.Contains(offered, near) {
		t.Fatal("a creature 121 feet away was offered")
	}
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_target,distance_feet}','30') WHERE id=$1`, near)

	// Ray of Frost and Shocking Grasp: range 60 and touch.
	e.dice.face = 12
	if ray := e.cast("ray-of-frost", 0, near); len(ray.Dice) != 3 || !strings.Contains(ray.Results[0].Outcome, "Speed is reduced by 10 feet") {
		t.Fatalf("Ray of Frost: %+v", ray)
	}
	if offered := got(e.prepare(e.spell("shocking-grasp", 0))); slices.Contains(offered, near) || slices.Contains(offered, far) {
		t.Fatalf("Shocking Grasp reached %v", offered)
	}
	e.dice.face = 3
	if miss := e.cast("ray-of-frost", 0, near); strings.Contains(miss.Results[0].Outcome, "Speed") {
		t.Fatalf("a miss slowed: %+v", miss)
	}
}

func TestIntegrationCircleSelfAndConditionSpells(t *testing.T) {
	e := newCircleEnv(t, "Circle self and condition spells")
	e.dice.face = 3

	// Lesser Restoration: one instance, and nothing else.
	instance := func(id, condition, source string) map[string]any {
		return map[string]any{"id": id, "condition": condition, "source": "srd-5.2.1:content/" + source}
	}
	setConditions := func(id uuid.UUID, flags map[string]any, instances ...map[string]any) {
		flags["instances"] = instances
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_conditions}',$2::jsonb) WHERE id=$1`, id, e.encode(flags))
	}
	setConditions(e.mira, map[string]any{}, instance("venom-a", "poisoned", "monsters/giant-spider"), instance("venom-b", "poisoned", "monsters/giant-wasp"), instance("dark", "blinded", "spells/darkness"))
	setConditions(e.bram, map[string]any{}, instance("held", "paralyzed", "monsters/ghoul"))
	targets := func(p *game.ActionPreview) []string {
		out := []string{}
		for _, target := range p.Targets {
			out = append(out, target.Label)
		}
		return out
	}
	poison := e.prepare(e.spell("lesser-restoration:poisoned", 2))
	if got := targets(poison); len(got) != 2 || !strings.Contains(got[0], "giant spider") || !strings.Contains(got[1], "giant wasp") {
		t.Fatalf("poison instances: %v", got)
	}
	e.unavailable("lesser-restoration", 2, "Choose")
	for _, entry := range []string{"lesser-restoration:stunned", "lesser-restoration:charmed", "lesser-restoration:frightened"} {
		if e.prepare(e.spell(entry, 2)).Available {
			t.Fatalf("%s offered", entry)
		}
	}
	if got := targets(e.prepare(e.spell("lesser-restoration:charmed", 2))); len(got) != 0 {
		t.Fatal("a refused condition listed targets")
	}
	ended := e.cast("lesser-restoration:poisoned", 2, poison.Targets[0].ID)
	if ended.SlotLevel != 2 || !strings.Contains(ended.Results[0].Outcome, "poisoned") {
		t.Fatalf("Lesser Restoration: %+v", ended)
	}
	left := e.scalar(`SELECT stats->'srd521_conditions'->>'instances' FROM player_characters WHERE id=$1`, e.mira)
	if strings.Contains(left, "venom-a") || !strings.Contains(left, "venom-b") || !strings.Contains(left, "dark") {
		t.Fatalf("instances left: %s", left)
	}
	// A Bonus Action: it leaves the Magic action for another spell.
	paralysis := e.prepare(e.spell("lesser-restoration:paralyzed", 2))
	if len(paralysis.Targets) != 1 || paralysis.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("paralysis: %+v", paralysis)
	}
	e.cast("lesser-restoration:paralyzed", 2, paralysis.Targets[0].ID)
	if strings.Contains(e.scalar(`SELECT COALESCE(stats->'srd521_conditions'->>'instances','') FROM player_characters WHERE id=$1`, e.bram), "held") {
		t.Fatal("Paralyzed stayed")
	}
	// Mira is no longer able to take any action while Paralyzed herself.
	setConditions(e.mira, map[string]any{}, instance("held", "paralyzed", "monsters/ghoul"))
	if p := e.prepare(e.spell("lesser-restoration:paralyzed", 2)); p.Available {
		t.Fatalf("a paralyzed caster cast: %+v", p)
	}
	e.exec(`UPDATE player_characters SET stats=stats-'srd521_conditions' WHERE id=$1`, e.mira)

	// Misty Step: a ruled, seen, unoccupied space within 30 feet; it is used once.
	teleport := func(distance int, seen, occupied bool) {
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_teleport}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"profile": "teleport-v1", "location_id": e.location, "hidden": false, "distance_feet": distance, "seen": seen, "occupied": occupied, "foe_distance_feet": nil}))
	}
	var reasons []string
	for name, c := range map[string]struct {
		distance       int
		seen, occupied bool
	}{"31 feet": {31, true, false}, "occupied": {20, true, true}, "unseen": {20, false, false}} {
		teleport(c.distance, c.seen, c.occupied)
		p := e.prepare(e.spell("misty-step", 2))
		if p.Available {
			t.Fatalf("%s offered", name)
		}
		reasons = append(reasons, p.Reason)
	}
	if reasons[0] != reasons[1] || reasons[1] != reasons[2] {
		t.Fatalf("reasons differ, which would reveal an occupant: %v", reasons)
	}
	teleport(30, true, false)
	step := e.prepare(e.spell("misty-step", 2))
	if !step.Available || step.Costs[0].ResourceID != "bonus-action" {
		t.Fatalf("Misty Step: %+v", step)
	}
	if teleported := e.cast("misty-step", 2, e.mira); !strings.Contains(teleported.Results[0].Outcome, "teleports 30 feet") || e.prepare(e.spell("misty-step", 2)).Available {
		t.Fatalf("Misty Step: %+v", teleported)
	}

	// Fog Cloud: the slot sets the radius; only a ruled wind for this cast
	// disperses it.
	e.refill()
	e.exec(`UPDATE player_characters SET stats=stats-'srd521_spell_areas' WHERE id=$1`, e.mira)
	e.area("fog-cloud", areaOptions{distance: 120, size: 20})
	fog := e.cast("fog-cloud", 1, e.mira)
	if !strings.Contains(fog.Results[0].Outcome, "20-foot-radius") || fog.After == nil || fog.After.ExpiresAt-fog.After.StartedAt != 3600 {
		t.Fatalf("Fog Cloud: %+v", fog)
	}
	e.unavailable("fog-cloud", 2, "ruled sphere")
	e.area("fog-cloud", areaOptions{distance: 120, size: 40})
	if wide := e.cast("fog-cloud", 2, e.mira); !strings.Contains(wide.Results[0].Outcome, "40-foot-radius") {
		t.Fatalf("slot 2: %+v", wide)
	}
	e.unavailable("fog-cloud:disperse", 0, "strong wind")
	wind := func(cast string) {
		e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_strong_wind}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"profile": "strong-wind-v1", "location_id": e.location, "cast_id": cast}))
	}
	wind(uuid.NewString())
	e.unavailable("fog-cloud:disperse", 0, "strong wind")
	castID := e.scalar(`SELECT stats#>>'{srd521,casting,concentration,id}' FROM player_characters WHERE id=$1`, e.mira)
	wind(castID)
	slots := e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira)
	if gone := e.cast("fog-cloud:disperse", 0, e.mira); gone.SlotsAfter != gone.SlotsBefore || gone.After != nil || e.scalar(`SELECT stats#>>'{srd521,casting,spell_cohort,slots}' FROM player_characters WHERE id=$1`, e.mira) != slots {
		t.Fatalf("dispersal: %+v", gone)
	}
	// Fog Cloud deals nothing and poisons nobody.
	if strings.Contains(e.encode(fog), "damage") || strings.Contains(e.encode(fog), "Poisoned") {
		t.Fatalf("Fog Cloud harmed: %+v", fog)
	}
}

func TestIntegrationCircleEncounter(t *testing.T) {
	e := newCircleEnv(t, "Circle encounter")
	rival := e.creature("Rival", 200, 5, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, rival, e.mira.String())
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, rival))
	if !e.encounter().Active().Player {
		e.action(combat.EncounterEndTurn)
	}
	actor := func(id uuid.UUID) combat.EncounterActor {
		t.Helper()
		for _, a := range e.encounter().Actors {
			if a.ID == id {
				return a
			}
		}
		t.Fatal("no actor")
		return combat.EncounterActor{}
	}
	endTurn := func() *engine.TurnResult {
		t.Helper()
		e.dice.face = 3
		r := e.action(combat.EncounterEndTurn)
		if !e.encounter().Active().Player {
			t.Fatal("the turn did not return to the player")
		}
		return r
	}

	// Fog Cloud is offered here: its obscurement is read by the sight rule.
	e.area("fog-cloud", areaOptions{distance: 120, size: 20})
	if p := e.prepare(e.spell("fog-cloud", 1)); !p.Available {
		t.Fatalf("Fog Cloud in an encounter: %+v", p)
	}

	// Shocking Grasp: a melee attack within the encounter's 5 feet; the target
	// can't make Opportunity Attacks until the start of its next turn.
	e.dice.face = 12
	grasp := e.cast("shocking-grasp", 0, rival)
	if len(grasp.Dice) != 3 || !actor(rival).NoOpportunity || e.hp(rival) != "176" {
		t.Fatalf("Shocking Grasp: %+v %s", grasp, e.hp(rival))
	}
	endTurn()
	if actor(rival).NoOpportunity {
		t.Fatal("the rider outlived the target's turn start")
	}
	// Ray of Frost: Speed -10 until the start of the caster's next turn.
	e.dice.face = 12
	e.cast("ray-of-frost", 0, rival)
	if a := actor(rival); a.SlowedFeet != 10 || a.SlowedBy != e.mira {
		t.Fatalf("slow: %+v", a)
	}
	endTurn()
	if actor(rival).SlowedFeet != 0 {
		t.Fatal("the slow outlived the caster's next turn start")
	}
	e.dice.face = 3
	e.refill()

	// Sleep: an encounter creature saves, then saves again at the end of its
	// next turn; damage ends only Sleep.
	e.area("sleep", areaOptions{distance: 60, size: 5, creatures: []uuid.UUID{rival}})
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,sleeps}','false') WHERE id=$1`, rival)
	calls := e.dice.calls
	if awake := e.cast("sleep", 1, rival); !strings.Contains(awake.Results[0].Outcome, "doesn't sleep") || e.dice.calls != calls || len(actor(rival).Instances) != 0 {
		t.Fatalf("a creature that doesn't sleep: %+v", awake)
	}
	endTurn()
	e.exec(`UPDATE npcs SET properties=jsonb_set(jsonb_set(properties,'{srd521_spell_defense,sleeps}','true'),'{srd521_spell_defense,exhaustion_immune}','true') WHERE id=$1`, rival)
	calls = e.dice.calls
	if immune := e.cast("sleep", 1, rival); !strings.Contains(immune.Results[0].Outcome, "immune to Exhaustion") || e.dice.calls != calls || len(actor(rival).Instances) != 0 {
		t.Fatalf("a creature immune to Exhaustion: %+v", immune)
	}
	endTurn()
	e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_spell_defense,exhaustion_immune}','false') WHERE id=$1`, rival)
	e.cast("sleep", 1, rival)
	if a := actor(rival); len(a.Instances) != 1 || a.Instances[0].Condition != srd521.ConditionIncapacitated || a.Instances[0].Source != srd521.SleepSource || gripOf(e.encounter(), "sleep") == nil || gripOf(e.encounter(), "sleep").DC != 15 {
		t.Fatalf("first stage: %+v", actor(rival))
	}
	// The sleeper takes its turn without acting; its second save fails.
	turn := endTurn()
	saves := payloadOf(t, turn).Saves
	if a := actor(rival); !a.Prone || len(a.Instances) != 1 || a.Instances[0].Condition != srd521.ConditionUnconscious || gripOf(e.encounter(), "sleep") == nil || len(saves) != 1 || saves[0].Trigger != "repeat" || saves[0].Success {
		t.Fatalf("second stage: %+v %+v", actor(rival), saves)
	}
	if len(payloadOf(t, turn).NPC) != 0 {
		t.Fatal("an Incapacitated creature attacked")
	}
	// Fire Bolt hits a sleeper within 5 feet for a Critical Hit; the damage
	// ends Sleep, and Prone stays.
	e.dice.face = 12
	before := e.hp(rival)
	bolt := e.cast("fire-bolt", 0, rival)
	if !strings.HasPrefix(bolt.Results[0].Outcome, "critical-hit") || e.hp(rival) == before || gripOf(e.encounter(), "sleep") != nil || len(actor(rival).Instances) != 0 || !actor(rival).Prone {
		t.Fatalf("damage on a sleeper: %+v %+v", bolt, actor(rival))
	}
	e.dice.face = 3
	endTurn()
	e.refill()

	// Shaking the sleeper awake takes an action within 5 feet.
	e.cast("sleep", 1, rival)
	endTurn()
	if p := e.prepare(e.spell("sleep:shake", 0)); !p.Available || p.Costs[0].ResourceID != "action" {
		t.Fatalf("shake: %+v", p)
	}
	shaken := e.cast("sleep:shake", 0, e.mira)
	if gripOf(e.encounter(), "sleep") != nil || len(actor(rival).Instances) != 0 || shaken.SlotsAfter != shaken.SlotsBefore {
		t.Fatalf("shake: %+v", shaken)
	}
	if e.prepare(e.spell("sleep:shake", 0)).Available {
		t.Fatal("shaking with no Sleep")
	}
	endTurn()
	// A new concentration ends the old Sleep.
	e.cast("sleep", 1, rival)
	e.action(combat.EncounterEndTurn)
	e.cast("blur", 2, e.mira)
	if gripOf(e.encounter(), "sleep") != nil || len(actor(rival).Instances) != 0 {
		t.Fatalf("Sleep outlived its concentration: %+v", gripOf(e.encounter(), "sleep"))
	}
	e.refill()

	// Blur: the NPC's attack has Disadvantage unless it perceives the caster
	// with Blindsight or Truesight; a forged claim of either doesn't count.
	attackReasons := func() []string {
		t.Helper()
		npc := payloadOf(t, endTurn()).NPC
		if len(npc) == 0 {
			t.Fatal("the NPC did not attack")
		}
		return npc[0].Disadvantage
	}
	if got := attackReasons(); !slices.Contains(got, srd521.BlurDisadvantage) {
		t.Fatalf("Blur: %v", got)
	}
	senses := func(profile string, actorID uuid.UUID, blind, true_ int) {
		e.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_senses}',$2::jsonb) WHERE id=$1`, rival, e.encode(map[string]any{"profile": profile, "actor_id": actorID, "location_id": e.location, "blindsight_feet": blind, "truesight_feet": true_}))
	}
	senses("attacker-senses-v1", uuid.New(), 60, 60)
	if got := attackReasons(); !slices.Contains(got, srd521.BlurDisadvantage) {
		t.Fatalf("a sense ruled for another creature counted: %v", got)
	}
	senses("claimed-senses", rival, 60, 60)
	if got := attackReasons(); !slices.Contains(got, srd521.BlurDisadvantage) {
		t.Fatalf("a forged profile counted: %v", got)
	}
	senses("attacker-senses-v1", rival, 4, 0)
	if got := attackReasons(); !slices.Contains(got, srd521.BlurDisadvantage) {
		t.Fatalf("Blindsight 4 feet reached 5: %v", got)
	}
	senses("attacker-senses-v1", rival, 5, 0)
	if got := attackReasons(); slices.Contains(got, srd521.BlurDisadvantage) {
		t.Fatalf("Blindsight did not bypass Blur: %v", got)
	}
	senses("attacker-senses-v1", rival, 0, 60)
	if got := attackReasons(); slices.Contains(got, srd521.BlurDisadvantage) {
		t.Fatalf("Truesight did not bypass Blur: %v", got)
	}
	e.exec(`UPDATE npcs SET properties=properties-'srd521_senses' WHERE id=$1`, rival)
	// Dodge is unrelated: it stays when Blur's concentration ends.
	e.action(srd521.EndConcentration)
	e.action(combat.EncounterDodge)
	if got := attackReasons(); slices.Contains(got, srd521.BlurDisadvantage) || !slices.Contains(got, combat.DodgeDisadvantage) {
		t.Fatalf("after Blur ended: %v", got)
	}

	// Misty Step in the encounter moves the caster to the ruled distance.
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_teleport}',$2::jsonb) WHERE id=$1`, e.mira, e.encode(map[string]any{"profile": "teleport-v1", "location_id": e.location, "hidden": false, "distance_feet": 25, "seen": true, "occupied": false, "foe_distance_feet": nil}))
	e.unavailable("misty-step", 2, "how far the space is from each creature")
	e.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_teleport,foe_distance_feet}','25') WHERE id=$1`, e.mira)
	e.cast("misty-step", 2, e.mira)
	if *e.encounter().Space.DistanceFeet != 25 {
		t.Fatalf("distance %d", *e.encounter().Space.DistanceFeet)
	}
	// A 15-foot cone can't be ruled to reach a foe 25 feet away.
	endTurn()
	e.area("burning-hands", areaOptions{distance: 0, size: 15, creatures: []uuid.UUID{rival}})
	e.unavailable("burning-hands", 1, "no longer reaches")
	e.refill()
}

func TestIntegrationCircleZones(t *testing.T) {
	e := newCircleEnv(t, "Circle zones")
	rival := e.creature("Rival", 200, 5, "none")
	e.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_target',jsonb_build_object('profile','unarmored-fixture-v1','actor_id',$2::text,'distance_feet',5)) WHERE id=$1`, rival, e.mira.String())
	e.confirm(e.request(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterStart}, rival))
	if !e.encounter().Active().Player {
		e.action(combat.EncounterEndTurn)
	}
	endTurn := func() circlePayload {
		t.Helper()
		e.dice.face = 3
		r := e.action(combat.EncounterEndTurn)
		return payloadOf(t, r)
	}

	// Insect Plague: the appearance save and damage, then a save where each
	// creature ends its turn, once per turn. No creature is summoned.
	creatures := e.scalar(`SELECT count(*)::text FROM npcs WHERE campaign_id=$1`, e.campaign)
	e.area("insect-plague", areaOptions{distance: 300, size: 20, creatures: []uuid.UUID{rival}})
	plague := e.cast("insect-plague", 5, e.mira)
	if plague.Total != 12 || len(plague.Dice) != 4 || e.hp(rival) != "188" || e.encounter().Zone == nil || e.encounter().Zone.Spell != "insect-plague" {
		t.Fatalf("Insect Plague: %+v zone=%+v hp=%s", plague, e.encounter().Zone, e.hp(rival))
	}
	turn := endTurn()
	if len(turn.Saves) != 1 || turn.Saves[0].Trigger != "turn-end" || turn.Saves[0].Damage != 12 || e.hp(rival) != "176" {
		t.Fatalf("turn end: %+v hp=%s", turn.Saves, e.hp(rival))
	}
	if e.scalar(`SELECT count(*)::text FROM npcs WHERE campaign_id=$1`, e.campaign) != creatures {
		t.Fatal("a summoned creature was invented")
	}
	// Upcast: slot 6 rolls one more die.
	e.refill()
	if up := e.cast("insect-plague", 6, e.mira); len(up.Dice) != 5 || up.Total != 15 {
		t.Fatalf("Insect Plague slot 6: %+v", up)
	}
	// Concentration ends: the zone is gone and forces nothing.
	e.action(srd521.EndConcentration)
	hp := e.hp(rival)
	if turn := endTurn(); len(turn.Saves) != 0 || e.hp(rival) != hp || e.encounter().Zone != nil {
		t.Fatalf("after concentration: %+v", turn.Saves)
	}
	e.refill()

	// Sleet Storm: nobody inside when cast; the ruling later names the rival,
	// who saves once on entering that turn however often it is ruled in.
	e.area("sleet-storm", areaOptions{distance: 150, size: 20})
	e.cast("sleet-storm", 3, e.mira)
	if e.encounter().Zone == nil || len(e.encounter().Zone.Members) != 0 {
		t.Fatalf("zone: %+v", e.encounter().Zone)
	}
	e.area("sleet-storm", areaOptions{distance: 150, size: 20, creatures: []uuid.UUID{rival}})
	enter := payloadOf(t, e.action(combat.EncounterMove))
	if len(enter.Saves) != 1 || enter.Saves[0].Trigger != "enters" || enter.Saves[0].Success || !actorProne(e.encounter(), rival) {
		t.Fatalf("entry: %+v", enter.Saves)
	}
	e.area("sleet-storm", areaOptions{distance: 150, size: 20})
	e.action(combat.EncounterMove)
	e.area("sleet-storm", areaOptions{distance: 150, size: 20, creatures: []uuid.UUID{rival}})
	if again := payloadOf(t, e.action(combat.EncounterMove)); len(again.Saves) != 0 {
		t.Fatalf("a repeated entry in one turn saved again: %+v", again.Saves)
	}
	endTurn()
	// The caster standing in her own storm from the start saves at the start
	// of her turn and, failing, falls Prone and loses Concentration, which
	// ends the storm. The rival saves at the start of its own turn.
	e.action(srd521.EndConcentration)
	e.refill()
	e.area("sleet-storm", areaOptions{distance: 150, size: 20, creatures: []uuid.UUID{rival, e.mira}})
	e.cast("sleet-storm", 3, e.mira)
	if got := e.encounter().Zone; got == nil || len(got.Members) != 2 {
		t.Fatalf("members: %+v", got)
	}
	turn = endTurn()
	var starts []string
	for _, s := range turn.Saves {
		starts = append(starts, s.Trigger+":"+s.Creature)
	}
	if !slices.Contains(starts, "turn-start:Rival") || !slices.Contains(starts, "turn-start:Mira") || !actorProne(e.encounter(), e.mira) || e.encounter().Zone != nil {
		t.Fatalf("Sleet Storm start: %v zone=%+v", starts, e.encounter().Zone)
	}
	lost := false
	for _, c := range turn.Concentration {
		lost = lost || strings.Contains(c.Reason, "Sleet Storm")
	}
	if !lost || e.scalar(`SELECT COALESCE(stats#>>'{srd521,casting,concentration,spell}','') FROM player_characters WHERE id=$1`, e.mira) != "" {
		t.Fatalf("concentration: %+v", turn.Concentration)
	}
	e.refill()

	// Ice Storm's hail is Difficult Terrain until the end of the caster's NEXT
	// turn, not for the whole concentration.
	e.area("ice-storm", areaOptions{distance: 300, size: 20, creatures: []uuid.UUID{rival}})
	e.cast("ice-storm", 4, e.mira)
	if h := e.encounter().Hail; h == nil || !slices.Contains(h.Members, rival) {
		t.Fatalf("hail: %+v", h)
	}
	endTurn()
	if e.encounter().Hail == nil {
		t.Fatal("hail ended with the turn it was cast")
	}
	endTurn()
	if e.encounter().Hail != nil {
		t.Fatal("hail outlasted the end of the caster's next turn")
	}
}

func actorProne(enc *combat.Encounter, id uuid.UUID) bool {
	for _, a := range enc.Actors {
		if a.ID == id {
			return a.Prone
		}
	}
	return false
}
