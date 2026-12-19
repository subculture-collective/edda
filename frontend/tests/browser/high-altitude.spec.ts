import { test, expect, signIn } from './fixtures';
import { character, campaign } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390,1440]) {
  test(`high altitude residence and weighted travel at ${width}px`, async ({page,game})=>{
    await page.setViewportSize({width,height:844});
    const root='**/api/v1/campaigns/alpha';
    const current={...campaign(),rules_version:'srd-5.2.1'};
    const intent={actor_id:'hero',kind:'travel-hour',entry_id:'extended:normal'};
    let saved:unknown=null,confirms=0,residences=0,routes=0;
    await page.route(root,r=>r.fulfill({json:current}));
    await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:current.rules_version,sheet:{...fixture.sheet,travel_paces:['slow','normal','fast']}}}));
    await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{
      actor_id:'hero',name:'Mira',location_id:'gate',exits:[{id:'wood',name:'Wood'}],
      altitude_revision:'scene-1',...(residences?{altitude_residence:{feet:10000,native:false},altitude_residence_days:29,altitude_acclimated:false}:{}),
      travel_record:{day:1,seconds:saved?16200:14400,altitude_seconds:saved?16200:14400},
    }}));
    await page.route(root+'/rulings/altitude',r=>{
      expect(r.request().postDataJSON()).toEqual({actor_id:'hero',location_id:'gate',revision:'scene-1',feet:10000,native:false});
      residences++;return r.fulfill({json:{id:'residence',feet:10000,native:false}});
    });
    await page.route(root+'/locations/gate/routes/wood',r=>{
      expect(r.request().postDataJSON()).toEqual({profile:'travel-route-v1',distance_feet:7920,terrain:'grassland',good_road:true,altitude_feet:10000});
      routes++;return r.fulfill({json:{id:'route'}});
    });
    await page.route(root+'/character/action-preview?*',r=>{
      const entry=new URL(r.request().url()).searchParams.get('entry_id');
      const available=entry==='extended:normal'&&residences>0&&routes>0;
      return r.fulfill({json:{...startingEquipmentPreview(),intent:{...intent,entry_id:entry},available,expected_revision:'altitude-route',
        reason:'Every enrolled traveller needs matching current altitude declaration.',
        options:['Extended Travel; every traveller has a separate effective daily burden.'],
        targets:[{id:'wood',label:'Wood: declared elevation 10000 feet; your altitude travel burden 2× actual time (60 minutes charged); completed hour 9 DC 11',...(available?{}:{unavailable_reason:'Altitude declaration required'})}],costs:[],source_ids:[],
      }});
    });
    await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
    await page.route(root+'/action/confirm',r=>{
      const req=r.request().postDataJSON();
      expect(req).toMatchObject({intent,target_id:'wood',expected_revision:'altitude-route'});
      confirms++;
      saved={action_id:req.action_id,turn_number:4,narrative:'30 actual minutes, 60 minutes charged at high altitude. Constitution save DC 11.',combat_active:false,state_changes:[],resolution_events:[]};
      return r.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
    await page.getByRole('button',{name:'GM rulings'}).click();
    const form=page.getByRole('region',{name:'GM rulings'});
    await form.getByLabel('Ruling for Mira').selectOption('altitude');
    await form.getByLabel('Current elevation in feet').fill('10000');
    await form.getByLabel('Native to this elevation').selectOption('no');
    await form.getByRole('button',{name:'Review ruling'}).click();
    await expect(form).toContainText('current residence at 10000 feet');
    expect(residences).toBe(0);
    await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('29 complete residence days');
    await form.getByLabel('Ruling for Mira').selectOption('route');
    await form.getByLabel('Known whole-route elevation in feet (optional)').fill('10000');
    await form.getByLabel('Destination').selectOption('wood');await form.getByRole('combobox', { name: 'Terrain', exact: true }).selectOption('grassland');
    await form.getByLabel('Good road').selectOption('yes');await form.getByLabel('Distance in feet').fill('7920');
    await form.getByRole('button',{name:'Review ruling'}).click();
    await expect(form).toContainText('Entire route and both endpoints at 10000 feet altitude.');
    await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('Ruling recorded.');
    const panel=page.getByRole('region',{name:'Extended Travel',exact:true});
    await panel.getByRole('button',{name:'Extended Travel',exact:true}).click();
    await panel.getByText('Your private travel record').click();
    await expect(panel).toContainText('240 minutes travelled. 480 minutes charged');
    const prepare=async()=>{
      await panel.getByLabel('Extended travel pace').selectOption('normal');
      await panel.getByRole('button',{name:'Preview extended travel'}).click();
      await expect(panel).toContainText('altitude travel burden 2× actual time');
      await panel.getByRole('combobox',{name:/^Extended destination/}).selectOption('wood');
    };
    await prepare();await panel.getByRole('button',{name:'Cancel extended travel'}).click();expect(confirms).toBe(0);
    await prepare();await panel.getByRole('button',{name:'Confirm extended travel'}).click();
    await expect(panel.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await tab.click();
    await expect(panel).toContainText('30 actual minutes, 60 minutes charged');
    expect(confirms).toBe(1);expect(routes).toBe(1);expect(residences).toBe(1);expect(game.actions).toEqual([]);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
