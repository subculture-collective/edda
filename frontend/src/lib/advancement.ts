import type { CasterLevelChoice, CharacterSheetProjection, ClassLevelOption, InitiateOptions } from '../api/types';

// The Hit Die and fixed Hit Points each advancing class uses.
const hitDice: Record<string, [die: number, fixed: number]> = { fighter: [10, 6], barbarian: [12, 7], bard: [8, 5], cleric: [8, 5], druid: [8, 5], monk: [8, 5], sorcerer: [6, 4], wizard: [6, 4], paladin: [10, 6], warlock: [8, 5], rogue: [8, 5], ranger: [10, 6] };

const capitalized = (name: string) => name.charAt(0).toUpperCase() + name.slice(1);

/** The class named by a sheet scope or receipt class, such as "Cleric". */
export const className = (scope: string) => capitalized(scope.split('-')[0] || 'fighter');

/** The classes of a character and their levels, its first class first. */
export function classLevels(sheet: CharacterSheetProjection): { class: string; label: string; level: number }[] {
  if (sheet.classes?.length) return sheet.classes;
  const [, name, level] = /^([a-z]+)-(\d+)-/.exec(sheet.scope) ?? [];
  return name ? [{ class: name, label: capitalized(name), level: Number(level) }] : [];
}

/** The character's level in one class, or 0. */
export const classLevel = (sheet: CharacterSheetProjection | undefined, name: string) => sheet ? classLevels(sheet).find(held => held.class === name)?.level ?? 0 : 0;

/** How many weapon kinds a Fighter of this level masters. */
export const fighterMasteries = (level: number) => level >= 16 ? 6 : level >= 10 ? 5 : level >= 4 ? 4 : 3;

/** The classes a level can be taken in through the class form: all of them, or the new ones when the character has one class, whose own entries stay in the menu. */
export const formClasses = (sheet: CharacterSheetProjection) => (sheet.class_options ?? []).filter(option => sheet.classes?.length || option.level === 1);

/** What a class asks for with these picks: a choice another one opens appears with it. */
export function classGroups(option: ClassLevelOption, picks: Record<string, string[]>, sheet: CharacterSheetProjection): CasterLevelChoice[] {
  const open = option.choices.filter(({ needs }) => !needs || picks[needs.split('/')[0]]?.includes(needs.split('/')[1]));
  return open.map(group => group.verb === 'prepared' && picks.spellbook ? { ...group, options: group.options.filter(id => picks.spellbook.includes(id)) } : bookGroup(group, picks, sheet));
}

/** A Wizard's choice from its spellbook, which holds the spells it is learning too. */
export function bookGroup(group: CasterLevelChoice, picks: Record<string, string[]>, sheet: CharacterSheetProjection): CasterLevelChoice {
  if (!fromSpellbook(group.verb)) return group;
  const book = sheet.spellbook?.away ? sheet.spellbook.unwritten : sheet.spellbook?.book;
  return { ...group, options: group.options.filter(id => [book, picks['learn-wizard-spell'], picks['learn-savant']].some(held => held?.includes(id))) };
}

/** The Hit Die a class advances with. */
export const advancementDie = (klass: string) => hitDice[klass]?.[0] ?? 10;

/**
 * The class sheet below level 20 that has earned the next level. The server still decides availability.
 */
export function advancingFixture(sheet: CharacterSheetProjection) {
  // The first Fighter and Cleric records join the class records at their last level.
  const match = /^(fighter)-(2)-(?:chain-mail|unarmored)-defense-fixture$/.exec(sheet.scope) ?? /^(cleric)-(1)-cure-wounds-self-fixture$/.exec(sheet.scope)
    ?? /^(fighter|barbarian|bard|cleric|druid|monk|paladin|sorcerer|wizard|warlock|rogue|ranger)-(\d+)-features-isolated-fixture$/.exec(sheet.scope);
  if (!match) return null;
  const level = Number(match[2]);
  const [die, fixed] = hitDice[match[1]];
  if (level >= 20 || sheet.progression.current_xp < sheet.progression.next_level_xp) return null;
  if (match[1] === 'sorcerer' && !sheet.sorcerer_level_choices?.length) return null;
  if (match[1] === 'cleric' && level === 1 && !sheet.cleric_level_choices?.length) return null;
  if (match[1] === 'wizard' && !sheet.wizard_level_choices?.length) return null;
  // Empty at a level with nothing to choose; absent when the Ranger can't advance.
  if (match[1] === 'ranger' && !sheet.ranger_level_choices) return null;
  return { label: capitalized(match[1]), level, die, fixed };
}

