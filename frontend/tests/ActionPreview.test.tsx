import { act, cleanup, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { describe, expect, it, vi } from 'vitest';
import { ActionPreviewPanel } from '../src/components/character/ActionPreviewPanel';
import { confirmCharacterAction, readActionReceipt } from '../src/api/actions';
import { getCampaignCharacterInventory, previewCharacterAction } from '../src/api/characters';
import type { ActionPreview, CharacterSheetProjection, ClassAction, Encounter, ItemResponse } from '../src/api/types';
import fixture from './fixtures/srd-check-sheet.json';

vi.mock('../src/api/actions', () => ({ confirmCharacterAction: vi.fn(), readActionReceipt: vi.fn().mockResolvedValue(null), publishConfirmedAction: vi.fn() }));
vi.mock('../src/api/characters', () => ({ previewCharacterAction: vi.fn(), getCampaignCharacterInventory: vi.fn().mockResolvedValue([]) }));
const sheet = fixture.sheet as CharacterSheetProjection;
const ready: ActionPreview = {
  intent: { actor_id: 'hero', kind: 'ability-check', ability: 'strength', skill: 'athletics' },
  rules_version: 'srd-5.2.1', expected_revision: 'actor-v1:fixture', available: true,
  modifier: sheet.skills.athletics, targets: [], options: ['ordinary'], costs: [],
  cost_status: 'requires-adjudication', source_ids: ['srd-5.2.1:content/d20-tests/ability-checks'],
};
function mount(campaignId = 'alpha', actorId = 'hero', initialPreview?: ActionPreview) {
  return render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel key={`${campaignId}:${actorId}`} campaignId={campaignId} actorId={actorId} sheet={sheet} initialPreview={initialPreview} /></QueryClientProvider>);
}

it('allows a Cleric advance that has no class choices', async () => {
  const cleric = {
    ...sheet,
    scope: 'cleric-11-features-isolated-fixture',
    progression: { ...sheet.progression, current_xp: 100000, next_level_xp: 100000 },
  } as CharacterSheetProjection;
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' } });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="cleric" actorId="hero" sheet={cleric} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'advance-level:fixed');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('cleric', { actor_id: 'hero', kind: 'advance-level', entry_id: 'fixed' });
});

it('uses a supplied text preview until a manual selection deliberately discards it', async () => {
  mount('provided', 'hero', ready);
  expect(await screen.findByText('Preview ready. No action has been performed.')).toBeVisible();
  expect(previewCharacterAction).not.toHaveBeenCalled();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'saving-throw:constitution');
  expect(screen.queryByText('Preview ready. No action has been performed.')).not.toBeInTheDocument();
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'saving-throw', ability: 'constitution' } });
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('provided', { actor_id: 'hero', kind: 'saving-throw', ability: 'constitution' });
});

it('keeps an existing stored prepared action ahead of a supplied text preview', async () => {
  const pending = { action_id: 'old-action', expected_revision: 'old-v1', intent: ready.intent };
  sessionStorage.setItem('edda:prepared-action:pending:hero', JSON.stringify(pending));
  mount('pending', 'hero', ready);
  expect(await screen.findByRole('button', { name: 'Retry same action' })).toBeVisible();
  expect(screen.queryByRole('button', { name: 'Confirm action' })).not.toBeInTheDocument();
  expect(sessionStorage.getItem('edda:prepared-action:pending:hero')).toContain('old-action');
});
it('shows exact reach and clarification before an unavailable attack can be confirmed', async () => {
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, available: false, reason: 'No legal target.', targets: [{id:'foe', label:'Practice foe', distance_feet:15, reach_feet:5, unavailable_reason:'Out of reach.'}] });
  mount('spatial');
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'skill:athletics');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByRole('list', { name: 'Target ranges' })).toHaveTextContent('Practice foe: 15 ft · reach 5 ft. Out of reach.');
  expect(screen.queryByRole('button', {name:'Confirm action'})).not.toBeInTheDocument();
  expect(confirmCharacterAction).not.toHaveBeenCalled();
});
it('previews a selected sheet skill without confirming or performing an action', async () => {
  vi.mocked(previewCharacterAction).mockResolvedValue(ready);
  mount();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'skill:athletics');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByText('Preview ready. No action has been performed.')).toBeVisible();
  expect(previewCharacterAction).toHaveBeenCalledWith('alpha', { actor_id: 'hero', kind: 'ability-check', skill: 'athletics' });
  expect(screen.getByText('Modifier: 5')).toBeVisible();
  expect(screen.getByText(/No direct resource cost/)).toHaveTextContent('Action and time costs need a GM ruling.');
  expect(confirmCharacterAction).not.toHaveBeenCalled();
  expect(screen.getByRole('button', { name: 'Confirm action' })).toBeEnabled();
  await userEvent.click(screen.getByText('Inspect preview sources'));
  expect(screen.getByText(/actor-v1:fixture/)).toBeVisible();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'saving-throw:constitution');
  expect(screen.queryByText('Preview ready. No action has been performed.')).not.toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('alpha', { actor_id: 'hero', kind: 'saving-throw', ability: 'constitution' });
});
it('shows safe unavailable reasons for sheet entries and allows retry after network failure', async () => {
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, available: false, modifier: undefined, reason: 'This sheet entry does not support action previews yet.' }).mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce(ready);
  mount();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'entry:attack');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByText('This sheet entry does not support action previews yet.')).toBeVisible();
  expect(screen.queryByText('Modifier: 5')).not.toBeInTheDocument();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'skill:athletics');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('Try the preview again');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByText('Preview ready. No action has been performed.')).toBeVisible();
});
it('blocks overlapping selections while a preview is pending', async () => {
  let finish!: (value: ActionPreview) => void;
  vi.mocked(previewCharacterAction).mockReturnValue(new Promise(resolve => { finish = resolve; }));
  mount();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'skill:athletics');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(screen.getByLabelText('Character action')).toBeDisabled();
  expect(screen.getByRole('button', { name: 'Preparing preview…' })).toBeDisabled();
  finish(ready);
  expect(await screen.findByText('Preview ready. No action has been performed.')).toBeVisible();
});

it('confirms once and retries uncertain delivery with the same action identity', async () => {
  vi.mocked(previewCharacterAction).mockResolvedValue(ready);
  vi.mocked(confirmCharacterAction).mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ action_id: 'saved', turn_number: 1, narrative: 'Recorded check.', state_changes: [], resolution_events: [], combat_active: false });
  mount('retry-campaign');
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'skill:athletics');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Confirm action' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('ID is retained');
  const request = vi.mocked(confirmCharacterAction).mock.calls[0][1];
  expect(request.expected_revision).toBe(ready.expected_revision);
  expect(request.intent).toEqual(ready.intent);
  await userEvent.click(screen.getByRole('button', { name: 'Retry same action' }));
  expect(await screen.findByText('Action saved.')).toBeVisible();
  expect(vi.mocked(confirmCharacterAction).mock.calls[1][1]).toEqual(request);
});
it('retains a live confirmation identity when its receipt exists before a lost response', async () => {
  const campaign = 'receipt-before-response';
  const storageKey = `edda:prepared-action:${campaign}:hero`;
  let rejectConfirmation!: (error: Error) => void;
  vi.mocked(confirmCharacterAction).mockReturnValueOnce(new Promise((_, reject) => { rejectConfirmation = reject; }));
  vi.mocked(readActionReceipt).mockImplementation(async (_campaign, actionId) => ({ result: {
    action_id: actionId, turn_number: 2, narrative: 'Committed before response was lost.',
    state_changes: [], resolution_events: [], combat_active: false,
  } }));
  const view = mount(campaign, 'hero', ready);
  await userEvent.click(screen.getByRole('button', { name: 'Confirm action' }));
  const request = vi.mocked(confirmCharacterAction).mock.calls[0][1];
  expect(sessionStorage.getItem(storageKey)).toBe(JSON.stringify(request));
  expect(readActionReceipt).not.toHaveBeenCalled();
  await act(async () => { rejectConfirmation(new Error('response lost after commit')); });
  expect(await screen.findByRole('alert')).toHaveTextContent('ID is retained');
  expect(sessionStorage.getItem(storageKey)).toBe(JSON.stringify(request));
  view.unmount();
  mount(campaign);
  expect(await screen.findByText('Committed before response was lost.')).toBeVisible();
  expect(readActionReceipt).toHaveBeenCalledExactlyOnceWith(campaign, request.action_id);
  expect(confirmCharacterAction).toHaveBeenCalledTimes(1);
  expect(sessionStorage.getItem(storageKey)).toBeNull();
  vi.mocked(readActionReceipt).mockResolvedValue(null);
});

it('reconciles a saved receipt after remount instead of rolling again', async () => {
  const request = { action_id: 'retained', expected_revision: ready.expected_revision, intent: ready.intent };
  sessionStorage.setItem('edda:prepared-action:reload:hero', JSON.stringify(request));
  vi.mocked(readActionReceipt).mockResolvedValueOnce({ result: { action_id: 'retained', turn_number: 2, narrative: 'Saved before disconnect.', state_changes: [], resolution_events: [], combat_active: false } });
  mount('reload');
  expect(await screen.findByText('Action saved.')).toBeVisible();
  expect(readActionReceipt).toHaveBeenCalledWith('reload', 'retained');
  expect(confirmCharacterAction).not.toHaveBeenCalled();
});

it('selects an equipped longsword and known target, then confirms only on request', async () => {
 vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([{ id:'sword',campaign_id:'martial',name:'Longsword',description:'',rarity:'common',item_type:'weapon',properties:{srd521_id:'longsword'},equipped:true,quantity:1 }]);
 vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready,intent:{actor_id:'hero',kind:'martial-attack',entry_id:'sword'},targets:[{id:'foe',label:'Practice foe'}],costs:[{resource_id:'attack-action',amount:1}],cost_status:'fixture-only' });
 vi.mocked(confirmCharacterAction).mockResolvedValueOnce({action_id:'saved',turn_number:2,narrative:'Longsword hit, 8 slashing.',state_changes:[],resolution_events:[],combat_active:false});
 mount('martial');
 await screen.findByRole('option',{name:'Longsword'});
 await userEvent.selectOptions(screen.getByLabelText('Character action'),'martial-attack:sword');
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(await screen.findByRole('button',{name:'Confirm action'})).toBeDisabled();
 await userEvent.selectOptions(screen.getByLabelText('Attack target'),'foe');
 expect(confirmCharacterAction).not.toHaveBeenCalled();
 await userEvent.click(screen.getByRole('button',{name:'Confirm action'}));
 expect(await screen.findByText('Action saved.')).toBeVisible();
 expect(vi.mocked(confirmCharacterAction).mock.calls[0][1]).toMatchObject({target_id:'foe',intent:{kind:'martial-attack',entry_id:'sword'}});
});

it('previews a potion quantity and effect and confirms self-use only', async () => {
 vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([{ id:'potion',campaign_id:'healing',name:'Potion of Healing',description:'',rarity:'common',item_type:'consumable',properties:{srd521_id:'potion-of-healing'},equipped:false,quantity:2 }]);
 vi.mocked(previewCharacterAction).mockResolvedValueOnce({...ready,intent:{actor_id:'hero',kind:'consumable-use',entry_id:'potion'},modifier:undefined,targets:[{id:'hero',label:'Mira (self)'}],options:['Quantity: 2; regain 2d4 + 2 HP, capped at 12 (current 1); self-use only'],costs:[{resource_id:'item:potion',amount:1},{resource_id:'bonus-action',amount:1}],cost_status:'fixture-only'});
 vi.mocked(confirmCharacterAction).mockResolvedValueOnce({action_id:'saved',turn_number:2,narrative:'Mira regains 6 HP.',state_changes:[],resolution_events:[],combat_active:false});
 mount('healing');
 await screen.findByRole('option',{name:'Potion of Healing (quantity 2, select target)'});
 await userEvent.selectOptions(screen.getByLabelText('Character action'),'consumable-use:potion');
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(await screen.findByText(/Roll options: Quantity: 2; regain 2d4/)).toBeVisible();
 expect(screen.getByRole('button',{name:'Confirm action'})).toBeDisabled();
 await userEvent.selectOptions(screen.getByLabelText('Potion target'),'hero');
 expect(confirmCharacterAction).not.toHaveBeenCalled();
 await userEvent.click(screen.getByRole('button',{name:'Confirm action'}));
 expect(await screen.findByText('Action saved.')).toBeVisible();
 expect(vi.mocked(confirmCharacterAction).mock.calls[0][1]).toMatchObject({target_id:'hero',intent:{kind:'consumable-use',entry_id:'potion'}});
});


it('offers magic item use and attunement and confirms without a target', async () => {
 vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
  { id:'wand',campaign_id:'healing',name:'Gem of Brightness',description:'',rarity:'uncommon',item_type:'misc',properties:{srd521_id:'gem-of-brightness'},magic_item:{id:'gem-of-brightness',gives:'sheds light and blinds with its 3 charges',held:true,usable:true},equipped:true,quantity:1 },
  { id:'cloak',campaign_id:'healing',name:'Cloak of Protection',description:'',rarity:'uncommon',item_type:'misc',properties:{srd521_id:'cloak-of-protection',srd521_attuned:true},magic_item:{id:'cloak-of-protection',gives:'+1 to Armor Class and saving throws while you wear it',worn:true,needs_attunement:true,attuned:true},equipped:true,quantity:1 },
 ]);
 vi.mocked(previewCharacterAction).mockResolvedValueOnce({...ready,intent:{actor_id:'hero',kind:'item-use',entry_id:'wand'},modifier:undefined,targets:[{id:'hero',label:'Mira (self)'}],options:['Gem of Brightness: expend 1 of its 3 charges'],costs:[{resource_id:'item-charge:wand',amount:1},{resource_id:'magic-action',amount:1}],cost_status:'fixture-only'});
 vi.mocked(confirmCharacterAction).mockResolvedValueOnce({action_id:'saved',turn_number:2,narrative:'The gem sheds light.',state_changes:[],resolution_events:[],combat_active:false});
 mount('healing');
 await screen.findByRole('option',{name:'Use Gem of Brightness'});
 expect(screen.getByRole('option',{name:'End attunement to Cloak of Protection (Short Rest)'})).toBeInTheDocument();
 expect(screen.queryByRole('option',{name:/Fast Hands/})).not.toBeInTheDocument();
 expect(screen.getByRole('option',{name:'Take off Cloak of Protection'})).toHaveValue('equipment-remove:cloak');
 expect(screen.getByRole('option',{name:'Put away Gem of Brightness'})).toHaveValue('equipment-remove:wand');
 await userEvent.selectOptions(screen.getByLabelText('Character action'),'item-use:wand');
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(await screen.findByText(/expend 1 of its 3 charges/)).toBeVisible();
 expect(screen.getByText(/^Gem of Brightness charges: 1, magic-action: 1/)).toBeVisible();
 expect(vi.mocked(previewCharacterAction).mock.calls.at(-1)?.[1]).toMatchObject({kind:'item-use',entry_id:'wand'});
 await userEvent.click(screen.getByRole('button',{name:'Confirm action'}));
 expect(await screen.findByText('Action saved.')).toBeVisible();
 expect(vi.mocked(confirmCharacterAction).mock.calls[0][1]).toMatchObject({intent:{kind:'item-use',entry_id:'wand'}});
});

