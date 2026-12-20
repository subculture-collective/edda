import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`Dimension Door keeps obstruction private and recovers one failure at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const root = '**/api/v1/campaigns/alpha';
    const spell = { id: 'dimension-door', label: 'Dimension Door', known: true, prepared: true, playable: true, components: ['verbal'], components_available: true, source_id: 'spell', slot_levels: [4], choices: [] };
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'dimension-door', slot_level: 4 };
    const reason = 'The teleportation failed. No traveler moved. The caster takes 10 Force damage.';
    let rulings = 0, casts = 0, saved: unknown = null;
    await page.route(root, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: { ability: 'charisma', modifier: { value: 3, derivation: [] }, spells: [spell] }, resources: [], capabilities: [] } } }));
    await page.route(root + '/rulings/scene?actor_id=hero', r => r.fulfill({ json: { actor_id: 'hero', name: 'Mira', location_id: 'gate', exits: [], dimension_door: { revision: 'mapped', destinations: [{ id: 'below', name: 'Surveyed point' }] } } }));
    await page.route(root + '/rulings/dimension-door', r => {
      expect(r.request().postDataJSON()).toEqual({ actor_id: 'hero', origin_id: 'gate', arrival_id: 'below', pose_revision: 'mapped', destination_mode: 'mapped', offset: [0, 0, -200], object_fill: { completely_filled: true, object_ids: ['private-object'] } });
      rulings++;
      return r.fulfill({ status: 204 });
    });
    await page.route(root + '/character/action-preview?*', r => {
      if (new URL(r.request().url()).searchParams.get('entry_id') !== 'dimension-door') return r.fulfill({ json: { available: false } });
      return r.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'resolved-on-confirm', available: rulings === 1, targets: [{ id: 'hero', label: 'Ruled destination' }], options: ['Arrival resolves only at confirmation; a blocked arrival could leave travelers in place and deal 4d6 Force damage to each.'], costs: [{ resource_id: 'spell-slot-4', amount: 1 }], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route(root + '/action?*', r => r.fulfill({ json: saved ? { result: saved } : null }));
    await page.route(root + '/action/confirm', r => {
      const req = r.request().postDataJSON();
      expect(req.intent).toEqual(intent);
      expect(req.target_id).toBe('hero');
      expect(JSON.stringify(req)).not.toContain('private-object');
      casts++;
      saved = { action_id: req.action_id, turn_number: 3, narrative: reason, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_spell_cohort', label: 'Dimension Door', outcome: reason, details: { receipt: { rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: 'dimension-door', label: 'Dimension Door', slot_level: 4, slots_before: 2, slots_after: 1, time_before: 0, time_after: 0, results: [{ target: 'Dimension Door', outcome: reason }], reason, source_ids: [] } } }] };
      return r.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const gmButton = page.getByRole('button', { name: 'GM rulings' });
    await gmButton.click();
    const control = page.getByRole('region', { name: 'Dimension Door mapped travel' });
    await control.getByLabel('Arrival point').selectOption('below');
    await control.getByRole('spinbutton', { name: 'Up (ft)', exact: true }).fill('-200');
    await control.getByLabel('Arrival ruling').selectOption('resolve');
    await control.getByLabel('Surveyed object IDs for the caster').fill('private-object');
    await control.getByLabel('These objects completely fill the caster’s arrival space').check();
    await control.getByLabel('I independently verified the objects and fill').check();
    await control.getByRole('button', { name: 'Review mapped offer' }).click();
    await control.getByRole('button', { name: 'Cancel Dimension Door ruling' }).click();
    expect(rulings).toBe(0);
    await control.getByRole('button', { name: 'Review mapped offer' }).click();
    await control.getByRole('button', { name: 'Confirm Dimension Door ruling' }).click();
    await expect.poll(() => rulings).toBe(1);
    await gmButton.click();
    const actions = page.getByLabel('Character action');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await actions.selectOption('spell-cast:dimension-door');
    await preview.click();
    await expect(page.getByText('Arrival resolves only at confirmation', { exact: false })).toBeVisible();
    await expect(page.getByText('private-object', { exact: false })).toHaveCount(0);
    await actions.selectOption('');
    expect(casts).toBe(0);
    await actions.selectOption('spell-cast:dimension-door');
    await preview.click();
    await page.getByLabel('Spell target').selectOption('hero');
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText('No traveler moved');
    expect(casts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
