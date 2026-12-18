import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { TurnResponse } from '../../api/types';

export function HunterChoices({ campaignId, actorId, choices }: { campaignId: string; actorId: string; choices: string[] }) {
  const client = useQueryClient();
  const key = `edda:hunter:${campaignId}:${actorId}`;
  const [mode, setMode] = useState('hunter-choice');
  const [option, setOption] = useState('');
  const [saved, setSaved] = useState<TurnResponse>();
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: mode, entry_id: mode === 'hunter-choice' ? option : '+hunter=' + option,
  }) });
  const clear = useCallback(() => {
    setPending(null);
    restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry still works. */ }
  }, [key, setPending]);
  const finish = useCallback((result: TurnResponse) => {
    clear();
    setSaved(result);
    publishConfirmedAction(campaignId, result, 'Hunter option');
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
  return <section aria-label="Hunter choices" className="mb-3 space-y-2">
    <h3>Hunter choices</h3>
    {saved && <p role="status">{saved.narrative}</p>}
    {!pending && !p?.available && <form onSubmit={event => { event.preventDefault(); confirm.reset(); preview.mutate(); }}>
      <label>Hunter option <select value={option} onChange={event => { setOption(event.target.value); preview.reset(); }}>
        <option value="">Choose one</option>
        {choices.map(choice => <option key={choice} value={choice}>{choice.replaceAll('-', ' ')}</option>)}
      </select></label>
      <label>Hunter choice timing <select value={mode} onChange={event => { setMode(event.target.value); preview.reset(); }}>
        <option value="hunter-choice">Initial choice</option><option value="rest-short">After Short Rest</option><option value="rest-long">After Long Rest</option>
      </select></label>
      <button className={button} type="submit" disabled={!option || preview.isPending}>Preview Hunter choice</button>
    </form>}
    {preview.isError && <p role="alert">Could not preview Hunter choice.</p>}
    {p && !p.available && <p>{p.reason}</p>}
    {!pending && p?.available && <>
      <p>{p.options.join(' ')}</p>
      <button className={button} type="button" onClick={() => preview.reset()}>Cancel Hunter choice</button>
    </>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same action.' : 'Action changed. Preview again.'}</p>}
    {(pending || p?.available) && <button className={button} type="button" disabled={confirm.isPending} onClick={() => {
      if (pending) { restored.current = undefined; confirm.mutate(pending); return; }
      if (!p?.available) return;
      const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent };
      setPending(request);
      try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry still works. */ }
      confirm.mutate(request);
    }}>{pending ? 'Retry Hunter choice' : 'Confirm Hunter choice'}</button>}
  </section>;
}
