import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { TurnResponse } from '../../api/types';

export function ArcaneRecovery({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const key = `edda:arcane-recovery-rest:${campaignId}:${actorId}`;
  const [slots, setSlots] = useState('');
  const [saved, setSaved] = useState<TurnResponse>();
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: "rest-short", entry_id: `+arcane-recovery=${slots.replace(/\s/g, '')}`,
  }) });
  const clear = useCallback(() => {
    setPending(null);
    restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry still works. */ }
  }, [key]);
  const finish = useCallback((result: TurnResponse) => {
    clear();
    setSaved(result);
    publishConfirmedAction(campaignId, result, 'Rest with Arcane Recovery');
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
  return <section className="mb-3 space-y-2" aria-label="Arcane Recovery">
    <h3>Study your spellbook as a Short Rest ends</h3>
    {saved && <section role="region" aria-label="Saved Arcane Recovery rest">{saved.narrative}</section>}
    {!pending && !p?.available && <form className="space-y-2" onSubmit={event => {
      event.preventDefault(); setSaved(undefined); confirm.reset(); preview.mutate();
    }}>
      <label className="block">Expended slot levels, comma-separated in ascending order<input className="block w-full" required value={slots} onChange={event => { setSlots(event.target.value); preview.reset(); }} /></label>
      <button type="submit" className={button} disabled={preview.isPending}>Preview Arcane Recovery rest</button>
    </form>}
    {preview.isError && <p role="alert">Could not preview this rest.</p>}
    {p && !p.available && <p>{p.reason}</p>}
    {p?.available && <>
      <p>{p.options.join(' ')}</p>
      <button type="button" className={button} onClick={() => preview.reset()}>Cancel Arcane Recovery rest</button>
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
    }}>{pending ? 'Retry' : 'Confirm'} Arcane Recovery rest</button>}
  </section>;
}
