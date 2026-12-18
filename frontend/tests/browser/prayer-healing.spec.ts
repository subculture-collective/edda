import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`Prayer of Healing spends chosen recipient dice once at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let posts = 0;
    let result: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: { ability: 'wisdom', modifier: { value: 3 }, spells: [
        { id: 'prayer-of-healing', label: 'Prayer of Healing', prepared: true, known: true, playable: true, components: ['V'], components_available: true, slot_levels: [2, 3] },
      ] } },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: {
      intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: 'prayer-of-healing', slot_level: 2 }, available: true,
      expected_revision: 'one', rules_version: 'srd-5.2.1', costs: [], source_ids: [], cost_status: 'fixture-only',
      options: ['Ten minutes; eligible recipients gain the Short Rest benefit.'], max_targets: 5,
      targets: [{ id: 'hero', label: 'Mira' }, { id: 'ser', label: 'Ser', prayer_hit_dice: 3 }],
    } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: result ? { result } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.target_ids).toEqual(['hero', 'ser']);
      expect(request.prayer_hit_dice).toEqual({ ser: 2 });
      posts++;
      result = { action_id: request.action_id, turn_number: 3, narrative: 'Ser spent 2 of 2 chosen d10 Hit Dice.', combat_active: false, resolution_events: [], state_changes: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const panel = page.getByRole('region', { name: 'Prayer of Healing Hit Dice' });
    const preview = panel.getByRole('button', { name: 'Preview Prayer of Healing' });
    await preview.click();
    await panel.getByRole('button', { name: 'Cancel Prayer of Healing' }).click();
    expect(posts).toBe(0);
    await preview.click();
    await panel.getByRole('checkbox', { name: 'Mira' }).check();
    await panel.getByRole('checkbox', { name: 'Ser' }).check();
    await panel.getByRole('combobox', { name: 'Hit Dice for Ser' }).selectOption('2');
    await panel.getByRole('button', { name: 'Confirm Prayer of Healing' }).click();
    await expect(panel.getByRole('alert')).toContainText('Delivery uncertain.');
    await page.reload();
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(panel.getByRole('status')).toContainText('Ser spent 2');
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