// Keep the player's selections separate from the sheet until confirmation.
// Skill choices share one entry. Each spell has its own learn or swap entry.
// A Warlock's Skilled lesson is offered as an outline: the player adds three
// different skills or tools, "lessons-of-the-first-ones:skilled:a,b,c".
export const skilledLesson = 'lessons-of-the-first-ones:skilled';
export const isSkilledLesson = (id: string) => id === skilledLesson || id.startsWith(`${skilledLesson}:`);
export const skilledPicks = (id: string) => id.slice(skilledLesson.length + 1).split(',');
export const completeLesson = (id: string) => !isSkilledLesson(id) || new Set(skilledPicks(id).filter(Boolean)).size === 3;

/** What the player picked for Magic Initiate: a new feat, or one changed spell. */
export type InitiatePicks = Partial<Record<'list' | 'ability' | 'first' | 'second' | 'spell' | 'drop' | 'add', string>>;

export const initiateReplace = 'replace/magic-initiate';

/** The offered list the picks use: the named one, or the only one. */
export const initiateOffer = (offers: InitiateOptions[], picks: InitiatePicks) => offers.find(offer => offer.list === picks.list) ?? (offers.length === 1 ? offers[0] : undefined);

/** The entry that names a Magic Initiate choice, or null while a pick is missing. */
export function initiateEntry(name: string, offers: InitiateOptions[], picks: InitiatePicks): string | null {
  const list = initiateOffer(offers, picks)?.list;
  if (name === initiateReplace) return list && picks.drop && picks.add ? `${name}/list=${list}+drop=${picks.drop}+add=${picks.add}` : null;
  if (!list || !picks.ability || !picks.first || !picks.second || picks.first === picks.second || !picks.spell) return null;
  return `${name}/list=${list}+ability=${picks.ability}+cantrips=${picks.first},${picks.second}+spell=${picks.spell}`;
}

/** Wizard choices that name a spell already in the book or added this level. */
export const fromSpellbook = (verb: string) => verb === 'prepare-wizard-spell' || verb === 'signature-spell' || verb.startsWith('mastery-level-');

export function casterEntries(groups: CasterLevelChoice[], picks: Record<string, string[]>): string[] | null {
  const entries: string[] = [];
  const learned = new Set<string>();
  const prepared = new Set<string>();
  const expert = new Set<string>();
  for (const { verb, count, replace, options } of groups) {
    // A Wizard can prepare or master a spell learned on this same level. A
    // mastered or signature spell stays outside the prepared list. Expertise is
    // for a skill the character has, also one learned with it.
    const selected = verb === 'expertise' ? expert : fromSpellbook(verb) || verb === 'prepared' ? prepared : learned;
    const values = picks[verb] ?? [];
    if (replace && !values[0]) continue;
    const additions = replace ? values.slice(1) : values;
    if (additions.length !== count || (replace && !replace.includes(values[0]))) return null;
    for (const id of additions) {
      const offered = isSkilledLesson(id) ? skilledLesson : id;
      if (!options.includes(offered) || selected.has(offered) || !completeLesson(id)) return null;
      selected.add(offered);
    }
    // Each new Warlock choice is its own entry, like a learned spell.
    if ((verb.startsWith('learn-') && verb !== 'learn-metamagic') || ['prepare-wizard-spell', 'signature-spell', 'cantrip', 'spell', 'invocation', 'arcanum'].includes(verb)) entries.push(...values.map(id => `${verb}/${id}`));
    else entries.push([verb, ...values].join('/'));
  }
  return entries;
}
