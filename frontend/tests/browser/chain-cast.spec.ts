import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for (const width of [1440,390]) {
 test(`Pact of the Chain free source and retry at ${width}px`,async ({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spells=[{id:'find-familiar',label:'Find Familiar',known:true,prepared:false,choice_required:true,playable:true,components:['verbal','somatic','material (incense worth 10+ GP, consumed)'],components_available:true,source_id:'srd-5.2.1:content/warlock/invocations/pact-of-the-chain',slot_levels:[1],choices:[{id:'chain-bat.fey',label:'Pact of the Chain: cast Find Familiar without a slot',slotless:true}]}];
  let saved:unknown=null;let confirms=0;let entry='';let slot='';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;entry=params.get('entry_id')??'';slot=params.get('slot_level')??'';
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry,...(slot?{slot_level:Number(slot)}:{})},rules_version:'srd-5.2.1',expected_revision:'chain-bat.fey',available:true,targets:[{id:'hero',label:'Unoccupied space'}],options:['Find Familiar uses a Magic action and incense; no spell slot.'],costs:[],cost_status:'fixture-only',source_ids:[]}});});
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();confirms++;
   expect(req.intent.entry_id).toBe('find-familiar:chain-bat.fey');expect(req.intent.slot_level??0).toBe(0);expect(req.target_id).toBe('hero');
   const reason='Pact of the Chain: Fey Bat appears; Magic action, no slot.';
   saved={action_id:req.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Find Familiar',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'find-familiar',label:'Find Familiar',slot_level:1,slots_before:0,slots_after:0,time_before:0,time_after:0,results:[{target:'Mira',outcome:reason}],reason,source_ids:[]}}}]};
   return route.abort('failed');});
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  await page.getByLabel('Character action').selectOption('spell-cast:find-familiar');
  await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
  await page.getByLabel('Spell option').selectOption('chain-bat.fey');await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('find-familiar:chain-bat.fey');expect(slot).toBe('');
  expect(confirms).toBe(0);expect(game.actions).toEqual([]);
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Pact of the Chain: Fey Bat appears; Magic action, no slot.');
  expect(confirms).toBe(1);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
