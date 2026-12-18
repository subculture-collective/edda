import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440,390]) {
  test(`Deft Explorer confirms and survives reconnect at ${width}px`,async({page,game})=>{
    await page.setViewportSize({width,height:844});
    let confirmations=0;
    let saved:unknown=null;
    const intent={actor_id:'hero',kind:'ranger-deft-choice',entry_id:'deft-explorer/athletics/language-elvish/language-sylvan'};
    await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,scope:'ranger-2-features-isolated-fixture',capabilities:[{id:'deft-explorer',name:'Deft Explorer',source_id:'deft',playable:false}],origin_results:saved?['Deft Explorer languages: Elvish, Sylvan']:[]}}}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
      const params=new URL(route.request().url()).searchParams;
      const entry=params.get('entry_id');
      const choice=params.get('kind')==='ranger-deft-choice';
      return route.fulfill({json:{intent:entry&&choice?intent:{actor_id:'hero',kind:params.get('kind')},rules_version:'srd-5.2.1',expected_revision:'deft',available:!!entry&&choice&&!saved,reason:'No choice open',targets:[],options:!choice||saved?[]:entry?['Expertise in Athletics; languages Elvish, Sylvan']:['skill/athletics','language-elvish','language-sylvan'],costs:[],cost_status:'fixture-only',source_ids:[]}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
      const req=route.request().postDataJSON();expect(req.intent).toEqual(intent);confirmations++;
      saved={action_id:req.action_id,turn_number:3,narrative:'Deft Explorer choices recorded.',combat_active:false,state_changes:[],resolution_events:[]};
      return route.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
    const region=page.getByRole('region',{name:'Deft Explorer'});
    await region.getByLabel('Expertise skill').selectOption('athletics');
    await region.getByLabel('First language').selectOption('language-elvish');
    await region.getByLabel('Second language').selectOption('language-sylvan');
    await region.getByRole('button',{name:'Preview Deft Explorer'}).click();
    await region.getByRole('button',{name:'Cancel Deft Explorer'}).click();
    expect(confirmations).toBe(0);
    await region.getByRole('button',{name:'Preview Deft Explorer'}).click();
    await region.getByRole('button',{name:'Confirm Deft Explorer'}).click();
    await expect(region.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
    await expect(region.getByLabel('Saved Deft Explorer receipt')).toContainText('Deft Explorer choices recorded');
    expect(confirmations).toBe(1);
    expect(game.actions).toEqual([]);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