it('asks which weapon an Oil of Sharpness coats', async () => {
  const oil = { id: 'oil', campaign_id: 'healing', name: 'Oil of Sharpness', description: '', rarity: 'very rare', item_type: 'consumable', properties: {}, magic_item: { id: 'oil-of-sharpness', gives: 'a +3 weapon', usable: true }, equipped: false, quantity: 1 } as unknown as ItemResponse;
  vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([oil]);
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'item-use', entry_id: 'oil' }, source_ids: ['srd-5.2.1:content/items/oil-of-sharpness'], modifier: undefined, targets: [{ id: 'spear', label: 'Spear' }, { id: 'sword', label: 'Longsword' }], options: ['Coat a weapon with the Oil of Sharpness, which takes 1 minute.'], costs: [{ resource_id: 'campaign-minute', amount: 1 }], cost_status: 'fixture-only' });
  vi.mocked(confirmCharacterAction).mockResolvedValueOnce({ action_id: 'saved', turn_number: 2, narrative: 'The Longsword is now a +3 weapon.', state_changes: [], resolution_events: [], combat_active: false });
  mount('healing');
  await screen.findByRole('option', { name: 'Use Oil of Sharpness' });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'item-use:oil');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  const weapon = await screen.findByLabelText('Weapon to coat');
  expect(screen.getByRole('button', { name: 'Confirm action' })).toBeDisabled();
  await userEvent.selectOptions(weapon, 'sword');
  await userEvent.click(screen.getByRole('button', { name: 'Confirm action' }));
  expect(await screen.findByText('Action saved.')).toBeVisible();
  expect(vi.mocked(confirmCharacterAction).mock.calls[0][1]).toMatchObject({ intent: { kind: 'item-use', entry_id: 'oil' }, target_id: 'sword' });
});

it('requires an explicit encounter target and shows the durable budget', async () => {
 vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([{ id:'sword',campaign_id:'turns',name:'Longsword',description:'',rarity:'common',item_type:'weapon',properties:{srd521_id:'longsword'},equipped:true,quantity:1 }]);
 vi.mocked(previewCharacterAction).mockResolvedValueOnce({...ready,intent:{actor_id:'hero',kind:'combat-start',entry_id:'sword'},targets:[{id:'foe',label:'Practice foe'}],costs:[],cost_status:'encounter'}).mockResolvedValueOnce({...ready,intent:{actor_id:'hero',kind:'combat-end-turn'},costs:[],cost_status:'encounter',encounter:{id:'encounter',status:'active',round:2,turn:0,actors:[{id:'hero',name:'Mira',player:true,hp:11,max_hp:12,initiative:20,initiative_die:19},{id:'foe',name:'Practice foe',player:false,hp:18,max_hp:20,initiative:19,initiative_die:19}],budget:{action:false,bonus_action:true,movement:15}}});
 vi.mocked(confirmCharacterAction).mockResolvedValueOnce({action_id:'saved',turn_number:2,narrative:'Initiative rolled.',state_changes:[],resolution_events:[],combat_active:false});
 mount('turns');
 await screen.findByRole('option',{name:'Start ordinary encounter (Longsword)'});
 await userEvent.selectOptions(screen.getByLabelText('Character action'),'combat-start:sword');
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(await screen.findByRole('button',{name:'Confirm action'})).toBeDisabled();
 await userEvent.selectOptions(screen.getByLabelText('Attack target'),'foe');
 await userEvent.click(screen.getByRole('button',{name:'Confirm action'}));
 expect(await screen.findByText('Action saved.')).toBeVisible();
 expect(vi.mocked(confirmCharacterAction).mock.calls[0][1]).toMatchObject({target_id:'foe',intent:{kind:'combat-start',entry_id:'sword'}});
 await userEvent.selectOptions(screen.getByLabelText('Character action'),'combat-end-turn');
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(await screen.findByText("Round 2 · Mira's turn")).toBeVisible();
 expect(screen.getByRole('list',{name:'Initiative order'})).toHaveTextContent('Practice foe: initiative 19');
 expect(screen.getByText('Action: spent · Bonus action: available · Movement: 15 ft')).toBeVisible();
});

it('requires an explicit casting slot and self target before confirmation', async () => {
 const caster = {...sheet, spellcasting: { ability:'wisdom', modifier:sheet.skills.athletics, spells:[{id:'cure-wounds',label:'Cure Wounds',known:true,prepared:true,components:['verbal','somatic'],components_available:true,slot_levels:[1],source_id:'spell'}] }};
 vi.mocked(previewCharacterAction).mockResolvedValueOnce({...ready,intent:{actor_id:'hero',kind:'spell-cast',entry_id:'cure-wounds',slot_level:1},targets:[{id:'hero',label:'Mira (self; touch)'}],costs:[{resource_id:'spell-slot-1',amount:1},{resource_id:'magic-action',amount:1}]});
 vi.mocked(confirmCharacterAction).mockResolvedValueOnce({action_id:'cast',turn_number:1,narrative:'Cure Wounds saved.',state_changes:[],combat_active:false,resolution_events:[]});
 render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="casting" actorId="hero" sheet={caster} /></QueryClientProvider>);
 await userEvent.selectOptions(screen.getByLabelText('Character action'),'spell-cast:cure-wounds');
 expect(screen.getByLabelText('Spell slot level')).toHaveValue('1');
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(await screen.findByRole('button',{name:'Confirm action'})).toBeDisabled();
 expect(previewCharacterAction).toHaveBeenCalledWith('casting',{actor_id:'hero',kind:'spell-cast',entry_id:'cure-wounds',slot_level:1});
 await userEvent.selectOptions(screen.getByLabelText('Spell target'),'hero');
 expect(confirmCharacterAction).not.toHaveBeenCalled();
 await userEvent.click(screen.getByRole('button',{name:'Confirm action'}));
 expect(await screen.findByText('Action saved.')).toBeVisible();
 expect(vi.mocked(confirmCharacterAction).mock.calls[0][1]).toMatchObject({target_id:'hero',intent:{kind:'spell-cast',entry_id:'cure-wounds',slot_level:1}});
});

it('casts the spell a scroll holds by naming the item, with no slot to choose', async () => {
 const spell = (id: string, label: string, level: number, choices?: { id: string; label: string }[]) => ({id,label,playable:true,known:false,prepared:false,components:[],components_available:true,slot_levels:level ? [level] : [],source_id:'spell',...(choices ? {choices,choice_required:true} : {})});
 const scroll = (id: string, name: string, quantity: number, spells: ReturnType<typeof spell>[]) => ({id,campaign_id:'reading',name,description:'',rarity:'uncommon',item_type:'consumable',properties:{srd521_id:'spell-scroll'},equipped:false,quantity,spells});
 vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
  scroll('fire','Spell Scroll of Fireball',1,[spell('fireball','Fireball',5)]), scroll('blind','Spell Scroll of Blindness/Deafness',1,[spell('blindness-deafness','Blindness/Deafness',2,[{id:'blinded',label:'Blinded'},{id:'deafened',label:'Deafened'}])]),
  scroll('bolt','Spell Scroll of Fire Bolt',1,[spell('fire-bolt','Fire Bolt',0)]), scroll('none','Spell Scroll of Bane',0,[spell('bane','Bane',1)]), scroll('ward','Spell Scroll of Sanctuary',1,[]),
 ]);
 const caster = {...sheet, spellcasting: { ability:'intelligence', modifier:sheet.skills.athletics, spells:[{...spell('fireball','Fireball',3),prepared:true}] }} as CharacterSheetProjection;
 vi.mocked(confirmCharacterAction).mockResolvedValueOnce({action_id:'read',turn_number:1,narrative:'Fireball saved.',state_changes:[],combat_active:false,resolution_events:[]});
 render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="reading" actorId="hero" sheet={caster} /></QueryClientProvider>);
 const fire = await screen.findByRole('option',{name:'Fireball from Spell Scroll of Fireball (level 5, no spell slot)'});
 expect(screen.getByRole('option',{name:'Fire Bolt from Spell Scroll of Fire Bolt (cantrip)'})).toBeInTheDocument();
 expect(screen.queryByRole('option',{name:/Bane/})).not.toBeInTheDocument();
 // A scroll Edda casts nothing from keeps the entry that says why.
 expect(screen.getByRole('option',{name:'Use Spell Scroll of Sanctuary'})).toBeInTheDocument();
 expect(screen.queryByRole('option',{name:'Use Spell Scroll of Fireball'})).not.toBeInTheDocument();
 vi.mocked(previewCharacterAction).mockResolvedValueOnce({...ready,available:false,reason:'No eligible known target.'});
 await userEvent.selectOptions(screen.getByLabelText('Character action'),'spell-cast:blindness-deafness@blind');
 await userEvent.selectOptions(screen.getByLabelText('Spell option'),'deafened');
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(previewCharacterAction).toHaveBeenLastCalledWith('reading',{actor_id:'hero',kind:'spell-cast',entry_id:'blindness-deafness:deafened',item_id:'blind'});
 vi.mocked(previewCharacterAction).mockResolvedValueOnce({...ready,intent:{actor_id:'hero',kind:'spell-cast',entry_id:'fireball',slot_level:5,item_id:'fire'},targets:[{id:'foe',label:'Ghoul'}],costs:[{resource_id:'magic-action',amount:1},{resource_id:'item:fire',amount:1}],cost_status:'fixture-only'});
 await userEvent.selectOptions(screen.getByLabelText('Character action'),fire);
 expect(screen.queryByLabelText('Spell slot level')).not.toBeInTheDocument();
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(previewCharacterAction).toHaveBeenLastCalledWith('reading',{actor_id:'hero',kind:'spell-cast',entry_id:'fireball',item_id:'fire'});
 expect(await screen.findByText(/Spell Scroll of Fireball: 1/)).toBeVisible();
 await userEvent.selectOptions(screen.getByLabelText('Spell target'),'foe');
 await userEvent.click(screen.getByRole('button',{name:'Confirm action'}));
 expect(await screen.findByText('Action saved.')).toBeVisible();
 expect(vi.mocked(confirmCharacterAction).mock.calls.at(-1)?.[1]).toMatchObject({target_id:'foe',intent:{kind:'spell-cast',entry_id:'fireball',slot_level:5,item_id:'fire'}});
});

it('casts from a charged wand at the level the player picks, and names what it spends', async () => {
 const spell = (id: string, label: string, slot_levels: number[], granted_action?: boolean) => ({id,label,playable:true,known:false,prepared:false,components:[],components_available:true,slot_levels,source_id:'spell',granted_action});
 const wand = (id: string, name: string, spells: ReturnType<typeof spell>[]) => ({id,campaign_id:'charged',name,description:'',rarity:'rare',item_type:'misc',properties:{srd521_id:id,srd521_attuned:true},magic_item:{id,gives:'casts spells from its charges',held:true,needs_attunement:true,attuned:true,charges:5,max_charges:7},equipped:true,quantity:1,spells});
 vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
  wand('fire','Wand of Fireballs',[spell('fireball','Fireball',[3,4,5])]), wand('web','Wand of Web',[spell('web','Web',[2])]), wand('ray','Wand of Paralysis',[spell('wand-of-paralysis','Paralyzing Ray',[],true)]),
 ]);
 const caster = {...sheet, spellcasting: { ability:'intelligence', modifier:sheet.skills.athletics, spells:[] }} as CharacterSheetProjection;
 render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="charged" actorId="hero" sheet={caster} /></QueryClientProvider>);
 const fire = await screen.findByRole('option',{name:'Fireball from Wand of Fireballs (level 3, no spell slot)'});
 await userEvent.selectOptions(screen.getByLabelText('Character action'),screen.getByRole('option',{name:'Paralyzing Ray from Wand of Paralysis (its own power)'}));
 expect(screen.queryByLabelText(/^Spell (slot )?level$/)).not.toBeInTheDocument();
 await userEvent.selectOptions(screen.getByLabelText('Character action'),screen.getByRole('option',{name:'Web from Wand of Web (level 2, no spell slot)'}));
 expect(screen.queryByLabelText(/^Spell (slot )?level$/)).not.toBeInTheDocument();
 await userEvent.selectOptions(screen.getByLabelText('Character action'),fire);
 const level = screen.getByLabelText('Spell level');
 expect([...level.querySelectorAll('option')].map(o => o.textContent)).toEqual(['Level 3 (fewest charges)','Level 4 (1 more charge)','Level 5 (2 more charges)']);
 await userEvent.selectOptions(level,'5');
 vi.mocked(previewCharacterAction).mockResolvedValueOnce({...ready,intent:{actor_id:'hero',kind:'spell-cast',entry_id:'fireball',slot_level:5,item_id:'fire'},modifier:undefined,targets:[{id:'hero',label:'Mira (self)'}],costs:[{resource_id:'magic-action',amount:1},{resource_id:'item-charge:fire',amount:3}],cost_status:'fixture-only'});
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(await screen.findByText(/^magic-action: 1, Wand of Fireballs charges: 3/)).toBeVisible();
 expect(previewCharacterAction).toHaveBeenLastCalledWith('charged',{actor_id:'hero',kind:'spell-cast',entry_id:'fireball',slot_level:5,item_id:'fire'});
 // Only a Thief can use the wand with a Bonus Action.
 expect(screen.queryByRole('checkbox',{name:/Fast Hands/})).not.toBeInTheDocument();
});

it('casts a spell into the ring that stores it, at the levels it has room for', async () => {
 const own = (id: string, label: string, slot_levels: number[]) => ({id,label,playable:true,known:true,prepared:true,components:[],components_available:true,slot_levels,source_id:'spell'});
 vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
  {id:'ring',campaign_id:'store',name:'Ring of Spell Storing',description:'',rarity:'rare',item_type:'misc',properties:{srd521_id:'ring-of-spell-storing'},magic_item:{id:'ring-of-spell-storing',gives:'stores spells',worn:true,stores:{levels:5,room:2,spells:['Bless (level 3)']}},equipped:true,quantity:1},
 ]);
 const slots = [1,2,3].map(level => ({id:`spell-slot-${level}`,label:`Level ${level}`,current:1,maximum:1,source_id:'x'}));
 const caster = {...sheet, resources:slots, spellcasting: { ability:'intelligence', modifier:sheet.skills.athletics, spells:[own('cure-wounds','Cure Wounds',[1,2,3]),own('fireball','Fireball',[3]),own('light','Light',[])] }} as unknown as CharacterSheetProjection;
 render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="store" actorId="hero" sheet={caster} /></QueryClientProvider>);
 vi.mocked(previewCharacterAction).mockResolvedValue({...ready,available:false,reason:'Asked.'});
 await userEvent.selectOptions(screen.getByLabelText('Character action'),'spell-cast:cure-wounds');
 const cast = await screen.findByLabelText('Cast it');
 expect([...cast.querySelectorAll('option')].map(o => o.textContent)).toEqual(['For its effect','Into the Ring of Spell Storing (room for 2 of 5 levels)']);
 await userEvent.selectOptions(cast,'ring');
 const slot = screen.getByLabelText('Spell slot level');
 expect([...slot.querySelectorAll('option')]).toHaveLength(2);
 await userEvent.selectOptions(slot,'2');
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(previewCharacterAction).toHaveBeenLastCalledWith('store',{actor_id:'hero',kind:'spell-cast',entry_id:'cure-wounds',into_item:'ring',slot_level:2});
 // There is no room for a level 3 spell.
 await userEvent.selectOptions(screen.getByLabelText('Character action'),'spell-cast:fireball');
 expect(screen.queryByLabelText('Cast it')).not.toBeInTheDocument();
});

