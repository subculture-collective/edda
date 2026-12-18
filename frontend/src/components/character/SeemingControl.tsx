import {useState,useEffect,useRef,useCallback,type FormEvent} from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {APIError,apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';
import {previewCharacterAction} from '../../api/characters';
import {confirmCharacterAction,readActionReceipt,type PreparedAction} from '../../api/actions';
import type {TurnResponse} from '../../api/types';
const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
interface Scene{actor_id:string;location_id:string|null}
interface Body{height_inches:number;arrangement:string}
interface Disguise{scene:string;actual_body:Body;apparent_body:Body;appearance:string;apparent_build:string;gear:{item_id:string;appearance:string}[];observers:string[];touch_observers:string[]}
interface Audience{cast_id:string;scene:string;observers:string[];touch_observers:string[]}
interface Ruling{scene:string;recipients:{recipient_id:string;disguise:Disguise}[]}
export function SeemingControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();
 const key='edda:seeming:inspection:'+campaignId+':'+actorId;
 const [pending,setPending]=useState<PreparedAction|null>(()=>{try{return JSON.parse(sessionStorage.getItem(key)??'null') as PreparedAction|null}catch{return null}});
 const restored=useRef(pending?.action_id),sending=useRef(false);
 const [mode,setMode]=useState('read'),[target,setTarget]=useState(''),[saved,setSaved]=useState<TurnResponse>();
 const [audienceActor,setAudienceActor]=useState(''),[audienceDraft,setAudienceDraft]=useState<Audience>();
 const [open,setOpen]=useState(!!pending),[count,setCount]=useState(2),[draft,setDraft]=useState<Ruling>(),[observer,setObserver]=useState(actorId);
 const scene=useQuery({queryKey:['campaign',campaignId,'seeming-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),enabled:open,retry:false,gcTime:0});
 const record=useMutation({mutationFn:(d:Ruling)=>apiFetch<null>(buildCampaignPath(campaignId,'character','seeming'),{method:'PUT',body:{actor_id:actorId,ruling:d}}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 const audienceScene=useQuery({queryKey:['campaign',campaignId,'seeming-audience-scene',audienceActor],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(audienceActor)),enabled:open&&!!audienceActor,retry:false,gcTime:0});
 const audienceRecord=useMutation({mutationFn:(d:Audience)=>apiFetch<null>(buildCampaignPath(campaignId,'character','seeming-audience'),{method:'PUT',body:{actor_id:audienceActor,ruling:d}}),onSuccess:()=>{setAudienceDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 const observe=useMutation({mutationFn:()=>previewCharacterAction(campaignId,mode==='read'?{actor_id:observer,kind:'observe-seeming'}:mode==='study'?{actor_id:observer,kind:'ability-check',entry_id:'study-seeming:'+target}:mode==='touch'?{actor_id:observer,kind:'touch-seeming',entry_id:target}:{actor_id:actorId,kind:'dismiss-seeming',entry_id:target})});
 const clear=useCallback(()=>{setPending(null);restored.current=undefined;try{sessionStorage.removeItem(key)}catch{/* keep in memory */}},[key]);
 const finish=useCallback((result:TurnResponse)=>{clear();setSaved(result);setOpen(true);void client.invalidateQueries({queryKey:['campaign',campaignId]})},[campaignId,clear,client]);
 useEffect(()=>{if(!pending||restored.current!==pending.action_id)return;let alive=true;void readActionReceipt(campaignId,pending.action_id).then(r=>{if(alive&&restored.current===pending.action_id&&r?.result)finish(r.result)}).catch(()=>{});return()=>{alive=false}},[campaignId,pending,finish]);
 const confirm=useMutation({mutationFn:(req:PreparedAction)=>confirmCharacterAction(campaignId,req),onSuccess:finish,onError:err=>{if(err instanceof APIError&&err.status===409&&err.message.includes('refresh'))clear()},onSettled:()=>{sending.current=false}});
 const p=observe.data;
 function reviewAudience(e:FormEvent<HTMLFormElement>){e.preventDefault();const loc=audienceScene.data?.location_id;if(!loc||audienceScene.data?.actor_id!==audienceActor)return;const f=new FormData(e.currentTarget),get=(k:string)=>String(f.get(k)??'').trim(),ids=(k:string)=>get(k).split(',').map(v=>v.trim()).filter(Boolean);setAudienceDraft({cast_id:get('cast'),scene:loc,observers:ids('observers'),touch_observers:ids('touch')});audienceRecord.reset()}

 function review(e:FormEvent<HTMLFormElement>){
  e.preventDefault();const loc=scene.data?.location_id;if(!loc||scene.data?.actor_id!==actorId)return;
  const form=new FormData(e.currentTarget);
  setDraft({scene:loc,recipients:Array.from({length:count},(_,i)=>{const get=(k:string)=>String(form.get(k+i)??'').trim(),ids=(k:string)=>get(k).split(',').map(v=>v.trim()).filter(Boolean);
  return {recipient_id:get('recipient'),disguise:{scene:loc,actual_body:{height_inches:Number(get('actual')),arrangement:'two-arms-two-legs'},apparent_body:{height_inches:Number(get('apparent')),arrangement:'two-arms-two-legs'},appearance:get('appearance'),apparent_build:get('build'),gear:get('gear').split('\n').filter(Boolean).map(v=>{const [item_id,...name]=v.split('|');return {item_id:item_id.trim(),appearance:name.join('|').trim()}}),observers:ids('observers'),touch_observers:ids('touch')}};})});
  record.reset();
 }
 return <section className="mt-3 space-y-2" aria-label="Seeming controls">
 <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>Seeming rulings and observation</button>
 {open&&<>
 <details><summary className="min-h-11 cursor-pointer">Authorize recipient appearances</summary>
 <p>Witness each currently visible, known recipient's actual two-arm/two-leg body, choose its visual appearance and on-person gear. The normal spell confirmation separately chooses recipients; unwilling recipients use Charisma saves.</p>
 <form className="space-y-2" onSubmit={review}>
 {Array.from({length:count},(_,i)=><fieldset key={i} className="space-y-2"><legend>Body {i+1}</legend>
 <label>Recipient {i+1} UUID<input className={field} name={'recipient'+i} required/></label>
 <label>Actual height {i+1} (inches)<input className={field} name={'actual'+i} type="number" min={24} max={96} required/></label>
 <label>Apparent height {i+1} (inches)<input className={field} name={'apparent'+i} type="number" min={1} required/></label>
 <label>Appearance {i+1}<input className={field} name={'appearance'+i} maxLength={160} required/></label>
 <label>Apparent build {i+1}<select className={field} name={'build'+i}>{['same','heavier','lighter'].map(v=><option key={v}>{v}</option>)}</select></label>
 <label>Owned gear {i+1} (item UUID | appearance, one per line)<textarea className={field} name={'gear'+i}/></label>
 <label>Authorized observer IDs {i+1}<input className={field} name={'observers'+i}/></label>
 <label>Reachable observer IDs {i+1}<input className={field} name={'touch'+i}/></label>
 </fieldset>)}
 <button type="button" className={button} disabled={count>=16} onClick={()=>setCount(count+1)}>Add recipient</button>
 <button type="button" className={button} disabled={count<=1} onClick={()=>setCount(count-1)}>Remove last recipient</button>
 <button type="submit" className={button} disabled={!scene.data?.location_id||record.isPending}>Review Seeming ruling</button>
 </form></details>
 {draft&&<div><p>Authorize {draft.recipients.length} witnessed bodies, no cast or real body changes.</p><button className={button} type="button" disabled={record.isPending} onClick={()=>record.mutate(draft)}>Confirm Seeming ruling</button><button className={button} type="button" onClick={()=>setDraft(undefined)}>Cancel Seeming ruling</button></div>}
 {record.isSuccess&&<p role="status">Seeming ruling recorded.</p>}{record.isError&&<p role="alert">Seeming ruling unavailable.</p>}
 <details><summary className="min-h-11 cursor-pointer">Update one recipient's current audience</summary>
 <form className="space-y-2" onSubmit={reviewAudience}>
 <label>Affected recipient UUID<input className={field} value={audienceActor} onChange={e=>{setAudienceActor(e.target.value);setAudienceDraft(undefined)}} required/></label>
 <label>Original cast UUID<input className={field} name="cast" required/></label>
 <label>Current observer IDs<input className={field} name="observers"/></label>
 <label>Current reachable IDs<input className={field} name="touch"/></label>
 <button className={button} type="submit" disabled={!audienceScene.data?.location_id||audienceRecord.isPending}>Review recipient audience</button>
 </form>
 {audienceDraft&&<><button className={button} type="button" onClick={()=>audienceRecord.mutate(audienceDraft)}>Confirm recipient audience</button><button className={button} type="button" onClick={()=>setAudienceDraft(undefined)}>Cancel recipient audience</button></>}
 {audienceRecord.isSuccess&&<p role="status">Recipient audience recorded.</p>}{audienceRecord.isError&&<p role="alert">Audience unavailable.</p>}
 </details>
 <h4>Current bodily appearances</h4>
 <label>Observation mode<select className={field} value={mode} disabled={!!pending} onChange={e=>{setMode(e.target.value);observe.reset();setSaved(undefined)}}><option value="read">Read only</option><option value="study">Study one recipient</option><option value="touch">Physical inspection</option><option value="dismiss">Dismiss own casting</option></select></label>
 {mode!=='dismiss'&&<label>Owned observer ID<input className={field} value={observer} disabled={!!pending} onChange={e=>{setObserver(e.target.value);observe.reset()}}/></label>}
 {mode!=='read'&&<label>{mode==='dismiss'?'Own cast UUID':'Observed recipient UUID'}<input className={field} value={target} disabled={!!pending} onChange={e=>{setTarget(e.target.value);observe.reset()}}/></label>}
 {saved&&<p role="status">{saved.narrative}</p>}
 {!pending&&<><button className={button} type="button" disabled={observe.isPending||mode!=='dismiss'&&!observer||mode!=='read'&&!target} onClick={()=>{setSaved(undefined);confirm.reset();observe.mutate()}}>{mode==='read'?'Read current appearances':'Preview Seeming action'}</button>
 {p&&<div role="status"><p>{p.options.join(' ')} {p.reason}</p>{p.available&&<button type="button" className={button} onClick={()=>observe.reset()}>Cancel Seeming action</button>}</div>}</>}
 {observe.isError&&<p role="alert">Appearance action unavailable.</p>}
 {confirm.isError&&<p role="alert">{pending?'Could not confirm delivery. Retry the same action.':'Action changed. Preview again.'}</p>}
 {(pending||p?.available)&&<button type="button" className={button} disabled={confirm.isPending} onClick={()=>{if(sending.current)return;if(pending){sending.current=true;restored.current=undefined;confirm.mutate(pending);return}if(!p?.available)return;sending.current=true;const req={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent};setPending(req);try{sessionStorage.setItem(key,JSON.stringify(req))}catch{/* in memory */}observe.reset();confirm.mutate(req)}}>{pending?'Retry Seeming action':'Confirm Seeming action'}</button>}
 </>}
 </section>;
}
