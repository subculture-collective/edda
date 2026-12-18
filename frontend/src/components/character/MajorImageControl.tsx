
import { useState,type FormEvent } from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';
import {previewCharacterAction} from '../../api/characters';

const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
interface Scene{actor_id:string;location_id:string|null}
interface Ruling{scene:string;point:string;distance_feet:number;clear_path:boolean;visible:boolean;kind:string;dimensions_feet:number[];appearance:string;sound:string;smell:string;temperature:string;observers:string[]}

export function MajorImageControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();
 const [open,setOpen]=useState(false);
 const [observer,setObserver]=useState(actorId);
 const [draft,setDraft]=useState<Ruling>();
 const scene=useQuery({queryKey:['campaign',campaignId,'major-image-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),enabled:open,retry:false,gcTime:0});
 const record=useMutation({mutationFn:(d:Ruling)=>apiFetch<null>(buildCampaignPath(campaignId,'character','major-image'),{method:'PUT',body:{actor_id:actorId,ruling:d}}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 const observe=useMutation({mutationFn:()=>previewCharacterAction(campaignId,{actor_id:observer,kind:'observe-scene-image'})});
 function review(e:FormEvent<HTMLFormElement>){
  e.preventDefault();if(!scene.data?.location_id||scene.data.actor_id!==actorId)return;
  const form=new FormData(e.currentTarget), get=(k:string)=>String(form.get(k)??'').trim();
  setDraft({scene:scene.data.location_id,point:get('point'),distance_feet:Number(get('distance')),clear_path:form.get('clear')==='on',visible:form.get('visible')==='on',kind:get('kind'),dimensions_feet:['x','y','z'].map(k=>Number(get(k))),appearance:get('appearance'),sound:get('sound'),smell:get('smell'),temperature:get('temperature'),observers:get('observers').split(',').map(v=>v.trim()).filter(Boolean)});
  record.reset();
 }
 return <section className="mt-3 space-y-2" aria-label="Major Image controls">
 <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>Major Image rulings and observation</button>
 {open&&<>
 <details><summary className="min-h-11 cursor-pointer">Authorize a Major Image depiction</summary>
 <p>Describe a nonharmful depiction at a visible known point (within 120 feet). A GM ruling is not a cast; confirm the actual level 3 spell separately.</p>
 <form className="space-y-2" onSubmit={review}>
 <label>Image point<input className={field} name="point" required maxLength={160}/></label>
 <label>Distance from caster (feet)<input className={field} name="distance" type="number" min={0} max={120} required/></label>
 <label className="block"><input type="checkbox" name="clear" required/>Clear path</label>
 <label className="block"><input type="checkbox" name="visible" required/>Caster can see the point</label>
 <label>Depiction kind<select className={field} name="kind">{['object','creature','phenomenon'].map(v=><option key={v}>{v}</option>)}</select></label>
 {['x','y','z'].map(k=><label key={k}>Depiction dimension {k} (feet)<input className={field} name={k} type="number" min={1} max={20} required/></label>)}
 <label>Appearance<input className={field} name="appearance" required maxLength={160}/></label>
 <label>Sound (or none)<input className={field} name="sound" required maxLength={160}/></label>
 <label>Smell (or none)<input className={field} name="smell" required maxLength={160}/></label>
 <label>Apparent nonharmful temperature<select className={field} name="temperature">{['cold','cool','neutral','warm','hot'].map(v=><option key={v}>{v}</option>)}</select></label>
 <label>Authorized sensory observer IDs (comma separated)<input className={field} name="observers" required/></label>
 <button className={button} type="submit" disabled={!scene.data?.location_id||record.isPending}>Review Major Image ruling</button>
 </form>
 {draft&&<div><p>Authorize depiction at {draft.point}, {draft.distance_feet} feet away, no physical effects.</p><button className={button} type="button" disabled={record.isPending} onClick={()=>record.mutate(draft)}>Confirm Major Image ruling</button><button className={button} type="button" onClick={()=>setDraft(undefined)}>Cancel Major Image ruling</button></div>}
 {record.isSuccess&&<p role="status">Major Image ruling recorded.</p>}{record.isError&&<p role="alert">Major Image ruling unavailable.</p>}
 </details>
 <h4>Current sensory observation</h4>
 <label>Owned observer ID<input className={field} value={observer} onChange={e=>{setObserver(e.target.value);observe.reset()}}/></label>
 <button className={button} type="button" disabled={observe.isPending||!observer} onClick={()=>observe.mutate()}>Read scene depiction</button>
 {observe.isError&&<p role="alert">Sensory observation unavailable.</p>}
 {observe.data&&<div role="status"><p>{observe.data.options.join(' ')}</p><p>{observe.data.reason}</p></div>}
 </>}
 </section>;
}
