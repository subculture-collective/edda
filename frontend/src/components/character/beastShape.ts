import type { CharacterSheetProjection } from '../../api/types';

const prefix = 'form-attack:';
const nimble = `${prefix}nimble-escape`;

export const isFormAttack = (entry: string) => entry.startsWith(prefix);

/** The actions of the Beast that the character is, by Polymorph or Wild Shape, by entry. */
export const formAttacks = (sheet: CharacterSheetProjection) => sheet.capabilities.filter(c => isFormAttack(c.id) && c.id !== nimble && c.playable);

/** A big cat's Bonus Action: Disengage or Hide. */
export const hasNimbleEscape = (sheet: CharacterSheetProjection) => sheet.capabilities.some(c => c.id === nimble);

/** The name of a Beast's attack that a Reaction offers, such as "bite". */
export const formAttackName = (sheet: CharacterSheetProjection, entry: string) => formAttacks(sheet).find(c => c.id === entry)?.label.split(': ').at(-1) ?? entry.slice(prefix.length).replaceAll('-', ' ');
