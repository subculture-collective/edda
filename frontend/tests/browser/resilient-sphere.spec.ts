import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`Resilient Sphere confirms and reconnects at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let posts = 0;
    let reads = 0;
    let saved: unknown;
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'resilient-sphere', slot_level: 4 };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: {
        ...fixture.sheet, resources: [{ id: 'spell-slot-4', label: 'Level 4 spell slots', current: 2, maximum: 2, source_id: 'spell' }],
        spellcasting: { ability: 'intelligence', modifier: { value: 3 }, spells: [
          { id: 'resilient-sphere', label: 'Resilient Sphere', prepared: true, known: true, playable: true, components: ['verbal','somatic','material'], components_available: true, slot_levels: [4] },
        ] },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: {
      intent, rules_version: 'srd-5.2.1', expected_revision: 'sphere', available: true,
      targets: [{ id: 'jar', label: 'Known jar' }], options: ['Enclose a Large or smaller creature or object.'],
      costs: [{ resource_id: 'spell-slot-4', amount: 1 }], cost_status: 'fixture-only', source_ids: [],
    } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', route => { if (saved) reads++; return route.fulfill({ json: saved ? { result: saved } : null }); });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const req = route.request().postDataJSON();
      expect(req.intent).toMatchObject(intent);
      expect(req.target_id).toBe('jar');
      posts++;
      saved = { action_id: req.action_id, narrative: 'Known jar is enclosed while you concentrate.', turn_number: 2, combat_active: false, resolution_events: [], state_changes: [] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const actions = page.getByLabel('Character action');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await actions.selectOption('spell-cast:resilient-sphere');
    await preview.click();
    await expect(page.getByRole('status').filter({ hasText: 'Large or smaller' })).toBeVisible();
    await actions.selectOption('');
    expect(posts).toBe(0);
    await actions.selectOption('spell-cast:resilient-sphere');
    await preview.click();
    await page.getByRole('combobox', { name: 'Spell target', exact: true }).selectOption('jar');
    await page.getByRole('button', { name: 'Confirm action', exact: true }).press('Enter');
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect.poll(() => reads).toBeGreaterThan(0);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
