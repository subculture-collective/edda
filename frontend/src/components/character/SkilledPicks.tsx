import { skilledLesson, skilledPicks } from '../../lib/advancement';

const skills = ['acrobatics', 'animal-handling', 'arcana', 'athletics', 'deception', 'history', 'insight', 'intimidation', 'investigation', 'medicine', 'nature', 'perception', 'performance', 'persuasion', 'religion', 'sleight-of-hand', 'stealth', 'survival'];
const tools = ['alchemists-supplies', 'brewers-supplies', 'calligraphers-supplies', 'carpenters-tools', 'cartographers-tools', 'cobblers-tools', 'cooks-utensils', 'disguise-kit', 'forgery-kit', 'gaming-set', 'glassblowers-tools', 'herbalism-kit', 'jewelers-tools', 'leatherworkers-tools', 'masons-tools', 'musical-instrument', 'navigators-tools', 'painters-supplies', 'poisoners-kit', 'potters-tools', 'smiths-tools', 'thieves-tools', 'tinkers-tools', 'weavers-tools', 'woodcarvers-tools'];
const options = (ids: string[]) => ids.map(id => <option key={id} value={id}>{id.replaceAll('-', ' ')}</option>);

// SkilledPicks names the three skills or tools of a Warlock's Skilled lesson.
// The server refuses one the Warlock is already proficient in.
export function SkilledPicks({ value, disabled, change }: { value: string; disabled: boolean; change: (value: string) => void }) {
  const picks = skilledPicks(value);
  return <fieldset disabled={disabled} className="min-w-0 space-y-2 text-sm">
    <legend>Skilled: three skills or tools you are not proficient in</legend>
    {[0, 1, 2].map(index => <label key={index} className="block">Skilled proficiency {index + 1}
      <select className="block min-h-11 w-full max-w-full bg-midnight p-2" value={picks[index] ?? ''}
        onChange={event => change(`${skilledLesson}:${[0, 1, 2].map(i => i === index ? event.target.value : picks[i] ?? '').join(',')}`)}>
        <option value="">Choose one</option>
        <optgroup label="Skills">{options(skills)}</optgroup>
        <optgroup label="Tools">{options(tools)}</optgroup>
      </select>
    </label>)}
  </fieldset>;
}
