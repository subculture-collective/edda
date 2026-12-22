import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const lesson = 'lessons-of-the-first-ones:skilled';

for (const width of [1440, 390]) {
  test(`Warlock takes Skilled as a lesson from the menu and on a level gain at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), level: 4, rules_version: 'srd-5.2.1',
      sheet: {
        ...fixture.sheet, scope: 'warlock-4-features-isolated-fixture',
        creation_choices: saved ? [] : [{ kind: 'warlock-choice', entry_id: `invocation/${lesson}`, label: 'Lessons of the First Ones (Skilled)' }],
        warlock_level_choices: [{ verb: 'invocation', label: 'New Eldritch Invocation', count: 1, options: ['misty-visions', lesson] }],
        progression: { ...fixture.sheet.progression, current_xp: 6500, next_level_xp: 6500 },
      },
    } }));
    const refused = 'You are already proficient in arcana; a Proficiency Bonus is added once.';
    const previewed: string[] = [];
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const query = new URL(route.request().url()).searchParams;
      const entry = query.get('entry_id')!;
      previewed.push(entry);
      const available = !entry.includes('arcana');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: query.get('kind'), entry_id: entry }, rules_version: 'srd-5.2.1', expected_revision: 'lesson-1', available, reason: available ? '' : refused, targets: [], options: ['Gain Skilled.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'warlock-choice', entry_id: `invocation/${lesson}:insight,stealth,thieves-tools` });
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Skilled lesson saved.', combat_active: false, state_changes: [], resolution_events: [] };
      return route.fulfill({ json: saved });
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const action = page.getByLabel('Character action');
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    const pick = (index: number, value: string) => page.getByLabel(`Skilled proficiency ${index}`).selectOption(value);

    // The level gain takes the same three picks inside its own choice.
    await action.selectOption('advance-level:fixed');
    await page.getByLabel('New Eldritch Invocation').selectOption(lesson);
    await pick(1, 'history'); await pick(2, 'nature');
    await expect(preview).toBeDisabled();
    await pick(3, 'smiths-tools');
    await preview.click();
    await expect(page.getByText('Gain Skilled.')).toBeVisible();
    expect(previewed.at(-1)).toBe(`fixed+invocation/${lesson}:history,nature,smiths-tools`);

    await action.selectOption(`warlock-choice:invocation/${lesson}`);
    await expect(preview).toBeDisabled();
    await pick(1, 'insight'); await pick(2, 'stealth'); await pick(3, 'stealth');
    await expect(preview).toBeDisabled();
    await pick(3, 'arcana');
    await preview.click();
    await expect(page.getByText(refused)).toBeVisible();
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toHaveCount(0);
    await pick(3, 'thieves-tools');
    await preview.click();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.getByRole('button', { name: /^Confirm/ }).click();
    await expect(action.locator(`option[value="warlock-choice:invocation/${lesson}"]`)).toHaveCount(0);
  });
}
