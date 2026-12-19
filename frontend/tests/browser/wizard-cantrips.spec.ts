import { expect, signIn, test } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const spells = [
  { id: 'dancing-lights', label: 'Dancing Lights', choices: [
    { id: 'lights', label: 'Cast up to four dim lights', result: 'Four lights shed Dim Light for 10 feet each.' },
    { id: 'form', label: 'Combine four lights', result: 'Four lights formed one humanlike shape.' },
    { id: 'move-lights', label: 'Move the lights', result: 'The lights moved 45 feet.' },
  ] },
  { id: 'mage-hand', label: 'Mage Hand', choices: [
    { id: 'manifest', label: 'Create a spectral hand', result: 'A spectral hand appeared.' },
    { id: 'use', label: 'Create and manipulate', result: 'The new hand opened the container.' },
    { id: 'control-hand', label: 'Control the existing hand', result: 'The hand moved 20 feet and opened the door.' },
  ] },
];

for (const width of [1440, 390]) for (const spell of spells) for (const choice of spell.choices) {
  test(`${spell.label} ${choice.id} cancels and recovers one receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const entry = `${spell.id}:${choice.id}`;
    const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: entry };
    const projection = {
      id: spell.id, label: spell.label, known: true, prepared: true, playable: true, choice_required: true,
      components: spell.id === 'mage-hand' ? ['verbal', 'somatic'] : ['verbal', 'somatic', 'material'],
      components_available: true, source_id: 'spell', slot_levels: [],
      choices: spell.choices.map(({ id, label }) => ({ id, label, slotless: id === 'control-hand' || id === 'move-lights' })),
    };
    const sheet = { ...fixture.sheet, spellcasting: { ability: 'intelligence', modifier: { value: 3, derivation: [] }, spells: [projection] }, resources: [], capabilities: [] };
    let saved: unknown = null;
    let posts = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      expect(query.get('entry_id')).toBe(entry);
      expect(Number(query.get('slot_level') ?? 0)).toBe(0);
      const cost = choice.id === 'move-lights' ? 'bonus-action' : 'magic-action';
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'scene-1', available: true,
        targets: [{ id: 'hero', label: 'Self' }], options: [choice.label], costs: [{ resource_id: cost, amount: 1 }], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const req = route.request().postDataJSON();
      expect(req.intent).toMatchObject(intent);
      expect(req.target_id).toBe('hero');
      expect(req.intent.slot_level ?? 0).toBe(0);
      posts++;
      const receipt = { rules_version: 'srd-5.2.1', kind: 'spell-cast', spell: spell.id, label: spell.label, choice: choice.id,
        slot_level: 0, slots_before: 2, slots_after: 2, time_before: 0, time_after: 0, results: [], source_ids: [], reason: choice.result };
      saved = { action_id: req.action_id, turn_number: 4, narrative: choice.result, combat_active: false, state_changes: [],
        resolution_events: [{ type: 'srd_spell_cohort', label: spell.label, outcome: choice.result, details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const menu = page.getByLabel('Character action');
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    for (const cancel of [true, false]) {
      await menu.selectOption('spell-cast:' + spell.id);
      await page.getByLabel('Spell option').selectOption(choice.id);
      await page.getByRole('button', { name: 'Preview action', exact: true }).click();
      await page.getByLabel('Spell target').selectOption('hero');
      await expect(confirm).toBeEnabled();
      if (cancel) {
        await menu.selectOption('');
        await expect(confirm).toHaveCount(0);
        expect(posts).toBe(0);
      }
    }
    await confirm.click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await tab.click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText(choice.result);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}
