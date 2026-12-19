import {test,expect,signIn} from './fixtures';
import {character,campaign} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Gaze of Two Minds confirmation and private sensory read at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});const root='**/api/v1/campaigns/alpha';
  let posts=0;let saved:unknown=null;
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,resources:[],capabilities:[]}}}));
  await page.route(root+'/character/action-preview?*',r=>{
   const q=new URL(r.request().url()).searchParams;const kind=q.get('kind');const entry=q.get('entry_id');
   const observe=kind==='gaze-of-two-minds'&&entry==='perceive';const connect=kind==='gaze-of-two-minds'&&entry==='connect';
   return r.fulfill({json:{intent:{actor_id:'hero',kind,entry_id:entry},rules_version:'srd-5.2.1',expected_revision:'gaze',available:connect,reason:observe?'Read-only perception through the linked creature.':'',targets:[],options:observe?['PRIVATE painted switch. Seen through the linked creature’s Darkvision.']:connect?['Until the end of your next turn.']:[],costs:connect?[{resource_id:'bonus-action',amount:1}]:[],cost_status:'fixture-only',source_ids:[]}});
  });
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{const req=r.request().postDataJSON();posts++;expect(req.intent).toEqual({actor_id:'hero',kind:'gaze-of-two-minds',entry_id:'connect'});saved={action_id:req.action_id,turn_number:3,narrative:'The authorized connection lasts through the end of your next turn.',combat_active:true,state_changes:[]};return r.abort('failed')});
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const region=page.getByRole('region',{name:'Gaze of Two Minds',exact:true});
  await region.getByRole('button',{name:'Gaze of Two Minds',exact:true}).click();await region.getByLabel('Gaze action').selectOption('connect');
  await region.getByRole('button',{name:'Preview Gaze'}).click();await region.getByRole('button',{name:'Cancel Gaze'}).click();expect(posts).toBe(0);
  await region.getByRole('button',{name:'Preview Gaze'}).click();await region.getByRole('button',{name:'Confirm Gaze'}).click();await expect(region.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(region).toContainText('end of your next turn');
  await region.getByRole('button',{name:'Read private senses'}).click();await expect(region).toContainText('PRIVATE painted switch');await expect(region.getByRole('button',{name:'Confirm Gaze'})).toHaveCount(0);
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
