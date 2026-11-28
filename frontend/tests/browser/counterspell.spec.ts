import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`keeps a suspended cast across reload and confirms one decision at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let confirmations = 0, attempt = '';
    const saved = new Map<string, unknown>();
    const spellcasting = { ability: 'wisdom', modifier: { value: 3, derivation: [] }, spells: [{ id: 'cure-wounds', label: 'Cure Wounds', known: true, prepared: true, playable: true, components: ['verbal', 'somatic'], components_available: true, slot_levels: [1], source_id: 'spell' }] };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 2, max_hp: 10, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting, pending_cast: attempt && confirmations === 1 ? { id: attempt, spell: 'cure-wounds', slot_level: 1, target_id: 'hero', reactor_id: 'adept', reactor: 'Veiled adept', started_at: 28800 } : undefined, resources: [{ id: 'spell-slot-1', label: 'Level 1 spell slots', current: 2, maximum: 2, source_id: 'spell' }], capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      const kind = params.get('kind')!;
      const cast = kind === 'spell-cast';
      if (!cast) expect(params.get('entry_id')).toBe(attempt);
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind, entry_id: cast ? 'cure-wounds' : attempt, ...(cast ? { slot_level: 1 } : {}) }, rules_version: 'srd-5.2.1', expected_revision: `revision-${kind}`, available: true, targets: cast ? [{ id: 'hero', label: 'Mira (self; touch)' }] : [], options: [cast ? 'Cure Wounds' : 'React: Veiled adept casts Counterspell. You make a Constitution saving throw.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => {
      const result = saved.get(new URL(route.request().url()).searchParams.get('action_id')!);
      return route.fulfill({ json: result ? { result } : null });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      const begin = request.intent.kind === 'spell-cast';
      if (begin) attempt = request.action_id;
      else { expect(request.intent).toMatchObject({ kind: 'counterspell-react', entry_id: attempt }); expect(request.target_id).toBeUndefined(); }
      const reason = begin ? 'Casting Cure Wounds is interrupted before it resolves.' : 'The Constitution saving throw fails. The level 1 slot is not spent.';
      const result = { action_id: request.action_id, turn_number: confirmations + 2, narrative: reason, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_counterspell', label: 'Counterspell', outcome: begin ? 'pending' : 'countered', details: { receipt: { rules_version: 'srd-5.2.1', status: begin ? 'pending' : 'countered', reason, attempt_id: attempt, reactor_id: 'adept', reactor: 'Veiled adept', reacted: !begin, slot_level: 1, slots_before: 2, slots_after: 2, source_ids: [] } } }] };
      saved.set(request.action_id, result);
      // Both deliveries are lost after the server commits.
      return route.abort('failed');
    });
    const open = async () => page.getByRole('tab', { name: 'Character', exact: true }).click();
    await signIn(page); await page.goto('/play/alpha'); await open();
    await page.getByLabel('Character action').selectOption('spell-cast:cure-wounds');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByLabel('Spell target').selectOption('hero');
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await open();
    await expect(page.getByRole('option', { name: 'Veiled adept casts Counterspell (you save)' })).toBeAttached();
    await page.getByLabel('Character action').selectOption('counterspell-react');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText(/You make a Constitution saving throw/)).toBeVisible();
    expect(confirmations).toBe(1); expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await open();
    await expect(page.getByText('Level 1 spell slots: 2 / 2')).toBeVisible();
    await expect(page.getByRole('option', { name: 'Veiled adept casts Counterspell (you save)' })).toHaveCount(0);
    expect(confirmations).toBe(2);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
