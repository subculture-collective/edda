
import { useCallback,useEffect,useRef,useState } from 'react';
import {useMutation,useQueryClient} from '@tanstack/react-query';
import {APIError,apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';
import {previewCharacterAction} from '../../api/characters';
import {confirmCharacterAction,readActionReceipt,type PreparedAction} from '../../api/actions';
import type {TurnResponse} from '../../api/types';

const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
export function TerrainDiscoveryControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();
 const key='edda:terrain-discovery:'+campaignId+':'+actorId;
 const [pending,setPending]=useState<PreparedAction|null>(()=>{try{return JSON.parse(sessionStorage.getItem(key)??'null') as PreparedAction|null}catch{return null}});
 const restored=useRef(pending?.action_id),sending=useRef(false);
 const [open,setOpen]=useState(!!pending);
 const [observer,setObserver]=useState(actorId);
 const [source,setSource]=useState('');
 const [cast,setCast]=useState('');
 const [point,setPoint]=useState('');
 const [scene,setScene]=useState('');
 const [position,setPosition]=useState('0,0,0');
 const [sees,setSees]=useState(true),[hears,setHears]=useState(true),[smells,setSmells]=useState(true),[touch,setTouch]=useState(false);
 const [observation,setObservation]=useState('read');
 const observationLabel=observation==='touch'?'terrain touch':'terrain Study';
 const [saved,setSaved]=useState<TurnResponse>();
 const record=useMutation({mutationFn:()=>apiFetch<null>(buildCampaignPath(campaignId,'character','terrain-discovery'),{method:'PUT',body:{actor_id:observer,ruling:{caster_id:source,witness:{cast_id:cast,point_id:point,creature_id:observer,location_id:scene,witness_position_feet:position.split(',').map(Number),sees,hears,smells},obvious_touch:touch}}}),onSuccess:()=>void client.invalidateQueries({queryKey:['campaign',campaignId]})});
 const observe=useMutation({mutationFn:()=>previewCharacterAction(campaignId,observation==='read'?{actor_id:observer,kind:'observe-hallucinatory-terrain'}:observation==='touch'?{actor_id:observer,kind:'touch-hallucinatory-terrain'}:{actor_id:observer,kind:'ability-check',entry_id:'study-hallucinatory-terrain'})});
 const clear=useCallback(()=>{setPending(null);restored.current=undefined;try{sessionStorage.removeItem(key)}catch{/* In-memory retry remains. */}},[key]);
 const finish=useCallback((result:TurnResponse)=>{clear();setSaved(result);setOpen(true);void client.invalidateQueries({queryKey:['campaign',campaignId]})},[campaignId,clear,client]);
 useEffect(()=>{if(!pending||restored.current!==pending.action_id)return;let alive=true;void readActionReceipt(campaignId,pending.action_id).then(r=>{if(alive&&restored.current===pending.action_id&&r?.result)finish(r.result)}).catch(()=>{/* Keep the same ID. */});return()=>{alive=false}},[campaignId,pending,finish]);
 const confirm=useMutation({mutationFn:(req:PreparedAction)=>confirmCharacterAction(campaignId,req),onSuccess:finish,onError:err=>{if(err instanceof APIError&&err.status===409&&err.message.includes('refresh'))clear()},onSettled:()=>{sending.current=false}});
 const p=observe.data;
 return <section className="mt-3 space-y-2" aria-label="Hallucinatory Terrain discovery">
 <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>Hallucinatory Terrain discovery</button>
 {open&&<>
 <details><summary>Authorize independent terrain observer</summary>
 <label>Caster ID<input className={field} value={source} onChange={e=>setSource(e.target.value)}/></label>
 <label>Original terrain cast ID<input className={field} value={cast} onChange={e=>setCast(e.target.value)}/></label>
 <label>Terrain point ID<input className={field} value={point} onChange={e=>setPoint(e.target.value)}/></label>
 <label>Terrain scene ID<input className={field} value={scene} onChange={e=>setScene(e.target.value)}/></label>
 <label>Observer coordinates in feet (x,y,z)<input className={field} value={position} onChange={e=>setPosition(e.target.value)}/></label>
 <label><input type="checkbox" checked={sees} onChange={e=>setSees(e.target.checked)}/>Sees terrain</label>
 <label><input type="checkbox" checked={hears} onChange={e=>setHears(e.target.checked)}/>Hears terrain</label>
 <label><input type="checkbox" checked={smells} onChange={e=>setSmells(e.target.checked)}/>Smells terrain</label>
 <label><input type="checkbox" checked={touch} onChange={e=>setTouch(e.target.checked)}/>Obvious tactile difference within reach</label>
 <button type="button" className={button} disabled={record.isPending||!observer||!source||!cast||!point||!scene} onClick={()=>record.mutate()}>Authorize selected observer</button>
 {record.isSuccess&&<p role="status">Observer authorized.</p>}
 {record.isError&&<p role="alert">Observer authorization unavailable.</p>}
 </details>
 <h4>Current sensory observation</h4>
 <label>Observation mode<select className={field} value={observation} disabled={!!pending} onChange={e=>{setObservation(e.target.value);observe.reset();setSaved(undefined)}}><option value="read">Read only</option><option value="study">Study visible terrain</option><option value="touch">Physical interaction</option></select></label>
 <label>Owned observer ID<input className={field} value={observer} disabled={!!pending} onChange={e=>{setObserver(e.target.value);observe.reset()}}/></label>
 {saved&&<p role="status">{saved.narrative}</p>}
 {!pending&&<><button className={button} type="button" disabled={observe.isPending||!observer} onClick={()=>{setSaved(undefined);confirm.reset();observe.mutate()}}>{observation==='read'?'Read scene terrain':'Preview '+observationLabel}</button>
 {observe.isError&&<p role="alert">Sensory observation unavailable.</p>}
 {p&&<div role="status"><p>{p.options.join(' ')}</p><p>{p.reason}</p>{p.available&&<button className={button} type="button" onClick={()=>observe.reset()}>Cancel {observationLabel}</button>}</div>}</>}
 {confirm.isError&&<p role="alert">{pending?'Could not confirm delivery. Retry the same observation.':'Action changed. Preview again.'}</p>}
 {(pending||p?.available)&&<button className={button} type="button" disabled={confirm.isPending} onClick={()=>{if(sending.current)return;if(pending){sending.current=true;restored.current=undefined;confirm.mutate(pending);return}if(!p?.available)return;sending.current=true;const req={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent};setPending(req);try{sessionStorage.setItem(key,JSON.stringify(req))}catch{/* In-memory retry remains. */}observe.reset();confirm.mutate(req)}}>{pending?'Retry terrain observation':'Confirm '+observationLabel}</button>}
 </>}
 </section>;
}
