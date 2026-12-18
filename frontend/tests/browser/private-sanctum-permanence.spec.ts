import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
 test(`Private Sanctum expands with the paid slot and recovers permanence at ${width}px`, async ({page, game}) => {
  void game;
  await page.setViewportSize({width,height:844});
  const intent={actor_id:'hero',kind:'spell-cast',entry_id:'private-sanctum:expand-cube',slot_level:6};
  const label='Private Sanctum';
  const spells=[{id:'private-sanctum',label,known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[6],choices:[{id:"expand-cube",label:"Expand the cube by 100 feet per paid slot level above 4"}]}];
  const reason='Private Sanctum places your 300-foot cube until dispelled.';
  let saved:unknown=null, confirms=0;
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'intelligence',modifier:{value:3,derivation:[]},spells},resources:[],capabilities:[]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
   const params=new URL(route.request().url()).searchParams;
   expect(params.get('entry_id')).toBe('private-sanctum:expand-cube'); expect(params.get('slot_level')).toBe('6');
   return route.fulfill({json:{intent,rules_version:'srd-5.2.1',expected_revision:'sanctum-permanent',available:true,targets:[{id:'cube',label:'Known cube origin'}],options:['Expanded 300-foot cube at the ruled origin.'],costs:[{resource_id:'campaign-minute',amount:10},{resource_id:'spell-slot-6',amount:1}],cost_status:'fixture-only',source_ids:[]}});
  });
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const request=route.request().postDataJSON(); confirms++;
   expect(request.intent).toEqual(intent);expect(request.target_id).toBe('cube');
   saved={action_id:request.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label,outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'private-sanctum',label,slot_level:6,slots_before:2,slots_after:1,time_before:0,time_after:600,results:[{target:'Known cube',outcome:reason}],reason,source_ids:[]}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');
  const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  await page.getByLabel('Character action').selectOption('spell-cast:private-sanctum');
  await page.getByLabel('Spell option').selectOption('expand-cube');
  await page.getByRole('button',{name:'Preview action',exact:true}).click();
  const target=page.getByLabel('Spell target');
  const confirm=page.getByRole('button',{name:'Confirm action',exact:true});
  await target.selectOption('cube');await target.selectOption('');await expect(confirm).toBeDisabled();
  await expect(page.getByText(reason)).toHaveCount(0);
  expect(confirms).toBe(0);
  await target.selectOption('cube');await confirm.click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await tab.click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText(reason);
  expect(confirms).toBe(1);
 });
}
