import {useState,type FormEvent} from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
type ReadRuling={profile:'illusory-script-read-v1';location_id:string;item_id:string;readable:boolean;distance_feet:number;clear_path:boolean;effect_known:boolean};
type Scene={actor_id:string;location_id:string|null};
export function ScriptReadControl({campaignId,actorId}:{campaignId:string;actorId:string}) {
 const client=useQueryClient();
 const [open,setOpen]=useState(false);
 const [draft,setDraft]=useState<ReadRuling>();
 const scene=useQuery({queryKey:['campaign',campaignId,'script-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),enabled:open,retry:false,gcTime:0});
 const record=useMutation({mutationFn:(ruling:ReadRuling)=>apiFetch<null>(buildCampaignPath(campaignId,'character','illusory-script-read'),{method:'PUT',body:{actor_id:actorId,ruling}}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 function review(event:FormEvent<HTMLFormElement>){
  event.preventDefault();
  if(!scene.data?.location_id||scene.data.actor_id!==actorId)return;
  const data=new FormData(event.currentTarget);
  setDraft({profile:'illusory-script-read-v1',location_id:scene.data.location_id,item_id:String(data.get('item')).trim(),distance_feet:Number(data.get('distance')),readable:data.get('readable')==='on',clear_path:data.get('path')==='on',effect_known:data.get('effect')==='on'});
  record.reset();
 }
 return <section aria-label="Illusory Script reading ruling" className="mt-3 space-y-2">
 <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>Illusory Script reading</button>
 {open&&<>
  <p>Choose an actual known written item in the reader's scene. Record the reader's current measured distance and clear path. Outside encounters, Truesight within range reveals the original; a qualified Dispel Magic can select that specific effect only when the effect is actually known to the caster. Refresh the ruling if the reader, holder, or item changes. This ruling does not cast either spell.</p>
  <form className="space-y-2" onSubmit={review}>
    <label>Known written item ID<input className={field} name="item" required/></label>
    <label>Measured reading distance (feet)<input className={field} name="distance" type="number" min={0} step={1} required/></label>
    <label className="block"><input name="readable" type="checkbox"/>Actually physically readable</label>
    <label className="block"><input name="path" type="checkbox"/>Clear path to the writing</label>
    <label className="block"><input name="effect" type="checkbox"/>Specific magical effect known to actor</label>
    <button type="submit" className={button} disabled={!scene.data?.location_id||record.isPending}>Review reading ruling</button>
  </form>
  {draft&&<div><p>{draft.distance_feet} feet; {draft.readable?'readable':'not readable'}; {draft.clear_path?'clear path':'path blocked'}; {draft.effect_known?'effect known':'effect unknown'}.</p><button type="button" className={button} disabled={record.isPending} onClick={()=>record.mutate(draft)}>Confirm reading ruling</button><button type="button" className={button} onClick={()=>setDraft(undefined)}>Cancel reading ruling</button></div>}
  {record.isSuccess&&<p role="status">Reading ruling recorded.</p>}
  {record.isError&&<p role="alert">Reading ruling unavailable. Refresh the actual scene and item.</p>}
 </>}
 </section>;
}
