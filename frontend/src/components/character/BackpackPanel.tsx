import {useEffect,useState} from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {getCampaignCharacterInventory,previewCharacterAction} from '../../api/characters';
import {confirmCharacterAction,publishConfirmedAction,readActionReceipt,type PreparedAction} from '../../api/actions';
import {apiFetch,APIError} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';
import type {TurnResponse} from '../../api/types';
import {itemSlug} from './handItems';
interface Bag{ id:string;name:string;contents:string[];weight?:string;volume_milli_cuft:number;unavailable?:string;limits?:string }
interface Gear{ id:string;name:string;quantity:number;weight?:string;volume_milli_cuft:number;unavailable?:string;packed_in?:string }
interface State{bags:Bag[];gear:Gear[]}
const containers=['backpack','bag-of-holding','barrel','basket','bucket','case-map-or-scroll','chest','efficient-quiver','handy-haversack','portable-hole','pouch','sack'];
export function BackpackPanel({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();
 const inventory=useQuery({queryKey:['campaign',campaignId,'inventory'],queryFn:()=>getCampaignCharacterInventory(campaignId)});
 const owned=inventory.data?.some(i=>i.player_character_id===actorId&&i.quantity===1&&containers.includes(itemSlug(i.properties)));
 const key=`edda:backpack:${campaignId}:${actorId}`;
 const [pending,setPending]=useState<PreparedAction|null>(()=>{try{const p=JSON.parse(sessionStorage.getItem(key)??'null') as PreparedAction|null;return p?.intent.actor_id===actorId&&p.intent.kind==='backpack-store'?p:null}catch{return null}});
 const [open,setOpen]=useState(!!pending);
 const [restoreId,setRestoreId]=useState(pending?.action_id);
 const [saved,setSaved]=useState<TurnResponse>();
 const [bagId,setBag]=useState('');
 const [choice,setChoice]=useState<string[]|null>(null);
 const state=useQuery({queryKey:['campaign',campaignId,'backpacks',actorId],queryFn:()=>apiFetch<State>(buildCampaignPath(campaignId,'character','backpacks')+'?actor_id='+encodeURIComponent(actorId)),enabled:open&&!!owned,retry:false});
 const bag=state.data?.bags.find(b=>b.id===bagId)??state.data?.bags[0];
 const selected=choice??bag?.contents??[];
 const preview=useMutation({mutationFn:()=>previewCharacterAction(campaignId,{actor_id:actorId,kind:'backpack-store',entry_id:bag!.id,load:{items:selected,animals:[]}})});
 function clear(){setPending(null);setRestoreId(undefined);try{sessionStorage.removeItem(key)}catch{/* Retry kept in memory */}}
 function finish(result:TurnResponse){clear();setSaved(result);setChoice(null);preview.reset();publishConfirmedAction(campaignId,result,'Confirm container');void client.invalidateQueries({queryKey:['campaign',campaignId]})}
 useEffect(()=>{
  if(!restoreId)return;let live=true;void readActionReceipt(campaignId,restoreId).then(r=>{if(live&&r?.result)finish(r.result)}).catch(()=>{/* Retry same ID */});return()=>{live=false};
  // Recover once per saved ID.
  // eslint-disable-next-line react-hooks/exhaustive-deps
 },[campaignId,restoreId]);
 const confirm=useMutation({mutationFn:(r:PreparedAction)=>confirmCharacterAction(campaignId,r),onSuccess:finish,onError:e=>{if(e instanceof APIError&&e.status===409&&e.message.includes('refresh')){clear();preview.reset()}}});
 if(!owned&&!pending&&!saved)return null;
 const p=preview.data;
 const disabled=!!pending||!!p?.available||preview.isPending;
 return <section className="mb-3 space-y-2" aria-label="Container contents">
  <button type="button" className="min-h-11 text-gold" aria-expanded={open} onClick={()=>setOpen(!open)}>Container contents</button>
  {open&&<>
   {saved&&<p aria-label="Saved container receipt">{saved.narrative}</p>}
   {state.isPending&&!pending&&owned&&<p role="status">Loading container contents…</p>}
   {state.isError&&<p role="alert">Container contents unavailable.</p>}
   {bag&&<div className="space-y-2">
    <label>Choose container<select value={bag.id} disabled={disabled} onChange={e=>{setBag(e.target.value);setChoice(null);preview.reset()}}>{state.data?.bags.map(b=><option key={b.id} value={b.id}>{b.name}</option>)}</select></label>
    <p>Committed contents: {bag.weight??'unknown weight'}, {bag.volume_milli_cuft} thousandths cu. ft.{bag.limits&&` It holds ${bag.limits}.`}</p>
    {bag.unavailable&&<p>{bag.unavailable}</p>}
    <fieldset disabled={disabled} className="space-y-1"><legend>Choose whole contents; remove all to unpack</legend>
     {state.data?.gear.filter(g=>g.id!==bag.id).map(g=>{
      const checked=selected.includes(g.id),reason=g.unavailable||(g.packed_in&&g.packed_in!==bag.id?'Inside another container':undefined);
      return <label key={g.id} className="block min-h-11"><input type="checkbox" checked={checked} disabled={!!reason&&!checked} onChange={()=>{setChoice(checked?selected.filter(id=>id!==g.id):[...selected,g.id]);preview.reset()}} /> {g.quantity} × {g.name}{reason?' · '+reason:` · ${g.weight}, ${g.volume_milli_cuft} thousandths cu. ft.`}</label>
     })}
     {selected.filter(id=>!state.data?.gear.some(g=>g.id===id)).map(id=><label key={id} className="block min-h-11"><input type="checkbox" checked onChange={()=>{setChoice(selected.filter(x=>x!==id));preview.reset()}} /> Missing item; remove before repacking</label>)}
    </fieldset>
    {!disabled&&<button type="button" className="min-h-11 text-gold" onClick={()=>{setSaved(undefined);preview.mutate()}}>Preview contents</button>}
   </div>}
   {p&&!p.available&&<p>{p.reason}</p>}
   {preview.isError&&<p role="alert">Could not prepare this change.</p>}
   {p?.available&&!pending&&<>
    <p>{p.options.join(' ')}</p>
    <button type="button" className="min-h-11 text-gold" onClick={()=>preview.reset()}>Cancel container</button>
    <button type="button" className="min-h-11 text-gold" onClick={()=>{const r={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent};setPending(r);try{sessionStorage.setItem(key,JSON.stringify(r))}catch{/* Retry retained */}preview.reset();confirm.mutate(r)}}>Confirm container</button>
   </>}
   {pending&&<button type="button" disabled={confirm.isPending} className="min-h-11 text-gold" onClick={()=>{setRestoreId(undefined);confirm.mutate(pending)}}>Retry container</button>}
   {confirm.isError&&<p role="alert">{pending?'Delivery uncertain; retry the same action.':'Action changed; preview again.'}</p>}
  </>}
 </section>
}
