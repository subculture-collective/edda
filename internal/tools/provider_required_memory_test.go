package tools

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/log"
	"github.com/google/uuid"

	"git.subcult.tv/subculture-collective/edda/internal/dbutil"
	"git.subcult.tv/subculture-collective/edda/internal/llm"
	"git.subcult.tv/subculture-collective/edda/internal/logging"
	"git.subcult.tv/subculture-collective/edda/internal/memory"
	statedb "git.subcult.tv/subculture-collective/edda/internal/state/sqlc"
)

// The server's embedder refuses accounts that are not owners. World building
// must then skip the memory without telling the GM about providers.
var errOwnersOnly = fmt.Errorf("%w: this service runs only on the server owner's providers", llm.ErrProviderRequired)

func TestWorldBuildingSkipsMemoryWhenTheEmbedderNeedsAProvider(t *testing.T) {
	campaignID, locationID := uuid.New(), uuid.New()
	store := &stubEstablishFactStore{currentLocation: statedb.Location{ID: dbutil.ToPgtype(locationID), CampaignID: dbutil.ToPgtype(campaignID)}}
	h := NewEstablishFactHandler(store, &stubMemoryStore{}, &stubEmbedder{err: errOwnersOnly})
	ctx := WithCurrentLocationID(context.Background(), locationID)

	result, err := h.Handle(ctx, map[string]any{"fact": "Some fact.", "category": "history"})
	if err != nil || result == nil || !result.Success {
		t.Fatalf("Handle = %+v, %v", result, err)
	}
	if _, ok := result.Data["memory_warning"]; ok {
		t.Fatalf("memory_warning present: %v", result.Data["memory_warning"])
	}
	if strings.Contains(result.Narrative, "connect a model provider") || strings.Contains(result.Narrative, "Memory embedding failed") {
		t.Fatalf("narrative mentions the embedding: %q", result.Narrative)
	}

	// Deferred memory effects skip it too.
	deferred, flush := WithDeferredMemory(ctx)
	if err := runMemoryEffect(deferred, func(context.Context) error { return errOwnersOnly }); err != nil {
		t.Fatal(err)
	}
	flush(context.Background())
}

func TestAutoEmbedderSkipsSilentlyWhenTheEmbedderNeedsAProvider(t *testing.T) {
	var logs strings.Builder
	store := &spyAutoEmbedStore{}
	ae := NewAutoEmbedder(&spyEmbedder{err: errOwnersOnly}, store, logging.WrapCharmLogger(log.New(&logs)))
	if _, err := ae.Wrap("create_npc", okHandler(successResult()))(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if store.called || logs.Len() != 0 {
		t.Fatalf("stored=%v logs=%q", store.called, logs.String())
	}
}

type refusingSearcher struct{}

func (refusingSearcher) SearchSimilar(context.Context, uuid.UUID, string, int) ([]memory.MemoryResult, error) {
	return nil, fmt.Errorf("memory search: embed query: %w", errOwnersOnly)
}

// A failed tool call is logged and retried on the account's own provider.
func TestSearchMemorySucceedsEmptyWhenTheEmbedderNeedsAProvider(t *testing.T) {
	h := &SearchMemoryHandler{searcher: refusingSearcher{}}
	result, err := h.Handle(WithCurrentCampaignID(context.Background(), uuid.New()), map[string]any{"query": "the vault"})
	if err != nil || result == nil || !result.Success || result.Data["count"] != 0 {
		t.Fatalf("Handle = %+v, %v", result, err)
	}
	if strings.Contains(result.Narrative, "provider") {
		t.Fatalf("narrative mentions the provider: %q", result.Narrative)
	}
}
