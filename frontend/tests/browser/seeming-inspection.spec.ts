import {test,expect,signIn} from './fixtures';
import {character,campaign} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Seeming specific inspection and dismissal recovery at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha',first='916a22f8-4fd4-47d9-9f63-4cdcf9e01c91',second='aab22bd2-450d-4aee-ac7b-4a39cb0c6f16',watch='db2cd715-f09f-4721-9a6b-936ac03bf2de',cast='5ddaf8cd-964c-4b4a-88d1-43d381f1ff04';
  let posts=0,audiences=0;const saved=new Map<string,unknown>();
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,resources:[],capabilities:[]}}}));
  await page.route(root+'/rulings/scene?actor_id=hero',r=>r.fulfill({json:{actor_id:'hero',name:'Mira',location_id:'gate',exits:[]}}));
  await page.route(root+'/rulings/scene?actor_id='+second,r=>r.fulfill({json:{actor_id:second,name:'Second',location_id:'market',exits:[]}}));
  await page.route(root+'/character/seeming-audience',r=>{audiences++;expect(r.request().postDataJSON()).toEqual({actor_id:second,ruling:{cast_id:cast,scene:'market',observers:[watch],touch_observers:[watch]}});return r.fulfill({status:204})});
  await page.route(root+'/character/action-preview?*',r=>{const q=new URL(r.request().url()).searchParams,kind=q.get('kind'),entry=q.get('entry_id');const study=kind==='ability-check'&&entry?.startsWith('study-seeming:'),touch=kind==='touch-seeming',dismiss=kind==='dismiss-seeming',read=kind==='observe-seeming';
   if(!study&&!touch&&!dismiss&&!read)return r.fulfill({json:{available:false,reason:'Unavailable',intent:{actor_id:'hero',kind},expected_revision:'unavailable',targets:[],options:[],costs:[],source_ids:[]}});
   if(study)expect(entry).toBe('study-seeming:'+first);if(touch)expect(entry).toBe(second);if(dismiss)expect(entry).toBe(cast);
   expect(q.get('actor_id')).toBe(dismiss?'hero':watch);
   const intent={actor_id:dismiss?'hero':watch,kind,...(entry?{entry_id:entry}:{})}
   return r.fulfill({json:{intent,rules_version:'srd-5.2.1',expected_revision:'inspection',available:!read,reason:read?'Current visual observation only.':'',targets:[],options:study?['You see Tall merchant.','Use Study: Intelligence (Investigation).']:touch?['You see Short artisan.','Physical inspection. No roll.']:dismiss?['Dismiss only this casting; no action or slot cost.']:['You see Tall merchant.','You see Short artisan.'],costs:dismiss||read?[]:[{resource_id:study?'action':'object-interaction',amount:1}],cost_status:'requires-adjudication',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>{const id=new URL(r.request().url()).searchParams.get('action_id')??'';return r.fulfill({json:saved.has(id)?{result:saved.get(id)}:null})});
  await page.route(root+'/action/confirm',r=>{const req=r.request().postDataJSON();posts++;expect(req.intent).toEqual(posts===1?{actor_id:watch,kind:'touch-seeming',entry_id:second}:{actor_id:'hero',kind:'dismiss-seeming',entry_id:cast});
   saved.set(req.action_id,{action_id:req.action_id,turn_number:2+posts,narrative:posts===1?'Physical inspection contradicts this body; the illusion is not solid.':'Your chosen Seeming casting ends; no action or slot is spent.',combat_active:false,state_changes:[],resolution_events:[]});return r.abort('failed')});
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const region=page.getByRole('region',{name:'Seeming controls'});await region.getByRole('button',{name:'Seeming rulings and observation'}).click();
  await region.getByText("Update one recipient's current audience").click();await region.getByLabel('Affected recipient UUID').fill(second);await region.getByLabel('Original cast UUID').fill(cast);await region.getByLabel('Current observer IDs').fill(watch);await region.getByLabel('Current reachable IDs').fill(watch);
  await region.getByRole('button',{name:'Review recipient audience'}).click();await region.getByRole('button',{name:'Cancel recipient audience'}).click();expect(audiences).toBe(0);
  await region.getByRole('button',{name:'Review recipient audience'}).click();await region.getByRole('button',{name:'Confirm recipient audience'}).click();await expect(region.getByText('Recipient audience recorded.')).toBeVisible();
  await region.getByLabel('Observation mode').selectOption('study');await region.getByLabel('Owned observer ID').fill(watch);await region.getByLabel('Observed recipient UUID').fill(first);await region.getByRole('button',{name:'Preview Seeming action'}).click();await expect(region).toContainText('Investigation');await region.getByRole('button',{name:'Cancel Seeming action'}).click();
  await region.getByLabel('Observation mode').selectOption('touch');await region.getByLabel('Observed recipient UUID').fill(second);await region.getByRole('button',{name:'Preview Seeming action'}).click();await region.getByRole('button',{name:'Confirm Seeming action'}).click();await expect(region.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(region).toContainText('the illusion is not solid');
  await region.getByLabel('Observation mode').selectOption('dismiss');await region.getByLabel('Own cast UUID').fill(cast);await region.getByRole('button',{name:'Preview Seeming action'}).click();await expect(region).toContainText('no action or slot cost');await region.getByRole('button',{name:'Confirm Seeming action'}).click();await expect(region.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(region).toContainText('no action or slot is spent');expect(posts).toBe(2);expect(audiences).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
