import type { CreationCatalogue, CreationPick } from '../../api/types';
import { classCreation, offeredOptions, prunePicks, requiredCount, speciesCreation, type CreationOrigin, type CreationPicks as Picks } from '../../lib/creationChoices';

const capitalized = (text: string) => text.charAt(0).toUpperCase() + text.slice(1);

// The species' choices and then the class's.
export function CreationPicks({ catalogue, origin, picks, onChange }: { readonly catalogue: CreationCatalogue; readonly origin: CreationOrigin; readonly picks: Picks; readonly onChange: (picks: Picks) => void }) {
  const set = (pick: CreationPick, ids: readonly string[]) => onChange(prunePicks(catalogue, origin, { ...picks, [pick.field]: ids }));

  const field = (pick: CreationPick, siblings: readonly CreationPick[]) => {
    const chosen = picks[pick.field] ?? [];
    const count = requiredCount(pick, picks);
    const options = offeredOptions(catalogue, origin, pick, picks);
    if (!pick.list) {
      const summary = options.find(option => option.id === chosen[0])?.summary;
      return <label key={pick.field} className="block space-y-2">
        <span className="font-medium text-champagne/80">{capitalized(pick.label)}</span>
        <select value={chosen[0] ?? ''} aria-label={capitalized(pick.label)} onChange={event => set(pick, [event.target.value])}
          className="w-full border-2 border-sapphire/20 bg-obsidian px-4 py-3 text-sm text-champagne focus:border-sapphire focus:outline-none focus:ring-2 focus:ring-sapphire/40">
          <option value="" disabled>Choose one</option>
          {options.map(option => <option key={option.id} value={option.id}>{option.name}</option>)}
        </select>
        {summary && <span className="block text-champagne/70">{summary}</span>}
      </label>;
    }
    return <fieldset key={pick.field} className="border border-sapphire/30 p-4">
      <legend className="px-1 font-medium text-champagne/80">{capitalized(pick.label)}: {chosen.length} of {count} chosen</legend>
      {options.length === 0 && <p className="text-pewter">Choose your {siblings.find(other => other.field === pick.within)?.label} first.</p>}
      <div className="grid grid-cols-1 gap-x-4 sm:grid-cols-2 lg:grid-cols-3">
        {options.map(option => {
          const checked = chosen.includes(option.id);
          return <label key={option.id} className="flex min-h-11 items-center gap-3">
            <input type="checkbox" checked={checked} disabled={!checked && chosen.length >= count}
              onChange={() => set(pick, checked ? chosen.filter(id => id !== option.id) : [...chosen, option.id])} />
            <span className="wrap-break-word">{option.name}</span>
          </label>;
        })}
      </div>
    </fieldset>;
  };

  return <>
    {[speciesCreation(catalogue, origin.race), classCreation(catalogue, origin.class)].map(entry => entry && <section key={entry.id} aria-label={`${entry.name} starting choices`} className="space-y-5 border-t-2 border-sapphire/30 pt-6 text-sm text-champagne">
      <h3 className="font-heading text-lg uppercase tracking-wide text-gold">{entry.name} starting choices</h3>
      <p className="text-champagne/70">{'hit_die' in entry && 'Level 1: '}{entry.summary}</p>
      {entry.picks.map(pick => field(pick, entry.picks))}
    </section>)}
  </>;
}
