import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for(const width of [1440,390]){
 test(`Warlock Pact Magic spends level 3 once and recovers private no-effect receipt at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const source='srd-5.2.1:content/warlock/pact-magic';
  const spell={id:'charm-person',label:'Charm Person',known:true,prepared:true,playable:true,components:['verbal','somatic'],components_available:true,source_id:'spell',slot_levels:[3],choices:[]};
  let saved:unknown=null;let posts=0;
  const reason='Charm Person: the creature succeeds on the Wisdom save; the spell has no effect on it.';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[{id:'spell-slot-3',label:'Pact Magic slots (level 3)',maximum:2,remaining:saved?1:2,source_id:source}],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;expect(params.get('entry_id')).toBe('charm-person');expect(params.get('slot_level')).toBe('3');
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:'charm-person',slot_level:3},rules_version:'srd-5.2.1',expected_revision:'warlock-pact-magic',available:true,max_targets:3,targets:[{id:'rival',label:'Known rival'}],options:['A visible creature; Wisdom save DC 14.'],costs:[{resource_id:'spell-slot-3',amount:1}],cost_status:'fixture-only',source_ids:[source]}})
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent.slot_level).toBe(3);expect(req.intent.entry_id).toBe('charm-person');expect(req.target_ids).toEqual(['rival']);
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:true,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Charm Person',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'charm-person',label:'Charm Person',slot_level:3,slots_before:2,slots_after:1,time_before:0,time_after:0,results:[{target:'Known rival',outcome:'Succeeds on the Wisdom save; no effect.'}],source_ids:[source],reason}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const menu=page.getByLabel('Character action');await menu.selectOption('spell-cast:charm-person');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption('spell-cast:charm-person');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByRole('checkbox',{name:'Known rival'}).check();await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Succeeds on the Wisdom save; no effect.');
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