it('flies a carpet with a light or a heavy load', async () => {
 vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
  {id:'rug',campaign_id:'fly',name:'Carpet of Flying',description:'',rarity:'very_rare',item_type:'misc',properties:{srd521_id:'carpet-of-flying'},magic_item:{id:'carpet-of-flying',gives:'flies',worn:true,usable:true,heavy_load:400},equipped:true,quantity:1},
 ]);
 mount('fly');
 expect(await screen.findByRole('option',{name:'Use Carpet of Flying'})).toHaveValue('item-use:rug');
 expect(screen.getByRole('option',{name:'Use Carpet of Flying with more than 400 pounds on it'})).toHaveValue('item-use:rug:laden');
 expect(screen.getByRole('option',{name:'Put away Carpet of Flying'})).toHaveValue('equipment-remove:rug');
});

it("uses a wand with a Thief's Fast Hands when the player asks for it", async () => {
 vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
  {id:'fire',campaign_id:'quick',name:'Wand of Fireballs',description:'',rarity:'rare',item_type:'misc',properties:{srd521_id:'wand-of-fireballs',srd521_attuned:true},magic_item:{id:'wand-of-fireballs',gives:'casts spells from its charges',held:true,needs_attunement:true,attuned:true,charges:5,max_charges:7},equipped:true,quantity:1,spells:[{id:'fireball',label:'Fireball',playable:true,known:false,prepared:false,components:[],components_available:true,slot_levels:[3,4],source_id:'spell'}]},
 ]);
 const thief = {...sheet, capabilities:[...sheet.capabilities,{id:'fast-hands',label:'Fast Hands',playable:true,source_id:'thief'}]} as CharacterSheetProjection;
 render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="quick" actorId="hero" sheet={thief} /></QueryClientProvider>);
 await userEvent.selectOptions(screen.getByLabelText('Character action'),await screen.findByRole('option',{name:'Fireball from Wand of Fireballs (level 3, no spell slot)'}));
 const quick = screen.getByRole('checkbox',{name:'Use Fast Hands (Bonus Action)'});
 vi.mocked(previewCharacterAction).mockResolvedValue({...ready,available:false,reason:'No eligible known target.'});
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(previewCharacterAction).toHaveBeenLastCalledWith('quick',{actor_id:'hero',kind:'spell-cast',entry_id:'fireball',slot_level:3,item_id:'fire'});
 await userEvent.click(quick);
 await userEvent.click(screen.getByRole('button',{name:'Preview action'}));
 expect(previewCharacterAction).toHaveBeenLastCalledWith('quick',{actor_id:'hero',kind:'spell-cast',entry_id:'fireball',slot_level:3,item_id:'fire',fast_hands:true});
});

it('routes Tactical Mind decline through preview and requires explicit confirmation', async () => {
  const tactical = { ...ready, intent: { actor_id: 'hero', kind: 'tactical-mind', entry_id: 'decline' }, modifier: undefined, options: ['Close the saved failed-check window without rolling or spending.'] };
  vi.mocked(previewCharacterAction).mockResolvedValueOnce(tactical);
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="tactical" actorId="hero" sheet={{ ...sheet, scope: 'fighter-2-chain-mail-defense-fixture' }} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'tactical-mind:decline');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('tactical', { actor_id: 'hero', kind: 'tactical-mind', entry_id: 'decline' });
  expect(await screen.findByText(/Close the saved failed-check window/)).toBeVisible();
  expect(confirmCharacterAction).not.toHaveBeenCalled();
  expect(screen.getByRole('button', { name: 'Confirm action' })).toBeEnabled();
});

it('routes the explicitly selected Easy Athletics DC 10 fixture without accepting a DC', async () => {
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'ability-check', entry_id: 'easy-strength-athletics-dc10' }, options: ['Easy Strength (Athletics), DC 10.'] });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="easy" actorId="hero" sheet={{ ...sheet, scope: 'fighter-2-chain-mail-defense-fixture' }} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'ability-check-fixture:easy-strength-athletics-dc10');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByText(/Easy Strength \(Athletics\), DC 10/)).toBeVisible();
  expect(previewCharacterAction).toHaveBeenLastCalledWith('easy', { actor_id: 'hero', kind: 'ability-check', entry_id: 'easy-strength-athletics-dc10' });
  expect(confirmCharacterAction).not.toHaveBeenCalled();
});
it('previews the Magic Initiate Detect Magic free use without a slot level and offers study while concentrating', async () => {
  const detect = { id: 'detect-magic', label: 'Detect Magic (Magic Initiate free use)', known: true, prepared: true, playable: true, components: ['verbal', 'somatic'], components_available: true, slot_levels: [], source_id: 'srd-5.2.1:content/spells/detect-magic' };
  const cleric = { ...sheet, spellcasting: { ability: 'wisdom', modifier: sheet.skills.insight, spells: [detect] }, concentration: { id: 'cast', spell: 'detect-magic', started_at: 0, expires_at: 600 } } as CharacterSheetProjection;
  vi.mocked(previewCharacterAction).mockResolvedValue({ ...ready, intent: { actor_id: 'hero', kind: 'spell-cast', entry_id: 'detect-magic' } });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="detect" actorId="hero" sheet={cleric} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'spell-cast:detect-magic');
  expect(screen.queryByLabelText('Spell slot level')).not.toBeInTheDocument();
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('detect', { actor_id: 'hero', kind: 'spell-cast', entry_id: 'detect-magic' });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'detect-magic-study');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('detect', { actor_id: 'hero', kind: 'detect-magic-study', ability: undefined });
});

it('keeps a reaction chosen from a preview that offered it', async () => {
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-end-turn' }, encounter: { id: 'encounter', status: 'active', round: 1, turn: 1, actors: [{ id: 'hero', name: 'Mira', player: true, hp: 11, max_hp: 12, initiative: 20, initiative_die: 19 }, { id: 'foe', name: 'Practice foe', player: false, hp: 20, max_hp: 20, initiative: 19, initiative_die: 19 }], budget: { action: false, bonus_action: true, movement: 30 }, reaction: { available: true, pending: { id: 'trigger', target_id: 'foe', weapon_id: 'sword', space_revision: 'scene' } } } });
  mount('reaction-from-preview');
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-end-turn');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  await screen.findByRole('option', { name: 'Decline opportunity attack (no cost)' });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-decline-reaction');
  expect(screen.getByLabelText('Character action')).toHaveValue('combat-decline-reaction');
  expect(screen.getByRole('button', { name: 'Preview action' })).toBeEnabled();
});

it('keeps an unacknowledged request when its menu entry disappears, then clears the selection', async () => {
  const caster = (covered: boolean) => ({ ...sheet, light: { id: 'light', item_id: 'mace', color: 'blue', started_at: 0, expires_at: 3600, bright_feet: 20, dim_feet: 20, covered } }) as CharacterSheetProjection;
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'light-cover' }, modifier: undefined });
  vi.mocked(confirmCharacterAction).mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ action_id: 'saved', turn_number: 1, narrative: 'Covered.', state_changes: [], resolution_events: [], combat_active: false });
  const client = new QueryClient();
  const panel = (covered: boolean) => <QueryClientProvider client={client}><ActionPreviewPanel campaignId="cover-retry" actorId="hero" sheet={caster(covered)} /></QueryClientProvider>;
  const view = render(panel(false));
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'light-cover');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Confirm action' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('ID is retained');
  // The refreshed sheet shows the commit before the client has its response.
  view.rerender(panel(true));
  expect(screen.getByText('Preview ready. No action has been performed.')).toBeVisible();
  await userEvent.click(screen.getByRole('button', { name: 'Retry same action' }));
  const calls = vi.mocked(confirmCharacterAction).mock.calls.slice(-2);
  expect(calls[1][1]).toEqual(calls[0][1]);
  expect(await screen.findByText('Covered.')).toBeVisible();
  expect(screen.getByLabelText('Character action')).toHaveValue('');
  expect(screen.getByRole('button', { name: 'Preview action' })).toBeDisabled();
});

it('lists saved receipts in the order the server sent them', async () => {
  const zero = { rules_version: 'srd-5.2.1', event: 'death-save', reason: 'Death Saving Throw after the attack.', hp_before: 0, hp_after: 0, max_hp: 12, before: {}, after: { successes: 1 }, source_ids: [] };
  const attack = { rules_version: 'srd-5.2.1', weapon: 'Unarmed Strike', target: 'Mira', outcome: 'hit', damage: 1, damage_type: 'bludgeoning', die: 12, total: 14, damage_dice: [], damage_modifier: 1, modifier: { value: 2, derivation: [] }, source_ids: [] };
  const effect = { rules_version: 'srd-5.2.1', reason: 'Concentration expired after the round.', time_before: 0, time_after: 6, hp_before: 0, hp_after: 0, slots_before: 0, slots_after: 0, hit_dice_before: 1, hit_dice_after: 1, source_ids: [] };
  vi.mocked(confirmCharacterAction).mockResolvedValueOnce({ action_id: 'saved', turn_number: 2, narrative: 'Player turn ended.', state_changes: [], combat_active: false, resolution_events: [
    { type: 'srd_attack', label: 'Unarmed Strike', outcome: 'hit', details: { receipt: attack } },
    { type: 'srd_death_save', label: '0 HP', outcome: zero.reason, details: { receipt: zero } },
    { type: 'srd_effect', label: 'Caster effects and recovery', outcome: effect.reason, details: { receipt: effect } },
  ] });
  mount('ordered', 'hero', ready);
  await userEvent.click(screen.getByRole('button', { name: 'Confirm action' }));
  const saved = await screen.findByRole('region', { name: 'Saved action result' });
  expect(saved.textContent).toMatch(/Unarmed Strike against Mira.*Death Saving Throw after the attack\..*Concentration expired after the round\./);
});

it('shows a saved Detect Magic receipt in the result panel', async () => {
  const receipt = { rules_version: 'srd-5.2.1', kind: 'detect-magic-study', spell: 'detect-magic', use: '', magic_initiate_uses_before: 0, magic_initiate_uses_after: 0, slots_before: 1, slots_after: 1, time_before: 0, time_after: 0, presence: true, auras: [], reason: 'Detect Magic study; Magic action; no slot or feat use. No sensed magic is on a visible creature or object.', source_ids: [] };
  vi.mocked(confirmCharacterAction).mockResolvedValueOnce({ action_id: 'saved', turn_number: 4, narrative: 'Recorded study.', state_changes: [], combat_active: false, resolution_events: [{ type: 'srd_detect_magic', label: 'Detect Magic', outcome: receipt.reason, details: { receipt } }] });
  mount('detect-magic', 'hero', ready);
  await userEvent.click(screen.getByRole('button', { name: 'Confirm action' }));
  expect(await screen.findByRole('region', { name: 'Saved Detect Magic receipt' })).toHaveTextContent(receipt.reason);
});

it('drops the confirmed preview while its menu entry stays offered', async () => {
  vi.mocked(previewCharacterAction).mockResolvedValueOnce(ready);
  vi.mocked(confirmCharacterAction).mockResolvedValueOnce({ action_id: 'saved', turn_number: 1, narrative: 'Recorded check.', state_changes: [], resolution_events: [], combat_active: false });
  mount('stale-preview');
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'skill:athletics');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Confirm action' }));
  expect(await screen.findByText('Action saved.')).toBeVisible();
  expect(screen.queryByText('Preview ready. No action has been performed.')).not.toBeInTheDocument();
  expect(screen.queryByText('Modifier: 5')).not.toBeInTheDocument();
  // The entry stays chosen, ready for another preview.
  expect(screen.getByLabelText('Character action')).toHaveValue('skill:athletics');
  expect(screen.getByRole('button', { name: 'Preview action' })).toBeEnabled();
  // Previewing it again replaces the saved result with a confirmable preview.
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, expected_revision: 'actor-v2:fixture' });
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByRole('button', { name: 'Confirm action' })).toBeEnabled();
  expect(screen.queryByText('Action saved.')).not.toBeInTheDocument();
});

