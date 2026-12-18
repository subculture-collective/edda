import { useEffect, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import { APIError } from '../../api/client';
import type { TurnResponse } from '../../api/types';

export function ChampionInitiative({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const key = `edda:champion-initiative:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try {
      const stored = JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null;
      return stored?.intent.actor_id === actorId && stored.intent.kind === 'combat-start' ? stored : null;
    } catch { return null; }
  });
  const [restoreId, setRestoreId] = useState(pending?.action_id);
  const [saved, setSaved] = useState<TurnResponse>();
  const [target, setTarget] = useState('');
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: 'combat-start',
  }) });
  function clear() {
    setPending(null); setRestoreId(undefined);
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry remains available. */ }
  }
  function finish(result: TurnResponse) {
    clear(); setSaved(result); setTarget(''); preview.reset();
    publishConfirmedAction(campaignId, result, 'Confirm Champion initiative');
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }
  useEffect(() => {
    if (!restoreId) return;
    let active = true;
    void readActionReceipt(campaignId, restoreId).then(receipt => {
      if (active && receipt?.result) finish(receipt.result);
    }).catch(() => { /* Keep the original request available for retry. */ });
    return () => { active = false; };
    // Recover once per stored action ID.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [campaignId, restoreId]);
  const confirm = useMutation({
    mutationFn: (request: PreparedAction) => confirmCharacterAction(campaignId, request),
    onSuccess: finish,
    onError: error => {
      if (error instanceof APIError && error.status === 409 && error.message.includes('refresh')) {
        clear(); setTarget(''); preview.reset();
      }
    },
  });
  const p = preview.data;
  return <section className="mb-3 space-y-2" aria-label="Champion initiative">
    {saved && <p aria-label="Saved Champion initiative receipt">{saved.narrative}</p>}
    {!pending && <fieldset className="space-y-2" disabled={preview.isPending}>
      <legend>Champion initiative</legend>
      <button className="min-h-11 text-gold" type="button" onClick={() => { setSaved(undefined); setTarget(''); preview.mutate(); }}>Preview Champion initiative</button>
      {preview.isError && <p role="alert">Could not preview this Champion initiative.</p>}
      {p && <>
        <p>{p.available ? p.options.join(' ') : p.reason}</p>
        {p.available && <label className="block">Champion initiative target <select value={target} onChange={e => setTarget(e.target.value)}>
          <option value="">Choose known target</option>
          {p.targets.map(t => <option key={t.id} value={t.id} disabled={!!t.unavailable_reason}>{t.label}{t.unavailable_reason ? ` · ${t.unavailable_reason}` : ''}</option>)}
        </select></label>}
        <button className="min-h-11 text-gold" type="button" onClick={() => { setTarget(''); preview.reset(); }}>Cancel Champion initiative</button>
        {p.available && <button className="min-h-11 text-gold" type="button" disabled={!target} onClick={() => {
          const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent, target_id: target };
          setPending(request);
          try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry remains available. */ }
          confirm.mutate(request);
        }}>Confirm Champion initiative</button>}
      </>}
    </fieldset>}
    {pending && <button className="min-h-11 text-gold" type="button" disabled={confirm.isPending} onClick={() => {
      setRestoreId(undefined); confirm.mutate(pending);
    }}>Retry Champion initiative</button>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same Champion initiative.' : 'Encounter changed. Preview again.'}</p>}
  </section>;
}
