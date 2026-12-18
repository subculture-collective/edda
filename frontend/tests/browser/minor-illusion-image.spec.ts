
import { test,expect,signIn } from './fixtures';
import { character,campaign } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Minor Illusion static image, physical contact and private recovery at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  let rulings=0,casts=0,contacts=0;
  let saved:unknown=null;
  const observer='916a22f8-4fd4-47d9-9f63-4cdcf9e01c91';
  const other='aab22bd2-450d-4aee-ac7b-4a39cb0c6f16';
  const spell={id:'minor-illusion',label:'Minor Illusion',known:true,prepared:true,playable:true,components:['somatic','material'],components_available:true,source_id:'spell',slot_levels:[],choice_required:true,choices:[{id:'sound',label:'Sound'},{id:'image',label:'Image'}]};
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[]}}));
  await page.route(root+'/character/minor-illusion',r=>{
   rulings++;
   expect(r.request().postDataJSON()).toEqual({actor_id:'hero',ruling:{scene:'gate',point:'Alcove',sound:'',volume:'',distance_feet:30,clear_path:true,pattern:'',offsets:[],observers:[observer,other],image:{object:'chest',dimensions_feet:[5,5,5],touch_observers:[observer]}}});
   return r.fulfill({status:204});
  });
  await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams;const entry=q.get('entry_id');const touch=q.get('kind')==='interact-visible-object';const study=entry==='study-visible-object';
   const observing=touch||study;
   if(observing)expect(q.get('actor_id')).toBe(touch?observer:other);
   return r.fulfill({json:{intent:touch?{actor_id:observer,kind:'interact-visible-object'}:{actor_id:study?other:'hero',kind:study?'ability-check':'spell-cast',entry_id:entry},rules_version:'srd-5.2.1',expected_revision:touch?'touch':study?'study':'cast',available:entry==='minor-illusion:image'||observing,reason:'',targets:observing?[]:[{id:'hero',label:'Known point (your spell)'}],options:observing?['You see a chest at the Alcove.',touch?'Physically touch the explicitly reachable object.':'Use one Investigation Study action.']:['One-minute image; no sound or light.'],costs:[{resource_id:touch?'object-interaction':study?'action':'magic-action',amount:1}],cost_status:'requires-adjudication',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();
   if(req.intent.entry_id==='minor-illusion:image'){
    casts++;expect(req.intent.actor_id).toBe('hero');expect(req.intent.slot_level??0).toBe(0);
    return r.fulfill({json:{action_id:req.action_id,turn_number:2,narrative:'One-minute object image created.',combat_active:false,state_changes:[],resolution_events:[]}});
   }
   contacts++;expect(req.intent).toEqual({actor_id:observer,kind:'interact-visible-object'});expect(req.target_id).toBeUndefined();
   saved={action_id:req.action_id,turn_number:3,narrative:'Your hand passes through. The image becomes faint for you alone.',combat_active:false,state_changes:[],resolution_events:[]};
   return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const region=page.getByRole('region',{name:'Illusory sound controls'});
  await region.getByRole('button',{name:'Sound rulings and Study'}).click();
  await region.getByText('Authorize a Minor Illusion sound or image').click();
  await region.getByLabel('Illusion mode').selectOption('image');
  await region.getByLabel('Point',{exact:true}).fill('Alcove');
  await region.getByLabel('Distance from caster (feet)').fill('30');
  await region.getByLabel('Clear path to the chosen point').check();
  for(const k of ['x','y','z'])await region.getByLabel('Image dimension '+k+' (feet)').fill('5');
  await region.getByLabel('Visible owned observer IDs').fill(observer+','+other);
  await region.getByLabel('Explicitly reachable observer IDs').fill(observer);
  await region.getByRole('button',{name:'Review image ruling'}).click();
  await region.getByRole('button',{name:'Cancel image ruling'}).click();expect(rulings).toBe(0);
  await region.getByRole('button',{name:'Review image ruling'}).click();await region.getByRole('button',{name:'Confirm image ruling'}).click();
  await expect(region.getByText('Sound ruling recorded.')).toBeVisible();expect(rulings).toBe(1);
  await page.getByLabel('Character action').selectOption('spell-cast:minor-illusion');
  await page.getByLabel('Spell option').selectOption('image');
  await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();await page.getByLabel('Spell target').selectOption('hero');
  await page.getByRole('button',{name:'Confirm action',exact:true}).click();await expect.poll(()=>casts).toBe(1);
  await region.getByLabel('Observation choice').selectOption('image');await region.getByLabel('Study observer ID').fill(other);
  await region.getByRole('button',{name:'Preview image Study'}).click();await expect(region).toContainText('Investigation Study action');await region.getByRole('button',{name:'Cancel image Study'}).click();
  await region.getByLabel('Observation choice').selectOption('touch');await region.getByLabel('Study observer ID').fill(observer);
  await region.getByRole('button',{name:'Preview image interaction'}).click();await expect(region).toContainText('Physically touch');
  await region.getByRole('button',{name:'Cancel image interaction'}).click();expect(contacts).toBe(0);
  await region.getByRole('button',{name:'Preview image interaction'}).click();await region.getByRole('button',{name:'Confirm image interaction'}).click();
  await expect(region.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(region).toContainText('image becomes faint for you alone');expect(contacts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
