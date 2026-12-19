import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { getCampaignCharacterInventory, previewCharacterAction } from '../../api/characters';
import type { TurnResponse } from '../../api/types';

type InventoryProps = { campaignId: string; actorId: string };

export function EquipmentPacks(props: InventoryProps) {
  return <>
    <InventoryAction {...props} mode="unpack" />
    <InventoryAction {...props} mode="tool check" />
    <InventoryAction {...props} mode="writing" />
    <InventoryAction {...props} mode="consult" />
    <InventoryAction {...props} mode="armor" />
    <InventoryAction {...props} mode="lamp" />
    <InventoryAction {...props} mode="torch attack" />
    <InventoryAction {...props} mode="berry eat" />
    <InventoryAction {...props} mode="berry give" />
    <InventoryAction {...props} mode="crush summons" />
    <InventoryAction {...props} mode="oil pour" />
    <InventoryAction {...props} mode="oil ignite" />
    <InventoryAction {...props} mode="tinderbox fire" />
  </>;
}

function InventoryAction({ campaignId, actorId, mode }: InventoryProps & { mode: 'unpack' | 'tool check' | 'writing' | 'consult' | 'armor' | 'lamp' | 'berry eat' | 'berry give' | 'crush summons' | 'oil pour' | 'oil ignite' | 'tinderbox fire' | 'torch attack' }) {
  const unpack = mode === 'unpack';
  const targeted = mode === 'berry give' || mode === 'torch attack';
  const [storage, label, action] = {
    'berry eat':['berry-eat','Eat Goodberry','Eat Goodberry'],
    'crush summons':['crush-summons','Marked sapphires','Crush marked sapphire'],
    'berry give':['berry-give','Give Goodberry','Give Goodberry'],
    'oil pour':['oil-space-pour','Pour ground Oil','Pour ground Oil'],
    'oil ignite':['oil-space-ignite','Light ground Oil','Light ground Oil'],
    'tinderbox fire':['tinderbox-fire','Light known fire','Light known fire'],
    'torch attack':['torch-attack','Torch attack','Torch attack'],
    unpack: ['pack', 'Equipment packs', 'Unpack equipment'],
    writing: ['writing', 'Writing supplies', 'Write on parchment'],
    armor: ['armor', 'Leather Armor', 'Change armor'],
    lamp: ['lamp', 'Lamp fuel', 'Lamp fuel'],
    consult: ['consult', 'Book checks', 'Consult book'],
    'tool check': ['tool', 'Tool checks', 'Roll tool check'],
  }[mode];
  const client = useQueryClient();
  const inventory = useQuery({ queryKey: ['campaign', campaignId, 'inventory'], queryFn: () => getCampaignCharacterInventory(campaignId) });
  const choices = inventory.data?.filter(item => item.player_character_id === actorId).flatMap(item => {
    if (mode === 'torch attack') return item.equipped && item.quantity===1 && item.item_type==='misc' && (item.properties.srd521_id==='torch'||item.properties.srd521_item==='srd-5.2.1:content/items/torch/variant/standard') ? [{entry:item.id,label:item.name}] : [];
    if (mode === 'crush summons') return item.can_crush_summons ? [{entry:item.id+':crush-summons',label:item.name}] : [];
    if(mode==='tinderbox fire')return item.quantity>0&&(item.properties.srd521_id==='tinderbox'||item.properties.srd521_item==='srd-5.2.1:content/items/tinderbox/variant/standard')?[{entry:item.id+':tinderbox-fire',label:item.name}]:[];
    if(mode==='oil pour'||mode==='oil ignite'){
      const slug=mode==='oil pour'?'oil':'tinderbox';
      return item.quantity>0&&(item.properties.srd521_id===slug||item.properties.srd521_item==='srd-5.2.1:content/items/'+slug+'/variant/standard')?[{entry:item.id+(mode==='oil pour'?':oil-space-pour':':oil-space-ignite'),label:item.name}]:[];
    }
    if (mode === 'lamp') {
      const props = item.properties;
      const fuel = ['lamp', 'hooded-lantern', 'bullseye-lantern', 'candle', 'torch'].find(id => props.srd521_id === id || props.srd521_item === 'srd-5.2.1:content/items/' + id + '/variant/standard');
      if (!fuel || item.quantity !== 1) return [];
      const ops = fuel === 'hooded-lantern' ? ['ignite', 'extinguish', 'lower', 'raise'] : (fuel === 'lamp' || fuel === 'bullseye-lantern') ? ['ignite', 'extinguish'] : fuel === 'torch' ? ['ignite', item.equipped ? 'stow' : 'hold'] : ['ignite'];
      return ops.map(op => ({ entry: item.id + ':lamp-' + op, label: op + ' ' + item.name }));
    }
    if(mode==='berry eat'||mode==='berry give')return String(item.properties.srd521_id)==='goodberry'&&item.quantity===1?[{entry:item.id+(mode==='berry eat'?':eat':':give'),label:item.name+' ('+item.id.slice(0,8)+')'}]:[];
    if (mode === 'writing') return item.can_write ? (item.quantity >= 10 ? [1, 10] : [1]).map(n => ({
      entry: item.id + ':write-' + n, label: item.name + ' — ' + n + (n === 1 ? ' sheet' : ' sheets'),
    })) : [];
    if (mode === 'armor') return item.can_change_leather ? [{ entry: item.id, label: (item.equipped ? 'Remove ' : 'Don ') + item.name }] : [];
    if (mode === 'consult') return item.can_consult ? [{ entry: item.id + ':consult', label: item.name }] : [];
    if (unpack) return item.can_unpack ? [{ entry: item.id + ':unpack', label: item.name }] : [];
    return item.tool_tasks?.map((task, index) => ({ entry: item.id + ':utilize-' + (index + 1), label: item.name + ' — ' + task })) ?? [];
  }) ?? [];
  const key = `edda:${storage}:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const [selectedTarget,setSelectedTarget]=useState('');
  const [saved, setSaved] = useState<TurnResponse>();
  const preview = useMutation({ mutationFn: (entry: string) => previewCharacterAction(campaignId, { actor_id: actorId, kind: mode==='torch attack' ? 'martial-attack' : mode === 'armor' ? (inventory.data?.find(i => i.id === entry)?.equipped ? 'equipment-remove' : 'equipment-equip') : 'item-use', entry_id: entry }) });
  const clear = useCallback(() => {
    setPending(null);
    restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry still works. */ }
  }, [key, setPending]);
  const finish = useCallback((result: TurnResponse) => {
    clear();
    setSaved(result);
    publishConfirmedAction(campaignId, result, action);
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }, [campaignId, clear, client, action]);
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
  if (!choices.length && !pending && !saved && !p) return null;
  const button = 'min-h-11 border border-gold px-4 text-gold disabled:opacity-50';
  return <section className="mb-3 space-y-2" aria-label={label}>
    {saved && <section role="region" aria-label={`Saved ${mode} result`}>{saved.narrative}</section>}
    {!pending && !p?.available && choices.map(item => <button key={item.entry} type="button" className={button}
      disabled={preview.isPending} onClick={() => {
        setSaved(undefined); setSelectedTarget(''); confirm.reset(); preview.mutate(item.entry);
      }}>Preview {mode} {item.label}</button>)}
    {preview.isError && <p role="alert">Could not preview this item.</p>}
    {p && !p.available && <p>{p.reason}</p>}
    {p?.available && <>
      <p>{p.options.join(' ')}</p>
      {targeted&&<label>{mode==='torch attack'?'Torch attack target':'Co-located recipient'}<select aria-label={mode==='torch attack'?'Torch attack target':'Co-located recipient'} value={selectedTarget} onChange={e=>setSelectedTarget(e.target.value)}><option value="">{mode==='torch attack'?'Choose known target':'Choose actual recipient'}</option>{p.targets.filter(t=>!t.unavailable_reason).map(t=><option key={t.id} value={t.id}>{t.label}</option>)}</select></label>}
      <button type="button" className={button} onClick={() => preview.reset()}>Cancel {mode}</button>
    </>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same action.' : 'Action changed. Preview again.'}</p>}
    {(pending || p?.available) && <button type="button" className={button}
      disabled={confirm.isPending||(!pending&&targeted&&!selectedTarget)}
      onClick={() => {
        if (pending) { restored.current = undefined; confirm.mutate(pending); return; }
        if (!p) return;
        const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent, ...(targeted&&{target_id:selectedTarget}) };
        setPending(request);
        try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry still works. */ }
        preview.reset();
        confirm.mutate(request);
      }}>{pending ? 'Retry' : 'Confirm'} {mode}</button>}
  </section>;
}
