import {useState, type FormEvent} from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';
interface Choice{id:string;name:string}
interface Plan{revision:string;animals:Choice[];horses:Choice[];binding?:{id:string;animal_id:string;horse_id:string;last_rest_end?:number};can_rest:boolean;rest_verified:boolean}
interface Scene{actor_id:string;location_id:string|null;travel_mount?:Plan}
interface Declaration{event_id:string;actor_id:string;location_id:string;revision:string;kind:'bind'|'rest';animal_id?:string;horse_id?:string;same_mount?:true;uninterrupted_stationary_rest?:true}
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
export function TravelMountControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();const [draft,setDraft]=useState<Declaration>();
 const scene=useQuery({queryKey:['campaign',campaignId,'gm-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),retry:false,gcTime:0});
 const save=useMutation({mutationFn:(d:Declaration)=>apiFetch<{reason:string}>(buildCampaignPath(campaignId,'rulings','travel-mount'),{method:'POST',body:d}),retry:false,onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 if(scene.isPending||scene.isError||scene.data.actor_id!==actorId||!scene.data.location_id||!scene.data.travel_mount)return null;
 const p=scene.data.travel_mount,location=scene.data.location_id;
 const review=(event:FormEvent<HTMLFormElement>)=>{event.preventDefault();const data=new FormData(event.currentTarget);if(data.get('confirmed')!=='yes')return;
  const base={event_id:crypto.randomUUID(),actor_id:actorId,location_id:location,revision:p.revision};
  if(p.binding){if(!p.can_rest)return;setDraft({...base,kind:'rest',uninterrupted_stationary_rest:true})}else{const animal=p.animals.find(x=>x.id===data.get('animal')),horse=p.horses.find(x=>x.id===data.get('horse'));if(!animal||!horse)return;setDraft({...base,kind:'bind',animal_id:animal.id,horse_id:horse.id,same_mount:true})};save.reset();
 };
 return <section aria-label="Travel mount identity and rest" className="my-3 space-y-2 text-sm">
   <h3 className="font-semibold">Travel mount identity and rest</h3><p>Actual living Riding Horse only. The separate mounted-hour route requires every enrolled mount’s unused completed actual rest.</p>
   {p.binding&&<p>Bound mount: {p.horses.find(h=>h.id===p.binding?.horse_id)?.name}. {p.rest_verified?'A completed actual Short Rest is recorded.':'No completed mount rest is recorded.'}</p>}
   {save.isSuccess&&<p role="status">{save.data.reason}</p>}
   {draft?<div className="space-y-2"><p>{draft.kind==='bind'?'Bind the selected actual owned animal and known living horse as the same mount. No movement or rest is granted.':'Complete one actual uninterrupted stationary Short Rest of this bound living mount, advancing the actual campaign clock exactly one hour. No Hit Dice spent or HP changed.'}</p>{save.isError&&<p role="alert">Delivery uncertain. Retry the same event to recover its saved receipt.</p>}
     <button type="button" className={button} disabled={save.isPending} onClick={()=>save.mutate(draft)}>{save.isError?'Retry same mount event':'Confirm mount event'}</button><button type="button" className={button} disabled={save.isPending} onClick={()=>setDraft(undefined)}>Cancel mount review</button></div>:<form className="space-y-2" onSubmit={review}>
     {!p.binding?<><label className="block">Owned animal<select name="animal" className={field} required><option value="">Choose owned animal</option>{p.animals.map(a=><option key={a.id} value={a.id}>{a.name}</option>)}</select></label><label className="block">Known living Riding Horse<select name="horse" className={field} required><option value="">Choose living horse</option>{p.horses.map(h=><option key={h.id} value={h.id}>{h.name}</option>)}</select></label></>:!p.can_rest&&<p>Rest unavailable at this clock boundary.</p>}
     {(!p.binding||p.can_rest)&&<><label className="block"><input name="confirmed" type="checkbox" value="yes" required/> {p.binding?'Confirmed entire next hour stationary and without strenuous activity':'Confirmed these two actual records name the same mount'}</label><button type="submit" className={button}>{p.binding?'Review mount Short Rest':'Review mount binding'}</button></>}
   </form>}
 </section>
}
