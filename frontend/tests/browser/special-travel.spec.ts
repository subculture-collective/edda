import { test, expect, signIn } from './fixtures';
import { character, campaign } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390,1440]) {
  test(`source-bound special movement leg at ${width}px`,async ({page,game})=>{
    await page.setViewportSize({width,height:844});
    const root='**/api/v1/campaigns/alpha';
    const current={...campaign(),rules_version:'srd-5.2.1'};
    const intent={actor_id:'hero',kind:'travel-hour',entry_id:'special:fast'};
    let saved:unknown=null, confirms=0,writes=0;
    let source=false;
    await page.route(root,r=>r.fulfill({json:current}));
    await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:current.rules_version,sheet:{...fixture.sheet,travel_paces:['slow','normal','fast']}}}));
    await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[{id:'wood',name:'Wood'}]}}));
    await page.route(root+'/locations/gate/routes/wood',r=>{
      expect(r.request().postDataJSON()).toEqual({profile:'travel-route-v1',distance_feet:337920,terrain:'grassland',good_road:true,special_hours:8});
      writes++;return r.fulfill({json:{id:'route'}});
    });
    await page.route(root+'/character/action-preview?*',r=>{
      const entry=new URL(r.request().url()).searchParams.get('entry_id');
      const available=source&&writes>0&&entry==='special:fast';
      return r.fulfill({json:{...startingEquipmentPreview(),intent:{...intent,entry_id:entry},available,
        expected_revision:'form-route',reason:'A sustained movement source would expire before the declared leg ends.',
        options:['Exact 8-hour leg: sustained Speed 60 feet, 6.0 mph normal rate, 64 miles at Fast pace.'],
        targets:[{id:'wood',label:'Wood: 64 miles (337920 feet); 8 hours',...(available?{}:{unavailable_reason:'Sustained source expires before arrival.'})}],costs:[],source_ids:[],
      }});
    });
    await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
    await page.route(root+'/action/confirm',r=>{
      const request=r.request().postDataJSON();
      expect(request).toMatchObject({intent,target_id:'wood',expected_revision:'form-route'});
      confirms++;
      saved={action_id:request.action_id,turn_number:4,narrative:'Travelled 64 miles in eight hours; sustained Speed 60 feet, 6.0 mph normal rate.',combat_active:false,state_changes:[],resolution_events:[]};
      return r.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
    await page.getByRole('button',{name:'GM rulings'}).click();
    const form=page.getByRole('region',{name:'GM rulings'});
    await form.getByLabel('Ruling for Mira').selectOption('route');
    await form.getByLabel('Destination').selectOption('wood');
    await form.getByRole('combobox', { name: 'Terrain', exact: true }).selectOption('grassland');
    await form.getByLabel('Good road').selectOption('yes');
    await form.getByLabel('Route scale').selectOption('special');
    await form.getByLabel('Special travel hours').fill('8');
    await form.getByLabel('Distance in feet').fill('337920');
    await form.getByRole('button',{name:'Review ruling'}).click();
    await expect(form).toContainText('Special movement: exact 8-hour leg');
    expect(writes).toBe(0);
    await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('Ruling recorded');
    const panel=page.getByRole('region',{name:'Special movement travel',exact:true});
    await panel.getByRole('button',{name:'Special movement travel',exact:true}).click();
    await panel.getByLabel('Special movement pace').selectOption('fast');
    await panel.getByRole('button',{name:'Preview special movement travel'}).click();
    await expect(panel).toContainText('Sustained source expires before arrival');
    await expect(panel.getByRole('button',{name:'Confirm special movement travel'})).toHaveCount(0);
    source=true;
    const prepare=async()=>{
      await panel.getByLabel('Special movement pace').selectOption('fast');
      await panel.getByRole('button',{name:'Preview special movement travel'}).click();
      await expect(panel).toContainText('6.0 mph normal rate, 64 miles at Fast pace');
      await panel.getByRole('combobox',{name:/^Special movement destination/}).selectOption('wood');
    };
    await prepare();await panel.getByRole('button',{name:'Cancel special movement travel'}).click();
    expect(confirms).toBe(0);
    await prepare();await panel.getByRole('button',{name:'Confirm special movement travel'}).click();
    await expect(panel.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await tab.click();
    await expect(panel).toContainText('Travelled 64 miles in eight hours');
    expect(confirms).toBe(1);expect(writes).toBe(1);expect(game.actions).toEqual([]);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
