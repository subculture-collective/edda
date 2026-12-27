import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const targets = [{ id: 'hero', label: 'Yourself', distance_feet: 0 }, { id: 'bram', label: 'Bram', distance_feet: 20 }];

for (const width of [1440, 390]) {
  test(`a Cleric turns Undead and shares Preserve Life at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'cleric-6-features-isolated-fixture', capabilities: [], class_actions: [
        { kind: 'combat-channel-divinity', entry_id: 'turn-undead', label: 'Channel Divinity: Turn Undead within 30 feet (Magic action)' },
        { kind: 'combat-channel-divinity', entry_id: 'preserve-life', label: 'Channel Divinity: Preserve Life (Magic action)' },
      ] },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const q = new URL(route.request().url()).searchParams;
      const entry_id = q.get('entry_id')!;
      const base = { ...startingEquipmentPreview(), available: true, reason: '', intent: { actor_id: 'hero', kind: q.get('kind')!, entry_id }, costs: [], options: ['Spend 1 of 3 Channel Divinity uses.'] };
      if (entry_id === 'turn-undead') return route.fulfill({ json: { ...base, target_choice: 'required', max_targets: 2, targets: [{ id: 'ghoul', label: 'Ghoul', distance_feet: 5 }, { id: 'wight', label: 'Wight', distance_feet: 25 }] } });
      const shared = entry_id !== 'preserve-life';
      return route.fulfill({ json: { ...base, available: shared, reason: shared ? '' : 'Choose how to share the Hit Points among the Bloodied creatures offered.', share_pool: 30, targets } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    const confirmed: unknown[] = [];
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const { action_id, intent, target_ids } = route.request().postDataJSON();
      confirmed.push([intent.entry_id, target_ids]);
      return route.fulfill({ json: { action_id, turn_number: 3, narrative: 'The power flows.', combat_active: true, state_changes: [], resolution_events: [] } });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const menu = page.getByLabel('Character action');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await menu.selectOption('combat-channel-divinity:turn-undead');
    await preview.click();
    await expect(confirm).toBeDisabled();
    const undead = page.getByRole('group', { name: 'Targets (one to 2)' });
    await undead.getByLabel('Ghoul').check();
    await undead.getByLabel('Wight').check();
    await confirm.click();
    await expect(page.getByText('Action saved.')).toBeVisible();

    await menu.selectOption('combat-channel-divinity:preserve-life');
    await preview.click();
    const shares = page.getByRole('group', { name: 'Hit Points to share (30 in all)' });
    await shares.getByLabel('Yourself').fill('12');
    await shares.getByLabel('Bram').fill('18');
    await expect(shares.getByText('Shared: 30 of 30.')).toBeVisible();
    await expect(confirm).toHaveCount(0);
    await shares.getByRole('button', { name: 'Preview these shares' }).click();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await confirm.click();
    await expect(page.getByText('Action saved.')).toBeVisible();
    expect(confirmed).toEqual([['turn-undead', ['ghoul', 'wight']], ['preserve-life:hero=12,bram=18', undefined]]);
    expect(game.actions).toEqual([]);
  });
}
