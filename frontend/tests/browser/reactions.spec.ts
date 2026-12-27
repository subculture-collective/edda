import { test, expect, signIn } from './fixtures';
import { campaign, character } from '../fixtures/data';
import { readFileSync } from 'node:fs';
import type { Encounter } from '../../src/api/types';
import { expectDocumentFits, expectReachable } from './layout';

const sheetFixture = JSON.parse(readFileSync(new URL('../fixtures/srd-check-sheet.json', import.meta.url), 'utf8'));

for (const [width,height] of [[1366,768],[360,800]]) {
 for (const response of ['attack','decline']) {
  test(`saved reaction ${response} offers consent and reloads at ${width}x${height}`,async({page,game})=>{
   await page.setViewportSize({width,height});
   const encounter: Encounter = {id:'encounter',status:'active',round:1,turn:1,actors:[{id:'hero',name:'Mira',player:true,hp:11,max_hp:12,initiative:20,initiative_die:19},{id:'foe',name:'Practice foe',player:false,hp:20,max_hp:20,initiative:19,initiative_die:19}],budget:{action:false,bonus_action:true,movement:30},space:{distance_feet:5,line_of_sight:true,cover:'none',revision:'scene'},reaction:{available:true,pending:{id:'trigger',target_id:'foe',weapon_id:'sword',space_revision:'scene'}}};
   const confirmations: {intent:{kind:string};target_id?:string;action_id:string}[]=[];
   await page.route('**/campaigns/alpha',route=>route.fulfill({json:{...campaign(),rules_version:'srd-5.2.1',rules_mode:'crunch'}}));
   await page.route('**/campaigns/alpha/character',route=>route.fulfill({json:{...character(),id:'hero',rules_version:'srd-5.2.1',sheet:sheetFixture.sheet}}));
   await page.route('**/campaigns/alpha/character/action-preview?**',route=>{
    const kind=new URL(route.request().url()).searchParams.get('kind');
    return route.fulfill({json:{intent:{actor_id:'hero',kind,...(kind==='combat-react'?{entry_id:'sword'}:{})},rules_version:'srd-5.2.1',expected_revision:'trigger-revision',available:kind==='combat-react'||kind==='combat-decline-reaction',encounter,targets:kind==='combat-react'?[{id:'foe',label:'Practice foe',distance_feet:5,reach_feet:5}]:[],options:['Opportunity attack before leaving reach.'],costs:kind==='combat-react'?[{resource_id:'reaction',amount:1}]:[],cost_status:'encounter',source_ids:[]}});
   });
   await page.route('**/campaigns/alpha/action?**',route=>route.fulfill({json:null}));
   await page.route('**/campaigns/alpha/action/confirm',route=>{
    confirmations.push(route.request().postDataJSON());
    encounter.reaction={available:true};encounter.turn=0;encounter.round=2;encounter.space!.distance_feet=10;
    return route.fulfill({json:{action_id:confirmations[0].action_id,turn_number:4,narrative:response==='attack'?'One reaction spent; recovered at the start of your next turn.':'Opportunity attack declined. No reaction spent.',state_changes:[],resolution_events:[],combat_active:false}});
   });
   await signIn(page);await page.goto('/play/alpha');
   const choice=page.getByRole('region',{name:'Reaction choice'});
   await expect(choice).toContainText('Practice foe is about to move out of your 5-foot reach');
   await expectReachable(page.getByRole('button',{name:'Preview opportunity attack'}));
   await expectReachable(page.getByRole('button',{name:'Preview decline',exact:true}));
   await expectDocumentFits(page);
   expect(confirmations).toEqual([]);
   await page.reload();
   await expect(choice).toBeVisible();
   await page.getByRole('button',{name:response==='attack'?'Preview opportunity attack':'Preview decline',exact:true}).click();
   const preview=page.getByRole('button',{name:'Preview action',exact:true});
   await preview.scrollIntoViewIfNeeded();await preview.click();
   await expect(page.getByText('Preview ready. No action has been performed.')).toBeVisible();
   expect(confirmations).toEqual([]);
   if(response==='attack')await expect(page.getByText(/reaction: 1/)).toBeVisible();
   const confirm=page.getByRole('button',{name:'Confirm action',exact:true});
   await confirm.scrollIntoViewIfNeeded();await expectReachable(confirm);await expectDocumentFits(page);
   await confirm.click();
   await expect(choice).toHaveCount(0);
   await expect(page.getByRole('region',{name:'Encounter turns'})).toContainText('Distance: 10 ft');
   expect(confirmations).toHaveLength(1);
   expect(confirmations[0].intent.kind).toBe(response==='attack'?'combat-react':'combat-decline-reaction');
   if(response==='attack')expect(confirmations[0].target_id).toBe('foe');
   expect(game.actions).toEqual([]);
  });
 }
}

