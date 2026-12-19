import { useEffect, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import { APIError } from '../../api/client';
import type { TurnResponse } from '../../api/types';

export function PaladinStyle({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const client = useQueryClient();
  const key = `edda:paladin-style:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try {
      const stored = JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null;
      return stored?.intent.actor_id === actorId && stored.intent.kind === 'paladin-style-choice' ? stored : null;
    } catch { return null; }
  });
  const [restoreId, setRestoreId] = useState(pending?.action_id);
  const [saved, setSaved] = useState<TurnResponse>();
  const [choice, setChoice] = useState('');
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: 'paladin-style-choice', entry_id: 'paladin-style/' + choice,
  }) });
  function clear() {
    setPending(null); setRestoreId(undefined);
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry remains available. */ }
  }
  function finish(result: TurnResponse) {
    clear(); setSaved(result); setChoice(''); preview.reset();
    publishConfirmedAction(campaignId, result, 'Confirm Paladin Fighting Style');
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
        clear(); setChoice(''); preview.reset();
      }
    },
  });
  const p = preview.data;
  return <section className="mb-3 space-y-2" aria-label="Paladin Fighting Style">
    {saved && <p aria-label="Saved Paladin Fighting Style receipt">{saved.narrative}</p>}
    {!pending && <fieldset className="space-y-2" disabled={preview.isPending}>
      <legend>Paladin Fighting Style</legend>
      <label>Paladin style <select value={choice} onChange={e => { setChoice(e.target.value); preview.reset(); }}>
        <option value="">Choose one style</option>
        <option value="defense">Defense</option><option value="archery">Archery</option>
        <option value="great-weapon-fighting">Great Weapon Fighting</option><option value="two-weapon-fighting">Two-Weapon Fighting</option>
        <option value="blessed-warrior">Blessed Warrior</option>
      </select></label>
      <button className="min-h-11 text-gold" type="button" disabled={!choice} onClick={() => { setSaved(undefined); preview.mutate(); }}>Preview Paladin Fighting Style</button>
      {preview.isError && <p role="alert">Could not preview this choice.</p>}
      {p && <>
        <p>{p.available ? p.options.join(' ') : p.reason}</p>
        <button className="min-h-11 text-gold" type="button" onClick={() => { setChoice(''); preview.reset(); }}>Cancel Paladin Fighting Style</button>
        {p.available && <button className="min-h-11 text-gold" type="button" disabled={!choice} onClick={() => {
          const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent };
          setPending(request);
          try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry remains available. */ }
          confirm.mutate(request);
        }}>Confirm Paladin Fighting Style</button>}
      </>}
    </fieldset>}
    {pending && <button className="min-h-11 text-gold" type="button" disabled={confirm.isPending} onClick={() => {
      setRestoreId(undefined); confirm.mutate(pending);
    }}>Retry Paladin Fighting Style</button>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same Paladin Fighting Style.' : 'Encounter changed. Preview again.'}</p>}
  </section>;
}
