import type { CreationCatalogue, CreationOption, CreationPick, StartingChoices } from '../api/types';

// Option IDs by pick field, as the guided form holds them.
export type CreationPicks = Readonly<Record<string, readonly string[]>>;

// The names the guided form holds before its picks. race is the species.
export interface CreationOrigin {
  readonly race: string;
  readonly class: string;
  readonly background: string;
}

const named = <T extends { name: string }>(entries: readonly T[], name: string) => entries.find(entry => entry.name === name);

export const classCreation = (catalogue: CreationCatalogue, name: string) => named(catalogue.classes, name);
export const speciesCreation = (catalogue: CreationCatalogue, name: string) => named(catalogue.species, name);
const backgroundCreation = (catalogue: CreationCatalogue, name: string) => named(catalogue.backgrounds, name);

// The species' picks and then the class's, in the order the form shows them.
function originPicks(catalogue: CreationCatalogue, origin: CreationOrigin): CreationPick[] {
  return [...speciesCreation(catalogue, origin.race)?.picks ?? [], ...classCreation(catalogue, origin.class)?.picks ?? []];
}

// How many options a pick takes: some orders give one more.
export function requiredCount(pick: CreationPick, picks: CreationPicks): number {
  return pick.count + (pick.extra && picks.order?.[0] === pick.extra.option ? pick.extra.count : 0);
}

// The Human's four extra skills: the first four not already given.
function humanSkills(catalogue: CreationCatalogue, origin: CreationOrigin, classSkills: readonly string[]): CreationOption[] {
  if (origin.race !== 'Human') return [];
  const taken = [...backgroundCreation(catalogue, origin.background)?.skills ?? [], ...classSkills];
  return catalogue.human_skills.filter(skill => !taken.includes(skill.id)).slice(0, 4);
}

// The options still open beside the background, the species and the earlier
// picks. The server checks the same rule (srd521.CreationPick.Offered).
export function offeredOptions(catalogue: CreationCatalogue, origin: CreationOrigin, pick: CreationPick, picks: CreationPicks): CreationOption[] {
  const given = backgroundCreation(catalogue, origin.background);
  const speciesSkill = picks.species_skill ?? [];
  let within = pick.within ? [...picks[pick.within] ?? []] : null;
  if (within && pick.field === 'expertise') {
    within = [...within, ...given?.skills ?? [], ...speciesSkill, ...humanSkills(catalogue, origin, picks.class_skills ?? []).map(skill => skill.id)];
  }
  const spells = speciesCreation(catalogue, origin.race)?.spells ?? {};
  const known = pick.field === 'cantrips' || pick.field === 'prepared' ? [...spells[''] ?? [], ...spells[picks.lineage?.[0] ?? ''] ?? []] : [];
  return pick.options.filter(option =>
    !((pick.field === 'class_skills' || pick.field === 'species_skill') && given?.skills.includes(option.id))
    && !(pick.field === 'class_skills' && speciesSkill.includes(option.id))
    && !known.includes(option.id)
    && !(pick.field === 'tool' && !pick.list && option.id === given?.tool)
    && (!within || within.includes(option.id)));
}

// Drops picks that an earlier change closed, such as a prepared spell that left
// the spellbook.
export function prunePicks(catalogue: CreationCatalogue, origin: CreationOrigin, picks: CreationPicks): CreationPicks {
  const kept: Record<string, readonly string[]> = {};
  for (const pick of originPicks(catalogue, origin)) {
    const open = offeredOptions(catalogue, origin, pick, kept).map(option => option.id);
    kept[pick.field] = (picks[pick.field] ?? []).filter(id => open.includes(id)).slice(0, requiredCount(pick, kept));
  }
  return kept;
}

export function unfinishedPicks(catalogue: CreationCatalogue, origin: CreationOrigin, picks: CreationPicks): CreationPick[] {
  return originPicks(catalogue, origin).filter(pick => (picks[pick.field] ?? []).length !== requiredCount(pick, picks));
}

export function startingChoices(catalogue: CreationCatalogue, origin: CreationOrigin, alignment: string, picks: CreationPicks): StartingChoices {
  const choices: Record<string, string | string[] | undefined> = { species: speciesCreation(catalogue, origin.race)?.id, alignment };
  for (const pick of originPicks(catalogue, origin)) {
    const ids = [...picks[pick.field] ?? []];
    choices[pick.field] = pick.list ? ids : ids[0];
  }
  return choices as unknown as StartingChoices;
}

const abilityOrder = ['strength', 'dexterity', 'constitution', 'intelligence', 'wisdom', 'charisma'];

// The level 1 character the choices make, for the player to review.
export function creationSummary(catalogue: CreationCatalogue, origin: CreationOrigin, choices: StartingChoices): string {
  const entry = classCreation(catalogue, origin.class);
  if (!entry) return '';
  const raised = backgroundCreation(catalogue, origin.background)?.abilities ?? [];
  const score = (ability: string) => entry.abilities[ability] + (raised.includes(ability) ? 1 : 0);
  const picks = originPicks(catalogue, origin);
  const names = (pick: CreationPick, ids: readonly string[]) => ids.map(id => pick.options.find(option => option.id === id)?.name ?? id).join(', ');
  const given = backgroundCreation(catalogue, origin.background)?.skills ?? [];
  const skillNames = [...given.map(id => catalogue.human_skills.find(skill => skill.id === id)?.name ?? id), ...humanSkills(catalogue, origin, choices.class_skills).map(skill => skill.name)];
  return [
    `SRD 5.2.1 ${origin.race} ${origin.background} ${origin.class}, level 1`,
    `${entry.hit_die + Math.floor((score('constitution') - 10) / 2) + (speciesCreation(catalogue, origin.race)?.hit_points ?? 0)} HP`,
    abilityOrder.map(ability => `${ability.slice(0, 3).toUpperCase()} ${score(ability)}`).join(', '),
    ...picks.map(pick => {
      const value = choices[pick.field as keyof StartingChoices] ?? [];
      return `${pick.label}: ${names(pick, Array.isArray(value) ? value : [value])}`;
    }),
    `other skills: ${skillNames.join(', ')}`,
    'choose your starting equipment on the character sheet when the campaign starts',
  ].join(' · ');
}