// The Character tab has no saved reaction of its own: only a preview offers it.
it.each(['supplied', 'requested'])('stops offering a reaction once it is confirmed from a %s preview', async source => {
  const encounter: Encounter = { id: 'encounter', status: 'active', round: 1, turn: 0, actors: [{ id: 'foe', name: 'Practice foe', player: false, initiative: 19, initiative_die: 19 }], budget: { action: false, bonus_action: true, movement: 30 }, reaction: { available: true, pending: { id: 'trigger', target_id: 'foe', weapon_id: 'sword', space_revision: 'scene' } } };
  const offered: ActionPreview = { ...ready, intent: { actor_id: 'hero', kind: 'combat-end-turn' }, available: false, reason: 'Choose or decline the pending reaction before continuing.', modifier: undefined, cost_status: 'encounter', encounter };
  vi.mocked(previewCharacterAction).mockReset();
  if (source === 'requested') vi.mocked(previewCharacterAction).mockResolvedValueOnce(offered);
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-decline-reaction' }, modifier: undefined, cost_status: 'encounter', encounter });
  vi.mocked(confirmCharacterAction).mockResolvedValueOnce({ action_id: 'saved', turn_number: 3, narrative: 'Opportunity attack declined.', state_changes: [], resolution_events: [], combat_active: false });
  mount(`reaction-${source}`, 'hero', source === 'supplied' ? offered : undefined);
  const menu = screen.getByLabelText('Character action');
  if (source === 'requested') {
    await userEvent.selectOptions(menu, 'combat-end-turn');
    await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  }
  await screen.findByRole('option', { name: 'Decline opportunity attack (no cost)' });
  await userEvent.selectOptions(menu, 'combat-decline-reaction');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Confirm action' }));
  expect(await screen.findByText('Action saved.')).toBeVisible();
  expect(screen.queryByRole('option', { name: 'Decline opportunity attack (no cost)' })).not.toBeInTheDocument();
  expect(menu).toHaveValue('');
  expect(screen.getByRole('button', { name: 'Preview action' })).toBeDisabled();
});
it('previews a grapple escape by naming only its check', async () => {
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-escape', ability: 'strength', skill: 'athletics' }, available: false, reason: 'You are not Grappled.' });
  mount('escape');
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-escape:athletics');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('escape', { actor_id: 'hero', kind: 'combat-escape', skill: 'athletics' });
  expect(await screen.findByText(/You are not Grappled\./)).toBeVisible();
  expect(screen.queryByRole('button', { name: 'Confirm action' })).not.toBeInTheDocument();
});
it('previews an Unarmed Strike by naming only its choice', async () => {
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-unarmed-strike', entry_id: 'grapple' }, available: false, reason: 'Both of your hands are occupied; a Grapple needs a free hand.' });
  mount('unarmed');
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-unarmed-strike:grapple');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('unarmed', { actor_id: 'hero', kind: 'combat-unarmed-strike', entry_id: 'grapple' });
  expect(await screen.findByText(/needs a free hand\./)).toBeVisible();
  expect(screen.queryByRole('button', { name: 'Confirm action' })).not.toBeInTheDocument();
});
it('offers Martial Arts, Force and Self-Restoration only to a Monk who has them', async () => {
  const monk = { ...sheet, capabilities: [{ id: 'martial-arts', label: 'Martial Arts', source_id: 's', playable: true }, { id: 'empowered-strikes', label: 'Empowered Strikes', source_id: 's', playable: true }, { id: 'self-restoration', label: 'Self-Restoration', source_id: 's', playable: true }] };
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-end-turn', entry_id: 'poisoned' } });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="monk" actorId="hero" sheet={monk} /></QueryClientProvider>);
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options, option => option.value);
  expect(values).toEqual(expect.arrayContaining(['combat-unarmed-strike:martial-arts', 'combat-unarmed-strike:damage-force', 'combat-unarmed-strike:martial-arts-force', 'combat-end-turn:charmed', 'combat-end-turn:frightened', 'combat-end-turn:poisoned']));
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-end-turn:poisoned');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('monk', { actor_id: 'hero', kind: 'combat-end-turn', entry_id: 'poisoned' });
});
it('offers Punch and Grab only with the Grappler feat', async () => {
  const grappler = { ...sheet, capabilities: [{ id: 'feat-grappler', label: 'Grappler', source_id: 's', playable: true }] };
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="grappler" actorId="hero" sheet={grappler} /></QueryClientProvider>);
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options, option => option.value);
  expect(values).toContain('combat-unarmed-strike:damage+grab');
  cleanup();
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="plain" actorId="hero" sheet={sheet} /></QueryClientProvider>);
  expect(Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options, option => option.value)).not.toContain('combat-unarmed-strike:damage+grab');
});
it('offers the Martial Arts Bonus Action and Dexterity strikes to a Monk who has them', async () => {
  const monk = { ...sheet, capabilities: [{ id: 'martial-arts', label: 'Martial Arts', source_id: 's', playable: true }] };
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-unarmed-strike', entry_id: 'martial-arts+dex+bonus' } });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="monk" actorId="hero" sheet={monk} /></QueryClientProvider>);
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options, option => option.value);
  expect(values).toEqual(expect.arrayContaining(['combat-unarmed-strike:martial-arts+bonus', 'combat-unarmed-strike:grapple+dex', 'combat-unarmed-strike:martial-arts+dex+bonus']));
  expect(values).not.toContain('combat-unarmed-strike:damage-reckless+dex');
  expect(values.some(value => value.includes('brutal'))).toBe(false);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-unarmed-strike:martial-arts+dex+bonus');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('monk', { actor_id: 'hero', kind: 'combat-unarmed-strike', entry_id: 'martial-arts+dex+bonus' });
});
it('offers Sorcerous Restoration only for expended points, up to half the level, once', async () => {
  const resource = (id: string, current: number, maximum: number) => ({ id, label: id, current, maximum, source_id: 's' });
  const sorcerer = { ...sheet, scope: 'sorcerer-5-features-isolated-fixture', capabilities: [{ id: 'sorcerous-restoration', label: 'Sorcerous Restoration', source_id: 's', playable: true }], resources: [resource('hit-dice', 5, 5), resource('sorcery-points', 2, 5), resource('sorcerous-restoration', 1, 1)] };
  const { unmount } = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="restore" actorId="hero" sheet={sorcerer} /></QueryClientProvider>);
  const values = () => Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options, option => option.value);
  expect(values()).toContain('rest-short:restore-1');
  expect(values()).toContain('rest-short:restore-2');
  expect(values()).not.toContain('rest-short:restore-3');
  unmount();
  const used = { ...sorcerer, resources: [resource('hit-dice', 5, 5), resource('sorcery-points', 2, 5), resource('sorcerous-restoration', 0, 1)] };
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="used" actorId="hero" sheet={used} /></QueryClientProvider>);
  expect(values().filter(v => v.includes('restore'))).toEqual([]);
});
it('offers the Dragonborn and Orc traits a character has', async () => {
  const trait = (id: string, playable = true) => ({ id, label: id, source_id: 's', playable });
  const values = () => Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options, option => option.value).filter(v => /^combat-.*(breath-weapon|draconic-flight|adrenaline-rush)/.test(v));
  const show = (campaign: string, capabilities: ReturnType<typeof trait>[]) => render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId={campaign} actorId="hero" sheet={{ ...sheet, capabilities }} /></QueryClientProvider>);
  const low = show('dragonborn-1', [trait('breath-weapon')]);
  expect(values()).toEqual(['combat-breath-weapon:cone', 'combat-breath-weapon:line']);
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-breath-weapon', entry_id: 'line' } });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-breath-weapon:line');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('dragonborn-1', { actor_id: 'hero', kind: 'combat-breath-weapon', entry_id: 'line' });
  low.unmount();
  const flying = show('dragonborn-5', [trait('breath-weapon'), trait('draconic-flight'), trait('draconic-flight-active', false)]);
  expect(values().slice(2)).toEqual(['combat-draconic-flight', 'combat-draconic-flight:dismiss']);
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-draconic-flight', entry_id: 'dismiss' } });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-draconic-flight:dismiss');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('dragonborn-5', { actor_id: 'hero', kind: 'combat-draconic-flight', entry_id: 'dismiss' });
  flying.unmount();
  show('orc', [trait('adrenaline-rush'), trait('relentless-endurance')]);
  expect(values()).toEqual(['combat-dash:adrenaline-rush']);
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-dash', entry_id: 'adrenaline-rush' } });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-dash:adrenaline-rush');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('orc', { actor_id: 'hero', kind: 'combat-dash', entry_id: 'adrenaline-rush' });
});
it('lets a Wizard choose prepared spells and a cantrip swap for a finished Long Rest', async () => {
  const book = { size: 'Tiny', weight_lb: 3, pages: 100, cantrips: ['acid-splash', 'light', 'mage-hand'], book: ['magic-missile', 'shield', 'sleep'], prepared: ['magic-missile', 'shield'], prepared_max: 4, source_ids: ['s'] };
  const wizard = { ...sheet, scope: 'wizard-1-features-isolated-fixture', spellbook: book, resources: [{ id: 'hit-dice', label: 'Hit Dice', current: 1, maximum: 1, source_id: 's' }] };
  vi.mocked(previewCharacterAction).mockResolvedValue({ ...ready, intent: { actor_id: 'hero', kind: 'rest-long' } });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="book" actorId="hero" sheet={wizard} /></QueryClientProvider>);
  expect(screen.queryByText('Change spells as this Long Rest finishes (optional)')).toBeNull();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'rest-long');
  expect(screen.getByText('Change spells as this Long Rest finishes (optional)')).toBeTruthy();
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('book', { actor_id: 'hero', kind: 'rest-long', entry_id: '' });
  await userEvent.click(screen.getByLabelText('shield'));
  await userEvent.click(screen.getByLabelText('sleep'));
  await userEvent.selectOptions(screen.getByLabelText('Replace one cantrip'), 'light');
  await userEvent.type(screen.getByLabelText('New Wizard cantrip (spell ID)'), 'fire-bolt');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('book', { actor_id: 'hero', kind: 'rest-long', entry_id: '+prepare=magic-missile,sleep+cantrip=light>fire-bolt' });
  // A rest stopped early swaps no spells.
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'rest-long:stopped-after-3');
  expect(screen.queryByText('Change spells as this Long Rest finishes (optional)')).toBeNull();
});
it('lets a Fiend Patron Warlock choose Fiendish Resilience as a rest finishes', async () => {
  const warlock = { ...sheet, scope: 'warlock-10-features-isolated-fixture', capabilities: [...sheet.capabilities, { id: 'fiendish-resilience', label: 'Fiendish Resilience', source_id: 's', playable: true }] };
  vi.mocked(previewCharacterAction).mockResolvedValue({ ...ready, intent: { actor_id: 'hero', kind: 'rest-short' } });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="fiend" actorId="hero" sheet={warlock} /></QueryClientProvider>);
  expect(screen.queryByLabelText('Fiendish Resilience as this rest finishes (optional)')).toBeNull();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'rest-short');
  const types = Array.from((screen.getByLabelText('Fiendish Resilience as this rest finishes (optional)') as HTMLSelectElement).options, option => option.value);
  expect(types).not.toContain('force');
  expect(types).toHaveLength(13);
  await userEvent.selectOptions(screen.getByLabelText('Fiendish Resilience as this rest finishes (optional)'), 'fire');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('fiend', { actor_id: 'hero', kind: 'rest-short', entry_id: '+resilience=fire' });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'rest-long');
  await userEvent.selectOptions(screen.getByLabelText('Fiendish Resilience as this rest finishes (optional)'), 'cold');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('fiend', { actor_id: 'hero', kind: 'rest-long', entry_id: '+resilience=cold' });
});
it('lets a level 18 Wizard replace one Spell Mastery spell as a Long Rest finishes', async () => {
  const book = { size: 'Tiny', weight_lb: 3, pages: 100, cantrips: ['light'], book: ['magic-missile', 'shield', 'sleep', 'fire-bolt'], prepared: ['shield'], prepared_max: 4, mastery: ['magic-missile', 'scorching-ray'], source_ids: ['s'] };
  const wizard = { ...sheet, scope: 'wizard-18-features-isolated-fixture', spellbook: book, resources: [{ id: 'hit-dice', label: 'Hit Dice', current: 18, maximum: 18, source_id: 's' }] };
  vi.mocked(previewCharacterAction).mockResolvedValue({ ...ready, intent: { actor_id: 'hero', kind: 'rest-long' } });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="mastery" actorId="hero" sheet={wizard} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'rest-long');
  expect(screen.queryByLabelText('New Mastery spell (same level, Action casting time)')).toBeNull();
  await userEvent.selectOptions(screen.getByLabelText('Mastery spell to replace'), 'magic-missile');
  // Only a book spell that is neither Mastery nor prepared is offered.
  const offered = Array.from((screen.getByLabelText('New Mastery spell (same level, Action casting time)') as HTMLSelectElement).options, option => option.value);
  expect(offered).toEqual(['', 'sleep', 'fire-bolt']);
  await userEvent.selectOptions(screen.getByLabelText('New Mastery spell (same level, Action casting time)'), 'sleep');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('mastery', { actor_id: 'hero', kind: 'rest-long', entry_id: '+mastery=magic-missile>sleep' });
  // A half-made choice sends nothing, and a stopped rest swaps no spells.
  await userEvent.selectOptions(screen.getByLabelText('Mastery spell to replace'), 'scorching-ray');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('mastery', { actor_id: 'hero', kind: 'rest-long', entry_id: '' });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'rest-long:stopped-after-3');
  expect(screen.queryByText('Replace one Spell Mastery spell (optional)')).toBeNull();
});
it('offers the Hide action among the encounter turns', () => {
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="hide" actorId="hero" sheet={sheet} /></QueryClientProvider>);
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options, option => option.value);
  expect(values).toContain('combat-hide');
});
it('offers Brutal Strike and the Primal Knowledge escape to a Barbarian who has them', async () => {
  const barbarian = { ...sheet, capabilities: [{ id: 'reckless-attack', label: 'Reckless Attack', source_id: 's', playable: true }, { id: 'brutal-strike', label: 'Brutal Strike', source_id: 's', playable: true }, { id: 'primal-knowledge', label: 'Primal Knowledge', source_id: 's', playable: true }] };
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-escape', skill: 'acrobatics', ability: 'strength' } });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="barbarian" actorId="hero" sheet={barbarian} /></QueryClientProvider>);
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options, option => option.value);
  expect(values).toEqual(expect.arrayContaining(['combat-unarmed-strike:damage-reckless+brutal-hamstring-blow', 'combat-unarmed-strike:damage+brutal-forceful-blow', 'combat-escape:acrobatics:strength']));
  expect(values.some(value => value.includes('+dex') || value.includes('+bonus'))).toBe(false);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-escape:acrobatics:strength');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('barbarian', { actor_id: 'hero', kind: 'combat-escape', skill: 'acrobatics', ability: 'strength' });
});
it('offers Heroic Inspiration only to a character who holds it, naming only its choice', async () => {
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'heroic-inspiration', entry_id: 'use' } });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="heroic" actorId="hero" sheet={{ ...sheet, heroic_inspiration: true }} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'heroic-inspiration:use');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('heroic', { actor_id: 'hero', kind: 'heroic-inspiration', entry_id: 'use' });
});
it('sends a Warlock choice whole and offers Pact of the Blade only with the invocation', async () => {
  const warlock = {
    ...sheet, scope: 'warlock-3-features-isolated-fixture',
    capabilities: [{ id: 'pact-of-the-blade', label: 'Pact of the Blade', source_id: 's', playable: true }, { id: 'pact-of-the-blade:longsword', label: 'Pact weapon: Longsword', source_id: 's', playable: true }],
    creation_choices: [{ kind: 'warlock-choice', entry_id: 'invocation/agonizing-blast:eldritch-blast', label: 'Eldritch Invocation: Agonizing Blast (Eldritch Blast)' }],
  } as unknown as CharacterSheetProjection;
  vi.mocked(previewCharacterAction).mockResolvedValue({ ...ready, intent: { actor_id: 'hero', kind: 'warlock-choice', entry_id: 'invocation/agonizing-blast:eldritch-blast' } });
  const { unmount } = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="pact" actorId="hero" sheet={warlock} /></QueryClientProvider>);
  const menu = screen.getByLabelText('Character action');
  await userEvent.selectOptions(menu, 'warlock-choice:invocation/agonizing-blast:eldritch-blast');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('pact', { actor_id: 'hero', kind: 'warlock-choice', entry_id: 'invocation/agonizing-blast:eldritch-blast' });
  await userEvent.selectOptions(menu, 'pact-of-the-blade:war-pick');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('pact', { actor_id: 'hero', kind: 'pact-of-the-blade', entry_id: 'war-pick' });
  expect(Array.from((menu as HTMLSelectElement).options, option => option.value)).toContain('pact-of-the-blade:end');
  unmount();
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="pact" actorId="hero" sheet={{ ...warlock, capabilities: [], creation_choices: [] }} /></QueryClientProvider>);
  expect(Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options, option => option.value).some(value => value.startsWith('pact-of-the-blade'))).toBe(false);
});
it('lets a companion write its name in the Book of Shadows', async () => {
  const warlock = {
    ...sheet, scope: 'warlock-9-features-isolated-fixture',
    class_actions: [
      { kind: 'warlock-book', entry_id: 'write', label: 'Gift of the Protectors: let someone write its name' },
      { kind: 'warlock-book', entry_id: 'erase/hero', label: "Gift of the Protectors: erase Mira's name from the page" },
    ],
  } as unknown as CharacterSheetProjection;
  vi.mocked(previewCharacterAction).mockResolvedValue({
    ...ready, intent: { actor_id: 'hero', kind: 'warlock-book', entry_id: 'write' }, target_choice: 'required',
    targets: [{ id: 'mara', label: 'Mara' }, { id: 'hound', label: 'Hound', unavailable_reason: 'It has no language to write its name in.' }],
  });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="pact" actorId="hero" sheet={warlock} /></QueryClientProvider>);
  const menu = screen.getByLabelText('Character action');
  expect(Array.from((menu as HTMLSelectElement).options, option => option.value)).toContain('warlock-book:erase/hero');
  await userEvent.selectOptions(menu, 'warlock-book:write');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('pact', { actor_id: 'hero', kind: 'warlock-book', entry_id: 'write' });
  await userEvent.selectOptions(await screen.findByLabelText('Who writes its name'), 'mara');
  expect(screen.getByRole('option', { name: /Hound/ })).toBeDisabled();
});
it('lets a Circle of the Land Druid replace a known form and choose a land as a Long Rest finishes', async () => {
  const druid = {
    ...sheet, scope: 'druid-8-features-isolated-fixture',
    capabilities: [{ id: 'circle-of-the-land', label: 'Circle of the Land', source_id: 's', playable: false }, { id: 'wild-shape-form:wolf', label: 'Wild Shape form: Wolf', source_id: 's', playable: true }, { id: 'wild-shape-form:riding-horse', label: 'Wild Shape form: Riding Horse', source_id: 's', playable: true }],
    wild_shape_options: [{ id: 'brown-bear', label: 'Brown Bear (CR 1)' }, { id: 'owl', label: 'Owl (CR 0)' }],
    resources: [{ id: 'hit-dice', label: 'Hit Dice (d8)', current: 8, maximum: 8, source_id: 's' }],
  } as unknown as CharacterSheetProjection;
  vi.mocked(previewCharacterAction).mockResolvedValue({ ...ready, intent: { actor_id: 'hero', kind: 'rest-long', entry_id: '' } });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="circle" actorId="hero" sheet={druid} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'rest-long');
  await userEvent.selectOptions(screen.getByLabelText('Replace one known Wild Shape form'), 'wolf');
  const withForm = screen.getByLabelText('With the form');
  expect(Array.from((withForm as HTMLSelectElement).options, option => option.text)).toEqual(['Choose a form', 'Brown Bear (CR 1)', 'Owl (CR 0)']);
  await userEvent.selectOptions(withForm, 'brown-bear');
  await userEvent.selectOptions(screen.getByLabelText('Current land'), 'polar');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('circle', { actor_id: 'hero', kind: 'rest-long', entry_id: '+form=wolf>brown-bear+land=polar' });
});
it('lets the Bard choose one offered creature for a Bardic Inspiration die', async () => {
  const bard = { ...sheet, scope: 'bard-1-features-isolated-fixture', class_actions: [{ kind: 'bardic-inspiration', label: 'Bardic Inspiration' }] } as unknown as CharacterSheetProjection;
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'bardic-inspiration' }, targets: [{ id: 'friend', label: 'Friend (can see or hear you)', distance_feet: 30 }] });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="bard1" actorId="hero" sheet={bard} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'bardic-inspiration');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('bard1', { actor_id: 'hero', kind: 'bardic-inspiration' });
  const confirm = await screen.findByRole('button', { name: 'Confirm action' });
  expect(confirm).toBeDisabled();
  await userEvent.selectOptions(screen.getByLabelText('Creature to inspire'), 'friend');
  expect(screen.getByRole('button', { name: 'Confirm action' })).toBeEnabled();
});
it('does not offer Heroic Inspiration without it', () => {
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="none" actorId="hero" sheet={sheet} /></QueryClientProvider>);
  expect(screen.queryByRole('option', { name: /Reroll the d20/ })).not.toBeInTheDocument();
});
it('offers Cutting Words, not an opportunity attack, for a hit waiting for the Bard', async () => {
  const pending = { id: 'hit', target_id: 'foe', weapon_id: '00000000-0000-0000-0000-000000000000', space_revision: 'r', cutting_words: { index: 0, armor_class: 14, attack: { weapon: 'Bite', outcome: 'hit', die: 15, total: 19, damage: 7, damage_type: 'piercing' } } };
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-cutting-words', entry_id: 'attack' }, available: false, reason: 'No eligible reaction is pending.' });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="cutting" actorId="hero" sheet={sheet} reaction={{ available: true, pending }} /></QueryClientProvider>);
  expect(screen.queryByRole('option', { name: /opportunity attack|Deflect/i })).not.toBeInTheDocument();
  expect(screen.getByRole('option', { name: /Cutting Words against the damage roll/ })).toBeInTheDocument();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-cutting-words:attack');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(vi.mocked(previewCharacterAction).mock.lastCall?.[1]).toMatchObject({ actor_id: 'hero', kind: 'combat-cutting-words', entry_id: 'attack' });
});
it('offers Improve Fate, not a Reaction, for a hit waiting for Boon of Fate', async () => {
  const pending = { id: 'hit', target_id: 'foe', weapon_id: '00000000-0000-0000-0000-000000000000', space_revision: 'r', improve_fate: { index: 0, armor_class: 11, attack: { weapon: 'Bite', outcome: 'hit', die: 10, total: 14, damage: 7, damage_type: 'piercing' } } };
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-improve-fate', entry_id: 'penalty' }, available: false, reason: 'This Improve Fate trigger is unavailable.' });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="fate" actorId="hero" sheet={sheet} reaction={{ available: true, pending }} /></QueryClientProvider>);
  expect(screen.queryByRole('option', { name: /opportunity attack|Deflect|Cutting Words/i })).not.toBeInTheDocument();
  expect(screen.getByRole('option', { name: /Decline Improve Fate/ })).toBeInTheDocument();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-improve-fate:penalty');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(vi.mocked(previewCharacterAction).mock.lastCall?.[1]).toMatchObject({ actor_id: 'hero', kind: 'combat-improve-fate', entry_id: 'penalty' });
});
it('offers exactly the answers the server gives to a failed save', () => {
  const save = { ability: 'dexterity', total: 9, text: 'Your Dexterity saving throw against Mara failed: total 9.', choices: [{ kind: 'failed-save-choice', entry_id: 'ring-of-evasion', label: 'Succeed with your Ring of Evasion (Reaction, 1 charge)' }, { kind: 'failed-save-choice', entry_id: 'accept', label: 'Accept the failure' }] };
  const { container } = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="ring-save" actorId="hero" sheet={{ ...sheet, failed_save: save } as unknown as CharacterSheetProjection} /></QueryClientProvider>);
  const group = container.querySelector('optgroup[label="Your Dexterity saving throw against Mara failed: total 9. Everything else waits"]');
  expect(Array.from(group!.querySelectorAll('option'), option => [option.value, option.textContent])).toEqual([['failed-save-choice:ring-of-evasion', 'Succeed with your Ring of Evasion (Reaction, 1 charge)'], ['failed-save-choice:accept', 'Accept the failure']]);
});
it('does not offer Monk choices to a sheet without the features', () => {
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="plain" actorId="hero" sheet={sheet} /></QueryClientProvider>);
  expect(screen.queryByRole('option', { name: /Martial Arts|Empowered Strikes|Self-Restoration/ })).not.toBeInTheDocument();
});
it('offers Deflect Attacks, not an opportunity attack, for a waiting hit', async () => {
  const pending = { id: 'hit', target_id: 'foe', weapon_id: '00000000-0000-0000-0000-000000000000', space_revision: 'r', deflect: { index: 0, attack: { weapon: 'Bite', outcome: 'hit', die: 15, total: 19, damage: 7, damage_type: 'piercing' } } };
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-deflect' }, available: false, reason: 'No eligible reaction is pending.' });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="deflect" actorId="hero" sheet={sheet} reaction={{ available: true, pending }} /></QueryClientProvider>);
  expect(screen.queryByRole('option', { name: /opportunity attack/i })).not.toBeInTheDocument();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-deflect');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(vi.mocked(previewCharacterAction).mock.lastCall?.[1]).toMatchObject({ actor_id: 'hero', kind: 'combat-deflect' });
});

