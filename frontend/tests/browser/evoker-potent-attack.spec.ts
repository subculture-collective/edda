import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440,390]) {
 test(`Potent Cantrip attack receipt at ${width}px`, async ({ page,game }) => {
  await page.setViewportSize({width,height:844});
  const root='**/api/v1/campaigns/alpha';
  const source='srd-5.2.1:character/feature/wizard/evoker/potent-cantrip';
  const spell={id:'ray-of-frost',label:'Ray of Frost',known:true,prepared:true,playable:true,components:['verbal','somatic'],components_available:true,source_id:'spell',slot_levels:[],choices:[]};
  const intent={actor_id:'hero',kind:'spell-cast',entry_id:'ray-of-frost'};
  const outcome='Miss: Potent Cantrip deals 3 cold damage (half, rounded down); no additional effect.';
  let saved:unknown=null,posts=0;
  await page.route(root+'/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'intelligence',modifier:{value:3,derivation:[]},spells:[spell]}}}}));
  await page.route(root+'/character/action-preview?*',r=>{
   expect(new URL(r.request().url()).searchParams.get('slot_level')).toBeNull();
   return r.fulfill({json:{intent,rules_version:'srd-5.2.1',expected_revision:'evoker',available:true,targets:[{id:'rival',label:'Known rival'}],options:['Potent Cantrip: a missed attack against a creature deals half damage, rounded down, and no rider.'],costs:[],source_ids:[source]}})
  });
  await page.route(root+'/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
  await page.route(root+'/action/confirm',r=>{
   const req=r.request().postDataJSON();posts++;
   expect(req.intent).toEqual(intent);expect(req.target_id).toBe('rival');
   saved={action_id:req.action_id,turn_number:4,narrative:outcome,combat_active:true,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Ray of Frost',outcome,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:spell.id,label:spell.label,slot_level:0,dice:[1,2,4],total:3,results:[{target:'Known rival',outcome}],reason:outcome,source_ids:[source]}}}]};
   return r.abort('failed');
  });
  await signIn(page); await page.goto('/play/alpha'); const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
  const menu=page.getByLabel('Character action'), preview=page.getByRole('button',{name:'Preview action',exact:true});
  await menu.selectOption('spell-cast:ray-of-frost'); await preview.click();
  await expect(page.getByText(/deals half damage, rounded down/)).toBeVisible();
  await menu.selectOption('');expect(posts).toBe(0);
  await menu.selectOption('spell-cast:ray-of-frost');await preview.click();
  const confirm=page.getByRole('button',{name:'Confirm action',exact:true});
  await page.getByLabel('Spell target').selectOption('rival');
  await confirm.click();
  await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
  await page.reload();await tab.click();
  await expect(page.getByLabel('Saved spell receipt').first()).toContainText(outcome);
  expect(posts).toBe(1);expect(game.actions).toEqual([]);
 });
}
