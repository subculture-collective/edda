import { useEffect, useRef, useState } from 'react';
import { APIError, apiFetch } from '../../api/client';
import { buildCampaignPath } from '../../api/routes';
import type { SheetVessel } from '../../api/types';

const button = 'min-h-11 rounded border border-gold px-3 text-gold disabled:opacity-50';
const picker = 'block min-h-11 w-full rounded border border-pewter bg-midnight px-2';
const isID = (id: unknown): id is string => typeof id === 'string' &&
  /^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(id) && id !== '00000000-0000-0000-0000-000000000000';

type Scope = { vessel_id: string; actor_id: string; shore_id: string; deck_id: string; vessel_revision: number };
type Directions = { gangway_present: boolean; shore_to_deck: boolean; deck_to_shore: boolean };
type Policy = Directions & { policy_revision: number };
type View = { scope: Scope; policy: Policy | null };
type Draft = { previous: View; directions: Directions };
type Choice = '' | 'yes' | 'no';

function sameScope(a: Scope, b: Scope) {
  return a.vessel_id === b.vessel_id && a.actor_id === b.actor_id && a.shore_id === b.shore_id &&
    a.deck_id === b.deck_id && a.vessel_revision === b.vessel_revision;
}
function sameDirections(a: Directions, b: Directions) {
  return a.gangway_present === b.gangway_present && a.shore_to_deck === b.shore_to_deck && a.deck_to_shore === b.deck_to_shore;
}
function samePolicy(a: Policy | null, b: Policy | null) {
  return a === null || b === null ? a === b : a.policy_revision === b.policy_revision && sameDirections(a,b);
}
function decode(raw: unknown, actor: string, vessel: string): View | undefined {
  if (!raw || typeof raw !== 'object') return undefined;
  const v = raw as Partial<View>;
  const s = v.scope;
  const p = v.policy;
  if (!s || s.actor_id !== actor || s.vessel_id !== vessel || !isID(s.shore_id) || !isID(s.deck_id) ||
    s.shore_id === s.deck_id || !Number.isSafeInteger(s.vessel_revision) || s.vessel_revision < 1) return undefined;
  if (p === null) return {scope:s,policy:null};
  if (!p || !Number.isSafeInteger(p.policy_revision) || p.policy_revision < 1 ||
    typeof p.gangway_present !== 'boolean' || typeof p.shore_to_deck !== 'boolean' || typeof p.deck_to_shore !== 'boolean' ||
    (!p.gangway_present && (p.shore_to_deck || p.deck_to_shore))) return undefined;
  return {scope:s,policy:p};
}
function describe(value: Directions) {
  if (!value.gangway_present) return 'No gangway present. Both directions closed.';
  return 'Gangway present. Shore to deck: ' + (value.shore_to_deck ? 'allowed' : 'closed') +
    '. Deck to shore: ' + (value.deck_to_shore ? 'allowed' : 'closed') + '.';
}
function DirectionChoice({label,value,onChange,disabled}:{
  label:string; value:Choice; onChange:(value:Choice)=>void; disabled:boolean;
}){
  return <label className="block">{label}<select className={picker} value={value} disabled={disabled}
    onChange={event => {
      const choice = event.target.value;
      if (choice === '' || choice === 'yes' || choice === 'no') onChange(choice);
    }}>
    <option value="">Choose explicitly</option><option value="yes">Yes</option><option value="no">No</option>
  </select></label>;
}

export function VesselGangwayAccessControl({campaignId,actorId,vessels}:{
  campaignId:string;actorId:string;vessels:readonly SheetVessel[];
}){
  const eligible=vessels.filter(v=>!v.party&&isID(v.id)&&!!v.name.trim()&&
    (v.berth==='berthed'||v.berth==='berthed-abundant'));
  if(!isID(actorId)||!eligible.length)return null;
  return <GangwayForm key={campaignId+':'+actorId+':'+JSON.stringify(eligible.map(v=>[v.id,v.name]))}
    campaignId={campaignId} actorId={actorId} vessels={eligible}/>;
}

