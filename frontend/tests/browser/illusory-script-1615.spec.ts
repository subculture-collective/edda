import {test,expect,signIn} from './fixtures';
import {character} from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with {type:'json'};
for(const width of [1440,390]){
 test(`Illusory Script private write and actor-specific view at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const spell={id:'illusory-script',label:'Illusory Script',known:true,prepared:true,playable:true,components:['somatic','material'],components_available:true,source_id:'spell',slot_levels:[1],choices:[{id:'ritual',label:'Cast as a Ritual',slotless:true}]};
  let saved:unknown=null;let posts=0;let reader=false;
  const original='PRIVATE ORIGINAL MESSAGE';
  const alternate='Public alternate story';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:reader?[]:[spell]},resources:[],capabilities:reader?[{id:'illusory-script-read:paper',label:`Illusory Script reading (Paper): ${alternate} [Different careful handwriting; language: Common]`,source_id:'srd-5.2.1:content/spells/illusory-script',playable:false}]:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;expect(params.get('entry_id')).toBe('illusory-script:ritual');
   return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:'illusory-script:ritual'},rules_version:'srd-5.2.1',expected_revision:'script-mark',available:true,targets:[{id:'paper',label:'Paper'}],options:['Your declared original text: '+original],costs:[{resource_id:'ink',amount:1}],cost_status:'fixture-only',source_ids:[]}})
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:!reader&&saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent.entry_id).toBe('illusory-script:ritual');expect(req.target_id).toBe('paper');
   const reason='Your original script is written for ten days: '+original;
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Illusory Script',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'illusory-script',label:'Illusory Script',slot_level:0,slots_before:1,slots_after:1,time_before:0,time_after:660,results:[{target:'Paper',outcome:reason}],source_ids:[],reason}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  const menu=page.getByLabel('Character action');await menu.selectOption('spell-cast:illusory-script');await page.getByLabel('Spell option').selectOption('ritual');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption('spell-cast:illusory-script');await page.getByLabel('Spell option').selectOption('ritual');await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await page.getByLabel('Spell target').selectOption('paper');await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await tab.click();await expect(page.getByLabel('Saved spell receipt').first()).toContainText(original);
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  reader=true;await page.reload();await tab.click();await expect(page.getByRole("paragraph").filter({hasText:"Illusory Script reading (Paper)"})).toContainText(alternate);
  await expect(page.getByText(original,{exact:false})).toHaveCount(0);
 });
}
