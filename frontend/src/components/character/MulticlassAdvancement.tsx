import { useEffect, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import { APIError } from '../../api/client';
import type { TurnResponse } from '../../api/types';

export function MulticlassAdvancement({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const key = `edda:multiclass-advancement:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try {
      const stored = JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null;
      return stored?.intent.actor_id === actorId && stored.intent.kind === 'advance-level' ? stored : null;
    } catch { return null; }
  });
  const [restoreId, setRestoreId] = useState(pending?.action_id);
  const [saved, setSaved] = useState<TurnResponse>();
  const [choice, setChoice] = useState<'fixed' | 'roll'>();
  const prepare = (hp: 'fixed' | 'roll') => previewCharacterAction(campaignId, { actor_id: actorId, kind: 'advance-level', entry_id: hp });
  const eligibility = useQuery({
    queryKey: ['campaign', campaignId, 'multiclass-advancement', actorId],
    queryFn: () => prepare('fixed'), enabled: !pending && !saved,
  });
  const preview = useMutation({ mutationFn: prepare });
  function clear() {
    setPending(null); setRestoreId(undefined);
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry is available. */ }
  }
  function finish(result: TurnResponse) {
    clear(); setSaved(result); setChoice(undefined);
    publishConfirmedAction(campaignId, result, 'Confirm advancement');
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }
  useEffect(() => {
    if (!restoreId) return;
    let active = true;
    void readActionReceipt(campaignId, restoreId).then(receipt => {
      if (active && receipt?.result) finish(receipt.result);
    }).catch(() => { /* Keep the original request available for retry. */ });
    return () => { active = false; };
    // Recover once per stored action ID.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [campaignId, restoreId]);
  const confirm = useMutation({
    mutationFn: (request: PreparedAction) => confirmCharacterAction(campaignId, request),
    onSuccess: finish,
    onError: error => {
      if (error instanceof APIError && error.status === 409) {
        clear(); setChoice(undefined); preview.reset(); void eligibility.refetch();
      }
    },
  });
  const p = preview.data;
  return <section className="mb-3 space-y-2" aria-label="Multiclass advancement">
    {saved && <p aria-label="Saved advancement receipt">{saved.narrative}</p>}
    {!pending && !saved && eligibility.data?.available && !choice &&
      <div className="flex flex-wrap gap-2">{(['fixed', 'roll'] as const).map(hp =>
        <button className="min-h-11 text-gold" key={hp} type="button" onClick={() => { setChoice(hp); preview.mutate(hp); }}>
          {hp === 'fixed' ? 'Preview fixed HP' : 'Preview rolled HP'}
        </button>)}</div>}
    {!pending && !saved && eligibility.data && !eligibility.data.available && <p>{eligibility.data.reason}</p>}
    {!pending && choice && <div className="space-y-2">
      {preview.isPending && <p role="status">Preparing advancement…</p>}
      {preview.isError && <p role="alert">Could not preview advancement.</p>}
      {p && <p>{p.available ? p.options.join(' ') : p.reason}</p>}
      <button className="min-h-11 text-gold" type="button" onClick={() => { setChoice(undefined); preview.reset(); }}>Cancel advancement</button>
      {p?.available && <button className="min-h-11 text-gold" type="button" onClick={() => {
        const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent };
        setPending(request);
        try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry is available. */ }
        confirm.mutate(request);
      }}>Confirm advancement</button>}
    </div>}
    {pending && <button className="min-h-11 text-gold" type="button" disabled={confirm.isPending} onClick={() => {
      setRestoreId(undefined); confirm.mutate(pending);
    }}>Retry advancement</button>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same advancement.' : 'Advancement changed. Preview again.'}</p>}
  </section>;
}

