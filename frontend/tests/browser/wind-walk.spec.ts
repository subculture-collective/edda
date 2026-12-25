import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

test('a cloud of Wind Walk takes its own shape and becomes a cloud again', async ({ page, game }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  let cloud = true;
  let saved: unknown = null;
  let intent: Record<string, string> = { actor_id: 'hero', kind: 'wind-walk-turn' };
  await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
    ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, capabilities: [cloud
      ? { id: 'wind-walk-cloud', label: 'Wind Walk (8 hours left): you are a wisp of cloud.', playable: true, source_id: 'srd-5.2.1:content/spells/wind-walk' }
      : { id: 'wind-walk-own', label: 'Wind Walk (8 hours left): you have your own shape, and can become a wisp of cloud again.', playable: true, source_id: 'srd-5.2.1:content/spells/wind-walk' }] },
  } }));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
    const query = new URL(route.request().url()).searchParams;
    expect(query.get('kind')).toBe('wind-walk-turn');
    expect(query.get('entry_id')).toBe(intent.entry_id ?? null);
    return route.fulfill({ json: { ...startingEquipmentPreview(), intent, available: true, reason: '', targets: [], costs: [{ resource_id: 'magic-action', amount: 1 }, { resource_id: 'campaign-minute', amount: 1 }], options: ['It takes 1 minute.', 'With you: Bram.'] } });
  });
  await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
  await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
    const request = route.request().postDataJSON();
    expect(request.intent).toEqual(intent);
    cloud = false;
    saved = { action_id: request.action_id, turn_number: 4, narrative: 'Hero, Bram take their own shape again. That takes 1 minute.', combat_active: false, state_changes: [], resolution_events: [] };
    return route.fulfill({ json: { result: saved } });
  });
  await signIn(page);
  await page.goto('/play/alpha');
  const tab = page.getByRole('tab', { name: 'Character', exact: true });
  await tab.click();
  const menu = page.getByLabel('Character action');
  await expect(menu.locator('option[value="wind-walk-turn"]')).toHaveText('Take your own shape again (Magic action, 1 minute)');
  await menu.selectOption('wind-walk-turn');
  await page.getByRole('button', { name: 'Preview action', exact: true }).click();
  await expect(page.getByText('It takes 1 minute.')).toBeVisible();
  await page.getByRole('button', { name: 'Cancel preview', exact: true }).click();
  intent = { ...intent, entry_id: 'all' };
  await menu.selectOption('wind-walk-turn:all');
  await page.getByRole('button', { name: 'Preview action', exact: true }).click();
  await expect(page.getByText('With you: Bram.')).toBeVisible();
  await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
  await expect.poll(() => cloud).toBe(false);
  await page.reload();
  await tab.click();
  await expect(menu.locator('option[value="wind-walk-turn"]')).toHaveText('Become a wisp of cloud (Magic action, 1 minute)');
  expect(game.actions).toEqual([]);
});
