package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestPurchasedSignalWhistleShape(t *testing.T) {
	id := uuid.New()
	raw := fmt.Sprintf(`{"srd521_item":%q,"srd521_acquisition":{"kind":"purchase","receipt":%q,"price_cp":5}}`, PurchasedSignalIdentity, id)
	if got, ok := purchasedSignalPurchase([]byte(raw)); !ok || got != id {
		t.Fatalf("native listed purchase: %s, %v", got, ok)
	}
	for _, retired := range []string{
		`{"srd521_id":"signal-whistle"}`,
		strings.Replace(raw, `"price_cp":5`, `"price_cp":4`, 1),
		strings.Replace(raw, `"purchase"`, `"crafting"`, 1),
		strings.Replace(raw, id.String(), strings.ToUpper(id.String()), 1),
		strings.Replace(raw, id.String(), uuid.Nil.String(), 1),
		strings.Replace(raw, `"srd521_acquisition"`, `"srd521_id":"signal-whistle","srd521_acquisition"`, 1),
	} {
		if _, ok := purchasedSignalPurchase([]byte(retired)); ok {
			t.Fatalf("unqualified source → native use: %s", retired)
		}
	}
}
