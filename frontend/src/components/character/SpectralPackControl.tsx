import {useState,type FormEvent} from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';

type Scene={actor_id:string;location_id:string|null;spectral_pack_revision?:string;spectral_pack_cast?:string};
type Ruling={actor_id:string;location_id:string;revision:string;distance_feet:number;cast_id?:string;form?:string;visible?:boolean;unoccupied?:boolean;clear_path?:boolean};
const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';

export function SpectralPackControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();
 const [open,setOpen]=useState(false);
 const [remeasure,setRemeasure]=useState(false);
 const [draft,setDraft]=useState<Ruling>();
 const scene=useQuery({queryKey:['campaign',campaignId,'pack-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),enabled:open,gcTime:0,retry:false});
 const record=useMutation({mutationFn:(body:Ruling)=>apiFetch<null>(buildCampaignPath(campaignId,'rulings','spectral-pack'),{method:'POST',body}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 function review(event:FormEvent<HTMLFormElement>){
  event.preventDefault();
  const from=scene.data;
  if(!from?.location_id||!from.spectral_pack_revision||from.actor_id!==actorId||(remeasure&&!from.spectral_pack_cast))return;
  const data=new FormData(event.currentTarget);
  setDraft({actor_id:actorId,location_id:from.location_id,revision:from.spectral_pack_revision,distance_feet:Number(data.get('feet')),
   ...(remeasure?{cast_id:from.spectral_pack_cast}:{form:String(data.get('form')),visible:true,clear_path:true,unoccupied:true})});
  record.reset();
 }
 return <section aria-label="Conjure Animals spectral pack" className="mt-3 space-y-2">
  <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>Spectral pack ruling</button>
  {open&&<>
   <p>Place one Large intangible pack in a visible, unoccupied space within 60 feet. The caster gets Advantage on Strength saves within 5 feet only while the current measured distance is known. This does not cast, move or attack with the pack.</p>
   {scene.data?.spectral_pack_cast&&<label><input type="checkbox" checked={remeasure} onChange={e=>{setRemeasure(e.target.checked);setDraft(undefined)}}/>Measure range to current pack</label>}
   <form className="space-y-2" onSubmit={review}>
    <label>Pack distance (feet)<input className={field} type="number" min={0} max={remeasure?10000:60} step={1} name="feet" required/></label>
    {!remeasure&&<><label>Appearance<select className={field} name="form"><option value="wolves">Wolves</option><option value="serpents">Serpents</option><option value="birds">Birds</option></select></label><label><input type="checkbox" required/>Space is visible, clear and unoccupied</label></>}
    <button type="submit" className={button} disabled={!scene.data?.spectral_pack_revision||record.isPending}>Review pack ruling</button>
   </form>
   {draft&&<div><p>{draft.distance_feet} feet. No spell slot is spent by this ruling.</p><button type="button" className={button} onClick={()=>record.mutate(draft)} disabled={record.isPending}>Confirm pack ruling</button><button type="button" className={button} onClick={()=>setDraft(undefined)} disabled={record.isPending}>Cancel pack ruling</button></div>}
   {record.isSuccess&&<p role="status">Pack ruling recorded.</p>}{record.isError&&<p role="alert">Pack ruling unavailable. Refresh the current position.</p>}
  </>}
 </section>;
}
