import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const jack = { label: 'Jack of All Trades (half Proficiency Bonus, rounded down)', value: 1, source_id: 'srd-5.2.1:content/bard/jack-of-all-trades' };
const athletics = { value: 1, derivation: [{ label: 'strength', value: 0, source_id: 'ability' }, jack] };
const passive = { value: 12, derivation: [{ label: 'Passive Perception base', value: 10, source_id: 'srd-5.2.1:content/rules-glossary/passive-perception' }, { label: 'wisdom', value: 1, source_id: 'ability' }, { ...jack }] };
const speed = (feet: number) => ({ value: feet, derivation: [{ label: 'Walking Speed (Human fixture)', value: 30, source_id: 'srd-5.2.1:content/species/human' }, { label: feet === 40 ? 'Fast Movement (no Heavy armor)' : 'Fast Movement withheld while wearing Heavy armor', value: feet - 30, source_id: 'srd-5.2.1:content/barbarian/fast-movement' }] });
const untrained = 'Wearing Heavy armor without training: Strength and Dexterity tests, including Initiative, need adjudication and are unavailable.';

for (const width of [1440, 390]) {
  test(`confirms a Jack of All Trades check and reconciles a lost response at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const saved = new Map<string, unknown>();
    let confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), level: 5, hp: 38, max_hp: 38, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'bard-5-jack-of-all-trades-isolated-fixture', skills: { athletics }, passive_perception: passive, capabilities: [] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: params.get('kind'), ability: 'strength', skill: params.get('skill') }, rules_version: 'srd-5.2.1', expected_revision: 'check-fixture', available: true, modifier: athletics, targets: [], options: ['ordinary'], costs: [], cost_status: 'requires-adjudication', source_ids: ['srd-5.2.1:content/d20-tests/ability-checks', jack.source_id] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => {
      const id = new URL(route.request().url()).searchParams.get('action_id')!;
      return route.fulfill({ json: saved.has(id) ? { result: saved.get(id) } : null });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      saved.set(request.action_id, { action_id: request.action_id, turn_number: 2, narrative: 'athletics check recorded: total 13.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_check', label: 'athletics check', outcome: 'unknown', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'ability-check', ability: 'strength', skill: 'athletics', mode: 'ordinary', dice: [{ sides: 20, value: 12, kept: true }], modifier: athletics, total: 13, outcome: 'unknown', source_ids: [jack.source_id] } } }] });
      return route.abort('failed');
    });
    const fitsWidth = () => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByText('Level 5 Bard fixture', { exact: false })).toBeVisible();
    await expect(page.getByText(/Character creation and advancement never produce it/)).toBeVisible();
    // A score shows no sign, and its terms name their sources.
    const score = page.locator('dl div').filter({ has: page.getByText('Passive Perception', { exact: true }) }).first();
    await expect(score.locator('summary')).toHaveText('12');
    await score.locator('summary').click();
    await expect(score).toContainText('Passive Perception base: 10');
    await expect(score).toContainText(jack.source_id);
    await expect(page.getByRole('option', { name: /Fighter level 2/ })).toHaveCount(0);
    await page.getByLabel('Character action').selectOption('skill:athletics');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByRole('status').getByText('Modifier: 1')).toBeVisible();
    await page.getByText('Inspect preview sources').click();
    await expect(page.getByRole('status')).toContainText(jack.label);
    expect(await fitsWidth()).toBe(true);
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect.poll(() => page.evaluate(() => sessionStorage.getItem('edda:prepared-action:alpha:hero'))).toBeNull();
    expect(confirmations).toBe(1);
    expect(await fitsWidth()).toBe(true);
    expect(game.actions).toEqual([]);
  });

  test(`takes off chain mail and shows Fast Movement's Speed at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let armored = true, confirmations = 0;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), level: 5, hp: 50, max_hp: 50, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, scope: 'barbarian-5-fast-movement-isolated-fixture', speed: speed(armored ? 30 : 40), untrained_armor: armored ? untrained : undefined, capabilities: [{ id: 'fast-movement', label: 'Fast Movement', playable: !armored, source_id: 'srd-5.2.1:content/barbarian/fast-movement' }] } } }));
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [{ id: 'mail', campaign_id: 'alpha', name: 'Chain Mail', description: '', item_type: 'armor', rarity: 'common', quantity: 1, equipped: armored, properties: { srd521_id: 'chain-mail' } }] }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      expect(params.get('kind')).toBe('equipment-remove');
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'equipment-remove', entry_id: 'mail' }, rules_version: 'srd-5.2.1', expected_revision: 'doff-fixture', available: true, targets: [], options: ['equipment-remove chain-mail; AC 16 to 14; 300 seconds of uninterrupted downtime.', 'Speed 30 to 40 feet.'], costs: [{ resource_id: 'campaign-seconds', amount: 300 }], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      armored = false;
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 2, narrative: 'Chain mail removed.', combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_equipment', label: 'Equipment change', outcome: 'equipment-remove', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'equipment-remove', item_id: 'mail', equipment: 'chain-mail', equipped_before: true, equipped_after: false, ac_before: 16, ac_after: 14, speed_before: 30, speed_after: 40, time_before: 28800, time_after: 29100, source_ids: [] } } }] } });
    });
    const fitsWidth = () => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(page.getByText('Level 5 Barbarian fixture', { exact: false })).toBeVisible();
    await expect(page.getByText(untrained)).toBeVisible();
    await expect(page.getByRole('option', { name: 'Start ordinary encounter (Barbarian)' })).toHaveCount(1);
    await expect(page.getByRole('option', { name: /Fighter level 2/ })).toHaveCount(0);
    const feet = page.locator('dl div').filter({ has: page.getByText('Speed in feet', { exact: true }) }).first();
    await expect(feet.locator('summary')).toHaveText('30');
    await page.getByLabel('Character action').selectOption('equipment-remove:mail');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByRole('status')).toContainText('Speed 30 to 40 feet.');
    expect(confirmations).toBe(0);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByRole('region', { name: 'Saved equipment receipt' }).first()).toContainText('Speed 30 to 40 feet.');
    await expect(feet.locator('summary')).toHaveText('40');
    await expect(page.getByText(untrained)).toHaveCount(0);
    await feet.locator('summary').click();
    await expect(feet).toContainText('Fast Movement (no Heavy armor): 10');
    expect(await fitsWidth()).toBe(true);
    expect(game.actions).toEqual([]);
  });
}
