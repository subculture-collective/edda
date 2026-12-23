//go:build integration

package handlers_test

import (
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// newFamiliarCaster is the level 5 Wizard with Find Familiar in its book and
// prepared.
func newFamiliarCaster(t *testing.T) *featureTable {
	t.Helper()
	f := newResourceTable(t, "wizard", 5, 10)
	f.spend(map[string]any{"spellbook": map[string]any{"cantrips": []string{"acid-splash", "chill-touch", "dancing-lights", "fire-bolt"}, "book": []string{"magic-missile", "shield", "sleep", srd521.FindFamiliarSpell}, "prepared": []string{"magic-missile", "shield", srd521.FindFamiliarSpell}}})
	f.entitleCasting([]string{}, nil)
	return f
}

// familiarSpace is the GM's ruling of an unoccupied space the Wizard can see.
func (f *featureTable) familiarSpace(distance int, unoccupied bool) {
	f.t.Helper()
	ruling := map[string]any{"profile": srd521.FamiliarSpaceProfile, "location_id": f.location(), "distance_feet": distance, "line_of_sight": true, "unoccupied": unoccupied}
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{`+srd521.FamiliarSpaceKey+`}',$2::jsonb) WHERE id=$1`, f.actor, encodeJSON(f.t, ruling))
}

func (f *featureTable) incense(gp int) {
	f.t.Helper()
	f.exec(`INSERT INTO items(campaign_id,player_character_id,name,item_type,rarity,quantity,properties) VALUES($1,$2,'Incense','misc','common',1,jsonb_build_object('srd521_id','incense','value_gp',$3::int))`, f.campaign, f.actor, gp)
}

func (f *featureTable) familiars() int {
	f.t.Helper()
	return f.number(`SELECT count(*) FROM npcs WHERE campaign_id=$1 AND properties->'`+srd521.SummonKey+`'->>'source'='find-familiar'`, f.campaign)
}

// familiarID is the caster's one familiar row, living or not.
func (f *featureTable) familiarID() uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(f.t.Context(), `SELECT id FROM npcs WHERE campaign_id=$1 AND (properties->'`+srd521.SummonKey+`'->>'source'='find-familiar') ORDER BY created_at DESC LIMIT 1`, f.campaign).Scan(&id))
	return id
}

func (f *featureTable) castFamiliar(entry string, slot int) *game.ActionPreview {
	f.t.Helper()
	return f.cast(srd521.FindFamiliarSpell+":"+entry, slot)
}

// confirmCast confirms the one offered target of a Find Familiar preview.
func (f *featureTable) confirmCast(p *game.ActionPreview) srd521.CohortCastReceipt {
	f.t.Helper()
	if !p.Available || len(p.Targets) != 1 {
		f.t.Fatalf("preview: %+v", p)
	}
	return receiptAs[srd521.CohortCastReceipt](f.t, f.roll(f.request(p, p.Targets[0].ID)))
}

