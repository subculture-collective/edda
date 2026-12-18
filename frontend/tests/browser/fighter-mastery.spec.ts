import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

const names = ['Dagger','Longsword','Sickle','Warhammer','Greataxe','Rapier'];
for (const [width,level,count] of [[390,1,3],[1440,16,6]] as const) {
  test(`Fighter Weapon Mastery exact choice and rest reconnect at ${width}px`,async({page,game})=>{
    await page.setViewportSize({width,height:844});
    let posts=0;
    let saved:unknown;
    const source='srd-5.2.1:character/choice/fighter/weapon-mastery';
    await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),level,rules_version:'srd-5.2.1',sheet:{...fixture.sheet,scope:`fighter-${level}-features-isolated-fixture`,capabilities:[{id:'weapon-mastery',label:'Weapon Mastery',source_id:source,playable:false}]}}}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
      const q=new URL(route.request().url()).searchParams;
      const kind=q.get('kind'), entry_id=q.get('entry_id');
      const matching=kind==='fighter-mastery-choice'&&entry_id===names.slice(0,count).join('>') || kind==='rest-long'&&entry_id==='+weapon-mastery=Dagger>Greatsword';
      return route.fulfill({json:{intent:{actor_id:'hero',kind,entry_id},rules_version:'srd-5.2.1',expected_revision:'fighter-masteries',available:matching,reason:matching?'':'Choose these exact Fighter masteries.',options:['Available weapon kinds: Dagger, Longsword, Greatsword.'],targets:[],costs:[],cost_status:'fixture-only',source_ids:[source]}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
      const req=route.request().postDataJSON();
      posts++;
      if(posts===1) expect(req.intent).toMatchObject({kind:'fighter-mastery-choice',entry_id:names.slice(0,count).join('>')});
      else expect(req.intent).toMatchObject({kind:'rest-long',entry_id:'+weapon-mastery=Dagger>Greatsword'});
      saved={action_id:req.action_id,turn_number:posts+2,narrative:posts===1?'Initial Fighter masteries recorded.':'Mastered weapon kinds: Greatsword and Longsword.',combat_active:false,state_changes:[],resolution_events:[]};
      if(posts===1) return route.fulfill({json:saved});
      return route.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});
    await tab.click();
    const control=page.getByRole('region',{name:'Fighter Weapon Mastery',exact:true});
    const preview=control.getByRole('button',{name:'Preview Weapon Mastery'});
    const confirm=control.getByRole('button',{name:'Confirm Weapon Mastery'});
    await expect(control.getByRole('textbox')).toHaveCount(count);
    for(let i=0;i<count;i++)await control.getByRole('textbox',{name:`Weapon ${i+1} name`,exact:true}).fill(names[i]);
    await preview.click();await control.getByRole('button',{name:'Cancel Weapon Mastery'}).click();
    expect(posts).toBe(0);
    await preview.click();await confirm.press('Enter');
    await expect(control.getByRole('status')).toContainText('Initial Fighter masteries');
    await control.getByRole('combobox',{name:'Weapon Mastery timing',exact:true}).selectOption('rest-long');
    await control.getByRole('textbox',{name:'First weapon name'}).fill('Dagger');
    await control.getByRole('textbox',{name:'Second weapon name'}).fill('Greatsword');
    await preview.click();await confirm.press('Enter');
    await expect(control.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await tab.click();
    await expect(control.getByRole('status')).toContainText('Greatsword and Longsword');
    expect(posts).toBe(2);
    expect(game.actions).toEqual([]);
  });
}
