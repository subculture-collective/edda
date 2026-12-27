import { expect, signIn, test } from './fixtures';
import { campaign, srdCharacter, timestamp } from '../fixtures/data';
import type { AskedCheck, SheetEconomy, StagedFight } from '../../src/api/types';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
import type { Page } from '@playwright/test';

const climb: AskedCheck = { kind: 'ability-check', ability: 'strength', skill: 'athletics', label: 'Strength (Athletics) check', reason: 'Climb the wet wall before the watch turns', circumstances: ['Advantage: a friend’s steady hands on the rope', 'You use: Rope'], status: 'waiting' };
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
          ? turn('Your fingers find the first wet stones.', 3, [{ type: 'request_check', label: climb.label, outcome: 'waiting', details: { reason: climb.reason, circumstances: climb.circumstances } }])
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
    await expect(card).toContainText('Advantage: a friend’s steady hands on the rope. You use: Rope.');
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
    await expect(card).not.toContainText('Advantage');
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
    const wolves: StagedFight = { foes: [{ id: 'wolf-1', name: 'Reed Wolf' }, { id: 'wolf-2', name: 'Reed Wolf 2' }], allies: [{ id: 'guide', name: 'Mara' }], distance_feet: 30, light: 'dim', ...(viewport.width === 390 && { underwater: 'calm' as const }) };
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
    await expect(card).toContainText(`30 feet away, in dim light${viewport.width === 390 ? ', underwater' : ''}. Beside you: Mara.`);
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

const coins = (counts: object) => ({ pp: 0, gp: 0, ep: 0, sp: 0, cp: 0, ...counts });
const purse = { coins: coins({ gp: 10 }), value_cp: 1000, count: 10, weight_pounds_numerator: 1, weight_pounds_denominator: 5 };

