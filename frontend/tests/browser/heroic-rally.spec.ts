import { test, expect, signIn } from './fixtures';
import { character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };

for (const width of [390,1440]) {
  test(`confirmed Champion turn recovers Heroic Rally receipt at ${width}px`, async ({ page, game }) => {
    await page.setViewportSize({ width, height: 844 });
    let posts=0;
    let recovered=0;
    let saved: unknown;
    const outcome='Heroic Rally restores 7 Hit Points at the start of your turn (38 to 45).';
    const encounter={id:'champion-encounter',status:'active',round:1,turn:0,actors:[{id:'hero',name:'Mira',player:true,hp:38,max_hp:148,initiative:20,initiative_die:19},{id:'foe',name:'Known rival',player:false,hp:22,max_hp:22,initiative:2,initiative_die:2}],budget:{action:true,bonus_action:true,movement:30}};
    await page.route('**/api/v1/campaigns/alpha/character',route=>route.fulfill({json:{...character(),level:18,hp:saved?45:38,max_hp:148,rules_version:'srd-5.2.1',sheet:{...fixture.sheet,scope:'fighter-18-creation-choices-isolated-fixture',capabilities:[{id:'heroic-rally',label:'Heroic Rally',playable:true}]}}}));
    await page.route('**/api/v1/campaigns/alpha/character/action-preview?*',route=>{
      const kind=new URL(route.request().url()).searchParams.get('kind');
      return route.fulfill({json:{intent:{actor_id:'hero',kind},available:kind==='combat-end-turn',rules_version:'srd-5.2.1',expected_revision:'rally-round-1',costs:[],options:['End your turn.'],targets:[],cost_status:'encounter',source_ids:[],encounter:{...encounter,round:saved?2:1}}});
    });
    await page.route('**/api/v1/campaigns/alpha/action?*',route=>{if(saved) recovered++;return route.fulfill({json:saved?{result:saved}:null});});
    await page.route('**/api/v1/campaigns/alpha/action/confirm',route=>{
      const request=route.request().postDataJSON();
      expect(request.intent.kind).toBe('combat-end-turn');
      posts++;
      saved={action_id:request.action_id,turn_number:3,combat_active:true,narrative:outcome,state_changes:[],resolution_events:[{type:'srd_heroic_rally',label:'Heroic Rally',outcome,details:{receipt:{kind:'heroic-rally',hp_before:38,hp_after:45,constitution_modifier:2,max_hp:148}}}]};
      return route.abort('failed');
    });
    await signIn(page);await page.goto('/play/alpha');
    await page.getByRole('tab',{name:'Character',exact:true}).click();
    const actions=page.getByLabel('Character action');
    const preview=page.getByRole('button',{name:'Preview action',exact:true});
    await actions.selectOption('combat-end-turn');
    await preview.click();
    await expect(page.getByRole('button',{name:'Confirm action',exact:true})).toBeVisible();
    await actions.selectOption('');
    expect(posts).toBe(0);
    await actions.selectOption('combat-end-turn');
    await preview.click();
    await page.getByRole('button',{name:'Confirm action',exact:true}).press('Enter');
    await expect(page.getByRole('alert')).toContainText('Could not confirm delivery');
    await page.reload();
    await page.getByRole('tab',{name:'Character',exact:true}).click();
    await expect.poll(()=>recovered).toBeGreaterThan(0);
    await expect(page.getByRole('region',{name:'Saved action result'})).toContainText(outcome);
    expect(posts).toBe(1);
    expect(game.actions).toEqual([]);
  });
}
