import { test, expect, signIn } from './fixtures';
import { character, campaign } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390, 1440]) {
  test(`enrolled travel party and lost delivery at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const root = '**/api/v1/campaigns/alpha';
    const current = { ...campaign(), rules_version: 'srd-5.2.1' };
    const intent = { actor_id: 'hero', kind: 'travel-hour', entry_id: 'slow' };
    let ruled = false, writes = 0, confirmations = 0;
    let saved: unknown = null;
    await page.route(root, r => r.fulfill({ json: current }));
    await page.route(root + '/character', r => r.fulfill({ json: { ...character(), rules_version: current.rules_version, sheet: { ...fixture.sheet, travel_paces: ['slow','normal','fast'] } } }));
    await page.route(root + '/rulings/scene?actor_id=hero', r => r.fulfill({ json: {
      actor_id:'hero',name:'Mira',location_id:'gate',exits:[],
      travel_party_choices:[{id:'hero',name:'Mira'},{id:'second',name:'Traveller'},{id:'absent',name:'Absentee'}],
      ...(ruled && {travel_party:{revision:'revision',location_id:'gate',member_ids:['hero','second']}}),
    } }));
    await page.route(root + '/rulings/travel-party', r => {
      expect(r.request().postDataJSON()).toEqual({ actor_id:'hero',location_id:'gate',member_ids:['second','hero'],expected_revision:'00000000-0000-0000-0000-000000000000' });
      ruled=true;writes++;
      return r.fulfill({json:{revision:'revision'}});
    });
    await page.route(root + '/character/action-preview?*', r => {
      const params = new URL(r.request().url()).searchParams;
      const slow = params.get('entry_id') === 'slow';
      return r.fulfill({ json: {
        ...startingEquipmentPreview(), intent: { ...intent, entry_id: params.get('entry_id') }, available: ruled && slow, expected_revision:'party-v1:revision',
        options: ['Move all 2 explicitly enrolled travellers together; other characters stay in place.'],
        targets:[{id:'wood',label:'Wood; maximum pace slow',...(slow ? {} : {unavailable_reason:'An enrolled traveller is at half Speed or less; only a Slow pace is available.'})}],
        costs:[],source_ids: [],
      } });
    });
    await page.route(root + '/action?*', r => r.fulfill({ json: saved ? {result:saved} : null }));
    await page.route(root + '/action/confirm', r => {
      expect(r.request().postDataJSON()).toMatchObject({intent,target_id:'wood',expected_revision:'party-v1:revision'});
      const request=r.request().postDataJSON();
      confirmations++;
      saved={action_id:request.action_id,turn_number:4,narrative:'All 2 enrolled travellers moved together.',combat_active:false,state_changes:[],resolution_events:[]};
      return r.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});
    await tab.click();
    await page.getByRole('button',{name:'GM rulings'}).click();
    const form=page.getByRole('region',{name:'GM rulings'});
    await form.getByLabel('Ruling for Mira').selectOption('party');
    for (const cancel of [true,false]) {
      await form.getByRole('checkbox',{name:'Traveller'}).check();
      await expect(form.getByRole('checkbox',{name:'Absentee'})).not.toBeChecked();
      await form.getByRole('button',{name:'Review ruling'}).click();
      expect(writes).toBe(0);
      await expect(form).toContainText('Only these characters will move together');
      if (cancel) await form.getByRole('button',{name:'Cancel ruling'}).click();
    }
    await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('Ruling recorded');
    const menu=page.getByLabel('Character action');
    await menu.selectOption('travel-hour:fast');
    await page.getByRole('button',{name:'Preview action',exact:true}).click();
    await expect(page.getByLabel('Travel destinations')).toContainText('half Speed');
    await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);
    const preview=async()=>{
      await menu.selectOption('travel-hour:slow');
      await page.getByRole('button',{name:'Preview action',exact:true}).click();
      await expect(page.getByText('Move all 2 explicitly enrolled travellers together; other characters stay in place.')).toBeVisible();
      await page.getByRole('combobox',{name:/^Destination/}).selectOption('wood');
    };
    await preview();
    // Changing the action selection clears an inert travel preview without confirmation.
    await menu.selectOption('travel-hour:normal');
    await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);
    expect(confirmations).toBe(0);
    await preview();
    await page.getByRole('button',{name:'Confirm action',exact:true}).click();
    await expect(page.getByRole('alert').filter({hasText:'Could not confirm delivery'})).toBeVisible();
    await page.reload(); await tab.click();
    expect(confirmations).toBe(1);expect(writes).toBe(1);expect(game.actions).toEqual([]);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
