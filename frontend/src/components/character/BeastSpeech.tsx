import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { apiFetch } from '../../api/client';
import type { CheckReceipt } from '../../api/types';
import { LuckLine } from './LuckLine';

type Choice = { target_id: string; name: string; expected_revision: string; influence: Record<string, string> };
type Request = { actor_id: string; target_id: string; action_id: string; expected_revision: string; skill?: string };
type Receipt = { action_id: string; response: string; perceptions?: string[]; check?: Pick<CheckReceipt, 'total' | 'luck'> };

export function BeastSpeech({ campaignId, actorId, active }: { campaignId: string; actorId: string; active: boolean }) {
  const path = '/campaigns/' + campaignId + '/character/beast-speech';
  const cache = useQueryClient();
  const key = 'beast-speech:last:' + campaignId + ':' + actorId;
  const query = useQuery({ queryKey: ['campaign', campaignId, 'speech-beasts', actorId], queryFn: () => apiFetch<Choice[]>(path + '?actor_id=' + actorId), enabled: active, retry: false, gcTime: 0 });
  const [target, setTarget] = useState('');
  const [skill, setSkill] = useState('');
  const [draft, setDraft] = useState<Request>();
  const [receipt, setReceipt] = useState(() => sessionStorage.getItem(key) ?? '');
  const receiptKey = (id: string) => ['campaign', campaignId, 'beast-speech-receipt', actorId, id];
  const read = (id: string) => apiFetch<Receipt | null>(path + '?actor_id=' + actorId + '&action_id=' + id);
  const recovered = useQuery({ queryKey: receiptKey(receipt), queryFn: () => read(receipt), enabled: !!receipt, retry: false, gcTime: 0 });
  const confirmed = (r: Receipt) => { cache.setQueryData(receiptKey(r.action_id), r); setDraft(undefined); void query.refetch(); };
  const confirm = useMutation({
    mutationFn: (body: Request) => apiFetch<Receipt>(path, { method: 'POST', body }),
    onSuccess: confirmed,
    onError: async (_, r) => { try { const saved = await read(r.action_id); if (saved) confirmed(saved); } catch { /* Retry the same prepared request. */ } },
  });
  const picked = query.data?.find(c => c.target_id === target);
  const result = recovered.data;
  if (!active && !result) return null;
  return <section aria-label="Speak with Animals" className="my-3 space-y-2">
    <h3 className="font-semibold">Speak with Animals</h3>
    {active && (!query.data?.length ? <p>No known Beast with a ruled conversation is available here.</p> : <>
      <label className="block">Beast
        <select value={target} onChange={e => { setTarget(e.target.value); setSkill(''); }} disabled={!!draft}>
          <option value="">Choose a known Beast</option>
          {query.data.map(c => <option key={c.target_id} value={c.target_id}>{c.name}</option>)}
        </select>
      </label>
      {picked && <label className="block">Beast conversation
        <select value={skill} onChange={e => setSkill(e.target.value)} disabled={!!draft}>
          <option value="">Ask what it saw</option>
          {Object.entries(picked.influence).map(([k, label]) => <option key={k} value={k}>{k.replaceAll('-', ' ')}: {label}</option>)}
        </select>
      </label>}
      {!draft && <button type="button" disabled={!picked} onClick={() => {
        if (!picked) return;
        confirm.reset();
        setDraft({ actor_id: actorId, target_id: target, action_id: crypto.randomUUID(), expected_revision: picked.expected_revision, ...(skill ? { skill } : {}) });
      }}>Preview Beast conversation</button>}
      {draft && <>
        <p>{skill ? 'Confirm the GM-ruled Influence approach.' : 'Ask only for what this Beast is willing to share.'}</p>
        <button type="button" disabled={confirm.isPending} onClick={() => {
          sessionStorage.setItem(key, draft.action_id);
          setReceipt(draft.action_id);
          confirm.mutate(draft);
        }}>Confirm Beast conversation</button>
        <button type="button" disabled={confirm.isPending} onClick={() => { setDraft(undefined); confirm.reset(); void query.refetch(); }}>Cancel Beast conversation</button>
        {confirm.isError && <p role="alert">Conversation unconfirmed. Retry the same action or cancel to refresh.</p>}
      </>}
    </>)}
    {result && <div aria-label="Saved Beast conversation">
      {result.perceptions?.length ? result.perceptions.map((text, i) => <p key={i}>{text}</p>) : <p>The Beast did not share any observations.</p>}
      {result.check && <><p>Influence check: {result.check.total}</p><LuckLine luck={result.check.luck} /></>}
    </div>}
  </section>;
}
