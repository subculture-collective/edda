import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const coins = (counts: object) => ({ pp: 0, gp: 0, ep: 0, sp: 0, cp: 0, ...counts });
const options = [{ id: 'wretched', name: 'Wretched', daily_price_cp: 0 }, { id: 'modest', name: 'Modest', daily_price_cp: 100, period_price_cp: 700 }];

for (const width of [1440, 390]) for (const service of [false, true]) {
  const label = service ? 'skilled · 3 days at 500 CP each' : 'Ferry toll';
  const narrative = service ? 'Mira paid for a hireling agreement.' : 'Mira paid a GM charge.';
  const reason = service ? 'A hireling agreement was paid with named coins.' : 'A GM charge was paid with named coins.';
  test(`pays ${label}, sells an item and buys lodging at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let gold = 20;
    let charged = true;
    const previews: Record<string, string>[] = [];
    const requests: { action_id: string; intent: { kind: string; coins?: object; quantity?: number }; target_id?: string }[] = [];
    let saved: unknown = null;
    let lose = true;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 12, max_hp: 12, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, economy: {
      purse: { coins: coins({ gp: gold }), value_cp: gold * 100, count: gold, weight_pounds_numerator: gold === 20 ? 2 : 1, weight_pounds_denominator: gold === 20 ? 5 : 10 },
      ...(charged ? { charge: { id: 'charge-1', label, price_cp: 1500 } } : {}),
      offers: [{ id: 'offer-1', direction: 'buys', name: 'Longsword', price_cp: 750 }],
      lifestyle: { period_id: 'week-1', unit: 'week', days: 7, options, included_rows: ['inn-stay-modest'] },
      provisions: [{ id: 'ale', name: 'Ale (mug)', price_cp: 4 }, { id: 'inn-stay-modest', name: 'Inn Stay per Day (Modest)', price_cp: 50, inclusion: true }],
    } } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      previews.push(params);
      const intent = {
        actor_id: params.actor_id, kind: params.kind, entry_id: params.entry_id,
        ...(params.quantity ? { quantity: Number(params.quantity) } : {}),
        ...(params.paid ? { coins: { paid: coins({ gp: 15 }), change: coins({}), received: coins({}) } } : {}),
        ...(params.received ? { coins: { paid: coins({}), change: coins({}), received: coins({ gp: 7, sp: 5 }) } } : {}),
      };
      const base = { intent, rules_version: 'srd-5.2.1', expected_revision: 'economy-v1:fixture', targets: [], costs: [], cost_status: 'coins', source_ids: ['coins'] };
      if (params.kind === 'coin-payment' && !params.paid) return route.fulfill({ json: { ...base, expected_revision: '', available: false, reason: 'Name the exact coins to hand over.', options: [`GM charge "${label}": 15 GP.`, 'You hold 20 GP.'] } });
      if (params.kind === 'trade-sell') return route.fulfill({ json: { ...base, available: true, options: ['Sell one Longsword for half its listed price: 7 GP, 5 SP.'], targets: [{ id: 'sword', label: 'Longsword' }, { id: 'worn', label: 'Worn sword', unavailable_reason: 'Unequip it before selling it.' }] } });
      return route.fulfill({ json: { ...base, available: true, options: [params.kind === 'coin-payment' ? 'Hand over 15 GP; change returned: no coins. You will then hold 5 GP.' : 'The GM marked one purchase as included in your lifestyle; it charges nothing.'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      requests.push(request);
      gold = 5; charged = false;
      saved = { action_id: request.action_id, turn_number: 3, combat_active: false, state_changes: [], narrative, resolution_events: [{ type: 'srd_coins', label: 'Coins', outcome: reason, details: { receipt: { rules_version: 'srd-5.2.1', kind: 'coin-payment', reason, source_ids: ['coins'] } } }] };
      if (lose) { lose = false; return route.abort('failed'); }
      return route.fulfill({ json: saved });
    });
    const panel = page.getByRole('tabpanel', { name: 'Character', exact: true });
    const actions = page.getByLabel('Character action');
    const previewAction = () => page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    const box = (name: string) => page.getByRole('textbox', { name, exact: true });
    const fits = async () => expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const section = page.getByLabel('Coins', { exact: true });
    await expect(section).toContainText('20 GP · worth 20 GP · 20 coins, 2/5 lb.');
    await expect(section).toContainText(`GM charge “${label}”: 15 GP.`);
    await expect(section).toContainText('The GM marked one Inn Stay per Day (Modest) as included.');

    // Without coins the server explains what to name and shows the price.
    await actions.selectOption('coin-payment:charge-1');
    await fits();
    await previewAction();
    await expect(page.getByText('Name the exact coins to hand over.')).toBeVisible();
    await expect(page.getByText(`GM charge "${label}": 15 GP.`, { exact: false })).toBeVisible();
    await expect(confirm).toHaveCount(0);
    await box('Coins you hand over: GP').fill('1.5');
    await expect(page.getByRole('alert')).toContainText('whole numbers');
    await expect(page.getByRole('button', { name: 'Preview action', exact: true })).toBeDisabled();
    await box('Coins you hand over: GP').fill('15');
    await previewAction();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'coin-payment', entry_id: 'charge-1', paid: '15gp' });
    await expect(page.getByText('You will then hold 5 GP.', { exact: false })).toBeVisible();
    // Editing the coins discards the preview.
    await box('Change returned to you: SP').fill('1');
    await expect(confirm).toHaveCount(0);
    await box('Change returned to you: SP').fill('');
    await previewAction();
    expect(requests).toEqual([]); expect(game.actions).toEqual([]);
    await confirm.click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    expect(Object.keys(requests[0]).sort()).toEqual(['action_id', 'expected_revision', 'intent']);
    expect(requests[0].intent.coins).toEqual({ paid: coins({ gp: 15 }), change: coins({}), received: coins({}) });
    await fits();
    // The reload recovers the saved receipt without paying again.
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(panel.getByText('Action saved.')).toBeVisible();
    await expect(panel.getByText(narrative)).toBeVisible();
    await expect(panel.getByLabel('Saved coin receipt')).toContainText(reason);
    await expect(section).toContainText('5 GP · worth 5 GP');
    await expect(actions.locator('optgroup[label="GM charge"]')).toHaveCount(0);
    expect(requests).toHaveLength(1);

    // A sale names the coins received and one eligible item.
    await actions.selectOption('trade-sell:offer-1');
    await expect(box('Coins you hand over: GP')).toHaveCount(0);
    await box('Coins you receive: GP').fill('7');
    await box('Coins you receive: SP').fill('5');
    await previewAction();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'trade-sell', entry_id: 'offer-1', received: '7gp,5sp' });
    await expect(confirm).toBeDisabled();
    const item = page.getByRole('combobox', { name: /^Item to sell/ });
    await expect(item.locator('option[value="worn"]')).toBeDisabled();
    await item.selectOption('sword');
    await fits();
    await confirm.click();
    await expect.poll(() => requests.length).toBe(2);
    expect(requests[1]).toMatchObject({ target_id: 'sword', intent: { kind: 'trade-sell' } });

    // An included inn stay needs no coins; the quantity is a whole number.
    await actions.selectOption('provision-buy:inn-stay-modest');
    await page.getByRole('textbox', { name: 'Quantity', exact: true }).fill('0');
    await expect(page.getByRole('button', { name: 'Preview action', exact: true })).toBeDisabled();
    await page.getByRole('textbox', { name: 'Quantity', exact: true }).fill('1');
    await previewAction();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'provision-buy', entry_id: 'inn-stay-modest', quantity: '1' });
    await expect(page.getByText('it charges nothing.', { exact: false })).toBeVisible();
    await fits();
  });
}
