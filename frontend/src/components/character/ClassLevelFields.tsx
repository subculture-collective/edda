import type { CasterLevelChoice, ClassLevelOption } from '../../api/types';
import { CasterLevelChoices } from './CasterLevelChoices';

/** The class of an earned level and everything that class asks for. */
export function ClassLevelFields({ options, option, groups, picks, disabled, onClass, onPicks }: {
  options: ClassLevelOption[];
  option?: ClassLevelOption;
  groups: CasterLevelChoice[];
  picks: Record<string, string[]>;
  disabled: boolean;
  onClass: (name: string) => void;
  onPicks: (next: Record<string, string[]>) => void;
}) {
  return <div className="space-y-2 text-sm">
    <label className="block">Class
      <select className="block min-h-11 w-full max-w-full bg-midnight p-2" value={option?.class ?? ''} disabled={disabled} onChange={event => onClass(event.target.value)}>
        <option value="">Choose a class</option>
        {options.map(({ class: name, label, level, hit_die, reason }) => <option key={name} value={name}>{label} level {level} (d{hit_die}){reason ? ': not open' : ''}</option>)}
      </select>
    </label>
    {option?.reason && <p role="alert" className="text-ruby">{option.reason}</p>}
    {option && !option.reason && option.level === 1 && <p>Proficiencies: {option.gives || 'none'}.</p>}
    {groups.length > 0 && <CasterLevelChoices groups={groups} picks={picks} disabled={disabled} change={onPicks} />}
  </div>;
}
