import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const coins = (counts: object) => ({ pp: 0, gp: 0, ep: 0, sp: 0, cp: 0, ...counts });

for (const width of [1440, 390]) {
  test(`loads a mule, hitches a wagon and repairs a ship at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let loaded = false;
    let hp = 285;
    const previews: Record<string, string>[] = [];
    const requests: { action_id: string; intent: { kind: string; load?: object; quantity?: number; coins?: object } }[] = [];
    let saved: unknown = null;
    let lose = true;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 12, max_hp: 12, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet,
      economy: { purse: { coins: coins({ gp: 400 }), value_cp: 40000, count: 400, weight_pounds_numerator: 8, weight_pounds_denominator: 1 } },
      transports: {
        animals: [
          { id: 'mule', name: 'Brownie', row: 'Mule', capacity: '420 lb.', animals: [], cargo: loaded ? [{ item_id: 'pouches', name: 'Pouches', quantity: 420, weight: '420 lb.' }] : [], ...(loaded ? { total: '420 lb.', limit: '420 lb.' } : {}) },
          { id: 'draft', name: 'Duke', row: 'Horse, Draft', capacity: '540 lb.', animals: [], cargo: [] },
        ],
        vehicles: [{ id: 'wagon', name: 'Big wagon', row: 'Wagon', weight: '400 lb.', animals: [], cargo: [] }],
        vessels: [{ id: 'ship', name: 'Sea Wife', row: 'Sailing Ship', hit_points: hp, hit_points_maximum: 300, damage_threshold: 15, berth: 'berthed-abundant' }],
        gear: [
          { item_id: 'pouches', name: 'Pouches', quantity: 420, weight: '420 lb.', ...(loaded ? { loaded_on: 'mule' } : {}) },
          { item_id: 'idol', name: 'A very long secret idol of uncertain and unlisted weight', quantity: 1, unavailable: 'Its weight is unknown: no catalogue row gives this record an exact weight.' },
        ],
      },
    } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      previews.push(params);
      const list = (value?: string) => value ? value.split(',') : [];
      const intent = {
        actor_id: params.actor_id, kind: params.kind, entry_id: params.entry_id,
        ...(params.quantity ? { quantity: Number(params.quantity) } : {}),
        ...('items' in params ? { load: { items: list(params.items), animals: list(params.animals) } } : {}),
        ...(params.paid ? { coins: { paid: coins({ gp: 150 }), change: coins({}), received: coins({}) } } : {}),
      };
      const base = { intent, rules_version: 'srd-5.2.1', expected_revision: 'load-v1:fixture', targets: [], costs: [], source_ids: ['mounts'] };
      if (params.kind === 'vehicle-hitch') return route.fulfill({ json: { ...base, expected_revision: '', cost_status: 'none', available: false, reason: 'Cannot hitch: 2800 lb. exceeds the pull limit.', options: ['The team pulls 2800 lb. of 2700 lb.'] } });
      if (params.kind === 'ship-repair') return route.fulfill({ json: { ...base, cost_status: 'coins', available: true, options: ['With abundant supplies and skilled labor, repairing 15 Hit Points takes 7 1/2 days and costs 150 GP.'] } });
      return route.fulfill({ json: { ...base, cost_status: 'none', available: true, options: ['Brownie (Mule) would carry 420 lb. of its 420 lb. capacity.'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      requests.push(request);
      const repair = request.intent.kind === 'ship-repair';
      if (repair) hp = 300; else loaded = true;
      saved = { action_id: request.action_id, turn_number: requests.length + 2, combat_active: false, state_changes: [], narrative: repair ? 'Mira paid to repair a Sailing Ship.' : 'Mira loaded a Mule.', resolution_events: [repair
        ? { type: 'srd_coins', label: 'Coins', outcome: 'A berthed vessel was repaired and paid for.', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'ship-repair', reason: 'A berthed vessel was repaired and paid for.', repair: { row: 'Sailing Ship', repaired: 15, hit_points_before: 285, hit_points_after: 300, hit_points_maximum: 300, abundant: true, price_cp: 15000, seconds: 648000, time_before: 0, time_after: 648000 }, source_ids: ['repair'] } } }
        : { type: 'srd_transport', label: 'Load', outcome: 'A pack load was committed.', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'animal-load', reason: 'A pack load was committed.', row: 'Mule', source_ids: ['mounts'] } } }] };
      if (lose) { lose = false; return route.abort('failed'); }
      return route.fulfill({ json: saved });
    });
    const panel = page.getByRole('tabpanel', { name: 'Character', exact: true });
    const actions = page.getByLabel('Character action');
    const previewAction = () => page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    const fits = async () => expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const section = page.getByLabel('Animals and vehicles', { exact: true });
    await expect(section).toContainText('Brownie (Mule) · carrying capacity 420 lb.');
    await expect(section).toContainText('Sea Wife (Sailing Ship) · 285/300 HP · damage threshold 15 · berthed with abundant supplies and labor');

    await actions.selectOption('animal-load:mule');
    const pouches = page.getByRole('checkbox', { name: /420 × Pouches/ });
    await expect(page.getByRole('checkbox', { name: /secret idol/ })).toBeDisabled();
    await expect(page.getByRole('group', { name: 'Hitched team' })).toHaveCount(0);
    await fits();
    await pouches.check();
    await previewAction();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'animal-load', entry_id: 'mule', items: 'pouches', animals: '' });
    await expect(page.getByText('would carry 420 lb. of its 420 lb. capacity.', { exact: false })).toBeVisible();
    // Changing the selection discards the preview.
    await pouches.uncheck();
    await expect(confirm).toHaveCount(0);
    await pouches.check();
    await previewAction();
    expect(requests).toEqual([]); expect(game.actions).toEqual([]);
    await confirm.click();
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    expect(Object.keys(requests[0]).sort()).toEqual(['action_id', 'expected_revision', 'intent']);
    expect(requests[0].intent.load).toEqual({ items: ['pouches'], animals: [] });
    // The reload recovers the saved receipt without loading again.
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(panel.getByText('Action saved.')).toBeVisible();
    await expect(panel.getByLabel('Saved load receipt')).toContainText('A pack load was committed.');
    await expect(section).toContainText('Carries 420 lb. of 420 lb.');
    expect(requests).toHaveLength(1);

    // A hitch shows the whole team and the server's refusal.
    await actions.selectOption('vehicle-hitch:wagon');
    await page.getByRole('checkbox', { name: /Duke/ }).check();
    await expect(page.getByRole('checkbox', { name: /^Brownie/ })).toBeDisabled();
    await expect(page.getByRole('checkbox', { name: /420 × Pouches/ })).toBeDisabled();
    await previewAction();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'vehicle-hitch', entry_id: 'wagon', items: '', animals: 'draft' });
    await expect(page.getByText('Cannot hitch: 2800 lb. exceeds the pull limit.')).toBeVisible();
    await expect(confirm).toHaveCount(0);
    await fits();

    // A repair names whole Hit Points and exact coins.
    await actions.selectOption('ship-repair:ship');
    const points = page.getByRole('textbox', { name: 'Hit Points to repair', exact: true });
    await points.fill('1.5');
    await expect(page.getByRole('button', { name: 'Preview action', exact: true })).toBeDisabled();
    await points.fill('501');
    await expect(page.getByRole('button', { name: 'Preview action', exact: true })).toBeDisabled();
    await points.fill('15');
    await page.getByRole('textbox', { name: 'Coins you hand over: GP', exact: true }).fill('150');
    await previewAction();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'ship-repair', entry_id: 'ship', quantity: '15', paid: '150gp' });
    await expect(page.getByText('takes 7 1/2 days and costs 150 GP.', { exact: false })).toBeVisible();
    await fits();
    await confirm.click();
    await expect.poll(() => requests.length).toBe(2);
    await expect(panel.getByLabel('Saved coin receipt')).toContainText('Sailing Ship: 15 Hit Points repaired, 285 to 300 of 300, for 150 GP.');
    await expect(section).toContainText('300/300 HP');
    await fits();
  });
}
