import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

test('a Beast of Animal Shapes takes its own shape again', async ({ page, game }) => {
  await page.setViewportSize({ width: 390, height: 844 });
  const intent = { actor_id: 'hero', kind: 'end-animal-shape' };
  let shaped = true;
  let saved: unknown = null;
  await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
    ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, capabilities: shaped ? [{ id: 'own-shape', label: 'Return to your own shape (Bonus Action)', playable: true, source_id: 'srd-5.2.1:content/spells/animal-shapes' }] : [] },
  } }));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
    expect(new URL(route.request().url()).searchParams.get('kind')).toBe(intent.kind);
    return route.fulfill({ json: { ...startingEquipmentPreview(), intent, available: true, reason: '', targets: [], costs: [{ resource_id: 'bonus-action', amount: 1 }], options: ['End Animal Shapes on yourself with a Bonus Action and take your own shape again.'] } });
  });
  await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
  await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
    const request = route.request().postDataJSON();
    expect(request.intent).toEqual(intent);
    shaped = false;
    saved = { action_id: request.action_id, turn_number: 4, narrative: 'Hero ends Animal Shapes with a Bonus Action and takes its own shape again.', combat_active: false, state_changes: [], resolution_events: [] };
    return route.fulfill({ json: { result: saved } });
  });
  await signIn(page);
  await page.goto('/play/alpha');
  const tab = page.getByRole('tab', { name: 'Character', exact: true });
  await tab.click();
  const menu = page.getByLabel('Character action');
  await menu.selectOption('end-animal-shape');
  await page.getByRole('button', { name: 'Preview action', exact: true }).click();
  await expect(page.getByText('End Animal Shapes on yourself with a Bonus Action and take your own shape again.')).toBeVisible();
  await page.getByRole('button', { name: 'Cancel preview', exact: true }).click();
  await menu.selectOption('end-animal-shape');
  await page.getByRole('button', { name: 'Preview action', exact: true }).click();
  await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
  await expect.poll(() => shaped).toBe(false);
  await page.reload();
  await tab.click();
  await expect(menu.locator('option[value="end-animal-shape"]')).toHaveCount(0);
  expect(game.actions).toEqual([]);
});
