import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
const subject='subject-287a4d36-e847-4ebf-8691-57e40c80b643';
const other='subject-628c4ef2-110f-447c-8b41-2a2b83d3f7b2';
for (const width of [1440,390]) {
 test(`Legend Lore named subject and private retry at ${width}px`,async ({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spells=[{id:'legend-lore',label:'Legend Lore',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[5],choice_required:true,choices:[{id:subject,label:'Bronze crown'},{id:other,label:'Ordinary gate'}]}];
  let saved:unknown=null;let confirms=0;let entry='';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;
   entry=params.get('entry_id')??'';
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry,slot_level:5},rules_version:'srd-5.2.1',expected_revision:'legend-lore',available:true,targets:[{id:'hero',label:'Mira (self)'}],options:['Ten minutes; incense consumed; four ivory strips retained.'],costs:[{resource_id:'campaign-minute',amount:10},{resource_id:'spell-slot-5',amount:1},{resource_id:'incense',amount:1}],cost_status:'fixture-only',source_ids:[]}});
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const request=route.request().postDataJSON();confirms++;
   expect(request.intent.entry_id).toBe('legend-lore:'+subject);expect(request.intent.slot_level).toBe(5);expect(request.target_id).toBe('hero');
   const reason='Legend Lore. Bronze crown: Private origin revealed.';
   saved={action_id:request.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Legend Lore',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'legend-lore',label:'Legend Lore',slot_level:5,slots_before:1,slots_after:0,time_before:0,time_after:600,results:[{target:'Bronze crown',outcome:'Private origin revealed'}],reason,source_ids:[]}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  await page.getByLabel('Character action').selectOption('spell-cast:legend-lore');
  await page.getByLabel('Spell option').selectOption(other);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('legend-lore:'+other);
  await page.getByLabel('Spell option').selectOption(subject);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('legend-lore:'+subject);
  expect(confirms).toBe(0);expect(game.actions).toEqual([]);
  await expect(page.getByText('Private origin revealed')).toHaveCount(0);
  await page.getByLabel('Spell target').selectOption('hero');
  await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Private origin revealed');
  expect(confirms).toBe(1);
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
