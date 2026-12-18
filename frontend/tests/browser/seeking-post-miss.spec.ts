import { test, expect, signIn } from './fixtures';
import type { Encounter } from '../../src/api/types';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
import { expectDocumentFits, expectReachable } from './layout';

for (const width of [1440,390]) {
 for (const decision of ['seeking-first','accept']) {
  test(`Seeking post-miss ${decision} survives reload and confirms at ${width}px`,async({page,game})=>{
   await page.setViewportSize({width,height:844});
   const encounter: Encounter={id:'fixture',status:'active',round:1,turn:0,actors:[{id:'hero',name:'Mira',player:true,hp:11,max_hp:12,initiative:20,initiative_die:19,roll:{action:'spell-attack',seeking:{cast_id:'actual-cast-id',spell_id:'ray-of-sickness',slot:1,level:10,range_feet:60},options:['seeking-first','seeking-second','accept'],target_id:'foe',attack:{weapon:'Ray of Sickness',outcome:'miss',total:9,die:2,d20s:[2,18]}}},{id:'foe',name:'Known foe',player:false,initiative:19,initiative_die:19}],budget:{action:false,bonus_action:true,movement:30},space:{distance_feet:5,line_of_sight:true,cover:'none',revision:'scene'}};
   let confirmations=0;
   let committedID='';
   let saved: unknown=null;
   await page.route('**/campaigns/alpha',route=>route.fulfill({json:{...campaign(),rules_version:'srd-5.2.1',rules_mode:'crunch'}}));
   await page.route('**/campaigns/alpha/character',route=>route.fulfill({json:{...character(),id:'hero',rules_version:'srd-5.2.1',sheet:fixture.sheet}}));
   await page.route('**/campaigns/alpha/character/action-preview?**',route=>{
    const q=new URL(route.request().url()).searchParams;
    const kind=q.get('kind')??'';
    const entry=q.get('entry_id');
    return route.fulfill({json:{intent:{actor_id:'hero',kind,...(entry?{entry_id:entry}:{})},rules_version:'srd-5.2.1',expected_revision:'held-miss',available:kind==='combat-roll-choice',reason:'Your failed roll waits for your choice.',targets:[],options:[entry==='accept'?'Accept the original miss. Nothing more spent.':'Replace the selected d20; one Sorcery Point.'],costs:entry==='seeking-first'?[{resource_id:'sorcery-points',amount:1}]:[],cost_status:'encounter',source_ids:[],encounter}});
   });
   await page.route('**/campaigns/alpha/action?**',route=>route.fulfill({json:saved?{result:saved}:null}));
   await page.route('**/campaigns/alpha/action/confirm',route=>{
    const req=route.request().postDataJSON();
    if(committedID) {expect(req.action_id).toBe(committedID);return route.fulfill({json:saved})}
    confirmations++;committedID=req.action_id;
    expect(req.intent).toEqual({actor_id:'hero',kind:'combat-roll-choice',entry_id:decision});
    expect(req.target_id).toBeUndefined();
    delete encounter.actors[0].roll;
    saved={action_id:req.action_id,turn_number:4,narrative:decision==='accept'?'Accepted original miss; nothing spent.':'Seeking Spell replaced d20 2 with 12; one point.',state_changes:[],resolution_events:[],combat_active:false};
    return decision==='seeking-first'?route.abort('failed'):route.fulfill({json:saved});
   });
   await signIn(page);await page.goto('/play/alpha');
   const choice=page.getByRole('region',{name:'Failed roll choice'});
   await expect(choice).toContainText('Original dice: first 2, second 18.');
   await expectReachable(choice.getByRole('button',{name:'Accept the failure'}));
   await expectReachable(choice.getByRole('button',{name:/Reroll the first d20/}));
   await expectDocumentFits(page);
   await page.reload();await expect(choice).toBeVisible();
   await choice.getByRole('button',{name:decision==='accept'?'Accept the failure':/Reroll the first d20/}).click();
   const preview=page.getByRole('button',{name:'Preview action',exact:true});
   await preview.scrollIntoViewIfNeeded();await preview.click();
   await expect(page.getByText('Preview ready. No action has been performed.')).toBeVisible();expect(confirmations).toBe(0);
   await choice.getByRole('button',{name:'Cancel choice'}).click();expect(confirmations).toBe(0);
   await choice.getByRole('button',{name:decision==='accept'?'Accept the failure':/Reroll the first d20/}).click();await preview.click();
   const confirm=page.getByRole('button',{name:'Confirm action',exact:true});
   await confirm.scrollIntoViewIfNeeded();await expectReachable(confirm);await confirm.click();
   if(decision==='seeking-first'){await expect(choice.getByRole('alert')).toContainText('Retry the same action');await choice.getByRole('button',{name:'Retry same action'}).click()}
   await expect(choice).toHaveCount(0);expect(confirmations).toBe(1);
   await page.reload();await expect(choice).toHaveCount(0);expect(confirmations).toBe(1);expect(game.actions).toEqual([]);
  });
 }
}
