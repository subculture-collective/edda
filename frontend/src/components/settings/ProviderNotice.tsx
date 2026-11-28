import { useQuery } from '@tanstack/react-query';
import { Link } from 'react-router';

import { getLLMProvider, llmProviderQueryKey } from '../../api/llmProvider';

// Tells an account that cannot make model calls how to fix it. It shows
// nothing while loading or when the status cannot be read, so it never blocks
// play on its own.
export function ProviderNotice({ compact = false }: { readonly compact?: boolean }) {
  const status = useQuery({ queryKey: llmProviderQueryKey, queryFn: getLLMProvider, staleTime: 60_000, retry: false });
  if (!status.data || status.data.ready) return null;
  const message = status.data.owner
    ? 'The server has no model provider configured, so the game master cannot respond.'
    : 'Connect a model provider to create campaigns and play. Rules actions still work without one.';
  return (
    <div
      role="status"
      aria-label="Model provider required"
      className={`flex shrink-0 flex-col gap-3 border border-gold/40 bg-gold/10 text-sm text-champagne sm:flex-row sm:items-center sm:justify-between ${compact ? 'px-3 py-2' : 'px-4 py-3'}`}
    >
      <p className="min-w-0 leading-6">{message}</p>
      {status.data.owner ? null : (
        <Link
          to="/settings"
          className="hud-btn hud-text-button inline-flex shrink-0 items-center justify-center bg-gold px-4 text-xs font-semibold uppercase tracking-wide text-obsidian transition hover:bg-gold-light focus:outline-none focus:ring-2 focus:ring-gold focus:ring-offset-2 focus:ring-offset-obsidian"
        >
          Connect a provider
        </Link>
      )}
    </div>
  );
}
