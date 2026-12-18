import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
const subject='probe';
const other='read-again';
for (const width of [1440,390]) {
 test(`Detect Thoughts probes same target and recovers private awareness receipt at ${width}px`,async ({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spells=[{id:'detect-thoughts',label:'Detect Thoughts',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[2],choices:[{id:subject,label:'Probe the same creature on your next turn',slotless:true},{id:other,label:'Read surface thought',slotless:true}]}];
  let saved:unknown=null;let confirms=0;let entry='';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;
   entry=params.get('entry_id')??'';
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry,slot_level:0},rules_version:'srd-5.2.1',expected_revision:'detect-thoughts',available:true,targets:[{id:'contact-opaque',label:'Previously sensed thoughts'}],options:['Magic action; no slot.'],costs:[{resource_id:'magic-action',amount:1}],cost_status:'fixture-only',source_ids:[]}});
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const request=route.request().postDataJSON();confirms++;
   expect(request.intent.entry_id).toBe('detect-thoughts:'+subject);expect(request.intent.slot_level).toBe(0);expect(request.target_id).toBe('contact-opaque');
   const reason='Detect Thoughts. The creature knows you probed its thoughts. Fear of a secret door is foremost.';
   saved={action_id:request.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Detect Thoughts',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'detect-thoughts',label:'Detect Thoughts',slot_level:0,slots_before:1,slots_after:1,time_before:0,time_after:0,results:[{target:'Deeper thought',outcome:'Fear of a secret door is foremost.'}],reason,source_ids:[]}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  await page.getByLabel('Character action').selectOption('spell-cast:detect-thoughts');
  await page.getByLabel('Spell option').selectOption(other);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('detect-thoughts:'+other);
  await page.getByLabel('Spell option').selectOption(subject);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('detect-thoughts:'+subject);
  expect(confirms).toBe(0);expect(game.actions).toEqual([]);
  await expect(page.getByText('Fear of a secret door is foremost.')).toHaveCount(0);
  await page.getByLabel('Spell target').selectOption('contact-opaque');
  await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Fear of a secret door is foremost.');
  expect(confirms).toBe(1);
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
