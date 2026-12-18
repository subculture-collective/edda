import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import { startingEquipmentPreview } from '../fixtures/actions';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [1440,390]) {
  test(`Transmuted Spell confirms typed choice and recovers at ${width}px`, async ({page,game}) => {
    void game;
    await page.setViewportSize({width,height:844});
    const intent={actor_id:'hero',kind:'spell-cast',entry_id:'burning-hands+transmuted-spell=fire>cold',slot_level:1};
    let confirmations=0;
    let saved: unknown=null;
    await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:{...fixture.sheet,capabilities:[{id:'metamagic-options',label:'Metamagic options: transmuted-spell',playable:false,source_id:'sorcerer'}],spellcasting:{ability:'charisma',modifier:{value:3,derivation:[]},spells:[{playable:true,id:'burning-hands',label:'Burning Hands',known:true,prepared:true,components:['verbal','somatic'],components_available:true,slot_levels:[1],source_id:'spell'}]}}}}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
      const q=new URL(route.request().url()).searchParams;
      expect(q.get('entry_id')).toBe(intent.entry_id);
      expect(q.get('slot_level')).toBe('1');
      return route.fulfill({json:{...startingEquipmentPreview(),intent,options:['Transmuted Spell: changes fire damage to cold only. One Sorcery Point.'],targets:[{id:'hero',label:'Self (ruled area)'}],costs:[{resource_id:'sorcery-points',amount:1}]}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
      const req=route.request().postDataJSON();
      expect(req.intent).toEqual(intent);
      expect(req.target_id).toBe('hero');
      confirmations++;
      saved={action_id:req.action_id,turn_number:4,narrative:'Burning Hands uses Transmuted Spell: deals 12 cold damage; Sorcery Points 10 to 9.',combat_active:false,state_changes:[],resolution_events:[]};
      return route.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});await tab.click();
    const ctl=page.getByRole('region',{name:'Metamagic casting',exact:true});
    await ctl.getByRole('combobox',{name:'Metamagic spell',exact:true}).selectOption('burning-hands');
    await ctl.getByRole('combobox',{name:'Metamagic option',exact:true}).selectOption('transmuted-spell');
    const prepare=ctl.getByRole('button',{name:'Preview Metamagic cast'});
    await ctl.getByLabel('Replacement damage type').selectOption('fire');
    await expect(prepare).toBeDisabled();
    await ctl.getByLabel('Replacement damage type').selectOption('cold');
    await prepare.click();await expect(ctl.getByText(/changes fire damage to cold only/)).toBeVisible();
    await ctl.getByRole('button',{name:'Cancel Metamagic cast'}).click();expect(confirmations).toBe(0);
    await prepare.click();await ctl.getByRole('radio',{name:'Self (ruled area)',exact:true}).check();
    await ctl.getByRole('button',{name:'Confirm Metamagic cast'}).click();
    await expect(ctl.getByRole('button',{name:'Retry Metamagic cast'})).toBeVisible();
    await page.reload();await tab.click();
    await expect(ctl.getByRole('region',{name:'Saved Metamagic cast'})).toContainText('12 cold damage');
    expect(confirmations).toBe(1);
    expect(await page.evaluate(()=>document.documentElement.scrollWidth<=innerWidth)).toBe(true);
  });
}
