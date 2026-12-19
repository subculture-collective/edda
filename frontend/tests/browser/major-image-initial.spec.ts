
import { test,expect,signIn } from './fixtures';
import { character,campaign } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Major Image source cast, authorized sensory observation and reconnect at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  const observer='916a22f8-4fd4-47d9-9f63-4cdcf9e01c91';
  let rulings=0,casts=0,observes=0;
  let saved:unknown=null;
  const spell={id:'major-image',label:'Major Image',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[3,4]};
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[]}}));
  await page.route(root+'/character/major-image',r=>{
   rulings++;expect(r.request().postDataJSON()).toEqual({actor_id:'hero',ruling:{scene:'gate',point:'Archway',distance_feet:120,clear_path:true,visible:true,kind:'phenomenon',dimensions_feet:[20,20,20],appearance:'Golden blaze',sound:'Crackling wood',smell:'Cedar smoke',temperature:'warm',observers:[observer]}});
   return r.fulfill({status:204});
  });
  await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams;const observe=q.get('kind')==='observe-scene-image';
   if(observe){observes++;expect(q.get('actor_id')).toBe(observer);}
   const slot=q.get('slot_level')?Number(q.get('slot_level')):3;
   return r.fulfill({json:{intent:observe?{actor_id:observer,kind:'observe-scene-image'}:{actor_id:'hero',kind:'spell-cast',entry_id:q.get('entry_id'),slot_level:slot},rules_version:'srd-5.2.1',expected_revision:observe?'observe':'cast',available:!observe&&(slot===3||slot===4),reason:observe?'Current sensory observation only; nothing is rolled or committed.':'',targets:observe?[]:[{id:'hero',label:'Known point (your spell)'}],options:observe?['At Archway you see Golden blaze.','You hear Crackling wood.','You smell Cedar smoke.','The apparent temperature is warm.']:slot===4?['This image lasts until dispelled, without Concentration. The 20-foot cube limit still applies.']:['Ten-minute concentration; 20-foot cube maximum.'],costs:observe?[]:[{resource_id:'magic-action',amount:1}],cost_status:'requires-adjudication',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();casts++;
   expect(req.intent).toEqual({actor_id:'hero',kind:'spell-cast',entry_id:'major-image',slot_level:4});expect(req.target_id).toBe('hero');
   saved={action_id:req.action_id,turn_number:2,narrative:'Major Image appears until dispelled, without Concentration.',combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Major Image',outcome:'Depiction appears.',details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'major-image',label:'Major Image',slot_level:4,slots_before:3,slots_after:2,time_before:0,time_after:0,results:[{target:'Depiction',outcome:'Until dispelled, without Concentration; no physical damage.'}],reason:'Depiction appears.',source_ids:[]}}}]};
   return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const region=page.getByRole('region',{name:'Major Image controls'});
  await region.getByRole('button',{name:'Major Image rulings and observation'}).click();
  await region.getByText('Authorize a Major Image depiction').click();
  await region.getByLabel('Image point').fill('Archway');
  await region.getByLabel('Distance from caster (feet)').fill('120');
  await region.getByLabel('Clear path',{exact:true}).check();await region.getByLabel('Caster can see the point').check();
  await region.getByLabel('Depiction kind').selectOption('phenomenon');
  for(const k of ['x','y','z'])await region.getByLabel('Depiction dimension '+k+' (feet)').fill('20');
  await region.getByLabel('Appearance').fill('Golden blaze');await region.getByLabel('Sound (or none)').fill('Crackling wood');await region.getByLabel('Smell (or none)').fill('Cedar smoke');await region.getByLabel('Apparent nonharmful temperature').selectOption('warm');
  await region.getByLabel('Authorized sensory observer IDs').fill(observer);
  await region.getByRole('button',{name:'Review Major Image ruling'}).click();await region.getByRole('button',{name:'Cancel Major Image ruling'}).click();expect(rulings).toBe(0);
  await region.getByRole('button',{name:'Review Major Image ruling'}).click();await region.getByRole('button',{name:'Confirm Major Image ruling'}).click();await expect(region.getByText('Major Image ruling recorded.')).toBeVisible();
  await page.getByLabel('Character action').selectOption('spell-cast:major-image');
  await page.getByLabel('Spell slot level').selectOption('3');await page.getByRole('button',{name:'Preview action',exact:true}).click();await expect(page.getByText('Ten-minute concentration; 20-foot cube maximum.')).toBeVisible();
  await page.getByLabel('Spell slot level').selectOption('4');await page.getByRole('button',{name:'Preview action',exact:true}).click();await expect(page.getByText('This image lasts until dispelled, without Concentration. The 20-foot cube limit still applies.')).toBeVisible();
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Until dispelled, without Concentration; no physical damage.');
  await region.getByRole('button',{name:'Major Image rulings and observation'}).click();
  await region.getByLabel('Owned observer ID').fill(observer);
  await region.getByRole('button',{name:'Read scene depiction'}).click();await expect(region).toContainText('You smell Cedar smoke.');await expect(region).toContainText('temperature is warm');
  expect(casts).toBe(1);expect(observes).toBe(1);expect(rulings).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
