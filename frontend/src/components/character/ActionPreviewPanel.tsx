import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { APIError } from '../../api/client';
import { confirmCharacterAction, readActionReceipt, publishConfirmedAction, type PreparedAction } from '../../api/actions';
import { CasterLevelChoices } from './CasterLevelChoices';
import { ClassLevelFields } from './ClassLevelFields';
import { MagicInitiatePicks } from './MagicInitiatePicks';
import { SkilledPicks } from './SkilledPicks';
import { BlessRecipients } from './BlessRecipients';
import { GuardianDesignation } from './GuardianDesignation';
import { SceneFormControl } from './SceneFormControl';
import { EvokerCast } from './EvokerCast';
import { SharePool } from './SharePool';
import { EncounterSummary } from '../combat/EncounterSummary';
import { ResolutionEventBadge } from '../narrative/NarrativeEntry';
import { concentrationName } from '../../lib/concentrationName';
import { bookGroup, casterEntries, classGroups, classLevel, formClasses, advancingFixture, className, completeLesson, initiateEntry, initiateReplace, isSkilledLesson, skilledLesson, skilledPicks, type InitiatePicks } from '../../lib/advancement';
import { emptyCoinEntry, formatCoinValue, offerLabel, readCoinEntry, tradeAction } from '../../lib/coins';
import { preparedActionKey } from '../../lib/preparedAction';
import { CoinFields } from './CoinFields';
import { formAttackName, formAttacks, hasNimbleEscape, isFormAttack } from './beastShape';
import { LoadFields } from './LoadFields';
import { openSlots } from '../../lib/spellSlots';
import { brutalStrikes, primalStrikes, strikeChoices } from '../../lib/strikeChoices';
import { currentLoad, isLoadAction, vesselStatus } from '../../lib/transports';
import { KnockOutChoice, knockOutOption } from './KnockOutChoice';
import { StrikeChoice } from './StrikeChoice';
import { CraftAssistantFields, CraftDayField } from './CraftFields';
import { craftOptionLabel, isCraftWork, projectProgress } from '../../lib/crafting';
import type { TurnResponse } from '../../api/types';
import { getCampaignCharacterInventory, getWishSpells, previewCharacterAction } from '../../api/characters';
import type { ActionIntent, ActionPreview, BookSpell, BookWorkKind, CharacterSheetProjection, ClassAction, Encounter, ItemResponse } from '../../api/types';
import { equipmentChange, isHandItem, itemSlug, weaponSlug } from './handItems';

// Matches srd521.LightColors; the server refuses any other color.
const lightColors = ['white', 'yellow', 'orange', 'red', 'green', 'blue', 'violet'];
const paceLabels = { slow: 'Slow pace', normal: 'Normal pace', fast: 'Fast pace' };
// These choose one of the preview's offered targets before confirming.
const isWhistle = (item: ItemResponse) => itemSlug(item.properties) === 'signal-whistle';
const isHealingPotion = (item: ItemResponse) => item.item_type === 'consumable' && (item.magic_item?.id === 'potion-of-healing' || item.properties.srd521_id === 'potion-of-healing');
const isDrink = (item: ItemResponse) => isHealingPotion(item) || item.magic_item?.id === 'potion-of-poison';
// Items an item action uses or attunes to.
const isMagicChoice = (item: ItemResponse) => Boolean(item.magic_item?.usable || item.magic_item?.needs_attunement) || isWhistle(item) || item.properties.srd521_id === 'spell-scroll';
const isScroll = (preview: ActionPreview) => preview.intent.kind === 'item-use' && preview.source_ids.includes('srd-5.2.1:content/items/spell-scroll');
// An Oil of Sharpness coats one of the weapons its preview offers.
const isCoating = (preview: ActionPreview) => preview.intent.kind === 'item-use' && preview.source_ids.includes('srd-5.2.1:content/items/oil-of-sharpness');
const needsTarget = (preview: ActionPreview) => !!preview.target_choice || isCoating(preview) || targetKinds.has(preview.intent.kind);
// A class action's place in the menu.
const classActionValue = (action: ClassAction) => [action.kind, action.entry_id ?? action.slot_level].filter(Boolean).join(':');
// Pact of the Chain: the familiar attacks in place of the character.
const familiarStrikes: Record<string, string> = {
  attack: 'Your familiar attacks with its Reaction (forgo one attack of the Attack action)',
  'attack-necrotic': 'Your familiar attacks with its Reaction for Necrotic damage (forgo one attack of the Attack action)',
  'attack-radiant': 'Your familiar attacks with its Reaction for Radiant damage (forgo one attack of the Attack action)',
};
const targetKinds = new Set(['first-aid', 'combat-lay-on-hands', 'consumable-use', 'spell-cast', 'martial-attack', 'combat-start', 'travel-hour', 'ally-aid', 'trade-sell', 'combat-unarmed-strike', 'bardic-inspiration', 'jump-dismiss', 'combat-familiar-attack']);
const unarmedChoices = [['damage', 'damage'], ['damage-reckless', 'damage with Reckless Attack'], ['grapple', 'Grapple'], ['shove-push', 'Shove 5 feet away'], ['shove-prone', 'Shove Prone']];
// A Monk's Unarmed Strike damage adds the Martial Arts die and, from level 6,
// Force. Martial Arts also offers Dexterity and the Bonus Action strike; a
// level 9 Barbarian adds Brutal Strike to a reckless attack.
const unarmedMenu = (capabilities: { id: string; playable: boolean }[], monkLevel = 0) => {
  const has = (id: string) => capabilities.some(c => c.playable && c.id === id);
  const base = [
    unarmedChoices[0],
    ...(has('martial-arts') ? [['martial-arts', 'Martial Arts damage']] : []),
    ...(has('empowered-strikes') ? [['damage-force', 'damage, Force (Empowered Strikes)'], ...(has('martial-arts') ? [['martial-arts-force', 'Martial Arts damage, Force (Empowered Strikes)']] : [])] : []),
    ...unarmedChoices.slice(1),
  ];
  const martialArts = has('martial-arts') ? base.filter(([id]) => id !== 'damage-reckless').flatMap(([id, label]) => [[`${id}+dex`, `${label}, using Dexterity`], [`${id}+bonus`, `${label} (Bonus Action)`], [`${id}+dex+bonus`, `${label}, using Dexterity (Bonus Action)`]]) : [];
  const brutal = brutalStrikes(capabilities).map(([options, label]) => [`damage${options.replace('+reckless', '-reckless')}`, `damage with ${label}`]);
  // The Monk's Focus choices add to an Unarmed Strike that makes an attack roll.
  const focus = [['damage', 'damage'], ...(has('martial-arts') ? [['martial-arts', 'Martial Arts damage'], ['martial-arts+dex', 'Martial Arts damage, using Dexterity']] : [])].flatMap(([id, label]) => [
    ...(has('flurry-of-blows') ? [[`${id}+flurry`, `${label}, Flurry of Blows (Bonus Action, 1 Focus Point, two strikes; three from Monk level 10)`]] : []),
    ...(has('stunning-strike') ? [[`${id}+stun`, `${label}, Stunning Strike on a hit (1 Focus Point)`]] : []),
    ...(has('flurry-of-blows') && has('stunning-strike') ? [[`${id}+flurry+stun`, `${label}, Flurry of Blows with Stunning Strike on the first hit`]] : []),
    ...(has('quivering-palm') ? [[`${id}+palm`, `${label}, Quivering Palm on a hit (4 Focus Points)`]] : []),
    // Open Hand Technique: one effect on each Flurry hit; a Flurry makes two strikes, or three from Monk level 10.
    ...(has('flurry-of-blows') && has('open-hand-technique') ? [['addle', 'Addle'], ['push', 'Push'], ['topple', 'Topple']].map(([effect, name]) => [`${id}+flurry${`+hand-${effect}`.repeat(monkLevel >= 10 ? 3 : 2)}`, `${label}, Flurry of Blows with ${name} on each hit (Open Hand Technique)`]) : []),
  ]);
  // Grappler's Punch and Grab: a hit also grapples, once per turn.
  const grab = has('feat-grappler') ? [['damage+grab', 'damage with Punch and Grab (Grappler)']] : [];
  return [...base, ...martialArts, ...brutal, ...focus, ...grab];
};
// The SRD Light weapons, and those whose mastery property is Nick.
const lightWeapons = ['club', 'dagger', 'handaxe', 'light-hammer', 'sickle', 'scimitar', 'shortsword', 'hand-crossbow'];
const nickWeapons = ['dagger', 'light-hammer', 'sickle', 'scimitar'];
// The SRD Versatile weapons (two-handed die), Finesse weapons other than the
// Dagger, which has its own panel, and Thrown weapons (ranged throw).
const versatileWeapons = ['battleaxe', 'longsword', 'quarterstaff', 'spear', 'trident', 'war-pick', 'warhammer'];
const finesseWeapons = ['dart', 'rapier', 'scimitar', 'shortsword', 'whip'];
const thrownWeapons = ['dagger', 'dart', 'handaxe', 'javelin', 'light-hammer', 'spear', 'trident'];
// The Cunning Strike effects the sheet's features allow, one or, with Improved
// Cunning Strike, two. Poison also needs a Poisoner's Kit and the Devious
// Strikes effects level 14; the server checks both.
const cunningLabels: Record<string, string> = { trip: 'Trip', withdraw: 'Withdraw', poison: 'Poison', daze: 'Daze', 'knock-out': 'Knock Out', obscure: 'Obscure', 'stealth-attack': 'Stealth Attack' };
const cunningChoices = (has: (id: string, playable?: boolean) => boolean) => {
  if (!has('cunning-strike')) return [];
  const effects = ['trip', 'withdraw', 'poison', ...(has('devious-strikes') ? ['daze', 'knock-out', 'obscure'] : []), ...(has('supreme-sneak', false) ? ['stealth-attack'] : [])];
  const pairs = has('improved-cunning-strike') ? effects.flatMap((a, i) => effects.slice(i + 1).map(b => [a, b])) : [];
  return [...effects.map(a => [a]), ...pairs].map(chosen => [chosen.map(effect => `+cunning-${effect}`).join(''), `, Cunning Strike (${chosen.map(effect => cunningLabels[effect]).join(' and ')})`]);
};
// The choices a weapon attack offers, as entry suffixes: declining a Weapon
// Mastery property, Divine Strike's damage type, Cunning Strike effects,
// Force damage from a Shillelagh the sheet can cast, Radiant damage from a live
// Sacred Weapon, a Finesse weapon's ability, a
// Versatile weapon in two hands, a Thrown weapon thrown and, with a Light weapon,
// the Light property's extra attack (with Nick, part of the Attack action), and a
// Scimitar of Speed's Bonus Action attack.
// The server checks each.
const weaponChoices = (capabilities: { id: string; playable: boolean }[], weapon = '', shillelagh = false, magic = '', sacred = false) => {
  const has = (id: string, playable = true) => capabilities.some(c => c.id === id && (c.playable || !playable));
  return [
    ['', ''],
    ...(has('weapon-mastery', false) ? [['+no-mastery', ', declining its mastery property']] : []),
    ...(has('divine-strike') ? [['+divine-radiant', ', Divine Strike (Radiant)'], ['+divine-necrotic', ', Divine Strike (Necrotic)']] : []),
    ...cunningChoices(has),
    ...(['club', 'quarterstaff'].includes(weapon) && shillelagh ? [['+shillelagh-force', ', Force damage (live Shillelagh)']] : []),
    ...(finesseWeapons.includes(weapon) ? [['+finesse-strength', ', using Strength'], ['+finesse-dexterity', ', using Dexterity']] : []),
    ...(versatileWeapons.includes(weapon) ? [['+two-hands', ', held in two hands (its two-handed die)']] : []),
    ...(thrownWeapons.includes(weapon) ? [['+throw', ', thrown at its Thrown range']] : []),
    ...(lightWeapons.includes(weapon) ? [['+light', ', the Light extra attack (Bonus Action)']] : []),
    ...(nickWeapons.includes(weapon) && has('weapon-mastery', false) ? [['+nick', ', the Light extra attack with Nick (part of the Attack action)']] : []),
    ...(sacred ? [['+sacred-radiant', ', Radiant damage (live Sacred Weapon)']] : []),
    ...(magic === 'scimitar-of-speed' ? [['+speed', ', with your Bonus Action']] : []),
  ];
};
// The attacks that may knock a creature out instead of killing it: weapon
// attacks, a damaging Unarmed Strike, a Wild Shape form's attack, a Reaction
// attack and the spells that attack in melee. A Flame Blade attacks only when
// it strikes again, and an Arcane Hand only as a Clenched Fist. The server
// refuses a ranged attack.
const mayKnockOut = (selection: string, spellOption?: string) => /^(martial-attack:|combat-react:|combat-wild-shape:form-attack:|combat-unarmed-strike:(damage|martial-arts)|spell-cast:(arcane-sword|chill-touch|shocking-grasp|vampiric-touch)$)/.test(selection) || (selection === 'spell-cast:flame-blade' && spellOption === 'repeat') || (selection === 'spell-cast:arcane-hand' && /^(hand-again-)?clenched-fist$/.test(spellOption ?? ''));
const selfRestorationChoices = ['charmed', 'frightened', 'poisoned'];
// The one-time starting equipment and subclass choices a sheet still offers.
const creationChoiceLabels: Record<string, string> = { 'choose-origin': 'Confirm origin choice', 'starting-equipment': 'Confirm starting equipment', 'choose-subclass': 'Confirm subclass', 'choose-blessed-strikes': 'Confirm Blessed Strikes', 'choose-elemental-fury': 'Confirm Elemental Fury', 'select-feat': 'Confirm feat', 'warlock-choice': 'Confirm Warlock choice', 'paladin-style-choice': 'Confirm Paladin Fighting Style', 'ranger-style-choice': 'Confirm Ranger Fighting Style', 'rogue-expertise-choice': 'Confirm Expertise', 'paladin-spell-choice': 'Confirm Paladin spells', 'ranger-choice': 'Confirm Ranger choice', 'species-action': 'Confirm species trait' };
// The Simple and Martial Melee weapons Pact of the Blade may conjure; the server validates the choice.
const pactWeapons: [string, string][] = [['club', 'Club'], ['dagger', 'Dagger'], ['greatclub', 'Greatclub'], ['handaxe', 'Handaxe'], ['javelin', 'Javelin'], ['light-hammer', 'Light Hammer'], ['mace', 'Mace'], ['quarterstaff', 'Quarterstaff'], ['sickle', 'Sickle'], ['spear', 'Spear'], ['battleaxe', 'Battleaxe'], ['flail', 'Flail'], ['glaive', 'Glaive'], ['greataxe', 'Greataxe'], ['greatsword', 'Greatsword'], ['halberd', 'Halberd'], ['lance', 'Lance'], ['longsword', 'Longsword'], ['maul', 'Maul'], ['morningstar', 'Morningstar'], ['pike', 'Pike'], ['rapier', 'Rapier'], ['scimitar', 'Scimitar'], ['shortsword', 'Shortsword'], ['trident', 'Trident'], ['war-pick', 'War Pick'], ['warhammer', 'Warhammer']];
const isCreationChoice = (kind: string) => Object.hasOwn(creationChoiceLabels, kind);
const isCounterspell = (kind: string) => kind === 'counterspell-react' || kind === 'counterspell-decline';
const isBless = (intent: ActionPreview['intent']) => intent.kind === 'spell-cast' && intent.entry_id === 'bless';
const isGuardians = (intent: ActionPreview['intent']) => intent.kind === 'spell-cast' && intent.entry_id === 'spirit-guardians';
// These actions choose several creatures with checkboxes instead of one target.
const choosesSeveral = (preview: ActionPreview) => isBless(preview.intent) || isGuardians(preview.intent) || !!preview.max_targets;
const targetLabels: Record<string, string> = { 'use-gear': 'Target', 'warlock-book': 'Who writes its name', 'trade-sell': 'Item to sell', 'ally-aid': 'Helping ally', 'travel-hour': 'Destination', 'consumable-use': 'Potion target', 'jump-dismiss': 'Jump cast', 'spell-cast': 'Spell target', 'combat-lay-on-hands': 'Creature to touch', 'first-aid': 'Creature to wake', 'bardic-inspiration': 'Creature to inspire', 'combat-channel-divinity': 'Creature to channel at', 'combat-dash': 'Willing creature to take along (optional)', 'combat-approach': 'Foe to step toward (optional)', 'combat-retreat': 'Foe to step away from (optional)', 'item-use': 'Creature to give it to', 'combat-help': 'Enemy to distract', 'combat-gaze': 'Companion to touch', 'combat-order-familiar': 'Foe it goes to (optional)' };
const targetLabel = (preview: ActionPreview) => isCoating(preview) ? 'Weapon to coat' : isLight(preview.intent) ? 'Lit object' : targetLabels[preview.intent.kind] ?? 'Attack target';
// The caster's own space among a preview's origins.
const ownSpace = '00000000-0000-0000-0000-000000000000';
const noTarget: Record<string, string> = { 'warlock-book': 'Choose who writes', 'trade-sell': 'Choose an item', 'ally-aid': 'Choose an ally', 'travel-hour': 'Choose a destination', 'combat-dash': 'Nobody', 'combat-approach': 'The foe you face', 'combat-retreat': 'The foe you face', 'combat-order-familiar': 'Whichever it can get to' };
// The coin actions, with the label each confirmation is published under.
const goliathActions: Record<string, string> = { 'combat-giant-boon': 'Giant Ancestry benefit', 'combat-clouds-jaunt': "Cloud's Jaunt", 'combat-stones-endurance': "Stone's Endurance", 'combat-storms-thunder': "Storm's Thunder", 'combat-large-form': 'Large Form' };
const coinActions: Record<string, string> = { 'coin-payment': 'Confirm coin payment', 'trade-buy': 'Confirm purchase', 'trade-sell': 'Confirm sale', 'lifestyle-choose': 'Confirm lifestyle expense', 'provision-buy': 'Confirm food, drink or lodging', 'ship-repair': 'Confirm ship repair', 'craft-start': 'Confirm crafting project', 'spellbook-copy': 'Confirm copying the spell' };
const bookWorkLabels: Record<BookWorkKind, string> = { new: 'Write a new spellbook in', backup: 'Copy your spellbook into', add: 'Copy more of your spells into', write: 'Write the spells missing from', found: 'Copy spells into your spellbook from', use: 'Make this your spellbook' };
const isCoinAction = (kind: string) => Object.hasOwn(coinActions, kind);
// These show the server's own options in place of roll and cost text.
const statesOwnCosts = (kind: string) => isCreationChoice(kind) || isCoinAction(kind) || isLoadAction(kind) || isCraftWork(kind);
const craftDayPattern = /^[1-9]\d{0,5}$/;
// These name a whole number: of purchases, or of Hit Points to repair.
const quantityPatterns: Record<string, RegExp> = { 'provision-buy': /^([1-9]\d?|100)$/, 'ship-repair': /^([1-9]\d?|[1-4]\d\d|500)$/ };
const startSelection = (preview: ActionPreview) => [preview.intent.kind, preview.intent.entry_id].filter(Boolean).join(':');
const isLight = (intent: ActionPreview['intent']) => intent.kind.startsWith('light-') || !!intent.entry_id?.startsWith('light:');

