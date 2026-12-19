import {test,expect,signIn} from './fixtures';
import {character,campaign} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Enthrall chosen recipients and private receipt at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});const root='**/api/v1/campaigns/alpha';
  const spell={id:'enthrall',label:'Enthrall',known:true,prepared:true,playable:true,components:['verbal','somatic'],components_available:true,source_id:'spell',slot_levels:[2]};
  let posts=0;let saved:unknown=null;
  await page.route(root,r=>r.fulfill({json:{...campaign(),rules_version:'srd-5.2.1'}}));
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route(root+'/character/action-preview?*',r=>{const q=new URL(r.request().url()).searchParams;if(q.get('entry_id')!=='enthrall')return r.fulfill({json:{intent:{actor_id:'hero',kind:q.get('kind')},available:false,expected_revision:'other',reason:'Unavailable',targets:[],options:[],source_ids:[],costs:[]}});
   return r.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:'enthrall',slot_level:2},rules_version:'srd-5.2.1',available:true,expected_revision:'enthrall',reason:'',targets:[{id:'first',label:'First'},{id:'second',label:'Second'}],max_targets:16,options:['Choose visible creatures; Wisdom save or -10 Perception.'],costs:[{resource_id:'spell-slot-2',amount:1}],source_ids:[],cost_status:'fixture-only'}});
  });
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{const req=r.request().postDataJSON();posts++;expect(req.intent.entry_id).toBe('enthrall');expect(req.target_ids).toEqual(['first','second']);
   const reason='Enthrall: the first target takes -10 to Wisdom (Perception) and Passive Perception. The second saves.';
   saved={action_id:req.action_id,turn_number:2,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Enthrall',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'enthrall',label:'Enthrall',slot_level:2,slots_before:2,slots_after:1,time_before:0,time_after:0,results:[{target:'First',outcome:'-10 to Wisdom (Perception) and Passive Perception.'},{target:'Second',outcome:'Wisdom save succeeds.'}],reason,source_ids:[]}}}]};return r.abort('failed')});
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  await page.getByLabel('Character action').selectOption('spell-cast:enthrall');await page.getByLabel('Spell slot level').selectOption('2');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  const group=page.getByRole('group',{name:'Spell targets (one to 16)'});await group.getByLabel('First').check();await group.getByLabel('Second').check();
  await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toBeEnabled();expect(posts).toBe(0);await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Passive Perception');expect(posts).toBe(1);expect(game.actions).toEqual([]);
 });
}
