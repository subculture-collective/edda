type Capability = { id: string; playable: boolean };

// A Barbarian's Brutal Strike choices as entry options and labels: one effect,
// from level 17 two different ones for the same dice, and a follow of up to
// half the Speed after Forceful Blow. Each may come with the Reckless Attack it
// needs or after one made earlier in the turn.
export const brutalStrikes = (capabilities: Capability[]): [string, string][] => {
  const has = (id: string) => capabilities.some(c => c.playable && c.id === id);
  if (!has('brutal-strike')) return [];
  const effects = [['forceful-blow', 'Forceful Blow'], ['hamstring-blow', 'Hamstring Blow'], ...(has('improved-brutal-strike') ? [['staggering-blow', 'Staggering Blow'], ['sundering-blow', 'Sundering Blow']] : [])];
  const pairs = has('improved-brutal-strike-17') ? effects.flatMap((first, i) => effects.slice(i + 1).map(second => [first, second])) : [];
  return [
    ...[...effects.map(effect => [effect]), ...pairs].flatMap((chosen): [string, string][] => {
      const options = chosen.map(([id]) => `+brutal-${id}`).join('');
      const names = chosen.map(([, label]) => label).join(' and ');
      return [[`+reckless${options}`, `Reckless Attack and Brutal Strike (${names})`], [options, `Brutal Strike (${names}) after a Reckless Attack`]];
    }),
    ...[5, 10, 15, 20].map((feet): [string, string] => [`+reckless+brutal-forceful-blow+follow-${feet}`, `Reckless Attack and Brutal Strike (Forceful Blow), then follow ${feet} feet`]),
  ];
};

// A Druid's Primal Strike, once per turn on a hit with a weapon or a Beast form's attack.
export const primalStrikes = (capabilities: Capability[]): [string, string][] =>
  capabilities.some(c => c.playable && c.id === 'primal-strike') ? ['Cold', 'Fire', 'Lightning', 'Thunder'].map(type => [`+primal-${type.toLowerCase()}`, `Primal Strike (${type}, first hit of your turn)`]) : [];

// What a Barbarian, a Monk or a Druid can add to a weapon attack, as entry options
// and labels. The server checks each against the weapon and the turn.
export const strikeChoices = (capabilities: Capability[]): [string, string][] => {
  const has = (id: string) => capabilities.some(c => c.playable && c.id === id);
  return [
    ...(has('reckless-attack') ? [['+reckless', 'Reckless Attack (your first attack roll this turn)'] as [string, string]] : []),
    ...brutalStrikes(capabilities),
    ...(has('stunning-strike') ? [['+stun', 'Stunning Strike on a hit (1 Focus Point, Monk weapon)'] as [string, string]] : []),
    ...primalStrikes(capabilities),
  ];
};
