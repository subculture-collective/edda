import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { getCampaignCharacterInventory, previewCharacterAction } from '../../api/characters';
import type { TurnResponse } from '../../api/types';

// Dart assignments are ordered and may repeat a creature. They cannot use
// the ordinary spell picker, which treats recipients as a set.
export function MissileWand({ campaignId, actorId, fastHands = false }: { campaignId: string; actorId: string; fastHands?: boolean }) {
  const client = useQueryClient();
  const inventory = useQuery({ queryKey: ['campaign', campaignId, 'inventory'], queryFn: () => getCampaignCharacterInventory(campaignId) });
  const wands = inventory.data?.filter(item => item.quantity === 1 && (item.magic_item?.id ?? item.properties.srd521_id) === 'wand-of-magic-missiles') ?? [];
  const key = `edda:wand:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const [saved, setSaved] = useState<TurnResponse>();
  const [entry, setEntry] = useState('');
  const [ids, setIds] = useState<string[]>([]);
  const menu = useRef<HTMLSelectElement>(null);
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, { actor_id: actorId, kind: 'item-use', entry_id: entry }) });
  const clear = useCallback(() => {
    setPending(null);
    restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry still works. */ }
  }, [key, setPending]);
  const finish = useCallback((result: TurnResponse) => {
    clear();
    setSaved(result);
    setEntry('');
    publishConfirmedAction(campaignId, result, 'Cast Magic Missile from the wand');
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
  if (!wands.length && !pending && !saved) return null;
  const p = preview.data;
  const button = 'min-h-11 border border-gold px-4 text-gold disabled:opacity-50';
  return <section className="mb-3 space-y-2" aria-label="Wand of Magic Missiles">
    {saved && <section role="region" aria-label="Saved wand result">{saved.narrative}</section>}
    {!pending && wands.length > 0 && <>
      <label className="block">Wand cast
        <select className="block min-h-11 w-full bg-midnight" ref={menu} value={entry} disabled={preview.isPending} onChange={e => {
          setEntry(e.target.value); preview.reset(); confirm.reset(); setSaved(undefined);
        }}>
          <option value="">Choose wand and level</option>
          {wands.flatMap((item, index) => (fastHands ? ['', ':fast-hands'] : ['']).flatMap(quick => [1, 2, 3].map(level => {
            const value = `${item.id}${quick}:missiles-${level}`;
            return <option key={value} value={value}>{item.name} {index + 1} · level {level} ({level} {level === 1 ? 'charge' : 'charges'}){quick && ' · Fast Hands (Bonus Action)'}</option>;
          })))}
        </select>
      </label>
      <button type="button" className={button} disabled={!entry || preview.isPending} onClick={() => {
        setIds([]); confirm.reset(); preview.mutate();
      }}>Preview cast</button>
      {preview.isError && <p role="alert">Could not preview this cast.</p>}
      {p && <>
        <p>{p.available ? p.options.join(' ') : p.reason}</p>
        {p.available && Array.from({ length: p.max_targets ?? 0 }, (_, i) => <label key={i} className="block">Dart {i + 1}
          <select className="block min-h-11 w-full bg-midnight" value={ids[i] ?? ''} onChange={e => {
            const next = Array.from({ length: p.max_targets ?? 0 }, (_, j) => ids[j] ?? '');
            next[i] = e.target.value;
            setIds(next);
          }}>
            <option value="">Choose target</option>
            {p.targets.map(t => <option key={t.id} value={t.id}>{t.label}</option>)}
          </select>
        </label>)}
        <button type="button" className={button} onClick={() => {
          setEntry(''); preview.reset(); menu.current?.focus();
        }}>Cancel cast</button>
      </>}
    </>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same cast.' : 'Action changed. Preview again.'}</p>}
    {(pending || p?.available) && <button type="button" className={button}
      disabled={confirm.isPending || (!pending && (!ids.length || ids.length !== p?.max_targets || ids.includes('')))}
      onClick={() => {
        if (pending) { restored.current = undefined; confirm.mutate(pending); return; }
        if (!p) return;
        const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent, target_ids: ids };
        setPending(request);
        try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry still works. */ }
        preview.reset();
        confirm.mutate(request);
      }}>{pending ? 'Retry cast' : 'Confirm cast'}</button>}
  </section>;
}
