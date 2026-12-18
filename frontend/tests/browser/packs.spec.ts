import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`unpack equipment, cancel and reconnect at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'item-use', entry_id: 'pack:unpack' };
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: 'pack', can_unpack: true, name: 'Explorer pack', item_type: 'misc', rarity: 'uncommon', description: 'A wand.', campaign_id: 'alpha', player_character_id: 'hero', quantity: 1, equipped: false, properties: {} },
    ] }));
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: false },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('kind')).toBe(intent.kind);
      expect(query.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, max_targets: 3, targets: [{ id: 'a', label: 'First' }, { id: 'b', label: 'Second' }], options: ['Unpack one pack?'], costs: [], source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toBeUndefined();
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Pack unpacked.', combat_active: true, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();

    const open = page.getByRole('button', { name: 'Preview unpack Explorer pack' });
    await open.click();
    await expect(page.getByText('Unpack one pack?')).toBeVisible();
    await page.getByText('Cancel unpack').click();
    expect(confirmations).toBe(0);
    await open.click();
    await page.getByText('Confirm unpack').click();
    await expect(page.getByText('Retry unpack')).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(page.getByRole('region', { name: 'Saved unpack result' })).toContainText('Pack unpacked.');
    expect(confirmations).toBe(1);
  });
}

for (const width of [1440, 390]) {
  test(`roll tool check, cancel and reconnect at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'item-use', entry_id: 'pack:utilize-1' };
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: 'pack', tool_tasks: ['pick lock (dexterity DC 15)'], name: 'Tools', item_type: 'misc', rarity: 'uncommon', description: 'A wand.', campaign_id: 'alpha', player_character_id: 'hero', quantity: 1, equipped: false, properties: {} },
    ] }));
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: false },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('kind')).toBe(intent.kind);
      expect(query.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, max_targets: 3, targets: [{ id: 'a', label: 'First' }, { id: 'b', label: 'Second' }], options: ['Pick lock DC 15?'], costs: [], source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toBeUndefined();
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Check saved.', combat_active: true, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();

    const open = page.getByRole('button', { name: 'Preview tool check Tools' });
    await open.click();
    await expect(page.getByText('Pick lock DC 15?')).toBeVisible();
    await page.getByText('Cancel tool check').click();
    expect(confirmations).toBe(0);
    await open.click();
    await page.getByText('Confirm tool check').click();
    await expect(page.getByText('Retry tool check')).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(page.getByRole('region', { name: 'Saved tool check result' })).toContainText('Check saved.');
    expect(confirmations).toBe(1);
  });
}

for (const width of [1440, 390]) {
  test(`writing, cancel and reconnect at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'item-use', entry_id: 'paper:write-10' };
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: 'paper', can_write: true, name: 'Parchment', item_type: 'misc', rarity: 'common', description: 'Parchment.', campaign_id: 'alpha', player_character_id: 'hero', quantity: 10, equipped: false, properties: {} },
    ] }));
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: false },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('kind')).toBe(intent.kind);
      expect(query.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, targets: [], options: ['Write about 2500 words?'], costs: [{ resource_id: 'parchment', amount: 10 }], source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toBeUndefined();
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Used 10 parchment sheets.', combat_active: true, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();

    const open = page.getByRole('button', { name: 'Preview writing Parchment — 10 sheets' });
    await open.click();
    await expect(page.getByText('Write about 2500 words?')).toBeVisible();
    await page.getByText('Cancel writing').click();
    expect(confirmations).toBe(0);
    await open.click();
    await page.getByText('Confirm writing').click();
    await expect(page.getByText('Retry writing')).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(page.getByRole('region', { name: 'Saved writing result' })).toContainText('Used 10 parchment sheets.');
    expect(confirmations).toBe(1);
  });
}

for (const width of [1440, 390]) {
  test(`consult, cancel and reconnect at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'item-use', entry_id: 'book:consult' };
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: 'book', can_consult: true, name: 'Book', item_type: 'misc', rarity: 'common', description: 'Book.', campaign_id: 'alpha', player_character_id: 'hero', quantity: 1, equipped: false, properties: {} },
    ] }));
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: false },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('kind')).toBe(intent.kind);
      expect(query.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, targets: [], options: ['Consult for Intelligence (arcana) +5?'], costs: [], source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toBeUndefined();
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Intelligence (arcana) 17 vs DC 15.', combat_active: true, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();

    const open = page.getByRole('button', { name: 'Preview consult Book' });
    await open.click();
    await expect(page.getByText('Consult for Intelligence (arcana) +5?')).toBeVisible();
    await page.getByText('Cancel consult').click();
    expect(confirmations).toBe(0);
    await open.click();
    await page.getByText('Confirm consult').click();
    await expect(page.getByText('Retry consult')).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(page.getByRole('region', { name: 'Saved consult result' })).toContainText('Intelligence (arcana) 17 vs DC 15.');
    expect(confirmations).toBe(1);
  });
  test(`armor, cancel and reconnect at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'equipment-equip', entry_id: 'leather' };
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: 'leather', can_change_leather: true, name: 'Leather Armor', item_type: 'armor', rarity: 'common', description: 'Leather Armor.', campaign_id: 'alpha', player_character_id: 'hero', quantity: 1, equipped: false, properties: {} },
    ] }));
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: false },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('kind')).toBe(intent.kind);
      expect(query.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, targets: [], options: ['Don Leather Armor in 60 seconds?'], costs: [], source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_ids).toBeUndefined();
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'AC 12 to 13.', combat_active: true, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();

    const open = page.getByRole('button', { name: 'Preview armor Don Leather Armor' });
    await open.click();
    await expect(page.getByText('Don Leather Armor in 60 seconds?')).toBeVisible();
    await page.getByText('Cancel armor').click();
    expect(confirmations).toBe(0);
    await open.click();
    await page.getByText('Confirm armor').click();
    await expect(page.getByText('Retry armor')).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(page.getByRole('region', { name: 'Saved armor result' })).toContainText('AC 12 to 13.');
    expect(confirmations).toBe(1);
  });
}
