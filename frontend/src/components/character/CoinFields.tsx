import { coinDenominations, type CoinEntry } from '../../lib/coins';
import type { CoinTender } from '../../api/types';

const legends = { paid: 'Coins you hand over', change: 'Change returned to you', received: 'Coins you receive' };

export function CoinFields({ parts, entry, disabled, onChange }: {
  readonly parts: readonly (keyof CoinTender)[];
  readonly entry: CoinEntry;
  readonly disabled: boolean;
  readonly onChange: (entry: CoinEntry) => void;
}) {
  return <>{parts.map(part => <fieldset key={part} className="min-w-0 text-sm">
    <legend>{legends[part]}</legend>
    <div className="grid grid-cols-5 gap-1">{coinDenominations.map(name => <label key={name} className="block min-w-0 uppercase">{name}
      <input type="text" inputMode="numeric" aria-label={`${legends[part]}: ${name.toUpperCase()}`} placeholder="0" value={entry[part][name] ?? ''} disabled={disabled}
        onChange={event => onChange({ ...entry, [part]: { ...entry[part], [name]: event.target.value } })} className="block min-h-11 w-full min-w-0 bg-midnight p-2 text-champagne" />
    </label>)}</div>
  </fieldset>)}</>;
}
