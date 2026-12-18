import { useCallback, useEffect, useRef, useState } from 'react';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, publishConfirmedAction, readActionReceipt, type PreparedAction } from '../../api/actions';
import { previewCharacterAction } from '../../api/characters';
import type { Spellcasting, TurnResponse } from '../../api/types';

export function MetamagicCast({ campaignId, actorId, casting, incarnate = false, apotheosis = false }: { campaignId: string; actorId: string; casting: Spellcasting; incarnate?: boolean; apotheosis?: boolean }) {
  const client = useQueryClient();
  const key = `edda:metamagic:${campaignId}:${actorId}`;
  const [mode, setMode] = useState('subtle-spell');
  const [fromType, setFromType] = useState('fire');
  const [toType, setToType] = useState('cold');
  const transmutedTypes = ['acid', 'cold', 'fire', 'lightning', 'poison', 'thunder'];
  const [spellID, setSpellID] = useState('');
  const [slot, setSlot] = useState(0);
  const [variant, setVariant] = useState('');
  const [targets, setTargets] = useState<string[]>([]);
  const [waive, setWaive] = useState("");
  const [heightened, setHeightened] = useState("");
  const pair = mode === "careful-heightened";
  const [protectedIDs, setProtectedIDs] = useState<string[]>([]);
  const [heightenedID, setHeightenedID] = useState('');
  const spells = casting.spells.filter(spell => spell.prepared && spell.playable);
  const spell = spells.find(spell => spell.id === spellID);
  const [saved, setSaved] = useState<TurnResponse>();
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(key) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const restored = useRef(pending?.action_id);
  const withWaiver = (option: string) => apotheosis && waive === option ? "free-" + option : option;
  const preview = useMutation({ mutationFn: (protectedTargets?: string[]) => previewCharacterAction(campaignId, {
    actor_id: actorId, kind: 'spell-cast',
    entry_id: spellID + (variant ? ':' + variant : '') + '+' + withWaiver(pair ? 'careful-spell' : mode) + (mode === 'transmuted-spell' ? '=' + fromType + '>' + toType : protectedTargets?.length ? '=' + protectedTargets.join(',') : '') + (pair ? '+' + withWaiver('heightened-spell') + (protectedTargets?.length ? '=' + heightened : '') : ''),
    ...(slot ? { slot_level: slot } : {}),

  }) });
  const clear = useCallback(() => {
    setPending(null);
    restored.current = undefined;
    try { sessionStorage.removeItem(key); } catch { /* In-memory retry still works. */ }
  }, [key, setPending]);
  const finish = useCallback((result: TurnResponse) => {
    clear();
    setSaved(result);
    publishConfirmedAction(campaignId, result, 'Cast with Metamagic');
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  }, [campaignId, clear, client]);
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
  const holds = spellID === "hold-person" || spellID === "hold-monster";
  const heightenable = p?.heightened_recipients?.targets ?? (p?.reason === 'Heightened Spell names one offered Hold creature.' ? p.targets : []);
  const button = 'min-h-11 border border-gold px-4 text-gold disabled:opacity-50';
  const max = p?.max_targets && p.max_targets > 1 ? p.max_targets : 1;
  return <section className="mb-3 space-y-2" aria-label="Metamagic casting">
    <h3>Metamagic casting</h3>
    {saved && <section role="region" aria-label="Saved Metamagic cast">{saved.narrative}</section>}
    {!pending && !p?.available && <form className="space-y-2" onSubmit={event => {
      event.preventDefault(); setSaved(undefined); setTargets([]); setProtectedIDs([]); setHeightened(""); setHeightenedID(""); confirm.reset(); preview.mutate(undefined);
    }}>
      <label className="block">Metamagic spell <select value={spellID} onChange={event => {
        const selected = spells.find(item => item.id === event.target.value);
        setSpellID(event.target.value); setVariant(''); setSlot(selected?.slot_levels[0] ?? 0); preview.reset();
      }}>
        <option value="">Choose a prepared spell</option>
        {spells.map(item => <option key={item.id} value={item.id}>{item.label}</option>)}
      </select></label>
      {spell?.choices?.length ? <label className="block">Metamagic spell option <select value={variant} onChange={event => {
        setVariant(event.target.value);
        setSlot(spell.choices?.find(option => option.id === event.target.value)?.slotless ? 0 : spell.slot_levels[0] ?? 0);
        preview.reset();
      }}>
        <option value="">{spell.choice_required ? 'Choose an option' : 'Cast normally'}</option>
        {spell.choices.map(option => <option key={option.id} value={option.id}>{option.label}</option>)}
      </select></label> : null}
      {!!spell?.slot_levels.length && !spell.choices?.some(option => option.id === variant && option.slotless) &&
        <label className="block">Metamagic slot <select value={slot} onChange={event => { setSlot(Number(event.target.value)); preview.reset(); }}>
          {spell.slot_levels.map(level => <option key={level} value={level}>Level {level}</option>)}
        </select></label>}
      <label className="block">Metamagic option <select value={mode} onChange={event => { setMode(event.target.value); setWaive(""); setProtectedIDs([]); setHeightened(""); setHeightenedID(""); preview.reset(); }}>
        <option value="subtle-spell">Subtle Spell</option><option value="distant-spell">Distant Spell</option><option value="careful-spell">Careful Spell</option><option value="quickened-spell">Quickened Spell</option><option value="twinned-spell">Twinned Spell</option><option value="heightened-spell">Heightened Spell</option><option value="transmuted-spell">Transmuted Spell</option><option value="seeking-spell">Seeking Spell (reroll if missed)</option><option value="extended-spell">Extended Spell</option>
        {incarnate && spellID === "burning-hands" && <option value="careful-heightened">Careful + Heightened (Sorcery Incarnate)</option>}
      </select></label>
      {mode === "seeking-spell" && <p>If your attack misses, replace the originally counted d20. Keep any other die and modifiers. You pay only if a miss is rerolled.</p>}
      {mode === "transmuted-spell" && <>
        <label className="block">Original damage type <select value={fromType} onChange={event => {setFromType(event.target.value); preview.reset();}}>{transmutedTypes.map(type => <option key={type} value={type}>{type}</option>)}</select></label>
        <label className="block">Replacement damage type <select value={toType} onChange={event => {setToType(event.target.value); preview.reset();}}>{transmutedTypes.map(type => <option key={type} value={type}>{type}</option>)}</select></label>
      </>}
      {apotheosis && <label className="block">Arcane Apotheosis waiver <select aria-label="Arcane Apotheosis waiver" value={waive}
        onChange={event => { setWaive(event.target.value); preview.reset(); }}>
        <option value="">Pay normal Sorcery Points</option>
        {(pair ? ['careful-spell', 'heightened-spell'] : [mode]).map(option => <option key={option} value={option}>{option.replaceAll('-', ' ')}</option>)}
      </select></label>}
      <button type="submit" className={button} disabled={preview.isPending || !spell || (mode === "transmuted-spell" && fromType === toType) || (pair && spellID !== "burning-hands") || (!!spell.choice_required && !variant)}>Preview Metamagic cast</button>
    </form>}
    {preview.isError && <p role="alert">Could not preview this cast.</p>}
    {p && !p.available && <p>{p.reason}</p>}
    {(mode === 'careful-spell' || pair) && !pending && !p?.available && !!p?.careful_recipients?.targets.length && <>
      <fieldset><legend>Protect up to {p.careful_recipients.limit} visible creatures</legend>
        {p.careful_recipients.targets.map(target => <label key={target.id} className="block">
          <input type="checkbox" checked={protectedIDs.includes(target.id)}
            disabled={!protectedIDs.includes(target.id) && protectedIDs.length >= p.careful_recipients!.limit}
            onChange={event => setProtectedIDs(event.target.checked ? [...protectedIDs, target.id] : protectedIDs.filter(id => id !== target.id))} />
          {target.label}
        </label>)}
      </fieldset>
      {pair && <label className="block">Heightened creature <select aria-label="Heightened creature" value={heightened} onChange={event => setHeightened(event.target.value)}>
        <option value="">Choose one visible creature</option>
        {p.careful_recipients.targets.map(target => <option key={target.id} value={target.id}>{target.label}</option>)}
      </select></label>}
      <button type="button" className={button} disabled={preview.isPending || !protectedIDs.length || (pair && !heightened)}
        onClick={() => preview.mutate(protectedIDs)}>Preview protected cast</button>
    </>}
    {mode === 'heightened-spell' && !pending && !p?.available && heightenable.length > 0 && <>
      <fieldset><legend>Creature to heighten against</legend>
        {heightenable.map(target => <label key={target.id} className="block">
          <input type="radio" name={key + ':heightened'} checked={heightenedID === target.id}
            onChange={() => setHeightenedID(target.id)} />{target.label}
        </label>)}
      </fieldset>
      <button type="button" className={button} disabled={preview.isPending || !heightenedID}
        onClick={() => { setTargets(holds ? [heightenedID] : []); preview.mutate([heightenedID]); }}>Preview heightened cast</button>
    </>}
    {p?.available && <>
      <p>{p.options.join(' ')}</p>
      {p.targets.length > 0 && <fieldset><legend>Metamagic targets</legend>
        {p.targets.map(target => <label className="block" key={target.id}>
          <input type={max > 1 ? 'checkbox' : 'radio'} name={key} checked={targets.includes(target.id)}
            disabled={!!target.unavailable_reason || (!targets.includes(target.id) && max > 1 && targets.length >= max)}
            onChange={event => setTargets(max === 1 ? [target.id] :
              event.target.checked ? [...targets, target.id] : targets.filter(id => id !== target.id))} />
          {target.label}{target.unavailable_reason && ' — ' + target.unavailable_reason}
        </label>)}
      </fieldset>}
      <button type="button" className={button} onClick={() => preview.reset()}>Cancel Metamagic cast</button>
    </>}
    {confirm.isError && <p role="alert">{pending ? 'Could not confirm delivery. Retry the same action.' : 'Action changed. Preview again.'}</p>}
    {(pending || p?.available) && <button type="button" className={button} disabled={confirm.isPending || (!pending && !!p?.targets.length && (!targets.length || (mode === 'heightened-spell' && holds && !targets.includes(heightenedID))))} onClick={() => {
      if (pending) { restored.current = undefined; confirm.mutate(pending); return; }
      if (!p) return;
      const request = { action_id: crypto.randomUUID(), expected_revision: p.expected_revision, intent: p.intent,
        ...(max > 1 ? { target_ids: targets } : targets[0] ? { target_id: targets[0] } : {}) };
      setPending(request);
      try { sessionStorage.setItem(key, JSON.stringify(request)); } catch { /* In-memory retry still works. */ }
      preview.reset();
      confirm.mutate(request);
    }}>{pending ? 'Retry' : 'Confirm'} Metamagic cast</button>}
  </section>;
}
