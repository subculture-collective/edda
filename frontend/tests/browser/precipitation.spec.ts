import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for(const width of [390,1440]){
 test(`known flame exposure and whole-scene precipitation at ${width}px`,async({page,game})=>{
    await page.setViewportSize({width,height:844});
    const root='**/api/v1/campaigns/alpha';
    const current={...campaign(),rules_version:'srd-5.2.1'};
    let mode='',flame='',revision=1,writes=0,posts=0,recovered=0,saved:unknown=null;
    await page.route(root,r=>r.fulfill({json:current}));
    await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:current.rules_version,sheet:fixture.sheet}}));
    await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{
      actor_id:'hero',name:'Mira',location_id:'gate',exits:[],weather_revision:String(revision),weather_mode:mode,rain_ready:!!flame,weather_flames:mode==='heavy-rain'?[]:[{id:'known',name:'Known crate',mode:flame}],
    }}));
    await page.route(root+'/rulings/weather',r=>{
      const body=r.request().postDataJSON();
      expect(body.actor_id).toBe('hero');expect(body.location_id).toBe('gate');expect(body.revision).toBe(String(revision));
      if(body.object_id){expect(body).toEqual({actor_id:'hero',location_id:'gate',revision:String(revision),object_id:'known',mode:'open'});flame=body.mode;}
      else{expect(body.whole_scene).toBe(true);mode=body.mode;}
      writes++;revision++;
      return r.fulfill({json:{kind:'weather-ruling',mode:body.mode,reason:mode==='heavy-rain'?'Extinguished 1 declared open flame.':mode==='heavy-snow'?'Heavy snow; flames stay lit.':'Exposure recorded.'}});
    });
    await page.route(root+'/character/action-preview?*',r=>r.fulfill({json:{intent:{actor_id:'hero',kind:'ability-check',skill:'perception',ability:'wisdom'},available:true,rules_version:'srd-5.2.1',expected_revision:'weather-check',costs:[],options:['Whole-scene heavy-rain: Disadvantage on all Wisdom (Perception) checks.'],targets:[],cost_status:'free',source_ids:[]}}));
    await page.route(root+'/action?*',r=>{if(saved)recovered++;return r.fulfill({json:saved?{result:saved}:null});});
    await page.route(root+'/action/confirm',r=>{
      const request=r.request().postDataJSON();expect(request.intent.skill).toBe('perception');posts++;
      saved={action_id:request.action_id,turn_number:4,narrative:'Perception check with Disadvantage.',combat_active:false,state_changes:[],resolution_events:[]};
      return r.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
    await page.getByRole('button',{name:'GM rulings'}).click();
    const form=page.getByRole('region',{name:'GM rulings'});
    await form.getByLabel('Ruling for Mira').selectOption('scene-weather');
    await expect(form.getByRole('option',{name:'Heavy rain',exact:true})).toBeDisabled();
    await form.getByLabel('Ruling for Mira').selectOption('flame-exposure');
    const classify=async()=>{
      await form.getByLabel('Known burning object').selectOption('known');
      await form.getByLabel('Actual exposure').selectOption('open');
      await form.getByRole('button',{name:'Review ruling'}).click();
      await expect(form).toContainText('Known crate as open');
    };
    await classify();await form.getByRole('button',{name:'Cancel ruling'}).click();expect(writes).toBe(0);
    await classify();await form.getByRole('button',{name:'Confirm ruling'}).click();
    await expect(form.getByLabel('Known burning object')).toContainText('Known crate · open');
    await form.getByLabel('Ruling for Mira').selectOption('scene-weather');
    const weather=async(value:string)=>{
      await form.getByRole('combobox',{name:'Weather',exact:true}).selectOption(value);
      await form.getByLabel('Applies throughout the known scene').check();
      await form.getByRole('button',{name:'Review ruling'}).click();
      await form.getByRole('button',{name:'Confirm ruling'}).click();
      await expect(form).toContainText('Current precipitation: '+value);
    };
    await weather('heavy-snow');await expect(form).toContainText('flames stay lit');
    await weather('heavy-rain');await expect(form).toContainText('Extinguished 1 declared open flame');
    const actions=page.getByLabel('Character action');
    await actions.selectOption('skill:perception');await page.getByRole('button',{name:'Preview action',exact:true}).click();
    await expect(page.getByText(/Whole-scene heavy-rain: Disadvantage/)).toBeVisible();
    await page.getByRole('button',{name:'Confirm action',exact:true}).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await tab.click();await expect.poll(()=>recovered).toBeGreaterThan(0);
    await expect(page.getByRole('region',{name:'Saved action result'})).toContainText('Perception check with Disadvantage');
    expect(posts).toBe(1);expect(writes).toBe(3);expect(game.actions).toEqual([]);
 });
}
