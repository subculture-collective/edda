import { expect, it } from 'vitest';
import type { ItemResponse } from '../src/api/types';
import { equipmentChange, isHandItem, weaponSlug } from '../src/components/character/handItems';

it('holds a magic staff and attacks with it as a Quarterstaff', () => {
  const staff: ItemResponse = { id: 'fire', campaign_id: 'c', name: 'Staff of Fire', description: '', item_type: 'weapon', rarity: 'very_rare', properties: { srd521_item: 'srd-5.2.1:content/items/staff-of-fire/variant/standard' }, equipped: false, quantity: 1 };
  expect(weaponSlug(staff.properties)).toBe('quarterstaff');
  expect(weaponSlug({ srd521_id: 'staff-of-the-woodlands' })).toBe('quarterstaff');
  expect(weaponSlug({ srd521_id: 'arcane-focus-quarterstaff' })).toBe('quarterstaff');
  expect(weaponSlug({ srd521_id: 'longsword' })).toBe('longsword');
  expect(isHandItem(staff)).toBe(true);
  expect(equipmentChange(staff)).toBe('Hold Staff of Fire');
});
