//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/combat"
	"git.subcult.tv/subculture-collective/edda/internal/engine"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
)

// newBardTable is an isolated Bard of level with Charisma charisma, weaponless,
// facing the spatial fixture's foe.
func newBardTable(t *testing.T, level, charisma int) *featureTable {
	t.Helper()
	f := newResourceTable(t, "bard", level, charisma)
	f.exec(`UPDATE items SET equipped=false WHERE player_character_id=$1`, f.actor)
	return f
}

// friend adds one more character of the campaign owner in the Bard's scene,
// with the given trusted ruling about what it perceives of the Bard.
func (f *featureTable) friend(name, ruling string) uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `INSERT INTO player_characters(campaign_id,user_id,name,stats,hp,max_hp,level,status,abilities,current_location_id)
 SELECT campaign_id,user_id,$2,jsonb_build_object('srd521_inspiration_target',$3::jsonb),9,9,1,'active','[]'::jsonb,current_location_id FROM player_characters WHERE id=$1 RETURNING id`, f.actor, name, ruling).Scan(&id))
	return id
}

func (f *featureTable) ruling(distance int, see, hear string) string {
	return fmt.Sprintf(`{"profile":"inspiration-target-v1","actor_ids":["%s"],"location_id":"%s","hidden":false,"distance_feet":%d,"can_see":%s,"can_hear":%s}`, f.actor, f.location(), distance, see, hear)
}

func (f *featureTable) location() uuid.UUID {
	f.t.Helper()
	var id uuid.UUID
	f.must(testPool.QueryRow(context.Background(), `SELECT current_location_id FROM player_characters WHERE id=$1`, f.actor).Scan(&id))
	return id
}

func (f *featureTable) held(id uuid.UUID) *srd521.HeldInspiration {
	f.t.Helper()
	var raw *string
	f.must(testPool.QueryRow(context.Background(), `SELECT (stats->'srd521_bardic_inspiration')::text FROM player_characters WHERE id=$1`, id).Scan(&raw))
	if raw == nil {
		return nil
	}
	var held srd521.HeldInspiration
	f.must(json.Unmarshal([]byte(*raw), &held))
	return &held
}

func (f *featureTable) targetIDs(p *game.ActionPreview) []uuid.UUID {
	var ids []uuid.UUID
	for _, target := range p.Targets {
		ids = append(ids, target.ID)
	}
	return ids
}

func TestIntegrationBardicInspirationGivesOneDieToAnotherCreature(t *testing.T) {
	f := newBardTable(t, 1, 12)
	give := game.ActionIntent{Kind: srd521.BardicInspirationGive}
	// Hearing alone at exactly 60 feet is enough; the others are never offered.
	hearer := f.friend("Hearer", f.ruling(60, "false", "true"))
	f.friend("Too far", f.ruling(61, "true", "true"))
	f.friend("Deaf and blind", f.ruling(10, "false", "false"))
	f.friend("Unknown senses", fmt.Sprintf(`{"profile":"inspiration-target-v1","actor_ids":["%s"],"location_id":"%s","hidden":false,"distance_feet":10}`, f.actor, f.location()))
	f.friend("Hidden", strings.Replace(f.ruling(10, "true", "true"), `"hidden":false`, `"hidden":true`, 1))

	// The preview is inert and names the cost; no one but the hearer is offered.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(give)
	options := strings.Join(p.Options, " ")
	if !p.Available || !slices.Equal(f.targetIDs(p), []uuid.UUID{hearer}) || !strings.Contains(options, "1 of 1 Bardic Inspiration uses") || !strings.Contains(options, "d6") || len(p.Costs) != 2 || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, intent := range []game.ActionIntent{{Kind: srd521.BardicInspirationGive, EntryID: "x"}, {Kind: srd521.BardicInspirationGive, Ability: "strength"}, {Kind: srd521.BardicInspirationGive, Skill: "athletics"}, {Kind: srd521.BardicInspirationGive, SlotLevel: 1}} {
		f.refused(intent, "isolated class feature Bard")
	}

	// Self, an unoffered creature and a missing target are refused with no write.
	request := f.request(p, f.actor)
	for _, target := range []uuid.UUID{f.actor, uuid.New(), uuid.Nil} {
		request.TargetID = target
		if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, request); err == nil || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("target %s: %v", target, err)
		}
	}
	request = f.request(p, hearer)
	f.rollsBack(request, nil, actionStages...)
	// The Bard's own write fails after the recipient's: neither stays.
	restore := rejectWriteTo(t, f.actor)
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, request); err == nil || !strings.Contains(err.Error(), "injected stage failure") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("Bard write failure: %v", err)
	}
	restore()
	request, result := f.races(request)
	given := receiptAs[srd521.InspirationReceipt](t, result)
	// No die was rolled; the day-1 08:00 clock plus one hour is second 32400.
	if given.Die != 6 || given.UsesBefore != 1 || given.UsesAfter != 0 || given.GivenAt != 28800 || given.ExpiresAt != 32400 || given.TargetID != hearer.String() {
		t.Fatalf("receipt: %+v", given)
	}
	held := f.held(hearer)
	if held == nil || held.Die != 6 || held.GivenBy != f.actor.String() || held.ExpiresAt != 32400 || f.ledger().InspirationSpent != 1 || f.held(f.actor) != nil {
		t.Fatalf("saved: %+v ledger %+v", held, f.ledger())
	}
	if !strings.Contains(result.Narrative, "Hearer holds a d6") || f.number(`SELECT (stats->'custom'->>'keep')::int FROM player_characters WHERE id=$1`, f.actor) != 7 {
		t.Fatalf("narrative: %s", result.Narrative)
	}
	f.replays(request, result)

	// No use remains, and a die the recipient already holds is never replaced.
	f.refused(give, "No Bardic Inspiration use remains")
	f.spend(map[string]any{"inspiration_spent": 0})
	f.refused(give, "holding no Bardic Inspiration die")
	// Once the hour passes the creature may receive another.
	f.exec(`UPDATE campaign_time SET hour=9,minute=0 WHERE campaign_id=$1`, f.campaign)
	if p := f.previewIntent(give); !p.Available || !slices.Equal(f.targetIDs(p), []uuid.UUID{hearer}) {
		t.Fatalf("after expiry: %+v", p)
	}
}

