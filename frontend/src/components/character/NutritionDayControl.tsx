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
  water_tracked?:boolean;
  goodberry_covered?:boolean;
  goodberry_partial?:boolean;
  waterskins?:{id:string;name:string;quantity:number}[];
  last_reason?: string;
  rations: { id:string;name:string;quantity:number }[];
}
interface Scene { actor_id:string;location_id:string|null;nutrition?:NutritionPlan }
interface Declaration {
  actor_id:string;location_id:string;revision:string;portion_quarters?:number;whole_day:true;goodberry_nourished?:true;
  water?:{pints:number;source?:string;available_pints?:number;waterskin_id?:string;fills?:number[];empty_before_after?:true};
  item_id?:string;discard_remaining?:true;
}
const field='block w-full min-h-11 rounded border border-pewter bg-midnight px-2';
const button='min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';

export function NutritionDayControl({campaignId,actorId}:{campaignId:string;actorId:string}){
  const client=useQueryClient();
  const [mode,setMode]=useState('food');
  const [water,setWater]=useState('');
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
      setDraft(undefined);setPortion('');setWater('');
      void client.invalidateQueries({queryKey:['campaign',campaignId]});
    },
  });
  if(scene.isPending)return null;
  if(scene.isError||scene.data.actor_id!==actorId||!scene.data.location_id||!scene.data.nutrition)return null;
  const plan=scene.data.nutrition,location=scene.data.location_id;
  const actualMode=plan.tracked&&plan.water_tracked?'both':plan.water_tracked&&mode==='food'?'water':plan.tracked&&mode==='water'?'both':mode;
  const food=actualMode!=='water',drink=actualMode!=='food';
  function review(event:FormEvent<HTMLFormElement>){
    event.preventDefault();
    const data=new FormData(event.currentTarget);
    const berry=portion==='berry',num=berry?4:Number(portion);
    if(food&&berry&&!plan.goodberry_covered)return;
    if(data.get('whole_day')!=='yes'||food&&(!portion||num<0||num>4))return;
    const item=plan.rations.find(r=>r.id===data.get('ration'));
    if(food&&!berry&&num>0&&!item)return;
    if(food&&num>0&&num<4&&data.get('discard')!=='yes')return;
    const pints=Number(water);
    let waterBody:Declaration['water'];
    if(drink){
      if(water===''||!Number.isInteger(pints)||pints<0||pints>8)return;
      waterBody={pints};
      if(pints>0){
        const source=String(data.get('source')??'').trim(),available=Number(data.get('available'));
        const skin=plan.waterskins?.find(r=>r.id===data.get('skin'));
        const fills=String(data.get('fills')??'').split(',').map(Number);
        if(!source||!skin||!Number.isInteger(available)||available<pints||fills.some(n=>!Number.isInteger(n)||n<1||n>4)||fills.reduce((a,b)=>a+b,0)!==pints||data.get('empty')!=='yes')return;
        waterBody={pints,source,available_pints:available,waterskin_id:skin.id,fills,empty_before_after:true};
      }
    }
    save.reset();
    setDraft({day:plan.day,seconds:plan.seconds_remaining,body:{actor_id:actorId,location_id:location,revision:plan.revision,whole_day:true,
      ...(food&&{portion_quarters:num}),...(food&&berry&&{goodberry_nourished:true}),...(food&&!berry&&num>0&&{item_id:item?.id}),...(food&&num>0&&num<4&&{discard_remaining:true}),...(waterBody&&{water:waterBody})}});
  }
  return <section aria-label="Daily food settlement" className="my-3 space-y-3 text-sm">
    <h3 className="font-semibold">Daily food and water settlement</h3>
    <p>Campaign day {plan.day}. {plan.zero_streak} consecutive completed days without food.</p>
    {plan.goodberry_covered&&<p>Actual Goodberry nourishment covers this entire day; no ration is required.</p>}
    {plan.goodberry_partial&&<p>Partial-day Goodberry nourishment is not a known ration fraction. Only an independently full ration can settle that food intake here.</p>}
    {plan.tracked&&<p>The tracked day's food must be settled before advancing past midnight.</p>}
    {plan.water_tracked&&<p>The tracked day’s water must also be settled before advancing past midnight.</p>}
    {plan.last_reason&&<p>Last private {plan.water_tracked?'intake':'food'} receipt: {plan.last_reason}</p>}
    {save.isSuccess&&<p role="status">{save.data.reason}</p>}
    {draft?<div className="space-y-2">
      <p>{draft.body.portion_quarters!==undefined&&<>Settle all food for day {draft.day}: {draft.body.goodberry_nourished?'actual full-day Goodberry nourishment (no ration)':draft.body.portion_quarters===0?'no food eaten':`eat ${draft.body.portion_quarters}/4 of one actual day package`}.
       {draft.body.discard_remaining&&` Discard the remaining ${4-(draft.body.portion_quarters??0)}/4.`} </>}{draft.body.water&&<>Settle all water for day {draft.day}: drank {draft.body.water.pints} of 8 required pints, {draft.body.water.pints<4?'automatic Exhaustion':draft.body.water.pints===8?'unlock dehydration recovery only':'no automatic gain'}. {draft.body.water.source&&`Actual source ${draft.body.water.source}; ${draft.body.water.fills?.join(', ')} pint fills, each fully drunk.`} </>} Advance exactly to next midnight ({draft.seconds} seconds). {draft.body.portion_quarters!==undefined&&<> For food, less than half but more than zero requires DC 10 Constitution. No food for five consecutive days automatically gains one Exhaustion level.</>}</p>
      {save.isError&&<p role="alert">Delivery unconfirmed. Retry this exact confirmation to recover the saved receipt without repeating the intake.</p>}
      <button type="button" className={button} disabled={save.isPending} onClick={()=>save.mutate(draft.body)}>{save.isError?'Retry same confirmation':draft.body.water?'Confirm daily intake':'Confirm food day'}</button>
      <button type="button" className={button} disabled={save.isPending} onClick={()=>{setDraft(undefined);if(save.isError)void client.invalidateQueries({queryKey:['campaign',campaignId]});}}>{save.isError?'Dismiss review (does not undo)':draft.body.water?'Cancel daily intake':'Cancel food day'}</button>
    </div>:<form className="space-y-2" onSubmit={review}>
      {(plan.waterskins!==undefined||plan.water_tracked)&&<label className="block">Daily intake records<select className={field} value={actualMode} onChange={e=>setMode(e.target.value)}>
        {!plan.water_tracked&&<option value="food">Food only</option>}{!plan.tracked&&<option value="water">Water only</option>}<option value="both">Food and water</option>
      </select></label>}
      {food&&<><label className="block">Whole day's food<select className={field} required value={portion} onChange={e=>{setPortion(e.target.value);save.reset()}}>
        <option value="">Choose actual intake</option>
        {plan.goodberry_covered?<option value="berry">Full day sustained by actual Goodberry</option>:<>
        {!plan.goodberry_partial&&<option value="0">No food eaten</option>}
        {!!plan.rations.length&&<>{!plan.goodberry_partial&&<><option value="1">Quarter of daily ration</option><option value="2">Half of daily ration</option><option value="3">Three quarters of daily ration</option></>}<option value="4">Full daily ration</option></>}</>}
      </select></label>
      {!!portion&&Number(portion)>0&&<label className="block">Known carried day-ration package<select name="ration" required className={field}>
        <option value="">Choose package</option>{plan.rations.map(r=><option key={r.id} value={r.id}>{r.name} ({r.quantity})</option>)}</select></label>}
      {!!portion&&Number(portion)>0&&Number(portion)<4&&<label className="block"><input name="discard" type="checkbox" value="yes" required/> The remainder was discarded, not retained</label>}</>}
      {drink&&<><label className="block">Whole day's water in pints<select className={field} value={water} required onChange={e=>setWater(e.target.value)}><option value="">Choose actual pints</option>{Array.from({length:9},(_,i)=>i).filter(i=>i===0||!!plan.waterskins?.length).map(i=><option key={i} value={i}>{i} pints</option>)}</select></label>
      {Number(water)>0&&<><label className="block">Actual potable source at this location<input className={field} name="source" required maxLength={100}/></label>
      <label className="block">Measured available source pints<input className={field} name="available" type="number" required min={Number(water)} max={100000}/></label>
      <label className="block">Known carried waterskin<select className={field} name="skin" required><option value="">Choose waterskin</option>{plan.waterskins?.map(r=><option key={r.id} value={r.id}>{r.name}</option>)}</select></label>
      <label className="block">Actual fills (1–4 pints each, comma separated)<input className={field} name="fills" required placeholder="4,4"/></label>
      <label className="block"><input type="checkbox" name="empty" value="yes" required/> Started and ended with an empty waterskin; each measured fill was fully drunk</label></>}</>}

      <label className="block"><input name="whole_day" type="checkbox" value="yes" required/> Adjudicated complete intake for the current day with stable known Small or Medium size</label>
      <button className={button} type="submit">{drink?'Review daily intake':'Review food day'}</button>
    </form>}
  </section>;
}
