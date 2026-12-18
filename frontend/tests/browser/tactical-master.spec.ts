import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import sheet from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390,1440]) {
  test(`Tactical Master commits one attack-only substitution at ${width}px`,async({page,game})=>{
    await page.setViewportSize({width,height:844});
    let posts=0;
    let saved:unknown;
    const outcome='Tactical Master replaces Graze with Sap for this attack.';
    await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),level:9,rules_version:'srd-5.2.1',sheet:{...sheet.sheet,scope:'fighter-9-features-isolated-fixture',capabilities:[{id:'tactical-master',label:'Tactical Master',playable:true}]}}}));
    await page.route('**/api/v1/campaigns/alpha/character/inventory',route=>route.fulfill({json:[{id:'great',campaign_id:'alpha',name:'Greatsword',description:'Known held weapon',item_type:'weapon',rarity:'common',properties:{srd521_id:'greatsword'},equipped:true,quantity:1}]}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
      const q=new URL(route.request().url()).searchParams;
      const change=q.get('entry_id')==='great+tactical-sap';
      return route.fulfill({json:{intent:{actor_id:'hero',kind:q.get('kind'),entry_id:q.get('entry_id')},expected_revision:'attack-sap',rules_version:'srd-5.2.1',available:change,targets:change?[{id:'foe',label:'Known wolf'}]:[],options:change?[outcome]:[],costs:[],cost_status:'encounter',source_ids:[]}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
      const req=route.request().postDataJSON();
      expect(req.intent).toMatchObject({kind:'martial-attack',entry_id:'great+tactical-sap'});
      expect(req.expected_revision).toBe('attack-sap');
      expect(req.target_id).toBe('foe');
      posts++;
      saved={action_id:req.action_id,turn_number:3,narrative:outcome,combat_active:true,resolution_events:[],state_changes:[]};
      return route.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});
    await tab.click();
    const panel=page.getByRole('region',{name:'Tactical Master',exact:true});
    await panel.getByRole('combobox',{name:'Tactical Master weapon',exact:true}).selectOption('great');
    await panel.getByRole('combobox',{name:'Substitute mastery',exact:true}).selectOption('sap');
    const preview=panel.getByRole('button',{name:'Preview Tactical Master attack'});
    await preview.click();
    await expect(panel).toContainText(outcome);
    await panel.getByRole('button',{name:'Cancel Tactical Master attack'}).click();
    expect(posts).toBe(0);
    await preview.click();
    await panel.getByRole('combobox',{name:'Tactical Master target',exact:true}).selectOption('foe');
    await panel.getByRole('button',{name:'Confirm Tactical Master attack'}).press('Enter');
    await expect(panel.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await tab.click();
    await expect(panel.getByLabel('Saved Tactical Master receipt')).toContainText(outcome);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
