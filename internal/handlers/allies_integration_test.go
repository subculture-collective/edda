//go:build integration

package handlers_test

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// addNPC inserts a creature known to the scene at the target's location.
func (f *featureTable) addNPC(name string, hp int) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id) SELECT campaign_id,$2,$3,location_id FROM npcs WHERE id=$1 RETURNING id`, f.target, name, hp).Scan(&id))
	f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1::uuid,COALESCE(MAX(turn_number),0)+1,'Look','game_action','Another creature is here.',ARRAY[$2::uuid] FROM session_logs WHERE campaign_id=$1`, f.campaign, id)
	return id
}

// wolfFacts declares a Wolf of encounter group "pack" at distance from the
// player, ruled within 5 feet of near; side "ally" puts it on the player's
// side.
func (f *featureTable) wolfFacts(id uuid.UUID, hp, distance int, side string, near ...uuid.UUID) {
	f.t.Helper()
	_, version, err := srd521.BeastRecord("wolf-v1")
	f.must(err)
	within, err := json.Marshal(near)
	f.must(err)
	f.exec(`UPDATE npcs SET hp=$3,properties=$2 WHERE id=$1`, id, fmt.Sprintf(`{"srd521_target":{"profile":"wolf-v1","actor_id":"%s","encounter_group":"pack","side":%q,"distance_feet":%d,"line_of_sight":true,"cover":"none","within_5_feet":%s,"pack_ally":{"present":false},"beast":{"version":"%s","action_id":"bite","target_size":"medium"}}}`, f.actor, side, distance, within, version), hp)
}

// The level 5 Rogue's foe, a Wolf with 40 Hit Points, fights a friendly Wolf
// ruled within 5 feet of it. Initiative: the Rogue 18, the foe 1 (+2) and the
// ally 1 (+2), so the ally acts last.
func TestIntegrationAllySneakAttackAndTurns(t *testing.T) {
	f, dagger := newRogueTable(t, 5)
	ally := f.addNPC("Hound", 30)
	f.wolfFacts(f.target, 40, 5, "foe", ally)
	f.wolfFacts(ally, 30, 10, "ally")

	// The ally is never a target; the start says it joins.
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart, EntryID: dagger.String()})
	if len(start.Targets) != 1 || start.Targets[0].ID != f.target || !strings.Contains(strings.Join(start.Options, " "), "Hound fights on your side") {
		t.Fatalf("start preview: %+v", start)
	}
	result := f.roll(f.request(start, f.target), 18, 1, 1)
	e := f.encounter()
	if len(e.Actors) != 3 || !e.Actors[0].Player || len(e.Allies()) != 1 || e.Focus != f.target || !strings.Contains(result.Narrative, "1 foe and 1 ally") {
		t.Fatalf("start: %+v %s", e.Actors, result.Narrative)
	}
	attack := game.ActionIntent{Kind: srd521.MartialAttack, EntryID: dagger.String()}
	if p := f.previewIntent(attack); len(p.Targets) != 1 || p.Targets[0].ID != f.target {
		t.Fatalf("attack targets: %+v", p.Targets)
	}

	// No Advantage, but the ally is within 5 feet of the Wolf: d20 15, d4 2
	// and Sneak Attack's 3d6 of 3, 4 and 5.
	hit := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, dagger.String(), f.target, 15, 2, 3, 4, 5))
	if hit.SneakAttack == nil || hit.SneakAttack.Damage != 12 || len(hit.Advantage) != 0 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 23 {
		t.Fatalf("sneak attack: %+v", hit)
	}

	// The foe is ruled 30 feet from the Rogue: it bites the ally it is
	// engaged with instead (d20 15, d6 4: 6 damage), and the ally bites back
	// (d20 15, d6 6: 8 damage).
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error { d := 30; e.Space.DistanceFeet = &d; return nil })
	hp := f.hp()
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 4, 15, 6)
	got := npcReceipts(t, result)
	if len(got) != 2 || got[0].TargetID != ally.String() || got[1].TargetID != f.target.String() || f.hp() != hp {
		t.Fatalf("turns: %+v %s", got, result.Narrative)
	}
	if f.number(`SELECT hp FROM npcs WHERE id=$1`, ally) != 24 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 15 || !strings.Contains(result.Narrative, "Practice foe attacks Hound") || !strings.Contains(result.Narrative, "Hound attacks Practice foe") {
		t.Fatalf("damage: %s", result.Narrative)
	}
	if e = f.encounter(); !e.Active().Player || e.Round != 2 || e.Status != "active" {
		t.Fatalf("after turns: %+v", e)
	}

	// An Incapacitated ally gives no Sneak Attack, and holds its turn.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		// The ally's bite left the foe Prone; it stands.
		for i := range e.Actors {
			e.Actors[i].Prone = false
			if e.Actors[i].Ally {
				e.Actors[i].Incapacitated = true
			}
		}
		d := 5
		e.Space.DistanceFeet = &d
		return nil
	})
	plain := receiptAs[srd521.AttackReceipt](t, f.act(srd521.MartialAttack, dagger.String(), f.target, 15, 2))
	if plain.SneakAttack != nil {
		t.Fatalf("incapacitated ally: %+v", plain)
	}
}

