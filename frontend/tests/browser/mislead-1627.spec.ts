import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for(const [width, choice] of [[1440, 'move-double'], [390, 'see-hear']] as const){
 const entry = 'mislead:' + choice;
 const moving = choice === 'move-double';
 test(`Mislead control and senses reconnect at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spell={id:'mislead',label:'Mislead',known:true,prepared:true,playable:true,components:['somatic'],components_available:true,source_id:'spell',slot_levels:[5],choices:[{id:choice,label:moving?'Move double':'See and hear through your double',slotless:true}]};
  let saved:unknown=null;let posts=0;
  const reason='The double now reports only its current point.';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;expect(params.get('entry_id')).toBe(entry);expect(Number(params.get('slot_level') ?? '0')).toBe(0);
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry,slot_level:0},rules_version:'srd-5.2.1',expected_revision:'mislead-save',available:true,targets:[{id:'hero',label:'Self'}],options:['The double’s current point is authorized.'],costs:moving?[{resource_id:'magic-action',amount:1}]:[],cost_status:'fixture-only',source_ids:[]}})
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent.slot_level ?? 0).toBe(0);expect(req.intent.entry_id).toBe(entry);expect(req.target_id).toBe('hero');
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Mislead',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'mislead',label:'Mislead',slot_level:0,slots_before:1,slots_after:1,time_before:0,time_after:0,results:[{target:'Your double',outcome:reason}],source_ids:[],reason}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const menu=page.getByLabel('Character action');await menu.selectOption('spell-cast:mislead');await page.getByLabel('Spell option').selectOption(choice);await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption('spell-cast:mislead');await page.getByLabel('Spell option').selectOption(choice);await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('reports only its current point');
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