for (const [width,height] of [[1366,768],[360,800]]) {
 for (const response of ['rebuke','free rebuke','retaliation','unarmed retaliation']) {
  test(`a damaging hit offers ${response} and confirms it at ${width}x${height}`,async({page,game})=>{
   await page.setViewportSize({width,height});
   // An Infernal Tiefling without a slot casts it once from its legacy.
   const free=response==='free rebuke',strikes=response==='unarmed retaliation',retaliates=strikes||response==='retaliation';
   const attack={weapon:'Unarmed Strike',outcome:'hit',die:15,total:17,damage:1,damage_type:'bludgeoning'};
   const encounter: Encounter = {id:'encounter',status:'active',round:1,turn:1,actors:[{id:'hero',name:'Mira',player:true,hp:10,max_hp:11,initiative:20,initiative_die:19},{id:'foe',name:'Practice foe',player:false,hp:20,max_hp:20,initiative:19,initiative_die:19}],budget:{action:true,bonus_action:true,movement:30},space:{distance_feet:5,line_of_sight:true,cover:'none',revision:'scene'},reaction:{available:true,pending:{id:'trigger',target_id:'foe',weapon_id:'00000000-0000-0000-0000-000000000000',space_revision:'scene',damaged:{index:1,taken:1,hellish_rebuke:response!=='retaliation',retaliation:retaliates,attack}}}};
   const sheet={...sheetFixture.sheet,resources:[...sheetFixture.sheet.resources,free?{id:'species-spell-hellish-rebuke',label:'Hellish Rebuke without a slot',current:1,maximum:1,source_id:'srd-5.2.1:content/species/tiefling'}:{id:'spell-slot-3',label:'Level 3 spell slots',current:2,maximum:2,source_id:'srd-5.2.1:content/warlock/pact-magic'}]};
   const confirmations: {intent:{kind:string;slot_level?:number;entry_id?:string};action_id:string}[]=[];
   const previews: string[]=[];
   await page.route('**/campaigns/alpha',route=>route.fulfill({json:{...campaign(),rules_version:'srd-5.2.1',rules_mode:'crunch'}}));
   await page.route('**/campaigns/alpha/character',route=>route.fulfill({json:{...character(),id:'hero',rules_version:'srd-5.2.1',sheet}}));
   await page.route('**/api/v1/campaigns/alpha/character/inventory',route=>route.fulfill({json:[{id:'sword',campaign_id:'alpha',description:'Fixture sword',rarity:'common',name:'Longsword',item_type:'weapon',properties:{srd521_id:'longsword'},equipped:true,quantity:1}]}));
   await page.route('**/campaigns/alpha/character/action-preview?**',route=>{
    const url=new URL(route.request().url());
    const kind=url.searchParams.get('kind')??'';
    previews.push(url.search);
    const rebuke=kind==='combat-hellish-rebuke';
    return route.fulfill({json:{intent:{actor_id:'hero',kind,...(rebuke?free?{entry_id:'species',slot_level:1}:{slot_level:3}:{}),...(kind==='combat-react'?{entry_id:strikes?'damage':'sword'}:{})},rules_version:'srd-5.2.1',expected_revision:'trigger-revision',available:true,encounter,targets:kind==='combat-react'?[{id:'foe',label:'Practice foe',distance_feet:5,reach_feet:5}]:[],options:[rebuke?'Hellish Rebuke: 4d10 Fire.':'Retaliation: one melee attack.'],costs:[{resource_id:'reaction',amount:1},...(rebuke?[{resource_id:free?'species-spell-hellish-rebuke':'spell-slot-3',amount:1}]:[])],cost_status:'encounter',source_ids:[]}});
   });
   await page.route('**/campaigns/alpha/action?**',route=>route.fulfill({json:null}));
   await page.route('**/campaigns/alpha/action/confirm',route=>{
    confirmations.push(route.request().postDataJSON());
    encounter.reaction={available:false};encounter.turn=0;encounter.round=2;
    return route.fulfill({json:{action_id:confirmations[0].action_id,turn_number:4,narrative:'One reaction spent.',state_changes:[],resolution_events:[],combat_active:false}});
   });
   await signIn(page);await page.goto('/play/alpha');
   const choice=page.getByRole('region',{name:'Reaction choice'});
   await expect(choice).toContainText('hit you for 1 bludgeoning damage, which you have taken');
   const button=page.getByRole('button',{name:free?'Preview Hellish Rebuke without a slot':response==='rebuke'?'Preview Hellish Rebuke':strikes?'Preview Retaliation with an Unarmed Strike':'Preview Retaliation with Longsword',exact:true});
   await expectReachable(button);
   if(free)await expect(page.getByRole('button',{name:'Preview Hellish Rebuke',exact:true})).toHaveCount(0);
   await expectReachable(page.getByRole('button',{name:'Preview decline',exact:true}));
   await expectDocumentFits(page);
   await button.click();
   const preview=page.getByRole('button',{name:'Preview action',exact:true});
   await preview.scrollIntoViewIfNeeded();await preview.click();
   await expect(page.getByText('Preview ready. No action has been performed.')).toBeVisible();
   expect(confirmations).toEqual([]);
   expect(previews.at(-1)).toContain(free?'entry_id=species&slot_level=1':response==='rebuke'?'slot_level=3':strikes?'entry_id=damage':'entry_id=sword');
   const confirm=page.getByRole('button',{name:'Confirm action',exact:true});
   await confirm.scrollIntoViewIfNeeded();await expectReachable(confirm);await expectDocumentFits(page);
   await confirm.click();
   await expect(choice).toHaveCount(0);
   expect(confirmations).toHaveLength(1);
   expect(confirmations[0].intent.kind).toBe(retaliates?'combat-react':'combat-hellish-rebuke');
   if(!retaliates)expect(confirmations[0].intent.slot_level).toBe(free?1:3);
   expect(game.actions).toEqual([]);
  });
 }
}

