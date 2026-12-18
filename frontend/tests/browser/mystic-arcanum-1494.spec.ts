import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
for (const width of [1440,390]) {
 test(`Mystic Arcanum source replacement survives cancellation and reconnect at ${width}px`,async({page,game})=>{
  await page.setViewportSize({width,height:844});
  const entry='replace-arcanum/true-seeing/circle-of-death';
  const intent={actor_id:'hero',kind:'warlock-choice',entry_id:entry};
  const label='Replace level 6 Mystic Arcanum: True Seeing → Circle of Death';
  const choice={kind:intent.kind,entry_id:entry,label};
  const source='srd-5.2.1:content/warlock/mystic-arcanum';
  let saved:unknown=null;let posts=0;
  const reason='Warlock choice adds spell circle-of-death. It removes spell true-seeing; no other source’s grant changes.';
  await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,capabilities:[],creation_choices:saved?[]:[choice]}}}));
  await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{expect(Object.fromEntries(new URL(route.request().url()).searchParams)).toEqual(intent);return route.fulfill({json:{intent,rules_version:'srd-5.2.1',expected_revision:'warlock-arcanum-choice',available:true,targets:[],options:[reason],costs:[],cost_status:'fixture-only',source_ids:[source]}})});
  await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
  await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
   const req=route.request().postDataJSON();posts++;expect(req.intent).toEqual(intent);
   saved={action_id:req.action_id,turn_number:4,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_creation_choice',label:'Creation choice',outcome:'Warlock choice',details:{receipt:{rules_version:'srd-5.2.1',kind:'warlock-choice',class:'warlock',class_level:17,choice:entry,name:'Warlock choice',source_ids:[source],reason,warlock:{entry,added:[{source:'level',instance:'level-11',kind:'spell',id:'circle-of-death',source_id:source}],removed:[{source:'level',instance:'level-11',kind:'spell',id:'true-seeing',source_id:source}]}}}}]};
   return route.abort('failed');
  });
  await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
  const menu=page.getByLabel('Character action');
  await menu.selectOption(`warlock-choice:${entry}`);await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await menu.selectOption('');await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toHaveCount(0);expect(posts).toBe(0);
  await menu.selectOption(`warlock-choice:${entry}`);await page.getByRole('button',{name:'Preview action',exact:true}).click();
  await expect(page.getByRole('status')).toContainText('no other source’s grant changes');
  await page.getByRole('button',{name:'Confirm action',exact:true}).click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
  await expect(page.getByRole('region',{name:'Saved creation choice receipt'})).toContainText('circle-of-death');
  expect(posts).toBe(1);expect(game.actions).toEqual([]);expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
 });
}
