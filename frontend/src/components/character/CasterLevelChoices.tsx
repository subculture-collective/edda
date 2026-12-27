import type { CasterLevelChoice } from '../../api/types';
import { isSkilledLesson, skilledLesson } from '../../lib/advancement';
import { SkilledPicks } from './SkilledPicks';

type Picks = Record<string, string[]>;

export function CasterLevelChoices({ groups, picks, disabled, change }: {
  groups: CasterLevelChoice[];
  picks: Picks;
  disabled: boolean;
  change: (next: Picks) => void;
}) {
  return <fieldset disabled={disabled} className="min-w-0 space-y-2 text-sm">
    <legend>Class level choices</legend>
    {groups.map(({ verb, label, count, replace, options }) => {
      const values = picks[verb] ?? [];
      const select = (index: number, name: string, items: string[], placeholder = 'Choose one') => {
        const value = values[index] ?? '';
        const set = (id: string) => {
          const next = values.slice();
          next[index] = id;
          if (replace && index === 0) next.length = 1;
          change({ ...picks, [verb]: next });
        };
        // The Skilled lesson is an outline that takes three proficiencies.
        const skilled = isSkilledLesson(value) && items.includes(skilledLesson);
        return <div key={index} className="space-y-2">
          <label className="block">{name}
            <select className="block min-h-11 w-full max-w-full bg-midnight p-2" value={skilled ? skilledLesson : value} onChange={event => set(event.target.value)}>
              <option value="">{placeholder}</option>
              {items.map(id => <option key={id} value={id}>{id.replaceAll(/[-_]/g, ' ')}</option>)}
            </select>
          </label>
          {skilled && <SkilledPicks value={value} disabled={disabled} change={set} />}
        </div>;
      };
      return <div key={verb} className="space-y-2">
        {replace ? <>
          {select(0, label, replace, 'Keep current choices')}
          {values[0] && select(1, `Replacement for ${values[0].replaceAll('-', ' ')}`, options)}
        </> : Array.from({ length: count }, (_, i) => select(i, count > 1 ? `${label} ${i + 1}` : label, options))}
      </div>;
    })}
    <p>{groups.some(g => g.verb === 'prepare-wizard-spell' || g.verb === 'spellbook')
      ? 'Choose distinct spells for your book. You can prepare a spell you just added.'
      : 'Choose a different skill or spell in each field. Replacements are optional.'}</p>
  </fieldset>;
}
