import {test,expect,signIn} from './fixtures';
import {campaign,character} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};

for(const width of [390,1440]){
 test(`exact slippery ice step and receipt recovery at ${width}px`,async({page,game})=>{
    await page.setViewportSize({width,height:844});
    const root='**/api/v1/campaigns/alpha';
    const current={...campaign(),rules_version:'srd-5.2.1'};
    const intent={actor_id:'hero',kind:'combat-move'};
    let ruled=false,writes=0,posts=0,recovered=0,saved:unknown=null;
    await page.route(root,r=>r.fulfill({json:current}));
    await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:current.rules_version,sheet:{...fixture.sheet,prone:!!saved}}}));
    await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[],
      ice_revision:saved?'ice-2':ruled?'ice-pending':'ice-1',ice_tracked:!!saved,ice_occupied:!!saved,...(!ruled?{movement_revision:'plain'}:{})}}));
    await page.route(root+'/rulings/movement-step',r=>{
      expect(r.request().postDataJSON()).toEqual({actor_id:'hero',location_id:'gate',revision:'ice-1',mode:'walk',check:'not-required',ice_step_kind:'combat-move',ice_transition:'enter'});
      writes++;ruled=true;return r.fulfill({status:204,body:''});
    });
    await page.route(root+'/character/action-preview?*',r=>r.fulfill({json:{intent,available:ruled&&!saved,rules_version:'srd-5.2.1',expected_revision:'ice-step-current',costs:[{resource_id:'movement-feet',amount:10}],options:['GM-ruled ice transition: enter. DC 10 Dexterity saving throw against Prone.','This first entry requires the save now.','Difficult Terrain: this 5-foot step costs 10 feet of movement in total.'],reason:ruled?'':'Ask the GM to adjudicate the next step.',targets:[],cost_status:'encounter',source_ids:[]}}));
    await page.route(root+'/action?*',r=>{if(saved)recovered++;return r.fulfill({json:saved?{result:saved}:null});});
    await page.route(root+'/action/confirm',r=>{
      const req=r.request().postDataJSON();expect(req.intent).toEqual(intent);expect(req.expected_revision).toBe('ice-step-current');posts++;
      saved={action_id:req.action_id,turn_number:3,narrative:'Moved 5 feet through Difficult Terrain for 10 feet of movement. Slippery ice (first-entry): Dexterity DC 10 failure; Prone: true.',combat_active:true,state_changes:[],resolution_events:[]};
      return r.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
    await page.getByRole('button',{name:'GM rulings'}).click();
    const form=page.getByRole('region',{name:'GM rulings'});
    await form.getByLabel('Ruling for Mira').selectOption('ice-step');
    const review=async()=>{
      await form.getByLabel('Actual next movement').selectOption('combat-move');
      await form.getByLabel('Known ice transition').selectOption('enter');
      await form.getByRole('button',{name:'Review ruling'}).click();
      await expect(form).toContainText('DC 10 Dexterity save or Prone');
    };
    await review();await form.getByRole('button',{name:'Cancel ruling'}).click();expect(writes).toBe(0);
    await review();await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('Ruling recorded.');
    const menu=page.getByLabel('Character action'),preview=page.getByRole('button',{name:'Preview action',exact:true});
    await menu.selectOption('combat-move');await preview.click();
    await expect(page.getByText(/Difficult Terrain: this 5-foot step costs 10 feet/)).toBeVisible();
    await page.getByRole('button',{name:'Cancel movement'}).click();expect(posts).toBe(0);
    await menu.selectOption('combat-move');await preview.click();
    await page.getByRole('button',{name:'Confirm action',exact:true}).click();
    await expect(page.getByRole('alert').filter({hasText:'Could not confirm delivery'})).toBeVisible();
    await page.reload();await tab.click();
    await expect.poll(()=>recovered).toBeGreaterThan(0);
    await expect(page.getByRole('region',{name:'Saved action result'})).toContainText('Dexterity DC 10 failure; Prone: true');
    await expect(menu.locator('option[value="combat-move"]')).toHaveText('Crawl 5 feet');
    await page.getByRole('button',{name:'GM rulings'}).click();
    await form.getByLabel('Ruling for Mira').selectOption('ice-step');
    await expect(form).toContainText('Confirmed currently on ice');
    await expect(form.getByLabel('Known ice transition')).toContainText('Stay on ice');
    await expect(form.getByLabel('Known ice transition')).not.toContainText('Enter ice from dry ground');
    expect(posts).toBe(1);expect(writes).toBe(1);expect(game.actions).toEqual([]);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
