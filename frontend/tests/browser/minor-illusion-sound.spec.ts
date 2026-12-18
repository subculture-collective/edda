
import { test,expect,signIn } from './fixtures';
import { character,campaign } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};

for(const width of [1440,390]){
 test(`Minor Illusion sound, distinct observer Study and recovery at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  let rulings=0,casts=0,studies=0;
  let saved:unknown=null;
  const observer='916a22f8-4fd4-47d9-9f63-4cdcf9e01c91';
  const spell={id:'minor-illusion',label:'Minor Illusion',known:true,prepared:true,playable:true,components:['somatic','material'],components_available:true,source_id:'spell',slot_levels:[],choice_required:true,choices:[{id:'sound',label:'Sound'}]};
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[]}}));
  await page.route(root+'/character/minor-illusion',r=>{
   rulings++;
   expect(r.request().postDataJSON()).toEqual({actor_id:'hero',ruling:{scene:'gate',point:'Old archway',sound:'Intermittent bell',volume:'loud',distance_feet:30,clear_path:true,pattern:'discrete',offsets:[0,30,59],observers:[observer]}});
   return r.fulfill({status:204});
  });
  await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams;const entry=q.get('entry_id');const study=entry==='study-audible-sound';
   if(study)expect(q.get('actor_id')).toBe(observer);
   return r.fulfill({json:{intent:{actor_id:study?observer:'hero',kind:study?'ability-check':'spell-cast',entry_id:entry},rules_version:'srd-5.2.1',expected_revision:study?'study':'cast',available:entry==='minor-illusion:sound'||study,reason:'',targets:study?[]:[{id:'hero',label:'Known point (your spell)'}],options:study?['You hear a loud sound at Old archway: Intermittent bell.','Use a Study action: Intelligence (Investigation).']:['One-minute sound; no slot.'],costs:[{resource_id:study?'action':'magic-action',amount:1}],cost_status:'requires-adjudication',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();
   if(req.intent.entry_id==='minor-illusion:sound'){
    casts++;expect(req.intent.actor_id).toBe('hero');expect(req.intent.slot_level??0).toBe(0);
    return r.fulfill({json:{action_id:req.action_id,turn_number:2,narrative:'One-minute sound created.',combat_active:false,state_changes:[],resolution_events:[]}});
   }
   studies++;expect(req.intent).toEqual({actor_id:observer,kind:'ability-check',entry_id:'study-audible-sound'});expect(req.target_id).toBeUndefined();
   saved={action_id:req.action_id,turn_number:3,narrative:'You discern the illusion. Its sound becomes faint for you alone.',combat_active:false,state_changes:[],resolution_events:[]};
   return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const region=page.getByRole('region',{name:'Illusory sound controls'});
  await region.getByRole('button',{name:'Sound rulings and Study'}).click();
  await region.getByText('Authorize a Minor Illusion sound').click();
  await region.getByLabel('Point',{exact:true}).fill('Old archway');
  await region.getByLabel('Sound description').fill('Intermittent bell');
  await region.getByLabel('Volume').selectOption('loud');
  await region.getByLabel('Distance from caster (feet)').fill('30');
  await region.getByLabel('Clear path to the chosen point').check();
  await region.getByLabel('Sound pattern').selectOption('discrete');
  await region.getByLabel('Sound offsets').fill('0,30,59');
  await region.getByLabel('Audible owned observer IDs').fill(observer);
  await region.getByRole('button',{name:'Review sound ruling'}).click();
  await region.getByRole('button',{name:'Cancel sound ruling'}).click();expect(rulings).toBe(0);
  await region.getByRole('button',{name:'Review sound ruling'}).click();await region.getByRole('button',{name:'Confirm sound ruling'}).click();
  await expect(region.getByText('Sound ruling recorded.')).toBeVisible();expect(rulings).toBe(1);
  await page.getByLabel('Character action').selectOption('spell-cast:minor-illusion');
  await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('hero');
  await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect.poll(()=>casts).toBe(1);
  await region.getByLabel('Study observer ID').fill(observer);
  await region.getByRole('button',{name:'Preview sound Study'}).click();
  await expect(region).toContainText('Intermittent bell');
  await region.getByRole('button',{name:'Cancel sound Study'}).click();expect(studies).toBe(0);
  await region.getByRole('button',{name:'Preview sound Study'}).click();
  await region.getByRole('button',{name:'Confirm sound Study'}).click();
  await expect(region.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(region).toContainText('Its sound becomes faint for you alone');expect(studies).toBe(1);
  expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
