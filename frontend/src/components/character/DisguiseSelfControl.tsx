
import { useCallback,useEffect,useRef,useState,type FormEvent } from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {APIError,apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';
import {previewCharacterAction} from '../../api/characters';
import {confirmCharacterAction,readActionReceipt,type PreparedAction} from '../../api/actions';
import type {TurnResponse} from '../../api/types';

const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
interface Scene{actor_id:string;location_id:string|null}
interface Audience{cast_id:string;scene:string;observers:string[];touch_observers:string[]}
interface Body{height_inches:number;arrangement:string}
interface Ruling{scene:string;actual_body:Body;apparent_body:Body;appearance:string;apparent_build:string;gear:{item_id:string;appearance:string}[];observers:string[];touch_observers:string[]}
export function DisguiseSelfControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const spell='disguise-self',title='Disguise Self';
 const client=useQueryClient();
 const key='edda:'+spell+'-observe:'+campaignId+':'+actorId;
 const [pending,setPending]=useState<PreparedAction|null>(()=>{try{return JSON.parse(sessionStorage.getItem(key)??'null') as PreparedAction|null}catch{return null}});
 const restored=useRef(pending?.action_id),sending=useRef(false);
 const [open,setOpen]=useState(!!pending);
 const [observer,setObserver]=useState(actorId);
 const [draft,setDraft]=useState<Ruling|Audience>();
 const [observation,setObservation]=useState('read');
 const observationLabel=observation==='touch'?'physical inspection':'appearance Study';
 const [saved,setSaved]=useState<TurnResponse>();
 const scene=useQuery({queryKey:['campaign',campaignId,spell+'-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),enabled:open,retry:false,gcTime:0});
 const record=useMutation({mutationFn:(d:Ruling|Audience)=>apiFetch<null>(buildCampaignPath(campaignId,'character','cast_id' in d?'disguise-audience':spell),{method:'PUT',body:{actor_id:actorId,ruling:d}}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 const observe=useMutation({mutationFn:()=>previewCharacterAction(campaignId,observation==='read'?{actor_id:observer,kind:'observe-disguise-self'}:observation==='touch'?{actor_id:observer,kind:'touch-disguise-self'}:{actor_id:observer,kind:'ability-check',entry_id:'study-disguise-self'})});
 const clear=useCallback(()=>{setPending(null);restored.current=undefined;try{sessionStorage.removeItem(key)}catch{/* In-memory retry remains. */}},[key]);
 const finish=useCallback((result:TurnResponse)=>{clear();setSaved(result);setOpen(true);void client.invalidateQueries({queryKey:['campaign',campaignId]})},[campaignId,clear,client]);
 useEffect(()=>{if(!pending||restored.current!==pending.action_id)return;let alive=true;void readActionReceipt(campaignId,pending.action_id).then(r=>{if(alive&&restored.current===pending.action_id&&r?.result)finish(r.result)}).catch(()=>{/* Keep the same ID. */});return()=>{alive=false}},[campaignId,pending,finish]);
 const confirm=useMutation({mutationFn:(req:PreparedAction)=>confirmCharacterAction(campaignId,req),onSuccess:finish,onError:err=>{if(err instanceof APIError&&err.status===409&&err.message.includes('refresh'))clear()},onSettled:()=>{sending.current=false}});
 const p=observe.data;
 function review(e:FormEvent<HTMLFormElement>){
  e.preventDefault();if(!scene.data?.location_id||scene.data.actor_id!==actorId)return;
  const form=new FormData(e.currentTarget), get=(k:string)=>String(form.get(k)??'').trim();
  const ids=(k:string)=>get(k).split(',').map(v=>v.trim()).filter(Boolean);
  const gear=get('gear').split('\n').filter(Boolean).map(v=>{const [item_id,...name]=v.split('|');return {item_id:item_id.trim(),appearance:name.join('|').trim()}});
  setDraft({scene:scene.data.location_id,actual_body:{height_inches:Number(get('actual')),arrangement:'two-arms-two-legs'},apparent_body:{height_inches:Number(get('apparent')),arrangement:'two-arms-two-legs'},appearance:get('appearance'),apparent_build:get('build'),gear,observers:ids('observers'),touch_observers:ids('touch')});
  record.reset();
 }
 function reviewAudience(e:FormEvent<HTMLFormElement>){
  e.preventDefault();if(!scene.data?.location_id||scene.data.actor_id!==actorId)return;
  const values=new FormData(e.currentTarget),get=(k:string)=>String(values.get(k)??'').trim(),ids=(k:string)=>get(k).split(',').map(v=>v.trim()).filter(Boolean);
  setDraft({cast_id:get('cast'),scene:scene.data.location_id,observers:ids('observers'),touch_observers:ids('touch')});record.reset();
 }
 return <section className="mt-3 space-y-2" aria-label={title+" controls"}>
 <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>{title} rulings and observation</button>
 {open&&<>
 <details><summary className="min-h-11 cursor-pointer">Authorize witnessed body and apparent gear</summary>
 <p>Witness the actor's actual two-arm, two-leg body; specify a visual appearance at most one foot taller or shorter and owned gear appearances. Confirm the actual spell separately.</p>
 <form className="space-y-2" onSubmit={review}>
 <label>Actual height (inches)<input className={field} name="actual" type="number" min={24} max={96} required/></label>
 <label>Apparent height (inches)<input className={field} name="apparent" type="number" min={1} required/></label>
 <label>Appearance<input className={field} name="appearance" required maxLength={160}/></label>
 <label>Apparent build<select className={field} name="build">{['same','heavier','lighter'].map(v=><option key={v}>{v}</option>)}</select></label>
 <label>Owned gear appearances (item UUID | appearance, one per line)<textarea className={field} name="gear"/></label>
 <label>Authorized visual observer IDs (comma separated)<input className={field} name="observers"/></label>
 <label>Explicitly reachable observer IDs (comma separated)<input className={field} name="touch"/></label>
 <button className={button} type="submit" disabled={!scene.data?.location_id||record.isPending}>Review {title} ruling</button>
 </form>
 </details>
 <details><summary className="min-h-11 cursor-pointer">Update or revoke current observers</summary>
 <p>Refresh only the original live cast's audience in the caster's current scene. An empty list revokes all observers; appearance and time stay unchanged.</p>
 <form className="space-y-2" onSubmit={reviewAudience}>
 <label>Original live cast ID<input className={field} name="cast" required/></label>
 <label>Current visual observer IDs (comma separated)<input className={field} name="observers"/></label>
 <label>Current reachable observer IDs (comma separated)<input className={field} name="touch"/></label>
 <button className={button} type="submit" disabled={!scene.data?.location_id||record.isPending}>Review current disguise audience</button>
 </form>
 </details>
 {draft&&<div><p>{'cast_id' in draft?'Authorize the current audience without casting again.':'Authorize witnessed body and apparent appearance; no actual stat or gear changes.'}</p><button className={button} type="button" disabled={record.isPending} onClick={()=>record.mutate(draft)}>Confirm {title} ruling</button><button className={button} type="button" onClick={()=>setDraft(undefined)}>Cancel {title} ruling</button></div>}
 {record.isSuccess&&<p role="status">{title} ruling recorded.</p>}{record.isError&&<p role="alert">{title} ruling unavailable.</p>}
 <h4>Current bodily appearance</h4>
 <label>Observation mode<select className={field} value={observation} disabled={!!pending} onChange={e=>{setObservation(e.target.value);observe.reset();setSaved(undefined)}}><option value="read">Read only</option><option value="study">Study visible appearance</option><option value="touch">Physical interaction</option></select></label>
 <label>Owned observer ID<input className={field} value={observer} disabled={!!pending} onChange={e=>{setObserver(e.target.value);observe.reset()}}/></label>
 {saved&&<p role="status">{saved.narrative}</p>}
 {!pending&&<><button className={button} type="button" disabled={observe.isPending||!observer} onClick={()=>{setSaved(undefined);confirm.reset();observe.mutate()}}>{observation==='read'?'Read appearance':'Preview '+observationLabel}</button>
 {observe.isError&&<p role="alert">Sensory observation unavailable.</p>}
 {p&&<div role="status"><p>{p.options.join(' ')}</p><p>{p.reason}</p>{p.available&&<button className={button} type="button" onClick={()=>observe.reset()}>Cancel {observationLabel}</button>}</div>}</>}
 {confirm.isError&&<p role="alert">{pending?'Could not confirm delivery. Retry the same observation.':'Action changed. Preview again.'}</p>}
 {(pending||p?.available)&&<button className={button} type="button" disabled={confirm.isPending} onClick={()=>{if(sending.current)return;if(pending){sending.current=true;restored.current=undefined;confirm.mutate(pending);return}if(!p?.available)return;sending.current=true;const req={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent};setPending(req);try{sessionStorage.setItem(key,JSON.stringify(req))}catch{/* In-memory retry remains. */}observe.reset();confirm.mutate(req)}}>{pending?'Retry appearance observation':'Confirm '+observationLabel}</button>}
 </>}
 </section>;
}
