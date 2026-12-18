import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for (const width of [1440,390]) {
 test(`Magic Mouth implantation, Ritual and private receipt at ${width}px`,async ({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spells=[{id:'magic-mouth',label:'Magic Mouth',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[2],choices:[{id:'ritual',label:'Cast as a Ritual (10 minutes longer; no slot)',slotless:true}]}];
  let saved:unknown=null;let confirms=0;let entry='';let slot='';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'intelligence',modifier:{value:3,derivation:[]},spells},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;entry=params.get('entry_id')??'';slot=params.get('slot_level')??'';
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry,...(slot?{slot_level:Number(slot)}:{})},rules_version:'srd-5.2.1',expected_revision:'magic-mouth',available:true,targets:[{id:'chain',label:'A chain'}],options:['Implant your spoken message and trigger; consume 10 GP jade dust.'],costs:[{resource_id:'campaign-minute',amount:11}],cost_status:'fixture-only',source_ids:[]}});
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();confirms++;
   expect(req.intent.entry_id).toBe('magic-mouth:ritual');expect(req.intent.slot_level??0).toBe(0);expect(req.target_id).toBe('chain');
   const reason='Magic Mouth: message implanted; jade dust consumed.';
   saved={action_id:req.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Magic Mouth',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'magic-mouth',label:'Magic Mouth',slot_level:0,slots_before:1,slots_after:1,time_before:0,time_after:660,results:[{target:'Chain',outcome:'Message implanted; jade dust consumed. Your message: private signal. Trigger: private bell.'}],reason,source_ids:[]}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  await page.getByLabel('Character action').selectOption('spell-cast:magic-mouth');
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('magic-mouth');expect(slot).toBe('2');
  await page.getByLabel('Spell option').selectOption('ritual');
  await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('magic-mouth:ritual');expect(slot).toBe('');
  await expect(page.getByText('Message implanted; jade dust consumed')).toHaveCount(0);expect(confirms).toBe(0);expect(game.actions).toEqual([]);
  await page.getByLabel('Spell target').selectOption('chain');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Your message: private signal. Trigger: private bell.');
  expect(confirms).toBe(1);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
