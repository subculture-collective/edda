
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError, apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';
import { confirmCharacterAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { TurnResponse } from '../../api/types';

const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
type Declaration={scene:string;point:string;sound:string;volume:string;distance_feet:number;clear_path:boolean;pattern:string;offsets:number[];observers:string[]};
interface Scene{actor_id:string;location_id:string|null}

export function IllusionSoundControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();
 const key='edda:study-sound:'+campaignId+':'+actorId;
 const [pending,setPending]=useState<PreparedAction|null>(()=>{try{return JSON.parse(sessionStorage.getItem(key)??'null') as PreparedAction|null}catch{return null}});
 const restored=useRef(pending?.action_id);
 const sending=useRef(false);
 const [open,setOpen]=useState(!!pending);
 const [observer,setObserver]=useState(actorId);
 const [saved,setSaved]=useState<TurnResponse>();
 const [draft,setDraft]=useState<Declaration>();
 const [pattern,setPattern]=useState('continuous');
 const scene=useQuery({queryKey:['campaign',campaignId,'sound-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),enabled:open,retry:false,gcTime:0});
 const record=useMutation({mutationFn:(d:Declaration)=>apiFetch<null>(buildCampaignPath(campaignId,'character','minor-illusion'),{method:'PUT',body:{actor_id:actorId,ruling:d}}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 function review(event:FormEvent<HTMLFormElement>){
  event.preventDefault();
  if(!scene.data?.location_id||scene.data.actor_id!==actorId)return;
  const data=new FormData(event.currentTarget);
  const read=(k:string)=>String(data.get(k)??'').trim();
  const offsets=pattern==='discrete'?read('offsets').split(',').map(v=>Number(v.trim())):[];
  setDraft({scene:scene.data.location_id,point:read('point'),sound:read('sound'),volume:read('volume'),distance_feet:Number(read('distance')),clear_path:data.get('path')==='on',pattern,offsets,observers:read('observers').split(',').map(v=>v.trim()).filter(Boolean)});
  record.reset();
 }
 const preview=useMutation({mutationFn:()=>previewCharacterAction(campaignId,{actor_id:observer,kind:'ability-check',entry_id:'study-audible-sound'})});
 const clear=useCallback(()=>{setPending(null);restored.current=undefined;try{sessionStorage.removeItem(key)}catch{/* In-memory retry remains. */}},[key]);
 const finish=useCallback((result:TurnResponse)=>{clear();setSaved(result);setOpen(true);void client.invalidateQueries({queryKey:['campaign',campaignId]})},[campaignId,clear,client]);
 useEffect(()=>{if(!pending||restored.current!==pending.action_id)return;let active=true;void readActionReceipt(campaignId,pending.action_id).then(receipt=>{if(active&&restored.current===pending.action_id&&receipt?.result)finish(receipt.result)}).catch(()=>{/* Keep the same action ID. */});return()=>{active=false}},[campaignId,pending,finish]);
 const confirm=useMutation({mutationFn:(req:PreparedAction)=>confirmCharacterAction(campaignId,req),onSuccess:finish,onError:err=>{if(err instanceof APIError&&err.status===409&&err.message.includes('refresh'))clear()},onSettled:()=>{sending.current=false}});
 const p=preview.data;
 return <section className="mt-3 space-y-2" aria-label="Illusory sound controls">
 <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>Sound rulings and Study</button>
 {open&&<>
 <details><summary className="min-h-11 cursor-pointer">Authorize a Minor Illusion sound</summary>
 <p>Record a known point, sound and current audible observers. This ruling does not cast the spell. Use the Sorcerer's Minor Illusion sound action afterward.</p>
 <form onSubmit={review} className="space-y-2">
 <label>Point<input className={field} name="point" required maxLength={160}/></label>
 <label>Sound description<input className={field} name="sound" required maxLength={160}/></label>
 <label>Volume<select className={field} name="volume">{['whisper','quiet','normal','loud','scream'].map(v=><option key={v}>{v}</option>)}</select></label>
 <label>Distance from caster (feet)<input className={field} name="distance" type="number" min={0} max={30} required/></label>
 <label className="block"><input type="checkbox" name="path" required/>Clear path to the chosen point</label>
 <label>Sound pattern<select className={field} value={pattern} onChange={e=>setPattern(e.target.value)}><option value="continuous">Continuous</option><option value="discrete">Discrete</option></select></label>
 {pattern==='discrete'&&<label>Sound offsets (seconds 0–59, comma separated)<input className={field} name="offsets" required/></label>}
 <label>Audible owned observer IDs (comma separated)<input className={field} name="observers" required/></label>
 <button type="submit" className={button} disabled={!scene.data?.location_id||record.isPending}>Review sound ruling</button>
 </form>
 {draft&&<div><p>Authorize the {draft.volume} {draft.pattern} sound at {draft.point}, {draft.distance_feet} feet, for {draft.observers.length} declared observer(s).</p><button type="button" className={button} disabled={record.isPending} onClick={()=>record.mutate(draft)}>Confirm sound ruling</button><button type="button" className={button} onClick={()=>setDraft(undefined)}>Cancel sound ruling</button></div>}
 {record.isSuccess&&<p role="status">Sound ruling recorded.</p>}{record.isError&&<p role="alert">Sound ruling unavailable. Refresh its scene and observers.</p>}
 </details>
 <h4>Study an audible sound</h4>
 <p>Use the current owned character or another owned observer in this scene. This is an ordinary Intelligence (Investigation) Study action, not a spell cast.</p>
 <label>Study observer ID<input className={field} value={observer} disabled={!!pending} onChange={e=>{setObserver(e.target.value);preview.reset();setSaved(undefined)}}/></label>
 {saved&&<p role="status">{saved.narrative}</p>}
 {!pending&&<><button type="button" className={button} disabled={preview.isPending||!observer} onClick={()=>{setSaved(undefined);confirm.reset();preview.mutate()}}>Preview sound Study</button>{preview.isError&&<p role="alert">Could not preview sound Study.</p>}
 {p&&<div><p>{p.options.join(' ')} {p.reason}</p><button type="button" className={button} onClick={()=>preview.reset()}>Cancel sound Study</button></div>}</>}
 {confirm.isError&&<p role="alert">{pending?'Could not confirm delivery. Retry the same sound Study.':'Action changed. Preview again.'}</p>}
 {(pending||p?.available)&&<button type="button" className={button} disabled={confirm.isPending} onClick={()=>{if(sending.current)return;if(pending){sending.current=true;restored.current=undefined;confirm.mutate(pending);return}if(!p?.available)return;sending.current=true;const req={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent};setPending(req);try{sessionStorage.setItem(key,JSON.stringify(req))}catch{/* In-memory retry remains. */}preview.reset();confirm.mutate(req)}}>{pending?'Retry sound Study':'Confirm sound Study'}</button>}
 </>}
 </section>;
}