// Find Familiar (#1711, #1716): an hour's casting with consumed incense makes
// the caster's one familiar in the GM's ruled space, in the chosen form and
// type; a Ritual spends no slot; a recast adopts a new form.
func TestIntegrationFindFamiliarCastAndReform(t *testing.T) {
	f := newFamiliarCaster(t)
	bat := familiarIntent(srd521.FindFamiliarSpell+":bat.fey", 1)

	// Each prerequisite is named: the ruled space and the incense; an unpinned
	// form is not an option.
	f.refused(bat, "unoccupied space within 10 feet")
	f.familiarSpace(11, true)
	f.refused(bat, "unoccupied space within 10 feet")
	f.familiarSpace(10, false)
	f.refused(bat, "unoccupied space within 10 feet")
	f.familiarSpace(10, true)
	f.refused(bat, "burning incense you own recorded at 10 GP or more")
	f.incense(9)
	f.refused(bat, "10 GP or more")
	f.incense(10)
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":snake", 1), "Choose one")
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":imp", 1), "Choose one")
	f.refused(familiarIntent(srd521.FindFamiliarSpell, 0), "Choose one")
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":bat", 0), "needs a level 1")

	before := campaignSnapshot(t, f.campaign)
	slots := srd521.CastSlotsLeft(f.sheet(), 1)
	p := f.castFamiliar("bat.fey", 1)
	if !p.Available || len(p.Targets) != 1 || !strings.Contains(p.Targets[0].Label, "an unoccupied space (within 10 feet)") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for resource, amount := range map[string]int{"spell-slot-1": 1, "incense": 1, "campaign-minute": 60} {
		if !containsCost(p.Costs, resource, amount) {
			t.Errorf("missing cost %s in %+v", resource, p.Costs)
		}
	}
	request := f.request(p, p.Targets[0].ID)
	f.rollsBack(request, nil, append(actionStages, [2]string{"npcs", "INSERT"}, [2]string{"items", "UPDATE"})...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.CohortCastReceipt](t, result)
	if len(receipt.Results) != 1 || !strings.Contains(receipt.Results[0].Outcome, "appears as a Fey Bat with 1 Hit Points in an unoccupied space 10 feet from you") || receipt.TimeAfter-receipt.TimeBefore != 3600 || receipt.SlotLevel != 1 {
		t.Fatalf("receipt: %+v", receipt)
	}
	f.replays(request, result)
	id := f.familiarID()
	summon := f.summonOf(id)
	if f.familiars() != 1 || summon.Kind != "bat" || summon.Type != "fey" || summon.Source != srd521.FindFamiliarSpell || summon.CasterID != f.actor.String() || summon.ControlledUntil != 0 ||
		f.number(`SELECT hp FROM npcs WHERE id=$1 AND alive AND location_id=$2`, id, f.location()) != 1 || srd521.CastSlotsLeft(f.sheet(), 1) != slots-1 ||
		f.number(`SELECT COALESCE(SUM(quantity),0) FROM items WHERE campaign_id=$1 AND name='Incense' AND (properties->>'value_gp')::int=10`, f.campaign) != 0 {
		t.Fatalf("familiar: %+v", summon)
	}
	// The cheaper incense stays; the costly one was the one consumed.
	if f.number(`SELECT COALESCE(SUM(quantity),0) FROM items WHERE campaign_id=$1 AND name='Incense' AND (properties->>'value_gp')::int=9`, f.campaign) != 1 {
		t.Fatal("the wrong incense was consumed")
	}

	// A Ritual: no slot, an hour and ten minutes, and the one familiar adopts
	// the new form: the same identity, the Owl's statistics, no Fey type.
	f.incense(25)
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":ritual-owl", 0), "unoccupied space within 10 feet")
	f.familiarSpace(10, true)
	ritual := f.castFamiliar("ritual-owl", 0)
	if !ritual.Available || containsCost(ritual.Costs, "spell-slot-1", 1) || !strings.Contains(ritual.Targets[0].Label, "your familiar adopts the new form") {
		t.Fatalf("ritual preview: %+v", ritual)
	}
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":ritual-owl", 1), "no slot")
	slots = srd521.CastSlotsLeft(f.sheet(), 1)
	reformRequest := f.request(ritual, ritual.Targets[0].ID)
	f.rollsBack(reformRequest, nil, append(actionStages, [2]string{"npcs", "UPDATE"}, [2]string{"items", "UPDATE"})...)
	reformRequest, reformResult := f.races(reformRequest)
	adopted := receiptAs[srd521.CohortCastReceipt](t, reformResult)
	f.replays(reformRequest, reformResult)
	f.replays(request, result)
	if !strings.Contains(adopted.Results[0].Outcome, "adopts the new form: appears as a Owl") || adopted.TimeAfter-adopted.TimeBefore != 4200 || adopted.SlotLevel != 0 || srd521.CastSlotsLeft(f.sheet(), 1) != slots {
		t.Fatalf("ritual receipt: %+v", adopted)
	}
	reformed := f.summonOf(id)
	if f.familiars() != 1 || f.familiarID() != id || reformed.Kind != "owl" || reformed.CasterID != f.actor.String() || reformed.Type != "" || reformed.CastID == summon.CastID || reformed.Version == summon.Version || !strings.Contains(f.text(`SELECT name FROM npcs WHERE id=$1`, id), "(Owl)") {
		t.Fatalf("reform: %+v", reformed)
	}
}

