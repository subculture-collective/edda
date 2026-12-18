import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`True Strike binds its weapon and damage at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const scaled = width === 1440;
    const outcome = scaled ? 'True Strike, 6 Radiant weapon damage plus 3 Radiant from scaling.' : 'True Strike, 6 Radiant damage.';
    let posts = 0;
    let saved: unknown;
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [
      { id: 'sling', campaign_id: 'alpha', description: 'A weapon', rarity: 'common', name: 'Sling', item_type: 'weapon', quantity: 1, equipped: true, properties: { srd521_id: 'sling' } },
    ] }));
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: scaled ? 5 : 3, rules_version: 'srd-5.2.1', sheet: {
        ...fixture.sheet, spellcasting: { ability: 'charisma', modifier: { value: 3 }, spells: [
          { id: 'true-strike', label: 'True Strike', prepared: true, known: true, playable: true, components: ['somatic','material'], components_available: true, slot_levels: [] },
        ] },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const entry = new URL(route.request().url()).searchParams.get('entry_id');
      const available = entry === 'sling+true-strike-radiant';
      return route.fulfill({ json: { intent: { actor_id:'hero', kind: 'martial-attack', entry_id: entry },
        rules_version: 'srd-5.2.1', expected_revision: 'sling', available, targets: [{ id: 'foe', label: 'Known foe' }],
        options: [scaled ? 'One Magic action; +1d6 Radiant on a hit.' : 'One Magic action, no Attack action.'], costs: [{ resource_id: 'magic-action', amount: 1 }], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const req = route.request().postDataJSON();
      expect(req.intent).toMatchObject({ entry_id: 'sling+true-strike-radiant' });
      expect(req.target_id).toBe('foe');
      posts++;
      saved = { action_id:req.action_id, narrative: outcome, turn_number: 2, combat_active: true, resolution_events: [], state_changes: [] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const panel = page.getByRole('region', { name: 'True Strike', exact: true });
    await panel.getByRole('combobox', { name: 'True Strike weapon', exact:true }).selectOption('sling');
    await panel.getByRole('combobox', { name: 'True Strike damage' }).selectOption('radiant');
    const preview = panel.getByRole('button', { name: 'Preview True Strike' });
    await preview.click();
    await panel.getByRole('button', { name: 'Cancel True Strike' }).click();
    expect(posts).toBe(0);
    await preview.click();
    await panel.getByRole('combobox', { name: 'True Strike target' }).selectOption('foe');
    await panel.getByRole('button', { name: 'Confirm True Strike' }).click();
    await expect(panel.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(panel.getByLabel('Saved True Strike receipt')).toContainText(outcome);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
