import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import { APIError } from '../../api/client';
import type { TurnResponse } from '../../api/types';

const spell = 'prayer-of-healing';
const button = 'min-h-11 text-gold disabled:opacity-50';

export function PrayerHealing({ campaignId, actorId, slots }: { campaignId: string; actorId: string; slots: number[] }) {
  const client = useQueryClient();
  const key = 'edda:prayer-hit-dice:' + campaignId + ':' + actorId;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try {
      const stored = JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null;
      return stored?.intent.actor_id === actorId && stored.intent.entry_id === spell ? stored : null;
    } catch { return null; }
  });
  const restore = useRef(pending?.action_id);
  const sending = useRef(false);
  const [slot, setSlot] = useState(slots[0] ?? 2);
  const [targets, setTargets] = useState<string[]>([]);
  const [choices, setChoices] = useState<Record<string, number>>({});
  const [receipt, setReceipt] = useState<TurnResponse>();
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: 'spell-cast', entry_id: spell, slot_level: slot,
  }) });
  const clear = useCallback(() => {
    restore.current = undefined;
    setPending(null);
    try { sessionStorage.removeItem(key); } catch { /* Pending request is also in memory. */ }
  }, [key]);
  const finish = useCallback((result: TurnResponse) => {
    clear(); setReceipt(result);
    publishConfirmedAction(campaignId, result, 'Confirm Prayer of Healing');
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }, [campaignId, clear, client]);
  useEffect(() => {
    if (!pending || restore.current !== pending.action_id) return;
    let active = true;
    void readActionReceipt(campaignId, pending.action_id).then(saved => {
      if (active && restore.current === pending.action_id && saved?.result) finish(saved.result);
    }).catch(() => { /* Preserve the exact request for retry. */ });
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
  const prepared = preview.data;
  function send(request: PreparedAction) {
    if (sending.current) return;
    sending.current = true;
    restore.current = undefined;
    setPending(request);
    try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* Retry remains in memory. */ }
    confirm.mutate(request);
  }
  return <section className="space-y-2" aria-label="Prayer of Healing Hit Dice">
    <h4>Prayer of Healing: optional Hit Dice</h4>
    {receipt && <p role="status">{receipt.narrative}</p>}
    {!pending && <fieldset className="space-y-2" disabled={preview.isPending}>
      <legend>Choose recipients and their optional Short Rest Hit Dice</legend>
      <label className="block">Prayer spell slot <select value={slot} onChange={e => { setSlot(Number(e.target.value)); preview.reset(); }}>
        {slots.map(level => <option key={level} value={level}>{level}</option>)}
      </select></label>
      <button className={button} type="button" disabled={!slots.length} onClick={() => { setReceipt(undefined); setTargets([]); setChoices({}); confirm.reset(); preview.mutate(); }}>Preview Prayer of Healing</button>
      {preview.isError && <p role="alert">Could not preview Prayer of Healing.</p>}
      {prepared && <div className="space-y-2">
        <p>{prepared.available ? prepared.options.join(' ') : prepared.reason}</p>
        {prepared.available && prepared.targets.map(target => {
          const included = targets.includes(target.id);
          return <div key={target.id}>
            <label className="block"><input type="checkbox" checked={included} disabled={!included && targets.length >= (prepared.max_targets ?? 1)}
              onChange={() => setTargets(included ? targets.filter(id => id !== target.id) : [...targets, target.id])}/> {target.label}</label>
            {included && !!target.prayer_hit_dice && <label className="block">Hit Dice for {target.label} <select value={choices[target.id] ?? 0}
              onChange={e => setChoices({ ...choices, [target.id]: Number(e.target.value) })}>
              {Array.from({ length: target.prayer_hit_dice + 1 }, (_, count) => <option key={count} value={count}>{count}</option>)}
            </select></label>}
          </div>;
        })}
        <button className={button} type="button" onClick={() => preview.reset()}>Cancel Prayer of Healing</button>
        {prepared.available && <button className={button} type="button" disabled={!targets.length} onClick={() => {
          const prayer_hit_dice = Object.fromEntries(targets.filter(id => (choices[id] ?? 0) > 0).map(id => [id, choices[id]]));
          send({ action_id: crypto.randomUUID(), expected_revision: prepared.expected_revision, intent: prepared.intent, target_ids: targets, prayer_hit_dice });
          preview.reset();
        }}>Confirm Prayer of Healing</button>}
      </div>}
    </fieldset>}
    {confirm.isError && <p role="alert">{pending ? 'Delivery uncertain. Retry the same Prayer of Healing.' : 'Prayer of Healing changed. Preview again.'}</p>}
    {pending && <button className={button} type="button" disabled={confirm.isPending} onClick={() => send(pending)}>Retry Prayer of Healing</button>}
  </section>;
}
