import { test, expect, signIn } from './fixtures';
import { deathSavePreview, deathSaveResult } from '../fixtures/actions';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test(`shows the 0 HP state and rolls a Death Saving Throw at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let confirmations = 0;
    let saved: unknown = null;
    let saves: Record<string, number | boolean> = { failures: 1 };
    const previews: Record<string, string>[] = [];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 0, max_hp: 12, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, hp: { value: 0, derivation: [] }, death_saves: saves } } }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      previews.push(params);
      const { actor_id, ...intent } = params;
      return route.fulfill({ json: { ...deathSavePreview(), intent: { actor_id, ...intent } } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: saved ? { result: saved } : null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmations++;
      expect(Object.keys(request).sort()).toEqual(['action_id', 'expected_revision', 'intent']);
      expect(request.intent).toEqual({ actor_id: 'hero', kind: 'death-save' });
      saved = deathSaveResult(request.action_id);
      saves = { successes: 1, failures: 1 };
      return route.fulfill({ json: saved });
    });
    const openSheet = () => page.getByRole('tab', { name: 'Character', exact: true }).click();
    const status = page.getByLabel('0 HP state', { exact: true });
    const actions = page.getByLabel('Character action');

    await signIn(page); await page.goto('/play/alpha'); await openSheet();
    await expect(status).toContainText('At 0 HP: Unconscious');
    await expect(status).toContainText('Death Saving Throws: 0 successes, 1 failures.');
    await actions.selectOption('death-save');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText('Death Saving Throw: d20, no modifier.', { exact: false })).toBeVisible();
    await expect(page.getByText('Known targets', { exact: false })).toHaveCount(0);
    // The preview names only the kind; the server holds the counts and rolls.
    expect(previews).toEqual([{ actor_id: 'hero', kind: 'death-save' }]);
    expect(confirmations).toBe(0); expect(game.actions).toEqual([]);
    await page.getByRole('button', { name: 'Confirm action', exact: true }).click();
    const receipt = page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved 0 HP receipt');
    await expect(receipt).toContainText('Death Saving Throw: d20 14, success');
    await expect(receipt).toContainText('Death Saving Throws: 1 successes, 1 failures.');
    expect(confirmations).toBe(1);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);

    // Stable offers recovery; a dead character has no 0 HP action.
    saves = { stable: true };
    await page.reload(); await openSheet();
    await expect(status).toContainText('Stable at 0 HP; still Unconscious.');
    await expect(actions.locator('optgroup[label="At 0 HP"] option')).toHaveText(['Wait to recover from Stable (1d4 hours)', 'A companion gives you a Potion of Healing of its own']);
    saves = { failures: 3, dead: true };
    await page.reload(); await openSheet();
    await expect(status.getByRole('heading')).toHaveText('Dead');
    await expect(actions.locator('optgroup[label="At 0 HP"]')).toHaveCount(0);
  });
}

for (const width of [1440, 390]) {
  test(`an ally stabilizes or heals the Unconscious player at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const confirmed: Record<string, unknown>[] = [];
    const previews: Record<string, string>[] = [];
    const potion = { id: 'potion-1', campaign_id: 'alpha', name: 'Potion of Healing', description: '', rarity: 'common', item_type: 'consumable', quantity: 2, equipped: false, properties: { srd521_id: 'potion-of-healing' } };
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({ json: { ...character(), hp: 0, max_hp: 12, rules_version: 'srd-5.2.1', sheet: { ...fixture.sheet, hp: { value: 0, derivation: [] }, death_saves: { failures: 1 } } } }));
    await page.route('**/api/v1/campaigns/alpha/character/inventory', route => route.fulfill({ json: [potion] }));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const params = Object.fromEntries(new URL(route.request().url()).searchParams);
      previews.push(params);
      const { actor_id, ...intent } = params;
      const medicine = intent.entry_id === 'medicine';
      return route.fulfill({ json: { intent: { actor_id, ...intent }, rules_version: 'srd-5.2.1', expected_revision: 'ally-aid-v1:fixture', available: true, targets: [{ id: 'rowan', label: medicine ? 'Rowan (Wisdom (Medicine) +2; within 5 feet)' : 'Rowan (administers the potion; within 5 feet)', distance_feet: 5, reach_feet: 5 }], options: [medicine ? 'The chosen ally takes the Help action to stabilize you: a Wisdom (Medicine) check against DC 10.' : 'The chosen ally takes one of your Potions of Healing and gives it to you.'], costs: medicine ? [] : [{ resource_id: 'item:potion-1', amount: 1 }], cost_status: 'fixture-only', source_ids: [] } });
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({ json: null }));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const request = route.request().postDataJSON();
      confirmed.push(request);
      const save = { rules_version: 'srd-5.2.1', event: 'death-save', reason: 'Death Saving Throw: d20 9, failure (0 successes, 2 failures).', die: 9, outcome: 'failure', hp_before: 0, hp_after: 0, max_hp: 12, before: { failures: 1 }, after: { failures: 2 }, source_ids: ['death-saving-throws'] };
      const receipt = { rules_version: 'srd-5.2.1', event: 'ally-stabilize', reason: 'Rowan takes the Help action. Help to stabilize: Wisdom (Medicine) d20 5 +2 = 7 against DC 10: failure. Your next turn starts: ' + save.reason, die: 5, outcome: 'failure', helper: 'Rowan', modifier: 2, total: 7, dc: 10, hp_before: 0, hp_after: 0, max_hp: 12, before: { failures: 1 }, after: { failures: 1 }, death_save: save, time_before: 0, time_after: 6, source_ids: ['stabilizing-a-character'] };
      return route.fulfill({ json: { action_id: request.action_id, turn_number: 4, narrative: receipt.reason, combat_active: false, state_changes: [], resolution_events: [{ type: 'srd_death_save', label: 'Ally aid', outcome: 'failure', details: { receipt } }] } });
    });
    const actions = page.getByLabel('Character action');
    await signIn(page); await page.goto('/play/alpha'); await page.getByRole('tab', { name: 'Character', exact: true }).click();
    await expect(actions.locator('optgroup[label="At 0 HP"] option')).toHaveText(['Roll a Death Saving Throw (outside encounters)', 'An ally tries to stabilize you (Medicine, DC 10)', 'A companion gives you a Potion of Healing of its own', 'An ally gives you Potion of Healing (quantity 2)']);

    await actions.selectOption('ally-aid:potion-1');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    await expect(page.getByText('Potion of Healing: 1', { exact: false })).toBeVisible();
    await actions.selectOption('ally-aid:medicine');
    await page.getByRole('button', { name: 'Preview action', exact: true }).click();
    // The helper must be chosen before confirming; nothing is sent until then.
    const confirm = page.getByRole('button', { name: 'Confirm action', exact: true });
    await expect(confirm).toBeDisabled();
    await page.getByLabel('Helping ally').selectOption('rowan');
    expect(previews).toEqual([{ actor_id: 'hero', kind: 'ally-aid', entry_id: 'potion-1' }, { actor_id: 'hero', kind: 'ally-aid', entry_id: 'medicine' }]);
    expect(confirmed).toEqual([]); expect(game.actions).toEqual([]);
    await confirm.click();
    const receipt = page.getByRole('tabpanel', { name: 'Character', exact: true }).getByLabel('Saved 0 HP receipt');
    await expect(receipt).toContainText('Rowan takes the Help action.');
    // The counts shown are the ones after the Death Saving Throw that followed.
    await expect(receipt).toContainText('Death Saving Throws: 0 successes, 2 failures.');
    expect(confirmed).toHaveLength(1);
    expect(confirmed[0].intent).toEqual({ actor_id: 'hero', kind: 'ally-aid', entry_id: 'medicine' });
    expect(confirmed[0].target_id).toBe('rowan');
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  });
}

