import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`conjure Book during rest, cancel and reconnect at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'rest-long', entry_id: '+book=mending,minor-illusion,message:identify,alarm' };
    let entitled = false;
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, capabilities: entitled ? [
        { id: 'pact-of-the-tome', label: 'Pact of the Tome', playable: true, source_id: 'tome' },
      ] : [] },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const q = new URL(route.request().url()).searchParams;
      expect(q.get('kind')).toBe(intent.kind);
      const entry = q.get('entry_id');
      const available = entry === intent.entry_id;
      return route.fulfill({ json: { ...startingEquipmentPreview(), available, reason: available ? '' : 'A cantrip was chosen twice.', intent: { ...intent, entry_id: entry }, options: ['Conjure at the end of the Long Rest.'], targets: [], costs: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Book conjured.', combat_active: false, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await expect(page.getByRole('region', { name: 'Book of Shadows', exact: true })).toHaveCount(0);
    entitled = true;
    await page.reload();
    await tab.click();
    const ctl = page.getByRole('region', { name: 'Book of Shadows', exact: true });
    await ctl.getByLabel('Rest type').selectOption('rest-long');
    await ctl.getByLabel('Three cantrip IDs').fill('mending, mending, message');
    await ctl.getByLabel('Two level 1 Ritual IDs').fill('identify, alarm');
    const prepare = ctl.getByRole('button', { name: 'Preview Book rest' });
    await prepare.click();
    await expect(ctl.getByText('A cantrip was chosen twice.')).toBeVisible();
    await expect(ctl.getByRole('button', { name: 'Confirm Book rest' })).toHaveCount(0);
    await ctl.getByLabel('Three cantrip IDs').fill('mending, minor-illusion, message');
    await prepare.click();
    await expect(ctl.getByText('Conjure at the end of the Long Rest.')).toBeVisible();
    await ctl.getByRole('button', { name: 'Cancel Book rest' }).click();
    expect(confirmations).toBe(0);
    await prepare.click();
    await ctl.getByRole('button', { name: 'Confirm Book rest' }).click();
    await expect(ctl.getByRole('button', { name: 'Retry Book rest' })).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(ctl.getByRole('region', { name: 'Saved Book of Shadows rest' })).toContainText('Book conjured.');
    expect(confirmations).toBe(1);
  });
}
