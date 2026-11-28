import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`casts a level 2 Acid Arrow once and shows its pending turn end at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let slots = 2, confirmations = 0;
    let saved: unknown = null;
    const pending = (castId: string) => ({ cast_id: castId, spell: 'acid-arrow', caster_id: 'hero', target_id: 'construct', target: 'Training construct', phase: 'target-turn-end', due_round: 1, due_turn: 1, status: 'pending', damage_type: 'acid' });
    const encounter = (delayed: unknown[]) => ({ id: 'encounter', status: 'active', round: 1, turn: 0, actors: [{ id: 'hero', name: 'Vell', player: true, initiative: 22, initiative_die: 20 }, { id: 'construct', name: 'Training construct', player: false, initiative: 1, initiative_die: 1 }], budget: { action: !delayed.length, bonus_action: true, movement: 30 }, delayed });
    const spellcasting = { ability: 'intelligence', modifier: { value: 3, derivation: [] }, spells: [{ id: 'acid-arrow', label: 'Acid Arrow', known: true, prepared: true, playable: true, components: ['verbal', 'somatic', 'material'], components_available: true, slot_levels: [2], source_id: 'spell' }] };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 20, max_hp: 20, level: 3, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'wizard-3-acid-arrow-isolated-fixture', spellcasting, resources: [{ id: 'spell-slot-2', label: 'Level 2 spell slots', current: slots, maximum: 2, source_id: 'spell' }], capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      // The only offered level is sent even though another level was never chosen.
      expect(params.get('slot_level')).toBe('2');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: 'acid-arrow', slot_level: 2 }, rules_version: 'srd-5.2.1', expected_revision: 'arrow-fixture', available: true, modifier: { value: 5, derivation: [] }, targets: [{ id: 'construct', label: 'Training construct', distance_feet: 30, reach_feet: 90 }], options: ['Acid Arrow; ranged spell attack within 90 feet'], costs: [{ resource_id: 'spell-slot-2', amount: 1 }], cost_status: 'encounter', source_ids: [], encounter: encounter(saved ? [pending('cast')] : []) } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      expect(request.target_id).toBe('construct');
      expect(request.intent.slot_level).toBe(2);
      slots = 1;
      const reason = 'Vell casts Acid Arrow at Training construct: hit.';
      saved = { action_id: request.action_id, turn_number: 3, narrative: reason, combat_active: true, state_changes: [], resolution_events: [{ type: 'srd_acid_arrow', label: 'Acid Arrow', outcome: 'hit', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: 'acid-arrow', slot_level: 2, slots_before: 2, slots_after: 1, attack: { rules_version: 'srd-5.2.1', kind: 'spell-cast', weapon: 'Acid Arrow', target_id: 'construct', target: 'Training construct', die: 15, modifier: { value: 5, derivation: [] }, total: 20, outcome: 'hit', damage_dice: [1, 2, 3, 4], damage_modifier: 0, damage: 10, damage_type: 'acid', source_ids: [] }, delayed: pending(request.action_id) } } }] };
      return route.abort('failed');
    });
    const open = async () => page.getByRole('tab', { name: 'Character', exact: true }).click();
    await signIn(page); await page.goto('/play/alpha'); await open();
    await page.getByLabel('Character action').selectOption('spell-cast:acid-arrow');
    await expect(page.getByLabel('Spell slot level')).toHaveValue('2');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await expect(confirm).toBeDisabled();
    await page.getByLabel('Spell target').selectOption('construct');
    expect(confirmations).toBe(0); expect(game.actions).toEqual([]);
    await confirm.click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await open();
    await expect(page.getByText('Level 2 spell slots: 1 / 2')).toBeVisible();
    expect(confirmations).toBe(1);
    await page.getByLabel('Character action').selectOption('spell-cast:acid-arrow');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByText("Pending Acid Arrow damage: end of Training construct's turn in round 1.")).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
