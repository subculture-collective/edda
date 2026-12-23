import { expect, signIn, test } from './fixtures';
import { campaign, srdCharacter, timestamp } from '../fixtures/data';
import type { AskedCheck, StagedFight } from '../../src/api/types';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
import type { Page } from '@playwright/test';

const climb: AskedCheck = { kind: 'ability-check', ability: 'strength', skill: 'athletics', label: 'Strength (Athletics) check', reason: 'Climb the wet wall before the watch turns', status: 'waiting' };
const turn = (narrative: string, turnNumber: number, events: unknown[] = []) => ({ narrative, turn_number: turnNumber, state_changes: [], resolution_events: events, combat_active: false, choices: [] });

async function openStory(page: Page, asked: () => AskedCheck | undefined) {
  await page.route('**/api/v1/campaigns/alpha', route => route.fulfill({ json: { ...campaign(), rules_mode: 'crunch', rules_version: 'srd-5.2.1' } }));
  await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...srdCharacter(), asked_check: asked() } }));
  await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
}

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test(`a story turn asks for a roll and takes its outcome up at ${viewport.width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize(viewport);
    let asked: AskedCheck | undefined;
    const said: string[] = [], intents: string[] = [];
    await openStory(page, () => asked);
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      if (params.get('kind') === 'combat-end-turn') return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'combat-end-turn' }, rules_version: 'srd-5.2.1', available: false, targets: [], options: [], costs: [], cost_status: 'encounter', source_ids: [] } });
      intents.push(params.toString());
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'ability-check', skill: 'athletics', ability: 'strength' }, rules_version: 'srd-5.2.1', expected_revision: 'climb-v1', available: true, modifier: fixture.sheet.skills.athletics, targets: [], options: ['ordinary'], costs: [], cost_status: 'requires-adjudication', source_ids: ['srd-5.2.1:content/d20-tests/ability-checks'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      asked = { ...climb, status: 'success', total: 17 };
      return route.fulfill({ json: turn('Strength (Athletics) check recorded: total 17. This is the roll the story asked for. Continue the story to find out what happens.', 4) });
    });
    await page.routeWebSocket(/\/api\/v1\/campaigns\/alpha\/ws(\?|$)/, socket => {
      socket.onMessage(raw => {
        const { input } = JSON.parse(String(raw)).payload;
        said.push(input);
        asked = said.length === 1 ? climb : undefined;
        socket.send(JSON.stringify({ type: 'result', timestamp, payload: said.length === 1
          ? turn('Your fingers find the first wet stones.', 3, [{ type: 'request_check', label: climb.label, outcome: 'waiting', details: { reason: climb.reason } }])
          : turn('You swing over the parapet as the lantern turns away.', 5, [{ type: 'asked_check', label: climb.label, outcome: 'success', details: { total: 17 } }]) }));
      });
    });
    await signIn(page); await page.goto('/play/alpha');
    const input = page.getByLabel('Your move');
    await expect(input).toBeEnabled();
    await input.fill('I climb the wall'); await input.press('Enter');
    await expect(page.getByText('Your fingers find the first wet stones.')).toBeVisible();
    const card = page.getByRole('region', { name: 'Check for the story' });
    await expect(card).toContainText('Strength (Athletics) check');
    await expect(card).toContainText('Climb the wet wall before the watch turns');
    const roll = card.getByRole('button', { name: 'Roll for it', exact: true });
    await expect(roll).toBeInViewport({ ratio: 1 });
    await expect(page.getByRole('button', { name: 'Send action', exact: true })).toBeInViewport({ ratio: 1 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth && document.documentElement.scrollHeight <= innerHeight)).toBe(true);
    await test.info().attach(`asked-check-${viewport.width}`, { body: await page.screenshot(), contentType: 'image/png' });
    await roll.click();
    await expect(page.getByRole('tabpanel', { name: 'Character', exact: true })).toBeFocused();
    expect(intents).toEqual(['actor_id=hero&kind=ability-check&ability=strength&skill=athletics']);
    expect(said).toEqual(['I climb the wall']);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByLabel('Saved action result')).toContainText('This is the roll the story asked for.');
    await page.getByRole('button', { name: 'Close details', exact: true }).click();
    await expect(card).toContainText('Strength (Athletics) check: success, total 17');
    await card.getByRole('button', { name: 'Continue', exact: true }).click();
    await expect(page.getByText('You swing over the parapet as the lantern turns away.')).toBeVisible();
    await expect(card).toHaveCount(0);
    expect(said).toEqual(['I climb the wall', 'Continue the story.']);
    const last = page.locator('.narrative-entry').last();
    await last.getByText('Turn details').click();
    await expect(last).toContainText('Strength (Athletics) check: success · total 17');
  });
}

test('the asked saving throw is rolled on the character, and a refused story turn says why', async ({ page, game }) => {
  void game;
  let confirmed: unknown;
  await openStory(page, () => ({ kind: 'saving-throw', ability: 'dexterity', label: 'Dexterity saving throw', reason: 'Dodge the falling beam', status: 'waiting' }));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
    const params = new URL(route.request().url()).searchParams;
    if (params.get('kind') === 'combat-end-turn') return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'combat-end-turn' }, rules_version: 'srd-5.2.1', available: false, targets: [], options: [], costs: [], cost_status: 'encounter', source_ids: [] } });
    return route.fulfill({ json: { intent: { actor_id: 'hero', kind: params.get('kind'), ability: params.get('ability') }, rules_version: 'srd-5.2.1', expected_revision: 'beam-v1', available: true, modifier: fixture.sheet.saves.dexterity, targets: [], options: ['ordinary'], costs: [], cost_status: 'requires-adjudication', source_ids: [] } });
  });
  await page.route('**/api/v1/campaigns/alpha/action/confirm', route => { confirmed = route.request().postDataJSON(); return route.fulfill({ json: turn('Dexterity saving throw recorded: total 9.', 4) }); });
  await page.routeWebSocket(/\/api\/v1\/campaigns\/alpha\/ws(\?|$)/, socket => {
    socket.onMessage(() => socket.send(JSON.stringify({ type: 'error', timestamp, payload: { error: 'Finish the fight on the character sheet before the story continues.' } })));
  });
  await signIn(page); await page.goto('/play/alpha');
  const input = page.getByLabel('Your move');
  await expect(input).toBeEnabled();
  await input.fill('I run for the door'); await input.press('Enter');
  await expect(page.locator('.game-composer-feedback').getByText('Finish the fight on the character sheet before the story continues.')).toBeVisible();
  await page.getByRole('button', { name: 'Roll for it', exact: true }).click();
  await expect(page.getByLabel('Character action')).toHaveValue('saving-throw:dexterity');
  await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
  await expect(page.getByLabel('Saved action result')).toBeVisible();
  expect(confirmed).toMatchObject({ target_id: 'hero', intent: { kind: 'saving-throw', ability: 'dexterity' } });
});

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test(`a story turn brings a fight that starts on the sheet at ${viewport.width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize(viewport);
    const wolves: StagedFight = { foes: [{ id: 'wolf-1', name: 'Reed Wolf' }, { id: 'wolf-2', name: 'Reed Wolf 2' }], distance_feet: 30, light: 'dim' };
    let staged: StagedFight | undefined;
    let confirmed: unknown;
    const intents: string[] = [];
    await openStory(page, () => undefined);
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...srdCharacter(), staged_fight: staged } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      if (params.get('kind') === 'combat-end-turn') return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'combat-end-turn' }, rules_version: 'srd-5.2.1', available: false, targets: [], options: [], costs: [], cost_status: 'encounter', source_ids: [] } });
      intents.push(params.toString());
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'combat-start', entry_id: 'sword' }, rules_version: 'srd-5.2.1', expected_revision: 'wolves-v1', available: true, targets: [{ id: 'dummy', label: 'Practice foe' }, { id: 'wolf-1', label: 'Reed Wolf' }, { id: 'wolf-2', label: 'Reed Wolf 2' }], options: ['Confirm to roll initiative.'], costs: [], cost_status: 'encounter', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      confirmed = route.request().postDataJSON();
      staged = undefined;
      return route.fulfill({ json: turn('Initiative is rolled.', 4) });
    });
    await page.routeWebSocket(/\/api\/v1\/campaigns\/alpha\/ws(\?|$)/, socket => {
      socket.onMessage(() => {
        staged = wolves;
        socket.send(JSON.stringify({ type: 'result', timestamp, payload: turn('Two grey shapes rise from the reeds.', 3, [
          { type: 'stage_fight', label: 'A fight is at hand', outcome: 'Reed Wolf, Reed Wolf 2', details: {} },
          { type: 'award_experience', label: 'Experience', outcome: '75 XP', details: { quest: 'Find the ferryman', level_ready: true } },
          { type: 'give_coins', label: 'Coins', outcome: '5 GP', details: { reason: 'The ferryman\'s thanks' } },
        ]) }));
      });
    });
    await signIn(page); await page.goto('/play/alpha');
    const input = page.getByLabel('Your move');
    await expect(input).toBeEnabled();
    await input.fill('I step onto the bridge'); await input.press('Enter');
    const card = page.getByRole('region', { name: 'A fight is at hand' });
    await expect(card).toContainText('A fight is at hand: Reed Wolf, Reed Wolf 2');
    await expect(card).toContainText('30 feet away, in dim light.');
    const last = page.locator('.narrative-entry').last();
    await expect(last.getByText('Experience: 75 XP · Find the ferryman · enough for the next level')).toBeVisible();
    await expect(last.getByText('Coins: 5 GP · The ferryman\'s thanks')).toBeVisible();
    await expect(last.getByText('A fight is at hand: Reed Wolf, Reed Wolf 2')).toBeHidden();
    const start = card.getByRole('button', { name: 'Roll Initiative', exact: true });
    await expect(start).toBeInViewport({ ratio: 1 });
    await expect(page.getByRole('button', { name: 'Send action', exact: true })).toBeInViewport({ ratio: 1 });
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth && document.documentElement.scrollHeight <= innerHeight)).toBe(true);
    await test.info().attach(`staged-fight-${viewport.width}`, { body: await page.screenshot(), contentType: 'image/png' });
    await start.click();
    const target = page.getByLabel('Attack target');
    await expect(target).toHaveValue('wolf-1');
    await expect(target.locator('option')).toHaveText(['Choose a known target', 'Reed Wolf', 'Reed Wolf 2']);
    expect(intents).toEqual(['actor_id=hero&kind=combat-start']);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByLabel('Saved action result')).toContainText('Initiative is rolled.');
    expect(confirmed).toMatchObject({ target_id: 'wolf-1', expected_revision: 'wolves-v1', intent: { kind: 'combat-start', entry_id: 'sword' } });
    await page.getByRole('button', { name: 'Close details', exact: true }).click();
    await expect(card).toHaveCount(0);
  });
}
