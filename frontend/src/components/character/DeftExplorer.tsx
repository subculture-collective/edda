import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import { APIError } from '../../api/client';
import type { TurnResponse } from '../../api/types';

export function DeftExplorer({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const key = `edda:deft-explorer:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try {
      const stored = JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null;
      return stored?.intent.actor_id === actorId && stored.intent.kind === 'ranger-deft-choice' ? stored : null;
    } catch { return null; }
  });
  const [restoreId, setRestoreId] = useState(pending?.action_id);
  const [saved,setSaved] = useState<TurnResponse>();
  const [skill,setSkill] = useState('');
  const [first,setFirst] = useState('');
  const [second,setSecond] = useState('');
  const prepare = (entry_id?: string) => previewCharacterAction(campaignId,{ actor_id: actorId, kind:'ranger-deft-choice', ...(entry_id ? {entry_id}: {}) });
  const choices=useQuery({queryKey:['campaign',campaignId,'deft-explorer',actorId],queryFn:()=>prepare(),enabled:!pending&&!saved});
  const preview=useMutation({mutationFn:prepare});
  function clear() {
    setPending(null); setRestoreId(undefined);
    try {sessionStorage.removeItem(key);} catch { /* In-memory retry is available. */ }
  }
  function finish(result: TurnResponse) {
    clear(); setSaved(result);preview.reset();
    publishConfirmedAction(campaignId,result,'Confirm Deft Explorer');
    void client.invalidateQueries({queryKey:['campaign',campaignId]});
  }
  useEffect(()=>{
    if (!restoreId) return;
    let active=true;
    void readActionReceipt(campaignId,restoreId).then(receipt=>{
      if(active&&receipt?.result)finish(receipt.result);
    }).catch(()=>{ /* Keep the original request available for retry. */ });
    return ()=>{active=false};
    // Recover once per stored action ID.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  },[campaignId,restoreId]);
  const confirm=useMutation({mutationFn:(request:PreparedAction)=>confirmCharacterAction(campaignId,request),onSuccess:finish,
    onError:error=>{if(error instanceof APIError&&error.status===409){clear();preview.reset();void choices.refetch();}}});
  const skills=choices.data?.options?.filter(o=>o.startsWith('skill/')).map(o=>o.slice(6))??[];
  const languages=choices.data?.options?.filter(o=>o.startsWith('language-'))??[];
  const p=preview.data;
  const change=(setter:(value:string)=>void,value:string)=>{setter(value);preview.reset();};
  return <section className="space-y-2 mb-3" aria-label="Deft Explorer">
    {saved && <p aria-label="Saved Deft Explorer receipt">{saved.narrative}</p>}
    {!saved&&!pending&&choices.data&&skills.length===0&&<p>{choices.data.reason}</p>}
    {!saved&&!pending&&skills.length>0&&<>
      <label className="block">Expertise skill<select value={skill} onChange={e=>change(setSkill,e.target.value)} className="block max-w-full min-h-11 bg-midnight text-champagne" ><option value="">Choose skill</option>{skills.map(s=><option key={s}>{s}</option>)}</select></label>
      <label className="block">First language<select value={first} onChange={e=>change(setFirst,e.target.value)} className="block max-w-full min-h-11 bg-midnight text-champagne"><option value="">Choose language</option>{languages.filter(l=>l!==second).map(l=><option key={l} value={l}>{l.slice(9).replaceAll('-',' ')}</option>)}</select></label>
      <label className="block">Second language<select value={second} onChange={e=>change(setSecond,e.target.value)} className="block max-w-full min-h-11 bg-midnight text-champagne"><option value="">Choose language</option>{languages.filter(l=>l!==first).map(l=><option key={l} value={l}>{l.slice(9).replaceAll('-',' ')}</option>)}</select></label>
      <button type="button" className="min-h-11 text-gold" disabled={!skill||!first||!second||first===second||preview.isPending} onClick={()=>preview.mutate(`deft-explorer/${skill}/${first}/${second}`)}>Preview Deft Explorer</button>
      {p&&<><p role="status">{p.available?p.options.join(' '):p.reason}</p><button type="button" className="min-h-11 text-gold" onClick={()=>preview.reset()}>Cancel Deft Explorer</button>
        {p.available&&<button type="button" className="min-h-11 text-gold" onClick={()=>{const request={action_id:crypto.randomUUID(),expected_revision:p.expected_revision,intent:p.intent};setPending(request);try{sessionStorage.setItem(key,JSON.stringify(request));}catch{/* In-memory retry. */}confirm.mutate(request);}}>Confirm Deft Explorer</button>}</>}
      {preview.isError&&<p role="alert">Could not preview Deft Explorer.</p>}
    </>}
    {pending&&<button type="button" className="min-h-11 text-gold" disabled={confirm.isPending} onClick={()=>{setRestoreId(undefined);confirm.mutate(pending);}}>Retry Deft Explorer</button>}
    {confirm.isError&&<p role="alert">{pending?'Could not confirm delivery. Retry the same Deft Explorer choice.':'Choice changed. Preview again.'}</p>}
  </section>;
}
