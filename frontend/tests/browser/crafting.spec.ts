import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const coins = (counts: object) => ({ pp: 0, gp: 0, ep: 0, sp: 0, cp: 0, ...counts });
const longbow = 'srd-5.2.1:content/items/longbow/variant/standard';
const potion = 'srd-5.2.1:content/items/potion-of-healing/variant/basic';

for (const width of [1440, 390]) {
  test(`starts a crafting project and records its last workday at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let started = false;
    let completed = false;
    const previews: Record<string, string>[] = [];
    const requests: { action_id: string; intent: { kind: string; entry_id: string; craft?: object; coins?: object } }[] = [];
    let saved: unknown = null;
    let lose = true;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 12, max_hp: 12, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet,
      economy: { purse: { coins: coins({ gp: 40 }), value_cp: 4000, count: 40, weight_pounds_numerator: 4, weight_pounds_denominator: 5 } },
      crafting: {
        day: 5,
        options: [
          { product: longbow, name: 'Longbow', cost_cp: 2500, assistants: true },
          { product: potion, name: 'Potion of Healing', unavailable: 'Unavailable: the crafter does not carry Herbalism Kit.' },
        ],
        projects: started ? [{ id: 'project', name: 'Longbow', procedure: 'nonmagical-crafting', participants: ['Mira', 'A helper with a very long unbroken-looking name'], started_day: 5, workdays: completed ? [4] : [], completed, ...(completed ? { required_days: 1 } : {}) }] : [],
        assistants: [{ id: 'helper', name: 'A helper with a very long unbroken-looking name' }],
      },
    } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      previews.push(params);
      const intent = {
        actor_id: params.actor_id, kind: params.kind, entry_id: params.entry_id,
        ...(params.assistants ? { craft: { assistants: params.assistants.split(',') } } : {}),
        ...(params.day ? { craft: { day: Number(params.day), hours: Number(params.hours) } } : {}),
        ...(params.paid ? { coins: { paid: coins({ gp: 25 }), change: coins({}), received: coins({}) } } : {}),
      };
      const base = { intent, rules_version: 'srd-5.2.1', expected_revision: 'craft-v1:fixture', targets: [], costs: [], source_ids: ['crafting'] };
      if (params.entry_id === potion) return route.fulfill({ json: { ...base, expected_revision: '', cost_status: 'coins', available: false, reason: 'Unavailable: the crafter does not carry Herbalism Kit.', options: [] } });
      if (params.kind === 'craft-start') return route.fulfill({ json: { ...base, cost_status: 'coins', available: true, options: ['Longbow: pay 25 GP once, now. The GM set the number of workdays and has not disclosed it.'] } });
      if (params.day === '9') return route.fulfill({ json: { ...base, expected_revision: '', cost_status: 'none', available: false, reason: 'Cannot record: the campaign clock has not reached day 9; it is day 5.', options: ['Longbow: 0 workdays recorded.'] } });
      return route.fulfill({ json: { ...base, cost_status: 'none', available: true, options: ['Record 8 hours on campaign day 4 for Mira. The campaign clock does not advance.'] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      requests.push(request);
      const start = request.intent.kind === 'craft-start';
      if (start) started = true; else completed = true;
      saved = { action_id: request.action_id, turn_number: requests.length + 2, combat_active: false, state_changes: [], narrative: start ? 'Mira started a crafting project: Longbow.' : 'Mira completed a crafting project: Longbow.', resolution_events: [start
        ? { type: 'srd_coins', label: 'Coins', outcome: 'A crafting project was started.', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'craft-start', reason: 'A crafting project was started and its cost paid once. It creates no item yet.', item: 'Longbow', source_ids: ['crafting'] } } }
        : { type: 'srd_crafting', label: 'Crafting', outcome: 'The last workday completed the project.', details: { receipt: { rules_version: 'srd-5.2.1', kind: 'craft-workday', reason: 'The last workday completed the project and created one item.', item: 'Longbow', day: 4, hours: 8, participants: ['Mira'], completed: true, source_ids: ['crafting'] } } }] };
      if (lose) { lose = false; return route.abort('failed'); }
      return route.fulfill({ json: saved });
    });
    const panel = page.getByRole('tabpanel', { name: 'Character', exact: true });
    const actions = page.getByLabel('Character action');
    const previewAction = () => page.getByRole('button', { name: 'Preview action', exact: true }).click();
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    const fits = async () => expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    const section = page.getByLabel('Crafting', { exact: true });
    await expect(section).toContainText('Make Longbow · 25 GP · day count not disclosed');
    await expect(section).toContainText('does not carry Herbalism Kit');

    // An unavailable product shows the server's reason and cannot be confirmed.
    await actions.selectOption(`craft-start:${potion}`);
    await expect(page.getByRole('group', { name: 'Assistants (optional)' })).toHaveCount(0);
    await previewAction();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'craft-start', entry_id: potion });
    await expect(page.getByRole('status').getByText('does not carry Herbalism Kit', { exact: false })).toBeVisible();
    await expect(confirm).toHaveCount(0);

    await actions.selectOption(`craft-start:${longbow}`);
    const helper = page.getByRole('checkbox', { name: /A helper/ });
    await helper.check();
    await page.getByRole('textbox', { name: 'Coins you hand over: GP', exact: true }).fill('25');
    await fits();
    await previewAction();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'craft-start', entry_id: longbow, paid: '25gp', assistants: 'helper' });
    // Changing the helpers discards the preview.
    await helper.uncheck();
    await expect(confirm).toHaveCount(0);
    await previewAction();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'craft-start', entry_id: longbow, paid: '25gp' });
    expect(requests).toEqual([]); expect(game.actions).toEqual([]);
    await confirm.click();
    await expect(page.getByRole('alert').filter({ hasText: 'Could not confirm delivery' })).toBeVisible();
    expect(Object.keys(requests[0]).sort()).toEqual(['action_id', 'expected_revision', 'intent']);
    // The reload recovers the saved receipt without paying again.
    await page.reload(); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(panel.getByText('Action saved.')).toBeVisible();
    await expect(panel.getByLabel('Saved coin receipt')).toContainText('It creates no item yet.');
    await expect(section).toContainText('Longbow: 0 workdays recorded · day count set by the GM, not disclosed.');
    expect(requests).toHaveLength(1);

    // A workday names the day; the server refuses one the clock has not reached.
    await actions.selectOption('craft-workday:project');
    const day = page.getByRole('textbox', { name: 'Campaign day worked (8 hours)', exact: true });
    await expect(day).toHaveValue('5');
    // A cleared box stays empty, so a new day can be typed.
    await day.fill('');
    await expect(day).toHaveValue('');
    await expect(page.getByRole('button', { name: 'Preview action', exact: true })).toBeDisabled();
    await day.fill('4.5');
    await expect(page.getByRole('button', { name: 'Preview action', exact: true })).toBeDisabled();
    await day.fill('9');
    await previewAction();
    await expect(page.getByText('the campaign clock has not reached day 9', { exact: false })).toBeVisible();
    await expect(confirm).toHaveCount(0);
    await day.fill('4');
    await previewAction();
    expect(previews.at(-1)).toEqual({ actor_id: 'hero', kind: 'craft-workday', entry_id: 'project', day: '4', hours: '8' });
    await fits();
    await confirm.click();
    await expect.poll(() => requests.length).toBe(2);
    expect(requests[1].intent.craft).toEqual({ day: 4, hours: 8 });
    await expect(panel.getByLabel('Saved crafting receipt')).toContainText('Longbow: 8 hours on campaign day 4 by Mira.');
    await expect(section).toContainText('Longbow: complete.');
    await expect(actions).toHaveValue('');
    await fits();
  });
}

const magicPlate = 'srd-5.2.1:content/items/armor-1-2-or-3/variant/plus-1';
for (const width of [1440,390]) {
  test(`magic crafting selects the incorporated Plate Armor payment at ${width}px`, async ({page,game}) => {
    await page.setViewportSize({width,height:844});
    let requests = 0;
    let saved: unknown = null;
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({json:{...character(), hp:12,max_hp:12,rules_version:'srd-5.2.1',sheet:{...fixture.sheet,
      economy:{purse:{coins:coins({pp:400}),value_cp:400000,count:400,weight_pounds_numerator:8,weight_pounds_denominator:1}},
      crafting:{day:1,options:[{product:magicPlate,name:'Armor, +1 (Plate Armor)',cost_cp:350000,days:50,assistants:true}],projects:[],assistants:[]}}}}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      expect(params.entry_id).toBe(magicPlate);
      const intent = {actor_id:params.actor_id,kind:params.kind,entry_id:params.entry_id,coins:{paid:coins({pp:200}),change:coins({}),received:coins({})}};
      return route.fulfill({json:{available:true,intent,rules_version:'srd-5.2.1',expected_revision:'economy-v1:fixture',targets:[],costs:[],source_ids:['crafting'],cost_status:'coins',
        options:['This choice consumes the one owned, unequipped crafted Plate Armor at the start. Armor, +1 (Plate Armor): pay 2000 GP once, now.']}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route=>route.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route=>{
      requests++;
      const request=route.request().postDataJSON();
      expect(request.intent.coins.paid.pp).toBe(200);
      saved={action_id:request.action_id,turn_number:2,combat_active:false,state_changes:[],narrative:'Mira started a crafting project: Armor, +1 (Plate Armor).',resolution_events:[]};
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab',{name:'Character',exact:true}).click();
    await page.getByLabel('Character action').selectOption(`craft-start:${magicPlate}`);
    await page.getByRole('textbox',{name:'Coins you hand over: PP',exact:true}).fill('200');
    await page.getByRole('button',{name:'Preview action',exact:true}).click();
    await expect(page.getByRole('status').getByText('consumes the one owned', {exact:false})).toBeVisible();
    expect(game.actions).toEqual([]);
    await page.getByRole('button',{name:'Confirm action',exact:true}).click();
    await expect(page.getByRole('alert').filter({hasText:'Could not confirm delivery'})).toBeVisible();
    await page.reload();
    await page.getByRole('tab',{name:'Character',exact:true}).click();
    await expect(page.getByText('Action saved.')).toBeVisible();
    expect(requests).toBe(1);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
