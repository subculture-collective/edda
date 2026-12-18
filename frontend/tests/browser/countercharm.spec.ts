import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`Countercharm previews, cancels, retries, and reloads its safe receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const secret = 'FOREIGN-TRIGGER-DO-NOT-DISPLAY';
    const receipt = {
      rules_version: 'srd-5.2.1', creature: 'Mira', condition: 'frightened', dice: [7, 18], die: 18, total: 21, success: true,
      source_ids: ['srd-5.2.1:content/bard/countercharm'], dc: 99, modifier: 3, trigger_id: secret,
    };
    const options = ['Countercharm rerolls the declared failed Frightened saving throw with Advantage. The reaction is spent only on confirmation.'];
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'bard-7-features-isolated-fixture', capabilities: [...fixture.sheet.capabilities, { id: 'countercharm', label: 'Countercharm', source_id: 'srd-5.2.1:content/bard/countercharm', playable: true }] },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: {
      intent: { actor_id: 'hero', kind: 'countercharm' }, rules_version: 'srd-5.2.1', expected_revision: 'countercharm-trigger', available: true, reason: '', targets: [], options, costs: [], cost_status: 'fixture-only', source_ids: ['srd-5.2.1:content/bard/countercharm'],
    } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'countercharm' });
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Countercharm: the replacement saving throw succeeds.', combat_active: true, state_changes: [], resolution_events: [{ type: 'srd_countercharm', label: 'Countercharm', outcome: 'success', details: { receipt } }] };
      return route.abort('failed');
    });

    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const menu = page.getByLabel('Character action');
    await menu.selectOption('countercharm');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText(options[0])).toBeVisible();
    await page.getByRole('button', { name: 'Cancel Countercharm', exact: true }).click();
    expect(confirmations).toBe(0);
    await expect(page.getByText(options[0])).not.toBeVisible();
    await menu.selectOption('countercharm');

    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const savedReceipt = page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved Countercharm receipt');
    await expect(savedReceipt).toContainText('d20 rolls of 7 and 18. Kept 18 for a total of 21');
    await expect(savedReceipt).toContainText('The replacement save succeeds.');
    await expect(savedReceipt).not.toContainText('DC 99');
    await expect(savedReceipt).not.toContainText(secret);
    await expect(savedReceipt).not.toContainText('modifier');
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
