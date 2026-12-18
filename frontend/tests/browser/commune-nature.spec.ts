import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
const normal = 'settlements,creature,water';
const ritual = 'ritual-' + normal;
for (const width of [1440,390]) {
  test(`Commune with Nature private receipt and ritual retry at ${width}px`, async ({page,game}) => {
    await page.setViewportSize({width,height:844});
    const spells=[{id:'commune-with-nature',label:'Commune with Nature',known:true,prepared:true,playable:true,components:['verbal','somatic'],components_available:true,source_id:'spell',slot_levels:[5],choice_required:true,choices:[{id:normal,label:'settlements, creature, water'},{id:ritual,label:'settlements, creature, water (Ritual)',slotless:true}]}];
    let saved: unknown=null; let confirmations=0; let requestEntry=''; let requestSlot='';
    await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,spellcasting:{ability:'wisdom',modifier:{value:3,derivation:[]},spells},resources:[],capabilities:[]}}}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
      const params=new URL(route.request().url()).searchParams;
      requestEntry=params.get('entry_id')??'';requestSlot=params.get('slot_level')??'';
      return route.fulfill({json:{intent:{actor_id:'hero',kind:'spell-cast',entry_id:requestEntry,...(requestSlot?{slot_level:Number(requestSlot)}:{})},rules_version:'srd-5.2.1',expected_revision:'nature-test',available:true,targets:[{id:'hero',label:'Mira (self)'}],options:['Choose three GM-ruled facts.'],costs:[{resource_id:'campaign-minute',amount:11}],cost_status:'fixture-only',source_ids:[]}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
      const r=route.request().postDataJSON();confirmations++;
      expect(r.intent.entry_id).toBe('commune-with-nature:'+ritual);expect(r.intent.slot_level??0).toBe(0);
      const reason='Commune with Nature: Secret hill gate.';
      saved={action_id:r.action_id,turn_number:3,narrative:reason,combat_active:false,state_changes:[],resolution_events:[{type:'srd_spell_cohort',label:'Commune with Nature',outcome:reason,details:{receipt:{rules_version:'srd-5.2.1',kind:'spell-cast',spell:'commune-with-nature',label:'Commune with Nature',slot_level:0,slots_before:5,slots_after:5,time_before:0,time_after:660,results:[{target:'Nature',outcome:'Secret hill gate'}],reason,source_ids:[]}}}]};
      return route.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');await page.getByRole('tab',{name:'Character',exact:true}).click();
    await page.getByLabel('Character action').selectOption('spell-cast:commune-with-nature');
    await page.getByLabel('Spell option').selectOption(normal);
    await expect(page.getByLabel('Spell slot level')).toHaveValue('5');
    await page.getByRole('button',{name:'Preview action',exact:true}).click();
    expect(requestEntry).toBe('commune-with-nature:'+normal);expect(requestSlot).toBe('5');
    await page.getByLabel('Spell option').selectOption(ritual);
    await expect(page.getByLabel('Spell slot level')).toHaveCount(0);
    await page.getByRole('button',{name:'Preview action',exact:true}).click();
    expect(requestEntry).toBe('commune-with-nature:'+ritual);expect(requestSlot).toBe('');
    await expect(page.getByText('Secret hill gate')).toHaveCount(0);
    expect(confirmations).toBe(0); expect(game.actions).toEqual([]);
    await page.getByLabel('Spell target').selectOption('hero');
    await page.getByRole('button',{name:'Confirm action',exact:true}).click();
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await page.getByRole('tab',{name:'Character',exact:true}).click();
    await expect(page.getByLabel('Saved spell receipt').first()).toContainText('Secret hill gate');
    expect(confirmations).toBe(1);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
