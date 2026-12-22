import { useEffect, useState, type ReactNode } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import { APIError } from '../../api/client';
import type { TurnResponse } from '../../api/types';

// StyleChoice previews, confirms and retries one Fighting Style choice. The
// caller's fields build the entry ID; an empty entry means not ready.
function StyleChoice({ campaignId, actorId, title, field, kind, entry, reset, children }: {
  campaignId: string; actorId: string; title: string; field: string; kind: string; entry: string; reset: () => void; children: ReactNode;
}) {
  const client = useQueryClient();
  const key = `edda:${field}:${campaignId}:${actorId}`;
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try {
      const stored = JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null;
      return stored?.intent.actor_id === actorId && stored.intent.kind === kind ? stored : null;
    } catch { return null; }
  });
  const [restoreId, setRestoreId] = useState(pending?.action_id);
  const [saved, setSaved] = useState<TurnResponse>();
  const preview = useMutation({ mutationFn: () => previewCharacterAction(campaignId, {
    actor_id: actorId, kind, entry_id: entry,
  }) });
  function clear() {
    setPending(null); setRestoreId(undefined);
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry remains available. */ }
  }
  function finish(result: TurnResponse) {
    clear(); setSaved(result); reset(); preview.reset();
    publishConfirmedAction(campaignId, result, `Confirm ${title}`);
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
        clear(); reset(); preview.reset();
      }
    },
  });
  const p = preview.data;
  return <section className="mb-3 space-y-2" aria-label={title}>
    {saved && <p aria-label={`Saved ${title} receipt`}>{saved.narrative}</p>}
    {!pending && <fieldset className="space-y-2" disabled={preview.isPending}>
      <legend>{title}</legend>
      <div onChange={() => preview.reset()}>{children}</div>
      <button className="min-h-11 text-gold" type="button" disabled={!entry} onClick={() => { setSaved(undefined); preview.mutate(); }}>Preview {title}</button>
      {preview.isError && <p role="alert">Could not preview this choice.</p>}
      {p && <>
        <p>{p.available ? p.options.join(' ') : p.reason}</p>
        <button className="min-h-11 text-gold" type="button" onClick={() => { reset(); preview.reset(); }}>Cancel {title}</button>
        {p.available && <button className="min-h-11 text-gold" type="button" disabled={!entry} onClick={() => {
          const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent };
          setPending(request);
          try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry remains available. */ }
          confirm.mutate(request);
        }}>Confirm {title}</button>}
      </>}
    </fieldset>}
    {pending && <button className="min-h-11 text-gold" type="button" disabled={confirm.isPending} onClick={() => {
      setRestoreId(undefined); confirm.mutate(pending);
    }}>Retry {title}</button>}
    {confirm.isError && <p role="alert">{pending ? `Could not confirm delivery. Retry the same ${title}.` : 'Encounter changed. Preview again.'}</p>}
  </section>;
}

export function PaladinStyle({ campaignId, actorId }: { campaignId: string; actorId: string }) {
  const [choice, setChoice] = useState('');
  return <StyleChoice campaignId={campaignId} actorId={actorId} title="Paladin Fighting Style" field="paladin-style" kind="paladin-style-choice"
    entry={choice && 'paladin-style/' + choice} reset={() => setChoice('')}>
    <label>Paladin style <select value={choice} onChange={e => setChoice(e.target.value)}>
      <option value="">Choose one style</option>
      <option value="defense">Defense</option><option value="archery">Archery</option>
      <option value="great-weapon-fighting">Great Weapon Fighting</option><option value="two-weapon-fighting">Two-Weapon Fighting</option>
      <option value="blessed-warrior">Blessed Warrior</option>
    </select></label>
  </StyleChoice>;
}

const clericCantrips = ['guidance', 'light', 'mending', 'resistance', 'sacred-flame', 'spare-the-dying', 'thaumaturgy'];
const druidCantrips = ['druidcraft', 'elementalism', 'guidance', 'mending', 'message', 'poison-spray', 'produce-flame', 'resistance', 'shillelagh', 'spare-the-dying', 'starry-wisp'];
const cantripName = (id: string) => id.split('-').map(word => word[0]!.toUpperCase() + word.slice(1)).join(' ');

// StyleCantrips names the two cantrips of Blessed Warrior or Druidic Warrior,
// or replaces one of them.
export function StyleCantrips({ campaignId, actorId, source, swap }: { campaignId: string; actorId: string; source: 'blessed' | 'druidic'; swap: boolean }) {
  const [first, setFirst] = useState('');
  const [second, setSecond] = useState('');
  const paladin = source === 'blessed';
  const prefix = paladin ? 'paladin-style/' : 'ranger-style/';
  const verb = swap ? 'swap-cantrip' : paladin ? 'blessed-cantrips' : 'druidic-warrior';
  const title = `${paladin ? 'Blessed Warrior' : 'Druidic Warrior'} ${swap ? 'replacement' : 'cantrips'}`;
  const select = (label: string, value: string, set: (value: string) => void) => <label className="block">{label} <select value={value} onChange={e => set(e.target.value)}>
    <option value="">Choose a cantrip</option>
    {(paladin ? clericCantrips : druidCantrips).map(id => <option key={id} value={id}>{cantripName(id)}</option>)}
  </select></label>;
  return <StyleChoice campaignId={campaignId} actorId={actorId} title={title} field={`${source}-${verb}`}
    kind={paladin ? 'paladin-style-choice' : 'ranger-style-choice'} entry={first && second ? `${prefix}${verb}/${first}/${second}` : ''}
    reset={() => { setFirst(''); setSecond(''); }}>
    {select(swap ? 'Cantrip to replace' : 'First cantrip', first, setFirst)}
    {select(swap ? 'New cantrip' : 'Second cantrip', second, setSecond)}
  </StyleChoice>;
}

// PaladinSpellSwap replaces one prepared spell after a completed Long Rest.
export function PaladinSpellSwap({ campaignId, actorId, replacement }: { campaignId: string; actorId: string; replacement: { from: { id: string; label: string }[]; to: { id: string; label: string }[] } }) {
  const [old, setOld] = useState('');
  const [next, setNext] = useState('');
  const select = (label: string, value: string, set: (value: string) => void, options: { id: string; label: string }[]) => <label className="block">{label} <select value={value} onChange={e => set(e.target.value)}>
    <option value="">Choose a spell</option>
    {options.map(option => <option key={option.id} value={option.id}>{option.label}</option>)}
  </select></label>;
  return <StyleChoice campaignId={campaignId} actorId={actorId} title="Paladin spell replacement" field="paladin-spell-swap" kind="paladin-spell-choice"
    entry={old && next ? `swap-paladin-spell/${old}/${next}` : ''} reset={() => { setOld(''); setNext(''); }}>
    {select('Spell to replace', old, setOld, replacement.from)}
    {select('New spell', next, setNext, replacement.to)}
  </StyleChoice>;
}
