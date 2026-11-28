import { useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link } from 'react-router';

import {
  deleteLLMProvider,
  getLLMProvider,
  llmProviderQueryKey,
  providerKeyPlaceholders,
  providerLabels,
  saveLLMProvider,
  type LLMProviderStatus,
} from '../api/llmProvider';
import { AppShell } from '../components/layout/AppShell';
import { HudPanel } from '../components/layout/HudPanel';

const inputClass =
  'w-full border-2 border-gold/20 bg-obsidian px-4 py-3 text-sm text-champagne transition-all duration-200 placeholder:text-pewter/60 focus:border-gold focus:outline-none focus:ring-2 focus:ring-gold/40';
const labelClass = 'text-xs font-semibold uppercase tracking-[0.2em] text-gold';

function errorText(error: unknown, fallback: string): string {
  return error instanceof Error && error.message ? error.message : fallback;
}

function BackLink() {
  return (
    <Link
      to="/"
      className="hud-btn hud-text-button inline-flex items-center justify-center border border-pewter/30 px-4 text-sm font-semibold uppercase tracking-wide text-pewter transition hover:border-gold hover:text-gold focus:outline-none focus:ring-2 focus:ring-gold focus:ring-offset-2 focus:ring-offset-obsidian"
    >
      Campaigns
    </Link>
  );
}

export function SettingsPage() {
  const status = useQuery({ queryKey: llmProviderQueryKey, queryFn: getLLMProvider });
  return (
    <AppShell
      title="Model provider"
      description="Choose the model service that runs your game master. Your key is encrypted on the server and never shown again."
      actions={<BackLink />}
    >
      {status.isPending ? (
        <HudPanel accent="loading" bodyClassName="p-6 text-sm text-champagne/70">Loading your model provider…</HudPanel>
      ) : status.isError ? (
        <HudPanel accent="error" bodyClassName="p-6 text-sm text-ruby">{errorText(status.error, 'Unable to load your model provider.')}</HudPanel>
      ) : status.data.owner ? (
        <HudPanel accent="scene" bodyClassName="space-y-2 p-6 text-sm leading-6 text-champagne/80">
          <h2 className="font-heading text-lg font-semibold uppercase tracking-wide text-champagne">Server providers</h2>
          <p>This account uses the model providers configured for this server.</p>
          {status.data.ready ? null : <p className="text-ruby">The server has no model provider configured.</p>}
        </HudPanel>
      ) : (
        <ProviderSettings status={status.data} />
      )}
    </AppShell>
  );
}

