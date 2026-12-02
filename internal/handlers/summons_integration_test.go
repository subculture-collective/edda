//go:build integration

package handlers_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// newNecromancer is the level 5 Wizard with Animate Dead in its book and
// prepared.
func newNecromancer(t *testing.T) *featureTable {
	t.Helper()
	f := newResourceTable(t, "wizard", 5, 10)
	f.spend(map[string]any{"spellbook": map[string]any{"cantrips": []string{"acid-splash", "chill-touch", "dancing-lights", "fire-bolt"}, "book": []string{"magic-missile", "shield", "sleep", srd521.AnimateDeadSpell}, "prepared": []string{"magic-missile", "shield", srd521.AnimateDeadSpell}}})
	f.entitleCasting([]string{}, nil)
	return f
}

// addRemains adds dead remains known to the scene, ruled distance feet from
// the caster, of the given kind and size.
func (f *featureTable) addRemains(name string, distance int, remains, size string) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `INSERT INTO npcs(campaign_id,name,hp,location_id) SELECT campaign_id,$2,0,location_id FROM npcs WHERE id=$1 RETURNING id`, f.target, name).Scan(&id))
	f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,npcs_involved) SELECT $1,COALESCE(MAX(turn_number),0)+1,'Look','game_action','Remains lie here.',ARRAY[$2]::uuid[] FROM session_logs WHERE campaign_id=$1`, f.campaign, id)
	ruling := map[string]any{"profile": "remains-v1", "actor_ids": []uuid.UUID{f.actor}, "location_id": f.location(), "hidden": false, "distance_feet": distance, "line_of_sight": true, "cover": "none"}
	kind := map[string]any{"profile": srd521.AnimateRemainsProfile, "remains": remains, "creature_type": "humanoid", "size": size}
	f.exec(`UPDATE npcs SET alive=false,hp=0,properties=jsonb_build_object('srd521_remains',$2::jsonb,'`+srd521.AnimateRemainsKey+`',$3::jsonb,'srd521_target','{"profile":"bandit-v1"}'::jsonb) WHERE id=$1`, id, encodeJSON(f.t, ruling), encodeJSON(f.t, kind))
	return id
}

func (f *featureTable) summonOf(id uuid.UUID) srd521.Summon {
	f.t.Helper()
	var raw []byte
	f.must(testPool.QueryRow(f.t.Context(), `SELECT properties->'`+srd521.SummonKey+`' FROM npcs WHERE id=$1`, id).Scan(&raw))
	var s srd521.Summon
	f.must(json.Unmarshal(raw, &s))
	return s
}

// Animate Dead (#1820, #1823) raises bones within 10 feet as a Skeleton under
// the Wizard's control for 24 hours, and reasserts that control (#1822). The
// Skeleton joins the Wizard's encounter with its own initiative, dodges until
// commanded (#1821), then attacks with its Shortsword, and takes double
// Bludgeoning damage (#1684, #1685).
func TestIntegrationAnimateDeadSkeleton(t *testing.T) {
	f := newNecromancer(t)
	f.openFoe()
	bones := f.addRemains("Fallen guard", 10, "bones", "medium")
	far := f.addRemains("Distant guard", 15, "bones", "medium")
	large := f.addRemains("Fallen ogre", 5, "corpse", "large")
	reposed := f.addRemains("Kept scout", 5, "corpse", "small")
	f.exec(`UPDATE npcs SET properties=properties||jsonb_build_object('srd521_gentle_repose',jsonb_build_array(jsonb_build_object('cast_id','c','started_at',0,'expires_at',10000000))) WHERE id=$1`, reposed)

	// Only the bones within 10 feet of a Medium Humanoid are offered; the
	// spell needs a level 3 slot and takes a minute.
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.AnimateDeadSpell, SlotLevel: 2}, "level 3 or higher slot")
	before := campaignSnapshot(t, f.campaign)
	p := f.cast(srd521.AnimateDeadSpell, 3)
	if !p.Available || len(p.Targets) != 1 || p.Targets[0].ID != bones || p.MaxTargets != 0 || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "campaign-minute", Amount: 1}) || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "spell-slot-3", Amount: 1}) || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, id := range []uuid.UUID{far, large, reposed} {
		if slices.ContainsFunc(p.Targets, func(target game.ActionTarget) bool { return target.ID == id }) {
			t.Fatalf("offered %s", id)
		}
	}
	// A level 4 slot animates up to three.
	if up := f.cast(srd521.AnimateDeadSpell, 4); up.MaxTargets != 3 {
		t.Fatalf("upcast: %+v", up)
	}
	request := f.request(p, bones)
	f.rollsBack(request, nil, append(actionStages, [2]string{"npcs", "UPDATE"})...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "rises as a Skeleton with 13 Hit Points") {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)
	summon := f.summonOf(bones)
	if summon.Kind != srd521.SummonSkeleton || summon.CasterID != f.actor.String() || summon.ControlledUntil != receipt.TimeAfter+srd521.AnimateDeadControlSeconds || f.number(`SELECT hp FROM npcs WHERE id=$1 AND alive AND name='Fallen guard (Skeleton)' AND NOT properties ? 'srd521_remains'`, bones) != 13 {
		t.Fatalf("skeleton: %+v", summon)
	}

	// Recasting on the Skeleton before control ends renews it for 24 hours.
	again := f.cast(srd521.AnimateDeadSpell+":"+srd521.CohortReassert, 3)
	if !again.Available || len(again.Targets) != 1 || again.Targets[0].ID != bones || again.MaxTargets != 4 {
		t.Fatalf("reassert preview: %+v", again)
	}
	// It may name up to four creatures.
	reassert := f.request(again, uuid.Nil)
	reassert.TargetIDs = []uuid.UUID{bones}
	renewed := receiptAs[srd521.CohortCastReceipt](t, f.roll(reassert))
	if f.summonOf(bones).ControlledUntil != renewed.TimeAfter+srd521.AnimateDeadControlSeconds || !strings.Contains(renewed.Results[0].Outcome, "reasserted") {
		t.Fatalf("reassert: %+v", renewed)
	}

	// The Skeleton is never a target; it joins with its own initiative
	// (d20 10 + 3), after the Wizard (18 + 2) and before the foe (1).
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	if len(start.Targets) != 1 || start.Targets[0].ID != f.target || !strings.Contains(strings.Join(start.Options, " "), "the skeleton you made with Animate Dead") {
		t.Fatalf("start preview: %+v", start)
	}
	f.roll(f.request(start, f.target), 18, 1, 10)
	e := f.encounter()
	if len(e.Allies()) != 1 || e.Actors[1].ID != bones || e.Actors[1].Initiative != 13 || e.Actors[1].Foe.Summon == nil {
		t.Fatalf("start: %+v", e.Actors)
	}

	// With no command it takes the Dodge action.
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if !strings.Contains(result.Narrative, "Fallen guard (Skeleton) takes the Dodge action") || !f.actor2(bones).Dodging {
		t.Fatalf("dodge: %s", result.Narrative)
	}

	// A Bonus Action commands it to attack; the foe is ruled 30 feet from the
	// Wizard and within 5 feet of the Skeleton.
	f.refused(game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: "guard"}, "Choose the command")
	command := f.previewIntent(game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: srd521.SummonCommandAttack})
	if !command.Available || !slices.Contains(command.Costs, game.ActionCost{ResourceID: "bonus-action", Amount: 1}) {
		t.Fatalf("command preview: %+v", command)
	}
	f.roll(f.request(command, uuid.Nil))
	if f.actor2(bones).Foe.Summon.Command != srd521.SummonCommandAttack || f.encounter().Budget.BonusAction {
		t.Fatalf("command: %+v", f.actor2(bones).Foe.Summon)
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: srd521.SummonCommandDodge}, "bonus action already spent")
	f.trusted(func(_ pgx.Tx, e *combat.Encounter) error {
		d := 30
		e.Space.DistanceFeet, e.Space.Near = &d, []uuid.UUID{bones}
		return nil
	})

	// Shortsword: d20 15 + 5 hits AC 10, d6 6 + 3 is 9. The foe strikes back
	// at the Skeleton, and its Bludgeoning damage is doubled.
	foeHP := f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target)
	result = f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6, 15)
	got := npcReceipts(t, result)
	if len(got) != 2 || got[0].Weapon != "Shortsword" || got[0].Damage != 9 || f.number(`SELECT hp FROM npcs WHERE id=$1`, f.target) != foeHP-9 {
		t.Fatalf("skeleton attack: %+v %s", got, result.Narrative)
	}
	if got[1].TargetID != bones.String() || got[1].Outcome == "miss" || !strings.Contains(got[1].Defense, "Vulnerability") || f.number(`SELECT hp FROM npcs WHERE id=$1`, bones) != 13-got[1].Damage || got[1].Damage%2 != 0 {
		t.Fatalf("foe attack: %+v", got[1])
	}
}

// After 24 hours the Skeleton stops obeying: it no longer joins the Wizard's
// encounters, and its control can't be reasserted.
func TestIntegrationAnimateDeadControlEnds(t *testing.T) {
	f := newNecromancer(t)
	f.openFoe()
	bones := f.addRemains("Fallen guard", 5, "bones", "medium")
	f.roll(f.request(f.cast(srd521.AnimateDeadSpell, 3), bones))
	if start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}); !strings.Contains(strings.Join(start.Options, " "), "Animate Dead") {
		t.Fatalf("controlled: %+v", start.Options)
	}
	f.exec(`INSERT INTO campaign_time(campaign_id,day,hour,minute) VALUES($1,3,9,0) ON CONFLICT (campaign_id) DO UPDATE SET day=3,hour=9,minute=0`, f.campaign)
	if start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}); strings.Contains(strings.Join(start.Options, " "), "Animate Dead") || len(start.Targets) != 1 {
		t.Fatalf("expired: %+v", start)
	}
	f.refused(game.ActionIntent{Kind: srd521.SpellCast, EntryID: srd521.AnimateDeadSpell + ":" + srd521.CohortReassert, SlotLevel: 3}, "No eligible known target")
}
