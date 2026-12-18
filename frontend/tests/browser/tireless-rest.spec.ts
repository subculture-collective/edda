import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`loads the saved Short Rest exhaustion result at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    let exhaustion = 2;
    let confirmations = 0;
    let saved: unknown;
    await page.route("**/api/v1/campaigns/alpha/action?*", route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'ranger-10-features-isolated-fixture', exhaustion },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const kind = new URL(route.request().url()).searchParams.get('kind');
      expect(kind).toBe('rest-short');
      return route.fulfill({ json: {
        intent: { actor_id: 'hero', kind }, rules_version: 'srd-5.2.1', expected_revision: 'rest-fixture',
        available: true, targets: [], options: ['Complete a Short Rest'], costs: [], cost_status: 'fixture-only', source_ids: [],
      } });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent.kind).toBe('rest-short');
      expect(request.expected_revision).toBe('rest-fixture');
      confirmations++;
      exhaustion = 1;
      saved = {
        action_id: request.action_id, turn_number: 3, narrative: 'Short Rest finished. Exhaustion level 2 to 1.',
        combat_active: false, state_changes: [], resolution_events: [{ type: "srd_effect", label: "Rest", details: { receipt: { rules_version: "srd-5.2.1", kind: "rest-short", reason: "Completed Short Rest", time_before: 0, time_after: 3600, slots_before: 0, slots_after: 0, hp_before: 10, hp_after: 10, hit_dice_before: 1, hit_dice_after: 1, exhaustion: { before: 2, after: 1 }, source_ids: [] } } }],
      };
      return route.abort("failed");
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await expect(page.getByText(/Exhaustion 2 \(/)).toBeVisible();
    await page.getByLabel('Character action').selectOption('rest-short');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText('Complete a Short Rest')).toBeVisible();
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole("button", { name: "Retry same action" }).first()).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(page.getByText(/Exhaustion 1 \(/)).toBeVisible();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved caster effect receipt')).toContainText("Exhaustion: 2 → 1.");
    expect(confirmations).toBe(1);
  });
}
