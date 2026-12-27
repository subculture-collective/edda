import type { AttackReceipt as Receipt } from '../../api/types';
import { BlessDie } from './BlessDie';
import { LuckLine } from './LuckLine';
import { ResistanceNote } from './ResistanceNote';

export function AttackReceipt({ receipt }: { readonly receipt: Receipt }) {
 return <details className="border border-jade/20 p-3"><summary className="min-h-11 cursor-pointer py-2 text-jade">{receipt.weapon} against {receipt.target}: {receipt.outcome} · {receipt.damage} {receipt.damage_type}</summary>
 <p>Attack: d20 {receipt.die} + {receipt.modifier.value}{receipt.bless && ` + Bless ${receipt.bless.die}`}{receipt.inspiration && ` + Bardic Inspiration ${receipt.inspiration.die}`} = {receipt.total}</p>
 <LuckLine luck={receipt.luck} />
 <BlessDie bless={receipt.bless} />
 <p>Damage: {receipt.damage_dice.length ? receipt.damage_dice.join(' + ') : 'No damage dice'} + {receipt.damage_modifier} = {receipt.resistance?.before ?? receipt.damage}</p>
 {receipt.savage_attacker && <p>Savage Attacker: the weapon dice rolled {receipt.savage_attacker.rolls.map(roll => roll.dice.join(' + ')).join(' and ')}{receipt.savage_attacker.chosen ? `; you used the ${receipt.savage_attacker.chosen === 1 ? 'first' : 'second'} roll.` : '; the choice waits and no damage has applied yet.'}</p>}
 {receipt.great_weapon_fighting?.raw && <p>Great Weapon Fighting: rolled {receipt.great_weapon_fighting.raw.join(' + ')}, each 1 or 2 counts as 3.</p>}
 {!!receipt.rage_damage && <p>The modifier includes {receipt.rage_damage} Rage Damage.</p>}
 <ResistanceNote receipt={receipt.resistance} />
 {receipt.disadvantage && receipt.disadvantage.length > 0 && <p>Disadvantage: {receipt.disadvantage.join('; ')}</p>}
 {receipt.sneak_attack && <p>Sneak Attack: {receipt.sneak_attack.dice.join(' + ')} = {receipt.sneak_attack.damage}, included above.</p>}
 {receipt.radiant_strikes && <p>Radiant Strikes: {receipt.radiant_strikes.dice.join(' + ')} = {receipt.radiant_strikes.damage} Radiant; it took {receipt.radiant_strikes.taken ?? 0}.</p>}
 {receipt.true_strike && <p>True Strike: {receipt.true_strike.dice.join(" + ")} = {receipt.true_strike.damage} Radiant; it took {receipt.true_strike.taken ?? 0}.</p>}
 {receipt.divine_strike && <p>Divine Strike: {receipt.divine_strike.dice.join(' + ')} = {receipt.divine_strike.damage} {receipt.divine_strike.damage_type}; it took {receipt.divine_strike.taken ?? 0}.</p>}
 {receipt.hunters_mark && <p>Hunter's Mark: {receipt.hunters_mark.dice.join(' + ')} = {receipt.hunters_mark.damage} Force.</p>}
 {receipt.mastery && <p>Weapon Mastery ({receipt.mastery.property.charAt(0).toUpperCase() + receipt.mastery.property.slice(1)}): {receipt.mastery.effect}</p>}
 {receipt.cunning_strike && <p>{receipt.cunning_strike.note}</p>}
 {receipt.knock_out && <p>{receipt.knock_out.effect}</p>}
 <ul>{receipt.modifier.derivation.map((term, index) => <li key={index}>{term.label}: {term.value}</li>)}</ul>
 <p>{receipt.rules_version}</p><ul>{receipt.source_ids.map(source => <li className="break-all" key={source}>{source}</li>)}</ul></details>;
}
