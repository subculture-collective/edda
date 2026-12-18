import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390,1440]) {
  test(`actual declared Burning and explicit roll confirmation at ${width}px`,async ({page,game})=>{
    await page.setViewportSize({width,height:844});
    const root='**/api/v1/campaigns/alpha';
    const current={...campaign(),rules_version:'srd-5.2.1'};
    const intent={actor_id:'hero',kind:'combat-extinguish-burning'};
    let active=false,ground=false,saved:unknown=null,confirms=0,writes=0;
    await page.route(root,r=>r.fulfill({json:current}));
    await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:current.rules_version,sheet:fixture.sheet}}));
    await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{
      actor_id:'hero',name:'Mira',location_id:'gate',exits:[],burning_revision:'current-burning',burning_objects:[{id:'crate',name:'Known burning crate'}],burning_active:active,burning_ground_available:true,
    }}));
    await page.route(root+'/rulings/burning-contact',r=>{
      const body=r.request().postDataJSON();writes++;
      if (!active) {
        expect(body).toEqual({actor_id:'hero',location_id:'gate',revision:'current-burning',object_id:'crate',contact:true,ground:false});
        active=true;
      } else {
        expect(body).toEqual({actor_id:'hero',location_id:'gate',revision:'current-burning',ground:true});
        ground=true;
      }
      return r.fulfill({status:204});
    });
    await page.route(root+'/character/action-preview?*',r=>{
      const kind=new URL(r.request().url()).searchParams.get('kind');
      const available=active&&ground&&kind===intent.kind;
      return r.fulfill({json:{...startingEquipmentPreview(),intent,available,
        expected_revision:'burning-confirm',reason:'The GM must confirm safe ground to roll on this turn before extinguishing.',
        options:['Spend one action to drop Prone and roll, extinguishing your declared Burning hazard. Independent fire effects remain.'],targets:[],costs:[],source_ids:[],
      }});
    });
    await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
    await page.route(root+'/action/confirm',r=>{
      const request=r.request().postDataJSON();expect(request).toMatchObject({intent,expected_revision:'burning-confirm'});
      expect(request.target_id).toBeUndefined();confirms++;
      saved={action_id:request.action_id,turn_number:4,narrative:'Spent one action to drop Prone and roll, extinguishing the Burning hazard. Independent fire effects remain.',combat_active:true,state_changes:[],resolution_events:[]};
      active=false;return r.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
    await page.getByRole('button',{name:'GM rulings'}).click();
    const form=page.getByRole('region',{name:'GM rulings'});
    await form.getByLabel('Ruling for Mira').selectOption('burning-contact');
    await form.getByLabel('Known burning object').selectOption('crate');
    await form.getByLabel('Creature caught fire by contact, as adjudicated').check();
    await form.getByRole('button',{name:'Review ruling'}).click();
    await expect(form).toContainText('caught fire from Known burning crate');
    expect(writes).toBe(0);
    await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('Ruling recorded.');
    const panel=page.getByRole('region',{name:'Extinguish Burning',exact:true});
    await panel.getByRole('button',{name:'Extinguish Burning',exact:true}).click();
    await panel.getByRole('button',{name:'Preview extinguish'}).click();
    await expect(panel).toContainText('GM must confirm safe ground');
    await expect(panel.getByRole('button',{name:'Confirm extinguish'})).toHaveCount(0);
    await panel.getByRole('button',{name:'Cancel extinguish'}).click();
    await form.getByLabel('Ruling for Mira').selectOption('burning-ground');
    await form.getByLabel('Safe ground for rolling is adjudicated at the current position').check();
    await form.getByRole('button',{name:'Review ruling'}).click();
    await expect(form).toContainText('existing Burning hazard');
    await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('Ruling recorded.');
    const prepare=async()=>{await panel.getByRole('button',{name:'Preview extinguish'}).click();await expect(panel).toContainText('Spend one action to drop Prone and roll');};
    await prepare();await panel.getByRole('button',{name:'Cancel extinguish'}).click();expect(confirms).toBe(0);
    await prepare();await panel.getByRole('button',{name:'Confirm extinguish'}).click();
    await expect(panel.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await tab.click();
    await expect(panel).toContainText('extinguishing the Burning hazard. Independent fire effects remain.');
    expect(confirms).toBe(1);expect(writes).toBe(2);expect(game.actions).toEqual([]);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