for (const width of [390,1440]) {
  test(`Champion Defy Death keeps the existing 0 HP receipt at ${width}px`,async({page,game})=>{
    await page.setViewportSize({width,height:844});
    let posts=0;
    let saved:unknown;
    const reason='Defy Death: kept natural 18 on the Death Saving Throw. Regains 1 HP; Unconscious ends and Prone remains.';
    await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),level:18,hp:saved?1:0,max_hp:148,rules_version:'srd-5.2.1',sheet:{...fixture.sheet,scope:'fighter-18-creation-choices-isolated-fixture',hp:{value:saved?1:0,derivation:[]},death_saves:saved?{}:{failures:1},capabilities:[{id:'defy-death',label:'Defy Death',playable:true}]}}}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
      const q=new URL(route.request().url()).searchParams;
      return route.fulfill({json:{...deathSavePreview(),intent:{actor_id:'hero',kind:q.get('kind')},options:['Defy Death: advantage; a kept natural 18–20 regains 1 HP.']}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
      const req=route.request().postDataJSON();
      expect(req.intent).toEqual({actor_id:'hero',kind:'death-save'});
      expect(req.target_id).toBeUndefined();
      posts++;
      const receipt={rules_version:'srd-5.2.1',event:'death-save',reason,die:18,outcome:'regain-1-hp',hp_before:0,hp_after:1,max_hp:148,before:{failures:1},after:{},source_ids:['survivor'],death_save_mode:'advantage',death_save_dice:[{sides:20,value:3},{sides:20,value:18,kept:true}]};
      saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_death_save',label:'Death saving throw',outcome:'regain-1-hp',details:{receipt}}]};
      return route.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});
    await tab.click();
    const actions=page.getByLabel('Character action');
    const preview=page.getByRole('button',{name:'Preview action',exact:true});
    await actions.selectOption('death-save');await preview.click();
    await expect(page.getByRole('status').filter({hasText:'kept natural 18–20'})).toBeVisible();
    await actions.selectOption('');
    expect(posts).toBe(0);
    await actions.selectOption('death-save');await preview.click();
    await page.getByRole('button',{name:'Confirm action',exact:true}).press('Enter');
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await tab.click();
    await expect(page.getByRole('tabpanel',{name:'Character',exact:true}).getByLabel('Saved 0 HP receipt')).toContainText(reason);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