const fightingStyles = [
  ['archery', 'Archery'], ['defense', 'Defense'],
  ['great-weapon-fighting', 'Great Weapon Fighting'], ['two-weapon-fighting', 'Two-Weapon Fighting'],
] as const;

export function ActionPreviewPanel({ campaignId, actorId, sheet, initialSelection = '', initialPreview, reaction }: {
  readonly campaignId: string;
  readonly actorId: string;
  readonly sheet: CharacterSheetProjection;
  readonly initialSelection?: string;
  readonly initialPreview?: ActionPreview;
  readonly reaction?: Encounter['reaction'];
}) {
  const client = useQueryClient();
  const inventory = useQuery({ queryKey: ['campaign', campaignId, 'inventory'], queryFn: () => getCampaignCharacterInventory(campaignId) });
  // Every creature of a staged fight joins it, so any of them can be the first target.
  const [target, setTarget] = useState(() => initialPreview?.intent.kind === 'combat-start' ? initialPreview.targets.find(option => !option.unavailable_reason)?.id ?? '' : '');
  const [slotLevel, setSlotLevel] = useState('1');
  const [lightColor, setLightColor] = useState('white');
  const [spellChoice, setSpellChoice] = useState('');
  const [wished, setWished] = useState('');
  const [coinEntry, setCoinEntry] = useState(emptyCoinEntry);
  const [quantity, setQuantity] = useState('1');
  const [load, setLoad] = useState(() => currentLoad(sheet.transports, initialSelection.split(':')[1] ?? ''));
  const [helpers, setHelpers] = useState<string[]>([]);
  // A Wizard's spell changes as a Long Rest finishes: the new prepared list (null keeps it) and one cantrip swap.
  const [bookSpells, setBookSpells] = useState<string[]>([]);
  const [restSpells, setRestSpells] = useState<string[] | null>(null);
  const [cantripDrop, setCantripDrop] = useState('');
  const [cantripAdd, setCantripAdd] = useState('');
  const [masteryDrop, setMasteryDrop] = useState('');
  const [masteryAdd, setMasteryAdd] = useState('');
  // A Druid's choices as a Long Rest finishes: one known Wild Shape form replaced and the Circle of the Land's current land.
  const [formDrop, setFormDrop] = useState('');
  const [formAdd, setFormAdd] = useState('');
  const [land, setLand] = useState('');
  // Memorize Spell: one prepared spell replaced by one other spell of the book as a Short Rest finishes.
  const [memorizeOld, setMemorizeOld] = useState('');
  const [memorizeNew, setMemorizeNew] = useState('');
  // A Ranger's replacement spell; the action names the spell it replaces.
  const [swapNew, setSwapNew] = useState('');
  // Fiendish Resilience: one damage type other than Force, chosen as a Short or Long Rest finishes.
  const [resilience, setResilience] = useState('');
  const [lineageCantrip, setLineageCantrip] = useState('');
  const [lesson, setLesson] = useState(skilledLesson);
  const [initiatePicks, setInitiatePicks] = useState<InitiatePicks>({});
  // Null means the campaign clock's current day; a cleared box stays empty.
  const [craftDay, setCraftDay] = useState<string | null>(null);
  const storageKey = preparedActionKey(campaignId, actorId);
  const [pending, setPending] = useState<PreparedAction | null>(() => {
    try { return JSON.parse(sessionStorage.getItem(storageKey) ?? 'null') as PreparedAction | null; } catch { return null; }
  });
  const requestRef = useRef(pending);
  const restoredActionId = useRef(pending?.action_id);
  const [completed, setCompleted] = useState<TurnResponse | null>(null);
  const [selection, setSelection] = useState(initialPreview?.intent.skill ? `skill:${initialPreview.intent.skill}` : initialPreview?.intent.ability ? `${initialPreview.intent.kind}:${initialPreview.intent.ability}` : initialPreview && (initialPreview.intent.kind === 'combat-start' || isCoinAction(initialPreview.intent.kind)) ? startSelection(initialPreview) : initialSelection);
  const [providedPreview, setProvidedPreview] = useState(initialPreview);
  // A preview can be the only source of a reaction entry, and choosing it discards that preview.
  const [chosenReaction, setChosenReaction] = useState<NonNullable<Encounter['reaction']>['pending']>();
  const preview = useMutation({ mutationFn: (request: () => ReturnType<typeof previewCharacterAction>) => request() });
  const finish = (result: TurnResponse) => {
    setCompleted(result);
    setPending(null);
    // The preview describes the state before this action: drop it, with any
    // reaction only it offered.
    preview.reset();
    setProvidedPreview(undefined);
    setTarget('');
    setChosenReaction(undefined);
    setCoinEntry(emptyCoinEntry());
    setHelpers([]);
    setRestSpells(null); setBookSpells([]); setCantripDrop(''); setCantripAdd(''); setMasteryDrop(''); setMasteryAdd(''); setMemorizeOld(''); setMemorizeNew(''); setSwapNew(''); setResilience(''); setLineageCantrip('');
    setCraftDay(null);

    try { sessionStorage.removeItem(storageKey); } catch { /* Storage is optional. */ }
    publishConfirmedAction(campaignId, result, isCreationChoice(requestRef.current?.intent.kind ?? '') ? creationChoiceLabels[requestRef.current!.intent.kind] : requestRef.current?.intent.kind === 'countercharm' ? 'Confirm Countercharm' : isCoinAction(requestRef.current?.intent.kind ?? '') ? coinActions[requestRef.current!.intent.kind] : isLoadAction(requestRef.current?.intent.kind ?? '') ? 'Confirm load or hitch' : isCraftWork(requestRef.current?.intent.kind ?? '') ? 'Confirm workday' : requestRef.current?.intent.kind.startsWith('equipment-') ? 'Confirm equipment change' : requestRef.current?.intent.kind === 'action-surge' ? 'Confirm Action Surge' : requestRef.current?.intent.kind === 'first-aid' ? 'Confirm First aid' : requestRef.current?.intent.kind === 'combat-rage' ? 'Confirm Rage' : requestRef.current?.intent.kind === 'combat-second-wind' ? 'Confirm Second Wind' : requestRef.current?.intent.kind === 'combat-lay-on-hands' ? 'Confirm Lay On Hands' : requestRef.current?.intent.kind === 'combat-innate-sorcery' ? 'Confirm Innate Sorcery' : requestRef.current?.intent.kind === 'combat-dragon-wings' ? 'Confirm Dragon Wings' : requestRef.current?.intent.kind === 'combat-breath-weapon' ? 'Confirm Breath Weapon' : requestRef.current?.intent.kind === 'combat-draconic-flight' ? 'Confirm Draconic Flight' : requestRef.current?.intent.kind === 'combat-wild-shape' ? requestRef.current.intent.entry_id?.startsWith('form-attack:') ? 'Confirm attack' : 'Confirm Wild Shape' : requestRef.current?.intent.kind === 'ranger-tireless' ? 'Confirm Tireless' : requestRef.current?.intent.kind === 'combat-natures-veil' ? 'Confirm Nature\'s Veil' : requestRef.current?.intent.kind === 'combat-hunters-defense' ? 'Confirm Superior Hunter\'s Defense' : requestRef.current?.intent.kind === 'bardic-inspiration' ? 'Confirm Bardic Inspiration' : requestRef.current?.intent.kind === 'font-of-inspiration' ? 'Confirm Font of Inspiration' : requestRef.current?.intent.kind.startsWith('wild-resurgence-') ? 'Confirm Wild Resurgence' : requestRef.current?.intent.kind === 'nature-magician' ? 'Confirm Nature Magician' : requestRef.current?.intent.kind === 'magical-cunning' ? 'Confirm Magical Cunning' : requestRef.current?.intent.kind === 'pact-of-the-blade' ? 'Confirm Pact of the Blade' : requestRef.current?.intent.kind === 'warlock-book' ? 'Confirm Gift of the Protectors' : requestRef.current?.intent.kind.startsWith('flexible-casting-') ? 'Confirm Flexible Casting' : requestRef.current?.intent.kind === 'advance-level' ? `Confirm ${className(sheet.scope)} advancement` : requestRef.current && isLight(requestRef.current.intent) ? 'Confirm Light' : requestRef.current?.intent.kind === 'fall-resolve' ? 'Confirm Fall' : requestRef.current?.intent.kind === 'save-damage-resolve' ? 'Confirm Saving throw against damage' : requestRef.current?.intent.kind === 'door-open' ? 'Confirm Open door' : requestRef.current?.intent.kind === 'travel-hour' ? 'Confirm Travel' : requestRef.current?.intent.kind === 'combat-stand' ? 'Confirm Stand up' : requestRef.current?.intent.kind === 'combat-escape' ? 'Confirm Escape' : requestRef.current?.intent.kind === 'combat-unarmed-strike' ? 'Confirm Unarmed Strike' : requestRef.current?.intent.kind === 'combat-deflect' ? 'Confirm Deflect Attacks' : requestRef.current?.intent.kind === 'combat-uncanny-dodge' ? 'Confirm Uncanny Dodge' : requestRef.current?.intent.kind === 'combat-steady-aim' ? 'Confirm Steady Aim' : goliathActions[requestRef.current?.intent.kind ?? ''] ? `Confirm ${goliathActions[requestRef.current!.intent.kind]}` : requestRef.current?.intent.kind === 'combat-command-undead' ? `Confirm ${requestRef.current!.intent.entry_id?.startsWith('create-undead') ? 'Create Undead' : requestRef.current!.intent.entry_id?.startsWith('animate-objects') ? 'Animate Objects' : requestRef.current!.intent.entry_id?.startsWith('finger-of-death') ? 'Finger of Death' : requestRef.current!.intent.entry_id?.startsWith('true-polymorph') ? 'True Polymorph' : requestRef.current!.intent.entry_id?.startsWith('planar-binding') ? 'Planar Binding' : requestRef.current!.intent.entry_id?.startsWith('simulacrum') ? 'Simulacrum' : 'Animate Dead'} command` : requestRef.current?.intent.kind === 'combat-command-familiar' || requestRef.current?.intent.kind === 'combat-order-familiar' ? 'Confirm familiar command' : requestRef.current?.intent.kind === 'combat-help' ? 'Confirm Help' : requestRef.current?.intent.kind === 'combat-gaze' ? 'Confirm Gaze of Two Minds' : requestRef.current?.intent.kind === 'combat-familiar-attack' ? 'Confirm familiar attack' : requestRef.current?.intent.kind === 'combat-familiar-ward' ? 'Confirm Resistance for your familiar' : requestRef.current?.intent.kind === 'combat-cutting-words' ? 'Confirm Cutting Words' : requestRef.current?.intent.kind === 'heroic-inspiration' ? 'Confirm Heroic Inspiration' : requestRef.current?.intent.kind === 'temp-hp-choice' ? 'Confirm Temporary Hit Points' : requestRef.current?.intent.kind === 'failed-save-choice' ? 'Confirm failed saving throw choice' : requestRef.current?.intent.kind === 'combat-damage-choice' ? 'Confirm Savage Attacker choice' : requestRef.current?.intent.kind === 'combat-roll-choice' ? 'Confirm failed roll choice' : requestRef.current?.intent.kind === 'combat-alert-swap' ? 'Confirm Alert Initiative choice' : requestRef.current?.intent.kind === 'death-save' ? 'Confirm Death Saving Throw' : requestRef.current && isCounterspell(requestRef.current.intent.kind) ? 'Confirm Counterspell decision' : requestRef.current?.intent.kind === 'ally-aid' ? 'Confirm ally aid' : requestRef.current?.intent.kind === 'spell-cast' ? `Confirm ${concentrationName({ spell: requestRef.current.intent.entry_id ?? '' })}` : requestRef.current?.intent.kind === 'detect-magic-study' ? 'Confirm Detect Magic study' : requestRef.current?.intent.kind === 'consumable-use' ? 'Confirm Potion of Healing' : requestRef.current?.intent.kind.startsWith('item-') ? 'Confirm item action' : requestRef.current?.intent.kind === 'combat-react' ? (reaction?.pending?.damaged ? 'Confirm Retaliation' : 'Confirm opportunity attack') : requestRef.current?.intent.kind === 'combat-hellish-rebuke' ? 'Confirm Hellish Rebuke' : requestRef.current?.intent.kind === 'combat-shield' ? 'Confirm Shield' : requestRef.current?.intent.kind === 'combat-counterspell' ? 'Confirm Counterspell' : requestRef.current?.intent.kind === 'combat-decline-reaction' ? 'Decline reaction' : requestRef.current?.intent.kind === 'martial-attack' ? `Confirm ${inventory.data?.find(item => item.id === requestRef.current?.intent.entry_id?.split('+')[0])?.name ?? 'weapon'} attack` : `Confirm ${requestRef.current?.intent.skill ?? requestRef.current?.intent.ability ?? 'character'} check`);
    requestRef.current = null;
    void client.invalidateQueries({ queryKey: ['campaign', campaignId] });
  };
  useEffect(() => {
    if (!pending || pending.action_id !== restoredActionId.current) return;
    let active = true;
    void readActionReceipt(campaignId, pending.action_id).then(receipt => {
      if (active && receipt?.result) finish(receipt.result);
    }).catch(() => { /* The same action ID remains available for retry. */ });
    return () => { active = false; };
    // Reconcile requests restored on mount, never a live confirmation: its
    // receipt can exist before a lost response, while its retry ID is still needed.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [campaignId, pending?.action_id]);
  const confirmation = useMutation({
    mutationFn: (request: PreparedAction) => confirmCharacterAction(campaignId, request),
    onSuccess: finish,
    onError: error => {
      if (error instanceof APIError && error.status === 409 && error.message.includes('refresh')) {
        setPending(null); requestRef.current = null;
        try { sessionStorage.removeItem(storageKey); } catch { /* Storage is optional. */ }
        preview.reset();
        setProvidedPreview(undefined);
        setChosenReaction(undefined);
      }
    },
  });
  const selectRef = useRef<HTMLSelectElement>(null);
  // The isolated Barbarian and Monk start encounters without a weapon and have no Fighter entries.
  const isFeatureFixture = sheet.scope.endsWith('-features-isolated-fixture');
  const advancing = advancingFixture(sheet);
  const [casterPicks, setCasterPicks] = useState<Record<string, string[]>>({});
  // A level in a class of the player's choice.
  const classOptions = formClasses(sheet);
  const [levelClass, setLevelClass] = useState('');
  const classOption = selection.startsWith('advance-class:') ? classOptions.find(option => option.class === levelClass) : undefined;
  const casterGroups = classOption ? classGroups(classOption, casterPicks, sheet) : !selection.startsWith('advance-level:') ? []
    : advancing?.label === 'Wizard' ? (sheet.wizard_level_choices ?? []).map(group => bookGroup(group, casterPicks, sheet))
    : advancing?.label === 'Sorcerer' ? sheet.sorcerer_level_choices ?? []
    : advancing?.label === 'Cleric' ? sheet.cleric_level_choices ?? []
    : advancing?.label === 'Warlock' ? sheet.warlock_level_choices ?? []
    : advancing?.label === 'Druid' ? sheet.druid_level_choices ?? []
    : advancing?.label === 'Ranger' ? sheet.ranger_level_choices ?? []
    : advancing?.label === 'Barbarian' ? sheet.barbarian_level_choices ?? []
    : advancing?.label === 'Bard' ? sheet.bard_level_choices ?? [] : [];
  const casterChoices = casterEntries(casterGroups, casterPicks);
  const choosingSkilledFeat = /^select-feat:[^/]+\/skilled$/.test(selection);
  // Magic Initiate and a change of one of its spells: the picks complete the entry.
  const initiateName = /^select-feat:([^/]+\/magic-initiate)$/.exec(selection)?.[1];
  const initiateChanges = sheet.feat_grants?.filter(grant => grant.feat).flatMap(grant => grant.initiate_spells ?? []) ?? [];
  const initiateOffers = initiateName === initiateReplace ? initiateChanges : sheet.feat_grants?.find(grant => grant.grant === initiateName?.split('/')[0])?.initiate_spells ?? [];
  const initiateChoice = initiateName ? initiateEntry(initiateName, initiateOffers, initiatePicks) : null;
  const choosingLesson = choosingSkilledFeat || selection.startsWith('warlock-choice:invocation/') && isSkilledLesson(selection.slice('warlock-choice:invocation/'.length));
  const [style, setStyle] = useState('keep');
  const [burst, setBurst] = useState(false);
  const [knockOut, setKnockOut] = useState(false);
  const [strike, setStrike] = useState('');
  // Evoker options ticked since the preview they belong to.
  const [evokerDraft, setEvokerDraft] = useState<{ from: string; entry: string } | null>(null);
  // The shares of Preserve Life written since the preview they belong to.
  const [shareDraft, setShareDraft] = useState<{ from: string; entry: string } | null>(null);
  const [additional, setAdditional] = useState('');
  // The first Fighter record has Defense without listing it as a feat.
  const hasStyle = (id: string) => sheet.capabilities.some(c => c.id === `feat-${id}`) || id === 'defense' && sheet.scope.endsWith('-defense-fixture');
  const fighter = advancing?.label === 'Fighter' && fightingStyles.some(([id]) => hasStyle(id));
  const availableStyles = fightingStyles.filter(([id]) => !hasStyle(id));
  const choosingStyle = fighter && selection.startsWith('advance-level:');
  const levelChoice = advancing?.level === 2 ? 'Fighter subclass' : advancing?.level === 6 ? 'Additional Fighting Style' :
    sheet.fighter_mastery_options?.length ? 'New Weapon Mastery' : '';
  const needsAdditional = choosingStyle && !!levelChoice;
  const hitDice = sheet.resources.find(r => r.id === 'hit-dice')?.current ?? 0;
  // Hit Dice of another size, from another class.
  const otherDice = sheet.resources.filter(r => /^hit-dice-d\d+$/.test(r.id) && r.current > 0);
  const [otherSpent, setOtherSpent] = useState<Record<string, number>>({});
  const withOtherDice = (chosen: string) => {
    const spent = otherDice.filter(r => otherSpent[r.id]).map(r => `${r.id}-${Math.min(otherSpent[r.id], r.current)}`);
    const [kind, entry = ''] = chosen.split(':');
    return kind !== 'rest-short' || !spent.length ? chosen : `${kind}:${(entry.startsWith('restore-') ? [...spent, entry] : [entry, ...spent]).filter(Boolean).join('+')}`;
  };
  // Sorcerous Restoration regains expended points, up to half the Sorcerer level, once until a Long Rest.
  const sorceryPoints = sheet.resources.find(r => r.id === 'sorcery-points');
  const restorationLeft = sheet.resources.find(r => r.id === 'sorcerous-restoration')?.current ?? 0;
  const restorationMax = Math.min(sorceryPoints ? sorceryPoints.maximum - sorceryPoints.current : 0, Math.floor((sheet.classes?.length ? classLevel(sheet, 'sorcerer') : sheet.resources.find(r => r.id === 'hit-dice')?.maximum ?? 0) / 2));
  const restorationPoints = restorationLeft > 0 ? Array.from({ length: restorationMax }, (_, i) => i + 1) : [];
  const hasCapability = (id: string) => sheet.capabilities.some(c => c.id === id && c.playable);
  // A Goliath has one Giant Ancestry benefit; three of them follow a hit.
  const giantBoon = Object.entries({ 'fires-burn': "Fire's Burn", 'frosts-chill': "Frost's Chill", 'hills-tumble': "Hill's Tumble" }).find(([id]) => hasCapability(id));
  const stonesEndurance = hasCapability('stones-endurance') && <option value="combat-stones-endurance">Stone&apos;s Endurance: lower the damage by 1d12 plus Constitution (reaction)</option>;
  const weapons = inventory.data?.filter(item => item.item_type === 'weapon' && isHandItem(item)) ?? [];
  const equippedWeapons = weapons.filter(item => item.equipped);
  const canShillelagh = !!sheet.spellcasting?.spells.some(spell => spell.id === 'shillelagh');
  // The class features that an attack can carry. A Beast form's attack takes only Primal Strike.
  const strikesFor = (value: string) => value.startsWith('martial-attack:') ? strikeChoices(sheet.capabilities) : value.startsWith('combat-wild-shape:form-attack:') ? primalStrikes(sheet.capabilities) : [];
  const attackOptions = (item: ItemResponse) => weaponChoices(sheet.capabilities, weaponSlug(item.properties), canShillelagh, item.magic_item?.id, !!item.properties.srd521_sacred_weapon).map(([suffix, label]) => <option key={item.id + suffix} value={`martial-attack:${item.id}${suffix}`}>{item.name}{label}</option>);
  // The slot levels that have a slot left, for a Reaction spell.
  const rebukeSlots = openSlots(sheet);
  // Detect Magic's Magic Initiate free use has no slot level to choose.
  // A spell cast from an item names both: "fireball@<item ID>". The item sets its level; a charged one can have several.
  // An own spell of level 1 or higher can go into an item that stores spells.
  const [store, setStore] = useState({ selection: '', item: '' });
  const intoItem = store.selection === selection ? store.item : '';
  // A Thief can use an item that takes the Magic action with a Bonus Action.
  const [quick, setQuick] = useState('');
  const fastHands = (value: string) => hasCapability('fast-hands') && /^spell-cast:[^@]+@[^@]+$/.test(value);
  const roomIn = (id: string) => (inventory.data ?? []).find(item => item.id === id)?.magic_item?.stores?.room ?? 0;
  const storesFor = (name: string) => {
    const lowest = Math.min(...sheet.spellcasting?.spells.find(spell => spell.id === name)?.slot_levels ?? []);
    return (inventory.data ?? []).filter(item => item.quantity === 1 && !!item.magic_item?.stores && roomIn(item.id) >= lowest);
  };
  const itemSpells = (inventory.data ?? []).filter(item => item.quantity > 0).flatMap(item => (item.spells ?? []).map(spell => ({ ...spell, id: `${spell.id}@${item.id}`, label: `${spell.label} from ${item.name}`, level: spell.slot_levels[0] ?? 0, slot_levels: spell.slot_levels.length > 1 ? spell.slot_levels : [] })));
  // A Wish, the character's own or an item's, duplicates another spell or has a use of its own.
  const wish = /^spell-cast:wish(?:@(.+))?$/.exec(selection);
  const wishes = useQuery({ queryKey: ['campaign', campaignId, 'wish-spells', actorId, wish?.[1] ?? ''], queryFn: () => getWishSpells(campaignId, actorId, wish?.[1]), enabled: !!wish });
  const wishSpells = (wish && wishes.data ? wishes.data.spells : []).map(spell => ({ ...spell, id: `${spell.id}@${wishes.data?.item_id}`, slot_levels: [] }));
  const duplicate = wishSpells.find(spell => spell.id === wished)?.id;
  const costName = (resource: string) => {
    const [, charges, id] = /^item(-charge)?:(.+)$/.exec(resource) ?? [];
    return id ? `${inventory.data?.find(item => item.id === id)?.name ?? 'item'}${charges ? ' charges' : ''}` : resource;
  };
  const reactionScrolls = (kind: string, spell: string, label: string) => (inventory.data ?? []).filter(item => item.quantity > 0 && item.spells?.some(entry => entry.id === spell)).map(item => <option key={item.id} value={`${kind}:scroll@${item.id}`}>{label} from {item.name} (reaction)</option>);
  const copyable = (inventory.data ?? []).filter(item => item.quantity > 0 && item.spellbook_copy);
  const books = (inventory.data ?? []).filter(item => item.quantity > 0 && (item.wizard_book?.work || item.wizard_book?.use));
  // A caster of a raising spell or of Animate Objects, or a character whose creatures obey it, commands them.
  const raisesUndead = (id: string) => !!spellEntry(id) || sheet.capabilities.some(c => c.id === `undead:${id}`);
  const spellEntry = (id?: string) => sheet.spellcasting?.spells.find(spell => spell.id === id) ?? itemSpells.find(spell => spell.id === id) ?? wishSpells.find(spell => spell.id === id);
  // A spell with options names the chosen one in its entry; a required choice
  // defaults to the first. A slotless option spends no slot.
  const chosenOption = (id?: string) => {
    const spell = spellEntry(id);
    return spell?.choices?.find(option => option.id === spellChoice) ?? (spell?.choice_required ? spell.choices?.[0] : undefined);
  };
  const slotLevels = (id?: string) => intoItem ? (spellEntry(id)?.slot_levels ?? []).filter(level => level <= roomIn(intoItem)) : chosenOption(id)?.slotless ? [] : spellEntry(id)?.slot_levels ?? [];
  // A spell may not offer the level last chosen, such as a level 2 only spell.
  const slotFor = (id?: string) => slotLevels(id).includes(Number(slotLevel)) ? slotLevel : String(slotLevels(id)[0] ?? slotLevel);
  // Built each render and passed to mutate at click time: a mutationFn closure is
  // refreshed only after commit, so a click right after typing could send the
  // previous coins, day or load.
  const knownForms = sheet.capabilities.filter(c => c.id.startsWith('wild-shape-form:')).map(c => ({ id: c.id.slice('wild-shape-form:'.length), label: c.label.split(': ').at(-1)! }));
  const circleLand = sheet.capabilities.some(c => c.id === 'circle-of-the-land');
  const druidRest = knownForms.length > 0 || circleLand;
  const resilienceRest = sheet.capabilities.some(c => c.id === 'fiendish-resilience');
  const withResilience = (entry: string) => resilience ? `${entry}+resilience=${resilience}` : entry;
  // An Elf's Trance finishes a Long Rest in four hours.
  const trance = hasCapability('trance');
  const restEntry = (base: string) => {
    const prepared = sheet.spellbook?.prepared ?? [];
    const changed = !!restSpells?.length && [...restSpells].sort().join() !== [...prepared].sort().join();
    return `${base}${changed ? `+prepare=${restSpells.join(',')}` : ''}${cantripDrop && cantripAdd ? `+cantrip=${cantripDrop}>${cantripAdd}` : ''}${masteryDrop && masteryAdd ? `+mastery=${masteryDrop}>${masteryAdd}` : ''}${formDrop && formAdd ? `+form=${formDrop}>${formAdd}` : ''}${land ? `+land=${land}` : ''}`;
  };
  const previewRequest = (chosen: string) => {
    const value = duplicate && chosen === selection ? `spell-cast:${duplicate}` : withOtherDice(chosen);
    const [kind, name] = value.split(':');
    const spared = (strikesFor(value).some(([id]) => id === strike) ? strike : '') + (knockOut && mayKnockOut(value.split('@')[0], chosenOption(name)?.id) ? knockOutOption : '');
    const classAction = [...(sheet.class_actions ?? []), ...(sheet.gear_actions ?? [])].find(action => classActionValue(action) === value);
    if (classAction) {
      const { entry_id, slot_level } = classAction;
      return previewCharacterAction(campaignId, { actor_id: actorId, kind, ...(entry_id ? { entry_id: entry_id + spared } : {}), ...(slot_level ? { slot_level } : {}) });
    }
    if (kind === 'advance-class' && classOption && casterChoices) {
      return previewCharacterAction(campaignId, { actor_id: actorId, kind: 'advance-level', entry_id: `${classOption.class}:${[name, ...casterChoices].join('+')}` });
    }
    if (kind === 'advance-level' && casterGroups.length && casterChoices) {
      return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: [name, ...casterChoices].join('+') });
    }
    if (kind === 'advance-level' && fighter) {
      const entry_id = [name, style, ...(needsAdditional ? [additional] : [])].join('+');
      return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id });
    }
    // Coin actions name only the entry and the exact coins; the server holds every price.
    if (isCoinAction(kind)) {
      if (bookOffer) return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: `${bookItem}=${bookOffer.spells!.filter(spell => bookSpells.includes(spell.id)).map(spell => spell.id).join(',')}`, ...(readCoinEntry(coinEntry) ? { coins: readCoinEntry(coinEntry)! } : {}) });
      const coins = readCoinEntry(coinEntry);
      // A craft product is a catalogue ID, which holds a colon.
      return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: value.slice(kind.length + 1), ...(quantityPatterns[kind] ? { quantity: Number(quantity) } : {}), ...(coins ? { coins } : {}), ...(kind === 'craft-start' && helpers.length ? { craft: { assistants: helpers } } : {}) });
    }
    // A workday names the day worked; every participant records 8 hours.
    if (isCraftWork(kind)) return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: name, craft: { day: Number(craftDay ?? sheet.crafting?.day), hours: 8 } });
    // A load names the whole arrangement; the server holds every weight.
    if (isLoadAction(kind)) return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: name, load });
    // A Wizard may change prepared spells and one cantrip as a Long Rest finishes; the server checks each.
    // A Fiend Patron Warlock may choose its Fiendish Resilience type as either rest finishes; it comes after the class choices, and a High Elf's new cantrip after that.
    if (kind === 'rest-long' && (sheet.spellbook || druidRest || resilience || lineageCantrip)) return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: withResilience(restEntry(name ?? '')) + (lineageCantrip && !name?.startsWith('stopped-after') ? `+lineage-cantrip=${lineageCantrip}` : '') });
    // A Wizard may memorize one book spell in place of a prepared one as a Short Rest finishes; the server checks it.
    const memorized = sheet.spellbook && memorizeOld && memorizeNew;
    if (kind === 'rest-short' && (memorized || resilience)) return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: withResilience(`${name ?? ''}${memorized ? `+memorize=${memorizeOld}>${memorizeNew}` : ''}`) });
    if (kind === 'ranger-choice') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: `${name}/${swapNew}` });
    // Light is a cantrip: its entry names a color and it spends no slot.
    if (value === 'spell-cast:light') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: `light:${lightColor}` });
    // The decision names the saved casting attempt, so it never applies to a later one.
    if (isCounterspell(kind)) return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: sheet.pending_cast?.id });
    // A Warlock choice's entry may itself hold colons ("invocation/agonizing-blast:chill-touch").
    if (choosingSkilledFeat) return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: `${name}/${skilledPicks(lesson).join('+')}` });
    if (initiateChoice) return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: initiateChoice });
    if (choosingLesson) return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: `invocation/${lesson}` });
    if (kind === 'warlock-choice' || kind === 'pact-of-the-blade') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: value.slice(kind.length + 1) });
    // The server owns the declared fall: the client names it and, for water, the entry check.
    // The declared effect is the server's too: the client only names it.
    if (kind === 'save-damage-resolve') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: burst ? `${sheet.save_damage?.id}:burst-of-ingenuity` : sheet.save_damage?.id });
    if (burst && (kind === 'ability-check' || kind === 'skill' || kind === 'saving-throw')) return previewCharacterAction(campaignId, { actor_id: actorId, kind: kind === 'skill' ? 'ability-check' : kind, entry_id: 'burst-of-ingenuity', ...(kind === 'skill' ? { skill: name } : { ability: name }) });
    if (kind === 'fall-resolve') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: sheet.fall?.id, ...(name ? { skill: name } : {}) });
    // A command to raised undead or animated objects names only the spell and the command; the server finds the creatures.
    // An item action names the item, and an item use optionally Fast Hands.
    if (kind === 'item-use' || kind === 'item-attune' || kind === 'item-unattune') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: value.slice(kind.length + 1) });
    // A lock, a trap or a pocket, optionally with a Thief's Fast Hands.
    if (kind === 'combat-jump' || kind === 'combat-sleight-of-hand') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: value.slice(kind.length + 1) });
    if (kind === 'jump-dismiss' || kind === 'end-gaseous-form' || kind === 'end-animal-shape') return previewCharacterAction(campaignId, { actor_id: actorId, kind });
    // "wind-walk-turn" is the character's own change of form, and "wind-walk-turn:all" everybody's.
    if (kind === 'wind-walk-turn') return previewCharacterAction(campaignId, { actor_id: actorId, kind, ...(name ? { entry_id: name } : {}) });
    if (kind === 'combat-command-undead') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: value.slice(kind.length + 1) });
    if (kind === 'combat-command-familiar' || kind === 'combat-order-familiar' || kind === 'combat-familiar-attack') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: name });
    // A Reaction spell names only its slot, its scroll ("scroll@<item ID>") or its species' free cast; the server holds what it answers.
    if (value === 'combat-hellish-rebuke:species') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: name, slot_level: 1 });
    if (kind === 'combat-hellish-rebuke' || kind === 'combat-shield' || kind === 'combat-counterspell') return previewCharacterAction(campaignId, { actor_id: actorId, kind, ...(name.startsWith('scroll@') ? { item_id: name.slice('scroll@'.length) } : { slot_level: Number(name) }) });
    if (kind === 'combat-mount') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: name });
    // A Wild Shape entry names a form, its equipment choice or "end". A Beast's attack is
    // "form-attack:<action>", on its turn or as a Reaction.
    if (kind === 'combat-wild-shape' || value.startsWith('combat-react:form-attack:')) return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: value.slice(kind.length + 1) + spared });
    if (kind === 'combat-champion-critical-move') return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: value.slice(kind.length + 1) });
    // An escape names only its check; the server holds the grapple and its DC.
    // Primal Knowledge names Strength for the Acrobatics check.
    if (kind === 'combat-escape') return previewCharacterAction(campaignId, { actor_id: actorId, kind, skill: name, ...(value.split(':')[2] ? { ability: value.split(':')[2] } : {}) });
    if (kind === 'spell-cast') {
      const [spell, item_id] = name.split('@');
      if (intoItem && value === selection) return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: spell, into_item: intoItem, ...(slotLevels(name).length > 0 ? { slot_level: Number(slotFor(name)) } : {}) });
      const option = chosenOption(name);
      return previewCharacterAction(campaignId, { actor_id: actorId, kind, entry_id: `${spell}${option ? `:${option.id}` : ''}${spared}`, ...(item_id ? { item_id } : {}), ...(fastHands(value) && quick === value ? { fast_hands: true } : {}), ...(slotLevels(name).length > 0 ? { slot_level: Number(slotFor(name)) } : {}) });
    }
    return previewCharacterAction(campaignId, {
      actor_id: actorId,
      kind: kind === 'skill' || kind === 'ability-check-fixture' ? 'ability-check' : kind,
      ...(kind === 'skill' ? { skill: name } : kind.startsWith('equipment-') || kind === 'entry' || kind === 'martial-attack' || kind === 'combat-start' || kind === 'combat-react' || kind === 'combat-cutting-words' || kind === 'combat-improve-fate' || kind === 'consumable-use' || kind === 'ally-aid' || kind === 'rest-short' || kind === 'rest-long' || kind === 'advance-level' || kind === 'tactical-mind' || kind === 'ability-check-fixture' || kind === 'door-open' || kind === 'travel-hour' || kind === 'combat-unarmed-strike' || kind === 'combat-deflect' || kind === 'heroic-inspiration' || kind === 'temp-hp-choice' || kind === 'failed-save-choice' || kind === 'combat-damage-choice' || kind === 'combat-roll-choice' || kind === 'combat-alert-swap' || ((kind === 'combat-end-turn' || kind === 'combat-breath-weapon' || kind === 'combat-draconic-flight' || kind === 'combat-large-form' || kind === 'combat-dash' || kind === 'combat-disengage' || kind === 'combat-hide') && name) || isCreationChoice(kind) ? { entry_id: spared ? name + spared : name } : { ability: name }),
    });
  };
  const result = preview.data ?? (pending ? undefined : providedPreview);
  // A selection belongs to one preview revision; a changed preview starts empty.
  const [picked, setPicked] = useState<{ revision: string; ids: string[] }>({ revision: '', ids: [] });
  const castEntry = result?.intent.entry_id ?? '';
  const evokerEntry = result && evokerDraft?.from === result.expected_revision + castEntry ? evokerDraft.entry : castEntry;
  const shareEntry = result && shareDraft?.from === result.expected_revision + castEntry ? shareDraft.entry : castEntry;
  // Another entry for the action already previewed.
  const repreview = (from: ActionPreview, change: Partial<ActionIntent>) => {
    confirmation.reset(); setProvidedPreview(undefined);
    preview.mutate(() => previewCharacterAction(campaignId, { ...from.intent, actor_id: actorId, ...change }));
  };
  const recipients = result && picked.revision === result.expected_revision ? picked.ids : [];
  const economy = sheet.economy;
  const transports = sheet.transports;
  const [selectedKind, selectedEntry = ''] = (duplicate ? `spell-cast:${duplicate}` : selection).split(':');
  const [bookItem, bookEntry] = selectedKind === 'spellbook-copy' ? selectedEntry.split('=') : [];
  const bookOffer = bookEntry === 'spells' ? books.find(item => item.id === bookItem)?.wizard_book : undefined;
  const crafting = sheet.crafting;
  const takesAssistants = selectedKind === 'craft-start' && !!crafting?.options.find(option => option.product === selection.slice('craft-start:'.length))?.assistants;
  const craftDayInvalid = isCraftWork(selectedKind) && craftDay !== null && !craftDayPattern.test(craftDay);
  const coinEntryInvalid = isCoinAction(selectedKind) && (readCoinEntry(coinEntry) === null || (quantityPatterns[selectedKind]?.test(quantity) === false));
  const noBookSpell = !!bookOffer && !bookOffer.spells?.some(spell => bookSpells.includes(spell.id));
  // A changed coin or quantity needs a new preview.
  const changeCoinInput = (apply: () => void) => { apply(); setProvidedPreview(undefined); setTarget(''); preview.reset(); confirmation.reset(); setCompleted(null); };
  const trigger = (reaction ?? result?.encounter?.reaction)?.pending ?? chosenReaction;
  const snare = trigger?.snare && <option value="combat-snare-missile">Gloves of Missile Snaring: lower the damage by 1d10 plus Dexterity (reaction)</option>;
  // Shield, Stone's Endurance and the gloves answer a hit beside whatever else can.
  const otherAnswers = <>{trigger?.shield && rebukeSlots.map(slot => <option key={slot} value={`combat-shield:${slot}`}>Shield with a level {slot} slot (reaction)</option>)}{trigger?.shield && reactionScrolls('combat-shield', 'shield', 'Shield')}{stonesEndurance}{snare}</>;
  // A sheet or inventory change can remove the chosen entry. The menu then shows
  // "Choose an action", so forget the choice and its preview. A sent, unacknowledged
  // request keeps both until a retry resolves it.
  useLayoutEffect(() => {
    if (!selection || pending || preview.isPending) return;
    if (Array.from(selectRef.current?.options ?? []).some(option => option.value === selection)) return;
    setSelection(''); setProvidedPreview(undefined); setTarget(''); preview.reset();
  }, [selection, pending, preview, sheet, inventory.data, trigger]);
  return <section aria-label="Action preview" className="space-y-3 border-y border-gold/20 py-4">
    {!!sheet.origin_results?.length && <section aria-label="Your origin records">
      <h3>Your origin records</h3>
      <ul>{sheet.origin_results.map((line, i) => <li key={i}>{line}</li>)}</ul>
    </section>}
    <h3 className="font-heading text-gold">Preview a character action</h3>
    <p className="text-sm text-pewter">Inspect an action without rolling dice or changing resources, time or history.</p>
    <label className="block text-sm">Character action
      <select ref={selectRef} value={selection} disabled={preview.isPending || !!pending} onChange={event => { setChosenReaction(/^(countercharm$|combat-(react:|deflect(:redirect)?$|cutting-words:|improve-fate:|familiar-ward$|catch-arrow$|snare-missile$|hellish-rebuke:|hunters-defense$|stones-endurance$|storms-thunder$|shield:|counterspell:|decline-reaction$))/.test(event.target.value) ? trigger : undefined); setSelection(event.target.value); setStyle('keep'); setBurst(false); setKnockOut(false); setStrike(''); setCasterPicks({}); setLesson(skilledLesson); setInitiatePicks({}); setAdditional(''); setSpellChoice(''); setWished(''); setProvidedPreview(undefined); setTarget(''); setCoinEntry(emptyCoinEntry()); setQuantity('1'); setHelpers([]); setRestSpells(null); setBookSpells([]); setCantripDrop(''); setCantripAdd(''); setMemorizeOld(''); setMemorizeNew(''); setResilience(''); setCraftDay(null); setLoad(currentLoad(transports, event.target.value.split(':')[1] ?? '')); preview.reset(); confirmation.reset(); setCompleted(null); }} className="mt-2 block min-h-11 w-full max-w-full bg-midnight p-2 text-champagne">
        <option value="">Choose an action</option>{providedPreview?.intent.kind === 'combat-start' && <option value={startSelection(providedPreview)}>Start the fight from the story</option>}
        {!!sheet.creation_choices?.length && <optgroup label={sheet.creation_choices.some(c => c.kind === 'rest-long') ? 'Feats and Human rest choices' : sheet.creation_choices.every(c => c.kind === 'select-feat') ? 'Feats (each grant taken once)' : sheet.creation_choices[0].kind === 'warlock-choice' ? 'Warlock invocations and spells' : 'Creation choices (taken once)'}>{sheet.creation_choices.map(choice => <option key={`${choice.kind}:${choice.entry_id}`} value={`${choice.kind}:${choice.entry_id}`}>{choice.label}</option>)}</optgroup>}
        {!!sheet.species_actions?.length && <optgroup label="Species traits">{sheet.species_actions.map(action => <option key={action.entry_id} value={`${action.kind}:${action.entry_id}`}>{action.label}</option>)}</optgroup>}
        {!!initiateChanges.length && <optgroup label="Magic Initiate"><option value={`select-feat:${initiateReplace}`}>Change one Magic Initiate spell</option></optgroup>}
        {sheet.ranger_swap && <optgroup label="Replace a prepared spell (after a Long Rest)">{sheet.ranger_swap.replace?.map(id => <option key={id} value={`ranger-choice:swap-spell/${id}`}>Replace {id.replaceAll('-', ' ')}</option>)}</optgroup>}
        {sheet.failed_save && <optgroup label={`${sheet.failed_save.text} Everything else waits`}>{sheet.failed_save.choices.map(choice => <option key={choice.entry_id} value={`${choice.kind}:${choice.entry_id}`}>{choice.label}</option>)}</optgroup>}
        {!!sheet.temporary_hp_offer && <optgroup label="Temporary Hit Points (choose which pool to keep)"><option value="temp-hp-choice:keep">Keep my {sheet.temporary_hp ?? 0} Temporary Hit Points</option><option value="temp-hp-choice:replace">Take the {sheet.temporary_hp_offer} new Temporary Hit Points</option></optgroup>}
        {sheet.heroic_inspiration && <optgroup label="Heroic Inspiration (right after a roll)"><option value="heroic-inspiration:use">Reroll the d20 I just rolled (keep the new face)</option><option value="heroic-inspiration:decline">Keep the roll I just made</option></optgroup>}
        <optgroup label="Ability checks">{Object.keys(sheet.abilities).map(name => <option key={name} value={`ability-check:${name}`}>{name} check</option>)}</optgroup>
        <optgroup label="Skills">{Object.keys(sheet.skills).map(name => <option key={name} value={`skill:${name}`}>{name.replaceAll('-', ' ')} check</option>)}</optgroup>
        <optgroup label="Saving throws">{Object.keys(sheet.saves).map(name => <option key={name} value={`saving-throw:${name}`}>{name} save</option>)}</optgroup>
        {sheet.scope.startsWith('fighter-1-chain-mail-defense-') && <optgroup label="Advancement"><option value="advance-level:fixed">Fighter level 2 · fixed HP · retain Defense and mastery</option><option value="advance-level:roll">Fighter level 2 · roll HP · retain Defense and mastery</option></optgroup>}
        {sheet.scope.startsWith('fighter-2-') && <optgroup label="Tactical Mind"><option value="ability-check-fixture:easy-strength-athletics-dc10">Edda check · Easy Strength (Athletics) · DC 10</option><option value="tactical-mind:use">Tactical Mind · inspect saved failed check</option><option value="tactical-mind:decline">Decline Tactical Mind · close saved check window</option></optgroup>}
        <optgroup label="Attack with a weapon in hand">{equippedWeapons.flatMap(attackOptions)}</optgroup>
        <optgroup label="Draw a weapon and attack (on your turn)">{weapons.filter(item => !item.equipped).flatMap(attackOptions)}</optgroup>
        {trigger && <optgroup label="Pending reaction">{trigger.familiar_ward?.arrow_shield ? <><option value="combat-catch-arrow">Arrow-Catching Shield: become the target of the attack instead (reaction)</option><option value="combat-decline-reaction">Decline (the attack keeps its target)</option></> : trigger.familiar_ward ? <><option value="combat-familiar-ward">Give your familiar Resistance to the hit (reaction)</option><option value="combat-decline-reaction">Decline (the familiar takes the hit)</option></> : trigger.charm ? <><option value="countercharm">Countercharm: roll the failed save again with Advantage (reaction)</option><option value="combat-decline-reaction">Decline Countercharm (keep the failed save)</option></> : trigger.improve_fate ? <><option value="combat-improve-fate:penalty">Improve Fate: subtract 2d4 from the attack roll (no reaction)</option><option value="combat-decline-reaction">Decline Improve Fate (keep the use)</option></> : trigger.foe_spell ? <>{trigger.foe_spell.shield && rebukeSlots.map(slot => <option key={slot} value={`combat-shield:${slot}`}>Shield with a level {slot} slot (reaction)</option>)}{trigger.foe_spell.shield && reactionScrolls('combat-shield', 'shield', 'Shield')}{!trigger.foe_spell.uncountered && rebukeSlots.filter(slot => slot >= 3).map(slot => <option key={slot} value={`combat-counterspell:${slot}`}>Counterspell with a level {slot} slot (reaction)</option>)}{!trigger.foe_spell.uncountered && reactionScrolls('combat-counterspell', 'counterspell', 'Counterspell')}{trigger.foe_spell.stone && <option value="combat-absorb-spell">{trigger.foe_spell.stone}: cancel the spell (reaction)</option>}<option value="combat-decline-reaction">Decline (let the spell take effect)</option></> : trigger.shield && !trigger.cutting_words && !trigger.deflect ? <>{otherAnswers}<option value="combat-decline-reaction">Decline Shield (take the hit)</option></> : trigger.damaged ? <>{trigger.damaged.hellish_rebuke && sheet.resources.some(r => r.id === 'species-spell-hellish-rebuke' && r.current > 0) && <option value="combat-hellish-rebuke:species">Hellish Rebuke without a slot (reaction)</option>}{trigger.damaged.hellish_rebuke && rebukeSlots.map(slot => <option key={slot} value={`combat-hellish-rebuke:${slot}`}>Hellish Rebuke with a level {slot} slot (reaction)</option>)}{trigger.damaged.hellish_rebuke && reactionScrolls('combat-hellish-rebuke', 'hellish-rebuke', 'Hellish Rebuke')}{trigger.damaged.retaliation && equippedWeapons.map(item => <option key={item.id} value={`combat-react:${item.id}`}>Retaliation: attack with {item.name} (reaction)</option>)}{trigger.damaged.retaliation && <option value="combat-react:damage">Retaliation: Unarmed Strike (reaction)</option>}{trigger.damaged.hunters_defense && <option value="combat-hunters-defense">Superior Hunter&apos;s Defense: Resistance to that damage until the end of the turn, halving the hit (reaction)</option>}{trigger.damaged.storms_thunder && <option value="combat-storms-thunder">Storm&apos;s Thunder: 1d8 Thunder damage to the creature (reaction)</option>}<option value="combat-decline-reaction">Decline (no cost)</option></> : trigger.cutting_words ? <><option value="combat-cutting-words:attack">Cutting Words against the attack roll (reaction)</option><option value="combat-cutting-words:damage">Cutting Words against the damage roll (reaction)</option>{otherAnswers}<option value="combat-decline-reaction">Decline Cutting Words (take the hit)</option></> : trigger.deflect?.feature === 'uncanny-dodge' ? <><option value="combat-uncanny-dodge">Uncanny Dodge: halve the hit's damage (reaction)</option>{otherAnswers}<option value="combat-decline-reaction">Decline Uncanny Dodge (take the hit)</option></> : trigger.deflect?.feature === 'stones-endurance' ? <>{otherAnswers}<option value="combat-decline-reaction">Decline Stone&apos;s Endurance (take the hit)</option></> : trigger.deflect?.feature === 'gloves-of-missile-snaring' ? <>{otherAnswers}<option value="combat-decline-reaction">Decline (take the hit)</option></> : trigger.deflect ? <><option value="combat-deflect">Deflect Attacks (reaction)</option>{hasCapability('monks-focus') && <option value="combat-deflect:redirect">Deflect Attacks (reaction); if it reduces the hit to 0, redirect it (1 Focus Point)</option>}{otherAnswers}<option value="combat-decline-reaction">Decline Deflect Attacks (take the hit)</option></> : <><option value={`combat-react:${trigger.form ?? trigger.weapon_id}`}>Opportunity Attack with {trigger.form ? `your ${formAttackName(sheet, trigger.form)}` : weapons.find(item => item.id === trigger.weapon_id)?.name ?? 'your weapon'} (reaction)</option><option value="combat-decline-reaction">Decline opportunity attack (no cost)</option></>}</optgroup>}
        {!isFeatureFixture && sheet.capabilities.some(c => c.id === 'action-surge' && c.playable) && <optgroup label="Fighter level 2"><option value="action-surge">Action Surge (one extra Action except Magic)</option><option value="rest-short">Short Rest (one hour; recover Fighter resources)</option><option value="rest-long">Long Rest (eight hours; recover Fighter resources)</option></optgroup>}
        <optgroup label="Mount (declared Riding Horse or your steed)">
          <option value="combat-mount:ride">Mount and control</option>
          <option value="combat-mount:independent">Mount without controlling</option>
          <option value="combat-mount:dismount">Dismount</option>
          <option value="combat-mount:move">Ride 5 feet</option>
          <option value="combat-mount:dash">Mount — Dash</option>
          <option value="combat-mount:disengage">Mount — Disengage</option>
          <option value="combat-mount:dodge">Mount — Dodge</option>
        </optgroup>
        {hasCapability('jump') && <optgroup label="Jump movement">{Array.from({ length: 30 }, (_, index) => (
          <option key={index} value={`combat-jump:${index + 1}`}>Jump {index + 1} {index ? 'feet' : 'foot'} (10 feet of movement)</option>
        ))}</optgroup>}
        <optgroup label="Jump">
          <option value="combat-jump:long">Long Jump (as much movement as feet)</option>
          <option value="jump-dismiss">Dismiss Jump (no action)</option>
        </optgroup>
        {sheet.capabilities.some(c => c.id === 'gaseous-form') && <optgroup label="Gaseous Form"><option value="end-gaseous-form">End Gaseous Form and take your own shape (Magic action, or Bonus Action for a potion)</option></optgroup>}
        {sheet.capabilities.some(c => c.id === 'own-shape') && <optgroup label="Animal Shapes"><option value="end-animal-shape">End Animal Shapes on yourself (Bonus Action)</option></optgroup>}
        {sheet.capabilities.filter(c => c.playable && (c.id === 'wind-walk-cloud' || c.id === 'wind-walk-own')).map(c => {
          const change = c.id === 'wind-walk-own' ? 'Become a wisp of cloud' : 'Take your own shape again';
          return <optgroup key={c.id} label="Wind Walk"><option value="wind-walk-turn">{change} (Magic action, 1 minute)</option><option value="wind-walk-turn:all">{change}, with everybody here whom the spell holds (outside a fight)</option></optgroup>;
        })}
        <optgroup label="Locks, traps and pockets (in a fight)">
          <option value="combat-sleight-of-hand:pick-lock">Pick a lock with Thieves’ Tools (Utilize action)</option>
          <option value="combat-sleight-of-hand:disarm-trap">Disarm a trap with Thieves’ Tools (Utilize action)</option>
          <option value="combat-sleight-of-hand:pick-pocket">Pick a pocket (Utilize action)</option>
        </optgroup>
        <optgroup label="First aid"><option value="first-aid">Give first aid to a knocked-out creature (Medicine, DC 10)</option></optgroup>
        <optgroup label="Encounter turns"><option value="combat-end-turn">End turn</option><option value="combat-stand-down">End the fight, when a charm or a suggestion holds everyone left or they are objects (no action)</option><option value="combat-move">{sheet.prone ? 'Crawl 5 feet' : hasCapability('acrobatic-movement') ? 'Move (preview distance and cost)' : 'Spend 5 feet of movement'}</option>{!sheet.prone && <option value="combat-drop-prone">Drop Prone (free)</option>}<option value="combat-dash">Dash (action)</option><option value="combat-dodge">Dodge (action)</option><option value="combat-disengage">Disengage (action)</option><option value="combat-help">Help: distract an enemy within 5 feet, for an ally's next attack (action)</option>{sheet.concentration?.spell === 'conjure-woodland-beings' && <option value="combat-disengage:conjure-woodland-beings">Conjure Woodland Beings: Disengage (Bonus Action)</option>}<option value="combat-hide">Hide (action)</option><option value="combat-escape:athletics">Escape a grapple with Athletics (action)</option><option value="combat-escape:acrobatics">Escape a grapple with Acrobatics (action)</option>{hasCapability('freedom-of-movement') && <option value="combat-escape:free-movement">Slip out of a grapple or a restraint with Freedom of Movement (5 feet of movement)</option>}{hasCapability('primal-knowledge') && <option value="combat-escape:acrobatics:strength">Escape a grapple with Acrobatics using Strength (Primal Knowledge, while raging)</option>}{raisesUndead('animate-dead') && <><option value="combat-command-undead:attack">Command your Animate Dead creatures: attack (Bonus Action)</option><option value="combat-command-undead:dodge">Command your Animate Dead creatures: dodge (Bonus Action)</option></>}{raisesUndead('create-undead') && <><option value="combat-command-undead:create-undead:attack">Command your Create Undead creatures: attack (Bonus Action)</option><option value="combat-command-undead:create-undead:dodge">Command your Create Undead creatures: dodge (Bonus Action)</option></>}{raisesUndead('finger-of-death') && <><option value="combat-command-undead:finger-of-death:attack">Order your Finger of Death Zombies: attack (no action)</option><option value="combat-command-undead:finger-of-death:dodge">Order your Finger of Death Zombies: dodge (no action)</option></>}{raisesUndead('true-polymorph') && <><option value="combat-command-undead:true-polymorph:attack">Order your True Polymorph creature: attack (no action)</option><option value="combat-command-undead:true-polymorph:dodge">Order your True Polymorph creature: dodge (no action)</option></>}{raisesUndead('planar-ally') && <><option value="combat-command-undead:planar-ally:attack">Order your ally from Planar Ally: attack (no action)</option><option value="combat-command-undead:planar-ally:dodge">Order your ally from Planar Ally: dodge (no action)</option></>}{raisesUndead('planar-binding') && <><option value="combat-command-undead:planar-binding:attack">Order the creature you bound: attack (no action)</option><option value="combat-command-undead:planar-binding:dodge">Order the creature you bound: dodge (no action)</option></>}{raisesUndead('simulacrum') && <><option value="combat-command-undead:simulacrum:attack">Order your simulacrum: attack (no action)</option><option value="combat-command-undead:simulacrum:dodge">Order your simulacrum: dodge (no action)</option></>}{raisesUndead('animate-objects') && <><option value="combat-command-undead:animate-objects:attack">Command your animated objects: attack (Bonus Action)</option><option value="combat-command-undead:animate-objects:dodge">Command your animated objects: dodge (Bonus Action)</option></>}{raisesUndead('giant-insect') && <><option value="combat-command-undead:giant-insect:attack">Order your giant insect: attack (no action)</option><option value="combat-command-undead:giant-insect:dodge">Order your giant insect: dodge (no action)</option></>}{raisesUndead('summon-dragon') && <><option value="combat-command-undead:summon-dragon:attack">Order your Draconic Spirit: attack (no action)</option><option value="combat-command-undead:summon-dragon:dodge">Order your Draconic Spirit: dodge (no action)</option></>}{hasCapability('investment-of-the-chain-master') && <><option value="combat-command-familiar:attack">Command your familiar: attack (Bonus Action)</option><option value="combat-command-familiar:attack-necrotic">Command your familiar: attack with Necrotic damage (Bonus Action)</option><option value="combat-command-familiar:attack-radiant">Command your familiar: attack with Radiant damage (Bonus Action)</option></>}{sheet.familiar?.orders && <>{sheet.familiar.orders.map(order => <option key={order.id} value={`combat-order-familiar:${order.id}`}>Tell your familiar: it {order.what} on its next turn (no action)</option>)}<option value="combat-order-familiar:dodge">Tell your familiar: it Dodges on its next turn (no action)</option></>}{sheet.familiar?.strikes?.map(strike => <option key={strike} value={`combat-familiar-attack:${strike}`}>{familiarStrikes[strike] ?? strike}</option>)}{giantBoon && <><option value="combat-giant-boon">{giantBoon[1]}: add it to the hit you just made (no action)</option><option value="combat-decline-reaction">{giantBoon[1]}: keep the use after a hit you made as a Reaction</option></>}{hasCapability('clouds-jaunt') && <option value="combat-clouds-jaunt">Cloud&apos;s Jaunt: teleport up to 30 feet to a free space you can see (Bonus Action)</option>}{hasCapability('large-form') && <><option value="combat-large-form">Large Form: become Large for 10 minutes (Bonus Action)</option>{sheet.capabilities.some(c => c.id === 'large-form-active') && <option value="combat-large-form:end">End Large Form (no action)</option>}</>}{unarmedMenu(sheet.capabilities, sheet.monk_level).filter(([id]) => id !== 'damage-reckless' || hasCapability('reckless-attack')).map(([id, label]) => <option key={id} value={`combat-unarmed-strike:${id}`}>Unarmed Strike: {label}</option>)}{sheet.capabilities.some(c => c.id === 'self-restoration' && c.playable) && selfRestorationChoices.map(name => <option key={name} value={`combat-end-turn:${name}`}>End turn and remove {name} (Self-Restoration)</option>)}<option value="combat-approach">Approach target 5 feet</option><option value="combat-retreat">Retreat from target 5 feet</option>{!sheet.prone && <option value="combat-stand">Stand up from Prone (half speed)</option>}{isFeatureFixture && <option value="combat-start">Start ordinary encounter</option>}{!isFeatureFixture && equippedWeapons.map(item => <option key={item.id} value={`combat-start:${item.id}`}>Start ordinary encounter ({item.name})</option>)}</optgroup>
        {formAttacks(sheet).length > 0 && <optgroup label="Your Beast's shape">
          {formAttacks(sheet).map(c => <option key={c.id} value={`combat-wild-shape:${c.id}`}>{c.label} (action)</option>)}
          {hasNimbleEscape(sheet) && <><option value="combat-disengage:cunning-action">Nimble Escape: Disengage (Bonus Action)</option><option value="combat-hide:cunning-action">Nimble Escape: Hide (Bonus Action)</option></>}
        </optgroup>}
        {hasCapability('breath-weapon') && <optgroup label="Species traits">
          <option value="combat-breath-weapon:cone">Breath Weapon: 15-foot Cone (replaces one attack)</option>
          <option value="combat-breath-weapon:line">Breath Weapon: 30-foot Line (replaces one attack)</option>
          {hasCapability('draconic-flight') && <option value="combat-draconic-flight">Draconic Flight: bring out your wings (Bonus Action)</option>}
          {sheet.capabilities.some(c => c.id === 'draconic-flight-active') && <option value="combat-draconic-flight:dismiss">Draconic Flight: retract your wings (no action)</option>}
        </optgroup>}
        {hasCapability('adrenaline-rush') && <optgroup label="Species traits"><option value="combat-dash:adrenaline-rush">Adrenaline Rush: Dash and gain Temporary Hit Points (Bonus Action)</option></optgroup>}
        {isFeatureFixture && <optgroup label="Class features">
          {sheet.class_actions?.map(action => <option key={classActionValue(action)} value={classActionValue(action)}>{action.label}</option>)}
          {hasCapability('pact-of-the-blade') && pactWeapons.map(([id, name]) => <option key={`pact-${id}`} value={`pact-of-the-blade:${id}`}>Pact of the Blade: conjure a {name} and bond with it (Bonus Action)</option>)}
          {hasCapability('pact-of-the-blade') && weapons.filter(item => item.magic_item && item.quantity === 1).map(item => <option key={`pact-${item.id}`} value={`pact-of-the-blade:magic/${item.id}`}>Pact of the Blade: touch your {item.name} and bond with it (Bonus Action)</option>)}
          {sheet.capabilities.some(c => c.id.startsWith('pact-of-the-blade:')) && <option value="pact-of-the-blade:end">Pact of the Blade: dismiss your pact weapon (Bonus Action)</option>}
        </optgroup>}
        {isFeatureFixture && <optgroup label="Rests"><option value="rest-short">Short Rest (one hour; no Hit Dice)</option>{Array.from({ length: hitDice }, (_, i) => <option key={i} value={`rest-short:hit-dice-${i + 1}`}>Short Rest (one hour; spend up to {i + 1} Hit {i ? 'Dice' : 'Die'})</option>)}{hasCapability('sorcerous-restoration') && restorationPoints.map(n => <option key={`restore-${n}`} value={`rest-short:restore-${n}`}>Short Rest (one hour) with Sorcerous Restoration: regain {n} Sorcery {n === 1 ? 'Point' : 'Points'}</option>)}<option value="rest-long">Long Rest ({trance ? 'four hours in a Trance' : 'eight hours; includes sleep'})</option><option value="rest-long:resumed-1">Long Rest resumed after one interruption ({trance ? 'five' : 'nine'} hours)</option>{(trance ? [1, 2, 3] : [1, 2, 3, 4, 5, 6, 7]).map(hours => <option key={hours} value={`rest-long:stopped-after-${hours}`}>Long Rest stopped after {hours} {hours === 1 ? 'hour' : 'hours'} (Short Rest benefits)</option>)}</optgroup>}
        {hasCapability('remarkable-athlete') && <optgroup label="Champion"><option value="combat-champion-critical-move">Remarkable Athlete: decline Critical Hit movement</option>{['toward', 'away'].flatMap(direction => Array.from({ length: Math.floor((sheet.speed?.value ?? 30) / 10) }, (_, index) => (index + 1) * 5).map(feet => <option key={`${direction}-${feet}`} value={`combat-champion-critical-move:critical-move-${direction}-${feet}`}>Remarkable Athlete after Critical Hit: move {feet} feet {direction}{direction === 'away' ? ' from' : ''} the foe</option>))}</optgroup>}
        {sheet.scope.endsWith('-fast-movement-isolated-fixture') && <optgroup label="Barbarian"><option value="combat-start">Start ordinary encounter (Barbarian)</option></optgroup>}
        {advancing && <optgroup label="Advancement"><option value="advance-level:fixed">{advancing.label} level {advancing.level + 1} · fixed HP ({advancing.fixed} + Constitution)</option><option value="advance-level:roll">{advancing.label} level {advancing.level + 1} · roll d{advancing.die} HP</option></optgroup>}
        {classOptions.length > 0 && <optgroup label={sheet.classes?.length ? 'Advancement' : 'Multiclassing'}>{[['fixed', 'fixed HP'], ['roll', 'roll HP']].map(([method, label]) => <option key={method} value={`advance-class:${method}`}>{sheet.classes?.length ? 'Next level' : 'Next level in another class'} · {label}</option>)}</optgroup>}
        {sheet.scope === 'barbarian-4-fast-movement-isolated-fixture' && <optgroup label="Advancement"><option value="advance-level:fixed">Barbarian level 5 · fixed HP (7 + Constitution)</option><option value="advance-level:roll">Barbarian level 5 · roll d12 HP</option></optgroup>}
        <optgroup label="Equipment">{inventory.data?.filter(item => isHandItem(item) || item.magic_item?.worn || item.quantity === 1 && item.item_type === 'armor' && Boolean(item.properties.srd521_id ?? item.properties.srd521_item)).map(item => <option key={item.id} value={`equipment-${item.equipped ? 'remove' : 'equip'}:${item.id}`}>{equipmentChange(item)}</option>)}</optgroup>
        {!!sheet.gear_actions?.length && <optgroup label="Gear">{sheet.gear_actions.map(action => <option key={classActionValue(action)} value={classActionValue(action)}>{action.label}</option>)}</optgroup>}
        <optgroup label="Magic items">{inventory.data?.filter(item => item.quantity > 0 && isMagicChoice(item)).flatMap(item => [
          ...(isWhistle(item) || item.magic_item?.usable ? [<option key={`use-${item.id}`} value={`item-use:${item.id}`}>Use {item.name}</option>] : []),
          ...(item.magic_item?.usable && item.magic_item.heavy_load ? [<option key={`laden-${item.id}`} value={`item-use:${item.id}:laden`}>Use {item.name} with more than {item.magic_item.heavy_load} pounds on it</option>] : []),
          ...(item.properties.srd521_id === 'spell-scroll' && !item.spells?.length ? [<option key={`use-${item.id}`} value={`item-use:${item.id}`}>Use {item.name}</option>] : []),
          ...(hasCapability('fast-hands') && (isWhistle(item) || ['periapt-of-health', 'pearl-of-power', 'winged-boots', 'wings-of-flying', 'cloak-of-invisibility', 'ring-of-invisibility'].includes(item.magic_item?.id ?? '')) ? [<option key={`fast-${item.id}`} value={`item-use:${item.id}:fast-hands`}>Use {item.name} with Fast Hands (Bonus Action)</option>] : []),
          ...(item.magic_item?.needs_attunement ? [<option key={`attune-${item.id}`} value={`${item.magic_item.attuned ? 'item-unattune' : 'item-attune'}:${item.id}`}>{item.magic_item.attuned ? 'End attunement to' : 'Attune to'} {item.name} (Short Rest)</option>] : []),
        ])}</optgroup>
        <optgroup label="Consumables">{inventory.data?.filter(item => item.quantity > 0 && isDrink(item)).map(item => <option key={item.id} value={`consumable-use:${item.id}`}>{item.name} (quantity {item.quantity}, select target)</option>)}</optgroup>
        {sheet.spellcasting && <optgroup label="Spells">{sheet.spellcasting.spells.filter(spell => spell.playable !== false).map(spell => <option key={spell.id} value={`spell-cast:${spell.id}`}>{spell.label} ({spell.granted_action ? 'granted action' : spell.prepared ? 'prepared' : 'not prepared'})</option>)}</optgroup>}
        {itemSpells.length > 0 && <optgroup label="Spells from items">{itemSpells.map(spell => <option key={spell.id} value={`spell-cast:${spell.id}`}>{spell.label} ({spell.level ? `level ${spell.level}, no spell slot` : spell.granted_action ? 'its own power' : 'cantrip'})</option>)}</optgroup>}
        {sheet.light && <optgroup label="Active Light"><option value={sheet.light.covered ? 'light-uncover' : 'light-cover'}>{sheet.light.covered ? 'Uncover the lit object' : 'Cover the lit object with something opaque'}</option><option value="light-dismiss">Dismiss Light (no action)</option></optgroup>}
        {sheet.spellcasting && <optgroup label="Concentration and recovery"><option value="concentration-end">End concentration (no action)</option>{sheet.concentration?.spell === 'detect-magic' && <option value="detect-magic-study">Study with Detect Magic (Magic action)</option>}<option value="wait-minute">Wait one quiet minute</option><option value="rest-short">Short Rest (one hour; no Hit Die)</option><option value="rest-short:hit-die">Short Rest (one hour; spend one d8 Hit Die)</option><option value="rest-long">Long Rest ({trance ? 'four hours in a Trance' : 'eight hours; includes sleep'})</option><option value="combat-start">Start ordinary encounter (Cleric)</option></optgroup>}
        {sheet.death_saves && !sheet.death_saves.dead && <optgroup label="At 0 HP"><option value="death-save">{sheet.death_saves.stable ? 'Wait to recover from Stable (1d4 hours)' : 'Roll a Death Saving Throw (outside encounters)'}</option>{!sheet.death_saves.stable && <option value="ally-aid:medicine">An ally tries to stabilize you (Medicine, DC 10)</option>}<option value="ally-aid:own-potion">A companion gives you a Potion of Healing of its own</option>{inventory.data?.filter(item => item.quantity > 0 && isHealingPotion(item)).map(item => <option key={item.id} value={`ally-aid:${item.id}`}>An ally gives you {item.name} (quantity {item.quantity})</option>)}</optgroup>}
        {sheet.pending_cast && <optgroup label="Pending casting attempt"><option value="counterspell-react">{sheet.pending_cast.reactor} casts Counterspell (you save)</option><option value="counterspell-decline">{sheet.pending_cast.reactor} does not react</option></optgroup>}
        {sheet.fall && <optgroup label="Declared fall"><option value="fall-resolve">Resolve the declared fall{sheet.fall.landing === 'water' && ' (no Reaction)'}</option>{sheet.capabilities.some(c => c.id === 'slow-fall' && c.playable) && <option value="fall-resolve:slow-fall">Resolve it with a Reaction: Slow Fall</option>}{sheet.fall.landing === 'water' && <><option value="fall-resolve:athletics">Resolve it with a Reaction: Strength (Athletics)</option><option value="fall-resolve:acrobatics">Resolve it with a Reaction: Dexterity (Acrobatics)</option></>}</optgroup>}
        {sheet.save_damage && <optgroup label="Declared saving throw"><option value="save-damage-resolve">Make the declared saving throw</option></optgroup>}
        {sheet.prone && <optgroup label="Prone"><option value="combat-stand">Stand up from Prone</option></optgroup>}
        {sheet.doors?.some(door => door.state !== 'open') && <optgroup label="Doors">{sheet.doors.filter(door => door.state !== 'open').map(door => <option key={door.id} value={`door-open:${door.id}`}>Open {door.name}</option>)}</optgroup>}
        {sheet.travel_paces && <optgroup label="Travel (up to one hour)">{sheet.travel_paces.map(pace => <option key={pace} value={`travel-hour:${pace}`}>Travel at a {paceLabels[pace]}</option>)}</optgroup>}
        {copyable.length > 0 && <optgroup label="Copy into your spellbook">{copyable.map(item => <option key={item.id} value={`spellbook-copy:${item.id}`}>{item.spellbook_copy?.name} from {item.name} · {item.spellbook_copy?.hours} hours, {formatCoinValue(item.spellbook_copy?.price_cp ?? 0)}</option>)}</optgroup>}
        {economy?.charge && <optgroup label={economy.charge.story ? 'Asked payment' : 'GM charge'}><option value={`coin-payment:${economy.charge.id}`}>Pay “{economy.charge.label}” · {formatCoinValue(economy.charge.price_cp)}</option></optgroup>}
        {!!economy?.offers?.length && <optgroup label="Trade offers">{economy.offers.map(offer => <option key={offer.id} value={`${tradeAction(offer).kind}:${offer.id}`}>{offerLabel(offer)}</option>)}</optgroup>}
        {economy?.lifestyle && !economy.lifestyle.choice && <optgroup label="Lifestyle for this period">{economy.lifestyle.options.map(option => <option key={option.id} value={`lifestyle-choose:${option.id}`}>{option.name} · {option.period_price_cp ? formatCoinValue(option.period_price_cp) : 'free'}</option>)}</optgroup>}
        {!!economy?.provisions?.length && <optgroup label="Food, Drink, and Lodging">{economy.provisions.map(row => <option key={row.id} value={`provision-buy:${row.id}`}>{row.name} · {economy.lifestyle?.included_rows?.includes(row.id) ? 'one included by the GM' : formatCoinValue(row.price_cp)}</option>)}</optgroup>}
        {!!transports?.animals.length && <optgroup label="Pack loads">{transports.animals.map(animal => <option key={animal.id} value={`animal-load:${animal.id}`}>Load {animal.name} ({animal.row})</option>)}</optgroup>}
        {!!transports?.vehicles.length && <optgroup label="Drawn vehicles">{transports.vehicles.map(vehicle => <option key={vehicle.id} value={`vehicle-hitch:${vehicle.id}`}>Hitch {vehicle.name} ({vehicle.row})</option>)}</optgroup>}
        {!!transports?.vessels.length && <optgroup label="Ship repair">{transports.vessels.map(vessel => <option key={vessel.id} value={`ship-repair:${vessel.id}`}>Repair {vessel.name} ({vessel.row}) · {vesselStatus(vessel)}</option>)}</optgroup>}
        {crafting?.projects.some(project => !project.completed) && <optgroup label="Crafting workdays">{crafting.projects.filter(project => !project.completed).map(project => <option key={project.id} value={`craft-workday:${project.id}`}>Work on {project.name} · {projectProgress(project)}</option>)}</optgroup>}
        {!!crafting?.options.length && <optgroup label="Start a crafting project">{crafting.options.map(option => <option key={option.product} value={`craft-start:${option.product}`}>{craftOptionLabel(option)}</option>)}</optgroup>}
        {books.length > 0 && <optgroup label="Spellbooks">{books.flatMap(item => [
          ...(item.wizard_book?.work ? [<option key={item.id} value={`spellbook-copy:${item.id}=spells`}>{bookWorkLabels[item.wizard_book.work]}: {item.name}</option>] : []),
          ...(item.wizard_book?.use ? [<option key={`${item.id}=use`} value={`spellbook-copy:${item.id}=use`}>Make this your spellbook: {item.name}</option>] : []),
        ])}</optgroup>}
        <optgroup label="Sheet entries">{sheet.capabilities.filter(entry => !isFormAttack(entry.id)).map(entry => <option key={entry.id} value={`entry:${entry.id}`}>{entry.label}</option>)}</optgroup>
      </select>
    </label>
    {selectedKind === 'rest-long' && !selectedEntry.startsWith('stopped-after') && sheet.spellbook && !sheet.spellbook.away && <RestSpellFields spellbook={sheet.spellbook} prepared={restSpells ?? sheet.spellbook.prepared} drop={cantripDrop} add={cantripAdd} masteryDrop={masteryDrop} masteryAdd={masteryAdd} disabled={!!pending || preview.isPending} onMastery={(from, to) => changeCoinInput(() => { setMasteryDrop(from); setMasteryAdd(to); })} onPrepared={ids => changeCoinInput(() => setRestSpells(ids))} onDrop={id => changeCoinInput(() => { setCantripDrop(id); setCantripAdd(''); })} onAdd={id => changeCoinInput(() => setCantripAdd(id))} />}
    {selectedKind === 'rest-long' && !selectedEntry.startsWith('stopped-after') && druidRest && <DruidRestFields known={knownForms} options={sheet.wild_shape_options ?? []} circle={circleLand} drop={formDrop} add={formAdd} land={land} disabled={!!pending || preview.isPending} onForm={(from, to) => changeCoinInput(() => { setFormDrop(from); setFormAdd(to); })} onLand={value => changeCoinInput(() => setLand(value))} />}
    {selectedKind === 'ranger-choice' && sheet.ranger_swap && <label className="block text-sm">New prepared spell<select value={swapNew} disabled={!!pending || preview.isPending} onChange={event => changeCoinInput(() => setSwapNew(event.target.value))} className="block min-h-11 w-full bg-midnight p-2"><option value="">Choose a spell</option>{sheet.ranger_swap.options.map(id => <option key={id} value={id}>{id.replaceAll('-', ' ')}</option>)}</select></label>}
    {selectedKind === 'rest-short' && otherDice.map(die => <label key={die.id} className="block text-sm">Also spend {die.label}<select value={Math.min(otherSpent[die.id] ?? 0, die.current)} disabled={!!pending || preview.isPending} onChange={event => changeCoinInput(() => setOtherSpent({ ...otherSpent, [die.id]: Number(event.target.value) }))} className="block min-h-11 w-full bg-midnight p-2">{Array.from({ length: die.current + 1 }, (_, n) => <option key={n} value={n}>{n || 'None'}</option>)}</select></label>)}
    {selectedKind === 'rest-short' && sheet.spellbook && !sheet.spellbook.away && hasCapability('memorize-spell') && <MemorizeFields spellbook={sheet.spellbook} old={memorizeOld} replacement={memorizeNew} disabled={!!pending || preview.isPending} onOld={id => changeCoinInput(() => setMemorizeOld(id))} onNew={id => changeCoinInput(() => setMemorizeNew(id))} />}
    {(selectedKind === 'rest-short' || selectedKind === 'rest-long') && resilienceRest && <label className="block text-sm">Fiendish Resilience as this rest finishes (optional)<select value={resilience} disabled={!!pending || preview.isPending} onChange={event => changeCoinInput(() => setResilience(event.target.value))} className="block min-h-11 w-full bg-midnight p-2"><option value="">Keep my damage type</option>{resilienceTypes.map(type => <option key={type} value={type}>Resistance to {type}</option>)}</select></label>}
    {selectedKind === 'rest-long' && !selectedEntry.startsWith('stopped-after') && !!sheet.lineage_cantrips?.length && <label className="block text-sm">High Elf cantrip as this rest finishes (optional)<select value={lineageCantrip} disabled={!!pending || preview.isPending} onChange={event => changeCoinInput(() => setLineageCantrip(event.target.value))} className="block min-h-11 w-full bg-midnight p-2"><option value="">Keep my High Elf cantrip</option>{sheet.lineage_cantrips.map(cantrip => <option key={cantrip.id} value={cantrip.id}>{cantrip.name}</option>)}</select></label>}
    {selectedKind === 'advance-class' && <ClassLevelFields options={classOptions} option={classOption} groups={classOption?.reason ? [] : casterGroups} picks={casterPicks} disabled={!!pending || preview.isPending}
      onClass={name => changeCoinInput(() => { setLevelClass(name); setCasterPicks({}); })} onPicks={next => changeCoinInput(() => setCasterPicks(next))} />}
    {casterGroups.length > 0 && selectedKind !== 'advance-class' && <CasterLevelChoices groups={casterGroups} picks={casterPicks} disabled={!!pending || preview.isPending}
      change={next => changeCoinInput(() => setCasterPicks(next))} />}
    {initiateName && <MagicInitiatePicks name={initiateName} offers={initiateOffers} picks={initiatePicks} disabled={!!pending || preview.isPending} change={next => changeCoinInput(() => setInitiatePicks(next))} />}
    {choosingLesson && <SkilledPicks value={lesson} disabled={!!pending || preview.isPending} change={next => changeCoinInput(() => setLesson(next))} />}
    {choosingStyle && <fieldset disabled={!!pending || preview.isPending} className="space-y-2 text-sm">
      <legend>Fighting Style</legend>
      <label className="block">Base Fighting Style
        <select className="block min-h-11 w-full bg-midnight p-2" value={style} onChange={event => {
          setStyle(event.target.value); setAdditional(''); setProvidedPreview(undefined); preview.reset();
        }}>
          <option value="keep">Keep my current style</option>
          {availableStyles.map(([id, label]) => <option key={id} value={id}>Replace with {label}</option>)}
        </select>
      </label>
      {needsAdditional && <label className="block">{levelChoice}
        <select className="block min-h-11 w-full bg-midnight p-2" value={additional} onChange={event => {
          setAdditional(event.target.value); setProvidedPreview(undefined); preview.reset();
        }}>
          <option value="">Choose an option</option>
          {advancing?.level === 2 ? <option value="champion">Champion</option> :
            advancing?.level === 6 ? availableStyles.filter(([id]) => id !== style).map(([id, label]) => <option key={id} value={id}>{label}</option>) :
            sheet.fighter_mastery_options?.map(weapon => <option key={weapon} value={weapon.replaceAll(' ', '_')}>{weapon}</option>)}
        </select>
      </label>}
    </fieldset>}
    {hasCapability('pact-of-the-chain') && /^(ability-check:|skill:|saving-throw:|save-damage-resolve$)/.test(selection) && <label className="flex min-h-11 items-center gap-2 text-sm"><input type="checkbox" checked={burst} disabled={!!pending || preview.isPending} onChange={event => { setBurst(event.target.checked); setProvidedPreview(undefined); preview.reset(); }} />Add Burst of Ingenuity (your Sphinx of Wonder, +2 to this roll)</label>}
    {selection === 'spell-cast:light' && <label className="block text-sm">Light color<select value={lightColor} disabled={!!pending || preview.isPending} onChange={event => { setLightColor(event.target.value); setProvidedPreview(undefined); setTarget(''); preview.reset(); }} className="block min-h-11 w-full bg-midnight p-2">{lightColors.map(color => <option key={color} value={color}>{color}</option>)}</select></label>}
    {wishSpells.length > 0 && <label className="block text-sm">Spell to duplicate<select value={duplicate ?? ''} disabled={!!pending || preview.isPending} onChange={event => { setWished(event.target.value); setSpellChoice(''); setKnockOut(false); setProvidedPreview(undefined); setTarget(''); preview.reset(); }} className="block min-h-11 w-full bg-midnight p-2"><option value="">None: wish for something else</option>{wishSpells.map(spell => <option key={spell.id} value={spell.id}>{spell.label}</option>)}</select></label>}
    {wish && wishes.isError && <p role="alert" className="text-ruby">Could not load the spells that Wish duplicates.</p>}
    {selectedKind === 'spell-cast' && storesFor(selectedEntry).length > 0 && <label className="block text-sm">Cast it<select value={intoItem} disabled={!!pending || preview.isPending} onChange={event => { setStore({ selection, item: event.target.value }); setProvidedPreview(undefined); setTarget(''); preview.reset(); }} className="block min-h-11 w-full bg-midnight p-2"><option value="">For its effect</option>{storesFor(selectedEntry).map(item => <option key={item.id} value={item.id}>Into the {item.name} (room for {item.magic_item?.stores?.room} of {item.magic_item?.stores?.levels} levels)</option>)}</select></label>}
    {fastHands(selection) && <label className="flex min-h-11 items-center gap-2 text-sm"><input type="checkbox" checked={quick === selection} disabled={!!pending || preview.isPending} onChange={event => { setQuick(event.target.checked ? selection : ''); setProvidedPreview(undefined); setTarget(''); preview.reset(); }} />Use Fast Hands (Bonus Action)</label>}
    {selectedKind === 'spell-cast' && !intoItem && !!spellEntry(selectedEntry)?.choices?.length && <label className="block text-sm">Spell option<select value={chosenOption(selectedEntry)?.id ?? ''} disabled={!!pending || preview.isPending} onChange={event => { setSpellChoice(event.target.value); setProvidedPreview(undefined); setTarget(''); preview.reset(); }} className="block min-h-11 w-full bg-midnight p-2">{!spellEntry(selectedEntry)?.choice_required && <option value="">Cast normally</option>}{spellEntry(selectedEntry)?.choices?.map(option => <option key={option.id} value={option.id}>{option.label}</option>)}</select></label>}
    {selectedKind === 'spell-cast' && selection !== 'spell-cast:light' && slotLevels(selectedEntry).length > 0 && <label className="block text-sm">{selectedEntry.includes('@') ? 'Spell level' : 'Spell slot level'}<select value={slotFor(selectedEntry)} disabled={!!pending || preview.isPending} onChange={event => { setSlotLevel(event.target.value); setTarget(''); preview.reset(); }} className="block min-h-11 w-full bg-midnight p-2">{slotLevels(selectedEntry).map((level, i) => <option key={level} value={level}>Level {level} ({!selectedEntry.includes('@') ? 'one slot' : i ? `${i} more charge${i > 1 ? 's' : ''}` : 'fewest charges'})</option>)}</select></label>}
    {strikesFor(selection).length > 0 && <StrikeChoice choices={strikesFor(selection)} value={strike} disabled={!!pending || preview.isPending} onChange={value => { setStrike(value); setProvidedPreview(undefined); setTarget(''); preview.reset(); }} />}
    {mayKnockOut((duplicate ? `spell-cast:${duplicate}` : selection).split('@')[0], chosenOption(selectedEntry)?.id) && <KnockOutChoice checked={knockOut} disabled={!!pending || preview.isPending} onChange={checked => { setKnockOut(checked); setProvidedPreview(undefined); setTarget(''); preview.reset(); }} />}
    {transports && isLoadAction(selectedKind) && <LoadFields kind={selectedKind as 'animal-load' | 'vehicle-hitch'} carrierId={selectedEntry} transports={transports} selection={load} disabled={!!pending || preview.isPending} onChange={next => changeCoinInput(() => setLoad(next))} />}
    {takesAssistants && !!crafting?.assistants?.length && <CraftAssistantFields assistants={crafting.assistants} selected={helpers} disabled={!!pending || preview.isPending} onChange={next => changeCoinInput(() => setHelpers(next))} />}
    {isCraftWork(selectedKind) && <CraftDayField day={craftDay ?? String(crafting?.day ?? '')} disabled={!!pending || preview.isPending} onChange={next => changeCoinInput(() => setCraftDay(next))} />}
    {craftDayInvalid && <p role="alert" className="text-ruby">A campaign day is a whole number from 1.</p>}
    {quantityPatterns[selectedKind] && <label className="block text-sm">{selectedKind === 'ship-repair' ? 'Hit Points to repair' : 'Quantity'}<input type="text" inputMode="numeric" value={quantity} disabled={!!pending || preview.isPending} onChange={event => changeCoinInput(() => setQuantity(event.target.value))} className="block min-h-11 w-full bg-midnight p-2" /></label>}
    {bookOffer && <BookSpellFields spells={bookOffer.spells!} chosen={bookSpells} disabled={!!pending || preview.isPending} onChange={ids => changeCoinInput(() => setBookSpells(ids))} />}
    {isCoinAction(selectedKind) && <CoinFields parts={selectedKind === 'trade-sell' ? ['received'] : ['paid', 'change']} entry={coinEntry} disabled={!!pending || preview.isPending} onChange={entry => changeCoinInput(() => setCoinEntry(entry))} />}
    {isCoinAction(selectedKind) && <p className="text-sm text-pewter">Leave every box empty and the preview picks coins that fit.</p>}
    {coinEntryInvalid && <p role="alert" className="text-ruby">{selectedKind === 'ship-repair' ? 'Coin counts and repaired Hit Points are whole numbers.' : 'Coin counts are whole numbers; a quantity is 1 to 100.'}</p>}
    <button type="button" className="min-h-11 border border-gold/40 px-4 text-gold disabled:opacity-50" disabled={!selection || !casterChoices || (selectedKind === 'advance-class' && (!classOption || !!classOption.reason)) || (choosingLesson && !completeLesson(lesson)) || (initiateName && !initiateChoice) || (needsAdditional && !additional) || coinEntryInvalid || noBookSpell || craftDayInvalid || preview.isPending || !!pending} onClick={() => { confirmation.reset(); setCompleted(null); preview.mutate(() => previewRequest(selection)); }}>{preview.isPending ? 'Preparing preview…' : 'Preview action'}</button>
    {preview.isError && <p role="alert" className="text-ruby">Could not prepare this action. Try the preview again.</p>}
    {pending && !result && <button type="button" disabled={confirmation.isPending} className="min-h-11 text-gold" onClick={() => confirmation.mutate(pending)}>Retry same action</button>}
    {confirmation.isError && <p role="alert">{confirmation.error instanceof APIError && confirmation.error.status === 409 ? confirmation.error.message : 'Could not confirm delivery. Retry the same action; its ID is retained.'}</p>}
    {completed && <section aria-label="Saved action result"><p>Action saved.</p><p>{completed.narrative}</p>{completed.resolution_events?.map((event, index) => <ResolutionEventBadge key={index} event={event} />)}</section>}
    {result?.encounter && <EncounterSummary encounter={result.encounter} />}
    {result?.origins && !pending && !completed && <label className="block text-sm">Cast from<select className="block min-h-11 w-full bg-midnight p-2" value={result.intent.cast_from ?? ownSpace} disabled={preview.isPending || confirmation.isPending} onChange={event => { setTarget(''); repreview(result, { cast_from: event.target.value === ownSpace ? undefined : event.target.value }); }}>{result.origins.map(origin => <option key={origin.id} value={origin.id}>{origin.label}{origin.unavailable_reason && ` (${origin.unavailable_reason})`}</option>)}</select></label>}
    {result && <div role="status" className="space-y-2 text-sm">
      {result.targets.some(option => option.reach_feet !== undefined) && <ul aria-label="Target ranges">{result.targets.map(option => <li key={option.id}>{option.label}: {option.distance_feet === undefined ? 'distance needs clarification' : `${option.distance_feet} ft`}{option.reach_feet !== undefined && ` · reach ${option.reach_feet} ft`}. {option.unavailable_reason}</li>)}</ul>}
      {result.available ? <>
        <p>Preview ready. No action has been performed.</p>
        {result.modifier && <p>Modifier: {result.modifier.value}</p>}
        {statesOwnCosts(result.intent.kind) ? <p className="wrap-break-word">{result.options.join(' ')}</p> : result.intent.kind === 'death-save' || result.intent.kind === 'ally-aid' || result.intent.kind === 'first-aid' || result.intent.kind === 'countercharm' || isCounterspell(result.intent.kind) ? <p>{result.options.join(' ')}</p> : result.intent.kind === 'fall-resolve' ? <p>Declared fall: {result.options.join(' ')}</p> : result.intent.kind === 'save-damage-resolve' ? <p className="wrap-break-word">Declared saving throw: {result.options.join(' ')}</p> : result.intent.kind === 'door-open' || result.intent.kind === 'travel-hour' || result.expected_revision.startsWith('stand-v1:') ? <p>{result.options.join(' ')}</p> : <p>{result.intent.kind.startsWith('equipment-') ? 'Equipment change: ' : isLight(result.intent) ? 'Light: ' : 'Roll options: '}{result.options.join(', ')}{!result.intent.kind.startsWith('equipment-') && !isLight(result.intent) && '. Circumstances need a GM ruling.'}</p>}
        {result.intent.kind === 'travel-hour' && <TravelDestinations targets={result.targets} />}
        {isBless(result.intent) && !result.max_targets && <BlessRecipients targets={result.targets} selected={recipients} disabled={!!pending || confirmation.isPending} onChange={ids => setPicked({ revision: result.expected_revision, ids })} />}
        {!!result.max_targets && <BlessRecipients targets={result.targets} limit={result.max_targets} legend={`${result.intent.kind === 'spell-cast' ? 'Spell targets' : 'Targets'} (${result.target_choice === 'optional' ? 'up' : 'one'} to ${result.max_targets})`} selected={recipients} disabled={!!pending || confirmation.isPending} onChange={ids => setPicked({ revision: result.expected_revision, ids })} />}
        {isGuardians(result.intent) && <GuardianDesignation targets={result.targets} selected={recipients} disabled={!!pending || confirmation.isPending} onChange={ids => setPicked({ revision: result.expected_revision, ids })} />}
        {needsTarget(result) && !choosesSeveral(result) && <label className="block">{targetLabel(result)}<select className="block min-h-11 w-full bg-midnight p-2" value={target} disabled={!!pending || confirmation.isPending} onChange={event => setTarget(event.target.value)}><option value="">{noTarget[result.intent.kind] ?? 'Choose a known target'}</option>{result.targets.map(option => <option key={option.id} value={option.id} disabled={!!option.unavailable_reason}>{option.label}{option.distance_feet !== undefined ? ` · ${option.distance_feet} ft${option.reach_feet === undefined ? '' : ` / reach ${option.reach_feet} ft`}` : ''}{option.unavailable_reason ? ` · ${option.unavailable_reason}` : ''}</option>)}</select></label>}
        {!!result.choices?.length && <label className="block">Option<select className="block min-h-11 w-full bg-midnight p-2" value={result.intent.entry_id ?? ''} disabled={!!pending || preview.isPending || confirmation.isPending} onChange={event => repreview(result, { entry_id: event.target.value })}>{result.choices.map(choice => <option key={choice.entry_id} value={choice.entry_id}>{choice.label}</option>)}</select></label>}
        {!!result.prey_targets?.length && <label className="block">Superior Hunter's Prey (optional)<select className="block min-h-11 w-full bg-midnight p-2" value={result.intent.entry_id?.match(/\+superior-([^+]+)/)?.[1] ?? ''} disabled={!!pending || preview.isPending || confirmation.isPending} onChange={event => {
          const entry_id = (result.intent.entry_id ?? '').replace(/\+superior-[^+]+/, '') + (event.target.value ? `+superior-${event.target.value}` : '');
          repreview(result, { entry_id });
        }}><option value="">No second creature</option>{result.prey_targets.map(option => <option key={option.id} value={option.id}>{option.label}</option>)}</select></label>}
        {!statesOwnCosts(result.intent.kind) && !isGuardians(result.intent) && !['fall-resolve', 'save-damage-resolve', 'death-save', 'ally-aid', 'first-aid', 'door-open', 'travel-hour'].includes(result.intent.kind) && !isCounterspell(result.intent.kind) && !result.expected_revision.startsWith('stand-v1:') && <p>Known targets: {result.targets.length ? result.targets.map(target => target.label).join(', ') : 'No target selected. Scene targets need a GM ruling.'}</p>}
        {!statesOwnCosts(result.intent.kind) && <p>{result.costs.length ? result.costs.map(cost => `${costName(cost.resource_id)}: ${cost.amount}`).join(', ') : isLight(result.intent) || isCounterspell(result.intent.kind) || ['fall-resolve', 'save-damage-resolve', 'death-save', 'door-open', 'travel-hour'].includes(result.intent.kind) || result.expected_revision.startsWith('stand-v1:') ? 'No direct resource cost.' : 'No direct resource cost for this check.'} {result.cost_status === 'encounter' ? 'Remaining turn resources are enforced on confirmation.' : result.cost_status === 'fixture-only' ? 'Outside encounters, action costs aren’t tracked.' : 'Action and time costs need a GM ruling.'}</p>}
        <details><summary className="min-h-11 cursor-pointer py-2">Inspect preview sources</summary>
          <ul>{result.modifier?.derivation.map((term, index) => <li key={index}>{term.label}: {term.value}<small className="block break-all text-pewter">{term.source_id}</small></li>)}</ul>
          {result.source_ids.map(source => <p key={source} className="break-all text-pewter">{source}</p>)}
          <p className="break-all text-pewter">{result.rules_version} · {result.expected_revision}</p>
        </details>
      </> : <><p>{result.reason}</p>{(statesOwnCosts(result.intent.kind) || isScroll(result)) && !!result.options.length && <p className="wrap-break-word">{result.options.join(' ')}</p>}{result.intent.kind === 'travel-hour' && <TravelDestinations targets={result.targets} />}</>}
      {result.intent.kind === 'choose-origin' && result.intent.entry_id?.startsWith('background/gm/') && !pending && !completed && (
        <button type="button" className="min-h-11 px-4 text-gold" onClick={() => {
          setSelection(''); setProvidedPreview(undefined); preview.reset(); selectRef.current?.focus();
        }}>Cancel background choice</button>
      )}
      {(result.intent.kind === 'item-use' || result.intent.kind === 'jump-dismiss' || result.intent.kind === 'end-gaseous-form' || result.intent.kind === 'end-animal-shape' || result.intent.kind === 'wind-walk-turn' || result.intent.kind === 'first-aid' || isLight(result.intent)) && !pending && !completed && (
        <button type="button" className="min-h-11 px-4 text-gold" onClick={() => {
          setTarget(''); setProvidedPreview(undefined); preview.reset(); selectRef.current?.focus();
        }}>Cancel preview</button>
      )}
      {result.intent.kind === 'advance-level' && !pending && !completed && (
        <button type="button" className="min-h-11 px-4 text-gold" onClick={() => {
          setSelection(''); setProvidedPreview(undefined); preview.reset(); selectRef.current?.focus();
        }}>Cancel advancement</button>
      )}
      {result.intent.kind === 'countercharm' && !pending && !completed && (
        <button type="button" className="min-h-11 px-4 text-gold" onClick={() => {
          setSelection(''); setProvidedPreview(undefined); preview.reset(); selectRef.current?.focus();
        }}>Cancel Countercharm</button>
      )}
      {['combat-mount', 'combat-drop-prone', 'combat-stand', 'combat-move', 'combat-jump'].includes(result.intent.kind) && !pending && !completed && (
        <button type="button" className="min-h-11 px-4 text-gold" onClick={() => {
          setSelection(''); setProvidedPreview(undefined); preview.reset(); selectRef.current?.focus();
        }}>Cancel movement</button>
      )}
      {result.evoker && !pending && !completed && <EvokerCast offer={result.evoker} entry={castEntry} draft={evokerEntry} disabled={preview.isPending} onDraft={entry => setEvokerDraft({ from: result.expected_revision + castEntry, entry })} onPreview={entry_id => repreview(result, { entry_id })} />}
      {!!result.share_pool && !pending && !completed && <SharePool pool={result.share_pool} targets={result.targets} entry={castEntry} draft={shareEntry} disabled={preview.isPending} onDraft={entry => setShareDraft({ from: result.expected_revision + castEntry, entry })} onPreview={entry_id => repreview(result, { entry_id })} />}
      {result.available && !completed && <button type="button" disabled={confirmation.isPending || (!pending && (evokerEntry !== castEntry || shareEntry !== castEntry)) || (needsTarget(result) && !isGuardians(result.intent) && result.target_choice !== 'optional' && !(choosesSeveral(result) ? recipients.length : target) && !pending)} className="min-h-11 border border-gold px-4 text-gold disabled:opacity-50" onClick={() => {
        const request = requestRef.current ?? { action_id: crypto.randomUUID(), expected_revision: result.expected_revision, intent: result.intent, ...(choosesSeveral(result) ? { target_ids: recipients } : result.intent.kind === 'saving-throw' ? { target_id: actorId } : result.intent.kind === 'combat-react' ? { target_id: trigger?.target_id } : needsTarget(result) && target ? { target_id: target } : {}) };
        requestRef.current = request; setPending(request);
        try { sessionStorage.setItem(storageKey, JSON.stringify(request)); } catch { /* In-memory retry still keeps the ID. */ }
        confirmation.mutate(request);
      }}>{confirmation.isPending ? 'Confirming…' : pending ? 'Retry same action' : 'Confirm action'}</button>}
      <p className="text-pewter">Choose an action, then preview it. The preview shows what it costs, who it can affect and, if it is unavailable, why. Nothing is rolled or saved until you confirm. Outside an encounter the server holds distances, doors, light and hazards that the GM has recorded, and the GM rules on what a check does in the scene.</p>
    </div>}
    {result?.scene_form && !pending && !completed && <SceneFormControl key={result.scene_form.revision} campaignId={campaignId} form={result.scene_form} onSaved={() => { setProvidedPreview(undefined); preview.mutate(() => previewCharacterAction(campaignId, { ...result.intent, actor_id: actorId })); }} />}
  </section>;
}

