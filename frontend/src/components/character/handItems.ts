import type { ItemResponse } from '../../api/types';

const staffFoci = ['arcane-focus-quarterstaff', 'druidic-focus-quarterstaff'];

/** The id a record is known by: its own, or that of the bought item or the gear a magic item is made from. */
export function itemSlug(properties: Record<string, unknown>): string {
  if (typeof properties.srd521_id === 'string') return properties.srd521_id;
  const [, family = '', variant = ''] = /\/items\/([^/]+)\/variant\/([^/]+)$/.exec(String(properties.srd521_base ?? properties.srd521_item ?? '')) ?? [];
  if (family === 'arcane-focus' || family === 'druidic-focus') return `${family}-${/^(wooden-)?staff$/.test(variant) ? 'quarterstaff' : variant}`;
  return variant === 'standard' ? family : '';
}

/** The row of the Weapons table a weapon attacks with: a focus staff or a magic staff is also a Quarterstaff. */
export function weaponSlug(properties: Record<string, unknown>): string {
  const slug = itemSlug(properties);
  return staffFoci.includes(slug) || slug.startsWith('staff-of-') ? 'quarterstaff' : slug;
}

/** A weapon, a wand, a hand-held Spellcasting Focus or a spellbook: held and put away rather than worn. */
export function isHandItem(item: ItemResponse): boolean {
  if (item.magic_item?.held) return true;
  const slug = itemSlug(item.properties);
  return item.quantity > 0 && slug !== '' && (item.item_type === 'weapon' || item.item_type === 'misc' && item.quantity === 1 && (slug === 'spellbook' || /^(arcane|druidic)-focus-/.test(slug)));
}

/** What changing this item's equipped state is called. */
export function equipmentChange(item: ItemResponse): string {
  if (isHandItem(item)) return item.equipped ? `Put away ${item.name}` : `Hold ${item.name}`;
  if (item.magic_item?.id === 'ioun-stone') return `${item.equipped ? 'Take down' : 'Toss up'} ${item.name}`;
  if (item.magic_item?.heavy_load) return `${item.equipped ? 'Put away' : 'Take out'} ${item.name}`;
  if (item.item_type !== 'armor') return `${item.equipped ? 'Take off' : 'Put on'} ${item.name}`;
  return `${item.equipped ? 'Remove' : 'Don'} ${item.name}`;
}
