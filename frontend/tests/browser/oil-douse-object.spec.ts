import {test,expect,signIn} from './fixtures';
import {character} from '../fixtures/data';
import {startingEquipmentPreview} from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [390,1440]){
 test(`Oil agreed object target selected, cancel/reconnect at ${width}px`,async({page,game})=>{
  void game;await page.setViewportSize({width,height:844});
  const intent={actor_id:'hero',kind:'oil-douse',entry_id:'oil'};
  let saved:unknown=null,confirmations=0;
  await page.route('**/api/v1/campaigns/alpha/character/inventory',r=>r.fulfill({json:saved?[]:[{id:'oil',campaign_id:'alpha',player_character_id:'hero',name:'Oil',item_type:'misc',rarity:'common',quantity:1,equipped:false,properties:{srd521_item:'srd-5.2.1:content/items/oil/variant/standard'}}]}));
  await page.route('**/api/v1/campaigns/alpha/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,prone:false}}}));
  const note='One normal attack; DC 12 Dexterity save. The agreed object automatically fails; oil dries after 1 minute.';
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams;
   if(q.get('kind')==='combat-end-turn')return r.fulfill({json:{...startingEquipmentPreview(),intent:{actor_id:'hero',kind:'combat-end-turn'},available:false,reason:'Outside encounter.'}});
   expect(q.get('kind')).toBe(intent.kind);expect(q.get('entry_id')).toBe(intent.entry_id);
   return r.fulfill({json:{...startingEquipmentPreview(),intent,targets:[{id:'object',label:'Agreed Glass Bottle (agreed object)'}],options:[note],costs:[],source_ids:[]}});
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',r=>{
   const req=r.request().postDataJSON();expect(req.intent).toEqual(intent);expect(req.target_id).toBe('object');confirmations++;
   saved={action_id:req.action_id,turn_number:4,narrative:'Agreed Glass Bottle is coated for 1 minute.',combat_active:true,state_changes:[],resolution_events:[]};return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  const panel=page.getByRole('region',{name:'Oil dousing'});
  const open=panel.getByRole('button',{name:'Preview throw Oil (1)'});
  await open.click();await expect(panel.getByText(note)).toBeVisible();await expect(panel.getByRole('button',{name:'Confirm Oil'})).toBeDisabled();
  await panel.getByRole('button',{name:'Cancel Oil'}).click();expect(confirmations).toBe(0);
  await open.click();await panel.getByLabel('Oil target').selectOption('object');await panel.getByRole('button',{name:'Confirm Oil'}).click();
  await expect(panel.getByRole('button',{name:'Retry Oil'})).toBeVisible();
  await page.reload();await tab.click();await expect(panel.getByLabel('Saved Oil receipt')).toContainText('Agreed Glass Bottle is coated');expect(confirmations).toBe(1);
 });
}
