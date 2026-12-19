import { test, expect, signIn } from './fixtures';
import { character, campaign } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390,1440]) {
  test(`explicit scaled travel outside legacy hour control at ${width}px`, async ({ page, game }) => {
    const root='**/api/v1/campaigns/alpha';
    const current={...campaign(),rules_version:'srd-5.2.1'};
    const intent={actor_id:'hero',kind:'travel-hour',entry_id:'scaled:fast'};
    let writes=0,confirms=0; let saved:unknown=null;
    await page.setViewportSize({width,height:844});
    await page.route(root,r=>r.fulfill({json:current}));
    await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:current.rules_version,sheet:{...fixture.sheet,travel_paces:['slow','normal','fast']}}}));
    await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[{id:'wood',name:'Wood'}]}}));
    await page.route(root+'/locations/gate/routes/wood',r=>{
      expect(r.request().postDataJSON()).toEqual({profile:'travel-route-v1',distance_feet:158400,terrain:'grassland',good_road:true,scale:'day',pace_check:{skill:'stealth',dc:15}});
      writes++;return r.fulfill({json:{id:'route'}});
    });
    await page.route(root+'/character/action-preview?*',r=>{
      const params=new URL(r.request().url()).searchParams;
      const entry=params.get('entry_id');
      const available=writes>0&&entry==='scaled:fast';
      return r.fulfill({json:{...startingEquipmentPreview(),intent:{...intent,entry_id:entry},available,
        expected_revision:'scaled-route',reason:'No declared route matches the selected pace and exact scale.',
        options:['Exact day scale: 480 min; departure check applies only during travel.'],
        targets:entry?.startsWith('scaled:') ? [{id:'wood',label:'Wood: 30.00 miles (158400 feet); exact day scale; 480 min; Dexterity (stealth)',...(available?{}:{unavailable_reason:'Route distance does not match this pace.'})}] : [],
        costs:[],source_ids:[],
      }});
    });
    await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
    await page.route(root+'/action/confirm',r=>{
      const request=r.request().postDataJSON();
      expect(request).toMatchObject({intent,target_id:'wood',expected_revision:'scaled-route'});
      confirms++;
      saved={action_id:request.action_id,turn_number:4,narrative:'Travelled 30 miles in 480 minutes; Dexterity (stealth) disadvantage.',combat_active:false,state_changes:[],resolution_events:[]};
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
    await form.getByLabel('Route scale').selectOption('day');
    await form.getByLabel('Public departure pace check').selectOption('stealth');
    await form.getByLabel('Public pace check DC (1–30)').fill('15');
    await form.getByLabel('Distance in feet').fill('158400');
    await form.getByRole('button',{name:'Review ruling'}).click();
    await expect(form).toContainText('Exact day scale; enrolled walking party only');
    expect(writes).toBe(0);
    await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('Ruling recorded');
    const panel=page.getByRole('region',{name:'Enrolled scaled travel'});
    await panel.getByRole('button',{name:'Enrolled scaled travel'}).click();
    await panel.getByLabel('Scaled travel pace').selectOption('normal');
    await panel.getByRole('button',{name:'Preview scaled travel'}).click();
    await expect(panel).toContainText('Route distance does not match this pace');
    await expect(panel.getByRole('button',{name:'Confirm scaled travel'})).toHaveCount(0);
    const prepare=async()=>{
      await panel.getByLabel('Scaled travel pace').selectOption('fast');
      await panel.getByRole('button',{name:'Preview scaled travel'}).click();
      await expect(panel).toContainText('Exact day scale: 480 min');
      await panel.getByRole('combobox',{name:/^Scaled destination/}).selectOption('wood');
    };
    await prepare();await panel.getByRole('button',{name:'Cancel scaled travel'}).click();expect(confirms).toBe(0);
    await prepare();await panel.getByRole('button',{name:'Confirm scaled travel'}).click();
    await expect(panel.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await tab.click();
    await expect(panel).toContainText('Travelled 30 miles in 480 minutes');
    expect(confirms).toBe(1);expect(writes).toBe(1);expect(game.actions).toEqual([]);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
