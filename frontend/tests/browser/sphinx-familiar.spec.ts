import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
import type { Encounter } from '../../src/api/types';
import { expectDocumentFits } from './layout';

const sheet = { ...fixture.sheet, capabilities: [...fixture.sheet.capabilities, { id: 'pact-of-the-chain', label: 'Pact of the Chain', playable: true, source_id: 'srd-5.2.1:content/warlock/invocations/pact-of-the-chain' }] };

for (const width of [1440, 390]) {
  test(`Burst of Ingenuity is chosen before the roll at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const previews: URLSearchParams[] = [];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), rules_version: 'srd-5.2.1', sheet } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      previews.push(new URL(route.request().url()).searchParams);
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'saving-throw', ability: 'wisdom', entry_id: 'burst-of-ingenuity' }, rules_version: 'srd-5.2.1', expected_revision: 'burst-v1:x', available: false, reason: 'Burst of Ingenuity needs your living Sphinx of Wonder familiar within 30 feet.', targets: [], options: [], costs: [], source_ids: [] } });
    });
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await page.getByLabel('Character action').selectOption('saving-throw:wisdom');
    await page.getByLabel(/Add Burst of Ingenuity/).check();
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText('Burst of Ingenuity needs your')).toBeVisible();
    expect(previews.at(-1)?.get('entry_id')).toBe('burst-of-ingenuity');
    expect(previews.at(-1)?.get('ability')).toBe('wisdom');
    await page.getByLabel('Character action').selectOption('skill:arcana');
    await expect(page.getByLabel(/Add Burst of Ingenuity/)).not.toBeChecked();
    await expectDocumentFits(page);
    expect(game.actions).toEqual([]);
  });

  test(`a familiar's waiting hit offers Resistance at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const attack = { weapon: 'Scimitar', outcome: 'hit', die: 15, total: 18, damage: 4, damage_type: 'slashing', target: 'Sphinx of Wonder' };
    const encounter = { id: 'encounter', status: 'active', round: 1, turn: 1, actors: [{ id: 'hero', name: 'Mira', player: true, hp: 11, max_hp: 12, initiative: 20, initiative_die: 19 }, { id: 'foe', name: 'Bandit', player: false, hp: 20, max_hp: 20, initiative: 19, initiative_die: 19 }], budget: { action: true, bonus_action: true, movement: 30 }, space: { distance_feet: 30, line_of_sight: true, cover: 'none', revision: 'scene' }, reaction: { available: true, pending: { id: 'trigger', target_id: 'foe', weapon_id: '00000000-0000-0000-0000-000000000000', space_revision: 'scene', familiar_ward: { attack, index: 1, ally: 'sphinx' } } } } as unknown as Encounter;
    await page.route('**/campaigns/alpha', route => route.fulfill({ json: { ...campaign(), rules_version: 'srd-5.2.1', rules_mode: 'crunch' } }));
    await page.route('**/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), id: 'hero', rules_version: 'srd-5.2.1', sheet } }));
    await page.route('**/campaigns/alpha/character/action-preview?**', route => route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'combat-familiar-ward' }, rules_version: 'srd-5.2.1', expected_revision: 'ward', available: true, encounter, targets: [], options: ['Resistance halves the waiting damage.'], costs: [{ resource_id: 'reaction', amount: 1 }], cost_status: 'encounter', source_ids: [] } }));
    await page.route('**/campaigns/alpha/action?**', route => route.fulfill({ json: null }));
    await signIn(page); await page.goto('/play/alpha');
    const choice = page.getByRole('region', { name: 'Reaction choice' });
    await expect(choice).toContainText('You may give your familiar Resistance');
    await page.getByRole('button', { name: 'Preview Resistance for your familiar' }).click();
    const preview = page.getByRole('button', { name: 'Preview action', exact: true });
    await preview.scrollIntoViewIfNeeded(); await preview.click();
    await expect(page.getByText(/reaction: 1/)).toBeVisible();
    await expectDocumentFits(page);
    expect(game.actions).toEqual([]);
  });
}
