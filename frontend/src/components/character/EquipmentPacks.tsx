import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { getCampaignCharacterInventory, previewCharacterAction } from '../../api/characters';
import type { ItemResponse, TurnResponse } from '../../api/types';
import { equipmentChange } from './handItems';
import { SceneFormControl } from './SceneFormControl';

type InventoryProps = { campaignId: string; actorId: string; dying?: boolean };

export function EquipmentPacks(props: InventoryProps) {
  return <>
    <InventoryAction {...props} mode="unpack" />
    <InventoryAction {...props} mode="tool check" />
    <InventoryAction {...props} mode="writing" />
    <InventoryAction {...props} mode="consult" />
    <InventoryAction {...props} mode="equipment" />
    <InventoryAction {...props} mode="lamp" />
    <InventoryAction {...props} mode="berry eat" />
    <InventoryAction {...props} mode="berry give" />
    <InventoryAction {...props} mode="crush summons" />
    <InventoryAction {...props} mode="oil pour" />
    <InventoryAction {...props} mode="oil ignite" />
    <InventoryAction {...props} mode="tinderbox fire" />
    <InventoryAction {...props} mode="ammo store" />
    <InventoryAction {...props} mode="ammo recovery" />
    <InventoryAction {...props} mode="healers kit" />
    <InventoryAction {...props} mode="greater potion" />
  </>;
}

