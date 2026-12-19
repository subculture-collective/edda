import {test,expect,signIn} from './fixtures';
import {campaign,character} from '../fixtures/data';
import {startingEquipmentPreview} from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [390,1440]){
 test(`Bullseye Lantern owner and item receipt at ${width}px`,async({page,game})=>{
 void game;
 await page.setViewportSize({width,height:844});
 const root='**/api/v1/campaigns/alpha';const cur={...campaign(),rules_version:'srd-5.2.1'};
 const slug='bullseye-lantern',name='Bullseye Lantern',intent={actor_id:'hero',kind:'item-use',entry_id:'item:lamp-ignite'};
 let writes=0,posts=0,saved:unknown=null;
 await page.route(root,r=>r.fulfill({json:cur}));
 await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:cur.rules_version,sheet:{...fixture.sheet,prone:false}}}));
 await page.route(root+'/character/inventory',r=>r.fulfill({json:[{id:'item',name,item_type:'misc',rarity:'common',campaign_id:'alpha',player_character_id:'hero',quantity:1,equipped:false,properties:{srd521_id:slug}}]}));
 await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[],bullseye_revision:'cone-scene',bullseye_lanterns:[{id:'item',name}],bullseye_targets:[{id:'foe',name:'Rival'},{id:'other',name:'Behind'}]}}));
 await page.route(root+'/rulings/bullseye-lantern',r=>{expect(r.request().postDataJSON()).toEqual({actor_id:'hero',location_id:'gate',revision:'cone-scene',lantern_id:'item',inside:['foe']});writes++;return r.fulfill({status:204,body:''})});
 await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams;if(q.get('entry_id')!==intent.entry_id)return r.fulfill({json:{available:false,reason:'Other preview unavailable in this fixture'}});expect(q.get('kind')).toBe(intent.kind);
   return r.fulfill({json:{...startingEquipmentPreview(),intent,targets:[],options:['Light exposed fuel; directional bright cone 60 feet and dim 60 farther.'],costs:[],source_ids:[]}});
 });
 await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
 await page.route(root+'/action/confirm',r=>{expect(r.request().postDataJSON().intent).toEqual(intent);posts++;saved={action_id:r.request().postDataJSON().action_id,turn_number:4,narrative:'Bullseye Lantern is lit.',combat_active:true,state_changes:[],resolution_events:[]};return r.abort('failed')});
 await signIn(page);await page.goto('/play/alpha');const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
 await page.getByRole('button',{name:'GM rulings'}).click();const gm=page.getByRole('region',{name:'GM rulings'});await gm.getByLabel('Ruling for Mira').selectOption('bullseye');
 const review=async()=>{await gm.getByLabel('Actual carried Bullseye Lantern').selectOption('item');await gm.getByLabel('In actual cone: Rival').check();await gm.getByLabel('Actual directional cone membership is adjudicated').check();await gm.getByRole('button',{name:'Review ruling'}).click();};
 await review();await gm.getByRole('button',{name:'Cancel ruling'}).click();expect(writes).toBe(0);
 await review();await gm.getByRole('button',{name:'Confirm ruling'}).click();await expect(gm).toContainText('Ruling recorded.');expect(writes).toBe(1);
 const panel=page.getByRole('region',{name:'Lamp fuel',exact:true});
 const open=panel.getByRole('button',{name:`Preview lamp ignite ${name}`});
 await open.click();await panel.getByRole('button',{name:`Cancel lamp`}).click();expect(posts).toBe(0);
 await open.click();await panel.getByRole('button',{name:`Confirm lamp`}).click();await expect(panel.getByRole('button',{name:`Retry lamp`})).toBeVisible();
 await page.reload();await tab.click();await expect(page.getByRole('region',{name:`Saved lamp result`})).toContainText('Bullseye Lantern is lit');expect(posts).toBe(1);
 });
}
