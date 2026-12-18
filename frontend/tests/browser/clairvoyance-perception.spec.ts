import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for(const width of [1440,390]){
 test(`Clairvoyance switches one private sense and shows only the authorized orb at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spell={id:'clairvoyance',label:'Clairvoyance',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[3],choices:[{id:'perceive',label:'Perceive through the selected sense',slotless:true},{id:'switch-sense',label:'Switch sense (Bonus Action)',slotless:true}],choice_required:true};
  let saved:unknown=null;let posts=0;let observer=false;let visible=false;
  const secret='Three bells ring from beyond the grove.';
  const visual='A violet pennant hangs by the root.';
  const orb="You see a luminous orb about the size of the caster's fist.";
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:observer?[]:[spell]},resources:[],capabilities:observer&&visible?[{id:'clairvoyance-visible-orb',label:orb,source_id:'srd-5.2.1:content/spells/clairvoyance',playable:false}]:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;expect(params.get('entry_id')).toBe('clairvoyance:switch-sense');expect(params.get('slot_level')).toBeNull();
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:'clairvoyance:switch-sense',slot_level:0},rules_version:'srd-5.2.1',expected_revision:'sensor',available:true,targets:[{id:'hero',label:'Self'}],options:['Only your chosen sense. Switch as a Bonus Action; no slot.'],costs:[{resource_id:'bonus-action',amount:1}],cost_status:'encounter',source_ids:[]}})
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent.slot_level).toBe(0);expect(req.intent.entry_id).toBe('clairvoyance:switch-sense');expect(req.target_id).toBe('hero');
   const reason='Bonus Action: switched to hearing. '+secret;
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Clairvoyance',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'clairvoyance',label:'Clairvoyance',slot_level:0,slots_before:2,slots_after:2,time_before:600,time_after:600,results:[{target:'Clairvoyance sensor',outcome:reason}],source_ids:[],reason}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');
  const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  const menu=page.getByLabel('Character action');
  await menu.selectOption('spell-cast:clairvoyance');await page.getByLabel('Spell option').selectOption('switch-sense');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect(page.getByText(secret)).toHaveCount(0);await expect(page.getByText(visual)).toHaveCount(0);
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption('spell-cast:clairvoyance');await page.getByLabel('Spell option').selectOption('switch-sense');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await tab.click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText(secret);
  await expect(page.getByLabel('Saved spell receipt').first()).not.toContainText(visual);
  expect(posts).toBe(1);expect(game.actions).toEqual([]);
  observer=true;saved=null;await page.reload();await tab.click();await expect(page.getByRole('paragraph').filter({hasText:'luminous orb'})).toHaveCount(0);
  visible=true;await page.reload();await tab.click();await expect(page.getByRole('paragraph').filter({hasText:'luminous orb'})).toContainText(orb);
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
