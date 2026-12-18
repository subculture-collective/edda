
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
interface Ruling{scene:string;point:string;distance_feet:number;clear_path:boolean;visible:boolean;kind:string;dimensions_feet:number[];appearance:string;sound:string;smell:string;temperature:string;observers:string[];touch_observers?:string[];spell?:string}
interface MoveRuling{cast_id:string;from_action_id:string;prior_point:string;current_distance_feet?:number;destination:Ruling}

export function MajorImageControl({campaignId,actorId,source='major'}:{campaignId:string;actorId:string;source?:'major'|'silent'}){
 const silent=source==='silent',spell=silent?'silent-image':'major-image',title=silent?'Silent Image':'Major Image',range=silent?60:120,cube=silent?15:20;
 const client=useQueryClient();
 const key='edda:'+spell+'-observe:'+campaignId+':'+actorId;
 const [pending,setPending]=useState<PreparedAction|null>(()=>{try{return JSON.parse(sessionStorage.getItem(key)??'null') as PreparedAction|null}catch{return null}});
 const restored=useRef(pending?.action_id),sending=useRef(false);
 const [open,setOpen]=useState(!!pending);
 const [observer,setObserver]=useState(actorId);
 const [draft,setDraft]=useState<Ruling|MoveRuling>();
 const [mode,setMode]=useState('initial');
 const [observation,setObservation]=useState('read');
 const observationLabel=observation==='touch'?'depiction interaction':'depiction Study';
 const [saved,setSaved]=useState<TurnResponse>();
 const scene=useQuery({queryKey:['campaign',campaignId,spell+'-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),enabled:open,retry:false,gcTime:0});
 const record=useMutation({mutationFn:(d:Ruling|MoveRuling)=>apiFetch<null>(buildCampaignPath(campaignId,'character','destination' in d?spell+'-move':spell),{method:'PUT',body:{actor_id:actorId,ruling:d}}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 const observe=useMutation({mutationFn:()=>previewCharacterAction(campaignId,observation==='read'?{actor_id:observer,kind:silent?'observe-silent-depiction':'observe-scene-image'}:observation==='touch'?{actor_id:observer,kind:silent?'interact-silent-depiction':'interact-scene-depiction'}:{actor_id:observer,kind:'ability-check',entry_id:silent?'study-silent-depiction':'study-scene-depiction'})});
 const clear=useCallback(()=>{setPending(null);restored.current=undefined;try{sessionStorage.removeItem(key)}catch{/* In-memory retry remains. */}},[key]);
 const finish=useCallback((result:TurnResponse)=>{clear();setSaved(result);setOpen(true);void client.invalidateQueries({queryKey:['campaign',campaignId]})},[campaignId,clear,client]);
 useEffect(()=>{if(!pending||restored.current!==pending.action_id)return;let alive=true;void readActionReceipt(campaignId,pending.action_id).then(r=>{if(alive&&restored.current===pending.action_id&&r?.result)finish(r.result)}).catch(()=>{/* Keep the same ID. */});return()=>{alive=false}},[campaignId,pending,finish]);
 const confirm=useMutation({mutationFn:(req:PreparedAction)=>confirmCharacterAction(campaignId,req),onSuccess:finish,onError:err=>{if(err instanceof APIError&&err.status===409&&err.message.includes('refresh'))clear()},onSettled:()=>{sending.current=false}});
 const p=observe.data;
 function review(e:FormEvent<HTMLFormElement>){
  e.preventDefault();if(!scene.data?.location_id||scene.data.actor_id!==actorId)return;
  const form=new FormData(e.currentTarget), get=(k:string)=>String(form.get(k)??'').trim();
  const touch=get('touch').split(',').map(v=>v.trim()).filter(Boolean);
  const destination:Ruling={scene:scene.data.location_id,point:get('point'),distance_feet:Number(get('distance')),clear_path:form.get('clear')==='on',visible:form.get('visible')==='on',kind:get('kind'),dimensions_feet:['x','y','z'].map(k=>Number(get(k))),appearance:get('appearance'),sound:silent?'':get('sound'),smell:silent?'':get('smell'),temperature:silent?'':get('temperature'),...(silent?{spell}:{}),observers:get('observers').split(',').map(v=>v.trim()).filter(Boolean),...(touch.length>0?{touch_observers:touch}:{})};
  setDraft(mode==='move'?{cast_id:get('cast'),from_action_id:get('from'),prior_point:get('prior'),...(!silent?{current_distance_feet:Number(get('current'))}:{}),destination}:destination);
  record.reset();
 }
 return <section className="mt-3 space-y-2" aria-label={title+" controls"}>
 <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>{title} rulings and observation</button>
 {open&&<>
 <details><summary className="min-h-11 cursor-pointer">Authorize a {title} depiction</summary>
 <p>{silent?'Describe a visual-only depiction within 60 feet. Initial placement needs a clear-path point; the existing image can move to an explicitly ruled destination in range.':'Describe a nonharmful depiction within 120 feet. Initial placement needs a visible clear-path point; an existing image may move only from and to explicit points within range.'} Confirm the actual spell action separately.</p>
 <form className="space-y-2" onSubmit={review}>
 <label>Depiction ruling mode<select className={field} value={mode} onChange={e=>setMode(e.target.value)}><option value="initial">Initial placement</option><option value="move">Move live depiction</option></select></label>
 {mode==='move'&&<>
 <label>Original cast ID<input className={field} name="cast" required/></label>
 <label>Latest committed action ID<input className={field} name="from" required/></label>
 <label>Current image point<input className={field} name="prior" required/></label>
 {!silent&&<label>Current distance from image (feet)<input className={field} name="current" type="number" min={0} max={120} required/></label>}
 </>}
 <label>Image point<input className={field} name="point" required maxLength={160}/></label>
 <label>Distance from caster (feet)<input className={field} name="distance" type="number" min={0} max={range} required/></label>
 <label className="block"><input type="checkbox" name="clear" required={mode==='initial'}/>Clear path</label>
 <label className="block"><input type="checkbox" name="visible" required={mode==='initial'&&!silent}/>Caster can see the point</label>
 <label>Depiction kind<select className={field} name="kind">{['object','creature','phenomenon'].map(v=><option key={v}>{v}</option>)}</select></label>
 {['x','y','z'].map(k=><label key={k}>Depiction dimension {k} (feet)<input className={field} name={k} type="number" min={1} max={cube} required/></label>)}
 <label>Appearance<input className={field} name="appearance" required maxLength={160}/></label>
 {!silent&&<><label>Sound (or none)<input className={field} name="sound" required maxLength={160}/></label>
 <label>Smell (or none)<input className={field} name="smell" required maxLength={160}/></label>
 <label>Apparent nonharmful temperature<select className={field} name="temperature">{['cold','cool','neutral','warm','hot'].map(v=><option key={v}>{v}</option>)}</select></label></>}
 <label>{silent?'Authorized visual observer IDs (comma separated)':'Authorized sensory observer IDs (comma separated)'}<input className={field} name="observers" required/></label>
 <label>Explicitly reachable observer IDs (comma separated)<input className={field} name="touch"/></label>
 <button className={button} type="submit" disabled={!scene.data?.location_id||record.isPending}>Review {title} ruling</button>
 </form>
 {draft&&<div><p>Authorize {'destination' in draft?'movement to '+draft.destination.point:'depiction at '+draft.point}, no physical effects.</p><button className={button} type="button" disabled={record.isPending} onClick={()=>record.mutate(draft)}>Confirm {title} ruling</button><button className={button} type="button" onClick={()=>setDraft(undefined)}>Cancel {title} ruling</button></div>}
 {record.isSuccess&&<p role="status">{title} ruling recorded.</p>}{record.isError&&<p role="alert">{title} ruling unavailable.</p>}
 </details>
 <h4>Current sensory observation</h4>
 <label>Observation mode<select className={field} value={observation} disabled={!!pending} onChange={e=>{setObservation(e.target.value);observe.reset();setSaved(undefined)}}><option value="read">Read only</option><option value="study">Study visible depiction</option><option value="touch">Physical interaction</option></select></label>
 <label>Owned observer ID<input className={field} value={observer} disabled={!!pending} onChange={e=>{setObserver(e.target.value);observe.reset()}}/></label>
 {saved&&<p role="status">{saved.narrative}</p>}
 {!pending&&<><button className={button} type="button" disabled={observe.isPending||!observer} onClick={()=>{setSaved(undefined);confirm.reset();observe.mutate()}}>{observation==='read'?'Read scene depiction':'Preview '+observationLabel}</button>
 {observe.isError&&<p role="alert">Sensory observation unavailable.</p>}
 {p&&<div role="status"><p>{p.options.join(' ')}</p><p>{p.reason}</p>{p.available&&<button className={button} type="button" onClick={()=>observe.reset()}>Cancel {observationLabel}</button>}</div>}</>}
 {confirm.isError&&<p role="alert">{pending?'Could not confirm delivery. Retry the same observation.':'Action changed. Preview again.'}</p>}
 {(pending||p?.available)&&<button className={button} type="button" disabled={confirm.isPending} onClick={()=>{if(sending.current)return;if(pending){sending.current=true;restored.current=undefined;confirm.mutate(pending);return}if(!p?.available)return;sending.current=true;const req={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent};setPending(req);try{sessionStorage.setItem(key,JSON.stringify(req))}catch{/* In-memory retry remains. */}observe.reset();confirm.mutate(req)}}>{pending?'Retry depiction observation':'Confirm '+observationLabel}</button>}
 </>}
 </section>;
}
