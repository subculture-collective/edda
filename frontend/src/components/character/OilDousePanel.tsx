import {useEffect,useState} from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {confirmCharacterAction,publishConfirmedAction,readActionReceipt,type PreparedAction} from '../../api/actions';
import {getCampaignCharacterInventory,previewCharacterAction} from '../../api/characters';
import {APIError} from '../../api/client';
import type {TurnResponse} from '../../api/types';
const oilIdentity='srd-5.2.1:content/items/oil/variant/standard';
export function OilDousePanel({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();
 const inventory=useQuery({queryKey:['campaign',campaignId,'inventory'],queryFn:()=>getCampaignCharacterInventory(campaignId)});
 const oils=(inventory.data??[]).filter(i=>i.player_character_id===actorId&&i.quantity>0&&(i.item_type==='misc'||i.item_type==='consumable')&&(i.properties.srd521_item===oilIdentity||i.properties.srd521_id==='oil'));
 const key=`edda:oil-douse:${campaignId}:${actorId}`;
 const [pending,setPending]=useState<PreparedAction|null>(()=>{try{const p=JSON.parse(sessionStorage.getItem(key)??'null') as PreparedAction|null;return p?.intent.actor_id===actorId&&p.intent.kind==='oil-douse'?p:null}catch{return null}});
 const [restoreId,setRestoreId]=useState(pending?.action_id);
 const [saved,setSaved]=useState<TurnResponse>();
 const [target,setTarget]=useState('');
 const preview=useMutation({mutationFn:(id:string)=>previewCharacterAction(campaignId,{actor_id:actorId,kind:'oil-douse',entry_id:id})});
 function clear(){setPending(null);setRestoreId(undefined);try{sessionStorage.removeItem(key)}catch{/* retry retained */}}
 function finish(r:TurnResponse){clear();setSaved(r);setTarget('');preview.reset();publishConfirmedAction(campaignId,r,'Confirm Oil dousing');void client.invalidateQueries({queryKey:['campaign',campaignId]})}
 useEffect(()=>{if(!restoreId)return;let live=true;void readActionReceipt(campaignId,restoreId).then(r=>{if(live&&r?.result)finish(r.result)}).catch(()=>{/* retry same ID */});return()=>{live=false};
 // Recover once per saved action.
 // eslint-disable-next-line react-hooks/exhaustive-deps
 },[campaignId,restoreId]);
 const confirm=useMutation({mutationFn:(r:PreparedAction)=>confirmCharacterAction(campaignId,r),onSuccess:finish,onError:e=>{if(e instanceof APIError&&e.status===409&&e.message.includes('refresh')){clear();setTarget('');preview.reset()}}});
 if(!oils.length&&!pending&&!saved)return null;
 const p=preview.data;
 return <section className="mb-3 space-y-2" aria-label="Oil dousing">
  {saved&&<p aria-label="Saved Oil receipt">{saved.narrative}</p>}
  {!pending&&!p?.available&&oils.map(i=><button className="min-h-11 text-gold" type="button" key={i.id} disabled={preview.isPending} onClick={()=>{setSaved(undefined);setTarget('');preview.mutate(i.id)}}>Preview throw {i.name} ({i.quantity})</button>)}
  {p&&!p.available&&<p>{p.reason}</p>}
  {preview.isError&&<p role="alert">Could not prepare Oil dousing.</p>}
  {!pending&&p?.available&&<>
   <p>{p.options.join(' ')}</p>
   <label className="block">Oil target<select value={target} onChange={e=>setTarget(e.target.value)}><option value="">Choose known creature or agreed object</option>{p.targets.map(t=><option key={t.id} value={t.id} disabled={!!t.unavailable_reason}>{t.label}</option>)}</select></label>
   <button type="button" className="min-h-11 text-gold" onClick={()=>{setTarget('');preview.reset()}}>Cancel Oil</button>
   <button type="button" className="min-h-11 text-gold" disabled={!target} onClick={()=>{const r={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent,target_id:target};setPending(r);try{sessionStorage.setItem(key,JSON.stringify(r))}catch{/* repair retained */}preview.reset();confirm.mutate(r)}}>Confirm Oil</button>
  </>}
  {pending&&<button type="button" className="min-h-11 text-gold" disabled={confirm.isPending} onClick={()=>{setRestoreId(undefined);confirm.mutate(pending)}}>Retry Oil</button>}
  {confirm.isError&&<p role="alert">{pending?'Delivery uncertain; retry the same Oil action.':'Action changed. Preview again.'}</p>}
 </section>
}
