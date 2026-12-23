import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { getCampaignCharacterInventory, previewCharacterAction } from '../../api/characters';
import { APIError } from '../../api/client';
import type { TurnResponse } from '../../api/types';
import { KnockOutChoice, knockOutOption } from './KnockOutChoice';

/** A True Strike attack: the character's own cantrip, or one read from a Spell Scroll. */
export function TrueStrike({ campaignId, actorId, known }: { campaignId: string; actorId: string; known: boolean }) {
  const client = useQueryClient();
  const inventory = useQuery({ queryKey: ['campaign', campaignId, 'inventory'], queryFn: () => getCampaignCharacterInventory(campaignId) });
  const weapons = (inventory.data ?? []).filter(item => item.item_type === 'weapon' && item.quantity > 0 && item.equipped);
  const scrolls = (inventory.data ?? []).filter(item => item.quantity > 0 && item.spells?.some(spell => spell.id === 'true-strike'));
  const key = `edda:true-strike:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try {
      const stored = JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null;
      return stored?.intent.actor_id === actorId && stored.intent.kind === 'martial-attack' && stored.intent.entry_id?.includes('+true-strike-') ? stored : null;
    } catch { return null; }
  });
  const [restoreId, setRestoreId] = useState(pending?.action_id);
  const [saved, setSaved] = useState<TurnResponse>();
  const [id, setID] = useState('');
  const [damage, setDamage] = useState('normal');
  const [method, setMethod] = useState('');
  const [knockOut, setKnockOut] = useState(false);
  const [source, setSource] = useState('');
  const [target, setTarget] = useState('');
  const selected = weapons.find(item => item.id === id);
  // A scroll that was used up leaves the choice with the next way to cast it.
  const scroll = scrolls.find(item => item.id === source) ?? (known ? undefined : scrolls[0]);
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: 'martial-attack', entry_id: `${id}+${method ? method + '+' : ''}true-strike-${damage}${knockOut && method !== 'throw' ? knockOutOption : ''}`, ...(scroll ? { item_id: scroll.id } : {}),
  }) });
  function clear() {
    setPending(null); setRestoreId(undefined);
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry remains available. */ }
  }
  function finish(result: TurnResponse) {
    clear(); setSaved(result); setID(''); setKnockOut(false); setTarget(''); preview.reset();
    publishConfirmedAction(campaignId, result, 'Confirm True Strike');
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
  if ((!weapons.length || !known && !scrolls.length) && !pending && !saved) return null;
  const p = preview.data;
  return <section className="mb-3 space-y-2" aria-label="True Strike">
    {saved && <p aria-label="Saved True Strike receipt">{saved.narrative}</p>}
    {!pending && <fieldset className="space-y-2" disabled={preview.isPending}>
      <legend>True Strike</legend>
      {scrolls.length > 0 && <label className="block">Cast True Strike from <select className="max-w-full" value={scroll?.id ?? ''} onChange={e => { setSource(e.target.value); setTarget(''); preview.reset(); }}>
        {known && <option value="">Your own cantrip</option>}
        {scrolls.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
      </select></label>}
      <label className="block">True Strike weapon <select className="max-w-full" value={id} onChange={e => {
        setID(e.target.value); setMethod(''); setTarget(''); preview.reset();
      }}>
        <option value="">Choose equipped weapon</option>
        {weapons.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
      </select></label>
      <label className="block">True Strike damage <select value={damage} onChange={e => { setDamage(e.target.value); setTarget(''); preview.reset(); }}>
        <option value="normal">Weapon’s normal type</option><option value="radiant">Radiant</option>
      </select></label>
      <label className="block">True Strike weapon method <select value={method} onChange={e => { setMethod(e.target.value); setTarget(''); preview.reset(); }}>
        <option value="">Normal grip or shot</option><option value="throw">Throw</option><option value="two-hands">Versatile two-handed grip</option>
      </select></label>
      {method !== 'throw' && <KnockOutChoice checked={knockOut} onChange={checked => { setKnockOut(checked); setTarget(''); preview.reset(); }} />}
      <button className="min-h-11 text-gold" disabled={!selected} type="button" onClick={() => { setSaved(undefined); setTarget(''); preview.mutate(); }}>Preview True Strike</button>
      {preview.isError && <p role="alert">Could not preview this True Strike.</p>}
      {p && <>
        <p>{p.available ? p.options.join(' ') : p.reason}</p>
        {p.available && <label className="block">True Strike target <select value={target} onChange={e => setTarget(e.target.value)}>
          <option value="">Choose known target</option>
          {p.targets.map(t => <option key={t.id} value={t.id} disabled={!!t.unavailable_reason}>{t.label}{t.unavailable_reason ? ` · ${t.unavailable_reason}` : ''}</option>)}
        </select></label>}
        <button className="min-h-11 text-gold" type="button" onClick={() => { setTarget(''); preview.reset(); }}>Cancel True Strike</button>
        {p.available && <button className="min-h-11 text-gold" type="button" disabled={!target} onClick={() => {
          const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent, target_id: target };
          setPending(request);
          try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry remains available. */ }
          confirm.mutate(request);
        }}>Confirm True Strike</button>}
      </>}
    </fieldset>}
    {pending && <button className="min-h-11 text-gold" type="button" disabled={confirm.isPending} onClick={() => {
      setRestoreId(undefined); confirm.mutate(pending);
    }}>Retry True Strike</button>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same True Strike.' : 'Attack changed. Preview again.'}</p>}
  </section>;
}
