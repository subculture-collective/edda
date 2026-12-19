import {test,expect,signIn} from './fixtures';
import {character,campaign} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Hallucinatory Terrain independent Study and receipt recovery at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});const root='**/api/v1/campaigns/alpha';
  const first='916a22f8-4fd4-47d9-9f63-4cdcf9e01c91';
  let posts=0;let saved:unknown=null;
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,resources:[],capabilities:[]}}}));
  await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams;
   if(q.get("entry_id")!=="study-hallucinatory-terrain")return r.fulfill({json:{intent:{actor_id:q.get("actor_id"),kind:q.get("kind")},rules_version:"srd-5.2.1",expected_revision:"unavailable",available:false,reason:"Not in scope",targets:[],options:[],costs:[],source_ids:[]}});
   expect(q.get('actor_id')).toBe(first);expect(q.get('entry_id')).toBe('study-hallucinatory-terrain');
   return r.fulfill({json:{intent:{actor_id:first,kind:'ability-check',entry_id:'study-hallucinatory-terrain'},rules_version:'srd-5.2.1',expected_revision:'terrain-study',available:true,reason:'',targets:[],options:['An open pond. Study Intelligence (Investigation) against the hidden source DC.'],costs:[{resource_id:'action',amount:1}],cost_status:'requires-adjudication',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{const req=r.request().postDataJSON();posts++;expect(req.intent).toEqual({actor_id:first,kind:'ability-check',entry_id:'study-hallucinatory-terrain'});saved={action_id:req.action_id,turn_number:3,narrative:'You see a vague image of an open pond superimposed on the real open field.',combat_active:false,state_changes:[]};return r.abort('failed')});
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const region=page.getByRole('region',{name:'Hallucinatory Terrain discovery'});
  await region.getByRole('button',{name:'Hallucinatory Terrain discovery'}).click();await region.getByLabel('Observation mode').selectOption('study');await region.getByLabel('Owned observer ID').fill(first);
  await region.getByRole('button',{name:'Preview terrain Study'}).click();await expect(region).toContainText('hidden source DC');await region.getByRole('button',{name:'Cancel terrain Study'}).click();expect(posts).toBe(0);
  await region.getByRole('button',{name:'Preview terrain Study'}).click();await region.getByRole('button',{name:'Confirm terrain Study'}).click();await expect(region.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(region).toContainText('superimposed on the real open field');
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
