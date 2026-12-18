import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type:'json' };

for (const width of [1440,390]) {
 test(`Befuddlement Arcanum confirms the explicit known target and recovers a receipt at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  let confirmations=0;
  let saved: unknown=null;
  const spell={id:'befuddlement',label:'Befuddlement',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[8],choices:[{id:'arcanum',label:'Mystic Arcanum (no spell slot)'}]};
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),hp:10,max_hp:10,rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const q=new URL(route.request().url()).searchParams;
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:q.get('entry_id'),slot_level:Number(q.get('slot_level'))},rules_version:'srd-5.2.1',expected_revision:'live-source',available:true,targets:[{id:'cultist',label:'Known Cultist Fanatic',distance_feet:5}],options:['One known visible roster spellcaster: 10d12 Psychic damage, half on an Intelligence saving throw success. Failure blocks spellcasting and the Magic action. Ordinary attacks remain.'],costs:[{resource_id:'mystic-arcanum-8',amount:1}],cost_status:'encounter',source_ids:[]}});
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const request=route.request().postDataJSON();
   confirmations++;expect(request.target_id).toBe('cultist');expect(request.intent).toMatchObject({kind:'spell-cast',entry_id:'befuddlement:arcanum',slot_level:8});
   const reason='Known Cultist Fanatic fails the Intelligence save: takes 120 psychic damage; cannot cast spells or take the Magic action. Ordinary actions remain available.';
   saved={action_id:request.action_id,turn_number:3,narrative:reason,state_changes:[],combat_active:false,resolution_events:[{type:'srd_spell_cohort',label:'Befuddlement',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'befuddlement',label:'Befuddlement',slot_level:8,slots_before:0,slots_after:0,time_before:28800,time_after:28800,dice:Array(10).fill(12),total:120,results:[{target:'Known Cultist Fanatic',target_id:'cultist',outcome:reason}],reason,source_ids:[]}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');
  await page.getByRole('tab',{name:'Character',exact:true}).click();
  await page.getByLabel('Character action').selectOption('spell-cast:befuddlement');
  await page.getByLabel('Spell option').selectOption('arcanum');
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect(page.getByText(/Ordinary attacks remain/)).toBeVisible();
  await page.getByLabel('Character action').selectOption('');
  expect(confirmations).toBe(0);
  await page.getByLabel('Character action').selectOption('spell-cast:befuddlement');
  await page.getByLabel('Spell option').selectOption('arcanum');
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('cultist');
  const confirm=page.getByRole('button',{name:'Confirm action',exact:true});
  await expect(confirm).toBeEnabled();await confirm.click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Ordinary actions remain available.');
  expect(confirmations).toBe(1);expect(game.actions).toEqual([]);
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