for (const [width,height] of [[1366,768],[360,800]]) {
 test(`a waiting hit offers Shield and confirms it at ${width}x${height}`,async({page,game})=>{
  await page.setViewportSize({width,height});
  const attack={weapon:'Unarmed Strike',outcome:'hit',die:12,total:14,damage:1,damage_type:'bludgeoning'};
  const encounter: Encounter = {id:'encounter',status:'active',round:1,turn:1,actors:[{id:'hero',name:'Mira',player:true,hp:10,max_hp:11,initiative:20,initiative_die:19},{id:'foe',name:'Practice foe',player:false,hp:20,max_hp:20,initiative:19,initiative_die:19}],budget:{action:true,bonus_action:true,movement:30},space:{distance_feet:5,line_of_sight:true,cover:'none',revision:'scene'},reaction:{available:true,pending:{id:'trigger',target_id:'foe',weapon_id:'00000000-0000-0000-0000-000000000000',space_revision:'scene',shield:{index:0,armor_class:11,attack}}}};
  const sheet={...sheetFixture.sheet,resources:[...sheetFixture.sheet.resources,{id:'spell-slot-3',label:'Level 3 spell slots',current:2,maximum:2,source_id:'srd-5.2.1:content/warlock/pact-magic'}]};
  const confirmations: {intent:{kind:string;slot_level?:number;entry_id?:string};action_id:string}[]=[];
  const previews: string[]=[];
  await page.route('**/campaigns/alpha',route=>route.fulfill({json:{...campaign(),rules_version:'srd-5.2.1',rules_mode:'crunch'}}));
  await page.route('**/campaigns/alpha/character',route=>route.fulfill({json:{...character(),id:'hero',rules_version:'srd-5.2.1',sheet}}));
  await page.route('**/api/v1/campaigns/alpha/character/inventory',route=>route.fulfill({json:[{id:'sword',campaign_id:'alpha',description:'Fixture sword',rarity:'common',name:'Longsword',item_type:'weapon',properties:{srd521_id:'longsword'},equipped:true,quantity:1}]}));
  await page.route('**/campaigns/alpha/character/action-preview?**',route=>{
   const url=new URL(route.request().url());
   const kind=url.searchParams.get('kind')??'';
   previews.push(url.search);
   const rebuke=kind==='combat-shield';
   return route.fulfill({json:{intent:{actor_id:'hero',kind,...(rebuke?{slot_level:3}:{}),...(kind==='combat-react'?{entry_id:'sword'}:{})},rules_version:'srd-5.2.1',expected_revision:'trigger-revision',available:true,encounter,targets:kind==='combat-react'?[{id:'foe',label:'Practice foe',distance_feet:5,reach_feet:5}]:[],options:[rebuke?'Shield: +5 Armor Class until the start of your next turn.':'Unexpected.'],costs:[{resource_id:'reaction',amount:1},...(rebuke?[{resource_id:'spell-slot-3',amount:1}]:[])],cost_status:'encounter',source_ids:[]}});
  });
  await page.route('**/campaigns/alpha/action?**',route=>route.fulfill({json:null}));
  await page.route('**/campaigns/alpha/action/confirm',route=>{
   confirmations.push(route.request().postDataJSON());
   encounter.reaction={available:false};encounter.turn=0;encounter.round=2;
   return route.fulfill({json:{action_id:confirmations[0].action_id,turn_number:4,narrative:'One reaction spent.',state_changes:[],resolution_events:[],combat_active:false}});
  });
  await signIn(page);await page.goto('/play/alpha');
  const choice=page.getByRole('region',{name:'Reaction choice'});
  await expect(choice).toContainText('which is waiting. You may cast Shield');
  const button=page.getByRole('button',{name:'Preview Shield'});
  await expectReachable(button);
  await expectReachable(page.getByRole('button',{name:'Preview decline',exact:true}));
  await expectDocumentFits(page);
  await button.click();
  const preview=page.getByRole('button',{name:'Preview action',exact:true});
  await preview.scrollIntoViewIfNeeded();await preview.click();
  await expect(page.getByText('Preview ready. No action has been performed.')).toBeVisible();
  expect(confirmations).toEqual([]);
  expect(previews.at(-1)).toContain('slot_level=3');
  const confirm=page.getByRole('button',{name:'Confirm action',exact:true});
  await confirm.scrollIntoViewIfNeeded();await expectReachable(confirm);await expectDocumentFits(page);
  await confirm.click();
  await expect(choice).toHaveCount(0);
  expect(confirmations).toHaveLength(1);
  expect(confirmations[0].intent.kind).toBe('combat-shield');
  expect(confirmations[0].intent.slot_level).toBe(3);
  expect(game.actions).toEqual([]);
 });
}

