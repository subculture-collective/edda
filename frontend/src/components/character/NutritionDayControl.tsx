import { useState, type FormEvent } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';

interface NutritionPlan {
  revision: string;
  day: number;
  seconds_remaining: number;
  zero_streak: number;
  tracked: boolean;
  last_reason?: string;
  rations: { id:string;name:string;quantity:number }[];
}
interface Scene { actor_id:string;location_id:string|null;nutrition?:NutritionPlan }
interface Declaration {
  actor_id:string;location_id:string;revision:string;portion_quarters:number;whole_day:true;
  item_id?:string;discard_remaining?:true;
}
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';

export function NutritionDayControl({campaignId,actorId}:{campaignId:string;actorId:string}){
  const client=useQueryClient();
  const [portion,setPortion]=useState('');
  const [draft,setDraft]=useState<{body:Declaration;day:number;seconds:number}>();
  const scene=useQuery({
    queryKey:['campaign',campaignId,'gm-scene',actorId],
    queryFn:()=>apiFetch<Scene>(buildCampaignPath(campaignId,'rulings','scene')+'?actor_id='+encodeURIComponent(actorId)),
    retry:false,gcTime:0,
  });
  const save=useMutation({
    mutationFn:(d:Declaration)=>apiFetch<{reason:string}>(buildCampaignPath(campaignId,'rulings','nutrition-day'),{method:'POST',body:d}),
    retry:false,onSuccess:()=>{
      setDraft(undefined);setPortion('');
      void client.invalidateQueries({queryKey:['campaign',campaignId]});
    },
  });
  if(scene.isPending)return null;
  if(scene.isError||scene.data.actor_id!==actorId||!scene.data.location_id||!scene.data.nutrition)return null;
  const plan=scene.data.nutrition,location=scene.data.location_id;
  function review(event:FormEvent<HTMLFormElement>){
    event.preventDefault();
    const data=new FormData(event.currentTarget);
    const num=Number(portion);
    if(!portion||data.get('whole_day')!=='yes'||num<0||num>4)return;
    const item=plan.rations.find(r=>r.id===data.get('ration'));
    if(num>0&&!item)return;
    if(num>0&&num<4&&data.get('discard')!=='yes')return;
    save.reset();
    setDraft({day:plan.day,seconds:plan.seconds_remaining,body:{actor_id:actorId,location_id:location,revision:plan.revision,portion_quarters:num,whole_day:true,
      ...(num>0&&{item_id:item?.id}),...(num>0&&num<4&&{discard_remaining:true})}});
  }
  return <section aria-label="Daily food settlement" className="my-3 space-y-3 text-sm">
    <h3 className="font-semibold">Daily food settlement</h3>
    <p>Campaign day {plan.day}. {plan.zero_streak} consecutive completed days without food.</p>
    {plan.tracked&&<p>The tracked day's food must be settled before advancing past midnight.</p>}
    {plan.last_reason&&<p>Last private food receipt: {plan.last_reason}</p>}
    {save.isSuccess&&<p role="status">{save.data.reason}</p>}
    {draft?<div className="space-y-2">
      <p>Settle all food for day {draft.day}: {draft.body.portion_quarters===0?'no food eaten':`eat ${draft.body.portion_quarters}/4 of one actual day package`}.
       {draft.body.discard_remaining&&` Discard the remaining ${4-draft.body.portion_quarters}/4.`} Advance exactly to next midnight ({draft.seconds} seconds). Less than half but more than zero requires DC 10 Constitution. No food for five consecutive days automatically gains one Exhaustion level.</p>
      {save.isError&&<p role="alert">Delivery unconfirmed. Retry this exact confirmation to recover the saved receipt without consuming another ration.</p>}
      <button type="button" className={button} disabled={save.isPending} onClick={()=>save.mutate(draft.body)}>{save.isError?'Retry same confirmation':'Confirm food day'}</button>
      <button type="button" className={button} disabled={save.isPending} onClick={()=>{setDraft(undefined);if(save.isError)void client.invalidateQueries({queryKey:['campaign',campaignId]});}}>{save.isError?'Dismiss review (does not undo)':'Cancel food day'}</button>
    </div>:<form className="space-y-2" onSubmit={review}>
      <label className="block">Whole day's food<select className={field} required value={portion} onChange={e=>{setPortion(e.target.value);save.reset()}}>
        <option value="">Choose actual intake</option><option value="0">No food eaten</option>
        {!!plan.rations.length&&<><option value="1">Quarter of daily ration</option><option value="2">Half of daily ration</option><option value="3">Three quarters of daily ration</option><option value="4">Full daily ration</option></>}
      </select></label>
      {!!portion&&Number(portion)>0&&<label className="block">Known carried day-ration package<select name="ration" required className={field}>
        <option value="">Choose package</option>{plan.rations.map(r=><option key={r.id} value={r.id}>{r.name} ({r.quantity})</option>)}</select></label>}
      {!!portion&&Number(portion)>0&&Number(portion)<4&&<label className="block"><input name="discard" type="checkbox" value="yes" required/> The remainder was discarded, not retained</label>}
      <label className="block"><input name="whole_day" type="checkbox" value="yes" required/> Adjudicated complete intake for the current day with stable known Small or Medium size</label>
      <button className={button} type="submit">Review food day</button>
    </form>}
  </section>;
}
