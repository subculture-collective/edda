import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const spell = {
  id: 'find-familiar', label: 'Find Familiar', known: true, prepared: true, playable: true,
  components: ['verbal'], components_available: true, slot_levels: [1], source_id: 'spell',
  choice_required: true,
};
const cases = [
  { option: 'ritual-owl', label: 'Owl (Ritual)', outcome: 'adopts the new form: appears as an Owl', before: 28800, after: 33000 },
  { option: 'chain-venomous-snake', label: 'Pact of the Chain: Venomous Snake (Magic action; no slot)', outcome: 'appears as a Venomous Snake with 5 Hit Points', before: 28800, after: 28800 },
];

for (const { option, label, outcome, before, after } of cases) for (const width of [1440, 390]) {
  const entry = `find-familiar:${option}`;
  test(`reconciles a lost Find Familiar ${option} receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let confirms = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: { ability: 'intelligence', modifier: { value: 3, derivation: [] }, spells: [{ ...spell, choices: [{ id: "bat", label: "Bat" }, { id: option, label, slotless: true }] }] }, resources: [], capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('entry_id')).toBe(entry);
      expect(params.has('slot_level')).toBe(false);
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: entry }, rules_version: 'srd-5.2.1', expected_revision: 'bat', available: true, targets: [{ id: 'familiar', label: 'Your familiar adopts the new form' }], options: ['Only one familiar.'], costs: [{ resource_id: 'incense', amount: 1 }], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.target_id).toBe('familiar');
      expect(request.intent.entry_id).toBe(entry);
      confirms++;
      saved = { action_id: request.action_id, turn_number: 3, narrative: outcome, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_spell_cohort', label: 'Find Familiar', outcome, details: { receipt: { rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: 'find-familiar', label: 'Find Familiar', slot_level: 0, time_before: before, time_after: after, results: [{ target_id: 'familiar', target: label, outcome }], reason: outcome, source_ids: [] } } }] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByLabel('Character action').selectOption('spell-cast:find-familiar');
    await page.getByLabel('Spell option').selectOption(option);
    await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    expect(game.actions).toEqual([]);
    await page.getByRole('combobox', { name: 'Spell target', exact: true }).selectOption('familiar');
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText(outcome);
    expect(confirms).toBe(1);
  });
}
