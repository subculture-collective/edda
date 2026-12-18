import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for (const width of [1440,390]) {
 test(`Familiar touch delivery uses own Reaction and slot at ${width}px`,async ({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spell={id:'protection-from-energy',label:'Protection from Energy',known:true,prepared:true,choice_required:true,playable:true,components:['verbal','somatic'],components_available:true,source_id:'srd-5.2.1:content/spells/protection-from-energy',slot_levels:[3],choices:[{id:'fire',label:'Fire'},{id:'familiar-touch-fire',label:'Deliver through your familiar: Fire'}]};
  const intent={actor_id:'hero',kind:'spell-cast',entry_id:'protection-from-energy:familiar-touch-fire',slot_level:3};
  let saved:unknown=null;let confirms=0;
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,scope:'wizard-5-features-isolated-fixture',spellcasting:{ability:'intelligence',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;
   expect(params.get('entry_id')).toBe(intent.entry_id);expect(params.get('slot_level')).toBe('3');
   return route.fulfill({json:{intent,rules_version:'srd-5.2.1',expected_revision:'touch',available:true,targets:[{id:'ally',label:'Your willing companion'}],options:['Deliver this touch through your familiar. Spend its own Reaction, not yours, alongside the normal spell cast.'],costs:[{resource_id:'magic-action',amount:1},{resource_id:'spell-slot-3',amount:1}],cost_status:'encounter',source_ids:[]}});});
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();confirms++;
   expect(req.intent).toEqual(intent);expect(req.target_id).toBe('ally');
   const reason='Protection from Energy. Your familiar spent its own Reaction to deliver the touch.';
   saved={action_id:req.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Protection from Energy',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'protection-from-energy',label:'Protection from Energy',slot_level:3,slots_before:2,slots_after:1,time_before:0,time_after:0,results:[{target:'Your willing companion',outcome:'Fire Resistance'}],reason,source_ids:[]}}}]};
   return route.abort('failed');});
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  await page.getByLabel('Character action').selectOption('spell-cast:protection-from-energy');
  await page.getByLabel('Spell option').selectOption('familiar-touch-fire');
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect(page.getByText(/Spend its own Reaction/)).toBeVisible();
  expect(confirms).toBe(0);expect(game.actions).toEqual([]);
  await page.getByLabel('Spell target').selectOption('ally');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('own Reaction');
  expect(confirms).toBe(1);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
