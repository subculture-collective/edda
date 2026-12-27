import { useState } from 'react';
import type { ActionPreview } from '../../api/types';

const readShares = (entry: string) => Object.fromEntries((entry.split(':')[1] ?? '').split(',').filter(Boolean).map(share => share.split('=')));

// Preserve Life divides a pool of Hit Points among the creatures the preview
// offers. The entry names each share, "preserve-life:<creature>=<points>,…",
// and the server checks them all.
export function SharePool({ pool, targets, entry, draft, disabled, onDraft, onPreview }: {
  readonly pool: number;
  readonly targets: ActionPreview['targets'];
  // The entry the preview belongs to, and the one the boxes now say.
  readonly entry: string;
  readonly draft: string;
  readonly disabled: boolean;
  readonly onDraft: (entry: string) => void;
  readonly onPreview: (entry: string) => void;
}) {
  const [shares, setShares] = useState<Record<string, string>>(() => readShares(entry));
  const points = Object.values(shares).map(Number).reduce((sum, n) => sum + n, 0);
  const wrong = Object.values(shares).some(share => share && !/^[1-9]\d{0,3}$/.test(share));
  const change = (id: string, value: string) => {
    const next = { ...shares, [id]: value.trim() };
    setShares(next);
    const named = targets.filter(option => next[option.id]).map(option => `${option.id}=${next[option.id]}`);
    onDraft([entry.split(':')[0], named.join(',')].filter(Boolean).join(':'));
  };
  return <fieldset className="space-y-1">
    <legend>Hit Points to share ({pool} in all)</legend>
    {targets.map(option => <label key={option.id} className="block">{option.label}{option.distance_feet !== undefined && ` · ${option.distance_feet} ft`}{option.unavailable_reason && ` · ${option.unavailable_reason}`}<input type="text" inputMode="numeric" value={shares[option.id] ?? ''} disabled={disabled || !!option.unavailable_reason} onChange={event => change(option.id, event.target.value)} className="block min-h-11 w-full bg-midnight p-2" /></label>)}
    {wrong ? <p role="alert" className="text-ruby">A share is a whole number of Hit Points.</p> : <p className="text-pewter">Shared: {points} of {pool}.</p>}
    <button type="button" className="min-h-11 border border-gold/40 px-4 text-gold disabled:opacity-50" disabled={disabled || wrong || points < 1 || points > pool || draft === entry} onClick={() => onPreview(draft)}>Preview these shares</button>
  </fieldset>;
}
