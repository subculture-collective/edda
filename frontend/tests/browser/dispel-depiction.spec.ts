import {test,expect,signIn} from './fixtures';
import {character,campaign} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};

for(const width of [1440,390]){
 test(`Known image ranging and Dispel receipt recovery at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  let rulings=0,posts=0;
  let saved:unknown=null;
  const intent={actor_id:'hero',kind:'spell-cast',entry_id:'dispel-magic',slot_level:3};
  const spell={id:'dispel-magic',label:'Dispel Magic',known:true,prepared:true,playable:true,components:['somatic','verbal'],components_available:true,source_id:'spell',slot_levels:[3]};
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'wisdom',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[]}}));
  await page.route(root+'/character/dispel-depiction',r=>{
   expect(r.request().postDataJSON()).toEqual({actor_id:'hero',source_actor_id:'known-actor',cast_id:'known-cast',location_id:'gate',distance_feet:120,clear_path:true});
   rulings++;
   return r.fulfill({status:204});
  });
  await page.route(root+'/character/action-preview?*',r=>r.fulfill({json:{intent,rules_version:'srd-5.2.1',expected_revision:'known-cast-current',available:true,targets:rulings?[{id:'known-cast',label:'Known Major Image effect',distance_feet:120,reach_feet:120}]:[],options:[],costs:[{resource_id:'spell-slot-3',amount:1}],cost_status:'fixture-only',source_ids:[]}}));
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();expect(req.intent).toEqual(intent);expect(req.target_id).toBe('known-cast');posts++;
   const reason='This Major Image ends.';
   saved={action_id:req.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Dispel Magic',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'dispel-magic',label:'Dispel Magic',slot_level:3,slots_before:1,slots_after:0,time_before:0,time_after:0,results:[{target:'Known Major Image effect',outcome:reason}],source_ids:[],reason}}}]};
   return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');
  const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  await page.getByRole('button',{name:'GM rulings',exact:true}).click();
  const region=page.getByRole('region',{name:'Known Major Image Dispel ruling'});
  await region.getByRole('button',{name:'Authorize known Major Image'}).click();
  await region.getByLabel('Image caster ID').fill('known-actor');
  await region.getByLabel('Image cast ID').fill('known-cast');
  await region.getByLabel('Distance to image (feet)').fill('121');
  await region.getByLabel('Clear path to the image').check();
  await region.getByRole('button',{name:'Review image ruling'}).click();
  await expect(region.getByRole('button',{name:'Confirm image ruling'})).toHaveCount(0);
  await region.getByLabel('Distance to image (feet)').fill('120');
  await region.getByRole('button',{name:'Review image ruling'}).click();
  await region.getByRole('button',{name:'Cancel image ruling'}).click();expect(rulings).toBe(0);
  await region.getByRole('button',{name:'Review image ruling'}).click();
  await region.getByRole('button',{name:'Confirm image ruling'}).click();
  await expect(region.getByRole('status')).toContainText('Image ruling recorded');
  const menu=page.getByLabel('Character action');
  await menu.selectOption('spell-cast:dispel-magic');
  const preview=page.getByRole('button',{name:'Preview action',exact:true});
  await preview.click();await page.getByLabel('Spell target').selectOption('known-cast');
  await menu.selectOption('');expect(posts).toBe(0);
  await menu.selectOption('spell-cast:dispel-magic');
  await preview.click();await page.getByLabel('Spell target').selectOption('known-cast');
  await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await tab.click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('This Major Image ends');
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
