import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const [width, held] of [[390, false], [1440, true]] as const) {
  test(`Druid Focus quarterstaff position recovers at ${width}px`, async ({page, game}) => {
    await page.setViewportSize({width,height:844});
    const intent = { actor_id:'hero', kind:'item-use', entry_id:'quarterstaff:'+(held ? 'stow' : 'hold')+'-druid-staff' };
    const label = 'Druidic Focus quarterstaff';
    let equipped = held;
    let submitted = 0;
    let saved: unknown;
    await page.route('**/api/v1/campaigns/alpha/character',r=>r.fulfill({json:{...character(),rules_version:'srd-5.2.1',sheet:fixture.sheet}}));
    await page.route('**/api/v1/campaigns/alpha/character/inventory',r=>r.fulfill({json:[{id:'quarterstaff',player_character_id:'hero',name:'Quarterstaff',item_type:'weapon',rarity:'common',quantity:1,equipped,properties:{srd521_id:'druidic-focus-quarterstaff'}}]}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',r=>r.fulfill({json:{intent,available:true,rules_version:'srd-5.2.1',expected_revision:'staff',targets:[],options:['Change held position.'],costs:[],source_ids:[]}}));
    await page.route('**/api/v1/campaigns/alpha/action?*',r=>r.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm',r=>{
      const req=r.request().postDataJSON();
      expect(req.intent).toEqual(intent);
      submitted++;
      equipped=!equipped;
      saved={action_id:req.action_id,turn_number:2,narrative:label+(equipped?' held.':' stowed.'),combat_active:false,state_changes:[],resolution_events:[]};
      return r.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab',{name:'Character',exact:true}).click();
    const panel=page.getByRole('region',{name:label,exact:true});
    const preview = () => panel.getByRole('button',{name:held?'Preview druid staff Stow Quarterstaff':'Preview druid staff Hold Quarterstaff'}).click();
    await preview(); await panel.getByRole('button',{name:'Cancel druid staff'}).click();
    expect(submitted).toBe(0);
    await preview(); await panel.getByRole('button',{name:'Confirm druid staff'}).click();
    await expect(panel.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab',{name:'Character',exact:true}).click();
    await expect(panel.getByRole('region',{name:'Saved druid staff result'})).toContainText(label+(held?' stowed.':' held.'));
    expect(submitted).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
