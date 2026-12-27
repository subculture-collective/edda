import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { TurnResponse } from '../../api/types';

export function HunterChoices({ campaignId, actorId, choices = [], mastery = false, fighterMasteryCount = 0, masteryClass = 'Ranger' }: { campaignId: string; actorId: string; choices?: string[]; mastery?: boolean; fighterMasteryCount?: number; masteryClass?: 'Ranger' | 'Fighter' | 'Paladin' | 'Barbarian' | 'Rogue' }) {
  const client = useQueryClient();
  const label = mastery ? "Weapon Mastery" : "Hunter choice";
  const initial = mastery ? `${masteryClass.toLowerCase()}-mastery-choice` : "hunter-choice";
  const key = `edda:${initial}:${campaignId}:${actorId}`;
  // A Barbarian and a Rogue master their first weapons when they are created.
  const madeAtCreation = masteryClass === 'Barbarian' || masteryClass === 'Rogue';
  const [mode, setMode] = useState(madeAtCreation ? 'rest-long' : initial);
  const [option, setOption] = useState('');
  const [second, setSecond] = useState('');
  const [fighterKinds, setFighterKinds] = useState<string[]>([]);
  const choosingFighter = fighterMasteryCount > 0 && mode === initial;
  const selected = choosingFighter ? Array.from({ length: fighterMasteryCount }, (_, index) => fighterKinds[index]?.trim() ?? '').join('>') : mastery ? option.trim() + '>' + second.trim() : option;
  const invalidDraft = choosingFighter ? selected.split('>').some(name => !name) : !option.trim() || (mastery && !second.trim());
  const sectionLabel = mastery ? `${masteryClass} Weapon Mastery` : "Hunter choices";
  const [saved, setSaved] = useState<TurnResponse>();
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const preview = useMutation({ mutationFn: (list: boolean) => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: list ? initial : mode, entry_id: list ? "list" : mode === initial ? selected : (mastery ? '+weapon-mastery=' : '+hunter=') + selected,
  }) });
  const clear = useCallback(() => {
    setPending(null);
    restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry still works. */ }
  }, [key, setPending]);
  const resetPreview = preview.reset;
  const finish = useCallback((result: TurnResponse) => {
    clear();
    resetPreview();
    setSaved(result);
    publishConfirmedAction(campaignId, result, label);
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }, [campaignId, clear, client, label, resetPreview]);
  useEffect(() => {
    if (!pending || restored.current !== pending.action_id) return;
    let active = true;
    void readActionReceipt(campaignId, pending.action_id).then(receipt => {
      if (active && restored.current === pending.action_id && receipt?.result) finish(receipt.result);
    }).catch(() => { /* Keep the original request for retry. */ });
    return () => { active = false; };
  }, [campaignId, pending, finish]);
  const confirm = useMutation({
    mutationFn: (request: PreparedAction) => confirmCharacterAction(campaignId, request),
    onSuccess: finish,
    onError: error => {
      if (error instanceof APIError && error.status === 409 && error.message.includes('refresh')) clear();
    },
  });
  const p = preview.data;
  const button = 'min-h-11 border border-gold px-4 text-gold disabled:opacity-50';
  return <section aria-label={sectionLabel} className="mb-3 space-y-2">
    <h3>{sectionLabel}</h3>
    {saved && <p role="status">{saved.narrative}</p>}
    {!pending && !p?.available && <form onSubmit={event => { event.preventDefault(); confirm.reset(); preview.mutate(false); }}>
      {choosingFighter ? Array.from({ length: fighterMasteryCount }, (_, index) => <label key={index}>Weapon {index + 1} name
        <input value={fighterKinds[index] ?? ''} onChange={event => {
          setFighterKinds(values => Array.from({ length: fighterMasteryCount }, (_unused, position) => position === index ? event.target.value : values[position] ?? '')); preview.reset();
        }} />
      </label>) : mastery ? <>
      <label>{mode === initial ? 'First weapon name' : 'Weapon to replace'} <input value={option} onChange={event => { setOption(event.target.value); preview.reset(); }} /></label>
      <label>{mode === initial ? 'Second weapon name' : 'New weapon'} <input value={second} onChange={event => { setSecond(event.target.value); preview.reset(); }} /></label>
      </> : <label>Hunter option <select value={option} onChange={event => { setOption(event.target.value); preview.reset(); }}>
        <option value="">Choose one</option>
        {choices.map(choice => <option key={choice} value={choice}>{choice.replaceAll('-', ' ')}</option>)}
      </select></label>}
      <label>{mastery ? "Weapon Mastery timing" : "Hunter choice timing"} <select value={mode} onChange={event => { setMode(event.target.value); preview.reset(); }}>
        {masteryClass !== 'Barbarian' && <option value={initial}>Initial choice</option>}{!mastery && <option value="rest-short">After Short Rest</option>}<option value="rest-long">After Long Rest</option>
      </select></label>
      {mastery && <button className={button} type="button" onClick={() => preview.mutate(true)}>List proficient weapon kinds</button>}
      <button className={button} type="submit" disabled={invalidDraft || preview.isPending}>Preview {label}</button>
    </form>}
    {preview.isError && <p role="alert">Could not preview {label}.</p>}
    {p && !p.available && <><p>{p.reason}</p>{mastery && p.intent.entry_id === "list" && <p>{p.options.join(" ")}</p>}</>}
    {!pending && p?.available && <>
      <p>{p.options.join(' ')}</p>
      <button className={button} type="button" onClick={() => preview.reset()}>Cancel {label}</button>
    </>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same action.' : 'Action changed. Preview again.'}</p>}
    {(pending || p?.available) && <button className={button} type="button" disabled={confirm.isPending} onClick={() => {
      if (pending) { restored.current = undefined; confirm.mutate(pending); return; }
      if (!p?.available) return;
      const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent };
      setPending(request);
      try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry still works. */ }
      confirm.mutate(request);
    }}>{pending ? 'Retry ' + label : 'Confirm ' + label}</button>}
  </section>;
}