for (const [width,height] of [[1366,768],[360,800]]) {
 test(`a foe's waiting spell offers Counterspell and confirms it at ${width}x${height}`,async({page,game})=>{
  await page.setViewportSize({width,height});
  const encounter: Encounter = {id:'encounter',status:'active',round:1,turn:1,actors:[{id:'hero',name:'Mira',player:true,hp:10,max_hp:11,initiative:20,initiative_die:19},{id:'foe',name:'Acolyte',player:false,hp:5,max_hp:11,initiative:19,initiative_die:19}],budget:{action:true,bonus_action:false,movement:30},space:{distance_feet:30,line_of_sight:true,cover:'none',revision:'scene'},reaction:{available:true,pending:{id:'trigger',target_id:'foe',weapon_id:'00000000-0000-0000-0000-000000000000',space_revision:'scene',foe_spell:{spell:'healing-word'}}}};
  const sheet={...sheetFixture.sheet,resources:[...sheetFixture.sheet.resources,{id:'spell-slot-3',label:'Level 3 spell slots',current:2,maximum:2,source_id:'srd-5.2.1:content/wizard/spellcasting'}]};
  const confirmations: {intent:{kind:string;slot_level?:number};action_id:string}[]=[];
  const previews: string[]=[];
  await page.route('**/campaigns/alpha',route=>route.fulfill({json:{...campaign(),rules_version:'srd-5.2.1',rules_mode:'crunch'}}));
  await page.route('**/campaigns/alpha/character',route=>route.fulfill({json:{...character(),id:'hero',rules_version:'srd-5.2.1',sheet}}));
  await page.route('**/api/v1/campaigns/alpha/character/inventory',route=>route.fulfill({json:[]}));
  await page.route('**/campaigns/alpha/character/action-preview?**',route=>{
   const url=new URL(route.request().url());
   const kind=url.searchParams.get('kind')??'';
   previews.push(url.search);
   const counter=kind==='combat-counterspell';
   return route.fulfill({json:{intent:{actor_id:'hero',kind,...(counter?{slot_level:3}:{})},rules_version:'srd-5.2.1',expected_revision:'trigger-revision',available:true,encounter,targets:[],options:[counter?'Counterspell: it makes a Constitution saving throw against your spell save DC 15.':'Unexpected.'],costs:counter?[{resource_id:'reaction',amount:1},{resource_id:'spell-slot-3',amount:1}]:[],cost_status:'encounter',source_ids:[]}});
  });
  await page.route('**/campaigns/alpha/action?**',route=>route.fulfill({json:null}));
  await page.route('**/campaigns/alpha/action/confirm',route=>{
   confirmations.push(route.request().postDataJSON());
   encounter.reaction={available:false};encounter.turn=0;encounter.round=2;
   return route.fulfill({json:{action_id:confirmations[0].action_id,turn_number:4,narrative:'The spell dissipates.',state_changes:[],resolution_events:[],combat_active:false}});
  });
  await signIn(page);await page.goto('/play/alpha');
  const choice=page.getByRole('region',{name:'Reaction choice'});
  await expect(choice).toContainText('Acolyte is casting Healing Word on itself, which is waiting. You may cast Counterspell');
  const button=page.getByRole('button',{name:'Preview Counterspell'});
  await expectReachable(button);
  await expectReachable(page.getByRole('button',{name:'Preview decline',exact:true}));
  await expectDocumentFits(page);
  await button.click();
  const preview=page.getByRole('button',{name:'Preview action',exact:true});
  await preview.scrollIntoViewIfNeeded();await preview.click();
  await expect(page.getByText('Preview ready. No action has been performed.')).toBeVisible();
  expect(confirmations).toEqual([]);
  expect(previews.at(-1)).toContain('slot_level=3');
  const confirm=page.getByRole('button',{name:'Confirm action',exact:true});
  await confirm.scrollIntoViewIfNeeded();await expectReachable(confirm);await expectDocumentFits(page);
  await confirm.click();
  await expect(choice).toHaveCount(0);
  expect(confirmations).toHaveLength(1);
  expect(confirmations[0].intent.kind).toBe('combat-counterspell');
  expect(confirmations[0].intent.slot_level).toBe(3);
  expect(game.actions).toEqual([]);
 });
}

