import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const sword = { id: 'sword', campaign_id: 'alpha', name: 'Longsword', quantity: 1, equipped: true, item_type: 'weapon', rarity: 'common', description: '', properties: { srd521_id: 'Longsword' } };

for (const width of [390, 1440]) {
  test(`Superior Hunter's Prey names a second creature at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let posts = 0;
    await page.route('**/api/v1/campaigns/alpha/character', r => r.fulfill({ json: { ...character(), level: 11, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/inventory', r => r.fulfill({ json: [sword] }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', r => {
      const url = new URL(r.request().url());
      const entry = url.searchParams.get('entry_id') ?? '';
      return r.fulfill({ json: {
        intent: { actor_id: 'hero', kind: 'martial-attack', entry_id: entry }, available: true, rules_version: 'srd-5.2.1', expected_revision: 'r' + entry,
        targets: [{ id: 'first', label: 'Wolf' }], prey_targets: [{ id: 'first', label: 'Wolf' }, { id: 'second', label: 'Second wolf' }],
        options: [entry.includes('+superior-') ? 'Superior Hunter\'s Prey: 1d6 Force' : 'ordinary'], costs: [], source_ids: [], cost_status: 'encounter',
      } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', r => r.fulfill({ json: null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', r => {
      expect(r.request().postDataJSON().intent.entry_id).toBe('sword+superior-second');
      posts++;
      return r.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByLabel('Character action').selectOption('martial-attack:sword');
    await page.getByRole('button', { name: 'Preview action' }).click();
    const prey = page.getByLabel('Superior Hunter\'s Prey (optional)');
    await prey.selectOption('second');
    await expect(page.getByText('Superior Hunter\'s Prey: 1d6 Force')).toBeVisible();
    await expect(prey).toHaveValue('second');
    await page.getByLabel('Attack target').selectOption('first');
    await page.getByRole('button', { name: 'Confirm action' }).click();
    await expect.poll(() => posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
