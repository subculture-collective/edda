import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { getCampaignCharacterInventory, previewCharacterAction } from '../../api/characters';
import { APIError } from '../../api/client';
import type { TurnResponse } from '../../api/types';
import { KnockOutChoice, knockOutOption } from './KnockOutChoice';

export function ElementalsAttack({ campaignId, actorId, live }: { campaignId: string; actorId: string; live: boolean }) {
  const client = useQueryClient();
  const inventory = useQuery({ queryKey: ['campaign', campaignId, 'inventory'], queryFn: () => getCampaignCharacterInventory(campaignId), enabled: live });
  const weapons = (inventory.data ?? []).filter(item => item.item_type === 'weapon' && item.quantity > 0 && item.equipped && typeof item.properties.srd521_id === 'string');
  const key = `edda:elementals-attack:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try {
      const stored = JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null;
      return stored?.intent.actor_id === actorId && stored.intent.kind === 'martial-attack' ? stored : null;
    } catch { return null; }
  });
  const [restoreId, setRestoreId] = useState(pending?.action_id);
  const [saved, setSaved] = useState<TurnResponse>();
  const [id, setID] = useState('');
  const [element, setElement] = useState('fire');
  const [throwing, setThrowing] = useState(false);
  const [knockOut, setKnockOut] = useState(false);
  const [target, setTarget] = useState('');
  const selected = weapons.find(item => item.id === id);
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: 'martial-attack', entry_id: `${id}+${throwing ? 'throw+' : ''}elemental-${element}${knockOut && !throwing ? knockOutOption : ''}`,
  }) });
  function clear() {
    setPending(null); setRestoreId(undefined);
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry remains available. */ }
  }
  function finish(result: TurnResponse) {
    clear(); setSaved(result); setID(''); setKnockOut(false); setTarget(''); preview.reset();
    publishConfirmedAction(campaignId, result, 'Confirm Elementals attack');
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
  if ((!live || !weapons.length) && !pending && !saved) return null;
  const p = preview.data;
  return <section className="mb-3 space-y-2" aria-label="Elementals attacks">
    {saved && <p aria-label="Saved Elementals receipt">{saved.narrative}</p>}
    {live && !pending && <fieldset className="space-y-2" disabled={preview.isPending}>
      <legend>Elementals attack</legend>
      <label className="block">Elementals <select className="max-w-full" value={id} onChange={e => {
        setID(e.target.value); setThrowing(false); setTarget(''); preview.reset();
      }}>
        <option value="">Choose equipped weapon</option>
        {weapons.map((item, i) => <option key={item.id} value={item.id}>{item.name} {i + 1}{item.equipped ? ' (held)' : ' (stowed)'}</option>)}
      </select></label>
      <label className="block">Elemental damage type <select value={element} onChange={e => { setElement(e.target.value); setTarget(''); preview.reset(); }}>
        {['acid', 'cold', 'fire', 'lightning'].map(type => <option key={type} value={type}>{type}</option>)}
      </select></label>
      <label className="block">Elementals method <select value={throwing ? 'throw' : 'melee'} onChange={e => { setThrowing(e.target.value === 'throw'); setTarget(''); preview.reset(); }}>
        <option value="melee" disabled={!!selected && !selected.equipped}>Melee</option>
        <option value="throw">{selected?.equipped ? 'Throw' : 'Draw and throw'}</option>
      </select></label>
      {!throwing && <KnockOutChoice checked={knockOut} onChange={checked => { setKnockOut(checked); setTarget(''); preview.reset(); }} />}
      <button className="min-h-11 text-gold" disabled={!selected} type="button" onClick={() => { setSaved(undefined); setTarget(''); preview.mutate(); }}>Preview Elementals attack</button>
      {preview.isError && <p role="alert">Could not preview this Elementals attack.</p>}
      {p && <>
        <p>{p.available ? p.options.join(' ') : p.reason}</p>
        {p.available && <label className="block">Elementals target <select value={target} onChange={e => setTarget(e.target.value)}>
          <option value="">Choose known target</option>
          {p.targets.map(t => <option key={t.id} value={t.id} disabled={!!t.unavailable_reason}>{t.label}{t.unavailable_reason ? ` · ${t.unavailable_reason}` : ''}</option>)}
        </select></label>}
        <button className="min-h-11 text-gold" type="button" onClick={() => { setTarget(''); preview.reset(); }}>Cancel Elementals attack</button>
        {p.available && <button className="min-h-11 text-gold" type="button" disabled={!target} onClick={() => {
          const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent, target_id: target };
          setPending(request);
          try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry remains available. */ }
          confirm.mutate(request);
        }}>Confirm Elementals attack</button>}
      </>}
    </fieldset>}
    {pending && <button className="min-h-11 text-gold" type="button" disabled={confirm.isPending} onClick={() => {
      setRestoreId(undefined); confirm.mutate(pending);
    }}>Retry Elementals attack</button>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same Elementals attack.' : 'Attack changed. Preview again.'}</p>}
  </section>;
}
