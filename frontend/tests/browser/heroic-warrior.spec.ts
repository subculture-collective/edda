import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import sheet from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390,1440]) {
  test(`Heroic Warrior can be cancelled and reconnects at ${width}px`, async ({page,game})=>{
    await page.setViewportSize({width,height:844});
    let posts=0;
    let saved:unknown;
    const outcome='Heroic Warrior: you give yourself Heroic Inspiration.';
    await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),level:10,rules_version:'srd-5.2.1',sheet:{...sheet.sheet,scope:'fighter-10-creation-choices-isolated-fixture',capabilities:[{id:'heroic-warrior',label:'Heroic Warrior',playable:true}]}}}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
      const q=new URL(route.request().url()).searchParams;
      const kind=q.get('kind');
      const choice=q.get('entry_id');
      const available=kind==='heroic-warrior'&&!saved;
      return route.fulfill({json:{intent:{actor_id:'hero',kind,entry_id:choice},rules_version:'srd-5.2.1',expected_revision:'fresh-start',available,reason:available?'':'The start-of-turn chance has passed.',options:[choice==='gain'?'Give yourself Heroic Inspiration.':'Decline for the current turn.'],targets:[],costs:[],cost_status:'once',source_ids:[]}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*',route=>route.fulfill({json:saved?{result:saved}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
      const req=route.request().postDataJSON();
      expect(req.intent).toMatchObject({kind:'heroic-warrior',entry_id:'gain'});
      expect(req.target_id).toBeUndefined();
      posts++;
      saved={action_id:req.action_id,turn_number:3,combat_active:true,narrative:outcome,state_changes:[],resolution_events:[{type:'srd_heroic_warrior',label:'Heroic Warrior',outcome}]};
      return route.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    const tab=page.getByRole('tab',{name:'Character',exact:true});
    await tab.click();
    const panel=page.getByRole('region',{name:'Heroic Warrior',exact:true});
    const choice=panel.getByRole('combobox',{name:'Heroic Warrior choice',exact:true});
    const preview=panel.getByRole('button',{name:'Preview Heroic Warrior',exact:true});
    await choice.selectOption('decline');
    await preview.click();
    await expect(panel).toContainText('Decline for the current turn.');
    await panel.getByRole('button',{name:'Cancel Heroic Warrior'}).click();
    expect(posts).toBe(0);
    await choice.selectOption('gain');
    await preview.click();
    await panel.getByRole('button',{name:'Confirm Heroic Warrior',exact:true}).press('Enter');
    await expect(panel.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();await tab.click();
    await expect(panel.getByLabel('Saved Heroic Warrior receipt')).toContainText(outcome);
    expect(posts).toBe(1);
    await preview.click();
    await expect(panel).toContainText('The start-of-turn chance has passed.');
    await expect(panel.getByRole('button',{name:'Confirm Heroic Warrior',exact:true})).toHaveCount(0);
    expect(game.actions).toEqual([]);
  });
}
