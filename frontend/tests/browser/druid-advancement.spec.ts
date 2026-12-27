import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Druid takes its circle, a spell and two forms at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed+subclass/circle-of-the-land+form/wolf/riding-horse+spell/goodberry' };
    const summary = 'Druid subclass — circle-of-the-land. New prepared spell — goodberry.';
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: saved ? 3 : 2, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: `druid-${saved ? 3 : 2}-features-isolated-fixture`,
        druid_level_choices: saved ? [] : [
          { verb: 'subclass', label: 'Druid subclass', count: 1, options: ['circle-of-the-land'] },
          { verb: 'form', label: 'Known Wild Shape form', count: 2, options: ['riding-horse', 'wolf'] },
          { verb: 'spell', label: 'New prepared spell', count: 1, options: ['goodberry', 'jump'] },
        ],
        progression: { ...fixture.sheet.progression, current_xp: 900, next_level_xp: saved ? 2700 : 900 },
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
      const receipt = { rules_version: 'srd-5.2.1', kind: 'advance-level', class: 'druid', class_choices: summary, level: 3, choice: 'fixed', die: 5, hp_gain: 7, level_before: 2, level_after: 3, max_hp_before: 17, max_hp_after: 24, source_ids: [] };
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Druid level 3 saved.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_advancement', label: 'Druid level 3', outcome: 'advanced', details: { receipt } }] };
      return route.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await page.getByLabel('Character action').selectOption('advance-level:fixed');
    await page.getByLabel('Druid subclass').selectOption('circle-of-the-land');
    await page.getByLabel('Known Wild Shape form 1').selectOption('wolf');
    await page.getByLabel('New prepared spell').selectOption('goodberry');
    await expect(preview).toBeDisabled();
    await page.getByLabel('Known Wild Shape form 2').selectOption('riding-horse');
    await preview.click();
    await expect(page.getByText(summary)).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved advancement receipt')).toContainText(summary);
    expect(game.actions).toEqual([]);
  });
}

test("A Circle of the Land Druid previews Nature's Sanctuary and its move", async ({ page, game }) => {
  await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
    ...character(), rules_version: 'srd-5.2.1',
    sheet: { ...fixture.sheet, scope: 'druid-14-features-isolated-fixture', capabilities: [{ id: 'natures-sanctuary', label: "Nature's Sanctuary", source_id: 'srd', playable: true }], class_actions: [{ kind: 'combat-natures-sanctuary', label: "Nature's Sanctuary" }, { kind: 'combat-move-natures-sanctuary', label: "Move your Nature's Sanctuary" }] },
  } }));
  const kinds: string[] = [];
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
    const kind = new URL(route.request().url()).searchParams.get('kind')!;
    kinds.push(kind);
    return route.fulfill({ json: { intent: { actor_id: 'hero', kind }, rules_version: 'srd-5.2.1', expected_revision: 'druid-1', available: false, reason: "Nature's Sanctuary is ruled by the GM.", targets: [], options: [], costs: [], cost_status: 'fixture-only', source_ids: [] } });
  });
  await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
  await signIn(page); await page.goto('/play/alpha');
  await page.getByRole('tab', { name: 'Character', exact: true }).click();
  for (const kind of ['combat-natures-sanctuary', 'combat-move-natures-sanctuary']) {
    await page.getByLabel('Character action').selectOption(kind);
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect.poll(() => kinds.at(-1)).toBe(kind);
    await expect(page.getByText("Nature's Sanctuary is ruled by the GM.")).toBeVisible();
  }
  expect(game.actions).toEqual([]);
});
