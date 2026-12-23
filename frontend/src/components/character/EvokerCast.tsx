import type { ActionPreview } from '../../api/types';

const overchannel = 'overchannel';
const sculpt = 'sculpt-spells';

// The Evoker options a cast entry names after "+".
function evokerPicks(entry: string) {
  const parts = entry.split('+').slice(1);
  const shaped = parts.find(part => part.split('=')[0] === sculpt);
  return { overchannel: parts.includes(overchannel), spared: shaped?.split('=')[1]?.split(',') ?? [] };
}

function evokerEntry(entry: string, picks: ReturnType<typeof evokerPicks>) {
  const parts = entry.split('+').filter(part => part !== overchannel && part.split('=')[0] !== sculpt);
  if (picks.spared.length) parts.push(`${sculpt}=${picks.spared.join(',')}`);
  if (picks.overchannel) parts.push(overchannel);
  return parts.join('+');
}

// What an Evoker may add to a previewed cast: creatures Sculpt Spells protects,
// and Overchannel. The server checks the choices when the cast is previewed again.
export function EvokerCast({ offer, entry, draft, disabled, onDraft, onPreview }: { readonly offer: NonNullable<ActionPreview['evoker']>; readonly entry: string; readonly draft: string; readonly disabled?: boolean; readonly onDraft: (entry: string) => void; readonly onPreview: (entry: string) => void }) {
  const picks = evokerPicks(draft);
  const row = 'flex min-h-11 items-center gap-2';
  return <section aria-label="Evoker options" className="space-y-2">
    {offer.sculpt && <fieldset disabled={disabled}><legend>Sculpt Spells: protect up to {offer.sculpt.limit} (optional)</legend>
      {offer.sculpt.targets.map(target => {
        const chosen = picks.spared.includes(target.id);
        return <label key={target.id} className={row}><input type="checkbox" checked={chosen} disabled={!chosen && picks.spared.length >= offer.sculpt!.limit}
          onChange={() => onDraft(evokerEntry(draft, { ...picks, spared: chosen ? picks.spared.filter(id => id !== target.id) : [...picks.spared, target.id] }))} />{target.label}</label>;
      })}
    </fieldset>}
    {offer.overchannel && <label className={row}><input type="checkbox" disabled={disabled} checked={picks.overchannel} onChange={() => onDraft(evokerEntry(draft, { ...picks, overchannel: !picks.overchannel }))} />{offer.overchannel}</label>}
    {draft !== entry && <button type="button" className="min-h-11 border border-gold px-4 text-gold disabled:opacity-50" disabled={disabled} onClick={() => onPreview(draft)}>Preview with these options</button>}
  </section>;
}
