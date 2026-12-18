//go:build integration

package handlers_test

import (
	"context"
	"encoding/json"
	"git.subcult.tv/subculture-collective/edda/internal/game"
	"git.subcult.tv/subculture-collective/edda/internal/rules/srd521"
	"github.com/google/uuid"
	"slices"
	"strings"
	"testing"
)

func TestIntegrationWarlockWhispersGrave(t *testing.T) {
	f := newWarlockTable(t, 7, map[string]any{"pact_slots_spent": 2}, "eldritch-blast")
	ctx := context.Background()
	en := f.featureEngine()
	cast := castIntent("speak-with-dead:"+srd521.CohortWhispersGrave, 0)
	selectInvocation := warlockChoice("invocation/" + srd521.FeatureWhispersGrave)
	f.refused(cast, "not available")
	p := f.previewIntent(selectInvocation)
	if !p.Available {
		t.Fatalf("qualified invocation %+v", p)
	}
	req := f.request(p, uuid.Nil)
	f.rollsBack(req, nil, choiceStages...)
	req, turn := f.races(req)
	f.replays(req, turn)
	grant := receiptAs[srd521.CreationChoiceReceipt](t, turn)
	if grant.Warlock == nil || !slices.ContainsFunc(grant.Warlock.Added, func(g srd521.WarlockGrant) bool {
		return g.Kind == "spell" && g.ID == srd521.SpeakDeadSpell && g.SourceID == srd521.WhispersGraveSource
	}) {
		t.Fatalf("grant %+v", grant)
	}
	f.refused(selectInvocation, "already")
	sheet := f.sheet()
	if !srd521.HasFeature(sheet, srd521.FeatureWhispersGrave) || !slices.ContainsFunc(sheet.Spellcasting.Spells, func(s srd521.Spell) bool {
		return s.ID == srd521.SpeakDeadSpell && !s.Prepared && s.SourceID == srd521.WhispersGraveSource && s.ChoiceRequired && slices.ContainsFunc(s.Choices, func(c srd521.SpellChoice) bool { return c.ID == srd521.CohortWhispersGrave && c.Slotless })
	}) {
		t.Fatalf("selected source %+v", sheet.Spellcasting)
	}
	f.refused(cast, "No qualified")
	yes, no := true, false
	add := func(name string) (uuid.UUID, srd521.DeadQuestion) {
		corpse := f.addRemains(name, 10, "corpse", "medium")
		f.exec("UPDATE npcs SET properties=jsonb_set(properties,'{srd521_death}',$2::jsonb) WHERE id=$1", corpse, encodeJSON(t, srd521.NewDeathRecord(100, srd521.DeathByDamage)))
		q := srd521.DeadQuestion{ID: uuid.New(), Language: "Common", Question: "Who?", Knowledge: "life", Answer: "Private answer", Understood: true}
		f.must(en.SetSpeakDeadRuling(ctx, f.campaign, testUserID, f.actor, srd521.DeadRuling{CorpseID: corpse, DiedAt: 100, Mouth: &yes, UndeadAtDeath: &no, Languages: []string{"Common"}, Questions: []srd521.DeadQuestion{q}}))
		return corpse, q
	}
	a, q := add("First corpse")
	b, _ := add("Second corpse")
	f.refused(castIntent("speak-with-dead:"+srd521.CohortWhispersGrave, 3), "no spell slot")
	f.refused(castIntent("speak-with-dead", 4), "No level 4")
	f.refused(castIntent("eldritch-blast:"+srd521.CohortWhispersGrave, 0), "Choose")
	p = f.previewIntent(cast)
	raw, _ := json.Marshal(p)
	if !p.Available || strings.Contains(string(raw), "Private answer") || !slices.Contains(p.SourceIDs, srd521.WhispersGraveSource) || slices.ContainsFunc(p.Costs, func(c game.ActionCost) bool { return strings.HasPrefix(c.ResourceID, "spell-slot") }) {
		t.Fatalf("source preview %+v", p)
	}
	req = f.request(p, a)
	f.rollsBack(req, nil, actionStages...)
	req, turn = f.races(req)
	f.replays(req, turn)
	receipt := receiptAs[srd521.CohortCastReceipt](t, turn)
	if receipt.Dead == nil || receipt.Dead.Window == nil || receipt.SlotsBefore != 0 || receipt.SlotsAfter != 0 || !slices.Contains(receipt.SourceIDs, srd521.WhispersGraveSource) || f.ledger().PactSlotsSpent != 2 {
		t.Fatalf("free receipt %+v", receipt)
	}
	ask := castIntent("speak-with-dead:dead-ask-"+q.ID.String(), 0)
	answer := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(ask), a)))
	if answer.Dead == nil || answer.Dead.Answer != "Private answer" || answer.SlotsBefore != answer.SlotsAfter {
		t.Fatalf("question %+v", answer)
	}
	again := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(cast), b)))
	if again.Dead == nil || again.Dead.Window == nil || again.SlotsBefore != again.SlotsAfter {
		t.Fatalf("at-will second unique corpse %+v", again)
	}
	blocked := receiptAs[srd521.CohortCastReceipt](t, f.roll(f.request(f.previewIntent(cast), a)))
	if blocked.Dead == nil || blocked.Dead.Window != nil || blocked.SlotsBefore != blocked.SlotsAfter || len(blocked.Results) != 1 || blocked.Results[0].Outcome != "The spell takes no effect." {
		t.Fatalf("source bypassed actual cooldown %+v", blocked)
	}
	if f.ledger().PactSlotsSpent != 2 {
		t.Fatal("Pact slot spent")
	}
	// Even when Pact slots recover, the invocation does not prepare a normal spell.
	f.roll(f.request(f.previewIntent(game.ActionIntent{Kind: srd521.ShortRest}), uuid.Nil))
	f.refused(castIntent("speak-with-dead", 4), "Choose Whispers")
	// Replacing the invocation removes only its source and no further spell-casting entitlement.
	p = f.previewIntent(warlockChoice("replace-invocation/" + srd521.FeatureWhispersGrave + "/" + srd521.FeatureArmorOfShadows))
	if !p.Available {
		t.Fatalf("replace preview %+v", p)
	}
	f.roll(f.request(p, uuid.Nil))
	f.refused(cast, "not available")
}
func TestIntegrationWarlockWhispersGraveBelowLevel(t *testing.T) {
	f := newWarlockTable(t, 6, map[string]any{}, "eldritch-blast")
	f.refused(warlockChoice("invocation/"+srd521.FeatureWhispersGrave), "Warlock level 7")
	f.refused(castIntent("speak-with-dead:"+srd521.CohortWhispersGrave, 0), "not available")
}
