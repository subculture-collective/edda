import {useState,useEffect,useRef,useCallback,type FormEvent} from 'react';
import {useMutation,useQueryClient} from '@tanstack/react-query';
import {APIError,apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';
import {previewCharacterAction} from '../../api/characters';
import {confirmCharacterAction,readActionReceipt,type PreparedAction} from '../../api/actions';
import type {TurnResponse} from '../../api/types';
const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
interface Audience {cast_id:string;point_id:string;playback_action_id:string;location_id:string;witnesses:{actor_id:string;sees:boolean;hears:boolean;reachable:boolean}[]}
export function ProgrammedDiscoveryControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient(),key='edda:programmed:discovery:'+campaignId+':'+actorId;
 const [pending,setPending]=useState<PreparedAction|null>(()=>{try{return JSON.parse(sessionStorage.getItem(key)??'null') as PreparedAction|null}catch{return null}});
 const restored=useRef(pending?.action_id),sending=useRef(false);
 const [open,setOpen]=useState(!!pending),[count,setCount]=useState(2),[draft,setDraft]=useState<Audience>(),[observer,setObserver]=useState(actorId),[mode,setMode]=useState('read'),[point,setPoint]=useState(''),[saved,setSaved]=useState<TurnResponse>();
 const record=useMutation({mutationFn:(d:Audience)=>apiFetch<null>(buildCampaignPath(campaignId,'character','programmed-discovery'),{method:'PUT',body:{actor_id:actorId,ruling:d}}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 const observe=useMutation({mutationFn:()=>previewCharacterAction(campaignId,mode==='read'?{actor_id:observer,kind:'observe-programmed-illusion'}:mode==='study'?{actor_id:observer,kind:'ability-check',entry_id:'study-programmed-illusion:'+point}:{actor_id:observer,kind:'touch-programmed-illusion',entry_id:point})});
 const clear=useCallback(()=>{setPending(null);restored.current=undefined;try{sessionStorage.removeItem(key)}catch{/* keep in memory */}},[key]);
 const finish=useCallback((result:TurnResponse)=>{clear();setSaved(result);setOpen(true);void client.invalidateQueries({queryKey:['campaign',campaignId]})},[campaignId,clear,client]);
 useEffect(()=>{if(!pending||restored.current!==pending.action_id)return;let alive=true;void readActionReceipt(campaignId,pending.action_id).then(r=>{if(alive&&restored.current===pending.action_id&&r?.result)finish(r.result)}).catch(()=>{});return()=>{alive=false}},[campaignId,pending,finish]);
 const confirm=useMutation({mutationFn:(req:PreparedAction)=>confirmCharacterAction(campaignId,req),onSuccess:finish,onError:err=>{if(err instanceof APIError&&err.status===409&&err.message.includes('refresh'))clear()},onSettled:()=>{sending.current=false}});
 const p=observe.data;
 function review(e:FormEvent<HTMLFormElement>){e.preventDefault();const form=new FormData(e.currentTarget),get=(k:string)=>String(form.get(k)??'').trim();setDraft({cast_id:get('cast'),point_id:get('point'),playback_action_id:get('playback'),location_id:get('scene'),witnesses:Array.from({length:count},(_,i)=>({actor_id:get('actor'+i),sees:form.get('sees'+i)==='on',hears:form.get('hears'+i)==='on',reachable:form.get('reach'+i)==='on'}))});record.reset()}
 return <section className="mt-3 space-y-2" aria-label="Programmed Illusion discovery controls">
 <button className={button} type="button" aria-expanded={open} onClick={()=>setOpen(!open)}>Programmed Illusion discovery</button>
 {open&&<>
 <details><summary className="min-h-11 cursor-pointer">Authorize current performance witnesses</summary>
 <p>Use the exact original cast, fixed point and latest actual trigger receipt. Each observer's sight, hearing and physical reach are separate facts. Remove all witnesses to revoke.</p>
 <form className="space-y-2" onSubmit={review}>
 {['cast','point','playback','scene'].map(k=><label key={k}>{k==='cast'?'Original cast UUID':k==='point'?'Known point UUID':k==='playback'?'Latest playback action UUID':'Performance scene UUID'}<input className={field} name={k} required/></label>)}
 {Array.from({length:count},(_,i)=><fieldset key={i}><legend>Witness {i+1}</legend><label>Witness {i+1} UUID<input className={field} name={'actor'+i} required/></label>
 <label className="block"><input type="checkbox" name={'sees'+i}/>Witness {i+1} sees image</label><label className="block"><input type="checkbox" name={'hears'+i}/>Witness {i+1} hears sound</label><label className="block"><input type="checkbox" name={'reach'+i}/>Witness {i+1} can reach image</label>
 </fieldset>)}
 <button className={button} type="button" disabled={count>=16} onClick={()=>setCount(count+1)}>Add witness</button><button className={button} type="button" disabled={count===0} onClick={()=>setCount(count-1)}>Remove witness</button>
 <button className={button} type="submit" disabled={record.isPending}>Review performance audience</button>
 </form></details>
 {draft&&<><button className={button} type="button" disabled={record.isPending} onClick={()=>record.mutate(draft)}>Confirm performance audience</button><button className={button} type="button" onClick={()=>setDraft(undefined)}>Cancel performance audience</button></>}
 {record.isSuccess&&<p role="status">Performance audience recorded.</p>}{record.isError&&<p role="alert">Exact performance audience unavailable.</p>}
 <label>Observation mode<select className={field} value={mode} disabled={!!pending} onChange={e=>{setMode(e.target.value);observe.reset();setSaved(undefined)}}><option value="read">Read only</option><option value="study">Study image</option><option value="touch">Physical interaction</option></select></label>
 <label>Owned observer UUID<input className={field} value={observer} disabled={!!pending} onChange={e=>{setObserver(e.target.value);observe.reset()}}/></label>
 {mode!=='read'&&<label>Observed point UUID<input className={field} value={point} disabled={!!pending} onChange={e=>{setPoint(e.target.value);observe.reset()}}/></label>}
 {saved&&<p role="status">{saved.narrative}</p>}
 {!pending&&<><button className={button} type="button" disabled={observe.isPending||!observer||mode!=='read'&&!point} onClick={()=>{setSaved(undefined);confirm.reset();observe.mutate()}}>{mode==='read'?'Read current performance':'Preview inspection'}</button>
 {p&&<div role="status"><p>{p.options.join(' ')} {p.reason}</p>{p.available&&<button type="button" className={button} onClick={()=>observe.reset()}>Cancel inspection</button>}</div>}</>}
 {observe.isError&&<p role="alert">Performance unavailable.</p>}{confirm.isError&&<p role="alert">{pending?'Could not confirm delivery. Retry the same inspection.':'Action changed. Preview again.'}</p>}
 {(pending||p?.available)&&<button className={button} type="button" disabled={confirm.isPending} onClick={()=>{if(sending.current)return;if(pending){sending.current=true;restored.current=undefined;confirm.mutate(pending);return}if(!p?.available)return;sending.current=true;const req={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent};setPending(req);try{sessionStorage.setItem(key,JSON.stringify(req))}catch{/* keep in memory */}observe.reset();confirm.mutate(req)}}>{pending?'Retry inspection':'Confirm inspection'}</button>}
 </>}
 </section>
}
