import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`reads a Light scroll with cancellation, reload, and dismissal at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const entry = 'scroll:light-blue';
    const intent = { actor_id: 'hero', kind: 'item-use', entry_id: entry };
    let light: Record<string, unknown> | undefined;
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: 'scroll', name: 'Spell Scroll (Light)', item_type: 'misc', rarity: 'uncommon', description: 'A Light scroll.', campaign_id: 'alpha', player_character_id: 'hero', quantity: confirmations ? 0 : 1, equipped: false, properties: { srd521_id: 'spell-scroll', srd521_scroll: { spell: 'light', level: 0 } } },
    ] }));
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: undefined, light, light_item: light ? 'Torch' : undefined, resources: [], capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      const kind = query.get('kind')!;
      const isScroll = kind === 'item-use';
      expect(query.get('entry_id')).toBe(isScroll ? entry : null);
      return route.fulfill({ json: { intent: isScroll ? intent : { actor_id: 'hero', kind }, rules_version: 'srd-5.2.1', expected_revision: `scroll-light:${kind}`, available: true, targets: isScroll ? [{ id: 'torch', label: 'Torch (carried; touch)' }] : [], options: [isScroll ? 'Read Light with no slot or components.' : 'Dismiss the active Light.'], costs: isScroll ? [{ resource_id: 'item:scroll', amount: 1 }, { resource_id: 'action', amount: 1 }] : [], cost_status: 'fixture-only', source_ids: ['srd-5.2.1:content/items/spell-scroll'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON(); confirmations++;
      if (request.intent.kind === 'item-use') { expect(request.intent).toEqual(intent); expect(request.target_id).toBe('torch'); light = { id: request.action_id, item_id: 'torch', color: 'blue', started_at: 28800, expires_at: 32400, bright_feet: 20, dim_feet: 20 }; } else { expect(request.intent.kind).toBe('light-dismiss'); expect(request.target_id).toBeUndefined(); light = undefined; }
      saved = { action_id: request.action_id, turn_number: confirmations + 1, narrative: 'Saved scroll action.', combat_active: false, state_changes: [], resolution_events: [] };
      return confirmations === 1 ? route.abort('failed') : route.fulfill({ json: saved });
    });
    await signIn(page); await page.goto('/play/alpha');
    const openSheet = () => page.getByRole('tab', { name: 'Character', exact: true }).click();
    const action = page.getByLabel('Character action');
    await openSheet(); await action.selectOption('item-use:scroll:light-blue');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByLabel('Object to touch')).toBeVisible();
    await page.getByRole('button', { name: 'Cancel preview', exact: true }).click();
    await expect(action).toHaveValue('item-use:scroll:light-blue'); expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await expect(confirm).toBeDisabled(); await page.getByLabel('Object to touch').selectOption('torch'); await confirm.click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await openSheet();
    await expect(page.getByLabel('Active Light', { exact: true })).toContainText('Light on Torch (blue)');
    await action.selectOption('light-dismiss'); await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByLabel('Active Light', { exact: true })).toHaveCount(0);
    expect(confirmations).toBe(2); expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
