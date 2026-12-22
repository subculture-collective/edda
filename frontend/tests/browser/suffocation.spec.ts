import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390,1440]) {
  test(`explicit breathing exposure and saved end-turn result at ${width}px`,async ({page,game})=>{
    await page.setViewportSize({width,height:844});
    const root='**/api/v1/campaigns/alpha';
    const current={...campaign(),rules_version:'srd-5.2.1'};
    let mode='',saved:unknown=null,recovered=0,posts=0,writes=0;
    const outcome='Suffocating at own turn end: Exhaustion 1 → 2.';
    const encounter={id:'air-encounter',status:'active',round:1,turn:0,actors:[{id:'hero',name:'Mira',player:true,hp:20,max_hp:30,initiative:20,initiative_die:19},{id:'foe',name:'Known rival',player:false,hp:22,max_hp:22,initiative:2,initiative_die:2}],budget:{action:true,bonus_action:true,movement:30}};
    await page.route(root,r=>r.fulfill({json:current}));
    await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:current.rules_version,sheet:fixture.sheet}}));
    await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{
      actor_id:'hero',name:'Mira',location_id:'gate',exits:[],air_revision:'air-revision',air_active_turn:true,air_recovery_available:true,
      ...(mode&&mode!=='breathing'?{air:{mode,breath_seconds:30,remaining_seconds:mode==='choking'?0:30}}:{}),
    }}));
    await page.route(root+'/rulings/air',r=>{
      const body=r.request().postDataJSON();
      expect(body).toEqual({actor_id:'hero',location_id:'gate',revision:'air-revision',mode:body.mode});
      expect(['airless-nonwater','choking','breathing']).toContain(body.mode);
      mode=body.mode;writes++;return r.fulfill({json:{kind:'air-ruling',mode,reason:mode==='breathing'?'Breathing resumed; removed 1 suffocation Exhaustion level only (2 → 1).':'Breathing exposure recorded.'}});
    });
    await page.route(root+'/character/action-preview?*',r=>{
      const kind=new URL(r.request().url()).searchParams.get('kind');
      return r.fulfill({json:{intent:{actor_id:'hero',kind},available:kind==='combat-end-turn',rules_version:'srd-5.2.1',expected_revision:'air-round',costs:[],options:['End your turn.',...(mode==='airless-nonwater'?['Holding breath: 30 seconds remain at this own turn end.']:mode==='choking'?['Suffocating: gain one Exhaustion level at this own turn end.']:[])],targets:[],cost_status:'encounter',source_ids:[],encounter:{...encounter,round:saved?2:1}}});
    });
    await page.route(root+'/action?*',r=>{if(saved)recovered++;return r.fulfill({json:saved?{result:saved}:null});});
    await page.route(root+'/action/confirm',r=>{
      const request=r.request().postDataJSON();expect(request.intent.kind).toBe('combat-end-turn');
      posts++;saved={action_id:request.action_id,turn_number:4,narrative:outcome,combat_active:true,state_changes:[],resolution_events:[]};
      return r.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
    await page.getByRole('button',{name:'GM rulings'}).click();
    const form=page.getByRole('region',{name:'GM rulings'});
    await form.getByLabel('Ruling for Mira').selectOption('air');
    await form.getByLabel('Actual breathing fact').selectOption('airless-nonwater');
    await form.getByRole('button',{name:'Review ruling'}).click();
    await expect(form).toContainText('no breathable air in a non-water environment');
    await form.getByRole('button',{name:'Cancel ruling'}).click();expect(writes).toBe(0);
    await form.getByLabel('Actual breathing fact').selectOption('airless-nonwater');
    await form.getByRole('button',{name:'Review ruling'}).click();
    await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('30 seconds of breath remain (limit 30)');
    const actions=page.getByLabel('Character action');
    const preview=page.getByRole('button',{name:'Preview action',exact:true});
    await actions.selectOption('combat-end-turn');await preview.click();
    await expect(page.getByText(/Holding breath: 30 seconds remain/)).toBeVisible();
    await actions.selectOption('');expect(posts).toBe(0);
    await form.getByLabel('Actual breathing fact').selectOption('choking');
    await form.getByRole('button',{name:'Review ruling'}).click();
    await expect(form).toContainText('choking has begun');
    await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('Current state: choking');
    await actions.selectOption('combat-end-turn');await preview.click();
    await expect(page.getByText(/Suffocating: gain one Exhaustion level/)).toBeVisible();
    await page.getByRole('button',{name:'Confirm action',exact:true}).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await tab.click();
    await expect.poll(()=>recovered).toBeGreaterThan(0);
    await expect(page.getByRole('region',{name:'Saved action result'})).toContainText(outcome);
    await page.getByRole('button',{name:'GM rulings'}).click();
    await form.getByLabel('Ruling for Mira').selectOption('air');
    await form.getByLabel('Actual breathing fact').selectOption('breathing');
    await form.getByRole('button',{name:'Review ruling'}).click();
    await expect(form).toContainText('Remove only Exhaustion gained from suffocation');
    await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form).toContainText('removed 1 suffocation Exhaustion level only (2 → 1)');
    expect(writes).toBe(3);expect(posts).toBe(1);expect(game.actions).toEqual([]);
  });
}
