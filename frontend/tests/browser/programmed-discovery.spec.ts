import {test,expect,signIn} from './fixtures';
import {character,campaign} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Programmed performance independent witnesses and discovery reconnect at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha',first='916a22f8-4fd4-47d9-9f63-4cdcf9e01c91',second='aab22bd2-450d-4aee-ac7b-4a39cb0c6f16',point='db2cd715-f09f-4721-9a6b-936ac03bf2de',cast='5ddaf8cd-964c-4b4a-88d1-43d381f1ff04',play='5d1838a4-ec63-41dd-89d7-93950cf69da8';
  let posts=0,writes=0;const saved=new Map<string,unknown>();
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,resources:[],capabilities:[]}}}));
  await page.route(root+'/character/programmed-discovery',r=>{writes++;expect(r.request().postDataJSON()).toEqual({actor_id:'hero',ruling:{cast_id:cast,point_id:point,playback_action_id:play,location_id:'gate',witnesses:[{actor_id:first,sees:true,hears:true,reachable:false},{actor_id:second,sees:true,hears:true,reachable:true}]}});return r.fulfill({status:204})});
  await page.route(root+'/character/action-preview?*',r=>{const q=new URL(r.request().url()).searchParams,kind=q.get('kind'),entry=q.get('entry_id'),study=kind==='ability-check'&&entry?.startsWith('study-programmed-illusion:'),touch=kind==='touch-programmed-illusion',read=kind==='observe-programmed-illusion';
   if(!study&&!touch&&!read)return r.fulfill({json:{available:false,reason:'Unavailable',intent:{actor_id:'hero',kind},expected_revision:'unavailable',targets:[],options:[],costs:[],source_ids:[]}});
   if(study)expect(entry).toBe('study-programmed-illusion:'+point);if(touch)expect(entry).toBe(point);expect(q.get('actor_id')).toBe(touch?second:first);
   const intent={actor_id:touch?second:first,kind,...(entry?{entry_id:entry}:{})};
   return r.fulfill({json:{intent,rules_version:'srd-5.2.1',expected_revision:'live',available:!read,reason:read?'Current sensory observation only.':'',targets:[],options:study?['You see brass raven.','Use Study: Intelligence (Investigation).']:touch?['You see brass raven.','Interact; no roll.']:['You see brass raven.','You hear chimes.'],costs:read?[]:[{resource_id:study?'action':'object-interaction',amount:1}],cost_status:'requires-adjudication',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>{const id=new URL(r.request().url()).searchParams.get('action_id')??'';return r.fulfill({json:saved.has(id)?{result:saved.get(id)}:null})});
  await page.route(root+'/action/confirm',r=>{const req=r.request().postDataJSON();posts++;expect(req.intent).toEqual({actor_id:second,kind:'touch-programmed-illusion',entry_id:point});saved.set(req.action_id,{action_id:req.action_id,turn_number:3,narrative:'Your hand passes through the programmed image; it is illusory.',combat_active:false,state_changes:[],resolution_events:[]});return r.abort('failed')});
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const region=page.getByRole('region',{name:'Programmed Illusion discovery controls'});await region.getByRole('button',{name:'Programmed Illusion discovery'}).click();
  await region.getByText('Authorize current performance witnesses').click();await region.getByLabel('Original cast UUID').fill(cast);await region.getByLabel('Known point UUID').fill(point);await region.getByLabel('Latest playback action UUID').fill(play);await region.getByLabel('Performance scene UUID').fill('gate');
  for(const [i,id] of [[1,first],[2,second]] as const){await region.getByLabel('Witness '+i+' UUID').fill(id);await region.getByLabel('Witness '+i+' sees image').check();await region.getByLabel('Witness '+i+' hears sound').check()}
  await region.getByLabel('Witness 2 can reach image').check();await region.getByRole('button',{name:'Review performance audience'}).click();await region.getByRole('button',{name:'Cancel performance audience'}).click();expect(writes).toBe(0);
  await region.getByRole('button',{name:'Review performance audience'}).click();await region.getByRole('button',{name:'Confirm performance audience'}).click();await expect(region.getByText('Performance audience recorded.')).toBeVisible();
  await region.getByLabel('Owned observer UUID').fill(first);await region.getByRole('button',{name:'Read current performance'}).click();await expect(region).toContainText('You hear chimes');
  await region.getByLabel('Observation mode').selectOption('study');await region.getByLabel('Observed point UUID').fill(point);await region.getByRole('button',{name:'Preview inspection'}).click();await expect(region).toContainText('Investigation');await region.getByRole('button',{name:'Cancel inspection'}).click();
  await region.getByLabel('Observation mode').selectOption('touch');await region.getByLabel('Owned observer UUID').fill(second);await region.getByRole('button',{name:'Preview inspection'}).click();await region.getByRole('button',{name:'Confirm inspection'}).click();await expect(region.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(region).toContainText('passes through the programmed image');expect(posts).toBe(1);expect(writes).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
