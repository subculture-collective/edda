import {test,expect,signIn} from './fixtures';
import {campaign,character} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [390,1440]){
 test(`Stationary Flaming Sphere placement and cast recovery at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  const spell={id:'flaming-sphere',label:'Flaming Sphere',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[2],choices:[]};
  const intent={actor_id:'hero',kind:'spell-cast',entry_id:'flaming-sphere',slot_level:2};
  let rulings=0,casts=0,endings=0,saved:unknown=null;
  const stop={actor_id:"hero",kind:"concentration-end"};
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[],flaming_sphere_revision:'sphere-scene',flaming_sphere_objects:[{id:'crate',name:'Dry crate'}],flaming_sphere_targets:[{id:'rival',name:'Rival'}]}}));
  await page.route(root+'/rulings/flaming-sphere',r=>{
   expect(r.request().postDataJSON()).toEqual({actor_id:'hero',location_id:'gate',revision:'sphere-scene',distance_feet:60,diameter_feet:5,ground:true,unoccupied:true,clear_path:true,contacts:['crate'],light_targets:[{target_id:'rival',distance_feet:20}]});rulings++;return r.fulfill({status:204,body:''});
  });
  await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams;
   if(q.get('kind')===stop.kind)return r.fulfill({json:{intent:stop,expected_revision:'live-sphere',available:true,options:['End the sphere; no action or slot.'],targets:[],costs:[],source_ids:[],cost_status:'fixture-only'}});
   if(q.get('entry_id')!==intent.entry_id)return r.fulfill({json:{available:false,reason:'Other preview unavailable'}});
   expect(q.get('slot_level')).toBe('2');expect(q.get('kind')).toBe('spell-cast');
   return r.fulfill({json:{intent,rules_version:'srd-5.2.1',expected_revision:'sphere-cast',available:rulings===1,reason:'Actual GM unoccupied ground placement needed.',targets:[{id:'hero',label:'Mira (your sphere placement)'}],options:['5-foot-diameter sphere, Bright Light 20 feet and Dim Light 20 feet farther; no placement damage.'],costs:[{resource_id:'spell-slot-2',amount:1}],cost_status:'fixture-only',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  const reason='A five-foot-diameter sphere lights the ruled ground point. No placement damage.';
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();
   if(req.intent.kind===stop.kind){expect(req.intent).toEqual(stop);expect(req.target_id).toBeUndefined();endings++;saved={action_id:req.action_id,turn_number:4,narrative:'Flaming Sphere concentration ended voluntarily.',combat_active:false,state_changes:[],resolution_events:[]};return r.abort('failed');}
   expect(req.intent).toEqual(intent);expect(req.target_id).toBe('hero');casts++;
   saved={action_id:req.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Flaming Sphere',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'flaming-sphere',label:'Flaming Sphere',slot_level:2,slots_before:3,slots_after:2,time_before:28800,time_after:28806,results:[{target:'Ruled ground',outcome:reason}],reason,source_ids:[]}}}]};return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  await page.getByRole('button',{name:'GM rulings'}).click();const gm=page.getByRole('region',{name:'GM rulings'});await gm.getByLabel('Ruling for Mira').selectOption('flaming-sphere');
  const review=async()=>{await gm.getByLabel('Sphere centre distance from caster in feet').fill('60');await gm.getByLabel('The sphere is on actual ground').check();await gm.getByLabel('The ground space is unoccupied').check();await gm.getByLabel('A clear path to the point is adjudicated').check();await gm.getByLabel('Touches Dry crate').check();await gm.getByLabel('Sphere distance to Rival in feet').fill('20');await gm.getByRole('button',{name:'Review ruling'}).click();};
  await review();await gm.getByRole('button',{name:'Cancel ruling'}).click();expect(rulings).toBe(0);
  await review();await gm.getByRole('button',{name:'Confirm ruling'}).click();await expect(gm).toContainText('Ruling recorded.');expect(rulings).toBe(1);
  await page.getByLabel('Character action').selectOption('spell-cast:flaming-sphere');await page.getByLabel('Spell slot level').selectOption('2');
  await page.getByRole('button',{name:'Preview action',exact:true}).click();await expect(page.getByLabel('Spell target')).toBeVisible();expect(casts).toBe(0);
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await tab.click();await expect(page.getByLabel('Saved spell receipt').first()).toContainText(reason);expect(casts).toBe(1);
  await page.getByLabel('Character action').selectOption(stop.kind);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  expect(endings).toBe(0);
  await expect(page.getByText('End the sphere; no action or slot.')).toBeVisible();
  await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await tab.click();
  if(width===390)await page.getByRole('tab',{name:'Play',exact:true}).click();
  await expect(page.getByText('Flaming Sphere concentration ended voluntarily.').first()).toBeVisible();
  expect(endings).toBe(1);expect(game.actions).toEqual([]);
 });
}