function ProviderSettings({ status }: { readonly status: LLMProviderStatus }) {
  const queryClient = useQueryClient();
  const [provider, setProvider] = useState(status.saved?.provider ?? status.providers[0] ?? '');
  const [model, setModel] = useState('');
  const [apiKey, setAPIKey] = useState('');
  const [confirmRemove, setConfirmRemove] = useState(false);

  const save = useMutation({
    mutationFn: saveLLMProvider,
    onSuccess: (next) => {
      setAPIKey('');
      setModel('');
      queryClient.setQueryData(llmProviderQueryKey, next);
    },
  });
  const remove = useMutation({
    mutationFn: deleteLLMProvider,
    onSuccess: async () => {
      setConfirmRemove(false);
      await queryClient.invalidateQueries({ queryKey: llmProviderQueryKey });
    },
  });

  function handleSubmit(event: FormEvent) {
    event.preventDefault();
    if (!apiKey.trim()) return;
    save.mutate({ provider, model: model.trim() || undefined, api_key: apiKey.trim() });
  }

  const saved = status.saved;
  return (
    <div className="grid gap-4 lg:grid-cols-2">
      <HudPanel accent={saved ? 'scene' : 'empty'} bodyClassName="flex flex-col gap-4 p-6 text-sm text-champagne/80">
        <h2 className="font-heading text-lg font-semibold uppercase tracking-wide text-champagne">Current provider</h2>
        {saved ? (
          <>
            <dl className="grid gap-3 sm:grid-cols-2" aria-label="Saved provider">
              <div><dt className="font-medium text-pewter">Provider</dt><dd>{providerLabels[saved.provider] ?? saved.provider}</dd></div>
              <div className="min-w-0"><dt className="font-medium text-pewter">Model</dt><dd className="break-all">{saved.model}</dd></div>
              <div><dt className="font-medium text-pewter">Key</dt><dd>{saved.key_hint ? `Ends in ${saved.key_hint}` : 'Saved'}</dd></div>
            </dl>
            {confirmRemove ? (
              <div className="flex flex-wrap items-center gap-3">
                <p className="text-champagne">Remove this key? AI features stop until you add another.</p>
                <button type="button" onClick={() => remove.mutate()} disabled={remove.isPending}
                  className="hud-btn hud-text-button border border-ruby px-4 text-xs font-semibold uppercase tracking-wide text-ruby transition hover:bg-ruby/10 disabled:opacity-60">
                  {remove.isPending ? 'Removing…' : 'Remove key'}
                </button>
                <button type="button" onClick={() => setConfirmRemove(false)}
                  className="hud-btn hud-text-button border border-pewter/30 px-4 text-xs font-semibold uppercase tracking-wide text-pewter transition hover:text-champagne">
                  Keep it
                </button>
              </div>
            ) : (
              <div>
                <button type="button" onClick={() => setConfirmRemove(true)}
                  className="hud-btn hud-text-button border border-ruby/30 px-4 text-xs font-semibold uppercase tracking-wide text-ruby transition hover:border-ruby hover:bg-ruby/10">
                  Remove
                </button>
              </div>
            )}
            {remove.isError ? <p role="alert" className="text-ruby">{errorText(remove.error, 'Could not remove the key.')}</p> : null}
          </>
        ) : (
          <p>No provider yet. Add an API key to create campaigns and play. Rules actions work without one.</p>
        )}
      </HudPanel>

      <HudPanel accent="scene" bodyClassName="p-6">
        {status.can_save ? (
          <form className="space-y-5" onSubmit={handleSubmit} noValidate aria-label="Add an API key">
            <h2 className="font-heading text-lg font-semibold uppercase tracking-wide text-champagne">{saved ? 'Replace the key' : 'Add an API key'}</h2>
            <label className="block space-y-2">
              <span className={labelClass}>Provider</span>
              <select value={provider} onChange={(e) => setProvider(e.target.value)} className={inputClass}>
                {status.providers.map((name) => <option key={name} value={name}>{providerLabels[name] ?? name}</option>)}
              </select>
            </label>
            <label className="block space-y-2">
              <span className={labelClass}>Model (optional)</span>
              <input value={model} onChange={(e) => setModel(e.target.value)} className={inputClass} placeholder="Provider default" autoComplete="off" spellCheck={false} />
            </label>
            <label className="block space-y-2">
              <span className={labelClass}>API key</span>
              <input type="password" value={apiKey} onChange={(e) => setAPIKey(e.target.value)} className={inputClass}
                placeholder={providerKeyPlaceholders[provider] ?? ''} autoComplete="off" spellCheck={false} />
            </label>
            {save.isError ? <p role="alert" className="text-sm text-ruby">{errorText(save.error, 'Could not save the key.')}</p> : null}
            {save.isSuccess ? <p role="status" className="text-sm text-jade">Saved. Your game master is ready.</p> : null}
            <button type="submit" disabled={save.isPending || !apiKey.trim()}
              className="hud-btn hud-btn-primary hud-text-button w-full bg-gold px-5 text-sm font-semibold uppercase tracking-[0.15em] text-obsidian transition hover:bg-gold-light focus:outline-none focus:ring-2 focus:ring-gold focus:ring-offset-2 focus:ring-offset-obsidian disabled:cursor-not-allowed disabled:bg-charcoal disabled:text-pewter">
              {save.isPending ? 'Saving…' : 'Save key'}
            </button>
          </form>
        ) : (
          <p className="text-sm leading-6 text-champagne/80">This server cannot store provider keys yet. Ask its owner to set a server secret key.</p>
        )}
      </HudPanel>
    </div>
  );
}