for (const viewport of [{ width: 1440, height: 900 }, { width: 390, height: 844 }]) {
  test(`a story turn names a price and opens a shop at ${viewport.width}px`, async ({ page, game }) => {
    void game;
    await page.setViewportSize(viewport);
    let economy: SheetEconomy = { purse };
    let narrative = 'Mira paid 5 SP: the ferry crossing.';
    const intents: string[] = [];
    const confirmed: { intent: object }[] = [];
    await openStory(page, () => undefined);
    await page.route('**/api/v1/campaigns/alpha/character', route => {
      const character = srdCharacter();
      return route.fulfill({ json: { ...character, sheet: { ...fixture.sheet, economy } } });
    });
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = new URL(route.request().url()).searchParams;
      if (params.get('kind') === 'combat-end-turn') return route.fulfill({ json: { intent: { actor_id: 'hero', kind: 'combat-end-turn' }, rules_version: 'srd-5.2.1', available: false, targets: [], options: [], costs: [], cost_status: 'encounter', source_ids: [] } });
      intents.push(params.toString());
      return route.fulfill({ json: { intent: { actor_id: 'hero', kind: params.get('kind'), entry_id: params.get('entry_id'), coins: { paid: coins({ gp: 1 }), change: coins({ sp: 5 }), received: coins({}) } }, rules_version: 'srd-5.2.1', expected_revision: 'coins-v1', available: true, targets: [], options: ['Hand over 1 GP; change returned: 5 SP. You will then hold 9 GP, 5 SP.'], costs: [], cost_status: 'coins', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      confirmed.push(route.request().postDataJSON());
      economy = { ...economy, charge: undefined };
      return route.fulfill({ json: turn(narrative, 4) });
    });
    await page.routeWebSocket(/\/api\/v1\/campaigns\/alpha\/ws(\?|$)/, socket => {
      let said = 0;
      socket.onMessage(() => {
        const first = said++ === 0;
        economy = first
          ? { purse, charge: { id: 'crossing', label: 'the ferry crossing', price_cp: 50, story: true } }
          : { purse, offers: [
            { id: 'rope', direction: 'sells', name: 'Rope', price_cp: 100, story: true },
            { id: 'torch', direction: 'sells', name: 'Torch', price_cp: 1, story: true },
            { id: 'dagger', direction: 'sells', name: 'Dagger', price_cp: 200 },
            { id: 'sword', direction: 'buys', name: 'Longsword', price_cp: 750, story: true },
          ] };
        socket.send(JSON.stringify({ type: 'result', timestamp, payload: first
          ? turn('"Five silver," says the ferryman.', 3, [{ type: 'ask_payment', label: 'Asked to pay', outcome: '5 SP', details: { reason: 'the ferry crossing' } }])
          : turn('Ropes and torches crowd the shelves.', 5, [
            { type: 'offer_goods', label: 'For sale here', outcome: 'Rope, Torch', details: { buys: 1 } },
            { type: 'give_item', label: 'Received', outcome: 'Sealed letter', details: { reason: 'Pressed into your hand' } },
            { type: 'take_item', label: 'Gave up', outcome: 'Torch × 2', details: { reason: 'Left with the ferryman' } },
            { type: 'spring_ward', label: 'Spell took effect', outcome: 'Glyph of Warding', details: { reason: 'The lid opens', results: ['Bram fails the Dexterity save and takes 9 Fire damage (73 Hit Points left).'] } },
            { type: 'place_object', label: 'In the scene', outcome: 'Glass Bottle, 20 feet away; Lamp, gone', details: {} },
          ]) }));
      });
    });
    await signIn(page); await page.goto('/play/alpha');
    const input = page.getByLabel('Your move');
    await expect(input).toBeEnabled();
    await input.fill('What does the crossing cost?'); await input.press('Enter');
    const price = page.getByRole('region', { name: 'A price to pay' });
    await expect(price).toContainText('A price to pay: 5 SP');
    await expect(price).toContainText('the ferry crossing');
    const fits = async () => expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth && document.documentElement.scrollHeight <= innerHeight)).toBe(true);
    await fits();
    await test.info().attach(`asked-payment-${viewport.width}`, { body: await page.screenshot(), contentType: 'image/png' });
    await price.getByRole('button', { name: 'Pay 5 SP', exact: true }).click();
    const actions = page.getByLabel('Character action');
    await expect(actions).toHaveValue('coin-payment:crossing');
    await expect(page.getByText('Hand over 1 GP; change returned: 5 SP.', { exact: false })).toBeVisible();
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByLabel('Saved action result')).toContainText(narrative);
    expect(confirmed[0].intent).toMatchObject({ kind: 'coin-payment', entry_id: 'crossing', coins: { paid: coins({ gp: 1 }), change: coins({ sp: 5 }) } });
    await page.getByRole('button', { name: 'Close details', exact: true }).click();
    await expect(price).toHaveCount(0);

    await input.fill('What do you sell?'); await input.press('Enter');
    const shop = page.getByRole('region', { name: 'Goods to trade' });
    await expect(shop).toContainText('For sale: Rope, Torch. They buy: Longsword.');
    const last = page.locator('.narrative-entry').last();
    await expect(last.getByText('Received: Sealed letter · Pressed into your hand')).toBeVisible();
    await expect(last.getByText('Gave up: Torch × 2 · Left with the ferryman')).toBeVisible();
    await expect(last.getByText('Spell took effect: Glyph of Warding · The lid opens · Bram fails the Dexterity save and takes 9 Fire damage (73 Hit Points left).')).toBeVisible();
    await expect(last.getByText('In the scene: Glass Bottle, 20 feet away; Lamp, gone')).toBeVisible();
    await last.getByText('Turn details').click();
    await expect(last.getByText('For sale here: Rope, Torch · they buy from you')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Send action', exact: true })).toBeInViewport({ ratio: 1 });
    await shop.getByRole('button', { name: 'Show goods', exact: true }).click();
    await expect(shop.getByRole('listitem')).toHaveText(['Buy Rope · 1 GPBuy', 'Buy Torch · 1 CPBuy', 'Sell Longsword · 7 GP, 5 SPSell']);
    await fits();
    await test.info().attach(`goods-${viewport.width}`, { body: await page.screenshot(), contentType: 'image/png' });
    narrative = 'Mira bought Rope.';
    await shop.getByRole('button', { name: 'Buy Rope', exact: true }).click();
    await expect(actions).toHaveValue('trade-buy:rope');
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    await expect(page.getByLabel('Saved action result')).toContainText(narrative);

    // The sheet's own list prepares a trade in the action menu.
    await page.getByLabel('Coins', { exact: true }).getByRole('button', { name: 'Buy Dagger', exact: true }).click();
    await expect(actions).toHaveValue('trade-buy:dagger');
    await expect(page.getByRole('button', { name: 'Confirm action', exact: true })).toBeInViewport();
    await test.info().attach(`sheet-trade-${viewport.width}`, { body: await page.screenshot(), contentType: 'image/png' });
    expect(intents).toEqual(['actor_id=hero&kind=coin-payment&entry_id=crossing', 'actor_id=hero&kind=trade-buy&entry_id=rope', 'actor_id=hero&kind=trade-buy&entry_id=dagger']);
  });
}
