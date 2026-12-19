import {test,expect,signIn} from './fixtures';
import {campaign,character} from '../fixtures/data';
import {startingEquipmentPreview} from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [390,1440]) for(const mode of ['exposed','prepared-unexposed'] as const){
 test(`Tinderbox fire ${mode} owner and item receipt at ${width}px`,async({page,game})=>{
 void game;
 await page.setViewportSize({width,height:844});
 const root='**/api/v1/campaigns/alpha';const cur={...campaign(),rules_version:'srd-5.2.1'};
 const slug='tinderbox',name='Tinderbox',intent={actor_id:'hero',kind:'item-use',entry_id:'item:tinderbox-fire'};
 let writes=0,posts=0,saved:unknown=null;
 await page.route(root,r=>r.fulfill({json:cur}));
 await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:cur.rules_version,sheet:{...fixture.sheet,prone:false}}}));
 await page.route(root+'/character/inventory',r=>r.fulfill({json:[{id:'item',name,item_type:'misc',rarity:'common',campaign_id:'alpha',player_character_id:'hero',quantity:1,equipped:false,properties:{srd521_id:slug}}]}));
 await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[],tinderbox_fire_revision:'fire-scene',tinderbox_fire_choices:[{id:'fire',name:'Known campfire'}]}}));
 await page.route(root+'/rulings/tinderbox-fire',r=>{expect(r.request().postDataJSON()).toEqual({actor_id:'hero',location_id:'gate',revision:'fire-scene',target_id:'fire',fuel:mode});writes++;return r.fulfill({status:204,body:''})});
 await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams;if(q.get('entry_id')!==intent.entry_id)return r.fulfill({json:{available:false,reason:'Other preview unavailable in this fixture'}});expect(q.get('kind')).toBe(intent.kind);
   return r.fulfill({json:{...startingEquipmentPreview(),intent,targets:[],options:[mode==='exposed'?'Light the known exposed fuel as a Bonus Action.':'Kindle the actual prepared fire for one uninterrupted minute.'],costs:[],source_ids:[]}});
 });
 await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
 await page.route(root+'/action/confirm',r=>{expect(r.request().postDataJSON().intent).toEqual(intent);posts++;saved={action_id:r.request().postDataJSON().action_id,turn_number:4,narrative:'Known campfire starts burning.',combat_active:true,state_changes:[],resolution_events:[]};return r.abort('failed')});
 await signIn(page);await page.goto('/play/alpha');const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
 await page.getByRole('button',{name:'GM rulings'}).click();const gm=page.getByRole('region',{name:'GM rulings'});await gm.getByLabel('Ruling for Mira').selectOption('tinderbox-fire');
 const review=async()=>{await gm.getByLabel('Known fire object').selectOption('fire');await gm.getByLabel('Actual ready fuel').selectOption(mode);await gm.getByLabel('This exact object has actual ready ordinary fuel').check();await gm.getByRole('button',{name:'Review ruling'}).click();};
 await review();await gm.getByRole('button',{name:'Cancel ruling'}).click();expect(writes).toBe(0);
 await review();await gm.getByRole('button',{name:'Confirm ruling'}).click();await expect(gm).toContainText('Ruling recorded.');expect(writes).toBe(1);
 const panel=page.getByRole('region',{name:'Light known fire',exact:true});
 const open=panel.getByRole('button',{name:`Preview tinderbox fire ${name}`});
 await open.click();await panel.getByRole('button',{name:`Cancel tinderbox fire`}).click();expect(posts).toBe(0);
 await open.click();await panel.getByRole('button',{name:`Confirm tinderbox fire`}).click();await expect(panel.getByRole('button',{name:`Retry tinderbox fire`})).toBeVisible();
 await page.reload();await tab.click();await expect(page.getByRole('region',{name:`Saved tinderbox fire result`})).toContainText('Known campfire starts burning');expect(posts).toBe(1);
 });
}
