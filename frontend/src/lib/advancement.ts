import type { CharacterSheetProjection } from '../api/types';

// The Hit Die and fixed Hit Points each advancing class uses.
const hitDice: Record<string, [die: number, fixed: number]> = { fighter: [10, 6], barbarian: [12, 7], bard: [8, 5], cleric: [8, 5], druid: [8, 5], monk: [8, 5], sorcerer: [6, 4], paladin: [10, 6], warlock: [8, 5], rogue: [8, 5] };

const capitalized = (name: string) => name.charAt(0).toUpperCase() + name.slice(1);

/** The class named by a sheet scope or receipt class, such as "Cleric". */
export const className = (scope: string) => capitalized(scope.split('-')[0] || 'fighter');

/** The Hit Die a class advances with. */
export const advancementDie = (klass: string) => hitDice[klass]?.[0] ?? 10;

/**
 * The isolated Fighter, Barbarian, Bard, Cleric, Druid, Monk, Paladin, Warlock or Rogue fixture below level 20
 * that has earned the next level. The server still decides availability.
 */
export function advancingFixture(sheet: CharacterSheetProjection) {
  const match = /^(fighter|barbarian|bard|cleric|druid|monk|paladin|warlock|rogue)-(\d+)-features-isolated-fixture$/.exec(sheet.scope);
  if (!match) return null;
  const level = Number(match[2]);
  const [die, fixed] = hitDice[match[1]];
  if (level >= 20 || sheet.progression.current_xp < sheet.progression.next_level_xp) return null;
  return { label: capitalized(match[1]), level, die, fixed };
}
