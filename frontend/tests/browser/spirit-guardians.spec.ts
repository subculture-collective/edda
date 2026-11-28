import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const reason = 'Including yourself is unavailable: this Edda restriction does not offer the choice.';
const targets = [
  { id: 'foe', label: 'Training construct (known creature)', distance_feet: 20 },
  { id: 'hero', label: 'Include yourself in the area', unavailable_reason: reason },
];
const encounter = {
  id: 'fight', status: 'active', round: 1, turn: 0,
  actors: [{ id: 'hero', name: 'Sera', player: true, initiative: 21, initiative_die: 20 }, { id: 'foe', name: 'Training construct', player: false, initiative: 1, initiative_die: 1 }],
  budget: { action: true, bonus_action: true, movement: 30 },
  space: { distance_feet: 20, line_of_sight: true, cover: 'none', revision: 'r' },
  emanation: { cast_id: 'cast', caster_id: 'hero', unaffected_ids: [], expires_at: 29400, save_dc: 14, damage_type: 'radiant', damage_dice: 3, inside: [], revision: 0 },
};
const save = { rules_version: 'srd-5.2.1', spell: 'spirit-guardians', cast_id: 'cast', trigger: 'emanation-reaches-creature', turn: { encounter_id: 'fight', round: 1, turn_owner_id: 'hero', turn_sequence: 1 }, creature_id: 'foe', creature: 'Training construct', save_dc: 14, outcome: 'failure', damage_type: 'radiant', damage_dice: [4, 5, 6], rolled_damage: 15, damage: 15, reason: 'Spirit Guardians: Training construct fails the DC 14 Wisdom save as the Emanation reaches it and takes 15 Radiant damage.', source_ids: [] };
const speed = { rules_version: 'srd-5.2.1', cast_id: 'cast', creature_id: 'foe', creature: 'Training construct', halved: true, base_speed: 30, speed: { value: 15, derivation: [{ label: 'Base Speed', value: 30, source_id: 'speed' }, { label: 'Edda adaptation, not source text: each 5-foot step is checked against the Speed in force.', value: 0, source_id: 'edda:adaptation/spirit-guardians-switching-speed' }] }, speeds: { walk: 15, fly: 20 }, moved_feet: 10, feet_left: 5, reason: 'Training construct is inside the Emanation; its Speed is 15 (base 30): 10 feet moved this turn, 5 feet of movement left.', source_ids: [] };

for (const width of [1440, 390]) {
  test(`casts Spirit Guardians with a level 4 slot and reconciles lost responses at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let slots = 1, confirmations = 0;
    const saved = new Map<string, unknown>();
    const spellcasting = { ability: 'wisdom', modifier: { value: 3, derivation: [] }, spells: [{ id: 'spirit-guardians', label: 'Spirit Guardians', known: true, prepared: true, playable: true, components: ['supplied by the isolated fixture'], components_available: true, slot_levels: [3, 4], source_id: 'spell' }] };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 52, max_hp: 52, level: 7, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'cleric-7-spirit-guardians-isolated-fixture', spellcasting, resources: [{ id: 'spell-slot-4', label: 'Level 4 spell slots', current: slots, maximum: 1, source_id: 'spell' }], capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      const kind = params.get('kind')!;
      const base = { intent: { actor_id: 'hero', kind }, rules_version: 'srd-5.2.1', available: true, source_ids: [], encounter };
      if (kind === 'spell-cast') {
        expect(params.get('entry_id')).toBe('spirit-guardians');
        expect(params.get('slot_level')).toBe('4');
        return route.fulfill({ json: { ...base, intent: { actor_id: 'hero', kind, entry_id: 'spirit-guardians', slot_level: 4 }, expected_revision: 'cast-fixture', targets, options: ['Spirit Guardians; one level 4 slot; the cast itself forces no save.'], costs: [{ resource_id: 'spell-slot-4', amount: 1 }, { resource_id: 'magic-action', amount: 1 }], cost_status: 'encounter' } });
      }
      expect(kind).toBe('combat-approach');
      return route.fulfill({ json: { ...base, expected_revision: 'step-fixture', targets: [], options: ['Training construct is reached by the Emanation with this step: one DC 14 Wisdom saving throw; 4d8 radiant damage, or half on a success. The preview rolls nothing.'], costs: [{ resource_id: 'movement-feet', amount: 5 }], cost_status: 'encounter' } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => {
      const id = new URL(route.request().url()).searchParams.get('action_id')!;
      return route.fulfill({ json: saved.has(id) ? { result: saved.get(id) } : null });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      const casting = request.intent.kind === 'spell-cast';
      if (casting) {
        // Designating nobody is a choice of its own.
        expect(request.target_ids).toEqual([]);
        expect(request.target_id).toBeUndefined();
        slots = 0;
      } else {
        expect(request.target_ids).toBeUndefined();
      }
      saved.set(request.action_id, { action_id: request.action_id, turn_number: 2 + confirmations, narrative: casting ? 'Spirit Guardians cast.' : save.reason, combat_active: false, state_changes: [], resolution_events: casting ? [] : [{ type: 'srd_emanation_save', label: 'Spirit Guardians save', outcome: 'failure', details: { receipt: save } }, { type: 'srd_emanation_speed', label: 'Spirit Guardians Speed', outcome: speed.reason, details: { receipt: speed } }] });
      // The cast's response is lost; the step's arrives.
      return casting ? route.abort('failed') : route.fulfill({ json: saved.get(request.action_id) });
    });
    const fitsWidth = () => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByText('Level 7 Cleric fixture', { exact: false })).toBeVisible();
    await page.getByLabel('Character action').selectOption('spell-cast:spirit-guardians');
    await page.getByLabel('Spell slot level').selectOption('4');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const designation = page.getByRole('group', { name: /Creatures Spirit Guardians leaves unaffected/ });
    await expect(designation.getByRole('checkbox', { name: /Training construct/ })).toBeEnabled();
    await expect(designation.getByRole('checkbox', { name: /Include yourself/ })).toBeDisabled();
    await expect(designation).toContainText(reason);
    expect(await fitsWidth()).toBe(true);
    expect(confirmations).toBe(0); expect(game.actions).toEqual([]);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByText('Level 4 spell slots: 0 / 1')).toBeVisible();
    expect(confirmations).toBe(1);

    // A movement preview lists the save it forces; confirming shows it.
    await page.getByLabel('Character action').selectOption('combat-approach');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByRole('status').getByText(/is reached by the Emanation with this step/)).toBeVisible();
    await expect(page.getByLabel('Encounter turns', { exact: true }).last()).toContainText('Spirit Guardians: DC 14 Wisdom');
    expect(confirmations).toBe(1);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    const result = page.getByRole('region', { name: 'Saved action result' });
    await expect(result.getByRole('region', { name: 'Saved Spirit Guardians save' })).toContainText('d8 4 + d8 5 + d8 6 = 15');
    const movement = result.getByRole('region', { name: 'Saved Spirit Guardians movement' });
    await expect(movement).toContainText('5 feet of movement left');
    await expect(movement).toContainText('fly 20');
    await movement.getByText('Inspect Speed derivation').click();
    await expect(movement).toContainText('Edda adaptation, not source text');
    expect(await fitsWidth()).toBe(true);
  });
}
