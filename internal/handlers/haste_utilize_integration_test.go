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
)

// #1351: Haste's extra action can Utilize, and the one Utilize Edda plays is
// the Signal Whistle's. It is paid for first, so the action stays free for an
// Attack action; a second use takes the action, and a third finds none.
func TestIntegrationHasteUtilizeSignalWhistle(t *testing.T) {
	f := newThiefTable(t, 9, false)
	whistle := f.item("Signal Whistle", `{"srd521_id":"signal-whistle"}`, false)
	f.act(combat.EncounterStart, "", f.target, 18, 1)
	// Haste on the player, as the cast leaves it.
	enc := f.encounter()
	for _, a := range enc.Actors {
		if a.Player {
			enc.AddSelfSpell(combat.TurnEffect{ID: "haste", Kind: combat.TurnEffectHaste, Spell: srd521.HasteSpell, CasterID: a.ID, TargetID: a.ID, Concentration: true}, srd521.EncounterRoundsPerMinute)
			enc.Hasten(a.ID)
		}
	}
	calls, err := json.Marshal([]map[string]any{{"Result": map[string]any{"encounter": enc}}})
	f.must(err)
	f.exec(`INSERT INTO session_logs(campaign_id,turn_number,player_input,input_type,llm_response,tool_calls) SELECT $1,MAX(turn_number)+1,'Trusted state','meta','',$2 FROM session_logs WHERE campaign_id=$1`, f.campaign, calls)
	if b := f.encounter().Budget; !b.HasteAction || !b.Action {
		t.Fatalf("budget: %+v", b)
	}
	p := f.previewIntent(game.ActionIntent{Kind: srd521.ItemUse, EntryID: whistle.String()})
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "haste-action", Amount: 1}) || !strings.Contains(strings.Join(p.Options, " "), "Haste's extra action pays") {
		t.Fatalf("preview: %+v", p)
	}
	r := receiptAs[srd521.ItemReceipt](t, f.act(srd521.ItemUse, whistle.String(), uuid.Nil))
	if b := f.encounter().Budget; r.Whistle == nil || !r.Whistle.Heard || b.HasteAction || !b.Action {
		t.Fatalf("first use: %+v budget %+v", r.Whistle, b)
	}
	// With the extra action spent the whistle takes the action, and Haste's note goes.
	p = f.previewIntent(game.ActionIntent{Kind: srd521.ItemUse, EntryID: whistle.String()})
	if !p.Available || !slices.Contains(p.Costs, game.ActionCost{ResourceID: "utilize-action", Amount: 1}) || strings.Contains(strings.Join(p.Options, " "), "Haste") {
		t.Fatalf("second preview: %+v", p)
	}
	f.act(srd521.ItemUse, whistle.String(), uuid.Nil)
	if f.encounter().Budget.Action {
		t.Fatal("the action was not spent")
	}
	f.refused(game.ActionIntent{Kind: srd521.ItemUse, EntryID: whistle.String()}, "action")
}

// #1352: when Haste ends, whatever ends it, the creature is Incapacitated with
// a Speed of 0 until the end of its next turn. A lost Concentration starts it at
// once and it covers the following turn; a Haste that runs out as the turn
// begins covers that turn.
func TestIntegrationHasteLethargy(t *testing.T) {
	e := newCircleEnv(t, "Haste lethargy")
	e.entitle(srd521.HasteSpell)
	startWaveEncounter(t, e, false)
	e.cast("haste", 3, e.mira)
	if enc := e.encounter(); !enc.Hasted(e.mira) || e.actorOf(e.mira).Lethargic || e.actorOf(e.mira).IsIncapacitated() {
		t.Fatalf("hasted: %+v", e.actorOf(e.mira))
	}
	// Ending Concentration ends Haste, and the wave follows at once.
	result := e.action(srd521.EndConcentration)
	enc, a := e.encounter(), e.actorOf(e.mira)
	if enc.Hasted(e.mira) || a.HasteSpell || !a.Lethargic || !a.IsIncapacitated() || !enc.Lethargic(e.mira) || enc.Budget.Movement != 0 || enc.Budget.HasteAction || len(enc.LethargyDue) != 0 || !strings.Contains(result.Narrative, "wave of lethargy") {
		t.Fatalf("lethargy: %+v budget %+v %s", a, enc.Budget, result.Narrative)
	}
	if p := e.prepare(game.ActionIntent{ActorID: e.mira, Kind: combat.EncounterDash}); p.Available {
		t.Fatalf("an Incapacitated creature dashed: %+v", p)
	}
	// It lasts through the next turn: the foe's turn passes and the player's
	// next one is still lethargic, with no movement.
	e.endTurnWith(3)
	enc, a = e.encounter(), e.actorOf(e.mira)
	if !a.Lethargic || !a.IsIncapacitated() || enc.Budget.Movement != 0 {
		t.Fatalf("next turn: %+v budget %+v", a, enc.Budget)
	}
	// It ends as that turn does, and nothing else of Incapacitated is left.
	e.endTurnWith(3)
	enc, a = e.encounter(), e.actorOf(e.mira)
	if a.Lethargic || a.IsIncapacitated() || enc.Lethargic(e.mira) || len(enc.TurnEffectsOn(e.mira)) != 0 || enc.Budget.Movement != 30 {
		t.Fatalf("recovered: %+v budget %+v", a, enc.Budget)
	}

	// A Haste that runs out as the player's turn begins covers that turn.
	e.refill()
	e.cast("haste", 3, e.mira)
	e.mutateEncounter(func(enc *combat.Encounter) {
		for i := range enc.TurnEffects {
			if enc.TurnEffects[i].Kind == combat.TurnEffectHaste {
				enc.TurnEffects[i].EndsRound, enc.TurnEffects[i].EndsTurn = enc.Round+1, enc.Turn
			}
		}
	})
	e.endTurnWith(3)
	enc, a = e.encounter(), e.actorOf(e.mira)
	if enc.Hasted(e.mira) || !a.Lethargic || !a.IsIncapacitated() || enc.Budget.Movement != 0 {
		t.Fatalf("expired: %+v budget %+v", a, enc.Budget)
	}
	e.endTurnWith(3)
	if a = e.actorOf(e.mira); a.Lethargic || a.IsIncapacitated() {
		t.Fatalf("expired recovery: %+v", a)
	}

	// Recasting Haste while it lasts is no ending: no lethargy.
	e.refill()
	e.cast("haste", 3, e.mira)
	e.endTurnWith(3)
	e.cast("haste", 3, e.mira)
	if a = e.actorOf(e.mira); a.Lethargic || a.IsIncapacitated() || !e.encounter().Hasted(e.mira) {
		t.Fatalf("recast: %+v", a)
	}
}