// A Wizard's Long Rest choices: the prepared list from the book and one cantrip swap. The server checks both.
function RestSpellFields({ spellbook, prepared, drop, add, masteryDrop, masteryAdd, disabled, onMastery, onPrepared, onDrop, onAdd }: { readonly spellbook: NonNullable<CharacterSheetProjection['spellbook']>; readonly prepared: string[]; readonly drop: string; readonly add: string; readonly masteryDrop: string; readonly masteryAdd: string; readonly disabled: boolean; readonly onMastery: (from: string, to: string) => void; readonly onPrepared: (ids: string[]) => void; readonly onDrop: (id: string) => void; readonly onAdd: (id: string) => void }) {
  return <fieldset className="space-y-1 text-sm">
    <legend>Change spells as this Long Rest finishes (optional)</legend>
    <p>Prepared spells: {prepared.length} of {spellbook.prepared_max}</p>
    {spellbook.book.map(id => <label key={id} className="flex min-h-11 items-center gap-2"><input type="checkbox" checked={prepared.includes(id)} disabled={disabled} onChange={event => onPrepared(event.target.checked ? [...prepared, id] : prepared.filter(spell => spell !== id))} />{id}</label>)}
    <label className="block">Replace one cantrip<select value={drop} disabled={disabled} onChange={event => onDrop(event.target.value)} className="block min-h-11 w-full border border-gold/40 bg-transparent px-2"><option value="">Keep my cantrips</option>{spellbook.cantrips.map(id => <option key={id} value={id}>{id}</option>)}</select></label>
    {spellbook.mastery?.length === 2 && <fieldset className="space-y-1">
      <legend>Replace one Spell Mastery spell (optional)</legend>
      <label className="block">Mastery spell to replace<select value={masteryDrop} disabled={disabled} onChange={event => onMastery(event.target.value, '')} className="block min-h-11 w-full border border-gold/40 bg-transparent px-2"><option value="">Keep my Mastery spells</option>{spellbook.mastery.map(id => <option key={id} value={id}>{id}</option>)}</select></label>
      {masteryDrop && <label className="block">New Mastery spell (same level, Action casting time)<select value={masteryAdd} disabled={disabled} onChange={event => onMastery(masteryDrop, event.target.value)} className="block min-h-11 w-full border border-gold/40 bg-transparent px-2"><option value="">Choose a book spell</option>{spellbook.book.filter(id => !spellbook.mastery?.includes(id) && !prepared.includes(id)).map(id => <option key={id} value={id}>{id}</option>)}</select></label>}
    </fieldset>}
    {drop && <label className="block">New Wizard cantrip (spell ID)<input type="text" value={add} disabled={disabled} onChange={event => onAdd(event.target.value.trim())} className="block min-h-11 w-full border border-gold/40 bg-transparent px-2" /></label>}
  </fieldset>;
}