// At 0 Hit Points the familiar disappears until the spell is cast again; a
// dismissal forever leaves nothing to recast over (#1715, #1716).
func TestIntegrationFamiliarDisappearsAndReturns(t *testing.T) {
	f := newFamiliarCaster(t)
	f.familiarSpace(5, true)
	f.incense(10)
	f.confirmCast(f.castFamiliar("rat", 1))
	id := f.familiarID()

	// It drops to 0 Hit Points: gone, and no follow-up brings it back.
	f.exec(`UPDATE npcs SET hp=0,alive=false,properties=properties||'{"srd521_death":{"cause":"damage"}}'::jsonb WHERE id=$1`, id)
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":"+srd521.CohortFamiliarReappear, 0), "not in its pocket dimension")
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":"+srd521.CohortFamiliarDismiss, 0), "no familiar")
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":"+srd521.CohortFamiliarSenses, 0), "no familiar")

	// Casting again (here, a Bat) revives the same one at the new form's Hit Points.
	f.incense(10)
	f.familiarSpace(5, true)
	f.confirmCast(f.castFamiliar("bat", 1))
	if f.familiars() != 1 || f.familiarID() != id || f.summonOf(id).Kind != "bat" || f.number(`SELECT hp FROM npcs WHERE id=$1 AND alive AND NOT properties ? 'srd521_death'`, id) != 1 {
		t.Fatalf("returned: %+v", f.summonOf(id))
	}

	// Dismissed forever, it is gone and the next cast makes a new one.
	f.confirmFollowUp(srd521.CohortFamiliarDismissForever)
	if f.familiars() != 0 || f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND NOT alive AND location_id IS NULL`, id) != 1 {
		t.Fatal("dismissed forever")
	}
	f.incense(10)
	f.familiarSpace(5, true)
	f.confirmCast(f.castFamiliar("hawk", 1))
	if f.familiars() != 1 || f.familiarID() == id || f.summonOf(f.familiarID()).Kind != "hawk" {
		t.Fatal("a new familiar")
	}
}

func (f *featureTable) confirmFollowUp(choice string) srd521.CohortCastReceipt {
	f.t.Helper()
	p := f.castFamiliar(choice, 0)
	if !p.Available || len(p.Targets) != 1 {
		f.t.Fatalf("%s: %+v", choice, p)
	}
	return receiptAs[srd521.CohortCastReceipt](f.t, f.roll(f.request(p, p.Targets[0].ID)))
}

// Telepathy and shared senses are receipt facts of the stat block and the ruled
// distance (#1713); a dismissed familiar leaves the encounter and returns
// within 30 feet (#1715); in an encounter it has its own initiative, takes the
// Dodge action and can't be commanded to attack (#1712).
func TestIntegrationFamiliarSensesDismissalAndEncounter(t *testing.T) {
	f := newFamiliarCaster(t)
	f.openFoe()
	f.familiarSpace(10, true)
	f.incense(10)
	f.confirmCast(f.castFamiliar("bat", 1))
	id := f.familiarID()

	// A Bonus Action shares its special senses, and tells telepathy by the
	// ruled distance.
	senses := f.castFamiliar(srd521.CohortFamiliarSenses, 0)
	if !senses.Available || !containsCost(senses.Costs, "bonus-action", 1) || containsCost(senses.Costs, "incense", 1) {
		t.Fatalf("senses preview: %+v", senses)
	}
	shared := f.confirmFollowUp(srd521.CohortFamiliarSenses)
	if outcome := shared.Results[0].Outcome; !strings.Contains(outcome, "until the start of your next turn") || !strings.Contains(outcome, "blindsight 60 feet") || !strings.Contains(outcome, "within 100 feet: you communicate telepathically") || strings.Contains(outcome, "darkvision") {
		t.Fatalf("senses: %q", outcome)
	}
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,distance_feet}','101') WHERE id=$1`, id)
	if far := f.confirmFollowUp(srd521.CohortFamiliarSenses); !strings.Contains(far.Results[0].Outcome, "out of telepathic range") {
		t.Fatalf("far: %+v", far)
	}
	f.exec(`UPDATE npcs SET properties=jsonb_set(properties,'{srd521_target,distance_feet}','10') WHERE id=$1`, id)

	// Dismissed to a pocket dimension: out of the scene and the encounter, and
	// nothing to see through.
	f.confirmFollowUp(srd521.CohortFamiliarDismiss)
	bond := f.summonOf(id)
	if !bond.Dismissed || f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive AND location_id IS NULL`, id) != 1 {
		t.Fatalf("dismissed: %+v", bond)
	}
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":"+srd521.CohortFamiliarSenses, 0), "no familiar")
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":"+srd521.CohortFamiliarDismiss, 0), "no familiar")
	if start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart}); strings.Contains(strings.Join(start.Options, " "), "your familiar") {
		t.Fatalf("a dismissed familiar joined: %+v", start.Options)
	}
	// Back only into a ruled, unoccupied space within 30 feet.
	f.familiarSpace(31, true)
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":"+srd521.CohortFamiliarReappear, 0), "within 30 feet")
	f.familiarSpace(30, false)
	f.refused(familiarIntent(srd521.FindFamiliarSpell+":"+srd521.CohortFamiliarReappear, 0), "within 30 feet")
	f.familiarSpace(30, true)
	back := f.confirmFollowUp(srd521.CohortFamiliarReappear)
	if !strings.Contains(back.Results[0].Outcome, "reappears in an unoccupied space 30 feet from you") || f.summonOf(id).Dismissed || f.number(`SELECT count(*) FROM npcs WHERE id=$1 AND alive AND location_id=$2`, id, f.location()) != 1 {
		t.Fatalf("reappear: %+v", back)
	}

	// In the encounter it rolls its own initiative (d20 10 + the Bat's +2),
	// dodges on its turn and is never commandable to attack.
	start := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
	if len(start.Targets) != 1 || start.Targets[0].ID != f.target || !strings.Contains(strings.Join(start.Options, " "), "your familiar, fights on your side with its own initiative") {
		t.Fatalf("start preview: %+v", start)
	}
	f.roll(f.request(start, f.target), 18, 1, 10)
	e := f.encounter()
	if len(e.Allies()) != 1 || e.Actors[1].ID != id || e.Actors[1].Initiative != 12 || e.Actors[1].Foe.Summon == nil || !e.Actors[1].Foe.Summon.Familiar() {
		t.Fatalf("start: %+v", e.Actors)
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterCommandUndead, EntryID: srd521.SummonCommandAttack}, "No creature you made with Animate Dead")
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if !strings.Contains(result.Narrative, "takes the Dodge action") || !f.actor2(id).Dodging {
		t.Fatalf("dodge: %s", result.Narrative)
	}
	for _, r := range npcReceipts(t, result) {
		if r.Weapon == "Bite" {
			t.Fatalf("the familiar attacked: %+v", r)
		}
	}
}

func familiarIntent(entry string, slot int) game.ActionIntent {
	return game.ActionIntent{Kind: srd521.SpellCast, EntryID: entry, SlotLevel: slot}
}

func (f *featureTable) text(sql string, args ...any) string {
	f.t.Helper()
	var v string
	f.must(testPool.QueryRow(f.t.Context(), sql, args...).Scan(&v))
	return v
}