it("offers a Monk the Focus choices it has and names only their entries", async () => {
  const ids = ['martial-arts', 'monks-focus', 'flurry-of-blows', 'stunning-strike', 'disciplined-survivor', 'quivering-palm', 'open-hand-technique'];
  const monk = {
    ...sheet, scope: 'monk-18-features-isolated-fixture', monk_level: 18,
    capabilities: ids.map(id => ({ id, label: id, source_id: 's', playable: true })),
    resources: [{ id: 'monks-focus', label: 'Focus Points', current: 5, maximum: 18, source_id: 's' }],
    save_damage: { id: 's1', ability: 'dexterity', dc: 15, damage_type: 'fire', dice_count: 2, die_sides: 6 },
  } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="monk" actorId="hero" sheet={monk} /></QueryClientProvider>);
  const menu = screen.getByLabelText('Character action');
  const values = Array.from((menu as HTMLSelectElement).options, option => option.value);
  expect(values).toEqual(expect.arrayContaining(['combat-unarmed-strike:martial-arts+flurry', 'combat-unarmed-strike:martial-arts+dex+flurry+stun', 'combat-unarmed-strike:damage+stun', 'combat-unarmed-strike:martial-arts+palm', 'combat-unarmed-strike:martial-arts+flurry+hand-push+hand-push+hand-push', 'combat-unarmed-strike:damage+flurry+hand-topple+hand-topple+hand-topple']));
  // Disciplined Survivor is offered after a failed save, not before the roll.
  expect(values.filter(value => value.startsWith('save-damage-resolve'))).toEqual(['save-damage-resolve']);
  // A strike that is not an attack roll takes no Focus choice.
  expect(values.some(value => /grapple|shove/.test(value) && /flurry|stun|palm/.test(value))).toBe(false);
  for (const [value, intent] of [
    ['combat-unarmed-strike:martial-arts+flurry+stun', { kind: 'combat-unarmed-strike', entry_id: 'martial-arts+flurry+stun' }],
    ['combat-unarmed-strike:martial-arts+flurry+hand-addle+hand-addle+hand-addle', { kind: 'combat-unarmed-strike', entry_id: 'martial-arts+flurry+hand-addle+hand-addle+hand-addle' }],
    ['save-damage-resolve', { kind: 'save-damage-resolve', entry_id: 's1' }],
  ] as const) {
    vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', ...intent } });
    await userEvent.selectOptions(menu, value);
    await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
    expect(previewCharacterAction).toHaveBeenLastCalledWith('monk', { actor_id: 'hero', ...intent });
  }
});
it('hides the Monk Focus choices from a Monk that lacks them or the Focus to spend', () => {
  const low = { ...sheet, scope: 'monk-4-features-isolated-fixture', capabilities: [{ id: 'martial-arts', label: 'Martial Arts', source_id: 's', playable: true }, { id: 'monks-focus', label: 'Monk\u2019s Focus', source_id: 's', playable: true }], resources: [{ id: 'monks-focus', label: 'Focus Points', current: 0, maximum: 4, source_id: 's' }], save_damage: { id: 's1', dc: 15 } } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="monk" actorId="hero" sheet={low} /></QueryClientProvider>);
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options, option => option.value);
  expect(values.some(value => /flurry|stun|palm|superior|survivor|metabolism/.test(value))).toBe(false);
});

it('offers a Fighter rests and Indomitable after a failed save', async () => {
  const fighter = {
    ...sheet, scope: 'fighter-17-features-isolated-fixture',
    capabilities: [{ id: 'action-surge', label: 'Action Surge', source_id: 's', playable: true }, { id: 'indomitable', label: 'Indomitable', source_id: 's', playable: true }],
    resources: [{ id: 'hit-dice', label: 'Hit Dice (d10)', current: 17, maximum: 17, source_id: 's' }, { id: 'indomitable', label: 'Indomitable', current: 1, maximum: 3, source_id: 's' }],
    failed_save: { ability: 'dexterity', total: 10, dc: 15, text: 'Your Dexterity saving throw failed: total 10 against DC 15.', choices: ['indomitable', 'accept'].map(entry_id => ({ kind: 'failed-save-choice', entry_id, label: entry_id })) },
  } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="fighter" actorId="hero" sheet={fighter} /></QueryClientProvider>);
  const menu = screen.getByLabelText('Character action');
  const values = Array.from((menu as HTMLSelectElement).options).map(option => option.value);
  expect(values).toEqual(expect.arrayContaining(['rest-short', 'rest-long', 'failed-save-choice:indomitable', 'failed-save-choice:accept']));
  expect(values).not.toContain('failed-save-choice:bardic-inspiration');
  expect(values).not.toContain('save-damage-resolve:indomitable');
  // The older level two Fighter group is not repeated for the fixture.
  expect(values.filter(value => value === 'rest-short')).toHaveLength(1);
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'failed-save-choice', entry_id: 'indomitable' } });
  await userEvent.selectOptions(menu, 'failed-save-choice:indomitable');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('fighter', { actor_id: 'hero', kind: 'failed-save-choice', entry_id: 'indomitable' });
});

it('offers no failed save choice while none waits, and no Indomitable before the roll', () => {
  const base = { ...sheet, scope: 'fighter-17-features-isolated-fixture', capabilities: [{ id: 'indomitable', label: 'Indomitable', source_id: 's', playable: true }], resources: [{ id: 'indomitable', label: 'Indomitable', current: 1, maximum: 3, source_id: 's' }], save_damage: { id: 's1', dc: 15 } } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="fighter" actorId="hero" sheet={base} /></QueryClientProvider>);
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value);
  expect(values).toContain('save-damage-resolve');
  expect(values).not.toContain('save-damage-resolve:indomitable');
  expect(values.some(value => value.startsWith('failed-save-choice'))).toBe(false);
});