// The spells a Wizard writes in a book, each with its hours and price. The server prices the work again.
function BookSpellFields({ spells, chosen, disabled, onChange }: { readonly spells: BookSpell[]; readonly chosen: string[]; readonly disabled: boolean; readonly onChange: (ids: string[]) => void }) {
  const picked = spells.filter(spell => chosen.includes(spell.id));
  const price = (hours: number, cp: number) => `${hours} ${hours === 1 ? 'hour' : 'hours'}, ${formatCoinValue(cp)}`;
  return <fieldset className="space-y-1 text-sm">
    <legend>Spells to write</legend>
    <p>{picked.length} of {spells.length} chosen{picked.length > 0 && `: ${price(picked.reduce((sum, spell) => sum + spell.hours, 0), picked.reduce((sum, spell) => sum + spell.price_cp, 0))}`}</p>
    {spells.length > 1 && <button type="button" className="min-h-11 border border-gold/40 px-4 text-gold disabled:opacity-50" disabled={disabled} onClick={() => onChange(picked.length === spells.length ? [] : spells.map(spell => spell.id))}>{picked.length === spells.length ? 'Choose none' : 'Choose all'}</button>}
    {spells.map(spell => <label key={spell.id} className="flex min-h-11 items-center gap-2"><input type="checkbox" checked={chosen.includes(spell.id)} disabled={disabled} onChange={event => onChange(event.target.checked ? [...picked.map(p => p.id), spell.id] : picked.filter(p => p.id !== spell.id).map(p => p.id))} />{spell.name}, level {spell.level}: {price(spell.hours, spell.price_cp)}</label>)}
  </fieldset>;
}

