import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { TurnResponse } from '../../api/types';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';


export function BurningHazardControl({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const key = `edda:extinguish-burning:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const sending = useRef(false);
  const [open, setOpen] = useState(!!pending);
  const [saved, setSaved] = useState<TurnResponse>();
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, { actor_id: actorId, kind: 'combat-extinguish-burning' }) });
  const clear = useCallback(() => {
    setPending(null); restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry remains. */ }
  }, [key]);
  const finish = useCallback((result: TurnResponse) => {
    clear(); setSaved(result); setOpen(true);
    publishConfirmedAction(campaignId, result, 'Confirm extinguish');
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }, [campaignId, clear, client]);
  useEffect(() => {
    if (!pending || restored.current !== pending.action_id) return;
    let active = true;
    void readActionReceipt(campaignId, pending.action_id).then(receipt => {
      if (active && restored.current === pending.action_id && receipt?.result) finish(receipt.result);
    }).catch(() => { /* Keep the same action ID for retry. */ });
    return () => { active = false; };
  }, [campaignId, pending, finish]);
  const confirm = useMutation({
    mutationFn: (request: PreparedAction) => confirmCharacterAction(campaignId, request),
    onSuccess: finish,
    onError: error => {
      if (error instanceof APIError && error.status === 409 && error.message.includes('refresh')) clear();
    },
    onSettled: () => { sending.current = false; },
  });
  const p = preview.data;
  return <section className="mt-3 space-y-2" aria-label="Extinguish Burning">
    <button type="button" className={button} aria-expanded={open} onClick={() => setOpen(!open)}>Extinguish Burning</button>
    {open && <>
      <p>Burning deals 1d4 Fire damage at the start of your turns. After the GM confirms safe ground, spend one action to drop Prone and roll. This extinguishes only the creature’s declared Burning hazard, not independent spell fire.</p>
      {saved && <p role="status">{saved.narrative}</p>}
      {!pending && <>
        <button type="button" className={button} disabled={preview.isPending} onClick={() => { setSaved(undefined); confirm.reset(); preview.mutate(); }}>Preview extinguish</button>
        {preview.isError && <p role="alert">Could not preview extinguishing.</p>}
        {p && <>
          <p>{p.available ? p.options.join(' ') : p.reason}</p>
          <button type="button" className={button} onClick={() => preview.reset()}>Cancel extinguish</button>
        </>}
      </>}
      {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same extinguishing.' : 'Action changed. Preview again.'}</p>}
      {(pending || p?.available) && <button type="button" className={button} disabled={confirm.isPending} onClick={() => {
        if (sending.current) return;
        if (pending) { sending.current = true; restored.current = undefined; confirm.mutate(pending); return; }
        if (!p?.available) return;
        sending.current = true;
        const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent };
        setPending(request);
        try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry remains. */ }
        preview.reset(); confirm.mutate(request);
      }}>{pending ? 'Retry extinguish' : 'Confirm extinguish'}</button>}
    </>}
  </section>;
}
