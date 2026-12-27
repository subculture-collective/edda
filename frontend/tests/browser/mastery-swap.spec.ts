import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

// A Barbarian and a Rogue master weapons at creation, so the form starts at the
// swap a Long Rest allows.
for (const [name, width] of [['Barbarian', 1440], ['Rogue', 390]] as const) {
  test(`${name} swaps a mastered weapon on a Long Rest at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: `${name.toLowerCase()}-5-features-isolated-fixture`,
        capabilities: [{ id: 'weapon-mastery', label: 'Weapon Mastery (Dagger, Handaxe)', playable: false, source_id: 'mastery' }],
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      const intent = { actor_id: 'hero', kind: params.get('kind'), entry_id: params.get('entry_id') };
      if (intent.entry_id === 'list') {
        expect(intent.kind).toBe(`${name.toLowerCase()}-mastery-choice`);
        return route.fulfill({ json: { intent, available: false, reason: 'Select proficient weapon kinds.', options: ['Available weapon kinds: Dagger, Handaxe, Shortsword.'], costs: [], targets: [], source_ids: [] } });
      }
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'mastery', available: true, targets: [],
        options: ['After the Long Rest, your mastered weapon kinds are Shortsword and Handaxe.'], costs: [], cost_status: 'fixture-only', source_ids: [] } });
    });
    let confirmed: unknown;
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmed = request.intent;
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 3, narrative: 'Mastered weapon kinds: Shortsword and Handaxe.', combat_active: false, state_changes: [], resolution_events: [] } });
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const control = page.getByRole('region', { name: `${name} Weapon Mastery` });
    await control.getByRole('button', { name: 'List proficient weapon kinds' }).click();
    await expect(control.getByText(/Available weapon kinds: Dagger/)).toBeVisible();
    await control.getByRole('textbox', { name: 'Weapon to replace' }).fill('Dagger');
    await control.getByRole('textbox', { name: 'New weapon' }).fill('Shortsword');
    await control.getByRole('button', { name: 'Preview Weapon Mastery' }).click();
    await expect(control.getByText(/your mastered weapon kinds are Shortsword and Handaxe/)).toBeVisible();
    await control.getByRole('button', { name: 'Confirm Weapon Mastery' }).click();
    await expect(control.getByRole('status')).toContainText('Shortsword and Handaxe');
    expect(confirmed).toMatchObject({ kind: 'rest-long', entry_id: '+weapon-mastery=Dagger>Shortsword' });
  });
}
