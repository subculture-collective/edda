import type { CreationCatalogue, CreationOption, CreationPick, StartingChoices } from '../api/types';

// Option IDs by pick field, as the guided form holds them.
export type CreationPicks = Readonly<Record<string, readonly string[]>>;

export function classCreation(catalogue: CreationCatalogue, className: string) {
  return catalogue.classes.find(entry => entry.name === className);
}

function backgroundCreation(catalogue: CreationCatalogue, name: string) {
  return catalogue.backgrounds.find(entry => entry.name === name);
}

// How many options a pick takes: some orders give one more.
export function requiredCount(pick: CreationPick, picks: CreationPicks): number {
  return pick.count + (pick.extra && picks.order?.[0] === pick.extra.option ? pick.extra.count : 0);
}

// The Human's four extra skills: the first four not already given.
export function humanSkills(catalogue: CreationCatalogue, background: string, classSkills: readonly string[]): CreationOption[] {
  const taken = [...backgroundCreation(catalogue, background)?.skills ?? [], ...classSkills];
  return catalogue.human_skills.filter(skill => !taken.includes(skill.id)).slice(0, 4);
}

// The options still open beside the background and the earlier picks. The
// server checks the same rule (srd521.CreationPick.Offered).
export function offeredOptions(catalogue: CreationCatalogue, background: string, pick: CreationPick, picks: CreationPicks): CreationOption[] {
  const given = backgroundCreation(catalogue, background);
  let within = pick.within ? [...picks[pick.within] ?? []] : null;
  if (within && pick.field === 'expertise') {
    within = [...within, ...given?.skills ?? [], ...humanSkills(catalogue, background, picks.class_skills ?? []).map(skill => skill.id)];
  }
  return pick.options.filter(option =>
    !(pick.field === 'class_skills' && given?.skills.includes(option.id))
    && !(pick.field === 'tool' && option.id === given?.tool)
    && (!within || within.includes(option.id)));
}

// Drops picks that an earlier change closed, such as a prepared spell that left
// the spellbook.
export function prunePicks(catalogue: CreationCatalogue, className: string, background: string, picks: CreationPicks): CreationPicks {
  const kept: Record<string, readonly string[]> = {};
  for (const pick of classCreation(catalogue, className)?.picks ?? []) {
    const open = offeredOptions(catalogue, background, pick, { ...picks, ...kept }).map(option => option.id);
    kept[pick.field] = (picks[pick.field] ?? []).filter(id => open.includes(id)).slice(0, requiredCount(pick, kept));
  }
  return kept;
}

export function unfinishedPicks(catalogue: CreationCatalogue, className: string, picks: CreationPicks): CreationPick[] {
  return (classCreation(catalogue, className)?.picks ?? []).filter(pick => (picks[pick.field] ?? []).length !== requiredCount(pick, picks));
}

export function startingChoices(catalogue: CreationCatalogue, className: string, alignment: string, picks: CreationPicks): StartingChoices {
  const choices: Record<string, string | string[]> = { alignment };
  for (const pick of classCreation(catalogue, className)?.picks ?? []) {
    const ids = [...picks[pick.field] ?? []];
    choices[pick.field] = pick.list ? ids : ids[0];
  }
  return choices as unknown as StartingChoices;
}

const abilityOrder = ['strength', 'dexterity', 'constitution', 'intelligence', 'wisdom', 'charisma'];

// The level 1 character the choices make, for the player to review.
export function creationSummary(catalogue: CreationCatalogue, className: string, background: string, choices: StartingChoices): string {
  const entry = classCreation(catalogue, className);
  if (!entry) return '';
  const raised = backgroundCreation(catalogue, background)?.abilities ?? [];
  const score = (ability: string) => entry.abilities[ability] + (raised.includes(ability) ? 1 : 0);
  const names = (field: string, ids: readonly string[]) => ids.map(id => entry.picks.find(pick => pick.field === field)?.options.find(option => option.id === id)?.name ?? id).join(', ');
  const given = backgroundCreation(catalogue, background)?.skills ?? [];
  const skillNames = [...given.map(id => catalogue.human_skills.find(skill => skill.id === id)?.name ?? id), ...humanSkills(catalogue, background, choices.class_skills).map(skill => skill.name)];
  return [
    `SRD 5.2.1 Human ${background} ${className}, level 1`,
    `${entry.hit_die + Math.floor((score('constitution') - 10) / 2)} HP`,
    abilityOrder.map(ability => `${ability.slice(0, 3).toUpperCase()} ${score(ability)}`).join(', '),
    ...entry.picks.map(pick => {
      const value = choices[pick.field as keyof StartingChoices] ?? [];
      return `${pick.label}: ${names(pick.field, Array.isArray(value) ? value : [value])}`;
    }),
    `other skills: ${skillNames.join(', ')}`,
    'choose your starting equipment on the character sheet when the campaign starts',
  ].join(' · ');
}
