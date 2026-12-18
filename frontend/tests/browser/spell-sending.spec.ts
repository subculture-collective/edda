import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
const subject='read-reply';
const other='';
for (const width of [1440,390]) {
 test(`Sending switches between sending and reading and recovers a private receipt at ${width}px`,async ({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spells=[{id:'sending',label:'Sending',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[3],choices:[{id:subject,label:'Read private reply',slotless:true}]}];
  let saved:unknown=null;let confirms=0;let entry='';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'intelligence',modifier:{value:3,derivation:[]},spells},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;
   entry=params.get('entry_id')??'';
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry,slot_level: entry === 'sending' ? 3 : 0},rules_version:'srd-5.2.1',expected_revision:'sending',available:true,targets:[{id:'hero',label:'Mira (self)'}],options:['Read the private reply; no action.'],costs:[],cost_status:'fixture-only',source_ids:[]}});
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const request=route.request().postDataJSON();confirms++;
   expect(request.intent.entry_id).toBe('sending:'+subject);expect(request.intent.slot_level).toBe(0);expect(request.target_id).toBe('hero');
   const reason='Sending. Private reply: I heard you at the west stair..';
   saved={action_id:request.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Sending',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'sending',label:'Sending',slot_level:0,slots_before:1,slots_after:1,time_before:0,time_after:0,results:[{target:'Private reply',outcome:'I heard you at the west stair.'}],reason,source_ids:[]}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  await page.getByLabel('Character action').selectOption('spell-cast:sending');
  await page.getByLabel('Spell option').selectOption(other);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('sending');
  await page.getByLabel('Spell option').selectOption(subject);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('sending:'+subject);
  expect(confirms).toBe(0);expect(game.actions).toEqual([]);
  await expect(page.getByText('I heard you at the west stair.')).toHaveCount(0);
  await page.getByLabel('Spell target').selectOption('hero');
  await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('I heard you at the west stair.');
  expect(confirms).toBe(1);
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
