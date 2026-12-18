import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
const question='glibness-replace';
const other='glibness-keep';
for (const width of [1440,390]) {
 test(`Glibness optional roll replacement and reconnect at ${width}px`,async ({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spells=[{id:'glibness',label:'Glibness',known:true,prepared:true,playable:true,components:['verbal'],components_available:true,source_id:'spell',slot_levels:[8],choices:[{id:'glibness-dismiss',label:'Dismiss Glibness',slotless:true},{id:question,label:'Replace the Charisma check rolled 4 with 15',slotless:true},{id:other,label:'Keep the Charisma check rolled 4',slotless:true}]}];
  let saved:unknown=null;let confirms=0;let entry='';let slot='';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'intelligence',modifier:{value:3,derivation:[]},spells},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;entry=params.get('entry_id')??'';slot=params.get('slot_level')??'';
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry,...(slot?{slot_level:Number(slot)}:{})},rules_version:'srd-5.2.1',expected_revision:'glibness',available:true,targets:[{id:'hero',label:'Mira (self)'}],options:['Choose whether to keep the rolled 4 or use 15; no slot.'],costs:[],cost_status:'fixture-only',source_ids:[]}});
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();confirms++;
   expect(req.intent.entry_id).toBe('glibness:'+question);expect(req.intent.slot_level??0).toBe(0);expect(req.target_id).toBe('hero');
   const reason='Glibness: kept d20 result 4 replaced by 15, total 18.';
   saved={action_id:req.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Glibness',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'glibness',label:'Glibness',slot_level:0,slots_before:1,slots_after:1,time_before:60,time_after:60,results:[{target:'Charisma check',outcome:'total 18'}],reason,source_ids:[]}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  await page.getByLabel('Character action').selectOption('spell-cast:glibness');
  await page.getByLabel('Spell option').selectOption(other);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('glibness:'+other);
  await page.getByLabel('Spell option').selectOption(question);
  await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect.poll(() => entry).toBe('glibness:'+question);expect(slot).toBe('');
  await expect(page.getByText('total 18')).toHaveCount(0);expect(confirms).toBe(0);expect(game.actions).toEqual([]);
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('total 18');
  expect(confirms).toBe(1);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
