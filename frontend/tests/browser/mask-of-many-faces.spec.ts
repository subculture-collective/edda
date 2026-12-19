import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for(const width of [1440,390]){
 test(`Mask of Many Faces slotless cast reconnect at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const entry='disguise-self:mask-of-many-faces';const spell={id:'disguise-self',label:'Disguise Self',known:true,prepared:false,playable:true,components:['verbal','somatic'],components_available:true,source_id:'mask',slot_levels:[],choice_required:true,choices:[{id:'mask-of-many-faces',label:'Mask of Many Faces (no slot)',slotless:true}]};
  let saved:unknown=null;let posts=0;
  const reason='Your body and chosen carried gear appear different for one hour.';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;if(params.get('entry_id')!==entry)return route.fulfill({json:{intent:{actor_id:'hero',kind:params.get('kind')},rules_version:'srd-5.2.1',expected_revision:'unavailable',available:false,reason:'Not in scope',targets:[],options:[],costs:[],source_ids:[]}});expect(Number(params.get('slot_level')??'0')).toBe(0);
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry,slot_level:0},rules_version:'srd-5.2.1',expected_revision:'mask-faces',available:true,targets:[{id:'hero',label:'Self'}],options:['Mask of Many Faces: Magic action, no slot.'],costs:[{resource_id:'magic-action',amount:1}],cost_status:'fixture-only',source_ids:[]}})
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent.slot_level??0).toBe(0);expect(req.intent.entry_id).toBe(entry);expect(req.target_id).toBe('hero');
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Disguise Self',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'disguise-self',label:'Disguise Self',slot_level:1,slots_before:2,slots_after:2,time_before:0,time_after:0,results:[{target:'Self',outcome:reason}],source_ids:[],reason}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const menu=page.getByLabel('Character action');await menu.selectOption('spell-cast:disguise-self');await expect(page.getByLabel('Spell slot level')).toHaveCount(0);await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption('spell-cast:disguise-self');await expect(page.getByLabel('Spell slot level')).toHaveCount(0);await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('appear different for one hour');
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
