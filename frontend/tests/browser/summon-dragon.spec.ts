import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440, 390]) {
  test('Summon Dragon keeps the selected slot and recovers a lost receipt at '+width+'px', async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    const spells = [{id:'summon-dragon',label:'Summon Dragon',known:true,prepared:true,playable:true,components:['verbal','somatic','material'],components_available:true,source_id:'spell',slot_levels:[5,6],choice_required:true,choices:[{id:'cold-fire',label:'Cold resistance; Fire Breath'}]}];
    await page.route('**/api/v1/campaigns/alpha/character', route => route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells},resources:[],capabilities:[]}}}));
    let saved:unknown=null;
    let confirms=0;
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*', route => {
      const q=new URL(route.request().url()).searchParams;
      expect(q.get('entry_id')).toBe('summon-dragon:cold-fire');
      return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:'summon-dragon:cold-fire',slot_level:Number(q.get('slot_level'))},rules_version:'srd-5.2.1',expected_revision:'dragon-current-place',available:true,targets:[{id:'space',label:'Authorized unoccupied Large space'}],options:['Keep your 500+ GP dragon-engraved object.'],costs:[{resource_id:'spell-slot-'+q.get('slot_level'),amount:1}],cost_status:'fixture-only',source_ids:[]}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*', route => route.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm', route => {
      const req=route.request().postDataJSON();
      expect(req.intent.slot_level).toBe(6);
      expect(req.target_id).toBe('space');
      confirms++;
      const description='Manifests with AC 20 and 60 Hit Points.';
      saved={action_id:req.action_id,turn_number:3,narrative:description,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Summon Dragon',outcome:description,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'summon-dragon',label:'Summon Dragon',slot_level:6,slots_before:1,slots_after:0,time_before:0,time_after:0,results:[{target:'Draconic Spirit',outcome:description}],reason:description,source_ids:[]}}}]};
      return route.abort('failed');
    });
    await signIn(page);
    await page.goto('/play/alpha');
    await page.getByRole('tab',{name:'Character',exact:true}).click();
    await page.getByLabel('Character action').selectOption('spell-cast:summon-dragon');
    await page.getByLabel('Spell option').selectOption('cold-fire');
    await page.getByLabel('Spell slot level').selectOption('6');
    await page.getByRole('button',{name:'Preview action',exact:true}).click();
    await page.getByLabel('Spell target').selectOption('space');
    await page.getByLabel('Spell target').selectOption('');
    await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toBeDisabled();
    expect(confirms).toBe(0);
    expect(game.actions).toEqual([]);
    await page.getByLabel('Spell target').selectOption('space');
    await page.getByRole('button',{name:'Confirm action',exact:true}).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await page.getByRole('tab',{name:'Character',exact:true}).click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText('AC 20 and 60 Hit Points');
    expect(confirms).toBe(1);
  });
}
