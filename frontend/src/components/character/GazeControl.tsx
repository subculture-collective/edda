
import { useCallback,useEffect,useRef,useState } from 'react';
import {useMutation,useQueryClient} from '@tanstack/react-query';
import {APIError,apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';
import {previewCharacterAction} from '../../api/characters';
import {confirmCharacterAction,readActionReceipt,type PreparedAction} from '../../api/actions';
import type {TurnResponse} from '../../api/types';

const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
export function GazeControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();
 const key='edda:gaze:'+campaignId+':'+actorId;
 const [pending,setPending]=useState<PreparedAction|null>(()=>{try{return JSON.parse(sessionStorage.getItem(key)??'null') as PreparedAction|null}catch{return null}});
 const restored=useRef(pending?.action_id),sending=useRef(false);
 const [open,setOpen]=useState(!!pending);
 const [mode,setMode]=useState('perceive');
 const [ruling,setRuling]=useState('');
 const [saved,setSaved]=useState<TurnResponse>();
 const record=useMutation({mutationFn:()=>apiFetch<null>(buildCampaignPath(campaignId,'character','gaze-two-minds'),{method:'PUT',body:{actor_id:actorId,ruling:JSON.parse(ruling) as unknown}}),onSuccess:()=>{setRuling('');void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 const observe=useMutation({mutationFn:()=>previewCharacterAction(campaignId,{actor_id:actorId,kind:'gaze-of-two-minds',entry_id:mode})});
 const clear=useCallback(()=>{setPending(null);restored.current=undefined;try{sessionStorage.removeItem(key)}catch{/* In-memory retry remains. */}},[key]);
 const finish=useCallback((result:TurnResponse)=>{clear();setSaved(result);setOpen(true);void client.invalidateQueries({queryKey:['campaign',campaignId]})},[campaignId,clear,client]);
 useEffect(()=>{if(!pending||restored.current!==pending.action_id)return;let alive=true;void readActionReceipt(campaignId,pending.action_id).then(r=>{if(alive&&restored.current===pending.action_id&&r?.result)finish(r.result)}).catch(()=>{/* Keep the same ID. */});return()=>{alive=false}},[campaignId,pending,finish]);
 const confirm=useMutation({mutationFn:(req:PreparedAction)=>confirmCharacterAction(campaignId,req),onSuccess:finish,onError:err=>{if(err instanceof APIError&&err.status===409&&err.message.includes('refresh'))clear()},onSettled:()=>{sending.current=false}});
 const p=observe.data;
 return <section className="mt-3 space-y-2" aria-label="Gaze of Two Minds">
 <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>Gaze of Two Minds</button>
 {open&&<>
 <details><summary>Authorize contact and current recipient senses</summary>
 <label>GM Gaze facts (JSON)<textarea className={field} value={ruling} onChange={e=>setRuling(e.target.value)} /></label>
 <p>Provide recipient_id, caster_location_id, recipient_location_id, same_plane, willing, touch, and optional view with space and visual. The latter stays private. In a fight, link to a companion with the class action instead: that needs no ruling, and you can cast from its space.</p>
 <button type="button" className={button} disabled={!ruling||record.isPending} onClick={()=>record.mutate()}>Authorize Gaze facts</button>
 {record.isSuccess&&<p role="status">Gaze facts authorized.</p>}{record.isError&&<p role="alert">Gaze authorization unavailable.</p>}
 </details>
 <label>Gaze action<select className={field} value={mode} disabled={!!pending} onChange={e=>{setMode(e.target.value);observe.reset();setSaved(undefined)}}><option value="perceive">Read the linked creature's senses</option><option value="connect">Connect (Bonus Action)</option><option value="maintain">Maintain (Bonus Action)</option></select></label>
 {saved&&<p role="status">{saved.narrative}</p>}
 {!pending&&<><button className={button} type="button" disabled={observe.isPending} onClick={()=>{setSaved(undefined);confirm.reset();observe.mutate()}}>{mode==='perceive'?'Read private senses':'Preview Gaze'}</button>
 {observe.isError&&<p role="alert">Gaze unavailable.</p>}
 {p&&<div role="status"><p>{p.options.join(' ')}</p><p>{p.reason}</p>{p.available&&<button className={button} type="button" onClick={()=>observe.reset()}>Cancel Gaze</button>}</div>}</>}
 {confirm.isError&&<p role="alert">{pending?'Could not confirm delivery. Retry the same Gaze action.':'Action changed. Preview again.'}</p>}
 {(pending||p?.available)&&<button className={button} type="button" disabled={confirm.isPending} onClick={()=>{if(sending.current)return;if(pending){sending.current=true;restored.current=undefined;confirm.mutate(pending);return}if(!p?.available)return;sending.current=true;const req={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent};setPending(req);try{sessionStorage.setItem(key,JSON.stringify(req))}catch{/* In-memory retry remains. */}observe.reset();confirm.mutate(req)}}>{pending?'Retry Gaze':'Confirm Gaze'}</button>}
 </>}
 </section>;
}