// A Wizard's Memorize Spell: one prepared spell and one other spell of the book. The server checks both.
type BeastForms = NonNullable<CharacterSheetProjection['wild_shape_options']>;
const circleLands = ['arid', 'polar', 'temperate', 'tropical'];
// Every damage type except Force (Fiendish Resilience).
const resilienceTypes = ['acid', 'bludgeoning', 'cold', 'fire', 'lightning', 'necrotic', 'piercing', 'poison', 'psychic', 'radiant', 'slashing', 'thunder'];

function DruidRestFields({ known, options, circle, drop, add, land, disabled, onForm, onLand }: { readonly known: BeastForms; readonly options: BeastForms; readonly circle: boolean; readonly drop: string; readonly add: string; readonly land: string; readonly disabled: boolean; readonly onForm: (from: string, to: string) => void; readonly onLand: (land: string) => void }) {
  return <fieldset className="space-y-1 text-sm">
    <legend>Druid choices as a Long Rest finishes (optional)</legend>
    {known.length > 0 && <label className="block">Replace one known Wild Shape form<select value={drop} disabled={disabled} onChange={event => onForm(event.target.value, '')} className="block min-h-11 w-full border border-gold/40 bg-midnight px-2"><option value="">Keep my forms</option>{known.map(form => <option key={form.id} value={form.id}>{form.label}</option>)}</select></label>}
    {drop && <label className="block">With the form<select value={add} disabled={disabled} onChange={event => onForm(drop, event.target.value)} className="block min-h-11 w-full border border-gold/40 bg-midnight px-2"><option value="">Choose a form</option>{options.map(form => <option key={form.id} value={form.id}>{form.label}</option>)}</select></label>}
    {circle && <label className="block">Current land<select value={land} disabled={disabled} onChange={event => onLand(event.target.value)} className="block min-h-11 w-full border border-gold/40 bg-midnight px-2"><option value="">Keep my land</option>{circleLands.map(option => <option key={option} value={option}>{option}</option>)}</select></label>}
  </fieldset>;
}

