import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`Healer’s Kit authorizes an ally and recovers a lost receipt at ${width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize({ width, height: 844 });
    let confirmations = 0;
    let saved: unknown = null;
    const intent = { actor_id: 'hero', kind: 'ally-aid', entry_id: 'kit:healers-kit' };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({
      json: { ...character(), hp: 0, max_hp: 12, rules_version: 'srd-5.2.1',
        sheet: { ...fixture.sheet, hp: { value: 0, derivation: [] }, death_saves: saved ? { stable: true } : { failures: 1 } } },
    }));
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({
      json: [{ id: 'kit', player_character_id: 'hero', campaign_id: 'alpha', name: 'Healer’s Kit', item_type: 'misc',
        rarity: 'common', quantity: 1, equipped: false, properties: { srd521_id: 'healers-kit' } }],
    }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      expect(Object.fromEntries(new URL(route.request().url()).searchParams)).toEqual(intent);
      return route.fulfill({ json: { intent, rules_version: 'srd-5.2.1', expected_revision: 'ally-aid-v1:kit',
        available: true, targets: [{ id: 'rowan', label: 'Rowan (uses your Healer’s Kit; within 5 feet)' }],
        options: ['Stable at 0 HP, still Unconscious; no Medicine check or Death Saving Throw.'],
        source_ids: [], costs: [{ resource_id: 'healers-kit-use:kit', amount: 1 }] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      expect(request.target_id).toBe('rowan');
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 4, narrative: 'Stable at 0 HP; 9 kit uses remain.',
        state_changes: [], resolution_events: [], combat_active: false };
      return route.abort('failed');
    });
    const tab = page.getByRole('tab', { name: 'Character', exact: true });
    const region = page.getByRole('region', { name: 'Healer’s Kit', exact: true });
    await signIn(page); await page.goto('/play/alpha'); await tab.click();
    await region.getByRole('button', { name: 'Preview healers kit Healer’s Kit' }).click();
    await expect(region.getByRole('button', { name: 'Confirm healers kit' })).toBeDisabled();
    await region.getByRole('button', { name: 'Cancel healers kit' }).click();
    expect(confirmations).toBe(0);
    await region.getByRole('button', { name: 'Preview healers kit Healer’s Kit' }).click();
    await region.getByRole('combobox', { name: 'Helping ally' }).selectOption('rowan');
    await region.getByRole('button', { name: 'Confirm healers kit' }).click();
    await expect(region.getByRole('button', { name: 'Retry healers kit' })).toBeVisible();
    await page.reload(); await tab.click();
    await expect(region.getByRole('region', { name: 'Saved healers kit result' })).toContainText('9 kit uses remain.');
    await expect(region.getByRole('button', { name: 'Preview healers kit Healer’s Kit' })).toHaveCount(0);
    expect(confirmations).toBe(1);
  });
}
