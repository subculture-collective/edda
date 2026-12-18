import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
const question='dead-ask-287a4d36-e847-4ebf-8691-57e40c80b643';
const other='dead-ask-628c4ef2-110f-447c-8b41-2a2b83d3f7b2';
for (const width of [1440,390]) {
 test(`Speak with Dead private question and reconnect at ${width}px`,async ({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spells=[{id:'speak-with-dead',label:'Speak with Dead',known:true,prepared:true,playable:true,components:['verbal','somatic','material (burning incense)'],components_available:true,source_id:'spell',slot_levels:[3],choices:[{id:'dead-dismiss',label:'Dismiss corpse session',slotless:true},{id:question,label:'Ask: Will the gate open? (5 questions remain)',slotless:true},{id:other,label:'Ask: Is the crown safe? (5 questions remain)',slotless:true}]}];
  let saved:unknown=null;let confirms=0;let entry='';let slot='';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'intelligence',modifier:{value:3,derivation:[]},spells},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;entry=params.get('entry_id')??'';slot=params.get('slot_level')??'';
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry,...(slot?{slot_level:Number(slot)}:{})},rules_version:'srd-5.2.1',expected_revision:'contact',available:true,targets:[{id:'corpse',label:'Known corpse'}],options:['Ask your question before the contact ends; no slot.'],costs:[],cost_status:'fixture-only',source_ids:[]}});
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();confirms++;
   expect(req.intent.entry_id).toBe('speak-with-dead:'+question);expect(req.intent.slot_level??0).toBe(0);expect(req.target_id).toBe('corpse');
   const reason='Speak with Dead: Answer: PRIVATE-ANSWER.';
   saved={action_id:req.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Speak with Dead',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'speak-with-dead',label:'Speak with Dead',slot_level:0,slots_before:1,slots_after:1,time_before:60,time_after:60,results:[{target:'Answer',outcome:'PRIVATE-ANSWER'}],reason,source_ids:[]}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  await page.getByLabel('Character action').selectOption('spell-cast:speak-with-dead');
  await page.getByLabel('Spell option').selectOption(other);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('speak-with-dead:'+other);
  await page.getByLabel('Spell option').selectOption(question);
  await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('speak-with-dead:'+question);expect(slot).toBe('');
  await expect(page.getByText('PRIVATE-ANSWER')).toHaveCount(0);expect(confirms).toBe(0);expect(game.actions).toEqual([]);
  await page.getByLabel('Spell target').selectOption('corpse');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('PRIVATE-ANSWER');
  expect(confirms).toBe(1);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
