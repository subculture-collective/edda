
import { test,expect,signIn } from './fixtures';
import { character,campaign } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Disguise Self body and observer recovery at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  const first='916a22f8-4fd4-47d9-9f63-4cdcf9e01c91',second='aab22bd2-450d-4aee-ac7b-4a39cb0c6f16';
  let ruling=0,audience=0,initial=0,contacts=0,cast="";
  const saved=new Map<string,unknown>();
  const spell={id:'disguise-self',label:'Disguise Self',known:true,prepared:true,playable:true,components:['verbal','somatic'],components_available:true,source_id:'spell',slot_levels:[1,2]};
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[]}}));
  await page.route(root+'/character/disguise-self',r=>{ruling++;expect(r.request().postDataJSON()).toEqual({actor_id:'hero',ruling:{scene:'gate',actual_body:{height_inches:66,arrangement:'two-arms-two-legs'},apparent_body:{height_inches:78,arrangement:'two-arms-two-legs'},appearance:'A merchant',apparent_build:'heavier',gear:[],observers:[first,second],touch_observers:[second]}});return r.fulfill({status:204})});
  await page.route(root+'/character/disguise-audience',r=>{audience++;expect(r.request().postDataJSON()).toEqual({actor_id:'hero',ruling:{scene:'gate',cast_id:cast,observers:[first,second],touch_observers:[second]}});return r.fulfill({status:204})});
  await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams,entry=q.get('entry_id'),touch=q.get('kind')==='touch-disguise-self',study=entry==='study-disguise-self',obs=touch||study;
   const slot=q.get('slot_level')?Number(q.get('slot_level')):0;
   if(obs)expect(q.get('actor_id')).toBe(touch?second:first);
   return r.fulfill({json:{intent:touch?{actor_id:second,kind:'touch-disguise-self'}:{actor_id:study?first:'hero',kind:study?'ability-check':'spell-cast',entry_id:entry,...(slot?{slot_level:slot}:{})},rules_version:'srd-5.2.1',expected_revision:obs?'observe':'cast',available:entry==='disguise-self'||obs,reason:'',targets:obs?[]:[{id:'hero',label:'Your depiction'}],options:obs?['You see a merchant.',touch?'Physical interaction; no roll.':'Investigation Study action.']:['Visual body and gear only; one hour.'],costs:[{resource_id:touch?'object-interaction':study?'action':'magic-action',amount:1}],cost_status:'requires-adjudication',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>{const id=new URL(r.request().url()).searchParams.get('action_id')??'';return r.fulfill({json:saved.has(id)?{result:saved.get(id)}:null})});
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();
   if(req.intent.entry_id==='disguise-self'){
    initial++;cast=req.action_id;expect(req.intent.slot_level).toBe(1);
    return r.fulfill({json:{action_id:req.action_id,turn_number:2,narrative:'Apparent body changed.',combat_active:false,state_changes:[],resolution_events:[]}});
   }
    contacts++;expect(req.intent).toEqual({actor_id:second,kind:'touch-disguise-self'});
    saved.set(req.action_id,{action_id:req.action_id,turn_number:4,narrative:'Physical inspection contradicts the apparent body; the illusion is not solid.',combat_active:false,state_changes:[],resolution_events:[]});
   return r.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const region=page.getByRole('region',{name:'Disguise Self controls'});
  await region.getByRole('button',{name:'Disguise Self rulings and observation'}).click();await region.getByText('Authorize witnessed body and apparent gear').click();
  await region.getByLabel('Actual height (inches)').fill('66');await region.getByLabel('Apparent height (inches)').fill('78');await region.getByLabel('Appearance',{exact:true}).fill('A merchant');await region.getByLabel('Apparent build').selectOption('heavier');
  await region.getByLabel('Authorized visual observer IDs').fill(first+','+second);await region.getByLabel('Explicitly reachable observer IDs').fill(second);
  await region.getByRole('button',{name:'Review Disguise Self ruling'}).click();await region.getByRole('button',{name:'Cancel Disguise Self ruling'}).click();expect(ruling).toBe(0);
  await region.getByRole('button',{name:'Review Disguise Self ruling'}).click();await region.getByRole('button',{name:'Confirm Disguise Self ruling'}).click();await expect(region.getByText('Disguise Self ruling recorded.')).toBeVisible();
  await page.getByLabel('Character action').selectOption('spell-cast:disguise-self');await page.getByLabel('Spell slot level').selectOption('1');
  await page.getByRole('button',{name:'Preview action',exact:true}).click();await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();await expect.poll(()=>initial).toBe(1);
  await region.getByText('Update or revoke current observers').click();await region.getByLabel('Original live cast ID').fill(cast);
  await region.getByLabel('Current visual observer IDs').fill(first+','+second);await region.getByLabel('Current reachable observer IDs').fill(second);
  await region.getByRole('button',{name:'Review current disguise audience'}).click();await region.getByRole('button',{name:'Cancel Disguise Self ruling'}).click();expect(audience).toBe(0);
  await region.getByRole('button',{name:'Review current disguise audience'}).click();await region.getByRole('button',{name:'Confirm Disguise Self ruling'}).click();await expect.poll(()=>audience).toBe(1);
  await region.getByLabel('Observation mode').selectOption('study');await region.getByLabel('Owned observer ID').fill(first);
  await region.getByRole('button',{name:'Preview appearance Study'}).click();await expect(region).toContainText('Investigation Study action');await region.getByRole('button',{name:'Cancel appearance Study'}).click();
  await region.getByLabel('Observation mode').selectOption('touch');await region.getByLabel('Owned observer ID').fill(second);await region.getByRole('button',{name:'Preview physical inspection'}).click();await region.getByRole('button',{name:'Confirm physical inspection'}).click();await expect(region.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(region).toContainText('the illusion is not solid');
  expect(initial).toBe(1);expect(contacts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