function MemorizeFields({ spellbook, old, replacement, disabled, onOld, onNew }: { readonly spellbook: NonNullable<CharacterSheetProjection['spellbook']>; readonly old: string; readonly replacement: string; readonly disabled: boolean; readonly onOld: (id: string) => void; readonly onNew: (id: string) => void }) {
  return <fieldset className="space-y-1 text-sm">
    <legend>Memorize a spell as this Short Rest finishes (optional)</legend>
    <label className="block">Replace one prepared spell<select value={old} disabled={disabled} onChange={event => onOld(event.target.value)} className="block min-h-11 w-full border border-gold/40 bg-midnight px-2"><option value="">Keep my prepared spells</option>{spellbook.prepared.map(id => <option key={id} value={id}>{id}</option>)}</select></label>
    {old && <label className="block">With a spell from my book<select value={replacement} disabled={disabled} onChange={event => onNew(event.target.value)} className="block min-h-11 w-full border border-gold/40 bg-midnight px-2"><option value="">Choose a spell</option>{spellbook.book.filter(id => !spellbook.prepared.includes(id)).map(id => <option key={id} value={id}>{id}</option>)}</select></label>}
  </fieldset>;
}

// Every destination keeps its server reason, also when none can be reached.
function TravelDestinations({ targets }: { readonly targets: ActionPreview['targets'] }) {
  if (!targets.length) return null;
  return <ul aria-label="Travel destinations" className="space-y-1 wrap-break-word">{targets.map(option => <li key={option.id}>{option.label}.{option.unavailable_reason && ` Unavailable: ${option.unavailable_reason}`}</li>)}</ul>;
}
