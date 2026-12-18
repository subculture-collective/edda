import {useState,type FormEvent} from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';
const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
type Scene={actor_id:string;location_id:string|null;sunburst_overlap_revision?:string;sunburst_darkness_slot?:number};
type Draft={actor_id:string;location_id:string;revision:string;center_distance_feet:number};
export function SunburstOverlapControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();
 const [draft,setDraft]=useState<Draft>();
 const scene=useQuery({queryKey:['campaign',campaignId,'gm-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),retry:false,gcTime:0});
 const record=useMutation({mutationFn:(body:Draft)=>apiFetch<null>(buildCampaignPath(campaignId,'rulings','sunburst-overlap'),{method:'POST',body}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 if(!scene.data?.sunburst_overlap_revision||!scene.data.location_id||scene.data.actor_id!==actorId)return null;
 function review(event:FormEvent<HTMLFormElement>){
  event.preventDefault();
  if(!scene.data?.sunburst_overlap_revision||!scene.data.location_id)return;
  const value=Number(new FormData(event.currentTarget).get('distance'));
  if(!Number.isSafeInteger(value)||value<0)return;
  setDraft({actor_id:actorId,location_id:scene.data.location_id,revision:scene.data.sunburst_overlap_revision,center_distance_feet:value});record.reset();
 }
 const relation=(n:number)=>n<=45?'Darkness wholly inside the burst':n>=75?'Darkness outside the burst':'Partial crossing: Sunburst remains unavailable; no darkness is removed';
 return <section aria-label="Sunburst Darkness overlap" className="my-3 space-y-2">
  <h4>Sunburst and current spell-created Darkness</h4>
  <p>Your current known Darkness source used slot {scene.data.sunburst_darkness_slot}. Record the actual center-to-center separation. Sunburst radius 60 feet, Darkness radius 15 feet. No spell is cast by this ruling.</p>
  <form onSubmit={review}><label>Measured center separation (feet)<input className={field} type="number" name="distance" min={0} step={1} required/></label><button type="submit" className={button} disabled={record.isPending}>Review Sunburst overlap</button></form>
  {draft&&<div><p>{draft.center_distance_feet} feet: {relation(draft.center_distance_feet)}.</p><button type="button" className={button} disabled={record.isPending} onClick={()=>record.mutate(draft)}>Confirm Sunburst overlap</button><button type="button" className={button} onClick={()=>setDraft(undefined)}>Cancel Sunburst overlap</button></div>}
  {record.isSuccess&&<p role="status">Overlap ruling recorded. Preview Sunburst separately.</p>}
  {record.isError&&<p role="alert">Could not record the exact current overlap. Refresh the source geometry.</p>}
 </section>
}
