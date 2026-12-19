import {useState,type FormEvent} from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';

type Ruling={actor_id:string;source_actor_id:string;cast_id:string;location_id:string;distance_feet:number;clear_path:boolean};
type Scene={actor_id:string;location_id:string|null};
const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';

export function DispelDepictionControl({campaignId,actorId}:{campaignId:string;actorId:string}) {
 const client=useQueryClient();
 const [open,setOpen]=useState(false);
 const [draft,setDraft]=useState<Ruling>();
 const scene=useQuery({queryKey:['campaign',campaignId,'dispel-image-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),enabled:open,retry:false,gcTime:0});
 const record=useMutation({mutationFn:(body:Ruling)=>apiFetch<null>(buildCampaignPath(campaignId,'character','dispel-depiction'),{method:'PUT',body}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 function review(event:FormEvent<HTMLFormElement>){
  event.preventDefault();
  if(!scene.data?.location_id||scene.data.actor_id!==actorId)return;
  const data=new FormData(event.currentTarget);
  setDraft({actor_id:actorId,location_id:scene.data.location_id,source_actor_id:String(data.get('source')).trim(),cast_id:String(data.get('cast')).trim(),distance_feet:Number(data.get('feet')),clear_path:data.get('clear')==='on'});
  record.reset();
 }
 return <section aria-label="Known Major Image Dispel ruling" className="mt-3 space-y-2">
   <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>Authorize known Major Image</button>
   {open&&<>
    <p>Outside combat, use the image caster and cast IDs from the known spell. Only the caster or a character who has discerned this exact image can target it. Recording a clear path and measured distance does not cast Dispel Magic.</p>
    <form className="space-y-2" onSubmit={review}>
     <label>Image caster ID<input className={field} name="source" required/></label>
     <label>Image cast ID<input className={field} name="cast" required/></label>
     <label>Distance to image (feet)<input className={field} name="feet" required type="number" min={0} max={120} step={1}/></label>
     <label className="block"><input name="clear" type="checkbox" required/>Clear path to the image</label>
     <button type="submit" className={button} disabled={!scene.data?.location_id||record.isPending}>Review image ruling</button>
    </form>
    {draft&&<div><p>{draft.distance_feet} feet, clear path. This does not spend a spell slot.</p><button type="button" className={button} disabled={record.isPending} onClick={()=>record.mutate(draft)}>Confirm image ruling</button><button type="button" className={button} disabled={record.isPending} onClick={()=>setDraft(undefined)}>Cancel image ruling</button></div>}
    {record.isSuccess&&<p role="status">Image ruling recorded. Preview Dispel Magic to select the known image.</p>}
    {record.isError&&<p role="alert">Image ruling unavailable. Check the current scene, source and known image.</p>}
   </>}
 </section>;
}
