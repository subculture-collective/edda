import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`Mapped Dimension Door review and private reconnect at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const base = '**/api/v1/campaigns/alpha';
    const spell = { id: 'dimension-door', label: 'Dimension Door', known: true, prepared: true, playable: true, components: ['verbal'], components_available: true, source_id: 'spell', slot_levels: [4], choices: [] };
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'dimension-door', slot_level: 4 };
    const reason = 'Dimension Door: mapped destination, exact signed offset 0 east, 0 north, -200 up (feet). Arrived instantly.';
    let rulingPosts = 0, castPosts = 0, decisionPosts = 0;
    let saved: unknown = null;
    const incoming = { offer_id: 'invite', caster_id: 'hero', label: 'Mira', arrival: 'Adjacent point', offset: [0, 0, -200], willing: false };
    await page.route(base, r => r.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1' } }));
    await page.route(base + '/character', r => r.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: { ability: 'charisma', modifier: { value: 3, derivation: [] }, spells: [spell] }, resources: [], capabilities: [] } } }));
    await page.route(base + '/rulings/scene?actor_id=hero', r => r.fulfill({ json: {
      actor_id: 'hero', name: 'Mira', location_id: 'gate', exits: [],
      dimension_door: { revision: 'measured', destinations: [{ id: 'below', name: 'Mapped point below' }, { id: 'near', name: 'Adjacent point' }], companions: [{ id: 'companion', name: 'Companion' }] },
    } }));
    await page.route(base + '/rulings/scene?actor_id=companion', r => r.fulfill({ json: { actor_id: 'companion', name: 'Companion', location_id: 'gate', exits: [], dimension_door: { incoming: rulingPosts ? [{ ...incoming, willing: decisionPosts > 0 }] : [] } } }));
    await page.route(base + '/rulings/dimension-door', r => {
      expect(r.request().postDataJSON()).toEqual({ actor_id: 'hero', origin_id: 'gate', arrival_id: 'below', pose_revision: 'measured', destination_mode: 'mapped', offset: [0, 0, -200], unoccupied_arrival: true, companion: { actor_id: 'companion', arrival_id: 'near', origin_offset: [3, 4, 0], arrival_offset: [5, 0, 0], unoccupied_arrival: true } });
      rulingPosts++;
      return r.fulfill({ status: 204 });
    });
    await page.route(base + '/rulings/dimension-door-consent', r => {
      expect(r.request().postDataJSON()).toEqual({ actor_id: 'companion', caster_id: 'hero', offer_id: 'invite', willing: true });
      decisionPosts++;
      return r.fulfill({ status: 204 });
    });
    await page.route(base + '/character/action-preview?*', r => {
      const q = new URL(r.request().url()).searchParams;
      if (q.get('entry_id') !== 'dimension-door') return r.fulfill({ json: { available: false, reason: 'Other preview unavailable' } });
      expect(q.get('slot_level')).toBe('4');
      return r.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'door-cast', available: rulingPosts === 1 && decisionPosts === 1, reason: 'A mapped destination and the proposed companion’s separate acceptance are required.', targets: [{ id: 'hero', label: 'Ruled destination' }], options: [reason], costs: [{ resource_id: 'spell-slot-4', amount: 1 }], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route(base + '/action?*', r => r.fulfill({ json: saved ? { result: saved } : null }));
    await page.route(base + '/action/confirm', r => {
      const req = r.request().postDataJSON();
      expect(req.intent).toEqual(intent);
      expect(req.target_id).toBe('hero');
      castPosts++;
      saved = { action_id: req.action_id, turn_number: 3, narrative: reason, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_spell_cohort', label: 'Dimension Door', outcome: reason, details: { receipt: { rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: 'dimension-door', label: 'Dimension Door', slot_level: 4, slots_before: 2, slots_after: 1, time_before: 0, time_after: 0, results: [{ target: 'Dimension Door', outcome: reason }], reason, source_ids: [] } } }] };
      return r.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await page.getByRole('button', { name: 'GM rulings' }).click();
    const control = page.getByRole('region', { name: 'Dimension Door mapped travel' });
    await control.getByLabel('Arrival point').selectOption('below');
    await control.getByRole('spinbutton', { name: 'Up (ft)', exact: true }).fill('-200');
    await control.getByLabel('I verified the caster’s point').check();
    await control.getByLabel('Propose one companion').selectOption('companion');
    await control.getByRole('group', { name: 'Companion’s current displacement from the caster' }).getByRole('spinbutton', { name: 'East (ft)' }).fill('3');
    await control.getByRole('group', { name: 'Companion’s current displacement from the caster' }).getByRole('spinbutton', { name: 'North (ft)' }).fill('4');
    await control.getByLabel('Companion arrival point').selectOption('near');
    await control.getByRole('group', { name: 'Companion’s displacement from your arrival point' }).getByRole('spinbutton', { name: 'East (ft)' }).fill('5');
    await control.getByLabel('I verified the companion’s point').check();
    await control.getByRole('button', { name: 'Review mapped offer' }).click();
    await control.getByRole('button', { name: 'Cancel Dimension Door ruling' }).click();
    expect(rulingPosts).toBe(0);
    await control.getByRole('button', { name: 'Review mapped offer' }).click();
    await control.getByRole('button', { name: 'Confirm Dimension Door ruling' }).click();
    await expect.poll(() => rulingPosts).toBe(1);
    await control.getByLabel('Respond as a separate controlled character').selectOption('companion');
    await control.getByRole('button', { name: 'Review accepting this offer' }).click();
    await control.getByRole('button', { name: 'Cancel Dimension Door ruling' }).click();
    expect(decisionPosts).toBe(0);
    await control.getByRole('button', { name: 'Review accepting this offer' }).click();
    await control.getByRole('button', { name: 'Confirm Dimension Door ruling' }).click();
    await expect(control).toContainText('Accepted.');
    const action = page.getByLabel('Character action');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await action.selectOption('spell-cast:dimension-door');
    await preview.click();
    await page.getByLabel('Spell target').selectOption('hero');
    await action.selectOption('');
    expect(castPosts).toBe(0);
    await action.selectOption('spell-cast:dimension-door');
    await preview.click();
    await page.getByLabel('Spell target').selectOption('hero');
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Arrived instantly');
    expect(castPosts).toBe(1);
    expect(decisionPosts).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
