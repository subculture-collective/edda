import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Ring of Jumping activates Jump, which cancels and reconnects at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let active = false;
    let confirmations = 0;
    let saved: unknown = null;
    const ringIntent = { actor_id: 'hero', kind: 'item-use', entry_id: 'ring' };
    const jumpIntent = { actor_id: 'hero', kind: 'combat-jump', entry_id: '20' };
    const dismissIntent = { actor_id: 'hero', kind: 'jump-dismiss' };
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: 'ring', name: 'Ring of Jumping', item_type: 'misc', rarity: 'uncommon', description: 'A ring.', campaign_id: 'alpha', player_character_id: 'hero', quantity: 1, equipped: true, properties: { srd521_id: 'ring-of-jumping', srd521_attuned: true }, magic_item: { id: 'ring-of-jumping', gives: 'you can cast Jump on yourself with a Bonus Action while you wear it; you must be attuned to it', worn: true, needs_attunement: true, attuned: true, usable: true } },
    ] }));
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, prone: false, capabilities: active ? [{ id: 'jump', label: 'Jump', playable: true, source_id: 'srd-5.2.1:content/spells/jump' }] : [] },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      const intent = query.get('kind') === 'item-use' ? ringIntent : query.get('kind') === 'jump-dismiss' ? dismissIntent : jumpIntent;
      expect(query.get('kind')).toBe(intent.kind);
      expect(query.get('entry_id')).toBe('entry_id' in intent ? intent.entry_id : null);
      const unavailableDismissal = intent === dismissIntent && !active;
      return route.fulfill({ json: { ...startingEquipmentPreview(), intent, available: !unavailableDismissal, reason: unavailableDismissal ? 'No eligible Jump casts to dismiss.' : '', targets: intent === dismissIntent && active ? [{ id: 'jump-cast', label: 'Jump cast' }] : [], options: intent === ringIntent ? ['Cast Jump on yourself.'] : intent === dismissIntent ? ['End this Jump effect.'] : ['Jump 20 feet, spending 10 feet of movement.'], costs: [], source_ids: ['srd-5.2.1:content/spells/jump'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual([ringIntent, jumpIntent, dismissIntent][confirmations]);
      confirmations++;
      if (confirmations === 1) {
        active = true;
        saved = { action_id: request.action_id, turn_number: 4, narrative: 'Ring of Jumping casts Jump.', combat_active: true, state_changes: [], resolution_events: [] };
        return route.fulfill({ json: { result: saved } });
      }
      saved = { action_id: request.action_id, turn_number: 5, narrative: 'Jumped 20 feet, spending 10 feet of movement.', combat_active: true, state_changes: [], resolution_events: [] };
      if (confirmations === 2) return route.abort('failed');
      expect(request.target_id).toBe('jump-cast');
      active = false;
      saved = { action_id: request.action_id, turn_number: 6, narrative: 'Jump dismissed.', combat_active: true, state_changes: [], resolution_events: [] };
      return route.fulfill({ json: { result: saved } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const menu = page.getByLabel('Character action');
    await expect(menu.locator('option[value="combat-jump:20"]')).toHaveCount(0);
    await menu.selectOption('item-use:ring');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await page.reload();
    await tab.click();
    await expect(menu.locator('option[value="combat-jump:20"]')).toHaveText('Jump 20 feet (10 feet of movement)');
    await menu.selectOption('combat-jump:20');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Cancel movement' }).click();
    expect(confirmations).toBe(1);
    await menu.selectOption('combat-jump:20');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(page.getByRole('region', { name: 'Saved action result' })).toContainText('Jumped 20 feet');
    expect(confirmations).toBe(2);
    await menu.selectOption('jump-dismiss');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByLabel('Jump cast')).toContainText('Jump cast');
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toBeDisabled();
    await page.getByRole('button', { name: 'Cancel preview', exact: true }).click();
    expect(confirmations).toBe(2);
    await menu.selectOption('jump-dismiss');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByLabel('Jump cast').selectOption('jump-cast');
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await page.reload();
    await tab.click();
    await expect(menu.locator('option[value="combat-jump:20"]')).toHaveCount(0);
    expect(confirmations).toBe(3);
    await menu.selectOption('jump-dismiss');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByRole('status')).toContainText('No eligible Jump casts to dismiss.');
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
