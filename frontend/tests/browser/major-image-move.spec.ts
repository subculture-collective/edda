
import { test,expect,signIn } from './fixtures';
import { character,campaign } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Major Image paid move, independent observation and private recovery at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  const first='916a22f8-4fd4-47d9-9f63-4cdcf9e01c91',second='aab22bd2-450d-4aee-ac7b-4a39cb0c6f16',cast='80a65741-c4d0-47bc-a8db-86fa84b0e63c';
  let rulings=0,moves=0,contacts=0;
  const saved=new Map<string,unknown>();
  const spell={id:'major-image',label:'Major Image',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[3,4],choices:[{id:'move-image',label:'Move the live image (Magic action)',slotless:true}]};
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[]}}));
  await page.route(root+'/character/major-image-move',r=>{
   rulings++;expect(r.request().postDataJSON()).toEqual({actor_id:'hero',ruling:{cast_id:cast,from_action_id:cast,prior_point:'Old doorway',current_distance_feet:120,destination:{scene:'gate',point:'New alcove',distance_feet:120,clear_path:false,visible:false,kind:'creature',dimensions_feet:[6,4,3],appearance:'The figure walks',sound:'The figure says good evening',smell:'Cedar',temperature:'neutral',observers:[first,second],touch_observers:[second]}}});
   return r.fulfill({status:204});
  });
  await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams;const entry=q.get('entry_id');const touch=q.get('kind')==='interact-scene-depiction';const study=entry==='study-scene-depiction';const obs=touch||study;
   if(obs)expect(q.get('actor_id')).toBe(touch?second:first);
   if(entry==='major-image:move-image')expect(q.get('slot_level')).toBeNull();
   return r.fulfill({json:{intent:touch?{actor_id:second,kind:'interact-scene-depiction'}:{actor_id:study?first:'hero',kind:study?'ability-check':'spell-cast',entry_id:entry},rules_version:'srd-5.2.1',expected_revision:touch?'touch':study?'study':'move',available:entry==='major-image:move-image'||obs,reason:'',targets:obs?[]:[{id:'hero',label:'Your live depiction'}],options:obs?['You see the figure at New alcove.',touch?'Reachable physical interaction.':'Use one Investigation Study action.']:['Move the live image (Magic action; no slot).'],costs:[{resource_id:touch?'object-interaction':study?'action':'magic-action',amount:1}],cost_status:'requires-adjudication',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>{const id=new URL(r.request().url()).searchParams.get('action_id')??'';return r.fulfill({json:saved.has(id)?{result:saved.get(id)}:null})});
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();
   if(req.intent.entry_id==='major-image:move-image'){
    moves++;expect(req.intent).toEqual({actor_id:'hero',kind:'spell-cast',entry_id:'major-image:move-image'});expect(req.target_id).toBe('hero');
    saved.set(req.action_id,{action_id:req.action_id,turn_number:2,narrative:'Existing image moves; original concentration and slot remain.',combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Major Image',outcome:'Image moves.',details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'major-image',label:'Major Image',slot_level:0,slots_before:2,slots_after:2,time_before:0,time_after:0,results:[{target:'Depiction',outcome:'Original concentration remains unchanged.'}],reason:'Image moves.',source_ids:[]}}}]});
   }else{
    contacts++;expect(req.intent).toEqual({actor_id:second,kind:'interact-scene-depiction'});expect(req.target_id).toBeUndefined();
    saved.set(req.action_id,{action_id:req.action_id,turn_number:3,narrative:'Your hand passes through; you see through it and the other sensory qualities are faint to you alone.',combat_active:false,state_changes:[],resolution_events:[]});
   }
   return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const region=page.getByRole('region',{name:'Major Image controls'});
  await region.getByRole('button',{name:'Major Image rulings and observation'}).click();
  await region.getByText('Authorize a Major Image depiction').click();
  await region.getByLabel('Depiction ruling mode').selectOption('move');
  await region.getByLabel('Original cast ID').fill(cast);await region.getByLabel('Latest committed action ID').fill(cast);
  await region.getByLabel('Current image point').fill('Old doorway');await region.getByLabel('Current distance from image (feet)').fill('120');
  await region.getByLabel('Image point',{exact:true}).fill('New alcove');await region.getByLabel('Distance from caster (feet)',{exact:true}).fill('120');
  await region.getByLabel('Depiction kind').selectOption('creature');
  for(const [k,n] of [['x','6'],['y','4'],['z','3']])await region.getByLabel('Depiction dimension '+k+' (feet)').fill(n);
  await region.getByLabel('Appearance').fill('The figure walks');await region.getByLabel('Sound (or none)').fill('The figure says good evening');await region.getByLabel('Smell (or none)').fill('Cedar');await region.getByLabel('Apparent nonharmful temperature').selectOption('neutral');
  await region.getByLabel('Authorized sensory observer IDs').fill(first+','+second);await region.getByLabel('Explicitly reachable observer IDs').fill(second);
  await region.getByRole('button',{name:'Review Major Image ruling'}).click();await region.getByRole('button',{name:'Cancel Major Image ruling'}).click();expect(rulings).toBe(0);
  await region.getByRole('button',{name:'Review Major Image ruling'}).click();await region.getByRole('button',{name:'Confirm Major Image ruling'}).click();await expect(region.getByText('Major Image ruling recorded.')).toBeVisible();
  await page.getByLabel('Character action').selectOption('spell-cast:major-image');await page.getByLabel('Spell option').selectOption('move-image');await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Original concentration remains unchanged.');
  await region.getByRole('button',{name:'Major Image rulings and observation'}).click();
  await region.getByLabel('Observation mode').selectOption('study');await region.getByLabel('Owned observer ID').fill(first);await region.getByRole('button',{name:'Preview depiction Study'}).click();await expect(region).toContainText('Investigation Study action');await region.getByRole('button',{name:'Cancel depiction Study'}).click();
  await region.getByLabel('Observation mode').selectOption('touch');await region.getByLabel('Owned observer ID').fill(second);await region.getByRole('button',{name:'Preview depiction interaction'}).click();await expect(region).toContainText('Reachable physical interaction');await region.getByRole('button',{name:'Cancel depiction interaction'}).click();expect(contacts).toBe(0);
  await region.getByRole('button',{name:'Preview depiction interaction'}).click();await region.getByRole('button',{name:'Confirm depiction interaction'}).click();await expect(region.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(region).toContainText('other sensory qualities are faint to you alone');
  expect(rulings).toBe(1);expect(moves).toBe(1);expect(contacts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
