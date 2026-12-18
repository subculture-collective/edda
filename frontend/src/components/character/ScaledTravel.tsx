import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { TurnResponse } from '../../api/types';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';

export function ScaledTravel({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const key = `edda:scaled-travel:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const sending = useRef(false);
  const [open, setOpen] = useState(!!pending);
  const [saved, setSaved] = useState<TurnResponse>();
  const [pace, setPace] = useState('');
  const [target, setTarget] = useState('');
  const menu = useRef<HTMLSelectElement>(null);
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, { actor_id: actorId, kind: 'travel-hour', entry_id: `scaled:${pace}` }) });
  const clear = useCallback(() => {
    setPending(null);
    restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry remains. */ }
  }, [key, setPending]);
  const finish = useCallback((result: TurnResponse) => {
    clear();
    setSaved(result);
    setOpen(true);
    setPace(''); setTarget('');
    publishConfirmedAction(campaignId, result, 'Confirm scaled travel');
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }, [campaignId, clear, client]);
  useEffect(() => {
    if (!pending || restored.current !== pending.action_id) return;
    let active = true;
    void readActionReceipt(campaignId, pending.action_id).then(receipt => {
      if (active && restored.current === pending.action_id && receipt?.result) finish(receipt.result);
    }).catch(() => { /* Keep the same request for retry. */ });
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
  return <section className="mt-3 space-y-2" aria-label="Enrolled scaled travel">
    <button type="button" className={button} aria-expanded={open} onClick={() => setOpen(!open)}>Enrolled scaled travel</button>
    {open && <>
      <p>Use a GM-declared exact minute, hour, or eight-hour travel day for the enrolled walking party. Distances come from the matched route and pace.</p>
      {saved && <p role="status">{saved.narrative}</p>}
      {!pending && <>
        <label className="block">Scaled travel pace
          <select ref={menu} className="block min-h-11 w-full bg-midnight" value={pace} disabled={preview.isPending} onChange={e => {
            setPace(e.target.value); setTarget(''); preview.reset(); confirm.reset(); setSaved(undefined);
          }}>
            <option value="">Choose pace</option>
            <option value="slow">Slow</option><option value="normal">Normal</option><option value="fast">Fast</option>
          </select>
        </label>
        <button type="button" className={button} disabled={!pace || preview.isPending} onClick={() => { setTarget(''); confirm.reset(); preview.mutate(); }}>Preview scaled travel</button>
        {preview.isError && <p role="alert">Could not preview scaled travel.</p>}
        {p && <>
          <p>{p.available ? p.options.join(' ') : p.reason}</p>
          <ul aria-label="Declared scaled destinations">
            {p.targets.map(t => <li key={t.id}>{t.label}{t.unavailable_reason && ` — Unavailable: ${t.unavailable_reason}`}</li>)}
          </ul>
          {p.available && <label className="block">Scaled destination
            <select className="block min-h-11 w-full bg-midnight" value={target} onChange={e => setTarget(e.target.value)}>
              <option value="">Choose destination</option>
              {p.targets.map(t => <option key={t.id} value={t.id} disabled={!!t.unavailable_reason}>{t.label}</option>)}
            </select>
          </label>}
          <button type="button" className={button} onClick={() => { setTarget(''); preview.reset(); menu.current?.focus(); }}>Cancel scaled travel</button>
        </>}
      </>}
      {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same travel action.' : 'Action changed. Preview again.'}</p>}
      {(pending || p?.available) && <button type="button" className={button} disabled={confirm.isPending || (!pending && !target)} onClick={() => {
        if (sending.current) return;
        if (pending) { sending.current = true; restored.current = undefined; confirm.mutate(pending); return; }
        if (!p || !p.targets.some(t => t.id === target && !t.unavailable_reason)) return;
        sending.current = true;
        const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent, target_id: target };
        setPending(request);
        try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry remains. */ }
        preview.reset();
        confirm.mutate(request);
      }}>{pending ? 'Retry scaled travel' : 'Confirm scaled travel'}</button>}
    </>}
  </section>;
}