for (const [width,height] of [[1366,768],[360,800]]) {
 test(`a waiting hit offers Improve Fate and confirms it at ${width}x${height}`,async({page,game})=>{
  await page.setViewportSize({width,height});
  const attack={weapon:'Bite',outcome:'hit',die:10,total:14,damage:7,damage_type:'piercing'};
  const encounter: Encounter = {id:'encounter',status:'active',round:1,turn:1,actors:[{id:'hero',name:'Mira',player:true,hp:10,max_hp:11,initiative:20,initiative_die:19},{id:'foe',name:'Wolf',player:false,hp:20,max_hp:20,initiative:19,initiative_die:19}],budget:{action:true,bonus_action:true,movement:30},space:{distance_feet:5,line_of_sight:true,cover:'none',revision:'scene'},reaction:{available:true,pending:{id:'trigger',target_id:'foe',weapon_id:'00000000-0000-0000-0000-000000000000',space_revision:'scene',improve_fate:{index:0,armor_class:11,attack}}}};
  const sheet={...sheetFixture.sheet,resources:[...sheetFixture.sheet.resources,{id:'improve-fate',label:'Improve Fate (Boon of Fate)',current:1,maximum:1,source_id:'srd-5.2.1:content/feats/boon-of-fate'}]};
  const confirmations: {intent:{kind:string;entry_id?:string};action_id:string}[]=[];
  const previews: string[]=[];
  await page.route('**/campaigns/alpha',route=>route.fulfill({json:{...campaign(),rules_version:'srd-5.2.1',rules_mode:'crunch'}}));
  await page.route('**/campaigns/alpha/character',route=>route.fulfill({json:{...character(),id:'hero',rules_version:'srd-5.2.1',sheet}}));
  await page.route('**/api/v1/campaigns/alpha/character/inventory',route=>route.fulfill({json:[]}));
  await page.route('**/campaigns/alpha/character/action-preview?**',route=>{
   const url=new URL(route.request().url());
   const kind=url.searchParams.get('kind')??'';
   previews.push(url.search);
   const fate=kind==='combat-improve-fate';
   return route.fulfill({json:{intent:{actor_id:'hero',kind,...(fate?{entry_id:'penalty'}:{})},rules_version:'srd-5.2.1',expected_revision:'trigger-revision',available:true,encounter,targets:[],options:[fate?'Improve Fate rolls 2d4 and subtracts the total from the attack roll.':'Declining keeps your Improve Fate use.'],costs:fate?[{resource_id:'improve-fate',amount:1}]:[],cost_status:'encounter',source_ids:[]}});
  });
  await page.route('**/campaigns/alpha/action?**',route=>route.fulfill({json:null}));
  await page.route('**/campaigns/alpha/action/confirm',route=>{
   confirmations.push(route.request().postDataJSON());
   encounter.reaction={available:true};encounter.turn=0;encounter.round=2;
   return route.fulfill({json:{action_id:confirmations[0].action_id,turn_number:4,narrative:'Improve Fate: 2d4 (3, 2) = -5, total 14 to 9. The hit becomes a miss.',state_changes:[],resolution_events:[],combat_active:false}});
  });
  await signIn(page);await page.goto('/play/alpha');
  const choice=page.getByRole('region',{name:'Reaction choice'});
  await expect(choice).toContainText('which is waiting. You may use Improve Fate');
  const button=page.getByRole('button',{name:'Preview Improve Fate'});
  await expectReachable(button);
  await expectReachable(page.getByRole('button',{name:'Preview decline',exact:true}));
  await expectDocumentFits(page);
  await page.reload();
  await expect(choice).toBeVisible();
  await button.click();
  const preview=page.getByRole('button',{name:'Preview action',exact:true});
  await preview.scrollIntoViewIfNeeded();await preview.click();
  await expect(page.getByText('Preview ready. No action has been performed.')).toBeVisible();
  expect(confirmations).toEqual([]);
  expect(previews.at(-1)).toContain('entry_id=penalty');
  const confirm=page.getByRole('button',{name:'Confirm action',exact:true});
  await confirm.scrollIntoViewIfNeeded();await expectReachable(confirm);await expectDocumentFits(page);
  await confirm.click();
  await expect(choice).toHaveCount(0);
  expect(confirmations).toHaveLength(1);
  expect(confirmations[0].intent.kind).toBe('combat-improve-fate');
  expect(confirmations[0].intent.entry_id).toBe('penalty');
  expect(game.actions).toEqual([]);
 });
}
