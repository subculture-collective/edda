import {test,expect,signIn} from './fixtures';
import {character,campaign} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Sunburst source overlap and confirmation recovery at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  let rulings=0,posts=0,centers:number|undefined;
  let saved:unknown=null;
  const intent={actor_id:'hero',kind:'spell-cast',entry_id:'sunburst',slot_level:9};
  const spell={id:'sunburst',label:'Sunburst',known:true,prepared:true,playable:true,components:['somatic','verbal','material'],components_available:true,source_id:'spell',slot_levels:[9]};
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[],...(!saved?{sunburst_overlap_revision:'actual-dark-source',sunburst_darkness_slot:8}:{})}}));
  await page.route(root+'/rulings/sunburst-overlap',r=>{
   const req=r.request().postDataJSON();
   expect(req).toEqual({actor_id:'hero',location_id:'gate',revision:'actual-dark-source',center_distance_feet:req.center_distance_feet});
   centers=req.center_distance_feet;rulings++;
   return r.fulfill({status:204});
  });
  await page.route(root+'/character/action-preview?*',r=>r.fulfill({json:{intent,rules_version:'srd-5.2.1',expected_revision:'sunburst-confirm',available:centers===45,reason:centers===46?'Sunburst partially crosses this Darkness sphere. Clipped remaining darkness needs a separate area owner; no cast is offered.':'',targets:[{id:'hero',label:'Ruled area'}],options:centers===45?['Current own Darkness sphere is contained. Sunburst has no darkness spell-level limit.']:[],costs:centers===45?[{resource_id:'spell-slot-9',amount:1}]:[],cost_status:'fixture-only',source_ids:[]}}));
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{
    const req=r.request().postDataJSON();expect(req.intent).toEqual(intent);expect(req.target_id).toBe('hero');expect(centers).toBe(45);posts++;
    const reason='The fully contained spell-created Darkness ends (original slot 8, no spell-level cap). Nonspell darkness and unrelated effects are unchanged.';
    saved={action_id:req.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Sunburst',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'sunburst',label:'Sunburst',slot_level:9,slots_before:1,slots_after:0,time_before:0,time_after:0,results:[{target:'Sunburst',outcome:reason}],source_ids:[],reason}}}]};
    return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  await page.getByRole('button',{name:'GM rulings',exact:true}).click();
  const region=page.getByRole('region',{name:'Sunburst Darkness overlap'});
  await expect(region).toContainText('slot 8');
  const input=region.getByLabel('Measured center separation (feet)');
  await input.fill('46');await region.getByRole('button',{name:'Review Sunburst overlap'}).click();await expect(region).toContainText('Partial crossing');
  await region.getByRole('button',{name:'Cancel Sunburst overlap'}).click();expect(rulings).toBe(0);
  await region.getByRole('button',{name:'Review Sunburst overlap'}).click();await region.getByRole('button',{name:'Confirm Sunburst overlap'}).click();
  await expect(region).toContainText('Overlap ruling recorded');
  const menu=page.getByLabel('Character action');
  await menu.selectOption('spell-cast:sunburst');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect(page.getByText('Sunburst partially crosses this Darkness sphere.',{exact:false})).toBeVisible();
  expect(posts).toBe(0);
  await menu.selectOption('');
  await input.fill('45');await region.getByRole('button',{name:'Review Sunburst overlap'}).click();await expect(region).toContainText('wholly inside');
  await region.getByRole('button',{name:'Confirm Sunburst overlap'}).click();await expect(region).toContainText('Overlap ruling recorded');
  await menu.selectOption('spell-cast:sunburst');await page.getByRole('button',{name:'Preview action',exact:true}).click();await page.getByLabel('Spell target').selectOption('hero');await menu.selectOption('');expect(posts).toBe(0);
  await menu.selectOption('spell-cast:sunburst');await page.getByRole('button',{name:'Preview action',exact:true}).click();await page.getByLabel('Spell target').selectOption('hero');
  await page.getByRole('button',{name:'Confirm action',exact:true}).click();await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await tab.click();await expect(page.getByLabel('Saved spell receipt').first()).toContainText('original slot 8, no spell-level cap');
  expect(rulings).toBe(2);expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