// The level 18 Barbarian's Sundering Blow gives the ally's next attack roll
// against the foe +5; the Barbarian's own attacks never use it.
func TestIntegrationSunderingBlowHelpsAnAlly(t *testing.T) {
	f := newFeatureTable(t, "barbarian18")
	f.openFoe()
	ally := f.addNPC("Hound", 30)
	f.exec(`UPDATE npcs SET hp=100,properties=jsonb_set(jsonb_set(properties,'{srd521_target,encounter_group}','"pack"'),'{srd521_target,within_5_feet}',$2::jsonb) WHERE id=$1`, f.target, fmt.Sprintf("[%q]", ally))
	f.wolfFacts(ally, 30, 10, "ally")
	f.act(combat.EncounterStart, "", f.target, 18, 2, 2, 1)
	if e := f.encounter(); len(e.Allies()) != 1 || !e.Active().Player {
		t.Fatalf("start: %+v", e.Actors)
	}
	f.act(combat.EncounterRage, "", uuid.Nil)
	strike := func(entry string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterUnarmed, EntryID: entry}
	}
	if p := f.previewIntent(strike("damage-reckless+brutal-sundering-blow")); !p.Available || !strings.Contains(strings.Join(p.Options, " "), "+5 bonus") {
		t.Fatalf("preview: %+v", p)
	}
	hit := receiptAs[srd521.UnarmedReceipt](t, f.act(combat.EncounterUnarmed, "damage-reckless+brutal-sundering-blow", f.target, 15, 3, 3))
	if hit.Attack.BrutalStrike == nil || hit.Attack.BrutalStrike.Effect != srd521.BrutalSunderingBlow || f.actor2(f.target).SunderedBy != f.actor || !strings.Contains(hit.Effect, "Sundering Blow") {
		t.Fatalf("sundering: %+v %s", hit.Attack, hit.Effect)
	}

	// The ally (initiative 1 + 2) acts before the foe (2). The Barbarian beside the
	// foe gives it Pack Tactics. Its bite, two d20s of 2 and d6 1, has +5 from the
	// Sundering Blow: 2 + 4 + 5 = 11 hits the foe's AC 10. The foe then misses the
	// reckless Barbarian (two d20s of 1).
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 2, 2, 1, 1, 1)
	got := npcReceipts(t, result)
	if len(got) != 2 || got[0].TargetID != f.target.String() || got[0].Total != 11 || got[0].Outcome != "hit" || !strings.Contains(fmt.Sprint(got[0].Modifier.Derivation), "Sundering Blow") || f.actor2(f.target).SunderedBy != uuid.Nil {
		t.Fatalf("ally roll: %+v %s", got, result.Narrative)
	}
	// The bonus was spent: the next round's ally roll has none.
	if strings.Contains(fmt.Sprint(got[1].Modifier.Derivation), "Sundering Blow") {
		t.Fatalf("foe roll: %+v", got[1])
	}
}

// A Fireball's ruled area holds both Wolves of the pack: each saves and takes
// its own damage. A Burning Hands Cone is refused when a ruled foe stands
// farther than its length.
func TestIntegrationAreaSpellHitsEveryFoe(t *testing.T) {
	f := newResourceTable(t, "sorcerer", 5, 16)
	second := f.addNPC("Second wolf", 100)
	f.wolfFacts(f.target, 100, 10, "foe", second)
	f.wolfFacts(second, 100, 10, "foe")
	for _, id := range []uuid.UUID{f.target, second} {
		f.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_spell_target',$2::jsonb) WHERE id=$1`, id, encodeJSON(t, map[string]any{"profile": "spell-target-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": 10, "line_of_sight": true, "cover": "none", "willing": false, "max_hp": 100, "dexterity_save_modifier": 0}))
	}
	f.entitleCasting([]string{srd521.FireballSpell, srd521.BurningHandsSpell}, map[string]int{"fireball": 100, "burning-hands": 0})
	areas := func(spell string, size int) {
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521_spell_areas',$3::text,'creature_ids'],$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(t, []uuid.UUID{f.target, second}), spell)
		f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,ARRAY['srd521_spell_areas',$3::text,'size_feet'],to_jsonb($2::int)) WHERE id=$1`, f.actor, size, spell)
	}
	areas("fireball", 20)
	areas("burning-hands", 15)
	f.act(combat.EncounterStart, "", f.target, 18, 1, 1)
	if !f.encounter().Multi() {
		t.Fatal("one foe")
	}

	// The second Wolf is ruled 20 feet away: the 15-foot Cone can't reach it.
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		for i := range e.Actors {
			if e.Actors[i].ID == second {
				d := 20
				e.Actors[i].Foe.Space.DistanceFeet = &d
			}
		}
		return nil
	})
	if p := f.cast(srd521.BurningHandsSpell, 1); p.Available || !strings.Contains(p.Reason, "no longer reaches") {
		t.Fatalf("cone preview: %+v", p)
	}

	// 8d6 of 3 is 24 Fire damage: the first Wolf fails (d20 1), the second
	// succeeds (d20 20) and takes half.
	p := f.cast(srd521.FireballSpell, 3)
	if !p.Available {
		t.Fatalf("fireball preview: %+v", p)
	}
	receipt := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(p, f.actor), 3, 3, 3, 3, 3, 3, 3, 3, 1, 20))
	if receipt.Total != 24 || len(receipt.Results) < 2 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != 76 || f.number(`SELECT hp FROM npcs WHERE id=$1`, second) != 88 {
		t.Fatalf("fireball: %+v", receipt)
	}
	if f.actor2(f.target).HP != 76 || f.actor2(second).HP != 88 || f.encounter().Status != "active" {
		t.Fatalf("encounter HP: %+v", f.encounter().Actors)
	}
}
