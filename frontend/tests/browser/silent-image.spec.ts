
import { test,expect,signIn } from './fixtures';
import { character,campaign } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Silent Image visual source, slotless move and observer recovery at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  const first='916a22f8-4fd4-47d9-9f63-4cdcf9e01c91',second='aab22bd2-450d-4aee-ac7b-4a39cb0c6f16';
  let ruling=0,movementRuling=0,initial=0,moves=0,contacts=0,cast='';
  const saved=new Map<string,unknown>();
  const spell={id:'silent-image',label:'Silent Image',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[1,2],choices:[{id:'move-silent-image',label:'Move the live visual image',slotless:true}]};
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[]}}));
  const depiction=(point:string,appearance:string,clear:boolean)=>({scene:'gate',point,distance_feet:60,clear_path:clear,visible:false,kind:'creature',dimensions_feet:[15,15,15],appearance,sound:'',smell:'',temperature:'',spell:'silent-image',observers:[first,second],touch_observers:[second]});
  await page.route(root+'/character/silent-image',r=>{ruling++;expect(r.request().postDataJSON()).toEqual({actor_id:'hero',ruling:depiction('Old doorway','A standing figure',true)});return r.fulfill({status:204})});
  await page.route(root+'/character/silent-image-move',r=>{movementRuling++;expect(r.request().postDataJSON()).toEqual({actor_id:'hero',ruling:{cast_id:cast,from_action_id:cast,prior_point:'Old doorway',destination:depiction('New alcove','The figure seems to walk',false)}});return r.fulfill({status:204})});
  await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams,entry=q.get('entry_id'),touch=q.get('kind')==='interact-silent-depiction',study=entry==='study-silent-depiction',obs=touch||study;
   const slot=q.get('slot_level')?Number(q.get('slot_level')):0;
   if(obs)expect(q.get('actor_id')).toBe(touch?second:first);
   return r.fulfill({json:{intent:touch?{actor_id:second,kind:'interact-silent-depiction'}:{actor_id:study?first:'hero',kind:study?'ability-check':'spell-cast',entry_id:entry,...(slot?{slot_level:slot}:{})},rules_version:'srd-5.2.1',expected_revision:obs?'observe':'cast',available:entry==='silent-image'||entry==='silent-image:move-silent-image'||obs,reason:'',targets:obs?[]:[{id:'hero',label:'Your depiction'}],options:obs?['You see a figure at New alcove.',touch?'Physical interaction; no roll.':'Investigation Study action.']:['Visual image only; ten-minute concentration.'],costs:[{resource_id:touch?'object-interaction':study?'action':'magic-action',amount:1}],cost_status:'requires-adjudication',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>{const id=new URL(r.request().url()).searchParams.get('action_id')??'';return r.fulfill({json:saved.has(id)?{result:saved.get(id)}:null})});
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();
   if(req.intent.entry_id==='silent-image'){
    initial++;cast=req.action_id;expect(req.intent.slot_level).toBe(1);
    return r.fulfill({json:{action_id:req.action_id,turn_number:2,narrative:'Visual-only image created.',combat_active:false,state_changes:[],resolution_events:[]}});
   }
   if(req.intent.entry_id==='silent-image:move-silent-image'){
    moves++;expect(req.intent).toEqual({actor_id:'hero',kind:'spell-cast',entry_id:'silent-image:move-silent-image'});
    saved.set(req.action_id,{action_id:req.action_id,turn_number:3,narrative:'Visual-only image moves.',combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Silent Image',outcome:'Image moves.',details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'silent-image',label:'Silent Image',slot_level:0,slots_before:2,slots_after:2,time_before:0,time_after:0,results:[{target:'Depiction',outcome:'Original concentration remains unchanged.'}],reason:'Image moves.',source_ids:[]}}}]});
   }else{
    contacts++;expect(req.intent).toEqual({actor_id:second,kind:'interact-silent-depiction'});
    saved.set(req.action_id,{action_id:req.action_id,turn_number:4,narrative:'Your hand passes through the image; you see through it, while other observers do not.',combat_active:false,state_changes:[],resolution_events:[]});
   }
   return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const region=page.getByRole('region',{name:'Silent Image controls'});
  await region.getByRole('button',{name:'Silent Image rulings and observation'}).click();await region.getByText('Authorize a Silent Image depiction').click();
  const fill=async(point:string,appearance:string)=>{
   await region.getByLabel('Image point',{exact:true}).fill(point);await region.getByLabel('Distance from caster (feet)').fill('60');
   await region.getByLabel('Depiction kind').selectOption('creature');
   for(const k of ['x','y','z'])await region.getByLabel('Depiction dimension '+k+' (feet)').fill('15');
   await region.getByLabel('Appearance').fill(appearance);await region.getByLabel('Authorized visual observer IDs').fill(first+','+second);await region.getByLabel('Explicitly reachable observer IDs').fill(second);
   await expect(region.getByLabel('Sound (or none)')).toHaveCount(0);await expect(region.getByLabel('Smell (or none)')).toHaveCount(0);await expect(region.getByLabel('Apparent nonharmful temperature')).toHaveCount(0);
  };
  await fill('Old doorway','A standing figure');await region.getByLabel('Clear path',{exact:true}).check();
  await region.getByRole('button',{name:'Review Silent Image ruling'}).click();await region.getByRole('button',{name:'Cancel Silent Image ruling'}).click();expect(ruling).toBe(0);
  await region.getByRole('button',{name:'Review Silent Image ruling'}).click();await region.getByRole('button',{name:'Confirm Silent Image ruling'}).click();await expect(region.getByText('Silent Image ruling recorded.')).toBeVisible();
  await page.getByLabel('Character action').selectOption('spell-cast:silent-image');await page.getByLabel('Spell slot level').selectOption('1');
  await page.getByRole('button',{name:'Preview action',exact:true}).click();await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();await expect.poll(()=>initial).toBe(1);
  await region.getByLabel('Depiction ruling mode').selectOption('move');await region.getByLabel('Original cast ID').fill(cast);await region.getByLabel('Latest committed action ID').fill(cast);await region.getByLabel('Current image point').fill('Old doorway');
  await expect(region.getByLabel('Current distance from image (feet)')).toHaveCount(0);
  await fill('New alcove','The figure seems to walk');await region.getByLabel('Clear path',{exact:true}).uncheck();
  await region.getByRole('button',{name:'Review Silent Image ruling'}).click();await region.getByRole('button',{name:'Confirm Silent Image ruling'}).click();await expect.poll(()=>movementRuling).toBe(1);
  await page.getByLabel('Character action').selectOption('spell-cast:silent-image');await page.getByLabel('Spell option').selectOption('move-silent-image');await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Original concentration remains unchanged.');
  await region.getByRole('button',{name:'Silent Image rulings and observation'}).click();await region.getByLabel('Observation mode').selectOption('study');await region.getByLabel('Owned observer ID').fill(first);
  await region.getByRole('button',{name:'Preview depiction Study'}).click();await expect(region).toContainText('Investigation Study action');await region.getByRole('button',{name:'Cancel depiction Study'}).click();
  await region.getByLabel('Observation mode').selectOption('touch');await region.getByLabel('Owned observer ID').fill(second);await region.getByRole('button',{name:'Preview depiction interaction'}).click();await region.getByRole('button',{name:'Confirm depiction interaction'}).click();await expect(region.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(region).toContainText('you see through it, while other observers do not');
  expect(initial).toBe(1);expect(moves).toBe(1);expect(contacts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
