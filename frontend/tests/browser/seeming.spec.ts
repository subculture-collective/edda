import {test,expect,signIn} from './fixtures';
import {character,campaign} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Seeming independent witnessed targets and reconnect at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha',first='916a22f8-4fd4-47d9-9f63-4cdcf9e01c91',second='aab22bd2-450d-4aee-ac7b-4a39cb0c6f16',watch='db2cd715-f09f-4721-9a6b-936ac03bf2de';
  const spell={id:'seeming',label:'Seeming',known:true,prepared:true,playable:true,components:['verbal','somatic'],components_available:true,source_id:'spell',slot_levels:[5,6]};
  let rulings=0,posts=0;const saved=new Map<string,unknown>();
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[]}}));
  const body=(recipient_id:string,appearance:string,height:number)=>({recipient_id,disguise:{scene:'gate',actual_body:{height_inches:66,arrangement:'two-arms-two-legs'},apparent_body:{height_inches:height,arrangement:'two-arms-two-legs'},appearance,apparent_build:'same',gear:[],observers:[watch],touch_observers:[]}});
  await page.route(root+'/character/seeming',r=>{rulings++;expect(r.request().postDataJSON()).toEqual({actor_id:'hero',ruling:{scene:'gate',recipients:[body(first,'Tall merchant',78),body(second,'Short artisan',54)]}});return r.fulfill({status:204})});
  await page.route(root+'/character/action-preview?*',r=>{const q=new URL(r.request().url()).searchParams,view=q.get('kind')==='observe-seeming';if(view)expect(q.get('actor_id')).toBe(watch);
   return r.fulfill({json:{intent:view?{actor_id:watch,kind:'observe-seeming'}:{actor_id:'hero',kind:'spell-cast',entry_id:'seeming',slot_level:5},rules_version:'srd-5.2.1',expected_revision:'seeming-cast',available:!view,reason:view?'Current visual observation only.':'',targets:view?[]:[{id:first,label:'First'},{id:second,label:'Second'}],max_targets:view?0:16,options:view?['You see Tall merchant.','You see Short artisan.']:['Choose witnessed recipients, unwilling make Charisma saves.'],costs:view?[]:[{resource_id:'magic-action',amount:1}],cost_status:'requires-adjudication',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>{const id=new URL(r.request().url()).searchParams.get('action_id')??'';return r.fulfill({json:saved.has(id)?{result:saved.get(id)}:null})});
  await page.route(root+'/action/confirm',r=>{const req=r.request().postDataJSON();posts++;expect(req.intent.entry_id).toBe('seeming');expect(req.intent.slot_level).toBe(5);expect(req.target_ids).toEqual([first,second]);
   saved.set(req.action_id,{action_id:req.action_id,turn_number:2,narrative:'Two apparent bodies change only visually.',combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Seeming',outcome:'Visual appearance only.',details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'seeming',label:'Seeming',slot_level:5,slots_before:3,slots_after:2,time_before:0,time_after:0,results:[{target:'First',outcome:'Visual appearance changes.'},{target:'Second',outcome:'Charisma saving throw fails.'}],reason:'Visual only.',source_ids:[]}}}]});return r.abort('failed')});
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const region=page.getByRole('region',{name:'Seeming controls'});
  await region.getByRole('button',{name:'Seeming rulings and observation'}).click();await region.getByText('Authorize recipient appearances').click();
  for(const [i,id,text,height] of [[1,first,'Tall merchant',78],[2,second,'Short artisan',54]] as const){
   await region.getByLabel('Recipient '+i+' UUID').fill(id);await region.getByLabel('Actual height '+i+' (inches)').fill('66');await region.getByLabel('Apparent height '+i+' (inches)').fill(String(height));await region.getByLabel('Appearance '+i,{exact:true}).fill(text);await region.getByLabel('Authorized observer IDs '+i).fill(watch);
  }
  await region.getByRole('button',{name:'Review Seeming ruling'}).click();await region.getByRole('button',{name:'Cancel Seeming ruling'}).click();expect(rulings).toBe(0);
  await region.getByRole('button',{name:'Review Seeming ruling'}).click();await region.getByRole('button',{name:'Confirm Seeming ruling'}).click();await expect(region.getByText('Seeming ruling recorded.')).toBeVisible();
  await page.getByLabel('Character action').selectOption('spell-cast:seeming');await page.getByLabel('Spell slot level').selectOption('5');
  await page.getByRole('button',{name:'Preview action',exact:true}).click();const group=page.getByRole('group',{name:'Spell targets (one to 16)'});await group.getByLabel('First').check();await group.getByLabel('Second').check();
  await page.getByRole('button',{name:'Confirm action',exact:true}).click();await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Charisma saving throw fails.');
  await region.getByRole('button',{name:'Seeming rulings and observation'}).click();await region.getByLabel('Owned observer ID').fill(watch);await region.getByRole('button',{name:'Read current appearances'}).click();
  await expect(region).toContainText('Tall merchant');await expect(region).toContainText('Short artisan');expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
