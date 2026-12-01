import type { AttackReceipt as Receipt } from '../../api/types';
import { BlessDie } from './BlessDie';
import { ResistanceNote } from './ResistanceNote';

export function AttackReceipt({ receipt }: { readonly receipt: Receipt }) {
 return <details className="border border-jade/20 p-3"><summary className="min-h-11 cursor-pointer py-2 text-jade">{receipt.weapon} against {receipt.target}: {receipt.outcome} · {receipt.damage} {receipt.damage_type}</summary>
 <p>Attack: d20 {receipt.die} + {receipt.modifier.value}{receipt.bless && ` + Bless ${receipt.bless.die}`} = {receipt.total}</p>
 <BlessDie bless={receipt.bless} />
 <p>Damage: {receipt.damage_dice.length ? receipt.damage_dice.join(' + ') : 'No damage dice'} + {receipt.damage_modifier} = {receipt.resistance?.before ?? receipt.damage}</p>
 {!!receipt.rage_damage && <p>The modifier includes {receipt.rage_damage} Rage Damage.</p>}
 <ResistanceNote receipt={receipt.resistance} />
 {receipt.disadvantage && receipt.disadvantage.length > 0 && <p>Disadvantage: {receipt.disadvantage.join('; ')}</p>}
 {receipt.mastery && <p>Weapon Mastery ({receipt.mastery.property === 'sap' ? 'Sap' : receipt.mastery.property}): {receipt.mastery.effect}</p>}
 <ul>{receipt.modifier.derivation.map((term, index) => <li key={index}>{term.label}: {term.value}</li>)}</ul>
 <p>{receipt.rules_version}</p><ul>{receipt.source_ids.map(source => <li className="break-all" key={source}>{source}</li>)}</ul></details>;
}
