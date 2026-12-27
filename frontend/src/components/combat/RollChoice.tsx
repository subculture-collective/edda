import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { previewCharacterAction } from '../../api/characters';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import type { TurnResponse } from '../../api/types';
import type { CharacterSheetProjection, Encounter, RollWindow } from '../../api/types';
import { ActionPreviewPanel } from '../character/ActionPreviewPanel';

const labels: Record<string, string> = {
 'bardic-inspiration': 'Add my Bardic Inspiration die',
 'peerless-skill': 'Add my Bardic Inspiration die with Peerless Skill',
 'tactical-mind': 'Add 1d10 with Tactical Mind',
 'dark-ones-own-luck': 'Add 1d10 with Dark One’s Own Luck',
 'boon-of-fate': 'Add 2d4 with Improve Fate',
 'boon-of-combat-prowess': 'Hit instead with Peerless Aim',
 'stroke-of-luck': 'Turn the d20 into a 20 with Stroke of Luck',
 'heroic-inspiration': 'Reroll the d20 with Heroic Inspiration',
 'seeking-spell': 'Reroll the d20 with Seeking Spell (1 Sorcery Point)',
 'seeking-first': 'Reroll the first d20 with Seeking Spell (1 Sorcery Point)',
 'seeking-second': 'Reroll the second d20 with Seeking Spell (1 Sorcery Point)',
 accept: 'Accept the failure',
};

/** A failed roll of the player's own waits for a feature that acts on it, so every other action does too. Previewing a choice spends nothing. */
export function RollChoice({ campaignId, actorId, sheet, encounter, roll }: {
 readonly campaignId: string;
 readonly actorId: string;
 readonly sheet: CharacterSheetProjection;
 readonly encounter: Encounter;
 readonly roll: RollWindow;
}) {
 const [selection, setSelection] = useState('');
 if (roll.action === 'spell-attack' || roll.action === 'spell-damage') return <SeekingRollChoice campaignId={campaignId} actorId={actorId} roll={roll} encounter={encounter} />;
 const target = encounter.actors.find(actor => actor.id === roll.target_id);
 const status = roll.attack
  ? `Your ${roll.attack.weapon} attack against ${target?.name ?? 'the foe'} missed (total ${roll.attack.total}). Choose a feature that acts on the miss, or accept it; nothing that follows the miss has happened yet.`
  : `Your ${roll.action === 'hide' ? 'Hide' : roll.action === 'sleight' ? 'Sleight of Hand' : roll.action} check failed (total ${roll.check?.total ?? 0}). Choose a feature that acts on the failed check, or accept it; the failure has not applied yet.`;
 return <section aria-label="Failed roll choice" className="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden">
  <div className="min-h-0 flex-1 overflow-y-auto">
   <p role="status" className="text-sm text-champagne">{status}</p>
   {selection && <ActionPreviewPanel key={selection} campaignId={campaignId} actorId={actorId} sheet={sheet} initialSelection={selection} />}
  </div>
  {!selection && <div className="flex shrink-0 flex-col gap-2">
   {roll.options.map(option => <button key={option} type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(`combat-roll-choice:${option}`)}>{labels[option] ?? option}</button>)}
  </div>}
 </section>;
}

