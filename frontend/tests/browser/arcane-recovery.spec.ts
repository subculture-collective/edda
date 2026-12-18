import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`recover Arcane slots during rest, cancel and reconnect at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    const intent = { actor_id: 'hero', kind: 'rest-short', entry_id: '+arcane-recovery=1,2' };
    let entitled = false;
    let confirmations = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, capabilities: entitled ? [
        { id: 'arcane-recovery', label: 'Arcane Recovery', playable: true, source_id: 'tome' },
      ] : [] },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const q = new URL(route.request().url()).searchParams;
      expect(q.get('kind')).toBe(intent.kind);
      const entry = q.get('entry_id');
      const available = entry === intent.entry_id;
      return route.fulfill({ json: { ...startingEquipmentPreview(), available, reason: available ? '' : 'The combined level exceeds the budget.', intent: { ...intent, entry_id: entry }, options: ['Study your spellbook at the end of the Short Rest.'], targets: [], costs: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Arcane slots recovered.', combat_active: false, state_changes: [], resolution_events: [] };
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    await tab.click();
    await expect(page.getByRole('region', { name: 'Arcane Recovery', exact: true })).toHaveCount(0);
    entitled = true;
    await page.reload();
    await tab.click();
    const ctl = page.getByRole('region', { name: 'Arcane Recovery', exact: true });
    await ctl.getByLabel('Expended slot levels').fill('2,2');
    const prepare = ctl.getByRole('button', { name: 'Preview Arcane Recovery rest' });
    await prepare.click();
    await expect(ctl.getByText('The combined level exceeds the budget.')).toBeVisible();
    await expect(ctl.getByRole('button', { name: 'Confirm Arcane Recovery rest' })).toHaveCount(0);
    await ctl.getByLabel('Expended slot levels').fill('1, 2');
    await prepare.click();
    await expect(ctl.getByText('Study your spellbook at the end of the Short Rest.')).toBeVisible();
    await ctl.getByRole('button', { name: 'Cancel Arcane Recovery rest' }).click();
    expect(confirmations).toBe(0);
    await prepare.click();
    await ctl.getByRole('button', { name: 'Confirm Arcane Recovery rest' }).click();
    await expect(ctl.getByRole('button', { name: 'Retry Arcane Recovery rest' })).toBeVisible();
    await page.reload();
    await tab.click();
    await expect(ctl.getByRole('region', { name: 'Saved Arcane Recovery rest' })).toContainText('Arcane slots recovered.');
    expect(confirmations).toBe(1);
  });
}
