import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const cases = [
  { width: 390, title: 'Blessed Warrior replacement', scope: 'paladin-class-feature-isolated-fixture', capability: 'blessed-warrior',
    kind: 'paladin-style-choice', labels: ['Cantrip to replace', 'New cantrip'], values: ['guidance', 'mending'], entry: 'paladin-style/swap-cantrip/guidance/mending', choices: [] },
  { width: 1440, title: 'Druidic Warrior cantrips', scope: 'ranger-5-spell-cohort-isolated-fixture', capability: '',
    kind: 'ranger-style-choice', labels: ['First cantrip', 'Second cantrip'], values: ['mending', 'resistance'], entry: 'ranger-style/druidic-warrior/mending/resistance',
    choices: [{ kind: 'ranger-style-choice', entry_id: 'ranger-style/archery', label: 'Archery' }] },
] as const;

for (const c of cases) {
  test(`${c.title} previews, cancels and retries at ${c.width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width: c.width, height: 844 });
    const intent = { actor_id: 'hero', kind: c.kind, entry_id: c.entry };
    let posts = 0;
    let result: unknown;
    await page.route('**/api/v1/campaigns/alpha/character', r => r.fulfill({ json: { ...character(), level: 5, rules_version: 'srd-5.2.1', sheet: {
      ...fixture.sheet, scope: c.scope, creation_choices: c.choices,
      capabilities: c.capability ? [{ id: c.capability, label: c.title, source_id: 'x', playable: false }] : [],
    } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', r => r.fulfill({ json: {
      intent, available: true, rules_version: 'srd-5.2.1', expected_revision: 'choice', targets: [], options: ['Save ' + c.entry], costs: [], source_ids: [], cost_status: 'fixture-only',
    } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', r => r.fulfill({ json: result ? { result } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', r => {
      const request = r.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      posts++;
      result = { action_id: request.action_id, narrative: 'Recorded ' + c.title, turn_number: 2, combat_active: false, resolution_events: [], state_changes: [] };
      return r.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const section = page.getByRole('region', { name: c.title, exact: true });
    const choose = async () => {
      await section.getByLabel(c.labels[0]).selectOption(c.values[0]);
      await section.getByLabel(c.labels[1]).selectOption(c.values[1]);
      await section.getByRole('button', { name: `Preview ${c.title}` }).click();
    };
    await choose();
    await section.getByRole('button', { name: `Cancel ${c.title}` }).click();
    expect(posts).toBe(0);
    await choose();
    await section.getByRole('button', { name: `Confirm ${c.title}` }).click();
    await expect(section.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(section.getByLabel(`Saved ${c.title} receipt`)).toContainText('Recorded ' + c.title);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
