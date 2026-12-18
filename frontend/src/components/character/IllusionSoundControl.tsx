
import { useCallback, useEffect, useRef, useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError, apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';
import { confirmCharacterAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { TurnResponse } from '../../api/types';

const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
type Declaration={scene:string;point:string;sound:string;volume:string;distance_feet:number;clear_path:boolean;pattern:string;offsets:number[];observers:string[];image?:{object:string;dimensions_feet:number[];touch_observers:string[]}};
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
 const [mode,setMode]=useState('sound');
 const [observation,setObservation]=useState('sound');
 const observationLabel=observation==='image'?'image Study':observation==='touch'?'image interaction':'sound Study';
 const scene=useQuery({queryKey:['campaign',campaignId,'sound-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),enabled:open,retry:false,gcTime:0});
 const record=useMutation({mutationFn:(d:Declaration)=>apiFetch<null>(buildCampaignPath(campaignId,'character','minor-illusion'),{method:'PUT',body:{actor_id:actorId,ruling:d}}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 function review(event:FormEvent<HTMLFormElement>){
  event.preventDefault();
  if(!scene.data?.location_id||scene.data.actor_id!==actorId)return;
  const data=new FormData(event.currentTarget);
  const read=(k:string)=>String(data.get(k)??'').trim();
  const offsets=mode==='sound'&&pattern==='discrete'?read('offsets').split(',').map(v=>Number(v.trim())):[];
  setDraft({scene:scene.data.location_id,point:read('point'),sound:mode==='sound'?read('sound'):'',volume:mode==='sound'?read('volume'):'',distance_feet:Number(read('distance')),clear_path:data.get('path')==='on',pattern:mode==='sound'?pattern:'',offsets,observers:read('observers').split(',').map(v=>v.trim()).filter(Boolean),...(mode==='image'?{image:{object:read('object'),dimensions_feet:['x','y','z'].map(k=>Number(read(k))),touch_observers:read('touch').split(',').map(v=>v.trim()).filter(Boolean)}}:{})});
  record.reset();
 }
 const preview=useMutation({mutationFn:()=>previewCharacterAction(campaignId,observation==='touch'?{actor_id:observer,kind:'interact-visible-object'}:{actor_id:observer,kind:'ability-check',entry_id:observation==='image'?'study-visible-object':'study-audible-sound'})});
 const clear=useCallback(()=>{setPending(null);restored.current=undefined;try{sessionStorage.removeItem(key)}catch{/* In-memory retry remains. */}},[key]);
 const finish=useCallback((result:TurnResponse)=>{clear();setSaved(result);setOpen(true);void client.invalidateQueries({queryKey:['campaign',campaignId]})},[campaignId,clear,client]);
 useEffect(()=>{if(!pending||restored.current!==pending.action_id)return;let active=true;void readActionReceipt(campaignId,pending.action_id).then(receipt=>{if(active&&restored.current===pending.action_id&&receipt?.result)finish(receipt.result)}).catch(()=>{/* Keep the same action ID. */});return()=>{active=false}},[campaignId,pending,finish]);
 const confirm=useMutation({mutationFn:(req:PreparedAction)=>confirmCharacterAction(campaignId,req),onSuccess:finish,onError:err=>{if(err instanceof APIError&&err.status===409&&err.message.includes('refresh'))clear()},onSettled:()=>{sending.current=false}});
 const p=preview.data;
 return <section className="mt-3 space-y-2" aria-label="Illusory sound controls">
 <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>Sound rulings and Study</button>
 {open&&<>
 <details><summary className="min-h-11 cursor-pointer">Authorize a Minor Illusion sound or image</summary>
 <p>Record a known point, one sound or static object image, and authorized observers. This ruling does not cast the spell. Use the matching Sorcerer cantrip option afterward.</p>
 <form onSubmit={review} className="space-y-2">
 <label>Illusion mode<select className={field} value={mode} onChange={e=>setMode(e.target.value)}><option value="sound">Sound</option><option value="image">Object image</option></select></label>
 <label>Point<input className={field} name="point" required maxLength={160}/></label>
 {mode==='sound'&&<><label>Sound description<input className={field} name="sound" required maxLength={160}/></label>
 <label>Volume<select className={field} name="volume">{['whisper','quiet','normal','loud','scream'].map(v=><option key={v}>{v}</option>)}</select></label></>}
 <label>Distance from caster (feet)<input className={field} name="distance" type="number" min={0} max={30} required/></label>
 <label className="block"><input type="checkbox" name="path" required/>Clear path to the chosen point</label>
 {mode==='sound'&&<><label>Sound pattern<select className={field} value={pattern} onChange={e=>setPattern(e.target.value)}><option value="continuous">Continuous</option><option value="discrete">Discrete</option></select></label>
 {pattern==='discrete'&&<label>Sound offsets (seconds 0–59, comma separated)<input className={field} name="offsets" required/></label>}</>}
 {mode==='image'&&<>
 <label>Static object<select className={field} name="object">{['chest','chair','crate','barrel','table','statue','book','boulder','door','box'].map(v=><option key={v}>{v}</option>)}</select></label>
 {['x','y','z'].map(k=><label key={k}>Image dimension {k} (feet)<input className={field} name={k} type="number" min={1} max={5} required/></label>)}
 <label>Explicitly reachable observer IDs (comma separated)<input className={field} name="touch"/></label>
 </>}
 <label>{mode==='image'?'Visible owned observer IDs (comma separated)':'Audible owned observer IDs (comma separated)'}<input className={field} name="observers" required/></label>
 <button type="submit" className={button} disabled={!scene.data?.location_id||record.isPending}>Review {mode} ruling</button>
 </form>
 {draft&&<div><p>Authorize the {draft.image?draft.image.object+' image':draft.volume+' '+draft.pattern+' sound'} at {draft.point}, {draft.distance_feet} feet, for {draft.observers.length} declared observer(s).</p><button type="button" className={button} disabled={record.isPending} onClick={()=>record.mutate(draft)}>Confirm {draft.image?'image':'sound'} ruling</button><button type="button" className={button} onClick={()=>setDraft(undefined)}>Cancel {draft.image?'image':'sound'} ruling</button></div>}
 {record.isSuccess&&<p role="status">Sound ruling recorded.</p>}{record.isError&&<p role="alert">Sound ruling unavailable. Refresh its scene and observers.</p>}
 </details>
 <h4>Study or interact with an observed illusion</h4>
 <label>Observation choice<select className={field} value={observation} disabled={!!pending} onChange={e=>{setObservation(e.target.value);preview.reset();setSaved(undefined)}}><option value="sound">Study audible sound</option><option value="image">Study visible object</option><option value="touch">Physically interact with visible object</option></select></label>
 <p>Use the current owned character or another owned observer in this scene. Study uses Intelligence (Investigation); an explicitly reachable object interaction requires no roll. Neither is a spell cast.</p>
 <label>Study observer ID<input className={field} value={observer} disabled={!!pending} onChange={e=>{setObserver(e.target.value);preview.reset();setSaved(undefined)}}/></label>
 {saved&&<p role="status">{saved.narrative}</p>}
 {!pending&&<><button type="button" className={button} disabled={preview.isPending||!observer} onClick={()=>{setSaved(undefined);confirm.reset();preview.mutate()}}>Preview {observationLabel}</button>{preview.isError&&<p role="alert">Could not preview the selected observation.</p>}
 {p&&<div><p>{p.options.join(' ')} {p.reason}</p><button type="button" className={button} onClick={()=>preview.reset()}>Cancel {observationLabel}</button></div>}</>}
 {confirm.isError&&<p role="alert">{pending?'Could not confirm delivery. Retry the same observation.':'Action changed. Preview again.'}</p>}
 {(pending||p?.available)&&<button type="button" className={button} disabled={confirm.isPending} onClick={()=>{if(sending.current)return;if(pending){sending.current=true;restored.current=undefined;confirm.mutate(pending);return}if(!p?.available)return;sending.current=true;const req={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent};setPending(req);try{sessionStorage.setItem(key,JSON.stringify(req))}catch{/* In-memory retry remains. */}preview.reset();confirm.mutate(req)}}>{pending?'Retry '+observationLabel:'Confirm '+observationLabel}</button>}
 </>}
 </section>;
}
