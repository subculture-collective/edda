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

it('takes out what flies and tosses up a stone', () => {
  const thing = (id: string, name: string, equipped: boolean, heavy_load?: number): ItemResponse => ({ id, campaign_id: 'c', name, description: '', item_type: 'misc', rarity: 'rare', properties: { srd521_id: id }, magic_item: { id, gives: '', worn: true, heavy_load }, equipped, quantity: 1 });
  expect(equipmentChange(thing('broom-of-flying', 'Broom of Flying', false, 200))).toBe('Take out Broom of Flying');
  expect(equipmentChange(thing('broom-of-flying', 'Broom of Flying', true, 200))).toBe('Put away Broom of Flying');
  expect(equipmentChange(thing('ioun-stone', 'Ioun Stone', false))).toBe('Toss up Ioun Stone');
  expect(equipmentChange(thing('cloak-of-protection', 'Cloak of Protection', false))).toBe('Put on Cloak of Protection');
});