function GangwayForm({campaignId,actorId,vessels}:{campaignId:string;actorId:string;vessels:SheetVessel[]}){
  const [vesselId,setVesselId]=useState('');
  const [view,setView]=useState<View>();
  const [draft,setDraft]=useState<Draft>();
  const [present,setPresent]=useState<Choice>('');
  const [forward,setForward]=useState<Choice>('');
  const [reverse,setReverse]=useState<Choice>('');
  const [busy,setBusy]=useState(false);
  const [message,setMessage]=useState('');
  const pending=useRef<AbortController|undefined>(undefined);
  useEffect(()=>()=>pending.current?.abort(),[]);
  const vessel=vessels.find(v=>v.id===vesselId);
  const contradiction=present==='no'&&(forward==='yes'||reverse==='yes');
  const canReview=!!view&&!!present&&!!forward&&!!reverse&&!contradiction&&!busy;
  const path=(id:string)=>buildCampaignPath(campaignId,'transport','vessels',id,'gangway-access');
  const actor='?'+new URLSearchParams({actor_id:actorId});
  const clear=()=>{setDraft(undefined);setPresent('');setForward('');setReverse('');};
  async function read(id:string,signal:AbortSignal){
    return decode(await apiFetch<unknown>(path(id)+actor,{cache:'no-store',signal}),actorId,id);
  }
  async function run(id:string,reviewed?:Draft){
    if(pending.current)return;
    const controller=new AbortController();
    const {signal}=controller;
    pending.current=controller;
    setBusy(true);setView(undefined);setMessage('');clear();
    try{
      const fresh=await read(id,signal);
      if(signal.aborted)return;
      if(!fresh){setMessage('No current owned shore and deck were confirmed. Nothing was sent.');return;}
      setView(fresh);
      if(!reviewed)return;
      if(!sameScope(fresh.scope,reviewed.previous.scope)||!samePolicy(fresh.policy,reviewed.previous.policy)){
        setMessage('The shore, deck, vessel revision or ruling changed. Nothing was sent. Check and review again.');return;
      }
      const expected=fresh.policy?.policy_revision??0;
      let acknowledged=false;
      let refused=false;
      try{
        const response=decode(await apiFetch<unknown>(path(id),{
          method:'PUT',cache:'no-store',signal,
          body:{...reviewed.previous.scope,...reviewed.directions,event_id:crypto.randomUUID(),expected_policy_revision:expected},
        }),actorId,id);
        acknowledged=!!response?.policy&&sameScope(response.scope,fresh.scope)&&
          response.policy.policy_revision===expected+1&&sameDirections(response.policy,reviewed.directions);
      }catch(error){
        refused=error instanceof APIError&&[400,401,403,404,409,422].includes(error.status);
      }
      const current=await read(id,signal).catch(()=>undefined);
      if(signal.aborted)return;
      setView(current&&sameScope(current.scope,fresh.scope)?current:undefined);
      setMessage(acknowledged?'The server acknowledged the reviewed gangway ruling.'
        :refused?'The reviewed gangway ruling was refused. No retry was sent.'
          :'Delivery was not confirmed. Readback does not say who recorded a ruling. No retry was sent.');
    }catch{
      if(!signal.aborted)setMessage('Gangway scope could not be checked. Nothing was sent.');
    }finally{
      if(!signal.aborted)setBusy(false);
      pending.current=undefined;
    }
  }
  return <section aria-label="Private directional gangway ruling" className="my-3 space-y-2">
    <h4>Private directional gangway ruling</h4>
    <p>Record a GM ruling for the current identified shore and deck. This does not board, move, or establish occupancy for anyone.</p>
    <label>Individually owned vessel for gangway
      <select className={picker} value={vesselId} disabled={busy} onChange={event=>{
        setVesselId(event.target.value);setView(undefined);setMessage('');clear();
      }}>
        <option value="" disabled>Choose a berthed vessel</option>
        {vessels.map(v=><option key={v.id} value={v.id}>{v.name} ({v.row}, {v.id.slice(-8)})</option>)}
      </select>
    </label>
    <button className={button} type="button" disabled={!vessel||busy} onClick={()=>vessel&&void run(vessel.id)}>Check gangway ruling</button>
    {busy&&<p role="status">Checking exact shore and deck scope…</p>}
    {message&&<p role="status">{message}</p>}
    {view&&<p>{view.policy?'Last checked ruling: '+describe(view.policy):'No gangway ruling was confirmed for this shore and deck.'}</p>}
    {view&&!draft&&<fieldset disabled={busy} className="space-y-2">
      <DirectionChoice label="Physical gangway present" value={present} onChange={setPresent} disabled={busy}/>
      <DirectionChoice label="Shore to deck allowed" value={forward} onChange={setForward} disabled={busy}/>
      <DirectionChoice label="Deck to shore allowed" value={reverse} onChange={setReverse} disabled={busy}/>
      {contradiction&&<p>An absent gangway cannot allow passage in either direction.</p>}
      <button className={button} type="button" disabled={!canReview} onClick={()=>setDraft({previous:view,directions:{
        gangway_present:present==='yes',shore_to_deck:forward==='yes',deck_to_shore:reverse==='yes',
      }})}>Review gangway ruling</button>
    </fieldset>}
    {draft&&vessel&&<div role="group" aria-label="Review exact directional gangway ruling" className="space-y-2">
      <p>{vessel.name} ({draft.previous.scope.vessel_id}). Actor {draft.previous.scope.actor_id}. Shore {draft.previous.scope.shore_id}, deck {draft.previous.scope.deck_id}, vessel revision {draft.previous.scope.vessel_revision}. Prior ruling revision {draft.previous.policy?.policy_revision??0}.</p>
      <p>{describe(draft.directions)}</p>
      <button className={button} type="button" disabled={busy} onClick={()=>void run(vessel.id,draft)}>Confirm gangway ruling</button>
      <button className={button} type="button" onClick={()=>setDraft(undefined)}>Cancel gangway ruling</button>
    </div>}
  </section>;
}
