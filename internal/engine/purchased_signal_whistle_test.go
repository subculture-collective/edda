package engine

import (
	"encoding/json"
	"strings"
	"testing"

	"git.subcult.tv/subculture-collective/edda/internal/domain"
	"git.subcult.tv/subculture-collective/edda/internal/game"
)

func TestPurchasedSignalReceiptHasNoListenerOrItemIdentity(t *testing.T) {
	p := &game.StoredAction{Clock: 41, Item: &game.ItemPlan{PurchasedSignal: true, Encounter: true}}
	got, err := confirmPurchasedSignal(domain.PlayerCharacter{Name: "Mira"}, p)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if got.Action != "utilize" || got.TimeBefore != 41 || got.TimeAfter != 41 ||
		!strings.Contains(got.Reason, "can carry up to 600 feet") || got.Whistle != nil ||
		strings.Contains(string(raw), "heard") || got.ItemID != "" {
		t.Fatalf("not a radius-only signal: %s", raw)
	}
}
