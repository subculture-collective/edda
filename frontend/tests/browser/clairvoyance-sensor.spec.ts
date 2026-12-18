import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for(const width of [1440,390]){
 test(`Clairvoyance retained focus and fixed sensor reconnect at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spell={id:'clairvoyance',label:'Clairvoyance',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[3],choices:[{id:'seeing',label:'Seeing'},{id:'hearing',label:'Hearing'}],choice_required:true};
  let saved:unknown=null;let posts=0;
  const reason='A fixed invisible, intangible, invulnerable sensor appears for your Concentration. No remote observations are disclosed.';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;expect(params.get('entry_id')).toBe('clairvoyance:seeing');expect(params.get('slot_level')).toBe('3');
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:'clairvoyance:seeing',slot_level:3},rules_version:'srd-5.2.1',expected_revision:'clairvoyance-location',available:true,targets:[{id:'hero',label:'Self'}],options:['Ten uninterrupted minutes. Retain the 100+ GP glass eye. No remote observation.'],costs:[{resource_id:'campaign-minute',amount:10},{resource_id:'spell-slot-3',amount:1}],cost_status:'fixture-only',source_ids:[]}})
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent.slot_level).toBe(3);expect(req.intent.entry_id).toBe('clairvoyance:seeing');expect(req.target_id).toBe('hero');
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Clairvoyance',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'clairvoyance',label:'Clairvoyance',slot_level:3,slots_before:2,slots_after:1,time_before:0,time_after:600,results:[{target:'Authorized location',outcome:reason}],source_ids:[],reason}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const menu=page.getByLabel('Character action');await menu.selectOption('spell-cast:clairvoyance');await page.getByLabel('Spell option').selectOption('seeing');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption('spell-cast:clairvoyance');await page.getByLabel('Spell option').selectOption('seeing');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('No remote observations are disclosed');
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
