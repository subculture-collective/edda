import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const targets = [
  { id: 'hero', label: 'Mira (self)' },
  { id: 'bram', label: 'Bram (your character)', distance_feet: 5, reach_feet: 30 },
  { id: 'iona', label: 'Iona (your character)', distance_feet: 10, reach_feet: 30 },
  { id: 'pim', label: 'Pim (your character)', distance_feet: 10, reach_feet: 30 },
];
const spell = { known: true, prepared: true, playable: true, components: ['verbal'], components_available: true, source_id: 'spell' };
const spells = [
  { ...spell, id: 'aid', label: 'Aid', slot_levels: [2, 3] },
  { ...spell, id: 'detect-poison-and-disease', label: 'Detect Poison and Disease', slot_levels: [1, 2], choices: [{ id: 'ritual', label: 'Cast as a Ritual (10 minutes longer; no slot)', slotless: true }] },
  { ...spell, id: 'guidance', label: 'Guidance', slot_levels: [], choice_required: true, choices: [{ id: 'acrobatics', label: 'Acrobatics' }, { id: 'athletics', label: 'Athletics' }] },
];

for (const width of [1440, 390]) {
  test(`casts spells with options and several targets, and reconciles a lost response at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let confirmations = 0;
    let saved: unknown = null;
    const previews: Record<string, string>[] = [];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 10, max_hp: 10, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, spellcasting: { ability: 'wisdom', modifier: { value: 3, derivation: [] }, spells }, resources: [], capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      previews.push(params);
      const several = params.entry_id === 'aid';
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: params.entry_id, ...(params.slot_level ? { slot_level: Number(params.slot_level) } : {}) }, rules_version: 'srd-5.2.1', expected_revision: `cohort-${previews.length}`, available: true, targets, ...(several ? { max_targets: 3 } : {}), options: ['Server-worded spell rules.'], costs: [{ resource_id: 'magic-action', amount: 1 }], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      expect(request.target_ids).toEqual(['hero', 'bram', 'iona']);
      expect(request.target_id).toBeUndefined();
      const reason = 'Aid (Magic action; one level 3 slot). Bram: Hit Point maximum 12 to 22.';
      saved = { action_id: request.action_id, turn_number: 3, narrative: reason, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_spell_cohort', label: 'Aid', outcome: reason, details: { receipt: { rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: 'aid', label: 'Aid', slot_level: 3, slots_before: 9, slots_after: 8, time_before: 28800, time_after: 28800, results: [{ target_id: 'bram', target: 'Bram', outcome: 'Hit Point maximum 12 to 22' }], reason, source_ids: [] } } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    const option = page.getByLabel('Spell option');
    const slot = page.getByLabel('Spell slot level');
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });

    // A required option defaults to the first and a cantrip names no slot.
    await page.getByLabel('Character action').selectOption('spell-cast:guidance');
    await expect(slot).toHaveCount(0);
    await option.selectOption('athletics');
    await preview.click();
    await expect(confirm).toBeVisible();
    expect(previews.at(-1)).toMatchObject({ entry_id: 'guidance:athletics' });
    expect(previews.at(-1)?.slot_level).toBeUndefined();

    // A Ritual is slotless; casting normally names a slot.
    await page.getByLabel('Character action').selectOption('spell-cast:detect-poison-and-disease');
    await option.selectOption('ritual');
    await expect(slot).toHaveCount(0);
    await preview.click();
    await expect(confirm).toBeVisible();
    expect(previews.at(-1)).toMatchObject({ entry_id: 'detect-poison-and-disease:ritual' });
    expect(previews.at(-1)?.slot_level).toBeUndefined();
    await option.selectOption('');
    await preview.click();
    await expect(confirm).toBeVisible();
    expect(previews.at(-1)).toMatchObject({ entry_id: 'detect-poison-and-disease', slot_level: '1' });

    await page.getByLabel('Character action').selectOption('spell-cast:aid');
    await expect(option).toHaveCount(0);
    await slot.selectOption('3');
    await preview.click();
    await expect(confirm).toBeDisabled();
    const group = page.getByRole('group', { name: 'Spell targets (one to 3)' });
    for (const name of [/Mira \(self\)/, /Bram/, /Iona/]) await group.getByRole('checkbox', { name }).check();
    await expect(group.getByRole('checkbox', { name: /Pim/ })).toBeDisabled();
    expect(confirmations).toBe(0); expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await confirm.click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Hit Point maximum 12 to 22');
    expect(confirmations).toBe(1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
