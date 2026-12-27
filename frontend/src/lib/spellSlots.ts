import type { CharacterSheetProjection } from '../api/types';

/** The levels of which the character has a spell slot left: its own, Pact Magic's beside another class's, or one made of Sorcery Points. */
export const openSlots = (sheet: Pick<CharacterSheetProjection, 'resources'>): number[] =>
  [1, 2, 3, 4, 5, 6, 7, 8, 9].filter(level => sheet.resources.some(r => ['spell', 'pact', 'created'].some(kind => r.id === `${kind}-slot-${level}`) && r.current > 0));
