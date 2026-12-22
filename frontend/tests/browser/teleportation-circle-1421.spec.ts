import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for(const width of [1440,390]){
 test(`Teleportation Circle known sigil cast reconnect at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spell={id:'teleportation-circle',label:'Teleportation Circle',known:true,prepared:true,playable:true,components:['verbal','material'],components_available:true,source_id:'spell',slot_levels:[5],choices:[{id:"study-sigils",label:"Study a currently observed sigil for one minute (no slot)",slotless:true}]};
  let saved:unknown=null;let posts=0;
  const reason='Drew a 5-foot-radius circle linked to the known permanent sigil. The portal lasts one round; Edda can\'t move anyone through it yet.';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;expect(params.get('entry_id')).toBe('teleportation-circle');expect(params.get('slot_level')).toBe('5');
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:'teleportation-circle',slot_level:5},rules_version:'srd-5.2.1',expected_revision:'circle-cast',available:true,targets:[{id:'hero',label:'Self'}],options:['Known destination: South Circle. Sigil: private beta.'],costs:[{resource_id:'campaign-minute',amount:1},{resource_id:'spell-slot-5',amount:1}],cost_status:'fixture-only',source_ids:[]}})
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent.slot_level).toBe(5);expect(req.intent.entry_id).toBe('teleportation-circle');expect(req.target_id).toBe('hero');
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Teleportation Circle',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'teleportation-circle',label:'Teleportation Circle',slot_level:5,slots_before:2,slots_after:1,time_before:0,time_after:60,results:[{target:'Teleportation Circle',outcome:reason}],source_ids:[],reason}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const menu=page.getByLabel('Character action');await menu.selectOption('spell-cast:teleportation-circle');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption('spell-cast:teleportation-circle');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Edda can\'t move anyone through it yet');
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}

for(const width of [1440,390]){
 test(`Teleportation Circle Study sigils reconnect at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spell={id:'teleportation-circle',label:'Teleportation Circle',known:true,prepared:true,playable:true,components:['verbal','material'],components_available:true,source_id:'spell',slot_levels:[5],choices:[{id:"study-sigils",label:"Study a currently observed sigil for one minute (no slot)",slotless:true}]};
  let saved:unknown=null;let posts=0;
  const reason='Studied and memorized the permanent circle’s sequence: PRIVATE gamma.';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;expect(params.get('entry_id')).toBe('teleportation-circle:study-sigils');expect(Number(params.get('slot_level') ?? '0')).toBe(0);
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:'teleportation-circle:study-sigils',slot_level:0},rules_version:'srd-5.2.1',expected_revision:'circle-cast',available:true,targets:[{id:'hero',label:'Self'}],options:['Known destination: South Circle. Sigil: Study the currently observed sigil one minute.'],costs:[{resource_id:'campaign-minute',amount:1}],cost_status:'fixture-only',source_ids:[]}})
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent.slot_level ?? 0).toBe(0);expect(req.intent.entry_id).toBe('teleportation-circle:study-sigils');expect(req.target_id).toBe('hero');
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Teleportation Circle',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'teleportation-circle',label:'Teleportation Circle',choice:'study-sigils',slot_level:0,slots_before:2,slots_after:2,time_before:0,time_after:60,results:[{target:'Teleportation Circle',outcome:reason}],source_ids:[],reason}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const menu=page.getByLabel('Character action');await menu.selectOption('spell-cast:teleportation-circle');await page.getByLabel('Spell option').selectOption('study-sigils');await expect(page.getByLabel('Spell slot level')).toHaveCount(0);await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption('spell-cast:teleportation-circle');await page.getByLabel('Spell option').selectOption('study-sigils');await expect(page.getByLabel('Spell slot level')).toHaveCount(0);await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('hero');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('PRIVATE gamma');
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
