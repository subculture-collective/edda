import { useEffect, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import { APIError } from '../../api/client';
import type { TurnResponse } from '../../api/types';

export function HeroicWarrior({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const key = `edda:heroic-warrior:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try {
      const stored = JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null;
      return stored?.intent.actor_id === actorId && stored.intent.kind === 'heroic-warrior' ? stored : null;
    } catch { return null; }
  });
  const [restoreId, setRestoreId] = useState(pending?.action_id);
  const [saved, setSaved] = useState<TurnResponse>();
  const [choice, setChoice] = useState<'gain' | 'decline'>('gain');
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: 'heroic-warrior', entry_id: choice,
  }) });
  function clear() {
    setPending(null); setRestoreId(undefined);
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry remains available. */ }
  }
  function finish(result: TurnResponse) {
    clear(); setSaved(result); preview.reset();
    publishConfirmedAction(campaignId, result, 'Confirm Heroic Warrior');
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
      if (error instanceof APIError && error.status === 409 && error.message.includes('refresh')) {
        clear(); preview.reset();
      }
    },
  });
  const p = preview.data;
  return <section className="mb-3 space-y-2" aria-label="Heroic Warrior">
    {saved && <p aria-label="Saved Heroic Warrior receipt">{saved.narrative}</p>}
    {!pending && <fieldset className="space-y-2" disabled={preview.isPending}>
      <legend>Heroic Warrior</legend>
      <label className="block">Heroic Warrior choice <select value={choice} onChange={e => {
        setChoice(e.target.value === 'decline' ? 'decline' : 'gain'); preview.reset();
      }}><option value="gain">Give yourself Heroic Inspiration</option><option value="decline">Decline for this turn</option></select></label>
      <button className="min-h-11 text-gold" type="button" onClick={() => { setSaved(undefined); preview.mutate(); }}>Preview Heroic Warrior</button>
      {preview.isError && <p role="alert">Could not preview this Heroic Warrior.</p>}
      {p && <>
        <p>{p.available ? p.options.join(' ') : p.reason}</p>
        <button className="min-h-11 text-gold" type="button" onClick={() => { preview.reset(); }}>Cancel Heroic Warrior</button>
        {p.available && <button className="min-h-11 text-gold" type="button" onClick={() => {
          const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent };
          setPending(request);
          try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry remains available. */ }
          confirm.mutate(request);
        }}>Confirm Heroic Warrior</button>}
      </>}
    </fieldset>}
    {pending && <button className="min-h-11 text-gold" type="button" disabled={confirm.isPending} onClick={() => {
      setRestoreId(undefined); confirm.mutate(pending);
    }}>Retry Heroic Warrior</button>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same Heroic Warrior.' : 'The turn-start chance may have changed. Preview again.'}</p>}
  </section>;
}
