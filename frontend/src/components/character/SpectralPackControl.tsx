import {useState,type FormEvent} from 'react';
import {useMutation,useQuery,useQueryClient} from '@tanstack/react-query';
import {apiFetch} from '../../api/client';
import {buildCampaignPath} from '../../api/routes';

type Scene={actor_id:string;location_id:string|null;spectral_pack_revision?:string;spectral_pack_cast?:string;spectral_pack_creatures?:{id:string;name:string}[]};
type Ruling={actor_id:string;location_id:string;revision:string;distance_feet:number;cast_id?:string;form?:string;visible?:boolean;unoccupied?:boolean;clear_path?:boolean;travel_feet?:number;creature_ids?:string[]};
const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';

export function SpectralPackControl({campaignId,actorId}:{campaignId:string;actorId:string}){
 const client=useQueryClient();
 const [open,setOpen]=useState(false);
 const [mode,setMode]=useState<'place'|'measure'|'move'>('place');
 const [draft,setDraft]=useState<Ruling>();
 const scene=useQuery({queryKey:['campaign',campaignId,'pack-scene',actorId],queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),enabled:open,gcTime:0,retry:false});
 const record=useMutation({mutationFn:(body:Ruling)=>apiFetch<null>(buildCampaignPath(campaignId,'rulings','spectral-pack'),{method:'POST',body}),onSuccess:()=>{setDraft(undefined);void client.invalidateQueries({queryKey:['campaign',campaignId]})}});
 function review(event:FormEvent<HTMLFormElement>){
  event.preventDefault();
  const from=scene.data;
  if(!from?.location_id||!from.spectral_pack_revision||from.actor_id!==actorId||(mode!=='place'&&!from.spectral_pack_cast))return;
  const data=new FormData(event.currentTarget);
  const destination={visible:true,clear_path:true,unoccupied:true};
  setDraft({actor_id:actorId,location_id:from.location_id,revision:from.spectral_pack_revision,distance_feet:Number(data.get('feet')),
   ...(mode==='place'?{form:String(data.get('form')),...destination}:{cast_id:from.spectral_pack_cast}),
   ...(mode==='move'?{travel_feet:Number(data.get('travel')),creature_ids:data.getAll('creature').map(String),...destination}:{})});
  record.reset();
 }
 return <section aria-label="Conjure Animals spectral pack" className="mt-3 space-y-2">
  <button type="button" className={button} aria-expanded={open} onClick={()=>setOpen(!open)}>Spectral pack ruling</button>
  {open&&<>
   <p>Place one Large intangible pack in a visible, unoccupied space within 60 feet. The caster gets Advantage on Strength saves within 5 feet only while the current measured distance is known. A move ruling names a visible, unoccupied destination within 30 feet of the pack and who is within 10 feet of it; you then move the pack with its move action. A ruling does not cast or move the pack.</p>
   {scene.data?.spectral_pack_cast&&<div>{([['measure','Measure range to current pack'],['move','Move the current pack']] as const).map(([value,label])=><label className="mr-3" key={value}><input type="checkbox" checked={mode===value} onChange={e=>{setMode(e.target.checked?value:'place');setDraft(undefined)}}/>{label}</label>)}</div>}
   <form className="space-y-2" onSubmit={review}>
    {mode==='move'&&<label>Pack move (feet)<input className={field} type="number" min={1} max={30} step={1} name="travel" required/></label>}
    <label>{mode==='move'?'Destination distance (feet)':'Pack distance (feet)'}<input className={field} type="number" min={0} max={mode==='place'?60:10000} step={1} name="feet" required/></label>
    {mode==='place'&&<label>Appearance<select className={field} name="form"><option value="wolves">Wolves</option><option value="serpents">Serpents</option><option value="birds">Birds</option></select></label>}
    {mode==='move'&&<fieldset><legend>Seen within 10 feet of the destination</legend>{(scene.data?.spectral_pack_creatures??[]).map(c=><label className="block" key={c.id}><input type="checkbox" name="creature" value={c.id}/>{c.name}</label>)}</fieldset>}
    {mode!=='measure'&&<label key={mode}><input type="checkbox" required/>Space is visible, clear and unoccupied</label>}
    <button type="submit" className={button} disabled={!scene.data?.spectral_pack_revision||record.isPending}>Review pack ruling</button>
   </form>
   {draft&&<div><p>{draft.travel_feet?`Move ${draft.travel_feet} feet to a space `:''}{draft.distance_feet} feet{draft.travel_feet?` away, with ${draft.creature_ids?.length??0} seen creatures within 10 feet`:''}. No spell slot is spent by this ruling.</p><button type="button" className={button} onClick={()=>record.mutate(draft)} disabled={record.isPending}>Confirm pack ruling</button><button type="button" className={button} onClick={()=>setDraft(undefined)} disabled={record.isPending}>Cancel pack ruling</button></div>}
   {record.isSuccess&&<p role="status">Pack ruling recorded.</p>}{record.isError&&<p role="alert">Pack ruling unavailable. Refresh the current position.</p>}
  </>}
 </section>;
}
