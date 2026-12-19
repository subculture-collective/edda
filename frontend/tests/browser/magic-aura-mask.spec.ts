import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for(const width of [1440,390]){
 test(`Arcanist’s Magic Aura mask reconnect at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const entry='arcanists-magic-aura:mask-as-humanoid';const spell={id:'arcanists-magic-aura',label:'Arcanist’s Magic Aura',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[2],choices:[{id:'mask-as-humanoid',label:'Creature Mask: humanoid'}]};
  let saved:unknown=null;let posts=0;
  const reason='The creature carries the illusion for 24 hours.';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;if(params.get('entry_id')!==entry)return route.fulfill({json:{intent:{actor_id:'hero',kind:params.get('kind')},rules_version:'srd-5.2.1',expected_revision:'unavailable',available:false,reason:'Not in scope',targets:[],options:[],costs:[],source_ids:[]}});expect(params.get('slot_level')).toBe('2');
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry,slot_level:2},rules_version:'srd-5.2.1',expected_revision:'scrying-save',available:true,targets:[{id:'hero',label:'Self'}],options:['The selected Mask applies only to magic; actual creature statistics are unchanged.'],costs:[{resource_id:'magic-action',amount:1},{resource_id:'spell-slot-2',amount:1}],cost_status:'fixture-only',source_ids:[]}})
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent.slot_level).toBe(2);expect(req.intent.entry_id).toBe(entry);expect(req.target_id).toBe('hero');
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Arcanist’s Magic Aura',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'arcanists-magic-aura',label:'Arcanist’s Magic Aura',slot_level:2,slots_before:2,slots_after:1,time_before:0,time_after:0,results:[{target:'Known creature',outcome:reason}],source_ids:[],reason}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const menu=page.getByLabel('Character action');await menu.selectOption('spell-cast:arcanists-magic-aura');await page.getByLabel('Spell option').selectOption('mask-as-humanoid');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption('spell-cast:arcanists-magic-aura');await page.getByLabel('Spell option').selectOption('mask-as-humanoid');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('carries the illusion for 24 hours');
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