func TestIntegrationBardicInspirationNeedsTheCurrentRuling(t *testing.T) {
	f := newBardTable(t, 3, 16)
	give := game.ActionIntent{Kind: srd521.BardicInspirationGive}
	friend := f.friend("Friend", f.ruling(30, "true", "false"))
	p := f.previewIntent(give)
	request := f.request(p, friend)
	// A ruling that changes after the preview makes it stale, and nothing saves.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_inspiration_target,distance_feet}','90') WHERE id=$1`, friend)
	before := campaignSnapshot(t, f.campaign)
	if _, err := f.featureEngine().ConfirmAction(context.Background(), f.campaign, request); err == nil || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("stale ruling: %v", err)
	}
	f.refused(give, "No other creature")
	// A ruling for another Bard, another scene or a foreign character is no ruling.
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_inspiration_target}',$2::jsonb) WHERE id=$1`, friend, strings.Replace(f.ruling(30, "true", "true"), f.actor.String(), uuid.NewString(), 1))
	f.refused(give, "No other creature")
	f.exec(`UPDATE player_characters SET stats=jsonb_set(stats,'{srd521_inspiration_target}',$2::jsonb) WHERE id=$1`, friend, f.ruling(30, "true", "true"))
	if p := f.previewIntent(give); !p.Available {
		t.Fatalf("restored: %+v", p)
	}
	f.exec(`UPDATE player_characters SET status='dead' WHERE id=$1`, friend)
	f.refused(give, "No other creature")
	f.exec(`UPDATE player_characters SET status='active',stats=jsonb_set(stats,'{srd521_bardic_inspiration}','{"die":7}') WHERE id=$1`, friend)
	f.refused(give, "No other creature")
}

func TestIntegrationBardicInspirationIsABonusActionInAnEncounter(t *testing.T) {
	f := newBardTable(t, 5, 16)
	give := game.ActionIntent{Kind: srd521.BardicInspirationGive}
	first, second := f.friend("First", f.ruling(20, "true", "true")), f.friend("Second", f.ruling(25, "true", "true"))
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	p := f.previewIntent(give)
	if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "d8") {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, first)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	given := receiptAs[srd521.InspirationReceipt](t, result)
	e := f.encounter()
	if given.Die != 8 || e.Budget.BonusAction || !e.Budget.Action || f.held(first) == nil || f.held(second) != nil {
		t.Fatalf("saved: %+v budget %+v", given, e.Budget)
	}
	f.replays(request, result)
	// The Bonus Action is spent, so another die waits for the next turn.
	f.refused(give, "Bonus Action")
	f.endTurn()
	p = f.previewIntent(give)
	if !p.Available || !slices.Equal(f.targetIDs(p), []uuid.UUID{second}) {
		t.Fatalf("next turn: %+v", p)
	}
	// Nothing is rolled: confirming with no queued face passes the dice check.
	f.roll(f.request(p, second))
	if f.held(second) == nil || f.ledger().InspirationSpent != 2 {
		t.Fatalf("second die: %+v", f.ledger())
	}
}

