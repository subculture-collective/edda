import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Paladin Mastery cancel and rest receipt recovery at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    let saved: unknown, confirms = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'paladin-7-features-isolated-fixture',
        capabilities: ['weapon-mastery'].map(id => ({
          id, label: id, playable: false, source_id: 'hunter',
        })),
      },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      const kind = params.get('kind');
      const entry_id = params.get('entry_id');
      if (kind === 'paladin-mastery-choice' && entry_id === 'list') return route.fulfill({ json: { intent: { actor_id: 'hero', kind, entry_id }, available: false, reason: 'Choose two weapon kinds.', options: ['Available weapon kinds: Javelin, Greatsword, Longsword.'] } });
      expect([['paladin-mastery-choice','Javelin>Longsword'], ['rest-long','+weapon-mastery=Javelin>Greatsword']]).toContainEqual([kind, entry_id]);
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind, entry_id }, rules_version: 'srd-5.2.1',
        expected_revision: 'hunter-fixture', available: true, targets: [], options: ['Confirm Paladin Weapon Mastery'],
        costs: [], cost_status: 'fixture-only', source_ids: [],
      } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toMatchObject({ kind: 'rest-long', entry_id: '+weapon-mastery=Javelin>Greatsword' });
      expect(request.expected_revision).toBe('hunter-fixture');
      confirms++;
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Mastered weapon kinds: Greatsword and Longsword.',
        combat_active: false, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    const control = page.getByRole('region', { name: 'Paladin Weapon Mastery' });
    await control.getByRole('button', { name: 'List proficient weapon kinds' }).click();
    await expect(control.getByText(/Available weapon kinds: Javelin/)).toBeVisible();
    await control.getByRole('textbox', { name: 'First weapon name' }).fill('Javelin');
    await control.getByRole('textbox', { name: 'Second weapon name' }).fill('Longsword');
    await control.getByRole('button', { name: 'Preview Weapon Mastery' }).click();
    await control.getByRole('button', { name: 'Cancel Weapon Mastery' }).click();
    expect(confirms).toBe(0);
    await control.getByRole('textbox', { name: 'Second weapon name' }).fill('Greatsword');
    await control.getByRole('combobox', { name: 'Weapon Mastery timing', exact: true }).selectOption('rest-long');
    await control.getByRole('button', { name: 'Preview Weapon Mastery' }).click();
    await control.getByRole('button', { name: 'Confirm Weapon Mastery' }).click();
    await expect(control.getByText('Could not confirm delivery. Retry the same action.')).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(control.getByRole('status')).toContainText('Greatsword and Longsword');
    expect(confirms).toBe(1);
  });
}
