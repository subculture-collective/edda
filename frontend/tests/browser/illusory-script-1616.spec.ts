import {test,expect,signIn} from './fixtures';
import {character,campaign} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Known Script effect and private reading at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  const original='PRIVATE ACTUAL SCRIPT';
  let rulings=0,posts=0,erased=false;
  let saved:unknown=null;
  const intent={actor_id:'hero',kind:'spell-cast',entry_id:'dispel-magic',slot_level:3};
  const spell={id:'dispel-magic',label:'Dispel Magic',known:true,prepared:true,playable:true,components:['somatic','verbal'],components_available:true,source_id:'spell',slot_levels:[3]};
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'wisdom',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:!erased&&rulings?[{id:'illusory-script-read:paper',label:'Illusory Script reading (Paper): '+original,source_id:'srd-5.2.1:content/spells/illusory-script',playable:false}]:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[]}}));
  await page.route(root+'/character/illusory-script-read',r=>{
   expect(r.request().postDataJSON()).toEqual({actor_id:'hero',ruling:{profile:'illusory-script-read-v1',location_id:'gate',item_id:'paper',readable:true,distance_feet:120,clear_path:true,effect_known:true}});
   rulings++;return r.fulfill({status:204});
  });
  await page.route(root+'/character/action-preview?*',r=>r.fulfill({json:{intent,rules_version:'srd-5.2.1',expected_revision:'script-effect',available:true,reason:'',targets:[{id:'hero',label:'Mira (self)'},...(!erased&&rulings?[{id:'paper',label:'Paper (Illusory Script effect)',distance_feet:120,reach_feet:120}]:[])],options:['Known specific effect within 120 feet.'],costs:[{resource_id:'spell-slot-3',amount:1}],cost_status:'fixture-only',source_ids:[]}}));
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();expect(req.intent).toEqual(intent);expect(req.target_id).toBe('paper');
   posts++;erased=true;
   const reason='Both original and illusory writing disappear; the physical material remains.';
   saved={action_id:req.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Dispel Magic',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'dispel-magic',label:'Dispel Magic',slot_level:3,slots_before:3,slots_after:2,time_before:0,time_after:0,results:[{target:'Paper',outcome:reason}],source_ids:[],reason}}}]};
   return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  await page.getByRole('button',{name:'GM rulings',exact:true}).click();
  const region=page.getByRole('region',{name:'Illusory Script reading ruling'});
  await region.getByRole('button',{name:'Illusory Script reading',exact:true}).click();
  await region.getByLabel('Known written item ID').fill('paper');
  await region.getByLabel('Measured reading distance (feet)').fill('120');
  await region.getByLabel('Actually physically readable').check();
  await region.getByLabel('Clear path to the writing').check();await region.getByLabel('Specific magical effect known to actor').check();
  await region.getByRole('button',{name:'Review reading ruling'}).click();
  await region.getByRole('button',{name:'Cancel reading ruling'}).click();expect(rulings).toBe(0);
  await region.getByRole('button',{name:'Review reading ruling'}).click();await region.getByRole('button',{name:'Confirm reading ruling'}).click();
  await expect(region.getByText('Reading ruling recorded.')).toBeVisible();
  await expect(page.getByRole('paragraph').filter({hasText:original})).toBeVisible();
  const menu=page.getByLabel('Character action');
  await menu.selectOption('spell-cast:dispel-magic');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('paper');await menu.selectOption('');expect(posts).toBe(0);
  await menu.selectOption('spell-cast:dispel-magic');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('paper');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await tab.click();await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Both original and illusory writing disappear');
  await expect(page.getByText(original,{exact:false})).toHaveCount(0);
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
