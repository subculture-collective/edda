import { test, expect, signIn } from './fixtures';
import type { Encounter } from '../../src/api/types';
import { campaign, character } from '../fixtures/data';
import fixture from '../fixtures/srd-check-sheet.json' with { type: 'json' };
import { expectDocumentFits, expectReachable } from './layout';

for (const width of [1440,390]) {
 for (const decision of ['empowered-spell:1,2','empowered-accept']) {
  test(`Empowered post-damage ${decision} survives reload and confirms at ${width}px`,async({page,game})=>{
   await page.setViewportSize({width,height:844});
   const encounter: Encounter={id:'fixture',status:'active',round:1,turn:0,actors:[{id:'hero',name:'Mira',player:true,hp:11,max_hp:12,initiative:20,initiative_die:19,roll:{action:'spell-damage',empowered:{cast_id:'actual-cast-id',spell_id:'ray-of-sickness',slot:2,level:10,range_feet:60,limit:2,sides:8},options:['empowered-spell','empowered-accept'],target_id:'foe',attack:{weapon:'Ray of Sickness',outcome:'hit',total:22,die:16,d20s:[18,16],damage_dice:[8,7,3],damage_type:'poison'}}},{id:'foe',name:'Known foe',player:false,initiative:19,initiative_die:19}],budget:{action:false,bonus_action:true,movement:30},space:{distance_feet:5,line_of_sight:true,cover:'none',revision:'scene'}};
   let confirmations=0;
   let committedID='';
   let saved: unknown=null;
   await page.route('**/campaigns/alpha',route=>route.fulfill({json:{...campaign(),rules_version:'srd-5.2.1',rules_mode:'crunch'}}));
   await page.route('**/campaigns/alpha/character',route=>route.fulfill({json:{...character(),id:'hero',rules_version:'srd-5.2.1',sheet:fixture.sheet}}));
   await page.route('**/campaigns/alpha/character/action-preview?**',route=>{
    const q=new URL(route.request().url()).searchParams;
    const kind=q.get('kind')??'';
    const entry=q.get('entry_id');
    return route.fulfill({json:{intent:{actor_id:'hero',kind,...(entry?{entry_id:entry}:{})},rules_version:'srd-5.2.1',expected_revision:'held-damage',available:kind==='combat-roll-choice',reason:'Your failed roll waits for your choice.',targets:[],options:[entry==='empowered-accept'?'Accept original damage. Nothing more spent.':'Replace the selected damage dice; one Sorcery Point.'],costs:entry==='empowered-spell:1,2'?[{resource_id:'sorcery-points',amount:1}]:[],cost_status:'encounter',source_ids:[],encounter}});
   });
   await page.route('**/campaigns/alpha/action?**',route=>route.fulfill({json:saved?{result:saved}:null}));
   await page.route('**/campaigns/alpha/action/confirm',route=>{
    const req=route.request().postDataJSON();
    if(committedID) {expect(req.action_id).toBe(committedID);return route.fulfill({json:saved})}
    confirmations++;committedID=req.action_id;
    expect(req.intent).toEqual({actor_id:'hero',kind:'combat-roll-choice',entry_id:decision});
    expect(req.target_id).toBeUndefined();
    delete encounter.actors[0].roll;
    saved={action_id:req.action_id,turn_number:4,narrative:decision==='empowered-accept'?'Accepted original damage; nothing spent.':'Empowered Spell replaced 8 and 7 with 1 and 2; one point.',state_changes:[],resolution_events:[],combat_active:false};
    return decision==='empowered-spell:1,2'?route.abort('failed'):route.fulfill({json:saved});
   });
   await signIn(page);await page.goto('/play/alpha');
   const choice=page.getByRole('region',{name:'Spell damage choice'});
   await expect(choice).toContainText('Original poison damage dice: 8, 7, 3.');
   await expectReachable(choice.getByRole('button',{name:'Accept original damage'}));
   await expect(choice.getByRole('button',{name:/Reroll selected damage dice/})).toBeDisabled();
   await expectDocumentFits(page);
   await page.reload();await expect(choice).toBeVisible();
   if(decision!=='empowered-accept'){await choice.getByLabel('Die 1: d8 = 8').check();await choice.getByLabel('Die 2: d8 = 7').check();await expect(choice.getByLabel('Die 3: d8 = 3')).toBeDisabled();}
   await choice.getByRole('button',{name:decision==='empowered-accept'?'Accept original damage':/Reroll selected damage dice/}).click();
   const preview=page.getByRole('button',{name:'Preview action',exact:true});
   await preview.scrollIntoViewIfNeeded();await preview.click();
   await expect(page.getByText('Preview ready. No action has been performed.')).toBeVisible();expect(confirmations).toBe(0);
   await choice.getByRole('button',{name:'Cancel choice'}).click();expect(confirmations).toBe(0);
   await choice.getByRole('button',{name:decision==='empowered-accept'?'Accept original damage':/Reroll selected damage dice/}).click();await preview.click();
   const confirm=page.getByRole('button',{name:'Confirm action',exact:true});
   await confirm.scrollIntoViewIfNeeded();await expectReachable(confirm);await confirm.click();
   if(decision==='empowered-spell:1,2'){await expect(choice.getByRole('alert')).toContainText('Retry the same action');await choice.getByRole('button',{name:'Retry same action'}).click()}
   await expect(choice).toHaveCount(0);expect(confirmations).toBe(1);
   await page.reload();await expect(choice).toHaveCount(0);expect(confirmations).toBe(1);expect(game.actions).toEqual([]);
  });
 }
}