func TestIntegrationFontOfInspirationConvertsASlotWithNoAction(t *testing.T) {
	f := newBardTable(t, 5, 16)
	font := func(level int) game.ActionIntent {
		return game.ActionIntent{Kind: srd521.FontOfInspirationUse, SlotLevel: level}
	}
	f.refused(font(2), "Every Bardic Inspiration use is available")
	f.spend(map[string]any{"inspiration_spent": 2, "slots_spent": []int{0, 1}})
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	action := f.encounter().Budget

	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(font(2))
	if !p.Available || p.Costs[0] != (game.ActionCost{ResourceID: "spell-slot-2", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "not casting") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	for _, intent := range []game.ActionIntent{{Kind: srd521.FontOfInspirationUse}, font(0), font(10), font(4), {Kind: srd521.FontOfInspirationUse, SlotLevel: 2, EntryID: "x"}, {Kind: srd521.FontOfInspirationUse, SlotLevel: 2, Ability: "wisdom"}} {
		if p := f.previewIntent(intent); p.Available {
			t.Fatalf("%+v was offered", intent)
		}
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, nil, actionStages...)
	request, result := f.races(request)
	receipt := receiptAs[srd521.FontReceipt](t, result)
	if receipt.SlotLevel != 2 || receipt.SlotsBefore != 2 || receipt.SlotsAfter != 1 || receipt.UsesBefore != 1 || receipt.UsesAfter != 2 {
		t.Fatalf("receipt: %+v", receipt)
	}
	// One use is regained and two slots of level 2 are now spent; the turn's
	// Action, Bonus Action and cast limit are untouched.
	if got := f.ledger(); got.InspirationSpent != 1 || !slices.Equal(got.SlotsSpent, []int{0, 2}) || f.encounter().Budget != action {
		t.Fatalf("saved: %+v budget %+v", got, f.encounter().Budget)
	}
	f.replays(request, result)

	// Nothing is expended once the last use returns, so no extra restoration.
	f.roll(f.request(f.previewIntent(font(1)), uuid.Nil))
	f.refused(font(1), "Every Bardic Inspiration use is available")
	if got := f.ledger(); got.InspirationSpent != 0 || !slices.Equal(got.SlotsSpent, []int{1, 2}) {
		t.Fatalf("second conversion: %+v", got)
	}
}

func TestIntegrationFontOfInspirationRefusals(t *testing.T) {
	// Not earned before level 5.
	f := newBardTable(t, 4, 16)
	f.spend(map[string]any{"inspiration_spent": 1})
	f.refused(game.ActionIntent{Kind: srd521.FontOfInspirationUse, SlotLevel: 1}, "isolated class feature Bard")
	// No slot of that level left.
	f = newBardTable(t, 5, 16)
	f.spend(map[string]any{"inspiration_spent": 1, "slots_spent": []int{4}})
	f.refused(game.ActionIntent{Kind: srd521.FontOfInspirationUse, SlotLevel: 1}, "No level 1 spell slot remains")
	// A Fighter has neither feature.
	f = newFighterTable(t, 5)
	f.refused(game.ActionIntent{Kind: srd521.FontOfInspirationUse, SlotLevel: 1}, "isolated class feature Bard")
	f.refused(game.ActionIntent{Kind: srd521.BardicInspirationGive}, "isolated class feature Bard")
}

func TestIntegrationSuperiorInspirationRestoresUsesOnInitiativeOnly(t *testing.T) {
	// Capacity 3: remaining 0, 1, 2 and 3 become 2, 2, 2 and 3.
	for _, want := range []struct{ spent, after int }{{3, 2}, {2, 2}, {1, 2}, {0, 3}} {
		f := newBardTable(t, 18, 16)
		f.spend(map[string]any{"inspiration_spent": want.spent})
		before := campaignSnapshot(t, f.campaign)
		p := f.previewIntent(game.ActionIntent{Kind: combat.EncounterStart})
		if !p.Available || !strings.Contains(strings.Join(p.Options, " "), "Superior Inspiration") || campaignSnapshot(t, f.campaign) != before {
			t.Fatalf("spent %d preview: %+v", want.spent, p)
		}
		request := f.request(p, f.target)
		if want.spent == 3 {
			f.rollsBack(request, []int{18, 1}, actionStages...)
		}
		request, result := f.races(request, 18, 1)
		r := receiptOf[srd521.SuperiorInspirationReceipt](t, result, "superior_inspiration")
		if r.UsesAfter != want.after || r.UsesBefore != 3-want.spent || r.Threshold != 2 || 3-f.ledger().InspirationSpent != want.after {
			t.Fatalf("spent %d: %+v ledger %+v", want.spent, r, f.ledger())
		}
		f.replays(request, result)
		// Later turns and rounds recover nothing: only the Initiative event does.
		f.spend(map[string]any{"inspiration_spent": 3})
		f.endTurn()
		f.endTurn()
		if got := f.ledger().InspirationSpent; got != 3 {
			t.Fatalf("a turn recovered uses: %d spent", got)
		}
	}
}

func TestIntegrationSuperiorInspirationIsLevel18Only(t *testing.T) {
	f := newBardTable(t, 17, 16)
	f.spend(map[string]any{"inspiration_spent": 3})
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	if got := f.ledger().InspirationSpent; got != 3 {
		t.Fatalf("level 17 recovered uses: %d spent", got)
	}
	// Capacity 1 uses the same threshold of 2: the one expended use returns.
	f = newBardTable(t, 18, 8)
	f.spend(map[string]any{"inspiration_spent": 1})
	result := f.act(combat.EncounterStart, "", f.target, 18, 1)
	if r := receiptOf[srd521.SuperiorInspirationReceipt](t, result, "superior_inspiration"); r.Regained != 1 || r.UsesAfter != 1 || f.ledger().InspirationSpent != 0 {
		t.Fatalf("capacity 1: %+v ledger %+v", r, f.ledger())
	}
}

// receiptOf decodes one named payload field of the saved result.
func receiptOf[T any](t *testing.T, result *engine.TurnResult, key string) T {
	t.Helper()
	var payload map[string]json.RawMessage
	var out T
	if err := json.Unmarshal(result.AppliedToolCalls[0].Result, &payload); err != nil || payload[key] == nil {
		t.Fatalf("no %s in %s: %v", key, result.AppliedToolCalls[0].Result, err)
	}
	if err := json.Unmarshal(payload[key], &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// rejectWriteTo fails any update of one character, after it is written, and
// returns the function that removes the trigger.
func rejectWriteTo(t *testing.T, id uuid.UUID) func() {
	t.Helper()
	ctx := context.Background()
	if _, err := testPool.Exec(ctx, `CREATE FUNCTION reject_stage() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected stage failure'; END; $$; CREATE TRIGGER reject_stage AFTER UPDATE ON player_characters FOR EACH ROW WHEN (NEW.id = '`+id.String()+`') EXECUTE FUNCTION reject_stage()`); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if _, err := testPool.Exec(ctx, `DROP TRIGGER reject_stage ON player_characters; DROP FUNCTION reject_stage()`); err != nil {
			t.Fatal(err)
		}
	}
}

// newLoreTable is a level 3 College of Lore Bard with 3 uses facing a wolf at 5
// feet.
func newLoreTable(t *testing.T, subclass bool) *featureTable {
	t.Helper()
	f := newBardTable(t, 3, 16)
	if subclass {
		f.spend(map[string]any{"subclass": srd521.CollegeOfLore})
	}
	_, version, err := srd521.BeastRecord("wolf-v1")
	f.must(err)
	f.exec(`UPDATE npcs SET properties=$2 WHERE id=$1`, f.target, fmt.Sprintf(`{"srd521_target":{"profile":"wolf-v1","actor_id":"%s","distance_feet":5,"line_of_sight":true,"cover":"none","pack_ally":{"present":false},"beast":{"version":"%s","action_id":"bite","target_size":"medium"}}}`, f.actor, version))
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	return f
}

func TestIntegrationCuttingWordsAnswersAHitWaitingForDamage(t *testing.T) {
	f := newLoreTable(t, true)
	hp := f.hp()
	// The wolf's hit waits before any damage.
	result := f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	e := f.encounter()
	if !e.CuttingWordsPending() || e.DeflectPending() || f.hp() != hp || !strings.Contains(result.Narrative, "Use Cutting Words or decline it") {
		t.Fatalf("pending: %+v hp=%d %s", e.Reaction, f.hp(), result.Narrative)
	}
	hit := e.Reaction.Pending.CuttingWords
	if hit.Attack.Outcome == "miss" || hit.ArmorClass != 14 {
		t.Fatalf("waiting hit: %+v", hit)
	}
	f.refused(game.ActionIntent{Kind: combat.EncounterEndTurn}, "pending reaction")
	f.refused(game.ActionIntent{Kind: combat.EncounterDeflect}, "")
	cut := func(roll string) game.ActionIntent {
		return game.ActionIntent{Kind: combat.EncounterCuttingWords, EntryID: roll}
	}
	for _, intent := range []game.ActionIntent{{Kind: combat.EncounterCuttingWords}, cut("save"), {Kind: combat.EncounterCuttingWords, EntryID: "damage", Ability: "wisdom"}} {
		f.refused(intent, "unavailable")
	}

	// Subtracting from the attack roll turns this hit into a miss.
	before := campaignSnapshot(t, f.campaign)
	p := f.previewIntent(cut(srd521.CuttingWordsAttack))
	options := strings.Join(p.Options, " ")
	if !p.Available || len(p.Costs) != 2 || p.Costs[0].ResourceID != "reaction" || !strings.Contains(options, "1d6") || !strings.Contains(options, "natural 20") || campaignSnapshot(t, f.campaign) != before {
		t.Fatalf("preview: %+v", p)
	}
	request := f.request(p, uuid.Nil)
	f.rollsBack(request, []int{6}, actionStages...)
	request, result = f.races(request, 6)
	words := receiptAs[srd521.CuttingWordsReceipt](t, result)
	if words.Die != 6 || words.After != words.Before-6 || words.After >= 14 || words.OutcomeAfter != "miss" || words.UsesBefore != 3 || words.UsesAfter != 2 || f.hp() != hp || f.ledger().InspirationSpent != 1 {
		t.Fatalf("receipt: %+v hp=%d ledger %+v", words, f.hp(), f.ledger())
	}
	e = f.encounter()
	// The miss knocks nothing Prone and the foe's turn resumed and ended.
	if !e.Active().Player || e.Reaction.Pending != nil || e.Actors[0].Prone && e.Actors[0].Player || !strings.Contains(result.Narrative, "The attack misses") {
		t.Fatalf("resumed: %+v %s", e.Reaction, result.Narrative)
	}
	for _, a := range e.Actors {
		if a.Player && a.Prone {
			t.Fatal("a missed bite knocked the Bard Prone")
		}
	}
	f.replays(request, result)

	// Another round: the damage roll is reduced, never below 0.
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	waiting := f.encounter().Reaction.Pending.CuttingWords.Attack.Damage
	f.roll(f.request(f.previewIntent(cut(srd521.CuttingWordsDamage)), uuid.Nil), 3)
	if f.hp() != hp-(waiting-3) || f.ledger().InspirationSpent != 2 {
		t.Fatalf("damage: hp %d, waiting %d, ledger %+v", f.hp(), waiting, f.ledger())
	}

	// Declining spends no Reaction and no use, and the hit lands.
	hp = f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6, 6)
	result = f.act(combat.EncounterDecline, "", uuid.Nil)
	e = f.encounter()
	if f.hp() >= hp || f.ledger().InspirationSpent != 2 || !e.Reaction.Available || !strings.Contains(result.Narrative, "Cutting Words declined") {
		t.Fatalf("decline: hp=%d ledger %+v %s", f.hp(), f.ledger(), result.Narrative)
	}
}

func TestIntegrationCuttingWordsOnlyForTheLoreBardWithAUse(t *testing.T) {
	// Without the College of Lore, and for a wolf that misses, nothing waits.
	f := newLoreTable(t, false)
	hp := f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	if f.encounter().CuttingWordsPending() || f.hp() >= hp {
		t.Fatalf("a Bard outside the College of Lore was offered Cutting Words: %+v", f.encounter().Reaction)
	}
	f = newLoreTable(t, true)
	hp = f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 1)
	if f.encounter().CuttingWordsPending() || f.hp() != hp || f.ledger().InspirationSpent != 0 {
		t.Fatalf("a miss waited: %+v", f.encounter().Reaction)
	}
	// With no use left the hit is not offered, and it lands.
	f = newLoreTable(t, true)
	f.spend(map[string]any{"inspiration_spent": 3})
	hp = f.hp()
	f.act(combat.EncounterEndTurn, "", uuid.Nil, 15, 6)
	if f.encounter().CuttingWordsPending() || f.hp() >= hp {
		t.Fatalf("offered with no use: %+v", f.encounter().Reaction)
	}
	// The subclass belongs to the Bard only.
	g := newFighterTable(t, 3)
	g.spend(map[string]any{"subclass": srd521.CollegeOfLore})
	if !strings.Contains(g.characterBody(), "sheet_unavailable") {
		t.Fatal("a Fighter projected with the College of Lore")
	}
}
