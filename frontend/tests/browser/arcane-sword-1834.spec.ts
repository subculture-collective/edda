import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
const entry='arcane-sword:move-and-attack';
for(const width of [1440,390]){
 test(`Arcane Sword repeat attack reconnect at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spell={id:'arcane-sword',label:'Arcane Sword',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[7],choices:[{id:'move-and-attack',label:'Move and attack again',slotless:true}]};
  let saved:unknown=null;let posts=0;
  const reason='The spectral sword hits the guard for 17 Force damage.';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[spell]},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;expect(params.get('entry_id')).toBe(entry);expect(Number(params.get('slot_level') ?? 0)).toBe(0);
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry,slot_level:0},rules_version:'srd-5.2.1',expected_revision:'arcane-sword-save',available:true,targets:[{id:'guard',label:'Guard'}],options:['The target is within 5 feet of the sword; retain your 250 GP miniature sword.'],costs:[{resource_id:'bonus-action',amount:1}],cost_status:'fixture-only',source_ids:[]}})
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent.slot_level ?? 0).toBe(0);expect(req.intent.entry_id).toBe(entry);expect(req.target_id).toBe('guard');
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Arcane Sword',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'arcane-sword',label:'Arcane Sword',slot_level:0,slots_before:1,slots_after:1,time_before:0,time_after:0,results:[{target:'Guard',outcome:reason}],source_ids:[],reason}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const menu=page.getByLabel('Character action');await menu.selectOption('spell-cast:arcane-sword');await page.getByLabel('Spell option').selectOption('move-and-attack');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption('spell-cast:arcane-sword');await page.getByLabel('Spell option').selectOption('move-and-attack');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('guard');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText('17 Force damage');
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
