import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { TurnResponse } from '../../api/types';

export function BookOfShadows({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const key = `edda:book-rest:${campaignId}:${actorId}`;
  const [kind, setKind] = useState('rest-short');
  const [cantrips, setCantrips] = useState('');
  const [rituals, setRituals] = useState('');
  const [saved, setSaved] = useState<TurnResponse>();
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind, entry_id: `+book=${cantrips.replace(/\s/g, '')}:${rituals.replace(/\s/g, '')}`,
  }) });
  const clear = useCallback(() => {
    setPending(null);
    restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry still works. */ }
  }, [key]);
  const finish = useCallback((result: TurnResponse) => {
    clear();
    setSaved(result);
    publishConfirmedAction(campaignId, result, 'Rest with Book of Shadows');
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }, [campaignId, clear, client]);
  useEffect(() => {
    if (!pending || restored.current !== pending.action_id) return;
    let active = true;
    void readActionReceipt(campaignId, pending.action_id).then(receipt => {
      if (active && restored.current === pending.action_id && receipt?.result) finish(receipt.result);
    }).catch(() => { /* Keep the original request for retry. */ });
    return () => { active = false; };
  }, [campaignId, pending, finish]);
  const confirm = useMutation({
    mutationFn: (request: PreparedAction) => confirmCharacterAction(campaignId, request),
    onSuccess: finish,
    onError: error => {
      if (error instanceof APIError && error.status === 409 && error.message.includes('refresh')) clear();
    },
  });
  const p = preview.data;
  const button = 'min-h-11 border border-gold px-4 text-gold disabled:opacity-50';
  return <section className="mb-3 space-y-2" aria-label="Book of Shadows">
    <h3>Conjure a Book of Shadows as a rest ends</h3>
    {saved && <section role="region" aria-label="Saved Book of Shadows rest">{saved.narrative}</section>}
    {!pending && !p?.available && <form className="space-y-2" onSubmit={event => {
      event.preventDefault(); setSaved(undefined); confirm.reset(); preview.mutate();
    }}>
      <label className="block">Rest type <select value={kind} onChange={event => { setKind(event.target.value); preview.reset(); }}>
        <option value="rest-short">Short Rest</option><option value="rest-long">Long Rest</option>
      </select></label>
      <label className="block">Three cantrip IDs, comma-separated <input className="block w-full" required value={cantrips} onChange={event => { setCantrips(event.target.value); preview.reset(); }} /></label>
      <label className="block">Two level 1 Ritual IDs, comma-separated <input className="block w-full" required value={rituals} onChange={event => { setRituals(event.target.value); preview.reset(); }} /></label>
      <button type="submit" className={button} disabled={preview.isPending}>Preview Book rest</button>
    </form>}
    {preview.isError && <p role="alert">Could not preview this rest.</p>}
    {p && !p.available && <p>{p.reason}</p>}
    {p?.available && <>
      <p>{p.options.join(' ')}</p>
      <button type="button" className={button} onClick={() => preview.reset()}>Cancel Book rest</button>
    </>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same action.' : 'Action changed. Preview again.'}</p>}
    {(pending || p?.available) && <button type="button" className={button} disabled={confirm.isPending} onClick={() => {
      if (pending) { restored.current = undefined; confirm.mutate(pending); return; }
      if (!p) return;
      const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent };
      setPending(request);
      try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry still works. */ }
      preview.reset();
      confirm.mutate(request);
    }}>{pending ? 'Retry' : 'Confirm'} Book rest</button>}
  </section>;
}
