import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const [width, style] of [[390,'blessed-warrior'],[1440,'defense']] as const) {
  test(`Paladin ${style} choice retries at ${width}px`, async ({page,game}) => {
    await page.setViewportSize({width,height:844});
    const intent={actor_id:'hero',kind:'paladin-style-choice',entry_id:'paladin-style/'+style};
    let posts=0;
    let result: unknown;
    await page.route('**/api/v1/campaigns/alpha/character', r=>r.fulfill({json:{...character(),level:2,rules_version:'srd-5.2.1',sheet:{...fixture.sheet,scope:'paladin-class-feature-isolated-fixture'}}}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',r=>r.fulfill({json:{
      intent,available:true,rules_version:'srd-5.2.1',expected_revision:'choice',targets:[],options:['Choose '+style],costs:[],source_ids:[],cost_status:'fixture-only',
    }}));
    await page.route('**/api/v1/campaigns/alpha/action?*',r=>r.fulfill({json:result?{result}:null}));
    await page.route('**/api/v1/campaigns/alpha/action/confirm',r=>{
      const request=r.request().postDataJSON();
      expect(request.intent).toEqual(intent);
      posts++;
      result={action_id:request.action_id,narrative:'Recorded '+style,turn_number:2,combat_active:false,resolution_events:[],state_changes:[]};
      return r.abort('failed');
    });
    await signIn(page); await page.goto('/play/alpha');
    await page.getByRole('tab',{name:'Character',exact:true}).click();
    const section=page.getByRole('region',{name:'Paladin Fighting Style',exact:true});
    const choose=()=>section.getByRole('combobox').selectOption(style);
    const preview=()=>section.getByRole('button',{name:'Preview Paladin Fighting Style'}).click();
    await choose(); await preview();
    await section.getByRole('button',{name:'Cancel Paladin Fighting Style'}).click();
    expect(posts).toBe(0);
    await choose(); await preview();
    await section.getByRole('button',{name:'Confirm Paladin Fighting Style'}).click();
    await expect(section.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload(); await page.getByRole('tab',{name:'Character',exact:true}).click();
    await expect(section.getByLabel('Saved Paladin Fighting Style receipt')).toContainText('Recorded '+style);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
