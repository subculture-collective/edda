import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { TurnResponse } from '../../api/types';

const features = {
  'arcane-recovery': { name: 'Arcane Recovery', heading: 'Study your spellbook as a Short Rest ends' },
  'natural-recovery': { name: 'Natural Recovery', heading: 'Commune with nature as a Short Rest ends' },
};

// The spell slots a Wizard's Arcane Recovery or a Circle of the Land Druid's
// Natural Recovery brings back as a Short Rest finishes.
export function SlotRecovery({ campaignId, actorId, feature }: { campaignId: string; actorId: string; feature: keyof typeof features }) {
  const client = useQueryClient();
  const { name, heading } = features[feature];
  const key = `edda:${feature}-rest:${campaignId}:${actorId}`;
  const [slots, setSlots] = useState('');
  const [saved, setSaved] = useState<TurnResponse>();
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: "rest-short", entry_id: `+${feature}=${slots.replace(/\s/g, '')}`,
  }) });
  const clear = useCallback(() => {
    setPending(null);
    restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry still works. */ }
  }, [key]);
  const finish = useCallback((result: TurnResponse) => {
    clear();
    setSaved(result);
    publishConfirmedAction(campaignId, result, `Rest with ${name}`);
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }, [campaignId, clear, client, name]);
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
  return <section className="mb-3 space-y-2" aria-label={name}>
    <h3>{heading}</h3>
    {saved && <section role="region" aria-label={`Saved ${name} rest`}>{saved.narrative}</section>}
    {!pending && !p?.available && <form className="space-y-2" onSubmit={event => {
      event.preventDefault(); setSaved(undefined); confirm.reset(); preview.mutate();
    }}>
      <label className="block">Expended slot levels, comma-separated in ascending order<input className="block w-full" required value={slots} onChange={event => { setSlots(event.target.value); preview.reset(); }} /></label>
      <button type="submit" className={button} disabled={preview.isPending}>Preview {name} rest</button>
    </form>}
    {preview.isError && <p role="alert">Could not preview this rest.</p>}
    {p && !p.available && <p>{p.reason}</p>}
    {p?.available && <>
      <p>{p.options.join(' ')}</p>
      <button type="button" className={button} onClick={() => preview.reset()}>Cancel {name} rest</button>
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
    }}>{pending ? 'Retry' : 'Confirm'} {name} rest</button>}
  </section>;
}
