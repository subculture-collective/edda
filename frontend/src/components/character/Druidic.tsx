import { useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { apiFetch } from '../../api/client';
import type { CheckReceipt } from '../../api/types';
import { LuckLine } from './LuckLine';

type Preview = { revision: string; knows_druidic: boolean; language_source?: { language: string; source_id: string }; text?: string[] };
type Receipt = { action_id: string; presence: boolean; written: boolean; text?: string[]; check?: Pick<CheckReceipt, 'total' | 'luck'> };
type Request = { action_id: string; actor_id: string; expected_revision: string; kind: 'write' | 'search'; text?: string };

export function Druidic({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const path = '/campaigns/' + campaignId + '/character/druidic';
  const client=useQueryClient();
  const receiptKey=(id:string)=>['campaign',campaignId,'druidic-receipt',actorId,id];
  const loadReceipt=(id:string)=>apiFetch<Receipt | null>(path + '?actor_id=' + actorId + '&action_id=' + id);
  const key = 'druidic:last:' + campaignId + ':' + actorId;
  const query = useQuery({
    queryKey: ['campaign', campaignId, 'druidic', actorId],
    queryFn: () => apiFetch<Preview>(path + '?actor_id=' + actorId),
    retry: false,
    gcTime: 0,
  });
  const [text, setText] = useState('');
  const [draft, setDraft] = useState<Request>();
  const [receiptId, setReceiptId] = useState(() => sessionStorage.getItem(key) ?? '');
  const recovered = useQuery({
    queryKey: receiptKey(receiptId),
    queryFn: () => loadReceipt(receiptId),
    enabled: receiptId !== '',
    gcTime: 0,
    retry: false,
  });
  const confirm = useMutation({
    mutationFn: (req: Request) => apiFetch<Receipt>(path, { method: 'POST', body: req }),
    onSuccess: (r) => {
      client.setQueryData(receiptKey(r.action_id),r);
      setDraft(undefined);
      setText('');
      void query.refetch();
    },
    onError: async (_,req) => {
      try {
        const result=await loadReceipt(req.action_id);
        if (result) {
          client.setQueryData(receiptKey(req.action_id),result);
          setDraft(undefined);
          setText('');
          void query.refetch();
        }
      } catch { /* Preserve the same pending action for an explicit retry. */ }
    },
  });
  const prepare = (kind: Request['kind']) => {
    if (!query.data) return;
    confirm.reset();
    setDraft({ action_id: crypto.randomUUID(), actor_id: actorId, expected_revision: query.data.revision, kind, ...(kind === 'write' ? { text } : {}) });
  };
  const current = (confirm.data?.action_id === receiptId ? confirm.data : undefined) ?? recovered.data;
  if (!query.data) return null;
  return <section aria-label="Druidic inscriptions" className="my-3 space-y-2">
    <h3 className="font-semibold">Druidic inscriptions</h3>
    {query.data.knows_druidic && <p>You know Druidic.</p>}
    {query.data.text?.map((item, i) => <p className="whitespace-pre-wrap" key={i}>{item}</p>)}
    {!draft && <>
      {!query.data.knows_druidic && <button type="button" onClick={() => prepare('search')}>Preview an Investigation search</button>}
      {query.data.knows_druidic && <>
        <label className="block">Druidic message<textarea maxLength={600} value={text} onChange={e => setText(e.target.value)} /></label>
        <button type="button" disabled={!text.trim()} onClick={() => prepare('write')}>Preview leaving a Druidic message</button>
      </>}
    </>}
    {draft && <div>
      <p>{draft.kind === 'write' ? 'Leave this message at your current location.' : 'Search your current location with an Intelligence (Investigation) check.'}</p>
      <button type="button" disabled={confirm.isPending} onClick={() => {
        sessionStorage.setItem(key, draft.action_id);
        setReceiptId(draft.action_id);
        confirm.mutate(draft);
      }}>Confirm Druidic action</button>
      <button type="button" disabled={confirm.isPending} onClick={() => { setDraft(undefined); confirm.reset(); void query.refetch(); }}>Cancel Druidic action</button>
      {confirm.isError && <p role="alert">Delivery is unconfirmed. Confirm again to retry the same action.</p>}
    </div>}
    {current && <div aria-label="Saved Druidic receipt">
      {current.written ? 'Druidic message left.' : current.presence ? 'You spot Druidic writing.' : 'You do not spot Druidic writing.'}
      {current.check && <><p>Intelligence (Investigation): {current.check.total}</p><LuckLine luck={current.check.luck} /></>}
      {current.text?.map((item, i) => <p className="whitespace-pre-wrap" key={i}>{item}</p>)}
    </div>}
  </section>;
}
