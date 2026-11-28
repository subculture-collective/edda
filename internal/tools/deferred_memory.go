package tools

import (
	"context"
	"errors"
	"log/slog"

	"git.subcult.tv/subculture-collective/edda/internal/llm"
)

type deferredMemoryKey struct{}
type memoryCallbacks struct{ jobs []func(context.Context) error }

// WithDeferredMemory collects auxiliary embeddings while a mechanical tool runs.
// Flush only after its database commit, using a context without that transaction.
func WithDeferredMemory(ctx context.Context) (context.Context, func(context.Context)) {
	callbacks := &memoryCallbacks{}
	return context.WithValue(ctx, deferredMemoryKey{}, callbacks), func(base context.Context) {
		for _, job := range callbacks.jobs {
			if err := job(base); err != nil {
				slog.Warn("post-commit memory update failed", "error", err)
			}
		}
	}
}

// runMemoryEffect runs job now, or after the commit inside WithDeferredMemory.
// A job refused for want of a model provider is skipped silently: the server's
// embedder serves owners only, and other accounts' world building should not
// carry a provider warning on every result.
func runMemoryEffect(ctx context.Context, job func(context.Context) error) error {
	job = skipWithoutProvider(job)
	if callbacks, ok := ctx.Value(deferredMemoryKey{}).(*memoryCallbacks); ok {
		callbacks.jobs = append(callbacks.jobs, job)
		return nil
	}
	return job(ctx)
}

func skipWithoutProvider(job func(context.Context) error) func(context.Context) error {
	return func(ctx context.Context) error {
		if err := job(ctx); err != nil && !errors.Is(err, llm.ErrProviderRequired) {
			return err
		}
		return nil
	}
}
