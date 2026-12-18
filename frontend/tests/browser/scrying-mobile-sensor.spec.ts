import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for(const width of [1440,390]){
 test(`Scrying reads private view and shows only the authorized moving orb at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spell={id:'scrying',label:'Scrying',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[5],choices:[{id:'observe',label:'See and hear through sensor',slotless:true}],choice_required:true};
  let saved:unknown=null;let posts=0;let observer=false;let visible=false;
  const secret='The subject whistles one long note.';
  const visual='A blue flag moves behind the known subject.';
  const orb="You see a luminous orb about the size of the caster's fist.";
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:observer?[]:[spell]},resources:[],capabilities:observer&&visible?[{id:'scrying-visible-orb',label:orb,source_id:'srd-5.2.1:content/spells/scrying',playable:false}]:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;expect(params.get('entry_id')).toBe('scrying:observe');expect(params.get('slot_level')).toBeNull();
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:'scrying:observe',slot_level:0},rules_version:'srd-5.2.1',expected_revision:'sensor',available:true,targets:[{id:'hero',label:'Self'}],options:['Read only the authorized current seeing and hearing. No action or slot.'],costs:[],cost_status:'encounter',source_ids:[]}})
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent.slot_level).toBe(0);expect(req.intent.entry_id).toBe('scrying:observe');expect(req.target_id).toBe('hero');
   const reason=visual+' '+secret;
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Scrying',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'scrying',label:'Scrying',slot_level:0,slots_before:2,slots_after:2,time_before:600,time_after:600,results:[{target:'Seeing through the sensor',outcome:visual},{target:'Hearing through the sensor',outcome:secret}],source_ids:[],reason}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');
  const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  const menu=page.getByLabel('Character action');
  await menu.selectOption('spell-cast:scrying');await page.getByLabel('Spell option').selectOption('observe');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect(page.getByText(secret)).toHaveCount(0);await expect(page.getByText(visual)).toHaveCount(0);
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption('spell-cast:scrying');await page.getByLabel('Spell option').selectOption('observe');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await tab.click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText(secret);
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText(visual);
  expect(posts).toBe(1);expect(game.actions).toEqual([]);
  observer=true;saved=null;await page.reload();await tab.click();await expect(page.getByRole('paragraph').filter({hasText:'luminous orb'})).toHaveCount(0);
  visible=true;await page.reload();await tab.click();await expect(page.getByRole('paragraph').filter({hasText:'luminous orb'})).toContainText(orb);
  expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
