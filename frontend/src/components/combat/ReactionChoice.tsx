import { useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { getCampaignCharacterInventory } from '../../api/characters';
import type { CharacterSheetProjection, Encounter } from '../../api/types';
import { ActionPreviewPanel } from '../character/ActionPreviewPanel';
import { isHandItem } from '../character/handItems';
import { formAttackName } from '../character/beastShape';
import { openSlots } from '../../lib/spellSlots';

/** A saved trigger offers consent; previewing either choice never spends it. */
export function ReactionChoice({ campaignId, actorId, sheet, encounter }: {
 readonly campaignId: string;
 readonly actorId: string;
 readonly sheet: CharacterSheetProjection;
 readonly encounter: Encounter;
}) {
 const [selection, setSelection] = useState('');
 const trigger = encounter.reaction?.pending;
 const inventory = useQuery({ queryKey: ['campaign', campaignId, 'inventory'], queryFn: () => getCampaignCharacterInventory(campaignId), enabled: !!trigger });
 if (!trigger) return null;
 const target = encounter.actors.find(actor => actor.id === trigger.target_id);
 const uncanny = trigger.deflect?.feature === 'uncanny-dodge';
 // Stone's Endurance can answer any hit that waits; sometimes nothing else can.
 const onlyStone = trigger.deflect?.feature === 'stones-endurance';
 const stone = sheet.capabilities.some(c => c.id === 'stones-endurance' && c.playable) && (sheet.resources.find(r => r.id === 'stones-endurance')?.current ?? 0) > 0;
 // Gloves of Missile Snaring answer a weapon's missile, beside whatever else can.
 const onlySnare = trigger.deflect?.feature === 'gloves-of-missile-snaring';
 const damaged = trigger.damaged;
 // Hellish Rebuke's and Shield's lowest slot level with a slot left.
 const slots = openSlots(sheet);
 const rebukeSlot = slots[0];
 // An Infernal Tiefling's cast of Hellish Rebuke without a slot.
 const freeRebuke = sheet.resources.some(r => r.id === 'species-spell-hellish-rebuke' && r.current > 0);
 // Counterspell's lowest slot level, 3 or higher, with a slot left.
 const counterSlot = slots.find(slot => slot >= 3);
 const cast = trigger.foe_spell;
 const castWords: Record<string, string> = { 'hold-person': 'Hold Person on you', 'magic-missile': 'Magic Missile at you' };
 const ward = trigger.familiar_ward;
 const charm = trigger.charm;
 const stoneButton = stone && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-stones-endurance')}>Preview Stone&apos;s Endurance</button>;
 const snareButton = trigger.snare && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-snare-missile')}>Preview Gloves of Missile Snaring</button>;
 // Items that cast the Reaction spell for this character now: a Spell Scroll that they can read, or an item with charges.
 const scrolls = (spell: string) => (inventory.data ?? []).filter(item => item.quantity > 0 && item.spells?.some(entry => entry.id === spell));
 const castWith = (spell: string, slot: string) => scrolls(spell).length > 0 ? `${slot} or ${scrolls(spell).every(item => item.magic_item && item.magic_item.id !== 'spell-scroll') ? 'a magic item' : 'a Spell Scroll'}` : slot;
 const scrollButtons = (kind: string, spell: string, label: string) => scrolls(spell).map(item => <button key={item.id} type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(`${kind}:scroll@${item.id}`)}>Preview {label} from {item.name}</button>);
 const shieldButtons = trigger.shield && <>
  {rebukeSlot && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(`combat-shield:${rebukeSlot}`)}>Preview Shield</button>}
  {scrollButtons('combat-shield', 'shield', 'Shield')}
 </>;
 // Shield can answer beside Uncanny Dodge, Deflect Attacks or Cutting Words.
 const onlyShield = trigger.deflect || trigger.cutting_words ? undefined : trigger.shield;
 const orShield = trigger.shield ? `cast Shield for +5 Armor Class until the start of your next turn, spending your reaction and ${castWith('shield', 'a spell slot')}, ` : '';
 return <section aria-label="Reaction choice" className="flex min-h-0 flex-1 flex-col gap-2 overflow-hidden">
  <div className="min-h-0 flex-1 overflow-y-auto">
   <p role="status" className="text-sm text-champagne">{ward?.arrow_shield
    ? `${target?.name ?? 'The foe'}'s ${ward.attack.weapon} ${ward.attack.outcome} on ${ward.attack.target} (total ${ward.attack.total}) for ${ward.attack.damage} ${ward.attack.damage_type} damage, which is waiting. You may use your Arrow-Catching Shield to become the target of the attack instead, spending your reaction, or decline.`
    : ward
    ? `${target?.name ?? 'The foe'}'s ${ward.attack.weapon} ${ward.attack.outcome} on ${ward.attack.target} (total ${ward.attack.total}) for ${ward.attack.damage} ${ward.attack.damage_type} damage, which is waiting. You may give your familiar Resistance to that damage, spending your reaction, or decline and keep it.`
    : charm
    ? `You failed the ${charm.ability[0].toUpperCase()}${charm.ability.slice(1)} saving throw (total ${charm.save.total}) against ${target?.name ?? 'the foe'}'s ${charm.effect}, which would give you the ${charm.condition[0].toUpperCase()}${charm.condition.slice(1)} condition. You may use Countercharm to roll that save again ${charm.hindered ? 'on one new d20, because its Advantage and your Disadvantage cancel out' : 'with Advantage'}, spending your reaction, or decline and keep it.`
    : trigger.improve_fate
    ? `${target?.name ?? 'The foe'}'s ${trigger.improve_fate.attack.weapon} ${trigger.improve_fate.attack.outcome} (total ${trigger.improve_fate.attack.total} against your Armor Class ${trigger.improve_fate.armor_class}) for ${trigger.improve_fate.attack.damage} ${trigger.improve_fate.attack.damage_type} damage, which is waiting. You may use Improve Fate to subtract 2d4 from the attack roll, spending your one use (not your reaction), or decline and keep it.`
    : cast
    ? `${target?.name ?? 'The foe'} is casting ${castWords[cast.spell] ?? 'Healing Word on itself'}, which is waiting. ${cast.shield ? `You may cast Shield, spending your reaction and ${castWith('shield', 'a spell slot')}: the spell does you no damage, and you have +5 Armor Class until the start of your next turn. ` : ''}${cast.uncountered ? '' : `You may cast Counterspell, spending your reaction and ${castWith('counterspell', 'a level 3 or higher spell slot')}: it makes a Constitution saving throw, and on a failure the spell has no effect. `}${cast.stone ? `You may cancel it with your ${cast.stone}, spending your reaction. ` : ''}Or decline and let it take effect.`
    : onlyShield
    ? `${target?.name ?? 'The foe'}'s ${onlyShield.attack.weapon} ${onlyShield.attack.outcome} (total ${onlyShield.attack.total} against your Armor Class ${onlyShield.armor_class}) for ${onlyShield.attack.damage} ${onlyShield.attack.damage_type} damage, which is waiting. You may cast Shield for +5 Armor Class until the start of your next turn, spending your reaction and ${castWith('shield', 'a spell slot')}, or decline and take it.`
    : damaged
    ? `${target?.name ?? 'The foe'}'s ${damaged.attack.weapon} hit you for ${damaged.taken} ${damaged.attack.damage_type} damage, which you have taken. You may answer with ${[damaged.hellish_rebuke && 'Hellish Rebuke', damaged.retaliation && 'Retaliation', damaged.hunters_defense && "Superior Hunter's Defense", damaged.storms_thunder && "Storm's Thunder"].filter(Boolean).join(' or ')}, spending your reaction, or decline at no cost.`
    : trigger.cutting_words
    ? `${target?.name ?? 'The foe'}'s ${trigger.cutting_words.attack.weapon} ${trigger.cutting_words.attack.outcome} (total ${trigger.cutting_words.attack.total} against your Armor Class ${trigger.cutting_words.armor_class}) for ${trigger.cutting_words.attack.damage} ${trigger.cutting_words.attack.damage_type} damage, which is waiting. You may use Cutting Words to subtract your Bardic Inspiration die from the attack roll or the damage roll, spending your reaction and one use, ${orShield}or decline and take it.`
    : trigger.deflect
    ? `${target?.name ?? 'The foe'}'s ${trigger.deflect.attack.weapon} hit you (total ${trigger.deflect.attack.total}) for ${trigger.deflect.attack.damage} ${trigger.deflect.attack.damage_type} damage, which is waiting. You may use ${onlySnare ? 'your Gloves of Missile Snaring to lower it by 1d10 plus your Dexterity modifier' : onlyStone ? "Stone's Endurance to lower it by 1d12 plus your Constitution modifier" : uncanny ? 'Uncanny Dodge to halve it' : 'Deflect Attacks to reduce it'}, spending your reaction, ${orShield}or decline and take it.`
    : `${target?.name ?? 'The visible foe'} is about to move out of your 5-foot reach. You may make one Opportunity Attack with your ${trigger.form ? formAttackName(sheet, trigger.form) : inventory.data?.find(item => item.id === trigger.weapon_id)?.name ?? 'weapon'} before that movement, spending your reaction, or decline at no cost.`}{trigger.leaving && ' This is the Opportunity Attack your step provoked: you haven’t moved yet, and your turn goes on after your answer.'}</p>
   {selection && <ActionPreviewPanel key={selection} campaignId={campaignId} actorId={actorId} sheet={sheet} initialSelection={selection} reaction={encounter.reaction} />}
  </div>
  {!selection && damaged && <div className="flex shrink-0 flex-col gap-2">
   {damaged.hunters_defense && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-hunters-defense')}>Preview Superior Hunter&apos;s Defense</button>}
   {damaged.hellish_rebuke && freeRebuke && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-hellish-rebuke:species')}>Preview Hellish Rebuke without a slot</button>}
   {damaged.hellish_rebuke && rebukeSlot && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(`combat-hellish-rebuke:${rebukeSlot}`)}>Preview Hellish Rebuke</button>}
   {damaged.hellish_rebuke && scrollButtons('combat-hellish-rebuke', 'hellish-rebuke', 'Hellish Rebuke')}
   {damaged.storms_thunder && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-storms-thunder')}>Preview Storm&apos;s Thunder</button>}
   {damaged.retaliation && inventory.data?.filter(item => item.equipped && item.item_type === 'weapon' && isHandItem(item)).map(item => <button key={item.id} type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(`combat-react:${item.id}`)}>Preview Retaliation with {item.name}</button>)}
   {damaged.retaliation && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-react:damage')}>Preview Retaliation with an Unarmed Strike</button>}
   <button type="button" className="hud-btn min-h-11" onClick={() => setSelection('combat-decline-reaction')}>Preview decline</button>
  </div>}
  {!selection && cast && <div className="flex shrink-0 flex-col gap-2">
   {cast.shield && rebukeSlot && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(`combat-shield:${rebukeSlot}`)}>Preview Shield</button>}
   {cast.shield && scrollButtons('combat-shield', 'shield', 'Shield')}
   {!cast.uncountered && counterSlot && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(`combat-counterspell:${counterSlot}`)}>Preview Counterspell</button>}
   {!cast.uncountered && scrollButtons('combat-counterspell', 'counterspell', 'Counterspell')}
   {cast.stone && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-absorb-spell')}>Preview {cast.stone}</button>}
   <button type="button" className="hud-btn min-h-11" onClick={() => setSelection('combat-decline-reaction')}>Preview decline</button>
  </div>}
  {!selection && onlyShield && <div className="flex shrink-0 flex-col gap-2">
   {shieldButtons}
   {stoneButton}
   {snareButton}
   <button type="button" className="hud-btn min-h-11" onClick={() => setSelection('combat-decline-reaction')}>Preview decline</button>
  </div>}
  {!selection && trigger.improve_fate && <div className="flex shrink-0 flex-col gap-2">
   <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-improve-fate:penalty')}>Preview Improve Fate</button>
   <button type="button" className="hud-btn min-h-11" onClick={() => setSelection('combat-decline-reaction')}>Preview decline</button>
  </div>}
  {!selection && trigger.cutting_words && <div className="flex shrink-0 flex-col gap-2">
   <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-cutting-words:attack')}>Preview Cutting Words on the attack roll</button>
   <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-cutting-words:damage')}>Preview Cutting Words on the damage roll</button>
   {shieldButtons}
   {stoneButton}
   {snareButton}
   <button type="button" className="hud-btn min-h-11" onClick={() => setSelection('combat-decline-reaction')}>Preview decline</button>
  </div>}
  {!selection && ward && <div className="flex shrink-0 flex-col gap-2">
   {ward.arrow_shield
    ? <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-catch-arrow')}>Preview Arrow-Catching Shield</button>
    : <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('combat-familiar-ward')}>Preview Resistance for your familiar</button>}
   <button type="button" className="hud-btn min-h-11" onClick={() => setSelection('combat-decline-reaction')}>Preview decline</button>
  </div>}
  {!selection && charm && <div className="flex shrink-0 flex-col gap-2">
   <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection('countercharm')}>Preview Countercharm</button>
   <button type="button" className="hud-btn min-h-11" onClick={() => setSelection('combat-decline-reaction')}>Preview decline</button>
  </div>}
  {!selection && !ward && !charm && !trigger.improve_fate && !trigger.cutting_words && !onlyShield && !cast && !damaged && <div className="flex shrink-0 flex-col gap-2">
   {!onlyStone && !onlySnare && <button type="button" className="hud-btn hud-btn-primary min-h-11" onClick={() => setSelection(uncanny ? 'combat-uncanny-dodge' : trigger.deflect ? 'combat-deflect' : `combat-react:${trigger.form ?? trigger.weapon_id}`)}>{uncanny ? 'Preview Uncanny Dodge' : trigger.deflect ? 'Preview Deflect Attacks' : 'Preview opportunity attack'}</button>}
   {trigger.deflect && shieldButtons}
   {trigger.deflect && stoneButton}
   {trigger.deflect && snareButton}
   <button type="button" className="hud-btn min-h-11" onClick={() => setSelection('combat-decline-reaction')}>Preview decline</button>
  </div>}
 </section>;
}
