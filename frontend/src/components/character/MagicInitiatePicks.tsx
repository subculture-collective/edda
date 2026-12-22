import type { InitiateOption, InitiateOptions } from '../../api/types';
import { initiateOffer, initiateReplace, type InitiatePicks } from '../../lib/advancement';

const abilities = ['intelligence', 'wisdom', 'charisma'].map(id => ({ id, name: id.charAt(0).toUpperCase() + id.slice(1) }));

function Pick({ label, value, options, change }: { label: string; value?: string; options: InitiateOption[]; change: (value: string) => void }) {
  return <label className="block">{label}
    <select className="block min-h-11 w-full max-w-full bg-midnight p-2" value={value ?? ''} onChange={event => change(event.target.value)}>
      <option value="">Choose one</option>
      {options.map(option => <option key={option.id} value={option.id}>{option.name}</option>)}
    </select>
  </label>;
}

// MagicInitiatePicks names the ability and spells of a new Magic Initiate feat,
// or the one spell a saved feat changes. The server offers the spells.
export function MagicInitiatePicks({ name, offers, picks, disabled, change }: { name: string; offers: InitiateOptions[]; picks: InitiatePicks; disabled: boolean; change: (picks: InitiatePicks) => void }) {
  const offer = initiateOffer(offers, picks);
  const set = (key: keyof InitiatePicks) => (value: string) => change({ ...picks, [key]: value });
  const lists = offers.map(({ list }) => ({ id: list, name: list.charAt(0).toUpperCase() + list.slice(1) }));
  const listPick = offers.length > 1 && <Pick label="Spell list" value={picks.list} options={lists} change={list => change({ ability: picks.ability, list })} />;
  if (name === initiateReplace) {
    const chosen = offer?.chosen ?? [];
    const pool = (picks.drop && picks.drop === chosen[2]?.id ? offer?.spells : offer?.cantrips) ?? [];
    return <fieldset disabled={disabled} className="min-w-0 space-y-2 text-sm">
      <legend>Magic Initiate: change one spell</legend>
      {listPick}
      <Pick label="Spell to give up" value={picks.drop} options={chosen} change={drop => change({ ...picks, drop, add: undefined })} />
      {picks.drop && <Pick label="New spell" value={picks.add} options={pool.filter(option => !chosen.some(({ id }) => id === option.id))} change={set('add')} />}
    </fieldset>;
  }
  return <fieldset disabled={disabled} className="min-w-0 space-y-2 text-sm">
    <legend>Magic Initiate: an ability, two cantrips and a level 1 spell</legend>
    {listPick}
    {offer && <>
      <Pick label="Spellcasting ability for these spells" value={picks.ability} options={abilities} change={set('ability')} />
      <Pick label="First cantrip" value={picks.first} options={offer.cantrips.filter(({ id }) => id !== picks.second)} change={set('first')} />
      <Pick label="Second cantrip" value={picks.second} options={offer.cantrips.filter(({ id }) => id !== picks.first)} change={set('second')} />
      <Pick label="Level 1 spell" value={picks.spell} options={offer.spells} change={set('spell')} />
    </>}
  </fieldset>;
}
