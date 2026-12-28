import {test,expect,signIn} from './fixtures';
import {character,campaign} from '../fixtures/data';
import {startingEquipmentPreview} from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Backpack capacity cancel/reconnect at ${width}px`,async({page,game})=>{
  void game;await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha', bag='pack', item='torches';
  const inventory=[
   {id:bag,campaign_id:'alpha',player_character_id:'hero',name:'Backpack',item_type:'misc',rarity:'none',quantity:1,equipped:false,properties:{srd521_item:'srd-5.2.1:content/items/backpack/variant/standard'}},
   {id:item,campaign_id:'alpha',player_character_id:'hero',name:'Torches',item_type:'misc',rarity:'none',quantity:30,equipped:false,properties:{srd521_item:'srd-5.2.1:content/items/torch/variant/standard'}}
  ];
  let saved:unknown=null,confirmations=0;
  await page.route(root+'/character/inventory',r=>r.fulfill({json:inventory}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,prone:false}}}));
  await page.route(root+'/character/backpacks?actor_id=hero',r=>r.fulfill({json:{bags:[{id:bag,name:'Backpack',contents:saved?[item]:[],weight:saved?'30 lb.':'0 lb.',volume_milli_cuft:saved?1000:0,limits:'30 lb. and 1 cubic foot'},{id:'chest',name:'Chest',contents:[],weight:'0 lb.',volume_milli_cuft:0,limits:'12 cubic feet'}],gear:[{id:bag,name:'Backpack',quantity:1,weight:'5 lb.',volume_milli_cuft:0},{id:item,name:'Torches',quantity:30,weight:'30 lb.',volume_milli_cuft:1000} ]}}));
  const intent={actor_id:'hero',kind:'backpack-store',entry_id:bag,load:{items:[item],animals:[]}};
  await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams;
   if(q.get('kind')==='combat-end-turn')return r.fulfill({json:{...startingEquipmentPreview(),intent:{actor_id:'hero',kind:'combat-end-turn'},available:false,reason:'Outside an encounter.'}});
   expect(q.get('kind')).toBe(intent.kind);expect(q.get('entry_id')).toBe(bag);expect(q.get('items')).toBe(item);expect(q.get('animals')).toBe('');
   return r.fulfill({json:{...startingEquipmentPreview(),intent,targets:[],options:['Backpack contents: 30 lb. of 30 lb., 1000 of 1000 thousandths cubic feet.'],costs:[],source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();expect(req.intent).toEqual(intent);expect(req.target_id).toBeUndefined();confirmations++;
   saved={action_id:req.action_id,turn_number:4,narrative:'Backpack contents updated.',combat_active:false,state_changes:[],resolution_events:[]};return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  const panel=page.getByRole('region',{name:'Container contents'});
  await panel.getByRole('button',{name:'Container contents'}).click();
  await panel.getByLabel('Choose container').selectOption('Chest');await expect(panel).toContainText('It holds 12 cubic feet.');
  await expect(panel.getByRole('checkbox',{name:/Backpack/})).toBeEnabled();
  await panel.getByLabel('Choose container').selectOption('Backpack');await expect(panel).toContainText('It holds 30 lb. and 1 cubic foot.');
  await expect(panel.getByRole('checkbox',{name:/Backpack/})).toHaveCount(0);
  await panel.getByRole('checkbox',{name:/Torches/}).check();
  await panel.getByRole('button',{name:'Preview contents'}).click();await expect(panel).toContainText('1000 of 1000');
  await panel.getByRole('button',{name:'Cancel container'}).click();expect(confirmations).toBe(0);
  await panel.getByRole('button',{name:'Preview contents'}).click();await panel.getByRole('button',{name:'Confirm container'}).click();
  await expect(panel.getByRole('button',{name:'Retry container'})).toBeVisible();
  await page.reload();await tab.click();await expect(panel.getByLabel('Saved container receipt')).toContainText('Backpack contents updated.');
  await expect(panel).toContainText('Committed contents: 30 lb.');expect(confirmations).toBe(1);
 });
 test(`GM measures known Backpack volume at ${width}px`,async({page,game})=>{
  void game;await page.setViewportSize({width,height:844});const root='**/api/v1/campaigns/alpha';
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,prone:false}}}));
  await page.route(root+'/character/action-preview?actor_id=hero&kind=combat-end-turn',r=>r.fulfill({json:{...startingEquipmentPreview(),intent:{actor_id:'hero',kind:'combat-end-turn'},available:false,reason:'Outside an encounter.'}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[]}}));
  await page.route(root+'/character/inventory',r=>r.fulfill({json:[{id:'torch',campaign_id:'alpha',player_character_id:'hero',name:'Torch',item_type:'misc',rarity:'none',quantity:1,equipped:false,properties:{srd521_item:'srd-5.2.1:content/items/torch/variant/standard'}}]}));
  let written:unknown;
  await page.route(root+'/rulings/backpack-volume',r=>{written=r.request().postDataJSON();return r.fulfill({status:204})});
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  await page.getByRole('button',{name:'GM rulings'}).click();const form=page.getByRole('region',{name:'GM rulings'});
  await form.getByLabel('Ruling for Mira').selectOption('backpack-volume');await form.getByLabel('Owned item').selectOption('torch');
  await form.getByLabel('Actual occupied unit volume (thousandths cu. ft.)').fill('1000');
  await form.getByRole('button',{name:'Review ruling'}).click();
  expect(written).toBeUndefined();await form.getByRole('button',{name:'Cancel ruling'}).click();expect(written).toBeUndefined();
  await form.getByLabel('Ruling for Mira').selectOption('backpack-volume');await form.getByLabel('Owned item').selectOption('torch');await form.getByLabel('Actual occupied unit volume (thousandths cu. ft.)').fill('1000');
  await form.getByRole('button',{name:'Review ruling'}).click();await form.getByRole('button',{name:'Confirm ruling'}).click();
  await expect(form).toContainText('Ruling recorded');expect(written).toEqual({actor_id:'hero',item_id:'torch',unit_volume_milli_cuft:1000});
 });
}
