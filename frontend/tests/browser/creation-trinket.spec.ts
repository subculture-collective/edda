import { test, expect, signIn } from './fixtures';
import { campaign } from '../fixtures/data';

const can = 'A metal can that has no opening but sounds as if it is filled with liquid, sand, spiders, or broken glass (your choice)';
const receipt = { rules_version: 'srd-5.2.1', die: 47, printed: '47', id: 'srd-5.2.1:content/trinkets/47', description: can, size: 'Tiny', choices: ['liquid', 'sand', 'spiders', 'broken glass'], source_ids: ['srd-5.2.1:content/character/trinkets'] };
const roll = { roll_id: 'saved-roll', expected_revision: 'trinket-roll-fixture', receipt };

async function reachConfirmation(page: import('@playwright/test').Page, rules: RegExp) {
  await page.goto('/new');
  await page.getByRole('button', { name: /Campaign interview/ }).click();
  await page.getByRole('button', { name: 'Continue', exact: true }).click();
  await page.getByLabel('Your campaign notes').fill('A hopeful frontier');
  await page.getByRole('button', { name: 'Send reply' }).click();
  await page.getByRole('button', { name: rules }).click();
  await page.getByRole('button', { name: 'Continue', exact: true }).click();
  await page.getByRole('button', { name: /Guided character build/ }).click();
  await page.getByRole('button', { name: 'Continue', exact: true }).click();
  await page.getByLabel('Character name').fill('Mira');
  await page.getByLabel('Race', { exact: true }).selectOption('Human');
  await page.getByLabel('Class', { exact: true }).selectOption('Fighter');
  await page.getByLabel('Background', { exact: true }).selectOption('Soldier');
  await page.getByLabel('Alignment', { exact: true }).selectOption('Lawful Good');
  await page.getByRole('button', { name: 'Continue to confirmation' }).click();
}

for (const width of [1440, 390]) {
  test(`rolls the creation trinket once, survives a lost response and reload, and takes it at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 1000 });
    let saved = false;
    const rolls: { request_id: string; expected_revision: string }[] = [];
    const builds: Record<string, unknown>[] = [];
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'combat-end-turn' }, rules_version: 'srd-5.2.1', expected_revision: 'creation-fixture', available: false, reason: 'No supported encounter is active.', targets: [], options: [], costs: [], cost_status: 'fixture-only', source_ids: [] } }));
    await page.route('**/api/v1/campaigns/start/trinket', route => {
      if (route.request().method() === 'GET') {
        return route.fulfill({ json: { rules_version: 'srd-5.2.1', can_roll: !saved, expected_revision: 'trinket-offer-fixture', source_ids: [], ...(saved ? { reason: 'Your roll is saved. It can’t be rolled again.', roll } : {}) } });
      }
      rolls.push(route.request().postDataJSON());
      // The first response is lost before the server saves anything.
      if (rolls.length === 1) return route.abort('failed');
      saved = true;
      return route.fulfill({ json: roll });
    });
    await page.route('**/api/v1/campaigns/start/world', route => {
      builds.push(route.request().postDataJSON());
      if (builds.length === 1) return route.fulfill({ status: 409, json: { error: 'the trinket roll changed; reload it and confirm again' } });
      return route.fulfill({ json: { campaign: { ...campaign(), rules_version: 'srd-5.2.1', rules_mode: 'crunch' }, opening_scene: { narrative: 'A lantern lights the road.', choices: [] } } });
    });
    const fitsWidth = () => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth);
    await signIn(page);
    await reachConfirmation(page, /Supported SRD slice/);

    const trinket = page.getByRole('region', { name: 'Creation trinket' });
    await trinket.getByRole('button', { name: 'Roll for a trinket' }).click();
    await expect(trinket.getByRole('group', { name: 'Confirm trinket roll' })).toContainText('can’t be rolled again');
    // Cancelling rolls nothing.
    await trinket.getByRole('button', { name: 'Cancel' }).click();
    expect(rolls).toEqual([]);
    await trinket.getByRole('button', { name: 'Roll for a trinket' }).click();
    await trinket.getByRole('button', { name: 'Confirm roll' }).press('Enter');
    await expect(trinket.getByRole('alert')).toContainText('Retry');
    await trinket.getByRole('button', { name: 'Retry the same roll' }).click();
    await expect(trinket.getByRole('status')).toContainText(`Rolled 47: ${can}`);
    expect(rolls).toHaveLength(2);
    expect(rolls[1]).toEqual(rolls[0]);
    await expect(trinket.getByRole('button', { name: /Roll for a trinket/ })).toHaveCount(0);

    // Row 47 needs the player's choice before the adventure can begin.
    const begin = page.getByRole('button', { name: 'Begin adventure' });
    await expect(begin).toBeDisabled();
    await trinket.getByLabel('The can sounds as if it is filled with').selectOption('spiders');
    await expect(begin).toBeEnabled();
    expect(await fitsWidth()).toBe(true);

    // A reload reads the saved die again; nothing is rerolled.
    await page.reload();
    await reachConfirmation(page, /Supported SRD slice/);
    await expect(trinket.getByRole('status')).toContainText('Rolled 47');
    await trinket.getByLabel('The can sounds as if it is filled with').selectOption('sand');
    // Leaving it sends no trinket and needs no choice.
    await trinket.getByRole('checkbox', { name: 'Give this trinket to this character' }).uncheck();
    await expect(begin).toBeEnabled();
    await begin.click();
    await expect(page.getByText(/the trinket roll changed/)).toBeVisible();
    expect(builds[0].trinket).toBeUndefined();
    await trinket.getByLabel('The can sounds as if it is filled with').selectOption('spiders');
    await begin.click();
    await expect(page).toHaveURL(/play\/alpha$/);
    expect(builds[1].trinket).toEqual({ roll_id: 'saved-roll', expected_revision: 'trinket-roll-fixture', choice: 'spiders' });
    expect(rolls).toHaveLength(2);
    expect(game.actions).toEqual([]);
  });

  test(`shows the saved trinket receipt in the history at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    await page.route('**/api/v1/campaigns/alpha/history', route => route.fulfill({ json: { entries: [{ turn_number: 1, player_input: '[scene_generation]', input_type: 'narrative', llm_response: 'A lantern lights the road.', created_at: '2026-11-28T12:00:00Z', resolution_events: [{ type: 'srd_trinket', label: 'Creation trinket', outcome: can, details: { receipt: { ...receipt, choice: 'spiders' } } }] }] } }));
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByText('Turn details').click();
    const saved = page.getByRole('region', { name: 'Saved trinket receipt' });
    await expect(saved).toContainText('Tiny trinket, roll 47');
    await expect(saved).toContainText('It sounds as if it is filled with spiders.');
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

test('offers no trinket without the SRD rules', async ({ page, game }) => {
  await signIn(page);
  await reachConfirmation(page, /Pure storytelling/);
  await expect(page.getByRole('button', { name: 'Begin adventure' })).toBeEnabled();
  await expect(page.getByRole('region', { name: 'Creation trinket' })).toHaveCount(0);
  expect(game.requests.filter(request => request.includes('trinket'))).toEqual([]);
});