it('offers the Temporary Hit Points choice while a grant waits', async () => {
  const waiting = { ...sheet, temporary_hp: 10, temporary_hp_offer: 15 } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="buff" actorId="hero" sheet={waiting} /></QueryClientProvider>);
  const menu = screen.getByLabelText('Character action');
  expect(screen.getByRole('option', { name: 'Keep my 10 Temporary Hit Points' })).toBeTruthy();
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'temp-hp-choice', entry_id: 'replace' } });
  await userEvent.selectOptions(menu, 'temp-hp-choice:replace');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('buff', { actor_id: 'hero', kind: 'temp-hp-choice', entry_id: 'replace' });
});

it('lets a Wizard of level 5 memorize one book spell for a finished Short Rest', async () => {
  const book = { size: 'Tiny', weight_lb: 3, pages: 100, cantrips: ['acid-splash', 'light', 'mage-hand'], book: ['magic-missile', 'shield', 'sleep'], prepared: ['magic-missile', 'shield'], prepared_max: 9, source_ids: ['s'] };
  const resources = [{ id: 'hit-dice', label: 'Hit Dice', current: 5, maximum: 5, source_id: 's' }];
  const memorize = { id: 'memorize-spell', label: 'Memorize Spell', source_id: 's', playable: true };
  const wizard = { ...sheet, scope: 'wizard-5-features-isolated-fixture', spellbook: book, resources, capabilities: [memorize] };
  vi.mocked(previewCharacterAction).mockResolvedValue({ ...ready, intent: { actor_id: 'hero', kind: 'rest-short' } });
  const { unmount } = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="memorize" actorId="hero" sheet={wizard} /></QueryClientProvider>);
  expect(screen.queryByText('Memorize a spell as this Short Rest finishes (optional)')).toBeNull();
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'rest-short:hit-dice-2');
  expect(screen.getByText('Memorize a spell as this Short Rest finishes (optional)')).toBeTruthy();
  // Without a choice the entry is the plain Short Rest.
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('memorize', { actor_id: 'hero', kind: 'rest-short', entry_id: 'hit-dice-2' });
  await userEvent.selectOptions(screen.getByLabelText('Replace one prepared spell'), 'shield');
  // Only a book spell that is not prepared can replace it.
  expect(Array.from((screen.getByLabelText('With a spell from my book') as HTMLSelectElement).options, option => option.value)).toEqual(['', 'sleep']);
  await userEvent.selectOptions(screen.getByLabelText('With a spell from my book'), 'sleep');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('memorize', { actor_id: 'hero', kind: 'rest-short', entry_id: 'hit-dice-2+memorize=shield>sleep' });
  // A Long Rest carries no swap.
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'rest-long');
  expect(screen.queryByText('Memorize a spell as this Short Rest finishes (optional)')).toBeNull();
  unmount();
  // A Wizard without the feature, such as level 4, is not offered the choice.
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="memorize-low" actorId="hero" sheet={{ ...wizard, capabilities: [] }} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'rest-short:hit-dice-1');
  expect(screen.queryByText('Memorize a spell as this Short Rest finishes (optional)')).toBeNull();
});

it('hides the choices that need a spellbook while the book is somewhere else', async () => {
  const book = { size: 'Tiny', weight_lb: 3, pages: 100, cantrips: ['light'], book: ['shield', 'sleep'], prepared: ['shield'], prepared_max: 9, away: true, source_ids: ['s'] };
  const resources = [{ id: 'hit-dice', label: 'Hit Dice', current: 5, maximum: 5, source_id: 's' }];
  const wizard = { ...sheet, scope: 'wizard-5-features-isolated-fixture', spellbook: book, resources, capabilities: [{ id: 'memorize-spell', label: 'Memorize Spell', source_id: 's', playable: true }] };
  const { rerender } = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="lost" actorId="hero" sheet={wizard} /></QueryClientProvider>);
  const menu = screen.getByLabelText('Character action');
  await userEvent.selectOptions(menu, 'rest-short:hit-dice-1');
  expect(screen.queryByText('Memorize a spell as this Short Rest finishes (optional)')).toBeNull();
  await userEvent.selectOptions(menu, 'rest-long');
  expect(screen.queryByText('Change spells as this Long Rest finishes (optional)')).toBeNull();
  rerender(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="lost" actorId="hero" sheet={{ ...wizard, spellbook: { ...book, away: false } }} /></QueryClientProvider>);
  expect(screen.getByText('Change spells as this Long Rest finishes (optional)')).toBeTruthy();
});

describe('class actions', () => {
  // The server lists them; the panel sends each back as it is named there.
  const acting = (...class_actions: ClassAction[]) => ({ ...sheet, scope: 'cleric-20-features-isolated-fixture', class_actions }) as unknown as CharacterSheetProjection;
  const show = (campaign: string, ...actions: ClassAction[]) => render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId={campaign} actorId="hero" sheet={acting(...actions)} /></QueryClientProvider>);
  const offer = async (value: string, preview: Partial<ActionPreview>) => {
    vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, ...preview } as ActionPreview);
    await userEvent.selectOptions(screen.getByLabelText('Character action'), value);
    await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
    return screen.findByRole('button', { name: 'Confirm action' });
  };
  const confirmed = async () => {
    vi.mocked(confirmCharacterAction).mockResolvedValueOnce({ action_id: 'done', turn_number: 1, narrative: 'Done.', state_changes: [], combat_active: true, resolution_events: [] });
    await userEvent.click(screen.getByRole('button', { name: 'Confirm action' }));
    expect(await screen.findByText('Action saved.')).toBeVisible();
    return vi.mocked(confirmCharacterAction).mock.lastCall![1];
  };
  const foes = [{ id: 'wolf', label: 'Wolf', distance_feet: 5 }, { id: 'ghoul', label: 'Ghoul', distance_feet: 20 }, { id: 'far', label: 'Bat', distance_feet: 90, unavailable_reason: 'too far away' }];

  it('sends the entry or the slot level the list names', async () => {
    show('list', { kind: 'combat-rage', label: 'Rage' }, { kind: 'font-of-inspiration', slot_level: 3, label: 'Font of Inspiration' }, { kind: 'combat-channel-divinity', entry_id: 'divine-spark:heal', label: 'Divine Spark' });
    for (const [value, intent] of [
      ['combat-rage', { kind: 'combat-rage' }],
      ['font-of-inspiration:3', { kind: 'font-of-inspiration', slot_level: 3 }],
      ['combat-channel-divinity:divine-spark:heal', { kind: 'combat-channel-divinity', entry_id: 'divine-spark:heal' }],
    ] as const) {
      await offer(value, { intent: { actor_id: 'hero', ...intent }, targets: [] });
      expect(previewCharacterAction).toHaveBeenLastCalledWith('list', { actor_id: 'hero', ...intent });
    }
  });
  it('offers the escape without a check only under Freedom of Movement', async () => {
    const free = 'combat-escape:free-movement';
    show('held');
    expect(screen.queryByRole('option', { name: /Slip out of a grapple/ })).toBeNull();
    cleanup();
    render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="free" actorId="hero" sheet={{ ...acting(), capabilities: [{ id: 'freedom-of-movement', label: 'Freedom of Movement', playable: true, source_id: 'spell' }] }} /></QueryClientProvider>);
    await offer(free, { intent: { actor_id: 'hero', kind: 'combat-escape', skill: 'free-movement' }, targets: [] });
    expect(previewCharacterAction).toHaveBeenLastCalledWith('free', { actor_id: 'hero', kind: 'combat-escape', skill: 'free-movement' });
  });
  it('asks for the target an action needs', async () => {
    show('needs', { kind: 'combat-end-quivering-palm', entry_id: 'detonate', label: 'Detonate' });
    const button = await offer('combat-end-quivering-palm:detonate', { intent: { actor_id: 'hero', kind: 'combat-end-quivering-palm', entry_id: 'detonate' }, targets: foes, target_choice: 'required' });
    expect(button).toBeDisabled();
    await userEvent.selectOptions(screen.getByLabelText('Attack target'), 'wolf');
    expect(await confirmed()).toMatchObject({ target_id: 'wolf', intent: { entry_id: 'detonate' } });
  });
  it('confirms without a target the action can do without', async () => {
    show('may', { kind: 'combat-dash', entry_id: 'step-of-the-wind', label: 'Step of the Wind' });
    expect(await offer('combat-dash:step-of-the-wind', { intent: { actor_id: 'hero', kind: 'combat-dash', entry_id: 'step-of-the-wind' }, targets: foes, target_choice: 'optional' })).toBeEnabled();
    expect(screen.getByLabelText('Willing creature to take along (optional)')).toHaveValue('');
    expect(await confirmed()).not.toHaveProperty('target_id');
  });
  it('lets an action take several creatures in reach, and another option of it', async () => {
    show('several', { kind: 'combat-lands-aid', label: "Land's Aid" });
    const choices = [{ kind: 'combat-lands-aid', entry_id: '', label: 'Heal nobody' }, { kind: 'combat-lands-aid', entry_id: 'heal:self', label: 'Heal yourself' }];
    await offer('combat-lands-aid', { intent: { actor_id: 'hero', kind: 'combat-lands-aid' }, targets: foes, target_choice: 'required', max_targets: 2, choices });
    const group = screen.getByRole('group', { name: 'Targets (one to 2)' });
    expect(within(group).getByLabelText(/Bat/)).toBeDisabled();
    vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-lands-aid', entry_id: 'heal:self' }, targets: foes, target_choice: 'optional', max_targets: 2, choices } as ActionPreview);
    await userEvent.selectOptions(screen.getByLabelText('Option'), 'Heal yourself');
    expect(previewCharacterAction).toHaveBeenLastCalledWith('several', { actor_id: 'hero', kind: 'combat-lands-aid', entry_id: 'heal:self' });
    const free = await screen.findByRole('group', { name: 'Targets (up to 2)' });
    expect(screen.getByRole('button', { name: 'Confirm action' })).toBeEnabled();
    await userEvent.click(within(free).getByLabelText(/Wolf/));
    await userEvent.click(within(free).getByLabelText(/Ghoul/));
    expect(await confirmed()).toMatchObject({ target_ids: ['wolf', 'ghoul'], intent: { entry_id: 'heal:self' } });
  });
  it("divides Preserve Life's Hit Points before it can be confirmed", async () => {
    show('shares', { kind: 'combat-channel-divinity', entry_id: 'preserve-life', label: 'Preserve Life' });
    const intent = { actor_id: 'hero', kind: 'combat-channel-divinity', entry_id: 'preserve-life' };
    vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, available: false, reason: 'Choose how to share the Hit Points.', intent, targets: foes, share_pool: 20 } as ActionPreview);
    await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-channel-divinity:preserve-life');
    await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
    const wolf = await screen.findByLabelText(/^Wolf/);
    expect(screen.getByLabelText(/^Bat/)).toBeDisabled();
    const share = screen.getByRole('button', { name: 'Preview these shares' });
    expect(share).toBeDisabled();
    await userEvent.type(wolf, '15');
    await userEvent.type(screen.getByLabelText(/^Ghoul/), '6');
    expect(share).toBeDisabled();
    await userEvent.clear(wolf);
    await userEvent.type(wolf, '14');
    expect(screen.getByText('Shared: 20 of 20.')).toBeVisible();
    const entry_id = 'preserve-life:wolf=14,ghoul=6';
    vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { ...intent, entry_id }, targets: foes, share_pool: 20 } as ActionPreview);
    await userEvent.click(share);
    expect(previewCharacterAction).toHaveBeenLastCalledWith('shares', { ...intent, entry_id });
    expect(await screen.findByRole('button', { name: 'Confirm action' })).toBeEnabled();
    // Shares written since the preview need one of their own.
    await userEvent.type(screen.getByLabelText(/^Ghoul/), '{backspace}5');
    expect(screen.getByRole('button', { name: 'Confirm action' })).toBeDisabled();
    await userEvent.type(screen.getByLabelText(/^Ghoul/), '{backspace}6');
    expect((await confirmed()).intent.entry_id).toBe(entry_id);
  });
});

// The touched creature is chosen from the preview: the Paladin or an ally.
it('asks which creature Lay On Hands touches', async () => {
  const paladin = { ...sheet, scope: 'paladin-5-features-isolated-fixture', class_actions: [{ kind: 'combat-lay-on-hands', entry_id: 'heal-5', label: 'Lay On Hands: heal 5 Hit Points' }] } as unknown as CharacterSheetProjection;
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-lay-on-hands', entry_id: 'heal-5' }, targets: [{ id: 'hero', label: 'Yourself', unavailable_reason: 'the creature is missing only 0 Hit Points' }, { id: 'hound', label: 'Hound', distance_feet: 5 }], costs: [{ resource_id: 'bonus-action', amount: 1 }, { resource_id: 'lay-on-hands', amount: 5 }] });
  vi.mocked(confirmCharacterAction).mockResolvedValueOnce({ action_id: 'laid', turn_number: 1, narrative: 'Lay On Hands with a Bonus Action on Hound.', state_changes: [], combat_active: true, resolution_events: [] });
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="paladin" actorId="hero" sheet={paladin} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-lay-on-hands:heal-5');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByRole('button', { name: 'Confirm action' })).toBeDisabled();
  await userEvent.selectOptions(screen.getByLabelText('Creature to touch'), 'hound');
  await userEvent.click(screen.getByRole('button', { name: 'Confirm action' }));
  expect(await screen.findByText('Action saved.')).toBeVisible();
  expect(vi.mocked(confirmCharacterAction).mock.calls[0][1]).toMatchObject({ target_id: 'hound', intent: { kind: 'combat-lay-on-hands', entry_id: 'heal-5' } });
});

// A caster with Animate Dead commands its creatures with a Bonus Action.
it('offers the Animate Dead command only to a caster with the spell', async () => {
  const necromancer = { ...sheet, capabilities: [], spellcasting: { ability: 'intelligence', modifier: { value: 3, derivation: [] }, spells: [{ id: 'animate-dead', label: 'Animate Dead', known: true, prepared: true, components: ['verbal', 'somatic', 'material'], components_available: true, slot_levels: [3], source_id: 's' }] } } as unknown as CharacterSheetProjection;
  const { unmount } = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="dead" actorId="hero" sheet={necromancer} /></QueryClientProvider>);
  const menu = screen.getByLabelText('Character action');
  expect(Array.from((menu as HTMLSelectElement).options).map(option => option.value)).toEqual(expect.arrayContaining(['combat-command-undead:attack', 'combat-command-undead:dodge']));
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-command-undead', entry_id: 'attack' } });
  await userEvent.selectOptions(menu, 'combat-command-undead:attack');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('dead', { actor_id: 'hero', kind: 'combat-command-undead', entry_id: 'attack' });
  unmount();
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="plain" actorId="hero" sheet={sheet} /></QueryClientProvider>);
  expect(Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value)).not.toContain('combat-command-undead:attack');
});

