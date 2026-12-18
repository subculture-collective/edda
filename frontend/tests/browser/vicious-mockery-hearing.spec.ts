import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
const entry = 'vicious-mockery';
const token = '3c823c81-731c-42fd-a1b4-912a9e57decf';
const source = 'srd-5.2.1:content/spells/vicious-mockery';
const outcome = 'Audible contact: fails the Wisdom save; Psychic damage resolved; its next attack roll before the end of its next turn has Disadvantage.';
for (const width of [390,1440]) {
  test(`Vicious Mockery private hearing token cancel/recover at ${width}px`, async ({page, game}) => {
    await page.setViewportSize({width,height:844});
    let saved:unknown=null; let confirmations=0;
    await page.route('**/api/v1/campaigns/alpha/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[{id:entry,label:'Vicious Mockery',known:true,prepared:true,playable:true,components:['verbal'],components_available:true,source_id:source,slot_levels:[]}]},resources:[],capabilities:[]}}}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',r=>{
      const params=new URL(r.request().url()).searchParams;
      expect(params.get('entry_id')).toBe(entry);expect(params.get('slot_level')).toBeNull();
      return r.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:entry},rules_version:'srd-5.2.1',available:true,expected_revision:'private-hearing-v1',targets:[{id:token,label:'Audible contact (5 ft)',distance_feet:5,reach_feet:60}],options:['A creature you can see or hear within 60 feet.'],costs:[{resource_id:'action',amount:1}],cost_status:'fixture-only',source_ids:[source]}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm',r=>{
      const req=r.request().postDataJSON();confirmations++;
      expect(req.target_id).toBe(token);expect(req.expected_revision).toBe('private-hearing-v1');
      saved={action_id:req.action_id,turn_number:3,narrative:outcome,combat_active:true,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Vicious Mockery',outcome,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:entry,label:'Vicious Mockery',slot_level:0,slots_before:9,slots_after:9,time_before:28800,time_after:28800,dice:[6,6,6,6],total:24,results:[{target:'Audible contact',outcome}],reason:outcome,source_ids:[source]}}}]};
      return r.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
    const action=page.getByLabel('Character action');const preview=page.getByRole('button',{name:'Preview action',exact:true});const confirm=page.getByRole('button',{name:'Confirm action',exact:true});
    const offer=async()=>{await action.selectOption('spell-cast:'+entry);await preview.click();await page.getByRole('combobox',{name:'Spell target',exact:true}).selectOption(token);};
    await offer();await action.selectOption('');await expect(confirm).toHaveCount(0);expect(confirmations).toBe(0);
    await offer();await confirm.click();await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Audible contact');
    await expect(page.getByLabel('Saved spell receipt').first()).not.toContainText(token);
    expect(confirmations).toBe(1);expect(game.actions).toEqual([]);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
