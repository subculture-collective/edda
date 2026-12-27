import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const resource = (id: string, label: string, current: number, maximum: number) => ({ id, label, current, maximum, source_id: 'srd' });
const classes = (druid: number) => [
  { class: 'fighter', label: 'Fighter', level: 4 },
  { class: 'druid', label: 'Druid', level: druid, ability: 'wisdom', modifier: { value: 2, terms: [] } },
];

for (const width of [1440, 390]) {
  test(`A Fighter takes its first Druid level at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const cantrips = ['druidcraft', 'guidance', 'mending'];
    const intent = { actor_id: 'hero', kind: 'advance-level', entry_id: 'druid:fixed+order/magician+cantrip/guidance+cantrip/mending+extra-cantrip/druidcraft+prepared/goodberry/jump' };
    const summary = 'Druid level 1, character level 5. New: Druidic, Primal Order.';
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: saved ? 5 : 4, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: saved ? 'fighter-4-druid-1-features-isolated-fixture' : 'fighter-4-features-isolated-fixture',
        classes: saved ? classes(1) : undefined,
        class_options: saved ? [] : [
          { class: 'fighter', label: 'Fighter', level: 5, hit_die: 10, choices: [] },
          { class: 'druid', label: 'Druid', level: 1, hit_die: 8, gives: 'Light armor and Shields', choices: [
            { verb: 'order', label: 'Primal Order', count: 1, options: ['magician', 'warden'] },
            { verb: 'cantrip', label: 'Cantrips', count: 2, options: cantrips },
            { verb: 'extra-cantrip', label: 'Extra cantrip of the Magician', count: 1, options: cantrips, needs: 'order/magician' },
            { verb: 'prepared', label: 'Prepared spells', count: 2, options: ['goodberry', 'jump'] },
          ] },
          { class: 'wizard', label: 'Wizard', level: 1, hit_die: 6, reason: 'Wizard needs Intelligence 13 or higher to multiclass.', choices: [] },
        ],
        progression: { ...fixture.sheet.progression, current_xp: 6500, next_level_xp: saved ? 14000 : 6500 },
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(new URL(route.request().url()).searchParams.get('entry_id')).toBe(intent.entry_id);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'druid-1', available: true, targets: [], options: [summary], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      const receipt = { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'druid', entered: 'Druid', class_choices: summary, level: 1, choice: 'fixed', die: 5, hp_gain: 7, level_before: 4, level_after: 5, max_hp_before: 36, max_hp_after: 43, source_ids: [] };
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Druid level 1 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Druid level 1', outcome: 'advanced', details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await page.getByLabel('Character action').selectOption('advance-class:fixed');
    await expect(preview).toBeDisabled();

    // The Fighter's own next level keeps its own entry; a class that isn't open says why.
    const klass = page.getByRole('combobox', { name: 'Class', exact: true });
    await expect(klass.locator('option')).toHaveText(['Choose a class', 'Druid level 1 (d8)', 'Wizard level 1 (d6): not open']);
    await klass.selectOption('wizard');
    await expect(page.getByText('Wizard needs Intelligence 13 or higher to multiclass.')).toBeVisible();
    await expect(preview).toBeDisabled();

    await klass.selectOption('druid');
    await expect(page.getByText('Proficiencies: Light armor and Shields.')).toBeVisible();
    await page.getByLabel('Primal Order').selectOption('warden');
    await expect(page.getByLabel('Extra cantrip of the Magician')).toHaveCount(0);
    await page.getByLabel('Primal Order').selectOption('magician');
    await page.getByLabel('Cantrips 1').selectOption('guidance');
    await page.getByLabel('Cantrips 2').selectOption('mending');
    await page.getByLabel('Prepared spells 1').selectOption('goodberry');
    await page.getByLabel('Prepared spells 2').selectOption('jump');
    await expect(preview).toBeDisabled();
    await page.getByLabel('Extra cantrip of the Magician').selectOption('druidcraft');
    await preview.click();
    await expect(page.getByText(summary)).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const panel = page.getByRole('tabpanel', { name: 'Character', exact: true });
    await expect(panel.getByLabel('Saved advancement receipt')).toContainText(summary);
    await expect(panel.getByText('Level 5 (Fighter 4, Druid 1)')).toBeVisible();
    expect(game.actions).toEqual([]);
  });

  test(`A Fighter and Druid rests and raises either class at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: 6, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: 'fighter-4-druid-2-features-isolated-fixture', classes: classes(2),
        resources: [resource('hit-dice', 'Hit Dice (d10)', 4, 4), resource('hit-dice-d8', 'Hit Dice (d8)', 2, 2)],
        class_options: [
          { class: 'fighter', label: 'Fighter', level: 5, hit_die: 10, choices: [] },
          { class: 'druid', label: 'Druid', level: 3, hit_die: 8, choices: [{ verb: 'spell', label: 'New prepared spell', count: 1, options: ['moonbeam', 'jump'] }] },
        ],
        progression: { ...fixture.sheet.progression, current_xp: 23000, next_level_xp: 23000 },
      },
    } }));
    const entries: string[] = [];
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      entries.push(`${query.get('kind')} ${query.get('entry_id')}`);
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: query.get('kind'), entry_id: query.get('entry_id') }, rules_version: 'srd-5.2.1', expected_revision: 'r', available: false, reason: 'Heard.', targets: [], options: [], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const action = page.getByLabel('Character action');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    const heard = async (entry: string) => {
      await preview.click();
      await expect.poll(() => entries.at(-1)).toBe(entry);
    };

    await action.selectOption('advance-class:roll');
    await page.getByRole('combobox', { name: 'Class', exact: true }).selectOption('fighter');
    await heard('advance-level fighter:roll');
    await page.getByRole('combobox', { name: 'Class', exact: true }).selectOption('druid');
    await page.getByLabel('New prepared spell').selectOption('moonbeam');
    await heard('advance-level druid:roll+spell/moonbeam');

    await action.selectOption('rest-short:hit-dice-3');
    await page.getByLabel('Also spend Hit Dice (d8)').selectOption('2');
    await heard('rest-short hit-dice-3+hit-dice-d8-2');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    expect(game.actions).toEqual([]);
  });
}