// Create Undead has a command of its own, and undead that obey the character
// keep theirs when the spell has left the sheet.
it('offers the command of each spell whose creatures obey the caster', async () => {
  const options = () => Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value).filter(value => value.startsWith('combat-command-undead:'));
  const caster = { ...sheet, capabilities: [], spellcasting: { ability: 'intelligence', modifier: { value: 5, derivation: [] }, spells: [{ id: 'create-undead', label: 'Create Undead', known: true, prepared: true, components: ['verbal', 'somatic', 'material'], components_available: true, slot_levels: [6], source_id: 's' }] } } as unknown as CharacterSheetProjection;
  const { unmount } = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="crypt" actorId="hero" sheet={caster} /></QueryClientProvider>);
  expect(options()).toEqual(['combat-command-undead:create-undead:attack', 'combat-command-undead:create-undead:dodge']);
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-command-undead', entry_id: 'create-undead:attack' } });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-command-undead:create-undead:attack');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('crypt', { actor_id: 'hero', kind: 'combat-command-undead', entry_id: 'create-undead:attack' });
  unmount();
  const master = { ...sheet, spellcasting: undefined, capabilities: [{ id: 'undead:animate-dead', label: 'Raised undead', source_id: 's' }] } as unknown as CharacterSheetProjection;
  const grave = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="grave" actorId="hero" sheet={master} /></QueryClientProvider>);
  expect(options()).toEqual(['combat-command-undead:attack', 'combat-command-undead:dodge']);
  grave.unmount();
  const animator = { ...sheet, spellcasting: undefined, capabilities: [{ id: 'undead:animate-objects', label: 'Your animated objects: Animated broom', source_id: 's' }] } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="workshop" actorId="hero" sheet={animator} /></QueryClientProvider>);
  expect(options()).toEqual(['combat-command-undead:animate-objects:attack', 'combat-command-undead:animate-objects:dodge']);
  // The zombie of a Finger of Death obeys for good, without the spell.
  cleanup();
  const slayer = { ...sheet, spellcasting: undefined, capabilities: [{ id: 'undead:finger-of-death', label: 'Your zombie', source_id: 's' }] } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="morgue" actorId="hero" sheet={slayer} /></QueryClientProvider>);
  expect(options()).toEqual(['combat-command-undead:finger-of-death:attack', 'combat-command-undead:finger-of-death:dodge']);
  // So does a creature that True Polymorph made of an object, for an hour.
  cleanup();
  const maker = { ...sheet, spellcasting: undefined, capabilities: [{ id: 'undead:true-polymorph', label: 'Your creatures from True Polymorph: Owl (glass bottle)', source_id: 's' }] } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="shelf" actorId="hero" sheet={maker} /></QueryClientProvider>);
  expect(options()).toEqual(['combat-command-undead:true-polymorph:attack', 'combat-command-undead:true-polymorph:dodge']);
  // So do the servants of Planar Ally, Planar Binding and Simulacrum, and a giant insect.
  cleanup();
  const lord = { ...sheet, spellcasting: undefined, capabilities: [{ id: 'undead:giant-insect', label: 'Your giant insect: Hero’s giant wasp', source_id: 's' }, { id: 'undead:planar-ally', label: 'Your servants from Planar Ally: Vesh', source_id: 's' }, { id: 'undead:planar-binding', label: 'Your servants from Planar Binding: Sprite', source_id: 's' }, { id: 'undead:simulacrum', label: 'Your servants from Simulacrum: Simulacrum of Mira', source_id: 's' }] } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="circle" actorId="hero" sheet={lord} /></QueryClientProvider>);
  expect(options()).toEqual(['planar-ally', 'planar-binding', 'simulacrum', 'giant-insect'].flatMap((spell) => [`combat-command-undead:${spell}:attack`, `combat-command-undead:${spell}:dodge`]));
});

it('offers Draconic Spirit orders only with Summon Dragon and sends no target', async () => {
  const caster = { ...sheet, capabilities: [], spellcasting: { ability: 'charisma', modifier: { value: 3, derivation: [] }, spells: [{ id: 'summon-dragon', label: 'Summon Dragon', known: true, prepared: true, components: ['verbal', 'somatic', 'material'], components_available: true, slot_levels: [5], source_id: 's' }] } } as unknown as CharacterSheetProjection;
  const { unmount } = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="dragon" actorId="hero" sheet={caster} /></QueryClientProvider>);
  const menu = screen.getByLabelText('Character action');
  expect(Array.from((menu as HTMLSelectElement).options).map(option => option.value)).toEqual(expect.arrayContaining(['combat-command-undead:summon-dragon:attack', 'combat-command-undead:summon-dragon:dodge']));
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-command-undead', entry_id: 'summon-dragon:attack' } });
  await userEvent.selectOptions(menu, 'combat-command-undead:summon-dragon:attack');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('dragon', { actor_id: 'hero', kind: 'combat-command-undead', entry_id: 'summon-dragon:attack' });
  unmount();
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="plain" actorId="hero" sheet={sheet} /></QueryClientProvider>);
  expect(Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value)).not.toContain('combat-command-undead:summon-dragon:attack');
});

it('casts a spell from the space of a linked companion, and from its own again', async () => {
  const own = '00000000-0000-0000-0000-000000000000';
  const intent = { actor_id: 'hero', kind: 'spell-cast', entry_id: 'cure-wounds', slot_level: 1 };
  const origins = [{ id: own, label: 'Your own space' }, { id: 'mara', label: "Mara's space" }];
  const { expected_revision: here } = ready;
  mount('gaze', 'hero', { ...ready, intent, target_choice: 'required', targets: [{ id: 'hero', label: 'You' }], origins });
  await userEvent.selectOptions(screen.getByLabelText('Spell target'), 'hero');
  expect(screen.getByLabelText('Cast from')).toHaveValue(own);

  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, expected_revision: 'cast-from-v1:mara', intent: { ...intent, cast_from: 'mara' }, target_choice: 'required', targets: [{ id: 'foe', label: 'Bram' }], origins });
  await userEvent.selectOptions(screen.getByLabelText('Cast from'), 'mara');
  expect(previewCharacterAction).toHaveBeenLastCalledWith('gaze', { ...intent, cast_from: 'mara' });
  expect(await screen.findByRole('option', { name: 'Bram' })).toBeInTheDocument();
  expect(screen.getByLabelText('Cast from')).toHaveValue('mara');
  expect(screen.getByLabelText('Spell target')).toHaveValue('');

  // A link that ended says so, and the caster can go back to its own space.
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, expected_revision: here, intent, target_choice: 'required', targets: [{ id: 'hero', label: 'You' }] });
  await userEvent.selectOptions(screen.getByLabelText('Cast from'), own);
  expect(vi.mocked(previewCharacterAction).mock.lastCall?.[1].cast_from).toBeUndefined();
  await waitFor(() => { expect(screen.queryByLabelText('Cast from')).not.toBeInTheDocument(); });
});

it('helps an ally against a foe and names the foe that the familiar goes to', async () => {
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-help' }, target_choice: 'required', targets: [{ id: 'foe', label: 'Practice foe' }], costs: [{ resource_id: 'action', amount: 1 }], cost_status: 'encounter' });
  const familiar = { name: 'Quill', orders: [{ id: 'stay', what: 'stays beside a foe and takes the Dodge action' }] };
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="help" actorId="hero" sheet={{ ...sheet, familiar }} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-help');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('help', { actor_id: 'hero', kind: 'combat-help' });
  // Help needs a foe.
  expect(await screen.findByRole('button', { name: 'Confirm action' })).toBeDisabled();
  await userEvent.selectOptions(screen.getByLabelText('Enemy to distract'), 'foe');
  expect(screen.getByRole('button', { name: 'Confirm action' })).toBeEnabled();

  // The familiar picks a foe itself unless it is told of one.
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-order-familiar', entry_id: 'stay' }, target_choice: 'optional', targets: [{ id: 'foe', label: 'Practice foe' }], cost_status: 'encounter' });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-order-familiar:stay');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByLabelText('Foe it goes to (optional)')).toHaveValue('');
  expect(screen.getByRole('button', { name: 'Confirm action' })).toBeEnabled();
});

it('tells the familiar what to do and lets it attack in the place of the character', async () => {
  const familiar = { name: 'Quill', orders: [{ id: 'sting', what: 'stings the nearest foe it can get to' }], strikes: ['attack'] };
  const values = () => Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value).filter(value => value.includes('familiar'));
  const { unmount } = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="chain" actorId="hero" sheet={{ ...sheet, familiar }} /></QueryClientProvider>);
  expect(values()).toEqual(['combat-order-familiar:sting', 'combat-order-familiar:dodge', 'combat-familiar-attack:attack']);
  expect(screen.getByRole('option', { name: 'Tell your familiar: it stings the nearest foe it can get to on its next turn (no action)' })).toBeInTheDocument();
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-order-familiar', entry_id: 'sting' } });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-order-familiar:sting');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('chain', { actor_id: 'hero', kind: 'combat-order-familiar', entry_id: 'sting' });

  // Its attack needs a target.
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'combat-familiar-attack', entry_id: 'attack' }, targets: [{ id: 'foe', label: 'Practice foe' }], costs: [{ resource_id: 'attack-action', amount: 1 }], cost_status: 'encounter' });
  vi.mocked(confirmCharacterAction).mockResolvedValueOnce({ action_id: 'saved', turn_number: 2, narrative: 'Bite: hit.', state_changes: [], resolution_events: [], combat_active: true });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'combat-familiar-attack:attack');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(await screen.findByRole('button', { name: 'Confirm action' })).toBeDisabled();
  await userEvent.selectOptions(screen.getByLabelText('Attack target'), 'foe');
  await userEvent.click(screen.getByRole('button', { name: 'Confirm action' }));
  expect(await screen.findByText('Action saved.')).toBeVisible();
  expect(vi.mocked(confirmCharacterAction).mock.lastCall?.[1]).toMatchObject({ target_id: 'foe', intent: { kind: 'combat-familiar-attack', entry_id: 'attack' } });
  unmount();
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="plain" actorId="hero" sheet={sheet} /></QueryClientProvider>);
  expect(values()).toEqual([]);
});

it('jumps on its own legs and picks a lock in a fight', async () => {
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="lock" actorId="hero" sheet={sheet} /></QueryClientProvider>);
  for (const [value, kind, entry_id] of [['combat-jump:long', 'combat-jump', 'long'], ['combat-sleight-of-hand:pick-lock', 'combat-sleight-of-hand', 'pick-lock']]) {
    vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind, entry_id } });
    await userEvent.selectOptions(screen.getByLabelText('Character action'), value);
    await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
    expect(previewCharacterAction).toHaveBeenLastCalledWith('lock', { actor_id: 'hero', kind, entry_id });
  }
});

it('takes a Rogue’s two further Expertise skills from the sheet', async () => {
  const choice = { kind: 'rogue-expertise-choice', entry_id: 'rogue-expertise/acrobatics/perception', label: 'Expertise in Acrobatics and Perception' };
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="expert" actorId="hero" sheet={{ ...sheet, creation_choices: [choice] }} /></QueryClientProvider>);
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: choice.kind, entry_id: choice.entry_id } });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), screen.getByRole('option', { name: choice.label }));
  await userEvent.click(screen.getByRole('button', { name: /^Preview/ }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('expert', { actor_id: 'hero', kind: choice.kind, entry_id: choice.entry_id });
  expect(await screen.findByRole('button', { name: 'Confirm action' })).toBeEnabled();
});

it('hides the Rogue entries from a character without them', () => {
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="plain" actorId="hero" sheet={{ ...sheet, save_damage: { id: 's1', dc: 15 } } as unknown as CharacterSheetProjection} /></QueryClientProvider>);
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value);
  expect(values).not.toContain('combat-steady-aim');
});

// A Light weapon offers the Light property's extra attack, and with Weapon
// Mastery a Nick weapon offers Nick; another weapon offers neither.
it('offers the Light extra attack on Light weapons only', async () => {
  const fighter = { ...sheet, capabilities: [{ id: 'weapon-mastery', label: 'Weapon Mastery', source_id: 's', playable: false }] } as unknown as CharacterSheetProjection;
  vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
    { id: 'dagger', campaign_id: 'c', name: 'Dagger', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'dagger' }, equipped: true, quantity: 1 },
    { id: 'sickle', campaign_id: 'c', name: 'Sickle', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'sickle' }, equipped: true, quantity: 1 },
    { id: 'shortsword', campaign_id: 'c', name: 'Shortsword', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'shortsword' }, equipped: true, quantity: 1 },
    { id: 'mace', campaign_id: 'c', name: 'Mace', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'mace' }, equipped: true, quantity: 1 },
  ]);
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="c" actorId="hero" sheet={fighter} /></QueryClientProvider>);
  await screen.findByRole('option', { name: 'Dagger' });
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value);
  expect(values).toEqual(expect.arrayContaining(['martial-attack:dagger+light', 'martial-attack:dagger+nick', 'martial-attack:sickle+light', 'martial-attack:sickle+nick', 'martial-attack:shortsword+light']));
  expect(values).not.toContain('martial-attack:shortsword+nick');
  expect(values.some(value => value.startsWith('martial-attack:mace+light') || value.startsWith('martial-attack:mace+nick'))).toBe(false);
});

// A Scimitar of Speed offers its own Bonus Action attack, which an ordinary
// Scimitar lacks, and a Flame Tongue its flames.
it('offers what named magic weapons do', async () => {
  const blade = (id: string, name: string, base: string, magic: ItemResponse['magic_item']) => ({ id, campaign_id: 'c', name, description: '', rarity: 'rare', item_type: 'weapon', properties: { srd521_id: magic?.id ?? base, srd521_base: base }, magic_item: magic, equipped: true, quantity: 1 }) as unknown as ItemResponse;
  vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
    blade('speed', 'Scimitar of Speed', 'srd-5.2.1:equipment/scimitar', { id: 'scimitar-of-speed', gives: '+2', held: true, needs_attunement: true, attuned: true }),
    blade('plain', 'Scimitar', 'srd-5.2.1:equipment/scimitar', undefined),
    blade('flame', 'Flame Tongue Longsword', 'srd-5.2.1:equipment/longsword', { id: 'flame-tongue', gives: 'flames', held: true, needs_attunement: true, attuned: true, usable: true }),
  ]);
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="c" actorId="hero" sheet={sheet} /></QueryClientProvider>);
  expect(await screen.findByRole('option', { name: 'Scimitar of Speed, with your Bonus Action' })).toHaveValue('martial-attack:speed+speed');
  expect(screen.getByRole('option', { name: 'Use Flame Tongue Longsword' })).toHaveValue('item-use:flame');
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value);
  expect(values.filter(value => value.endsWith('+speed'))).toEqual(['martial-attack:speed+speed']);
});

