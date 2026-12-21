import {test,expect,signIn} from './fixtures';
import {character,campaign} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};

for(const width of [1440,390]){
 test(`Spectral pack confirmed placement and durable cast at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  let rulings=0,posts=0;let saved:unknown=null;
  const intent={actor_id:'hero',kind:'spell-cast',entry_id:'conjure-animals',slot_level:3};
  const spell={id:'conjure-animals',label:'Conjure Animals',known:true,prepared:true,playable:true,components:['somatic','verbal'],components_available:true,source_id:'spell',slot_levels:[3]};
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'wisdom',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'glade',exits:[],spectral_pack_revision:'actual-position',...(saved?{spectral_pack_cast:'pack-cast',spectral_pack_creatures:[{id:'rival',name:'Rival'}]}:{})}}));
  await page.route(root+'/rulings/spectral-pack',r=>{
   const common={actor_id:'hero',location_id:'glade',revision:'actual-position'};
   const seen={visible:true,unoccupied:true,clear_path:true};
   const later=rulings===1?{...common,cast_id:'pack-cast',distance_feet:6}:{...common,cast_id:'pack-cast',distance_feet:10,travel_feet:30,creature_ids:['rival'],...seen};
   expect(r.request().postDataJSON()).toEqual(saved?later:{...common,form:'birds',distance_feet:5,...seen});rulings++;
   return r.fulfill({status:204});
  });
  await page.route(root+'/character/action-preview?*',r=>r.fulfill({json:{intent,rules_version:'srd-5.2.1',expected_revision:'known-pack-current',available:rulings>0,targets:rulings?[{id:'hero',label:'Ruled placement'}]:[],options:[],costs:[{resource_id:'spell-slot-3',amount:1}],cost_status:'fixture-only',source_ids:[]}}));
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();expect(req.intent).toEqual(intent);expect(req.target_id).toBe('hero');posts++;
   const reason='One Large intangible pack appears.';
   saved={action_id:req.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Conjure Animals',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'conjure-animals',label:'Conjure Animals',slot_level:3,slots_before:1,slots_after:0,time_before:0,time_after:0,results:[{target:'Spectral pack',outcome:reason}],source_ids:[],reason}}}]};
   return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');
  const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  const open=async()=>{
   await page.getByRole('button',{name:'GM rulings',exact:true}).click();
   const region=page.getByRole('region',{name:'Conjure Animals spectral pack'});
   await region.getByRole('button',{name:'Spectral pack ruling'}).click();
   return region;
  };
  const region=await open();
  await region.getByLabel('Pack distance (feet)').fill('5');
  await region.getByLabel('Appearance').selectOption('birds');
  await region.getByLabel('Space is visible, clear and unoccupied').check();
  await region.getByRole('button',{name:'Review pack ruling'}).click();
  await region.getByRole('button',{name:'Cancel pack ruling'}).click();expect(rulings).toBe(0);
  await region.getByRole('button',{name:'Review pack ruling'}).click();
  await region.getByRole('button',{name:'Confirm pack ruling'}).click();
  await expect(region.getByRole('status')).toContainText('Pack ruling recorded');
  const menu=page.getByLabel('Character action');
  await menu.selectOption('spell-cast:conjure-animals');const preview=page.getByRole('button',{name:'Preview action',exact:true});
  await preview.click();await page.getByLabel('Spell target').selectOption('hero');
  await menu.selectOption('');expect(posts).toBe(0);
  await menu.selectOption('spell-cast:conjure-animals');
  await preview.click();await page.getByLabel('Spell target').selectOption('hero');
  await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await tab.click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Large intangible pack');
  const again=await open();
  await again.getByLabel('Measure range to current pack').check();
  await again.getByLabel('Pack distance (feet)').fill('6');
  await again.getByRole('button',{name:'Review pack ruling'}).click();
  await again.getByRole('button',{name:'Confirm pack ruling'}).click();
  await expect(again.getByRole('status')).toContainText('Pack ruling recorded');
  await again.getByLabel('Move the current pack').check();
  await again.getByLabel('Pack move (feet)').fill('30');
  await again.getByLabel('Destination distance (feet)').fill('10');
  await again.getByLabel('Rival').check();
  await again.getByLabel('Space is visible, clear and unoccupied').check();
  await again.getByRole('button',{name:'Review pack ruling'}).click();
  await expect(again).toContainText('Move 30 feet to a space 10 feet away');
  await again.getByRole('button',{name:'Confirm pack ruling'}).click();
  await expect(again.getByRole('status')).toContainText('Pack ruling recorded');
  expect(rulings).toBe(3);expect(posts).toBe(1);expect(game.actions).toEqual([]);
 });
}
