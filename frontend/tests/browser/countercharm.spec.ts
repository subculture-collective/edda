import { test, expect, signIn } from './fixtures';
import { character, campaign } from '../fixtures/data';
import type { Encounter } from '../../src/api/types';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`a failed save waits for Countercharm, and its receipt survives a lost reply at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const receipt = {
      rules_version: 'srd-5.2.1', creature: 'Mira', condition: 'frightened', dice: [7, 18], die: 18, total: 21, success: true,
      source_ids: ['srd-5.2.1:content/bard/countercharm'],
    };
    const options = ["You failed the saving throw against Mummy's Dreadful Glare (total 9), which gives you the Frightened condition. Spend your Reaction to roll that save again with Advantage: two new d20s, and the higher one counts."];
    const encounterWith = (pending: boolean) => ({ id: 'encounter', status: 'active', round: 1, turn: pending ? 1 : 0, actors: [{ id: 'hero', name: 'Mira', player: true, hp: 11, max_hp: 12, initiative: 20, initiative_die: 19 }, { id: 'foe', name: 'Mummy', player: false, hp: 58, max_hp: 58, initiative: 5, initiative_die: 5 }], budget: { action: true, bonus_action: true, movement: 30 }, space: { distance_feet: 30, line_of_sight: true, cover: 'none', revision: 'scene' }, reaction: { available: pending, ...(pending && { pending: { id: 'trigger', target_id: 'foe', weapon_id: '00000000-0000-0000-0000-000000000000', space_revision: 'scene', charm: { effect: 'Dreadful Glare', condition: 'frightened', ability: 'wisdom', save: { dice: [6], die: 6, total: 9, dc: 11 } } } }) } }) as unknown as Encounter;
    let saved: unknown = null;
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha', route => route.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1', rules_mode: 'crunch' } }));
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: {
      ...character(), id: 'hero', rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'bard-7-features-isolated-fixture', capabilities: [...fixture.sheet.capabilities, { id: 'countercharm', label: 'Countercharm', source_id: 'srd-5.2.1:content/bard/countercharm', playable: true }] },
    } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: {
      intent: { actor_id: 'hero', kind: 'countercharm' }, rules_version: 'srd-5.2.1', expected_revision: 'countercharm-trigger', available: true, reason: '', encounter: encounterWith(!saved), targets: [], options, costs: [{ resource_id: 'reaction', amount: 1 }], cost_status: 'encounter', source_ids: ['srd-5.2.1:content/bard/countercharm'],
    } }));
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'countercharm' });
      confirmations++;
      saved = { action_id: request.action_id, turn_number: 3, narrative: 'Countercharm spends your Reaction.', combat_active: true, state_changes: [], resolution_events: [{ type: 'srd_countercharm', label: 'Countercharm', outcome: 'success', details: { receipt } }] };
      return route.abort('failed');
    });

    await signIn(page); await page.goto('/play/alpha');
    const choice = page.getByRole('region', { name: 'Reaction choice' });
    await expect(choice).toContainText("You failed the Wisdom saving throw (total 9) against Mummy's Dreadful Glare, which would give you the Frightened condition. You may use Countercharm to roll that save again with Advantage");
    await expect(choice.getByRole('button', { name: 'Preview decline' })).toBeVisible();
    await choice.getByRole('button', { name: 'Preview Countercharm' }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await preview.scrollIntoViewIfNeeded(); await preview.click();
    await expect(page.getByText(options[0])).toBeVisible();
    expect(confirmations).toBe(0);

    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const savedReceipt = page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved Countercharm receipt');
    await expect(savedReceipt).toContainText('d20 rolls of 7 and 18. Kept 18 for a total of 21');
    await expect(savedReceipt).toContainText('The replacement save succeeds.');
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