// Peerless Aim is chosen after a miss and Overwhelming Strike is automatic, so an
// Epic Boon adds nothing to the weapon attacks.
it('offers no Epic Boon as a weapon option', async () => {
  const boons = [{ id: 'feat-boon-of-combat-prowess', label: 'Boon of Combat Prowess', source_id: 's', playable: true }];
  const offense = { id: 'boon-of-irresistible-offense-ability-strength', label: 'Overwhelming Strike', source_id: 's', playable: true };
  const withBoons = { ...sheet, scope: 'fighter-19-feat-selection-isolated-fixture', capabilities: [...boons, offense] } as unknown as CharacterSheetProjection;
  const item = { id: 'sword', campaign_id: 'c', name: 'Longsword', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'longsword' }, equipped: true, quantity: 1 };
  const optionValues = async (character: CharacterSheetProjection) => {
    vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([item]);
    render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="c" actorId="hero" sheet={character} /></QueryClientProvider>);
    await screen.findByRole('option', { name: 'Longsword' });
    const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value);
    cleanup();
    return values;
  };
  const attacks = async (character: CharacterSheetProjection) => (await optionValues(character)).filter(value => value.startsWith('martial-attack:'));
  expect(await attacks(withBoons)).toEqual(await attacks({ ...withBoons, capabilities: [] }));
});

// Any equipped SRD weapon is offered, with the choices the sheet's features add.
it('offers every equipped weapon with Divine Strike and Cunning Strike choices', async () => {
  const cleric = {
    ...sheet, scope: 'cleric-7-features-isolated-fixture',
    capabilities: ['divine-strike', 'cunning-strike'].map(id => ({ id, label: id, source_id: 's', playable: true })),
  } as unknown as CharacterSheetProjection;
  vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
    { id: 'mace', campaign_id: 'c', name: 'Mace', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'mace' }, equipped: true, quantity: 1 },
    { id: 'rope', campaign_id: 'c', name: 'Rope', description: '', rarity: 'common', item_type: 'gear', properties: {}, equipped: true, quantity: 1 },
  ]);
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="c" actorId="hero" sheet={cleric} /></QueryClientProvider>);
  await screen.findByRole('option', { name: 'Mace' });
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value);
  expect(values).toEqual(expect.arrayContaining(['martial-attack:mace', 'martial-attack:mace+divine-radiant', 'martial-attack:mace+divine-necrotic', 'martial-attack:mace+cunning-trip', 'martial-attack:mace+cunning-withdraw']));
  expect(values.some(value => value.includes('rope') || value.includes('no-mastery'))).toBe(false);
  // Poison is a Cunning Strike effect; Daze and its kin need Devious Strikes
  // and a second effect Improved Cunning Strike.
  expect(values).toContain('martial-attack:mace+cunning-poison');
  expect(values.some(value => value.includes('cunning-daze') || value.includes('cunning-trip+'))).toBe(false);
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, intent: { actor_id: 'hero', kind: 'martial-attack', entry_id: 'mace+divine-radiant' } });
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'martial-attack:mace+divine-radiant');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('c', { actor_id: 'hero', kind: 'martial-attack', entry_id: 'mace+divine-radiant' });
});

// A Barbarian's and a Monk's class features go with any weapon attack; the
// server checks the weapon and the turn.
it('adds Reckless Attack, Brutal Strike and Stunning Strike to a weapon attack', async () => {
  vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
    { id: 'blade', campaign_id: 'c', name: 'Shortsword', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'shortsword' }, equipped: true, quantity: 1 },
  ]);
  const capabilities = ['reckless-attack', 'brutal-strike', 'improved-brutal-strike', 'improved-brutal-strike-17', 'stunning-strike'].map(id => ({ id, label: id, source_id: id, playable: true }));
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="c" actorId="hero" sheet={{ ...sheet, capabilities }} /></QueryClientProvider>);
  await screen.findByRole('option', { name: 'Shortsword' });
  const menu = screen.getByLabelText('Character action');
  const feature = () => screen.queryByLabelText('Class feature on this attack');
  expect(feature()).toBeNull();
  await userEvent.selectOptions(menu, 'martial-attack:blade+finesse-strength');
  // Four effects and six pairs, each with or after a Reckless Attack, four
  // follows, Reckless Attack, Stunning Strike and none.
  expect(within(feature()!).getAllByRole('option')).toHaveLength(27);
  await userEvent.selectOptions(feature()!, 'Reckless Attack and Brutal Strike (Hamstring Blow and Staggering Blow)');
  await userEvent.click(screen.getByLabelText('Knock the creature out instead of killing it (melee only)'));
  vi.mocked(previewCharacterAction).mockResolvedValueOnce(ready);
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('c', { actor_id: 'hero', kind: 'martial-attack', entry_id: 'blade+finesse-strength+reckless+brutal-hamstring-blow+brutal-staggering-blow+knock-out' });

  // Another action starts without it, and an Unarmed Strike lists its own.
  await userEvent.selectOptions(menu, 'martial-attack:blade');
  expect(feature()).toHaveValue('');
  await userEvent.selectOptions(menu, 'combat-unarmed-strike:damage-reckless+brutal-forceful-blow+follow-10');
  expect(feature()).toBeNull();
});

// Knocking a creature out is part of the attack request itself. The server
// refuses a ranged attack, so the box stays and its reason shows.
it('adds the knock-out choice to melee attacks and offers first aid', async () => {
  vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
    { id: 'spear', campaign_id: 'c', name: 'Spear', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'spear' }, equipped: true, quantity: 1 },
  ]);
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="c" actorId="hero" sheet={sheet} /></QueryClientProvider>);
  await screen.findByRole('option', { name: 'Spear' });
  const menu = screen.getByLabelText('Character action');
  const box = () => screen.queryByLabelText('Knock the creature out instead of killing it (melee only)');
  const previewed = async (reply: Partial<typeof ready>) => {
    vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, ...reply });
    await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  };
  expect(box()).toBeNull();
  await userEvent.selectOptions(menu, 'martial-attack:spear+two-hands');
  await userEvent.click(box()!);
  await previewed({ intent: { actor_id: 'hero', kind: 'martial-attack', entry_id: 'spear+two-hands+knock-out' } });
  expect(previewCharacterAction).toHaveBeenLastCalledWith('c', { actor_id: 'hero', kind: 'martial-attack', entry_id: 'spear+two-hands+knock-out' });

  // Another action starts without the choice.
  await userEvent.selectOptions(menu, 'martial-attack:spear+throw');
  expect(box()).not.toBeChecked();
  await userEvent.click(box()!);
  await previewed({ available: false, reason: 'Only a melee attack can knock a creature out; this attack is ranged.', intent: { actor_id: 'hero', kind: 'martial-attack', entry_id: 'spear+throw+knock-out' } });
  expect(await screen.findByText('Only a melee attack can knock a creature out; this attack is ranged.')).toBeInTheDocument();

  await userEvent.selectOptions(menu, 'combat-unarmed-strike:damage');
  await userEvent.click(box()!);
  await previewed({ intent: { actor_id: 'hero', kind: 'combat-unarmed-strike', entry_id: 'damage+knock-out' } });
  expect(previewCharacterAction).toHaveBeenLastCalledWith('c', { actor_id: 'hero', kind: 'combat-unarmed-strike', entry_id: 'damage+knock-out' });
  await userEvent.selectOptions(menu, 'combat-unarmed-strike:grapple');
  expect(box()).toBeNull();

  await userEvent.selectOptions(menu, 'first-aid');
  expect(box()).toBeNull();
  await previewed({ intent: { actor_id: 'hero', kind: 'first-aid' }, targets: [{ id: 'wolf', label: 'Wolf' }] });
  expect(vi.mocked(previewCharacterAction).mock.lastCall?.[1]).toMatchObject({ actor_id: 'hero', kind: 'first-aid' });
  expect(screen.getByRole('button', { name: 'Confirm action' })).toBeDisabled();
  await userEvent.selectOptions(screen.getByLabelText('Creature to wake'), 'wolf');
  expect(screen.getByRole('button', { name: 'Confirm action' })).toBeEnabled();
});

// The hand of an Arcane Hand attacks only with its fist.
it('offers the knock-out choice for the Clenched Fist of Arcane Hand', async () => {
  const choices = [{ id: 'clenched-fist', label: 'Clenched Fist: strike a creature' }, { id: 'grasping-hand', label: 'Grasping Hand: grapple a creature' }, { id: 'hand-again-clenched-fist', label: 'Move the hand', slotless: true }];
  const hand = { id: 'arcane-hand', label: 'Arcane Hand', playable: true, known: false, prepared: true, components: [], components_available: true, slot_levels: [5], source_id: 'spell', choices, choice_required: true };
  const caster = { ...sheet, spellcasting: { ability: 'intelligence', modifier: sheet.skills.athletics, spells: [hand] } } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="hand" actorId="hero" sheet={caster} /></QueryClientProvider>);
  const box = () => screen.queryByLabelText('Knock the creature out instead of killing it (melee only)');
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'spell-cast:arcane-hand');
  expect(box()).toBeInTheDocument();
  await userEvent.selectOptions(screen.getByLabelText('Spell option'), 'grasping-hand');
  expect(box()).toBeNull();
  await userEvent.selectOptions(screen.getByLabelText('Spell option'), 'hand-again-clenched-fist');
  expect(screen.queryByLabelText('Spell slot level')).toBeNull();
  await userEvent.click(box()!);
  vi.mocked(previewCharacterAction).mockResolvedValueOnce({ ...ready, available: false, reason: 'You have no hand here.' });
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  expect(previewCharacterAction).toHaveBeenLastCalledWith('hand', { actor_id: 'hero', kind: 'spell-cast', entry_id: 'arcane-hand:hand-again-clenched-fist+knock-out' });
});

// A Thief's Supreme Sneak adds the Stealth Attack choice; a Rogue without it has none.
it('offers Stealth Attack to a Thief with Supreme Sneak only', async () => {
  const thief = {
    ...sheet, scope: 'rogue-9-features-isolated-fixture',
    capabilities: ['cunning-strike', 'supreme-sneak'].map(id => ({ id, label: id, source_id: 's', playable: true })),
  } as unknown as CharacterSheetProjection;
  vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
    { id: 'dagger', campaign_id: 'c', name: 'Dagger', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'dagger' }, equipped: true, quantity: 1 },
  ]);
  const { unmount } = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="c" actorId="hero" sheet={thief} /></QueryClientProvider>);
  await screen.findByRole('option', { name: 'Dagger' });
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value);
  expect(values).toContain('martial-attack:dagger+cunning-stealth-attack');
  unmount();

  const plain = { ...thief, capabilities: [{ id: 'cunning-strike', label: 'cunning-strike', source_id: 's', playable: true }] } as unknown as CharacterSheetProjection;
  vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
    { id: 'dagger', campaign_id: 'c', name: 'Dagger', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'dagger' }, equipped: true, quantity: 1 },
  ]);
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="c" actorId="hero" sheet={plain} /></QueryClientProvider>);
  await screen.findByRole('option', { name: 'Dagger' });
  const without = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value);
  expect(without.some(value => value.includes('stealth-attack'))).toBe(false);
});

// Improved Cunning Strike offers pairs, Devious Strikes the three more effects,
// and a Ranger that can cast Shillelagh the Force choice on a Club.
it('offers Cunning Strike pairs, Devious Strikes effects and Shillelagh Force', async () => {
  const rogue = {
    ...sheet, scope: 'rogue-14-features-isolated-fixture',
    capabilities: ['cunning-strike', 'improved-cunning-strike', 'devious-strikes'].map(id => ({ id, label: id, source_id: 's', playable: true })),
  } as unknown as CharacterSheetProjection;
  vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
    { id: 'rapier', campaign_id: 'c', name: 'Rapier', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'rapier' }, equipped: true, quantity: 1 },
  ]);
  const { unmount } = render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="c" actorId="hero" sheet={rogue} /></QueryClientProvider>);
  await screen.findByRole('option', { name: 'Rapier' });
  const values = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value);
  expect(values).toEqual(expect.arrayContaining(['martial-attack:rapier+cunning-knock-out', 'martial-attack:rapier+cunning-daze+cunning-obscure', 'martial-attack:rapier+cunning-trip+cunning-poison']));
  expect(values.filter(value => value.split('+').length > 2 && value.startsWith('martial-attack:rapier')).length).toBe(15);
  unmount();

  const ranger = { ...sheet, scope: 'ranger-13-spell-cohort-isolated-fixture', capabilities: [], spellcasting: { ability: 'wisdom', modifier: { value: 3, derivation: [] }, spells: [{ id: 'shillelagh', label: 'Shillelagh', known: true, prepared: true, components: [], components_available: true, slot_levels: [], source_id: 's' }] } } as unknown as CharacterSheetProjection;
  vi.mocked(getCampaignCharacterInventory).mockResolvedValueOnce([
    { id: 'club', campaign_id: 'c', name: 'Club', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'club' }, equipped: true, quantity: 1 },
    { id: 'mace', campaign_id: 'c', name: 'Mace', description: '', rarity: 'common', item_type: 'weapon', properties: { srd521_id: 'mace' }, equipped: true, quantity: 1 },
  ]);
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="c" actorId="hero" sheet={ranger} /></QueryClientProvider>);
  await screen.findByRole('option', { name: 'Club' });
  const options = Array.from((screen.getByLabelText('Character action') as HTMLSelectElement).options).map(option => option.value);
  expect(options).toContain('martial-attack:club+shillelagh-force');
  expect(options).not.toContain('martial-attack:mace+shillelagh-force');
});

it('retries an origin roll without supplying a die or changing identity', async () => {
  const intent = { actor_id: 'hero', kind: 'choose-origin', entry_id: 'roll-language' };
  vi.mocked(previewCharacterAction).mockResolvedValue({ ...ready, intent });
  vi.mocked(confirmCharacterAction).mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ action_id: 'saved', turn_number: 1, narrative: 'Recorded check.', state_changes: [], resolution_events: [], combat_active: false });
  const origin = { ...sheet, scope: 'barbarian-1-creation-choices-isolated-fixture', creation_choices: [{ kind: 'choose-origin', entry_id: 'roll-language', label: 'Roll a language' }] } as unknown as CharacterSheetProjection;
  render(<QueryClientProvider client={new QueryClient()}><ActionPreviewPanel campaignId="origin-test" actorId="hero" sheet={origin} /></QueryClientProvider>);
  await userEvent.selectOptions(screen.getByLabelText('Character action'), 'choose-origin:roll-language');
  await userEvent.click(screen.getByRole('button', { name: 'Preview action' }));
  await userEvent.click(await screen.findByRole('button', { name: 'Confirm action' }));
  expect(await screen.findByRole('alert')).toHaveTextContent('ID is retained');
  const request = vi.mocked(confirmCharacterAction).mock.calls[0][1];
  expect(request.expected_revision).toBe(ready.expected_revision);
  expect(request.intent).toEqual(intent);
  await userEvent.click(screen.getByRole('button', { name: 'Retry same action' }));
  expect(await screen.findByText('Action saved.')).toBeVisible();
  expect(vi.mocked(confirmCharacterAction).mock.calls[1][1]).toEqual(request);
});