// A spell decision is not a new cast or a generic action selection. Use its
// own explicit preview and confirmation, with the same durable action ID.
function SeekingRollChoice({ campaignId, actorId, roll, encounter }: {readonly campaignId:string; readonly actorId:string; readonly roll:RollWindow; readonly encounter:Encounter}) {
 const client=useQueryClient();
 const empowered=roll.action==='spell-damage';
 const feature=empowered?'Empowered Spell':'Seeking Spell';
 const [indices,setIndices]=useState<number[]>([]);
 const damageDice=roll.attack?.damage_dice??[];
 const limit=roll.empowered?.limit??0;
 const genericKey=`edda:prepared-action:${campaignId}:${actorId}`;
 const key=`edda:${empowered?"empowered":"seeking"}-decision:${campaignId}:${actorId}:${roll.empowered?.cast_id??roll.seeking?.cast_id??""}`;
 const [choice,setChoice]=useState('');
 const [pending,setPending]=useState<PreparedAction|null>(()=> {
  try {const req=JSON.parse(sessionStorage.getItem(key)??'null') as PreparedAction|null; return req?.intent.kind==='combat-roll-choice'&&(roll.options.includes(req.intent.entry_id??'')||(empowered&&req.intent.entry_id?.startsWith('empowered-spell:')))?req:null} catch{return null}
 });
 const restored=useRef(pending?.action_id);
 const clear=useCallback(()=>{setPending(null);restored.current=undefined;try{const saved=JSON.parse(sessionStorage.getItem(key)??'null') as PreparedAction|null;const generic=JSON.parse(sessionStorage.getItem(genericKey)??'null') as PreparedAction|null;sessionStorage.removeItem(key);if(saved&&generic?.action_id===saved.action_id)sessionStorage.removeItem(genericKey)}catch{/* In-memory recovery. */}},[key,genericKey]);
 const finish=useCallback((result:TurnResponse)=>{clear();publishConfirmedAction(campaignId,result,`Confirm ${feature} decision`);void client.invalidateQueries({queryKey:['campaign',campaignId]})},[campaignId,clear,client,feature]);
 useEffect(()=>{if(!pending||restored.current!==pending.action_id)return;let active=true;void readActionReceipt(campaignId,pending.action_id).then(receipt=>{if(active&&restored.current===pending.action_id&&receipt?.result)finish(receipt.result)}).catch(()=>{/* Keep the request for retry. */});return()=>{active=false}},[campaignId,pending,finish]);
 const preview=useMutation({mutationFn:(entry:string)=>previewCharacterAction(campaignId,{actor_id:actorId,kind:'combat-roll-choice',entry_id:entry})});
 const confirm=useMutation({mutationFn:(req:PreparedAction)=>confirmCharacterAction(campaignId,req),onSuccess:finish,onError:error=>{if(error instanceof APIError&&error.status===409&&error.message.includes('refresh')){clear();preview.reset();setChoice('')}}});
 const target=encounter.actors.find(a=>a.id===roll.target_id);
 const p=preview.data;
 const button='hud-btn hud-btn-primary min-h-11';
 return <section aria-label={empowered?"Spell damage choice":"Failed roll choice"} className="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden">
  <div className="min-h-0 flex-1 space-y-2 overflow-y-auto">
   {empowered?<><p role="status" className="text-sm text-champagne">Your {roll.attack?.weapon} hit {target?.name??'the foe'}. Original {roll.attack?.damage_type} damage dice: {damageDice.join(', ')}. Select up to {limit} dice to reroll for one Sorcery Point, keeping every new face. No damage has applied yet.</p>
   {!choice&&!pending&&<fieldset><legend>Original damage dice</legend>{damageDice.map((face,i)=><label key={i} className="flex items-center gap-2 min-h-11"><input type="checkbox" checked={indices.includes(i+1)} disabled={!indices.includes(i+1)&&indices.length>=limit} onChange={()=>setIndices(old=>old.includes(i+1)?old.filter(n=>n!==i+1):[...old,i+1].sort((a,b)=>a-b))}/>Die {i+1}: d{roll.empowered?.sides} = {face}</label>)}</fieldset>}</>:<p role="status" className="text-sm text-champagne">Your {roll.attack?.weapon} attack against {target?.name??'the foe'} missed (total {roll.attack?.total}). The original spell and Action are already paid; no damage has applied. {roll.attack?.d20s?.length===2&&`Original dice: first ${roll.attack.d20s[0]}, second ${roll.attack.d20s[1]}.`}</p>}
   {p?.available&&<><p>Preview ready. No action has been performed.</p><p>{p.options.join(' ')}</p><p>{p.costs.map(cost=>`${cost.resource_id}: ${cost.amount}`).join(', ')}</p></>}
   {p&&!p.available&&<p>{p.reason}</p>}
   {preview.isError&&<p role="alert">Could not preview this decision.</p>}
   {confirm.isError&&<p role="alert">{pending?'Could not confirm delivery. Retry the same action.':'The decision changed; choose again.'}</p>}
  </div>
  <div className="flex shrink-0 flex-col gap-2">
   {!choice&&!pending&&(empowered?<><button type="button" className={button} disabled={!indices.length} onClick={()=>setChoice(`empowered-spell:${indices.join(',')}`)}>Reroll selected damage dice (1 Sorcery Point)</button><button type="button" className={button} onClick={()=>setChoice('empowered-accept')}>Accept original damage</button></>:roll.options.map(option=><button key={option} type="button" className={button} onClick={()=>setChoice(option)}>{labels[option]??option}</button>))}
   {choice&&!pending&&<><button type="button" className={button} disabled={preview.isPending} onClick={()=>preview.mutate(choice)}>Preview action</button><button type="button" className={button} onClick={()=>{setChoice('');preview.reset()}}>Cancel choice</button></>}
   {(pending||p?.available)&&<button type="button" className={button} disabled={confirm.isPending} onClick={()=>{
     if(pending){restored.current=undefined;confirm.mutate(pending);return}
     if(!p)return;
     const req:PreparedAction={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent};
     setPending(req);try{sessionStorage.setItem(key,JSON.stringify(req));sessionStorage.setItem(genericKey,JSON.stringify(req))}catch{/* In-memory recovery. */}
     confirm.mutate(req)
   }}>{pending?'Retry same action':'Confirm action'}</button>}
  </div>
 </section>
}
