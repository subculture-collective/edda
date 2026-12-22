import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { getCampaignCharacterInventory, previewCharacterAction } from '../../api/characters';
import { APIError } from '../../api/client';
import type { TurnResponse } from '../../api/types';
import { KnockOutChoice, knockOutOption } from './KnockOutChoice';

export function TacticalMasterAttack({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const inventory = useQuery({ queryKey: ['campaign', campaignId, 'inventory'], queryFn: () => getCampaignCharacterInventory(campaignId) });
  const weapons = (inventory.data ?? []).filter(item => item.item_type === 'weapon' && item.quantity > 0 && item.equipped);
  const key = `edda:tactical-master:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try {
      const stored = JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null;
      return stored?.intent.actor_id === actorId && stored.intent.kind === 'martial-attack' ? stored : null;
    } catch { return null; }
  });
  const [restoreId, setRestoreId] = useState(pending?.action_id);
  const [saved, setSaved] = useState<TurnResponse>();
  const [id, setID] = useState('');
  const [property, setProperty] = useState('push');
  const [knockOut, setKnockOut] = useState(false);
  const [target, setTarget] = useState('');
  const selected = weapons.find(item => item.id === id);
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: 'martial-attack', entry_id: `${id}+tactical-${property}${knockOut ? knockOutOption : ''}`,
  }) });
  function clear() {
    setPending(null); setRestoreId(undefined);
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry remains available. */ }
  }
  function finish(result: TurnResponse) {
    clear(); setSaved(result); setID(''); setKnockOut(false); setTarget(''); preview.reset();
    publishConfirmedAction(campaignId, result, 'Confirm Tactical Master attack');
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
  if (!weapons.length && !pending && !saved) return null;
  const p = preview.data;
  return <section className="mb-3 space-y-2" aria-label="Tactical Master">
    {saved && <p aria-label="Saved Tactical Master receipt">{saved.narrative}</p>}
    {!pending && <fieldset className="space-y-2" disabled={preview.isPending}>
      <legend>Tactical Master attack</legend>
      <label className="block">Tactical Master weapon <select value={id} onChange={e => {
        setID(e.target.value); setTarget(''); preview.reset();
      }}>
        <option value="">Choose equipped weapon</option>
        {weapons.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
      </select></label>
      <label className="block">Substitute mastery <select value={property} onChange={e => { setProperty(e.target.value); setTarget(''); preview.reset(); }}>
        <option value="push">Push</option><option value="sap">Sap</option><option value="slow">Slow</option>
      </select></label>
      <KnockOutChoice checked={knockOut} onChange={checked => { setKnockOut(checked); setTarget(''); preview.reset(); }} />
      <button className="min-h-11 text-gold" disabled={!selected} type="button" onClick={() => { setSaved(undefined); setTarget(''); preview.mutate(); }}>Preview Tactical Master attack</button>
      {preview.isError && <p role="alert">Could not preview this Tactical Master attack.</p>}
      {p && <>
        <p>{p.available ? p.options.join(' ') : p.reason}</p>
        {p.available && <label className="block">Tactical Master target <select value={target} onChange={e => setTarget(e.target.value)}>
          <option value="">Choose known target</option>
          {p.targets.map(t => <option key={t.id} value={t.id} disabled={!!t.unavailable_reason}>{t.label}{t.unavailable_reason ? ` · ${t.unavailable_reason}` : ''}</option>)}
        </select></label>}
        <button className="min-h-11 text-gold" type="button" onClick={() => { setTarget(''); preview.reset(); }}>Cancel Tactical Master attack</button>
        {p.available && <button className="min-h-11 text-gold" type="button" disabled={!target} onClick={() => {
          const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent, target_id: target };
          setPending(request);
          try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry remains available. */ }
          confirm.mutate(request);
        }}>Confirm Tactical Master attack</button>}
      </>}
    </fieldset>}
    {pending && <button className="min-h-11 text-gold" type="button" disabled={confirm.isPending} onClick={() => {
      setRestoreId(undefined); confirm.mutate(pending);
    }}>Retry Tactical Master attack</button>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same Tactical Master attack.' : 'Attack changed. Preview again.'}</p>}
  </section>;
}
