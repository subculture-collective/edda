import {useState,type FormEvent} from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';
import {previewCharacterAction} from '../../api/characters';
const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
interface Scene{actor_id:string;location_id:string|null}
interface Body{height_inches:number;arrangement:string}
interface Disguise{scene:string;actual_body:Body;apparent_body:Body;appearance:string;apparent_build:string;gear:{item_id:string;appearance:string}[];observers:string[];touch_observers:string[]}
interface Ruling{scene:string;recipients:{recipient_id:string;disguise:Disguise}[]}
export function SeemingControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();
 const [open,setOpen]=useState(false),[count,setCount]=useState(2),[draft,setDraft]=useState<Ruling>(),[observer,setObserver]=useState(actorId);
 const scene=useQuery({queryKey:['campaign',campaignId,'seeming-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),enabled:open,retry:false,gcTime:0});
 const record=useMutation({mutationFn:(d:Ruling)=>apiFetch<null>(buildCampaignPath(campaignId,'character','seeming'),{method:'PUT',body:{actor_id:actorId,ruling:d}}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 const observe=useMutation({mutationFn:()=>previewCharacterAction(campaignId,{actor_id:observer,kind:'observe-seeming'})});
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
 <h4>Current bodily appearances</h4><label>Owned observer ID<input className={field} value={observer} onChange={e=>{setObserver(e.target.value);observe.reset()}}/></label>
 <button className={button} type="button" disabled={observe.isPending||!observer} onClick={()=>observe.mutate()}>Read current appearances</button>
 {observe.data&&<p role="status">{observe.data.options.join(' ')} {observe.data.reason}</p>}{observe.isError&&<p role="alert">Appearances unavailable.</p>}
 </>}
 </section>;
}
