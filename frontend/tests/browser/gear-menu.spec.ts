import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`the Gear menu throws Acid at a foe and rings a Bell at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'rogue-4-features-isolated-fixture', capabilities: [], class_actions: [], gear_actions: [
        { kind: 'use-gear', entry_id: 'acid:throw', label: 'Throw Acid' },
        { kind: 'use-gear', entry_id: 'bell:ring', label: 'Ring the Bell (heard up to 60 feet away)' },
      ] },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const q = new URL(route.request().url()).searchParams;
      const entry_id = q.get('entry_id')!;
      const base = { ...startingEquipmentPreview(), available: true, reason: '', intent: { actor_id: 'hero', kind: q.get('kind')!, entry_id }, costs: [], options: ['One Acid vial is used up.'] };
      return route.fulfill({ json: entry_id === 'acid:throw' ? { ...base, target_choice: 'required', targets: [{ id: 'wolf', label: 'Wolf', distance_feet: 15 }, { id: 'chest', label: 'Oak chest', distance_feet: 10 }] } : { ...base, targets: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    const confirmed: unknown[] = [];
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const { action_id, intent, target_id } = route.request().postDataJSON();
      confirmed.push([intent.kind, intent.entry_id, target_id]);
      return route.fulfill({ json: { action_id, turn_number: 3, narrative: 'Done.', combat_active: false, state_changes: [], resolution_events: [] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const menu = page.getByLabel('Character action');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await expect(menu.locator('optgroup[label="Gear"] option')).toHaveText(['Throw Acid', 'Ring the Bell (heard up to 60 feet away)']);
    await menu.selectOption('use-gear:acid:throw');
    await preview.click();
    await expect(confirm).toBeDisabled();
    await page.getByRole('combobox', { name: 'Target', exact: true }).selectOption('chest');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await confirm.click();
    await expect(page.getByText('Action saved.')).toBeVisible();
    await menu.selectOption('use-gear:bell:ring');
    await preview.click();
    await confirm.click();
    await expect.poll(() => confirmed.length).toBe(2);
    expect(confirmed).toEqual([['use-gear', 'acid:throw', 'chest'], ['use-gear', 'bell:ring', undefined]]);
    expect(game.actions).toEqual([]);
  });
}