function InventoryAction({ campaignId, actorId, dying, mode }: InventoryProps & { mode: 'unpack' | 'tool check' | 'writing' | 'consult' | 'equipment' | 'lamp' | 'berry eat' | 'berry give' | 'crush summons' | 'oil pour' | 'oil ignite' | 'tinderbox fire' | 'ammo store' | 'ammo recovery' | 'healers kit' | 'greater potion' }) {
  const unpack = mode === 'unpack';
  const targeted = mode === 'berry give' || mode === 'healers kit';
  const targetLabel = mode === 'healers kit' ? 'Helping ally' : 'Co-located recipient';
  const [storage, label, action] = {
    'berry eat':['berry-eat','Eat Goodberry','Eat Goodberry'],
    'crush summons':['crush-summons','Marked sapphires','Crush marked sapphire'],
    'berry give':['berry-give','Give Goodberry','Give Goodberry'],
    'oil pour':['oil-space-pour','Pour ground Oil','Pour ground Oil'],
    'oil ignite':['oil-space-ignite','Light ground Oil','Light ground Oil'],
    'tinderbox fire':['tinderbox-fire','Light known fire','Light known fire'],
    'ammo store': ['ammo-store', 'Ammunition stores', 'Store ammunition'],
    'ammo recovery': ['ammo-recover', 'Battlefield ammunition', 'Recover ammunition'],
    'healers kit':['healers-kit','Healer’s Kit','Use Healer’s Kit'],
    'greater potion':['greater-potion','Greater Potion of Healing','Drink Greater Potion of Healing'],
    unpack: ['pack', 'Equipment packs', 'Unpack equipment'],
    writing: ['writing', 'Writing supplies', 'Write on parchment'],
    equipment: ['armor', 'Armor, weapons and foci', 'Change equipment'],
    lamp: ['lamp', 'Lamp fuel', 'Lamp fuel'],
    consult: ['consult', 'Book checks', 'Consult book'],
    'tool check': ['tool', 'Tool checks', 'Roll tool check'],
  }[mode];
  const client = useQueryClient();
  const inventory = useQuery({ queryKey: ['campaign', campaignId, 'inventory'], queryFn: () => getCampaignCharacterInventory(campaignId) });
  const owned = inventory.data?.filter(item => item.player_character_id === actorId) ?? [];
  const choices = mode === 'ammo recovery' ? (owned.some(item => typeof item.properties.srd521_ammo_encounter === 'string') ? [{ entry: '', label: 'from last battlefield (one minute)' }] : []) : owned.flatMap(item => {
    if (mode === 'ammo store') {
      const slug = itemSlug(item);
      if (!slug || !['arrows', 'bolts', 'bullets-firearm', 'bullets-sling', 'needles'].includes(slug)) return [];
      if (slug !== 'arrows' && slug !== 'bolts' && item.properties.srd521_ammunition_unit !== 'piece') return [];
      if (typeof item.properties.srd521_ammo_store === 'string') return [{ entry: item.id + ':remove', label: 'Remove ' + item.name + ' from store' }];
      return owned.filter(store => store.quantity === 1 && itemSlug(store) === (slug === 'arrows' ? 'quiver' : slug === 'bolts' ? 'case-crossbow-bolt' : 'pouch')).map(store => ({ entry: item.id + ':' + store.id, label: item.name + ' into ' + store.name }));
    }
    if (mode === 'greater potion') {
      // Only a candidate for preview. The server verifies the actual signed
      // purchase receipt, access, current HP, and encounter state.
      return item.properties.srd521_item === 'srd-5.2.1:content/items/potion-of-healing/variant/greater' &&
        item.properties.srd521_id === undefined && item.name === 'Potion of Healing (greater)' &&
        item.item_type === 'consumable' && item.rarity === 'uncommon' && item.quantity === 1 && !item.equipped
        ? [{ entry: item.id + ':drink-greater-potion', label: item.name }] : [];
    }
    if (mode === 'healers kit') {
      const p = item.properties;
      const known = p.srd521_item === 'srd-5.2.1:content/items/healers-kit/variant/standard' && p.srd521_id === undefined ||
        p.srd521_id === 'healers-kit' && p.srd521_item === undefined;
      return dying && known && item.item_type === 'misc' && item.rarity === 'common' && item.quantity === 1 && p.srd521_healers_kit_uses !== 0
        ? [{ entry: item.id + ':healers-kit', label: item.name }] : [];
    }
    if (mode === 'crush summons') return item.can_crush_summons ? [{entry:item.id+':crush-summons',label:item.name}] : [];
    if(mode==='tinderbox fire')return item.quantity>0&&(item.properties.srd521_id==='tinderbox'||item.properties.srd521_item==='srd-5.2.1:content/items/tinderbox/variant/standard')?[{entry:item.id+':tinderbox-fire',label:item.name}]:[];
    if(mode==='oil pour'||mode==='oil ignite'){
      const slug=mode==='oil pour'?'oil':'tinderbox';
      return item.quantity>0&&(item.properties.srd521_id===slug||item.properties.srd521_item==='srd-5.2.1:content/items/'+slug+'/variant/standard')?[{entry:item.id+(mode==='oil pour'?':oil-space-pour':':oil-space-ignite'),label:item.name}]:[];
    }
    if (mode === 'lamp') {
      const props = item.properties;
      const fuel = ['lamp', 'lantern-hooded', 'lantern-bullseye', 'candle', 'torch'].find(id => props.srd521_id === id || props.srd521_item === 'srd-5.2.1:content/items/' + id + '/variant/standard');
      if (!fuel || item.quantity < 1) return [];
      // One Candle or Torch comes off its stack when it is lit.
      if (item.quantity > 1) return fuel === 'candle' || fuel === 'torch' ? [{ entry: item.id + ':lamp-ignite', label: 'ignite ' + item.name }] : [];
      const ops = fuel === 'lantern-hooded' ? ['ignite', 'extinguish', 'lower', 'raise'] : ['ignite', 'extinguish'];
      return ops.map(op => ({ entry: item.id + ':lamp-' + op, label: op + ' ' + item.name }));
    }
    if(mode==='berry eat'||mode==='berry give')return String(item.properties.srd521_id)==='goodberry'&&item.quantity===1?[{entry:item.id+(mode==='berry eat'?':eat':':give'),label:item.name+' ('+item.id.slice(0,8)+')'}]:[];
    if (mode === 'writing') return item.can_write ? (item.quantity >= 10 ? [1, 10] : [1]).map(n => ({
      entry: item.id + ':write-' + n, label: item.name + ' — ' + n + (n === 1 ? ' sheet' : ' sheets'),
    })) : [];
    if (mode === 'equipment') return item.can_change_armor ? [{ entry: item.id, label: equipmentChange(item) }] : [];
    if (mode === 'consult') return item.can_consult ? [{ entry: item.id + ':consult', label: item.name }] : [];
    if (unpack) return item.can_unpack ? [{ entry: item.id + ':unpack', label: item.name }] : [];
    return item.tool_tasks?.map((task, index) => ({ entry: item.id + ':utilize-' + (index + 1), label: item.name + ' — ' + task })) ?? [];
  });
  const key = `edda:${storage}:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const [selectedTarget,setSelectedTarget]=useState('');
  const [saved, setSaved] = useState<TurnResponse>();
  const preview = useMutation({ mutationFn: (entry: string) => previewCharacterAction(campaignId, { actor_id: actorId, kind: mode === 'healers kit' ? 'ally-aid' : mode === 'ammo store' ? 'ammo-store' : mode === 'ammo recovery' ? 'ammo-recover' : mode === 'equipment' ? (inventory.data?.find(i => i.id === entry)?.equipped ? 'equipment-remove' : 'equipment-equip') : 'item-use', entry_id: entry }) });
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
      }}>{mode === 'equipment' ? item.label : `Preview ${mode} ${item.label}`}</button>)}
    {preview.isError && <p role="alert">Could not preview this item.</p>}
    {p && !p.available && <p>{p.reason}</p>}
    {p?.scene_form && !pending && <SceneFormControl key={p.scene_form.revision} campaignId={campaignId} form={p.scene_form} onSaved={() => preview.mutate(p.intent.entry_id ?? '')} />}
    {p?.available && <>
      <p>{p.options.join(' ')}</p>
      {targeted&&<label>{targetLabel}<select aria-label={targetLabel} value={selectedTarget} onChange={e=>setSelectedTarget(e.target.value)}><option value="">Choose actual recipient</option>{p.targets.filter(t=>!t.unavailable_reason).map(t=><option key={t.id} value={t.id}>{t.label}</option>)}</select></label>}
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

function itemSlug(item: ItemResponse) {
  const p = item.properties;
  if (typeof p.srd521_id === 'string' && p.srd521_item === undefined) return p.srd521_id.split('/').at(-1);
  if (typeof p.srd521_item === 'string') {
    if (p.srd521_item.includes('/ammunition/') && p.srd521_ammunition_unit !== 'piece') return undefined;
    return p.srd521_item.split('/').at(-1);
  }
}
